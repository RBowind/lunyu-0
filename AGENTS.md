# 论鱼执行规则

先读 `../team-baseline/README.md` §2 到 §4，再读下面标为适用的基线文件。两者冲突时以本项目为准。

## 适用范围

| 基线 | 适用情况 |
|---|---|
| `dev.md` §1 | 需求、设计两个节点适用；编码、测试、发布、线上运行现阶段 N/A |
| `dev.md` §2–§4、§6–§8 | 适用；§2 的验收台账与追踪表在行为规格落地前 N/A；§7 的架构债随 `architecture.md` 启用 |
| `dev.md` §5 | 提交前、合并前、夜间三层适用；文档索引与文档同步检查未建，行为规格落地时补 |
| `ui-design.md` §1–§6、§8 | 适用 |
| `ui-design.md` §7 | 交付物适用；静态检查目前只查硬编码颜色 |
| `architecture.md` §1–§8 | 现阶段 N/A：契约与部署目标未定。tech design 起复制 `arch-template.md` 另立文档，逐节启用 |

## 目录

| 路径 | 规则 |
|---|---|
| `apps/web/` | 使用者端单页应用；构建、组件测试、端到端都在这层目录内 |
| `apps/web/Dockerfile` | 客户端镜像；静态资源与 `/api` 反代规则在此维护 |
| `apps/web/nginx/` | 客户端镜像的 nginx 模板；`LUNYU_API_UPSTREAM` 在运行时注入 |
| `apps/admin/` | 后台管理，当前只有骨架；开工时在此目录内建工程 |
| `services/api/` | Go 服务端；模块根、迁移、集成测试与 Dockerfile 都在这层目录内 |
| `services/api/.golangci.yml` | 服务端 lint 配置；v2 格式，standard 默认集加聚焦规则 |
| `packages/` | 被两个以上应用共享的契约与组件；只有一个应用用的代码不放在这里 |
| `.github/workflows/ci.yml` | 合并前流水线；按目录过滤，`web-ci` 是前端必填检查，`ci` 是全仓必填检查 |
| `.github/workflows/nightly.yml` | 夜间全量端到端、性能、视觉、依赖与漏洞扫描 |
| `Makefile` | 本地门禁入口；`make ci` 复现合并前检查 |
| `docs/prd.md` | 产品事实的唯一来源，只写现值 |
| `docs/agents/` | 工程技能的仓库级配置：议题追踪、分诊标签、领域文档读取规则 |
| `design/screens.md` | 画面与组件的清单、改动流程 |
| `design/source/` | Open Design 的导出物，只读。要改设计改 Open Design 里的项目，再导出 |
| `design/baseline/` | 基准图，与源文件同一次提交 |
| `tools/` | 检查、覆盖率与变异脚本；第三方工具在 Makefile 与 CI 固定版本，非零退出即失败 |

## 命令

| 命令 | 覆盖 |
|---|---|
| `make ci` | gate、客户端全部检查、前端依赖审计与密钥扫描、服务端静态检查与单元测试、golangci-lint、安全扫描、集成测试、两侧覆盖率门槛、变异测试、端到端冒烟 |
| `make web` | 客户端三条类型检查、lint、格式、覆盖率、构建与体积预算 |
| `make web-security` | 前端 gitleaks 与生产依赖审计 |
| `make test` | 客户端单元测试与不连库的 Go 测试 |
| `make coverage` | 客户端四条覆盖率门槛与 Go 总语句覆盖率门槛 |
| `make lint` | ESLint、gofmt、go vet |
| `make build` | 客户端产物与 Go 二进制 |
| `make api-lint` | 服务端 golangci-lint |
| `make api-security` | 服务端 gitleaks、govulncheck、gosec |
| `make api-mutation` | 服务端 `internal/domain` 与 `internal/app` 的 diff 变异测试 |

| 命令 | 覆盖 |
|---|---|
| `pnpm typecheck` / `typecheck:node` / `typecheck:e2e` | 三条类型检查 |
| `pnpm lint` / `format` | ESLint、Prettier 检查 |
| `pnpm test` / `test:coverage` | 客户端单元测试、覆盖率测试 |
| `pnpm test:api` / `coverage:api` | 不连库的 Go 测试、Go 覆盖率 |
| `pnpm e2e:smoke` / `e2e` | 主路径冒烟、全量端到端 |

## CI

