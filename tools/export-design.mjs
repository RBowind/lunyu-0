#!/usr/bin/env node
/*
用法：
  node tools/export-design.mjs --source "<Open Design 项目目录>" [--chrome "<Chrome 可执行文件>"] [--only S01.1] [--no-shots]

例：
  node tools/export-design.mjs --source "/Users/born/Library/Application Support/Open Design/namespaces/release-stable/data/projects/<项目 id>"

做四件事，全部可重跑：
  1. 逐字复制 tokens.css / tokens.json；复制 components.css / app.css / prototype.css，
     并把产品层样式里残留的颜色字面量改写成 var() / color-mix()（除 tokens.css 外不许出现颜色字面量）。
  2. 复制页面实际引用的素材。
  3. 用 headless Chrome 打开原理型的 #sXX-N，清掉计时器后把真实渲染出的应用 DOM 序列化成静态页。
  4. 打开导出的静态页，按 390×844 @2x 截每个状态的基准图。

依赖：Node 22+（全局 WebSocket / fetch）、Google Chrome。不读写 Open Design 应用的内部接口。
*/
import { spawn } from "node:child_process";
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const OUT_SOURCE = join(ROOT, "design", "source");
const OUT_SCREENS = join(OUT_SOURCE, "screens");
const OUT_BASELINE = join(ROOT, "design", "baseline");

/* 十八态：文件名与上一版导出保持一致；state 名以设计源的 states.html 为准。 */
const STATES = [
  { id: "S01.1", key: "s01-1", file: "s01-1-home-default.html", screen: "首页", name: "主态", settle: 350, preset: "login" },
  { id: "S01.2", key: "s01-2", file: "s01-2-home-empty.html", screen: "首页", name: "空态", settle: 350 },
  { id: "S01.3", key: "s01-3", file: "s01-3-home-loading.html", screen: "首页", name: "加载态", settle: 400 },
  { id: "S01.4", key: "s01-4", file: "s01-4-home-error.html", screen: "首页", name: "错误态", settle: 350 },
  { id: "S01.5", key: "s01-5", file: "s01-5-home-quota.html", screen: "首页", name: "鱼元不足", settle: 350 },
  { id: "S01.6", key: "s01-6", file: "s01-6-home-guest.html", screen: "首页", name: "游客条", settle: 350 },
  { id: "S02.1", key: "s02-1", file: "s02-1-single-default.html", screen: "私聊", name: "主态", settle: 350 },
  { id: "S02.2", key: "s02-2", file: "s02-2-single-empty.html", screen: "私聊", name: "空态", settle: 350 },
  { id: "S02.3", key: "s02-3", file: "s02-3-single-loading.html", screen: "私聊", name: "加载态", settle: 400 },
  { id: "S02.4", key: "s02-4", file: "s02-4-single-error.html", screen: "私聊", name: "断流", settle: 350 },
  { id: "S02.5", key: "s02-5", file: "s02-5-single-quota.html", screen: "私聊", name: "鱼元不足", settle: 350 },
  { id: "S02.6", key: "s02-6", file: "s02-6-single-guest.html", screen: "私聊", name: "游客条", settle: 350 },
  { id: "S03.1", key: "s03-1", file: "s03-1-group-default.html", screen: "群聊", name: "主态", settle: 1300 },
  { id: "S03.2", key: "s03-2", file: "s03-2-group-empty.html", screen: "群聊", name: "提题页", settle: 350 },
  { id: "S03.3", key: "s03-3", file: "s03-3-group-loading.html", screen: "群聊", name: "匹配中", settle: 350 },
  { id: "S03.4", key: "s03-4", file: "s03-4-group-error.html", screen: "群聊", name: "一位断流", settle: 350 },
  { id: "S03.5", key: "s03-5", file: "s03-5-group-quota.html", screen: "群聊", name: "鱼元不足", settle: 350 },
  { id: "S03.6", key: "s03-6", file: "s03-6-group-guest.html", screen: "群聊", name: "游客条", settle: 350 },
];

