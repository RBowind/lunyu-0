const ACCOUNT_REF_KEY = 'lunyu.devAccountRef';

type StorageLike = {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
};

function randomRef(): string {
  const bytes = new Uint8Array(6);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
}

export function readDevAccountRef(storage?: StorageLike): string {
  let target = storage;
  if (target === undefined) {
    try {
      target = window.localStorage;
    } catch {
      return `web-${randomRef()}`;
    }
  }
  try {
    const existing = target.getItem(ACCOUNT_REF_KEY);
    if (existing !== null && existing !== '') return existing;
    const created = `web-${randomRef()}`;
    target.setItem(ACCOUNT_REF_KEY, created);
    return created;
  } catch {
    return `web-${randomRef()}`;
  }
}
