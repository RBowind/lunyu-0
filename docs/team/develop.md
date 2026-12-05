# 开发基线

## 环境

Go 1.27、Node.js 26、pnpm 12、PostgreSQL 19、Docker（集成与端到端）。

## 起服务

```sh
cd services/api
LUNYU_DATABASE_URL='postgres://<user>@127.0.0.1:5432/lunyu_dev?sslmode=disable' \
LUNYU_HTTP_ADDR=127.0.0.1:18080 LUNYU_AUTO_MIGRATE=true go run ./cmd/lunyu-api
```

```sh
pnpm install
pnpm dev        # http://127.0.0.1:5173，/api 代理到 18080
```

## 检查

| 命令 | 覆盖 |
|---|---|
| `pnpm typecheck` / `typecheck:node` / `typecheck:e2e` | 三条类型检查 |
| `pnpm test` / `test:coverage` | 客户端单测与覆盖率 |
| `pnpm lint` / `format` | ESLint、Prettier |
| `pnpm test:api` / `coverage:api` | Go 单测与覆盖率 |
| `pnpm e2e:smoke` / `e2e` | 主路径冒烟、全量端到端 |
| `node tools/gate.mjs` | 术语、口径数字、颜色、清单四项 |
| `make ci` | 上述全部加集成、变异、安全扫描 |

测试库名必须含 `_test` 或 `_fix`，端到端库名必须含 `_e2e` 或 `_fix`。

## 提交

`类型(范围): 中文说明`，类型取 `feat / fix / docs / test / refactor / chore`，范围取 `web / api / contract / docs / repo`。一个逻辑改动一个提交；不提交 `node_modules/`、`dist/`、`.env`、`*.log`。

## 目录

`apps/web/src/contexts/<上下文>/{domain,app,adapters,ui}`；服务端 `services/api/internal/{domain,app,adapter,platform}`；契约 `packages/contracts/`；设计 `design/source/`；端到端 `e2e/`。
