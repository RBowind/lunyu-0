#!/usr/bin/env node
// 提交前检查，四项全过才算绿。零依赖。
import { readFileSync, readdirSync, existsSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
process.chdir(root);

let failed = 0;
const fail = (name, hits) => {
  failed++;
  console.log("FAIL  " + name);
  for (const h of hits.slice(0, 6)) console.log("      " + h);
};
const pass = (name) => console.log("ok    " + name);

const read = (p) => readFileSync(p, "utf8");
const lines = (p) => read(p).split("\n").map((t, i) => ({ n: i + 1, t }));

// 1 术语：禁用叫法不得出现在正文与可见文案。术语表自身的表格行除外。
const TERMS = /角色|人物|\bAI\b|\bbot\b|点数|积分|用户/;
const TOKEN_WORD = /\btoken\b/i;
const TOKEN_OK = /token 文件|设计 token|产品层 token|品牌层 token|tokens\.(css|json)/i;
const TOPUP = /充值/;
const TOPUP_OK = /没有充值|不做充值|不设充值|不走充值|不存在充值|无充值|充值与其他付费/;
const isTableRow = (s) => /^\s*\|/.test(s);

{
  const hits = [];
  for (const f of readdirSync("docs").filter((f) => f.endsWith(".md")).map((f) => join("docs", f))) {
    for (const { n, t } of lines(f)) {
      if (isTableRow(t)) continue;
      if (TERMS.test(t)) hits.push(f + ":" + n + " " + t.trim());
      if (TOKEN_WORD.test(t) && !TOKEN_OK.test(t)) hits.push(f + ":" + n + " " + t.trim());
      if (TOPUP.test(t) && !TOPUP_OK.test(t)) hits.push(f + ":" + n + " " + t.trim());
    }
  }
  const copyPages = [
    ...readdirSync("design/source/screens").filter((f) => f.endsWith(".html")).map((f) => join("design/source/screens", f)),
    "design/source/kit.html",
  ];
  for (const p of copyPages) {
    for (const { n, t } of lines(p)) {
      if (TERMS.test(t)) hits.push(p + ":" + n + " " + t.trim().slice(0, 80));
      if (TOKEN_WORD.test(t) && !TOKEN_OK.test(t)) hits.push(p + ":" + n + " " + t.trim().slice(0, 80));
      if (TOPUP.test(t) && !TOPUP_OK.test(t)) hits.push(p + ":" + n + " " + t.trim().slice(0, 80));
    }
  }
  // 种子里智者标题、思想、欢迎语与引导问题都会直接下发，按同一份术语表检查。
  // 「微积分」是数学术语，只有单独的「积分」是禁用叫法。
  const SEED_TERMS = /角色|人物|\bAI\b|\bbot\b|点数|(?<!微)积分|充值|用户/;
  for (const { n, t } of lines("services/api/migrations/data/sages.json")) {
    if (SEED_TERMS.test(t)) hits.push("services/api/migrations/data/sages.json:" + n + " " + t.trim().slice(0, 80));
  }
  hits.length ? fail("术语", hits) : pass("术语");
}

// 2 口径：54 位智者分九组，每组 6 位；群聊固定 8 席。需求文档只写现值。
{
  const hits = [];
  const sages = JSON.parse(read("packages/contracts/sages.json"));
  const groups = JSON.parse(read("packages/contracts/sea-groups.json"));
  const seaCount = groups.filter((g) => g.type === "original").length;
  if (sages.length !== 54) hits.push(`packages/contracts/sages.json 应为 54 条，实为 ${sages.length}`);
  if (seaCount !== 8) hits.push(`packages/contracts/sea-groups.json 八海应为 8 组，实为 ${seaCount}`);
  for (const g of groups) {
    if (g.seats !== 6) hits.push(`packages/contracts/sea-groups.json:${g.key} 应为 6 席，实为 ${g.seats}`);
  }

  const prd = read("docs/prd.md");
  if (!prd.includes(String(sages.length))) hits.push(`docs/prd.md 未写 ${sages.length}`);
  if (!/固定 8/.test(prd)) hits.push("docs/prd.md 未写「固定 8」");
  for (const { n, t } of lines("docs/prd.md")) {
    if (/43 位|3–7 位|3-7 位|48 位|52 位/.test(t)) hits.push(`docs/prd.md:${n} ${t.trim()}`);
  }

  const copyPages = [
    ...readdirSync("design/source/screens").filter((f) => f.endsWith(".html")).map((f) => join("design/source/screens", f)),
    "design/source/kit.html",
  ];
  for (const p of copyPages) {
    for (const { n, t } of lines(p)) {
      if (/48 位|52 位/.test(t)) hits.push(p + ":" + n + " " + t.trim().slice(0, 80));
    }
  }
  hits.length ? fail("口径数字", hits) : pass("口径数字");
}

// 3 颜色：十六进制只许出现在 tokens.css。组件库页用于展示色号的 code 标签除外。
{
  const hits = [];
  const scan = (p) => {
    for (const { n, t } of lines(p)) {
      if (!/#[0-9a-fA-F]{3,6}/.test(t)) continue;
      if (/<code>/.test(t)) continue;
      hits.push(p + ":" + n + " " + t.trim().slice(0, 80));
    }
  };
  const walk = (dir) => {
    for (const e of readdirSync(dir, { withFileTypes: true })) {
      const p = join(dir, e.name);
      if (p.endsWith("tokens.css")) continue;
      if (e.isDirectory()) { walk(p); continue; }
      if (/\.(css|html)$/.test(e.name)) scan(p);
    }
  };
  walk("design/source");
  hits.length ? fail("颜色封闭集合", hits) : pass("颜色封闭集合");
}

// 4 清单：screens.md 引用的源文件与基准图都要在。
{
  const md = read("design/screens.md");
  const refs = [...md.matchAll(/(screens|baseline)\/[A-Za-z0-9._-]+\.(html|png)/g)].map((m) => m[0]);
  const missing = [...new Set(refs)].filter((p) => !existsSync(join("design/source", p)) && !existsSync(join("design", p)));
  missing.length ? fail("清单引用", missing) : pass("清单引用");
}

console.log(failed ? "\n有失败项" : "\n全绿");
process.exit(failed ? 1 : 0);
