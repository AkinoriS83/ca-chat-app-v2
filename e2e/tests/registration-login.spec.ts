// 登録、ログイン、ログアウト、相手の特定(UC-01〜UC-03、UC-08)。

import type { Page } from '@playwright/test';
import {
  ALICE,
  BOB,
  type App,
  type User,
  expect,
  expectBodies,
  latestGuidance,
  login,
  loginHeading,
  loginOn,
  meSection,
  messages,
  openLoggedInTab,
  openLoginScreen,
  openPartner,
  registerUsers,
  registrationFragment,
  send,
  submitLogin,
  submitPartner,
  test,
} from './fixtures';

// ログインの画面から、登録を申し込み、案内の、場所の断片を返す。
async function requestRegistration(page: Page, app: App, contact: string): Promise<string> {
  await page.getByRole('button', { name: '登録の申し込みへ' }).click();
  await page.getByLabel('メールアドレス').fill(contact);
  await page.getByRole('button', { name: '登録を申し込む' }).click();
  await expect(page.getByRole('status')).toContainText('案内を送りました');
  const guidance = await latestGuidance(app);
  expect(guidance).toContain(`宛先: ${contact}\n`);
  return registrationFragment(guidance);
}

async function fillRegistration(page: Page, handle: string, displayName: string, secret: string): Promise<void> {
  await page.getByLabel('識別名').fill(handle);
  await page.getByLabel('表示名').fill(displayName);
  await page.getByLabel('パスワード').fill(secret);
  await page.getByRole('button', { name: '登録する' }).click();
}

test('RL-01、RL-02: 申し込み、案内の行き先を、別のブラウザで開いて、登録を完了し、ログインできる', async ({ browser, app }) => {
  const applicant = await openLoginScreen(await browser.newContext(), app);

  // 完了の前は、ログインできない。
  await submitLogin(applicant, ALICE.contact, ALICE.secret);
  await expect(applicant.getByRole('alert')).toHaveText('メールアドレスか、パスワードが違います');

  const fragment = await requestRegistration(applicant, app, ALICE.contact);
  const credential = fragment.slice('#register='.length);

  // 申し込んだものとは、別のブラウザで、行き先を開く。
  const context = await browser.newContext();
  const page = await context.newPage();
  const requested: string[] = [];
  page.on('request', (request) => requested.push(request.url()));
  await page.goto(`${app.url}/${fragment}`);
  await expect(page.getByRole('heading', { name: '登録', exact: true })).toBeVisible();
  // 秘密の入力欄は、入力した文字を、隠す。
  await expect(page.getByLabel('パスワード')).toHaveAttribute('type', 'password');

  await fillRegistration(page, ALICE.handle, ALICE.displayName, ALICE.secret);
  await expect(page.getByRole('status')).toHaveText('登録が完了しました。ログインしてください');

  // 資格は、要求の場所に、含まれない(場所の断片は、サーバーへ送られない)。サーバーのログにも、現れない。
  expect(requested.length).toBeGreaterThan(0);
  expect(requested.filter((url) => url.includes(credential) || url.includes('register='))).toEqual([]);
  expect(app.logs()).not.toContain(credential);

  // 完了では、ログイン状態は、与えられない。ログインの画面へ移って、ログインする。
  expect(await context.cookies()).toEqual([]);
  await page.getByRole('button', { name: 'ログインの画面へ' }).click();
  await expect(loginHeading(page)).toBeVisible();
  expect(new URL(page.url()).hash).toBe('');
  await loginOn(page, ALICE);
  await expect(meSection(page)).toContainText(ALICE.displayName);

  // 使用済みの案内は、使えない。
  const again = await (await browser.newContext()).newPage();
  await again.goto(`${app.url}/${fragment}`);
  await expect(again.getByRole('alert')).toContainText('この案内は、使えません');
});

test('RL-05: 9文字の秘密と、「-」を含む識別名は、拒否され、同じ案内のまま、入力し直せる', async ({ browser, app }) => {
  const applicant = await openLoginScreen(await browser.newContext(), app);
  const fragment = await requestRegistration(applicant, app, BOB.contact);

  const page = await (await browser.newContext()).newPage();
  await page.goto(`${app.url}/${fragment}`);
  await fillRegistration(page, 'bob-02', BOB.displayName, '123456789');
  // 正しくない項目が、すべて、条件とともに示される。
  await expect(page.getByRole('alert')).toHaveText([
    '識別名は、3〜20文字の、英字の小文字、数字、「_」で入力してください',
    'パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください',
  ]);

  // 同じ案内のまま、入力し直す。
  await fillRegistration(page, BOB.handle, BOB.displayName, BOB.secret);
  await expect(page.getByRole('status')).toHaveText('登録が完了しました。ログインしてください');
});

