# 议题追踪：本地 markdown

议题与规格是仓库里的 markdown 文件，放在 `.scratch/`。

## 约定

- 一个功能一个目录：`.scratch/<功能名>/`
- 规格：`.scratch/<功能名>/spec.md`
- 实现议题一题一文件：`.scratch/<功能名>/issues/NN-<slug>.md`，从 `01` 编号，不合并成一个大文件
- 分诊状态写在议题文件靠顶部的 `Status:` 行，取值见 `triage-labels.md`
- 讨论追加到文件末尾的 `## Comments` 标题下

## 「发布到议题追踪」

在 `.scratch/<功能名>/` 下新建文件，目录不存在就建。

## 「取相关议题」

读引用的路径，通常会给路径或编号。

## 寻路操作（/wayfinder 用）

地图一个文件，子议题一题一文件。

- 地图：`.scratch/<项目>/map.md`，正文是 Notes / Decisions-so-far / Fog
- 子议题：`.scratch/<项目>/issues/NN-<slug>.md`，从 `01` 编号，正文写问题；`Type:` 行记 `research` / `prototype` / `grilling` / `task`，`Status:` 行记 `claimed` / `resolved`
- 阻塞：靠顶部写 `Blocked by: NN, NN`；列出的文件全部 `resolved` 才解除
- 前沿：扫 `.scratch/<项目>/issues/`，取未关闭、无阻塞、未认领的文件，编号小的先
- 认领：开工前写 `Status: claimed` 并保存
- 解决：正文追加 `## Answer`，写 `Status: resolved`，再把要点和链接追加到 `map.md` 的 Decisions-so-far
