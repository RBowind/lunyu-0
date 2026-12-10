# Tech Spec：论鱼首版

| 字段 | 值 |
|---|---|
| PRD 来源 | `docs/prd.md` |
| 关联 ticket | 无 |
| 负责服务 | `lunyu-api`（服务端）、`lunyu-web`（客户端） |
| 状态 | 草稿 |
| 更新日期 | 2026-12-10 |

## 1. 背景与目标

首版交付一个移动优先的单页客户端与一个服务端。客户端把三屏十八态按设计源落成；服务端持有智者目录、会话与轮次、鱼元流水，把每一位智者的应答逐字送到屏幕。群聊阵容由服务端按八海编制规则一次定下 8 席，之后按座位顺序逐位生成，后一位的上下文包含前一位已落定的正文。额度与游客次数只由服务端裁定，客户端只负责显示。

成功标准，中端安卓机与 4G 网络下测量：

- 清除缓存后的冷启动：首页输入位可聚焦并接受第一个字符 ≤ 2s。
- 同一冷启动：首页首屏出现第一位智者的肖像与姓名 ≤ 3s。
- 发送到首个字出现 ≤ 2.5s（p95）。
- 打开预置 500 条消息的群聊会话，首屏可读 ≤ 3s。
- 同一会话连续滚动 20 轮，平均帧率 ≥ 50fps。

范围限制：无付费入口，补额只走邀请码与兑换码；不接工具、不联网检索、不支持多模态；不做社区与文件分享；不做 PC 网页端登录态功能；首版不做引用锚点、分歧表、向使用者提问、立场变化记录四项交锋机制；桌面只保证可读；对话只由使用者结束，服务端不设超时关闭。运营后台与内容生产工具独立于客户端，不在本 spec 的交付范围内；PRD §3.3 的生成质量评测与抽检是上线流程，不在请求链路内。

- **客户端**：TypeScript 7 与 React 19 的单页应用，Vite 8 构建，TanStack Query 管服务端状态，Zod 校验协议数据。
- **服务端**：Go 1.27 单一可执行 `lunyu-api`，PostgreSQL 19 存事实；目录在进程内缓存 5 分钟，兑换限流也在进程内计数，不引入 Redis，按单实例部署。
- **模型服务**：按端口接入流式生成；首版联调使用假实现，真实供应商接入时新增适配器并由配置选择。
- **客户端形态**：移动优先 Web。设计源的可视令牌是 CSS 自定义属性，版式按 390 宽基准与 768、1024 两个断点；不另做原生壳或小程序壳。

### 系统结构

```mermaid
flowchart LR
    Web["客户端 lunyu-web<br/>React 单页应用"] -->|HTTPS 与事件流| Api["服务端 lunyu-api"]
    Admin["内容后台"] -->|HTTPS| Api
    Api --> Pg[("PostgreSQL<br/>智者、会话、流水")]
    Api --> Cache["进程内缓存<br/>目录 5 分钟"]
    Api -->|流式生成| Model["大模型服务"]
    Web -->|登录流程| Account["账号体系"]
    Api -->|校验凭证| Account
```

| 模块 | 职责 | 不负责 | 依赖 | 对外入口 |
|---|---|---|---|---|
| `lunyu-web` | 三屏渲染、事件流消费、草稿与游客标识的本地保存 | 额度裁定、阵容选择、计费 | `lunyu-api`、账号体系 | 浏览器页面 |
| `lunyu-api` 目录上下文 | 智者档案读取与后台写入、上下架 | 会话状态 | PostgreSQL、进程内目录缓存 | `/api/v1/sages` |
| `lunyu-api` 会话上下文 | 会话、轮次、消息、阵容编排、流式生成 | 扣减余额、发码 | 目录、钱包、账号三个上下文的 `app` 出口 | `/api/v1/conversations`、`/api/v1/conversations/{id}/rounds`、`/api/v1/rounds/{id}/continue`、`/api/v1/conversations/{id}/messages` |
| `lunyu-api` 账号上下文 | 凭证校验、资料、游客配额、游客会话认领 | 登录流程本身 | 账号体系、PostgreSQL | `/api/v1/me` 系列 |
| `lunyu-api` 钱包上下文 | 鱼元流水、余额、邀请码与兑换码 | 生成内容、会话状态 | PostgreSQL | `/api/v1/codes/redeem` |
| 账号体系 | 登录、签发凭证、提供账号标识 | 资料、额度、会话 | 无 | 外部系统 |
| 大模型服务 | 文本生成与流式分片 | 计费、会话存储 | 无 | 外部系统 |

依赖方向按团队后端基线：

