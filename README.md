# 论鱼

论鱼首版：把多位历史智者请到同一张桌前。私聊和一位智者把一件事想清楚，群聊按话题匹配 3–7 位依次论见，后发言的人看得见前面说过的话。

仓库是 monorepo：使用者端、后台管理、服务端各占一个目录，设计事实、文档与工具放在仓库根。

## 快速启动

需要 Go 1.27、Node.js 26、pnpm 12、PostgreSQL。容器与端到端另需 Docker、Chromium。

### 服务端

```sh
cd services/api
createdb lunyu_dev
export LUNYU_HTTP_ADDR=127.0.0.1:18080
export LUNYU_DATABASE_URL='postgres://<user>@127.0.0.1:5432/lunyu_dev?sslmode=disable'
export LUNYU_AUTO_MIGRATE=true
go run ./cmd/lunyu-api
```

`LUNYU_HTTP_ADDR` 与 `LUNYU_DATABASE_URL` 必填。`LUNYU_AUTO_MIGRATE=true` 在启动时执行 `migrations/` 并写入 54 位智者种子。

模型当前只有假实现：首字延迟、断流、空应答、匹配为空分别由 `LUNYU_FAKE_FIRST_TOKEN_DELAY`、`LUNYU_FAKE_CUT_AFTER_CHARS`、`LUNYU_FAKE_EMPTY`、`LUNYU_FAKE_MATCH_EMPTY` 控制。

### 客户端

```sh
pnpm install
pnpm dev
```

开发服务器在 `http://127.0.0.1:5173`，`/api` 代理到 `127.0.0.1:18080`。API 端口不同时，启动前设 `LUNYU_E2E_API_PORT`。

## 目录

| 路径 | 内容 |
|---|---|
| `apps/web/` | 使用者端单页应用：`src/`、`e2e/`、Vite 与 Playwright 配置 |
| `apps/admin/` | 后台管理，当前只有骨架 |
| `services/api/` | Go 服务端：`cmd/`、`internal/`、`migrations/`、`go.mod` |
| `services/api/.golangci.yml` | 服务端 lint 配置 |
| `packages/contracts/` | 机器可读的接口契约，后台开工时启用 |
| `apps/web/Dockerfile` | 客户端多阶段镜像；nginx 托管静态文件并反代 `/api` |
| `apps/web/nginx/` | 客户端镜像的 nginx 模板 |
| `services/api/Dockerfile` | 服务端多阶段镜像；静态二进制、非 root 运行 |
| `.github/workflows/ci.yml` | 按目录过滤的合并前流水线 |
| `.github/workflows/nightly.yml` | 全量端到端、性能、视觉与安全扫描 |
| `deploy/` | 腾讯云新加坡主机的 Docker Compose + Caddy 配置、冒烟脚本、部署与运行手册 |
| `design/source/` | Open Design 导出的设计源，只读 |
| `design/baseline/` | 每个画面的基准图 |
| `design/screens.md` | 画面、状态与源文件清单 |
| `docs/prd.md` | 产品事实唯一来源 |
| `docs/tech-specs/` | tech spec、依据与待办 |
| `.scratch/lunyu-0-v1/issues/` | 议题与验收记录 |
| `Makefile` | 本地门禁入口 |
| `tools/gate.mjs` | 提交前四项检查 |
| `tools/check-go-coverage.sh` | Go 语句覆盖率门槛 |
| `tools/check-go-mutation.sh` | Go diff 变异门槛 |
| `tools/test-go-unit.sh` | 不连库的 Go 测试集合 |
| `tools/export-design.mjs` | 从 Open Design 重导出设计源与基准图 |

服务端的分层、命令与库表见 `services/api`；客户端的分层与状态约定见 `apps/web`。

## 测试与检查

服务端测试会清空并重建测试库，库名必须以 `_test` 结尾或含 `_fix` 段。

```sh
cd services/api
TEST_DATABASE_URL='postgres://<user>@127.0.0.1:5432/lunyu_test?sslmode=disable' go test ./...
```

客户端检查从仓库根执行，脚本会转发到 `apps/web`。

```sh
pnpm typecheck
pnpm typecheck:node
pnpm typecheck:e2e
pnpm test
pnpm lint
pnpm format
pnpm test:coverage
pnpm build
pnpm --filter @lunyu/web size
```

客户端覆盖率门槛是语句、行、函数 85%，分支 75%，统计 `apps/web/src` 下全部 `.ts` 与 `.tsx`，报告写在 `apps/web/coverage`。

构建后用 size-limit 按 gzip 检查 `dist/assets/index-*.js` 不超过 150 kB、`index-*.css` 不超过 10 kB。

Go 单元测试不连库；集成测试与全量端到端连 PostgreSQL。

```sh
pnpm test:api
pnpm coverage:api
```

Go 总语句覆盖率门槛 85%，统计 `services/api` 的 `./...`，只排除 `cmd/lunyu-api` 装配根。脚本需要 `TEST_DATABASE_URL`，默认连 `lunyu_test`；一次 `go test ./...` 同时产出 `coverage.out` 与 `coverage.html`。

端到端只连专用库，库名必须含 `_e2e` 或 `_fix` 段；端口可用 `LUNYU_E2E_API_PORT`、`LUNYU_E2E_WEB_PORT` 覆盖。

```sh
LUNYU_E2E_DATABASE_URL='postgres://<user>@127.0.0.1:5432/lunyu_e2e?sslmode=disable' pnpm e2e
```

首页、私聊、群聊与可访问性冒烟：

```sh
LUNYU_E2E_DATABASE_URL='postgres://<user>@127.0.0.1:5432/lunyu_e2e?sslmode=disable' pnpm e2e:smoke
```

