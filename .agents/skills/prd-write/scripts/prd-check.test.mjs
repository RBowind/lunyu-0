#!/usr/bin/env node
// 用已知有问题的样本证明 prd-check.mjs 会红。零依赖。
import assert from "node:assert";
import { mkdtempSync, writeFileSync, mkdirSync, rmSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { semanticItems, coherenceItems } from "./rubric.mjs";

const here = dirname(fileURLToPath(import.meta.url));
const checker = join(here, "prd-check.mjs");
const dir = mkdtempSync(join(tmpdir(), "prd-check-"));

const good = `---
title: 测试产品 产品需求
status: draft
updated: 2026-12-01
summary: 用于验证检查器的最小 PRD。
mode: ai
---

# 测试产品 产品需求

## 1. 摘要

**问题**：新用户不知道产品能做什么，第一次打开就离开。代价是获客成本浪费。

**目标**：让新用户在 30 秒内说出产品能做什么，并完成第一次提问。

**解法**：首页用一句话说明产品，并给出一个可以立即提问题的入口。

**成功指标**：

| 指标 | 门槛 | 测量条件 | 状态 |
|---|---|---|---|
| 冷启动到首页可交互 | ≤ 2 秒 | 中端安卓机、4G、清缓存冷启动；输入框可聚焦并打出第一个字 | 已定 |
| 游客转登录率 | 待定 | 首版上线两周后按真实数据定 | 待定 |
| 发送到首字 | ≤ 2.5 秒 | 中端安卓机、4G，按下发送到首字出现 | 已定 |

## 2. 体验与功能

### 2.1 使用者

| 类型 | 是谁 | 能做什么 | 硬限制 |
|---|---|---|---|
| 游客 | 第一次来，未登录 | 看首页、提一个问题 | 共 3 次，清空本地存储不重置 |
| 账号 | 愿意留下记录的人 | 全部对话、历史、补额 | 发送前必须有头像与昵称 |

### 2.2 屏与状态

| 屏 | 目的 | 状态 |
|---|---|---|
| 首页 | 三秒看懂产品，并提出第一个问题 | 主态、空、加载、错误 |
| 对话 | 把一个问题问完 | 主态、断流、额度不足 |

### 2.3 用户故事与验收

#### 故事 1：游客先试后注册

作为游客，我想不登录先提一个问题，看回答值不值得注册，以便决定是否注册。

验收：
- ACC-0001 未登录时余额位置显示「—」，不显示 0，也不显示「用完」。
- ACC-0002 游客可发 3 次；用尽后下一次发送被拦下，出现单键弹窗。

#### 故事 2：账号继续上次的对话

作为账号，我想回到上次的对话，以便接着追问。

验收：
- ACC-0003 有历史时直接落到最后一条，向上可翻。
- ACC-0004 断流后已写正文全部保留并落定，出现行内说明与「重试」。

#### 故事 3：运营配置内容

作为运营，我想配置欢迎语与引导问题，以便控制开场白。

验收：
- ACC-0005 欢迎语与三条引导问题取自后台配置，不由模型生成。
- ACC-0006 修改配置后，新会话读到新文案，旧会话不改写。

### 2.4 非目标

- 付费入口。现在不做是因为没有可自助完成的收款路径。
- 社区。现在不做是因为首版没有内容治理。

### 2.5 产品约束

| 约束 | 为什么是产品约束 | 违反时使用者能观察到什么 |
|---|---|---|
| 输入上限 1000 字，超出截断 | 决定一次能问多少 | 粘贴超长时被截断的位置 |
| 流式生成不自动重连 | 断流要让人看见 | 断网后画面停在半句并给两个出口 |

## 3. 模型系统

### 3.1 生成流程

一次提问生成一条应答，流式返回；上下文包含本会话已落定的消息。

### 3.2 人格与上下文

人格配置字段：姓名、身份、欢迎语、三条引导问题；由运营配置，不由模型生成。使用者输入与人格配置隔离。

### 3.3 评测策略

| 维度 | 方法 | 通过线 | 证据 |
|---|---|---|---|
| 人格一致性 | 每位智者 10 个固定问题，3 位评审盲评 1–5 分 | 均分 ≥ 4 | 评审记录与评分表 |
| 史实与引文 | 抽检 100 条发言 | 错误率 ≤ 2% | 抽检样本与出处 |
| 首字时延 | 真机采样 100 次 | p95 ≤ 2.5 秒 | 中端安卓机与日志 |
| 单条成本 | 按模型账单抽检 100 条 | ≤ 40 鱼元 | 模型账单与抽样记录 |

### 3.4 失败处理

超时或中断时保留已写内容并落定，不自动重连；重试只续写。额度耗尽时在生成前拦下；供应商失败时显示行内说明并给重试；不安全输出时拦下并给固定提示。

## 4. 数据埋点与业务指标

### 4.1 业务指标

| 指标 | 定义 | 计算方式 | 数据来源 |
|---|---|---|---|
| 冷启动到首页可交互 | 冷启动到输入框可聚焦的时延 | 取每次冷启动的 p95 | \`app_launch\` |
| 游客转登录率 | 游客用尽免费次数后完成登录的比例 | 登录的游客数 ÷ 用尽免费次数的游客数 | \`limit_reached\`、\`login_success\` |
| 发送到首字 | 按下发送到首字出现的时延 | 取每次请求的 p95 | \`message_sent\`、\`first_char\` |

### 4.2 埋点事件

| 事件 | 触发时机 | 属性 | 服务的指标 |
|---|---|---|---|
| \`app_launch\` | 冷启动后首页可交互 | \`cold_start\`、\`duration_ms\` | 冷启动到首页可交互 |
| \`message_sent\` | 按下发送，请求已发出 | \`conversation_id\`、\`mode\` | 发送到首字 |
| \`first_char\` | 首个字渲染 | \`conversation_id\`、\`latency_ms\` | 发送到首字 |
| \`limit_reached\` | 免费次数用尽，发送被拦下 | \`user_type\`、\`used_count\` | 游客转登录率 |
| \`login_success\` | 登录完成 | \`user_type\` | 游客转登录率 |

## 5. 风险与路线

### 5.1 阶段

- 首版：首页与对话两屏。
- 次版：分享卡与记录。

### 5.2 风险

| 风险 | 触发条件 | 影响 | 应对 | owner |
|---|---|---|---|---|
| 人格漂移 | 缺少评测与抽检 | 上线后才发现不像那个人 | 上线前跑评测，上线后每月抽检 | 产品 |
| 计费争议 | 停止、断流、失败与扣费不一致 | 投诉与账单冲突 | 按条记账，界面不承诺停止不计费 | 产品 |
| 游客计数被绕过 | 换设备或换网络出口 | 免费次数超发 | 设备与网络出口双计，取更严的一侧 | 产品 |

### 5.3 未闭合项

| 缺口 | 不闭合的后果 | 未定前按此执行 | owner |
|---|---|---|---|
| 游客转登录率没有目标值 | 上线后无法判断是否达标 | 上线两周后按真实数据定 | 产品 |
| 模型供应商未定 | 无法评估成本与延迟 | 先用一家支持流式的供应商 | 技术 |
| 账号体系未定 | 登录用户无法跨设备恢复会话 | 先用现有账号体系，登录后回到进入前的位置 | 技术 |

## 附录 A 口径

| 项 | 值 | 说明 |
|---|---|---|
| 游客次数 | 3 | 与账号无关，清空本地存储不重置 |
| 输入上限 | 1000 字 | 超出截断 |
| 智者总数 | 43 | 后台实际条数 |

## 附录 B 文案

| 句子 | 出现位置 | 画面 |
|---|---|---|
| 先写一句你想聊的话题 | 首页输入框占位 | S01.1 |
| 这位智者暂时不在 | 智者 404 或下架 | 无画面 |

`;

let okCount = 0;
let failCount = 0;
function run(name, content, expectCode, expectText, extraArgs = []) {
  const file = join(dir, name);
  writeFileSync(file, content, "utf8");
  const r = spawnSync(process.execPath, [checker, file, ...extraArgs], { encoding: "utf8" });
  const out = (r.stdout || "") + (r.stderr || "");
  const pass = r.status === expectCode && (!expectText || out.includes(expectText));
  if (pass) {
    okCount++;
    console.log(`ok    ${name}（exit ${r.status}）`);
  } else {
    failCount++;
    console.log(`FAIL  ${name}：期望 exit ${expectCode}${expectText ? ` 且包含「${expectText}」` : ""}，实际 exit ${r.status}`);
    console.log(out);
  }
}

run("good.md", good, 0);
run("good-active.md", good.replace("status: draft", "status: active"), 0);

run(
  "bad-goal-missing.md",
  good.replace("**目标**：让新用户在 30 秒内说出产品能做什么，并完成第一次提问。\n\n", ""),
  1,
  "摘要缺少「**目标**：」标签"
);

run(
  "bad-frontmatter.md",
  good.replace(/^---[\s\S]*?---\n/, ""),
  1,
  "frontmatter 缺少字段"
);

run(
  "bad-status.md",
  good.replace("status: draft", "status: pending"),
  1,
  "frontmatter status 不在约定值内"
);

run(
  "bad-mode.md",
  good.replace("mode: ai", "mode: hybrid"),
  1,
  "frontmatter mode 不在约定值内"
);

run(
  "bad-story-count.md",
  good.replace(/#### 故事 3：[\s\S]*?(?=### 2\.4)/, ""),
  1,
  "用户故事不合格"
);

run(
  "bad-story-heading.md",
  good.replace("### 2.3 用户故事与验收", "### 2.3 使用者故事与验收"),
  1,
  "章节名应为「用户故事与验收」"
);

run(
  "bad-story-section.md",
  good.replace("### 2.3 用户故事与验收", "### 2.3 用户故事"),
  1,
  "章节名应为「用户故事与验收」"
);

run(
  "bad-persona-heading.md",
  good.replace("### 2.1 使用者", "### 2.1 用户"),
  1,
  "体验与功能缺少必备小节"
);

run(
  "bad-story-level.md",
  good.replace("#### 故事 1：游客先试后注册", "### 故事 1：游客先试后注册"),
  1,
  "故事标题用 H4"
);

run(
  "bad-acc-duplicate.md",
  good.replace(
    "- ACC-0006 修改配置后，新会话读到新文案，旧会话不改写。",
    "- ACC-0005 修改配置后，新会话读到新文案，旧会话不改写。"
  ),
  1,
  "ACC 编号重复"
);

run(
  "bad-acc-missing.md",
  good.replace(
    "- ACC-0001 未登录时余额位置显示「—」，不显示 0，也不显示「用完」。\n- ACC-0002 游客可发 3 次；用尽后下一次发送被拦下，出现单键弹窗。",
    "验收见设计稿。"
  ),
  1,
  "没有 ACC 编号"
);

run(
  "bad-acc-outside.md",
  good.replace("## 附录 A 口径", "ACC-0001 未登录时余额显示「—」。\n\n## 附录 A 口径"),
  1,
  "ACC 不在故事小节内"
);

run(
  "bad-eval-count.md",
  good
    .replace("| 首字时延 | 真机采样 100 次 | p95 ≤ 2.5 秒 | 中端安卓机与日志 |\n", "")
    .replace("| 单条成本 | 按模型账单抽检 100 条 | ≤ 40 鱼元 | 模型账单与抽样记录 |\n", ""),
  1,
  "评测策略不合格"
);

run(
  "bad-failure.md",
  good.replace("；不安全输出时拦下并给固定提示。", "。"),
  1,
  "失败处理覆盖不足"
);

const nonAi = good
  .replace("mode: ai", "mode: non-ai")
  .replace(
    /## 3\. 模型系统[\s\S]*?(?=## 4\. 数据埋点与业务指标)/,
    `## 3. 系统能力

本产品不涉及模型评测，所有结果由规则引擎生成。

### 3.1 失败处理

超时、中断、额度耗尽、供应商失败与不安全输出都在生成前拦下，保留已提交内容并给重试。
`
  );

run("non-ai.md", nonAi, 0);

run(
  "single-phase.md",
  good.replace("- 次版：分享卡与记录。\n", ""),
  0,
  "阶段少于两段"
);

const tbdExperience = good
  .replace(
    "| 游客转登录率 | 待定 | 首版上线两周后按真实数据定 | 待定 |",
    "| 游客转登录率 | 待定 | 首版上线两周后按真实数据定 | 待定 |\n| 首页可交互 | 待定 | 首版上线两周后按真实数据定 | 待定 |"
  )
  .replace(
    "| 游客转登录率 | 游客用尽免费次数后完成登录的比例 | 登录的游客数 ÷ 用尽免费次数的游客数 | `limit_reached`、`login_success` |",
    "| 游客转登录率 | 游客用尽免费次数后完成登录的比例 | 登录的游客数 ÷ 用尽免费次数的游客数 | `limit_reached`、`login_success` |\n| 首页可交互 | 首页从冷启动到可点击的时延 | 取每次冷启动的 p95 | `app_launch` |"
  )
  .replace(
    "| `app_launch` | 冷启动后首页可交互 | `cold_start`、`duration_ms` | 冷启动到首页可交互 |",
    "| `app_launch` | 冷启动后首页可交互 | `cold_start`、`duration_ms` | 冷启动到首页可交互、首页可交互 |"
  )
  .replace(
    "| 游客转登录率没有目标值 | 上线后无法判断是否达标 | 上线两周后按真实数据定 | 产品 |",
    "| 游客转登录率没有目标值 | 上线后无法判断是否达标 | 上线两周后按真实数据定 | 产品 |\n| 首页可交互没有目标值 | 上线后无法判断是否达标 | 上线两周后按真实数据定 | 产品 |"
  );

run("tbd-experience.md", tbdExperience, 0, "非产品指标标待定");

run(
  "bad-story.md",
  good.replace(
    "作为游客，我想不登录先提一个问题，看回答值不值得注册，以便决定是否注册。",
    "作为游客，我想不登录先提一个问题。"
  ),
  1,
  "用户故事不合格"
);

run(
  "bad-tbd.md",
  good.replace(
    "| 游客转登录率没有目标值 | 上线后无法判断是否达标 | 上线两周后按真实数据定 | 产品 |",
    "| 其他缺口 | 其他后果 | 其他默认值 | 产品 |"
  ),
  1,
  "待定，未闭合项没有对应行"
);

run(
  "bad-number.md",
  good.replace(
    "### 5.1 阶段\n",
    "### 5.1 阶段\n\n智者总数 48。\n"
  ),
  1,
  "口径数字漂移"
);

run(
  "bad-impl.md",
  good.replace(
    "### 5.1 阶段\n",
    "### 5.1 阶段\n\n实现文件在 src/app.ts。\n"
  ),
  1,
  "实现方案混入 PRD"
);

run(
  "bad-tech.md",
  good.replace(
    "## 5. 风险与路线\n",
    "## 4. 技术规格\n\n### 4.1 架构概览\n\n客户端调用服务端接口。\n\n## 5. 风险与路线\n"
  ),
  1,
  "PRD 不应包含技术规格"
);

run(
  "bad-risk.md",
  good.replace(
    "| 人格漂移 | 缺少评测与抽检 | 上线后才发现不像那个人 | 上线前跑评测，上线后每月抽检 | 产品 |",
    "| 人格漂移 |  | 上线后才发现不像那个人 | 上线前跑评测，上线后每月抽检 | 产品 |"
  ),
  1,
  "风险表不合格"
);

const badCopyColumn = good.replace(
  "| 句子 | 出现位置 | 画面 |\n|---|---|---|\n| 先写一句你想聊的话题 | 首页输入框占位 | S01.1 |\n| 这位智者暂时不在 | 智者 404 或下架 | 无画面 |",
  "| 句子 | 出现位置 |\n|---|---|\n| 先写一句你想聊的话题 | 首页输入框占位 |\n| 这位智者暂时不在 | 智者 404 或下架 |"
);
run("bad-copy-column.md", badCopyColumn, 1, "文案表缺列或列顺序不对");

run(
  "bad-ai-default.md",
  good.replace(/## 3\. 模型系统[\s\S]*?(?=## 4\. 数据埋点与业务指标)/, ""),
  1,
  "AI 产品缺少模型系统"
);

const nonAiNoFailure = nonAi.replace(
  "### 3.1 失败处理\n\n超时、中断、额度耗尽、供应商失败与不安全输出都在生成前拦下，保留已提交内容并给重试。\n",
  ""
);
run("bad-non-ai-failure.md", nonAiNoFailure, 1, "系统能力缺少失败处理");

run("acc-four-elements.md", good, 0, "ACC 未写四要素（过渡期）");

run(
  "data-missing.md",
  good.replace(/## 4\. 数据埋点与业务指标[\s\S]*?(?=## 5\. 风险与路线)/, ""),
  0,
  "缺少数据埋点与业务指标"
);

run(
  "data-none.md",
  good.replace(
    /## 4\. 数据埋点与业务指标[\s\S]*?(?=## 5\. 风险与路线)/,
    `## 4. 数据埋点与业务指标

本产品不采集使用数据，因为不提供账号与登录。

`
  ),
  0,
  "不采集使用数据"
);

run(
  "bad-data-none.md",
  good.replace(
    /## 4\. 数据埋点与业务指标[\s\S]*?(?=## 5\. 风险与路线)/,
    `## 4. 数据埋点与业务指标

本产品不采集使用数据。

`
  ),
  1,
  "需要说明原因"
);

run(
  "bad-business-metric.md",
  good.replace(
    "| 游客转登录率 | 游客用尽免费次数后完成登录的比例",
    "| 登录率 | 游客用尽免费次数后完成登录的比例"
  ),
  1,
  "数据埋点与业务指标不合格"
);

run(
  "bad-event-duplicate.md",
  good.replace("| `first_char` | 首个字渲染", "| `message_sent` | 首个字渲染"),
  1,
  "事件名「message_sent」重复"
);

run(
  "bad-event-sensitive.md",
  good.replace("`conversation_id`、`mode`", "`conversation_id`、`密码`"),
  1,
  "属性含敏感字段"
);

run(
  "bad-event-source.md",
  good.replace("`app_launch` |", "`app_start` |"),
  1,
  "数据来源没有对应事件"
);

const designDir = join(dir, "design");
mkdirSync(join(designDir, "screens"), { recursive: true });
writeFileSync(
  join(designDir, "screens", "s01.html"),
  "<div>先写一句你想聊的话题</div>",
  "utf8"
);

run("good-design.md", good, 0, null, ["--design", designDir]);

run(
  "bad-design.md",
  good.replace("先写一句你想聊的话题", "这句话不在设计稿里"),
  1,
  "文案表里的句子在设计稿里找不到",
  ["--design", designDir]
);

{
  const reportPrd = join(dir, "report-prd.md");
  const reportFile = join(dir, "report.md");
  writeFileSync(reportPrd, good, "utf8");
  let r = spawnSync(process.execPath, [checker, reportPrd, "--report", reportFile], {
    encoding: "utf8",
  });
  assert.strictEqual(r.status, 0, r.stdout + r.stderr);
  let report = readFileSync(reportFile, "utf8");
  assert.ok(report.includes("<!-- prd-check:begin -->"), "报告缺少开始标记");
  assert.ok(report.includes("## 2. 内容验证"), "报告缺少内容验证块");
  writeFileSync(reportFile, report + "\nMANUAL-CONTENT\n", "utf8");
  r = spawnSync(process.execPath, [checker, reportPrd, "--report", reportFile], {
    encoding: "utf8",
  });
  assert.strictEqual(r.status, 0, r.stdout + r.stderr);
  assert.ok(r.stdout.includes("验证报告结构块已更新"), r.stdout);
  report = readFileSync(reportFile, "utf8");
  assert.ok(report.includes("MANUAL-CONTENT"), "更新机械块时覆盖了人工内容");
  console.log("ok    report-preserve.md（结构块更新，人工块保留）");
}

{
  const verification = readFileSync(join(here, "..", "references", "verification.md"), "utf8");
  for (const [n, name] of semanticItems)
    assert.ok(verification.includes(name), `verification.md 缺少内容评分项 ${n}「${name}」`);
  for (const [n, link] of coherenceItems)
    assert.ok(verification.includes(link), `verification.md 缺少闭环链路 ${n}「${link}」`);
  console.log("ok    rubric.md 与 verification.md 同步");
}

rmSync(dir, { recursive: true, force: true });
console.log(`\n通过 ${okCount}  失败 ${failCount}`);
process.exit(failCount > 0 ? 1 : 0);
