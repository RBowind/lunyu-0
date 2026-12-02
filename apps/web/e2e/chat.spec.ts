import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';
import { balanceFish } from './fixtures/database';
import { useExitIP } from './fixtures/exit';

const testDir = path.dirname(fileURLToPath(import.meta.url));
const artifactsDir = path.join(testDir, 'artifacts');

async function firstTextVisible(page: Page) {
  await page.waitForFunction(
    () => {
      const body = document.querySelector('.ly-turn.is-speaking .ly-turn__body');
      return body !== null && (body.textContent ?? '').length > 0;
    },
    undefined,
    { polling: 20, timeout: 10_000 },
  );
}

async function pause(page: Page, milliseconds: number) {
  await page.evaluate(async (wait) => {
    await new Promise((resolve) => {
      setTimeout(resolve, wait);
    });
  }, milliseconds);
}

async function lastReplyText(page: Page): Promise<string> {
  return (await page.locator('.ly-turn__body').last().textContent()) ?? '';
}

// 游客只有三轮免费体验；这条用例要连发五轮，先按账号进入并补一次资料。
async function signIn(page: Page) {
  await page.goto('/');
  await page.getByRole('button', { name: '登录' }).click();
  await expect(page.locator('.ly-balance')).toHaveText('10,000鱼元');
  await page.locator('.ly-sage').first().click();
  await expect(page).toHaveURL(/\/sages\/60$/);
  const dialog = page.getByRole('dialog', { name: '补全资料' });
  await expect(dialog).toBeVisible();
  await dialog.getByRole('textbox', { name: '昵称' }).fill('阿鱼');
  await dialog.getByRole('radio', { name: '灯' }).click();
  await dialog.getByRole('button', { name: '完成' }).click();
  await expect(dialog).toBeHidden();
}

test('私聊按停止后，已经出首字的那条照计 40 鱼元', async ({ page }) => {
  test.setTimeout(120_000);

  await useExitIP(page);
  await signIn(page);
  const accountRef = await page.evaluate(
    () => window.localStorage.getItem('lunyu.accountRef') ?? '',
  );
  expect(accountRef).not.toBe('');
  const before = balanceFish(accountRef);

  await page.getByRole('textbox', { name: '说点什么' }).fill('这段讲到一半我就停。');
  await page.getByRole('button', { name: '发送' }).click();
  await firstTextVisible(page);
  await page.getByRole('button', { name: '停止' }).click();
  await expect(page.getByRole('button', { name: '发送' })).toBeVisible({ timeout: 10_000 });

  // 停掉之后这条已经出了首字，按一条计费，不退。
  await expect.poll(() => balanceFish(accountRef)).toBe(before - 40);
});

test('私聊一轮逐字增长、可停止，3 次首字全部不超过 2.5 秒（样本 n=3，非 p95）', async ({
  page,
}) => {
  test.setTimeout(180_000);

  await useExitIP(page);
  await signIn(page);
  const input = page.getByRole('textbox', { name: '说点什么' });
  await expect(input).toBeVisible();
  await expect(page.locator('.ly-cover')).toBeVisible();

  const latencies: number[] = [];
  for (let run = 1; run <= 3; run += 1) {
    await input.fill(`第 ${String(run)} 问：一个人怎样才算把一件事想清楚？`);
    const startedAt = await page.evaluate(() => performance.now());
    await page.getByRole('button', { name: '发送' }).click();
    await firstTextVisible(page);
    const elapsed = await page.evaluate((start) => performance.now() - start, startedAt);
    latencies.push(elapsed);
    await expect(page.getByRole('button', { name: '发送' })).toBeVisible({ timeout: 30_000 });
    console.log(`第 ${String(run)} 轮首字：${elapsed.toFixed(0)} ms`);
  }
  // 每条应答计 40 鱼元；三轮后轮末一次性刷到 9,880，流式过程中不跳数。
  await expect(page.locator('.ly-balance')).toHaveText('9,880鱼元');

  await input.fill('再讲一层，为什么先要看清楚问题？');
  await page.getByRole('button', { name: '发送' }).click();
  await firstTextVisible(page);
  const lengths: number[] = [];
  for (let index = 0; index < 8; index += 1) {
    lengths.push(
      await page.evaluate(() => {
        const body = document.querySelector('.ly-turn.is-speaking .ly-turn__body');
        return (body?.textContent ?? '').length;
      }),
    );
    await pause(page, 120);
  }
  const distinctLengths = new Set(lengths.filter((length) => length > 0));
  console.log(`逐字增长采样：${lengths.join(', ')}`);
  expect(distinctLengths.size).toBeGreaterThanOrEqual(3);
  await expect(page.getByRole('button', { name: '发送' })).toBeVisible({ timeout: 30_000 });

  await input.fill('这段讲到一半我就停。');
  await page.getByRole('button', { name: '发送' }).click();
  await expect(page.getByRole('button', { name: '停止' })).toBeVisible();
  await firstTextVisible(page);
  await page.getByRole('button', { name: '停止' }).click();
  await expect(page.getByRole('button', { name: '发送' })).toBeVisible({ timeout: 10_000 });

  const afterStop = await lastReplyText(page);
  await pause(page, 500);
  expect(await lastReplyText(page)).toBe(afterStop);
  expect(afterStop.length).toBeGreaterThan(0);
  expect(afterStop).not.toContain('最后一层');

  // 3 个样本做不出分位数：这里只断言三次都达标，别拿最大值冒充 p95。
  const slowest = Math.max(...latencies);
  const summary = {
    method:
      'Playwright Chromium 390×844，真实 lunyu-api 与假模型（LUNYU_FAKE_FIRST_TOKEN_DELAY=400ms）；从按下发送到首个正文分片渲染计时',
    sampleSize: latencies.length,
    runsMs: latencies.map((value) => Math.round(value)),
    slowestMs: Math.round(slowest),
    thresholdMs: 2500,
    assertion: '3 次全部 ≤ 2.5s（样本 n=3，非 p95）',
  };
  await mkdir(artifactsDir, { recursive: true });
  await writeFile(path.join(artifactsDir, 'chat-latency.json'), JSON.stringify(summary, null, 2));
  await page.screenshot({ path: path.join(artifactsDir, 'chat-stream.png') });
  console.log('首字延迟测量：' + JSON.stringify(summary));

  expect(
    latencies.every((value) => value <= 2500),
    '3 次首字全部 ≤ 2.5s，实际 ' + summary.runsMs.join('/') + ' ms',
  ).toBe(true);
});
