# 20: 轮生成中刷新 updated_at

**What to build:** 轮在生成期间至少每 10 秒刷新一次 `rounds.updated_at`，
残留判定才有依据（见议题 19）。现状：`updated_at` 只在建轮时写一次，
生成中不再变化，残留轮永远达不到「早于 120 秒」的判定条件。

**Contract:** techspec §3 `rounds.updated_at`
**Evidence:** `internal/adapter/postgres/conversation_repository.go` 里没有定时刷新的写法。

**Category:** bug
**Status:** ready-for-human

- [x] 轮在生成期间至少每 10 秒刷新一次 `rounds.updated_at`
- [x] 心跳只作用于 `generating` 轮，暂停/结清后自然停止
- [x] 用例锁住刷新后残留判定能区分在途与超时

## Comments

- `StreamConfig.HeartbeatInterval` 默认 10 秒；`seatStream.startHeartbeat` 在开轮循环、群聊续写与单聊续写期间起一个 goroutine，定时调用仓储 `TouchRound`（`update rounds set updated_at = $2 where id = $1 and status = 'generating'`），循环结束或上下文取消即停。
- 证据：`internal/adapter/postgres/conversation_integration_test.go` 的「生成中定时刷新 updated_at」，应用层 `round_recovery_test.go` 的心跳用例。
- 验证同议题 18。
