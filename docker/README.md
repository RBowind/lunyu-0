# 测试库

PostgreSQL 跑在容器里，给集成测试与端到端用。端口、角色与库名跟原先的本机装法一致，
现有连接串不用改。

## 起停

```bash
docker compose up -d        # 起库（数据在内存里，停了就没了）
docker compose ps           # 看状态
docker compose down         # 停库
```

容器名固定是 `lunyu-postgres`，端口只绑定到宿主机的 `127.0.0.1:5432`，不对局域网开放。

## 三个库

| 库 | 谁用 | 怎么来 |
|---|---|---|
| `lunyu_test` | Go 集成测试 | 容器启动时建好；集成测试在里面建 `lunyu_integration` schema，跑仓库的迁移与种子 |
| `lunyu_e2e` | 端到端 | `docker/postgres/init/10-create-lunyu-e2e.sql` 在首次初始化时建；端到端起真服务时用 `LUNYU_AUTO_MIGRATE=true` 迁移 |
| `lunyu_dev` | 手工验证 | 同上；端到端不许写这个库，会把验证数据混进手工数据 |

## 连接串

| 变量 | 默认 | 说明 |
|---|---|---|
| `TEST_DATABASE_URL` | `postgres://born@127.0.0.1:5432/lunyu_test?sslmode=disable` | Go 集成测试读它，不设就用默认值 |
| `LUNYU_E2E_DATABASE_URL` | `postgres://born@127.0.0.1:5432/lunyu_e2e?sslmode=disable` | 端到端读它，不设就用默认值；库名必须带 `_e2e` 或 `_fix` 段 |

容器里的 `POSTGRES_HOST_AUTH_METHOD=trust`，所以连接串不带密码。

## 没有 psql 客户端时

端到端预置码与余额靠 `e2e/fixtures/database.ts` 里的 `psql`。宿主机器没装 `psql` 时，
它改用容器自带的 `psql`：`docker exec lunyu-postgres psql -U born -d lunyu_e2e …`。
容器名可以用 `LUNYU_E2E_DB_CONTAINER` 改。

## 端口被占

容器占用宿主机的 5432。原先用 Homebrew 装的 PostgreSQL 若还在跑，先停掉它：

```bash
brew services stop postgresql@17
launchctl disable gui/$(id -u)/sh.brew.postgresql@17
```

或者换个端口起容器，同时把两个环境变量指到新端口。
