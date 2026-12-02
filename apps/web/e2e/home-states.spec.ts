import { mkdir } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import type { Browser, Page } from '@playwright/test';
import { compareToDesignCanvas, type CompareResult } from './screenshotCompare';
import {
  createSageDirectory,
  GUEST_VIEWER,
  QUOTA_VIEWER,
  type InjectedFixtures,
} from './fixtures/home';

const testDir = path.dirname(fileURLToPath(import.meta.url));
const artifactsDir = path.join(testDir, 'artifacts');
const baselineDir = path.join(testDir, '..', '..', '..', 'design', 'baseline');

async function addFixtures(page: Page, fixtures: InjectedFixtures) {
  await page.addInitScript((value: InjectedFixtures) => {
    (window as unknown as { __LUNYU_TEST_FIXTURES__?: InjectedFixtures }).__LUNYU_TEST_FIXTURES__ =
      value;
  }, fixtures);
}

async function waitForAssets(page: Page) {
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  await page.waitForFunction(() => {
    const images = Array.from(document.images);
    return images.length > 0 && images.every((img) => img.complete && img.naturalWidth > 0);
  });
}

async function screenshotState(
  browser: Browser,
  name: string,
  baseline: string,
  fixtures: InjectedFixtures,
  readyText: string,
): Promise<CompareResult> {
  const context = await browser.newContext({
    viewport: { width: 388, height: 842 },
    deviceScaleFactor: 2,
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
  });
  const page = await context.newPage();
  await addFixtures(page, fixtures);
  await page.goto('/');
  await expect(page.getByText(readyText).first()).toBeVisible();
  await waitForAssets(page);

  await mkdir(artifactsDir, { recursive: true });
  const actualPath = path.join(artifactsDir, `home-${name}-388x842.png`);
  const diffPath = path.join(artifactsDir, `home-${name}-388x842-diff.png`);
  await page.screenshot({ path: actualPath, animations: 'disabled' });
  await context.close();

  const result = await compareToDesignCanvas(
    actualPath,
    path.join(baselineDir, baseline),
    diffPath,
    2,
  );
  console.log(
    `${name} 设计画布内容盒差异：${String(result.mismatchedPixels)} / ${String(result.totalPixels)} 像素（${(result.ratio * 100).toFixed(4)}%），对比图 ${diffPath}`,
  );
  expect(result.width).toBe(776);
  expect(result.height).toBe(1684);
  expect(result.ratio).toBeLessThan(0.005);
  return result;
}

test('空态截图与 S01.2 基准一致', async ({ browser }) => {
  const result = await screenshotState(
    browser,
    'empty',
    's01-2-home-empty.png',
    { viewer: GUEST_VIEWER, directory: { state: 'empty' } },
    '智者还没到位',
  );
  expect(result.ratio).toBeLessThan(0.005);
});

test('加载态截图与 S01.3 基准一致', async ({ browser }) => {
  const result = await screenshotState(
    browser,
    'loading',
    's01-3-home-loading.png',
    { viewer: GUEST_VIEWER, directory: { state: 'pending' } },
    '智者墙在加载',
  );
  expect(result.ratio).toBeLessThan(0.005);
});

test('错误态截图与 S01.4 基准一致', async ({ browser }) => {
  const result = await screenshotState(
    browser,
    'error',
    's01-4-home-error.png',
    {
      viewer: GUEST_VIEWER,
      directory: { state: 'error', previous: createSageDirectory() },
    },
    '智者名单没取到',
  );
  expect(result.ratio).toBeLessThan(0.005);
});

test('鱼元不足截图与 S01.5 基准一致', async ({ browser }) => {
  const result = await screenshotState(
    browser,
    'quota',
    's01-5-home-quota.png',
    { viewer: QUOTA_VIEWER },
    '鱼元用完了，补额后可以继续',
  );
  expect(result.ratio).toBeLessThan(0.005);
});

test('游客截图与 S01.6 基准一致', async ({ browser }) => {
  const result = await screenshotState(
    browser,
    'guest',
    's01-6-home-guest.png',
    { viewer: GUEST_VIEWER },
    '还可免费体验 3 次',
  );
  expect(result.ratio).toBeLessThan(0.005);
});

