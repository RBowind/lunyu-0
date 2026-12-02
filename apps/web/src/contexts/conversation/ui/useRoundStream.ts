import { useCallback, useRef, useState } from 'react';
import { ConversationError, isAbortError, type ContinueAction } from '../app/conversation';
import type { MessageStatus } from '../domain/message';
import { useConversationPort } from './conversationProvider';

export type RoundState = {
  readonly status: 'idle' | 'streaming' | 'paused';
  readonly roundId: string | null;
  readonly messageId: string | null;
  readonly userMessageId: string | null;
  readonly userText: string;
  readonly replyText: string;
  readonly replyStatus: MessageStatus;
  readonly failure: string | null;
};

const idleState: RoundState = {
  status: 'idle',
  roundId: null,
  messageId: null,
  userMessageId: null,
  userText: '',
  replyText: '',
  replyStatus: 'thinking',
  failure: null,
};

const CUT_FAILURE = '这一轮没接住，已写的内容都留着。';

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
  onQuotaExhausted,
}: {
  conversationId: string | undefined;
  onSettled: () => Promise<unknown>;
  onGuestExhausted?: () => void;
  onQuotaExhausted?: () => void;
}) {
  const port = useConversationPort();
  const [state, setState] = useState<RoundState>(idleState);
  const controllerRef = useRef<AbortController | null>(null);
  const busyRef = useRef(false);

  const send = useCallback(
    async (raw: string) => {
      if (conversationId === undefined || busyRef.current) return;
      const text = Array.from(raw.trim()).slice(0, 1000).join('');
      if (text === '') return;
      busyRef.current = true;
      const controller = new AbortController();
      controllerRef.current = controller;
      setState({ ...idleState, status: 'streaming', userText: text });

      let roundId: string | null = null;
      let messageId: string | null = null;
      let userMessageId: string | null = null;
      let finalStatus: MessageStatus = 'cut';
      let cut = false;
      let guestExhausted = false;
      let quotaBlocked = false;
      let halted = false;
      try {
        for await (const event of port.startRound({
          conversationId,
          requestId: newRequestId(),
          input: text,
          signal: controller.signal,
        })) {
          if (event.type === 'ack') {
            roundId = event.roundId;
            userMessageId = event.userMessageId;
          }
          if (event.type === 'delta') {
            messageId = event.messageId;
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
            messageId = event.messageId;
            finalStatus = event.status;
            if (event.status === 'cut') cut = true;
          }
          if (event.type === 'round_paused') {
            // 暂停由事件声明：记住停在哪一位，流结束后进暂停态。
            roundId = event.roundId;
            messageId = event.messageId;
            cut = true;
            finalStatus = 'cut';
          }
          if (event.type === 'round_settled' && event.status === 'halted') {
            halted = true;
          }
          if (event.type === 'error') {
            cut = true;
            finalStatus = 'cut';
            setState((current) =>
              current.status === 'streaming'
                ? { ...current, failure: event.message, replyStatus: 'cut' }
                : current,
            );
          }
        }
      } catch (error) {
        if (error instanceof ConversationError && error.code === 'guest-exhausted') {
          guestExhausted = true;
        } else if (error instanceof ConversationError && error.code === 'quota-insufficient') {
          quotaBlocked = true;
        } else {
          if (!isAbortError(error)) {
            setState((current) =>
              current.status === 'streaming'
                ? { ...current, failure: CUT_FAILURE, replyStatus: 'cut' }
                : current,
            );
          }
          cut = true;
          finalStatus = 'cut';
        }
      }

      // ack 之后一个座位事件都没来就断了：轮已经建好，服务端停在暂停态。
      // 这时不能当成没发生过——失败位与轮标识留着，界面才能给重试或结束的出口。
      if (roundId !== null && messageId === null && !halted && !guestExhausted && !quotaBlocked) {
        cut = true;
        finalStatus = 'cut';
        setState((current) =>
          current.status === 'streaming'
            ? {
                ...current,
                // 使用者自己按的停止不算断流，不给他看「没接住」。
                failure: current.failure ?? (controller.signal.aborted ? null : CUT_FAILURE),
                replyStatus: 'cut',
              }
            : current,
        );
      }

      // 次数用尽时服务端没有建轮，本轮直接结束，不往对话流里写错误。
      if (guestExhausted) {
        controllerRef.current = null;
        busyRef.current = false;
        setState(idleState);
        onGuestExhausted?.();
        return;
      }

      // 余额不足一条时服务端没有建轮，只在轮末提示补额，不往对话流里写错误。
      if (quotaBlocked) {
        await delay(120);
        await onSettled();
        controllerRef.current = null;
        busyRef.current = false;
        setState(idleState);
        onQuotaExhausted?.();
        return;
      }

      // 首字时余额不足：该位定稿中断、轮已 halted，按轮末一次性收尾，不进暂停态。
      if (halted) {
        await delay(120);
        await onSettled();
        controllerRef.current = null;
        busyRef.current = false;
        setState(idleState);
        onQuotaExhausted?.();
        return;
      }

      // 断流后停在原处，等使用者选「重试」或「就这样吧」，不自动重连。
      // 只要轮已经建好就留在暂停态：没有正文时由界面只给结束出口。
      if (cut && roundId !== null) {
        setState((current) =>
          current.status === 'streaming'
            ? {
                ...current,
                status: 'paused',
                roundId,
                messageId,
                userMessageId,
                replyStatus: 'cut',
              }
            : current,
        );
        controllerRef.current = null;
        busyRef.current = false;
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
      busyRef.current = false;
      setState(idleState);
    },
    [conversationId, onGuestExhausted, onQuotaExhausted, onSettled, port],
  );

  const stop = useCallback(() => {
    controllerRef.current?.abort();
  }, []);

  const runContinue = useCallback(
    async (action: ContinueAction, snapshot: RoundState) => {
      if (busyRef.current || snapshot.status !== 'paused' || snapshot.roundId === null) return;
      if (action === 'retry' && snapshot.messageId === null) return;
      busyRef.current = true;
      const controller = new AbortController();
      controllerRef.current = controller;
      setState((current) => ({
        ...current,
        status: 'streaming',
        replyStatus: action === 'retry' ? 'speaking' : 'cut',
        failure: null,
      }));

      let cut = false;
      try {
        const targetMessageId = action === 'retry' ? snapshot.messageId : null;
        for await (const event of port.continueRound({
          roundId: snapshot.roundId,
          action,
          signal: controller.signal,
          ...(targetMessageId === null ? {} : { messageId: targetMessageId }),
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
          if (event.type === 'seat_done' && event.status === 'cut') {
            cut = true;
            setState((current) =>
              current.status === 'streaming' ? { ...current, replyStatus: 'cut' } : current,
            );
          }
          if (event.type === 'round_paused') {
            cut = true;
            setState((current) =>
              current.status === 'streaming'
                ? {
                    ...current,
                    roundId: event.roundId,
                    messageId: event.messageId,
                    replyStatus: 'cut',
                  }
                : current,
            );
          }
          if (event.type === 'error') {
            cut = true;
            setState((current) =>
              current.status === 'streaming'
                ? { ...current, failure: event.message, replyStatus: 'cut' }
                : current,
            );
          }
        }
      } catch (error) {
        cut = true;
        if (!isAbortError(error)) {
          setState((current) =>
            current.status === 'streaming'
              ? { ...current, failure: CUT_FAILURE, replyStatus: 'cut' }
              : current,
          );
        }
      }

      if (cut) {
        setState((current) =>
          current.status === 'streaming'
            ? { ...current, status: 'paused', replyStatus: 'cut' }
            : current,
        );
        controllerRef.current = null;
        busyRef.current = false;
        return;
      }

      await delay(120);
      await onSettled();
      controllerRef.current = null;
      busyRef.current = false;
      setState(idleState);
    },
    [onSettled, port],
  );

  const retry = useCallback(() => runContinue('retry', state), [runContinue, state]);
  const accept = useCallback(() => runContinue('next', state), [runContinue, state]);

  return { state, send, stop, retry, accept };
}
