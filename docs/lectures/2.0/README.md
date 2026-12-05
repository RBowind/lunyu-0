# 2.0 课堂素材

本机 390×844、假模型跑出来的真实画面，供课程截图使用。

| 文件 | 内容 |
|---|---|
| `lunyu-home.png` | 首页整页：54 位智者分九组，濠梁圣哲 6 位加八海各 6 位，中间「论鱼八海」分隔，组标题右侧是人数 |
| `lunyu-group.png` | 群聊主态：阵容 8 位与「九个海域中，八海各一位」，第一席正在说，其余思考中 |
| `lunyu-private.png` | 私聊空态：濠梁圣哲只出现在私聊入口 |

复现：

```sh
make dev
```

种子校验：

```sh
psql -h 127.0.0.1 -U born -d lunyu_dev -Atc "select sea_group, count(*) from sages where status='online' and character_type='original' group by sea_group order by sea_group"
psql -h 127.0.0.1 -U born -d lunyu_dev -Atc "select count(*) from sages where status='online' and character_type='human'"
```

迁移与种子在 `services/api/migrations/000011_sages_sea_groups.up.sql`，起服务时自动跑；种子源是 `packages/contracts/sages.json`。
