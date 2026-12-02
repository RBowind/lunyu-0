# 03: 客户端壳与首页主态

**What to build:** Vite 应用跑起来，四层目录就位，首页主态用真实目录渲染：主张、输入位、圆桌卡、智者墙 12 位、余额位。

**Blocked by:** 01, 02

**Status:** ready-for-agent

- [ ] 首页主态在 390 宽下与基准图一致（只允许字体渲染差异）
- [ ] 目录请求只发生一次，进私聊不再请求
- [ ] 颜色、字号、间距、圆角全部取自设计源令牌，无字面量
- [ ] 真机 4G 下首屏出现第一位智者肖像与姓名 ≤ 3s

## Comments

**环境**：Node 26.13.0（`.node-version` 锁 26.14.0）、pnpm 12.25.1、TypeScript 7.0.2（tsc6 6.0.3 并存）、Chromium 159（Playwright 1.65.2）；构建产物连真实后端 `go run ./cmd/lunyu-api` 与 PostgreSQL `lunyu_dev`（43 条）。

**1. 390 宽视觉一致**
- 命令：`npx -y pnpm@12.25.1 exec playwright test e2e/visual.spec.ts`。
- 390×844、DPR 2 截图 `e2e/artifacts/home-390x844.png`；与 `design/baseline/s01-1-home-default.png` 整图差异 110990 / 1316640 像素（8.430%）。
- 差异来源：基准图带有设计画布的 1px 边框，应用内容盒是 388×842，390 截图于是整屏位移 1px；不是布局差异。
- 按设计画布内容盒（去掉基准图两侧各 2 设备像素边框）比对：49 / 1306784 像素（0.0037%），差异图 `e2e/artifacts/home-388x842-diff.png`，只剩字体抗锯齿。
- 结论：尺寸、间距、颜色、换行与基准一致。

**2. 目录只请求一次**
- 组件测试 `src/contexts/catalog/ui/HomePage.test.tsx`：首页 → 点第一位进 `/sages/60` → 回首页，MSW 计数 `requests === 1`。
- 端到端 `e2e/home.spec.ts`：真实后端，`page.on('request')` 统计 `/api/v1/sages`，进占位私聊再回首页仍为 1。
- 配置在 `src/bootstrap/queryClient.ts`：`staleTime`、`gcTime` 为 `Infinity`，`refetchOnMount`、`refetchOnWindowFocus`、`refetchOnReconnect` 为 `false`。

**3. 样式取值来自设计源**
- `src/styles/app.css` 直接 `@import` `design/source/{tokens,components,prototype}.css`，没有副本；自有样式只有结构规则，没有颜色、字号、间距、圆角字面量。
- 检索 `grep -rnE '#[0-9a-fA-F]{3,8}|rgba?\(|hsla?\(' src` 无命中，`grep style= src/**/*.tsx` 无命中。

**4. 4G 首屏**
- 命令：`npx -y pnpm@12.25.1 exec playwright test e2e/perf.spec.ts`。
- 方法：390×844、DPR 2；CDP `Network.emulateNetworkConditions` 1.6Mbps 下行 / 750kbps 上行 / RTT 150ms；`Emulation.setCPUThrottlingRate` 4x；每次新建上下文并禁用缓存；从 time origin 到第一位智者肖像（`naturalWidth > 0`）与姓名同时在视口内。
- 原始值：2267 / 2226 / 2225 ms，中位数 2226 ms。截图 `e2e/artifacts/perf-4g-run-{1,2,3}.png`，摘要 `e2e/artifacts/perf-4g.json`。
- 说明：CDP 模拟，不是物理真机。

**门禁**
- `tsc --noEmit` 通过（7.0.2）；`eslint` 通过；`prettier --check .` 通过；`vitest run` 14 passed；`vite build` 通过（首屏 JS 387.35 kB，gzip 119.33 kB；CSS gzip 7.23 kB）；`playwright test` 4 passed；`node tools/gate.mjs` 全绿。

**取舍与债**
- 余额：`src/contexts/account/adapters/fixture/balance.ts` 一处常量 10,000，待议题 14 接入 `GET /api/v1/me` 后替换并删除。
- 圆桌阵容：`src/contexts/catalog/ui/roundtableSeats.ts` 示例编号 `[3,4,1,6,15]`，待议题 10 由服务端阵容替换。
- 基准图不显示 `lifeLabel`；为保持视觉一致，生卒仍渲染在视觉隐藏文本里，供辅助技术读取。
- 输入位、圆桌主行动、「全部 43 位」本轮只渲染主态，动作分别在议题 10、04；`/sages/:id` 是占位路由，私聊在议题 05。
- 应用不还原设计画布边框；视觉证据同时给出整图与内容盒两个数字。
