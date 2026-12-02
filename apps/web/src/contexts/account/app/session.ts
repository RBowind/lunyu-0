// 本地凭证：账号标识只在登录后写入；游客标识从第一次请求起就存在。
export type Credentials =
  | { readonly kind: 'account'; readonly accountRef: string }
  | { readonly kind: 'guest'; readonly guestId: string };

export type SessionStore = {
  read(): Credentials;
  // 登录后仍要能取到登录前的游客标识，用来把游客会话认领过来。
  readGuestId(): string;
  signIn(accountRef: string): void;
};