/* 产品层样式里的颜色字面量：只允许出现在 tokens.css。
   逐条改写成同名 var() 或 color-mix()（与原型样式同一种推导方式），色值不变。 */
const CSS_COLOR_MAP = [
  ["background: #fafaf7;", "background: var(--color-bg);"],
  ["background: #e60012;", "background: var(--color-accent);"],
  ["border-top-color: #fff;", "border-top-color: var(--color-on-accent);"],
  ["rgba(250, 250, 247, 0.88)", "color-mix(in srgb, var(--color-bg) 88%, transparent)"],
  ["rgba(255,255,255,0.4)", "color-mix(in srgb, var(--color-on-accent) 40%, transparent)"],
  ["rgba(3,110,184,0.24)", "color-mix(in srgb, var(--color-accent-2) 24%, transparent)"],
  ["rgba(3,110,184,0.16)", "color-mix(in srgb, var(--color-accent-2) 16%, transparent)"],
  ["rgba(250,250,247,0.94)", "color-mix(in srgb, var(--color-bg) 94%, transparent)"],
  ["rgba(250,250,247,0.92)", "color-mix(in srgb, var(--color-bg) 92%, transparent)"],
];

/* 设计源里三处文案含 PRD 附录 E 的禁用叫法（见配置文档 GF-6a1f7b03）。
   导出按术语表归一；设计源修好后这里自然不再命中。 */
const TERM_MAP = [
  ["内容由 AI 生成", "内容由模型生成"],
  ["计算机科学与AI之父", "计算机科学之父"],
  ["在这个人人都在问 AI 要答案的时代，我们该如何保持自己的判断力？", "在这个人人都能问到答案的时代，我们该如何保持自己的判断力？"],
];

const BANNED = /角色|人物|\bAI\b|\bbot\b|点数|积分|用户/;
const COLOR_LITERAL = /#[0-9a-fA-F]{3,6}|\brgba?\(|\bhsla?\(/;

const args = parseArgs(process.argv.slice(2));
if (!args.source) {
  console.error("缺少 --source <Open Design 项目目录>");
  console.error("用法见本文件头部注释。");
  process.exit(2);
}
if (!existsSync(join(args.source, "index.html"))) {
  console.error("--source 下没有 index.html：" + args.source);
  process.exit(2);
}

const only = args.only ? STATES.filter((s) => s.id === args.only || s.key === args.only) : STATES;
if (!only.length) {
  console.error("--only 没匹配到状态：" + args.only);
  process.exit(2);
}

mkdirSync(OUT_SOURCE, { recursive: true });
mkdirSync(OUT_SCREENS, { recursive: true });
mkdirSync(OUT_BASELINE, { recursive: true });

/* ---------- 1. 样式与令牌 ---------- */
for (const name of ["tokens.css", "tokens.json"]) {
  const from = join(args.source, name);
  writeFileSync(join(OUT_SOURCE, name), readFileSync(from));
  console.log("copy  " + name + "（逐字）");
}

for (const name of ["components.css", "app.css", "prototype.css"]) {
  const from = join(args.source, name);
  let css = readFileSync(from, "utf8");
  for (const [a, b] of CSS_COLOR_MAP) css = css.split(a).join(b);
  const left = css.split("\n").filter((l) => COLOR_LITERAL.test(l));
  if (left.length) {
    console.error("颜色封闭集合：导出后仍有颜色字面量，请扩展 CSS_COLOR_MAP\n" + left.join("\n"));
    process.exit(1);
  }
  writeFileSync(join(OUT_SOURCE, name), css);
  console.log("copy  " + name);
}

/* ---------- 2. 素材 ---------- */
cpSync(join(args.source, "assets"), join(OUT_SOURCE, "assets"), { recursive: true });
console.log("copy  assets/");

