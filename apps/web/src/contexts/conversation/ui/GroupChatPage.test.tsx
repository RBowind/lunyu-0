/* eslint-disable testing-library/no-node-access -- 流式状态按帧采样，没有稳定的可访问查询。 */
import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { createDirectoryPayload } from '../../../test/fixtures/catalog';
import type { MePort } from '../../account/app/me';
import type { Viewer } from '../../account/domain/viewer';
import type { TopUpPort } from '../../wallet/app/topup';
import { createStaticMePort } from '../../../test/mePort';
import { renderApp } from '../../../test/renderApp';
import { server } from '../../../test/server';
import {
  ConversationError,
  type ContinueRoundArguments,
  type ConversationPort,
  type StartRoundArguments,
} from '../app/conversation';
import type { Message, MessagePage } from '../domain/message';
import type { StreamEvent } from '../domain/streamEvent';

const directory = createDirectoryPayload();
const topic = '一个人怎样才算真的把一件事想清楚了？';
const GROUP_IDS: readonly number[] = [3, 4, 1, 6, 15, 2, 5, 55];
const GROUP_NAMES: readonly string[] = GROUP_IDS.map(
  (id) => directory.items.find((item) => item.id === id)?.name ?? '',
);
const GROUP_ANSWERS = GROUP_NAMES.map((name) => `${name}说`);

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

function delay(milliseconds: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, milliseconds);
  });
}

function ackEvent(roundId = 'r1'): StreamEvent {
  return { type: 'ack', roundId, seq: 1, userMessageId: 'u1' };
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

function seatCut(seat: number): StreamEvent {
  return {
    type: 'seat_done',
    messageId: `m${String(seat)}`,
    status: 'cut',
    firstTextAt: '2026-12-02T10:00:00Z',
  };
}

function settledEvent(): StreamEvent {
  return {
    type: 'round_settled',
    roundId: 'r1',
    status: 'settled',
    chargedCount: 0,
    balanceFish: null,
  };
}

type FakeOptions = {
  readonly conversationId: string;
  readonly messages: () => MessagePage;
  readonly events?: readonly StreamEvent[];
  readonly delayMs?: number;
  readonly startError?: ConversationError;
  readonly continueEvents?: readonly StreamEvent[];
  readonly onRound?: (arguments_: StartRoundArguments) => void;
  readonly onContinue?: (arguments_: ContinueRoundArguments) => void;
  readonly onEmit?: (event: StreamEvent) => void;
  readonly mePort?: MePort;
  readonly topUpPort?: TopUpPort;
  readonly viewer?: Viewer;
};

function createFakePort(options: FakeOptions): {
  port: ConversationPort;
  rounds: () => number;
  continues: () => readonly ContinueRoundArguments[];
} {
  let rounds = 0;
  const continues: ContinueRoundArguments[] = [];
  const port: ConversationPort = {
    openSingle() {
      throw new Error('不该走私聊');
    },
    openGroup() {
      return Promise.resolve({
        conversationId: options.conversationId,
        kind: 'group',
        seats: null,
        created: true,
      });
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
        options.onEmit?.(event);
        yield event;
      }
    },
    async *continueRound(arguments_: ContinueRoundArguments): AsyncIterable<StreamEvent> {
      continues.push(arguments_);
      options.onContinue?.(arguments_);
      for (const event of options.continueEvents ?? []) {
        await delay(options.delayMs ?? 0);
        if (arguments_.signal.aborted) return;
        yield event;
      }
    },
  };
  return { port, rounds: () => rounds, continues: () => continues };
}

