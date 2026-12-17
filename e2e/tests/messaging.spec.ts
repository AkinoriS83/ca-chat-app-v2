// メッセージを送る(UC-09)。

import {
  ALICE,
  BOB,
  CAROL,
  expect,
  registerUsers,
  test,
} from './fixtures';

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB, CAROL);
});

test('WS-01: 送信すると、完了したメッセージとして示される', async ({ browser, app, ui }) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);

  await ui.send(alice, 'こんにちは');

  await ui.expectBodies(alice, ['こんにちは']);
  // 完了を待っている表示は、残らない。入力欄は、空になる。
  await expect(ui.outgoing(alice)).toHaveCount(0);
  await expect(ui.bodyInput(alice)).toHaveValue('');
});

test('WS-02: 相手が、会話を開いている間に送信すると、相手のタブに、操作なしに示される', async ({ browser, app, ui }) => {
  // 2つの別々のブラウザ。
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);

  await ui.send(alice, 'アリスからボブへ');
  await ui.expectBodies(bob, ['アリスからボブへ']);

  await ui.send(bob, 'ボブからアリスへ');
  await ui.expectBodies(alice, ['アリスからボブへ', 'ボブからアリスへ']);
  await ui.expectBodies(bob, ['アリスからボブへ', 'ボブからアリスへ']);
});

test('WS-03: 送信者の、もう一方のタブにも、操作なしに示される', async ({ browser, app, ui }) => {
  // 同じブラウザの、2つのタブ。2つ目は、ログインし直さずに使える(RL-13)。
  const context = await browser.newContext();
  const first = await ui.openConversation(context, app, ALICE, BOB);
  const second = await ui.openLoggedInTab(context, app, ALICE);
  await ui.openPartner(second, BOB);

  await ui.send(first, '一方のタブから');

  await ui.expectBodies(second, ['一方のタブから']);
  // 送信したタブでは、完了の応答と、配信が、1つのメッセージになる(WS-11)。
  await ui.expectBodies(first, ['一方のタブから']);
  await expect(ui.messages(first)).toHaveCount(1);
  await expect(ui.outgoing(first)).toHaveCount(0);
});

test('WS-04: アプリを開いていない間と、別の会話を開いている間のメッセージは、後から会話を開くと、示される', async ({
  browser,
  app,
  ui,
}) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);

  // ボブは、アプリを開いていない。
  await ui.send(alice, '開いていない間のメッセージ');
  await ui.expectBodies(alice, ['開いていない間のメッセージ']);

  // ボブは、アプリを開き、キャロルとの会話を開いている。
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, CAROL);
  await ui.send(alice, '別の会話を開いている間のメッセージ');
  await ui.expectBodies(alice, ['開いていない間のメッセージ', '別の会話を開いている間のメッセージ']);
  // 別の会話を開いているタブは、開いている会話に、加えない(一覧への反映は、会話の一覧と履歴の仕様 CL-07 で確かめる)。
  await expect(ui.messages(bob)).toHaveCount(0);

  await ui.openPartner(bob, ALICE);
  await ui.expectBodies(bob, ['開いていない間のメッセージ', '別の会話を開いている間のメッセージ']);
});

test('WS-08: 空の本文と、上限を超える本文は、送信できず、理由が示される', async ({ browser, app, ui, t }) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);

  // 空の本文。サーバーが拒否し、タブが、理由を示す。
  await ui.send(alice, '');
  const rejected = ui.outgoing(alice);
  await expect(rejected).toHaveCount(1);
  await expect(rejected).toContainText(t.sendFailed);
  await expect(rejected).toContainText(t.bodyEmpty);

  // 全角の空白だけの本文も、空として拒否される。
  await rejected.getByRole('button', { name: t.dismiss }).click();
  await expect(ui.outgoing(alice)).toHaveCount(0);
  await ui.send(alice, '\u3000\u3000');
  await expect(ui.outgoing(alice)).toContainText(t.bodyEmpty);
  await ui.outgoing(alice).getByRole('button', { name: t.dismiss }).click();

  // 上限を超える本文。送らずに、理由を示す。入力欄の内容は、残る。
  const tooLong = 'あ'.repeat(4001);
  await ui.send(alice, tooLong);
  await expect(alice.getByText(t.bodyTooLong)).toBeVisible();
  await expect(ui.bodyInput(alice)).toHaveValue(tooLong);
  await expect(ui.outgoing(alice)).toHaveCount(0);

  // 上限ちょうどの本文は、送信できる。拒否された本文は、保管されず、届かない。
  const limit = 'あ'.repeat(4000);
  await ui.send(alice, limit);
  await ui.expectBodies(alice, [limit]);
  await ui.expectBodies(bob, [limit]);
});

test('WS-12: メッセージは、2人の、すべてのタブで、同じ順序で示される。開き直しても、同じである', async ({
  browser,
  app,
  ui,
}) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);

  // 2人が、ほぼ同時に、続けて送信する。
  const count = 5;
  for (let i = 1; i <= count; i++) {
    await Promise.all([ui.send(alice, `アリス${i}`), ui.send(bob, `ボブ${i}`)]);
    await expect(ui.outgoing(alice)).toHaveCount(0);
    await expect(ui.outgoing(bob)).toHaveCount(0);
  }
  await expect(ui.messages(alice)).toHaveCount(count * 2);
  await expect(ui.messages(bob)).toHaveCount(count * 2);

  const order = await ui.messages(alice).locator('.body').allTextContents();
  expect(new Set(order).size).toBe(count * 2);
  await ui.expectBodies(bob, order);

  // 会話を開き直して、履歴として示された順序も、同じである。
  await ui.openPartner(alice, BOB);
  await ui.expectBodies(alice, order);
  const reopened = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
  await ui.expectBodies(reopened, order);
});
