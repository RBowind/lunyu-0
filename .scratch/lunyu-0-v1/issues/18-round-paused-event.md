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
**Status:** ready-for-human

- [x] 中断时事件流在 `seat_done`（status=cut）之后补一帧 `round_paused`，载荷为 `{"roundId":"...","messageId":"..."}`，流在此结束
- [x] 私聊、群聊与 `continue` 的三条暂停路径都下发
- [x] 集成用例按事件名、载荷与先后顺序断言

## Comments

- 服务端：`EventSink` 新增 `RoundPaused(roundID, messageID)`，`sseSink` 以 `event: round_paused` 下发。触发点在 `seatStream.cutSeat`、`ContinueRound.cutGroup` 与单聊续写的 `cut`；顺序恒为 `seat_done(cut)` → `round_paused` → `error`，流在此结束。开轮、群聊续轮与单聊续轮共用这三处。
- 客户端：`streamEvent.ts` 与 `streamProtocol.ts` 增加 `round_paused` 解析；`useRoundStream`、`useGroupRound` 以该事件进暂停态，`seat_done(cut)` 不再单独作为暂停依据。
- 证据：`internal/integration/api_test.go` 的「上游没送来首字 › 轮停在暂停」按事件名、载荷与顺序断言（对应审查 N-7）；`internal/adapter/http/conversations_test.go` 断言 `seat_done`、`round_paused`、`error` 三帧顺序；`src/contexts/conversation/adapters/http/streamProtocol.test.ts` 与 `ui/useRoundStream.test.tsx` 覆盖解析与进暂停态。
- 验证：`node tools/gate.mjs`、`go vet ./...`、`TEST_DATABASE_URL=…/lunyu_fix_a go test ./... -count=1`、`pnpm exec tsc --noEmit`、`pnpm exec vitest run`、`pnpm exec eslint src e2e vite.config.ts playwright.config.ts`、`pnpm exec vite build` 全绿。
