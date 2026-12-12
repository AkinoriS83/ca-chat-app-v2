import { defineConfig, devices } from '@playwright/test';

// E2Eテストの設定(ADR-0008)。ブラウザは、Chromium だけである。
// サーバーは、テストごとに、インメモリデータベースで起動する(tests/fixtures.ts)。
export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  forbidOnly: true,
  retries: 0,
  reporter: [['list']],
  timeout: 30_000,
  expect: { timeout: 5_000 },
  use: {
    trace: 'off',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
});
