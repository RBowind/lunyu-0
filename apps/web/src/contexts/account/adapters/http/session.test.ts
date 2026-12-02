import { describe, expect, it } from 'vitest';
import { createBrowserSessionStore } from './session';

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

describe('本地凭证', () => {
  it('没登录时读游客标识，同一份存储多次读同一个标识', () => {
    const storage = memoryStorage();
    const session = createBrowserSessionStore(storage);

    const first = session.read();
    const second = session.read();

    expect(first.kind).toBe('guest');
    expect(second).toEqual(first);
  });

  it('登录后仍能取到登录前的游客标识', () => {
    const storage = memoryStorage();
    const session = createBrowserSessionStore(storage);
    const guestId = session.readGuestId();

    session.signIn('web-abc');

    expect(session.read()).toEqual({ kind: 'account', accountRef: 'web-abc' });
    expect(session.readGuestId()).toBe(guestId);
    expect(guestId).toMatch(/^guest-[0-9a-f]{12}$/);
  });

  it('登录后读账号标识，刷新仍保留', () => {
    const storage = memoryStorage();
    createBrowserSessionStore(storage).signIn('web-abc');

    const reopened = createBrowserSessionStore(storage).read();

    expect(reopened).toEqual({ kind: 'account', accountRef: 'web-abc' });
  });
});
