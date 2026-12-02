import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';

const testDir = path.dirname(fileURLToPath(import.meta.url));
const artifactsDir = path.join(testDir, 'artifacts');

const THROTTLE = {
  offline: false,
  latency: 150,
  downloadThroughput: (1.6 * 1024 * 1024) / 8,
  uploadThroughput: (750 * 1024) / 8,
  connectionType: 'cellular4g' as const,
};

test('4G 冷启动，第一位智者肖像与姓名同时可见不超过 3 秒', async ({ browser }) => {
  test.setTimeout(120_000);
  const measurements: number[] = [];

  for (let run = 1; run <= 3; run += 1) {
    const context = await browser.newContext({
      viewport: { width: 390, height: 844 },
      deviceScaleFactor: 2,
      locale: 'zh-CN',
      timezoneId: 'Asia/Shanghai',
    });
    const page = await context.newPage();
    const cdp = await context.newCDPSession(page);
    await cdp.send('Network.enable');
    await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
    await cdp.send('Network.emulateNetworkConditions', THROTTLE);
    await cdp.send('Emulation.setCPUThrottlingRate', { rate: 4 });

    await page.goto('/', { waitUntil: 'commit' });
    await page.waitForFunction(
      () => {
        const link = document.querySelector('.ly-sage');
        if (link === null) return false;
        const portrait = link.querySelector('img');
        const name = link.querySelector('.ly-sage__name');
        if (portrait === null || name === null) return false;
        const box = name.getBoundingClientRect();
        const onScreen = box.top >= 0 && box.bottom <= window.innerHeight && box.width > 0;
        return onScreen && portrait.complete && portrait.naturalWidth > 0;
      },
      undefined,
      { timeout: 30_000, polling: 50 },
    );
    const visibleAt = await page.evaluate(() => performance.now());
    measurements.push(visibleAt);

    await mkdir(artifactsDir, { recursive: true });
    const screenshotPath = path.join(artifactsDir, `perf-4g-run-${String(run)}.png`);
    await page.screenshot({ path: screenshotPath });
    console.log(
      `4G 冷启动第 ${String(run)} 次：${visibleAt.toFixed(0)} ms，截图 ${screenshotPath}`,
    );

    await context.close();
  }

  const sorted = [...measurements].sort((a, b) => a - b);
  const median = sorted[1] ?? sorted[0] ?? Number.POSITIVE_INFINITY;
  const summary = {
    method:
      'Playwright Chromium，390×844，DPR 2；CDP Network.emulateNetworkConditions 1.6Mbps 下行 / 750kbps 上行 / RTT 150ms；Emulation.setCPUThrottlingRate 4x；每次新建上下文并关闭缓存；从 time origin 到第一位智者肖像与姓名同时可见',
    runsMs: measurements.map((value) => Math.round(value)),
    medianMs: Math.round(median),
  };
  await mkdir(artifactsDir, { recursive: true });
  await writeFile(path.join(artifactsDir, 'perf-4g.json'), JSON.stringify(summary, null, 2));
  console.log('4G 首屏测量：' + JSON.stringify(summary));

  expect(median).toBeLessThanOrEqual(3000);
});
