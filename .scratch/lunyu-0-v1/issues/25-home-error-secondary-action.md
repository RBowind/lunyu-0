# 25: 首页错误态的「先聊上次的」要有动作

**What to build:** 首页取名单失败且本地有上一批名单时，次行动「先聊上次的」要带使用者回到上次的会话。
现状：这个按钮没有绑动作，只是一个出口。

**Contract:** PRD 附录 B S01.4 行、ACC-0007
**Evidence:** `src/contexts/catalog/ui/HomePage.tsx` 里该按钮没有 `onClick`。

**Category:** bug
**Status:** needs-triage
