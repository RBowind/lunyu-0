# 部署验证记录

日期：2026-12-04。环境：macOS arm64、Go 1.27.4、pnpm 12.25.1、Docker 29.10.1、flyctl 0.5.26（解压到 `/tmp/lunyu-flyctl`，未改系统配置）。

## Go

```sh
sh tools/test-go-unit.sh
```

结果：全部包通过，包含新增的 `cmd/lunyu-api`、`internal/adapter/http` 与 `internal/platform/config` 测试。

```sh
TEST_DATABASE_URL='postgres://born:<local-password>@127.0.0.1:5432/lunyu_test?sslmode=disable' \
  sh tools/check-go-coverage.sh
```

结果：全部 Go 测试通过；`Go statement coverage: 85.4% (threshold 85%)`。

```sh
make api-lint
```

结果：`0 issues.`

## 客户端

```sh
pnpm --filter @lunyu/web test
pnpm --filter @lunyu/web lint
pnpm --filter @lunyu/web format
pnpm --filter @lunyu/web typecheck
```

结果：20 个测试文件、157 个测试通过；ESLint、Prettier、TypeScript 检查通过。

## 镜像

```sh
docker build -f services/api/Dockerfile -t lunyu-api:local .
docker build -f apps/web/Dockerfile -t lunyu-web:local .
```

结果：两个镜像构建成功；web 构建产物 JS gzip 135.04 kB、CSS gzip 7.58 kB。

## Fly 配置

```sh
FLY_API_TOKEN=dummy /tmp/lunyu-flyctl/flyctl config validate --strict \
  --config deploy/fly/api.toml
FLY_API_TOKEN=dummy /tmp/lunyu-flyctl/flyctl config validate --strict \
  --config deploy/fly/web.toml
```

结果：两个配置都输出 `Configuration is valid`。`config validate` 只做本地解析；dummy 值不是可用凭据，没有访问 Fly API。

```sh
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7 \
  .github/workflows/deploy.yml \
  .github/workflows/uptime.yml
```

结果：无输出，退出码 0。

```sh
go run github.com/zricethezav/gitleaks/v8@v8.30.1 dir . --no-banner --redact --exit-code 1
```

结果：`no leaks found`。

## 本地冒烟

本机已有健康的 `lunyu-postgres` 容器（库 `lunyu_test` 与 e2e 库可用），因此复用它，没有重建数据库。另起临时网络与容器：

```sh
docker network create lunyu-smoke
docker run -d --name lunyu-smoke-api --network lunyu-smoke -p 18082:8080 \
  -e LUNYU_HTTP_ADDR=0.0.0.0:8080 \
  -e LUNYU_DATABASE_URL='postgres://born:<local-password>@127.0.0.1:5432/lunyu_test?sslmode=disable' \
  -e LUNYU_AUTO_MIGRATE=true \
  lunyu-api:local
docker run -d --name lunyu-smoke-web --network lunyu-smoke -p 18081:80 \
  -e LUNYU_API_UPSTREAM=http://lunyu-smoke-api:8080 \
  lunyu-web:local
sh deploy/smoke.sh http://127.0.0.1:18081
```

结果：API `/healthz` 返回 `{"status":"ok"}`；经 web 的 `/healthz` 返回 `{"status":"ok"}`；`smoke ok: http://127.0.0.1:18081`。

```sh
docker run --rm --network lunyu-smoke \
  -e LUNYU_DATABASE_URL='postgres://born:<local-password>@127.0.0.1:5432/lunyu_test?sslmode=disable' \
  lunyu-api:local -migrate-only
```

结果：只输出 `{"msg":"database migrated"}` 后退出，没有监听端口。

```sh
node tools/gate.mjs
```

结果：术语、口径数字、颜色封闭集合、清单引用四项全绿。

## 未执行

没有可用的 `FLY_API_TOKEN`，因此没有创建 Fly app、没有发布、没有线上地址，也没有执行真实回滚。`deploy.yml` 与 `uptime.yml` 的线上行为待 owner 完成开通后验证。

## Owner 待办

1. `fly apps create lunyu-api --org <org>` 与 `fly apps create lunyu-web --org <org>`。
2. `fly postgres create` 建 `lunyu-db`，再用 `fly postgres attach` 把 `DATABASE_URL` 写入 `lunyu-api`。
3. 可选：`fly secrets set -a lunyu-api ALERT_WEBHOOK_URL=...`。
4. 首次执行两个 `fly deploy`，然后用 `fly status -a lunyu-web` 的地址设置 `PROD_URL`。
5. `gh secret set FLY_API_TOKEN`，`gh variable set PROD_URL`；可选 `gh secret set SLACK_ALERT_WEBHOOK`。
