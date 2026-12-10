import { useCallback, useRef, useState } from 'react';
import { ConversationError, isAbortError, type ContinueAction } from '../app/conversation';
import type { MessageStatus } from '../domain/message';
import type { SeatAssignment, StreamEvent } from '../domain/streamEvent';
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
  readonly phase: 'idle' | 'matching' | 'streaming' | 'paused';
  readonly topic: string;
  readonly seats: readonly SeatAssignment[] | null;
  readonly turns: readonly GroupTurn[];
  readonly failure: GroupRoundFailure | null;
  // 暂停时记住这一轮与没说完的那条，两个出口都恢复同一轮。
  readonly roundId: string | null;
  readonly pausedMessageId: string | null;
};

const idleState: GroupRoundState = {
  phase: 'idle',
  topic: '',
  seats: null,
  turns: [],
  failure: null,
  roundId: null,
  pausedMessageId: null,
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
  onGuestExhausted,
}: {
  conversationId: string | undefined;
  seats: readonly SeatAssignment[] | null;
  onSettled: () => Promise<unknown>;
  onQuotaExhausted?: () => void;
  onGuestExhausted?: () => void;
}) {
  const port = useConversationPort();
  const [state, setState] = useState<GroupRoundState>(idleState);
  const controllerRef = useRef<AbortController | null>(null);
  const sendingRef = useRef(false);

  const apply = useCallback((event: StreamEvent): void => {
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
  }, []);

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
        setState({ ...idleState, phase: 'matching', topic: text });
      } else {
        // 阵容不变：直接用当轮座位把各席位摆成思考中，等 seat_start 逐个接手。
        const roster = seats ?? [];
        const seated =
          mentionSageId === undefined
            ? roster
            : roster.filter((seat) => seat.sageId === mentionSageId);
        setState({
          ...idleState,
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
        });
      }

      let failure: GroupRoundFailure | null = null;
      let halted = false;
      let quotaBlocked = false;
      let guestExhausted = false;
      let settled = false;
      let aborted = false;
      let roundId: string | null = null;
      let lastMessageId: string | null = null;
      let cutMessageId: string | null = null;
      try {
        for await (const event of port.startRound({
          conversationId,
          requestId: newRequestId(),
          input: text,
          trigger,
          ...(mentionSageId === undefined ? {} : { mentionSageId }),
          signal: controller.signal,
        })) {
          if (event.type === 'ack') roundId = event.roundId;
          if (event.type === 'seat_start' || event.type === 'delta') {
            lastMessageId = event.messageId;
          }
          if (event.type === 'seat_done') {
            lastMessageId = event.messageId;
            if (event.status === 'cut') cutMessageId = event.messageId;
          }
          if (event.type === 'round_paused') {
            // 暂停由事件声明：停在这一位，流结束后进暂停态。
            roundId = event.roundId;
            cutMessageId = event.messageId;
          }
          if (event.type === 'round_settled') {
            settled = true;
            if (event.status === 'halted') halted = true;
          }
          if (event.type === 'error') {
            failure = { code: event.code, message: event.message, topic: text };
          }
          apply(event);
        }
      } catch (error) {
        if (error instanceof ConversationError && error.code === 'quota-insufficient') {
          quotaBlocked = true;
        } else if (error instanceof ConversationError && error.code === 'guest-exhausted') {
          guestExhausted = true;
        } else if (isAbortError(error)) {
          aborted = true;
        } else {
          failure = turnFailure(error, text);
        }
      }

      // 断流停在原处：轮仍暂停，余下座位不自动开跑，等使用者选两个出口。
      if (!settled && roundId !== null && (cutMessageId !== null || aborted)) {
        const pausedMessageId = cutMessageId ?? lastMessageId;
        if (pausedMessageId !== null) {
          setState((current) => ({
            ...current,
            phase: 'paused',
            roundId,
            pausedMessageId,
            failure: null,
            turns: current.turns.map((turn) =>
              turn.messageId === pausedMessageId ? { ...turn, status: 'cut' } : turn,
            ),
          }));
          controllerRef.current = null;
          sendingRef.current = false;
          return;
        }
      }

      // 游客次数用尽：服务端没建轮，弹单键窗，不往对话流里写错误。
      if (guestExhausted) {
        controllerRef.current = null;
        sendingRef.current = false;
        setState(idleState);
        onGuestExhausted?.();
        return;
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
    [apply, conversationId, onGuestExhausted, onQuotaExhausted, onSettled, port, seats],
  );

  const runContinue = useCallback(
    async (action: ContinueAction) => {
      if (sendingRef.current || state.phase !== 'paused' || state.roundId === null) return;
      if (action === 'retry' && state.pausedMessageId === null) return;
      const roundId = state.roundId;
      const targetMessageId = state.pausedMessageId;
      sendingRef.current = true;
      const controller = new AbortController();
      controllerRef.current = controller;
      setState((current) => ({
        ...current,
        phase: 'streaming',
        pausedMessageId: null,
        failure: null,
      }));

      let failure: GroupRoundFailure | null = null;
      let settled = false;
      let aborted = false;
      let cutMessageId: string | null = null;
      let lastMessageId: string | null = null;
      try {
        for await (const event of port.continueRound({
          roundId,
          action,
          signal: controller.signal,
          ...(action === 'retry' && targetMessageId !== null ? { messageId: targetMessageId } : {}),
        })) {
          if (event.type === 'seat_start' || event.type === 'delta') {
            lastMessageId = event.messageId;
          }
          if (event.type === 'seat_done') {
            lastMessageId = event.messageId;
            if (event.status === 'cut') cutMessageId = event.messageId;
          }
          if (event.type === 'round_paused') cutMessageId = event.messageId;
          if (event.type === 'round_settled') settled = true;
          if (event.type === 'error') {
            failure = { code: event.code, message: event.message, topic: state.topic };
          }
          apply(event);
        }
      } catch (error) {
        if (isAbortError(error)) {
          aborted = true;
        } else {
          failure = turnFailure(error, state.topic);
        }
      }

      // 续写或接续再次断流：仍停在暂停态，两个出口重新出现。
      if (!settled && (cutMessageId !== null || aborted)) {
        const pausedMessageId = cutMessageId ?? lastMessageId ?? targetMessageId;
        setState((current) => ({
          ...current,
          phase: 'paused',
          pausedMessageId,
          failure: null,
        }));
        controllerRef.current = null;
        sendingRef.current = false;
        return;
      }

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
    },
    [apply, onSettled, port, state.phase, state.pausedMessageId, state.roundId, state.topic],
  );

  const retry = useCallback(() => {
    const topic = state.failure?.topic;
    if (topic === undefined || state.failure?.code !== 'match-empty') return;
    setState(idleState);
    void send(topic);
  }, [send, state.failure]);

  const retrySeat = useCallback(() => runContinue('retry'), [runContinue]);
  const nextSeat = useCallback(() => runContinue('next'), [runContinue]);

  const stop = useCallback(() => {
    controllerRef.current?.abort();
  }, []);

  return { state, send, retry, retrySeat, nextSeat, stop };
}