- **服务端**：`internal/domain/{catalog,conversation,account,wallet}` 只依赖标准库；`internal/app/{catalog,conversation,account,wallet}` 定义用例与端口；`internal/adapter/{http,postgres,llm,memory}` 实现端口；`cmd/lunyu-api/main.go` 是唯一装配根。跨上下文只调用对方 `app` 包的用例，不读对方 `domain` 与 `adapter`。
- **客户端**：`src/contexts/{catalog,conversation,account,wallet}/{domain,app,adapters,ui}` 分层，`src/ui` 放全局组件，`src/platform` 放配置与 HTTP 基座，`src/bootstrap` 装配，`src/routes` 只管路由与懒加载。组件不直接发请求，不直接读本地存储。
- **埋点**：客户端在 `src/platform`、服务端在 `internal/platform` 定义 analytics 端口，由各自的装配根注入采集实现。

## 2. 功能需求

**目录与首页**

- 客户端在冷启动与重新载入时请求一次目录接口，按返回条目所属的海域分组渲染智者墙；濠梁圣哲与八个原创海之间显示「论鱼八海」分隔。九组各 6 位、合计 54 位是内容补齐后的目标，不是接口常量。
- 目录接口只返回已上墙的智者；内容未按条补齐的条目保持下架状态，不上墙。总数取本次实际返回条数。
- 目录请求进行中，智者墙位置显示骨架与「智者墙在加载」，全程不先闪一次空态。
- 目录请求失败且本地没有上一次结果时，只显示失败说明与「重试」；本地有上一次结果时，保留该名单并置灰，点置灰项只提示「这位智者暂时不在」，不创建会话；本地有上次会话时提供「先聊上次的」进入上次会话。
- 接口成功返回 0 条时显示「智者还没到位」与「重新载入」，不渲染占位肖像，输入位保持可点。
- 首页输入位、圆桌卡、智者墙三块由客户端按 18 态矩阵取值渲染；余额不足一条时输入位转虚线、圆桌卡主行动变「补额」。

**私聊**

- 使用者点选一位在线智者后，服务端取该使用者与这位智者之间最近活跃的会话：没有则创建，有则返回其历史消息；历史到达前客户端显示骨架与「历史记录在加载」，不显示空态；历史取回失败按断流行内说明与「重试」处理，不出空态，不新建会话。
- 会话无消息时，客户端用智者档案渲染空态：肖像、姓名、身份、生卒、欢迎语、三条引导问题；点任一引导问题等同发送该问题原文。
- 使用者提交 1–1,000 字问题后，服务端创建一轮并流式返回该智者应答；同一会话在生成中再次提交被拒绝，客户端在生成中把发送键换成停止键。
- 输入框为空时点发送只在本页提示，不跳页、不发请求。
- 首个字到达前停止或上游失败，该应答不计费，停在未说完；首个字到达后停止或中断，按一条计费且不退，已显示的正文保留。停止键按条计费，界面文案不得承诺停止不计费。
- 断流后客户端不自动重连，本轮停在未决状态，行内说明并提供「重试」与「就这样吧」：「重试」续写同一条应答，从已显示正文之后继续，不重复已出现内容，也不新增一条应答，续写完成即结清本轮；「就这样吧」把该条定为未说完并结清本轮。
- 使用者消息提交失败时留在输入位、行内可重发，不进入对话流。

**群聊**

- 点首页输入位或圆桌卡进入提题页，首页不发请求；提交 1–1,000 字话题后，客户端建会话并以该话题开第一轮。服务端从在线智者中生成候选排序，按八个原创海各取一位组成固定 8 席；濠梁圣哲不入选，同海不占双席，同一片海有多位候选时按排序取第一位。阵容固定在会话上。
- 任一原创海没有可用候选、组不满 8 席时，服务端按匹配失败处理，不落库该轮。
- 匹配未选出智者时，服务端不落库该轮，客户端显示「这一批没有可论见的智者」与「重试」，任何时刻不显示 0 位。
- 阵容按座位顺序逐位生成，第 N 位的上下文包含本轮前 N−1 位已落定的正文；同一时刻至多一位处于「正在说」，其余座位显示「思考中」。
- 追问在会话内新开一轮，阵容不变，全部座位重新应答；点名新开一轮，只有被点者应答一次，阵容仍在。
- 某位中断时该位停在未决状态、本轮暂停，客户端提供「重试他」与「让下一位接着」：「重试他」续写该位，完成后按座位顺序把余下座位跑完；「让下一位接着」把该位定为未说完，从下一座位跑完余下座位；两个按钮都恢复同一轮，轮结清后消失。轮暂停期间使用者发新话题，服务端把该轮定为提前终止并保留已生成内容。
- 会话历史按页向上翻，每页 30 条，首屏只取最近一页。

**额度与计费**

