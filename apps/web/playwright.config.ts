import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
import { resolveE2eDatabaseUrl } from './e2e/fixtures/database';

// 默认端口与库给单机串行用；并行开多个工作树时用环境变量各用一份，避免互相干扰。
const API_PORT = process.env.LUNYU_E2E_API_PORT ?? '18080';
const WEB_PORT = process.env.LUNYU_E2E_WEB_PORT ?? '4173';
// 缺省只连专用库；指到开发库会让一次 pnpm e2e 写脏手工验证的数据。
const DATABASE_URL = resolveE2eDatabaseUrl();

const API_URL = `http://127.0.0.1:${API_PORT}/api/v1/sages`;
const API_DIR = fileURLToPath(new URL('../../services/api', import.meta.url));
const WEB_URL = `http://127.0.0.1:${WEB_PORT}`;

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : [['list']],
  use: {
    baseURL: WEB_URL,
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium' }],
  webServer: [
    {
      command: `LUNYU_HTTP_ADDR=127.0.0.1:${API_PORT} LUNYU_DATABASE_URL='${DATABASE_URL}' LUNYU_AUTO_MIGRATE=true LUNYU_DEV_AUTH=true go run ./cmd/lunyu-api`,
      cwd: API_DIR,
      url: API_URL,
      // 不复用已有进程：端口上残留的旧二进制会让测试打到旧代码上而看起来仍是绿的。
      reuseExistingServer: false,
      timeout: 120_000,
    },
    {
      command: `npx -y pnpm@12.25.1 exec vite build && npx -y pnpm@12.25.1 exec vite preview --port ${WEB_PORT} --strictPort`,
      url: WEB_URL,
      reuseExistingServer: false,
      timeout: 180_000,
    },
  ],
});
