# 论鱼 demo 部署

目标平台是 Fly.io，两个 app 与一个单节点 Fly Postgres 都在 `hkg`。公网只开 `lunyu-web`，`lunyu-api` 只在 Fly 私网 `lunyu-api.internal:8080` 上可达。

## 定位

这是 demo 环境，不是生产环境。

- 模型是假实现，`LUNYU_LLM=fake`，没有真实供应商。
- 登录是开发适配器，只解析 `Authorization: Bearer dev:<accountRef>`，不校验凭证。
- 游客设备标识与出口地址直接取请求头，可以伪造；游客会话认领只凭游客标识。
- 数据在单节点 Fly Postgres 上，没有高可用；迁移不可逆时先备份。

## 组件

| app | 镜像 | 规格 | 暴露 | 健康检查 |
|---|---|---|---|---|
| `lunyu-api` | `services/api/Dockerfile` | `shared-cpu-1x` / 256 MB | 仅 Fly 私网，容器端口 8080 | `/healthz` |
| `lunyu-web` | `apps/web/Dockerfile` | `shared-cpu-1x` / 256 MB | 公网 80/443，强制 HTTPS | `/healthz` 反代到 API |
| `lunyu-db` | Fly Postgres | `shared-cpu-1x` / 512 MB / 1 GB 卷 | 仅 Fly 私网 | `pg_isready` |

`lunyu-web` 的 nginx 把 `/healthz` 反代到 `${LUNYU_API_UPSTREAM}/healthz`，外部 uptime、Fly 健康检查与冒烟都以它为准。

## 一次性开通

需要 `flyctl`、已登录的 Fly 账号与目标组织名。app 名全局唯一；若 `lunyu-api` 或 `lunyu-web` 已被占用，同时改两个 `deploy/fly/*.toml` 与本文命令。

```sh
fly apps create lunyu-api --org <org>
fly apps create lunyu-web --org <org>

fly postgres create \
  --name lunyu-db \
  --org <org> \
  --region hkg \
  --initial-cluster-size 1 \
  --vm-size shared-cpu-1x \
  --vm-memory 512 \
  --volume-size 1 \
  --enable-backups

fly postgres attach lunyu-db --app lunyu-api --yes
```

`attach` 会创建 `lunyu_api` 数据库和同名数据库账号，并把连接串写入 `lunyu-api` 的 `DATABASE_URL` secret。服务端先读 `LUNYU_DATABASE_URL`，为空时读 `DATABASE_URL`。

可选告警地址：

```sh
fly secrets set --app lunyu-api ALERT_WEBHOOK_URL='https://hooks.slack.com/services/<workspace>/<channel>/<secret>'
```

未设置 `ALERT_WEBHOOK_URL` 时，5xx 只写结构化日志，不发送请求。

需要覆盖的运行时键都可以用 `fly secrets set` 写入；非敏感默认值已经在 `deploy/fly/*.toml` 的 `[env]` 与镜像里。

| 键 | 必填 | 说明 |
|---|---|---|
| `DATABASE_URL` | 是 | `fly postgres attach` 自动写入 |
| `LUNYU_DATABASE_URL` | 否 | 用外部 Postgres 时覆盖 `DATABASE_URL` |
| `ALERT_WEBHOOK_URL` | 否 | 5xx 告警地址，兼容 Slack incoming webhook |
| `LUNYU_LOG_LEVEL` | 否 | 默认 `info` |
| `LUNYU_CATALOG_CACHE_TTL` | 否 | 默认 `5m` |
| `LUNYU_DB_MAX_CONNS` | 否 | 默认 `10` |
| `LUNYU_DB_MIN_CONNS` | 否 | 默认 `2` |
| `LUNYU_DB_MAX_CONN_LIFETIME` | 否 | 默认 `30m` |
| `LUNYU_DB_HEALTH_CHECK_PERIOD` | 否 | 默认 `1m` |
| `LUNYU_LLM` | 否 | 只能是 `fake` |
| `LUNYU_FAKE_FIRST_TOKEN_DELAY` | 否 | 默认 `400ms` |
| `LUNYU_FAKE_CUT_AFTER_CHARS` | 否 | 默认 `0` |
| `LUNYU_FAKE_EMPTY` | 否 | 默认 `false` |
| `LUNYU_FAKE_MATCH_EMPTY` | 否 | 默认 `false` |
| `LUNYU_LLM_FIRST_TOKEN_TIMEOUT` | 否 | 默认 `30s` |
| `LUNYU_LLM_TOTAL_TIMEOUT` | 否 | 默认 `180s` |

`LUNYU_AUTO_MIGRATE` 在 `deploy/fly/api.toml` 固定为 `false`，不要改。迁移由 `[deploy] release_command` 执行。

首次发布：

```sh
fly deploy . --config deploy/fly/api.toml --remote-only --yes
fly deploy . --config deploy/fly/web.toml --remote-only --yes
```

`fly status -a lunyu-web` 给出主机名。把这个 HTTPS 地址用作 `PROD_URL`，然后跑冒烟：

```sh
sh deploy/smoke.sh "https://<web-host>"
```

GitHub 仓库配置：

```sh
fly tokens create org --name github-actions > /tmp/fly-deploy-credential
gh secret set FLY_API_TOKEN < /tmp/fly-deploy-credential
rm /tmp/fly-deploy-credential

gh variable set PROD_URL --body "https://<web-host>"
```

