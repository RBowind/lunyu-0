# lunyu-0

论鱼首版：把多位历史智者请到同一张桌前。私聊和一位智者把一件事想清楚，群聊按话题匹配 3–7 位依次论见，后发言的人看得见前面说过的话。

仓库里是完整实现：React 单页客户端、Go 服务端、PostgreSQL 存储、43 位智者档案，以及设计源、基准图与议题记录。

## 快速启动

需要 Go 1.27、Node.js 26、pnpm 12、PostgreSQL。

### 服务端

```sh
createdb lunyu_dev
export LUNYU_HTTP_ADDR=127.0.0.1:18080
export LUNYU_DATABASE_URL='postgres://<user>@127.0.0.1:5432/lunyu_dev?sslmode=disable'
export LUNYU_AUTO_MIGRATE=true
go run ./cmd/lunyu-api
```

`LUNYU_HTTP_ADDR` 与 `LUNYU_DATABASE_URL` 必填。`LUNYU_AUTO_MIGRATE=true` 在启动时执行 `migrations/` 并写入 43 位智者种子。

模型当前只有假实现：首字延迟、断流、空应答、匹配为空分别由 `LUNYU_FAKE_FIRST_TOKEN_DELAY`、`LUNYU_FAKE_CUT_AFTER_CHARS`、`LUNYU_FAKE_EMPTY`、`LUNYU_FAKE_MATCH_EMPTY` 控制。

### 客户端

```sh
pnpm install
pnpm dev
```

开发服务器在 `http://127.0.0.1:5173`，`/api` 代理到 `127.0.0.1:18080`。API 端口不同时，启动前设 `LUNYU_E2E_API_PORT`。

## 目录

| 路径                          | 内容                                                      |
| ----------------------------- | --------------------------------------------------------- |
| `cmd/lunyu-api/`              | 服务端唯一装配根                                          |
| `internal/domain/`            | 领域规则：智者目录、会话、账号、钱包、兑换码              |
| `internal/app/`               | 用例与端口：catalog、conversation、account、wallet        |
| `internal/adapter/`           | 端口实现：http、postgres、memory、llm                     |
| `internal/platform/`          | 配置、连接池、时钟                                        |
| `migrations/`                 | 建表迁移与智者种子                                        |
| `src/`                        | 客户端：bootstrap、contexts、routes、ui、platform、styles |
| `e2e/`                        | 端到端用例与夹具                                          |
| `design/source/`              | Open Design 导出的设计源，只读                            |
| `design/baseline/`            | 每个画面的基准图                                          |
| `design/screens.md`           | 画面、状态与源文件清单                                    |
| `docs/prd.md`                 | 产品事实唯一来源                                          |
| `docs/tech-specs/`            | tech spec、依据与待办                                     |
| `.scratch/lunyu-0-v1/issues/` | 议题与验收记录                                            |
| `tools/gate.mjs`              | 提交前四项检查                                            |
| `tools/export-design.mjs`     | 从 Open Design 重导出设计源与基准图                       |

## 测试与检查

服务端测试会清空并重建测试库，库名必须以 `_test` 结尾或含 `_fix` 段。

```sh
TEST_DATABASE_URL='postgres://<user>@127.0.0.1:5432/lunyu_test?sslmode=disable' go test ./...

pnpm typecheck
pnpm test
pnpm lint
pnpm build
```

端到端只连专用库，库名必须含 `_e2e` 或 `_fix` 段；端口可用 `LUNYU_E2E_API_PORT`、`LUNYU_E2E_WEB_PORT` 覆盖。

```sh
LUNYU_E2E_DATABASE_URL='postgres://<user>@127.0.0.1:5432/lunyu_e2e?sslmode=disable' pnpm e2e
```

提交前跑门禁，四项分别检查术语、口径数字、颜色封闭集合、清单引用的文件是否存在。

```sh
node tools/gate.mjs
```

## 文档怎么读

先读 `docs/prd.md` §1 到 §4，弄清产品是什么、给谁、这一版做什么。界面以 `design/baseline/` 的图为准。接口契约与数据模型在 `docs/tech-specs/lunyu-0-tech-spec.md` §3 与 §5。议题的验收项与实现记录在 `.scratch/lunyu-0-v1/issues/`。

## 已知限制

- 登录凭证校验是开发适配器（`Authorization: Bearer dev:<accountRef>`），真实账号体系未接。
- 游客设备标识与出口地址直接取请求头，可伪造；游客会话认领只凭游客标识。这两项需要可信代理或服务端签名身份。
- 模型只有假实现，真实供应商未接。
- 性能数据来自 Playwright 与 Chrome DevTools 协议模拟，未在中端安卓真机测量。
