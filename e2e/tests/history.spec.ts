// 会話の履歴を読む(UC-11)。

import {
  ALICE,
  BOB,
  expect,
  registerUsers,
  test,
} from './fixtures';

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB);
});

test('WS-14: 会話を開くと、送信者の表示名、送信の日時、本文が示される', async ({ browser, app, ui, t }) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  await ui.send(alice, 'アリスのメッセージ');
  await ui.expectBodies(alice, ['アリスのメッセージ']);

  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  await ui.send(bob, 'ボブのメッセージ');
  await ui.expectBodies(bob, ['アリスのメッセージ', 'ボブのメッセージ']);

  // 会話を開き直して、履歴として示す。
  await ui.openPartner(alice, BOB);
  await ui.expectBodies(alice, ['アリスのメッセージ', 'ボブのメッセージ']);

  for (const page of [alice, bob]) {
    const first = ui.messages(page).nth(0);
    const second = ui.messages(page).nth(1);
    await expect(first.locator('.sender')).toHaveText('アリス');
    await expect(second.locator('.sender')).toHaveText('ボブ');
    // 送信の日時は、年月日と、時、分を、表示言語の形で示す(WS-D3、ML-D4)。
    for (const item of [first, second]) {
      await expect(item.locator('time')).toHaveText(t.dateTime);
    }
  }
  // 2人のタブで、送信の日時は、同じ時点である。
  const sentAt = (page: typeof alice) =>
    ui.messages(page)
      .locator('time')
      .evaluateAll((elements) => elements.map((element) => element.getAttribute('datetime')));
  expect(await sentAt(alice)).toEqual(await sentAt(bob));

  // 自分が送ったメッセージと、相手が送ったメッセージを、見分けられる。
  await expect(ui.messages(alice).nth(0)).toHaveClass(/mine/);
  await expect(ui.messages(alice).nth(1)).not.toHaveClass(/mine/);
  await expect(ui.messages(bob).nth(0)).not.toHaveClass(/mine/);
  await expect(ui.messages(bob).nth(1)).toHaveClass(/mine/);
});

test('WS-16: 成立していない会話を開くと、メッセージがないことが示される', async ({ browser, app, ui, t }) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  await expect(alice.getByText(t.empty)).toBeVisible();
  await expect(ui.messages(alice)).toHaveCount(0);

  // 相手を特定して、会話を開いただけでは、会話は成立しない(RL-21)。相手の側でも、メッセージがないことが示される。
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  await expect(bob.getByText(t.empty)).toBeVisible();
});

test('WS-18: 本文は、入力された通りに示される。改行は、改行として示される', async ({ browser, app, ui }) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);

  const body = '  1行目\n\n  3行目(前後の空白を含む)  \n';
  await ui.send(alice, body);

  for (const page of [alice, bob]) {
    await ui.expectBodies(page, [body]);
    const element = ui.messages(page).locator('.body');
    // 改行と、連続する空白を、そのまま示す。
    await expect(element).toHaveCSS('white-space', 'pre-wrap');
  }

  // 開き直して、履歴として示された本文も、同じである。
  await ui.openPartner(bob, ALICE);
  await ui.expectBodies(bob, [body]);
});
