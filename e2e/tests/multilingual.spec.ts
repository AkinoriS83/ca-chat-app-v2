// 表示言語を選ぶ(UC-36)。文言と日時を、表示言語で示す(R-7)。

import type { Page } from '@playwright/test';
import {
  ALICE,
  BOB,
  type User,
  applyForRegistration,
  applyForReset,
  expect,
  registerUsers,
  test,
  uiFor,
} from './fixtures';
import { LOCALES, TEXTS, otherTexts, type Texts } from './texts';

// 選択肢の名前は、表示言語に依らない。
const CHOICE_NAMES = { ja: '日本語', en: 'English' } as const;

async function choose(page: Page, t: Texts): Promise<void> {
  await page.getByRole('button', { name: CHOICE_NAMES[t.lang], exact: true }).click();
}

// 画面が、t の表示言語で示されていることを確かめる。題、文言の言語として伝える値、選ぶ操作の、押された状態を含む。
async function expectLanguage(page: Page, t: Texts): Promise<void> {
  await expect(page.locator('html')).toHaveAttribute('lang', t.lang);
  await expect(page).toHaveTitle(t.title);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(t.title);
  const group = page.getByRole('group', { name: t.languageChoice });
  await expect(group.getByRole('button', { name: CHOICE_NAMES[t.lang], exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(group.getByRole('button', { name: CHOICE_NAMES[otherTexts(t).lang], exact: true })).toHaveAttribute(
    'aria-pressed',
    'false',
  );
}

// 英数字の名前の利用者。表示名が、日本語の文字を持ち込まないようにする(ML-08)。
const DAVE: User = { contact: 'dave@example.com', handle: 'dave_04', displayName: 'Dave', secret: 'dave no aikotoba' };
const ERIN: User = { contact: 'erin@example.com', handle: 'erin_05', displayName: 'Erin', secret: 'erin no aikotoba' };

test('ML-01: ログイン、申し込み、登録の入力、チャットの画面で、表示言語を選ぶと、開き直さずに、文言が替わる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  await registerUsers(app, ALICE, BOB);
  const other = otherTexts(t);
  const context = await browser.newContext();

  // ログインの画面。
  const page = await ui.openLoginScreen(context, app);
  await expectLanguage(page, t);
  await choose(page, other);
  await expectLanguage(page, other);
  await expect(uiFor(other).loginHeading(page)).toBeVisible();
  // 今の表示言語の側も、押せる。
  await choose(page, other);
  await expectLanguage(page, other);
  await choose(page, t);
  await expectLanguage(page, t);

  // 登録の申し込みの画面。
  await page.getByRole('button', { name: t.toRequest }).click();
  await expect(page.getByRole('heading', { name: t.request })).toBeVisible();
  await choose(page, other);
  await expect(page.getByRole('heading', { name: other.request })).toBeVisible();
  await expectLanguage(page, other);
  await choose(page, t);

  // 登録の入力の画面。
  const fragment = await applyForRegistration(app, 'newcomer@example.com');
  const form = await context.newPage();
  await form.goto(`${app.url}/${fragment}`);
  await expect(form.getByRole('heading', { name: t.registration, exact: true })).toBeVisible();
  await choose(form, other);
  await expect(form.getByRole('heading', { name: other.registration, exact: true })).toBeVisible();
  await expect(form.getByLabel(other.handle)).toBeVisible();
  await expectLanguage(form, other);
  await choose(form, t);

  // チャットの画面(ログインの後)。
  const chat = await ui.login(await browser.newContext(), app, ALICE);
  await choose(chat, other);
  await expect(uiFor(other).meSection(chat)).toContainText(ALICE.handle);
  await expect(chat.getByRole('heading', { name: other.partner })).toBeVisible();
  await expectLanguage(chat, other);
});

test('ML-02: 選んだ表示言語は、開き直し、ログインとログアウト、ブラウザを閉じて開き直した後も保たれる。別のブラウザは、変わらない', async ({
  browser,
  app,
  ui,
  t,
}) => {
  await registerUsers(app, ALICE);
  const other = otherTexts(t);
  const context = await browser.newContext();
  const page = await ui.openLoginScreen(context, app);
  await choose(page, other);

  // 開き直したタブ。
  await page.reload();
  await expectLanguage(page, other);

  // ログインと、ログアウトの後。
  const otherUi = uiFor(other);
  await otherUi.loginOn(page, ALICE);
  await expectLanguage(page, other);
  await page.getByRole('button', { name: other.logout }).click();
  await expect(otherUi.loginHeading(page)).toBeVisible();
  await expectLanguage(page, other);

  // ブラウザを閉じて、開き直す(保管を引き継いだ、新しいブラウザコンテキスト)。ブラウザの言語の設定は、選んだものと異なる。
  const state = await context.storageState();
  await context.close();
  const reopened = await browser.newContext({ storageState: state, locale: LOCALES[t.lang] });
  const again = await otherUi.openLoginScreen(reopened, app);
  await expectLanguage(again, other);

  // 別のブラウザでは、変わらない。同じ利用者でログインしても、変わらない。
  const elsewhere = await ui.login(await browser.newContext(), app, ALICE);
  await expectLanguage(elsewhere, t);
});

test('ML-05: 同じブラウザの2つのタブの一方で選ぶと、もう一方も、操作なしに替わる。順に選ぶと、後に選んだ言語に揃う', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const other = otherTexts(t);
  const context = await browser.newContext();
  const first = await ui.openLoginScreen(context, app);
  const second = await ui.openLoginScreen(context, app);

  await choose(first, other);
  await expectLanguage(second, other);
  await choose(second, t);
  await expectLanguage(first, t);
  await expectLanguage(second, t);

  // 別のブラウザは、変わらない。
  const elsewhere = await ui.openLoginScreen(await browser.newContext(), app);
  await choose(first, other);
  await expectLanguage(second, other);
  await expectLanguage(elsewhere, t);
});

test('ML-06: 会話と、入力の途中で選んでも、ログイン状態、会話、メッセージ、入力中の本文は、そのまま残る', async ({
  browser,
  app,
  ui,
  t,
}) => {
  await registerUsers(app, ALICE, BOB);
  const other = otherTexts(t);
  const otherUi = uiFor(other);
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  await ui.send(bob, 'ボブからのメッセージ');
  await ui.expectBodies(alice, ['ボブからのメッセージ']);

  // 入力の途中。入力欄の要素を、覚えておく。
  const input = ui.bodyInput(alice);
  await input.fill('入力中の本文');
  const element = await input.elementHandle();

  await choose(alice, other);

  await expect(otherUi.meSection(alice)).toContainText(ALICE.handle);
  await expect(alice.getByRole('heading', { name: other.conversationWith(BOB.displayName) })).toBeVisible();
  await otherUi.expectBodies(alice, ['ボブからのメッセージ']);
  await expect(otherUi.bodyInput(alice)).toHaveValue('入力中の本文');
  // 入力欄は、作り直されない(同じ要素が、画面に残る)。フォーカスは、押したボタンに移る。
  expect(await element!.evaluate((e) => e.isConnected)).toBe(true);

  // そのまま、送信できる。
  await otherUi.send(alice, '入力中の本文');
  await otherUi.expectBodies(alice, ['ボブからのメッセージ', '入力中の本文']);
  await ui.expectBodies(bob, ['ボブからのメッセージ', '入力中の本文']);
});

test('ML-06: 登録の入力の途中で選んでも、入力した内容は残り、示している拒否の文言が替わり、同じ案内のまま、登録を完了できる', async ({
  browser,
  app,
  t,
}) => {
  const other = otherTexts(t);
  const fragment = await applyForRegistration(app, BOB.contact);
  const page = await (await browser.newContext()).newPage();
  await page.goto(`${app.url}/${fragment}`);

  await page.getByLabel(t.handle).fill('bob-02');
  await page.getByLabel(t.displayName).fill(BOB.displayName);
  await page.getByLabel(t.secret).fill('123456789');
  await page.getByRole('button', { name: t.register }).click();
  await expect(page.getByRole('alert')).toHaveText([t.fieldHandle, t.fieldSecret]);

  await choose(page, other);
  await expect(page.getByRole('alert')).toHaveText([other.fieldHandle, other.fieldSecret]);
  await expect(page.getByLabel(other.handle)).toHaveValue('bob-02');
  await expect(page.getByLabel(other.displayName)).toHaveValue(BOB.displayName);
  await expect(page.getByLabel(other.secret)).toHaveValue('123456789');

  await page.getByLabel(other.handle).fill(BOB.handle);
  await page.getByLabel(other.secret).fill(BOB.secret);
  await page.getByRole('button', { name: other.register }).click();
  await expect(page.getByRole('status')).toHaveText(other.completed);
});

// 英語の画面に示された文字、読み上げの名前、題を集める。選択肢の「日本語」(lang="ja" の要素)と、入力欄の値は、除く。
async function shownTexts(page: Page): Promise<string> {
  return page.evaluate(() => {
    const texts: string[] = [document.title];
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const parent = node.parentElement;
      if (!parent || parent.closest('[lang="ja"], script, style')) continue;
      texts.push(node.textContent ?? '');
    }
    for (const element of document.querySelectorAll('[aria-label]')) {
      if (!element.closest('[lang="ja"]')) texts.push(element.getAttribute('aria-label') ?? '');
    }
    return texts.join('\n');
  });
}

