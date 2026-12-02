# 16: 邀请码、兑换码与补额抽屉

**What to build:** 补额只走码：邀请码同一账号一次、兑换码全局一次，入账后余额立即更新。入口在首页鱼元不足态与额度不足弹窗，抽屉内可输码兑换。

**Blocked by:** 09, 14

**Status:** ready-for-agent

- [x] 同一邀请码第二次提交同一账号返回已用过，不重复入账
- [x] 同一兑换码被第二个账号使用时返回已用过
- [x] 兑换成功入账 50,000 或 10,000，余额与流水同时更新
- [x] 没有付费入口；兑换失败不写流水并在抽屉内提示原因

## Comments

- 迁移 `000010_create_codes`：`invite_codes`（默认 50,000）、`redeem_codes`（默认 10,000）与 `code_redemptions`。唯一性靠部分唯一索引：invite 上 `(code, account_id)`、redeem 上 `(code)`。码在领域层归一化（去空格、转大写、长度 1–64、可打印 ASCII）。
- `POST /api/v1/codes/redeem` 先保证账号存在，再在一条事务里写兑换记录、账本（`kind=invite|redeem`、`ref_type=code`、`idempotency_key` 取兑换记录 id）与 `wallets.balance_fish`；唯一冲突由 `insert ... on conflict do nothing` 的 `RowsAffected` 判定，返回 409 `CODE_USED`，不先查后写。作废或不存在返回 404 `CODE_INVALID`；账号与出口各按内存滑动窗口限流（10/账号/分、30/出口/分），超限 429 `RATE_LIMITED`。
- 客户端新增 `src/contexts/wallet`：`TopUpPort` 适配器、`WalletProvider`（兑换成功后失效 `/me` 查询）与 `TopUpDrawer`。入口只接首页鱼元不足态的「补额」、私聊与群聊额度弹窗的「去补额」；抽屉里没有付费入口，文案为「补额走邀请码或兑换码，不设充值。一个码只能用一次。」
- 测试：领域（大小写、长度、金额）、用例（账号归一化、错误透传、失败不触仓储）、postgres 集成（同账号重复、跨账号、全局兑换码、作废、并发只成功一次、余额与流水一致）、HTTP（200/404/409/429/401 与返回体）、客户端（适配器映射、抽屉成功与失败、首页与两个对话页入口）、e2e（首页不足态兑换邀请码后余额恢复、同码 409、兑换码全局一次、无效码 404 不写流水）。
