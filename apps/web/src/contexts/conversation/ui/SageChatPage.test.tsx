/* eslint-disable testing-library/no-node-access -- 流式正文按帧采样，没有稳定的可访问查询。 */
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createDirectoryPayload } from '../../../test/fixtures/catalog';
import { createStaticMePort } from '../../../test/mePort';
import { renderApp } from '../../../test/renderApp';
import { server } from '../../../test/server';
import type { MePort } from '../../account/app/me';
import type { Viewer } from '../../account/domain/viewer';
import type { TopUpPort } from '../../wallet/app/topup';
import {
  ConversationError,
  type ConversationPort,
  type ContinueRoundArguments,
  type MessagePageQuery,
  type StartRoundArguments,
} from '../app/conversation';
import type { Message, MessagePage } from '../domain/message';
import type { StreamEvent } from '../domain/streamEvent';

const directory = createDirectoryPayload();
const conversationId = 'conv-1';

const GUEST_VIEWER: Viewer = {
  authed: false,
  balanceFish: null,
  guestRemaining: 3,
  profileCompleted: false,
};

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
  readonly messages?: (query?: MessagePageQuery) => MessagePage | Promise<MessagePage>;
  readonly events?: readonly StreamEvent[];
  readonly continueEvents?: readonly StreamEvent[];
  readonly delayMs?: number;
  readonly onRound?: (arguments_: StartRoundArguments) => void;
  readonly onContinue?: (arguments_: ContinueRoundArguments) => void;
  readonly onEmit?: (event: StreamEvent) => void;
  readonly onOpen?: (sageId: number) => void;
  readonly onList?: (query?: MessagePageQuery) => void;
  readonly openError?: ConversationError;
  readonly roundError?: ConversationError;
  readonly mePort?: MePort;
  readonly topUpPort?: TopUpPort;
  readonly viewer?: Viewer;
};