const JAPANESE = /[\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Han}]/u;

test('ML-08: 文言と、題、読み上げの名前、文言の言語として伝える値は、表示言語で示される。切断の表示を含む(RC-01、RC-19)', async ({ browser, app, ui, t }) => {
  await registerUsers(app, DAVE, ERIN);
  const seen: string[] = [];
  const check = async (page: Page) => {
    await expectLanguage(page, t);
    if (t.lang === 'en') seen.push(await shownTexts(page));
  };

  // ログインの画面と、照合の失敗。
  const page = await ui.openLoginScreen(await browser.newContext(), app);
  await check(page);
  await ui.submitLogin(page, DAVE.contact, 'wrong secret value');
  await expect(page.getByRole('alert')).toHaveText(t.loginFailed);
  await check(page);

  // 登録の申し込みの画面と、受け付けた表示。
  await page.getByRole('button', { name: t.toRequest }).click();
  await page.getByLabel(t.contact).fill('frank@example.com');
  await page.getByRole('button', { name: t.requestButton }).click();
  await expect(page.getByRole('status')).toContainText(t.accepted);
  await check(page);

  // 登録の入力の画面と、拒否。
  const fragment = await applyForRegistration(app, 'grace@example.com');
  const form = await (await browser.newContext()).newPage();
  await form.goto(`${app.url}/${fragment}`);
  await form.getByLabel(t.handle).fill('bad-name');
  await form.getByRole('button', { name: t.register }).click();
  await expect(form.getByRole('alert').first()).toBeVisible();
  await check(form);

  // チャットの画面。メッセージと、送信の拒否。会話のある一覧と、それ以上古いメッセージがないことの表示(CL-24)。
  const dave = await ui.openConversation(await browser.newContext(), app, DAVE, ERIN);
  await ui.send(dave, 'hello');
  await ui.expectBodies(dave, ['hello']);
  await ui.expectConversations(dave, [ERIN]);
  await expect(dave.getByText(t.noOlder)).toBeVisible();
  await ui.send(dave, '');
  await expect(ui.outgoing(dave)).toContainText(t.bodyEmpty);
  await check(dave);

  // 切断の表示(RC-01、RC-19)。サーバーのプロセスを止めると、閉じられたことが、待たずに伝わり、切断の表示が、
  // 表示言語で、割り込まない知らせとして現れる。入力中の本文は、残る。示している間も、表示言語を選べる。
  // 復帰は、確かめない(テストの保管先は、メモリの上にあり、起動し直すと、ログイン状態が消える)。
  await ui.bodyInput(dave).fill('draft');
  await app.stop();
  const notice = dave.getByRole('status').filter({ hasText: t.connectionLost });
  await expect(notice).toHaveText(t.connectionLost);
  await expect(ui.bodyInput(dave)).toHaveValue('draft');
  await ui.expectBodies(dave, ['hello']);
  await check(dave);
  const other = otherTexts(t);
  await choose(dave, other);
  await expectLanguage(dave, other);
  await expect(dave.getByRole('status').filter({ hasText: other.connectionLost })).toHaveText(other.connectionLost);
  await expect(uiFor(other).bodyInput(dave)).toHaveValue('draft');

  // 日本語の文言が、日本語で書かれていることは、対応表の自動テストが確かめる(client/src/ui/texts/texts.test.ts)。
  for (const text of seen) expect(text).not.toMatch(JAPANESE);
});