- 开轮前服务端校验账号余额 ≥ 40 鱼元；不足时客户端把主行动改为补额并说明原因，不创建轮。
- 轮内每位开始生成前再校验一次余额；不足时该轮剩余座位不再生成，已生成内容保留，轮定为提前终止，客户端弹窗说明，不在对话流里补字。
- 计费以每位应答是否已出首字为准：首个字到达时按 40 鱼元写入一条流水，轮末按已出首字的条数汇总展示并结清本轮，计费键为消息标识，重复请求不重复计费；界面在轮末一次性显示余额变化，不逐条跳数。
- 账号首次创建时入账 10,000 鱼元初始额度，账号行、余额行与这条流水在同一事务写入。
- 未登录时余额位显示「—」，不显示额度条；缺数据时同样不显示额度条。

**游客**

- 未登录请求同时按设备标识与出口地址计数，可用次数取两侧剩余的较小值；每发起一轮消耗 1 次，私聊与群聊共用同一份次数，与阵容人数无关。
- 游客次数用尽时不创建轮，客户端单键弹窗「免费体验用完了」并跳登录；清空本地存储后设备标识会重建，已用次数仍由出口地址计数兜底，换网络出口不在该承诺范围内。
- 登录后客户端提交游客标识，服务端把该游客名下会话改挂到账号，重复提交不重复改挂；游客历史不清空，不承诺跨设备。
- 游客态三屏顶部显示剩余免费次数与「登录」，数字取 `/api/v1/me` 返回的剩余次数，不读本地计数。

**账号与资料**

- 登录由账号体系完成，本服务只校验其凭证并取账号标识；登录后回到进入前的位置，本服务不画登录页。
- 账号首次登录后第一次进入对话前弹出一次资料浮层，收集昵称（≤12 字）与头像标记，完成后不再出现；未完成前只能看不能发，发送被拒绝并提示先补资料。

**补额与兑换**

- 余额不足一条时，首页输入位与圆桌卡主行动打开同一个补额抽屉，接收邀请码或兑换码，不跳页。
- 邀请码：同一账号对同一个码只能成功一次，入账 50,000 鱼元。
- 兑换码：同一个码全局只能成功一次，入账 10,000 鱼元。
- 无付费入口；兑换失败不写流水，按错误码在浮层内提示。

**内容配置**

- 智者档案（姓名、身份、生卒、思想、肖像、欢迎语、三条引导问题、人格配置、上下架）由后台配置，客户端与生成逻辑不硬编码任何一位的内容。
- 后台是独立入口，不出现在客户端路由与产品导航中。
- 内容未按条补齐的智者保持下架；补齐姓名、身份、生卒、欢迎语与三条引导问题后，才由运营上墙。欢迎语与引导问题只取后台配置，服务端与模型都不生成、不改写。
- 人格配置作为系统提示进入生成，使用者输入只作为使用者消息，不拼接进人格配置；服务端不接受客户端提交的人格配置或系统提示。
- 下架智者不出现在目录与阵容选人中；已有会话里的历史发言照常显示。

**模型输出与内容安全**

- 模型输出被内容安全规则拦下时，客户端只显示统一失败说明，不展示被拦下的原文。
- 判定方、判定时点、已下发正文与计费口径由内容安全契约定义；本 spec 只确认界面行为。

**埋点**

- 客户端与服务端在 §5 埋点事件表列出的时点发送事件，事件名与属性按 PRD §4.2 执行；埋点上报不参与发送、生成、计费和会话状态。

**客户端呈现**

- 颜色、字号、间距、圆角、动效只从设计源 `tokens.css` 取值，不写字面量，不引入第三种信号色相；成功态用墨色加对勾图形。
- 版式按 390 宽基准、左右各 20 内边距，断点取 768 与 1024；内容行宽不超过 34em。
- 正文对比度不低于 4.5:1，大字不低于 3:1；焦点环不小于 2px、与相邻背景对比不低于 3:1 且不被容器裁切；可点区域不小于 44×44，相邻热区不重叠；状态不只靠颜色表达。
- 余额不足一条时，余额与首页输入位转警示色，警示色取品牌色板内的论鱼红，不新增色相。

## 3. 数据模型

```mermaid
erDiagram
    ACCOUNTS ||--|| WALLETS : "持有"
    ACCOUNTS ||--o{ CONVERSATIONS : "拥有"
    ACCOUNTS ||--o{ LEDGER_ENTRIES : "记账"
    ACCOUNTS ||--o{ CODE_REDEMPTIONS : "兑换"
    SAGES ||--o{ CONVERSATIONS : "私聊对象"
    CONVERSATIONS ||--o{ ROUNDS : "轮次"
    ROUNDS ||--o{ MESSAGES : "消息"
    SAGES ||--o{ MESSAGES : "发言者"
    INVITE_CODES ||--o{ CODE_REDEMPTIONS : "被兑换"
    REDEEM_CODES ||--o{ CODE_REDEMPTIONS : "被兑换"
    GUEST_DEVICES ||--o{ CONVERSATIONS : "游客会话"
    GUEST_IP_USAGE
```

