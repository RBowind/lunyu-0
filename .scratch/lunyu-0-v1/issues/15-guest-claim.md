# 15: 游客会话认领

**What to build:** 游客登录后，把该游客名下的会话改挂到账号，历史留在账号里，重复认领不重复改挂，游客次数不返还。

**Blocked by:** 08, 14

**Status:** ready-for-agent

- [x] 登录后认领，游客期间发起的会话出现在账号历史里
- [x] 重复提交认领返回 0，不重复改挂
- [x] 认领前后会话内容逐条一致，不合并、不删除
- [x] 认领后游客可用次数不恢复

## Comments

- 2026-12-02：`POST /api/v1/me/claim-guest` 只认账号凭证（`Authorization: Bearer dev:<ref>`），游客凭证与无凭证 401 `UNAUTHENTICATED`；`guestId` 空白或请求体解不开 400 `INVALID_INPUT`。事务内只执行一条 `update conversations set owner_type='account', owner_key=$2 where owner_type='guest' and owner_key=$1`，返回受影响行数；已改挂的行不再命中，重复提交返回 `{"claimed":0}`。不合并、不删除、不新建会话，也不碰 `guest_devices` 与 `guest_ip_usage`。会话 `owner_key` 存账号标识，与开轮归属同一套键，认领后 `POST /conversations` 的最近会话查询直接取到该会话。
- 2026-12-02：客户端 `useSignIn` 在写入账号标识之前取游客标识，登录成功后调用一次认领；认领失败只保留游客归属，不阻塞登录。随后失效 `['account','me']` 与 `['conversation']` 前缀，回到同一智者重新取会话即拿到已认领会话。未改 wallets/ledger 与游客计数语义。
- 2026-12-02：验证：`go test ./... -count=1` 含应用层 fake 仓储 5 项、postgres 集成 5 项（游客两个会话与账号已有同智者会话认领后都归账号、重复认领 0、消息逐条一致、两侧计数不变）、HTTP 6 项（200 计数、重复 0、无凭证 401、游客凭证 401、`guestId` 空白 400、坏 JSON 400）；`vitest run` 88 项（认领适配器 4 项、`useSignIn` 2 项、登录后仍取到游客标识 1 项）；`playwright test e2e/claim.spec.ts` 过（游客发一轮 → 登录返回 claimed 1 → 补资料后同一智者仍见该轮问答 → 重复认领 0 → 刷新仍在）；`node tools/gate.mjs`、`go vet ./...`、`tsc --noEmit`、`eslint src e2e ...`、`vite build` 全绿。提交 3d6170e；并入时 `feat/v1-integration` 仍在 26cfeb4（议题 10 合并未落），因此没有合并提交。
