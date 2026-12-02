# 01: 设计源导出与门禁可跑

**What to build:** 把 Open Design 的 lunyu-0 项目导出到仓库：三屏十八态的可点击源、组件库页、可视令牌、每态基准图，再补齐画面清单。做完这一条，四项提交检查才第一次跑得起来。

**Blocked by:** None (can start immediately)

**Status:** ready-for-human

- [x] design/source/ 下有三屏十八态源文件与组件库页，可视令牌与设计源逐字一致
- [x] design/screens.md 每屏一行，含屏编号、目的、状态矩阵、对应源文件节点
- [x] design/baseline/ 每个状态一张基准图，与源文件同一次提交
- [x] node tools/gate.mjs 四项全绿：术语、口径数字、颜色封闭集合、清单引用

## Comments

**产物**

| 项 | 内容 |
|---|---|
| 源文件 | `design/source/screens/` 18 个静态页，文件名沿用上一版 |
| 组件库 | `design/source/kit.html`（令牌八类 + 主要组件 + 状态矩阵） |
| 令牌与样式 | `design/source/tokens.css`、`tokens.json`（与设计源 `cmp` 一致）、`components.css`、`app.css`、`prototype.css` |
| 素材 | `design/source/assets/` 62 个文件 |
| 基准图 | `design/baseline/` 18 张 780×1688 + `kit.png` 1280×7455 |
| 清单 | `design/screens.md`（每屏一行 + 每态一行 + 评审清单） |
| 索引 | `design/index.html` |
| 导出脚本 | `tools/export-design.mjs`，`node tools/export-design.mjs --source "<Open Design 项目目录>"`；headless Chrome + CDP 打开 `index.html#sXX-N`、清计时器后序列化真实 DOM，再打开静态页按 390×844 @2x 截图 |

**门禁**

```
ok    术语
ok    口径数字
ok    颜色封闭集合
ok    清单引用

全绿
```

退出码 0，连跑两次结果一致。重跑导出脚本后再跑门禁仍全绿。

**逐项**

- [x] 十八态源文件与组件库页齐备；`tokens.css` / `tokens.json` 与设计源逐字一致（`cmp` 通过）
- [x] `design/screens.md` 每屏一行，含屏编号、目的、状态矩阵、源文件节点；每态另有一行给出源文件与基准图
- [x] 18 张基准图与源文件同一次提交（`design(screens): 导出三屏十八态、组件库与基准图`）
- [x] `node tools/gate.mjs` 四项全绿

**设计源缺陷与导出期处理**（详见 `design/screens.md` §1.1、§6、§7）

1. `#s01-1` 在原型里没有置登录态，和 `#s01-6` 渲染完全相同，与 `states.html` 写的「余额 10,000」不符。导出脚本走原型自己的登录路径（登录 → 允许 → 填昵称 → 完成）把状态推进到登录后再序列化，没有手改 DOM。设计源修好后删掉脚本里 S01.1 的 `preset` 重跑。
2. 三处文案含附录 E 禁用叫法（配置文档 `GF-6a1f7b03`）：首页页脚、图灵身份、孔子第二条引导问题。导出按术语表归一，设计源修好后删掉 `TERM_MAP` 对应条目重跑。
3. 颜色封闭：`components.css` 三处十六进制、七处 `rgba()` 在导出时改写成 `var()` / `color-mix()`，色值不变；`design/source` 下除 `tokens.css` 外已无颜色字面量。
4. 评审清单有两条否：设计源 `app.js` 的内联像素尺寸（§6）、`.btn-compact` 36 高未补 44 热区与超长文本缺基准图（§7）。均已在 `design/screens.md` 登记，未在本议题内修设计源。
