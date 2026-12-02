import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { ReactNode } from 'react';
import type {
  ContinueRoundArguments,
  ConversationPort,
  StartRoundArguments,
} from '../app/conversation';
import { ConversationError } from '../app/conversation';
import type { StreamEvent } from '../domain/streamEvent';
import { ConversationProvider } from './conversationProvider';
import { useRoundStream } from './useRoundStream';

type ContinueCall = {
  readonly roundId: string;
  readonly action: 'retry' | 'next';
  readonly messageId?: string;
};

function idlePage() {
  return Promise.resolve({ items: [], nextBefore: null, hasMore: false });
}

function generator(events: readonly StreamEvent[]): AsyncIterable<StreamEvent> {
  return (async function* stream() {
    await Promise.resolve();
    for (const event of events) yield event;
  })();
}

function createPort(options: {
  readonly startEvents?: readonly StreamEvent[];
  readonly continueEvents?: readonly StreamEvent[];
  readonly startError?: ConversationError;
  readonly onStart?: (arguments_: StartRoundArguments) => void;
  readonly onContinue?: (arguments_: ContinueRoundArguments) => void;
}): ConversationPort {
  return {
    openSingle: () =>
      Promise.resolve({ conversationId: 'conv-1', kind: 'single', seats: null, created: true }),
    openGroup: () =>
      Promise.resolve({ conversationId: 'conv-1', kind: 'group', seats: null, created: true }),
    listMessages: idlePage,
    startRound(arguments_) {
      options.onStart?.(arguments_);
      const queued = generator(options.startEvents ?? []);
      if (options.startError === undefined) return queued;
      const failure = options.startError;
      return {
        [Symbol.asyncIterator]() {
          return { next: () => Promise.reject(failure) };
        },
      };
    },
    continueRound(arguments_) {
      options.onContinue?.(arguments_);
      return generator(options.continueEvents ?? []);
    },
  };
}

function setup(port: ConversationPort, callbacks: { readonly onQuotaExhausted?: () => void } = {}) {
  const onSettled = vi.fn(() => Promise.resolve());
  const onQuotaExhausted = callbacks.onQuotaExhausted ?? vi.fn();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ConversationProvider port={port}>{children}</ConversationProvider>
  );
  const { result } = renderHook(
    () => useRoundStream({ conversationId: 'conv-1', onSettled, onQuotaExhausted }),
    { wrapper },
  );
  return { result, onSettled, onQuotaExhausted };
}

const cutEvents: readonly StreamEvent[] = [
  { type: 'ack', roundId: 'r1', seq: 1, userMessageId: 'user-1' },
  { type: 'delta', messageId: 'reply-1', text: '你' },
  { type: 'seat_done', messageId: 'reply-1', status: 'cut', firstTextAt: '2026-12-02T10:00:00Z' },
  { type: 'error', code: 'UPSTREAM_FAILED', message: '这一轮没接住，已写的内容都留着。' },
];

const doneEvents: readonly StreamEvent[] = [
  { type: 'delta', messageId: 'reply-1', text: '问的是' },
  { type: 'seat_done', messageId: 'reply-1', status: 'done', firstTextAt: '2026-12-02T10:00:00Z' },
  { type: 'round_settled', roundId: 'r1', status: 'settled', chargedCount: 1, balanceFish: 9_960 },
];

const pausedEvents: readonly StreamEvent[] = [
  { type: 'ack', roundId: 'r1', seq: 1, userMessageId: 'user-1' },
  { type: 'delta', messageId: 'reply-1', text: '你' },
  { type: 'seat_done', messageId: 'reply-1', status: 'cut', firstTextAt: '2026-12-02T10:00:00Z' },
  { type: 'round_paused', roundId: 'r1', messageId: 'reply-1' },
];

const haltedEvents: readonly StreamEvent[] = [
  { type: 'ack', roundId: 'r1', seq: 1, userMessageId: 'user-1' },
  { type: 'seat_done', messageId: 'reply-1', status: 'cut', firstTextAt: null },
  { type: 'round_settled', roundId: 'r1', status: 'halted', chargedCount: 0, balanceFish: 20 },
];

