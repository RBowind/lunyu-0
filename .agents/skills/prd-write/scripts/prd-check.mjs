#!/usr/bin/env node
// PRD 结构检查。零依赖。非零退出即存在 FAIL。
// 用法: node prd-check.mjs <prd.md> [--design <设计目录>] [--report <报告路径>] [--force] [--strict]
import { readFileSync, writeFileSync, readdirSync, statSync, existsSync, mkdirSync } from "node:fs";
import { join, extname, dirname } from "node:path";
import { semanticItems, coherenceItems } from "./rubric.mjs";

const REPORT_BEGIN = "<!-- prd-check:begin -->";
const REPORT_END = "<!-- prd-check:end -->";

let file = null;
let designDir = null;
let reportPath = null;
let force = false;
let strict = false;

const argv = process.argv.slice(2);
for (let i = 0; i < argv.length; i++) {
  const a = argv[i];
  if (a === "--design") designDir = argv[++i] || null;
  else if (a === "--report") reportPath = argv[++i] || null;
  else if (a === "--force") force = true;
  else if (a === "--strict") strict = true;
  else if (!a.startsWith("--")) file = a;
}

if (!file) {
  console.error("用法: node prd-check.mjs <prd.md> [--design <设计目录>] [--report <报告路径>] [--force] [--strict]");
  process.exit(2);
}

const src = readFileSync(file, "utf8");
const lines = src.split("\n").map((t, i) => ({ n: i + 1, t }));

let fails = 0;
let warns = 0;
const results = [];
const short = (s, n = 90) => (s.length > n ? s.slice(0, n) + "…" : s);
const fail = (name, hits = []) => {
  fails++;
  results.push({ level: "FAIL", name, hits });
  console.log("FAIL  " + name);
  for (const h of hits.slice(0, 10)) console.log("      " + short(h));
  if (hits.length > 10) console.log(`      …共 ${hits.length} 处`);
};
const warn = (name, hits = []) => {
  warns++;
  results.push({ level: "WARN", name, hits });
  console.log("WARN  " + name);
  for (const h of hits.slice(0, 10)) console.log("      " + short(h));
  if (hits.length > 10) console.log(`      …共 ${hits.length} 处`);
};
const ok = (name) => {
  results.push({ level: "ok", name, hits: [] });
  console.log("ok    " + name);
};

