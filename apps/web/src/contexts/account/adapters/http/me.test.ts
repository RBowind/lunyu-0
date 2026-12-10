import { describe, expect, it } from 'vitest';
import type { Credentials } from '../../app/session';
import { AccountError } from '../../app/me';
import { createHttpMePort } from './me';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function portWith(
  response: () => Response | Promise<Response>,
  credentials: Credentials,
  requests: Request[] = [],
) {
  const fetchImpl: typeof fetch = (input, init) => {
    requests.push(new Request(input, init));
    return Promise.resolve(response());
  };
  return createHttpMePort({
    baseUrl: 'http://api.test',
    credentials: () => credentials,
    fetchImpl,
  });
}

describe('GET /api/v1/me', () => {
  it('登录账号按契约解析余额与资料状态', async () => {
    const requests: Request[] = [];
    const port = portWith(
      () =>
        jsonResponse({
          authed: true,
          balanceFish: 10_000,
          guestRemaining: null,
          profileCompleted: false,
        }),
      { kind: 'account', accountRef: 'acc-1' },
      requests,
    );

    const viewer = await port.read(new AbortController().signal);

    expect(viewer).toEqual({
      authed: true,
      balanceFish: 10_000,
      guestRemaining: null,
      profileCompleted: false,
    });
    expect(requests[0]?.url).toBe('http://api.test/api/v1/me');
    expect(requests[0]?.headers.get('Authorization')).toBe('Bearer dev:acc-1');
  });

  it('游客带游客标识请求，余额为 null', async () => {
    const requests: Request[] = [];
    const port = portWith(
      () =>
        jsonResponse({
          authed: false,
          balanceFish: null,
          guestRemaining: 2,
          profileCompleted: false,
        }),
      { kind: 'guest', guestId: 'device-1' },
      requests,
    );

    const viewer = await port.read(new AbortController().signal);

    expect(viewer).toEqual({
      authed: false,
      balanceFish: null,
      guestRemaining: 2,
      profileCompleted: false,
    });
    expect(requests[0]?.headers.get('X-Guest-Id')).toBe('device-1');
    expect(requests[0]?.headers.get('Authorization')).toBeNull();
  });

  it('响应不符合契约时报 invalid-response', async () => {
    const port = portWith(() => jsonResponse({ authed: true }), {
      kind: 'account',
      accountRef: 'acc-1',
    });

    await expect(port.read(new AbortController().signal)).rejects.toMatchObject({
      code: 'invalid-response',
    });
  });
});

describe('POST /api/v1/me/profile', () => {
  it('提交昵称与标记', async () => {
    const requests: Request[] = [];
    const port = portWith(
      () => jsonResponse({ profileCompleted: true }),
      { kind: 'account', accountRef: 'acc-1' },
      requests,
    );

    await port.saveProfile({ nick: '阿鱼', avatarMark: '灯' }, new AbortController().signal);

    expect(requests[0]?.url).toBe('http://api.test/api/v1/me/profile');
    expect(requests[0]?.method).toBe('POST');
    await expect(requests[0]?.json()).resolves.toEqual({ nick: '阿鱼', avatarMark: '灯' });
  });

  it('资料不合法时抛 invalid-profile', async () => {
    const port = portWith(() => jsonResponse({ code: 'INVALID_PROFILE' }, 400), {
      kind: 'account',
      accountRef: 'acc-1',
    });

    await expect(
      port.saveProfile({ nick: '', avatarMark: '鱼' }, new AbortController().signal),
    ).rejects.toBeInstanceOf(AccountError);
  });
});