/* ---------- 3. 序列化十八态 ---------- */
const chromePath = args.chrome || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
if (!existsSync(chromePath)) {
  console.error("找不到 Chrome：" + chromePath + "（用 --chrome 指定）");
  process.exit(2);
}

const browser = await launchChrome(chromePath);
try {
  const page = await openPage(browser);

  for (const state of only) {
    const url = "file://" + encodeURI(join(args.source, "index.html")) + "#" + state.key;
    await goto(page, "about:blank");
    await goto(page, url);
    await sleep(state.settle);
    if (state.preset) await applyPreset(page, state);
    const raw = await evaluate(page, "(" + serializeInPage.toString() + ")()");
    const data = JSON.parse(raw);
    if (data.error) throw new Error(state.id + " 序列化失败：" + data.error);

    let app = data.app;
    if (!app.includes('class="app"')) throw new Error(state.id + " 没取到应用根节点");
    app = app.replaceAll('src="assets/', 'src="../assets/');
    for (const [a, b] of TERM_MAP) app = app.split(a).join(b);
    let dialog = data.dialog.replaceAll('src="assets/', 'src="../assets/');
    for (const [a, b] of TERM_MAP) dialog = dialog.split(a).join(b);

    const html = screenDoc(state, app, dialog);
    assertClean(html, "screens/" + state.file);
    writeFileSync(join(OUT_SCREENS, state.file), html);
    console.log("write screens/" + state.file + "（" + state.id + " " + state.name + "）");
  }
} finally {
  browser.close();
}

