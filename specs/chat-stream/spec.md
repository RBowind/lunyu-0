# 游客开轮与次数

## 场景 1：前三次开轮成功

前置：游客设备与出口的已用次数都是 2。
动作：带 `X-Guest-Id` 请求 `POST /api/v1/conversations/{id}/rounds`。
期望：请求成功，设备与出口的已用次数都变成 3，轮次进入生成。
数据来源：`guest_devices.free_used`、`guest_ip_usage.free_used`、`rounds` 表。

## 场景 2：第 4 次拒绝

前置：游客设备或出口的已用次数已经到 3。
动作：同一游客再次请求开轮。
期望：HTTP 429，body `{"code":"GUEST_EXHAUSTED","message":"免费体验用完了"}`；不建轮，不再增加任何计数。
数据来源：响应状态与 body、`rounds` 表行数不变。

## 场景 3：登录账号不经过游客闸门

前置：请求带 `Authorization: Bearer dev:<accountRef>`。
动作：请求开轮。
期望：请求成功，不读写游客设备与出口计数。
数据来源：`accounts` 表、`guest_devices` 表行数不变。
