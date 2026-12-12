// E2Eテストの、共通の部品。
//
// テストごとに、サーバーのプロセスを、空いているポートの番号と、インメモリデータベースで起動する(WS-37)。
// 「別々のブラウザ」は、別のブラウザコンテキストで、「同じブラウザの2つの端末」は、1つのコンテキストの、
// 2つのページで表す(ADR-0008)。

import { spawn } from 'node:child_process';
import { test as base, expect, type BrowserContext, type Locator, type Page } from '@playwright/test';

const SERVER_BIN = process.env.SERVER_BIN ?? '/app/server';
const STATIC_DIR = process.env.STATIC_DIR ?? '/app/dist';

// サーバーが、ログに書いた、待ち受けのアドレスを読み取る。ポートの番号は、サーバーが、空いているものを選ぶ
// (-addr に、番号 0 を指定する)。テストの側で、先に番号を選ぶと、並行するテストと、重なることがあるためである。
async function waitForAddress(isRunning: () => boolean, logs: () => string): Promise<string> {
  const deadline = Date.now() + 10_000;
  while (Date.now() < deadline) {
    const match = /addr=(127\.0\.0\.1:\d+)/.exec(logs());
    if (match?.[1]) return match[1];
    if (!isRunning()) break;
    await new Promise((resolve) => setTimeout(resolve, 20));
  }
  throw new Error(`サーバーが、起動しなかった:\n${logs()}`);
}

async function waitUntilReady(url: string, isRunning: () => boolean, logs: () => string): Promise<void> {
  const deadline = Date.now() + 10_000;
  while (Date.now() < deadline) {
    if (!isRunning()) throw new Error(`サーバーが、止まった:\n${logs()}`);
    try {
      const response = await fetch(`${url}/api/users`);
      if (response.ok) return;
    } catch {
      // まだ、待ち受けていない。
    }
    await new Promise((resolve) => setTimeout(resolve, 20));
  }
  throw new Error(`サーバーが、時間のうちに、応答しなかった:\n${logs()}`);
}

type Fixtures = {
  // このテストのための、サーバーの場所。
  appURL: string;
};

export const test = base.extend<Fixtures>({
  // eslint-disable-next-line no-empty-pattern
  appURL: async ({}, use) => {
    const proc = spawn(SERVER_BIN, ['-addr', '127.0.0.1:0', '-db', ':memory:', '-static', STATIC_DIR], {
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    let output = '';
    proc.stdout.on('data', (chunk) => (output += chunk));
    proc.stderr.on('data', (chunk) => (output += chunk));
    let running = true;
    const exited = new Promise<void>((resolve) => {
      proc.on('exit', () => {
        running = false;
        resolve();
      });
    });
    const isRunning = () => running;
    const logs = () => output;

    try {
      const url = `http://${await waitForAddress(isRunning, logs)}`;
      await waitUntilReady(url, isRunning, logs);
      await use(url);
    } finally {
      // テストごとの、使い捨てのサーバーであり、保管データも、メモリの中だけにある。後始末を待たずに、止める。
      proc.kill('SIGKILL');
      await exited;
    }
  },
});

export { expect };

// 配信の接続が、受け付けられるまで待つための約束を返す。操作の前に、呼ぶ。
// サーバーは、配信の宛先として登録した後に、接続を受け付けるため、受け付けられた時点で、配信が届く状態になっている。
async function streamAccepted(page: Page): Promise<() => Promise<void>> {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Network.enable');
  const accepted = new Promise<void>((resolve) => {
    cdp.on('Network.webSocketHandshakeResponseReceived', () => resolve());
  });
  return async () => {
    await accepted;
    await cdp.detach();
  };
}

// アプリを開く。
export async function openApp(context: BrowserContext, appURL: string): Promise<Page> {
  const page = await context.newPage();
  await page.goto(appURL);
  await expect(userButtons(page)).toHaveCount(3);
  return page;
}

export function userButtons(page: Page): Locator {
  return page.getByRole('region', { name: '利用者の選択' }).getByRole('button');
}

export function partnerButtons(page: Page): Locator {
  return page.getByRole('region', { name: '相手の候補' }).getByRole('button');
}

// 利用者を選ぶ(選び直す)。配信の接続が、受け付けられるまで待つ。
export async function selectUser(page: Page, name: string): Promise<void> {
  const wait = await streamAccepted(page);
  await userButtons(page).filter({ hasText: name }).click();
  await wait();
}

// 相手を選んで、会話を開く(開き直す)。履歴の応答が、届くまで待つ。
export async function selectPartner(page: Page, name: string): Promise<void> {
  const history = page.waitForResponse(
    (response) => response.request().method() === 'GET' && /\/api\/partners\/[^/]+\/messages$/.test(response.url()),
  );
  await partnerButtons(page).filter({ hasText: name }).click();
  await history;
  await expect(page.getByRole('heading', { name: `${name} との会話` })).toBeVisible();
}

// アプリを開き、利用者と、相手を選ぶ。
export async function openConversation(
  context: BrowserContext,
  appURL: string,
  user: string,
  partner: string,
): Promise<Page> {
  const page = await openApp(context, appURL);
  await selectUser(page, user);
  await selectPartner(page, partner);
  return page;
}

export function messageList(page: Page): Locator {
  return page.getByRole('list', { name: 'メッセージ' });
}

// 完了したメッセージ(保管した順の位置を持つもの)。
export function messages(page: Page): Locator {
  return messageList(page).locator('li[data-position]');
}

// 完了を待っている、または、完了しなかった送信。
export function outgoing(page: Page): Locator {
  return messageList(page).locator('li[data-status]');
}

export function bodyInput(page: Page): Locator {
  return page.getByRole('textbox', { name: '本文' });
}

// 本文を入力して、送信する。
export async function send(page: Page, body: string): Promise<void> {
  await bodyInput(page).fill(body);
  await page.getByRole('button', { name: '送信', exact: true }).click();
}

// 完了したメッセージの本文を、示されている順に、文字のまま返す。
export async function bodies(page: Page): Promise<string[]> {
  return messages(page)
    .locator('.body')
    .evaluateAll((elements) => elements.map((element) => element.textContent ?? ''));
}

// 完了したメッセージの本文が、expected の通りに(順序を含めて)示されるまで待つ。
export async function expectBodies(page: Page, expected: string[]): Promise<void> {
  await expect.poll(() => bodies(page)).toEqual(expected);
}