function createFakePort(options: FakePortOptions): ConversationPort {
  return {
    openSingle(sageId: number) {
      options.onOpen?.(sageId);
      if (options.openError !== undefined) return Promise.reject(options.openError);
      return Promise.resolve({ conversationId, kind: 'single', seats: null, created: true });
    },
    openGroup() {
      if (options.openError !== undefined) return Promise.reject(options.openError);
      return Promise.resolve({ conversationId, kind: 'group', seats: null, created: true });
    },
    async listMessages(_conversationId, _signal, query) {
      options.onList?.(query);
      if (options.messages === undefined) return emptyPage();
      return options.messages(query);
    },
    async *startRound(arguments_: StartRoundArguments): AsyncIterable<StreamEvent> {
      options.onRound?.(arguments_);
      if (options.roundError !== undefined) throw options.roundError;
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

function sizedPage(from: number, count: number, hasMore: boolean): MessagePage {
  const items: Message[] = [];
  for (let index = 0; index < count; index += 1) {
    const seq = from + count - 1 - index;
    items.push({
      id: `m-${String(seq)}`,
      seq,
      role: 'user',
      sageId: null,
      content: `第${String(seq)}条`,
      status: 'done',
    });
  }
  return { items, nextBefore: hasMore ? from : null, hasMore };
}
function renderChat(options: FakePortOptions) {
  const port = createFakePort(options);
  const appOptions = {
    ...(options.mePort === undefined ? {} : { mePort: options.mePort }),
    ...(options.topUpPort === undefined ? {} : { topUpPort: options.topUpPort }),
    ...(options.viewer === undefined ? {} : { viewer: options.viewer }),
  };
  return renderApp(['/sages/3'], { conversationPort: port, ...appOptions });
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
    { type: 'round_settled', roundId: 'r1', status: 'settled', chargedCount: 0, balanceFish: null },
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

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一件事');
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

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '讲一半');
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

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '连点');
    const button = screen.getByRole('button', { name: '发送' });

    act(() => {
      button.click();
      button.click();
      button.click();
    });

    await waitFor(() => expect(rounds).toBe(1));
  });

  it('输入位声明 1000 字上限', async () => {
    renderChat({ messages: () => emptyPage() });

    const field = await screen.findByRole('textbox', { name: '说点什么' });
    expect(field).toHaveAttribute('maxlength', '1000');
  });

  it('断流后点重试，正文接在已写内容后面', async () => {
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
        ...deltaEvents(['问', '的是']),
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

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));
    await userEvent.click(await screen.findByRole('button', { name: '重试' }));

    await waitFor(() => {
      expect(document.querySelector('.ly-turn__body')?.textContent).toBe('你问的是');
    });
  });

  it('空输入只在原页提示，不发请求', async () => {
    let rounds = 0;
    renderChat({
      messages: () => emptyPage(),
      onRound: () => {
        rounds += 1;
      },
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '   ');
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
    expect(screen.queryByRole('textbox', { name: '说点什么' })).not.toBeInTheDocument();
  });

  it('历史取回失败时给断流同款行内说明，重试只重取历史', async () => {
    let openCalls = 0;
    let listCalls = 0;
    renderChat({
      onOpen: () => {
        openCalls += 1;
      },
      onList: () => {
        listCalls += 1;
      },
      messages: () => {
        if (listCalls === 1) throw new ConversationError('unavailable', '网络断了');
        return page([message('历史里的话', 'user', 'done')]);
      },
    });

    expect(await screen.findByText(/历史记录没取到/)).toBeVisible();
    expect(document.querySelector('.ly-turn.is-cut .ly-inline')).not.toBeNull();
    expect(screen.queryByText('你好。')).not.toBeInTheDocument();
    expect(openCalls).toBe(1);

    await userEvent.click(screen.getByRole('button', { name: '重试' }));

    expect(await screen.findByText('历史里的话')).toBeVisible();
    expect(openCalls).toBe(1);
    expect(listCalls).toBe(2);
  });

  it('滚到顶部附近取更早一页：保留滚动位置、无重复无跳过、没有更早后不再请求', async () => {
    const calls: (MessagePageQuery | undefined)[] = [];
    let releaseEarlier = () => {};
    const earlier = new Promise<void>((resolve) => {
      releaseEarlier = resolve;
    });
    renderChat({
      onList: (query) => {
        calls.push(query);
      },
      messages: async (query) => {
        if (query?.before === undefined) return sizedPage(31, 30, true);
        await earlier;
        return sizedPage(1, 30, false);
      },
    });

    expect(await screen.findByText('第60条')).toBeVisible();
    expect(screen.getByRole('button', { name: '看更早的' })).toBeVisible();

    const element = document.querySelector('.scroll') as HTMLElement;
    const rendered = () => document.querySelectorAll('.ly-thread .ly-mine').length;
    Object.defineProperty(element, 'scrollHeight', {
      configurable: true,
      get: () => 1000 + rendered() * 10,
    });
    const scrollTo = vi.fn();
    Object.defineProperty(element, 'scrollTo', { configurable: true, value: scrollTo });
    element.scrollTop = 20;

    fireEvent.scroll(element);

    expect(await screen.findByText('正在取更早的消息')).toBeVisible();
    expect(calls[0]?.before).toBeUndefined();
    expect(calls[0]?.limit).toBe(30);
    expect(calls[1]).toEqual({ before: 31, limit: 30 });

    releaseEarlier();

    expect(await screen.findByText('第1条')).toBeVisible();
    const texts = [...document.querySelectorAll('.ly-mine__bubble')].map(
      (node) => node.textContent,
    );
    expect(texts).toHaveLength(60);
    expect(new Set(texts).size).toBe(60);
    expect(texts[0]).toBe('第1条');
    expect(texts[59]).toBe('第60条');
    expect(scrollTo).toHaveBeenCalledWith({ top: 320 });
    expect(screen.queryByRole('button', { name: '看更早的' })).not.toBeInTheDocument();

    element.scrollTop = 0;
    fireEvent.scroll(element);
    await act(async () => {
      await delay(50);
    });
    expect(calls).toHaveLength(2);
  });

  it('「看更早的」按钮可直接取更早一页且不重复', async () => {
    const calls: (MessagePageQuery | undefined)[] = [];
    renderChat({
      onList: (query) => {
        calls.push(query);
      },
      messages: (query) =>
        query?.before === undefined ? sizedPage(31, 30, true) : sizedPage(1, 30, false),
    });

    expect(await screen.findByText('第60条')).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: '看更早的' }));

    expect(await screen.findByText('第1条')).toBeVisible();
    expect(calls).toHaveLength(2);
    expect(screen.getAllByText('第60条')).toHaveLength(1);
  });

  it('再次进入同一智者复用已取回的会话，切到别的智者再回来仍复用', async () => {
    const openedSages: number[] = [];
    renderChat({
      onOpen: (sageId) => {
        openedSages.push(sageId);
      },
      messages: () =>
        page([message('上次聊过的话', 'user', 'done'), message('上次的回答', 'sage', 'done')]),
    });

    expect(await screen.findByText('上次聊过的话')).toBeVisible();
    expect(openedSages).toEqual([3]);

    await userEvent.click(screen.getByRole('link', { name: '返回' }));
    const confucius = await screen.findAllByRole('link', { name: /孔子/ });
    await userEvent.click(confucius[0] as HTMLElement);

    expect(await screen.findByText('上次聊过的话')).toBeVisible();
    expect(await screen.findByText('上次的回答')).toBeVisible();
    expect(openedSages).toEqual([3]);
    expect(screen.queryByText('你好。')).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('link', { name: '返回' }));
    const socrates = await screen.findAllByRole('link', { name: /苏格拉底/ });
    await userEvent.click(socrates[0] as HTMLElement);
    await waitFor(() => expect(openedSages).toHaveLength(2));

    await userEvent.click(screen.getByRole('link', { name: '返回' }));
    const back = await screen.findAllByRole('link', { name: /孔子/ });
    await userEvent.click(back[0] as HTMLElement);

    expect(await screen.findByText('上次聊过的话')).toBeVisible();
    expect(openedSages).toEqual([3, 1]);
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

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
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

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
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
        {
          type: 'round_settled',
          roundId: 'r1',
          status: 'settled',
          chargedCount: 1,
          balanceFish: 9_960,
        },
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

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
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
      continueEvents: [
        {
          type: 'round_settled',
          roundId: 'r1',
          status: 'settled',
          chargedCount: 1,
          balanceFish: 9_960,
        },
      ],
      delayMs: 10,
      onContinue: (arguments_) => {
        continues.push(arguments_);
        accepted = true;
      },
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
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

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));
    await userEvent.click(await screen.findByRole('button', { name: '重试' }));

    await waitFor(() =>
      expect(screen.getByText('已经写出来的部分都保留着。重试会从断的地方接着答。')).toBeVisible(),
    );
    expect(screen.getByRole('button', { name: '重试' })).toBeVisible();
    expect(screen.getByRole('button', { name: '就这样吧' })).toBeVisible();
    expect(document.querySelector('.ly-turn__body')?.textContent ?? '').toBe('你问');
  });
});

