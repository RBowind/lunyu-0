# 部署证据

执行日期：2026-12-04。主机：腾讯云新加坡 `43.156.171.222`，OpenCloudOS 9.6，x86_64，2 vCPU，3.5 GiB 内存。

公开地址：`https://43-156-171-222.sslip.io`。域名由 sslip.io 解析到该 IP，证书由 Caddy 向 Let's Encrypt 申请。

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

创建 `deploy` 用户（`/bin/bash`，加入 `docker` 组）、`/opt/lunyu`（`deploy:deploy`，750）、专用 ed25519 密钥。`/home/deploy/.ssh/authorized_keys` 只有一行，带 `command="/usr/local/bin/lunyu-deploy"` 与禁用转发、PTY 的选项。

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

```sh
set -a; . /opt/lunyu/.env; set +a
docker run --rm --entrypoint caddy \
  -e SITE_ADDRESS -e BASIC_AUTH_USER -e BASIC_AUTH_HASH \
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
| GitHub Actions `CI`（PR #3，提交 `480839a`） | 全部必填检查通过 |
| GitHub Actions `Deploy` 的 `build` job | api、web 镜像构建并推送到 GHCR 成功 |

部署文件没有真实口令、私钥或 webhook。`deploy/.env.example` 只有键名。

## 首次发布

第一次运行 `Deploy`（提交 `529c4a5`）时，Caddy 在 15:38:08 UTC 拿到证书，冒烟在 15:38:07 UTC 的三次重试已经用完，返回：

```text
FAIL GET /healthz status=000
curl: (35) OpenSSL/3.0.12: error:0A000438:SSL routines::tlsv1 alert internal error
```

证书本身签发成功，日志为：

```text
{"logger":"tls.obtain","msg":"certificate obtained successfully","identifier":"43-156-171-222.sslip.io"}
```

部署脚本随后增加公网健康等待（最多 60 秒）再跑冒烟。

## 发布结果

`Deploy` 工作流（提交 `838ac7c`）：

```text
build   success
deploy  success
```

容器状态：

```text
lunyu-api-1     Up  8080/tcp
lunyu-caddy-1   Up  0.0.0.0:80->80/tcp, 0.0.0.0:443->443/tcp
lunyu-db-1      Up (healthy)  5432/tcp
lunyu-web-1     Up  80/tcp
```

本地经 `curl --resolve` 验证（本机 DNS 被代理劫持，sslip.io 会解析到 198.18.x，因此固定解析到真实 IP）：

```sh
curl --resolve 43-156-171-222.sslip.io:443:43.156.171.222 \
  -sS -o /tmp/hz.json -w '%{http_code}\n' https://43-156-171-222.sslip.io/healthz
cat /tmp/hz.json
```

```text
200
{"status":"ok"}
```

```sh
curl --resolve 43-156-171-222.sslip.io:443:43.156.171.222 \
  -u "$BASIC_AUTH_USER:$BASIC_AUTH_PASS" \
  -sS -o /tmp/index.html -w 'index=%{http_code}\n' https://43-156-171-222.sslip.io/
grep -c '<div id="root"></div>' /tmp/index.html
```

```text
index=200
1
```

```sh
curl --resolve 43-156-171-222.sslip.io:443:43.156.171.222 \
  -u "$BASIC_AUTH_USER:$BASIC_AUTH_PASS" \
  -sS -o /tmp/sages.json -w 'sages=%{http_code}\n' https://43-156-171-222.sslip.io/api/v1/sages
grep -c '"items"' /tmp/sages.json
```

```text
sages=200
1
```

不带认证访问首页：

```text
unauth-index=401
```

## 回滚

发布 `480839a` 成功后，`/opt/lunyu/current_tag` 为该 SHA。

回滚演练：

1. 临时把 `/opt/lunyu/basic-auth.env` 的口令改错，触发提交 `838ac7c` 的部署。
2. 部署脚本切换到新 SHA 后冒烟失败，自动执行 `IMAGE_TAG=<previous> docker compose up -d api web`。
3. 检查 api、web 容器的镜像标签，确认回到 `480839a`。
4. 恢复口令后重跑同一 SHA 的部署，冒烟通过，`current_tag` 更新。

失败运行的日志：

```text
FAIL GET / status=401
smoke failed after switching to 838ac7c
rolling back api and web to 480839a
Container lunyu-api-1 Recreated
Container lunyu-web-1 Recreated
rollback to 480839a... also failed
```

回滚后 api/web 镜像标签：

```text
ghcr.io/rbowind/lunyu-api:480839a
ghcr.io/rbowind/lunyu-web:480839a
```

恢复口令后重跑 `838ac7c`，`Deploy` 的 `build` 与 `deploy` 均为 success，`current_tag` 与两个镜像标签都更新为 `838ac7c`。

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