test('RL-12、RL-20、RL-21: ログインすると、本人のプロフィールが示され、相手を特定して、会話を開き、送信できる', async ({
  browser,
  app,
}) => {
  await registerUsers(app, ALICE, BOB);
  const bob = await login(await browser.newContext(), app, BOB);

  // 連絡先の大文字と小文字は、区別されない。
  const alice = await openLoginScreen(await browser.newContext(), app);
  await loginOn(alice, { ...ALICE, contact: 'Alice@Example.COM' });
  await expect(meSection(alice)).toContainText(ALICE.displayName);
  await expect(meSection(alice)).toContainText(ALICE.handle);
  // 相手を特定するまでは、会話と、入力を示さない。
  await expect(alice.getByRole('textbox', { name: '本文' })).toHaveCount(0);

  // 識別名の一部、存在しない識別名、自分の識別名では、会話を開けない(RL-22)。
  for (const handle of ['bob', 'nobody_99', 'bob-02']) {
    await submitPartner(alice, handle);
    await expect(alice.getByRole('alert')).toHaveText('利用者が、見つかりません');
    await expect(alice.getByRole('textbox', { name: '本文' })).toHaveCount(0);
  }
  await submitPartner(alice, ALICE.handle);
  await expect(alice.getByRole('alert')).toHaveText('自分自身は、相手にできません');

  // 大文字で入力しても、特定できる。成立していない会話には、メッセージがないことが示される。
  await openPartner(alice, { ...BOB, handle: 'BOB_02' });
  await expect(alice.getByText(BOB.handle, { exact: true })).toBeVisible();
  await expect(alice.getByText('メッセージは、まだありません')).toBeVisible();

  // 特定しただけ、会話を開いただけでは、会話は成立しない。ボブの側でも、メッセージがないことが示される。
  await openPartner(bob, ALICE);
  await expect(bob.getByText('メッセージは、まだありません')).toBeVisible();

  await send(alice, 'はじめまして');
  await expectBodies(bob, ['はじめまして']);
  await expect(messages(bob).nth(0).locator('.sender')).toHaveText(ALICE.displayName);
  // 既にある会話を開くと、履歴が示される。
  await openPartner(alice, BOB);
  await expectBodies(alice, ['はじめまして']);
});

test('RL-13: ログインしたブラウザでは、新しいタブ、開き直したタブ、閉じて開き直したブラウザで、ログインし直さずに使える', async ({
  browser,
  app,
}) => {
  await registerUsers(app, ALICE, BOB);
  const context = await browser.newContext();
  const first = await login(context, app, ALICE);

  // 資格は、画面の上で動くプログラムから、読めない。ブラウザを閉じても残る、期限のある Cookie である。
  expect(await first.evaluate(() => document.cookie)).toBe('');
  const cookies = await context.cookies();
  expect(cookies).toHaveLength(1);
  expect(cookies[0]).toMatchObject({ name: 'chat_session', httpOnly: true, sameSite: 'Strict', path: '/' });
  const days = (cookies[0]!.expires - Date.now() / 1000) / (24 * 60 * 60);
  expect(days).toBeGreaterThan(13.9);
  expect(days).toBeLessThanOrEqual(14);

  // 新しいタブ。配信の接続にも、資格が付く(ADR-0013)。
  const second = await openLoggedInTab(context, app, ALICE);
  await openPartner(second, BOB);
  // 開き直したタブ。
  await first.reload();
  await expect(meSection(first)).toContainText(ALICE.handle);
  await expect(loginHeading(first)).toHaveCount(0);

  // ブラウザを閉じて、開き直す(保持された Cookie を引き継いだ、新しいブラウザコンテキスト)。
  const state = await context.storageState();
  await context.close();
  const reopened = await browser.newContext({ storageState: state });
  await openLoggedInTab(reopened, app, ALICE);

  // ほかのサイトから開いたページの中からの要求にも、資格が付く(SameSite=Strict のもとで。ADR-0013)。
  // localhost と 127.0.0.1 は、別のサイトである。
  const fromOtherSite = await reopened.newPage();
  await fromOtherSite.goto(app.url.replace('127.0.0.1', 'localhost'));
  await expect(loginHeading(fromOtherSite)).toBeVisible();
  await fromOtherSite.evaluate((url) => {
    const link = document.createElement('a');
    link.href = url;
    link.textContent = 'アプリを開く';
    document.body.append(link);
    link.click();
  }, app.url);
  await expect(meSection(fromOtherSite)).toContainText(ALICE.handle);
});