describe('游客次数用尽', () => {
  it('弹单键窗，不把错误写进对话流，输入位仍可用', async () => {
    renderChat({
      messages: () => emptyPage(),
      roundError: new ConversationError('guest-exhausted', '免费体验用完了'),
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '第四问');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('免费体验用完了')).toBeVisible();
    const actions = within(dialog).getAllByRole('button');
    expect(actions).toHaveLength(1);
    expect(actions[0]).toHaveAccessibleName('去登录');
    expect(screen.queryByText('这一轮没接住，已写的内容都留着。')).not.toBeInTheDocument();
    expect(screen.queryByText('第四问')).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: '说点什么' })).toBeEnabled();
  });

  it('点去登录收起弹窗，输入位保持可用', async () => {
    renderChat({
      messages: () => emptyPage(),
      roundError: new ConversationError('guest-exhausted', '免费体验用完了'),
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '第四问');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));
    const dialog = await screen.findByRole('dialog');

    await userEvent.click(within(dialog).getByRole('button', { name: '去登录' }));

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: '说点什么' })).toBeEnabled();
  });
});

describe('资料浮层', () => {
  function uncompletedMePort() {
    return createStaticMePort({
      authed: true,
      balanceFish: 10_000,
      guestRemaining: null,
      profileCompleted: false,
    });
  }

  it('资料没填完时首次进入自动弹浮层，关掉后发送被拦回浮层且不产生请求', async () => {
    const rounds: StartRoundArguments[] = [];
    renderChat({
      mePort: uncompletedMePort(),
      onRound: (arguments_) => rounds.push(arguments_),
      events: [ackEvent(), ...deltaEvents(['你']), ...doneEvents('done')],
    });

    expect(await screen.findByRole('dialog', { name: '补全资料' })).toBeVisible();

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: '稍后再说' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();

    await user.type(
      await screen.findByRole('textbox', { name: '说点什么' }),
      '一个人怎样才算想清楚？',
    );
    await user.click(screen.getByRole('button', { name: '发送' }));

    expect(await screen.findByRole('dialog', { name: '补全资料' })).toBeVisible();
    expect(rounds).toHaveLength(0);
  });

  it('昵称空或没选标记时不能完成，填好保存后浮层消失并可发送', async () => {
    const rounds: StartRoundArguments[] = [];
    const mePort = uncompletedMePort();
    renderChat({
      mePort,
      onRound: (arguments_) => rounds.push(arguments_),
      events: [ackEvent(), ...deltaEvents(['你']), ...doneEvents('done')],
    });

    await screen.findByRole('dialog', { name: '补全资料' });
    const nickField = screen.getByRole('textbox', { name: '昵称' });
    expect(nickField).toHaveAttribute('maxLength', '12');

    const done = screen.getByRole('button', { name: '完成' });
    expect(done).toBeDisabled();

    const user = userEvent.setup();
    await user.type(nickField, '阿鱼');
    expect(done).toBeDisabled();

    await user.click(screen.getByRole('radio', { name: '灯' }));
    expect(done).toBeEnabled();
    await user.click(done);

    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(mePort.savedProfiles).toEqual([{ nick: '阿鱼', avatarMark: '灯' }]);

    await user.type(
      await screen.findByRole('textbox', { name: '说点什么' }),
      '一个人怎样才算想清楚？',
    );
    await user.click(screen.getByRole('button', { name: '发送' }));
    await waitFor(() => {
      expect(rounds).toHaveLength(1);
    });
  });

  it('资料齐全时不弹浮层', async () => {
    renderChat({ messages: () => emptyPage() });

    await screen.findByText('你好。');
    expect(screen.queryByRole('dialog', { name: '补全资料' })).not.toBeInTheDocument();
  });
});

