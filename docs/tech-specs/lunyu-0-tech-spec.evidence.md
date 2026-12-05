# 依据：论鱼首版 tech spec

## GF-3f9c1a7e 技术栈与版本

服务端 Go 1.27、PostgreSQL 19、Redis 8.12；客户端 TypeScript 7、React 19.3、Vite 8.4、TanStack Query 5.108、Zod 4.6。依据：`team-baseline/backend.md` §1 版本表与 §2 目录表；`team-baseline/frontend.md` §1 版本表与 §2 目录表。

## GF-8b2d4c60 分层与目录

服务端 `cmd/<service>/main.go` 装配根，`internal/{domain,app,adapter,platform}` 分层，`migrations/`、`api/` 平级；客户端 `src/contexts/<context>/{domain,app,adapters,ui}`、`src/ui`、`src/platform`、`src/bootstrap`、`src/routes`、`e2e/`。依据：`team-baseline/backend.md` §2、`team-baseline/frontend.md` §2。

## GF-5e7a9b13 可视令牌

七色封闭集（宣纸白、面、墨、次要墨、线、论鱼红、论鱼蓝）、派生只做透明度、成功态用墨色加对勾、字号 8 档配固定行高、间距 4 基线、圆角 5 档、阴影只给浮层、动效 120/200/320ms、层级 6 档、控件高 48/44/36、触控下限 44、版面基准宽 390、内容列宽上限 480、断点 768 与 1024、页面左右内边距 20、行宽上限 34em。依据：Open Design 项目 `lunyu-0-9d45` 的 `tokens.css` 与 `tokens.json`（`schema: lunyu-0/design-tokens/v1`，品牌层 `user:lunyu-chat`）。

## GF-c41f6d28 版式取值冲突的裁定

`team-baseline/ui-design.md` §4 要求基准宽度 375、断点 600 与 1024、左右内边距 16；设计源 `tokens.css` 为 390、768 与 1024、20。`AGENTS.md` 规定两份基线冲突时以本项目为准，本项目视觉唯一来源是从 Open Design 导出的设计源，故取 390、768/1024、20。这条偏离尚未按 `team-baseline/dev.md` 的偏离登记格式落到登记处，登记项在 follow-ups 里。

## GF-9a0e5b74 智者档案形状

54 位智者，每条为 `id`（整数，不连续）、`name`、`title`、`seaGroup`、`characterType`、`thoughts`、`portrait`（`assets/portraits/sage-<id>.webp`）、`welcome`、`questions`（3 条）、`personaPrompt`、`birth`、`death`、`sortOrder`。目录接口下发 `id`、`name`、`title`、`seaGroup`、`characterType`、`lifeLabel`、`portraitUrl`、`welcome`、`questions` 与 `status`。依据：`packages/contracts/sages.json`、`packages/contracts/README.md`、`services/api/internal/adapter/http/sages.go`、`services/api/internal/domain/catalog/sage.go`。

## GF-4c8a1d20 九组与 54 位

九组共 54 位：濠梁圣哲 6 位，原初、造物、心灵、育生、万象、秩序、灵感、未来八个原创海各 6 位；每组 `seats` 为 6。依据：`packages/contracts/sea-groups.json`、`packages/contracts/sages.json`、`docs/prd.md` 附录 A。

## GF-6d2f9b41 群聊固定八席

群聊固定 8 席，八个原创海各一位，濠梁圣哲不入选，同海不占双席；同一片海有多位候选时按候选排序取第一位，某海没有候选排序时取该海 `sort_order` 最前的一位；不足 8 席返回 `MATCH_EMPTY`。依据：`services/api/internal/domain/conversation/council.go`、`services/api/internal/domain/conversation/conversation.go`、`docs/tech-design.md`。

## GF-3e5c7a82 游客第 4 次 429

游客前三次开轮成功；设备或出口任一侧已用满 3 次时，第 4 次返回 `429`，body 为 `{"code":"GUEST_EXHAUSTED","message":"免费体验用完了"}`，不建轮。客户端同时接受 `429` 与旧服务端的 `403`。依据：`specs/chat-stream/spec.md`、`services/api/internal/adapter/http/conversations.go`、`apps/web/src/contexts/conversation/adapters/http/conversationHttp.ts`。

## GF-2d6c8f31 游客次数按轮计

每发起一轮消耗 1 次，与阵容人数无关；私聊与群聊共用同一份次数。依据：`specs/chat-stream/spec.md`、`docs/prd.md` 附录 A、`services/api/internal/app/conversation/`。

## GF-7b3e0a95 私聊会话复用

私聊按（使用者，智者）保留历史，再次进入加载历史而不是新建会话。依据：设计源错误态提供「先聊上次的」入口（`app.js` 中 `last-talk` 分支直接打开既有智者的对话），且空态与历史态在私聊屏内共存。

## GF-e58d2c46 头像标记

资料浮层提供六个单字标记：鱼、墨、问、论、席、灯；昵称上限 12 字。依据：`app.js` 中资料浮层分支的 `marks` 与 `ly-nick` 的 `maxlength`。

## GF-6a1f7b03 设计源与术语禁令的冲突

设计源含 PRD 附录 E 的禁用叫法：图灵的身份文案、孔子的第二条引导问题、首页页脚。三处都在后台配置的文案范围内，未进入实现；实现阶段由内容侧按附录 E 清理，不在本 spec 复制。
