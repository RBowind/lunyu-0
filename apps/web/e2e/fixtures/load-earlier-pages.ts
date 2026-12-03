import type { Page } from '@playwright/test';

export async function countMessages(page: Page): Promise<number> {
  return page.evaluate(
    () =>
      document.querySelectorAll('.ly-turn').length + document.querySelectorAll('.ly-mine').length,
  );
}

export async function loadEarlierPages(page: Page, maxPages: number): Promise<number> {
  let pages = 1;
  while (pages < maxPages) {
    const earlier = page.getByRole('button', { name: '看更早的' });
    if ((await earlier.count()) === 0) break;
    const before = await countMessages(page);
    await earlier.click();
    await page.waitForFunction(
      (expected) =>
        document.querySelectorAll('.ly-turn').length +
          document.querySelectorAll('.ly-mine').length >
        expected,
      before,
      { timeout: 30_000, polling: 50 },
    );
    pages += 1;
  }
  return pages;
}
