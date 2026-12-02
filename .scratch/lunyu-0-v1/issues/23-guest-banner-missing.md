# 23: 私聊与群聊补游客提醒条

**What to build:** 私聊与群聊顶部给游客提醒条，写明还剩几次、右侧给「登录」；
私聊输入位的占位写成「还剩 {剩余} 次，问点要紧的」。
现状：两屏都没有提醒条，私聊输入位一律是「说点什么」。

**Contract:** PRD 附录 B（S02.6、S03.6 两行）
**Evidence:** `src/contexts/conversation/ui/SageChatPage.tsx` 与
`src/contexts/conversation/ui/GroupChatPage.tsx` 全文没有游客提醒条，
游客提醒条只出现在首页（`HomePage.tsx`）。

**Category:** bug
**Status:** needs-triage
