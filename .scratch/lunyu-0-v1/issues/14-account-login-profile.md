# 14: 账号登录接入与资料浮层

**What to build:** 接入账号体系完成登录，本服务只校验凭证并取账号标识。首次进入对话前弹一次资料浮层，填昵称与头像标记；资料不全不能发送。账号首次创建入账 10,000 鱼元。

**Blocked by:** 03

**Status:** ready-for-agent

- [x] 登录后回到进入前的位置，本服务不出现登录页
- [x] 首次进入对话前弹资料浮层，填完不再出现；昵称上限 12 字
- [x] 资料不全时发送被拒并引导到浮层，不产生请求
- [x] 账号首次创建与 10,000 鱼元入账在同一事务内完成

## Comments

2026-12-02 实现（impl-14-account，分支 ticket/14-account-login-profile）

- 迁移 000006–000008：accounts（account_ref 唯一；昵称 1–12 字；头像标记取 鱼/墨/问/论/席/灯；资料完成时昵称与标记必须齐全）、wallets（与账号一对一）、ledger_entries（idempotency_key 唯一，append-only）。
- 开户：Provision 在一条事务里插 accounts、建 wallets、写 grant_initial +10,000 流水；流水键为「账号标识 + grant_initial」，并发同标识只入账一次（集成测试 8 路并发）。余额写入只有 wallet_repository.go 的 grantInitial，只被开户事务调用，与流水同事务。重复请求只读返回余额，不重复入账。
- 服务端：GET /api/v1/me 账号返回 {authed:true,balanceFish,guestRemaining:null,profileCompleted}，游客返回 balanceFish=null、guestRemaining 来自 GuestQuota 端口；POST /api/v1/me/profile 校验昵称非空且 ≤12 字、标记六值之一，写 profile_completed_at；开轮入口对账号校验资料，未完成返回 403 PROFILE_INCOMPLETE，不建轮、不写任何东西（游客不过这道关）。
- 客户端：Viewer 改由 /api/v1/me 查询，保留 useViewer 调用面；未取到时返回 null，余额位显示「—」，不先闪游客条或 10,000。首页游客条「登录」调用 dev 登录端口静默写入本地凭证，成功后原地刷新 /me，不跳页。资料浮层首次进入对话自动弹一次，昵称上限 12 字、六个单字标记，填完才可发送；资料不全点发送只开浮层、不产生请求。账号标识与游客标识存 localStorage，刷新后仍在。
- 测试注入口：e2e 仍可写 __LUNYU_TEST_FIXTURES__.viewer（04 的十八态基准依赖它），产品不提供调试路由。
- 验证（合并 feat/v1-integration 后重跑）：go vet ./...；TEST_DATABASE_URL=postgres://born@127.0.0.1:5432/lunyu_wt_14?sslmode=disable go test ./... -count=1；pnpm exec tsc --noEmit；pnpm exec vitest run（77 项，含 07 的用例）；pnpm exec eslint src e2e vite.config.ts playwright.config.ts；pnpm exec vite build；LUNYU_E2E_API_PORT=18094 LUNYU_E2E_WEB_PORT=4194 LUNYU_E2E_DATABASE_URL=… pnpm exec playwright test（19 项，含 07 的历史用例）；node tools/gate.mjs 四项全绿。
- 遗留与偏离：
  - 游客剩余次数仍是占位：internal/adapter/memory/guest_quota.go 按设备标识散列到 0–3，08 合并后换真实计数并删除该文件。
  - 游客次数用尽的弹窗与「去登录」入口还不存在（属 08），本次只接首页游客条的登录。
  - 登录认领游客会话（/me/claim-guest）未做。
  - 资料浮层设计源没有画面（docs/prd.md 已登记缺口），按对话框与控件令牌搭建，待设计补图。
  - vite.config.ts 的 /api 与预览端口改为读 LUNYU_E2E_API_PORT / LUNYU_E2E_WEB_PORT：基线「端到端端口可覆盖」提交当时只改了 playwright.config.ts；feat/v1-integration 已补齐同一处，合并时以集成分支版本为准。
  - 新访客默认游客态（与设计源一致），home.spec 与 visual.spec 先点登录再比对 S01.1 主态。
