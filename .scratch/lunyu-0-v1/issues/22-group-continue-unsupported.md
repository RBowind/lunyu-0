# 22: 群聊的「重试他」与「让下一位接着」要有服务端通路

**What to build:** 群聊一位中断后，「重试他」续写该位并按座位顺序跑完余下座位，
「让下一位接着」把该位定为未说完、从下一座位跑完余下座位。
现状：客户端已经把这两个出口接上（`GroupChatPage.tsx` 的 `retrySeat` 与 `nextSeat`），
但服务端 `ContinueRound` 只接私聊，群聊请求一律回 400 `UNSUPPORTED_REQUEST`，
两个按钮点了没有下文。

**Contract:** techspec §5 `POST /api/v1/rounds/{id}/continue`、§4.2 群聊一节
**Evidence:** `internal/app/conversation/continue_round.go` 里 `item.Kind != KindSingle` 即拒绝；
客户端用例 `src/contexts/conversation/ui/GroupChatPage.test.tsx` 只验到请求发出为止。

**Category:** bug
**Status:** ready-for-human

## Comments

- 2026-12-02 已由议题 12 实现：群聊 `retry` / `next` 走同一 `POST /api/v1/rounds/{id}/continue`，按座位续跑余下座位；用例见 `internal/app/conversation/continue_round_test.go` 与 `internal/adapter/http` 的群聊续轮用例。
