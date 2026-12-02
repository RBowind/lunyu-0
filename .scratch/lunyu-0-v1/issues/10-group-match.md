# 10: 群聊开桌与匹配

**What to build:** 提题页写一句话题，开一场之后阵容按话题定 3–7 位并固定在会话上。匹配中阵容条是占位，任何时刻不出现「0 位」；匹配不到给失败页与重试。

**Blocked by:** 05

**Status:** ready-for-human

- [x] 提题页提交空话题只在原页提示，不跳页不发请求
- [x] 匹配中阵容条为占位并说明正在匹配，不出现 0 位
- [x] 阵容人数落在 3–7，且与当轮实际应答人数一致
- [x] 匹配不到时显示失败说明与重试，不落库该轮

## Comments

- 提题页（`/group/new`）空话题只渲染页内提示 `先写一句你想聊的话题`，不发起会话创建请求；用例见 `src/contexts/conversation/ui/ComposePage.test.tsx`。
- 匹配中阵容条渲染 5 个占位头像与 `正在按话题匹配阵容`；`GroupChatPage` 的阵容条在座位为空时返回 null，因此不会出现「0 位」。用例见 `GroupChatPage.test.tsx`，端到端 `e2e/group.spec.ts` 断言页面上 `0 位` 出现次数为 0。
- 服务端一次选人后按 id 回表过滤，不足 3 位返回 `MATCH_EMPTY`，多于 7 位截到 7 位；阵容写入 `conversations.seats` 并在后续轮沿用。用例见 `internal/app/conversation/start_group_round_test.go`、`internal/adapter/http/conversations_test.go`。
- 「与当轮实际应答人数一致」用本轮实际生成的 seat 数与 `seat_done` 逐位断言：端到端按 `.ly-turn` 数等于阵容数、每条正文非空；单元测试断言每条应答的 `seat_order` 与座位一一对应。
- 匹配失败返回 422 `MATCH_EMPTY`，失败发生在建轮之前，该轮与使用者消息都不落库；页面显示 `这一批没有可论见的智者` 与「重试」，重试沿用原话题重发同一轮。用例见 `start_group_round_test.go` 的失败回滚与 `GroupChatPage.test.tsx` 的重试用例。
- 验证：`pnpm exec tsc --noEmit`；`pnpm exec vitest run`（13 个文件 72 例）；`pnpm exec eslint src e2e vite.config.ts playwright.config.ts`；`pnpm exec vite build`；`go vet ./...`；`TEST_DATABASE_URL=...lunyu_wt_10 go test ./... -count=1`；`LUNYU_E2E_API_PORT=18090 LUNYU_E2E_WEB_PORT=4190 LUNYU_E2E_DATABASE_URL=...lunyu_wt_10 pnpm exec playwright test`（18 例）；`node tools/gate.mjs` 全绿。
