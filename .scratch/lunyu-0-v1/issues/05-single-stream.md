# 05: 私聊会话与首轮流式

**What to build:** 点一位智者进私聊，发一句问题，智者应答逐字增长。含会话按智者定位、发送键变停止、一轮落库。模型走端口，先用可切换的假实现。

**Blocked by:** 02, 03

**Status:** ready-for-human

- [x] 发送到首字 p95 ≤ 2.5s（假实现首字延迟设 0.4s 时可复现测量）
- [x] 正文逐字连续增长，不出现先空后整段
- [x] 生成中发送键变停止，按下后该条定稿、不再追加
- [x] 连点发送只产生一轮，重复请求不重复建轮
- [x] 空输入被点只在原页提示，不跳页不发请求

## Comments

### 2026-12-02 验收记录

**实现范围**

- 服务端：`internal/domain/conversation`、`internal/app/conversation`、`internal/adapter/postgres`（会话仓储与在线智者档案）、`internal/adapter/llm/fake`、`internal/adapter/http`（三个接口与事件流）、`cmd/lunyu-api/main.go` 装配；迁移 `000003_create_conversations`、`000004_create_rounds`、`000005_create_messages`。
- 客户端：`src/contexts/conversation`（端口、SSE 解析、Zod 校验、私聊页与流式状态）、`/sages/:id` 路由替换占位页、首页点选直接进入。
- 身份缝：账号走 `Authorization: Bearer dev:<accountRef>`，游客走 `X-Guest-Id`，写入 `owner_type` / `owner_key`；本票据不建 accounts/wallets 表，不做计费、配额与资料门槛。

**验收对照**

| 判据 | 证据 | 结果 |
|---|---|---|
| 发送到首字 p95 ≤ 2.5s | `e2e/chat.spec.ts` 真后端 + 假模型首字延迟 400ms，三轮 465/470/463ms，三次均 ≤2.5s（样本 n=3，不计算 p95）；证据 `e2e/artifacts/chat-latency.json` | 通过 |
| 正文逐字连续增长 | 同上逐片采样 2/14/26/38/52/64/76/88；组件测试「流式时发送键变停止，正文逐片增长」 | 通过 |
| 生成中发送键变停止，按下后不再追加 | 组件测试「按下停止后该条不再追加，发送键恢复」；端到端按下停止后 500ms 文本不变且不含后备段落 | 通过 |
| 连点只产生一轮，重复请求不重复建轮 | 组件测试「连点发送只产生一轮请求」；用例测试与接口测试覆盖同 requestId 409、同会话生成中 409 | 通过 |
| 空输入只在原页提示，不发请求 | 组件测试「空输入只在原页提示，不发请求」，提示 `先写一句再发送`，请求数 0 | 通过 |

**状态机覆盖**

- 应答：占位 `thinking` → 首字置 `speaking` 并写 `first_text_at` → 有正文收尾 `done` 且轮 `settled`；首字前失败、空应答、使用者停止均定稿 `cut`、轮 `paused`，不结清。
- 使用者停止即断开事件流：服务端在请求上下文取消后换不受取消影响的上下文落定，并停止上游；不自动重连。
- 重试续写、`POST /rounds/{id}/continue`、向上翻页加载更多属议题 07/13，本票据未实现；停止后停留在 `paused` 等待后续议题接管。

**偏离与留债**

- `round_settled.balanceFish` 下发 `null`、`chargedCount` 为 0：计费与余额归议题 08/09/14，本票据不建流水与余额表。
- 群聊、追问、点名（议题 10/13）未实现；`POST /conversations` 已支持 group 建会话，但群聊开轮返回 `UNSUPPORTED_REQUEST`。
- 游客配额界面与游客提醒条未接：客户端按 `dev:` 账号缝取会话，游客身份已由服务端支持，等 08/09 接入。
- 私聊断流的「重试」「就这样吧」与行内说明属议题 07；本票据停止后只保留已写正文为 `cut`，不提供重试入口。
- 附录 B 未给「空输入提示」与「历史取回失败」的固定文案，分别用了 `先写一句再发送`、`历史记录没取到 / 网络断了。点重试再取一次。`，待文案表补齐。
- 设计稿 S02.2 同时带游客条与账号余额位；本页空态按状态矩阵取「肖像、姓名、身份、生卒、欢迎语、三条引导」，账号态显示余额与主态输入位，未画游客条（游客条归 08/09）。

**命令与结果**

- `go test ./... -count=1`：全部通过（含 `TEST_DATABASE_URL` 默认连 `lunyu_test` 的存储层集成测试）。
- `go vet ./...`：通过。
- `pnpm exec tsc --noEmit`、`pnpm exec vitest run`（43 条）、`pnpm exec eslint src e2e vite.config.ts playwright.config.ts`、`pnpm exec vite build`：通过。
- `pnpm exec playwright test`：16 条通过，含私聊逐字增长、停止与首字三次全部达标（n=3）。
- `node tools/gate.mjs`：四项全绿。
- 已在 worktree 合并 `feat/v1-integration`（含议题 04 的 4 个提交），冲突仅 `src/test/renderApp.tsx`，已按双方签名合并（同时支持 `renderApp(entries, options)` 与 `renderApp({ viewer })`）。

