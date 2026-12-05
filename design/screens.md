---
id: screens
title: 论鱼 设计稿清单
stage: 设计
owner: 设计
status: active
updated: 2026-12-02
upstream: docs/prd.md, ../team-baseline/ui-design.md
downstream: docs/tech-specs/lunyu-0-tech-spec.md
summary: 三屏十八态、组件库与基准图。源文件由 tools/export-design.mjs 从 Open Design 项目导出，基准图与源文件同一次提交。
---

# 论鱼 设计稿清单

## 1 设计源与导出

编辑源是 Open Design 里的项目 `lunyu-0`（项目 id `lunyu-0-9d45`），品牌层绑定 `user:lunyu-chat`。仓库里的 `design/source/` 是导出快照，只读；改设计改 Open Design 里的源文件，再重跑导出。

| 路径 | 作用 |
|---|---|
| `design/source/tokens.css` | 产品层令牌，与设计源逐字一致。代码只消费 `var(--*)`，不写十六进制字面量 |
| `design/source/tokens.json` | 同一份令牌的机器可读版本，逐字复制 |
| `design/source/components.css` | 组件层，含八状态写法 |
| `design/source/app.css` | 应用骨架：状态栏、底部导航、页面级留白 |
| `design/source/prototype.css` | 三屏的应用层样式（`.ly-*`），原型与导出页共用 |
| `design/source/kit.html` | 组件库陈列页 |
| `design/source/screens/*.html` | 十八个状态，静态页 |
| `design/source/assets/` | 肖像、封面与标志，页面实际引用 |
| `design/baseline/*.png` | 每态一张基准图，780×1688（390×844 @2x）；组件库整页 1280 宽 |

导出命令：

```
node tools/export-design.mjs --source "<Open Design 项目目录>"
```

脚本依次做四件事：逐字复制 `tokens.css` / `tokens.json`；复制并净化 `components.css` / `app.css` / `prototype.css`；用 headless Chrome 打开 `index.html#sXX-N`、清掉推进计时器后取真实渲染的应用 DOM，拼成静态页；再打开静态页按 390×844 @2x 截基准图。素材整目录复制。参数与依赖写在脚本头部。

### 1.1 导出期处理

导出不是原样拷贝，脚本做了四件事，逐条可复查：

1. **颜色封闭**：`design/source` 下除 `tokens.css` 外不允许颜色字面量。三处十六进制改写成同名 `var()`，七处 `rgba()` 改写成同色 `color-mix()`（原型样式本来就用这种方式从七色推导透明度），色值不变：`#fafaf7` → `var(--color-bg)`、`#e60012` → `var(--color-accent)`、`#fff` → `var(--color-on-accent)`、`rgba(3,110,184,0.24)` → `color-mix(in srgb, var(--color-accent-2) 24%, transparent)`、`rgba(250,250,247,0.92)` → `color-mix(in srgb, var(--color-bg) 92%, transparent)`，其余同理。脚本写入前逐行校验，残留即失败退出。
2. **文案归一**：设计源有三处文案含附录 E 的禁用叫法（配置文档 `GF-6a1f7b03`）。导出按术语表替换，设计源修好后脚本自然不再命中：

| 位置 | 源文案 | 导出文案 |
|---|---|---|
| 首页页脚 | 内容由 AI 生成 | 内容由模型生成 |
| 图灵的身份 | 计算机科学与AI之父 | 计算机科学之父 |
| 孔子第二条引导问题 | 在这个人人都在问 AI 要答案的时代，我们该如何保持自己的判断力？ | 在这个人人都能问到答案的时代，我们该如何保持自己的判断力？ |

3. **素材路径**：序列化时把 `src="assets/` 改写为 `src="../assets/`，因为静态页在 `screens/` 子目录。
4. **S01.1 登录态**：见 §6 DS-01。
5. **浮层坐标**：原型把浮层的 `left/top/width/height` 按缩放后的机身矩形写成内联值，属于外壳坐标。导出页去掉该内联值，改用 `.frame .od-dialog { position: absolute }` 定位；滚动容器 `.scroll` 的内边距也改用页内规则，不把间距留在素材上。
6. **滚动位置**：静态页固定在滚动容器顶部；原型在私聊与群聊主态会自动滚到底部。DOM 是同一份，基准图以静态页顶部为准。

## 2 视觉语言

- 气质：克制，不是热闹；工整，不是呆板；直接，不是简陋。
- 密度：标准档，单屏主要信息组不超过五个。
- 光线：描边。卡片只用描边与背景明度差，内容卡片不加阴影；阴影只给抽屉、对话框与提示条。