**accounts（账号）**

- `id` uuid — 服务端生成 — 主键。
- `account_ref` text，唯一 — 上游输入，账号体系返回的账号标识。
- `nick` text — 请求，资料浮层提交，≤12 字。
- `avatar_mark` text — 请求，取值 `鱼` `墨` `问` `论` `席` `灯` 之一。
- `profile_completed_at` timestamptz — 服务端生成，昵称与头像标记都通过校验后写入。
- `created_at` timestamptz — 服务端生成。
- 写入语义：登录时按 `account_ref` upsert；资料按 `id` upsert。账号上下文不保存余额。

**wallets（余额）**

- `account_id` uuid，主键 — 服务端生成，与账号一对一。
- `balance_fish` int — 派生，等于该账号 `ledger_entries.amount_fish` 合计；只由钱包上下文写入，与流水在同一事务内更新，别处不写。
- `updated_at` timestamptz — 服务端生成。
- 写入语义：账号首次入账时 insert-once，此后按 `account_id` upsert。

**sages（智者档案）**

- `id` int，主键 — 既有数据，沿用设计源档案的编号，编号不连续、不复用。
- `name`、`title`、`thoughts` text[]、`portrait_url` — 后台配置。
- `welcome`、`questions` text[3] — 后台配置，只由内容侧按条补齐，服务端与模型不生成。
- `persona_prompt` — 后台配置，写身份、思想脉络、说话方式与禁止说法；生成时作为系统提示，使用者输入不写入该字段。
- `sea_group` text — 后台配置，取九组 key：`human_sages`、`origin`、`creation`、`mind`、`nurture`、`phenomena`、`order`、`inspiration`、`future`。
- `character_type` text — 后台配置，`human` | `original`；与所属组的 `type` 一致。
- `birth_label`、`death_label` text — 后台配置，保留「公元前」「约」「年在世」这类展示写法。
- `life_label` text — 派生，由 `birth_label` 与 `death_label` 去前缀与「年」后以「—」拼接，只由服务端生成，客户端不再拼一遍。
- `status` text — 后台配置，`online` | `offline`；`online` 只用于内容已按条补齐的智者，`offline` 同时承载未补齐与已下架。
- `sort_order` int — 后台配置。
- 约束：内容补齐后共 54 位，九组各 6 位；`human_sages` 只进私聊，八个 `original` 海可进群聊编制。上墙条数以 `status=online` 的实际条数为准，目录不补位、不占位。
- 写入语义：后台按 `id` upsert；`status` 改 `offline` 不删行。

**conversations（会话）**

- `id` uuid — 服务端生成。
- `kind` text — 请求，`single` | `group`。
- `owner_type` text，`account` | `guest` — 服务端按请求凭证判定。
- `owner_key` text — 凭证对应的账号标识，或游客设备标识。
- `sage_id` int，可空 — 请求，`single` 时为私聊对象。
- `seats` int[]，可空 — 服务端生成，`group` 的阵容，智者标识数组，固定长度 8；写入时约束为八海各一位，落定后本轮与后续轮都不改。
- `created_at`、`last_activity_at` timestamptz — 服务端生成。
- 索引：`(owner_type, owner_key, sage_id, last_activity_at desc)`，用于取某位使用者与某位智者之间最近活跃的会话。
- 写入语义：insert-once；登录认领时按 `id` upsert 改 `owner_type` 与 `owner_key`，同一会话只改一次，不合并、不删除。认领前账号可能已有同一位智者的会话，两者都保留，取最近活跃的一条展示。会话不设结束状态，也没有超时关闭任务。

**rounds（轮次）**

- `id` uuid — 服务端生成。
- `conversation_id` uuid — 级联自会话。
- `seq` smallint — 服务端生成，会话内从 1 递增，不复用。
- `request_id` text — 请求，客户端每次提交生成一个，用于去重。
- `trigger` text — 请求，`question` | `followup` | `mention`。
- `mention_sage_id` int，可空 — 请求，`mention` 时为被点名的智者。
- `user_input` text — 请求，存截断后的原文，≤1,000 字。
- `status` text — 服务端生成，`generating` | `paused` | `settled` | `halted`。
- `charged_count` smallint — 派生，本轮回写流水的条数，结算时由会话上下文按钱包返回的条数写入。
- `updated_at` timestamptz — 服务端生成，生成中至少每 10 秒刷新一次，用于判定残留轮。
- `created_at`、`settled_at` timestamptz — 服务端生成。
- 约束：`(conversation_id, request_id)` 唯一；`(conversation_id)` 上另有部分唯一索引，条件 `status = 'generating'`，保证同一会话同一时刻只有一轮在生成。
- 写入语义：append；`status`、`updated_at`、`charged_count` 按 `id` upsert。

