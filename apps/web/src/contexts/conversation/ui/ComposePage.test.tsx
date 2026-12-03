import { screen } from '@testing-library/react';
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
import type { MessagePage } from '../domain/message';
import type { StreamEvent } from '../domain/streamEvent';

const directory = createDirectoryPayload();

function emptyPage(): MessagePage {
  return { items: [], nextBefore: null, hasMore: false };
}

function createFakePort(options: {
  readonly openError?: ConversationError;
  readonly onStartRound?: (arguments_: StartRoundArguments) => void;
}): { port: ConversationPort; openCalls: () => number } {
  let openCalls = 0;
  const port: ConversationPort = {
    openSingle() {
      throw new Error('不该走私聊');
    },
    openGroup() {
      openCalls += 1;
      if (options.openError !== undefined) return Promise.reject(options.openError);
      return Promise.resolve({
        conversationId: 'group-compose',
        kind: 'group',
        seats: null,
        created: true,
      });
    },
    listMessages() {
      return Promise.resolve(emptyPage());
    },
    async *startRound(arguments_: StartRoundArguments): AsyncIterable<StreamEvent> {
      await Promise.resolve();
      options.onStartRound?.(arguments_);
      yield* [] as StreamEvent[];
    },
    continueRound(): AsyncIterable<StreamEvent> {
      throw new Error('不该续写');
    },
  };
  return { port, openCalls: () => openCalls };
}

beforeEach(() => {
  server.use(http.get('*/api/v1/sages', () => HttpResponse.json(directory)));
});

describe('提题页', () => {
  it('空话题只在原页提示，不跳页也不发请求', async () => {
    let started = 0;
    const { port, openCalls } = createFakePort({ onStartRound: () => (started += 1) });
    renderApp(['/group/new'], { conversationPort: port });

    await userEvent.click(await screen.findByRole('button', { name: '开一场' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('先写一句你想聊的话题');
    expect(screen.getByRole('heading', { name: '开一场圆桌' })).toBeVisible();
    expect(openCalls()).toBe(0);
    expect(started).toBe(0);
  });

  it('写一句后开桌失败时留在原页提示再试', async () => {
    const { port } = createFakePort({ openError: new ConversationError('unavailable', '连不上') });
    renderApp(['/group/new'], { conversationPort: port });

    await userEvent.type(
      await screen.findByRole('textbox', { name: '先写一句你想聊的话题' }),
      '一个人怎样才算想清楚？',
    );
    await userEvent.click(screen.getByRole('button', { name: '开一场' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('圆桌没开成，再点一次试试');
    expect(screen.getByRole('heading', { name: '开一场圆桌' })).toBeVisible();
  });

  it('话题输入位声明 1000 字上限，计数跟着草稿走', async () => {
    renderApp(['/group/new']);

    const field = await screen.findByRole('textbox', { name: '先写一句你想聊的话题' });
    expect(field).toHaveAttribute('maxlength', '1000');
    expect(screen.getByText('0 / 1000')).toBeVisible();

    await userEvent.type(field, '想清楚一件事');

    expect(await screen.findByText('6 / 1000')).toBeVisible();
  });

  it('点示例话题把话题填进输入位', async () => {
    renderApp(['/group/new']);

    await userEvent.click(
      await screen.findByRole('button', { name: '一个人怎样才算真的把一件事想清楚了？' }),
    );

    expect(screen.getByRole('textbox', { name: '先写一句你想聊的话题' })).toHaveValue(
      '一个人怎样才算真的把一件事想清楚了？',
    );
  });

  it('写明「别人这样问」「开一场之后」与计费说明', async () => {
    renderApp(['/group/new']);

    expect(await screen.findByText('别人这样问')).toBeVisible();
    expect(screen.getByText('开一场之后')).toBeVisible();
    expect(
      screen.getByText('圆桌按智者发言计费，轮末一次结清。中途停下，已经写出来的部分照旧保留。'),
    ).toBeVisible();
  });

  it('资料没填完时点开一场只弹资料浮层，不请求开桌', async () => {
    const { port, openCalls } = createFakePort({});
    renderApp(['/group/new'], {
      conversationPort: port,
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
      '一个人怎样才算想清楚？',
    );
    await userEvent.click(screen.getByRole('button', { name: '开一场' }));

    expect(await screen.findByRole('dialog', { name: '补全资料' })).toBeVisible();
    expect(openCalls()).toBe(0);
  });
});
