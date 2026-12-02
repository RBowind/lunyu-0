# 09: 鱼元余额与按条计费

**What to build:** 账号有余额与流水，每位智者的应答在首字到达时计一条 40 鱼元，条件扣减保证不透支。余额不足一条时首页与对话页转补额，不在对话流里补字。

**Blocked by:** 08

**Status:** ready-for-human

- [x] 首字到达计一条 40，首字前失败不计，停止或出错已出首字照计不退
- [x] 并发两次开轮不会把余额扣成负数，第二个请求按余额不足处理
- [x] 余额不足一条时输入位转虚线、主行动变补额，不创建轮
- [x] 界面在轮末一次性刷新余额，流式过程中不跳数

## Comments

- 计费挂在 `StartRound.streamSeat` 的首个正文分片：先调钱包用例 `ChargeAnswer`，扣成才写 `first_text_at` 并追加正文；余额不足时这段字不落库，该位定稿中断、余下座位定稿中断、轮结清为 `halted`。
- 钱包侧新增 `internal/domain/wallet` 规则（一条 40、`CanAfford`、`ChargeEntry`/`ChargeKey`）与 `internal/app/wallet` 用例（`ReadBalance`/`CheckAffordable`/`ChargeAnswer`），端口在 `adapter/postgres`。`WalletRepository.Charge` 在一条事务里先写计费键唯一的流水，再 `update wallets ... where balance_fish >= 40`；条件不满足回滚，流水一并撤掉，余额不会为负。同一应答重放按「已计过费」返回，不再扣。
- 开轮前账号先过 `CanAfford`，不足返回 `409 QUOTA_INSUFFICIENT` 且不建轮；游客不计费也不校验余额。`round_settled` 带真实 `balanceFish` 与 `chargedCount`（单聊 1、群聊按已计费座位数，halted 时为已计费数）。续写 `retry` 不再扣费，结清时同样带余额。
- 客户端：`round_settled` 契约增 `balanceFish`，新增 `quota-insufficient` 错误码映射 409；两个对话页在余额不足一条时把输入位换成虚线加补额，不发请求；轮末（settled 或 halted）一次性刷新 `/me`，流式过程中余额不动；halted 与 409 都弹 S02.5/S03.5 的说明浮层。
- 测试：领域与用例（首字计费、首字前不计、停止或出错照计、开轮前拒绝、并发只成一笔、chargedCount 累计、游客不计费、群聊每位一条、中途 halt、续写不重复计）、postgres 集成（并发扣减、幂等键、余额不为负、流水与余额同事务）、HTTP/SSE（`round_settled` 字段、`409 QUOTA_INSUFFICIENT`、群聊 halt 事件）、前端（契约解析、错误映射、轮末只刷一次、对话页虚线补额）、e2e（发一轮后余额 9,960、三轮后 9,880）。
- 门禁：`node tools/gate.mjs`、`go vet ./...`、`go test ./...`、`pnpm exec tsc --noEmit`、`pnpm exec vitest run`（107 条）、`pnpm exec eslint`、`pnpm exec vite build` 全过；`playwright test` 22 条全过（工作树端口 18099/4199）。
- 偏离与债：补额抽屉归议题 16，这里只有入口，点补额先收起说明浮层；空内容的智者应答不再渲染空行（halted 或首字前中断的占位座位）；`e2e/group.spec.ts`、`e2e/claim.spec.ts` 补了 `useExitIP`，避免共享回环地址跑满游客次数（测试基础设施，不改产品行为）；`e2e/account.spec.ts` 的余额断言改成本轮计费后的 9,960。
