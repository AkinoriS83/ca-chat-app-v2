// プロフィールの編集(UC-05)。上限、競合、届く順、届く範囲に依る基準は、サーバーと、クライアントのテストで確かめる。

import type { Page } from '@playwright/test';
import { ALICE, BOB, CAROL, type Ui, type User, expect, registerUsers, sendFromPage, test } from './fixtures';

// プロフィールを変えた後の、アリス。
const RENAMED: User = { ...ALICE, handle: 'renamed_09', displayName: '新しい名前' };

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB, CAROL);
});

// 開いている会話に、相手の表示名と識別名が示されるまで待つ。
async function expectPartner(page: Page, conversationWith: string, partner: User): Promise<void> {
  const section = page.getByRole('region', { name: conversationWith, exact: true });
  await expect(section.locator('.partner .handle')).toHaveText(partner.handle);
}

async function expectSenders(page: Page, ui: Ui, senders: string[]): Promise<void> {
  await expect(ui.messages(page).locator('.sender')).toHaveText(senders);
}

test('PF-01、PF-03: 正しくない入力と、使われている識別名は、入力を残して拒否される。変えた後も、ログインし直さずに使え、同じ連絡先と秘密で、ログインできる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const context = await browser.newContext();
  const alice = await ui.login(context, app, ALICE);
  const cookies = await context.cookies();

  // 欄を開くと、今のプロフィールが入っている。
  await ui.openProfileEdit(alice);
  const section = ui.profileEditSection(alice);
  const handle = section.getByLabel(t.handle);
  const displayName = section.getByLabel(t.displayName);
  await expect(handle).toHaveValue(ALICE.handle);
  await expect(displayName).toHaveValue(ALICE.displayName);

  // 両方が正しくない場合は、両方の条件が示される。
  const tooLong = 'あ'.repeat(31);
  await ui.submitProfileEdit(alice, 'a-b', tooLong);
  await expect(section.getByRole('alert')).toHaveText([t.fieldHandle, t.fieldDisplayName]);
  await expect(handle).toHaveValue('a-b');
  await expect(displayName).toHaveValue(tooLong);
  await ui.expectMe(alice, ALICE);

  // 使われている識別名では、同じ求めの表示名も、変わらない。
  await ui.submitProfileEdit(alice, BOB.handle.toUpperCase(), RENAMED.displayName);
  await expect(section.getByRole('alert')).toHaveText(t.handleTaken);
  await expect(handle).toHaveValue(BOB.handle.toUpperCase());
  await expect(displayName).toHaveValue(RENAMED.displayName);
  await ui.expectMe(alice, ALICE);

  // 識別名は、小文字に揃えて、表示名は、前後の空白を除いて、保存される。
  await ui.submitProfileEdit(alice, RENAMED.handle.toUpperCase(), `  ${RENAMED.displayName} `);
  await expect(section.getByRole('status')).toHaveText(t.profileSaved);
  await ui.expectMe(alice, RENAMED);

  // 表示名だけを書き換えると、識別名は、変わらない。開き直した欄には、変更後のプロフィールが入っている。
  await section.getByRole('button', { name: t.closeProfileEdit, exact: true }).click();
  await ui.openProfileEdit(alice);
  await expect(handle).toHaveValue(RENAMED.handle);
  await expect(displayName).toHaveValue(RENAMED.displayName);
  const again: User = { ...RENAMED, displayName: '次の名前' };
  await displayName.fill(again.displayName);
  await section.getByRole('button', { name: t.saveProfile, exact: true }).click();
  await expect(section.getByRole('status')).toHaveText(t.profileSaved);
  await ui.expectMe(alice, again);

  // ログイン状態は、変わらない。開き直しても、ログインは、求められない。
  await alice.reload();
  await ui.expectMe(alice, again);
  expect(await context.cookies()).toEqual(cookies);
  const elsewhere = await ui.login(await browser.newContext(), app, again);
  await ui.expectMe(elsewhere, again);
});

