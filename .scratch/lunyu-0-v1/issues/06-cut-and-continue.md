# 06: 断流与续写

**What to build:** 生成中途断掉时，已写正文保留落定，行内给出说明与两个出口。重试从断口继续，不重复已经出现过的字，也不新增一条应答。

**Blocked by:** 05

**Status:** ready-for-human

- [x] 假实现触发中途断流后，该条定稿为未说完，轮停在暂停状态
- [x] 行内说明与两个出口同时出现，不自动重连
- [x] 重试只续写，前后文本拼接后与一次完整生成的结果逐字相同
- [x] 选「就这样吧」后该条定稿，本轮结清

## Comments

- 服务端：`POST /api/v1/rounds/{id}/continue` 支持 `retry` 与 `next`。`retry` 校验轮为暂停、应答属于该轮且为未说完，续写追加到同一行后定稿并结清；`next` 保持未说完直接结清。仅 single，群聊返回 400 `UNSUPPORTED_REQUEST`；续写不写计费流水。
- 模型端口：`GenerateRequest.Written` 携带已写正文，假生成器生成完整文本后跳过前缀；断流开关只在首次生成生效，拼接结果与一次生成逐字相同。
- 客户端：`seat_done.status=cut` 或流内 `error` 后停在暂停态，不自动重连；原条下显示行内说明与「重试」「就这样吧」。重试调用续写接口，把增量接回同一条，不新增气泡、不重发问题；再次断流回到暂停说明。选「就这样吧」后刷新历史并收起两个出口。
- 证据：`internal/app/conversation/continue_round_test.go`、`internal/adapter/http/conversations_test.go`（SSE 顺序）、`internal/adapter/llm/fake/generator_test.go`、`src/contexts/conversation/ui/useRoundStream.test.tsx`、`src/contexts/conversation/ui/SageChatPage.test.tsx`。
- 验证：`go vet ./...`、`TEST_DATABASE_URL=…/lunyu_wt_06 go test ./... -count=1`、`pnpm exec tsc --noEmit`、`pnpm exec vitest run`（56 通过）、`pnpm exec eslint src e2e vite.config.ts playwright.config.ts`、`pnpm exec vite build`、`node tools/gate.mjs` 全绿。
- 遗留：历史消息不带 `roundId`，刷新后暂停轮只保留正文、不再显示两个出口；群聊续轮归议题 12，计费归议题 09。