test('加载态只出现骨架与在加载，不出现空态文案', async ({ page }) => {
  await addFixtures(page, { viewer: GUEST_VIEWER, directory: { state: 'pending' } });
  await page.goto('/');

  await expect(page.getByText('智者墙在加载')).toBeVisible();
  await expect(page.locator('.ly-skeleton--circle')).toHaveCount(9);
  await expect(page.getByText('智者还没到位')).toHaveCount(0);
  await expect(page.locator('.ly-sage')).toHaveCount(9);
});

test('空态不渲染占位肖像', async ({ page }) => {
  await addFixtures(page, { viewer: GUEST_VIEWER, directory: { state: 'empty' } });
  await page.goto('/');

  await expect(page.getByText('智者还没到位')).toBeVisible();
  await expect(page.getByRole('button', { name: '重新载入' })).toBeVisible();
  await expect(page.locator('.ly-sage')).toHaveCount(0);
});

test('错误态保留旧名单并置灰，点置灰项只提示', async ({ page }) => {
  await addFixtures(page, {
    viewer: GUEST_VIEWER,
    directory: { state: 'error', previous: createSageDirectory() },
  });
  await page.goto('/');

  await expect(page.getByText('智者名单没取到')).toBeVisible();
  await expect(page.locator('.ly-wall.is-stale .ly-sage')).toHaveCount(12);

  await page.locator('.ly-wall.is-stale .ly-sage').first().click();

  await expect(page.getByText('这位智者暂时不在')).toBeVisible();
  await expect(page).toHaveURL(/\/$/);
});

test('「全部 43 位」原位展开收起，滚动锚点与请求次数不动', async ({ page }) => {
  const directoryRequests: string[] = [];
  page.on('request', (request) => {
    if (new URL(request.url()).pathname === '/api/v1/sages') {
      directoryRequests.push(request.url());
    }
  });

  await page.goto('/');
  await expect(page.locator('.ly-sage')).toHaveCount(12);

  const more = page.getByRole('button', { name: '全部 43 位' });
  await expect(more).toBeVisible();
  await more.scrollIntoViewIfNeeded();
  const scrollTopBefore = await page.evaluate(
    () => document.querySelector('.scroll')?.scrollTop ?? 0,
  );
  const buttonTopBefore = await more.evaluate((element) => element.getBoundingClientRect().top);

  await more.click();
  await expect(page.locator('.ly-sage')).toHaveCount(43);
  await expect(page.getByRole('button', { name: '收起' })).toHaveAttribute('aria-expanded', 'true');

  const scrollTopAfter = await page.evaluate(
    () => document.querySelector('.scroll')?.scrollTop ?? 0,
  );
  const buttonTopAfter = await page
    .getByRole('button', { name: '收起' })
    .evaluate((element) => element.getBoundingClientRect().top);
  expect(scrollTopAfter).toBe(scrollTopBefore);
  expect(buttonTopAfter).toBe(buttonTopBefore);

  await page.getByRole('button', { name: '收起' }).click();
  await expect(page.locator('.ly-sage')).toHaveCount(12);
  expect(directoryRequests).toHaveLength(1);
});

test('游客态余额为「—」，提醒条写明剩余次数', async ({ page }) => {
  await addFixtures(page, { viewer: GUEST_VIEWER });
  await page.goto('/');

  await expect(page.getByText('还可免费体验 3 次')).toBeVisible();
  await expect(page.getByRole('button', { name: '登录' })).toBeVisible();
  await expect(page.locator('.ly-balance')).toHaveText('—鱼元');
});

test('鱼元不足态输入位转虚线，主行动变补额', async ({ page }) => {
  await addFixtures(page, { viewer: QUOTA_VIEWER });
  await page.goto('/');

  await expect(page.locator('.ly-ask.is-dashed')).toContainText('鱼元用完了，补额后可以继续');
  await expect(page.getByRole('button', { name: '补额', exact: true })).toBeVisible();
  await expect(page.locator('.ly-balance.is-low')).toHaveText('20鱼元');
});
