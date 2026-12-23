// 秘密の再設定と変更(UC-04、UC-07)。上限、資格の期限、競合に依る基準は、サーバーのテストで確かめる。

import type { Page } from '@playwright/test';
import { LOCALES, otherTexts, type Texts } from './texts';
import {
  ALICE,
  BOB,
  type User,
  applyForReset,
  expect,
  latestGuidance,
  recordStreamFrames,
  registerUsers,
  resetFragment,
  test,
} from './fixtures';

// 秘密を置き換えた後の、アリス。
const RENEWED: User = { ...ALICE, secret: 'alice no atarashii aikotoba' };

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB);
});

async function submitReset(page: Page, secret: string, t: Texts): Promise<void> {
  await page.getByLabel(t.newSecret).fill(secret);
  await page.getByRole('button', { name: t.resetButton, exact: true }).click();
}

async function submitChange(page: Page, currentSecret: string, newSecret: string, t: Texts): Promise<void> {
  await page.getByLabel(t.currentSecret).fill(currentSecret);
  await page.getByLabel(t.newSecret).fill(newSecret);
  await page.getByRole('button', { name: t.changeButton, exact: true }).click();
}

test('SR-01、SR-02、SR-06、SR-08、SR-15: 申し込み、案内の行き先を、別のブラウザで開いて、再設定を完了すると、すべての端末が、ログインの画面に替わり、新しい秘密でだけ、ログインできる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  // アリスは、1つ目の端末で、ボブとの会話を開いている。
  const context = await browser.newContext();
  const first = await ui.openLoginScreen(context, app);
  const frames = recordStreamFrames(first);
  await ui.loginOn(first, ALICE);
  await ui.openPartner(first, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  const copied = await context.cookies();

  // ログインの画面から進んで、申し込む。連絡先の大文字と小文字は、区別されない。
  const applicant = await ui.openLoginScreen(await browser.newContext(), app);
  await applicant.getByRole('button', { name: t.toReset }).click();
  await expect(applicant.getByRole('heading', { name: t.resetRequest, exact: true })).toBeVisible();
  await applicant.getByLabel(t.contact).fill('Alice@Example.COM');
  await applicant.getByRole('button', { name: t.resetRequestButton }).click();
  await expect(applicant.getByRole('status')).toContainText(t.accepted);

  // 案内は、画面の表示言語で書かれ、識別名と、表示名を含まない。
  const guidance = await latestGuidance(app);
  expect(guidance).toContain(`To: ${ALICE.contact}\n`);
  expect(guidance).toContain(`Subject: ${t.subjectReset}\n`);
  expect(guidance).not.toContain(ALICE.handle);
  expect(guidance).not.toContain(ALICE.displayName);
  const fragment = resetFragment(guidance);
  const credential = fragment.slice('#reset='.length);

  // 申し込みだけでは、何も変わらない。以前の秘密で、2つ目の端末からログインでき、1つ目の端末にも、届き続ける。
  const second = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  await ui.send(bob, '再設定の前のメッセージ');
  await ui.expectBodies(first, ['再設定の前のメッセージ']);
  await ui.expectBodies(second, ['再設定の前のメッセージ']);

  // 案内の言語と異なる表示言語の端末で開くと、画面は、その端末の表示言語で示される。
  const other = otherTexts(t);
  const elsewhere = await (await browser.newContext({ locale: LOCALES[other.lang] })).newPage();
  await elsewhere.goto(`${app.url}/${fragment}`);
  await expect(elsewhere.getByRole('heading', { name: other.reset, exact: true })).toBeVisible();
  await expect(elsewhere.getByLabel(other.newSecret)).toBeVisible();

  // 申し込んだものとは、別のブラウザで、行き先を開く。
  const opened = await browser.newContext();
  const page = await opened.newPage();
  const requested: string[] = [];
  page.on('request', (request) => requested.push(request.url()));
  await page.goto(`${app.url}/${fragment}`);
  await expect(page.getByRole('heading', { name: t.reset, exact: true })).toBeVisible();
  await expect(page.getByLabel(t.newSecret)).toHaveAttribute('type', 'password');

  // 9文字の秘密と、以前の秘密と同じ秘密は、拒否される。ログイン状態は、無効にならず、同じ案内のまま、入力し直せる。
  for (const secret of ['123456789', ALICE.secret]) {
    const answered = page.waitForResponse((response) => response.url().endsWith('/api/secret-resets/complete'));
    await submitReset(page, secret, t);
    expect((await answered).status()).toBe(422);
    await expect(page.getByRole('alert')).toHaveText(t.resetSecretInvalid);
  }
  await expect(ui.meSection(first)).toContainText(ALICE.handle);

  await submitReset(page, RENEWED.secret, t);
  await expect(page.getByRole('status')).toHaveText(t.resetCompleted);

  // 資格は、要求の場所と、サーバーのログに、現れない。
  expect(requested.length).toBeGreaterThan(0);
  expect(requested.filter((url) => url.includes(credential) || url.includes('reset='))).toEqual([]);
  expect(app.logs()).not.toContain(credential);

  // 2つの端末が、操作なしに、ログインの画面に替わり、示していた内容が消える。写し取った資格も、使えない。
  for (const device of [first, second]) {
    await expect(ui.loginHeading(device)).toBeVisible();
    await expect(device.getByText('再設定の前のメッセージ')).toHaveCount(0);
    await expect(device.getByText(ALICE.handle)).toHaveCount(0);
  }
  const thief = await browser.newContext();
  await thief.addCookies(copied);
  await ui.openLoginScreen(thief, app);

  // 完了では、ログイン状態は、与えられない。以前の秘密では、ログインできず、新しい秘密で、ログインできる。
  expect(await opened.cookies()).toEqual([]);
  await page.getByRole('button', { name: t.toLogin }).click();
  await expect(ui.loginHeading(page)).toBeVisible();
  expect(new URL(page.url()).hash).toBe('');
  await ui.submitLogin(page, ALICE.contact, ALICE.secret);
  await expect(page.getByRole('alert')).toHaveText(t.loginFailed);
  await ui.loginOn(page, RENEWED);

  // 再設定の後のメッセージは、無効になった端末には、届かない。
  await ui.openPartner(page, BOB);
  await ui.send(bob, '再設定の後のメッセージ');
  await ui.expectBodies(page, ['再設定の前のメッセージ', '再設定の後のメッセージ']);
  expect(frames.some((frame) => frame.includes('再設定の前のメッセージ'))).toBe(true);
  expect(frames.filter((frame) => frame.includes('再設定の後のメッセージ'))).toEqual([]);

  // 使用済みの案内は、使えない。
  await elsewhere.reload();
  await expect(elsewhere.getByRole('alert')).toContainText(other.invalid);
});

