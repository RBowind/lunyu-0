import { expect, test } from '@playwright/test';
import { useExitIP } from './fixtures/exit';

// 议题 15：游客期间发起的一轮问答，登录后认领到账号，仍在同一智者下可见。
test('登录后把游客期间发起的会话认领到账号，重复认领不再改挂', async ({ page }) => {
  test.setTimeout(180_000);

  // 游客按出口地址计次数；每次跑绑一个独立地址，重复运行不会互相挤掉。
  await useExitIP(page);
  await page.goto('/');
  await page.locator('.ly-sage').first().click();
  await expect(page).toHaveURL(/\/sages\/60$/);
  const question = `登录前问的一句 ${String(Date.now())}`;
  await page.getByRole('textbox', { name: /还剩 \d+ 次，问点要紧的/ }).fill(question);
  await page.getByRole('button', { name: '发送' }).click();
  await expect(page.getByRole('button', { name: '发送' })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText(question, { exact: true })).toBeVisible();

  const claimResponse = page.waitForResponse(
    (response) => new URL(response.url()).pathname === '/api/v1/me/claim-guest',
  );
  await page.goto('/');
  await page.getByRole('button', { name: '登录' }).click();
  const claimed = (await (await claimResponse).json()) as { claimed: number };
  expect(claimed.claimed).toBe(1);
  await expect(page.locator('.ly-balance')).toHaveText('10,000鱼元');

  await page.locator('.ly-sage').first().click();
  await expect(page).toHaveURL(/\/sages\/60$/);
  const dialog = page.getByRole('dialog', { name: '补全资料' });
  await expect(dialog).toBeVisible();
  await dialog.getByRole('textbox', { name: '昵称' }).fill('阿鱼');
  await dialog.getByRole('radio', { name: '灯' }).click();
  await dialog.getByRole('button', { name: '完成' }).click();
  await expect(dialog).toBeHidden();

  await expect(page.getByText(question, { exact: true })).toBeVisible();
  await expect(page.locator('.ly-turn__body').last()).not.toBeEmpty();

  const repeated = await page.evaluate(async () => {
    const accountRef = window.localStorage.getItem('lunyu.accountRef');
    const guestId = window.localStorage.getItem('lunyu.guestId');
    const response = await fetch('/api/v1/me/claim-guest', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer dev:${accountRef ?? ''}`,
      },
      body: JSON.stringify({ guestId }),
    });
    return (await response.json()) as { claimed: number };
  });
  expect(repeated.claimed).toBe(0);

  // 刷新后账号仍能看到这一轮问答，不需要再次认领。
  await page.reload();
  await expect(page.getByText(question, { exact: true })).toBeVisible();
});