test('ML-12: 表示言語が日本語の利用者と、英語の利用者が、やり取りすると、本文と表示名は、双方の画面で、入力された通りに示される', async ({
  browser,
  app,
}) => {
  await registerUsers(app, ALICE, DAVE);
  const ja = uiFor(TEXTS.ja);
  const en = uiFor(TEXTS.en);
  const alice = await ja.openConversation(await browser.newContext({ locale: LOCALES.ja }), app, ALICE, DAVE);
  const dave = await en.openConversation(await browser.newContext({ locale: LOCALES.en }), app, DAVE, ALICE);
  await expectLanguage(alice, TEXTS.ja);
  await expectLanguage(dave, TEXTS.en);

  await ja.send(alice, 'こんにちは、Dave');
  await en.send(dave, 'Hello, アリス');
  const want = ['こんにちは、Dave', 'Hello, アリス'];
  await ja.expectBodies(alice, want);
  await en.expectBodies(dave, want);

  for (const [page, ui, t] of [
    [alice, ja, TEXTS.ja],
    [dave, en, TEXTS.en],
  ] as const) {
    await expect(ui.messages(page).locator('.sender')).toHaveText([ALICE.displayName, DAVE.displayName]);
    for (const time of await ui.messages(page).locator('time').all()) {
      await expect(time).toHaveText(t.dateTime);
    }
  }
  // 日時は、同じ時点を示す。
  const sentAt = (page: Page, ui: typeof ja) =>
    ui
      .messages(page)
      .locator('time')
      .evaluateAll((elements) => elements.map((element) => element.getAttribute('datetime')));
  expect(await sentAt(alice, ja)).toEqual(await sentAt(dave, en));
});

