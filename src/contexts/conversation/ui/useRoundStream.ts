import { useCallback, useRef, useState } from 'react';
import { ConversationError, isAbortError } from '../app/conversation';
import type { MessageStatus } from '../domain/message';
import { useConversationPort } from './conversationProvider';

export type RoundState = {
  readonly status: 'idle' | 'streaming';
  readonly userText: string;
  readonly replyText: string;
  readonly replyStatus: MessageStatus;
  readonly failure: string | null;
};

const idleState: RoundState = {
  status: 'idle',
  userText: '',
  replyText: '',
  replyStatus: 'thinking',
  failure: null,
};

function newRequestId(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();
  return `round-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
}

function delay(milliseconds: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, milliseconds);
  });
}

export function useRoundStream({
  conversationId,
  onSettled,
  onGuestExhausted,
}: {
  conversationId: string | undefined;
  onSettled: () => Promise<unknown>;
  onGuestExhausted?: () => void;
}) {
  const port = useConversationPort();
  const [state, setState] = useState<RoundState>(idleState);
  const controllerRef = useRef<AbortController | null>(null);
  const sendingRef = useRef(false);

  const send = useCallback(
    async (raw: string) => {
      if (conversationId === undefined || sendingRef.current) return;
      const text = Array.from(raw.trim()).slice(0, 1000).join('');
      if (text === '') return;
      sendingRef.current = true;
      const controller = new AbortController();
      controllerRef.current = controller;
      setState({
        status: 'streaming',
        userText: text,
        replyText: '',
        replyStatus: 'thinking',
        failure: null,
      });

      let finalStatus: MessageStatus = 'cut';
      let guestExhausted = false;
      try {
        for await (const event of port.startRound({
          conversationId,
          requestId: newRequestId(),
          input: text,
          signal: controller.signal,
        })) {
          if (event.type === 'delta') {
            setState((current) =>
              current.status === 'streaming'
                ? {
                    ...current,
                    replyText: current.replyText + event.text,
                    replyStatus: 'speaking',
                  }
                : current,
            );
          }
          if (event.type === 'seat_done') {
            finalStatus = event.status;
          }
          if (event.type === 'error') {
            finalStatus = 'cut';
            setState((current) =>
              current.status === 'streaming'
                ? { ...current, failure: event.message, replyStatus: 'cut' }
                : current,
            );
          }
        }
      } catch (error) {
        if (isAbortError(error)) {
          finalStatus = 'cut';
        } else if (error instanceof ConversationError && error.code === 'guest-exhausted') {
          guestExhausted = true;
        } else {
          finalStatus = 'cut';
          setState((current) =>
            current.status === 'streaming'
              ? { ...current, failure: '这一轮没接住，已写的内容都留着。', replyStatus: 'cut' }
              : current,
          );
        }
      }

      // 次数用尽时服务端没有建轮，本轮直接结束，不往对话流里写错误。
      if (guestExhausted) {
        controllerRef.current = null;
        sendingRef.current = false;
        setState(idleState);
        onGuestExhausted?.();
        return;
      }

      setState((current) =>
        current.status === 'streaming'
          ? { ...current, replyStatus: finalStatus === 'done' ? 'done' : 'cut' }
          : current,
      );
      // 断开事件流后服务端需要一点时间落定，稍等再取一次历史。
      await delay(120);
      await onSettled();
      controllerRef.current = null;
      sendingRef.current = false;
      setState(idleState);
    },
    [conversationId, onGuestExhausted, onSettled, port],
  );

  const stop = useCallback(() => {
    controllerRef.current?.abort();
  }, []);

  return { state, send, stop };
}
