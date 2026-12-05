#!/usr/bin/env node

import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const options = parseArgs(process.argv.slice(2));
const baseURL = options.base.replace(/\/+$/, "");
const contractsDir = path.join(root, "packages", "contracts");
const sagesPath = path.join(contractsDir, "sages.json");
const groupsPath = path.join(contractsDir, "sea-groups.json");
const readmePath = path.join(contractsDir, "README.md");

const [seaGroups, existingSages] = await Promise.all([
  readJSON(groupsPath),
  readJSON(sagesPath),
]);
const previous = new Map(existingSages.map((sage) => [sage.id, sage]));

const index = await fetchJSON(`${baseURL}/api/philosophers`);
if (!Array.isArray(index) || index.length === 0) {
  throw new Error("线上目录为空");
}

const details = await Promise.all(
  index.map((item) => fetchJSON(`${baseURL}/api/philosophers/${item.id}`)),
);
const groupOrder = new Map(seaGroups.map((group) => [group.key, group.order]));
const byGroup = new Map();
for (const item of index) {
  const group = item.sea_group;
  if (!groupOrder.has(group)) {
    throw new Error(`未知海域 ${group}（${item.id}）`);
  }
  if (!byGroup.has(group)) {
    byGroup.set(group, []);
  }
  byGroup.get(group).push(item);
}

const sages = [];
for (const [group, members] of byGroup) {
  members.sort((left, right) => {
    const order = (right.display_order ?? 0) - (left.display_order ?? 0);
    return order || left.id - right.id;
  });
  members.forEach((item, position) => {
    const detail = details.find((entry) => entry.id === item.id);
    const old = previous.get(item.id) ?? {};
    const thoughts = splitThoughts(item.thought_intro);
    sages.push({
      id: item.id,
      name: item.name,
      title: item.title,
      seaGroup: group,
      characterType: item.character_type === "original" ? "original" : "human",
      thoughts,
      portrait: old.portrait ?? `assets/portraits/sage-${item.id}.webp`,
      welcome: detail.welcome_message ?? "",
      questions: splitQuestions(detail.example_questions),
      personaPrompt: buildPersonaPrompt(item, thoughts),
      birth: old.birth ?? "",
      death: old.death ?? "",
      sortOrder: groupOrder.get(group) * 10 + position,
    });
  });
}
sages.sort((left, right) => left.sortOrder - right.sortOrder || left.id - right.id);

const groups = seaGroups
  .map((group) => ({
    ...group,
    type: group.key === "human_sages" ? "human" : "original",
    seats: byGroup.get(group.key)?.length ?? 0,
  }))
  .sort((left, right) => left.order - right.order);

const expectedSages = 54;
if (sages.length !== expectedSages) {
  throw new Error(`线上返回 ${sages.length} 位，契约要求 ${expectedSages} 位`);
}
for (const [group, members] of byGroup) {
  if (members.length !== 6) {
    throw new Error(`${group} 有 ${members.length} 位，契约要求每组 6 位`);
  }
}

const snapshotDate = new Date().toISOString().slice(0, 10);
await Promise.all([
  writeFile(sagesPath, `${JSON.stringify(sages, null, 2)}\n`),
  writeFile(groupsPath, `${JSON.stringify(groups, null, 2)}\n`),
  updateSnapshotDate(readmePath, snapshotDate),
]);
console.log(`已写入 ${sages.length} 位智者，快照日期 ${snapshotDate}`);

function parseArgs(args) {
  const parsed = { base: "https://lunyu.chat" };
  for (let index = 0; index < args.length; index += 1) {
    const arg = args[index];
    if (arg === "--base") {
      parsed.base = args[index + 1];
      index += 1;
    } else if (arg === "--help" || arg === "-h") {
      console.log("用法：node tools/fetch-sages.mjs [--base https://lunyu.chat]");
      process.exit(0);
    } else {
      throw new Error(`未知参数 ${arg}`);
    }
  }
  return parsed;
}

async function fetchJSON(url) {
  const response = await fetch(url, { headers: { accept: "application/json" } });
  if (!response.ok) {
    throw new Error(`${url} 返回 ${response.status}`);
  }
  return response.json();
}

async function readJSON(file) {
  return JSON.parse(await readFile(file, "utf8"));
}

function splitThoughts(raw) {
  return String(raw ?? "")
    .split("、")
    .map((item) => item.trim())
    .filter(Boolean);
}

function splitQuestions(raw) {
  return String(raw ?? "")
    .split("\n")
    .map((item) => item.trim())
    .filter(Boolean)
    .slice(0, 3);
}

function buildPersonaPrompt(item, thoughts) {
  const sea = item.sea_group === "human_sages" ? "历史人物" : `${seaLabel(item.sea_group)}的智者`;
  return `你是${item.name}，${item.title}。你是${sea}，思想脉络：${thoughts.join("、")}。用第一人称、以自己的思想传统回应；动作与场景用第三人称叙述，不替对方下结论。`;
}

function seaLabel(key) {
  const labels = {
    origin: "原初之海",
    creation: "造物之海",
    mind: "心灵之海",
    nurture: "育生之海",
    phenomena: "万象之海",
    order: "秩序之海",
    inspiration: "灵感之海",
    future: "未来之海",
  };
  return labels[key] ?? key;
}

async function updateSnapshotDate(file, date) {
  const readme = await readFile(file, "utf8");
  const next = readme.replace(/快照日期 \d{4}-\d{2}-\d{2}/, `快照日期 ${date}`);
  if (next === readme) {
    throw new Error(`${file} 里找不到快照日期`);
  }
  await writeFile(file, next);
}
