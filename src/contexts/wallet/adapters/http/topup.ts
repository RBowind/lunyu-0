import { z } from 'zod';
import type { Credentials } from '../../../account/app/session';
import { TopUpError, type TopUpPort, type TopUpResult } from '../../app/topup';

const resultSchema = z.object({
  amountFish: z.number().int().positive(),
  balanceFish: z.number().int().nonnegative(),
  kind: z.enum(['invite', 'redeem']),
});

const errorSchema = z.object({ code: z.string() });

export type HttpTopUpOptions = {
  readonly baseUrl: string;
  readonly credentials: () => Credentials;
  readonly fetchImpl?: typeof fetch;
};

function authHeaders(credentials: Credentials): Record<string, string> {
  if (credentials.kind === 'account') {
    return { Authorization: `Bearer dev:${credentials.accountRef}` };
  }
  return { 'X-Guest-Id': credentials.guestId };
}

async function readErrorCode(response: Response): Promise<string | null> {
  try {
    const parsed = errorSchema.safeParse(await response.json());
    return parsed.success ? parsed.data.code : null;
  } catch {
    return null;
  }
}

function mapHttpError(status: number, code: string | null): TopUpError {
  if (status === 401) return new TopUpError('unauthenticated', '需要登录才能兑换');
  if (status === 404 || code === 'CODE_INVALID') {
    return new TopUpError('invalid', '这个码不对，或已经作废');
  }
  if (status === 409 || code === 'CODE_USED') return new TopUpError('used', '这个码已经用过了');
  if (status === 429 || code === 'RATE_LIMITED') {
    return new TopUpError('rate-limited', '试得太频繁了');
  }
  return new TopUpError('unavailable', `兑换接口返回 ${String(status)}`);
}

export function createHttpTopUpPort(options: HttpTopUpOptions): TopUpPort {
  const doFetch = options.fetchImpl ?? globalThis.fetch;

  return {
    async redeem(code: string, signal: AbortSignal): Promise<TopUpResult> {
      let response: Response;
      try {
        response = await doFetch(`${options.baseUrl}/api/v1/codes/redeem`, {
          method: 'POST',
          signal,
          headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            ...authHeaders(options.credentials()),
          },
          body: JSON.stringify({ code }),
        });
      } catch {
        throw new TopUpError('network', '网络断了');
      }
      if (!response.ok) {
        throw mapHttpError(response.status, await readErrorCode(response));
      }
      let payload: unknown;
      try {
        payload = await response.json();
      } catch {
        throw new TopUpError('invalid-response', '兑换响应不是合法 JSON');
      }
      const parsed = resultSchema.safeParse(payload);
      if (!parsed.success) {
        throw new TopUpError('invalid-response', '兑换响应不符合契约');
      }
      return parsed.data;
    },
  };
}
