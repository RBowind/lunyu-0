# 部署证据

首次部署：2026-12-04。公开 demo 下线：2026-12-10。

## 下线

在部署主机执行：

```sh
cd /opt/lunyu
docker compose down
```

四个容器 `db`、`api`、`web`、`caddy` 与 Compose 网络已移除，Postgres 数据卷保留。公网 80/443 不再监听，`https://<public-host>` 无法建立 TLS 连接。

GitHub Actions 的 `Deploy` 与 `Uptime` 工作流已禁用，避免后续提交重新拉起 demo 或持续产生故障 issue。

## 仓库检查

| 命令 | 结果 |
|---|---|
| `gitleaks dir .` | `no leaks found` |
| `gitleaks git . --log-opts=--all` | `no leaks found` |
| `actionlint .github/workflows/*.yml` | 通过 |
| `docker compose config -q` | 通过 |

当前代码树没有真实口令、私钥、webhook 或数据库连接串。公开的 e2e 产物已删除，CI 不再上传包含请求头的 trace。
