# 分诊标签

技能用五个固定的分诊位说话。本表把它们映射到本仓库实际用的字符串。本地 markdown 没有标签系统，这些字符串写在议题文件的 `Status:` 行。

| 技能里的名字 | 本仓库的写法 | 含义 |
| --- | --- | --- |
| `needs-triage` | `needs-triage` | 待评估 |
| `needs-info` | `needs-info` | 等信息补充 |
| `ready-for-agent` | `ready-for-agent` | 已写清，可直接交给 agent |
| `ready-for-human` | `ready-for-human` | 需要人来实现 |
| `wontfix` | `wontfix` | 不做 |

分类另写 `Category:` 行，取值 `bug` 或 `enhancement`。
