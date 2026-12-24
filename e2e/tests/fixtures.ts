// E2Eテストの、共通の部品。
//
// テストごとに、サーバーのプロセスを、空いているポートの番号、インメモリデータベース、一時的な案内の場所で起動する(WS-37)。
// 「別々のブラウザ」は、別のブラウザコンテキストで、「同じブラウザの2つのタブ」は、1つのコンテキストの、
// 2つのページで表す(ADR-0008)。
//
// 利用者は、登録とログインで用意する。登録は、画面を確かめるテストのほかでは、操作の要求を、直接送って行う
// (案内は、サーバーが書き出したファイルから読む。ADR-0014)。ログインは、画面から行う。

import { spawn } from 'node:child_process';
import { mkdtemp, readdir, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test as base, expect, type BrowserContext, type Locator, type Page } from '@playwright/test';
import { TEXTS, type Lang, type Texts } from './texts';

const SERVER_BIN = process.env.SERVER_BIN ?? '/app/server';
const STATIC_DIR = process.env.STATIC_DIR ?? '/app/dist';

// 案内の行き先に含める、アプリの場所。サーバーは、起動するまで、ポートの番号が決まらないため、決まった値を渡し、
// テストは、行き先から、場所の断片(「#」より後)だけを読んで、実際のサーバーの場所と合わせて開く。
const PUBLIC_URL = 'http://app.invalid';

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
      const response = await fetch(`${url}/api/session`);
      if (response.ok) return;
    } catch {
      // まだ、待ち受けていない。
    }
    await new Promise((resolve) => setTimeout(resolve, 20));
  }
  throw new Error(`サーバーが、時間のうちに、応答しなかった:\n${logs()}`);
}

// このテストのための、サーバー。
export type App = {
  url: string; // サーバーの場所
  guidanceDir: string; // 案内が書き出される場所
  logs: () => string; // サーバーが、それまでに書いたログ
  stop: () => Promise<void>; // サーバーのプロセスを、後始末をさせずに止める。止まるまで待つ
};

type Fixtures = {
  closeContexts: void; // すべてのテストに、自動で適用する
  app: App;
  t: Texts; // この組(project)の表示言語の文言
  ui: Ui; // この組の表示言語で、画面を操作する部品
};

export const test = base.extend<Fixtures>({
  // テストが開いたブラウザコンテキストを、テストごとに、すべて閉じる。browser.newContext() で開いたものは、
  // 閉じなければ、ブラウザが終わるまで残り、後のテストほど遅くなって、時間切れになるためである。
  closeContexts: [
    async ({ browser }, use) => {
      await use();
      await Promise.all(browser.contexts().map((context) => context.close()));
    },
    { auto: true },
  ],
  // eslint-disable-next-line no-empty-pattern
  app: async ({}, use) => {
    const guidanceDir = await mkdtemp(join(tmpdir(), 'guidance-'));
    const proc = spawn(
      SERVER_BIN,
      [
        ...['-addr', '127.0.0.1:0', '-db', ':memory:', '-static', STATIC_DIR],
        ...['-guidance-dir', guidanceDir, '-public-url', PUBLIC_URL],
      ],
      { stdio: ['ignore', 'pipe', 'pipe'] },
    );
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
    const stop = async () => {
      if (running) proc.kill('SIGKILL');
      await exited;
    };

    try {
      const url = `http://${await waitForAddress(isRunning, logs)}`;
      await waitUntilReady(url, isRunning, logs);
      await use({ url, guidanceDir, logs, stop });
    } finally {
      // テストごとの、使い捨てのサーバーであり、保管データも、メモリの中だけにある。後始末を待たずに、止める。
      await stop();
      await rm(guidanceDir, { recursive: true, force: true });
    }
  },
  // 組の名前が、表示言語である(playwright.config.ts)。
  // eslint-disable-next-line no-empty-pattern
  t: async ({}, use, testInfo) => {
    await use(TEXTS[testInfo.project.name as Lang]);
  },
  ui: async ({ t }, use) => {
    await use(uiFor(t));
  },
});

export { expect };

// --- 利用者と、登録

// 秘密は、テストのための値であり、実際の資格情報では、ない。
export type User = { contact: string; handle: string; displayName: string; secret: string };

export const ALICE: User = {
  contact: 'alice@example.com',
  handle: 'alice_01',
  displayName: 'アリス',
  secret: 'alice no aikotoba',
};
export const BOB: User = { contact: 'bob@example.com', handle: 'bob_02', displayName: 'ボブ', secret: 'bob no aikotoba' };
export const CAROL: User = {
  contact: 'carol@example.com',
  handle: 'carol_03',
  displayName: 'キャロル',
  secret: 'carol no aikotoba',
};

