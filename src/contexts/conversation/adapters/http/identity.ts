const ACCOUNT_REF_KEY = 'lunyu.devAccountRef';
const GUEST_ID_KEY = 'lunyu.guestId';

type StorageLike = {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
};

function randomRef(): string {
  const bytes = new Uint8Array(6);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
}

function readOrCreate(key: string, prefix: string, storage?: StorageLike): string {
  let target = storage;
  if (target === undefined) {
    try {
      target = window.localStorage;
    } catch {
      return `${prefix}-${randomRef()}`;
    }
  }
  try {
    const existing = target.getItem(key);
    if (existing !== null && existing !== '') return existing;
    const created = `${prefix}-${randomRef()}`;
    target.setItem(key, created);
    return created;
  } catch {
    return `${prefix}-${randomRef()}`;
  }
}

export function readDevAccountRef(storage?: StorageLike): string {
  return readOrCreate(ACCOUNT_REF_KEY, 'web', storage);
}

// 游客设备标识首次启动生成并持久化；清空本地存储会换新标识，次数以服务端计数为准。
export function readGuestId(storage?: StorageLike): string {
  return readOrCreate(GUEST_ID_KEY, 'guest', storage);
}
