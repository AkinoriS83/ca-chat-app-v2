// 連絡先の変更(UC-06)。上限、資格の期限、競合に依る基準は、サーバーのテストで確かめる。

import { readdir } from 'node:fs/promises';
import type { Page } from '@playwright/test';
import { LOCALES, otherTexts, type Texts } from './texts';
import {
  ALICE,
  BOB,
  type User,
  contactChangeFragment,
  expect,
  latestGuidance,
  registerUsers,
  test,
  uiFor,
} from './fixtures';

// 連絡先を置き換えた後の、アリス。
const MOVED: User = { ...ALICE, contact: 'alice.new@example.com' };

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB);
});

async function expectConfirmScreen(page: Page, t: Texts): Promise<void> {
  await expect(page.getByRole('heading', { name: t.contactConfirm, exact: true })).toBeVisible();
}

async function confirmChange(page: Page, t: Texts): Promise<void> {
  await page.getByRole('button', { name: t.contactConfirmButton, exact: true }).click();
}

test('CC-01、CC-02、CC-07、CC-12: 変更を求め、案内の行き先を、別のブラウザで開いて、置き換えると、新しい連絡先でだけ、ログインでき、すべての端末は、そのまま使える', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const context = await browser.newContext();
  const requester = await ui.openConversation(context, app, ALICE, BOB);
  const secondContext = await browser.newContext();
  const second = await ui.openConversation(secondContext, app, ALICE, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  const cookies = [await context.cookies(), await secondContext.cookies()];

  await ui.meSection(requester).getByRole('button', { name: t.openContactChange, exact: true }).click();
  const section = ui.contactChangeSection(requester);
  await expect(section.getByLabel(t.currentSecret)).toHaveAttribute('type', 'password');

  // 正しくない連絡先と、今の連絡先と同じ連絡先(大文字と小文字だけが違う)は、拒否され、案内は、送られない。
  const sent = (await readdir(app.guidanceDir)).length;
  await ui.submitContactChange(requester, ALICE.secret, 'not-an-address');
  await expect(section.getByRole('alert')).toHaveText(t.contactInvalid);
  await ui.submitContactChange(requester, ALICE.secret, 'Alice@Example.COM');
  await expect(section.getByRole('alert')).toHaveText(t.contactUnchanged);
  expect(await readdir(app.guidanceDir)).toHaveLength(sent);

  // 大文字で入力した連絡先は、小文字に揃えた宛先へ送られる。
  await ui.submitContactChange(requester, ALICE.secret, 'Alice.New@Example.COM');
  await expect(section.getByRole('status')).toHaveText(t.contactChangeRequested);

  // 案内は、画面の表示言語で書かれ、識別名、表示名、今の連絡先を含まない。以前の連絡先へは、送られない。
  expect(await readdir(app.guidanceDir)).toHaveLength(sent + 1);
  const guidance = await latestGuidance(app);
  expect(guidance).toContain(`To: ${MOVED.contact}\n`);
  expect(guidance).toContain(`Subject: ${t.subjectContactChange}\n`);
  for (const value of [ALICE.handle, ALICE.displayName, ALICE.contact]) expect(guidance).not.toContain(value);
  const fragment = contactChangeFragment(guidance);
  const credential = fragment.slice('#contact-change='.length);

  // 案内の言語と異なる表示言語の端末で開くと、画面は、その端末の表示言語で示される。
  // 求めただけでは、何も変わらず、以前の連絡先でログインでき、新しい連絡先では、ログインできない。
  const other = otherTexts(t);
  const otherUi = uiFor(other);
  const otherContext = await browser.newContext({ locale: LOCALES[other.lang] });
  const elsewhere = await otherUi.openLoginScreen(otherContext, app);
  await otherUi.submitLogin(elsewhere, MOVED.contact, MOVED.secret);
  await expect(elsewhere.getByRole('alert')).toHaveText(other.loginFailed);
  await otherUi.loginOn(elsewhere, ALICE);
  const unused = await otherContext.newPage();
  await unused.goto(`${app.url}/${fragment}`);
  await expectConfirmScreen(unused, other);

  // 変更を求めたものとは、別のブラウザで、行き先を開く。開いただけでは、完了を求めない。
  const page = await secondContext.newPage();
  const requested: string[] = [];
  page.on('request', (request) => requested.push(request.url()));
  await page.goto(`${app.url}/${fragment}`);
  await expectConfirmScreen(page, t);
  const completions = () => requested.filter((url) => url.endsWith('/api/account/contact-changes/complete'));
  expect(completions()).toHaveLength(0);

  await confirmChange(page, t);
  await expect(page.getByRole('status')).toHaveText(t.contactChanged);
  expect(completions()).toHaveLength(1);

  // 資格は、要求の場所と、サーバーのログに、現れない。
  expect(requested.filter((url) => url.includes(credential) || url.includes('contact-change='))).toEqual([]);
  expect(app.logs()).not.toContain(credential);

  // チャットへ進める。どの端末も、そのまま使え、ログイン状態を示す資格は、変わらない。
  await page.getByRole('button', { name: t.toChat, exact: true }).click();
  await expect(ui.meSection(page)).toContainText(ALICE.handle);
  expect(new URL(page.url()).hash).toBe('');
  await ui.send(bob, '置き換えの後のメッセージ');
  for (const device of [requester, second]) await ui.expectBodies(device, ['置き換えの後のメッセージ']);
  expect([await context.cookies(), await secondContext.cookies()]).toEqual(cookies);

  // 使用済みの案内は、使えない。
  await confirmChange(unused, other);
  await expect(unused.getByRole('alert')).toContainText(other.invalid);

  // 以前の連絡先では、ログインできず、新しい連絡先で、ログインできる。
  const fresh = await ui.openLoginScreen(await browser.newContext(), app);
  await ui.submitLogin(fresh, ALICE.contact, ALICE.secret);
  await expect(fresh.getByRole('alert')).toHaveText(t.loginFailed);
  await ui.loginOn(fresh, MOVED);
});