## 3 画面清单

一屏一行：

| 屏 | 目的 | 状态矩阵 | 源文件节点 |
|---|---|---|---|
| S01 首页 | 交代主张，给一个输入位，把多智者同桌与一对一两条入口摆在同一屏 | 六态：主态 / 空态 / 加载态 / 错误态 / 鱼元不足 / 游客条 | `#app > .ly-appbar`、`#app > .scroll > .ly-page`（`.ly-home__hero`、`.ly-ask`、`.ly-table`、`.ly-section > .ly-wall`、`.ly-foot`） |
| S02 私聊 | 一位智者，沿着上下文追问；流式、断流、额度不足都在对话流里解决 | 六态：主态 / 空态 / 加载态 / 断流 / 鱼元不足 / 游客条 | `#app > .ly-appbar`、`#app > .ly-guestbar`、`#app > .scroll > .ly-thread`/`.ly-cover`、`#app > .ly-composer`、`#dlg-modal > .modal-card` |
| S03 群聊 | 问题摆上桌，八海各一位、固定 8 席依次立论；提题、匹配、个体断流与轮中耗尽各有落点 | 六态：主态 / 提题页 / 匹配中 / 一位断流 / 鱼元不足 / 游客条 | `#app > .ly-appbar`、`#app > .ly-guestbar`、`#app > .ly-roster`、`#app > .scroll > .ly-thread`/`.ly-topic`、`#app > .ly-composer`、`#dlg-modal > .modal-card` |

### 3.1 首页 S01

目的：一屏之内说清「把最伟大的头脑请到同一张桌前」，并给出两条入口——输入位开一场圆桌，智者墙直进一对一。

| 画面 | 状态 | 触发 | 判据 | 源文件 | 基准图 | 源文件节点 |
|---|---|---|---|---|---|---|
| S01.1 | 主态 | 名单与额度都取到 | 主张两行、输入位、圆桌卡「阵容 8 位」、九组各 6 位共 54 位、八海分隔、余额 10,000 | `screens/s01-1-home-default.html` | `baseline/s01-1-home-default.png` | `#app > .ly-appbar > .ly-balance`；`.ly-page > .ly-home__hero`；`.ly-page > .ly-ask`；`.ly-page > .ly-table`；`.ly-groups`；`.ly-wall > .ly-sage` |
| S01.2 | 空态 | 名单为空 | 只说「智者还没到位」并给「重新载入」，不渲染占位肖像 | `screens/s01-2-home-empty.html` | `baseline/s01-2-home-empty.png` | `.ly-page > .ly-section > .ly-notice` |
| S01.3 | 加载态 | 冷启动 / 重新载入 | 骨架与「智者墙在加载」，全程不先闪空态 | `screens/s01-3-home-loading.html` | `baseline/s01-3-home-loading.png` | `.ly-section > .ly-section__label`；`.ly-wall > .ly-sage > .ly-skeleton` |
| S01.4 | 错误态 | 取名单失败 | 上次名单保留并置灰，点它只提示；出口「重试」「先聊上次的」 | `screens/s01-4-home-error.html` | `baseline/s01-4-home-error.png` | `.ly-notice` + `.ly-wall.is-stale` |
| S01.5 | 鱼元不足 | 登录且余额不足一条 | 输入位转虚线，圆桌卡写「鱼元用完了，补额后可以继续」，主行动变「补额」 | `screens/s01-5-home-quota.html` | `baseline/s01-5-home-quota.png` | `.ly-ask.is-dashed`；`.ly-table__note`；`.ly-btn--primary` |
| S01.6 | 游客条 | 未登录 | 「还可免费体验 3 次」加「登录」，余额位显示「—」 | `screens/s01-6-home-guest.html` | `baseline/s01-6-home-guest.png` | `.ly-guestbar`；`.ly-balance > span` |

### 3.2 私聊 S02

目的：一位智者，一次只推进一步；已写出的字不因断流或额度耗尽丢掉。

