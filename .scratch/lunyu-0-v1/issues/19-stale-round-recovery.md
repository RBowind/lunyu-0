# 19: 开轮前把残留轮就地回收

**What to build:** 每次开轮前，把本会话里 `status='generating'` 且 `updated_at` 早于 120 秒的轮置为
`halted`，把 `status='paused'` 的轮也置为 `halted`。不另起后台清扫任务。
现状：开轮前只查重复的 requestId 与是否已有生成中的轮，超时的轮一直停在 `generating`，
会话因此再也开不了新轮。

**Contract:** techspec §4.5 第 3 条
**Evidence:** `internal/app/conversation/start_round.go` 的 `Execute` 没有残留判定；
`internal/adapter/postgres/conversation_repository.go` 也没有按 `updated_at` 取轮的方法。

**Category:** bug
**Status:** ready-for-human

- [x] 开轮前在同一仓储事务里把 `generating` 且 `updated_at` 早于 120 秒的轮置 `halted`，对应未定稿消息置 `cut`
- [x] `paused` 轮一并置 `halted`，与议题 12 的「另起话题时提前终止」合并成一处
- [x] 回收后同会话可以开新轮；未超时的生成中轮不被回收
- [x] 不新增后台清扫任务

## Comments

- 仓储：`ReclaimStaleRounds(ctx, conversationID, staleBefore, at)` 单事务执行两条语句，未定稿（thinking/speaking）消息定稿为 `cut`，`paused` 或 `generating && updated_at < staleBefore` 的轮置 `halted` 并写 `settled_at`/`updated_at`；原 `HaltPausedRounds` 合并删除。
- 用例：`StartRound.Execute` 在 requestId 去重之后、生成中判定之前调用回收，窗口由 `StaleRoundAfter = 120s` 给出。证据：`internal/adapter/postgres/conversation_integration_test.go` 的「超时的生成中轮被回收…随后可以开新轮」「未超时的生成中轮不回收」，应用层`internal/app/conversation/round_recovery_test.go` 的「残留轮回收」。
- 验证同议题 18。
