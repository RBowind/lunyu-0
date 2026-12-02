# 23: 私聊与群聊补游客提醒条

**What to build:** 私聊与群聊顶部给游客提醒条，写明还剩几次、右侧给「登录」；
私聊输入位的占位写成「还剩 {剩余} 次，问点要紧的」。
现状：两屏都没有提醒条，私聊输入位一律是「说点什么」。

**Contract:** PRD 附录 B（S02.6、S03.6 两行）
**Evidence:** `src/contexts/conversation/ui/SageChatPage.tsx` 与
`src/contexts/conversation/ui/GroupChatPage.tsx` 全文没有游客提醒条，
游客提醒条只出现在首页（`HomePage.tsx`）。

**Category:** bug
**Status:** ready-for-human

- [x] 私聊顶部有游客提醒条：写明剩余次数，右侧「登录」（S02.6）
- [x] 群聊顶部有游客提醒条：写明剩余次数，右侧「登录」（S03.6）
- [x] 私聊游客态输入位的占位与可访问名都是「还剩 {剩余} 次，问点要紧的」
- [x] 账号态不出现提醒条，余额位照常

## Comments

### 2026-12-02 修复记录

**实现**

- `src/contexts/account/ui/GuestBar.tsx`：提醒条收成一处，三屏共用 `ly-guestbar` 样式与「登录」出口；文案由 `src/contexts/account/domain/viewer.ts` 的 `guestChatBarText`、`guestComposerText` 生成，数值取自 `GET /api/v1/me` 的 `guestRemaining`。
- `SageChatPage`：提醒条落在 `.scroll` 首行，加载、历史失败、空态与对话态都在；输入位占位与 `aria-label` 用同一句。登录走 `useSignIn`（议题 14 的端口），页面传了 `onLogin` 时优先用它。
- `GroupChatPage`：提醒条同样落在 `.scroll` 首行；群聊占位保持「追问，或 @ 一位智者」。
- `HomePage` 换成同一个 `GuestBar`，删掉重复的内联结构。

**证据**

| 判据 | 证据 | 结果 |
|---|---|---|
| 私聊游客提醒条与占位 | 组件测试「私聊顶部写明剩余次数并可登录，输入位与提醒条文案按附录 B」；`e2e/guest-quota.spec.ts`「游客进私聊：顶部提醒条写明剩余次数并可登录，输入位占位写剩余次数」 | 通过 |
| 群聊游客提醒条 | 组件测试「顶部提醒条写明剩余次数并可登录，输入框与发送按钮不同名」 | 通过 |
| 账号态不出现提醒条 | 首页登录用例断言提醒条文案在登录后消失 | 通过 |

**命令与结果**

- `pnpm exec vitest run`：155 条通过。
- `pnpm exec playwright test`（18121/4221、`lunyu_fix_b`）：36 条通过。
- `node tools/gate.mjs` 四项全绿；`pnpm exec tsc --noEmit`、`pnpm exec eslint src e2e vite.config.ts playwright.config.ts`、`pnpm exec vite build` 通过。

**留债**

- 设计稿 S02.6、S03.6 未重导（`prd.md` 附录 B 已登记该缺口），画面以文案表为准。
