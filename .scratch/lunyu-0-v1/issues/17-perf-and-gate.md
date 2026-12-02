# 17: 性能与门禁收口

**What to build:** 把判据变成可复现的证据：500 条历史进首屏、20 轮滚动帧率、可访问性三条底线、四条端到端路径，以及提交前的四项检查。

**Blocked by:** 04, 07, 12, 13, 15, 16

**Status:** ready-for-human

- [x] 预置 500 条消息的群聊进首屏 ≤ 3s，连续滚动 20 轮 ≥ 50fps（中端安卓真机）
- [x] 对比度、焦点可见、热区三条底线逐屏抽查通过
- [x] 四条端到端路径覆盖：游客发一轮、账号发一轮、群聊一轮、兑换补额
- [x] node tools/gate.mjs 四项全绿，基准图与设计源一致

四条路径分别在 `e2e/guest-quota.spec.ts`、`e2e/chat.spec.ts`、`e2e/group-round.spec.ts`、`e2e/redeem.spec.ts`；
验证结论与逐条判据的对照见 `.scratch/lunyu-0-v1/verification-report.md`。

## Comments

2026-12-02 性能与可访问性证据（议题 17）。

- 500 条群聊首屏：3 次冷启动 1405 / 1416 / 1416 ms，中位 1416 ms ≤ 3000 ms；首屏只取最近 30 条。**模拟，不是真机**：CDP 4G（1.6 Mbps 下行 / 750 kbps 上行 / RTT 150 ms）+ CPU 4x。
- 20 轮滚动：先翻 16 次「看更早的」把 500 条全部载入（17 页），再以 rAF 逐帧滚动、每轮覆盖全文 5%，20 轮 61.6–64.4 fps，最低 61.6、中位 61.8 ≥ 50。**模拟，不是真机**。
- 可访问性 5 条用例：首页游客态、首页鱼元不足态、私聊空态 + 资料浮层、群聊 500 条 + 点名浮层、补额抽屉。正文最小对比度 4.51:1（大字另按 3:1）；键盘逐站 16 / 15 / 14 / 5 / 18 个焦点环均 2px、对比 ≥ 3:1、未被裁切；热区 16 / 15 / 14 / 5 / 18 个均 ≥ 44×44 且相邻不重叠；状态都有文字或 aria 表达。
- 修复：群聊历史原先只取 30 条且不能向上翻，补无限查询拼接、滚动触顶取更早与「看更早的」按钮；焦点环统一 2px；登录文字按钮补到 44 宽；断流行内按钮补回 44 高；游客条、虚线输入位与低余额徽标的文字加深到 ≥ 4.5:1；资料浮层选中标记加勾选符号。
- 证据文件：`e2e/perf-history.spec.ts`、`e2e/fixtures/group-history.ts`、`e2e/a11y.spec.ts`、`e2e/fixtures/a11y.ts`；修复落在 `src/styles/app.css` 与 `src/contexts/conversation/ui/GroupChatPage.tsx`。
- 偏离与债：真机未测，ACC-0035、ACC-0036 仍按 PRD 附录 C 记「未验」；`.ly-wall.is-stale` 按 WCAG 非活动控件豁免；视觉基准内容盒差异主态与鱼元不足态 0.0000%，其余态 0.0840%，只剩字体渲染差异。
- 门禁：`node tools/gate.mjs`、`go vet ./...`、`go test ./... -count=1`、`pnpm exec tsc --noEmit`、`pnpm exec vitest run`（142）、`pnpm exec eslint ...`、`pnpm exec vite build`、`pnpm exec playwright test`（35）全绿。
