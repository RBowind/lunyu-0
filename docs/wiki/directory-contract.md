# 目录数据契约

## 来源

`packages/contracts/sea-groups.json` 与 `packages/contracts/sages.json` 是九组与 54 位智者的唯一数据快照。Go 迁移与种子从这份快照生成，服务端目录接口读种子；Web 的九组元数据由测试与快照逐字段核对。

快照取自 `https://lunyu.chat/api/philosophers` 与详情接口，日期 2026-12-05；重新抓取用 `node tools/fetch-sages.mjs`。

## 九组

| key | 组名 | 类型 | 席位数 |
|---|---|---|---|
| `human_sages` | 濠梁圣哲 | `human` | 6 |
| `origin` | 原初之海 | `original` | 6 |
| `creation` | 造物之海 | `original` | 6 |
| `mind` | 心灵之海 | `original` | 6 |
| `nurture` | 育生之海 | `original` | 6 |
| `phenomena` | 万象之海 | `original` | 6 |
| `order` | 秩序之海 | `original` | 6 |
| `inspiration` | 灵感之海 | `original` | 6 |
| `future` | 未来之海 | `original` | 6 |

九组合计 54 位。濠梁圣哲只进私聊，八个 `original` 海进入群聊编制。

## 智者字段

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | int | 智者标识，不连续、不复用 |
| `name` | string | 姓名 |
| `title` | string | 一句身份 |
| `seaGroup` | string | 九组 key |
| `characterType` | `human` / `original` | 与所属组的类型一致 |
| `thoughts` | string[] | 思想关键词 |
| `portrait` | string | `assets/portraits/sage-<id>.webp` |
| `welcome` | string | 私聊欢迎语 |
| `questions` | string[3] | 三条引导问题 |
| `personaPrompt` | string | 生成用的人格配置 |
| `birth` | string | 生年展示串 |
| `death` | string | 卒年展示串 |
| `sortOrder` | int | 组序 × 10 + 组内序 |

## 目录接口

`GET /api/v1/sages` 一次返回全部上架智者：

```json
{
  "total": 54,
  "items": [
    {
      "id": 4,
      "name": "老子",
      "title": "道家创始人",
      "seaGroup": "human_sages",
      "characterType": "human",
      "lifeLabel": "前571 — 前471",
      "portraitUrl": "assets/portraits/sage-4.webp",
      "welcome": "道法自然。",
      "questions": ["道可道，非常道", "怎样做到无为而无不为", "如何保持内心平静"],
      "status": "online"
    }
  ]
}
```

`lifeLabel` 由 `birth` 与 `death` 去掉开头的「约」「公元」与结尾的「年」后拼接，公元前保留「前」，只由服务端生成。目录响应不下发 `thoughts`、`personaPrompt` 与 `sortOrder`。

## 不变量

- 总数为 54，九组各 6 位。
- `seaGroup` 必须属于九组 key；`characterType` 必须与组的 `type` 一致。
- 下架只改 `status`，不删行；目录接口只返回 `online`。
- 首页按 `seaGroup` 分九组展示，每组 6 卡，濠梁圣哲与八海之间显示「论鱼八海」。
