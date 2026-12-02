import { useCallback, useRef, useState } from 'react';
import { ConversationError, isAbortError } from '../app/conversation';
import type { MessageStatus } from '../domain/message';
import type { SeatAssignment } from '../domain/streamEvent';
import { useConversationPort } from './conversationProvider';

export type GroupTurn = {
  readonly seat: number;
  readonly sageId: number;
  readonly messageId: string | null;
  readonly text: string;
  readonly status: MessageStatus;
};

// 追问与点名沿用当轮阵容：调用方把已知座位传进来，服务端不再发 seats 事件。
export type GroupRoundOptions = {
  readonly trigger?: 'followup' | 'mention';
  readonly mentionSageId?: number;
};

export type GroupRoundFailure = {
  readonly code: string;
  readonly message: string;
  readonly topic: string;
};

export type GroupRoundState = {
  readonly phase: 'idle' | 'matching' | 'streaming';
  readonly topic: string;
  readonly seats: readonly SeatAssignment[] | null;
  readonly turns: readonly GroupTurn[];
  readonly failure: GroupRoundFailure | null;
};

const idleState: GroupRoundState = {
  phase: 'idle',
  topic: '',
  seats: null,
  turns: [],
  failure: null,
};

function newRequestId(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();
  return `group-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
}

function delay(milliseconds: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, milliseconds);
  });
}

function turnFailure(error: unknown, topic: string): GroupRoundFailure {
  if (error instanceof ConversationError && error.code === 'match-empty') {
    return { code: error.code, message: '这一批没有可论见的智者', topic };
  }
  return { code: 'unavailable', message: '这一轮没接住，已写的内容都留着。', topic };
}

export function useGroupRound({
  conversationId,
  seats,
  onSettled,
  onQuotaExhausted,
}: {
  conversationId: string | undefined;
  seats: readonly SeatAssignment[] | null;
  onSettled: () => Promise<unknown>;
  onQuotaExhausted?: () => void;
}) {
  const port = useConversationPort();
  const [state, setState] = useState<GroupRoundState>(idleState);
  const controllerRef = useRef<AbortController | null>(null);
  const sendingRef = useRef(false);

  const send = useCallback(
    async (raw: string, options?: GroupRoundOptions) => {
      if (conversationId === undefined || sendingRef.current) return;
      const text = Array.from(raw.trim()).slice(0, 1000).join('');
      if (text === '') return;
      const trigger = options?.trigger ?? 'question';
      const mentionSageId = options?.mentionSageId;
      sendingRef.current = true;
      const controller = new AbortController();
      controllerRef.current = controller;
      if (trigger === 'question') {
        setState({ phase: 'matching', topic: text, seats: null, turns: [], failure: null });
      } else {
        // 阵容不变：直接用当轮座位把各席位摆成思考中，等 seat_start 逐个接手。
        const roster = seats ?? [];
        const seated =
          mentionSageId === undefined
            ? roster
            : roster.filter((seat) => seat.sageId === mentionSageId);
        setState({
          phase: 'streaming',
          topic: text,
          seats: roster,
          turns: seated.map((seat) => ({
            seat: seat.seat,
            sageId: seat.sageId,
            messageId: null,
            text: '',
            status: 'thinking',
          })),
          failure: null,
        });
      }

      let failure: GroupRoundFailure | null = null;
      let halted = false;
      let quotaBlocked = false;
      try {
        for await (const event of port.startRound({
          conversationId,
          requestId: newRequestId(),
          input: text,
          trigger,
          ...(mentionSageId === undefined ? {} : { mentionSageId }),
          signal: controller.signal,
        })) {
          if (event.type === 'seats') {
            setState((current) =>
              current.phase === 'idle'
                ? current
                : {
                    ...current,
                    phase: 'streaming',
                    seats: event.seats,
                    turns: event.seats.map((seat) => ({
                      seat: seat.seat,
                      sageId: seat.sageId,
                      messageId: null,
                      text: '',
                      status: 'thinking',
                    })),
                  },
            );
          }
          if (event.type === 'seat_start') {
            setState((current) =>
              current.phase === 'idle'
                ? current
                : {
                    ...current,
                    turns: current.turns.map((turn) =>
                      turn.seat === event.seat
                        ? { ...turn, messageId: event.messageId, status: 'speaking' }
                        : turn,
                    ),
                  },
            );
          }
          if (event.type === 'delta') {
            setState((current) =>
              current.phase === 'idle'
                ? current
                : {
                    ...current,
                    turns: current.turns.map((turn) =>
                      turn.messageId === event.messageId
                        ? { ...turn, text: turn.text + event.text, status: 'speaking' }
                        : turn,
                    ),
                  },
            );
          }
          if (event.type === 'seat_done') {
            setState((current) =>
              current.phase === 'idle'
                ? current
                : {
                    ...current,
                    turns: current.turns.map((turn) =>
                      turn.messageId === event.messageId ? { ...turn, status: event.status } : turn,
                    ),
                  },
            );
          }
          if (event.type === 'round_settled' && event.status === 'halted') {
            halted = true;
          }
          if (event.type === 'error') {
            failure = { code: event.code, message: event.message, topic: text };
          }
        }
      } catch (error) {
        if (error instanceof ConversationError && error.code === 'quota-insufficient') {
          quotaBlocked = true;
        } else if (!isAbortError(error)) {
          failure = turnFailure(error, text);
        }
      }

      // 断开事件流后服务端需要一点时间落定，稍等再取一次历史。
      await delay(120);
      await onSettled();
      controllerRef.current = null;
      sendingRef.current = false;
      if (failure !== null) {
        const shown = failure;
        setState((current) => ({ ...current, phase: 'idle', failure: shown }));
        return;
      }
      setState(idleState);
      // 余额不足：该位中断或服务端没建轮，只提示补额。
      if (halted || quotaBlocked) onQuotaExhausted?.();
    },
    [conversationId, onQuotaExhausted, onSettled, port, seats],
  );

  const retry = useCallback(() => {
    const topic = state.failure?.topic;
    if (topic === undefined || state.failure?.code !== 'match-empty') return;
    setState(idleState);
    void send(topic);
  }, [send, state.failure]);

  const stop = useCallback(() => {
    controllerRef.current?.abort();
  }, []);

  return { state, send, retry, stop };
}
