# 论鱼 demo 部署

公开 demo 已于 2026-12-10 下线，容器已停止，数据卷保留。本文保留为可复用的部署模板；主机地址、SSH 用户、系统规格和防火墙细节只放私有运维记录，不写入公开仓库。

部署目标是云主机。四个容器都用 Docker Compose 常驻：`db`、`api`、`web`、`caddy`。公网只开 `caddy` 的 80/443，`api` 与 `db` 只在 Compose 内网可达。

公开地址由 `<public-host>` 表示。`sslip.io` 或自有 DNS 把它解析到主机地址；Let's Encrypt 证书由 Caddy 自动申请和续期。

## 定位

这是课堂 demo，不是生产环境，且已于 2026-12-10 下线。重新开放前必须先决定访问控制；若仍不设口令，任何人打开地址即可浏览页面、调用接口并写入演示数据。

- 模型是假实现，`LUNYU_LLM=fake`，没有真实供应商。
- 登录是开发适配器，只在 `LUNYU_DEV_AUTH=true` 时接受 `Authorization: Bearer dev:<accountRef>`，不校验凭证；游客设备标识与出口地址取请求头，依赖网关。
- 数据库是单容器 Postgres，没有高可用、备份和异地容灾。
- 入口只做 TLS 与反向代理，没有访问控制，也不提供多账号鉴权。

只放课堂演示内容，不放真实资料。页面、对话、账号信息和业务数据都按公开可读可写处理。

## 组件

| 服务 | 镜像 | 内存上限 | 暴露 | 说明 |
|---|---|---|---|---|
| `db` | `postgres:19-alpine` | 512 MiB | 仅内网 | `shared_buffers=128MB`、`max_connections=20`，数据在 `pgdata` 卷 |
| `api` | `ghcr.io/rbowind/lunyu-api:<sha>` | 256 MiB | 仅内网 8080 | 构建时固定提交 SHA，不自动迁移 |
| `web` | `ghcr.io/rbowind/lunyu-web:<sha>` | 128 MiB | 仅内网 80 | nginx 托管静态文件并反代 `/api`、`/healthz` |
| `caddy` | `caddy:2.10-alpine` | 128 MiB | 公网 80/443 | TLS、gzip/zstd、反向代理 |

四个服务都是 `restart: unless-stopped`。Docker daemon 的日志轮转在 `/etc/docker/daemon.json`：`max-size=10m`、`max-file=3`。

## 一次性开通

### 1. 主机与 Docker

```sh
ssh <user>@<server-ip>

dnf install -y docker-ce docker-compose-plugin docker-buildx-plugin
systemctl enable --now docker
docker info

cat >/etc/docker/daemon.json <<'EOF'
{
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "10m",
    "max-file": "3"
  }
}
EOF
systemctl restart docker
```

### 2. 部署账号

```sh
useradd -m -s /bin/bash deploy
usermod -aG docker deploy
install -d -o deploy -g deploy -m 750 /opt/lunyu
```

`deploy` 的 `~/.ssh/authorized_keys` 只有一把专用密钥，行首固定为：

```
command="/usr/local/bin/lunyu-deploy",no-port-forwarding,no-agent-forwarding,no-pty,no-user-rc ssh-ed25519 ...
```

### 3. 配置

`/opt/lunyu/.env` 权限 600、属主 `deploy`，只出现在服务器上。

| 键 | 说明 |
|---|---|
| `POSTGRES_PASSWORD` | Postgres 与 API 连接串共用，随机生成 |
| `ALERT_WEBHOOK_URL` | 可选，Slack incoming webhook 或同结构地址 |
| `SITE_ADDRESS` | `<public-host>` |
| `IMAGE_TAG` | 当前部署的提交 SHA，由部署脚本维护 |

`deploy/compose.yaml` 固定 `LUNYU_DEV_AUTH=false`；本地开发才在 `.env` 里设 `true`，否则 `Bearer dev:<accountRef>` 一律拒绝。

