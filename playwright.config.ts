import { defineConfig } from '@playwright/test';

// 默认端口与库给单机串行用；并行开多个工作树时用环境变量各用一份，避免互相干扰。
const API_PORT = process.env.LUNYU_E2E_API_PORT ?? '18080';
const WEB_PORT = process.env.LUNYU_E2E_WEB_PORT ?? '4173';
const DATABASE_URL =
  process.env.LUNYU_E2E_DATABASE_URL ??
  'postgres://born@127.0.0.1:5432/lunyu_dev?sslmode=disable';

const API_URL = `http://127.0.0.1:${API_PORT}/api/v1/sages`;
const WEB_URL = `http://127.0.0.1:${WEB_PORT}`;

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: [['list']],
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
      command:
        `LUNYU_HTTP_ADDR=127.0.0.1:${API_PORT} LUNYU_DATABASE_URL='${DATABASE_URL}' LUNYU_AUTO_MIGRATE=true go run ./cmd/lunyu-api`,
      url: API_URL,
      reuseExistingServer: true,
      timeout: 120_000,
    },
    {
      command: `npx -y pnpm@12.25.1 exec vite build && npx -y pnpm@12.25.1 exec vite preview --port ${WEB_PORT} --strictPort`,
      url: WEB_URL,
      reuseExistingServer: true,
      timeout: 180_000,
    },
  ],
});
