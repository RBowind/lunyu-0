# 04: 首页其余五态与墙内展开

**What to build:** 首页的加载、空、错误、游客、鱼元不足五种外观，加上「全部 43 位」展开。加载不闪空态，错误保留旧名单并置灰，置灰项点击只提示。

**Blocked by:** 03

**Status:** ready-for-agent

- [ ] 加载态只显示骨架与在加载，全程不出现空态文案
- [ ] 空态只有说明与「重新载入」，不渲染占位肖像
- [ ] 错误态有旧名单时置灰且点击只提示，没有旧名单时只给「重试」
- [ ] 「全部 43 位」在原位展开，页面与滚动位置不跳

## Comments

**环境**：Node 26.13.0（`.node-version` 锁 26.14.0）；pnpm 12.25.1（本机未装 corepack，直接调用同版本 pnpm）；TypeScript 7.0.2；Chromium 159（Playwright 1.65.2）；目录用真实 `go run ./cmd/lunyu-api` 与 PostgreSQL `lunyu_dev`（43 条）。

**1. 六态与文案**
- 主态、空、加载、错误、鱼元不足、游客六态落在 `src/contexts/catalog/ui/HomePage.tsx`，账户侧新增 `Viewer` 读取端口与 fixture（`src/contexts/account/{domain,app,adapters/fixture,ui}`），默认 authed / 10,000 鱼元。
- 加载态只渲染 9 组骨架与可见的「智者墙在加载」，目录请求未完成时 `isPending` 分支先于任何空态判断；组件测试断言空态文案与占位肖像都不出现。
- 空态只出现附录 B 的标题、说明与「重新载入」，不渲染智者墙条目；圆桌卡的 5 席示例肖像沿用设计源。
- 错误态无旧名单时只出现「重试」；有旧名单时保留该名单并加 `is-stale` 置灰，置灰项改为按钮，点击只弹「这位智者暂时不在」，不进入会话。
- 鱼元不足态余额 20 转警示色，输入位 `is-dashed`，圆桌卡说明与主行动变「鱼元用完了，补额后可以继续」「补额」。
- 游客态余额显示「—」加「鱼元」，提醒条「还可免费体验 3 次」与「登录」，不显示补额文案。

**2. 「全部 43 位」展开**
- 原位切换 `s01-1` 的墙条目，不新开页；展开后 43 条，再点收起回 12 条。
- 组件测试把滚动容器的 `scrollTop` 设为 420 后展开、收起，断言值不变，且目录请求计数仍为 1。
- 端到端在真实渲染下先 `scrollIntoViewIfNeeded`，记录 `scrollTop` 与按钮 `getBoundingClientRect().top`，展开前后两值都不变。

**3. 测试与视觉**
- 组件：`pnpm exec vitest run`，5 个文件 21 passed；覆盖五态、错误有/无旧名单、展开收起、滚动锚点、目录请求一次。
- 端到端：`pnpm exec playwright test`，15 passed。`e2e/home-states.spec.ts` 用 `__LUNYU_TEST_FIXTURES__` 在页面加载前注入 viewer 与 directory 状态（空、加载、错误带旧名单），产品不新增状态路由；`e2e/home.spec.ts` 与 `e2e/visual.spec.ts` 继续走真实目录。
- 390 宽截图按 03 的 `compareToDesignCanvas` 口径（388×842、DPR 2、去掉基准图 2 设备像素边框）比对：S01.2–S01.6 五态均为 0 / 1306784 像素差异；截图与差异图在 `e2e/artifacts/home-{empty,loading,error,quota,guest}-388x842[-diff].png`。
- 4G 首屏测量沿用 03 用例：2598 / 2608 / 2571 ms，中位数 2598 ms。

**4. 门禁**
- `pnpm exec tsc --noEmit` 通过；`pnpm exec eslint src e2e vite.config.ts playwright.config.ts` 通过；`pnpm exec vite build` 通过；`pnpm exec playwright test` 15 passed；`node tools/gate.mjs` 四项全绿。

**5. 与设计源或附录 B 的偏离**
- S01.2、S01.3、S01.4 的画面是游客视角（余额「—」加游客提示条）。实现里目录状态与账户态正交，空/加载/错误不绑定游客；视觉用例按画面注入游客 Viewer 才能与基准图逐像素一致。
- 空、加载、错误三态的圆桌卡在设计源固定展示 5 席示例肖像。目录未到达时按同一组肖像文件兜底显示「阵容 5 位」，不把智者墙的占位肖像算作空态内容。
- 设计源没有展开态与收起态。展开后按钮文案改为「收起」并带 `aria-expanded`；该文案不在附录 B，待设计源补展开态后归一。
- 附录 B 只给了有旧名单的错误说明「网络断了。上一次看到的一批还在，点重试再取一次。」；无旧名单时这句不成立，本轮补「网络断了。点重试再取一次。」，待附录 B 补句后替换。
- 「先聊上次的」「补额」「登录」本轮只渲染入口，动作分别依赖会话上下文、额度补额抽屉、议题 14 的登录。

**6. 留下的债**
- `Viewer` fixture 与 `__LUNYU_TEST_FIXTURES__` 注入缝是测试专用，议题 14 接入 `GET /api/v1/me` 后删除 fixture 注入，只保留 `ViewerReader`。
- 有旧名单的错误态依赖查询缓存里已有一次成功结果，当前产品没有主动刷新目录的入口，端到端用夹具注入旧名单复现。目录持久化或刷新入口落地后，需要补一条真实链路的用例。
- 收起时页面变短，浏览器会夹紧滚动位置；本轮只保证展开前后滚动锚点不动。
- `e2e/artifacts` 未入库（`.gitignore` 忽略），与 03 一致。