describe('鱼元余额与按条计费', () => {
  function badgeText(): string {
    return document.querySelector('.ly-balance')?.textContent ?? '';
  }

  function lowBalanceMePort() {
    return createStaticMePort({
      authed: true,
      balanceFish: 20,
      guestRemaining: null,
      profileCompleted: true,
    });
  }

  it('余额不足一条时输入位转虚线并改成补额，不发请求', async () => {
    const rounds: StartRoundArguments[] = [];
    renderChat({
      mePort: lowBalanceMePort(),
      onRound: (arguments_) => rounds.push(arguments_),
    });

    expect(await screen.findByText('鱼元用完了，补额后可以继续')).toBeVisible();
    const topUp = screen.getByRole('button', { name: '补额' });
    expect(topUp).toBeVisible();
    expect(screen.queryByRole('textbox', { name: '说点什么' })).not.toBeInTheDocument();

    await userEvent.click(topUp);

    expect(rounds).toHaveLength(0);
  });

  it('点「补额」打开抽屉，兑换成功后输入位恢复', async () => {
    const mePort = lowBalanceMePort();
    const codes: string[] = [];
    const topUpPort: TopUpPort = {
      redeem(code) {
        codes.push(code);
        mePort.setViewer({
          authed: true,
          balanceFish: 59_960,
          guestRemaining: null,
          profileCompleted: true,
        });
        return Promise.resolve({ amountFish: 50_000, balanceFish: 59_960, kind: 'invite' });
      },
    };
    renderChat({ mePort, topUpPort });

    await userEvent.click(await screen.findByRole('button', { name: '补额' }));

    const drawer = await screen.findByRole('dialog');
    expect(
      within(drawer).getByText('补额走邀请码或兑换码，不设充值。一个码只能用一次。'),
    ).toBeVisible();
    expect(within(drawer).queryByText(/购买/)).not.toBeInTheDocument();

    await userEvent.type(within(drawer).getByRole('textbox', { name: '兑换码' }), 'invite-1');
    await userEvent.click(within(drawer).getByRole('button', { name: '兑换' }));

    expect(
      await screen.findByText('补额成功，入账 50,000 鱼元，当前余额 59,960 鱼元。'),
    ).toBeVisible();
    expect(codes).toEqual(['invite-1']);

    await userEvent.click(screen.getByRole('button', { name: '完成' }));

    await waitFor(() => expect(badgeText()).toContain('59,960'));
    expect(await screen.findByRole('textbox', { name: '说点什么' })).toBeVisible();
  });

  it('额度弹窗的「去补额」打开补额抽屉', async () => {
    renderChat({ roundError: new ConversationError('quota-insufficient', '鱼元余额不足') });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: '去补额' }));

    expect(screen.queryByText('鱼元余额不足')).not.toBeInTheDocument();
    const drawer = await screen.findByRole('dialog', { name: '补额' });
    expect(within(drawer).getByRole('textbox', { name: '兑换码' })).toBeVisible();
  });

  it('流式过程中余额不动，轮末只刷新一次', async () => {
    let balanceFish = 10_000;
    const reads: number[] = [];
    const mePort: MePort = {
      read() {
        reads.push(balanceFish);
        return Promise.resolve({
          authed: true,
          balanceFish,
          guestRemaining: null,
          profileCompleted: true,
        });
      },
      saveProfile() {
        return Promise.reject(new Error('不该写资料'));
      },
    };
    let release: (() => void) | null = null;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const port: ConversationPort = {
      openSingle: () =>
        Promise.resolve({ conversationId, kind: 'single', seats: null, created: true }),
      openGroup: () =>
        Promise.resolve({ conversationId, kind: 'group', seats: null, created: true }),
      listMessages: () => Promise.resolve(emptyPage()),
      async *startRound() {
        yield ackEvent();
        yield { type: 'delta', messageId: 'reply-1', text: '你' };
        // 服务端已经扣了一条，但界面要等轮末才刷新。
        balanceFish = 9_960;
        await gate;
        yield {
          type: 'seat_done',
          messageId: 'reply-1',
          status: 'done',
          firstTextAt: '2026-12-02T10:00:00Z',
        };
        yield {
          type: 'round_settled',
          roundId: 'r1',
          status: 'settled',
          chargedCount: 1,
          balanceFish: 9_960,
        };
      },
      continueRound(): AsyncIterable<StreamEvent> {
        throw new Error('不该续写');
      },
    };
    renderApp(['/sages/3'], { conversationPort: port, mePort });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));
    await waitFor(() => expect(screen.getByText('你')).toBeVisible());
    expect(badgeText()).toContain('10,000');
    expect(reads).toHaveLength(1);

    await act(async () => {
      release?.();
      await gate;
    });

    await waitFor(() => expect(badgeText()).toContain('9,960'));
    expect(reads).toHaveLength(2);
  });

  it('轮内余额不足时弹说明，收起后输入位转补额', async () => {
    const mePort = createStaticMePort();
    renderChat({
      mePort,
      events: [
        ackEvent(),
        { type: 'seat_done', messageId: 'reply-1', status: 'cut', firstTextAt: null },
        {
          type: 'round_settled',
          roundId: 'r1',
          status: 'halted',
          chargedCount: 0,
          balanceFish: 20,
        },
      ],
      onEmit: (event) => {
        if (event.type === 'round_settled') {
          mePort.setViewer({
            authed: true,
            balanceFish: 20,
            guestRemaining: null,
            profileCompleted: true,
          });
        }
      },
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('鱼元余额不足')).toBeVisible();
    expect(
      within(dialog).getByText(
        '这一轮已经停下，上面写出来的内容不会丢。用邀请码或兑换码补额后可以接着聊。',
      ),
    ).toBeVisible();
    expect(within(dialog).getByRole('button', { name: '去补额' })).toBeVisible();
    expect(screen.queryByText('这一轮没接住，已写的内容都留着。')).not.toBeInTheDocument();

    await userEvent.click(within(dialog).getByRole('button', { name: '我知道了' }));

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(await screen.findByRole('button', { name: '补额' })).toBeVisible();
  });

  it('另一处先花掉余额时开轮被拒，弹说明且不写断流文案', async () => {
    renderChat({ roundError: new ConversationError('quota-insufficient', '鱼元余额不足') });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('鱼元余额不足')).toBeVisible();
    expect(screen.queryByText('这一轮没接住，已写的内容都留着。')).not.toBeInTheDocument();
    expect(screen.queryByText('问一句')).not.toBeInTheDocument();
  });
});

