// 登録、ログイン、ログアウト、相手の特定(UC-01〜UC-03、UC-08)。

import type { Page } from '@playwright/test';
import { LOCALES, otherTexts, type Texts } from './texts';
import {
  ALICE,
  BOB,
  type App,
  type User,
  expect,
  latestGuidance,
  registerUsers,
  registrationFragment,
  test,
} from './fixtures';

// ログインの画面から、登録を申し込み、案内の、場所の断片を返す。
// 案内は、画面の表示言語で書かれる(ML-13。端末が、申し込みに、表示言語を添える)。
async function requestRegistration(page: Page, app: App, contact: string, t: Texts): Promise<string> {
  await page.getByRole('button', { name: t.toRequest }).click();
  await page.getByLabel(t.contact).fill(contact);
  await page.getByRole('button', { name: t.requestButton }).click();
  await expect(page.getByRole('status')).toContainText(t.accepted);
  const guidance = await latestGuidance(app);
  expect(guidance).toContain(`To: ${contact}\n`);
  expect(guidance).toContain(`Subject: ${t.subjectRegistration}\n`);
  return registrationFragment(guidance);
}

async function fillRegistration(page: Page, handle: string, displayName: string, secret: string, t: Texts): Promise<void> {
  await page.getByLabel(t.handle).fill(handle);
  await page.getByLabel(t.displayName).fill(displayName);
  await page.getByLabel(t.secret).fill(secret);
  await page.getByRole('button', { name: t.register }).click();
}

test('RL-01、RL-02: 申し込み、案内の行き先を、別のブラウザで開いて、登録を完了し、ログインできる', async ({ browser, app, ui, t }) => {
  const applicant = await ui.openLoginScreen(await browser.newContext(), app);

  // 完了の前は、ログインできない。
  await ui.submitLogin(applicant, ALICE.contact, ALICE.secret);
  await expect(applicant.getByRole('alert')).toHaveText(t.loginFailed);

  const fragment = await requestRegistration(applicant, app, ALICE.contact, t);
  const credential = fragment.slice('#register='.length);

  // 申し込んだものとは、別のブラウザで、行き先を開く。
  const context = await browser.newContext();
  const page = await context.newPage();
  const requested: string[] = [];
  page.on('request', (request) => requested.push(request.url()));
  await page.goto(`${app.url}/${fragment}`);
  await expect(page.getByRole('heading', { name: t.registration, exact: true })).toBeVisible();
  // 秘密の入力欄は、入力した文字を、隠す。
  await expect(page.getByLabel(t.secret)).toHaveAttribute('type', 'password');

  await fillRegistration(page, ALICE.handle, ALICE.displayName, ALICE.secret, t);
  await expect(page.getByRole('status')).toHaveText(t.completed);

  // 資格は、要求の場所に、含まれない(場所の断片は、サーバーへ送られない)。サーバーのログにも、現れない。
  expect(requested.length).toBeGreaterThan(0);
  expect(requested.filter((url) => url.includes(credential) || url.includes('register='))).toEqual([]);
  expect(app.logs()).not.toContain(credential);

  // 完了では、ログイン状態は、与えられない。ログインの画面へ移って、ログインする。
  expect(await context.cookies()).toEqual([]);
  await page.getByRole('button', { name: t.toLogin }).click();
  await expect(ui.loginHeading(page)).toBeVisible();
  expect(new URL(page.url()).hash).toBe('');
  await ui.loginOn(page, ALICE);
  await expect(ui.meSection(page)).toContainText(ALICE.displayName);

  // 使用済みの案内は、使えない。案内の言語と異なる表示言語の端末で開くと、画面は、その端末の表示言語で示される(ML-13)。
  const other = otherTexts(t);
  const again = await (await browser.newContext({ locale: LOCALES[other.lang] })).newPage();
  await again.goto(`${app.url}/${fragment}`);
  await expect(again.getByRole('alert')).toContainText(other.invalid);
});

test('RL-05: 9文字の秘密と、「-」を含む識別名は、拒否され、同じ案内のまま、入力し直せる', async ({ browser, app, ui, t }) => {
  const applicant = await ui.openLoginScreen(await browser.newContext(), app);
  const fragment = await requestRegistration(applicant, app, BOB.contact, t);

  const page = await (await browser.newContext()).newPage();
  await page.goto(`${app.url}/${fragment}`);
  await fillRegistration(page, 'bob-02', BOB.displayName, '123456789', t);
  // 正しくない項目が、すべて、条件とともに示される。
  await expect(page.getByRole('alert')).toHaveText([t.fieldHandle, t.fieldSecret]);

  // 同じ案内のまま、入力し直す。
  await fillRegistration(page, BOB.handle, BOB.displayName, BOB.secret, t);
  await expect(page.getByRole('status')).toHaveText(t.completed);
});

