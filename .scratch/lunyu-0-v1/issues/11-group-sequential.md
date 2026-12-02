# 11: 群聊顺序生成

**What to build:** 阵容按座位顺序逐位生成，后一位看得见前几位已落定的正文。同一时刻只有一处「正在说」，其余座位「思考中」。每个座位各计一条。

**Blocked by:** 10, 09

**Status:** ready-for-human

- [x] 同屏同一时刻只有一处「正在说」，其余为「思考中」
- [x] 第 N 位生成的上下文包含本轮前 N−1 位已落定正文（用可核对的提示词断言）
- [x] 一位说完自动接下一座位，无人工干预
- [x] 每个座位各写一条 40 鱼元流水，轮末一次性显示余额变化

## Comments

- 生成请求新增前序正文：`GenerateRequest.Earlier []SeatSpeech`（座位号、智者名、这一位已落定的正文）。`streamSeats` 每席生成结束拿到已写正文，攒进 `Earlier` 再开下一席，因此第 N 席的请求里是第 1..N−1 席的定稿正文。续写前缀仍走 `Written`，两处不混用；`History` 不动。
- `streamSeat` 返回这一位已落定的正文（`(string, bool)`），`AppendMessageText` 成功才累加，所以下半截中断的座位不会被后一席当成完整发言；失败即 `return nil`，后续座位不生成（现状保留）。
- 假模型把收到的前序正文写进正文（`前面说到：孔子「…」；老子「…」。`），HTTP 层因此能断言第 N 席带前一位智者姓名，端到端证明前序正文进了提示词。
- 客户端：`seat_start` 到达即把该席置「正在说」（依据 PRD ACC-0025），`seats` 之后未轮到的座位一律「思考中」，`seat_done` 清标签、下一席 `seat_start` 自动接替；轮末按 `round_settled` 刷一次余额，流式过程中不动。
- 计费复用 09 的路径：每位首字扣一条 40，座位各挂各的应答消息，`chargedCount` 等于已计费座位数，轮末一次结清带 `balanceFish`。
- 测试：用例层断言第 1 席 `Earlier` 为空、第 2 席含孔子定稿、第 3 席含孔子与老子定稿、每席 `Written` 为空、三条流水各挂对应应答消息；HTTP/SSE 逐事件跟踪「只有一位在说」，并断言第 N 席正文带前一位智者姓名；postgres 集成断言座位消息 `seat_order` 1..N、正文非空；前端受控端口测试断言「正在说」恒为 1、「思考中」在未轮到时可见、说完自动接替、结清阶段余额只刷新一次；新增 `e2e/group-round.spec.ts`（登录态，采样「正在说」数量恒为 1、`.ly-turn` 数等于阵容数、正文非空、轮末余额减 40×座位数）。
- 门禁：`node tools/gate.mjs`、`go vet ./...`、`TEST_DATABASE_URL=… go test ./... -count=1`、`pnpm exec tsc --noEmit`、`pnpm exec vitest run`（108 条）、`pnpm exec eslint src e2e vite.config.ts playwright.config.ts`、`pnpm exec vite build` 全过；`pnpm exec playwright test` 23 条全过（工作树端口 18111/4211）。
- 偏离与债：`Earlier` 只在群聊首轮生成时填充，`continue_round.go` 的续写不传（群聊续轮本议题未开，续写仍只认 `Written`）；假模型的承接行按 12 字截断，只为可断言，不模拟真实模型；议题 12 的暂停语义与议题 16 的补额抽屉未动。