/* ---------- 4. 基准图 ---------- */
if (args.shots) {
  const shotBrowser = await launchChrome(chromePath);
  try {
    const page = await openPage(shotBrowser);
    await page.send("Emulation.setDeviceMetricsOverride", { width: 460, height: 1000, deviceScaleFactor: 1, mobile: false });
    await page.send("Emulation.setEmulatedMedia", {
      features: [
        { name: "prefers-reduced-motion", value: "reduce" },
        { name: "prefers-color-scheme", value: "light" },
      ],
    });
    for (const state of only) {
      const file = join(OUT_SCREENS, state.file);
      await goto(page, "file://" + encodeURI(file));
      await evaluate(page, "document.fonts && document.fonts.ready.then(() => true)");
      await sleep(150);
      const rect = await evaluate(
        page,
        "(() => { const r = document.querySelector('.frame').getBoundingClientRect(); return { x: r.x, y: r.y, w: r.width, h: r.height }; })()",
      );
      if (Math.round(rect.w) !== 390 || Math.round(rect.h) !== 844) {
        throw new Error(state.id + " .frame 尺寸不是 390×844：" + JSON.stringify(rect));
      }
      const shot = await page.send("Page.captureScreenshot", {
        format: "png",
        clip: { x: rect.x, y: rect.y, width: 390, height: 844, scale: 2 },
      });
      const buf = Buffer.from(shot.data, "base64");
      const size = pngSize(buf);
      if (size.width !== 780 || size.height !== 1688) {
        throw new Error(state.id + " 基准图尺寸不是 780×1688：" + size.width + "×" + size.height);
      }
      const png = state.file.replace(/\.html$/, ".png");
      writeFileSync(join(OUT_BASELINE, png), buf);
      console.log("write baseline/" + png + "（" + size.width + "×" + size.height + "）");
    }
    /* 组件库整页图：1280 宽，与上一版一致 */
    const kitFile = join(OUT_SOURCE, "kit.html");
    if (existsSync(kitFile)) {
      await page.send("Emulation.setDeviceMetricsOverride", { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
      await goto(page, "file://" + encodeURI(kitFile));
      await evaluate(page, "document.fonts && document.fonts.ready.then(() => true)");
      await sleep(200);
      const fullHeight = await evaluate(page, "document.documentElement.scrollHeight");
      const shot = await page.send("Page.captureScreenshot", {
        format: "png",
        captureBeyondViewport: true,
        clip: { x: 0, y: 0, width: 1280, height: fullHeight, scale: 1 },
      });
      const buf = Buffer.from(shot.data, "base64");
      const size = pngSize(buf);
      writeFileSync(join(OUT_BASELINE, "kit.png"), buf);
      console.log("write baseline/kit.png（" + size.width + "×" + size.height + "）");
    }
  } finally {
    shotBrowser.close();
  }
}

writeIndex();
console.log("\n完成。下一步：node tools/gate.mjs");

/* ================= 页面模板 ================= */
function screenDoc(state, app, dialog) {
  const title = state.id + " " + state.screen + " · " + state.name;
  return [
    "<!doctype html>",
    '<html lang="zh-CN">',
    "<head>",
    '<meta charset="utf-8">',
    '<meta name="viewport" content="width=device-width, initial-scale=1">',
    "<title>" + title + "</title>",
    '<link rel="stylesheet" href="../tokens.css">',
    '<link rel="stylesheet" href="../components.css">',
    '<link rel="stylesheet" href="../app.css">',
    '<link rel="stylesheet" href="../prototype.css">',
    "<style>",
    "/* 导出页专用：浮层收进画框；滚动容器交给内层页面自己留白 */",
    ".frame .od-dialog { position: absolute; }",
    ".frame .scroll[data-export-scroll] { padding: 0; gap: 0; }",
    "</style>",
    "</head>",
    "<body>",
    '<div class="doc">',
    '  <div class="doc-caption"><b>' + state.id + " · " + state.screen + "</b><span>" + state.name + "</span></div>",
    '  <div class="frame">',
    app,
    dialog,
    "  </div>",
    "</div>",
    "</body>",
    "</html>",
    "",
  ].join("\n");
}

function writeIndex() {
  const rows = STATES.map((s) =>
    '      <tr><td><b>' + s.id + "</b></td><td>" + s.screen + "</td><td>" + s.name +
    '</td><td><a href="source/screens/' + s.file + '">' + s.file + "</a></td>" +
    '<td><a href="baseline/' + s.file.replace(/\.html$/, ".png") + '">基准图</a></td></tr>',
  ).join("\n");
  const html = [
    "<!doctype html>",
    '<html lang="zh-CN">',
    "<head>",
    '<meta charset="utf-8">',
    '<meta name="viewport" content="width=device-width, initial-scale=1">',
    "<title>论鱼 · 三屏十八态</title>",
    '<link rel="stylesheet" href="source/tokens.css">',
    "<style>",
    "body { margin: 0; padding: 48px 24px; background: var(--color-bg); color: var(--color-ink); font: 15px/1.6 var(--font-sans); }",
    "main { max-width: 900px; margin: 0 auto; }",
    "h1 { font-size: var(--text-display-2); margin: 0 0 8px; }",
    "p { color: var(--color-ink-muted); margin: 0 0 24px; }",
    "table { border-collapse: collapse; width: 100%; }",
    "th, td { text-align: left; padding: 10px 12px; border-bottom: 1px solid var(--color-line); }",
    "th { font-size: var(--text-caption); color: var(--color-ink-muted); font-weight: var(--weight-medium); }",
    "a { color: var(--color-accent-2); }",
    "</style>",
    "</head>",
    "<body>",
    "<main>",
    "  <h1>三屏，十八态</h1>",
    '  <p>静态快照，源文件在 <a href="source/screens/">design/source/screens/</a>，基准图在 <a href="baseline/">design/baseline/</a>。组件库见 <a href="source/kit.html">kit.html</a>。</p>',
    "  <table>",
    "    <thead><tr><th>画面</th><th>屏</th><th>状态</th><th>源文件</th><th>基准图</th></tr></thead>",
    "    <tbody>",
    rows,
    "    </tbody>",
    "  </table>",
    "</main>",
    "</body>",
    "</html>",
    "",
  ].join("\n");
  writeFileSync(join(ROOT, "design", "index.html"), html);
  console.log("write design/index.html");
}

function assertClean(text, label) {
  const hits = text.split("\n").filter((l) => BANNED.test(l));
  if (hits.length) {
    console.error(label + " 可见文案含禁用叫法：");
    for (const h of hits.slice(0, 5)) console.error("  " + h.slice(0, 120));
    process.exitCode = 1;
    throw new Error("禁用叫法：" + label);
  }
}

/* 设计源缺陷 DS-01：states.html 的 S01.1 写「余额 10,000」，但原型 #s01-1 没置登录态，
   与 S01.6 渲染完全相同。导出按原型自己的登录路径（登录 → 允许 → 填昵称 → 完成）推进到登录后再序列化，
   不做 DOM 手改；设计源修好后把 preset 去掉即可。 */
async function applyPreset(page, state) {
  if (state.preset !== "login") throw new Error("未知 preset：" + state.preset);
  const ok = await evaluate(
    page,
    "(() => {" +
      "const click = (sel) => { const el = document.querySelector(sel); if (!el) return false; el.click(); return true; };" +
      "if (!click('[data-action=\"login\"]')) return 'no-login';" +
      "if (!click('[data-action=\"auth-allow\"]')) return 'no-allow';" +
      "const nick = document.getElementById('ly-nick'); if (!nick) return 'no-nick';" +
      "nick.value = '论鱼';" +
      "if (!click('[data-action=\"save-profile\"]')) return 'no-save';" +
      "const bal = document.querySelector('.ly-balance span');" +
      "return bal && bal.textContent !== '—' ? 'ok' : 'not-authed';" +
      "})()",
  );
  if (ok !== "ok") throw new Error(state.id + " 登录态推进失败：" + ok);
  await sleep(120);
}

/* ================= 页面内序列化（在 Chrome 里执行） ================= */
function serializeInPage() {
  /* 清掉原型里的推进计时器，让画面停在该状态 */
  for (var i = 1; i < 20000; i++) {
    clearTimeout(i);
    clearInterval(i);
  }
  var app = document.getElementById("app");
  if (!app) return JSON.stringify({ error: "not-ready" });
  var kids = Array.prototype.slice.call(app.children);
  var bar = kids.filter(function (el) { return el.classList.contains("ly-appbar"); })[0] || null;
  var composer = kids.filter(function (el) { return el.classList.contains("ly-composer"); })[0] || null;
  var rest = kids.filter(function (el) { return el !== bar && el !== composer; });
  var wrap = document.createElement("div");
  wrap.className = "scroll";
  wrap.setAttribute("data-export-scroll", "");
  rest.forEach(function (el) { wrap.appendChild(el); });
  while (app.firstChild) app.removeChild(app.firstChild);
  if (bar) app.appendChild(bar);
  app.appendChild(wrap);
  if (composer) app.appendChild(composer);
  var dialog = document.getElementById("dlg-modal");
  var open = !!(dialog && dialog.hasAttribute("open"));
  var dialogHtml = "";
  if (open) {
    /* 原型按缩放后的机身屏幕矩形写内联 left/top/width/height，是外壳坐标，不是产品尺寸 */
    var clone = dialog.cloneNode(true);
    clone.removeAttribute("style");
    dialogHtml = clone.outerHTML;
  }
  return JSON.stringify({ app: app.outerHTML, dialog: dialogHtml });
}

/* ================= CDP ================= */
function launchChrome(chrome) {
  return new Promise((resolveLaunch, rejectLaunch) => {
    const dir = mkdtempSync(join(tmpdir(), "ly-export-chrome-"));
    const proc = spawn(
      chrome,
      [
        "--headless=new",
        "--remote-debugging-port=0",
        "--user-data-dir=" + dir,
        "--no-first-run",
        "--no-default-browser-check",
        "--disable-gpu",
        "--hide-scrollbars",
        "--allow-file-access-from-files",
        "--disable-extensions",
        "--mute-audio",
        "about:blank",
      ],
      { stdio: ["ignore", "ignore", "pipe"] },
    );
    let buf = "";
    const timer = setTimeout(() => {
      proc.kill("SIGKILL");
      rejectLaunch(new Error("Chrome 启动超时"));
    }, 30000);
    proc.stderr.on("data", (chunk) => {
      buf += chunk;
      const m = buf.match(/DevTools listening on (ws:\S+)/);
      if (!m) return;
      clearTimeout(timer);
      connectCdp(m[1]).then(
        (cdp) =>
          resolveLaunch({
            cdp,
            close() {
              try { cdp.ws.close(); } catch { /* 已断开 */ }
              proc.kill("SIGKILL");
              try { rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 }); } catch { /* Chrome 还在写临时目录，忽略 */ }
            },
          }),
        rejectLaunch,
      );
    });
    proc.on("error", rejectLaunch);
  });
}

