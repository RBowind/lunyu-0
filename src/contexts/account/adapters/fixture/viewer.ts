import type { ViewerReader } from '../../app/viewer';
import type { Viewer } from '../../domain/viewer';

// 议题 14 接入 GET /api/v1/me 后删除本文件。
export const FIXTURE_VIEWER: Viewer = {
  authed: true,
  balanceFish: 10_000,
  guestRemaining: null,
};

type TestInjection = { viewer?: unknown };

// e2e 专用注入口：页面脚本在加载前写入 __LUNYU_TEST_FIXTURES__.viewer。
// 产品不提供状态路由；议题 14 接入真实接口后连同本函数删除。
function readInjectedViewer(): Viewer | undefined {
  const injected = (globalThis as { __LUNYU_TEST_FIXTURES__?: TestInjection })
    .__LUNYU_TEST_FIXTURES__;
  const value = injected?.viewer;
  if (typeof value !== 'object' || value === null || !('authed' in value)) return undefined;

  if (value.authed === true && 'balanceFish' in value && typeof value.balanceFish === 'number') {
    return { authed: true, balanceFish: value.balanceFish, guestRemaining: null };
  }
  if (
    value.authed === false &&
    'guestRemaining' in value &&
    typeof value.guestRemaining === 'number'
  ) {
    return { authed: false, balanceFish: null, guestRemaining: value.guestRemaining };
  }
  return undefined;
}

export function createFixtureViewerReader(initial?: Viewer): ViewerReader {
  return {
    read: (): Viewer => initial ?? readInjectedViewer() ?? FIXTURE_VIEWER,
  };
}
