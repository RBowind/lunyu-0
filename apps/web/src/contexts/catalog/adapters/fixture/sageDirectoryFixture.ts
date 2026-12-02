import { DirectoryError, type SageDirectoryPort } from '../../app/directory';
import type { SageDirectory } from '../../domain/sage';

export type TestDirectoryFixture =
  | { readonly state: 'empty' }
  | { readonly state: 'pending' }
  | { readonly state: 'error'; readonly previous?: SageDirectory };

type TestInjection = { directory?: unknown };

function isSageDirectory(value: unknown): value is SageDirectory {
  if (typeof value !== 'object' || value === null) return false;
  if (!('total' in value) || typeof value.total !== 'number') return false;
  return 'sages' in value && Array.isArray(value.sages);
}

// e2e 专用注入口：页面脚本在加载前写入 __LUNYU_TEST_FIXTURES__.directory。
// 产品不提供状态路由；目录接入失败重试的真实链路不受影响。
export function readTestDirectoryFixture(): TestDirectoryFixture | undefined {
  const injected = (globalThis as { __LUNYU_TEST_FIXTURES__?: TestInjection })
    .__LUNYU_TEST_FIXTURES__;
  const value = injected?.directory;
  if (typeof value !== 'object' || value === null || !('state' in value)) return undefined;

  if (value.state === 'empty' || value.state === 'pending') return { state: value.state };
  if (value.state === 'error') {
    const previous =
      'previous' in value && isSageDirectory(value.previous) ? value.previous : undefined;
    return previous === undefined ? { state: 'error' } : { state: 'error', previous };
  }
  return undefined;
}

export function createFixtureSageDirectory(fixture: TestDirectoryFixture): SageDirectoryPort {
  switch (fixture.state) {
    case 'empty':
      return { loadDirectory: () => Promise.resolve({ total: 0, sages: [] }) };
    case 'pending':
      return { loadDirectory: () => new Promise<SageDirectory>(() => undefined) };
    case 'error':
      return {
        loadDirectory: () =>
          Promise.reject(new DirectoryError('unavailable', '目录接口暂时取不到')),
      };
  }
}