test('SR-02、SR-15: ログインしているブラウザで行き先を開いても、再設定を完了できる。無効になるのは、再設定した利用者のログイン状態だけである', async ({
  browser,
  app,
  ui,
  t,
}) => {
  // ボブがログインしているブラウザで、アリスの案内の行き先を開く。ボブのログイン状態は、有効なまま残る。
  const bobContext = await browser.newContext();
  const bob = await ui.openConversation(bobContext, app, BOB, ALICE);
  const onBob = await bobContext.newPage();
  await onBob.goto(`${app.url}/${await applyForReset(app, ALICE.contact)}`);
  await submitReset(onBob, RENEWED.secret, t);
  await expect(onBob.getByRole('status')).toHaveText(t.resetCompleted);

  const context = await browser.newContext();
  const alice = await ui.login(context, app, RENEWED);
  await ui.openPartner(alice, BOB);
  await ui.send(alice, 'アリスからのメッセージ');
  await ui.expectBodies(bob, ['アリスからのメッセージ']);
  await ui.send(bob, 'ボブからのメッセージ');
  await ui.expectBodies(alice, ['アリスからのメッセージ', 'ボブからのメッセージ']);

  // アリスがログインしているブラウザで、開く。そのブラウザのログイン状態も、無効になる。
  const onAlice = await context.newPage();
  await onAlice.goto(`${app.url}/${await applyForReset(app, ALICE.contact)}`);
  await submitReset(onAlice, ALICE.secret, t);
  await expect(onAlice.getByRole('status')).toHaveText(t.resetCompleted);
  await expect(ui.loginHeading(alice)).toBeVisible();
  await onAlice.getByRole('button', { name: t.toLogin }).click();
  await expect(ui.loginHeading(onAlice)).toBeVisible();
  await ui.loginOn(onAlice, ALICE);
});

