# 01：游客第 4 次开轮返回 429

## 问题

游客免费次数用完后，服务端返回 403。403 在客户端表示“没有权限”，与“次数用完”不是一件事，前端只能按错误码特判。

## 改动

- `services/api/internal/adapter/http/conversations.go`：`ErrGuestExhausted` 映射到 `http.StatusTooManyRequests`，body 保持 `GUEST_EXHAUSTED`。
- 客户端 `conversationHttp` 同时接受 429 与 403 的 `GUEST_EXHAUSTED`，旧客户端不被打断。
- 服务端 handler 测试与集成测试断言 429。

## 验收

- 游客第 4 次请求返回 429 `GUEST_EXHAUSTED`，`rounds` 表不新增行。
- 前三次请求仍成功，设备与出口计数各加 1。
- 登录账号不受影响。

## 课堂红绿

先跑集成测试，看到第 4 次返回 403（红）；改一行状态码，再跑变 429（绿）。