test('CC-03: ログイン状態がないブラウザで行き先を開くと、ログインの後に、確認の画面が示される。ほかの利用者では、置き換えられず、求めた利用者は、その後でも、置き換えられる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const alice = await ui.login(await browser.newContext(), app, ALICE);
  await ui.requestContactChange(alice, ALICE.secret, MOVED.contact);
  const fragment = contactChangeFragment(await latestGuidance(app));

  // ログインを求められたタブで、ボブがログインする。確認の画面は示されるが、置き換えは、拒否される。
  const context = await browser.newContext();
  const onBob = await context.newPage();
  await onBob.goto(`${app.url}/${fragment}`);
  await expect(ui.loginHeading(onBob)).toBeVisible();
  await ui.submitLogin(onBob, BOB.contact, BOB.secret);
  await expectConfirmScreen(onBob, t);
  await confirmChange(onBob, t);
  await expect(onBob.getByRole('alert')).toContainText(t.invalid);
  await onBob.getByRole('button', { name: t.toChat, exact: true }).click();
  await expect(ui.meSection(onBob)).toContainText(BOB.handle);
  await onBob.getByRole('button', { name: t.logout }).click();
  await expect(ui.loginHeading(onBob)).toBeVisible();

  // アリスの資格は、有効なまま残る。以前の連絡先でログインすると、開き直さずに、確認の画面が示され、置き換えられる。
  const onAlice = await context.newPage();
  await onAlice.goto(`${app.url}/${fragment}`);
  await expect(ui.loginHeading(onAlice)).toBeVisible();
  await ui.submitLogin(onAlice, ALICE.contact, ALICE.secret);
  await expectConfirmScreen(onAlice, t);
  await confirmChange(onAlice, t);
  await expect(onAlice.getByRole('status')).toHaveText(t.contactChanged);

  // アリスは、新しい連絡先で、ボブは、今までの連絡先で、ログインできる。
  await ui.login(await browser.newContext(), app, MOVED);
  await ui.login(await browser.newContext(), app, BOB);
});
