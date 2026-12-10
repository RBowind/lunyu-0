import { z } from 'zod';
import { AccountError, type GuestClaimPort } from '../../app/me';
import type { Credentials } from '../../app/session';

const claimSchema = z.object({ claimed: z.number().int().nonnegative() });

export type HttpGuestClaimOptions = {
  readonly baseUrl: string;
  readonly credentials: () => Credentials;
  readonly fetchImpl?: typeof fetch;
};

export function createHttpGuestClaimPort(options: HttpGuestClaimOptions): GuestClaimPort {
  const doFetch = options.fetchImpl ?? ((input, init) => fetch(input, init));

  return {
    async claim(guestId: string, signal: AbortSignal): Promise<number> {
      const credentials = options.credentials();
      if (credentials.kind !== 'account') {
        throw new AccountError('unauthenticated', '登录后才能认领游客会话');
      }

      let response: Response;
      try {
        response = await doFetch(options.baseUrl + '/api/v1/me/claim-guest', {
          method: 'POST',
          signal,
          headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            Authorization: 'Bearer dev:' + credentials.accountRef,
          },
          body: JSON.stringify({ guestId }),
        });
      } catch {
        throw new AccountError('network', '网络断了，稍后再试');
      }

      if (!response.ok) {
        if (response.status === 401) throw new AccountError('unauthenticated', '登录已失效');
        throw new AccountError('unavailable', '认领接口返回 ' + String(response.status));
      }

      let payload: unknown;
      try {
        payload = await response.json();
      } catch {
        throw new AccountError('invalid-response', '认领响应不是合法 JSON');
      }
      const parsed = claimSchema.safeParse(payload);
      if (!parsed.success) throw new AccountError('invalid-response', '认领响应不符合契约');
      return parsed.data.claimed;
    },
  };
}
