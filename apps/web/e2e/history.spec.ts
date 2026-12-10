import { expect, test } from '@playwright/test';
import type { Page, Response } from '@playwright/test';
import { useExitIP } from './fixtures/exit';

const conversationURL = /\/api\/v1\/conversations$/;

async function openFirstSage(page: Page): Promise<Response> {
  await page.goto('/');
  const opened = page.waitForResponse(
    (response) =>
      conversationURL.test(new URL(response.url()).pathname) &&
      response.request().method() === 'POST',
  );
  await page.locator('.ly-sage').first().click();
  await expect(page).toHaveURL(/\/sages\/60$/);
  return opened;
}

test('再次进入同一智者取最近活跃会话并加载历史', async ({ page }) => {
  test.setTimeout(120_000);

  await useExitIP(page);
  const first = await openFirstSage(page);
  const firstBody = (await first.json()) as { conversationId: string };
  expect(firstBody.conversationId).toBeTruthy();

  const question = `回来找你的第 ${String(Date.now())} 句`;
  const input = page.getByRole('textbox', { name: /还剩 \d+ 次，问点要紧的/ });
  await expect(input).toBeVisible();
  await input.fill(question);
  await page.getByRole('button', { name: '发送' }).click();
  await expect(page.getByRole('button', { name: '发送' })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText(question, { exact: true })).toBeVisible();
  const reply = await page.locator('.ly-turn__body').last().textContent();
  expect((reply ?? '').length).toBeGreaterThan(0);

  const reopened = page.waitForResponse(
    (response) =>
      conversationURL.test(new URL(response.url()).pathname) &&
      response.request().method() === 'POST',
  );
  await page.reload();
  const reopenedBody = (await (await reopened).json()) as {
    conversationId: string;
    created: boolean;
  };

  expect(reopenedBody.created).toBe(false);
  expect(reopenedBody.conversationId).toBe(firstBody.conversationId);

  await expect(page.getByText(question, { exact: true })).toBeVisible();
  await expect(page.locator('.ly-turn__body').last()).toHaveText(reply ?? '');
  await expect(page.locator('.ly-cover')).toHaveCount(0);
});
