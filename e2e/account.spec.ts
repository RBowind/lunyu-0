import { expect, test } from '@playwright/test';

// 议题 14：游客 → 登录 → 补资料 → 发一轮。账号体系未定，登录由 dev 适配器静默完成。
test('游客登录后补一次资料，再发一轮', async ({ page }) => {
  test.setTimeout(120_000);

  await page.goto('/');
  await expect(page.getByText(/还可免费体验 \d+ 次/)).toBeVisible();
  await expect(page.locator('.ly-balance')).toHaveText('—鱼元');

  await page.getByRole('button', { name: '登录' }).click();
  await expect(page.locator('.ly-balance')).toHaveText('10,000鱼元');
  await expect(page.getByText(/还可免费体验/)).toHaveCount(0);
  await expect(page).toHaveURL(/\/$/);

  await page.locator('.ly-sage').first().click();
  await expect(page).toHaveURL(/\/sages\/60$/);

  const dialog = page.getByRole('dialog', { name: '补全资料' });
  await expect(dialog).toBeVisible();
  const nick = dialog.getByRole('textbox', { name: '昵称' });
  await expect(nick).toHaveAttribute('maxlength', '12');

  await nick.fill('阿鱼');
  await dialog.getByRole('radio', { name: '灯' }).click();
  await dialog.getByRole('button', { name: '完成' }).click();
  await expect(dialog).toBeHidden();

  const input = page.getByRole('textbox', { name: '说点什么' });
  await input.fill('一个人怎样才算把一件事想清楚？');
  await page.getByRole('button', { name: '发送' }).click();
  await page.waitForFunction(
    () => {
      const body = document.querySelector('.ly-turn.is-speaking .ly-turn__body');
      return body !== null && (body.textContent ?? '').length > 0;
    },
    undefined,
    { polling: 50, timeout: 30_000 },
  );

  // 刷新后账号标识与资料状态都还在，浮层不再出现；这一条应答已经计了 40 鱼元。
  await page.reload();
  await expect(page.getByRole('dialog', { name: '补全资料' })).toHaveCount(0);
  await expect(page.locator('.ly-balance')).toHaveText('9,960鱼元');
});

test('资料没填完就发送会被拦回浮层，不产生请求', async ({ page }) => {
  const roundRequests: string[] = [];
  page.on('request', (request) => {
    if (request.method() === 'POST' && /\/rounds$/.test(new URL(request.url()).pathname)) {
      roundRequests.push(request.url());
    }
  });

  await page.goto('/');
  await page.getByRole('button', { name: '登录' }).click();
  await expect(page.locator('.ly-balance')).toHaveText('10,000鱼元');

  await page.locator('.ly-sage').first().click();
  const dialog = page.getByRole('dialog', { name: '补全资料' });
  await expect(dialog).toBeVisible();
  await dialog.getByRole('button', { name: '稍后再说' }).click();
  await expect(dialog).toBeHidden();

  const input = page.getByRole('textbox', { name: '说点什么' });
  await input.fill('还没填资料就想说话。');
  await page.getByRole('button', { name: '发送' }).click();

  await expect(dialog).toBeVisible();
  expect(roundRequests).toHaveLength(0);
});
