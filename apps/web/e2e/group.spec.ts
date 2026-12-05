import { expect, test } from '@playwright/test';
import { useExitIP } from './fixtures/exit';

test('首页提题后开一轮群聊：匹配定阵容，按座位逐位应答', async ({ page }) => {
  test.setTimeout(180_000);

  // 游客按出口地址计次数；每次跑绑一个独立地址，重复运行不会互相挤掉。
  await useExitIP(page);
  await page.goto('/');
  await page.locator('.ly-ask').click();
  await expect(page).toHaveURL(/\/group\/new$/);
  await expect(page.getByRole('heading', { name: '开一场圆桌' })).toBeVisible();

  const field = page.getByRole('textbox', { name: '先写一句你想聊的话题' });
  await field.fill('一个人怎样才算真的把一件事想清楚了？');
  await page.getByRole('button', { name: '开一场' }).click();

  await expect(page).toHaveURL(/\/group\/[0-9a-f-]+$/);
  const rosterCount = page.locator('.ly-roster__count');
  await expect(rosterCount).toBeVisible({ timeout: 20_000 });
  await expect(rosterCount).toHaveText('阵容 8 位');
  const seats = 8;
  await expect(page.locator('.ly-roster__stack img')).toHaveCount(8);
  await expect(page.locator('.ly-roster__source')).toHaveText('九个海域中，八海各一位');

  await expect(page.getByText('0 位')).toHaveCount(0);
  await expect(page.locator('.ly-thread__card')).toContainText('今天的问题');

  await expect(page.getByRole('button', { name: '发送' })).toBeVisible({ timeout: 90_000 });

  const turns = page.locator('.ly-turn');
  await expect(turns).toHaveCount(seats);
  const bodies = await page.locator('.ly-turn__body').allTextContents();
  expect(bodies).toHaveLength(seats);
  for (const body of bodies) {
    expect(body.trim().length).toBeGreaterThan(0);
  }
  await expect(page.locator('.ly-turn__state')).toHaveCount(0);
  await expect(page.locator('.ly-roster__count')).toHaveText('阵容 8 位');
});
