/* eslint-disable testing-library/no-node-access -- 流式正文按帧采样，没有稳定的可访问查询。 */
import { act, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { createDirectoryPayload } from '../../../test/fixtures/catalog';
import { renderApp } from '../../../test/renderApp';
import { server } from '../../../test/server';
import {
  ConversationError,
  type ConversationPort,
  type ContinueRoundArguments,
  type StartRoundArguments,
} from '../app/conversation';
import type { Message, MessagePage } from '../domain/message';
import type { StreamEvent } from '../domain/streamEvent';

const directory = createDirectoryPayload();
const conversationId = 'conv-1';

function emptyPage(): MessagePage {
  return { items: [], nextBefore: null, hasMore: false };
}

function page(items: readonly Message[]): MessagePage {
  return { items, nextBefore: null, hasMore: false };
}

function message(content: string, role: Message['role'], status: Message['status']): Message {
  return {
    id: role === 'user' ? 'user-1' : 'reply-1',
    seq: role === 'user' ? 1 : 2,
    role,
    sageId: role === 'sage' ? 3 : null,
    content,
    status,
  };
}

function delay(milliseconds: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, milliseconds);
  });
}

type FakePortOptions = {
  readonly messages?: () => MessagePage | Promise<MessagePage>;
  readonly events?: readonly StreamEvent[];
  readonly continueEvents?: readonly StreamEvent[];
  readonly delayMs?: number;
  readonly onRound?: (arguments_: StartRoundArguments) => void;
  readonly onContinue?: (arguments_: ContinueRoundArguments) => void;
  readonly onEmit?: (event: StreamEvent) => void;
  readonly openError?: ConversationError;
};

function createFakePort(options: FakePortOptions): ConversationPort {
  return {
    openSingle() {
      if (options.openError !== undefined) return Promise.reject(options.openError);
      return Promise.resolve({ conversationId, kind: 'single', seats: null, created: true });
    },
    async listMessages() {
      if (options.messages === undefined) return emptyPage();
      return options.messages();
    },
    async *startRound(arguments_: StartRoundArguments): AsyncIterable<StreamEvent> {
      options.onRound?.(arguments_);
      for (const event of options.events ?? []) {
        await delay(options.delayMs ?? 0);
        if (arguments_.signal.aborted) return;
        options.onEmit?.(event);
        yield event;
      }
    },
    async *continueRound(arguments_: ContinueRoundArguments): AsyncIterable<StreamEvent> {
      options.onContinue?.(arguments_);
      for (const event of options.continueEvents ?? []) {
        await delay(options.delayMs ?? 0);
        if (arguments_.signal.aborted) return;
        yield event;
      }
    },
  };
}

function renderChat(options: FakePortOptions) {
  const port = createFakePort(options);
  return renderApp(['/sages/3'], { conversationPort: port });
}

function ackEvent(): StreamEvent {
  return { type: 'ack', roundId: 'r1', seq: 1, userMessageId: 'user-1' };
}

function deltaEvents(parts: readonly string[]): StreamEvent[] {
  return parts.map((text) => ({ type: 'delta', messageId: 'reply-1', text }));
}

function doneEvents(status: 'done' | 'cut'): StreamEvent[] {
  return [
    { type: 'seat_done', messageId: 'reply-1', status, firstTextAt: '2026-12-02T10:00:00Z' },
    { type: 'round_settled', roundId: 'r1', status: 'settled', chargedCount: 0 },
  ];
}

beforeEach(() => {
  server.use(http.get('*/api/v1/sages', () => HttpResponse.json(directory)));
});

