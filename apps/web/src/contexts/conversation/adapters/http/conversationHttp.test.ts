import { describe, expect, it } from 'vitest';
import type { Credentials } from '../../../account/app/session';
import type { StreamEvent } from '../../domain/streamEvent';
import { createHttpConversationPort } from './conversationHttp';

type FetchCall = { readonly url: string; readonly init: RequestInit | undefined };

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function sseResponse(frames: readonly string[]): Response {
  const encoder = new TextEncoder();
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const frame of frames) controller.enqueue(encoder.encode(frame));
      controller.close();
    },
  });
  return new Response(stream, {
    status: 200,
    headers: { 'Content-Type': 'text/event-stream' },
  });
}

type PortOptions = {
  readonly mode?: 'account' | 'guest';
  readonly credentials?: () => Credentials;
};

function makePort(handler: (call: FetchCall) => Response, options: PortOptions = {}) {
  const calls: FetchCall[] = [];
  const fetchImpl: typeof fetch = (input, init) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
    const call = { url, init };
    calls.push(call);
    return Promise.resolve(handler(call));
  };
  const guest = options.mode === 'guest';
  const port = createHttpConversationPort({
    baseUrl: 'http://api.test',
    ...(guest ? {} : { accountRef: 'acc-1' }),
    ...(options.credentials === undefined ? {} : { credentials: options.credentials }),
    fetchImpl,
  });
  return { port, calls };
}

const signal = new AbortController().signal;

