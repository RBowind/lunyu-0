# 开轮契约

## 请求

`POST /api/v1/conversations/{id}/rounds`

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `requestId` | string | 是 | 客户端生成的幂等键 |
| `input` | string | 是 | 1–1000 字 |
| `trigger` | string | 是 | `question` / `followup` / `mention` |
| `mentionSageId` | int | 否 | `mention` 时必填 |

游客请求头 `X-Guest-Id` 必填；账号请求头 `Authorization: Bearer dev:<accountRef>`。

## 响应

成功时返回事件流，首个事件为 `ack`。

| 状态 | code | 含义 |
|---|---|---|
| 200 | — | 开轮成功 |
| 400 | `INVALID_INPUT` | 输入为空、超长或 trigger 不合法 |
| 403 | `PROFILE_REQUIRED` | 账号未补齐资料 |
| 403 | `MENTION_NOT_IN_SEATS` | 点名对象不在当轮阵容 |
| 409 | `ROUND_IN_PROGRESS` | 同一会话已有生成中的轮次 |
| 409 | `QUOTA_INSUFFICIENT` | 鱼元不足一条 |
| 429 | `GUEST_EXHAUSTED` | 游客免费次数用完 |
