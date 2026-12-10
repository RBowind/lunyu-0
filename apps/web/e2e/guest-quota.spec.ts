import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';
import { GUEST_VIEWER } from './fixtures/home';

async function addGuestViewer(page: Page) {
  await page.addInitScript((viewer) => {
    (window as unknown as { __LUNYU_TEST_FIXTURES__?: unknown }).__LUNYU_TEST_FIXTURES__ = {
      viewer,
    };
  }, GUEST_VIEWER);
}

// 网关会给每个请求注入出口地址；端到端里按运行生成一个独立地址，避免上一轮的计数影响下一次。
function uniqueExitIP(): string {
  const value = Math.floor(Math.random() * 65536);
  return `10.77.${String(value % 256)}.${String(Math.floor(value / 256))}`;
}

async function routeExitIP(page: Page, ip: string) {
  await page.route('**/api/v1/conversations/*/rounds', async (route) => {
    await route.continue({
      headers: { ...route.request().headers(), 'x-forwarded-for': ip },
    });
  });
}

async function openGuestChat(page: Page) {
  await page.goto('/');
  await page.locator('.ly-sage').first().click();
  await expect(page).toHaveURL(/\/sages\/\d+$/);
  await expect(page.getByRole('textbox', { name: /还剩 \d+ 次，问点要紧的/ })).toBeVisible();
}

async function sendRound(page: Page, text: string) {
  await page.getByRole('textbox', { name: /还剩 \d+ 次，问点要紧的/ }).fill(text);
  await page.getByRole('button', { name: '发送' }).click();
  await expect(page.getByRole('button', { name: '停止' })).toBeVisible();
  await expect(page.getByRole('button', { name: '发送' })).toBeVisible({ timeout: 30_000 });
}

async function expectExhaustedDialog(page: Page) {
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible({ timeout: 15_000 });
  await expect(dialog.getByText('免费体验用完了')).toBeVisible();
  await expect(dialog.getByRole('button')).toHaveCount(1);
  await expect(dialog.getByRole('button', { name: '去登录' })).toBeVisible();
  await expect(page.getByText('这一轮没接住，已写的内容都留着。')).toHaveCount(0);
}

test('游客进私聊：顶部提醒条写明剩余次数并可登录，输入位占位写剩余次数', async ({ page }) => {
  await routeExitIP(page, uniqueExitIP());
  await addGuestViewer(page);
  await page.goto('/');
  await page.locator('.ly-sage').first().click();
  await expect(page).toHaveURL(/\/sages\/\d+$/);

  await expect(page.locator('.ly-guestbar')).toContainText(
    /还剩 \d+ 次免费对话。登录后这些对话留在账号里/,
  );
  await expect(page.getByRole('button', { name: '登录' })).toBeVisible();
  const input = page.getByRole('textbox', { name: /还剩 \d+ 次，问点要紧的/ });
  await expect(input).toBeVisible();
  await expect(input).toHaveAttribute('placeholder', /还剩 \d+ 次，问点要紧的/);
  // 发送按钮仍叫「发送」：输入框与按钮不同名。
  await expect(page.getByRole('button', { name: '发送' })).toBeVisible();
});

test.describe('游客次数', () => {
  test('同一设备连发三轮后第四轮被拒，清空本地存储也不恢复', async ({ page }) => {
    test.setTimeout(180_000);
    await routeExitIP(page, uniqueExitIP());
    await addGuestViewer(page);
    await openGuestChat(page);

    for (let round = 1; round <= 3; round += 1) {
      await sendRound(page, `第 ${String(round)} 问：一个人怎样才算把一件事想清楚？`);
    }

    await page
      .getByRole('textbox', { name: /还剩 \d+ 次，问点要紧的/ })
      .fill('第四问：还能再问吗？');
    const refusal = page.waitForResponse(
      (response) => response.url().includes('/rounds') && response.request().method() === 'POST',
    );
    await page.getByRole('button', { name: '发送' }).click();
    const response = await refusal;
    expect(response.status()).toBe(429);
    expect(await response.json()).toMatchObject({ code: 'GUEST_EXHAUSTED' });
    await expectExhaustedDialog(page);
    await expect(page.getByText('第四问：还能再问吗？')).toHaveCount(0);

    await page.evaluate(() => {
      window.localStorage.clear();
    });
    await page.reload();
    await openGuestChat(page);
    await page.getByRole('textbox', { name: /还剩 \d+ 次，问点要紧的/ }).fill('清空本地存储后再问');
    await page.getByRole('button', { name: '发送' }).click();
    await expectExhaustedDialog(page);
    await expect(page.getByText('清空本地存储后再问')).toHaveCount(0);
  });
});