test('RL-12、RL-20、RL-21: ログインすると、本人のプロフィールが示され、相手を特定して、会話を開き、送信できる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  await registerUsers(app, ALICE, BOB);
  const bob = await ui.login(await browser.newContext(), app, BOB);

  // 連絡先の大文字と小文字は、区別されない。
  const alice = await ui.openLoginScreen(await browser.newContext(), app);
  await ui.loginOn(alice, { ...ALICE, contact: 'Alice@Example.COM' });
  await expect(ui.meSection(alice)).toContainText(ALICE.displayName);
  await expect(ui.meSection(alice)).toContainText(ALICE.handle);
  // 相手を特定するまでは、会話と、入力を示さない。
  await expect(alice.getByRole('textbox', { name: t.body })).toHaveCount(0);

  // 識別名の一部、存在しない識別名、自分の識別名では、会話を開けない(RL-22)。
  for (const handle of ['bob', 'nobody_99', 'bob-02']) {
    await ui.submitPartner(alice, handle);
    await expect(alice.getByRole('alert')).toHaveText(t.partnerNotFound);
    await expect(alice.getByRole('textbox', { name: t.body })).toHaveCount(0);
  }
  await ui.submitPartner(alice, ALICE.handle);
  await expect(alice.getByRole('alert')).toHaveText(t.partnerIsSelf);

  // 大文字で入力しても、特定できる。成立していない会話には、メッセージがないことが示される。
  await ui.openPartner(alice, { ...BOB, handle: 'BOB_02' });
  await expect(alice.getByText(BOB.handle, { exact: true })).toBeVisible();
  await expect(alice.getByText(t.empty)).toBeVisible();

  // 特定しただけ、会話を開いただけでは、会話は成立しない。ボブの側でも、メッセージがないことが示される。
  await ui.openPartner(bob, ALICE);
  await expect(bob.getByText(t.empty)).toBeVisible();

  await ui.send(alice, 'はじめまして');
  await ui.expectBodies(bob, ['はじめまして']);
  await expect(ui.messages(bob).nth(0).locator('.sender')).toHaveText(ALICE.displayName);
  // 既にある会話を開くと、履歴が示される。
  await ui.openPartner(alice, BOB);
  await ui.expectBodies(alice, ['はじめまして']);
});

test('RL-13: ログインしたブラウザでは、新しいタブ、開き直したタブ、閉じて開き直したブラウザで、ログインし直さずに使える', async ({
  browser,
  app,
  ui,
}) => {
  await registerUsers(app, ALICE, BOB);
  const context = await browser.newContext();
  const first = await ui.login(context, app, ALICE);

  // 資格は、画面の上で動くプログラムから、読めない。ブラウザを閉じても残る、期限のある Cookie である。
  expect(await first.evaluate(() => document.cookie)).toBe('');
  const cookies = await context.cookies();
  expect(cookies).toHaveLength(1);
  expect(cookies[0]).toMatchObject({ name: 'chat_session', httpOnly: true, sameSite: 'Strict', path: '/' });
  const days = (cookies[0]!.expires - Date.now() / 1000) / (24 * 60 * 60);
  expect(days).toBeGreaterThan(13.9);
  expect(days).toBeLessThanOrEqual(14);

  // 新しいタブ。配信の接続にも、資格が付く(ADR-0013)。
  const second = await ui.openLoggedInTab(context, app, ALICE);
  await ui.openPartner(second, BOB);
  // 開き直したタブ。
  await first.reload();
  await expect(ui.meSection(first)).toContainText(ALICE.handle);
  await expect(ui.loginHeading(first)).toHaveCount(0);

  // ブラウザを閉じて、開き直す(保持された Cookie を引き継いだ、新しいブラウザコンテキスト)。
  const state = await context.storageState();
  await context.close();
  const reopened = await browser.newContext({ storageState: state });
  await ui.openLoggedInTab(reopened, app, ALICE);

  // ほかのサイトから開いたページの中からの要求にも、資格が付く(SameSite=Strict のもとで。ADR-0013)。
  // localhost と 127.0.0.1 は、別のサイトである。
  const fromOtherSite = await reopened.newPage();
  await fromOtherSite.goto(app.url.replace('127.0.0.1', 'localhost'));
  await expect(ui.loginHeading(fromOtherSite)).toBeVisible();
  await fromOtherSite.evaluate((url) => {
    const link = document.createElement('a');
    link.href = url;
    link.textContent = 'アプリを開く';
    document.body.append(link);
    link.click();
  }, app.url);
  await expect(ui.meSection(fromOtherSite)).toContainText(ALICE.handle);
});

