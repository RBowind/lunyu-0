# 2.0 领域契约

`sea-groups.json` 与 `sages.json` 是 lunyu-0 的 2.0 领域快照，Go 服务端与 Web 客户端都从这里取，不各写一份。

## 来源

- 数据抓取自 `https://lunyu.chat/api/philosophers` 与 `https://lunyu.chat/api/philosophers/{id}`，快照日期 2026-12-05。
- 头像从封版仓库 `lunyu/public/avatars/` 复制，落到 `design/source/assets/portraits/sage-<id>.webp`。
- 重新生成：`node tools/fetch-sages.mjs`。

## 形状

- `sea-groups.json`：9 个组，`order` 0–8，`type` 取 `human` 或 `original`，每组 `seats` 为 6。
- `sages.json`：54 位智者，`seaGroup` 取九组 key，`characterType` 与组类型一致，`sortOrder` 为组序 × 10 + 组内序。

## 规则

- 濠梁圣哲（`human_sages`）只进私聊，不进群聊自动编制。
- 群聊固定 8 席，八个 `original` 海各出 1 位；同海不占双席。
- 某海候选耗尽才允许缺席；整海有候选时必须出人。
