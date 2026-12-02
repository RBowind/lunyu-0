import { randomUUID } from 'node:crypto';
import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import type { Browser, BrowserContext, Page } from '@playwright/test';
import { seedGroupHistory } from './fixtures/group-history';

const testDir = path.dirname(fileURLToPath(import.meta.url));
const artifactsDir = path.join(testDir, 'artifacts');

// 与 e2e/perf.spec.ts 同一套模拟条件：4G 下行 1.6Mbps、上行 750kbps、RTT 150ms、CPU 4x。
// 本机没有中端安卓真机，所有数字都是模拟值，报告里必须写明「模拟，不是真机」。
const THROTTLE = {
  offline: false,
  latency: 150,
  downloadThroughput: (1.6 * 1024 * 1024) / 8,
  uploadThroughput: (750 * 1024) / 8,
  connectionType: 'cellular4g' as const,
};

const FIRST_SCREEN_LIMIT_MS = 3000;
const SCROLL_FPS_LIMIT = 50;
const SCROLL_ROUNDS = 20;

type Seed = { conversationId: string; guestId: string };

function uniqueGuestID(): string {
  return 'perf-' + randomUUID();
}

function seededGroup(): Seed {
  const guestId = uniqueGuestID();
  const { conversationId } = seedGroupHistory({ kind: 'guest', key: guestId });
  return { conversationId, guestId };
}

async function newMobileContext(browser: Browser, guestId: string): Promise<BrowserContext> {
  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
  });
  // 游客标识在页面脚本之前写入，同一场预置会话可被多次冷启动复用。
  await context.addInitScript((value) => {
    window.localStorage.setItem('lunyu.guestId', value);
  }, guestId);
  return context;
}

async function throttle(context: BrowserContext, page: Page, cpuRate: number) {
  const cdp = await context.newCDPSession(page);
  await cdp.send('Network.enable');
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
  await cdp.send('Network.emulateNetworkConditions', THROTTLE);
  await cdp.send('Emulation.setCPUThrottlingRate', { rate: cpuRate });
}

async function waitForFirstTurn(page: Page): Promise<void> {
  await page.waitForFunction(
    () => {
      if (document.querySelector('.ly-roster__count') === null) return false;
      return Array.from(document.querySelectorAll('.ly-turn')).some((turn) => {
        const name = turn.querySelector('.ly-turn__name');
        const body = turn.querySelector('.ly-turn__body');
        if (name === null || body === null) return false;
        if ((body.textContent ?? '').trim().length === 0) return false;
        const box = name.getBoundingClientRect();
        return box.width > 0 && box.top >= 0 && box.bottom <= window.innerHeight;
      });
    },
    undefined,
    { timeout: 30_000, polling: 50 },
  );
}

test('预置 500 条消息的群聊首屏不超过 3 秒（模拟，不是真机）', async ({ browser }) => {
  test.setTimeout(180_000);
  const seed = seededGroup();
  const measurements: number[] = [];

  for (let run = 1; run <= 3; run += 1) {
    const context = await newMobileContext(browser, seed.guestId);
    const page = await context.newPage();
    await throttle(context, page, 4);

    await page.goto('/group/' + seed.conversationId, { waitUntil: 'commit' });
    await waitForFirstTurn(page);
    const visibleAt = await page.evaluate(() => performance.now());
    measurements.push(visibleAt);

    // 首屏只取最近一页：30 条消息（25 条应答 + 5 条使用者）。
    const rendered = await page.evaluate(
      () =>
        document.querySelectorAll('.ly-turn').length + document.querySelectorAll('.ly-mine').length,
    );
    expect(rendered).toBe(30);

    await mkdir(artifactsDir, { recursive: true });
    await page.screenshot({
      path: path.join(artifactsDir, 'perf-history-first-screen-' + String(run) + '.png'),
    });
    console.log('500 条群聊首屏第 ' + String(run) + ' 次：' + visibleAt.toFixed(0) + ' ms');
    await context.close();
  }

  const sorted = [...measurements].sort((left, right) => left - right);
  const median = sorted[1] ?? sorted[0] ?? Number.POSITIVE_INFINITY;
  const summary = {
    method:
      'Playwright Chromium 390×844、DPR 2；CDP Network.emulateNetworkConditions 1.6Mbps/750kbps/RTT 150ms；Emulation.setCPUThrottlingRate 4x；每次新建上下文并关闭缓存；预置 500 条消息的群聊，从 time origin 到首位智者姓名与正文可见；模拟，不是真机',
    conversationId: seed.conversationId,
    messageCount: 500,
    runsMs: measurements.map((value) => Math.round(value)),
    medianMs: Math.round(median),
    thresholdMs: FIRST_SCREEN_LIMIT_MS,
  };
  await mkdir(artifactsDir, { recursive: true });
  await writeFile(
    path.join(artifactsDir, 'perf-history-first-screen.json'),
    JSON.stringify(summary, null, 2),
  );
  console.log('500 条群聊首屏：' + JSON.stringify(summary));

  expect(median).toBeLessThanOrEqual(FIRST_SCREEN_LIMIT_MS);
});

