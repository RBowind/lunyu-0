import type { Page } from '@playwright/test';

// 网关会给每个请求注入出口地址；端到端里按运行生成一个独立地址，避免同一出口的计数互相影响。
export function uniqueExitIP(): string {
  const value = Math.floor(Math.random() * 65536);
  return `10.77.${String(value % 256)}.${String(Math.floor(value / 256))}`;
}

// 绑定本用例的出口地址，返回实际使用的地址。
export async function useExitIP(page: Page, ip: string = uniqueExitIP()): Promise<string> {
  await page.route('**/api/v1/**', async (route) => {
    await route.continue({
      headers: { ...route.request().headers(), 'x-forwarded-for': ip },
    });
  });
  return ip;
}