// ── 解析 ─────────────────────────────────────────────
const fmMatch = /^---\r?\n([\s\S]*?)\r?\n---\r?\n?/.exec(src);
let fm = {};
let fmEnd = 0;
if (fmMatch) {
  const fmLines = fmMatch[0].replace(/\r/g, "").split("\n");
  if (fmLines[fmLines.length - 1] === "") fmLines.pop();
  fmEnd = fmLines.length;
  for (const line of fmMatch[1].split(/\r?\n/)) {
    const m = /^([A-Za-z0-9_-]+):\s*(.*)$/.exec(line);
    if (m) fm[m[1]] = m[2].replace(/^["']|["']$/g, "").trim();
  }
}

const mode = (fm.mode || "ai").trim().toLowerCase();
const nonAi = mode === "non-ai";

const fenced = new Array(lines.length).fill(false);
{
  let inFence = false;
  for (let i = 0; i < lines.length; i++) {
    const t = lines[i].t.trim();
    if (/^```/.test(t)) {
      fenced[i] = true;
      inFence = !inFence;
      continue;
    }
    fenced[i] = inFence;
  }
}

const headings = [];
for (let i = fmEnd; i < lines.length; i++) {
  if (fenced[i]) continue;
  const m = /^(#{1,4})\s+(.*)$/.exec(lines[i].t);
  if (m) headings.push({ level: m[1].length, title: m[2].trim(), start: i + 1 });
}

const sections = headings.map((h, i) => {
  let end = lines.length;
  for (let j = i + 1; j < headings.length; j++) {
    if (headings[j].level <= h.level) {
      end = headings[j].start - 1;
      break;
    }
  }
  return { ...h, end };
});

const lineIn = (sec, n) => n >= sec.start && n <= sec.end;
const sectionText = (sec) =>
  sec ? lines.slice(sec.start - 1, sec.end).map((l) => l.t).join("\n") : "";
const cleanTitle = (title) => title.replace(/^\d+(?:\.\d+)*[.、]?\s*/, "").trim();
const cleanAppendixTitle = (title) =>
  cleanTitle(title)
    .replace(/^附录\s*([ABC])\s*[：:、.]?\s*/, "附录 $1 ")
    .replace(/\s+/g, " ")
    .trim();
const exactH2 = (title) =>
  sections.find((s) => s.level === 2 && cleanTitle(s.title) === title) || null;
const exactH3Under = (sec, title) =>
  sec
    ? sections.find(
        (s) =>
          s.level === 3 &&
          s.start > sec.start &&
          s.start <= sec.end &&
          cleanTitle(s.title) === title
      ) || null
    : null;
const findAppendix = (title) => {
  const norm = cleanAppendixTitle(title);
  return sections.find((s) => s.level === 2 && cleanAppendixTitle(s.title) === norm) || null;
};

const tables = [];
for (let i = 0; i < lines.length; i++) {
  if (fenced[i]) continue;
  const t = lines[i].t.trim();
  if (!t.startsWith("|")) continue;
  if (i > 0 && !fenced[i - 1] && lines[i - 1].t.trim().startsWith("|")) continue;
  const block = [];
  let j = i;
  while (j < lines.length && !fenced[j] && lines[j].t.trim().startsWith("|")) {
    block.push({ n: j + 1, t: lines[j].t });
    j++;
  }
  if (block.length < 2) continue;
  const cells = (s) =>
    s
      .trim()
      .replace(/^\|/, "")
      .replace(/\|$/, "")
      .split("|")
      .map((x) => x.trim());
  const header = cells(block[0].t);
  const sep = /^[\s|:-]+$/.test(block[1].t);
  const body = block.slice(sep ? 2 : 1);
  tables.push({ n: block[0].n, header, rows: body.map((b) => ({ n: b.n, cells: cells(b.t) })) });
  i = j - 1;
}

const colOfExact = (header, ...names) => {
  for (const name of names) {
    const idx = header.findIndex((h) => h.trim() === name);
    if (idx >= 0) return idx;
  }
  return -1;
};
const colOf = (header, ...names) => {
  for (const name of names) {
    const idx = header.findIndex((h) => h.trim() === name);
    if (idx >= 0) return idx;
  }
  for (const name of names) {
    const idx = header.findIndex((h) => h.includes(name));
    if (idx >= 0) return idx;
  }
  return -1;
};
const cell = (row, header, ...names) => {
  const idx = colOf(header, ...names);
  return idx >= 0 ? (row.cells[idx] || "").trim() : "";
};
const TABLE_SPECS = {
  metrics: [["指标"], ["门槛"], ["测量条件"], ["状态"]],
  personas: [["类型"], ["是谁"], ["能做什么"], ["硬限制"]],
  screens: [["屏"], ["目的"], ["状态"]],
  constraints: [["约束"], ["为什么是产品约束"], ["违反时使用者能观察到什么"]],
  evaluation: [["维度"], ["方法"], ["通过线"], ["证据"]],
  bizMetrics: [["指标"], ["定义"], ["计算方式"], ["数据来源"]],
  events: [["事件"], ["触发时机"], ["属性"], ["服务的指标"]],
  risks: [["风险"], ["触发条件"], ["影响"], ["应对", "缓解"], ["owner", "Owner", "负责"]],
  open: [["缺口"], ["不闭合的后果"], ["未定前按此执行", "默认"], ["owner", "Owner", "负责"]],
  facts: [["项"], ["值"], ["说明"]],
  copy: [["句子"], ["出现位置"], ["画面"]],
  glossary: [["术语", "概念"], ["定义"], ["禁用叫法"]],
};
const findTable = (sec, specs, afterLine = 0) => {
  if (!sec) return null;
  let best = null;
  let bestScore = 0;
  for (const t of tables) {
    if (!lineIn(sec, t.n) || t.n <= afterLine) continue;
    const score = specs.filter(
      ([primary, ...aliases]) => colOfExact(t.header, primary, ...aliases) >= 0
    ).length;
    if (score > bestScore) {
      best = t;
      bestScore = score;
    }
  }
  return best;
};
const tableColumnHits = (t, specs, label) => {
  const hits = [];
  let prev = -1;
  for (const [primary, ...aliases] of specs) {
    const idx = colOfExact(t.header, primary, ...aliases);
    if (idx < 0) hits.push(`第 ${t.n} 行 ${label} 缺少列「${primary}」`);
    else {
      if (idx <= prev)
        hits.push(
          `第 ${t.n} 行 ${label} 列顺序应为 ${specs.map(([name]) => name).join(" / ")}`
        );
      prev = idx;
    }
  }
  return hits;
};
const accDefsIn = (text) =>
  [...text.matchAll(/^\s*(?:[-*]\s*|\|\s*)?(ACC-\d{4})\b/gm)].map((m) => m[1]);
const uniq = (arr) => [...new Set(arr)];
const bodyText = lines.slice(fmEnd).map((l) => l.t).join("\n");

const sec1 = exactH2("摘要");
const sec2 = exactH2("体验与功能");
const sec3 = nonAi ? exactH2("系统能力") : exactH2("模型系统");
const dataSec = exactH2("数据埋点与业务指标");
const secRisk = exactH2("风险与路线");
const storySec = exactH3Under(sec2, "用户故事与验收");
const openSec = exactH3Under(secRisk, "未闭合项");
const openText = sectionText(openSec);
const appendixA = findAppendix("附录 A 口径");
const appendixB = findAppendix("附录 B 文案");
const appendixC = findAppendix("附录 C 概念与术语");
const normText = (s) => s.replace(/[\s「」《》()（）{}【】：:，,。.、；;]/g, "");
const mentionsOpen = (name) => {
  if (!name) return false;
  const clean = normText(name);
  if (!clean) return false;
  const openClean = normText(openText);
  return openClean.includes(clean) || (clean.length > 6 && openClean.includes(clean.slice(0, 6)));
};

// ── 0 frontmatter ────────────────────────────────────
{
  const required = ["title", "status", "updated", "summary"];
  const missing = required.filter((k) => !fm[k]);
  if (missing.length) fail("frontmatter 缺少字段", missing);
  else ok("frontmatter 必填字段齐全");
  const statuses = new Set(["draft", "review", "approved", "active", "archived"]);
  if (fm.status && !statuses.has(fm.status.trim().toLowerCase()))
    fail("frontmatter status 不在约定值内", [
      `${fm.status}；用 draft / review / approved / active / archived`,
    ]);
  if (fm.mode && mode !== "ai" && !nonAi)
    fail("frontmatter mode 不在约定值内", [`${fm.mode}；用 ai 或 non-ai`]);
  if (fm.title && !/产品需求\s*$/.test(fm.title))
    warn("frontmatter title 不是「产品名 + 产品需求」", [fm.title]);
  if (fm.updated && !/^\d{4}-\d{2}-\d{2}$/.test(fm.updated))
    warn("frontmatter updated 不是 YYYY-MM-DD", [fm.updated]);
  else if (fm.updated) {
    const [, y, m, d] = /^(\d{4})-(\d{2})-(\d{2})$/.exec(fm.updated);
    const date = new Date(Date.UTC(Number(y), Number(m) - 1, Number(d)));
    if (
      date.getUTCFullYear() !== Number(y) ||
      date.getUTCMonth() !== Number(m) - 1 ||
      date.getUTCDate() !== Number(d)
    )
      warn("frontmatter updated 不是有效日期", [fm.updated]);
  }
  if (fm.summary && fm.summary.length > 160)
    warn("frontmatter summary 超过 160 字", [`${fm.summary.length} 字`]);
}

// ── 1 五段结构与小节清单 ─────────────────────────────
{
  const h2 = sections.filter((s) => s.level === 2);
  const requiredH2 = [
    ["摘要", sec1],
    ["体验与功能", sec2],
    [nonAi ? "系统能力" : "模型系统", sec3],
    ["风险与路线", secRisk],
  ];
  const missing = requiredH2.filter(([, s]) => !s).map(([n]) => n);
  if (missing.length)
    fail(
      "核心四段结构缺少或标题不符",
      missing.map(
        (n) => `缺少 H2「${n}」；现有：${h2.map((s) => `「${s.title}」`).join("、")}`
      )
    );
  else {
    const starts = [sec1, sec2, sec3, dataSec, secRisk]
      .filter(Boolean)
      .map((s) => s.start);
    if (!starts.every((v, i) => i === 0 || v > starts[i - 1]))
      fail("五段顺序不对", starts.map((n, i) => `第 ${i + 1} 段起于第 ${n} 行`));
    else ok(dataSec ? "五段结构齐全且顺序正确" : "核心四段结构齐全且顺序正确");
  }
  if (!dataSec)
    warn("缺少数据埋点与业务指标（过渡期）", [
      "新增 H2「数据埋点与业务指标」，写业务指标表与埋点事件表",
    ]);

  const h2Counts = new Map();
  for (const s of h2) {
    const key = cleanAppendixTitle(s.title);
    h2Counts.set(key, (h2Counts.get(key) || 0) + 1);
  }
  const dupH2 = [...h2Counts.entries()].filter(([, c]) => c > 1).map(([k]) => k);
  if (dupH2.length) fail("H2 标题重复", dupH2);

  const allowedAppendix = new Set(["附录 A 口径", "附录 B 文案", "附录 C 概念与术语"]);
  const appendixH2 = h2.filter((s) => cleanTitle(s.title).startsWith("附录"));
  for (const s of appendixH2) {
    const norm = cleanAppendixTitle(s.title);
    if (!allowedAppendix.has(norm))
      fail("附录标题不在约定内", [
        `第 ${s.start} 行「${s.title}」；只允许 附录 A 口径 / 附录 B 文案 / 附录 C 概念与术语`,
      ]);
  }
  const appendixOrder = appendixH2
    .map((s) => ({ s, m: /^附录\s*([ABC])\b/.exec(cleanAppendixTitle(s.title)) }))
    .filter((x) => x.m)
    .map((x) => ({ s: x.s, letter: x.m[1] }));
  const letters = appendixOrder.map((x) => x.letter).join("");
  if (letters && !/^A?B?C?$/.test(letters))
    fail(
      "附录顺序不对",
      appendixOrder.map((x) => `第 ${x.s.start} 行「${x.s.title}」`)
    );

  const knownH2Starts = new Set(
    [sec1, sec2, sec3, dataSec, secRisk, ...appendixH2]
      .filter(Boolean)
      .map((s) => s.start)
  );
  const extraH2 = h2.filter((s) => !knownH2Starts.has(s.start));
  if (extraH2.length)
    fail(
      "主文档出现五段与附录之外的 H2",
      extraH2.map((s) => `第 ${s.start} 行「${s.title}」移到附录或删除`)
    );

  const techSec = h2.find((s) => /技术规格|技术设计/.test(s.title));
  if (techSec)
    fail("PRD 不应包含技术规格", [
      `第 ${techSec.start} 行「${techSec.title}」移到 tech design`,
    ]);

  const noDataSection = Boolean(
    dataSec && /不采集使用数据/.test(sectionText(dataSec))
  );
  const requiredH3 = [
    [sec2, ["使用者", "屏与状态", "用户故事与验收", "非目标", "产品约束"], "体验与功能"],
    [
      sec3,
      nonAi ? ["失败处理"] : ["生成流程", "人格与上下文", "评测策略", "失败处理"],
      nonAi ? "系统能力" : "模型系统",
    ],
    ...(noDataSection ? [] : [[dataSec, ["业务指标", "埋点事件"], "数据埋点与业务指标"]]),
    [secRisk, ["阶段", "风险", "未闭合项"], "风险与路线"],
  ];
  const allowedH3Starts = new Set();
  for (const [sec, titles, label] of requiredH3) {
    if (!sec) continue;
    const found = titles.map((title) => ({ title, s: exactH3Under(sec, title) }));
    for (const x of found) if (x.s) allowedH3Starts.add(x.s.start);
    const missingH3 = found.filter((x) => !x.s).map((x) => x.title);
    if (missingH3.length)
      fail(`${label}缺少必备小节`, missingH3.map((t) => `缺少 H3「${t}」`));
    const starts = found.filter((x) => x.s).map((x) => x.s.start);
    if (starts.length > 1 && !starts.every((v, i) => i === 0 || v > starts[i - 1]))
      fail(
        `${label}小节顺序不对`,
        found.filter((x) => x.s).map((x) => `第 ${x.s.start} 行「${x.s.title}」`)
      );
  }

  const h3Stories = sec2
    ? sections.filter(
        (s) =>
          s.level === 3 &&
          s.start > sec2.start &&
          s.start <= sec2.end &&
          /^故事\s*\d+/.test(cleanTitle(s.title))
      )
    : [];
  if (h3Stories.length)
    fail("故事标题用 H4", h3Stories.map((s) => `第 ${s.start} 行「${s.title}」`));

  const strayH3 = sections.filter(
    (s) =>
      s.level === 3 &&
      !sections.some(
        (p) => p.level === 2 && s.start > p.start && s.start <= p.end
      )
  );
  if (strayH3.length)
    fail("H3 不在任何 H2 下", strayH3.map((s) => `第 ${s.start} 行「${s.title}」`));

  const extraH3 = sections.filter(
    (s) =>
      s.level === 3 &&
      [sec1, sec2, sec3, dataSec, secRisk].some(
        (sec) => sec && s.start > sec.start && s.start <= sec.end
      ) &&
      !allowedH3Starts.has(s.start) &&
      !h3Stories.includes(s)
  );
  if (extraH3.length)
    warn(
      "五段内出现约定之外的 H3",
      extraH3.map((s) => `第 ${s.start} 行「${s.title}」确认是否应并入必备小节`)
    );

  const h1 = sections.filter((s) => s.level === 1);
  if (!h1.length) warn("缺少 H1 标题", ["在 frontmatter 后写一行 H1"]);
  else if (h1.length > 1) fail("多个 H1 标题", h1.map((s) => `第 ${s.start} 行「${s.title}」`));

  if (sec1) {
    const text = sectionText(sec1);
    if (!/^\s*\*\*问题\*\*\s*[：:]/m.test(text)) fail("摘要缺少「**问题**：」标签");
    if (!/^\s*\*\*目标\*\*\s*[：:]/m.test(text)) fail("摘要缺少「**目标**：」标签");
    if (!/^\s*\*\*解法\*\*\s*[：:]/m.test(text)) fail("摘要缺少「**解法**：」标签");
    if (!/^\s*\*\*成功指标\*\*\s*[：:]?/m.test(text))
      fail("摘要缺少「**成功指标**：」标签");
  }
}

// ── 2 摘要 ───────────────────────────────────────────
const successMetrics = [];
if (sec1) {
  const text = sectionText(sec1);
  const problemBlock = text.match(/\*\*问题\*\*[：:]\s*([\s\S]*?)(?=\n\*\*|\n#{2,4}\s|$)/);
  if (problemBlock && problemBlock[1].trim().length > 300)
    warn("摘要问题超过 300 字", [`${problemBlock[1].trim().length} 字`]);
  const solutionBlock = text.match(/\*\*解法\*\*[：:]\s*([\s\S]*?)(?=\n\*\*|\n#{2,4}\s|$)/);
  if (solutionBlock && solutionBlock[1].trim().length > 300)
    warn("摘要解法超过 300 字", [`${solutionBlock[1].trim().length} 字`]);

  const metricLabel = lines.find(
    (l) => lineIn(sec1, l.n) && /^\s*\*\*成功指标\*\*/.test(l.t)
  );
  const mt = metricLabel
    ? findTable(sec1, TABLE_SPECS.metrics, metricLabel.n)
    : null;
  if (!mt) fail("摘要缺少成功指标表（指标 / 门槛 / 测量条件 / 状态）");
  else {
    const colBad = tableColumnHits(mt, TABLE_SPECS.metrics, "成功指标表");
    if (colBad.length) fail("成功指标表缺列或列顺序不对", colBad);
    else {
    for (const r of mt.rows) {
      const name = cell(r, mt.header, "指标");
      if (name) successMetrics.push(name);
    }
    if (mt.rows.length < 3) warn("成功指标少于 3 条", [`${mt.rows.length} 条`]);
    if (mt.rows.length > 5) warn("成功指标多于 5 条", [`${mt.rows.length} 条`]);
    const bad = [];
    const tbd = [];
    const tbdNonProduct = [];
    for (const r of mt.rows) {
      const metric = cell(r, mt.header, "指标");
      const gate = cell(r, mt.header, "门槛");
      const measure = cell(r, mt.header, "测量条件");
      const status = cell(r, mt.header, "状态");
      if (!metric) bad.push(`第 ${r.n} 行指标为空`);
      if (!gate) bad.push(`第 ${r.n} 行门槛为空`);
      if (!measure) bad.push(`第 ${r.n} 行测量条件为空`);
      if (measure && measure.length < 8) bad.push(`第 ${r.n} 行测量条件过短：${measure}`);
      if (gate && /待定|TBD/i.test(gate)) {
        tbd.push(`第 ${r.n} 行「${metric}」门槛待定`);
        if (!/率|转化|留存|轮次|收入|成本|活跃|付费/.test(metric))
          tbdNonProduct.push(`第 ${r.n} 行「${metric}」是体验指标`);
        if (!mentionsOpen(metric)) bad.push(`第 ${r.n} 行「${metric}」待定，未闭合项没有对应行`);
      } else if (gate && !/[≤≥<>=\d]|通过|不通过|是|否|支持|不支持|有|无/.test(gate)) {
        bad.push(`第 ${r.n} 行门槛不是数字或二元条件：${gate}`);
      }
      if (status && !/已定|待定|验证中|通过|不通过/.test(status))
        warn("指标状态不在约定词内", [`第 ${r.n} 行「${status}」`]);
    }
    if (bad.length) fail("成功指标不合格", bad);
    else ok(`成功指标 ${mt.rows.length} 条门槛与测量条件齐全`);
    if (tbd.length) warn("成功指标有未定值（已登记可接受）", tbd);
    if (tbdNonProduct.length) warn("非产品指标标待定", tbdNonProduct);
    const names = mt.rows.map((r) => cell(r, mt.header, "指标")).join(" ");
    if (!/率|转化|留存|轮次|收入|成本|活跃|付费/.test(names))
      warn("成功指标缺少产品指标", ["至少加一条转化、留存或收入类指标"]);
    if (!/时延|延迟|秒|fps|首屏|启动|可交互|完成/.test(names))
      warn("成功指标缺少体验指标", ["至少加一条时延、启动或完成率指标"]);
    }
  }
}

// ── 3 使用者 ─────────────────────────────────────────
if (sec2) {
  const personaSec = exactH3Under(sec2, "使用者");
  const pt = findTable(personaSec, TABLE_SPECS.personas);
  if (!pt) fail("体验与功能缺少使用者表（类型 / 是谁 / 能做什么 / 硬限制）");
  else {
    const colBad = tableColumnHits(pt, TABLE_SPECS.personas, "使用者表");
    if (colBad.length) fail("使用者表缺列或列顺序不对", colBad);
    else {
      if (pt.rows.length < 2) warn("使用者少于两类", [`${pt.rows.length} 类`]);
      const bad = [];
      for (const r of pt.rows) {
        const type = cell(r, pt.header, "类型");
        const who = cell(r, pt.header, "是谁");
        const can = cell(r, pt.header, "能做什么");
        const limit = cell(r, pt.header, "硬限制");
        if (!type) bad.push(`第 ${r.n} 行使用者类型为空`);
        if (!who) bad.push(`第 ${r.n} 行「${type}」是谁为空`);
        if (!can) bad.push(`第 ${r.n} 行「${type}」能做什么为空`);
        if (!limit) bad.push(`第 ${r.n} 行「${type}」硬限制为空`);
        else if (/^[—\-–]$/.test(limit)) bad.push(`第 ${r.n} 行「${type}」硬限制为空`);
      }
      if (bad.length) fail("使用者表不合格", bad);
      else ok(`使用者 ${pt.rows.length} 类，硬限制齐全`);
    }
  }
}

// ── 4 屏与状态 ───────────────────────────────────────
let screenTable = null;
if (sec2) {
  const screenSec = exactH3Under(sec2, "屏与状态");
  screenTable = findTable(screenSec, TABLE_SPECS.screens);
  if (!screenTable) fail("体验与功能缺少屏与状态表（屏 / 目的 / 状态）");
  else {
    const colBad = tableColumnHits(screenTable, TABLE_SPECS.screens, "屏与状态表");
    if (colBad.length) fail("屏与状态表缺列或列顺序不对", colBad);
    else {
      const bad = [];
      for (const r of screenTable.rows) {
        const screen = cell(r, screenTable.header, "屏");
        const purpose = cell(r, screenTable.header, "目的");
        const states = cell(r, screenTable.header, "状态");
        if (!screen) bad.push(`第 ${r.n} 行屏名为空`);
        if (!purpose) bad.push(`第 ${r.n} 行「${screen}」目的为空`);
        if (!states) bad.push(`第 ${r.n} 行「${screen}」状态为空`);
      }
      if (bad.length) fail("屏与状态表不合格", bad);
      else ok(`屏与状态表 ${screenTable.rows.length} 屏齐全`);
    }
  }
}

// ── 5 用户故事 ───────────────────────────────────────
const storyAccs = new Map();
const accElementHits = [];
if (sec2) {
  const nearStoryHeading = sections.find(
    (s) =>
      s.level === 3 &&
      s.start > sec2.start &&
      s.start <= sec2.end &&
      /使用者故事|用户故事|故事与验收/.test(s.title) &&
      cleanTitle(s.title) !== "用户故事与验收"
  );
  if (nearStoryHeading)
    fail("章节名应为「用户故事与验收」", [
      `第 ${nearStoryHeading.start} 行「${nearStoryHeading.title}」`,
    ]);
  if (!storySec) fail("体验与功能缺少「用户故事与验收」小节");

  const stories = storySec
    ? sections.filter(
        (s) =>
          s.level === 4 &&
          s.start > storySec.start &&
          s.start <= storySec.end &&
          /^故事\s*\d+/.test(cleanTitle(s.title))
      )
    : [];
  if (!stories.length) fail("体验与功能缺少用户故事");
  else {
    const bad = [];
    if (stories.length < 3) bad.push(`只有 ${stories.length} 条，至少三条`);
    for (const s of stories) {
      const text = sectionText(s);
      if (!/作为/.test(text) || !/我想|我要/.test(text) || !/以便|为了/.test(text))
        bad.push(`第 ${s.start} 行「${s.title}」缺角色、目标或收益`);
      const rawAccs = accDefsIn(text);
      const accs = uniq(rawAccs);
      if (!accs.length) bad.push(`第 ${s.start} 行「${s.title}」没有 ACC 编号`);
      else if (accs.length < 2) warn("故事只有一条验收", [`第 ${s.start} 行「${s.title}」`]);
      if (rawAccs.length !== accs.length)
        bad.push(`第 ${s.start} 行「${s.title}」ACC 编号重复`);
      for (const id of accs) {
        if (storyAccs.has(id))
          bad.push(`第 ${s.start} 行 ${id} 重复（首次在第 ${storyAccs.get(id)} 行）`);
        else storyAccs.set(id, s.start);
      }
      if (/^故事\s*\d+\s*$/.test(cleanTitle(s.title)))
        warn("故事标题只有编号", [`第 ${s.start} 行「${s.title}」补一个目标`]);

      for (const { n, t } of lines) {
        if (n < s.start || n > s.end || fenced[n - 1]) continue;
        const m = /^\s*(?:[-*]\s*|\|\s*)?(ACC-\d{4})\b/.exec(t);
        if (!m) continue;
        const block = [];
        for (let j = n; j <= Math.min(s.end, n + 4); j++) {
          const textLine = lines[j - 1].t.trim();
          if (
            j > n &&
            (/^#{1,4}\s/.test(textLine) ||
              /^\s*(?:[-*]\s*|\|\s*)?ACC-\d{4}\b/.test(textLine))
          )
            break;
          if (textLine) block.push(textLine);
        }
        const joined = block.join("\n");
        const missing = [
          ["前置", /前置/],
          ["操作", /操作/],
          ["观察点", /观察点|观察/],
          ["期望值", /期望值|期望/],
        ]
          .filter(([, re]) => !re.test(joined))
          .map(([label]) => label);
        if (missing.length)
          accElementHits.push(`第 ${n} 行 ${m[1]} 缺 ${missing.join("、")}`);
      }
    }
    const storyRanges = stories.map((s) => [s.start, s.end]);
    const outsideAccs = [];
    for (const { n, t } of lines) {
      if (fenced[n - 1]) continue;
      const m = /^\s*(?:[-*]\s*|\|\s*)?(ACC-\d{4})\b/.exec(t);
      if (!m) continue;
      if (!storyRanges.some(([a, b]) => n >= a && n <= b))
        outsideAccs.push(`第 ${n} 行 ${m[1]}`);
    }
    if (outsideAccs.length) bad.push(`ACC 不在故事小节内：${outsideAccs.join("、")}`);
    if (bad.length) fail("用户故事不合格", bad);
    else ok(`用户故事 ${stories.length} 条，角色/目标/收益标记与 ACC 齐全`);
  }
}
if (accElementHits.length) warn("ACC 未写四要素（过渡期）", accElementHits);

// ── 6 非目标 ─────────────────────────────────────────
if (sec2) {
  const nonGoalSec = exactH3Under(sec2, "非目标");
  if (!nonGoalSec) fail("体验与功能缺少非目标");
  else {
    const bullets = lines
      .slice(nonGoalSec.start - 1, nonGoalSec.end)
      .filter((l) => /^\s*[-*]\s+/.test(l.t))
      .map((l) => ({ n: l.n, t: l.t.replace(/^\s*[-*]\s+/, "") }));
    if (bullets.length < 2) fail("非目标少于两条", [`${bullets.length} 条`]);
    const bad = [];
    for (const b of bullets) {
      if (!/因为|理由/.test(b.t)) bad.push(`第 ${b.n} 行没有「现在不做是因为」`);
      else if (/没时间|时间不够|优先级低|资源不足/.test(b.t) && !/因为.{8,}/.test(b.t))
        warn("非目标理由过于笼统", [`第 ${b.n} 行 ${b.t.slice(0, 40)}`]);
    }
    if (bad.length) fail("非目标缺少理由", bad);
    else ok(`非目标 ${bullets.length} 条，均有理由`);
  }
}

// ── 7 模型系统 ───────────────────────────────────────
{
  if (!nonAi && !sec3)
    fail("AI 产品缺少模型系统", ["mode 默认是 ai；非 AI 产品写 mode: non-ai 并用「系统能力」"]);
  if (nonAi && !sec3) fail("非 AI 产品缺少系统能力");
  if (sec3) {
    const text = sectionText(sec3);
    if (nonAi) {
      const bad = [];
      if (!/不涉及|不包含|无需|没有模型|非\s*AI/i.test(text))
        bad.push("缺少「为什么不涉及模型评测」的说明");
      if (bad.length) fail("系统能力说明不合格", bad);
      else ok("非 AI 产品已说明系统能力边界");
      const failureSec = exactH3Under(sec3, "失败处理");
      if (!failureSec) fail("系统能力缺少失败处理");
      else if (!/失败|异常|错误/.test(sectionText(failureSec)))
        warn("系统能力失败处理没有写失败行为");
    } else {
      const missing = ["生成流程", "人格与上下文", "评测策略", "失败处理"].filter(
        (title) => !exactH3Under(sec3, title)
      );
      if (missing.length)
        fail("模型系统缺少必备小节", missing.map((title) => `缺少 H3「${title}」`));
      else ok("模型系统含生成流程、评测、失败处理");

      const evalSec = exactH3Under(sec3, "评测策略");
      const et = findTable(evalSec, TABLE_SPECS.evaluation);
      if (!et) fail("模型系统缺少评测表（维度 / 方法 / 通过线 / 证据）");
      else {
        const colBad = tableColumnHits(et, TABLE_SPECS.evaluation, "评测表");
        if (colBad.length) fail("评测表缺列或列顺序不对", colBad);
        else {
        const ebad = [];
        if (et.rows.length < 3) ebad.push(`只有 ${et.rows.length} 条，至少三条`);
        const dims = [];
        for (const r of et.rows) {
          const dim = cell(r, et.header, "维度");
          const method = cell(r, et.header, "方法");
          const gate = cell(r, et.header, "通过线");
          const evidence = cell(r, et.header, "证据");
          dims.push(dim);
          if (!dim) ebad.push(`第 ${r.n} 行维度为空`);
          if (!method) ebad.push(`第 ${r.n} 行方法为空`);
          if (!gate) ebad.push(`第 ${r.n} 行通过线为空`);
          if (!evidence) ebad.push(`第 ${r.n} 行证据为空`);
          if (gate && /暂定|待定|TBD/i.test(gate) && !mentionsOpen(dim))
            ebad.push(`第 ${r.n} 行「${dim}」通过线未定，未闭合项没有对应行`);
          if (gate && !/暂定|待定|TBD/i.test(gate) && !/[≤≥<>=\d]|通过|不通过|是|否/.test(gate))
            ebad.push(`第 ${r.n} 行通过线不是数字或二元条件：${gate}`);
          if (evidence && /待定|TBD/i.test(evidence))
            ebad.push(`第 ${r.n} 行证据待定：${evidence}`);
        }
        if (!/人格|史实|准确|质量|接话|一致/.test(dims.join(" ")))
          ebad.push("缺少质量维度（人格、史实或接话）");
        if (!/时延|延迟|首字|响应|速度/.test(dims.join(" ")))
          ebad.push("缺少时延维度（首字或端到端）");
        if (!/成本|费用|账单|价格/.test(dims.join(" ")))
          ebad.push("缺少成本维度（单条成本或账单）");
        if (ebad.length) fail("评测策略不合格", ebad);
        else ok(`评测策略 ${et.rows.length} 条，维度、方法、通过线、证据齐全`);
        }
      }

      const failureSec = exactH3Under(sec3, "失败处理");
      const failureText = failureSec ? sectionText(failureSec) : text;
      const failureCategories = [
        ["超时", ["超时"]],
        ["中断", ["中断", "断流"]],
        ["额度", ["额度"]],
        ["供应商", ["供应商"]],
        ["不安全输出", ["不安全", "违规输出", "有害输出"]],
      ];
      const missingFailure = failureCategories
        .filter(([, keys]) => !keys.some((k) => failureText.includes(k)))
        .map(([name]) => name);
      if (missingFailure.length)
        fail("失败处理覆盖不足", [`缺 ${missingFailure.join("、")}`]);

      if (!/人格|智者|角色/.test(text) || !/配置|字段/.test(text))
        warn("人格配置未写清字段或 owner");
    }
  }
}

// ── 8 产品约束与技术边界 ─────────────────────────────
if (sec2) {
  const constraintSec = exactH3Under(sec2, "产品约束");
  const ct = findTable(constraintSec, TABLE_SPECS.constraints);
  if (!ct) fail("体验与功能缺少产品约束表（约束 / 为什么是产品约束 / 违反时使用者能观察到什么）");
  else {
    const colBad = tableColumnHits(ct, TABLE_SPECS.constraints, "产品约束表");
    if (colBad.length) fail("产品约束表缺列或列顺序不对", colBad);
    else {
      const cbad = [];
      for (const r of ct.rows) {
        const rule = cell(r, ct.header, "约束");
        const why = cell(r, ct.header, "为什么是产品约束");
        const observable = cell(r, ct.header, "违反时使用者能观察到什么");
        if (!rule) cbad.push(`第 ${r.n} 行约束为空`);
        if (!why) cbad.push(`第 ${r.n} 行「${rule}」缺少为什么是产品约束`);
        if (!observable) cbad.push(`第 ${r.n} 行「${rule}」缺少可观察后果`);
        else if (/^[—\-–]$/.test(observable)) cbad.push(`第 ${r.n} 行「${rule}」可观察后果为空`);
      }
      if (cbad.length) fail("产品约束表不合格", cbad);
      else ok(`产品约束 ${ct.rows.length} 条，均可观察`);
    }
  }
}

// ── 8.1 数据埋点与业务指标 ───────────────────────────
if (dataSec) {
  const text = sectionText(dataSec);
  if (/不采集使用数据/.test(text)) {
    const after = text.slice(text.indexOf("不采集使用数据") + "不采集使用数据".length).trim();
    if (after.length < 8) fail("不采集使用数据需要说明原因");
    else ok("数据埋点与业务指标：声明不采集使用数据并说明原因");
  } else {
    const bizSec = exactH3Under(dataSec, "业务指标");
    const evtSec = exactH3Under(dataSec, "埋点事件");
    const bt = findTable(bizSec, TABLE_SPECS.bizMetrics);
    const et = findTable(evtSec, TABLE_SPECS.events);
    if (!bt)
      fail("数据埋点与业务指标缺少业务指标表", [
        "必备列：指标 / 定义 / 计算方式 / 数据来源",
      ]);
    if (!et)
      fail("数据埋点与业务指标缺少埋点事件表", [
        "必备列：事件 / 触发时机 / 属性 / 服务的指标",
      ]);
    if (bt && et) {
      const colBadB = tableColumnHits(bt, TABLE_SPECS.bizMetrics, "业务指标表");
      const colBadE = tableColumnHits(et, TABLE_SPECS.events, "埋点事件表");
      if (colBadB.length) fail("业务指标表缺列或列顺序不对", colBadB);
      if (colBadE.length) fail("埋点事件表缺列或列顺序不对", colBadE);
      if (!colBadB.length && !colBadE.length) {
        const bad = [];
        const norm = (s) => s.replace(/[`\s]/g, "");
        const events = [];
        const eventNames = new Set();
        for (const r of et.rows) {
          const raw = cell(r, et.header, "事件");
          const name = raw.replace(/`/g, "").trim();
          const trigger = cell(r, et.header, "触发时机");
          const props = cell(r, et.header, "属性");
          const serves = cell(r, et.header, "服务的指标");
          const targets = serves
            .split(/[、,，/]/)
            .map((x) => norm(x))
            .filter(Boolean);
          if (!name) bad.push(`第 ${r.n} 行事件名为空`);
          if (!trigger) bad.push(`第 ${r.n} 行「${name}」触发时机为空`);
          if (!props) bad.push(`第 ${r.n} 行「${name}」属性为空`);
          if (!serves) bad.push(`第 ${r.n} 行「${name}」没有服务的指标`);
          if (name && !/^[a-z][a-z0-9_]*$/.test(name))
            bad.push(`第 ${r.n} 行事件名「${name}」不是 snake_case`);
          if (name && eventNames.has(name))
            bad.push(`第 ${r.n} 行事件名「${name}」重复`);
          if (name) eventNames.add(name);
          if (
            /令牌|密码|身份证|银行卡|信用卡|手机号|完整输入|auth_token|access_token|refresh_token|password/i.test(
              props
            )
          )
            bad.push(`第 ${r.n} 行「${name}」属性含敏感字段`);
          events.push({ n: r.n, name, serves, targets });
        }
        if (et.rows.length < 1) bad.push("埋点事件表没有数据行");

        const biz = [];
        const bizNames = new Set();
        for (const r of bt.rows) {
          const name = cell(r, bt.header, "指标");
          const definition = cell(r, bt.header, "定义");
          const formula = cell(r, bt.header, "计算方式");
          const source = cell(r, bt.header, "数据来源");
          if (!name) bad.push(`第 ${r.n} 行业务指标名为空`);
          if (!definition) bad.push(`第 ${r.n} 行「${name}」定义为空`);
          if (!formula) bad.push(`第 ${r.n} 行「${name}」计算方式为空`);
          if (!source) bad.push(`第 ${r.n} 行「${name}」数据来源为空`);
          if (name && bizNames.has(norm(name)))
            bad.push(`第 ${r.n} 行业务指标「${name}」重复`);
          if (name) bizNames.add(norm(name));
          biz.push({ n: r.n, name, source });
        }
        if (bt.rows.length < 1) bad.push("业务指标表没有数据行");

        for (const s of successMetrics) {
          if (!bizNames.has(norm(s)))
            bad.push(`成功指标「${s}」在业务指标表没有对应行`);
        }
        for (const b of biz) {
          const hits = (b.source.match(/[A-Za-z][A-Za-z0-9_]*/g) || []).filter((x) =>
            eventNames.has(x)
          );
          if (b.source && !hits.length)
            bad.push(`第 ${b.n} 行「${b.name}」的数据来源没有对应事件`);
        }
        for (const e of events) {
          if (e.targets.length && !e.targets.some((x) => bizNames.has(x)))
            bad.push(`第 ${e.n} 行「${e.name}」服务的指标不在业务指标表`);
        }
        for (const b of biz) {
          if (
            b.name &&
            !events.some((e) => e.targets.includes(norm(b.name)))
          )
            bad.push(`第 ${b.n} 行「${b.name}」没有埋点事件支撑`);
        }
        if (bad.length) fail("数据埋点与业务指标不合格", bad);
        else
          ok(
            `业务指标 ${bt.rows.length} 条、埋点事件 ${et.rows.length} 条，来源与指标对应`
          );
      }
    }
  }
}

{
  const techSubs = sections.filter(
    (s) => s.level === 3 && /架构|集成点|数据与保留|安全与隐私/.test(s.title)
  );
  if (techSubs.length)
    fail(
      "PRD 出现技术小节",
      techSubs.map((s) => `第 ${s.start} 行「${s.title}」移到 tech design`)
    );

  const banned = [
    [/\.(?:ts|tsx|js|jsx|mjs|cjs|json|ya?ml|sql|py|go|rs|java|kt|swift)\b/, "文件路径"],
    [/\b(SELECT|INSERT\s+INTO|UPDATE\s+\w+\s+SET|CREATE\s+TABLE)\b/i, "SQL"],
    [/\b(localhost|127\.0\.0\.1|0\.0\.0\.0):\d+/, "端口"],
    [/`[A-Za-z_][A-Za-z0-9_]*\(\)`/, "函数调用"],
  ];
  const hits = [];
  for (const { n, t } of lines) {
    if (fenced[n - 1]) continue;
    for (const [re, why] of banned) {
      if (re.test(t)) hits.push(`第 ${n} 行（${why}）${t.trim().slice(0, 60)}`);
    }
  }
  if (hits.length) fail("实现方案混入 PRD", hits);
  else ok("没有文件路径、SQL、端口、函数调用");
}

// ── 9 风险与路线 ─────────────────────────────────────
if (!secRisk) fail("缺少风险与路线");
else {
  const phaseSec = exactH3Under(secRisk, "阶段");
  if (!phaseSec) fail("风险与路线缺少阶段");
  else {
    const phaseText = sectionText(phaseSec);
    const phaseRows = tables.filter((t) => lineIn(phaseSec, t.n)).reduce((a, t) => a + t.rows.length, 0);
    const phaseBullets = lines
      .slice(phaseSec.start - 1, phaseSec.end)
      .filter((l) => /^\s*[-*]\s+/.test(l.t)).length;
    if (phaseRows + phaseBullets < 2) warn("阶段少于两段", [`${phaseRows + phaseBullets} 段`]);
    else ok(`阶段 ${phaseRows + phaseBullets} 段`);
    if (/v\d+\.\d+/i.test(phaseText) && !/建议|来源|推定/.test(phaseText))
      warn("阶段出现来源没有的版本号", ["标「建议」并写理由，或删掉"]);
  }

  const riskSec = exactH3Under(secRisk, "风险");
  const rt = findTable(riskSec, TABLE_SPECS.risks);
  if (!rt) fail("风险表缺少必备列（风险 / 触发条件 / 影响 / 应对 / owner）");
  else {
    const colBad = tableColumnHits(rt, TABLE_SPECS.risks, "风险表");
    if (colBad.length) fail("风险表缺列或列顺序不对", colBad);
    else {
      if (rt.rows.length < 3) warn("风险少于 3 条", [`${rt.rows.length} 条`]);
      const rbad = [];
      for (const r of rt.rows) {
        const risk = cell(r, rt.header, "风险");
        const trigger = cell(r, rt.header, "触发条件");
        const impact = cell(r, rt.header, "影响");
        if (!risk) rbad.push(`第 ${r.n} 行风险为空`);
        if (!trigger) rbad.push(`第 ${r.n} 行「${risk}」触发条件为空`);
        else if (trigger === risk) rbad.push(`第 ${r.n} 行「${risk}」触发条件只是重复风险名`);
        if (!impact) rbad.push(`第 ${r.n} 行「${risk}」影响为空`);
      }
      if (rbad.length) fail("风险表不合格", rbad);
      else ok(`风险 ${rt.rows.length} 条，触发条件与影响齐全`);
      const obad = rt.rows
        .filter((r) => /^(—|-|待定|TBD|todo)$/i.test(cell(r, rt.header, "owner", "Owner", "负责")))
        .map((r) => `第 ${r.n} 行风险 owner 为空或待定`);
      if (obad.length) fail("风险没有 owner", obad);
    }
  }

  const ot = findTable(openSec, TABLE_SPECS.open);
  if (!ot) fail("未闭合项缺少必备列（缺口 / 不闭合的后果 / 未定前按此执行 / owner）");
  else {
    const colBad = tableColumnHits(ot, TABLE_SPECS.open, "未闭合项表");
    if (colBad.length) fail("未闭合项表缺列或列顺序不对", colBad);
    else {
      const obad = [];
      for (const r of ot.rows) {
        const gap = cell(r, ot.header, "缺口");
        const consequence = cell(r, ot.header, "不闭合的后果");
        const fallback = cell(r, ot.header, "未定前按此执行", "默认");
        const owner = cell(r, ot.header, "owner", "Owner", "负责");
        if (!gap) obad.push(`第 ${r.n} 行缺口为空`);
        if (!consequence) obad.push(`第 ${r.n} 行「${gap}」不闭合的后果为空`);
        if (!fallback) obad.push(`第 ${r.n} 行「${gap}」未定前按此执行为空`);
        if (!owner || /^(—|-|待定|TBD|todo)$/i.test(owner))
          obad.push(`第 ${r.n} 行「${gap}」owner 为空或待定`);
      }
      if (obad.length) fail("未闭合项不合格", obad);
      else ok(`未闭合项 ${ot.rows.length} 条，后果、默认值、owner 齐全`);
    }
  }
}

// ── 10 口径 ──────────────────────────────────────────
{
  const factSec = appendixA;
  if (!factSec) {
    const numeric = bodyText.match(/\b\d{2,}\b/g) || [];
    if (numeric.length >= 5) warn("有产品数字但没有口径表", ["加附录 A 口径，列项 / 值 / 说明"]);
  } else {
    const ft = findTable(factSec, TABLE_SPECS.facts);
    if (!ft) fail("口径表缺少必备列（项 / 值 / 说明）");
    else {
      const colBad = tableColumnHits(ft, TABLE_SPECS.facts, "口径表");
      if (colBad.length) fail("口径表缺列或列顺序不对", colBad);
      else {
      const seen = new Set();
      const bad = [];
      const driftFails = [];
      const driftWarns = [];
      for (const r of ft.rows) {
        const name = cell(r, ft.header, "项");
        const value = cell(r, ft.header, "值");
        if (!name) bad.push(`第 ${r.n} 行项为空`);
        if (!value) bad.push(`第 ${r.n} 行「${name}」值为空`);
        if (seen.has(name)) bad.push(`${name} 在口径表重复`);
        seen.add(name);
        if (!name || !value) continue;
        const canonNums = new Set(
          (value.match(/\d[\d,]*(?:\.\d+)?/g) || []).map((x) => x.replace(/,/g, ""))
        );
        const escaped = name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
        const re = new RegExp(`${escaped}\\s*[：:=]?\\s*(\\d[\\d,]*(?:\\.\\d+)?)`, "g");
        for (const { n, t } of lines) {
          if (lineIn(factSec, n) || fenced[n - 1]) continue;
          for (const m of t.matchAll(re)) {
            const num = m[1].replace(/,/g, "");
            if (!canonNums.has(num))
              driftFails.push(`第 ${n} 行「${name}」后出现 ${num}，口径表是 ${value}`);
          }
        }
      }
      if (bad.length) fail("口径表不合格", bad);
      else ok(`口径表 ${ft.rows.length} 项，项与值齐全`);
      if (driftFails.length) fail("口径数字漂移", uniq(driftFails));
      if (driftWarns.length) warn("口径数字可能在正文漂移", uniq(driftWarns));
      }
    }
  }
}

// ── 11 文案 ──────────────────────────────────────────
{
  const copySec = appendixB;
  if (!copySec) {
    const quoted = (bodyText.match(/「[^」]{2,}」/g) || []).length;
    if (quoted >= 5) warn("有固定文案但没有文案表", [`文中出现 ${quoted} 处「」`]);
    if (designDir) fail("传了设计目录但没有文案表");
  } else {
    const ct = findTable(copySec, TABLE_SPECS.copy);
    if (!ct) fail("文案表缺少必备列（句子 / 出现位置 / 画面）");
    else {
      const colBad = tableColumnHits(ct, TABLE_SPECS.copy, "文案表");
      if (colBad.length) fail("文案表缺列或列顺序不对", colBad);
      else {
      const bad = [];
      const noFrame = [];
      for (const r of ct.rows) {
        const sentence = cell(r, ct.header, "句子");
        const where = cell(r, ct.header, "出现位置");
        const picture = cell(r, ct.header, "画面");
        if (!sentence) bad.push(`第 ${r.n} 行句子为空`);
        if (!where) bad.push(`第 ${r.n} 行「${sentence}」出现位置为空`);
        if (/无画面/.test(picture) && !mentionsOpen(sentence))
          noFrame.push(`第 ${r.n} 行「${sentence}」没有画面，未闭合项未登记`);
      }
      if (bad.length) fail("文案表不合格", bad);
      else ok(`文案 ${ct.rows.length} 条，句子与出现位置齐全`);
      if (noFrame.length) warn("文案没有画面（登记即可）", noFrame);

      if (designDir) {
        if (!existsSync(designDir)) fail("设计目录不存在", [designDir]);
        else {
          const files = [];
          const walk = (d) => {
            for (const f of readdirSync(d)) {
              const p = join(d, f);
              if (statSync(p).isDirectory()) walk(p);
              else if (extname(p) === ".html") files.push(p);
            }
          };
          walk(designDir);
          const corpus = files.map((f) => readFileSync(f, "utf8")).join("\n");
          const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
          const missing = [];
          for (const r of ct.rows) {
            const sentence = cell(r, ct.header, "句子");
            const picture = cell(r, ct.header, "画面");
            if (!sentence || /无画面/.test(picture)) continue;
            const frags = sentence
              .replace(/[「」"]/g, "")
              .split(/\{[^}]*\}/)
              .map((f) => f.trim())
              .filter((f) => f.length >= 2);
            if (!frags.length) continue;
            const re = new RegExp(frags.map(esc).join("[\\s\\S]{0,20}"));
            if (!re.test(corpus)) missing.push(`第 ${r.n} 行「${sentence}」不在设计稿里`);
          }
          if (missing.length) fail("文案表里的句子在设计稿里找不到", missing);
          else ok(`文案 ${ct.rows.length} 条与设计稿对账通过`);
        }
      }
      }
    }
  }
}

// ── 11.1 概念与术语 ──────────────────────────────────
if (appendixC) {
  const gt = findTable(appendixC, TABLE_SPECS.glossary);
  if (!gt) fail("附录 C 概念与术语缺少表（术语 / 定义 / 禁用叫法）");
  else {
    const colBad = tableColumnHits(gt, TABLE_SPECS.glossary, "术语表");
    if (colBad.length) fail("术语表缺列或列顺序不对", colBad);
    else {
      const bad = [];
      for (const r of gt.rows) {
        const term = cell(r, gt.header, "术语", "概念");
        const definition = cell(r, gt.header, "定义");
        const banned = cell(r, gt.header, "禁用叫法");
        if (!term) bad.push(`第 ${r.n} 行术语为空`);
        if (!definition) bad.push(`第 ${r.n} 行「${term}」定义为空`);
        if (!banned) bad.push(`第 ${r.n} 行「${term}」禁用叫法为空`);
      }
      if (bad.length) fail("术语表不合格", bad);
      else ok(`术语 ${gt.rows.length} 条，定义与禁用叫法齐全`);
    }
  }
}

// ── 12 中文数字与占位 ─────────────────────────────────
{
  const hits = [];
  for (const { n, t } of lines) {
    if (fenced[n - 1]) continue;
    const m = t.match(
      /(?:[二三四五六七八九十]{1,3}|[一二三四五六七八九]十[一二三四五六七八九]?)(位|元)/
    );
    if (m) hits.push(`第 ${n} 行「${m[0]}」改用阿拉伯数字`);
  }
  if (hits.length) warn("中文数字（机械扫描查不到）", hits);
  else ok("没有可被误读的中文数字");

  const placeholders = bodyText.match(/待定|TBD|暂定|待补|待确认|TODO/g) || [];
  if (placeholders.length > 10)
    warn("占位过多", [`${placeholders.length} 处待定/暂定/待补`]);
  if (/TODO|Lorem ipsum/i.test(bodyText)) fail("文档还有 TODO 或示例占位");
}

// ── 13 主文档长度 ─────────────────────────────────────
{
  const appendix = sections.find((s) => s.level === 2 && /^附录/.test(s.title));
  const end = appendix ? appendix.start - 1 : lines.length;
  if (end > 400) warn("主文档超过 400 行", [`${end} 行；把细节移入附录`]);
}

// ── 14 验证报告 ──────────────────────────────────────
if (!reportPath) {
  warn("没有传 --report，未生成验证报告", ["交付时补验证报告"]);
} else {
  const esc = (s) => String(s).replace(/\|/g, "\\|").replace(/\n/g, "<br>");
  const rows = results
    .map((r) => `| ${r.level} | ${esc(r.name)} | ${esc((r.hits || []).slice(0, 3).join("；"))} |`)
    .join("\n");
  const semantic = semanticItems
    .map(([n, name]) => `| ${n} | ${name} | | | |`)
    .join("\n");
  const coherence = coherenceItems
    .map(([n, link]) => `| ${n} | ${link} | | |`)
    .join("\n");
  const mechanical = `## 1. 结构验证

命令：\`node prd-check.mjs ${file}\`

结果：FAIL ${fails}  WARN ${warns}

本块由脚本生成；ok 只说明字段存在，内容是否成立由第 2 块判断。

| 结果 | 检查项 | 证据 |
|---|---|---|
${rows}`;
  const report = `# PRD 验证报告

- PRD：${file}
- 检查时间：${new Date().toLocaleDateString("sv-SE")}
- 检查脚本：prd-check.mjs

${REPORT_BEGIN}
${mechanical}
${REPORT_END}

## 2. 内容验证

### 2.1 内容质量评分

| # | 检查项 | 得分 0/1/2 | 证据 | 处理 |
|---|---|---|---|---|
${semantic}

通过线：总分 ≥ 22/26；第 1、2、4、6、7、9、10、11 项不得 0 分；结论为「通过」时第 7 项必须为 2。

### 2.2 逻辑闭环

| # | 链路 | 结果 | 证据 |
|---|---|---|---|
${coherence}

通过线：11 条全部通过，或标 N/A 并写理由。

### 2.3 盲写与角色通读

- 盲写样本：每条故事至少一条核心 ACC；主路径与异常路径各至少一条。
- 盲写结果：
- 实现者：
- 测试者：
- 运营/内容：

## 3. 结论

- 结论：通过 / 不通过 / 无法判定
- 未闭合项：
`;
  mkdirSync(dirname(reportPath), { recursive: true });
  if (existsSync(reportPath) && !force) {
    const existing = readFileSync(reportPath, "utf8");
    const begin = existing.indexOf(REPORT_BEGIN);
    const end = begin >= 0 ? existing.indexOf(REPORT_END, begin) : -1;
    if (begin < 0 || end < 0) {
      fail("验证报告缺少 prd-check 标记", [
        `${reportPath}；加 --force 重建，或补 ${REPORT_BEGIN} / ${REPORT_END}`,
      ]);
    } else {
      const updated =
        existing.slice(0, begin + REPORT_BEGIN.length) +
        "\n" +
        mechanical +
        "\n" +
        existing.slice(end);
      writeFileSync(reportPath, updated, "utf8");
      ok(`验证报告结构块已更新 ${reportPath}`);
    }
  } else {
    writeFileSync(reportPath, report, "utf8");
    ok(`验证报告已写入 ${reportPath}`);
  }
}

console.log("");
console.log(`FAIL ${fails}  WARN ${warns}`);
if (strict && warns > 0) process.exit(1);
process.exit(fails > 0 ? 1 : 0);
