import { expect, test } from '@playwright/test';
import {
  insertInviteCode,
  insertRedeemCode,
  setBalanceFish,
  voidInviteCode,
} from './fixtures/database';
import { uniqueExitIP } from './fixtures/exit';

// 议题 16：补额走邀请码与兑换码，没有付费入口。
const API_PORT = process.env.LUNYU_E2E_API_PORT ?? '18080';
const API_URL = 'http://127.0.0.1:' + API_PORT + '/api/v1';

function uniqueCode(prefix: string): string {
  return prefix + '-' + String(Date.now()) + '-' + String(Math.floor(Math.random() * 10_000));
}

function authHeaders(accountRef: string): Record<string, string> {
  return {
    Authorization: 'Bearer dev:' + accountRef,
    'Content-Type': 'application/json',
    // 限流按出口计数，每个用例换一个出口，重复运行不互相挤占额度。
    'X-Forwarded-For': uniqueExitIP(),
  };
}

test('首页鱼元不足态打开补额抽屉，兑换邀请码后余额立即恢复', async ({ page }) => {
  test.setTimeout(120_000);
  const code = uniqueCode('INVITE-E2E');
  insertInviteCode(code);

  await page.goto('/');
  await page.getByRole('button', { name: '登录' }).click();
  await expect(page.locator('.ly-balance')).toHaveText('10,000鱼元');

  const accountRef = await page.evaluate(
    () => window.localStorage.getItem('lunyu.accountRef') ?? '',
  );
  expect(accountRef).not.toBe('');
  setBalanceFish(accountRef, 20);
  await page.reload();

  await expect(page.getByText('鱼元用完了，补额后可以继续').first()).toBeVisible();
  await page.getByRole('button', { name: '补额', exact: true }).click();

  const drawer = page.getByRole('dialog', { name: '补额' });
  await expect(drawer).toBeVisible();
  await expect(
    drawer.getByText('补额走邀请码或兑换码，不设充值。一个码只能用一次。'),
  ).toBeVisible();
  await expect(drawer.getByText(/购买/)).toHaveCount(0);
  await expect(drawer.getByRole('button', { name: /充值/ })).toHaveCount(0);

  await drawer.getByRole('textbox', { name: '兑换码' }).fill(code.toLowerCase());
  await drawer.getByRole('button', { name: '兑换' }).click();

  await expect(
    drawer.getByText('补额成功，入账 50,000 鱼元，当前余额 50,020 鱼元。'),
  ).toBeVisible();
  await drawer.getByRole('button', { name: '完成' }).click();

  await expect(page.locator('.ly-balance')).toHaveText('50,020鱼元');
  await expect(page.getByRole('button', { name: '组一场' })).toBeVisible();
  await expect(page.getByText('鱼元用完了，补额后可以继续')).toHaveCount(0);

  // 同一个邀请码对同一账号只能用一次：再次进入补额抽屉会被拒。
  setBalanceFish(accountRef, 20);
  await page.reload();
  await page.getByRole('button', { name: '补额', exact: true }).click();
  const again = page.getByRole('dialog', { name: '补额' });
  await again.getByRole('textbox', { name: '兑换码' }).fill(code);
  await again.getByRole('button', { name: '兑换' }).click();
  await expect(again.getByRole('alert')).toHaveText('这个码已经用过了');
  await expect(again.getByRole('textbox', { name: '兑换码' })).toBeVisible();
});

test('兑换码全局只能用一次，另一个账号再用被拒', async ({ request }) => {
  test.setTimeout(60_000);
  const code = uniqueCode('REDEEM-E2E');
  insertRedeemCode(code);
  const firstRef = 'e2e-redeem-a-' + String(Date.now());
  const secondRef = 'e2e-redeem-b-' + String(Date.now());

  const first = await request.post(API_URL + '/codes/redeem', {
    headers: authHeaders(firstRef),
    data: { code: code.toLowerCase() },
  });
  expect(first.status()).toBe(200);
  expect(await first.json()).toEqual({ amountFish: 10_000, balanceFish: 20_000, kind: 'redeem' });

  const me = await request.get(API_URL + '/me', { headers: authHeaders(firstRef) });
  expect(me.status()).toBe(200);
  expect(((await me.json()) as { balanceFish: number }).balanceFish).toBe(20_000);

  const second = await request.post(API_URL + '/codes/redeem', {
    headers: authHeaders(secondRef),
    data: { code },
  });
  expect(second.status()).toBe(409);
  expect((await second.json()) as { code: string }).toMatchObject({ code: 'CODE_USED' });
});

test('不存在的码与作废的码都返回 404，失败不写流水', async ({ request }) => {
  test.setTimeout(60_000);
  const voided = uniqueCode('INVITE-VOID');
  insertInviteCode(voided);
  voidInviteCode(voided);
  const accountRef = 'e2e-redeem-404-' + String(Date.now());

  const missing = await request.post(API_URL + '/codes/redeem', {
    headers: authHeaders(accountRef),
    data: { code: 'NO-SUCH-CODE' },
  });
  expect(missing.status()).toBe(404);
  expect((await missing.json()) as { code: string }).toMatchObject({ code: 'CODE_INVALID' });

  const invalid = await request.post(API_URL + '/codes/redeem', {
    headers: authHeaders(accountRef),
    data: { code: voided },
  });
  expect(invalid.status()).toBe(404);
  expect((await invalid.json()) as { code: string }).toMatchObject({ code: 'CODE_INVALID' });

  const me = await request.get(API_URL + '/me', { headers: authHeaders(accountRef) });
  expect(((await me.json()) as { balanceFish: number }).balanceFish).toBe(10_000);
});
