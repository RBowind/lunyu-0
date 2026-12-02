# lunyu-0 执行规则

先读 `../team-baseline/README.md` §2 到 §4，再读下面标为适用的基线文件。两者冲突时以本项目为准。

## 适用范围

| 基线 | 适用情况 |
|---|---|
| `dev.md` §1 | 需求、设计两个节点适用；编码、测试、发布、线上运行现阶段 N/A |
| `dev.md` §2–§4、§6–§8 | 适用；§2 的验收台账与追踪表在行为规格落地前 N/A；§7 的架构债随 `architecture.md` 启用 |
| `dev.md` §5 | 提交前一层适用；合并前与夜间现阶段 N/A；文档索引与文档同步检查未建，行为规格落地时补 |
| `ui-design.md` §1–§6、§8 | 适用 |
| `ui-design.md` §7 | 交付物适用；静态检查目前只查硬编码颜色 |
| `architecture.md` §1–§8 | 现阶段 N/A：无代码、契约与部署目标。tech design 起复制 `arch-template.md` 另立文档，逐节启用 |

## 目录

| 路径 | 规则 |
|---|---|
| `apps/web/` | 使用者端单页应用；构建、组件测试、端到端都在这层目录内 |
| `apps/admin/` | 后台管理，当前只有骨架；开工时在此目录内建工程 |
| `services/api/` | Go 服务端；模块根、迁移、集成测试都在这层目录内 |
| `packages/` | 被两个以上应用共享的契约与组件；只有一个应用用的代码不放在这里 |
| `docs/prd.md` | 产品事实的唯一来源，只写现值 |
| `docs/agents/` | 工程技能的仓库级配置：议题追踪、分诊标签、领域文档读取规则 |
| `design/screens.md` | 画面与组件的清单、改动流程 |
| `design/source/` | Open Design 的导出物，只读。要改设计改 Open Design 里的项目，再导出 |
| `design/baseline/` | 基准图，与源文件同一次提交 |
| `tools/` | 检查脚本，零依赖，非零退出即失败 |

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

`node tools/gate.mjs` 全绿。四项检查覆盖术语、口径数字、颜色封闭集合、清单文件存在。服务端检查在 `services/api/` 下跑 `go test ./...`；客户端检查在 `apps/web/` 下跑 `pnpm typecheck && pnpm test && pnpm build`，端到端从仓库根跑 `pnpm e2e`。设计稿每次改动按 `ui-design.md` §8 的十二条评审。视觉差异以基准图为准，允许的差异只有字体渲染。

## 禁止

- 在 `design/source/` 里手改，或在别处复制一份 token。
- 在设计稿里写 `tokens.css` 之外的颜色字面量。
- 在 `prd.md` 里写接口、表结构、字段名。那是行为规格与契约的位置。
- 引入第三种信号色相。
- 使用禁用叫法：角色、人物、AI、bot、token、点数、积分、充值、用户。
- 把 48 位或 52 位写进任何新的文案。

## Agent skills

### Issue tracker

议题是 `.scratch/<功能名>/` 下的本地 markdown。见 `docs/agents/issue-tracker.md`。

### Triage labels

五个默认字符串：`needs-triage`、`needs-info`、`ready-for-agent`、`ready-for-human`、`wontfix`。见 `docs/agents/triage-labels.md`。

### Domain docs

单上下文：术语在 `docs/prd.md` 附录 E。见 `docs/agents/domain.md`。
