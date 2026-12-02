import type { ViewerReader } from './viewer';

// AppProviders 仍按旧名装配；议题 14 接入 GET /api/v1/me 后统一改用 ViewerReader。
export type BalanceReader = ViewerReader;
