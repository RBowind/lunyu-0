import { defineConfig } from '@playwright/test';

const API_URL = 'http://127.0.0.1:18080/api/v1/sages';
const WEB_URL = 'http://127.0.0.1:4173';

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
        "LUNYU_HTTP_ADDR=127.0.0.1:18080 LUNYU_DATABASE_URL='postgres://born@127.0.0.1:5432/lunyu_dev?sslmode=disable' go run ./cmd/lunyu-api",
      url: API_URL,
      reuseExistingServer: true,
      timeout: 120_000,
    },
    {
      command: 'npx -y pnpm@12.25.1 exec vite build && npx -y pnpm@12.25.1 exec vite preview',
      url: WEB_URL,
      reuseExistingServer: true,
      timeout: 180_000,
    },
  ],
});
