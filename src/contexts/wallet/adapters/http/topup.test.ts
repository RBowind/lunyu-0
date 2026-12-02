import { describe, expect, it, vi } from 'vitest';
import { TopUpError } from '../../app/topup';
import { createHttpTopUpPort } from './topup';

type Recorded = { readonly url: string; readonly init: RequestInit | undefined };

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function createPort(handler: (url: string, init?: RequestInit) => Promise<Response>) {
  const calls: Recorded[] = [];
  const fetchImpl = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    const url =
      typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
    calls.push({ url, init });
    return handler(url, init);
  });
  const port = createHttpTopUpPort({
    baseUrl: '',
    credentials: () => ({ kind: 'account', accountRef: 'web-ref' }),
    fetchImpl,
  });
  return { port, calls };
}

describe('兑换码 HTTP 适配器', () => {
  it('提交原样码与账号凭证，解析入账结果', async () => {
    const { port, calls } = createPort(() =>
      Promise.resolve(jsonResponse({ amountFish: 10_000, balanceFish: 20_000, kind: 'redeem' })),
    );

    const result = await port.redeem('Redeem-1', new AbortController().signal);

    expect(result).toEqual({ amountFish: 10_000, balanceFish: 20_000, kind: 'redeem' });
    expect(calls).toHaveLength(1);
    const [first] = calls;
    if (first === undefined) throw new Error('没有发出请求');
    expect(first.url).toBe('/api/v1/codes/redeem');
    expect(first.init?.method).toBe('POST');
    const body = typeof first.init?.body === 'string' ? first.init.body : '';
    expect(JSON.parse(body)).toEqual({ code: 'Redeem-1' });
    const headers = first.init?.headers as Record<string, string>;
    expect(headers.Authorization).toBe('Bearer dev:web-ref');
  });

  it.each([
    [404, 'CODE_INVALID', 'invalid'],
    [409, 'CODE_USED', 'used'],
    [429, 'RATE_LIMITED', 'rate-limited'],
    [401, 'UNAUTHENTICATED', 'unauthenticated'],
  ])('状态 %i 映射成 %s', async (status, bodyCode, expected) => {
    const { port } = createPort(() => Promise.resolve(jsonResponse({ code: bodyCode }, status)));

    const failure = port.redeem('X', new AbortController().signal);

    await expect(failure).rejects.toBeInstanceOf(TopUpError);
    await expect(failure).rejects.toMatchObject({ code: expected });
  });

  it('网络中断时归为 network', async () => {
    const { port } = createPort(() => Promise.reject(new Error('offline')));

    await expect(port.redeem('X', new AbortController().signal)).rejects.toMatchObject({
      code: 'network',
    });
  });

  it('响应体不符合契约时归为 invalid-response', async () => {
    const { port } = createPort(() => Promise.resolve(jsonResponse({ amountFish: 'many' })));

    await expect(port.redeem('X', new AbortController().signal)).rejects.toMatchObject({
      code: 'invalid-response',
    });
  });
});
