/* eslint-disable testing-library/no-node-access -- 流式状态按帧采样，没有稳定的可访问查询。 */
import { act, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { createDirectoryPayload } from '../../../test/fixtures/catalog';
import { createStaticMePort } from '../../../test/mePort';
import { renderApp } from '../../../test/renderApp';
import { server } from '../../../test/server';
import {
  ConversationError,
  type ConversationPort,
  type StartRoundArguments,
} from '../app/conversation';
import type { Message, MessagePage } from '../domain/message';
import type { StreamEvent } from '../domain/streamEvent';

const directory = createDirectoryPayload();
const topic = '一个人怎样才算真的把一件事想清楚了？';

function emptyPage(): MessagePage {
  return { items: [], nextBefore: null, hasMore: false };
}

function page(items: readonly Message[]): MessagePage {
  return { items, nextBefore: null, hasMore: false };
}

function delay(milliseconds: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, milliseconds);
  });
}

function seatsEvent(ids: readonly number[]): StreamEvent {
  return { type: 'seats', seats: ids.map((sageId, index) => ({ seat: index + 1, sageId })) };
}

function seatStart(seat: number, sageId: number): StreamEvent {
  return { type: 'seat_start', seat, sageId, messageId: `m${String(seat)}` };
}

function seatDelta(seat: number, text: string): StreamEvent {
  return { type: 'delta', messageId: `m${String(seat)}`, text };
}

function seatDone(seat: number): StreamEvent {
  return {
    type: 'seat_done',
    messageId: `m${String(seat)}`,
    status: 'done',
    firstTextAt: '2026-12-02T10:00:00Z',
  };
}

function settledEvent(): StreamEvent {
  return { type: 'round_settled', roundId: 'r1', status: 'settled', chargedCount: 0 };
}

type FakeOptions = {
  readonly conversationId: string;
  readonly messages: () => MessagePage;
  readonly events?: readonly StreamEvent[];
  readonly delayMs?: number;
  readonly startError?: ConversationError;
  readonly onRound?: (arguments_: StartRoundArguments) => void;
};

function createFakePort(options: FakeOptions): { port: ConversationPort; rounds: () => number } {
  let rounds = 0;
  const port: ConversationPort = {
    openSingle() {
      throw new Error('不该走私聊');
    },
    openGroup() {
      return Promise.resolve({ conversationId: options.conversationId, kind: 'group', seats: null, created: true });
    },
    listMessages() {
      return Promise.resolve(options.messages());
    },
    async *startRound(arguments_: StartRoundArguments): AsyncIterable<StreamEvent> {
      rounds += 1;
      options.onRound?.(arguments_);
      if (options.startError !== undefined) throw options.startError;
      for (const event of options.events ?? []) {
        await delay(options.delayMs ?? 0);
        if (arguments_.signal.aborted) return;
        yield event;
      }
    },
    continueRound(): AsyncIterable<StreamEvent> {
      throw new Error('不该续写');
    },
  };
  return { port, rounds: () => rounds };
}

function renderGroup(options: FakeOptions) {
  const fake = createFakePort(options);
  renderApp(['/group/new'], { conversationPort: fake.port });
  return fake;
}

async function submitTopic(): Promise<void> {
  await userEvent.type(await screen.findByRole('textbox', { name: '先写一句你想聊的话题' }), topic);
  await userEvent.click(screen.getByRole('button', { name: '开一场' }));
}

beforeEach(() => {
  server.use(http.get('*/api/v1/sages', () => HttpResponse.json(directory)));
});

