import { defineConfig, devices } from '@playwright/test';

// E2Eテストの設定(ADR-0008)。ブラウザは、Chromium だけである。
// サーバーは、テストごとに、インメモリデータベースで起動する(tests/fixtures.ts)。
export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  // 並行して動かす数を、4までに限る。既定は、端末の、処理装置の数の半分であり、メモリの小さい端末では、
  // ブラウザと、テストごとのサーバー(秘密の変換の計算を行う)が、メモリを使い切って、テストが、時間のうちに終わらなくなる
  // (2026-12-14 に、メモリ 4 GB、処理装置 16 の端末で、8 の場合に起きた)。
  // 4 とすることは、開発者の判断(2026-12-17)である。テストごとに、ブラウザコンテキストを閉じること(tests/fixtures.ts)を、前提とする。
  workers: 4,
  forbidOnly: true,
  retries: 0,
  reporter: [['list']],
  timeout: 30_000,
  expect: { timeout: 5_000 },
  use: {
    trace: 'off',
  },
  // 表示言語ごとの組。ブラウザの言語の設定(locale)で、表示言語を決める(ML-D1)。
  // すべてのテストを、2つの表示言語で実行する(仕様「受け入れ基準」)。組の名前は、tests/texts.ts の言語の値である。
  projects: [
    { name: 'ja', use: { ...devices['Desktop Chrome'], locale: 'ja-JP' } },
    { name: 'en', use: { ...devices['Desktop Chrome'], locale: 'en-US' } },
  ],
});
