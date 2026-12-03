import { describe, expect, it } from 'vitest';
import type { Credentials } from '../../app/session';
import { AccountError } from '../../app/me';
import { createHttpGuestClaimPort } from './claim';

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
  return createHttpGuestClaimPort({
    baseUrl: 'http://api.test',
    credentials: () => credentials,
    fetchImpl,
  });
}

describe('POST /api/v1/me/claim-guest', () => {
  it('带账号凭证与游客标识提交，返回改挂条数', async () => {
    const requests: Request[] = [];
    const port = portWith(
      () => jsonResponse({ claimed: 2 }),
      { kind: 'account', accountRef: 'web-abc' },
      requests,
    );

    const claimed = await port.claim('guest-1', new AbortController().signal);

    expect(claimed).toBe(2);
    expect(requests[0]?.url).toBe('http://api.test/api/v1/me/claim-guest');
    expect(requests[0]?.method).toBe('POST');
    expect(requests[0]?.headers.get('Authorization')).toBe('Bearer dev:web-abc');
    await expect(requests[0]?.json()).resolves.toEqual({ guestId: 'guest-1' });
  });

  it('响应不是合法契约时报 invalid-response', async () => {
    const port = portWith(() => jsonResponse({ claimed: '2' }), {
      kind: 'account',
      accountRef: 'web-abc',
    });

    await expect(port.claim('guest-1', new AbortController().signal)).rejects.toMatchObject({
      code: 'invalid-response',
    });
  });

  it('凭证失效时抛 unauthenticated', async () => {
    const port = portWith(() => jsonResponse({ code: 'UNAUTHENTICATED' }, 401), {
      kind: 'account',
      accountRef: 'web-abc',
    });

    await expect(port.claim('guest-1', new AbortController().signal)).rejects.toMatchObject({
      code: 'unauthenticated',
    });
  });

  it('还没登录时不发请求', async () => {
    const requests: Request[] = [];
    const port = portWith(
      () => jsonResponse({ claimed: 0 }),
      {
        kind: 'guest',
        guestId: 'guest-1',
      },
      requests,
    );

    await expect(port.claim('guest-1', new AbortController().signal)).rejects.toBeInstanceOf(
      AccountError,
    );
    expect(requests).toHaveLength(0);
  });
});