describe('useRoundStream', () => {
  it('断流后停在暂停态并保留轮与应答标识，不自动续写', async () => {
    const continues: ContinueCall[] = [];
    const { result } = setup(
      createPort({
        startEvents: cutEvents,
        onContinue: (arguments_) => {
          continues.push(
            arguments_.messageId === undefined
              ? { roundId: arguments_.roundId, action: arguments_.action }
              : {
                  roundId: arguments_.roundId,
                  action: arguments_.action,
                  messageId: arguments_.messageId,
                },
          );
        },
      }),
    );

    await act(async () => {
      await result.current.send('问一句');
    });

    expect(result.current.state.status).toBe('paused');
    expect(result.current.state.roundId).toBe('r1');
    expect(result.current.state.messageId).toBe('reply-1');
    expect(result.current.state.userText).toBe('问一句');
    expect(result.current.state.replyText).toBe('你');
    expect(result.current.state.replyStatus).toBe('cut');
    expect(continues).toHaveLength(0);
  });

  it('收到 round_paused 时以事件声明进入暂停态', async () => {
    const { result } = setup(createPort({ startEvents: pausedEvents }));

    await act(async () => {
      await result.current.send('问一句');
    });

    expect(result.current.state.status).toBe('paused');
    expect(result.current.state.roundId).toBe('r1');
    expect(result.current.state.messageId).toBe('reply-1');
  });

  it('重试把增量接到同一条，完成后结清并清空暂停态', async () => {
    const continues: ContinueCall[] = [];
    const { result, onSettled } = setup(
      createPort({
        startEvents: cutEvents,
        continueEvents: [
          { type: 'seat_start', messageId: 'reply-1', seat: 1, sageId: 3 },
          ...doneEvents,
        ],
        onContinue: (arguments_) => {
          continues.push(
            arguments_.messageId === undefined
              ? { roundId: arguments_.roundId, action: arguments_.action }
              : {
                  roundId: arguments_.roundId,
                  action: arguments_.action,
                  messageId: arguments_.messageId,
                },
          );
        },
      }),
    );

    await act(async () => {
      await result.current.send('问一句');
    });
    await act(async () => {
      await result.current.retry();
    });

    expect(continues).toHaveLength(1);
    expect(continues[0]).toEqual({ roundId: 'r1', action: 'retry', messageId: 'reply-1' });
    await waitFor(() => expect(result.current.state.status).toBe('idle'));
    expect(onSettled).toHaveBeenCalledTimes(1);
  });

  it('就这样吧发送 next，完成后清空暂停态', async () => {
    const continues: ContinueCall[] = [];
    const { result, onSettled } = setup(
      createPort({
        startEvents: cutEvents,
        continueEvents: [
          {
            type: 'round_settled',
            roundId: 'r1',
            status: 'settled',
            chargedCount: 1,
            balanceFish: 9_960,
          },
        ],
        onContinue: (arguments_) => {
          continues.push(
            arguments_.messageId === undefined
              ? { roundId: arguments_.roundId, action: arguments_.action }
              : {
                  roundId: arguments_.roundId,
                  action: arguments_.action,
                  messageId: arguments_.messageId,
                },
          );
        },
      }),
    );

    await act(async () => {
      await result.current.send('问一句');
    });
    await act(async () => {
      await result.current.accept();
    });

    expect(continues).toHaveLength(1);
    expect(continues[0]).toEqual({ roundId: 'r1', action: 'next' });
    await waitFor(() => expect(result.current.state.status).toBe('idle'));
    expect(onSettled).toHaveBeenCalledTimes(1);
  });

  it('首字时余额不足：轮末一次性收尾并提示补额，不进暂停态', async () => {
    const onQuotaExhausted = vi.fn();
    const { result, onSettled } = setup(createPort({ startEvents: haltedEvents }), {
      onQuotaExhausted,
    });

    await act(async () => {
      await result.current.send('问一句');
    });

    await waitFor(() => expect(result.current.state.status).toBe('idle'));
    expect(onSettled).toHaveBeenCalledTimes(1);
    expect(onQuotaExhausted).toHaveBeenCalledTimes(1);
    expect(result.current.state.failure).toBeNull();
  });

  it('开轮被拒于余额不足时直接提示补额，不写对话流错误', async () => {
    const onQuotaExhausted = vi.fn();
    const { result, onSettled } = setup(
      createPort({ startError: new ConversationError('quota-insufficient', '鱼元余额不足') }),
      { onQuotaExhausted },
    );

    await act(async () => {
      await result.current.send('问一句');
    });

    await waitFor(() => expect(result.current.state.status).toBe('idle'));
    expect(onSettled).toHaveBeenCalledTimes(1);
    expect(onQuotaExhausted).toHaveBeenCalledTimes(1);
    expect(result.current.state.failure).toBeNull();
  });

  it('重试再次断流时回到暂停态并保留两次正文', async () => {
    const { result } = setup(
      createPort({
        startEvents: cutEvents,
        continueEvents: [
          { type: 'seat_start', messageId: 'reply-1', seat: 1, sageId: 3 },
          { type: 'delta', messageId: 'reply-1', text: '问' },
          {
            type: 'seat_done',
            messageId: 'reply-1',
            status: 'cut',
            firstTextAt: '2026-12-02T10:00:00Z',
          },
          { type: 'error', code: 'UPSTREAM_FAILED', message: '这一轮没接住，已写的内容都留着。' },
        ],
      }),
    );

    await act(async () => {
      await result.current.send('问一句');
    });
    await act(async () => {
      await result.current.retry();
    });

    expect(result.current.state.status).toBe('paused');
    expect(result.current.state.replyText).toBe('你问');
    expect(result.current.state.replyStatus).toBe('cut');
  });
});

