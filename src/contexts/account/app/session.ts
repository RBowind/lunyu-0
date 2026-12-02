// 本地凭证：账号标识只在登录后写入；游客标识从第一次请求起就存在。
export type Credentials =
  | { readonly kind: 'account'; readonly accountRef: string }
  | { readonly kind: 'guest'; readonly guestId: string };

export type SessionStore = {
  read(): Credentials;
  signIn(accountRef: string): void;
};
