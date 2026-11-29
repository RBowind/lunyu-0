# lunyu-0

论鱼的产品定义与设计稿。文档先行，代码待 tech design 之后。

## 目录

```
docs/prd.md          产品需求：定位、使用者、术语、范围、三屏需求、额度、口径
docs/decisions.md    决策记录：为什么取这个值、否掉了什么、后果
docs/DEVIATIONS.md   对团队基线的偏离与偿还计划
design/screens.md    十八个画面与组件库的清单
design/source/       从 Open Design 导出的设计源（只读，勿手改）
design/baseline/     每个画面的基准图
tools/gate.mjs       提交前检查
```

## 上游

团队基线在 `../team-baseline/`：`architecture.md`、`ui-design.md`、`dev.md`。三份与项目无关，任何项目先读它们，本项目只写具体化与偏离。

## 怎么读

先读 `docs/prd.md` §1 到 §4，弄清产品是什么、给谁、这版做什么。再看 `design/baseline/` 里的图，图比文字快。要查某个状态的判据，回到 `docs/prd.md` §5 的对应行。

## 当前阶段

产品需求与设计稿完成，行为规格、接口契约、实现均未开始。下一份文档是行为规格（每屏每个行为一条可判定断言，编号 `BEH-<屏>-<序号>`）。

## 检查

```sh
node tools/gate.mjs
```

四项：术语一致性、口径数字、颜色封闭集合、清单引用的文件存在。
