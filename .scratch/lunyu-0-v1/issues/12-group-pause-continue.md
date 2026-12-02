# 12: 群聊中断与续轮

**What to build:** 某位智者中断时本轮暂停，该位标「未说完」，余下座位不自动开跑。两个出口：重试他、让下一位接着，都恢复同一轮。使用者另起话题时该轮提前终止但保留已写内容。

**Blocked by:** 11, 06

**Status:** ready-for-human

- [x] 某位中断后轮停在暂停态，余下座位未开始，两个出口都在
- [x] 「重试他」续写该位后按顺序把余下座位跑完，不重复已出现内容
- [x] 「让下一位接着」跳过该位，从下一座位跑完
- [x] 暂停期间发新话题，该轮转提前终止且已写内容保留

## Comments

- 服务端：`POST /api/v1/rounds/{id}/continue` 放开群聊。`retry` 要求轮为暂停、应答属于本轮且为未说完；`ResumeRound` 后以已保存正文为 `Written` 续写同一行，再按座位顺序跑 `seat_order` 更大的余下座位。`next` 用 `ReopenRound` 把轮置回生成中，跳过该位直接跑余下座位。出口都恢复同一轮，结清带 `chargedCount` 与 `balanceFish`。`StartRound` 在建新轮前用 `HaltPausedRounds` 把本会话暂停轮置 halted，没轮到与正在写的占位定稿为中断，已写正文保留；续轮与开轮并发时靠轮状态与既有的生成中唯一索引互斥。新增仓储方法 `ListRoundMessages`、`ReopenRound`、`HaltPausedRounds`，无迁移。
- 计费与前序正文：`PauseRound` 记下已计费条数，暂停轮不再丢计费进度。重试的续写部分不重复计费；余下各席在首字各计一条。续写位若原本没有首字，则在本次首字补计一条。前序正文按座位累加已说完的各席，沿用议题 11 的 `Earlier`；`next` 的中断位没说完，不作为前序。
- 客户端：`useGroupRound` 增加 `paused` 态，记住本轮与没说完的那条；行内渲染「这一位没说完」与「重试他」「让下一位接着」，点任一出口走续轮接口并沿用流式展示，同一时刻至多一处「正在说」，结清后收起。暂停期间输入位仍可另起话题，发送按 `question` 开新轮，由服务端提前终止旧轮。
- 证据：`internal/app/conversation/continue_round_test.go`、`start_group_round_test.go`、`internal/adapter/postgres/conversation_integration_test.go`、`internal/adapter/http/conversations_test.go`（群聊 retry/next 的 SSE 顺序与 `round_settled`）、`src/contexts/conversation/ui/GroupChatPage.test.tsx`。
- 验证：`node tools/gate.mjs`、`go vet ./...`、`TEST_DATABASE_URL=…/lunyu_wt_12 go test ./... -count=1`、`pnpm exec tsc --noEmit`、`pnpm exec vitest run`（131 通过）、`pnpm exec eslint src e2e vite.config.ts playwright.config.ts`、`pnpm exec vite build` 全绿。
- 偏离：未加 e2e。现有假模型断流开关是全局的，余下座位从零生成时也会被切断，表达不了「余座跑完」；暂停与接续改由群聊页面组件测试、HTTP/SSE 集成测试与应用层测试覆盖。未新增 `round_paused` 事件，客户端按 `seat_done.status=cut` 与流结束推断暂停，私聊事件序列保持原样。
- 遗留：技术方案 §4.5 的「生成中超过 120 秒回收」未实现；刷新后历史消息不带轮状态，暂停轮不再显示两个出口；追问与点名轮中断后续轮只带 `Earlier`，不带 `RoundContext`；暂停轮若在结清失败时产生且没有任何未说完应答，两个出口都无法恢复（沿用私聊既有边界）。