function connectCdp(wsUrl) {
  return new Promise((resolveConnect, rejectConnect) => {
    const ws = new WebSocket(wsUrl);
    let seq = 0;
    const pending = new Map();
    const handlers = new Map();
    const cdp = {
      ws,
      send(method, params, sessionId) {
        const id = ++seq;
        return new Promise((res, rej) => {
          pending.set(id, { res, rej, method });
          ws.send(JSON.stringify(sessionId ? { id, method, params, sessionId } : { id, method, params }));
        });
      },
      wait(method, sessionId, timeoutMs = 20000) {
        return new Promise((res, rej) => {
          const list = handlers.get(method) || [];
          const entry = (params, sid) => {
            if (sessionId && sid !== sessionId) return;
            list.splice(list.indexOf(entry), 1);
            clearTimeout(t);
            res(params);
          };
          list.push(entry);
          handlers.set(method, list);
          const t = setTimeout(() => {
            list.splice(list.indexOf(entry), 1);
            rej(new Error("等 " + method + " 超时"));
          }, timeoutMs);
        });
      },
    };
    ws.onmessage = (ev) => {
      const m = JSON.parse(ev.data);
      if (m.id && pending.has(m.id)) {
        const p = pending.get(m.id);
        pending.delete(m.id);
        if (m.error) p.rej(new Error(p.method + "：" + m.error.message));
        else p.res(m.result);
        return;
      }
      for (const h of handlers.get(m.method) || []) h(m.params, m.sessionId);
    };
    ws.onerror = () => rejectConnect(new Error("连不上 DevTools"));
    ws.onopen = () => resolveConnect(cdp);
  });
}