// 表示言語を順に選んで、選んだ後の画面を確かめ、英語の側では、日本語の文字が現れないことを確かめて(ML-08)、元の表示言語に戻す。
function inBothLanguages(t: Texts) {
  return async (page: Page, check: (texts: Texts) => Promise<void>): Promise<void> => {
    for (const texts of [t, otherTexts(t), t]) {
      await choose(page, texts);
      await expectLanguage(page, texts);
      await check(texts);
      if (texts.lang === 'en') expect(await shownTexts(page)).not.toMatch(JAPANESE);
    }
  };
}

test('SR-26: 再設定の申し込み、再設定の入力、秘密の変更の画面で、表示言語を選ぶと、入力した内容を残して、拒否の文言を含めて替わる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  await registerUsers(app, DAVE);
  const inBoth = inBothLanguages(t);

  // 再設定の申し込み。登録されていない連絡先でも、案内を送ったことだけが示される。
  const page = await ui.openLoginScreen(await browser.newContext(), app);
  await page.getByRole('button', { name: t.toReset }).click();
  await page.getByLabel(t.contact).fill('nobody@example.com');
  await page.getByRole('button', { name: t.resetRequestButton }).click();
  await inBoth(page, async (texts) => {
    await expect(page.getByRole('heading', { name: texts.resetRequest, exact: true })).toBeVisible();
    await expect(page.getByRole('status')).toContainText(texts.accepted);
    await expect(page.getByLabel(texts.contact)).toHaveValue('nobody@example.com');
  });

  // 再設定の入力。
  const form = await (await browser.newContext()).newPage();
  await form.goto(`${app.url}/${await applyForReset(app, DAVE.contact)}`);
  await form.getByLabel(t.newSecret).fill('123456789');
  await form.getByRole('button', { name: t.resetButton, exact: true }).click();
  await inBoth(form, async (texts) => {
    await expect(form.getByRole('heading', { name: texts.reset, exact: true })).toBeVisible();
    await expect(form.getByRole('alert')).toHaveText(texts.resetSecretInvalid);
    await expect(form.getByLabel(texts.newSecret)).toHaveValue('123456789');
  });

  // 無効な資格。
  const invalid = await (await browser.newContext()).newPage();
  await invalid.goto(`${app.url}/#reset=invalid`);
  await inBoth(invalid, async (texts) => {
    await expect(invalid.getByRole('alert')).toContainText(texts.invalid);
  });

  // 秘密の変更。
  const chat = await ui.login(await browser.newContext(), app, DAVE);
  await chat.getByRole('button', { name: t.openSecretChange, exact: true }).click();
  await chat.getByLabel(t.currentSecret).fill(DAVE.secret);
  await chat.getByLabel(t.newSecret).fill('123456789');
  await chat.getByRole('button', { name: t.changeButton, exact: true }).click();
  await inBoth(chat, async (texts) => {
    await expect(chat.getByRole('heading', { name: texts.secretChange, exact: true })).toBeVisible();
    await expect(chat.getByRole('alert')).toHaveText(texts.changeSecretInvalid);
    await expect(chat.getByLabel(texts.currentSecret)).toHaveValue(DAVE.secret);
    await expect(chat.getByLabel(texts.newSecret)).toHaveValue('123456789');
  });
});