describe('群聊页', () => {
  it('匹配中只显示阵容占位与正在匹配，任何时刻不出现 0 位', async () => {
    let answered = false;
    const { rounds } = renderGroup({
      conversationId: 'group-one',
      messages: () =>
        answered
          ? page([
              { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
              { id: 'm1', seq: 2, role: 'sage', sageId: 3, content: '孔子说', status: 'done' },
            ])
          : emptyPage(),
      events: [seatsEvent([3]), seatStart(1, 3), seatDelta(1, '孔子说'), seatDone(1), settledEvent()],
      delayMs: 25,
      onRound: () => {
        answered = true;
      },
    });

    await submitTopic();

    expect(await screen.findByText('正在按话题匹配阵容')).toBeVisible();
    expect(document.querySelector('.ly-roster__count')).toBeNull();
    expect(screen.queryByText(/0 位/)).toBeNull();

    await waitFor(() => expect(document.querySelector('.ly-roster__count')).not.toBeNull());
    expect(document.querySelector('.ly-roster__count')?.textContent).toBe('阵容 1 位');
    expect(rounds()).toBe(1);
  });

  it('定下阵容后按座位逐位应答，同一时刻至多一处正在说，结束后阵容仍在', async () => {
    const ids = [3, 4, 1];
    const answers = ['孔子说', '老子说', '苏格拉底说'];
    let answered = false;
    const events: StreamEvent[] = [seatsEvent(ids)];
    ids.forEach((sageId, index) => {
      events.push(seatStart(index + 1, sageId), seatDelta(index + 1, answers[index] ?? ''), seatDone(index + 1));
    });
    events.push(settledEvent());

    const { rounds } = renderGroup({
      conversationId: 'group-three',
      messages: () =>
        answered
          ? page([
              { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
              ...ids.map((sageId, index) => ({
                id: `m${String(index + 1)}`,
                seq: index + 2,
                role: 'sage' as const,
                sageId,
                content: answers[index] ?? '',
                status: 'done' as const,
              })),
            ])
          : emptyPage(),
      events,
      delayMs: 25,
      onRound: () => {
        answered = true;
      },
    });

    await submitTopic();

    expect(await screen.findByText('正在按话题匹配阵容')).toBeVisible();
    await waitFor(() =>
      expect(document.querySelector('.ly-roster__count')?.textContent).toBe('阵容 3 位'),
    );
    expect(await screen.findByText('孔子')).toBeVisible();
    expect(screen.getByText('老子')).toBeVisible();
    expect(screen.getByText('苏格拉底')).toBeVisible();
    expect(screen.queryByText(/0 位/)).toBeNull();

    let maxSpeaking = 0;
    let sawSpeaking = false;
    for (let index = 0; index < 120; index += 1) {
      const speaking = document.querySelectorAll('.ly-turn.is-speaking').length;
      maxSpeaking = Math.max(maxSpeaking, speaking);
      if (speaking > 0) sawSpeaking = true;
      if (screen.queryByText('苏格拉底说') !== null && screen.queryByText('孔子说') !== null) break;
      await act(async () => {
        await delay(10);
      });
    }
    expect(sawSpeaking).toBe(true);
    expect(maxSpeaking).toBe(1);

    await waitFor(() => expect(screen.queryByText('正在说')).toBeNull());
    expect(await screen.findByText('孔子说')).toBeVisible();
    expect(screen.getByText('老子说')).toBeVisible();
    expect(screen.getByText('苏格拉底说')).toBeVisible();
    expect(document.querySelector('.ly-roster__count')?.textContent).toBe('阵容 3 位');
    expect(rounds()).toBe(1);
  });

  it('匹配不到时显示失败说明与重试，不落库该轮且可重新提交', async () => {
    const { rounds } = renderGroup({
      conversationId: 'group-empty',
      messages: () => emptyPage(),
      startError: new ConversationError('match-empty', '这一批没有可论见的智者'),
    });

    await submitTopic();

    expect(await screen.findByText('这一批没有可论见的智者')).toBeVisible();
    expect(screen.getByRole('button', { name: '重试' })).toBeVisible();
    expect(screen.queryByText(/0 位/)).toBeNull();
    expect(document.querySelector('.ly-roster__count')).toBeNull();
    expect(rounds()).toBe(1);

    await userEvent.click(screen.getByRole('button', { name: '重试' }));

    await waitFor(() => expect(rounds()).toBe(2));
    expect(await screen.findByText('这一批没有可论见的智者')).toBeVisible();
  });
});

describe('开桌前的资料门槛', () => {
  it('资料没填完时点开一场只弹资料浮层，补完资料再开一轮', async () => {
    const started: StartRoundArguments[] = [];
    const fake = createFakePort({
      conversationId: 'group-profile',
      messages: () => emptyPage(),
      events: [seatsEvent([3, 4, 1]), seatStart(1, 3), seatDelta(1, '答'), seatDone(1)],
      onRound: (arguments_) => started.push(arguments_),
    });
    renderApp(['/group/new'], {
      conversationPort: fake.port,
      mePort: createStaticMePort({
        authed: true,
        balanceFish: 10_000,
        guestRemaining: null,
        profileCompleted: false,
      }),
    });

    expect(await screen.findByRole('dialog', { name: '补全资料' })).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: '稍后再说' }));

    await userEvent.type(
      screen.getByRole('textbox', { name: '先写一句你想聊的话题' }),
      topic,
    );
    await userEvent.click(screen.getByRole('button', { name: '开一场' }));

    expect(await screen.findByRole('dialog', { name: '补全资料' })).toBeVisible();
    expect(fake.rounds()).toBe(0);

    await userEvent.type(screen.getByRole('textbox', { name: '昵称' }), '阿论');
    const firstMark = screen.getAllByRole('radio')[0];
    if (firstMark === undefined) throw new Error('资料浮层里没有可选标记');
    await userEvent.click(firstMark);
    await userEvent.click(screen.getByRole('button', { name: '完成' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await userEvent.click(screen.getByRole('button', { name: '开一场' }));

    await waitFor(() => expect(fake.rounds()).toBe(1));
    expect(started[0]?.input).toBe(topic);
  });
});
