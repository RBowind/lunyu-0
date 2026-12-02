# 20: 轮生成中刷新 updated_at

**What to build:** 轮在生成期间至少每 10 秒刷新一次 `rounds.updated_at`，
残留判定才有依据（见议题 19）。现状：`updated_at` 只在建轮时写一次，
生成中不再变化，残留轮永远达不到「早于 120 秒」的判定条件。

**Contract:** techspec §3 `rounds.updated_at`
**Evidence:** `internal/adapter/postgres/conversation_repository.go` 里没有定时刷新的写法。

**Category:** bug
**Status:** needs-triage