提交前跑门禁，四项分别检查术语、口径数字、颜色封闭集合、清单引用的文件是否存在。

```sh
node tools/gate.mjs
```

## 本地一条命令

```sh
make dev        # 起库、起服务端（假模型）、起客户端；客户端在 http://127.0.0.1:5173
make ci        # gate + web + web-security + api 检查 + 集成测试 + 变异测试 + e2e smoke
make web       # 客户端类型检查、lint、格式、覆盖率、构建与体积预算
make web-security  # 前端 gitleaks 与生产依赖审计
make test      # 客户端单元测试 + 不连库的 Go 测试
make coverage  # 两侧覆盖率门槛
make lint      # ESLint + gofmt + go vet
make build     # 客户端构建 + Go 二进制
make api-lint      # golangci-lint v2.14.0
make api-security  # gitleaks + govulncheck + gosec
make api-mutation  # gremlins 对 domain 与 app 做 diff 变异
```

`make ci` 在集成测试与端到端前执行 `docker compose up -d --wait`。首次跑端到端前安装 Chromium：

```sh
pnpm --filter @lunyu/web exec playwright install --with-deps chromium
```

## CI

`ci.yml` 在 pull request、push 到 `main`、手动触发时运行。`changes` job 过滤路径，各检查 job 只在对应目录变化时执行：

| job | 路径 | 检查 |
|---|---|---|
| `gate` | `docs/`、`design/`、`tools/`、`.github/`、`AGENTS.md`、`README.md`、`apps/admin/`、`packages/` | `node tools/gate.mjs` |
| `web` | `apps/web/`、`design/source/`、共享依赖与锁文件 | 三条类型检查、lint、format、覆盖率测试、构建、体积预算 |
| `web-security` | `apps/web/`、根依赖声明与锁文件、Node 版本 | gitleaks 扫 `apps/web`、`pnpm audit --prod --audit-level high` |
| `api` | `services/api/`、`go.work` | gofmt、vet、不连库测试、构建 |
| `api-lint` | `services/api/`、`go.work` | golangci-lint v2.14.0，配置在 `services/api/.golangci.yml` |
| `api-security` | `services/api/`、`go.work` | gitleaks 扫工作树、govulncheck 扫依赖、gosec 输出 SARIF |
| `api-integration` | `services/api/`、`go.work` | test with coverage：连 `postgres:19` 的 `go test ./...`、Go 85% 覆盖率门槛、上传 `coverage.out` 与 `coverage.html` |
| `api-mutation` | `services/api/`、`go.work` | gremlins 对 `internal/domain/...` 与 `internal/app/...` 做 diff 变异，efficacy 70、mcover 60 |
| `e2e-smoke` | `apps/web/`、`design/source/`、`packages/`、根依赖声明与锁文件、`services/api/`、`go.work` | 首页、私聊、群聊、可访问性 |
| `web-ci` | 始终运行 | 汇总 `web`、`web-security`、`e2e-smoke`；任一失败或取消则失败 |
| `ci` | 始终运行 | 汇总 `web-ci` 与全部后端 job；失败或取消则失败 |

分支保护勾 `web-ci` 与 `ci`：前者是前端专属必填检查，后者是全仓必填检查。路径过滤跳过的 job 不算失败。`apps/admin` 还没有工程，目前只并入 `gate`；`packages/` 同时触发 `gate`、`web` 与 `e2e-smoke`，但 `packages/contracts` 没有独立 job。两者建工程后各自补 job。

## Docker

服务端镜像从仓库根构建。迁移脚本已嵌入二进制，`LUNYU_AUTO_MIGRATE` 默认关闭。

```sh
docker build -f services/api/Dockerfile -t lunyu-api:local .
docker run --rm -p 8080:8080 \
  -e LUNYU_DATABASE_URL='postgres://<user>@127.0.0.1:5432/lunyu_dev?sslmode=disable' \
  lunyu-api:local
```

客户端镜像同样从仓库根构建。`LUNYU_API_UPSTREAM` 决定 `/api` 的去向；Linux 下访问宿主机服务时给容器加 `--add-host=host.docker.internal:host-gateway`。

```sh
docker build -f apps/web/Dockerfile -t lunyu-web:local .
docker run --rm -p 8081:80 \
  -e LUNYU_API_UPSTREAM='http://host.docker.internal:8080' \
  lunyu-web:local
```

带内容哈希的 `/assets/` 长缓存，`index.html` 缓存 60 秒，其余路由回落 `index.html`。

## 部署

腾讯云新加坡主机 `tx` 的 Docker Compose + Caddy 部署、发布、迁移、回滚、密钥轮换与告警处理见 `deploy/README.md`。公网只开 Caddy 的 80/443，API 与数据库只在 Compose 内网可达。

## 文档怎么读

先读 `docs/prd.md` §1 到 §4，弄清产品是什么、给谁、这一版做什么。界面以 `design/baseline/` 的图为准。接口契约与数据模型在 `docs/tech-specs/lunyu-0-tech-spec.md` §3 与 §5。议题的验收项与实现记录在 `.scratch/lunyu-0-v1/issues/`。

## 已知限制

- 登录凭证校验是开发适配器（`Authorization: Bearer dev:<accountRef>`），真实账号体系未接。
- 游客设备标识与出口地址直接取请求头，可伪造；游客会话认领只凭游客标识。这两项需要可信代理或服务端签名身份。
- 模型只有假实现，真实供应商未接。
- 性能数据来自 Playwright 与 Chrome DevTools 协议模拟，未在中端安卓真机测量。
- tx 环境按 demo 定位：假模型、开发态鉴权、可伪造的游客标识，不能当作生产环境。
