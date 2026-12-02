# 17: 性能与门禁收口

**What to build:** 把判据变成可复现的证据：500 条历史进首屏、20 轮滚动帧率、可访问性三条底线、四条端到端路径，以及提交前的四项检查。

**Blocked by:** 04, 07, 12, 13, 15, 16

**Status:** ready-for-agent

- [ ] 预置 500 条消息的群聊进首屏 ≤ 3s，连续滚动 20 轮 ≥ 50fps（中端安卓真机）
- [ ] 对比度、焦点可见、热区三条底线逐屏抽查通过
- [x] 四条端到端路径覆盖：游客发一轮、账号发一轮、群聊一轮、兑换补额
- [x] node tools/gate.mjs 四项全绿，基准图与设计源一致

四条路径分别在 `e2e/guest-quota.spec.ts`、`e2e/chat.spec.ts`、`e2e/group-round.spec.ts`、`e2e/redeem.spec.ts`；
验证结论与逐条判据的对照见 `.scratch/lunyu-0-v1/verification-report.md`。