describe('ack 后断流：失败位不随 idleState 消失', () => {
  it('流内 error 且没有任何座位事件时，失败与用户的话都留在页面上，只给结束出口', async () => {
    const continues: ContinueRoundArguments[] = [];
    renderChat({
      messages: () => emptyPage(),
      events: [
        ackEvent(),
        { type: 'error', code: 'UPSTREAM_FAILED', message: '这一轮没接住，已写的内容都留着。' },
      ],
      delayMs: 10,
      onContinue: (arguments_) => continues.push(arguments_),
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    expect(await screen.findByText('这一轮没有写出正文。')).toBeVisible();
    expect(screen.getByText('问一句')).toBeVisible();
    expect(screen.getByRole('button', { name: '就这样吧' })).toBeVisible();
    // 没有可续写的正文，不给重试这个空出口。
    expect(screen.queryByRole('button', { name: '重试' })).not.toBeInTheDocument();
    // 发送键恢复，服务端停在暂停态也不耽误下一轮。
    expect(screen.getByRole('button', { name: '发送' })).toBeVisible();

    await userEvent.click(screen.getByRole('button', { name: '就这样吧' }));

    await waitFor(() => expect(continues).toHaveLength(1));
    expect(continues[0]).toMatchObject({ roundId: 'r1', action: 'next' });
    await waitFor(() => expect(screen.queryByText('这一轮没有写出正文。')).not.toBeInTheDocument());
  });

  it('ack 后事件流直接结束也留失败位，不当作没发生过', async () => {
    renderChat({
      messages: () => emptyPage(),
      events: [ackEvent()],
      delayMs: 10,
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    expect(await screen.findByText('这一轮没有写出正文。')).toBeVisible();
    expect(screen.getByText('问一句')).toBeVisible();
    expect(screen.getByRole('button', { name: '就这样吧' })).toBeVisible();
  });
});

describe('游客提醒条', () => {
  it('私聊顶部写明剩余次数并可登录，输入位与提醒条文案按附录 B', async () => {
    renderChat({ messages: () => emptyPage(), viewer: GUEST_VIEWER });

    expect(await screen.findByText('还剩 3 次免费对话。登录后这些对话留在账号里')).toBeVisible();
    expect(screen.getByRole('button', { name: '登录' })).toBeVisible();

    const field = await screen.findByRole('textbox', { name: '还剩 3 次，问点要紧的' });
    expect(field).toHaveAttribute('placeholder', '还剩 3 次，问点要紧的');
    // 发送按钮仍叫「发送」：输入框与按钮不同名。
    expect(screen.getByRole('button', { name: '发送' })).toBeVisible();
  });
});