| 画面 | 状态 | 触发 | 判据 | 源文件 | 基准图 | 源文件节点 |
|---|---|---|---|---|---|---|
| S02.1 | 主态 | 对话进行中 | 署名行加正文；输入区与发送同位，流式中换「停止」 | `screens/s02-1-single-default.html` | `baseline/s02-1-single-default.png` | `.ly-thread > .ly-turn`、`.ly-mine`；`.ly-composer > .ly-composer__row` |
| S02.2 | 空态 | 首次进入 | 肖像、姓名、身份、欢迎语、三条引导，五件齐全 | `screens/s02-2-single-empty.html` | `baseline/s02-2-single-empty.png` | `.ly-cover > .ly-cover__portrait`、`.ly-questions > .ly-question` |
| S02.3 | 加载态 | 历史未到 | 骨架加「历史记录在加载」，不出现空态，也不新建会话 | `screens/s02-3-single-loading.html` | `baseline/s02-3-single-loading.png` | `.ly-thread > .ly-turn > .ly-skeleton` |
| S02.4 | 断流 | 生成中断或按停止 | 已写正文保留落定，行内说明加「重试」「就这样吧」，不自动重连 | `screens/s02-4-single-error.html` | `baseline/s02-4-single-error.png` | `.ly-turn.is-cut > .ly-inline` |
| S02.5 | 鱼元不足 | 流式中或发送时耗尽 | 停下并保留内容，弹窗「鱼元余额不足」，两个出口 | `screens/s02-5-single-quota.html` | `baseline/s02-5-single-quota.png` | `#dlg-modal > .modal-card > .ly-modal__actions` |
| S02.6 | 游客条 | 未登录 | 「还剩 2 次免费对话。登录后这些对话留在账号里」，输入位写剩余次数 | `screens/s02-6-single-guest.html` | `baseline/s02-6-single-guest.png` | `.ly-guestbar`；`.ly-composer__field` 的 `placeholder` |

### 3.3 群聊 S03

目的：问题摆上桌，阵容按话题匹配，五位依次立论；中途断流或耗尽时保留已入席的发言。

| 画面 | 状态 | 触发 | 判据 | 源文件 | 基准图 | 源文件节点 |
|---|---|---|---|---|---|---|
| S03.1 | 主态 | 一轮进行中 | 问题卡钉顶，「阵容 5 位」，一位「正在说」带红，其余「思考中」 | `screens/s03-1-group-default.html` | `baseline/s03-1-group-default.png` | `.ly-roster`；`.ly-thread__card`；`.ly-turn.is-speaking` |
| S03.2 | 提题页 | 点输入位 / 组一场 | 页头「开一场圆桌」、示例话题、「开一场之后」的计费说明、主行动「开一场」 | `screens/s03-2-group-empty.html` | `baseline/s03-2-group-empty.png` | `.ly-topic > .ly-topic__field`、`.ly-topic__samples`、`.ly-topic__note`、`.ly-topic__submit` |
| S03.3 | 匹配中 | 开一场之后 | 阵容条为占位，写「正在按话题匹配阵容」，任何时刻不出现「0 位」 | `screens/s03-3-group-loading.html` | `baseline/s03-3-group-loading.png` | `.ly-roster > .ly-roster__placeholder`、`.ly-roster__text` |
| S03.4 | 一位断流 | 某位生成中断 | 该位标「中断」并保留，「这一位没说完」，两个出口 | `screens/s03-4-group-error.html` | `baseline/s03-4-group-error.png` | `.ly-turn.is-cut > .ly-inline` |
| S03.5 | 鱼元不足 | 一轮中途耗尽 | 停下、不删已入席发言，弹窗说明，补额后可接着开完 | `screens/s03-5-group-quota.html` | `baseline/s03-5-group-quota.png` | `#dlg-modal > .modal-card`；`.ly-turn` 保留 |
| S03.6 | 游客条 | 未登录 | 「还剩 2 次免费对话」，与私聊共用同一份次数 | `screens/s03-6-group-guest.html` | `baseline/s03-6-group-guest.png` | `.ly-guestbar` |

### 3.4 组件库 KIT

| 画面 | 状态 | 触发 | 判据 | 源文件 | 基准图 | 源文件节点 |
|---|---|---|---|---|---|---|
| KIT | 陈列页 | 直接打开 | 令牌八类齐全，主要组件与状态矩阵可见 | `kit.html` | `baseline/kit.png` | `.kit > section#color`、`#type`、`#space`、`#control` |

## 4 组件

