# 02: 服务端骨架与目录接口

**What to build:** lunyu-api 能启动、能连库、能返回智者目录。智者档案落表，43 条从设计源导入，生卒的展示串由服务端拼好下发，下架的不出现。

**Blocked by:** None (can start immediately)

**Status:** ready-for-human

- [x] GET /api/v1/sages 返回 43 条，字段与契约一致，lifeLabel 由服务端派生
- [x] 迁移能从空库一路建到最新，种子可重跑且不产生重复
- [x] 下架智者不出现在目录响应里
- [x] 域与用例的测试不启动数据库与网络，存储层另有集成测试

## Comments

实现：worktree `/Users/born/workspace/lunyu-0-wt-02`，分支 `ticket/02-api-skeleton`。模块 `lunyu`，Go 1.27.4，驱动 pgx/v5。

**契约与响应样例**（`LUNYU_AUTO_MIGRATE=true` 连 `lunyu_dev`，`curl -sS http://127.0.0.1:18080/api/v1/sages`）：

```
status=200 bytes=14724
total = 43 items = 43
keys = ['id', 'name', 'title', 'lifeLabel', 'portraitUrl', 'welcome', 'questions', 'status']
{
  "id": 60,
  "name": "悉达多-乔达摩",
  "title": "觉者 · 思想家",
  "lifeLabel": "前480 — 前400",
  "portraitUrl": "assets/portraits/sage-60.webp",
  "welcome": "诸行无常，诸法无我。智慧不是学来的，是听来的、失去之后才明白的。",
  "questions": ["「诸行无常」，那今天该抓住什么？", "苦是从欲望来的，还是从抗拒来的？", "一个人怎样才算真正听见了道理？"],
  "status": "online"
}
```

`lifeLabel` 在仓储读取时由 `catalog.DeriveLifeLabel` 重算，不直接信任库里的列：先去尾部「年」，再去前缀「约」「公元」，两侧以「 — 」拼接；单边为空返回另一边，两边为空返回空串。规则对齐设计源 `shortLife`（约数丢弃），例 `约公元前571年` → `前571`，`1930年` + `在世` → `1930 — 在世`。10 条表驱动测试覆盖约数、公元、在世、单边、空与空白。

**迁移与种子**（`psql 'postgres://born@127.0.0.1:5432/lunyu_dev?sslmode=disable' -Atc ...`）：

```
000001_create_sages
000002_seed_sages
43|43
```

- 空库迁移：`internal/adapter/postgres/integration_test.go` 的「从空库一路建到最新」在建库后执行 `Migrate`，断言 `sages`、`schema_migrations` 两张表与 43 行数据。
- 重跑幂等：`schema_migrations` 逐版本记录，重复 `Migrate` 输出「重复执行不重复应用」（applied=2、43 行）；删掉种子版本记录再迁移仍 43 行（「种子重跑不产生重复」）。种子 SQL 用 `insert ... on conflict (id) do update`，冲突时只更新内容字段与 `sort_order`，**不更新 `status`**，所以重跑不会把已下架智者改回上架（「重跑种子不把已下架的智者改回上架」）。
- 种子来源：`tools/extract-sages.mjs` 从设计源 `data.js` 的 `SAGES` 数组取值并校验 43 条、id 唯一、questions 恰 3 条、portrait 路径，写出 `migrations/data/sages.json`；`tools/seedgen` 再生成 `migrations/000002_seed_sages.{up,down}.sql`。未手抄。缺失字段：`status=online`、`sort_order` 取数组序、`persona_prompt` 为「你的身份是<title>。思想脉络：<thoughts 以「、」连接>。」、`portrait_url` 为 `assets/portraits/sage-<id>.webp`。

**下架**：仓储 SQL 带 `where status = 'online'`；集成测试把 id=3 置 offline 后断言 42 条且不含 3。

**测试隔离**：`internal/domain/catalog`、`internal/app/catalog`、`internal/adapter/memory`、`internal/adapter/http` 的测试只用假实现与 `httptest`，不连库、不发外部请求；`internal/adapter/postgres` 集成测试读取 `TEST_DATABASE_URL`，未设置即 `Skip`。

**503**：`internal/adapter/http/server_test.go` 的「回源失败时返回 503 SERVICE_UNAVAILABLE」注入 `app.ErrUnavailable`，断言状态码 503 与响应体 `{"code":"SERVICE_UNAVAILABLE","message":"智者目录暂时取不到，请稍后重试"}`。

**无 Redis**：本机没有 Redis 服务。`internal/app/catalog` 定义 `DirectoryCache` 端口，`internal/adapter/memory` 提供带 TTL 的进程内实现；本轮没有 Redis adapter，测试不依赖任何外部缓存服务。

**命令与结果**：

```
$ go test ./... -count=1
ok  lunyu/internal/adapter/http 0.480s
ok  lunyu/internal/adapter/memory 0.875s
ok  lunyu/internal/adapter/postgres 0.324s
ok  lunyu/internal/app/catalog 0.750s
ok  lunyu/internal/domain/catalog 0.265s
（cmd/lunyu-api、platform、migrations、tools/seedgen 无测试文件）

$ TEST_DATABASE_URL='postgres://born@127.0.0.1:5432/lunyu_test?sslmode=disable' go test ./internal/adapter/postgres/ -count=1
ok  lunyu/internal/adapter/postgres 0.423s   # 8 specs

$ go vet ./...
VET_OK
```

**禁用语核对**：自行编写的代码、注释、提交信息无禁用叫法。种子 SQL 有 3 行含设计源原文（图灵条目含「AI」，乔布斯条目含「用户」），属产品内容原样导入，未改写亦未新增。
