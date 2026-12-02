import type { Viewer } from '../../domain/viewer';

type TestInjection = { viewer?: unknown };

// e2e 专用注入口：页面脚本在加载前写入 __LUNYU_TEST_FIXTURES__.viewer。
// 产品不提供状态路由；dev 账号体系接上后保留为测试注入口，不做运行时开关。
export function readInjectedViewer(): Viewer | undefined {
  const injected = (globalThis as { __LUNYU_TEST_FIXTURES__?: TestInjection })
    .__LUNYU_TEST_FIXTURES__;
  const value = injected?.viewer;
  if (typeof value !== 'object' || value === null || !('authed' in value)) return undefined;

  if (value.authed === true && 'balanceFish' in value && typeof value.balanceFish === 'number') {
    const profileCompleted = 'profileCompleted' in value ? value.profileCompleted === true : true;
    return { authed: true, balanceFish: value.balanceFish, guestRemaining: null, profileCompleted };
  }
  if (
    value.authed === false &&
    'guestRemaining' in value &&
    typeof value.guestRemaining === 'number'
  ) {
    return {
      authed: false,
      balanceFish: null,
      guestRemaining: value.guestRemaining,
      profileCompleted: false,
    };
  }
  return undefined;
}
