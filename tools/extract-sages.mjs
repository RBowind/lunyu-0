#!/usr/bin/env node
// 从设计源的 data.js 提取 SAGES 数组，输出迁移与种子生成用的 JSON。
// 用法：node tools/extract-sages.mjs <data.js 路径> [输出路径]
// 输出路径默认 services/api/migrations/data/sages.json。设计源只读，不在此处补业务字段。
import { readFileSync, writeFileSync, mkdirSync } from "node:fs";
import { dirname } from "node:path";

const source = process.argv[2];
if (!source) {
  console.error("用法：node tools/extract-sages.mjs <data.js 路径> [输出路径]");
  process.exit(1);
}
const output = process.argv[3] ?? "services/api/migrations/data/sages.json";

const text = readFileSync(source, "utf8");
const sages = new Function(`${text}\nreturn SAGES;`)();
if (!Array.isArray(sages)) {
  console.error("未在源文件里找到 SAGES 数组");
  process.exit(1);
}

const ids = new Set();
for (const sage of sages) {
  const missing = ["id", "name", "title", "birth", "death", "thoughts", "portrait", "welcome", "questions"].filter(
    (key) => sage[key] === undefined || sage[key] === null || sage[key] === "",
  );
  if (missing.length > 0) {
    console.error(`智者 ${sage.id ?? "?"} 缺字段：${missing.join(", ")}`);
    process.exit(1);
  }
  if (ids.has(sage.id)) {
    console.error(`智者编号重复：${sage.id}`);
    process.exit(1);
  }
  ids.add(sage.id);
  if (!Array.isArray(sage.thoughts) || sage.thoughts.length === 0) {
    console.error(`智者 ${sage.id} 的思想为空`);
    process.exit(1);
  }
  if (!Array.isArray(sage.questions) || sage.questions.length !== 3) {
    console.error(`智者 ${sage.id} 的引导问题不是三条`);
    process.exit(1);
  }
  if (sage.portrait !== `assets/portraits/sage-${sage.id}.webp`) {
    console.error(`智者 ${sage.id} 的肖像路径与编号不一致：${sage.portrait}`);
    process.exit(1);
  }
}

const rows = sages.map(({ id, name, title, birth, death, thoughts, portrait, welcome, questions }) => ({
  id,
  name,
  title,
  birth,
  death,
  thoughts,
  portrait,
  welcome,
  questions,
}));

mkdirSync(dirname(output), { recursive: true });
writeFileSync(output, `${JSON.stringify(rows, null, 2)}\n`);
console.log(`已写入 ${rows.length} 位智者到 ${output}`);