可选 Slack 告警：

```sh
gh secret set SLACK_ALERT_WEBHOOK
```

`FLY_API_TOKEN` 只放在 GitHub secret，工作流不回显。`PROD_URL` 同时供部署后的冒烟与每 5 分钟的 uptime 使用。

## 日常发布

`main` 上的 CI 成功后，`deploy.yml` 由 `workflow_run` 触发。也可以手动：

```sh
gh workflow run deploy.yml --ref main
gh run watch
```

顺序固定：

1. `fly deploy` 发布 `lunyu-api`；`release_command` 先跑 `/lunyu-api -migrate-only`，迁移失败就不更新机器。
2. `fly deploy` 发布 `lunyu-web`。
3. `sh deploy/smoke.sh "$PROD_URL"` 检查首页、`/healthz`、静态资源与经 web 的 `/api/v1/sages`。
4. 任一步失败时，工作流用发布前记录的镜像执行 `fly deploy --rollback --image ... --skip-release-command`，先回滚 web，再回滚 api，并让 job 失败。

并发组 `deploy-demo` 保证同一时间只有一次部署，后到的运行排队而不是取消。

## 迁移

`-migrate-only` 读取配置、连库、执行 `postgres.Migrate` 后退出，不启动 HTTP。每次发布由 release_command 调用，正常运行中的服务不自动迁移。

手动执行：

```sh
fly ssh console -a lunyu-api -C "/lunyu-api -migrate-only"
fly logs -a lunyu-api
```

日志里出现 `database migrated` 表示迁移完成。迁移是前向的，已应用的版本记在 `schema_migrations`；`down.sql` 不参与自动发布。

改表前先备份：

```sh
fly postgres backup list -a lunyu-db
fly postgres backup create -a lunyu-db -n pre-<change>
```

备份保存在 Tigris 桶。恢复会创建新集群，不会原地回退；恢复完成后要更新 `DATABASE_URL` 并重新发布 api。

## 回滚

先看发布历史与镜像：

```sh
fly releases -a lunyu-web --image
fly releases -a lunyu-api --image
```

当前 flyctl 0.5 已经没有 `fly releases rollback` 子命令，回滚用：

```sh
fly deploy . --config deploy/fly/web.toml \
  --image <web-image-ref> --rollback --yes --skip-release-command

fly deploy . --config deploy/fly/api.toml \
  --image <api-image-ref> --rollback --yes --skip-release-command
```

先 web 后 api，避免公网继续把请求送给新版本 API。`--skip-release-command` 表示代码回滚不触发迁移；已执行的迁移保持原样。

迁移不可逆时的顺序：

1. 先备份，确认备份可列出。
2. 优先写前向修复并重新发布，不把 `down.sql` 和代码回滚绑在一起。
3. 只有数据被破坏且前向修复不可行时才恢复备份；恢复后更新 `DATABASE_URL`，再发布与备份结构匹配的镜像。

## 密钥轮换

```sh
fly secrets list -a lunyu-api
fly secrets set -a lunyu-api ALERT_WEBHOOK_URL='<new-url>'
```

`DATABASE_URL` 通过 `fly postgres attach` 生成。轮换数据库账号时先在数据库里建新账号并授权，再 `fly secrets set DATABASE_URL=...`；旧账号确认无连接后删除。

轮换 GitHub 部署凭据：

```sh
fly tokens create org --name github-actions-<date> > /tmp/fly-deploy-credential
gh secret set FLY_API_TOKEN < /tmp/fly-deploy-credential
rm /tmp/fly-deploy-credential
fly tokens list
fly tokens revoke <old-id>
```

轮换 Slack 地址用 `gh secret set SLACK_ALERT_WEBHOOK`。secret 更新会重启对应机器。

## 监控与告警

服务端的 5xx 中间件在响应写完后异步 POST JSON，字段有 `method`、`path`、`status`、`request_id`，并带 Slack 可读的 `text`。同一 `method`+`path`+`status` 在 5 分钟内只发一次，超时 3 秒；发送失败只写日志，不影响响应。未配置地址时只写 `http 5xx` 结构化日志。

uptime 工作流每 5 分钟请求 `${PROD_URL}/healthz`。`PROD_URL` 未设置时直接跳过，不失败。连续失败只维护一个 `ops` 标签的 issue，标题固定为 `[uptime] 论鱼 demo 不可用`，指派给仓库 owner；恢复后自动评论并关闭。配置 `SLACK_ALERT_WEBHOOK` 后，故障首次建 issue 与恢复时各发一次 Slack，避免每 5 分钟重复刷屏。

处理顺序：

```sh
fly status -a lunyu-web
fly status -a lunyu-api
fly checks list -a lunyu-web
fly logs -a lunyu-web
fly logs -a lunyu-api
sh deploy/smoke.sh "$PROD_URL"
```

按 issue 里的状态码与响应片段定位。API 5xx 用日志里的 `request_id` 串起来；数据库不可用时先看 `lunyu-db` 状态与磁盘，再决定前向修复或回滚。

## 成本

按 2026 年 12 月公开价格粗算，`hkg` 两台 `shared-cpu-1x`/256 MB 约 5 美元/月，Postgres `shared-cpu-1x`/512 MB 约 4 美元/月，1 GB 卷约 0.15 美元/月，合计约 9 到 12 美元/月。出网流量、Tigris 备份存储与区域差价另计，以 Fly 账单为准。