| 组件 | 状态覆盖 | 说明 |
|---|---|---|
| 按钮 | 默认 / 悬停 / 焦点 / 按下 / 禁用 / 加载 | 主行动胶囊 48 高；紧凑按钮 36 高；文字按钮无底色；加载态尺寸不变 |
| 输入区 | 默认 / 焦点 / 有内容 / 错误 / 流式中可停止 | 触控区不小于 44，上限 1000 字；流式中发送换停止 |
| 智者肖像 | 有图 / 缺图 | 缺图用姓名首字，圆形，2px 品牌渐变环 |
| 智者条目 | 默认 / 悬停 / 置灰 | 80 肖像、姓名 20 蓝、生卒 13 次级墨、一句身份；置灰项点击只提示 |
| 对话气泡 | 智者 / 署名者 / 流式 / 正在输入 / 中断 | 智者气泡左上小圆角，署名者气泡右上小圆角 |
| 阵容条 | 确定 / 匹配中 / 缺数据 | 缺数据不显示「0 位」 |
| 通知 | 信息 / 危险 | 危险用红描边加淡红底，不整块红 |
| 空态 / 骨架 | 默认 | 加载只说在加载；失败后撤骨架 |
| 浮层 | 抽屉 / 对话框 / 提示条 | 内容卡片不用阴影，浮层才用 |
| 游客提醒条 | 默认 | 写明剩余次数，右侧「登录」 |
| 余额 | 正常 / 零 / 未登录 | 未登录为「—」，不为 0 |

## 5 基准图

每态一张，780×1688（390×844 @2x），由导出的静态页真实渲染截取；组件库整页 1280 宽。重跑导出脚本即同时刷新源文件与基准图。视觉差异只允许字体渲染差异，其余差异按缺陷处理。

## 6 已知缺陷与待办

- **DS-01 首页主态与游客态同源**：设计源 `app.js` 的 `#s01-1` 没有置登录态，直接打开与 `#s01-6` 渲染完全相同，与 `states.html` 写的「余额 10,000」不符。导出脚本按原型自己的登录路径（登录 → 允许 → 填昵称 → 完成）把状态推进到登录后再序列化，没有手改 DOM。设计源修好后删掉 `tools/export-design.mjs` 里 S01.1 的 `preset` 并重跑。
- **术语三处**：见 §1.1。设计源修好后删掉 `TERM_MAP` 对应条目并重跑。
- **设备外壳**：导出页只保留产品层（应用 DOM 与画框），不含原型的机身、系统状态栏与摄像头挖孔；基准图比对以导出的画框为准。
- **设计源内联尺寸**：骨架屏与部分图标位置在 `app.js` 里写内联像素（如 `margin:12px 0 0 42px`、`width:56px`），未走间距令牌；导出按原样保留，待设计源收口后随导出刷新。
## 7 评审清单

按团队 UI 基线 §8 十二条逐条判定。否项与缺口在 §6 已登记。

| 条目 | 结论 | 证据或缺口 |
|---|---|---|
| 1 视觉语言三项已写清，同界面未混用两套层次手段 | 是 | §2：描边；内容卡片不加阴影，阴影只给浮层 |
| 2 界面无硬编码颜色、字号、间距、圆角、层级 | 否 | 导出样式已全部走令牌（脚本逐行校验颜色字面量）；设计源 `app.js` 仍有内联像素尺寸，见 §6 |
| 3 涉及组件的八状态齐全，不适用项已注明原因 | 是 | §4 与 `kit.html` 的状态矩阵，不适用项逐格写明 |
| 4 可点击目标响应区不小于 44×44，相邻热区不重叠 | 否 | 十八态全部达标（`.ly-btn` 48、`.ly-iconbtn` 44、`.ly-link` 44、`.ly-question` 44、`.ly-sage` 44、`.ly-section__more` 44）；`components.css` 的 `.btn-compact` 36 高未补透明热区，只在组件库里陈列 |
| 5 四种极端输入逐一验证并有基准图 | 否 | 空态 `baseline/s01-2-home-empty.png`、图标缺失与单字符见 `baseline/kit.png`；超长文本无专门基准图，待补 |
| 6 每屏一个主行动，固定元素占位使首末项完整可见 | 是 | 首页「组一场」/「补额」、提题页「开一场」；输入区与页头固定，滚动容器留白由页面自己给 |
| 7 同一方向只有一个滚动容器 | 是 | 每态一个 `.scroll`；`#app` 纵向排布，不嵌套滚动 |
| 8 文案四项要求 | 是 | 全角标点与中英文间空格；术语按附录 E（三处归一后）；按钮为动词短语；错误文案两段式 |
| 9 对比度、焦点可见、非颜色状态表达 | 是 | 令牌实测：墨 17.46、次级墨 4.51、蓝 5.11、红 4.59、白底红字 4.80；焦点环 2px 蓝；中断、禁用、选中、错误均带文字或图形 |
| 10 屏清单覆盖全部屏与状态，基准图最新 | 是 | §3 覆盖 18 态；基准图与源文件同批导出 |
| 11 提交时静态检查退出码为 0 | 是 | `node tools/gate.mjs` 四项全绿 |
| 12 本次偏离已登记或有未过期记录 | 是 | §6 登记 DS-01、术语三处、设计源内联尺寸与设备外壳口径 |

