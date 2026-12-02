import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { createDirectoryPayload } from '../../../test/fixtures/catalog';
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
      return Promise.resolve({ conversationId: 'group-compose', kind: 'group', seats: null, created: true });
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

    await userEvent.type(await screen.findByRole('textbox', { name: '先写一句你想聊的话题' }), '一个人怎样才算想清楚？');
    await userEvent.click(screen.getByRole('button', { name: '开一场' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('圆桌没开成，再点一次试试');
    expect(screen.getByRole('heading', { name: '开一场圆桌' })).toBeVisible();
  });
});