test('500 条消息全部载入后连续滚动 20 轮不低于 50fps（模拟，不是真机）', async ({ browser }) => {
  test.setTimeout(240_000);
  const seed = seededGroup();
  const context = await newMobileContext(browser, seed.guestId);
  const page = await context.newPage();
  await throttle(context, page, 4);
  await page.goto('/group/' + seed.conversationId);
  await waitForFirstTurn(page);

  const countMessages = () =>
    page.evaluate(
      () =>
        document.querySelectorAll('.ly-turn').length + document.querySelectorAll('.ly-mine').length,
    );

  // 17 页（16 次翻更早）把 500 条全部拼进线程，再量滚动；首屏耗时与滚动耗时分开记。
  let pages = 1;
  while (pages < 20) {
    const earlier = page.getByRole('button', { name: '看更早的' });
    if ((await earlier.count()) === 0) break;
    const before = await countMessages();
    await earlier.click();
    await page.waitForFunction(
      (expected) =>
        document.querySelectorAll('.ly-turn').length +
          document.querySelectorAll('.ly-mine').length >
        expected,
      before,
      { timeout: 30_000, polling: 50 },
    );
    pages += 1;
  }

  const rendered = await countMessages();
  expect(rendered).toBe(500);
  await expect(page.getByRole('button', { name: '看更早的' })).toHaveCount(0);

  await page.evaluate(() => {
    const element = document.querySelector('.scroll');
    if (element !== null) element.scrollTop = element.scrollHeight;
  });
  await page.waitForTimeout(200);

  // 每轮滚过全文的 5%，20 轮正好从上到下走完 500 条；fps = 该轮 rAF 帧数 / 用时。
  const roundFps = await page.evaluate(async (rounds) => {
    const element = document.querySelector('.scroll');
    if (element === null) throw new Error('滚动容器不在');
    const maxScroll = element.scrollHeight - element.clientHeight;
    const values: number[] = [];
    for (let round = 0; round < rounds; round += 1) {
      const from = element.scrollTop;
      const to = maxScroll * (1 - (round + 1) / rounds);
      const startedAt = performance.now();
      let frames = 0;
      await new Promise<void>((resolve) => {
        const tick = () => {
          frames += 1;
          const progress = Math.min(1, (performance.now() - startedAt) / 350);
          element.scrollTop = from + (to - from) * progress;
          if (progress < 1) {
            requestAnimationFrame(tick);
          } else {
            resolve();
          }
        };
        requestAnimationFrame(tick);
      });
      const elapsed = performance.now() - startedAt;
      values.push((frames * 1000) / elapsed);
      await new Promise((resolve) => {
        setTimeout(resolve, 60);
      });
    }
    return values;
  }, SCROLL_ROUNDS);

  const rounded = roundFps.map((value) => Math.round(value * 10) / 10);
  const minFps = Math.min(...rounded);
  const median =
    [...rounded].sort((left, right) => left - right)[Math.floor(rounded.length / 2)] ?? 0;
  const summary = {
    method:
      'Playwright Chromium 390×844、DPR 2，CDP CPU 4x；500 条消息全部载入后，用 rAF 循环逐帧设置滚动容器 scrollTop，每轮滚过全文 5%、共 20 轮从上到下走完；fps = 该轮 rAF 帧数 / 该轮用时；离屏采样，模拟，不是真机',
    conversationId: seed.conversationId,
    messageCount: rendered,
    pagesLoaded: pages,
    rounds: SCROLL_ROUNDS,
    roundFps: rounded,
    minFps,
    medianFps: median,
    thresholdFps: SCROLL_FPS_LIMIT,
  };
  await mkdir(artifactsDir, { recursive: true });
  await writeFile(
    path.join(artifactsDir, 'perf-history-scroll.json'),
    JSON.stringify(summary, null, 2),
  );
  await page.screenshot({ path: path.join(artifactsDir, 'perf-history-scroll.png') });
  console.log('500 条群聊滚动：' + JSON.stringify(summary));

  expect(median).toBeGreaterThanOrEqual(SCROLL_FPS_LIMIT);
  expect(minFps).toBeGreaterThanOrEqual(SCROLL_FPS_LIMIT);
  await context.close();
});
