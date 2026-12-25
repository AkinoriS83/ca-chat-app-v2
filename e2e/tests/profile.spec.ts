// プロフィールの編集(UC-05)。上限、競合、届く順、復帰に依る基準は、サーバーと、状態と手順のテストで確かめる。

import { ALICE, BOB, CAROL, type User, expect, registerUsers, test } from './fixtures';

// 表示名と識別名を変えた後の、アリス。
const RENAMED: User = { ...ALICE, handle: 'alice_new', displayName: '新しいアリス' };

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB, CAROL);
});

test('PF-01、PF-03: 正しくない入力は、入力した内容を残して拒否され、正しい値に直すと、保存されて、変更後のプロフィールが示される', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const context = await browser.newContext();
  const page = await ui.login(context, app, ALICE);
  const cookies = await context.cookies();
  await ui.openProfileEdit(page);
  const section = ui.profileEditSection(page);
  const displayName = section.getByLabel(t.displayName);
  const handle = section.getByLabel(t.handle);
  await expect(displayName).toHaveValue(ALICE.displayName);
  await expect(handle).toHaveValue(ALICE.handle);

  // 両方が正しくない場合は、両方の項目が示される。
  await ui.submitProfile(page, 'alice-01', 'あ'.repeat(31));
  await expect(section.getByRole('alert')).toHaveText([t.fieldDisplayName, t.fieldHandle]);
  await expect(displayName).toHaveValue('あ'.repeat(31));
  await expect(handle).toHaveValue('alice-01');
  await ui.expectMe(page, ALICE);

  // 識別名は、小文字に揃え、表示名は、前後の空白を除いて、保存される。
  await ui.submitProfile(page, 'Alice_NEW', ` ${RENAMED.displayName} `);
  await expect(section.getByRole('status')).toHaveText(t.profileSaved);
  await ui.expectMe(page, RENAMED);

  // 開き直しても、変更は残り、ログインは、求められない。
  await page.reload();
  await ui.expectMe(page, RENAMED);
  expect(await context.cookies()).toEqual(cookies);

  // 表示名だけを変えると、識別名は、変わらない。
  const again: User = { ...RENAMED, displayName: 'アリス2' };
  await ui.openProfileEdit(page);
  await displayName.fill(again.displayName);
  await section.getByRole('button', { name: t.saveProfile, exact: true }).click();
  await expect(section.getByRole('status')).toHaveText(t.profileSaved);
  await ui.expectMe(page, again);

  // 以前と同じ連絡先と秘密で、ログインできる。
  await ui.expectMe(await ui.login(await browser.newContext(), app, again), again);
});

