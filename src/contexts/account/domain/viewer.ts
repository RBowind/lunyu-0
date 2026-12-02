// 首页等屏共用的账户视图。议题 14 接入 GET /api/v1/me 后由服务端下发同形值。
// 附录 A：一条智者应答计 40 鱼元，余额不足一条时首页转鱼元不足态。
export const FISH_PER_ANSWER = 40;

export type Viewer =
  | { readonly authed: true; readonly balanceFish: number; readonly guestRemaining: null }
  | { readonly authed: false; readonly balanceFish: null; readonly guestRemaining: number };

export function isQuotaInsufficient(viewer: Viewer): boolean {
  return viewer.authed && viewer.balanceFish < FISH_PER_ANSWER;
}
