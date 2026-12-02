import type { LoginPort } from '../../app/me';
import type { SessionStore } from '../../app/session';

function randomAccountRef(): string {
  const bytes = new Uint8Array(6);
  crypto.getRandomValues(bytes);
  const suffix = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
  return 'web-' + suffix;
}

// dev 登录适配器：账号体系未定（FU-91d3a6f5），用端口静默取一个账号标识并留在本地。
// 真实凭证校验接上后只换这个适配器，页面不动。
export function createDevLoginPort(
  session: SessionStore,
  generateRef: () => string = randomAccountRef,
): LoginPort {
  return {
    signIn(): Promise<void> {
      session.signIn(generateRef());
      return Promise.resolve();
    },
  };
}
