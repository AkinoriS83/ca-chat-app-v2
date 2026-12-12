// メッセージを送る(UC-09)。

import {
  bodyInput,
  expect,
  expectBodies,
  messages,
  openApp,
  openConversation,
  outgoing,
  selectPartner,
  selectUser,
  send,
  test,
} from './fixtures';

test('WS-01: 送信すると、完了したメッセージとして示される', async ({ browser, appURL }) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');

  await send(alice, 'こんにちは');

  await expectBodies(alice, ['こんにちは']);
  // 完了を待っている表示は、残らない。入力欄は、空になる。
  await expect(outgoing(alice)).toHaveCount(0);
  await expect(bodyInput(alice)).toHaveValue('');
});

test('WS-02: 相手が、会話を開いている間に送信すると、相手の端末に、操作なしに示される', async ({ browser, appURL }) => {
  // 2つの別々のブラウザ。
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');
  const bob = await openConversation(await browser.newContext(), appURL, 'ボブ', 'アリス');

  await send(alice, 'アリスからボブへ');
  await expectBodies(bob, ['アリスからボブへ']);

  await send(bob, 'ボブからアリスへ');
  await expectBodies(alice, ['アリスからボブへ', 'ボブからアリスへ']);
  await expectBodies(bob, ['アリスからボブへ', 'ボブからアリスへ']);
});

test('WS-03: 送信者の、もう一方の端末にも、操作なしに示される', async ({ browser, appURL }) => {
  // 同じブラウザの、2つの端末。
  const context = await browser.newContext();
  const first = await openConversation(context, appURL, 'アリス', 'ボブ');
  const second = await openConversation(context, appURL, 'アリス', 'ボブ');

  await send(first, '一方の端末から');

  await expectBodies(second, ['一方の端末から']);
  // 送信した端末では、完了の応答と、配信が、1つのメッセージになる(WS-11)。
  await expectBodies(first, ['一方の端末から']);
  await expect(messages(first)).toHaveCount(1);
  await expect(outgoing(first)).toHaveCount(0);
});

test('WS-04: アプリを開いていない間と、別の会話を開いている間のメッセージは、後から会話を開くと、示される', async ({
  browser,
  appURL,
}) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');

  // ボブは、アプリを開いていない。
  await send(alice, '開いていない間のメッセージ');
  await expectBodies(alice, ['開いていない間のメッセージ']);

  // ボブは、アプリを開き、キャロルとの会話を開いている。
  const bob = await openConversation(await browser.newContext(), appURL, 'ボブ', 'キャロル');
  await send(alice, '別の会話を開いている間のメッセージ');
  await expectBodies(alice, ['開いていない間のメッセージ', '別の会話を開いている間のメッセージ']);
  // 別の会話を開いている端末は、届いたことを示さない(WS-D5)。
  await expect(messages(bob)).toHaveCount(0);

  await selectPartner(bob, 'アリス');
  await expectBodies(bob, ['開いていない間のメッセージ', '別の会話を開いている間のメッセージ']);
});

test('WS-08: 空の本文と、上限を超える本文は、送信できず、理由が示される', async ({ browser, appURL }) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');
  const bob = await openConversation(await browser.newContext(), appURL, 'ボブ', 'アリス');

  // 空の本文。サーバーが拒否し、端末が、理由を示す。
  await send(alice, '');
  const rejected = outgoing(alice);
  await expect(rejected).toHaveCount(1);
  await expect(rejected).toContainText('送信できませんでした');
  await expect(rejected).toContainText('本文が、空です');

  // 全角の空白だけの本文も、空として拒否される。
  await rejected.getByRole('button', { name: '消す' }).click();
  await expect(outgoing(alice)).toHaveCount(0);
  await send(alice, '\u3000\u3000');
  await expect(outgoing(alice)).toContainText('本文が、空です');
  await outgoing(alice).getByRole('button', { name: '消す' }).click();

  // 上限を超える本文。送らずに、理由を示す。入力欄の内容は、残る。
  const tooLong = 'あ'.repeat(4001);
  await send(alice, tooLong);
  await expect(alice.getByText('本文が、長さの上限(4,000文字)を超えています')).toBeVisible();
  await expect(bodyInput(alice)).toHaveValue(tooLong);
  await expect(outgoing(alice)).toHaveCount(0);

  // 上限ちょうどの本文は、送信できる。拒否された本文は、保管されず、届かない。
  const limit = 'あ'.repeat(4000);
  await send(alice, limit);
  await expectBodies(alice, [limit]);
  await expectBodies(bob, [limit]);
});

test('WS-12: メッセージは、2人の、すべての端末で、同じ順序で示される。開き直しても、同じである', async ({
  browser,
  appURL,
}) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');
  const bob = await openConversation(await browser.newContext(), appURL, 'ボブ', 'アリス');

  // 2人が、ほぼ同時に、続けて送信する。
  const count = 5;
  for (let i = 1; i <= count; i++) {
    await Promise.all([send(alice, `アリス${i}`), send(bob, `ボブ${i}`)]);
    await expect(outgoing(alice)).toHaveCount(0);
    await expect(outgoing(bob)).toHaveCount(0);
  }
  await expect(messages(alice)).toHaveCount(count * 2);
  await expect(messages(bob)).toHaveCount(count * 2);

  const order = await messages(alice).locator('.body').allTextContents();
  expect(new Set(order).size).toBe(count * 2);
  await expectBodies(bob, order);

  // 会話を開き直して、履歴として示された順序も、同じである。
  await selectPartner(alice, 'ボブ');
  await expectBodies(alice, order);
  const reopened = await openApp(await browser.newContext(), appURL);
  await selectUser(reopened, 'ボブ');
  await selectPartner(reopened, 'アリス');
  await expectBodies(reopened, order);
});
