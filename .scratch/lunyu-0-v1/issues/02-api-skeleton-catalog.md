# 02: 服务端骨架与目录接口

**What to build:** lunyu-api 能启动、能连库、能返回智者目录。智者档案落表，43 条从设计源导入，生卒的展示串由服务端拼好下发，下架的不出现。

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] GET /api/v1/sages 返回 43 条，字段与契约一致，lifeLabel 由服务端派生
- [ ] 迁移能从空库一路建到最新，种子可重跑且不产生重复
- [ ] 下架智者不出现在目录响应里
- [ ] 域与用例的测试不启动数据库与网络，存储层另有集成测试
