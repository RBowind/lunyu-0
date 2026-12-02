# 25: 首页错误态的「先聊上次的」要有动作

**What to build:** 首页取名单失败且本地有上一批名单时，次行动「先聊上次的」要带使用者回到上次的会话。
现状：这个按钮没有绑动作，只是一个出口。

**Contract:** PRD 附录 B S01.4 行、ACC-0007
**Evidence:** `src/contexts/catalog/ui/HomePage.tsx` 里该按钮没有 `onClick`。

**Category:** bug
**Status:** ready-for-human

- [x] 有旧名单的错误态下，「先聊上次的」回到上次的私聊（`/sages/:sageId`）
- [x] 上次是群聊时进入那个群聊会话页（`/group/:conversationId`）
- [x] 没有上次会话的记录时不显示这个按钮

## Comments

### 2026-12-02 修复记录

**实现**

- `src/contexts/conversation/ui/lastConversation.ts`：`localStorage` 键 `lunyu.lastConversation` 存最近一次会话（`kind`、`conversationId`，私聊另存 `sageId`）；读写都做结构校验，存储不可用或内容不合法时当作没有记录。
- `SageChatPage`、`GroupChatPage` 进页拿到 `conversationId` 后写入这条记录，只保留最近一次。
- `HomePage` 在「有旧名单的错误态」下读记录：有记录才渲染「先聊上次的」，点击按 `kind` 导航到私聊或群聊会话页；没有记录就不渲染这个按钮。

**证据**

| 判据 | 证据 | 结果 |
|---|---|---|
| 回到上次私聊 | 组件测试「记着上次私聊时回到那位智者，不再停在没有动作的按钮上」：点后进入 `/sages/60` 的页头 | 通过 |
| 回到上次群聊 | 组件测试「记着上次群聊时进入那个会话页」：问题卡与气泡都出现 | 通过 |
| 无记录不显示 | 组件测试「有旧名单时保留并置灰，点置灰项只提示不跳转」断言该按钮不在文档里 | 通过 |

**命令与结果**

- `pnpm exec vitest run`：155 条通过；`pnpm exec playwright test`（18121/4221、`lunyu_fix_b`）：36 条通过。
- `node tools/gate.mjs` 四项全绿；`pnpm exec tsc --noEmit`、`pnpm exec eslint src e2e vite.config.ts playwright.config.ts`、`pnpm exec vite build` 通过。

**留债**

- 端到端没有单开用例：要构造「目录接口失败但本地有旧名单」得拦接口，组件测试已覆盖这条路径。