test('SR-12、SR-14、SR-16: 秘密を変更すると、操作したブラウザのタブは、そのまま使え、ほかの端末は、ログインの画面に替わり、新しい秘密でだけ、ログインできる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const context = await browser.newContext();
  const operated = await ui.openConversation(context, app, ALICE, BOB);
  const sibling = await ui.openLoggedInTab(context, app, ALICE);
  await ui.openPartner(sibling, BOB);
  const otherContext = await browser.newContext();
  const otherDevice = await ui.openConversation(otherContext, app, ALICE, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  await ui.send(bob, '変更の前のメッセージ');
  await ui.expectBodies(otherDevice, ['変更の前のメッセージ']);
  const cookies = await context.cookies();
  const copied = await otherContext.cookies();

  const me = ui.meSection(operated);
  await me.getByRole('button', { name: t.openSecretChange, exact: true }).click();
  await expect(me.getByRole('heading', { name: t.secretChange, exact: true })).toBeVisible();
  await expect(me.getByLabel(t.currentSecret)).toHaveAttribute('type', 'password');
  await expect(me.getByLabel(t.newSecret)).toHaveAttribute('type', 'password');

  // 9文字の秘密と、現在の秘密と同じ秘密は、拒否される。
  for (const secret of ['123456789', ALICE.secret]) {
    const answered = operated.waitForResponse((response) => response.url().endsWith('/api/account/secret'));
    await submitChange(operated, ALICE.secret, secret, t);
    expect((await answered).status()).toBe(422);
    await expect(me.getByRole('alert')).toHaveText(t.changeSecretInvalid);
  }
  await expect(ui.meSection(otherDevice)).toContainText(ALICE.handle);

  await submitChange(operated, ALICE.secret, RENEWED.secret, t);
  await expect(me.getByRole('status')).toHaveText(t.changed);

  // もう一方の端末は、操作なしに、ログインの画面に替わり、示していた内容が消える。写し取った資格も、使えない。
  await expect(ui.loginHeading(otherDevice)).toBeVisible();
  await expect(otherDevice.getByText('変更の前のメッセージ')).toHaveCount(0);
  const thief = await browser.newContext();
  await thief.addCookies(copied);
  await ui.openLoginScreen(thief, app);

  // 操作したブラウザの、2つのタブには、届き続ける。資格と、その期限は、変わらない。
  await ui.send(bob, '変更の後のメッセージ');
  for (const tab of [operated, sibling]) {
    await ui.expectBodies(tab, ['変更の前のメッセージ', '変更の後のメッセージ']);
  }
  await ui.send(sibling, 'アリスからの返信');
  await ui.expectBodies(bob, ['変更の前のメッセージ', '変更の後のメッセージ', 'アリスからの返信']);
  expect(await context.cookies()).toEqual(cookies);

  // 以前の秘密では、ログインできず、新しい秘密で、ログインできる。
  await ui.submitLogin(otherDevice, ALICE.contact, ALICE.secret);
  await expect(otherDevice.getByRole('alert')).toHaveText(t.loginFailed);
  await ui.loginOn(otherDevice, RENEWED);
});