test('PF-08、PF-09: 変更が、本人と会話の相手の、すべてのタブと別の端末に、操作なしに反映され、入力中の内容は残る', async ({
  browser,
  app,
  ui,
  t,
}) => {
  // ボブの端末。アリスとの会話を開いているタブ、別の会話を開いているタブ、会話を開いていないタブ、別のブラウザ。
  const bobContext = await browser.newContext();
  const withAlice = await ui.openConversation(bobContext, app, BOB, ALICE);
  const withCarol = await ui.openLoggedInTab(bobContext, app, BOB);
  const withNone = await ui.openLoggedInTab(bobContext, app, BOB);
  const bobElsewhere = await ui.login(await browser.newContext(), app, BOB);
  const bobPages = [withAlice, withCarol, withNone, bobElsewhere];

  // アリスの端末。操作するタブ、同じブラウザの別のタブ、別のブラウザ。
  const aliceContext = await browser.newContext();
  const operated = await ui.openConversation(aliceContext, app, ALICE, BOB);
  await ui.send(operated, 'アリスから');
  await ui.expectBodies(withAlice, ['アリスから']);
  const otherTab = await ui.openLoggedInTab(aliceContext, app, ALICE);
  await ui.openFromList(otherTab, BOB);
  const elsewhere = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  const alicePages = [operated, otherTab, elsewhere];

  // キャロルとの会話が、一覧の先頭に来る。
  await ui.openPartner(withCarol, CAROL);
  await ui.send(withCarol, 'キャロルへ');
  for (const page of bobPages) await ui.expectConversations(page, [CAROL, ALICE]);

  // 入力の途中。
  await ui.bodyInput(withAlice).fill('ボブの、入力中の本文');
  for (const page of [otherTab, elsewhere]) {
    await ui.bodyInput(page).fill('アリスの、入力中の本文');
    await ui.openProfileEdit(page);
    await ui.profileEditSection(page).getByLabel(t.displayName).fill('入力中の表示名');
    await ui.profileEditSection(page).getByLabel(t.handle).fill('draft_handle');
  }

  await ui.editProfile(operated, RENAMED);

  // 本人のプロフィールと、自分が送ったメッセージの送信者。
  for (const page of alicePages) {
    await ui.expectMe(page, RENAMED);
    await expect(ui.messages(page).locator('.sender')).toHaveText([RENAMED.displayName]);
  }
  for (const page of [otherTab, elsewhere]) {
    await expect(ui.bodyInput(page)).toHaveValue('アリスの、入力中の本文');
    await expect(ui.profileEditSection(page).getByLabel(t.displayName)).toHaveValue('入力中の表示名');
    await expect(ui.profileEditSection(page).getByLabel(t.handle)).toHaveValue('draft_handle');
  }

  // 相手の一覧と、開いている会話。並びと、開いている会話は、変わらない。
  for (const page of bobPages) await ui.expectConversations(page, [CAROL, RENAMED]);
  const conversation = withAlice.getByRole('region', { name: t.conversationWith(RENAMED.displayName), exact: true });
  await expect(conversation.locator('.partner .handle')).toHaveText(RENAMED.handle);
  await expect(ui.messages(withAlice).locator('.sender')).toHaveText([RENAMED.displayName]);
  await expect(withCarol.getByRole('heading', { name: t.conversationWith(CAROL.displayName), exact: true })).toBeVisible();

  // 会話を開き直さずに、そのまま、やり取りできる。
  await expect(ui.bodyInput(withAlice)).toHaveValue('ボブの、入力中の本文');
  await withAlice.getByRole('button', { name: t.send, exact: true }).click();
  await ui.expectBodies(operated, ['アリスから', 'ボブの、入力中の本文']);
  await ui.send(operated, '変更の後の、アリスから');
  await ui.expectBodies(withAlice, ['アリスから', 'ボブの、入力中の本文', '変更の後の、アリスから']);
});

test('PF-10: 変更の時点で、アプリを開いていなかった相手が開くと、以前のメッセージを含めて、変更後のプロフィールが示される', async ({
  browser,
  app,
  ui,
}) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  await ui.send(alice, '変更の前のメッセージ');
  await ui.expectBodies(alice, ['変更の前のメッセージ']);
  await ui.editProfile(alice, RENAMED);

  const bob = await ui.login(await browser.newContext(), app, BOB);
  await ui.expectConversations(bob, [RENAMED]);
  await ui.openFromList(bob, RENAMED);
  await ui.expectBodies(bob, ['変更の前のメッセージ']);
  await expect(ui.messages(bob).locator('.sender')).toHaveText([RENAMED.displayName]);

  // 以前の表示名(新しい表示名の一部でもある)と識別名は、どこにも示されない。
  await expect(bob.getByText(ALICE.displayName, { exact: true })).toHaveCount(0);
  await expect(bob.locator('main')).not.toContainText(ALICE.handle);
});

test('PF-17: 画面の記述として解釈されうる表示名が、配信で反映された場合を含めて、文字として示され、実行されない', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const hostile: User = { ...ALICE, displayName: '<img src=x onerror=alert(1)>' };
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  await ui.send(alice, 'アリスから');
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  await ui.expectBodies(bob, ['アリスから']);
  const dialogs: string[] = [];
  for (const page of [alice, bob]) {
    page.on('dialog', async (dialog) => {
      dialogs.push(dialog.message());
      await dialog.dismiss();
    });
  }

  const expectAsText = async () => {
    await ui.expectConversations(bob, [hostile]);
    await expect(bob.getByRole('heading', { name: t.conversationWith(hostile.displayName), exact: true })).toBeVisible();
    for (const page of [alice, bob]) {
      await expect(ui.messages(page).locator('.sender')).toHaveText([hostile.displayName]);
      await expect(page.locator('main img')).toHaveCount(0);
    }
    expect(dialogs).toEqual([]);
  };

  // 配信で反映された場合。
  await ui.editProfile(alice, hostile);
  await ui.expectMe(alice, hostile);
  await expectAsText();

  // 開き直して、取得の結果として示した場合。
  await bob.reload();
  await ui.openFromList(bob, hostile);
  await expectAsText();
});
