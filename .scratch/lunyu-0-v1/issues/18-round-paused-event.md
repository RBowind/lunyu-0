# 18: 轮中断时下发 round_paused

**What to build:** 一位中断时，事件流在 `seat_done`（status=cut）之后补一帧 `round_paused`，
载荷是 `{"roundId":"...","messageId":"..."}`，流在此结束。现状：服务端不下发这一帧，
客户端把未知事件当没看见，于是界面只能靠「这一位没说完」判断轮已暂停。

**Contract:** techspec §5 事件表（`round_paused`）、§4.2 群聊序列图
**Evidence:** `internal/adapter/http/conversations.go` 的 `sseSink` 没有该方法，
`internal/app/conversation/ports.go` 的 `EventSink` 也没有；
集成测试 `internal/integration/api_test.go` 的「上游没送来首字 › 轮停在暂停」用例
只拿到 `ack`、`seat_done`、`error` 三帧。

**Category:** bug
**Status:** needs-triage
