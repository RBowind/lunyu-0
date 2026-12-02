import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';
import { auditFocus, auditScreen, writeA11yEvidence } from './fixtures/a11y';
import { seedGroupHistory } from './fixtures/group-history';
import { GUEST_VIEWER, QUOTA_VIEWER, type InjectedFixtures } from './fixtures/home';

async function addFixtures(page: Page, fixtures: InjectedFixtures) {
  await page.addInitScript((value: InjectedFixtures) => {
    (window as unknown as { __LUNYU_TEST_FIXTURES__?: InjectedFixtures }).__LUNYU_TEST_FIXTURES__ =
      value;
  }, fixtures);
}

function report(
  label: string,
  findings: readonly { rule: string; target: string; detail: string }[],
) {
  expect(findings, label + ' 未达标：' + JSON.stringify(findings, null, 2)).toEqual([]);
}

test('首页游客态：对比度、热区、焦点环、状态文案逐项自动断言', async ({ page }) => {
  await addFixtures(page, { viewer: GUEST_VIEWER });
  await page.goto('/');
  await expect(page.getByText(/还可免费体验 \d+ 次/)).toBeVisible();

  // 状态不只靠颜色：剩余次数、余额「—」、登录按钮都用文字表达。
  await expect(page.locator('.ly-guestbar__text')).toHaveText(/还可免费体验 \d+ 次/);
  await expect(page.locator('.ly-balance')).toHaveText('—鱼元');
  await expect(page.getByRole('button', { name: '登录' })).toBeVisible();

  const screen = await auditScreen(page, '首页游客态');
  const focus = await auditFocus(page);
  console.log('首页游客态：' + JSON.stringify({ screen, focus }));
  await writeA11yEvidence('home-guest', [screen], [focus]);
  report('首页游客态', [...screen.findings, ...focus.findings]);
});

test('首页鱼元不足态：虚线说明与补额按钮有文字，不靠颜色单独表达', async ({ page }) => {
  await addFixtures(page, { viewer: QUOTA_VIEWER });
  await page.goto('/');
  await expect(page.getByText('鱼元用完了，补额后可以继续').first()).toBeVisible();

  await expect(page.locator('.ly-ask.is-dashed')).toContainText('鱼元用完了，补额后可以继续');
  await expect(page.getByRole('button', { name: '补额', exact: true })).toBeVisible();
  await expect(page.locator('.ly-balance.is-low')).toContainText('20');

  const screen = await auditScreen(page, '首页鱼元不足态');
  const focus = await auditFocus(page);
  console.log('首页鱼元不足态：' + JSON.stringify({ screen, focus }));
  await writeA11yEvidence('home-quota', [screen], [focus]);
  report('首页鱼元不足态', [...screen.findings, ...focus.findings]);
});

test('私聊空态与资料浮层：五件齐全，浮层里的选中态不只用颜色', async ({ page }) => {
  test.setTimeout(120_000);
  await page.goto('/');
  await page.getByRole('button', { name: '登录' }).click();
  await expect(page.locator('.ly-balance')).toHaveText('10,000鱼元');
  await page.locator('.ly-sage').first().click();
  await expect(page).toHaveURL(/\/sages\/\d+$/);

  const dialog = page.getByRole('dialog', { name: '补全资料' });
  await expect(dialog).toBeVisible();
  const dialogAudit = await auditScreen(page, '资料浮层');
  const dialogFocus = await auditFocus(page);

  // 选中标记同时给出 aria-checked 与非颜色的勾选符号（样式在 src/styles/app.css 收口）。
  const marks = dialog.getByRole('radio');
  await marks.first().click();
  await expect(marks.first()).toHaveAttribute('aria-checked', 'true');
  const checkContent = await marks
    .first()
    .evaluate((element) => getComputedStyle(element, '::after').content);
  expect(checkContent).toContain('✓');

  await dialog.getByRole('button', { name: '稍后再说' }).click();
  await expect(dialog).toBeHidden();
  await expect(page.locator('.ly-cover__name')).toBeVisible();
  await expect(page.locator('.ly-cover__welcome')).not.toBeEmpty();
  await expect(page.locator('.ly-question')).toHaveCount(3);

  const coverAudit = await auditScreen(page, '私聊空态');
  const coverFocus = await auditFocus(page);
  console.log('私聊：' + JSON.stringify({ dialogAudit, coverAudit }));
  await writeA11yEvidence('single', [dialogAudit, coverAudit], [dialogFocus, coverFocus]);
  report('私聊空态与资料浮层', [
    ...dialogAudit.findings,
    ...dialogFocus.findings,
    ...coverAudit.findings,
    ...coverFocus.findings,
  ]);
});

test('群聊 500 条主态与点名浮层：阵容、说话状态、浮层文字可读', async ({ page }) => {
  test.setTimeout(180_000);
  const guestId = 'a11y-' + randomUUID();
  await page.addInitScript((value) => {
    window.localStorage.setItem('lunyu.guestId', value);
  }, guestId);
  const { conversationId } = seedGroupHistory({ kind: 'guest', key: guestId });
  await page.goto('/group/' + conversationId);
  await expect(page.locator('.ly-roster__count')).toHaveText(/阵容 5 位/);
  await expect(page.locator('.ly-thread__card')).toContainText('今天的问题');
  await expect(page.locator('.ly-turn').first()).toBeVisible();

  const screen = await auditScreen(page, '群聊主态');
  const focus = await auditFocus(page);

  await page.getByRole('button', { name: '点名一位智者' }).click();
  const sheet = page.getByRole('dialog', { name: '点名一位智者' });
  await expect(sheet).toBeVisible();
  await expect(sheet).toContainText('只有被点到的一位接过这一问，阵容不变。');
  await expect(sheet.getByRole('button', { name: '取消' })).toBeVisible();
  const sheetAudit = await auditScreen(page, '点名浮层');
  const sheetFocus = await auditFocus(page);

  console.log('群聊：' + JSON.stringify({ screen, sheetAudit }));
  await writeA11yEvidence('group', [screen, sheetAudit], [focus, sheetFocus]);
  report('群聊主态与点名浮层', [
    ...screen.findings,
    ...focus.findings,
    ...sheetAudit.findings,
    ...sheetFocus.findings,
  ]);
});

test('补额抽屉：说明、输入与两个出口都可读，焦点环不被裁切', async ({ page }) => {
  await addFixtures(page, { viewer: QUOTA_VIEWER });
  await page.goto('/');
  await page.getByRole('button', { name: '补额', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: '补额' });
  await expect(drawer).toBeVisible();
  await expect(drawer).toContainText('补额走邀请码或兑换码，不设充值。一个码只能用一次。');
  await expect(drawer.getByRole('textbox', { name: '兑换码' })).toBeVisible();
  await expect(drawer.getByRole('button', { name: '取消' })).toBeVisible();
  await expect(drawer.getByRole('button', { name: '兑换' })).toBeVisible();

  const screen = await auditScreen(page, '补额抽屉');
  const focus = await auditFocus(page);
  console.log('补额抽屉：' + JSON.stringify({ screen, focus }));
  await writeA11yEvidence('topup', [screen], [focus]);
  report('补额抽屉', [...screen.findings, ...focus.findings]);
});
