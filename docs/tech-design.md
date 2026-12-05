# 技术设计：2.0 九组与八海编制

## 模块边界

| 模块 | 职责 | 不负责 |
|---|---|---|
| `catalog` | 54 位智者目录、九组元数据、上架过滤 | 选人、计费 |
| `conversation` | 会话、轮次、消息、8 席编制、流式事件 | 账号资料、鱼元账本 |
| `account` | 游客计数、资料门槛、登录后认领 | 会话内容 |
| `wallet` | 鱼元余额、流水、补额 | 生成内容 |

## 关键调用链

群聊一轮：

1. `POST /api/v1/conversations/{id}/rounds` 进入 `conversation` 用例。
2. 账号校验余额或游客校验次数；不通过直接返回 409 / 429。
3. `SeatMatcher` 按话题给出候选排序；`SelectCouncil` 按八个 original 海各取一位，排除 `human_sages`。
4. 写使用者消息与 8 条应答占位，轮置 `generating`。
5. 按座位顺序生成；第 N 位拿到前 N−1 位已落定正文；每席首字到达时计费。
6. 事件流按 `seats`、`seat_start`、`delta`、`seat_done`、`round_settled` 下发；客户端 reducer 落视图。

失败分支：匹配不足 8 席返回 `MATCH_EMPTY`；游客第 4 次返回 429 `GUEST_EXHAUSTED`；某席断流把轮置 `paused`，客户端给“重试他 / 让下一位接着”。

## 数据

`sages` 增 `sea_group` 与 `character_type`；`conversations.seats` 固定 8 个 id；`rounds` 与 `messages` 不变。九组元数据与 54 位档案放 `packages/contracts/`，Go 迁移与 Web 首页都从这里取。

## 选型

1. **固定 8 席，不用 3–7 席**：封版 2.0 的产品规则是八海各一位；3–7 席的旧实现无法表达“每海不缺位”。代价是群聊生成时间变长，用假模型和预跑结果控制课堂节奏。
2. **契约 JSON 放仓库，不用线上接口实时取**：课堂要可复现，不能依赖线上数据漂移；快照日期写进 README，重抓用 `tools/fetch-sages.mjs`。代价是内容更新要重跑脚本。
3. **不引入 Redis**：目录只有 54 条，进程内缓存足够；多一个外部依赖会让“本机一条命令起”变复杂。代价是多实例部署时缓存不一致，现阶段单实例。

## 被否掉的方案

**把八海编制写进假模型 adapter**：实现快，但选人规则会被测试和未来真实模型绕过；编制属于领域规则，放在 `internal/domain/conversation`，adapter 只提供候选排序。
