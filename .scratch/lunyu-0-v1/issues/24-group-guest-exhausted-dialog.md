# 24: 群聊游客次数用尽要弹单键窗

**What to build:** 游客次数用尽时，群聊弹出「免费体验用完了」的单键窗，主行动是「去登录」，
错误不写进对话流。现状：私聊有这扇窗（`SageChatPage.tsx` 的 `GuestExhaustedDialog`），
群聊没有：`useGroupRound.ts` 只认 `quota-insufficient`，不认 `guest-exhausted`，
群聊游客用尽后按钮点了没有下文。

**Contract:** PRD 附录 B（「免费体验用完了」「去登录」）、ACC-0020、ACC-0031
**Evidence:** `src/contexts/conversation/ui/useGroupRound.ts` 的错误分支。

**Category:** bug
**Status:** needs-triage