describe('会话 HTTP 适配器', () => {
  it('建会话按契约发请求并解析结果', async () => {
    const { port, calls } = makePort(() =>
      jsonResponse({ conversationId: 'c1', kind: 'single', seats: null, created: true }),
    );

    const result = await port.openSingle(3, signal);

    expect(result).toEqual({ conversationId: 'c1', kind: 'single', seats: null, created: true });
    expect(calls[0]?.url).toBe('http://api.test/api/v1/conversations');
    expect(calls[0]?.init?.method).toBe('POST');
    const headers = new Headers(calls[0]?.init?.headers);
    expect(headers.get('Authorization')).toBe('Bearer dev:acc-1');
    expect(JSON.parse(calls[0]?.init?.body as string)).toEqual({ kind: 'single', sageId: 3 });
  });

  it('群聊按契约建会话并解析阵容字段', async () => {
    const { port, calls } = makePort(() =>
      jsonResponse({ conversationId: 'g1', kind: 'group', seats: null, created: true }),
    );

    const result = await port.openGroup(signal);

    expect(result).toEqual({ conversationId: 'g1', kind: 'group', seats: null, created: true });
    const body = JSON.parse(calls[0]?.init?.body as string) as Record<string, unknown>;
    expect(body).toEqual({ kind: 'group' });
  });

  it('匹配不到时映射为 match-empty', async () => {
    const { port } = makePort(() => jsonResponse({ code: 'MATCH_EMPTY' }, 422));

    await expect(port.openGroup(signal)).rejects.toMatchObject({ code: 'match-empty' });
  });

  it('智者下架时映射为 sage-offline', async () => {
    const { port } = makePort(() => jsonResponse({ code: 'SAGE_OFFLINE' }, 404));

    await expect(port.openSingle(99, signal)).rejects.toMatchObject({ code: 'sage-offline' });
  });

  it('历史分页解析消息字段', async () => {
    const { port } = makePort(() =>
      jsonResponse({
        items: [
          {
            id: 'm1',
            seq: 1,
            role: 'user',
            sageId: null,
            content: '问题',
            status: 'done',
          },
        ],
        nextBefore: 1,
        hasMore: false,
      }),
    );

    const page = await port.listMessages('c1', signal);

    expect(page.items).toHaveLength(1);
    expect(page.items[0]).toMatchObject({ id: 'm1', role: 'user', content: '问题' });
    expect(page.nextBefore).toBe(1);
    expect(page.hasMore).toBe(false);
  });

  it('历史分页带上游标与每页条数', async () => {
    const { port, calls } = makePort(() =>
      jsonResponse({ items: [], nextBefore: null, hasMore: false }),
    );

    await port.listMessages('c1', signal, { before: 59, limit: 30 });

    expect(calls[0]?.url).toBe(
      'http://api.test/api/v1/conversations/c1/messages?before=59&limit=30',
    );
  });

  it('历史分页不带游标时只带每页条数', async () => {
    const { port, calls } = makePort(() =>
      jsonResponse({ items: [], nextBefore: null, hasMore: false }),
    );

    await port.listMessages('c1', signal, { limit: 30 });

    expect(calls[0]?.url).toBe('http://api.test/api/v1/conversations/c1/messages?limit=30');
  });

  it('开轮按事件流解析 ack、delta、seat_done 与 round_settled', async () => {
    const { port, calls } = makePort(() =>
      sseResponse([
        'event: ack\ndata: {"roundId":"r1","seq":1,"userMessageId":"u1"}\n\n',
        'event: delta\ndata: {"messageId":"m2","text":"你"}\n\n',
        'event: delta\ndata: {"messageId":"m2","text":"好"}\n\n',
        'event: seat_done\ndata: {"messageId":"m2","status":"done","firstTextAt":"2026-12-02T10:00:00Z"}\n\n',
        'event: round_settled\ndata: {"roundId":"r1","status":"settled","chargedCount":1,"balanceFish":9960}\n\n',
      ]),
    );

    const events: StreamEvent[] = [];
    for await (const event of port.startRound({
      conversationId: 'c1',
      requestId: 'req-1',
      input: '问一句',
      signal,
    })) {
      events.push(event);
    }

    expect(events.map((event) => event.type)).toEqual([
      'ack',
      'delta',
      'delta',
      'seat_done',
      'round_settled',
    ]);
    expect(events.at(-1)).toMatchObject({
      type: 'round_settled',
      chargedCount: 1,
      balanceFish: 9960,
    });
    const body = JSON.parse(calls[0]?.init?.body as string) as Record<string, unknown>;
    expect(body).toEqual({ requestId: 'req-1', input: '问一句', trigger: 'question' });
  });

  it('追问与点名的请求体带上 trigger，点名再带被点者', async () => {
    const { port, calls } = makePort(() =>
      sseResponse([
        'event: seat_start\ndata: {"messageId":"m2","seat":2,"sageId":4}\n\n',
        'event: round_settled\ndata: {"roundId":"r2","status":"settled","chargedCount":1,"balanceFish":9960}\n\n',
      ]),
    );

    for await (const event of port.startRound({
      conversationId: 'c1',
      requestId: 'req-1',
      input: '接着问',
      trigger: 'followup',
      signal,
    })) {
      void event;
    }
    for await (const event of port.startRound({
      conversationId: 'c1',
      requestId: 'req-2',
      input: '你怎么看',
      trigger: 'mention',
      mentionSageId: 4,
      signal,
    })) {
      void event;
    }

    expect(JSON.parse(calls[0]?.init?.body as string)).toEqual({
      requestId: 'req-1',
      input: '接着问',
      trigger: 'followup',
    });
    expect(JSON.parse(calls[1]?.init?.body as string)).toEqual({
      requestId: 'req-2',
      input: '你怎么看',
      trigger: 'mention',
      mentionSageId: 4,
    });
  });

  it('余额不足一条时映射为 quota-insufficient', async () => {
    const { port } = makePort(() =>
      jsonResponse({ code: 'QUOTA_INSUFFICIENT', message: '鱼元余额不足' }, 409),
    );

    const collect = async () => {
      for await (const event of port.startRound({
        conversationId: 'c1',
        requestId: 'req-1',
        input: '问一句',
        signal,
      })) {
        void event;
      }
    };

    await expect(collect()).rejects.toMatchObject({ code: 'quota-insufficient' });
  });

  it('开轮被拒时抛出 ROUND_IN_PROGRESS', async () => {
    const { port } = makePort(() => jsonResponse({ code: 'ROUND_IN_PROGRESS' }, 409));

    const collect = async () => {
      for await (const event of port.startRound({
        conversationId: 'c1',
        requestId: 'req-1',
        input: '问一句',
        signal,
      })) {
        void event;
      }
    };

    await expect(collect()).rejects.toMatchObject({ code: 'round-in-progress' });
  });
});
describe('续写 HTTP 适配器', () => {
  it('按契约发续写请求并解析 seat_start 与增量', async () => {
    const { port, calls } = makePort(() =>
      sseResponse([
        'event: seat_start\ndata: {"messageId":"m2","seat":1,"sageId":3}\n\n',
        'event: delta\ndata: {"messageId":"m2","text":"问"}\n\n',
        'event: seat_done\ndata: {"messageId":"m2","status":"done","firstTextAt":"2026-12-02T10:00:00Z"}\n\n',
        'event: round_settled\ndata: {"roundId":"r1","status":"settled","chargedCount":1,"balanceFish":9960}\n\n',
      ]),
    );

    const events: StreamEvent[] = [];
    for await (const event of port.continueRound({
      roundId: 'r1',
      action: 'retry',
      messageId: 'm2',
      signal,
    })) {
      events.push(event);
    }

    expect(events.map((event) => event.type)).toEqual([
      'seat_start',
      'delta',
      'seat_done',
      'round_settled',
    ]);
    expect(calls[0]?.url).toBe('http://api.test/api/v1/rounds/r1/continue');
    expect(calls[0]?.init?.method).toBe('POST');
    expect(JSON.parse(calls[0]?.init?.body as string)).toEqual({
      action: 'retry',
      messageId: 'm2',
    });
  });

  it('就这样吧只发 next，不带应答标识', async () => {
    const { port, calls } = makePort(() =>
      sseResponse([
        'event: round_settled\ndata: {"roundId":"r1","status":"settled","chargedCount":1,"balanceFish":null}\n\n',
      ]),
    );

    const events: StreamEvent[] = [];
    for await (const event of port.continueRound({ roundId: 'r1', action: 'next', signal })) {
      events.push(event);
    }

    expect(events.map((event) => event.type)).toEqual(['round_settled']);
    expect(JSON.parse(calls[0]?.init?.body as string)).toEqual({ action: 'next' });
  });

  it('轮不在暂停态时映射为 round-not-paused', async () => {
    const { port } = makePort(() => jsonResponse({ code: 'ROUND_NOT_PAUSED' }, 409));

    const collect = async () => {
      for await (const event of port.continueRound({ roundId: 'r1', action: 'next', signal })) {
        void event;
      }
    };

    await expect(collect()).rejects.toMatchObject({ code: 'round-not-paused' });
  });

  it('应答不属于本轮时映射为 message-not-found', async () => {
    const { port } = makePort(() => jsonResponse({ code: 'MESSAGE_NOT_FOUND' }, 404));

    const collect = async () => {
      for await (const event of port.continueRound({
        roundId: 'r1',
        action: 'retry',
        messageId: 'm2',
        signal,
      })) {
        void event;
      }
    };

    await expect(collect()).rejects.toMatchObject({ code: 'message-not-found' });
  });
});

describe('游客会话适配器', () => {
  it('游客模式只带设备标识，不带账号凭证', async () => {
    const { port, calls } = makePort(
      () => jsonResponse({ conversationId: 'c1', kind: 'single', seats: null, created: true }),
      { mode: 'guest', credentials: () => ({ kind: 'guest', guestId: 'guest-1' }) },
    );

    await port.openSingle(3, signal);

    const headers = new Headers(calls[0]?.init?.headers);
    expect(headers.get('X-Guest-Id')).toBe('guest-1');
    expect(headers.get('Authorization')).toBeNull();
  });

  it.each([429, 403])('游客次数用尽（%i）映射为 guest-exhausted', async (status) => {
    const { port } = makePort(() => jsonResponse({ code: 'GUEST_EXHAUSTED' }, status), {
      mode: 'guest',
      credentials: () => ({ kind: 'guest', guestId: 'guest-1' }),
    });

    const collect = async () => {
      for await (const event of port.startRound({
        conversationId: 'c1',
        requestId: 'req-1',
        input: '第四问',
        signal,
      })) {
        void event;
      }
    };

    await expect(collect()).rejects.toMatchObject({ code: 'guest-exhausted' });
  });
});