async function openPage(browser) {
  const { targetId } = await browser.cdp.send("Target.createTarget", { url: "about:blank" });
  const { sessionId } = await browser.cdp.send("Target.attachToTarget", { targetId, flatten: true });
  const send = (m, p) => browser.cdp.send(m, p, sessionId);
  await send("Page.enable");
  await send("Runtime.enable");
  return { targetId, sessionId, send, wait: (m) => browser.cdp.wait(m, sessionId) };
}

async function goto(page, url) {
  const loaded = page.wait("Page.loadEventFired").catch(() => null);
  await page.send("Page.navigate", { url });
  await loaded;
  await sleep(60);
}

async function evaluate(page, expression) {
  const out = await page.send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true });
  if (out.exceptionDetails) {
    throw new Error("页面内执行失败：" + (out.exceptionDetails.exception?.description || out.exceptionDetails.text));
  }
  return out.result.value;
}

function pngSize(buf) {
  return { width: buf.readUInt32BE(16), height: buf.readUInt32BE(20) };
}

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function parseArgs(argv) {
  const out = { shots: true };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--source") out.source = argv[++i];
    else if (a === "--chrome") out.chrome = argv[++i];
    else if (a === "--only") out.only = argv[++i];
    else if (a === "--no-shots") out.shots = false;
    else {
      console.error("未知参数：" + a);
      process.exit(2);
    }
  }
  return out;
}
