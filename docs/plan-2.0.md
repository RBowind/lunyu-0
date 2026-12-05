# lunyu-0 2.0 课程版计划

## 目标

三屏（首页、私聊、群聊）与封版 2.0 领域对齐：54 位智者分九组、群聊固定 8 席每海一位、濠梁圣哲仅私聊。本机一条命令起，`pnpm gate` 过，PR 上 required checks 绿；课堂 2.4 现场跑一张 ticket。

## 不做

精选群组、MCP、后台、分享图、兑换码、思维模型库、真实模型供应商。

## 契约

| 文件 | 内容 |
|---|---|
| `packages/contracts/sea-groups.json` | 9 组：key、order、中英文名、type、中英文简介、每组 6 席 |
| `packages/contracts/sages.json` | 54 位：id、name、title、seaGroup、characterType、thoughts、portrait、welcome、questions、personaPrompt、birth、death、sortOrder |
| `design/source/assets/portraits/sage-<id>.webp` | 54 张头像 |

数据快照取自 `https://lunyu.chat/api/philosophers` 与详情接口，日期 2026-12-05；头像来自封版仓库 `lunyu/public/avatars/`。

变更顺序：契约 → Go 迁移与目录 → Web 首页与群聊。

## 九张 ticket

| ID | 产物 | 验收 | 负责 |
|---|---|---|---|
| 01 | `docs/prd.md` 2.0 数字、`design/screens.md` 三屏十八态 | 每条 AC 有输入、期望结果、数据来源；不做清单非空 | Lead |
| 02 | `docs/team/{arch,ui-design,develop}.md`、根 `AGENTS.md` | 新机器 clone 后三条命令十分钟跑绿；只改 README 的提交也过 CI | Lead |
| 03 | 54 位入库、目录 API 带 `seaGroup`/`characterType`、九组各 6 | 迁移可重跑；`/api/v1/sages` 返回 54 条；下架不出现 | 后端 worker |
| 04 | 首页九组、每组 6 卡、组标题与“论鱼八海”分隔 | 移动端 390 不换行；空组占位；54 位全展示 | 首页 worker |
| 05 | 私聊 54 位档案、欢迎语、三条引导问题、历史 | 任选一位智者能开聊；历史翻页与断流重试不变 | Lead + 首页 worker |
| 06 | 八海编制后端：固定 8 席、濠梁排除、同海替补、共议规则 | council 单测覆盖 8 席/每海一位/排除/替补/不足；群聊一轮 8 席 | 后端 worker |
| 07 | 群聊前端：8 席阵容、点名、暂停/续轮、390 布局 | 阵容条显示 8 位；点名只答一位；8 个头像不溢出 | 群聊 worker |
| 08 | 游客第 4 次 429、客户端弹窗与登录入口 | 第 4 次请求 429 `GUEST_EXHAUSTED`；弹窗后可登录 | 后端 + 群聊 worker |
| 09 | `/api/health`、request_id 日志、首字延迟/5xx/额度拒绝三项指标、6 个 required checks、wiki 与决策记录 | 坏请求能用 request_id 跟到日志；PR 红时不能合 | Lead |

## 编排

| 分支 | 范围 | 对应 ticket |
|---|---|---|
| `feat/2.0-backend` | `services/api/**`、迁移、council、health、429 | 03、06、08、09 服务端 |
| `feat/2.0-home` | `apps/web/src/contexts/catalog/**`、首页样式、e2e home | 04、05 展示 |
| `feat/2.0-group` | `apps/web/src/contexts/conversation/**`、群聊样式、e2e group/guest | 07、08 客户端 |
| `main` | 契约、文档、集成、门禁、部署 | 01、02、09 文档与集成 |

集成顺序：后端 → 首页 → 群聊 → 文档与门禁。每个分支跑自己的测试，合并后在 `main` 跑 `make ci`。

## 课堂演示

| 步 | 动作 | 可观察结果 |
|---|---|---|
| 1 | 首页 | 九组标题、54 位智者、每组 6 位，“论鱼八海”分隔 |
| 2 | 群聊提题 | 阵容条 8 位，八海各一位；依次发言，后一位引用前文 |
| 3 | 游客第 4 次 | 后端 429，客户端弹“免费体验用完了”并给登录入口 |
| 4 | 2.4 现场 ticket | 先跑红（第 4 次返回 200），改一行后转绿（429） |

## 风险

- 54 张头像约 3.7 MB，首页一次性加载会拖慢首屏；首页 worker 需要 lazy 加载，首屏只 eager 前两组。
- 群聊 8 席生成时间约为 3–7 席的 1.5 倍；假模型可调首字延迟，课堂用预跑结果，不现场等满 8 位。
- 第二章现有 29 页按 12 位/3–7 位写，需按 54/8 改数字与截图；讲师侧同步改。