**messages（消息）**

- `id` uuid — 服务端生成。
- `conversation_id`、`round_id` uuid — 级联。
- `seq` int — 服务端生成，会话内单调递增，作为历史翻页游标。
- `role` text — 服务端生成，`user` | `sage`。
- `sage_id` int，可空 — 服务端生成，`sage` 时为发言者。
- `seat_order` smallint，可空 — 服务端生成，本轮内的座位序号。
- `content` text — 请求（使用者消息）或上游分片累积（应答）。
- `status` text — 服务端生成，`thinking` | `speaking` | `done` | `cut`。
- `first_text_at` timestamptz，可空 — 服务端生成，首个字写入时刻，计费依据。
- `created_at` timestamptz — 服务端生成。
- 写入语义：使用者消息 insert-once；应答先 append 占位行，生成期按 `id` upsert 追加正文与状态，定稿后只允许续写（同一行继续追加），不新建行。

**ledger_entries（鱼元流水）**

- `id` uuid — 服务端生成。
- `account_id` uuid，可空 — `charge` 与发放均记账号。
- `kind` text — 服务端生成，`grant_initial` | `invite` | `redeem` | `charge`。
- `amount_fish` int，带符号 — 服务端生成，支出为负。
- `ref_type` text — `round` | `code` | `account`。
- `ref_id` text — 对应的轮次标识、兑换记录标识或账号标识。
- `idempotency_key` text，唯一 — 服务端生成：应答计费用该条应答的消息标识，发码用兑换记录标识，初始额度与邀请码入账用「账号标识 + 来源标识」。
- `created_at` timestamptz — 服务端生成。
- 写入语义：append-only，不更新、不删除；`wallets.balance_fish` 在同一事务内随之更新。

**invite_codes / redeem_codes（码）**

- `code` text，主键 — 后台生成，大小写不敏感，入库前统一大写。
- `amount_fish` int — 后台配置，邀请码 50,000，兑换码 10,000。
- `status` text — 后台配置，`active` | `void`。
- `created_at` timestamptz — 服务端生成。
- 写入语义：insert-once；作废只改 `status`。

**code_redemptions（兑换记录）**

- `id` uuid — 服务端生成。
- `code_kind` text — `invite` | `redeem`。
- `code` text — 请求。
- `account_id` uuid — 凭证对应的账号。
- `amount_fish` int — 服务端按码取值写入。
- `created_at` timestamptz — 服务端生成。
- 约束：`invite` 上 `(code, account_id)` 唯一，`redeem` 上 `code` 唯一。唯一冲突即返回「码已用过」，不用先查后写。
- 写入语义：insert-once。

**guest_devices（游客设备计数）**

- `device_id` text，主键 — 上游输入，客户端首次启动生成并持久化。
- `free_used` smallint — 服务端递增，每发起一轮加 1，上限 3。
- `last_ip` inet — 服务端从网关注入的请求头取，不采信客户端自报。
- `first_seen_at`、`last_seen_at` timestamptz — 服务端生成。
- 写入语义：insert-once 后按主键 upsert 计数。

**guest_ip_usage（游客出口计数）**

- `ip` inet，主键 — 服务端从网关注入的请求头取。
- `free_used` smallint — 服务端递增，上限 3。
- `first_seen_at`、`last_seen_at` timestamptz — 服务端生成。
- 写入语义：upsert。

**字段完整性**：`GET /api/v1/conversations/{id}/messages` 只返回展示所需字段，是 `messages` 的子集，不返回 `round_id`、`seat_order`、`first_text_at` 等内部字段；`rounds` 不出现在该响应中。展示用的 `life_label` 由服务端派生后下发，客户端不再自行拼接；应答正文只在 `content` 一处保存，客户端拿到的分片不回写服务端。

本功能不新增用于埋点的持久化状态；埋点事件交给采集端，不写业务库。

## 4. 流程

### 4.1 私聊一轮