describe('ack 之后断流', () => {
  it('一个座位事件都没来就结束：留在暂停态，轮标识与失败都留着', async () => {
    const { result } = setup(
      createPort({
        startEvents: [{ type: 'ack', roundId: 'r1', seq: 1, userMessageId: 'user-1' }],
      }),
    );

    await act(async () => {
      await result.current.send('问一句');
    });

    expect(result.current.state.status).toBe('paused');
    expect(result.current.state.roundId).toBe('r1');
    expect(result.current.state.messageId).toBeNull();
    expect(result.current.state.userText).toBe('问一句');
    expect(result.current.state.failure).toBe('这一轮没接住，已写的内容都留着。');
  });

  it('ack 之后抛错、没有 seat_done：失败不随 idleState 消失，结束出口能收尾', async () => {
    const continues: ContinueCall[] = [];
    const port: ConversationPort = {
      openSingle: () =>
        Promise.resolve({ conversationId: 'conv-1', kind: 'single', seats: null, created: true }),
      openGroup: () =>
        Promise.resolve({ conversationId: 'conv-1', kind: 'group', seats: null, created: true }),
      listMessages: idlePage,
      startRound() {
        return (async function* stream(): AsyncIterable<StreamEvent> {
          await Promise.resolve();
          yield { type: 'ack', roundId: 'r1', seq: 1, userMessageId: 'user-1' };
          throw new ConversationError('unavailable', '网络断了');
        })();
      },
      continueRound(arguments_) {
        continues.push({ roundId: arguments_.roundId, action: arguments_.action });
        return generator([
          {
            type: 'round_settled',
            roundId: 'r1',
            status: 'settled',
            chargedCount: 0,
            balanceFish: null,
          },
        ]);
      },
    };
    const { result, onSettled } = setup(port);

    await act(async () => {
      await result.current.send('问一句');
    });

    expect(result.current.state.status).toBe('paused');
    expect(result.current.state.roundId).toBe('r1');
    expect(result.current.state.failure).toBe('这一轮没接住，已写的内容都留着。');

    await act(async () => {
      await result.current.accept();
    });

    expect(continues).toEqual([{ roundId: 'r1', action: 'next' }]);
    await waitFor(() => expect(result.current.state.status).toBe('idle'));
    expect(onSettled).toHaveBeenCalledTimes(1);
  });
});
