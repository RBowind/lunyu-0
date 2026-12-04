# 部署证据

执行日期：2026-12-05（移除公网访问口令）；首次部署：2026-12-04。主机：腾讯云新加坡 `43.156.171.222`，OpenCloudOS 9.6，x86_64，2 vCPU，3.5 GiB 内存。

公开地址：`https://43-156-171-222.sslip.io`。域名由 sslip.io 解析到该 IP，证书由 Caddy 向 Let's Encrypt 申请。

## 边界

公网入口不设访问口令。任何人打开地址即可浏览页面、调用接口并写入演示数据。页面、对话、账号信息和业务数据都按公开可读可写处理。

内容仅用于课堂演示，没有真实账号、真实对话或真实业务数据。数据库是单容器 Postgres，没有生产级备份、高可用和异地容灾。

## 主机初始化

```sh
dnf install -y docker-ce docker-compose-plugin docker-buildx-plugin
systemctl enable --now docker
docker version --format '{{.Server.Version}}'
```

```text
29.7.2
```

`/etc/docker/daemon.json`：

```json
{
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "10m",
    "max-file": "3"
  }
}
```

重启 Docker 后，测试容器的日志驱动与轮转参数为 `json-file` / `10m` / `3`。

创建 `deploy` 账号（`/bin/bash`，加入 `docker` 组）、`/opt/lunyu`（`deploy:deploy`，750）、专用 ed25519 密钥。`/home/deploy/.ssh/authorized_keys` 只有一行，带 `command="/usr/local/bin/lunyu-deploy"` 与禁用转发、PTY 的选项。

```sh
ssh -i /tmp/lunyu-tx-deploy deploy@43.156.171.222 'echo nope'
ssh -i /tmp/lunyu-tx-deploy deploy@43.156.171.222 'deploy 0123456'
```

```text
ERROR: expected: deploy <40-hex-commit-sha>
exit=2
```

非 `deploy <40 位 SHA>` 的输入被 forced command 拒绝，合法输入会进入部署脚本。

sshd 加固后：

```sh
sshd -T | grep -E '^(passwordauthentication|permitrootlogin) '
```

```text
permitrootlogin without-password
passwordauthentication no
```

root 与 `deploy` 都只用密钥登录，root 现有密钥登录方式保留。

## 配置校验

```sh
cd /opt/lunyu
docker compose config -q
```

```text
compose-config-ok
```

Caddy 只接收 `SITE_ADDRESS`：

```sh
set -a; . /opt/lunyu/.env; set +a
docker run --rm --entrypoint caddy \
  -e SITE_ADDRESS \
  -v /opt/lunyu/Caddyfile:/etc/caddy/Caddyfile:ro \
  caddy:2.10-alpine validate --config /etc/caddy/Caddyfile --adapter caddyfile
```

```text
Valid configuration
```

## 仓库检查

| 命令 | 结果 |
|---|---|
| `actionlint .github/workflows/deploy.yml .github/workflows/uptime.yml` | 通过，无输出 |
| `go run github.com/zricethezav/gitleaks/v8@v8.30.1 dir . --no-banner --redact --exit-code 1` | `no leaks found` |
| GitHub Actions `CI`（PR #5，提交 `967344f`） | `web-ci`、`ci` 必填检查通过；`deploy/**` 未命中现有路径过滤，其余 job skipped |
| GitHub Actions `Deploy`（run 47382153761） | build、deploy 均为 success |
| GitHub Actions `Uptime`（run 47382581193） | check 通过 |

部署文件没有真实口令、私钥或 webhook。`deploy/.env.example` 只有键名。

## 移除 Basic Auth 的发布

`Deploy` 工作流：`https://github.com/RBowind/lunyu-0/actions/runs/47382153761`。

```text
head         967344fd8a17bcd992c3f0f1ea9d14d6d4cee1e3
build        success
deploy       success
current_tag  967344fd8a17bcd992c3f0f1ea9d14d6d4cee1e3
previous_tag 9f9d1858744736ce8223ed1705083cd9a5aacd62
```

