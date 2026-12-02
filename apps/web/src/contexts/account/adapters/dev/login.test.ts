import { describe, expect, it } from 'vitest';
import { createBrowserSessionStore } from '../http/session';
import { createDevLoginPort } from './login';

function memoryStorage() {
  const values = new Map<string, string>();
  return {
    getItem(key: string): string | null {
      return values.get(key) ?? null;
    },
    setItem(key: string, value: string): void {
      values.set(key, value);
    },
  };
}

describe('dev 登录端口', () => {
  it('静默写入账号标识，不产生跳转', async () => {
    const session = createBrowserSessionStore(memoryStorage());
    const login = createDevLoginPort(session, () => 'web-test');

    await login.signIn();

    expect(session.read()).toEqual({ kind: 'account', accountRef: 'web-test' });
  });
});