test('RL-18、RL-19: 2つのタブの一方でログアウトすると、両方のタブが、操作なしに、ログインの画面に替わり、資格は残らない', async ({
  browser,
  app,
}) => {
  await registerUsers(app, ALICE, BOB);
  const bob = await login(await browser.newContext(), app, BOB);
  await openPartner(bob, ALICE);
  await send(bob, 'ログアウトの前のメッセージ');

  const context = await browser.newContext();
  const first = await login(context, app, ALICE);
  await openPartner(first, BOB);
  const second = await openLoggedInTab(context, app, ALICE);
  await openPartner(second, BOB);
  await expectBodies(second, ['ログアウトの前のメッセージ']);
  const copied = await context.cookies();

  await first.getByRole('button', { name: 'ログアウト' }).click();

  // 両方のタブが、ログインの画面に替わり、示していた内容が消える。2つ目のタブは、操作していない。
  for (const page of [first, second]) {
    await expect(loginHeading(page)).toBeVisible();
    await expect(page.getByText('ログアウトの前のメッセージ')).toHaveCount(0);
    await expect(page.getByText(ALICE.handle)).toHaveCount(0);
  }
  // ログアウトしたブラウザに、資格は残らない。開き直しても、ログインを求められる。
  expect(await context.cookies()).toEqual([]);
  await second.reload();
  await expect(loginHeading(second)).toBeVisible();

  // ログアウトの前に、写し取った資格を示しても、使えない。
  const thief = await browser.newContext();
  await thief.addCookies(copied);
  await openLoginScreen(thief, app);

  // ログアウトの後のメッセージは、ログアウトしたタブには、届かない。ログインし直すと、履歴として読める。
  await send(bob, 'ログアウトの後のメッセージ');
  await loginOn(first, ALICE);
  await openPartner(first, BOB);
  await expectBodies(first, ['ログアウトの前のメッセージ', 'ログアウトの後のメッセージ']);
});

test('RL-18: ログインの画面を示す2つのタブで、順にログインすると、先にログインしたタブは、操作なしに、ログインの画面に替わる', async ({
  browser,
  app,
}) => {
  await registerUsers(app, ALICE, BOB);
  const context = await browser.newContext();
  const first = await openLoginScreen(context, app);
  const second = await openLoginScreen(context, app);

  await loginOn(first, ALICE);
  await openPartner(first, BOB);
  await send(first, '先にログインしたタブの内容');
  await expectBodies(first, ['先にログインしたタブの内容']);

  // 後のタブで、同じ利用者が、ログインする。
  await loginOn(second, ALICE);
  await expect(loginHeading(first)).toBeVisible();
  await expect(first.getByText('先にログインしたタブの内容')).toHaveCount(0);

  // 後のログイン状態だけが、有効に残る。先のタブは、開き直すと、後のログイン状態で使える。
  await openPartner(second, BOB);
  await expectBodies(second, ['先にログインしたタブの内容']);
  await first.reload();
  await expect(meSection(first)).toContainText(ALICE.handle);
});

test('RL-29: 画面の記述として解釈されうる表示名が、文字として示される', async ({ browser, app }) => {
  const mallory: User = {
    contact: 'mallory@example.com',
    handle: 'mallory_99',
    // 表示名は、30文字までである。
    displayName: '<img src=x onerror=alert(1)>',
    secret: 'mallory no aikotoba',
  };
  await registerUsers(app, ALICE, mallory);

  const malloryPage = await login(await browser.newContext(), app, mallory);
  const alice = await login(await browser.newContext(), app, ALICE);
  for (const page of [malloryPage, alice]) {
    page.on('dialog', () => {
      throw new Error('表示名が、プログラムとして実行された');
    });
  }
  // 本人の表示、会話の見出し、送信者の表示の、どれでも、入力された通りの文字として示される。
  await expect(meSection(malloryPage).locator('.display-name')).toHaveText(mallory.displayName);
  await openPartner(alice, mallory);
  await openPartner(malloryPage, ALICE);
  await send(malloryPage, 'こんにちは');
  await expectBodies(alice, ['こんにちは']);
  await expect(messages(alice).nth(0).locator('.sender')).toHaveText(mallory.displayName);

  for (const page of [malloryPage, alice]) {
    // 表示名から、要素が作られていない。
    await expect(page.locator('main img')).toHaveCount(0);
  }
});