`ci.yml` 的 `changes` job 读取路径过滤结果，`gate`、`web`、`web-security`、`api`、`api-lint`、`api-security`、`api-integration`、`api-mutation`、`e2e-smoke` 据此执行；`web-ci` 聚合前端 job，`ci` 用 `if: always()` 汇总全仓，路径过滤产生的 skipped 不算失败。分支保护勾 `web-ci` 与 `ci`：前者是前端专属必填检查，后者是全仓必填检查。`web` 构建后跑 size-limit，按 gzip 检查 JS 150 kB、CSS 10 kB。`api-integration` 的步骤名为 test with coverage，一次测试同时产出覆盖率报告与 HTML。`api-mutation` 在 PR 上对比 `origin/$GITHUB_BASE_REF`，在 push main 上对比 `HEAD^`。

`apps/admin` 当前没有工程，路径变化只触发 `gate`；`packages/` 触发 `gate`、`web` 与 `e2e-smoke`，`packages/contracts` 没有独立 job。两者有构建与测试后各自补 job。夜间任务覆盖全量端到端、视觉、性能、可访问性、`govulncheck` 与 `pnpm audit --prod`。

## Docker

```sh
docker build -f services/api/Dockerfile -t lunyu-api:local .
docker build -f apps/web/Dockerfile -t lunyu-web:local .
```

服务端镜像以 `nonroot` 运行，暴露 8080，不默认开自动迁移。客户端镜像用 nginx 托管构建产物，`/api` 反代到 `LUNYU_API_UPSTREAM`，SPA 路由回落 `index.html`，哈希资源长缓存、`index.html` 短缓存。

## 编号

| 族 | 用法 | 例子 |
|---|---|---|
| 屏 | `BEH-<屏名>` | `BEH-HOME`、`BEH-SINGLE`、`BEH-GROUP` |
| 行为 | `BEH-<屏名>-<四位序号>` | `BEH-SINGLE-0003`，在行为规格里启用 |
| 验收 | `ACC-<四位序号>` | `ACC-0001`，台账行写对应的 BEH |
| 画面 | `S<屏序号>.<状态序号>` | `S02.4`，设计稿画面标识 |

异常、非功能、任务三族用 `ERR-`、`NFR-`、`T-` 加四位序号，形式同 `dev.md` §3，有对象时启用。

编号一经发布不复用。删除在原位留墓碑：编号、删除日期、原因、替代编号。

引用写「文档名 §节号」，同一份文档写「§节号」。行号与标题文字不作锚点。

## 术语

`docs/prd.md` 附录 E 的表是唯一来源。禁用列里的叫法在任何可见文案、注释、提交信息里都不出现。

## 提交

`类型(范围): 中文说明`。类型取 `docs / design / feat / fix / test / refactor / chore`，范围取 `prd / screens / tokens / gate / repo`。一次提交只做一件事；文档与设计稿同时改动时分两次提交，间隔不超过一个工作日。文档与实现同一次提交或相邻提交，文档不落后超过一个工作日。

## 交付前

`node tools/gate.mjs` 全绿。四项检查覆盖术语、口径数字、颜色封闭集合、清单文件存在。提交前跑 `make ci`：客户端三条类型检查、lint、格式检查、覆盖率测试、构建与体积预算，前端 gitleaks 与生产依赖审计，服务端 gofmt、vet、不连库测试、golangci-lint、安全扫描、集成测试、变异测试与构建，以及首页、私聊、群聊、可访问性冒烟。设计稿每次改动按 `ui-design.md` §8 的十二条评审。视觉差异以基准图为准，允许的差异只有字体渲染。

## 禁止

- 在 `design/source/` 里手改，或在别处复制一份 token。
- 在设计稿里写 `tokens.css` 之外的颜色字面量。
- 在 `prd.md` 里写接口、表结构、字段名。那是行为规格与契约的位置。
- 引入第三种信号色相。
- 使用禁用叫法：角色、人物、AI、bot、token、点数、积分、充值、用户。
- 把 43 位、3–7 位、48 位或 52 位写进任何新的文案；智者总数 54，群聊固定 8 席。

## Agent skills

### Issue tracker

议题是 `.scratch/<功能名>/` 下的本地 markdown。见 `docs/agents/issue-tracker.md`。

### Triage labels

五个默认字符串：`needs-triage`、`needs-info`、`ready-for-agent`、`ready-for-human`、`wontfix`。见 `docs/agents/triage-labels.md`。

### Domain docs

单上下文：术语在 `docs/prd.md` 附录 E。见 `docs/agents/domain.md`。
