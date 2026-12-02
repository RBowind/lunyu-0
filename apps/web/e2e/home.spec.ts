import { expect, test } from '@playwright/test';

test('首页主态用真实目录渲染，进私聊再回首页只请求一次目录', async ({ page }) => {
  const directoryRequests: string[] = [];
  page.on('request', (request) => {
    if (new URL(request.url()).pathname === '/api/v1/sages') {
      directoryRequests.push(request.url());
    }
  });

  await page.goto('/');

  await expect(
    page.getByRole('heading', { level: 1, name: '把最伟大的头脑请到同一张桌前' }),
  ).toBeVisible();
  // 新访客先是游客态，登录后原地取到账号余额，仍是同一页。
  await page.getByRole('button', { name: '登录' }).click();
  await expect(page.getByText('10,000')).toBeVisible();
  await expect(page.getByText('阵容 5 位')).toBeVisible();
  await expect(page.getByRole('button', { name: '全部 43 位' })).toBeVisible();
  await expect(page.locator('.ly-sage')).toHaveCount(12);
  await expect(page.locator('.ly-sage').first()).toContainText('悉达多-乔达摩');
  await expect(page.locator('.ly-sage').first()).toContainText('前480 — 前400');
  expect(directoryRequests).toHaveLength(1);

  await page.locator('.ly-sage').first().click();
  await expect(page).toHaveURL(/\/sages\/60$/);
  await expect(page.getByRole('textbox', { name: '说点什么' })).toBeVisible();
  expect(directoryRequests).toHaveLength(1);

  await page.getByRole('link', { name: '返回' }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.locator('.ly-sage')).toHaveCount(12);
  expect(directoryRequests).toHaveLength(1);
});