test('RL-18、RL-19: 2つのタブの一方でログアウトすると、両方のタブが、操作なしに、ログインの画面に替わり、資格は残らない', async ({
  browser,
  app,
  ui,
  t,
}) => {
  await registerUsers(app, ALICE, BOB);
  const bob = await ui.login(await browser.newContext(), app, BOB);
  await ui.openPartner(bob, ALICE);
  await ui.send(bob, 'ログアウトの前のメッセージ');

  const context = await browser.newContext();
  const first = await ui.login(context, app, ALICE);
  await ui.openPartner(first, BOB);
  const second = await ui.openLoggedInTab(context, app, ALICE);
  await ui.openPartner(second, BOB);
  await ui.expectBodies(second, ['ログアウトの前のメッセージ']);
  const copied = await context.cookies();

  await first.getByRole('button', { name: t.logout }).click();

  // 両方のタブが、ログインの画面に替わり、示していた内容が消える。2つ目のタブは、操作していない。
  for (const page of [first, second]) {
    await expect(ui.loginHeading(page)).toBeVisible();
    await expect(page.getByText('ログアウトの前のメッセージ')).toHaveCount(0);
    await expect(page.getByText(ALICE.handle)).toHaveCount(0);
  }
  // ログアウトしたブラウザに、資格は残らない。開き直しても、ログインを求められる。
  expect(await context.cookies()).toEqual([]);
  await second.reload();
  await expect(ui.loginHeading(second)).toBeVisible();

  // ログアウトの前に、写し取った資格を示しても、使えない。
  const thief = await browser.newContext();
  await thief.addCookies(copied);
  await ui.openLoginScreen(thief, app);

  // ログアウトの後のメッセージは、ログアウトしたタブには、届かない。ログインし直すと、履歴として読める。
  await ui.send(bob, 'ログアウトの後のメッセージ');
  await ui.loginOn(first, ALICE);
  await ui.openPartner(first, BOB);
  await ui.expectBodies(first, ['ログアウトの前のメッセージ', 'ログアウトの後のメッセージ']);
});

test('RL-18: ログインの画面を示す2つのタブで、順にログインすると、先にログインしたタブは、操作なしに、ログインの画面に替わる', async ({
  browser,
  app,
  ui,
}) => {
  await registerUsers(app, ALICE, BOB);
  const context = await browser.newContext();
  const first = await ui.openLoginScreen(context, app);
  const second = await ui.openLoginScreen(context, app);

  await ui.loginOn(first, ALICE);
  await ui.openPartner(first, BOB);
  await ui.send(first, '先にログインしたタブの内容');
  await ui.expectBodies(first, ['先にログインしたタブの内容']);

  // 後のタブで、同じ利用者が、ログインする。
  await ui.loginOn(second, ALICE);
  await expect(ui.loginHeading(first)).toBeVisible();
  await expect(first.getByText('先にログインしたタブの内容')).toHaveCount(0);

  // 後のログイン状態だけが、有効に残る。先のタブは、開き直すと、後のログイン状態で使える。
  await ui.openPartner(second, BOB);
  await ui.expectBodies(second, ['先にログインしたタブの内容']);
  await first.reload();
  await expect(ui.meSection(first)).toContainText(ALICE.handle);
});

test('RL-29: 画面の記述として解釈されうる表示名が、文字として示される', async ({ browser, app, ui }) => {
  const mallory: User = {
    contact: 'mallory@example.com',
    handle: 'mallory_99',
    // 表示名は、30文字までである。
    displayName: '<img src=x onerror=alert(1)>',
    secret: 'mallory no aikotoba',
  };
  await registerUsers(app, ALICE, mallory);

  const malloryPage = await ui.login(await browser.newContext(), app, mallory);
  const alice = await ui.login(await browser.newContext(), app, ALICE);
  for (const page of [malloryPage, alice]) {
    page.on('dialog', () => {
      throw new Error('表示名が、プログラムとして実行された');
    });
  }
  // 本人の表示、会話の見出し、送信者の表示、会話の一覧の、どれでも、入力された通りの文字として示される。
  await expect(ui.meSection(malloryPage).locator('.display-name')).toHaveText(mallory.displayName);
  await ui.openPartner(alice, mallory);
  await ui.openPartner(malloryPage, ALICE);
  await ui.send(malloryPage, 'こんにちは');
  await ui.expectBodies(alice, ['こんにちは']);
  await expect(ui.messages(alice).nth(0).locator('.sender')).toHaveText(mallory.displayName);
  // 会話の一覧でも、同じである(CL-22)。
  await expect(ui.conversationList(alice).locator('.display-name')).toHaveText([mallory.displayName]);

  for (const page of [malloryPage, alice]) {
    // 表示名から、要素が作られていない。
    await expect(page.locator('main img')).toHaveCount(0);
  }
});
