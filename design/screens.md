---
id: screens
title: 论鱼 设计稿清单
stage: 设计
owner: 设计
status: active
updated: 2026-11-29
upstream: docs/prd.md, ../team-baseline/ui-design.md
downstream: docs/spec.md
summary: 十八个画面与组件库，源文件在 Open Design，仓库存导出快照与基准图。
---

# 论鱼 设计稿清单

## 1. 设计源

编辑源是 Open Design 里的项目 `lunyu-0`（项目 id `lunyu-0-9d45`），品牌层绑定 `user:lunyu-chat` 设计系统。仓库里的 `design/source/` 是从该项目导出的快照，只读；要改设计改 Open Design 里的源文件，再重新导出。

| 路径 | 作用 |
|---|---|
| `design/source/tokens.css` | 产品层 token，代码只消费这里的 `var(--*)`，不写十六进制字面量 |
| `design/source/tokens.json` | 同一份 token 的机器可读版本 |
| `design/source/components.css` | 组件层，含八状态写法 |
| `design/source/app.css` | 应用骨架：状态栏、底部导航、页面级留白 |
| `design/source/kit.html` | 组件库陈列页 |
| `design/source/screens/*.html` | 十八个画面 |
| `design/baseline/*.png` | 每个画面一张基准图，780×1688（390×844 @2x），组件库整页 1280 宽 |

## 2. token

品牌层给的是桌面语义（字号 14、控件高 36、圆角单一值），移动端不能直接套。产品层在它之上补了两件事：

- **颜色收敛**：只用七个品牌色与它们的透明度派生，状态色不引入第三个色相。红是危险与主行动，蓝是智者与信息，成功态用墨色加对勾图形。
- **尺寸重定**：字号八档（32 / 28 / 24 / 20 / 17 / 15 / 13 / 11），间距按 4 的倍数，圆角四档加胶囊（8 / 12 / 18 / 24 / 9999），控件高 48 / 44 / 36，触控下限 44。

一套 token 支撑两套排布：移动基准 390，桌面按断点 768 与 1024 只改栅格与留白，不改 token。

## 3. 画面清单

| 画面 | 屏 | 状态 | 源文件 | 基准图 | 对应需求 |
|---|---|---|---|---|---|
| S01.1 | 首页 | 主态 | `screens/s01-1-home-default.html` | `baseline/s01-1-home-default.png` | prd §5.1 主态 |
| S01.2 | 首页 | 空 | `screens/s01-2-home-empty.html` | `baseline/s01-2-home-empty.png` | prd §5.1 空 |
| S01.3 | 首页 | 加载 | `screens/s01-3-home-loading.html` | `baseline/s01-3-home-loading.png` | prd §5.1 加载 |
| S01.4 | 首页 | 错误 | `screens/s01-4-home-error.html` | `baseline/s01-4-home-error.png` | prd §5.1 错误 |
| S01.5 | 首页 | 鱼元不足 | `screens/s01-5-home-quota.html` | `baseline/s01-5-home-quota.png` | prd §5.1 鱼元不足 |
| S01.6 | 首页 | 游客 | `screens/s01-6-home-guest.html` | `baseline/s01-6-home-guest.png` | prd §5.1 游客 |
| S02.1 | 私聊 | 主态 | `screens/s02-1-single-default.html` | `baseline/s02-1-single-default.png` | prd §5.2 主态 |
| S02.2 | 私聊 | 空 | `screens/s02-2-single-empty.html` | `baseline/s02-2-single-empty.png` | prd §5.2 空 |
| S02.3 | 私聊 | 加载 | `screens/s02-3-single-loading.html` | `baseline/s02-3-single-loading.png` | prd §5.2 加载 |
| S02.4 | 私聊 | 断流 | `screens/s02-4-single-error.html` | `baseline/s02-4-single-error.png` | prd §5.2 断流 |
| S02.5 | 私聊 | 鱼元不足 | `screens/s02-5-single-quota.html` | `baseline/s02-5-single-quota.png` | prd §5.2 鱼元不足 |
| S02.6 | 私聊 | 游客 | `screens/s02-6-single-guest.html` | `baseline/s02-6-single-guest.png` | prd §5.2 游客 |
| S03.1 | 群聊 | 主态 | `screens/s03-1-group-default.html` | `baseline/s03-1-group-default.png` | prd §5.3 主态 |
| S03.2 | 群聊 | 空 | `screens/s03-2-group-empty.html` | `baseline/s03-2-group-empty.png` | prd §5.3 空 |
| S03.3 | 群聊 | 匹配中 | `screens/s03-3-group-loading.html` | `baseline/s03-3-group-loading.png` | prd §5.3 匹配中 |
| S03.4 | 群聊 | 一位断流 | `screens/s03-4-group-error.html` | `baseline/s03-4-group-error.png` | prd §5.3 一位断流 |
| S03.5 | 群聊 | 鱼元不足 | `screens/s03-5-group-quota.html` | `baseline/s03-5-group-quota.png` | prd §5.3 鱼元不足 |
| S03.6 | 群聊 | 游客 | `screens/s03-6-group-guest.html` | `baseline/s03-6-group-guest.png` | prd §5.3 游客 |
| KIT | 组件库 | — | `kit.html` | `baseline/kit.png` | 本文件 §4 |

## 4. 组件

| 组件 | 状态覆盖 | 说明 |
|---|---|---|
| 按钮 | 默认 / 悬停 / 焦点 / 按下 / 禁用 / 加载 | 主 CTA 胶囊 48 高，页头次级按钮 36 高 8 圆角，文字按钮无底色 |
| 输入区 | 默认 / 聚焦 / 有内容 / 错误 / 流式中可停止 | 触控区不小于 44，输入上限 1000 字 |
| 智者肖像 | 有图 / 缺图 | 缺图用姓名首字，圆形，2px 品牌渐变环 |
| 智者条目 | 默认 / 悬停 | 80 肖像、姓名 20 蓝、生卒 13 次级墨、一句身份 |
| 对话气泡 | 智者 / 使用者 / 流式 / 正在输入 / 中断 | 智者气泡左上小圆角，使用者气泡右上小圆角 |
| 阵容条 | 确定 / 匹配中 / 缺数据 | 缺数据不显示「0 位」 |
| 通知 | 信息 / 危险 | 危险用红描边加淡红底，不整块红 |
| 空态 / 骨架 | — | 加载只说在加载，失败后撤骨架 |
| 浮层 | 抽屉 / 对话框 / Toast | 内容卡片不用阴影，浮层才用 |
| 游客提醒条 | — | 写明剩余次数，右侧登录 |
| 余额 | 正常 / 零 / 未登录 | 未登录为「—」，不为 0 |

## 5. 改动流程

1. 在 Open Design 的 `lunyu-0` 项目里改源文件。
2. 导出到 `design/source/`，覆盖同名文件。
3. 重出基准图：用 390×844、2 倍图的视口截 `.frame` 元素。
4. 若文案有变，同步改 `docs/prd.md` 的文案口径；若状态有增删，同步改本文件 §3 与 prd 的状态表。
5. 基准图与源文件同一次提交。

## 6. 判定

设计稿与实现的比对以基准图为准：同尺寸、同文案、同状态。允许的差异只有字体渲染（系统字体不同）。差异要登记，不口头放过。
