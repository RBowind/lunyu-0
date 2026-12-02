import type { Viewer } from '../domain/viewer';
import type { AvatarMark } from '../domain/profile';

export const viewerQueryKey = ['account', 'me'] as const;

export type ProfileInput = {
  readonly nick: string;
  readonly avatarMark: AvatarMark;
};

export type MePort = {
  read(signal: AbortSignal): Promise<Viewer>;
  saveProfile(input: ProfileInput, signal: AbortSignal): Promise<void>;
};

export type AccountErrorCode =
  | 'unauthenticated'
  | 'invalid-profile'
  | 'unavailable'
  | 'invalid-response'
  | 'network';

export class AccountError extends Error {
  readonly code: AccountErrorCode;

  constructor(code: AccountErrorCode, message: string) {
    super(message);
    this.name = 'AccountError';
    this.code = code;
  }
}

// 登录由账号体系完成，本服务只用适配器静默取到账号标识。
export type LoginPort = {
  signIn(): Promise<void>;
};