test('CC-23: 連絡先の変更の欄と、確認の画面で、表示言語を選ぶと、入力した内容を残して、拒否の文言を含めて替わる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  await registerUsers(app, DAVE, ERIN);
  const inBoth = inBothLanguages(t);

  // 連絡先の変更の欄。正しくない連絡先は、拒否される。
  const context = await browser.newContext();
  const chat = await ui.login(context, app, DAVE);
  await ui.meSection(chat).getByRole('button', { name: t.openContactChange, exact: true }).click();
  await ui.submitContactChange(chat, DAVE.secret, 'not-an-address');
  await inBoth(chat, async (texts) => {
    const section = uiFor(texts).contactChangeSection(chat);
    await expect(section.getByRole('alert')).toHaveText(texts.contactInvalid);
    await expect(section.getByLabel(texts.currentSecret)).toHaveValue(DAVE.secret);
    await expect(section.getByLabel(texts.newContact)).toHaveValue('not-an-address');
  });

  // ほかの利用者の連絡先でも、案内を送ったことだけが示される。
  await ui.submitContactChange(chat, DAVE.secret, ERIN.contact);
  await inBoth(chat, async (texts) => {
    await expect(uiFor(texts).contactChangeSection(chat).getByRole('status')).toHaveText(texts.contactChangeRequested);
  });

  // 確認の画面と、無効な資格。無効である理由は、示されない。
  const confirm = await context.newPage();
  await confirm.goto(`${app.url}/#contact-change=invalid`);
  await inBoth(confirm, async (texts) => {
    await expect(confirm.getByRole('heading', { name: texts.contactConfirm, exact: true })).toBeVisible();
    await expect(confirm.getByRole('button', { name: texts.contactConfirmButton, exact: true })).toBeVisible();
  });
  await confirm.getByRole('button', { name: t.contactConfirmButton, exact: true }).click();
  await inBoth(confirm, async (texts) => {
    await expect(confirm.getByRole('alert')).toContainText(texts.invalid);
    await expect(confirm.getByRole('button', { name: texts.toChat, exact: true })).toBeVisible();
  });
});

test('PF-21: プロフィールの編集の欄で、表示言語を選ぶと、入力した内容を残して、拒否の文言を含めて替わる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  await registerUsers(app, DAVE, ERIN);
  const inBoth = inBothLanguages(t);
  const chat = await ui.login(await browser.newContext(), app, DAVE);
  await ui.openProfileEdit(chat);

  const expectInput = async (texts: Texts, handle: string, displayName: string) => {
    const section = uiFor(texts).profileEditSection(chat);
    await expect(section.getByLabel(texts.displayName)).toHaveValue(displayName);
    await expect(section.getByLabel(texts.handle)).toHaveValue(handle);
  };

  // 求める前の、入力の途中。
  await ui.profileEditSection(chat).getByLabel(t.displayName).fill('Dave draft');
  await inBoth(chat, (texts) => expectInput(texts, DAVE.handle, 'Dave draft'));

  // 正しくない項目。項目ごとに示される。
  await ui.submitProfile(chat, 'dave-04', ' ');
  await inBoth(chat, async (texts) => {
    await expect(uiFor(texts).profileEditSection(chat).getByRole('alert')).toHaveText([
      texts.fieldDisplayName,
      texts.fieldHandle,
    ]);
    await expectInput(texts, 'dave-04', ' ');
  });

  // 使われている識別名。
  await ui.submitProfile(chat, ERIN.handle, 'Dave II');
  await inBoth(chat, async (texts) => {
    await expect(uiFor(texts).profileEditSection(chat).getByRole('alert')).toHaveText(texts.handleTaken);
    await expectInput(texts, ERIN.handle, 'Dave II');
  });

  // 保存した。
  await ui.submitProfile(chat, DAVE.handle, 'Dave II');
  await inBoth(chat, async (texts) => {
    await expect(uiFor(texts).profileEditSection(chat).getByRole('status')).toHaveText(texts.profileSaved);
    await uiFor(texts).expectMe(chat, { ...DAVE, displayName: 'Dave II' });
  });
});