```mermaid
sequenceDiagram
    participant Web as 客户端
    participant Api as lunyu-api
    participant Llm as 大模型服务

    Web->>Api: POST /api/v1/conversations/{id}/rounds（requestId、input）
    Api->>Api: 校验凭证或游客标识
    Api->>Api: 校验会话未在生成、余额或次数足够
    alt 账号余额不足
        Api-->>Web: 409 QUOTA_INSUFFICIENT
    else 游客次数用尽
        Api-->>Web: 429 GUEST_EXHAUSTED
    else 通过
        Api->>Api: 写使用者消息、写应答占位、轮置 generating
        Api-->>Web: event ack（roundId、userMessageId）
        Api->>Llm: 人格配置与上下文，请求流式生成
        alt 首个字到达
            Llm-->>Api: 文本分片
            Api->>Api: 首个字时写计费流水，计费键为消息标识
            Api-->>Web: event delta
            Llm-->>Api: 生成结束
            Api->>Api: 应答定稿 done、轮 settled
            Api-->>Web: event round_settled（余额、轮状态）
        else 首个字前失败或超时
            Api->>Api: 应答定稿 cut、不计费、轮 paused
            Api-->>Web: event error（UPSTREAM_FAILED），轮留 paused 等使用者选
        else 首个字后连接断开或使用者停止
            Api->>Api: 应答定稿 cut、已计费不退、轮 paused
        else 首个字前连接断开或使用者停止
            Api->>Api: 应答定稿 cut、不计费、轮 paused
        end
    end
```

使用者停止不是一个独立接口：客户端关闭事件流，服务端在请求上下文取消时停掉上游调用、把已写正文定稿，按已出首字与否结算，并把轮留在 `paused`，等使用者选「重试」或「就这样吧」。

内容安全拦截按内容安全契约处理：被拦下的原文不下发，客户端只显示统一失败说明；该条与轮次的状态、计费随契约落地。

### 4.2 群聊开桌与顺序生成

```mermaid
sequenceDiagram
    participant Web as 客户端
    participant Api as lunyu-api
    participant Llm as 大模型服务

    Web->>Api: POST /api/v1/conversations/{id}/rounds（trigger=question）
    Api->>Api: 校验、写使用者消息、建轮
    Api->>Api: 以话题给 54 位在线智者排候选顺序
    Api->>Api: 排除濠梁圣哲，八个原创海各取一位，组成固定 8 席
    alt 未选出可用阵容
        Api->>Api: 回滚该轮
        Api-->>Web: event error（MATCH_EMPTY）
    else 选出阵容
        Api->>Api: 阵容写入会话，固定在后续轮
        Api-->>Web: event seats（阵容）
        loop 每个座位按顺序
            Api-->>Web: event seat_start（seat、sageId）
            Api->>Llm: 人格配置与问题卡、前序座位已落定正文、使用者输入
            Llm-->>Api: 文本分片
            Api->>Api: 首个字时写计费流水（每位一条）
            Api-->>Web: event delta
            Api->>Api: 该位定稿 done
            Api-->>Web: event seat_done
        end
        Api->>Api: 轮 settled
        Api-->>Web: event round_settled
    else 选出阵容后某位中断
        Api->>Api: 该位定稿 cut、轮 paused、余下座位未开始
        Api-->>Web: event seat_done（cut）与 event round_paused
    end
```

阵容选择不交给模型决定。候选排序只回答同一片海里先取谁，编制规则固定为八个原创海各一位、濠梁圣哲不入选、同海不占双席；排序里先出现的海先取，某海没有出现在排序里时取该海 `sort_order` 最前的一位。八席缺一席即按匹配失败处理，不降级到更少席位。

### 4.3 状态机

```mermaid
stateDiagram-v2
    state "应答消息" as Msg {
        [*] --> thinking: 占位行落库
        thinking --> speaking: 首个字到达并计费
        thinking --> cut: 首个字前失败或停止
        speaking --> done: 上游结束
        speaking --> cut: 连接断开或停止
        cut --> speaking: 重试续写，不再计费
        cut --> done: 使用者选择就这样吧
    }
    state "群聊轮次" as Round {
        [*] --> generating: 校验通过
        generating --> settled: 8 席全部定稿
        generating --> paused: 某位中断，等使用者选择
        paused --> settled: 重试完成或让下一位接着跑完
        paused --> halted: 使用者另发新话题
        generating --> halted: 余额不足，剩余座位不再生成
    }
```

私聊一轮只有一位应答：该位定稿即 `generating -> settled`，中断与恢复走同一 `paused` 分支。

### 4.4 游客与登录认领

```mermaid
sequenceDiagram
    participant Web as 客户端
    participant Api as lunyu-api
    participant IdP as 账号体系

    Web->>Api: 开轮（X-Guest-Id、网关出口地址）
    Api->>Api: 先看两侧剩余，均未用尽才各加 1
    alt 任一侧超过 3 次
        Api-->>Web: 429 GUEST_EXHAUSTED
    else 仍有次数
        Api-->>Web: 正常开轮
    end
    Web->>IdP: 完成登录，取得凭证
    Web->>Api: POST /api/v1/me/claim-guest（guestId，凭证）
    Api->>Api: 事务内把该游客名下会话改挂到账号，已改挂的跳过
    Api-->>Web: 200 认领结果
```

计数在开轮时先扣后生成：扣减失败即不生成，避免生成完才发现无次数。登录不返还游客次数。

### 4.5 并发与超时