// 受控端口：测试自己按事件推进，用来核对每位座位在每一刻的标签。
function createControlledPort(options: {
  readonly conversationId: string;
  readonly messages: () => MessagePage;
}): {
  readonly port: ConversationPort;
  readonly push: (event: StreamEvent) => void;
  readonly close: () => void;
} {
  const buffered: StreamEvent[] = [];
  let closed = false;
  let notify: (() => void) | null = null;

  const wake = (): void => {
    const resume = notify;
    notify = null;
    resume?.();
  };

  const port: ConversationPort = {
    openSingle() {
      throw new Error('不该走私聊');
    },
    openGroup() {
      return Promise.resolve({
        conversationId: options.conversationId,
        kind: 'group',
        seats: null,
        created: true,
      });
    },
    listMessages() {
      return Promise.resolve(options.messages());
    },
    async *startRound(): AsyncIterable<StreamEvent> {
      for (;;) {
        const next = buffered.shift();
        if (next !== undefined) {
          yield next;
          continue;
        }
        if (closed) return;
        await new Promise<void>((resolve) => {
          notify = resolve;
        });
      }
    },
    continueRound() {
      throw new Error('不该续写');
    },
  };

  return {
    port,
    push(event) {
      buffered.push(event);
      wake();
    },
    close() {
      closed = true;
      wake();
    },
  };
}

function appOptionsOf(options: FakeOptions) {
  return {
    ...(options.mePort === undefined ? {} : { mePort: options.mePort }),
    ...(options.topUpPort === undefined ? {} : { topUpPort: options.topUpPort }),
    ...(options.viewer === undefined ? {} : { viewer: options.viewer }),
  };
}

function renderGroup(options: FakeOptions) {
  const fake = createFakePort(options);
  renderApp(['/group/new'], { conversationPort: fake.port, ...appOptionsOf(options) });
  return fake;
}

