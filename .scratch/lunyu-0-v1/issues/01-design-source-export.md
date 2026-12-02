# 01: 设计源导出与门禁可跑

**What to build:** 把 Open Design 的 lunyu-0 项目导出到仓库：三屏十八态的可点击源、组件库页、可视令牌、每态基准图，再补齐画面清单。做完这一条，四项提交检查才第一次跑得起来。

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] design/source/ 下有三屏十八态源文件与组件库页，可视令牌与设计源逐字一致
- [ ] design/screens.md 每屏一行，含屏编号、目的、状态矩阵、对应源文件节点
- [ ] design/baseline/ 每个状态一张基准图，与源文件同一次提交
- [ ] node tools/gate.mjs 四项全绿：术语、口径数字、颜色封闭集合、清单引用