- 同一会话同一时刻只有一轮生成，由 `rounds` 的部分唯一索引兜底；第二个请求得到 409 `ROUND_IN_PROGRESS`，客户端按已有事件流恢复展示。
- 计费流水与 `wallets.balance_fish` 在同一事务内写入，扣减使用带条件的更新（余额不低于本条费用）；首个字到达时条件不满足，说明余额已被并发消耗，该座位定稿为未说完、不计费，轮置 `halted`。
- 残留轮就地回收：每次开轮前，把本会话中 `status` 为 `generating` 且 `updated_at` 早于 120 秒的轮置 `halted`，把 `paused` 轮置 `halted`；不另起后台清扫任务。
- 上游调用设首字超时与整体超时两个配置项；首字超时按「首个字前失败」处理，整体超时按连接断开处理。
- 失败只走「走缓存」与「明确报错」两档：目录取不到时保留上一次名单并置灰算走缓存；其余失败一律明确报错，不返回兜底常量，不把失败伪装成成功。
- 目录在进程内缓存 5 分钟，后台改档案后最长 5 分钟生效；兑换限流按账号与出口在进程内按分钟计数，多实例部署前需外置这两项状态。
- 埋点在主流程旁路上报，不参与轮次状态、计费和事务；上报失败不回滚业务动作。
- 本功能没有异步补偿任务：断流、失败与中断都在同一请求内定稿，轮次结算不重扫，上游失败不自动重试，续写只由使用者在 `paused` 轮上触发，残留轮由下一次开轮就地回收。

## 5. 接口契约

统一约定：成功与失败的普通响应为 JSON；开轮与继续返回 `text/event-stream`。账号请求在 `Authorization` 头带账号体系签发的凭证，游客请求带 `X-Guest-Id`。响应头带 `X-Request-Id`，服务端日志同值。

### `GET /api/v1/sages` — 取智者目录

- **请求：** 无参数。
- **响应（成功）：** `200`，`{"total":54,"items":[{"id":4,"name":"老子","title":"道家创始人","seaGroup":"human_sages","characterType":"human","lifeLabel":"前571 — 前471","portraitUrl":"...","welcome":"...","questions":["...","...","..."],"status":"online"}]}`。一次返回全部 `online` 条目，`total` 取实际条数；内容未补齐时小于 54。`seaGroup` 取九组 key，`characterType` 取 `human` 或 `original`；客户端缓存到内存，进私聊不再请求。
- **响应（错误）：** `503` `SERVICE_UNAVAILABLE`，客户端保留上一次结果。

### `POST /api/v1/conversations` — 建会话或取回已有私聊

- **请求：** `{"kind":"single","sageId":3}` 或 `{"kind":"group"}`。
- **响应（成功）：** `200`，`{"conversationId":"uuid","kind":"single","seats":null,"created":false}`；`group` 新建时 `created` 为 `true`，`seats` 为该会话已达成的 8 席阵容或 `null`。
- **响应（错误）：** `404` `SAGE_OFFLINE`（智者不存在或已下架）。

### `POST /api/v1/conversations/{id}/rounds` — 发起一轮

- **请求：** `{"requestId":"uuid","input":"...","trigger":"question|followup|mention","mentionSageId":3}`。`input` 超过 1,000 字由服务端截断后落库，不报错；`requestId` 相同的重复提交返回 409 `ROUND_IN_PROGRESS`，不重复建轮。
- **响应（成功）：** `200`，`text/event-stream`，事件依次为：

| 事件 | 载荷 | 出现时机 |
|---|---|---|
| `ack` | `{"roundId":"uuid","seq":1,"userMessageId":"uuid"}` | 轮与使用者消息落库后 |
| `seats` | `{"seats":[{"seat":1,"sageId":41},{"seat":2,"sageId":56},{"seat":3,"sageId":20},{"seat":4,"sageId":27},{"seat":5,"sageId":17},{"seat":6,"sageId":16},{"seat":7,"sageId":39},{"seat":8,"sageId":51}]}` | 群聊选出八席后，后续轮不再发 |
| `seat_start` | `{"seat":1,"sageId":3,"messageId":"uuid"}` | 每位开始生成前 |
| `delta` | `{"messageId":"uuid","text":"..."}` | 收到上游分片时，按帧合并后发出 |
| `seat_done` | `{"messageId":"uuid","status":"done|cut","firstTextAt":"..."}` | 该位定稿 |
| `round_paused` | `{"roundId":"uuid","messageId":"uuid"}` | 某位中断，轮暂停，流在此结束 |
| `round_settled` | `{"roundId":"uuid","status":"settled|halted","balanceFish":9960,"chargedCount":1}` | 轮结束 |
| `error` | `{"code":"MATCH_EMPTY|UPSTREAM_FAILED","message":"..."}` | 流已开始后的失败；额度不足走 `round_settled` 的 `halted` |