describe('私聊页', () => {
  it('历史未到时只显示骨架与加载说明，不先闪空态', async () => {
    let release = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    let resolved = false;
    renderChat({
      messages: async () => {
        await gate;
        resolved = true;
        return emptyPage();
      },
    });

    expect(await screen.findByText('历史记录在加载')).toBeVisible();
    expect(screen.queryByText('你好。')).not.toBeInTheDocument();
    expect(document.querySelectorAll('.ly-skeleton').length).toBeGreaterThan(0);
    expect(resolved).toBe(false);

    release();

    expect(await screen.findByText('你好。')).toBeVisible();
  });

  it('空会话渲染肖像、姓名、身份、生卒、欢迎语与三条引导问题', async () => {
    renderChat({ messages: () => emptyPage() });

    expect(await screen.findByText('你好。')).toBeVisible();
    expect(screen.getByText('思想家 · 教育家')).toBeVisible();
    expect(screen.getByText('前551 — 前479')).toBeVisible();
    expect(screen.getAllByRole('heading', { name: '孔子' }).length).toBeGreaterThan(0);
    expect(document.querySelectorAll('.ly-question')).toHaveLength(3);
    expect(screen.getByRole('img', { name: '孔子' })).toBeVisible();
  });

  it('点引导问题等同发送原文', async () => {
    const sent: StartRoundArguments[] = [];
    let answered = false;
    renderChat({
      messages: () =>
        answered
          ? page([message('一', 'user', 'done'), message('答', 'sage', 'done')])
          : emptyPage(),
      events: [ackEvent(), ...deltaEvents(['答']), ...doneEvents('done')],
      delayMs: 10,
      onRound: (arguments_) => {
        answered = true;
        sent.push(arguments_);
      },
    });

    await userEvent.click(await screen.findByRole('button', { name: '一' }));

    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0]?.input).toBe('一');
    expect(await screen.findByText('答')).toBeVisible();
  });

  it('流式时发送键变停止，正文逐片增长', async () => {
    renderChat({
      messages: () => emptyPage(),
      events: [ackEvent(), ...deltaEvents(['你', '问', '的']), ...doneEvents('done')],
      delayMs: 40,
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '发送' }), '问一件事');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    expect(await screen.findByRole('button', { name: '停止' })).toBeVisible();
    const samples: string[] = [];
    for (let index = 0; index < 100; index += 1) {
      const text = document.querySelector('.ly-turn__body')?.textContent ?? '';
      samples.push(text);
      if (text === '你问的') break;
      await act(async () => {
        await delay(15);
      });
    }
    expect(samples).toContain('你');
    expect(samples).toContain('你问');
    expect(samples).toContain('你问的');
    await waitFor(() => expect(screen.getByRole('button', { name: '发送' })).toBeVisible());
  });

  it('按下停止后该条不再追加，发送键恢复', async () => {
    const parts = ['一', '二', '三', '四', '五', '六'];
    let emitted = 0;
    renderChat({
      messages: () =>
        page([
          message('讲一半', 'user', 'done'),
          message(parts.slice(0, emitted).join(''), 'sage', 'cut'),
        ]),
      events: [ackEvent(), ...deltaEvents(parts), ...doneEvents('cut')],
      delayMs: 80,
      onEmit: (event) => {
        if (event.type === 'delta') emitted += 1;
      },
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '发送' }), '讲一半');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));
    expect(await screen.findByText('一')).toBeVisible();

    await userEvent.click(screen.getByRole('button', { name: '停止' }));
    await screen.findByRole('button', { name: '发送' });

    const textAfterStop = document.querySelector('.ly-turn__body')?.textContent ?? '';
    expect(textAfterStop).not.toBe(parts.join(''));
    await act(async () => {
      await delay(200);
    });
    expect(document.querySelector('.ly-turn__body')?.textContent ?? '').toBe(textAfterStop);
  });

  it('连点发送只产生一轮请求', async () => {
    let rounds = 0;
    renderChat({
      messages: () => emptyPage(),
      events: [ackEvent(), ...deltaEvents(['答']), ...doneEvents('done')],
      delayMs: 30,
      onRound: () => {
        rounds += 1;
      },
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '发送' }), '连点');
    const button = screen.getByRole('button', { name: '发送' });

    act(() => {
      button.click();
      button.click();
      button.click();
    });

    await waitFor(() => expect(rounds).toBe(1));
  });

  it('空输入只在原页提示，不发请求', async () => {
    let rounds = 0;
    renderChat({
      messages: () => emptyPage(),
      onRound: () => {
        rounds += 1;
      },
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '发送' }), '   ');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('先写一句再发送');
    expect(rounds).toBe(0);
  });

  it('智者不在时只给提示，不进对话页', async () => {
    renderChat({
      messages: () => emptyPage(),
      openError: new ConversationError('sage-offline', '这位智者暂时不在'),
    });

    expect(await screen.findByText('这位智者暂时不在')).toBeVisible();
    expect(screen.queryByRole('textbox', { name: '发送' })).not.toBeInTheDocument();
  });

  it('有历史时渲染两侧消息，不显示空态', async () => {
    renderChat({
      messages: () =>
        page([
          message('一个人怎样才算想清楚？', 'user', 'done'),
          message('先看清楚问题本身。', 'sage', 'done'),
        ]),
    });

    expect(await screen.findByText('一个人怎样才算想清楚？')).toBeVisible();
    expect(await screen.findByText('先看清楚问题本身。')).toBeVisible();
    expect(screen.queryByText('你好。')).not.toBeInTheDocument();
  });

  it('断流后该条下出现说明与两个出口，不自动续写', async () => {
    const continues: ContinueRoundArguments[] = [];
    let rounds = 0;
    renderChat({
      messages: () => emptyPage(),
      events: [
        ackEvent(),
        ...deltaEvents(['你']),
        {
          type: 'seat_done',
          messageId: 'reply-1',
          status: 'cut',
          firstTextAt: '2026-12-02T10:00:00Z',
        },
        { type: 'error', code: 'UPSTREAM_FAILED', message: '这一轮没接住，已写的内容都留着。' },
      ],
      delayMs: 10,
      onRound: () => {
        rounds += 1;
      },
      onContinue: (arguments_) => continues.push(arguments_),
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '发送' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    expect(
      await screen.findByText('已经写出来的部分都保留着。重试会从断的地方接着答。'),
    ).toBeVisible();
    expect(screen.getByRole('button', { name: '重试' })).toBeVisible();
    expect(screen.getByRole('button', { name: '就这样吧' })).toBeVisible();
    expect(document.querySelectorAll('.ly-turn')).toHaveLength(1);
    expect(document.querySelectorAll('.ly-mine')).toHaveLength(1);
    expect(rounds).toBe(1);
    expect(continues).toHaveLength(0);
  });

  it('流内 error 但没有 seat_done 时也给行内说明与两个出口', async () => {
    renderChat({
      messages: () => emptyPage(),
      events: [
        ackEvent(),
        ...deltaEvents(['你']),
        { type: 'error', code: 'UPSTREAM_FAILED', message: '这一轮没接住，已写的内容都留着。' },
      ],
      delayMs: 10,
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '发送' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    expect(
      await screen.findByText('已经写出来的部分都保留着。重试会从断的地方接着答。'),
    ).toBeVisible();
  });

  it('重试只续写同一条，不新增气泡也不重发问题', async () => {
    const continues: ContinueRoundArguments[] = [];
    let rounds = 0;
    let completed = false;
    renderChat({
      messages: () =>
        completed
          ? page([message('问一句', 'user', 'done'), message('你问的是', 'sage', 'done')])
          : emptyPage(),
      events: [
        ackEvent(),
        ...deltaEvents(['你']),
        {
          type: 'seat_done',
          messageId: 'reply-1',
          status: 'cut',
          firstTextAt: '2026-12-02T10:00:00Z',
        },
        { type: 'error', code: 'UPSTREAM_FAILED', message: '这一轮没接住，已写的内容都留着。' },
      ],
      continueEvents: [
        { type: 'seat_start', messageId: 'reply-1', seat: 1, sageId: 3 },
        ...deltaEvents(['问', '的是']),
        {
          type: 'seat_done',
          messageId: 'reply-1',
          status: 'done',
          firstTextAt: '2026-12-02T10:00:00Z',
        },
        { type: 'round_settled', roundId: 'r1', status: 'settled', chargedCount: 1 },
      ],
      delayMs: 10,
      onRound: () => {
        rounds += 1;
      },
      onContinue: (arguments_) => {
        continues.push(arguments_);
        completed = true;
      },
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '发送' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));
    await userEvent.click(await screen.findByRole('button', { name: '重试' }));

    await waitFor(() => expect(continues).toHaveLength(1));
    expect(continues[0]).toMatchObject({ roundId: 'r1', action: 'retry', messageId: 'reply-1' });
    await waitFor(() =>
      expect(
        screen.queryByText('已经写出来的部分都保留着。重试会从断的地方接着答。'),
      ).not.toBeInTheDocument(),
    );
    expect(await screen.findByText('你问的是')).toBeVisible();
    expect(document.querySelectorAll('.ly-turn')).toHaveLength(1);
    expect(document.querySelectorAll('.ly-mine')).toHaveLength(1);
    expect(rounds).toBe(1);
  });

  it('就这样吧后该条定稿、本轮结清，两个出口消失', async () => {
    const continues: ContinueRoundArguments[] = [];
    let accepted = false;
    renderChat({
      messages: () =>
        accepted
          ? page([message('问一句', 'user', 'done'), message('你', 'sage', 'cut')])
          : emptyPage(),
      events: [
        ackEvent(),
        ...deltaEvents(['你']),
        {
          type: 'seat_done',
          messageId: 'reply-1',
          status: 'cut',
          firstTextAt: '2026-12-02T10:00:00Z',
        },
        { type: 'error', code: 'UPSTREAM_FAILED', message: '这一轮没接住，已写的内容都留着。' },
      ],
      continueEvents: [{ type: 'round_settled', roundId: 'r1', status: 'settled', chargedCount: 1 }],
      delayMs: 10,
      onContinue: (arguments_) => {
        continues.push(arguments_);
        accepted = true;
      },
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '发送' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));
    await userEvent.click(await screen.findByRole('button', { name: '就这样吧' }));

    await waitFor(() => expect(continues).toHaveLength(1));
    expect(continues[0]).toMatchObject({ roundId: 'r1', action: 'next' });
    await waitFor(() =>
      expect(
        screen.queryByText('已经写出来的部分都保留着。重试会从断的地方接着答。'),
      ).not.toBeInTheDocument(),
    );
    expect(document.querySelectorAll('.ly-turn')).toHaveLength(1);
    expect(screen.queryByRole('button', { name: '重试' })).not.toBeInTheDocument();
  });

  it('重试再次断流时回到暂停说明', async () => {
    renderChat({
      messages: () => emptyPage(),
      events: [
        ackEvent(),
        ...deltaEvents(['你']),
        {
          type: 'seat_done',
          messageId: 'reply-1',
          status: 'cut',
          firstTextAt: '2026-12-02T10:00:00Z',
        },
        { type: 'error', code: 'UPSTREAM_FAILED', message: '这一轮没接住，已写的内容都留着。' },
      ],
      continueEvents: [
        { type: 'seat_start', messageId: 'reply-1', seat: 1, sageId: 3 },
        ...deltaEvents(['问']),
        {
          type: 'seat_done',
          messageId: 'reply-1',
          status: 'cut',
          firstTextAt: '2026-12-02T10:00:00Z',
        },
        { type: 'error', code: 'UPSTREAM_FAILED', message: '这一轮没接住，已写的内容都留着。' },
      ],
      delayMs: 10,
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '发送' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));
    await userEvent.click(await screen.findByRole('button', { name: '重试' }));

    await waitFor(() =>
      expect(
        screen.getByText('已经写出来的部分都保留着。重试会从断的地方接着答。'),
      ).toBeVisible(),
    );
    expect(screen.getByRole('button', { name: '重试' })).toBeVisible();
    expect(screen.getByRole('button', { name: '就这样吧' })).toBeVisible();
    expect(document.querySelector('.ly-turn__body')?.textContent ?? '').toBe('你问');
  });
});