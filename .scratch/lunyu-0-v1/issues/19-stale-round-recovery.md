# 19: 开轮前把残留轮就地回收

**What to build:** 每次开轮前，把本会话里 `status='generating'` 且 `updated_at` 早于 120 秒的轮置为
`halted`，把 `status='paused'` 的轮也置为 `halted`。不另起后台清扫任务。
现状：开轮前只查重复的 requestId 与是否已有生成中的轮，超时的轮一直停在 `generating`，
会话因此再也开不了新轮。

**Contract:** techspec §4.5 第 3 条
**Evidence:** `internal/app/conversation/start_round.go` 的 `Execute` 没有残留判定；
`internal/adapter/postgres/conversation_repository.go` 也没有按 `updated_at` 取轮的方法。

**Category:** bug
**Status:** needs-triage