- **响应（错误，流开始前）：** `400` `INVALID_INPUT`、`401` `UNAUTHENTICATED`、`403` `PROFILE_INCOMPLETE`、`409` `QUOTA_INSUFFICIENT`、`409` `ROUND_IN_PROGRESS`、`429` `GUEST_EXHAUSTED`。

### `POST /api/v1/rounds/{id}/continue` — 恢复一个暂停的轮

- **请求：** `{"action":"retry","messageId":"uuid"}` 或 `{"action":"next"}`。`retry` 以已保存正文为前缀续写该位，完成后按座位顺序跑完余下座位；`next` 把该位定为未说完，从下一座位跑完余下座位。私聊的「重试」用 `retry`，「就这样吧」用 `next`。
- **响应（成功）：** `200`，`text/event-stream`：`seat_start`、`delta`、`seat_done` 若干，收尾为 `round_settled`。续写部分不再写计费流水。
- **中断分支：** 续跑中再次中断时，与首轮相同，发 `seat_done`（`cut`）与 `round_paused`；余额不足时发 `round_settled`（`halted`）。私聊 `action=next` 把该条定为 `cut`，直接以 `round_settled`（`settled`）结束本轮。
- **响应（错误）：** `409` `ROUND_NOT_PAUSED`（该轮不是暂停状态）、`404` `MESSAGE_NOT_FOUND`（`messageId` 不属于本轮）。

### `GET /api/v1/conversations/{id}/messages` — 历史分页

- **请求：** `?before=89&limit=30`，`before` 为游标，缺省取最近一页。
- **响应（成功）：** `200`，`{"items":[{"id":"uuid","seq":88,"role":"sage","sageId":3,"content":"...","status":"done"}],"nextBefore":59,"hasMore":true}`，按 `seq` 倒序返回本页，`nextBefore` 取本页最旧的 `seq`，`hasMore` 为是否还有更早的消息。

### `GET /api/v1/me` — 当前额度与状态

- **请求：** 凭证或游客标识。
- **响应（成功）：** `200`，`{"authed":true,"balanceFish":10000,"guestRemaining":null,"profileCompleted":false}`；游客时 `balanceFish` 为 `null`、`guestRemaining` 为 `0`–`3`。

### `POST /api/v1/me/profile` — 写资料

- **请求：** `{"nick":"...","avatarMark":"鱼"}`。
- **响应（成功）：** `200`，`{"profileCompleted":true}`；`nick` 为空或超过 12 字、`avatarMark` 缺失或不在六个标记内，返回 `400` `INVALID_PROFILE`。

### `POST /api/v1/me/claim-guest` — 登录后认领游客会话

- **请求：** `{"guestId":"..."}`。
- **响应（成功）：** `200`，`{"claimed":2}`（改挂的会话数，重复提交返回 `0`）。

### `POST /api/v1/codes/redeem` — 兑换邀请码或兑换码

- **请求：** `{"code":"..."}`，大小写不敏感。
- **响应（成功）：** `200`，`{"amountFish":10000,"balanceFish":20000,"kind":"redeem"}`。
- **响应（错误）：** `404` `CODE_INVALID`（码不存在或已作废）、`409` `CODE_USED`（邀请码对该账号已用，或兑换码全局已用）、`429` `RATE_LIMITED`（同一账号或出口单位时间兑换次数超限）。

### 埋点事件

事件名与属性按 PRD §4.2；本表只定发送方与触发时点。客户端通过 analytics 端口上报，服务端在轮次用例内上报；上报地址、协议、批量与失败重试由采集端配置。

| 事件 | 发送方 | 触发 |
|---|---|---|
| `app_launch` | 客户端 | 冷启动，进程创建后、首帧渲染前 |
| `home_interactive` | 客户端 | 首页输入框可聚焦并接受第一个字 |
| `sage_wall_visible` | 客户端 | 首屏第一位智者的肖像与姓名渲染完成 |
| `message_sent` | 客户端 | 使用者点发送，请求已发出 |
| `first_char` | 客户端 | 首个字到达并渲染 |
| `conversation_open` | 客户端 | 打开群聊会话 |
| `first_screen_ready` | 客户端 | 首屏消息渲染完成 |
| `scroll_performance` | 客户端 | 连续滚动 20 轮结束 |
| `limit_reached` | 客户端 | 免费次数用尽，下一次发送被拦下 |
| `login_success` | 客户端 | 登录完成并回到进入前的位置 |
| `round_started` | 服务端 | 一轮请求已建立；账号轮次带 `account_id`，游客轮次该属性为空 |
| `sage_replied` | 服务端 | 一位智者的应答定稿 |
| `round_completed` | 服务端 | 一轮结束，全部应答完成或使用者停止 |
