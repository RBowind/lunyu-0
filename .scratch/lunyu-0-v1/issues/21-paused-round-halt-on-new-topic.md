# 21: 轮暂停期间发新话题，旧轮提前终止

**What to build:** 暂停中的轮还没定下结论时，使用者又发了一句新话题，
服务端把旧轮定为提前终止（`halted`）并保留已生成的内容。
现状：旧轮永远停在 `paused`，`rounds` 里同时留着一条暂停轮与一条生成轮，
下一轮开不起来。

**Contract:** techspec §4.2 群聊一节（轮暂停期间使用者发新话题）
**Evidence:** `internal/app/conversation/start_round.go` 的 `Execute` 没有处理已存在的暂停轮。

**Category:** bug
**Status:** ready-for-human

## Comments

- 2026-12-02 已由议题 12 实现：开轮前把本会话 `paused` 轮置 `halted` 并保留已写正文；该逻辑在审查修复中并入 `ReclaimStaleRounds`。用例见 `internal/app/conversation` 的暂停轮让位测试。