Caddy 只读取 `SITE_ADDRESS`，不接收访问口令。旧版本的 `/opt/lunyu/basic-auth.env` 与 `.env` 里的 `BASIC_AUTH_*` 行会在下一次部署时由 `lunyu-deploy` 删除。

把 `deploy/compose.yaml`、`deploy/Caddyfile`、`deploy/smoke-tx.sh` 放到 `/opt/lunyu`，把 `deploy/lunyu-deploy` 放到 `/usr/local/bin/lunyu-deploy`（root:root，0755）。

### 4. GitHub 配置

| 名称 | 类型 | 值 |
|---|---|---|
| `TX_HOST` | secret | `<server-ip>` |
| `TX_USER` | secret | `<deploy-user>` |
| `TX_SSH_KEY` | secret | 部署私钥 |
| `TX_KNOWN_HOSTS` | secret | 该主机的 `known_hosts` 行，部署时 `StrictHostKeyChecking=yes` |
| `PROD_URL` | variable | `https://<public-host>` |
| `SLACK_ALERT_WEBHOOK` | secret | 可选，uptime 通知 |

```sh
gh secret set TX_HOST --body <server-ip>
gh secret set TX_USER --body <deploy-user>
gh secret set TX_SSH_KEY < /path/to/deploy-key
ssh-keygen -F <server-ip> | grep -v '^#' | gh secret set TX_KNOWN_HOSTS
gh variable set PROD_URL --body https://<public-host>
```

### 5. GHCR 包可见性

CI 用仓库自带 `GITHUB_TOKEN` 推 `ghcr.io/rbowind/lunyu-api` 与 `ghcr.io/rbowind/lunyu-web`。部署工作流把当次运行的 `GITHUB_TOKEN` 通过 SSH stdin 交给服务器，服务器先 `docker login ghcr.io` 再 `docker compose pull`；token 不落仓库、不进日志，随运行结束失效。

让两个 package 匿名可读可以去掉这层依赖：GitHub → 个人头像 → Packages → `lunyu-api` → Package settings → Danger Zone → Change visibility → Public，`lunyu-web` 同样操作。公开包不影响现有部署流程。

### 6. 防火墙与安全组

主机防火墙由云安全组统一管理。安全组需要放行入站 22/80/443；80 必须能从公网访问，否则 Let's Encrypt HTTP-01 签发失败。

sshd 已设置 `PasswordAuthentication no`、`PermitRootLogin prohibit-password`，root 与 `deploy` 都只允许密钥登录。改动 sshd 前保留一个已登录会话，改完先 `sshd -t` 再 reload。

## 日常发布

`main` 上的 CI 成功后，`Deploy` 工作流由 `workflow_run` 触发；也可以手动：

```sh
gh workflow run deploy.yml --ref main
gh run watch
```

工作流做两件事：

1. `build`：按提交 SHA 构建并推送 api、web 镜像，权限只有 `contents: read`、`packages: write`。
2. `deploy`：把 `TX_SSH_KEY` 写进 600 权限临时文件，用 `TX_KNOWN_HOSTS` 做严格主机校验，把当次运行的 `GITHUB_TOKEN` 通过 stdin 交给服务器做 GHCR 只读登录，再执行 `deploy <sha>`。token 不落仓库、不进日志，随运行结束失效。

并发组 `deploy-tx` 保证同一时间只有一次部署，后到的运行排队而不是取消。

服务器端 `/usr/local/bin/lunyu-deploy` 的顺序：

1. 只接受 `deploy <40 位十六进制 SHA>`，其他输入退出 2。
2. 删除旧的 `/opt/lunyu/basic-auth.env` 与 `.env` 里的 `BASIC_AUTH_*` 行。
3. 把当前 `current_tag` 写入 `previous_tag`。
4. `docker compose pull`，起 `db` 并等到 healthy。
5. `docker compose run --rm api -migrate-only`；失败就退出，不切换 api/web。
6. `IMAGE_TAG=<sha> docker compose up -d --remove-orphans`。
7. 跑 `smoke-tx.sh`：无凭据访问 `/`、`/healthz`、`/api/v1/sages`，任何一项失败就用 `previous_tag` 回滚 api/web，再跑一次冒烟，退出 1。
8. 成功后写 `current_tag`，并把 `IMAGE_TAG` 写回 `.env`。