function renderExistingGroup(options: FakeOptions) {
  const fake = createFakePort(options);
  renderApp(['/group/group-three'], { conversationPort: fake.port, ...appOptionsOf(options) });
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
    const events: StreamEvent[] = [seatsEvent(GROUP_IDS)];
    GROUP_IDS.forEach((sageId, index) => {
      events.push(
        seatStart(index + 1, sageId),
        seatDelta(index + 1, GROUP_ANSWERS[index] ?? ''),
        seatDone(index + 1),
      );
    });
    events.push(settledEvent());
    const { rounds } = renderGroup({
      conversationId: 'group-eight',
      messages: () =>
        answered
          ? page([
              { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
              ...GROUP_IDS.map((sageId, index) => ({
                id: `m${String(index + 1)}`,
                seq: index + 2,
                role: 'sage' as const,
                sageId,
                content: GROUP_ANSWERS[index] ?? '',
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
    expect(document.querySelector('.ly-roster__count')).toBeNull();
    expect(screen.queryByText(/0 位/)).toBeNull();

    await waitFor(() => expect(document.querySelector('.ly-roster__count')).not.toBeNull());
    expect(document.querySelector('.ly-roster__count')?.textContent).toBe('阵容 8 位');
    expect(document.querySelectorAll('.ly-roster__stack img')).toHaveLength(8);
    expect(document.querySelector('.ly-roster__source')?.textContent).toBe(
      '九个海域中，八海各一位',
    );
    expect(rounds()).toBe(1);
  });

  it('定下阵容后按座位逐位应答，同一时刻至多一处正在说，结束后阵容仍在', async () => {
    const ids = GROUP_IDS;
    const answers = GROUP_ANSWERS;
    let answered = false;
    const events: StreamEvent[] = [seatsEvent(ids)];
    ids.forEach((sageId, index) => {
      events.push(
        seatStart(index + 1, sageId),
        seatDelta(index + 1, answers[index] ?? ''),
        seatDone(index + 1),
      );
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
      expect(document.querySelector('.ly-roster__count')?.textContent).toBe('阵容 8 位'),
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
      if (screen.queryByText(GROUP_ANSWERS.at(-1) ?? '') !== null) break;
      await act(async () => {
        await delay(10);
      });
    }
    expect(sawSpeaking).toBe(true);
    expect(maxSpeaking).toBe(1);

    await waitFor(() => expect(screen.queryByText('正在说')).toBeNull());
    for (const answer of GROUP_ANSWERS) {
      expect(await screen.findByText(answer)).toBeVisible();
    }
    expect(document.querySelector('.ly-roster__count')?.textContent).toBe('阵容 8 位');
    expect(document.querySelectorAll('.ly-roster__stack img')).toHaveLength(8);
    expect(rounds()).toBe(1);
  });

  it('轮到谁只有谁正在说，其余座位思考中，说完自动接替下一位', async () => {
    const ids = GROUP_IDS;
    const answers = GROUP_ANSWERS;
    let answered = false;
    let balanceFish = 10_000;
    let reads = 0;
    const mePort: MePort = {
      read() {
        reads += 1;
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
    const controlled = createControlledPort({
      conversationId: 'group-step',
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
    });
    renderApp(['/group/new'], { conversationPort: controlled.port, mePort });

    await submitTopic();
    expect(await screen.findByText('正在按话题匹配阵容')).toBeVisible();
    await waitFor(() => expect(reads).toBe(1));

    const emit = async (...events: StreamEvent[]): Promise<void> => {
      await act(async () => {
        for (const event of events) controlled.push(event);
        await delay(0);
      });
    };

    await emit(seatsEvent(ids));
    await waitFor(() => expect(document.querySelectorAll('.ly-turn')).toHaveLength(8));
    // 开轮后还没轮到任何一位：八位都想着一句话。
    expect(screen.getAllByText('思考中')).toHaveLength(8);
    expect(screen.queryByText('正在说')).toBeNull();

    await emit(seatStart(1, 3));
    expect(screen.getAllByText('正在说')).toHaveLength(1);
    expect(screen.getByText('正在说').closest('.ly-turn')).toHaveTextContent('孔子');
    expect(screen.getAllByText('思考中')).toHaveLength(7);

    await emit(seatDelta(1, answers[0] ?? ''));
    expect(screen.getByText('孔子说')).toBeVisible();

    await emit(seatDone(1));
    expect(screen.queryByText('正在说')).toBeNull();

    await emit(seatStart(2, 4));
    expect(screen.getAllByText('正在说')).toHaveLength(1);
    expect(screen.getByText('正在说').closest('.ly-turn')).toHaveTextContent('老子');
    expect(screen.getAllByText('思考中')).toHaveLength(6);

    balanceFish = 10_000 - 40 * ids.length;
    answered = true;
    const rest: StreamEvent[] = [];
    for (let seat = 2; seat <= ids.length; seat += 1) {
      if (seat > 2) rest.push(seatStart(seat, ids[seat - 1] ?? 0));
      rest.push(seatDelta(seat, answers[seat - 1] ?? ''), seatDone(seat));
    }
    rest.push(settledEvent());
    await emit(...rest);
    await act(async () => {
      controlled.close();
      await delay(200);
    });

    expect(await screen.findByText(GROUP_ANSWERS.at(-1) ?? '')).toBeVisible();
    expect(screen.queryByText('正在说')).toBeNull();
    expect(screen.queryByText('思考中')).toBeNull();
    // 轮末余额只刷一次：八位各扣 40，界面一次到位。
    expect(reads).toBe(2);
    expect(document.querySelector('.ly-balance')?.textContent).toBe('9,680鱼元');
  }, 20_000);

  it('流式期间输入位只有停止键，没有发送与点名', async () => {
    const controlled = createControlledPort({
      conversationId: 'group-stop',
      messages: () =>
        page([{ id: 'm1', seq: 1, role: 'sage', sageId: 3, content: '孔子说', status: 'done' }]),
    });
    renderApp(['/group/group-stop'], { conversationPort: controlled.port });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '再问一句');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    expect(await screen.findByRole('button', { name: '停止' })).toBeVisible();
    expect(screen.queryByRole('button', { name: '发送' })).toBeNull();
    expect(screen.queryByRole('button', { name: '点名一位智者' })).toBeNull();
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
      events: [seatsEvent(GROUP_IDS), seatStart(1, 3), seatDelta(1, '答'), seatDone(1)],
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

    await userEvent.type(screen.getByRole('textbox', { name: '先写一句你想聊的话题' }), topic);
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

describe('鱼元的圆桌', () => {
  const answered = (): MessagePage =>
    page([
      { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
      ...GROUP_IDS.map((sageId, index) => ({
        id: `m${String(index + 1)}`,
        seq: index + 2,
        role: 'sage' as const,
        sageId,
        content: GROUP_ANSWERS[index] ?? '',
        status: 'done' as const,
      })),
    ]);

  it('余额不足一条时输入位转虚线并改成补额，不开桌', async () => {
    const { rounds } = renderExistingGroup({
      conversationId: 'group-three',
      messages: answered,
      mePort: createStaticMePort({
        authed: true,
        balanceFish: 20,
        guestRemaining: null,
        profileCompleted: true,
      }),
    });

    expect(await screen.findByText('鱼元用完了，补额后可以继续')).toBeVisible();
    expect(screen.getByRole('button', { name: '补额' })).toBeVisible();
    expect(screen.queryByRole('textbox', { name: '说点什么' })).not.toBeInTheDocument();
    expect(rounds()).toBe(0);
  });

  it('点「补额」打开抽屉，兑换成功后余额立即更新', async () => {
    const mePort = createStaticMePort({
      authed: true,
      balanceFish: 20,
      guestRemaining: null,
      profileCompleted: true,
    });
    const topUpPort: TopUpPort = {
      redeem() {
        mePort.setViewer({
          authed: true,
          balanceFish: 59_960,
          guestRemaining: null,
          profileCompleted: true,
        });
        return Promise.resolve({ amountFish: 50_000, balanceFish: 59_960, kind: 'invite' });
      },
    };
    renderExistingGroup({
      conversationId: 'group-three',
      messages: answered,
      mePort,
      topUpPort,
    });

    await userEvent.click(await screen.findByRole('button', { name: '补额' }));

    const drawer = await screen.findByRole('dialog');
    await userEvent.type(within(drawer).getByRole('textbox', { name: '兑换码' }), 'invite-1');
    await userEvent.click(within(drawer).getByRole('button', { name: '兑换' }));

    await userEvent.click(await screen.findByRole('button', { name: '完成' }));

    await waitFor(() => expect(screen.getByText('59,960')).toBeVisible());
    expect(
      screen.queryByRole('button', { name: /鱼元用完了，补额后可以继续/ }),
    ).not.toBeInTheDocument();
  });

  it('某位首字时余额不足：弹说明浮层，余下座位不再生成', async () => {
    let balanceFish = 40;
    let started = false;
    const mePort: MePort = {
      read() {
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
    const { rounds } = renderGroup({
      conversationId: 'group-quota',
      messages: () =>
        started
          ? page([
              { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
              { id: 'm1', seq: 2, role: 'sage', sageId: 3, content: '孔子说', status: 'done' },
            ])
          : emptyPage(),
      events: [
        seatsEvent(GROUP_IDS),
        seatStart(1, 3),
        seatDelta(1, '孔子说'),
        seatDone(1),
        seatStart(2, 4),
        { type: 'seat_done', messageId: 'm2', status: 'cut', firstTextAt: null },
        { type: 'round_settled', roundId: 'r1', status: 'halted', chargedCount: 1, balanceFish: 0 },
      ],
      onRound: () => {
        started = true;
      },
      onEmit: (event) => {
        if (event.type === 'round_settled') balanceFish = 0;
      },
      mePort,
    });

    await submitTopic();

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('鱼元余额不足')).toBeVisible();
    expect(
      within(dialog).getByText(
        '这轮到此为止，上面两位说过的话都留着。补额后可以开新的圆桌，或把这局接着开完。',
      ),
    ).toBeVisible();
    expect(within(dialog).getByRole('button', { name: '去补额' })).toBeVisible();
    expect(screen.queryByText('这一轮没接住，已写的内容都留着。')).not.toBeInTheDocument();
    expect(rounds()).toBe(1);

    await userEvent.click(within(dialog).getByRole('button', { name: '我知道了' }));

    expect(await screen.findByRole('button', { name: '补额' })).toBeVisible();
  });

  it('余额耗尽停下时，已经写出来的内容仍留在页面上', async () => {
    let started = false;
    const mePort: MePort = {
      read() {
        return Promise.resolve({
          authed: true,
          balanceFish: 40,
          guestRemaining: null,
          profileCompleted: true,
        });
      },
      saveProfile() {
        return Promise.reject(new Error('不该写资料'));
      },
    };
    renderGroup({
      conversationId: 'group-quota-keep',
      messages: () =>
        started
          ? page([
              { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
              { id: 'm1', seq: 2, role: 'sage', sageId: 3, content: '孔子说', status: 'done' },
            ])
          : emptyPage(),
      events: [
        seatsEvent(GROUP_IDS),
        seatStart(1, 3),
        seatDelta(1, '孔子说'),
        seatDone(1),
        seatStart(2, 4),
        { type: 'seat_done', messageId: 'm2', status: 'cut', firstTextAt: null },
        { type: 'round_settled', roundId: 'r1', status: 'halted', chargedCount: 1, balanceFish: 0 },
      ],
      onRound: () => {
        started = true;
      },
      mePort,
    });

    await submitTopic();

    await screen.findByRole('dialog');
    expect(screen.getByText('孔子说')).toBeVisible();
  });
});

describe('轮后的追问与点名', () => {
  const followupTopic = '那要怎样才算想清楚？';
  const roster: readonly number[] = GROUP_IDS;

  const settledMessages = (): MessagePage =>
    page([
      { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
      ...GROUP_IDS.map((sageId, index) => ({
        id: `m${String(index + 1)}`,
        seq: index + 2,
        role: 'sage' as const,
        sageId,
        content: GROUP_ANSWERS[index] ?? '',
        status: 'done' as const,
      })),
    ]);

  function laterMessages(items: readonly { sageId: number; content: string }[]): MessagePage {
    const base = settledMessages();
    return page([
      ...base.items,
      ...items.map((item, index) => ({
        id: `n${String(index + 1)}`,
        seq: base.items.length + 1 + index,
        role: 'sage' as const,
        sageId: item.sageId,
        content: item.content,
        status: 'done' as const,
      })),
    ]);
  }

  it('轮结清后追问沿用原阵容，八位各答一次并在轮末刷新余额', async () => {
    const started: StartRoundArguments[] = [];
    const answers = GROUP_NAMES.map((name) => `${name}答`);
    let answered = false;
    let balanceFish = 10_000;
    let reads = 0;
    const mePort: MePort = {
      read() {
        reads += 1;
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
    const events: StreamEvent[] = [];
    roster.forEach((sageId, index) => {
      events.push(
        seatStart(index + 1, sageId),
        seatDelta(index + 1, answers[index] ?? ''),
        seatDone(index + 1),
      );
    });
    events.push({
      type: 'round_settled',
      roundId: 'r2',
      status: 'settled',
      chargedCount: 8,
      balanceFish: 9_680,
    });

    const fake = createFakePort({
      conversationId: 'group-three',
      messages: () =>
        answered
          ? laterMessages(
              roster.map((sageId, index) => ({ sageId, content: answers[index] ?? '' })),
            )
          : settledMessages(),
      events,
      delayMs: 10,
      onRound: (arguments_) => {
        started.push(arguments_);
      },
      onEmit: (event) => {
        if (event.type === 'round_settled') {
          answered = true;
          balanceFish = 9_680;
        }
      },
      mePort,
    });
    renderApp(['/group/group-three'], { conversationPort: fake.port, mePort });

    expect(await screen.findByRole('textbox', { name: '说点什么' })).toBeVisible();
    expect(screen.getByRole('button', { name: '点名一位智者' })).toBeVisible();

    await userEvent.type(screen.getByRole('textbox', { name: '说点什么' }), followupTopic);
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    await waitFor(() => expect(fake.rounds()).toBe(1));
    expect(started[0]?.trigger).toBe('followup');
    expect(started[0]?.mentionSageId).toBeUndefined();
    expect(started[0]?.input).toBe(followupTopic);

    // 追问不再发 seats 事件，界面照原阵容摆出八位并逐位落笔。
    for (const answer of answers) {
      expect(await screen.findByText(answer)).toBeVisible();
    }
    expect(document.querySelector('.ly-roster__count')?.textContent).toBe('阵容 8 位');

    // 轮末一口气刷新余额：八位各扣 40。
    await waitFor(() =>
      expect(document.querySelector('.ly-balance')?.textContent).toBe('9,680鱼元'),
    );
    expect(reads).toBe(2);
  });

  it('点名浮层只列当轮阵容，只有被点者答一条', async () => {
    const started: StartRoundArguments[] = [];
    let answered = false;
    const fake = createFakePort({
      conversationId: 'group-three',
      messages: () =>
        answered ? laterMessages([{ sageId: 4, content: '老子答' }]) : settledMessages(),
      events: [
        seatStart(2, 4),
        seatDelta(2, '老子答'),
        seatDone(2),
        {
          type: 'round_settled',
          roundId: 'r2',
          status: 'settled',
          chargedCount: 1,
          balanceFish: 9_960,
        },
      ],
      delayMs: 10,
      onRound: (arguments_) => {
        started.push(arguments_);
      },
      onEmit: (event) => {
        if (event.type === 'round_settled') answered = true;
      },
    });
    renderApp(['/group/group-three'], { conversationPort: fake.port });

    await userEvent.click(await screen.findByRole('button', { name: '点名一位智者' }));

    const sheet = await screen.findByRole('dialog', { name: '点名一位智者' });
    for (const name of GROUP_NAMES) {
      expect(within(sheet).getByRole('button', { name })).toBeVisible();
    }
    expect(within(sheet).getAllByRole('button')).toHaveLength(9);
    expect(within(sheet).queryByRole('button', { name: '悉达多-乔达摩' })).toBeNull();

    await userEvent.click(within(sheet).getByRole('button', { name: '老子' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(screen.getByText('@老子')).toBeVisible();

    await userEvent.type(screen.getByRole('textbox', { name: '说点什么' }), '老子，你怎么看？');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    await waitFor(() => expect(fake.rounds()).toBe(1));
    expect(started[0]?.trigger).toBe('mention');
    expect(started[0]?.mentionSageId).toBe(4);

    expect(await screen.findByText('老子答')).toBeVisible();
    expect(screen.queryByText('孔子答')).toBeNull();
    expect(screen.queryByText('苏格拉底答')).toBeNull();
    expect(document.querySelector('.ly-roster__count')?.textContent).toBe('阵容 8 位');
    // 九条应答都在页面上：原阵容八位，加上被点者新答的一条，没有多余座位。
    expect(document.querySelectorAll('.ly-turn')).toHaveLength(9);
  });
  it('某一位中断后停在暂停态，行内给两个出口，余下座位不自动开跑', async () => {
    const fake = createFakePort({
      conversationId: 'group-pause-cut',
      messages: emptyPage,
      events: [
        ackEvent(),
        seatsEvent(GROUP_IDS),
        seatStart(1, 3),
        seatDelta(1, '孔子说'),
        seatDone(1),
        seatStart(2, 4),
        seatDelta(2, '老子说'),
        seatCut(2),
      ],
      delayMs: 5,
    });
    renderApp(['/group/new'], { conversationPort: fake.port });

    await submitTopic();

    expect(await screen.findByRole('button', { name: '重试他' })).toBeVisible();
    expect(screen.getByRole('button', { name: '让下一位接着' })).toBeVisible();
    expect(screen.getAllByText('这一位没说完')).toHaveLength(2);
    expect(screen.getByText('孔子说')).toBeVisible();
    expect(screen.getByText('老子说')).toBeVisible();
    expect(document.querySelector('.ly-roster__count')?.textContent).toBe('阵容 8 位');
    // 余下座位仍停在思考中，不自动开跑。
    expect(screen.getAllByText('思考中')).toHaveLength(6);
    expect(screen.queryByText('苏格拉底说')).toBeNull();
    expect(screen.queryByText('正在说')).toBeNull();
    expect(fake.continues()).toHaveLength(0);
  });

  it('重试他续写同一条，再跑完余下座位，结清后两个出口消失', async () => {
    let settled = false;
    const fake = createFakePort({
      conversationId: 'group-pause-retry',
      messages: () =>
        settled
          ? page([
              { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
              { id: 'm1', seq: 2, role: 'sage', sageId: 3, content: '孔子说', status: 'done' },
              {
                id: 'm2',
                seq: 3,
                role: 'sage',
                sageId: 4,
                content: '老子说接着说完',
                status: 'done',
              },
              { id: 'm3', seq: 4, role: 'sage', sageId: 1, content: '苏格拉底说', status: 'done' },
            ])
          : emptyPage(),
      events: [
        ackEvent(),
        seatsEvent(GROUP_IDS),
        seatStart(1, 3),
        seatDelta(1, '孔子说'),
        seatDone(1),
        seatStart(2, 4),
        seatDelta(2, '老子说'),
        seatCut(2),
      ],
      continueEvents: [
        seatStart(2, 4),
        seatDelta(2, '接着说完'),
        seatDone(2),
        seatStart(3, 1),
        seatDelta(3, '苏格拉底说'),
        seatDone(3),
        {
          type: 'round_settled',
          roundId: 'r1',
          status: 'settled',
          chargedCount: 2,
          balanceFish: 9_960,
        },
      ],
      delayMs: 0,
    });
    renderApp(['/group/new'], { conversationPort: fake.port });

    await submitTopic();
    await userEvent.click(await screen.findByRole('button', { name: '重试他' }));
    settled = true;
    await act(async () => {
      await delay(400);
    });
    const continued = fake.continues();
    expect(continued).toHaveLength(1);
    expect(continued[0]?.roundId).toBe('r1');
    expect(continued[0]?.action).toBe('retry');
    expect(continued[0]?.messageId).toBe('m2');

    expect(await screen.findByText('老子说接着说完')).toBeVisible();
    expect(screen.getByText('苏格拉底说')).toBeVisible();
    expect(screen.queryByRole('button', { name: '重试他' })).toBeNull();
    expect(screen.queryByRole('button', { name: '让下一位接着' })).toBeNull();
    expect(screen.queryByText('正在说')).toBeNull();
    expect(document.querySelectorAll('.ly-turn.is-speaking')).toHaveLength(0);
  });

  it('让下一位接着跳过中断的座位，从下一座位跑完余下座位', async () => {
    let settled = false;
    const fake = createFakePort({
      conversationId: 'group-pause-next',
      messages: () =>
        settled
          ? page([
              { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
              { id: 'm1', seq: 2, role: 'sage', sageId: 3, content: '孔子说', status: 'done' },
              { id: 'm2', seq: 3, role: 'sage', sageId: 4, content: '老子说', status: 'cut' },
              { id: 'm3', seq: 4, role: 'sage', sageId: 1, content: '苏格拉底说', status: 'done' },
            ])
          : emptyPage(),
      events: [
        ackEvent(),
        seatsEvent(GROUP_IDS),
        seatStart(1, 3),
        seatDelta(1, '孔子说'),
        seatDone(1),
        seatStart(2, 4),
        seatDelta(2, '老子说'),
        seatCut(2),
      ],
      continueEvents: [
        seatStart(3, 1),
        seatDelta(3, '苏格拉底说'),
        seatDone(3),
        {
          type: 'round_settled',
          roundId: 'r1',
          status: 'settled',
          chargedCount: 2,
          balanceFish: 9_960,
        },
      ],
      delayMs: 10,
      onContinue: () => {
        settled = true;
      },
    });
    renderApp(['/group/new'], { conversationPort: fake.port });

    await submitTopic();
    await userEvent.click(await screen.findByRole('button', { name: '让下一位接着' }));

    expect(await screen.findByText('苏格拉底说')).toBeVisible();
    const continued = fake.continues();
    expect(continued).toHaveLength(1);
    expect(continued[0]?.action).toBe('next');
    expect(continued[0]?.messageId).toBeUndefined();
    expect(continued[0]?.roundId).toBe('r1');
    expect(screen.queryByRole('button', { name: '重试他' })).toBeNull();
    expect(screen.queryByRole('button', { name: '让下一位接着' })).toBeNull();
    expect(screen.getByText('老子说')).toBeVisible();
  });

  it('暂停期间另起话题按新问题开轮，不沿用追问', async () => {
    const started: StartRoundArguments[] = [];
    const fake = createFakePort({
      conversationId: 'group-pause-topic',
      messages: emptyPage,
      events: [
        ackEvent(),
        seatsEvent(GROUP_IDS),
        seatStart(1, 3),
        seatDelta(1, '孔子说'),
        seatDone(1),
        seatStart(2, 4),
        seatDelta(2, '老子说'),
        seatCut(2),
      ],
      delayMs: 5,
      onRound: (arguments_) => {
        started.push(arguments_);
      },
    });
    renderApp(['/group/new'], { conversationPort: fake.port });

    await submitTopic();
    await screen.findByRole('button', { name: '重试他' });

    await userEvent.type(screen.getByRole('textbox', { name: '说点什么' }), '换一个话题');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    await waitFor(() => expect(started).toHaveLength(2));
    expect(started[1]?.trigger).toBe('question');
    expect(started[1]?.input).toBe('换一个话题');
    expect(fake.continues()).toHaveLength(0);
  });
});

describe('群聊的游客态', () => {
  const answered = (): MessagePage =>
    page([
      { id: 'user-1', seq: 1, role: 'user', sageId: null, content: topic, status: 'done' },
      ...GROUP_IDS.map((sageId, index) => ({
        id: `m${String(index + 1)}`,
        seq: index + 2,
        role: 'sage' as const,
        sageId,
        content: GROUP_ANSWERS[index] ?? '',
        status: 'done' as const,
      })),
    ]);

  it('顶部提醒条写明剩余次数并可登录，输入框与发送按钮不同名', async () => {
    renderExistingGroup({
      conversationId: 'group-three',
      messages: answered,
      viewer: GUEST_VIEWER,
    });

    expect(await screen.findByText('还剩 3 次免费对话。登录后这些对话留在账号里')).toBeVisible();
    expect(screen.getByRole('button', { name: '登录' })).toBeVisible();
    const field = await screen.findByRole('textbox', { name: '说点什么' });
    expect(field).toHaveAttribute('placeholder', '追问，或 @ 一位智者');
    expect(screen.getByRole('button', { name: '发送' })).toBeVisible();
  });

  it('游客次数用尽：弹单键窗「免费体验用完了」，错误不进对话流', async () => {
    renderExistingGroup({
      conversationId: 'group-three',
      messages: answered,
      viewer: GUEST_VIEWER,
      startError: new ConversationError('guest-exhausted', '免费体验用完了'),
    });

    await userEvent.type(await screen.findByRole('textbox', { name: '说点什么' }), '还能再问吗？');
    await userEvent.click(screen.getByRole('button', { name: '发送' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('免费体验用完了')).toBeVisible();
    expect(within(dialog).getAllByRole('button')).toHaveLength(1);
    expect(within(dialog).getByRole('button', { name: '去登录' })).toBeVisible();
    expect(screen.queryByText('这一轮没接住，已写的内容都留着。')).not.toBeInTheDocument();
    expect(screen.queryByText('还能再问吗？')).not.toBeInTheDocument();

    await userEvent.click(within(dialog).getByRole('button', { name: '去登录' }));

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: '说点什么' })).toBeEnabled();
  });
});
