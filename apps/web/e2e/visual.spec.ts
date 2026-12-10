import { mkdir } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';
import { compareToBaseline, compareToDesignCanvas } from './screenshotCompare';

const testDir = path.dirname(fileURLToPath(import.meta.url));
const artifactsDir = path.join(testDir, 'artifacts');
const baselinePath = path.join(
  testDir,
  '..',
  '..',
  '..',
  'design',
  'baseline',
  's01-1-home-default.png',
);

// 新访客默认是游客态；S01.1 主态要先登录，登录后原地刷新，不跳页。
async function signIn(page: Page) {
  await page.getByRole('button', { name: '登录' }).click();
  await expect(page.locator('.ly-balance')).toHaveText('10,000鱼元');
}

async function waitForHomeAndPortraits(page: Page) {
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await expect(page.locator('.ly-sage')).toHaveCount(54);
  await expect(page.locator('.ly-sea-group')).toHaveCount(9);
  await signIn(page);
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  await page.evaluate(async () => {
    const scroll = document.querySelector('.scroll');
    if (scroll === null) return;
    for (let top = 0; top <= scroll.scrollHeight; top += 400) {
      scroll.scrollTop = top;
      await new Promise((resolve) => {
        window.requestAnimationFrame(resolve);
      });
    }
    scroll.scrollTop = 0;
  });
  await page.waitForFunction(() => {
    const portraits = Array.from(document.querySelectorAll<HTMLImageElement>('.ly-wall img'));
    return (
      portraits.length === 54 && portraits.every((img) => img.complete && img.naturalWidth > 0)
    );
  });
}

test('390×844 首页主态截图与基准图同尺寸', async ({ page }) => {
  await waitForHomeAndPortraits(page);
  await mkdir(artifactsDir, { recursive: true });
  const actualPath = path.join(artifactsDir, 'home-390x844.png');
  const diffPath = path.join(artifactsDir, 'home-390x844-diff.png');
  await page.screenshot({ path: actualPath, animations: 'disabled' });

  const result = await compareToBaseline(actualPath, baselinePath, diffPath);
  console.log(
    `390×844 整图差异：${String(result.mismatchedPixels)} / ${String(result.totalPixels)} 像素（${(result.ratio * 100).toFixed(3)}%），对比图 ${diffPath}`,
  );
  expect(result.width).toBe(780);
  expect(result.height).toBe(1688);
  // 基准图包含 1px 设计画布边框，应用内容宽 388 而非 390，整图比对必然出现整屏 1px 位移；
  // 真正的渲染一致性由下一条按设计画布内容盒比对的用例判定。
  expect(result.ratio).toBeLessThan(0.1);
});

test('按设计画布内容盒比对，差异只剩字体渲染', async ({ browser }) => {
  // 390×844 减去 1px 画布边框 = 388×842，与 design/source/screens 里 .frame 的内容盒一致。
  const context = await browser.newContext({
    viewport: { width: 388, height: 842 },
    deviceScaleFactor: 2,
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
  });
  const page = await context.newPage();
  await waitForHomeAndPortraits(page);

  await mkdir(artifactsDir, { recursive: true });
  const actualPath = path.join(artifactsDir, 'home-388x842.png');
  const diffPath = path.join(artifactsDir, 'home-388x842-diff.png');
  await page.screenshot({ path: actualPath, animations: 'disabled' });
  await context.close();

  const result = await compareToDesignCanvas(actualPath, baselinePath, diffPath, 2);
  console.log(
    `设计画布内容盒差异：${String(result.mismatchedPixels)} / ${String(result.totalPixels)} 像素（${(result.ratio * 100).toFixed(4)}%），对比图 ${diffPath}`,
  );
  expect(result.width).toBe(776);
  expect(result.height).toBe(1684);
  expect(result.ratio).toBeLessThan(0.005);
});
