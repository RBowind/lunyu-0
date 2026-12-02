// 资料浮层：昵称上限 12 字，头像标记取六个单字之一。
export const NICK_MAX_LENGTH = 12;

export const AVATAR_MARKS = ['鱼', '墨', '问', '论', '席', '灯'] as const;

export type AvatarMark = (typeof AVATAR_MARKS)[number];

export type NickProblem = 'empty' | 'too-long';

export function normalizeNick(raw: string): string {
  return raw.trim();
}

// 按字数计，不按 UTF-16 长度计。
export function countNick(nick: string): number {
  return Array.from(normalizeNick(nick)).length;
}

export function checkNick(nick: string): NickProblem | null {
  const trimmed = normalizeNick(nick);
  if (trimmed === '') return 'empty';
  if (Array.from(trimmed).length > NICK_MAX_LENGTH) return 'too-long';
  return null;
}

export function isAvatarMark(value: string): value is AvatarMark {
  return (AVATAR_MARKS as readonly string[]).includes(value);
}