test('PF-08、PF-09: 変更が、本人と相手の、すべてのタブと、別の端末に、操作なしに反映され、入力中の内容は残る', async ({
  browser,
  app,
  ui,
  t,
}) => {
  // アリス: 操作するタブ、同じブラウザの別のタブ、別の端末。
  const context = await browser.newContext();
  const editing = await ui.openConversation(context, app, ALICE, BOB);
  await ui.send(editing, 'ボブへ');
  await ui.expectBodies(editing, ['ボブへ']);
  const otherTab = await ui.openLoggedInTab(context, app, ALICE);
  await ui.openFromList(otherTab, BOB);
  const otherDevice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);

  // ボブ: アリスとの会話を開いているタブ、別の会話を開いているタブ、会話を開いていないタブ、別の端末。
  const bobContext = await browser.newContext();
  const withAlice = await ui.openConversation(bobContext, app, BOB, ALICE);
  const withCarol = await ui.openLoggedInTab(bobContext, app, BOB);
  await ui.openPartner(withCarol, CAROL);
  await ui.send(withCarol, 'キャロルへ');
  const withNone = await ui.openLoggedInTab(bobContext, app, BOB);
  const bobDevice = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  const bobPages = [withAlice, withCarol, withNone, bobDevice];
  for (const page of bobPages) await ui.expectConversations(page, [CAROL, ALICE]);

  // 入力の途中にしておく。編集の欄では、表示名だけを書き換え、識別名は、開いた時点のままとする。
  await ui.bodyInput(otherTab).fill('アリスの、入力中の本文');
  await ui.openProfileEdit(otherTab);
  const section = ui.profileEditSection(otherTab);
  await section.getByLabel(t.displayName).fill('入力中の表示名');
  await ui.bodyInput(withAlice).fill('ボブの、入力中の本文');

  await ui.editProfile(editing, RENAMED);

  for (const page of [editing, otherTab, otherDevice]) {
    await ui.expectMe(page, RENAMED);
    await expectSenders(page, ui, [RENAMED.displayName]);
  }
  await expect(ui.bodyInput(otherTab)).toHaveValue('アリスの、入力中の本文');
  await expect(section.getByLabel(t.displayName)).toHaveValue('入力中の表示名');
  await expect(section.getByLabel(t.handle)).toHaveValue(ALICE.handle);

  // 一覧の並びと、開いている会話は、変わらない。
  for (const page of bobPages) await ui.expectConversations(page, [CAROL, RENAMED]);
  for (const page of [withAlice, bobDevice]) {
    await expectPartner(page, t.conversationWith(RENAMED.displayName), RENAMED);
    await expectSenders(page, ui, [RENAMED.displayName]);
  }
  await expectPartner(withCarol, t.conversationWith(CAROL.displayName), CAROL);
  await expect(ui.bodyInput(withAlice)).toHaveValue('ボブの、入力中の本文');

  // 会話を開き直さずに、やり取りできる。
  await withAlice.getByRole('button', { name: t.send, exact: true }).click();
  await ui.expectBodies(editing, ['ボブへ', 'ボブの、入力中の本文']);
  await ui.send(editing, '変更の後のメッセージ');
  await ui.expectBodies(withAlice, ['ボブへ', 'ボブの、入力中の本文', '変更の後のメッセージ']);
  await expectSenders(withAlice, ui, [RENAMED.displayName, BOB.displayName, RENAMED.displayName]);
});

test('PF-10: 変更の時点で、アプリを開いていなかった相手が開くと、遡ったものを含めて、変更後のプロフィールだけが示される', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  await ui.send(alice, 'メッセージ 0');
  await ui.expectBodies(alice, ['メッセージ 0']);
  await sendFromPage(alice, 1, 50);
  await ui.editProfile(alice, RENAMED);

  const bob = await ui.login(await browser.newContext(), app, BOB);
  await ui.expectConversations(bob, [RENAMED]);
  await ui.openFromList(bob, RENAMED);
  await expectPartner(bob, t.conversationWith(RENAMED.displayName), RENAMED);
  await expect(ui.messages(bob)).toHaveCount(50);
  await bob.getByRole('button', { name: t.older }).click();
  await expectSenders(bob, ui, Array<string>(51).fill(RENAMED.displayName));

  const main = bob.locator('main');
  await expect(main).not.toContainText(ALICE.displayName);
  await expect(main).not.toContainText(ALICE.handle);
});

test('PF-17: 画面の記述として解釈されうる表示名に変えても、配信でも、開き直しても、文字として示され、実行されない', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  await ui.send(alice, 'ボブへ');
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  const pages = [alice, bob];
  const dialogs: string[] = [];
  for (const page of pages) {
    page.on('dialog', (dialog) => {
      dialogs.push(dialog.message());
      void dialog.dismiss();
    });
  }

  // 表示名は、30文字までである。
  for (const displayName of ['<img src=x onerror=alert(1)>', '<b>太字</b>&amp;{@html x}']) {
    const renamed: User = { ...ALICE, displayName };
    const expectAsText = async () => {
      await ui.expectMe(alice, renamed);
      await ui.expectConversations(bob, [renamed]);
      await expectPartner(bob, t.conversationWith(displayName), renamed);
      for (const page of pages) {
        await expectSenders(page, ui, [displayName]);
        await expect(page.locator('main img, main b')).toHaveCount(0);
        await expect(page.locator('.display-name *, .sender *, #conversation-heading *')).toHaveCount(0);
      }
    };
    await ui.editProfile(alice, renamed);
    await expectAsText();

    // 取得の結果から示した場合も、同じである。
    for (const page of pages) await page.reload();
    await ui.openFromList(alice, BOB);
    await ui.openFromList(bob, renamed);
    await expectAsText();
  }
  expect(dialogs).toEqual([]);
});
