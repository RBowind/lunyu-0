import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';
import { useExitIP } from './fixtures/exit';

// 游客只有三轮免费体验；这条用例要验扣费，先按账号进入并补一次资料。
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

function fishOf(text: string | null): number {
  return Number((text ?? '').replace(/[^0-9]/g, ''));
}

// 一轮结束前反复取座位标签：只有一处「正在说」，其余未轮到的座位是「思考中」。
async function watchSeatLabels(page: Page) {
  let maxSpeaking = 0;
  let sawSpeaking = false;
  let sawThinking = false;
  const deadline = Date.now() + 120_000;
  for (;;) {
    const snapshot = await page.evaluate(() => ({
      speaking: document.querySelectorAll('.ly-turn.is-speaking').length,
      labels: Array.from(document.querySelectorAll('.ly-turn__state')).map(
        (node) => node.textContent ?? '',
      ),
    }));
    maxSpeaking = Math.max(maxSpeaking, snapshot.speaking);
    if (snapshot.speaking > 0) sawSpeaking = true;
    if (snapshot.labels.includes('思考中')) sawThinking = true;
    // 「正在说」的数量只能等于正在说的座位数，绝不出现两处。
    expect(snapshot.labels.filter((label) => label === '正在说')).toHaveLength(snapshot.speaking);
    if (await page.getByRole('button', { name: '发送' }).isVisible()) break;
    expect(Date.now()).toBeLessThan(deadline);
    await page.evaluate(
      () =>
        new Promise((resolve) => {
          setTimeout(resolve, 50);
        }),
    );
  }
  return { maxSpeaking, sawSpeaking, sawThinking };
}

test('登录后开一轮群聊：同一时刻只有一处正在说，每位一条，余额在轮末减 40×座位数', async ({
  page,
}) => {
  test.setTimeout(180_000);

  await useExitIP(page);
  await signIn(page);
  const beforeText = (await page.locator('.ly-balance').textContent()) ?? '';
  const before = fishOf(beforeText);

  await page.goto('/');
  await page.locator('.ly-ask').click();
  await expect(page).toHaveURL(/\/group\/new$/);
  const field = page.getByRole('textbox', { name: '先写一句你想聊的话题' });
  await field.fill('一个人怎样才算真的把一件事想清楚了？');
  await page.getByRole('button', { name: '开一场' }).click();

  await expect(page).toHaveURL(/\/group\/[0-9a-f-]+$/);
  const roster = page.locator('.ly-roster__count');
  await expect(roster).toBeVisible({ timeout: 20_000 });
  const seats = Number(/\d+/.exec((await roster.textContent()) ?? '')?.[0] ?? '0');
  expect(seats).toBeGreaterThanOrEqual(3);
  expect(seats).toBeLessThanOrEqual(7);

  // 开轮后先落座，此时一位都没说完，余额还没动。
  await expect(page.locator('.ly-balance')).toHaveText(beforeText);

  const watched = await watchSeatLabels(page);
  expect(watched.sawSpeaking).toBe(true);
  expect(watched.sawThinking).toBe(true);
  expect(watched.maxSpeaking).toBe(1);

  const turns = page.locator('.ly-turn');
  await expect(turns).toHaveCount(seats);
  const bodies = await page.locator('.ly-turn__body').allTextContents();
  expect(bodies).toHaveLength(seats);
  for (const body of bodies) {
    expect(body.trim().length).toBeGreaterThan(0);
  }
  await expect(page.locator('.ly-turn__state')).toHaveCount(0);

  const after = fishOf(await page.locator('.ly-balance').textContent());
  expect(after).toBe(before - 40 * seats);
});

test('轮结清后追问沿用原阵容，点名只让被点者答一条', async ({ page }) => {
  test.setTimeout(240_000);

  await useExitIP(page);
  await signIn(page);
  await page.goto('/');
  await page.locator('.ly-ask').click();
  await expect(page).toHaveURL(/\/group\/new$/);
  await page
    .getByRole('textbox', { name: '先写一句你想聊的话题' })
    .fill('一个人怎样才算真的把一件事想清楚了？');
  await page.getByRole('button', { name: '开一场' }).click();

  const roster = page.locator('.ly-roster__count');
  await expect(roster).toBeVisible({ timeout: 20_000 });
  const seats = Number(/\d+/.exec((await roster.textContent()) ?? '')?.[0] ?? '0');
  expect(seats).toBeGreaterThanOrEqual(3);

  await watchSeatLabels(page);
  const afterFirst = fishOf(await page.locator('.ly-balance').textContent());
  await expect(page.locator('.ly-turn')).toHaveCount(seats);

  // 追问：阵容不变，全部座位重新应答，按轮末条数扣费。
  await page.getByRole('textbox', { name: '说点什么' }).fill('那要怎样才算想清楚？');
  await page.getByRole('button', { name: '发送' }).click();
  await watchSeatLabels(page);
  await expect(page.locator('.ly-turn')).toHaveCount(seats * 2);
  const afterFollowup = fishOf(await page.locator('.ly-balance').textContent());
  expect(afterFollowup).toBe(afterFirst - 40 * seats);

  // 点名：浮层只列当轮阵容，只有被点者答一条。
  await page.getByRole('button', { name: '点名一位智者' }).click();
  const sheet = page.getByRole('dialog', { name: '点名一位智者' });
  await expect(sheet).toBeVisible();
  const names = await sheet.locator('.ly-sage__name').allTextContents();
  expect(names).toHaveLength(seats);
  const picked = names[0] ?? '';
  await sheet.locator('.ly-sage').first().click();
  await expect(sheet).toBeHidden();
  await expect(page.locator('.ly-chip')).toContainText(`@${picked}`);

  await page.getByRole('textbox', { name: '说点什么' }).fill('换你来答这一问。');
  await page.getByRole('button', { name: '发送' }).click();
  await watchSeatLabels(page);
  await expect(page.locator('.ly-turn')).toHaveCount(seats * 2 + 1);
  expect(fishOf(await page.locator('.ly-balance').textContent())).toBe(afterFollowup - 40);
});
