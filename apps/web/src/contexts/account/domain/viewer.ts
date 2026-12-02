// 首页等屏共用的账户视图，由 GET /api/v1/me 下发。
// 附录 A：一条智者应答计 40 鱼元，余额不足一条时首页转鱼元不足态。
export const FISH_PER_ANSWER = 40;

export type Viewer =
  | {
      readonly authed: true;
      readonly balanceFish: number;
      readonly guestRemaining: null;
      readonly profileCompleted: boolean;
    }
  | {
      readonly authed: false;
      readonly balanceFish: null;
      readonly guestRemaining: number;
      readonly profileCompleted: false;
    };

// 未取到时按未知处理，页面显示「—」，不先当游客也不先当登录态。
export function isQuotaInsufficient(viewer: Viewer | null): boolean {
  return viewer !== null && viewer.authed && viewer.balanceFish < FISH_PER_ANSWER;
}

// 游客提醒条与私聊输入位的文案由附录 B 定死，只替换剩余次数。
export function guestChatBarText(remaining: number): string {
  return `还剩 ${String(remaining)} 次免费对话。登录后这些对话留在账号里`;
}

export function guestComposerText(remaining: number): string {
  return `还剩 ${String(remaining)} 次，问点要紧的`;
}
