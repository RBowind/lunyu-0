import type { BalanceReader } from '../../app/balance';
import { createFixtureViewerReader } from './viewer';

export { FIXTURE_VIEWER } from './viewer';

// App.tsx 仍从这里装配；议题 14 接入 GET /api/v1/me 后删除本文件。
export function createFixtureBalanceReader(): BalanceReader {
  return createFixtureViewerReader();
}
