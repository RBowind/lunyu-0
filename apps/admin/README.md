# 后台管理

后台管理系统的位置，当前只有骨架。

开工时在这个目录内建工程，建议与 `apps/web` 同一套技术栈（React + Vite + TanStack Query + Zod），界面复用 `design/source` 的令牌与组件样式。接口契约从 `packages/contracts` 取，不直接手写第二份。

后台不进入产品导航；入口、权限与运营动作以 `docs/prd.md` 与 `docs/tech-specs/lunyu-0-tech-spec.md` 为准。