// 最新の案内の、内容を返す。ファイルの名前は、書いた時刻で始まるため、名前の順の、最後のものが、最新である。
export async function latestGuidance(app: App): Promise<string> {
  const names = (await readdir(app.guidanceDir)).sort();
  const latest = names.at(-1);
  if (latest === undefined) throw new Error('案内が、書き出されていない');
  return readFile(join(app.guidanceDir, latest), 'utf8');
}

// 案内の行き先から、場所の断片(「#register=<資格>」)を取り出す。
export function registrationFragment(guidance: string): string {
  return fragmentIn(guidance, /#register=\S+/);
}

// 再設定の案内の行き先から、場所の断片(「#reset=<資格>」)を取り出す。
export function resetFragment(guidance: string): string {
  return fragmentIn(guidance, /#reset=\S+/);
}

// 連絡先の変更の案内の行き先から、場所の断片(「#contact-change=<資格>」)を取り出す。
export function contactChangeFragment(guidance: string): string {
  return fragmentIn(guidance, /#contact-change=\S+/);
}

function fragmentIn(guidance: string, pattern: RegExp): string {
  const match = pattern.exec(guidance);
  if (!match) throw new Error(`案内に、行き先がない:\n${guidance}`);
  return match[0];
}

async function postJSON(app: App, path: string, body: unknown): Promise<void> {
  const response = await fetch(`${app.url}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw new Error(`${path} が、失敗した: ${response.status} ${await response.text()}`);
}

// 登録を申し込み、案内の、場所の断片を返す。画面を通さずに、操作の要求を送る。
export async function applyForRegistration(app: App, contact: string): Promise<string> {
  await postJSON(app, '/api/registrations', { contact });
  const guidance = await latestGuidance(app);
  if (!guidance.includes(`To: ${contact}\n`)) throw new Error(`最新の案内が、この連絡先のものでない:\n${guidance}`);
  return registrationFragment(guidance);
}

// 秘密の再設定を申し込み、案内の、場所の断片を返す。画面を通さずに、操作の要求を送る。
export async function applyForReset(app: App, contact: string): Promise<string> {
  await postJSON(app, '/api/secret-resets', { contact });
  const guidance = await latestGuidance(app);
  if (!guidance.includes(`To: ${contact}\n`)) throw new Error(`最新の案内が、この連絡先のものでない:\n${guidance}`);
  return resetFragment(guidance);
}

// 利用者を、登録する。画面を通さずに、操作の要求を送る。順に行う(最新の案内を、取り違えないため)。
export async function registerUsers(app: App, ...users: User[]): Promise<void> {
  for (const user of users) {
    const fragment = await applyForRegistration(app, user.contact);
    await postJSON(app, '/api/registrations/complete', {
      credential: fragment.slice('#register='.length),
      handle: user.handle,
      displayName: user.displayName,
      secret: user.secret,
    });
  }
}

// --- 画面の操作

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

// 画面を操作する部品。探す文言は、t の表示言語のものである。
// 1つのテストで、2つの表示言語の画面を扱う場合は、それぞれの言語の部品を、uiFor で作る。
export function uiFor(t: Texts) {
  function loginHeading(page: Page): Locator {
    return page.getByRole('heading', { name: t.login, exact: true });
  }

  // ログインした利用者の、表示の部分。
  function meSection(page: Page): Locator {
    return page.getByRole('region', { name: t.me });
  }

  // 連絡先の変更の欄。秘密の変更の欄と、入力の名前が重なるため、見出しで探す。
  function contactChangeSection(page: Page): Locator {
    return meSection(page).getByRole('region', { name: t.contactChange, exact: true });
  }

  // 開いてある、連絡先の変更の欄で、入力して、変更を求める。結果は、待たない。
  async function submitContactChange(page: Page, currentSecret: string, newContact: string): Promise<void> {
    const section = contactChangeSection(page);
    await section.getByLabel(t.currentSecret).fill(currentSecret);
    await section.getByLabel(t.newContact).fill(newContact);
    await section.getByRole('button', { name: t.contactChangeButton, exact: true }).click();
  }

  // 連絡先の変更の欄を開いて、変更を求め、受け付けられるまで待つ。
  async function requestContactChange(page: Page, currentSecret: string, newContact: string): Promise<void> {
    await meSection(page).getByRole('button', { name: t.openContactChange, exact: true }).click();
    await submitContactChange(page, currentSecret, newContact);
    await expect(contactChangeSection(page).getByRole('status')).toHaveText(t.contactChangeRequested);
  }

  // プロフィールの編集の欄。
  function profileEditSection(page: Page): Locator {
    return meSection(page).getByRole('region', { name: t.profileEdit, exact: true });
  }

  // プロフィールの編集の欄を開く。
  async function openProfileEdit(page: Page): Promise<void> {
    await meSection(page).getByRole('button', { name: t.openProfileEdit, exact: true }).click();
    await expect(profileEditSection(page)).toBeVisible();
  }

  // 開いてある、プロフィールの編集の欄で、入力して、保存を求める。結果は、待たない。
  async function submitProfileEdit(page: Page, handle: string, displayName: string): Promise<void> {
    const section = profileEditSection(page);
    await section.getByLabel(t.handle).fill(handle);
    await section.getByLabel(t.displayName).fill(displayName);
    await section.getByRole('button', { name: t.saveProfile, exact: true }).click();
  }

  // プロフィールの編集の欄を開いて、profile の識別名と表示名に変え、保存されるまで待つ。欄を閉じる。
  async function editProfile(page: Page, profile: User): Promise<void> {
    await openProfileEdit(page);
    await submitProfileEdit(page, profile.handle, profile.displayName);
    const section = profileEditSection(page);
    await expect(section.getByRole('status')).toHaveText(t.profileSaved);
    await section.getByRole('button', { name: t.closeProfileEdit, exact: true }).click();
  }

  // 本人のプロフィールとして、user の表示名と識別名が示されるまで待つ。
  async function expectMe(page: Page, user: User): Promise<void> {
    await expect(meSection(page).locator('.display-name')).toHaveText(user.displayName);
    await expect(meSection(page).locator('.handle')).toHaveText(user.handle);
  }

  // アプリを開く。ログイン状態がないブラウザでは、ログインの画面が示される。
  async function openLoginScreen(context: BrowserContext, app: App): Promise<Page> {
    const page = await context.newPage();
    await page.goto(app.url);
    await expect(loginHeading(page)).toBeVisible();
    return page;
  }

  // ログインの画面で、入力して、ログインを求める。結果は、待たない。
  async function submitLogin(page: Page, contact: string, secret: string): Promise<void> {
    await page.getByLabel(t.contact).fill(contact);
    await page.getByLabel(t.secret).fill(secret);
    await page.getByRole('button', { name: t.login, exact: true }).click();
  }

  // ログインの画面から、ログインする。配信の接続が、受け付けられるまで待つ。
  async function loginOn(page: Page, user: User): Promise<void> {
    const wait = await streamAccepted(page);
    await submitLogin(page, user.contact, user.secret);
    await wait();
    await expect(meSection(page)).toContainText(user.handle);
  }

  // アプリを開いて、ログインする。
  async function login(context: BrowserContext, app: App, user: User): Promise<Page> {
    const page = await openLoginScreen(context, app);
    await loginOn(page, user);
    return page;
  }

  // ログイン済みのブラウザで、新しいタブに、アプリを開く。ログインは、求められない。配信の接続が、受け付けられるまで待つ。
  async function openLoggedInTab(context: BrowserContext, app: App, user: User): Promise<Page> {
    const page = await context.newPage();
    const wait = await streamAccepted(page);
    await page.goto(app.url);
    await wait();
    await expect(meSection(page)).toContainText(user.handle);
    return page;
  }

  // 相手の識別名を入力して、会話を開くことを求める。結果は、待たない。
  async function submitPartner(page: Page, handle: string): Promise<void> {
    await page.getByLabel(t.partnerHandle).fill(handle);
    await page.getByRole('button', { name: t.openConversation }).click();
  }

  // 相手を特定して、会話を開く(開き直す)。履歴の応答が、届くまで待つ。
  async function openPartner(page: Page, partner: User): Promise<void> {
    const history = page.waitForResponse(
      (response) => response.request().method() === 'GET' && /\/api\/partners\/[^/]+\/messages$/.test(response.url()),
    );
    await submitPartner(page, partner.handle);
    await history;
    await expect(page.getByRole('heading', { name: t.conversationWith(partner.displayName) })).toBeVisible();
  }

  // アプリを開き、ログインして、相手との会話を開く。
  async function openConversation(context: BrowserContext, app: App, user: User, partner: User): Promise<Page> {
    const page = await login(context, app, user);
    await openPartner(page, partner);
    return page;
  }

  function messageList(page: Page): Locator {
    return page.getByRole('list', { name: t.messages });
  }

  // 完了したメッセージ(保管した順の位置を持つもの)。
  function messages(page: Page): Locator {
    return messageList(page).locator('li[data-position]');
  }

  // 完了を待っている、または、完了しなかった送信。
  function outgoing(page: Page): Locator {
    return messageList(page).locator('li[data-status]');
  }

  function bodyInput(page: Page): Locator {
    return page.getByRole('textbox', { name: t.body });
  }

  // 本文を入力して、送信する。
  async function send(page: Page, body: string): Promise<void> {
    await bodyInput(page).fill(body);
    await page.getByRole('button', { name: t.send, exact: true }).click();
  }

  // 完了したメッセージの本文を、示されている順に、文字のまま返す。
  async function bodies(page: Page): Promise<string[]> {
    return messages(page)
      .locator('.body')
      .evaluateAll((elements) => elements.map((element) => element.textContent ?? ''));
  }

  // 完了したメッセージの本文が、expected の通りに(順序を含めて)示されるまで待つ。
  async function expectBodies(page: Page, expected: string[]): Promise<void> {
    await expect.poll(() => bodies(page)).toEqual(expected);
  }

  // 会話の一覧の部分(見出しで探す)と、会話の並び。
  function conversationSection(page: Page): Locator {
    return page.getByRole('region', { name: t.conversations });
  }

  function conversationList(page: Page): Locator {
    return page.getByRole('list', { name: t.conversations });
  }

  // 一覧の会話の、表示名と識別名を、並びの順に返す。
  async function listed(page: Page): Promise<string[]> {
    return conversationList(page)
      .getByRole('button')
      .evaluateAll((buttons) =>
        buttons.map(
          (b) => `${b.querySelector('.display-name')?.textContent ?? ''} ${b.querySelector('.handle')?.textContent ?? ''}`,
        ),
      );
  }

  // 一覧に、partners が、この順に示されるまで待つ。表示名と識別名を、確かめる。
  async function expectConversations(page: Page, partners: User[]): Promise<void> {
    await expect.poll(() => listed(page)).toEqual(partners.map((p) => `${p.displayName} ${p.handle}`));
  }

  // 一覧の、相手との会話に示された、プレゼンス。
  function presenceInList(page: Page, partner: User): Locator {
    return conversationList(page).getByRole('button').filter({ hasText: partner.handle }).locator('.presence');
  }

  // 開いている会話に示された、相手のプレゼンス。
  function presenceInConversation(page: Page, partner: User): Locator {
    return page.getByRole('region', { name: t.conversationWith(partner.displayName) }).locator('.presence');
  }

  // 一覧から、会話を開く。履歴の応答が、届くまで待つ。
  async function openFromList(page: Page, partner: User): Promise<void> {
    const history = page.waitForResponse(
      (response) => response.request().method() === 'GET' && /\/api\/partners\/[^/]+\/messages$/.test(response.url()),
    );
    await conversationList(page).getByRole('button').filter({ hasText: partner.handle }).click();
    await history;
    await expect(page.getByRole('heading', { name: t.conversationWith(partner.displayName) })).toBeVisible();
  }

  return {
    loginHeading,
    meSection,
    contactChangeSection,
    submitContactChange,
    requestContactChange,
    profileEditSection,
    openProfileEdit,
    submitProfileEdit,
    editProfile,
    expectMe,
    openLoginScreen,
    submitLogin,
    loginOn,
    login,
    openLoggedInTab,
    submitPartner,
    openPartner,
    openConversation,
    messageList,
    messages,
    outgoing,
    bodyInput,
    send,
    bodies,
    expectBodies,
    conversationSection,
    conversationList,
    listed,
    expectConversations,
    presenceInList,
    presenceInConversation,
    openFromList,
  };
}

export type Ui = ReturnType<typeof uiFor>;

// 端末に届いた、配信のデータを、すべて記録する。画面に示されたかどうかに、依らない。
// 届いていることを示す合図は、記録しない。届いた件数を確かめるテストが、接続から10秒を超えると、合図で失敗するためである。
export function recordStreamFrames(page: Page): string[] {
  const frames: string[] = [];
  page.on('websocket', (socket) => {
    socket.on('framereceived', (frame) => {
      const payload = typeof frame.payload === 'string' ? frame.payload : frame.payload.toString('utf8');
      if (payload !== '{"type":"alive"}') frames.push(payload);
    });
  });
  return frames;
}

// 動作検証の手順(README「101件のメッセージを用意する」)と同じ要求を、ページの中から送る。
// ログインしたタブの、一覧の先頭の会話の相手へ、count 件を、アプリの通常の送信の要求で送る。
// 本文は、「メッセージ first」から、番号を1つずつ増やす。1人が、送信の上限(1分に60回)を超えない件数で使う。
export async function sendFromPage(page: Page, first: number, count: number): Promise<void> {
  await page.evaluate(
    async ([first, count]) => {
      const { session } = await (await fetch('/api/session')).json();
      const headers = { 'Content-Type': 'application/json', 'X-Session-Mark': session.mark };
      const { conversations } = await (await fetch('/api/conversations', { headers })).json();
      const partner = conversations[0].partner.id;
      for (let i = first; i < first + count; i++) {
        const response = await fetch(`/api/partners/${partner}/messages`, {
          method: 'POST',
          headers,
          body: JSON.stringify({ sendId: crypto.randomUUID(), body: `メッセージ ${i}` }),
        });
        if (!response.ok) throw new Error(`メッセージ ${i}: ${response.status}`);
      }
    },
    [first, count],
  );
}
