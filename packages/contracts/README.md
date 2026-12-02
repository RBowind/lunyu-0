# 接口契约

机器可读的接口契约放在这里，供 `apps/web` 与 `apps/admin` 共用。

当前契约的唯一来源是 `docs/tech-specs/lunyu-0-tech-spec.md` §5，服务端按它实现；后台开工时把 §5 整理成 `openapi.yaml` 放在本目录，并生成 TypeScript 类型，不手写第二份请求/响应结构。
