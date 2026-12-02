import type { BalanceReader } from '../../app/balance';
import type { Balance } from '../../domain/balance';

// 待议题 14 接入 GET /api/v1/me 后，用真实账号余额适配器替换本文件，并删除这个常量。
export const FIXTURE_BALANCE_FISH = 10_000;

export function createFixtureBalanceReader(): BalanceReader {
  return {
    read: (): Balance => ({ kind: 'authed', fish: FIXTURE_BALANCE_FISH }),
  };
}
