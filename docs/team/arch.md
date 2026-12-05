# 架构基线

## 仓库

| 路径 | 内容 |
|---|---|
| `apps/web/` | React 19 + Vite 8 单页应用；`src/contexts/<上下文>/{domain,app,adapters,ui}` |
| `services/api/` | Go 1.27 服务；`cmd/lunyu-api` 装配根，`internal/{domain,app,adapter,platform}` |
| `packages/contracts/` | 2.0 九组与 54 位智者契约 |
| `design/source/` | 设计令牌、组件样式、头像；只读导出物 |
| `e2e/` | Playwright 端到端 |
| `tools/` | 门禁、种子、设计导出 |

## 客户端依赖方向

`ui → app → domain → 端口`。`adapters` 实现端口，`bootstrap` 装配。上下文之间只经 `index.ts` 公开出口，不跨目录 import。

四个上下文：`catalog`（目录与首页）、`conversation`（会话、流式、阵容）、`account`（游客、资料、认领）、`wallet`（鱼元、补额）。

## 服务端依赖方向

`cmd/lunyu-api → internal/app/<上下文> → internal/domain/<上下文>`。`internal/adapter/{http,postgres,llm}` 实现端口；`internal/platform` 放配置、时钟、数据库与日志。上下文之间不直接 import，跨上下文经 `app` 用例或 `internal/platform`。

## 外部依赖

| 依赖 | 用途 | 现阶段 |
|---|---|---|
| PostgreSQL | 智者、会话、消息、账号、鱼元 | 必需 |
| 模型服务 | 私聊与群聊生成 | 假实现，按端口可替换 |
| Redis | 目录缓存 | 不用，进程内缓存 |

## 约束

- `domain` 与 `app` 不出现 `net/http`、`pgx`、React 之外的宿主细节。
- 接口先写 `packages/contracts` 或 `docs/tech-specs`，再改两端。
- 新增上下文先登记本节与 `AGENTS.md`，再加代码。
