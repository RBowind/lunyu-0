import { z } from 'zod';
import { AccountError, type MePort, type ProfileInput } from '../../app/me';
import type { Credentials } from '../../app/session';
import type { Viewer } from '../../domain/viewer';
import { readInjectedViewer } from '../fixture/viewer';

const meSchema = z.object({
  authed: z.boolean(),
  balanceFish: z.number().int().nullable(),
  guestRemaining: z.number().int().nullable(),
  profileCompleted: z.boolean(),
});

const errorSchema = z.object({ code: z.string() });

export type HttpMeOptions = {
  readonly baseUrl: string;
  readonly credentials: () => Credentials;
  readonly fetchImpl?: typeof fetch;
};

function mapMe(payload: z.infer<typeof meSchema>): Viewer {
  if (payload.authed) {
    return {
      authed: true,
      balanceFish: payload.balanceFish ?? 0,
      guestRemaining: null,
      profileCompleted: payload.profileCompleted,
    };
  }
  return {
    authed: false,
    balanceFish: null,
    guestRemaining: payload.guestRemaining ?? 0,
    profileCompleted: false,
  };
}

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

function mapHttpError(status: number, code: string | null): AccountError {
  if (status === 401) return new AccountError('unauthenticated', '需要凭证才能读取账户状态');
  if (status === 400 && code === 'INVALID_PROFILE') {
    return new AccountError('invalid-profile', '昵称要填 1 到 12 字，并选一个标记');
  }
  return new AccountError('unavailable', `me 接口返回 ${String(status)}`);
}

export function createHttpMePort(options: HttpMeOptions): MePort {
  const doFetch = options.fetchImpl ?? globalThis.fetch;

  async function request(path: string, init: RequestInit): Promise<Response> {
    const headers = { Accept: 'application/json', ...authHeaders(options.credentials()) };
    try {
      return await doFetch(options.baseUrl + path, {
        ...init,
        headers: { ...headers, ...init.headers },
      });
    } catch {
      throw new AccountError('network', '网络断了');
    }
  }

  return {
    async read(signal: AbortSignal): Promise<Viewer> {
      // e2e 注入口：页面脚本在加载前写入 __LUNYU_TEST_FIXTURES__.viewer，产品不提供状态路由。
      const injected = readInjectedViewer();
      if (injected !== undefined) return injected;

      const response = await request('/api/v1/me', { signal });
      if (!response.ok) {
        throw mapHttpError(response.status, await readErrorCode(response));
      }
      let payload: unknown;
      try {
        payload = await response.json();
      } catch {
        throw new AccountError('invalid-response', '账户状态响应不是合法 JSON');
      }
      const parsed = meSchema.safeParse(payload);
      if (!parsed.success) {
        throw new AccountError('invalid-response', '账户状态响应不符合契约');
      }
      return mapMe(parsed.data);
    },

    async saveProfile(input: ProfileInput, signal: AbortSignal): Promise<void> {
      const response = await request('/api/v1/me/profile', {
        method: 'POST',
        signal,
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ nick: input.nick, avatarMark: input.avatarMark }),
      });
      if (!response.ok) {
        throw mapHttpError(response.status, await readErrorCode(response));
      }
    },
  };
}