`lunyu-api-1` 与 `lunyu-web-1` 都运行 `ghcr.io/rbowind/lunyu-*:967344fd8a17bcd992c3f0f1ea9d14d6d4cee1e3`。`lunyu-caddy-1` 的运行环境只有 `SITE_ADDRESS`，没有 `BASIC_AUTH_USER`、`BASIC_AUTH_HASH`；`/opt/lunyu/basic-auth.env` 已删除，`/opt/lunyu/.env` 只剩 `POSTGRES_PASSWORD`、`ALERT_WEBHOOK_URL`、`SITE_ADDRESS`、`IMAGE_TAG`。

## 无凭据访问

```sh
curl --resolve 43-156-171-222.sslip.io:443:43.156.171.222 \
  -sS -o /tmp/index.html -w 'index=%{http_code}\n' https://43-156-171-222.sslip.io/
grep -c '<div id="root"></div>' /tmp/index.html
```

```text
index=200
1
```

```sh
curl --resolve 43-156-171-222.sslip.io:443:43.156.171.222 \
  -sS -o /tmp/hz.json -w 'healthz=%{http_code}\n' https://43-156-171-222.sslip.io/healthz
cat /tmp/hz.json
```

```text
healthz=200
{"status":"ok"}
```

```sh
curl --resolve 43-156-171-222.sslip.io:443:43.156.171.222 \
  -sS -o /tmp/sages.json -w 'sages=%{http_code}\n' https://43-156-171-222.sslip.io/api/v1/sages
grep -c '"items"' /tmp/sages.json
```

```text
sages=200
1
```

完整冒烟：

```sh
sh deploy/smoke-tx.sh https://43-156-171-222.sslip.io
```

```text
smoke ok: https://43-156-171-222.sslip.io
```

本地 DNS 被代理劫持，sslip.io 会解析到 198.18.x，因此用 `--resolve` 固定到真实 IP。

## 回滚

镜像按提交 SHA 打标签，回滚就是换 `IMAGE_TAG` 再做一次 `up`，不执行迁移：

```sh
cd /opt/lunyu
cat current_tag previous_tag

IMAGE_TAG=<previous-sha> docker compose up -d api web
sh smoke-tx.sh https://43-156-171-222.sslip.io
```

`deploy/lunyu-deploy` 在冒烟失败时自动执行这一步，并把 `previous_tag` 写回。2026-12-04 的回滚演练中，切换到新 SHA 后冒烟失败，api/web 镜像标签回到 `480839a`；随后重跑部署成功。

迁移不可逆时的顺序：

1. 先在改动前备份，确认 `pg_dump` 文件非空。
2. 优先写前向修复并重新发布，不把 `down.sql` 和代码回滚绑在一起。
3. 只有数据被破坏且前向修复不可行时才恢复备份。恢复后要让代码版本与库结构匹配。

## 资源与端口

```sh
docker stats --no-stream --format '{{.Name}} {{.MemUsage}}'
```

```text
lunyu-caddy-1 21.41MiB / 128MiB
lunyu-web-1 11.63MiB / 128MiB
lunyu-api-1 2.973MiB / 256MiB
lunyu-db-1 45.58MiB / 512MiB
```

总计约 81.6 MiB，低于 1 GiB 目标。

```sh
ss -lntp | grep -E ':(22|80|443)\b'
```

```text
LISTEN 0 128 0.0.0.0:22 0.0.0.0:* users:(("sshd",...))
LISTEN 0 4096 0.0.0.0:80 0.0.0.0:* users:(("docker-proxy",...))
LISTEN 0 4096 0.0.0.0:443 0.0.0.0:* users:(("docker-proxy",...))
```

公网只监听 22/80/443。`lunyu-api-1` 与 `lunyu-db-1` 只有容器内端口，没有 published ports。

主机未启用 firewalld，也没有 nftables 规则；腾讯云安全组负责入站 22/80/443。

## Owner 待办

1. GHCR 包 `lunyu-api`、`lunyu-web` 当前由工作流用当次 `GITHUB_TOKEN` 在服务器临时登录拉取。要让服务器长期匿名拉取，需在 GitHub 把两个 package 的 visibility 改为 Public；未改也能持续部署，但每次依赖当次 token。
2. 可选：给 `/opt/lunyu/.env` 的 `ALERT_WEBHOOK_URL` 配 Slack incoming webhook，并设置 GitHub secret `SLACK_ALERT_WEBHOOK`。
3. 确认腾讯云安全组只放行 22/80/443；80 关闭会导致证书续期失败。