日志带 UTC 时间戳，不打印 `.env`。

## 迁移

`-migrate-only` 读取配置、连库、执行 `postgres.Migrate` 后退出，不启动 HTTP。每次发布在切换 api/web 之前执行；运行时 `LUNYU_AUTO_MIGRATE=false`。

手动执行：

```sh
cd /opt/lunyu
docker compose run --rm api -migrate-only
docker compose logs --tail=100 api
```

迁移是前向的，已应用版本记在 `schema_migrations`，`down.sql` 不参与发布。

改表前先备份：

```sh
cd /opt/lunyu
docker compose exec -T db pg_dump -U lunyu -Fc lunyu > /opt/lunyu/backup-$(date -u +%Y%m%dT%H%M%SZ).dump
```

备份文件不要进仓库。

## 回滚

镜像按提交 SHA 打标签，回滚就是换 `IMAGE_TAG` 再做一次 `up`，不执行迁移：

```sh
cd /opt/lunyu
cat current_tag previous_tag

IMAGE_TAG=<previous-sha> docker compose up -d api web
sh smoke-tx.sh https://<public-host>
```

确认后把 `.env` 的 `IMAGE_TAG` 与 `current_tag` 改成同一个 SHA。

`deploy/lunyu-deploy` 在冒烟失败时会自动做这一步，并把 `previous_tag` 写回。

迁移不可逆时的顺序：

1. 先在改动前备份，确认 `pg_dump` 文件非空。
2. 优先写前向修复并重新发布，不把 `down.sql` 和代码回滚绑在一起。
3. 只有数据被破坏且前向修复不可行时才恢复备份。恢复后要让代码版本与库结构匹配。

## 密钥轮换

Postgres 口令：

```sh
cd /opt/lunyu
new=$(openssl rand -hex 24)
docker compose exec -T db psql -U lunyu -d lunyu -c "ALTER USER lunyu WITH PASSWORD '$new';"
sed -i "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$new|" .env
docker compose up -d api
sh smoke-tx.sh https://<public-host>
```

SSH 部署密钥：生成新 ed25519 密钥，替换 `authorized_keys` 里的公钥，更新 GitHub secret `TX_SSH_KEY`，验证一次部署后再删旧私钥。

轮换 Slack 地址用 `gh secret set SLACK_ALERT_WEBHOOK` 与 `/opt/lunyu/.env` 的 `ALERT_WEBHOOK_URL`。

## 监控与告警

- `.github/workflows/uptime.yml` 每 5 分钟请求 `PROD_URL/healthz`；未设置变量时跳过；连续失败只维护一个 `ops` issue，恢复后自动关闭；配置 `SLACK_ALERT_WEBHOOK` 时同时发 Slack。
- `/healthz` 无需凭据，返回 `{"status":"ok"}`。
- API 的 5xx 中间件异步 POST JSON 到 `ALERT_WEBHOOK_URL`，字段有 `method`、`path`、`status`、`request_id`，并带 Slack 可读的 `text`。同一 `method`+`path`+`status` 在 5 分钟内只发一次，超时 3 秒；未配置时只写结构化日志。

告警处理：

```sh
gh issue list --label ops
ssh <user>@<server-ip> 'cd /opt/lunyu && docker compose ps && docker compose logs --tail=200 caddy api web'
curl -sS -o /dev/null -w '%{http_code}\n' https://<public-host>/healthz
```

## 成本

一台 2 vCPU / 3.5 GiB 的 tx 主机 + 60 GB 系统盘，无额外托管数据库、对象存储或按量付费服务。镜像构建在 GitHub Actions 免费额度内，GHCR 公开包不计费。Caddy 证书免费。
