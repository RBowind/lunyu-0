# 24: 群聊游客次数用尽要弹单键窗

**What to build:** 游客次数用尽时，群聊弹出「免费体验用完了」的单键窗，主行动是「去登录」，
错误不写进对话流。现状：私聊有这扇窗（`SageChatPage.tsx` 的 `GuestExhaustedDialog`），
群聊没有：`useGroupRound.ts` 只认 `quota-insufficient`，不认 `guest-exhausted`，
群聊游客用尽后按钮点了没有下文。

**Contract:** PRD 附录 B（「免费体验用完了」「去登录」）、ACC-0020、ACC-0031
**Evidence:** `src/contexts/conversation/ui/useGroupRound.ts` 的错误分支。

**Category:** bug
**Status:** ready-for-human

- [x] 群聊游客次数用尽（服务端 403 `GUEST_EXHAUSTED`）时弹「免费体验用完了」单键窗，主行动「去登录」
- [x] 该错误不写进对话流，输入位保持可用
- [x] 私聊与群聊共用同一扇窗，不各写一份

## Comments

### 2026-12-02 修复记录

**实现**

- `useGroupRound`：`startRound` 抛 `ConversationError('guest-exhausted')` 时与 `quota-insufficient` 同路处理——不进 `failure`、不写对话流，直接回 `idleState` 并回调 `onGuestExhausted`。
- `src/contexts/conversation/ui/GuestExhaustedDialog.tsx`：从 `SageChatPage` 抽成共用组件，私聊与群聊都渲染它，主行动「去登录」走 `useSignIn`（议题 14 的端口）。
- `GroupChatPage`：新增 `guestExhausted` 状态并在页尾渲染该窗。

**证据**

| 判据 | 证据 | 结果 |
|---|---|---|
| 群聊游客用尽弹单键窗 | 组件测试「游客次数用尽：弹单键窗『免费体验用完了』，错误不进对话流」：只有一个按钮且名为「去登录」，断流文案不出现 | 通过 |
| 错误不进对话流 | 同上用例断言问题原文与「这一轮没接住，已写的内容都留着。」都不在页面上 | 通过 |
| 私聊仍弹同一扇窗 | 私聊既有用例「弹单键窗，不把错误写进对话流，输入位仍可用」继续通过 | 通过 |

**命令与结果**

- `pnpm exec vitest run`：155 条通过；`pnpm exec playwright test`（18121/4221、`lunyu_fix_b`）：36 条通过。
- `node tools/gate.mjs` 四项全绿；`pnpm exec tsc --noEmit`、`pnpm exec eslint src e2e vite.config.ts playwright.config.ts`、`pnpm exec vite build` 通过。
