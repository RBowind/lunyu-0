import type { Credentials, SessionStore } from '../../app/session';

const ACCOUNT_REF_KEY = 'lunyu.accountRef';
const GUEST_ID_KEY = 'lunyu.guestId';

type StorageLike = {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
};

function randomHex(bytes: number): string {
  const buffer = new Uint8Array(bytes);
  crypto.getRandomValues(buffer);
  return Array.from(buffer, (byte) => byte.toString(16).padStart(2, '0')).join('');
}

function browserStorage(): StorageLike | null {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

// 账号标识与游客标识分开存：登录前只有游客标识，登录后两者都在。
export function createBrowserSessionStore(storage?: StorageLike): SessionStore {
  const target = storage ?? browserStorage();

  const readAccountRef = (): string | null => {
    if (target === null) return null;
    try {
      const value = target.getItem(ACCOUNT_REF_KEY);
      return value === null || value === '' ? null : value;
    } catch {
      return null;
    }
  };

  const ensureGuestID = (): string => {
    if (target === null) return 'guest-' + randomHex(6);
    try {
      const existing = target.getItem(GUEST_ID_KEY);
      if (existing !== null && existing !== '') return existing;
      const created = 'guest-' + randomHex(6);
      target.setItem(GUEST_ID_KEY, created);
      return created;
    } catch {
      return 'guest-' + randomHex(6);
    }
  };

  return {
    read(): Credentials {
      const accountRef = readAccountRef();
      if (accountRef !== null) return { kind: 'account', accountRef };
      return { kind: 'guest', guestId: ensureGuestID() };
    },
    readGuestId(): string {
      return ensureGuestID();
    },
    signIn(accountRef: string): void {
      if (target === null) return;
      try {
        target.setItem(ACCOUNT_REF_KEY, accountRef);
      } catch {
        // 存不下时本次会话仍持有标识；刷新后要重新登录。
      }
    },
  };
}

export { ACCOUNT_REF_KEY, GUEST_ID_KEY };
