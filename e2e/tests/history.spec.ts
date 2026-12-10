// 会話の履歴を読む(UC-11)と、仮実装(利用者の選択、相手の選択)。

import {
  expect,
  expectBodies,
  messages,
  openApp,
  openConversation,
  partnerButtons,
  selectPartner,
  selectUser,
  send,
  test,
  userButtons,
} from './fixtures';

test('WS-14: 会話を開くと、送信者の表示名、送信の日時、本文が示される', async ({ browser, appURL }) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');
  await send(alice, 'アリスのメッセージ');
  await expectBodies(alice, ['アリスのメッセージ']);

  const bob = await openConversation(await browser.newContext(), appURL, 'ボブ', 'アリス');
  await send(bob, 'ボブのメッセージ');
  await expectBodies(bob, ['アリスのメッセージ', 'ボブのメッセージ']);

  // 会話を開き直して、履歴として示す。
  await selectPartner(alice, 'ボブ');
  await expectBodies(alice, ['アリスのメッセージ', 'ボブのメッセージ']);

  for (const page of [alice, bob]) {
    const first = messages(page).nth(0);
    const second = messages(page).nth(1);
    await expect(first.locator('.sender')).toHaveText('アリス');
    await expect(second.locator('.sender')).toHaveText('ボブ');
    // 送信の日時は、年月日と、時、分を示す(WS-D3)。
    for (const item of [first, second]) {
      await expect(item.locator('time')).toHaveText(/^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}$/);
    }
  }
  // 2人の端末で、送信の日時は、同じ時点である。
  const sentAt = (page: typeof alice) =>
    messages(page)
      .locator('time')
      .evaluateAll((elements) => elements.map((element) => element.getAttribute('datetime')));
  expect(await sentAt(alice)).toEqual(await sentAt(bob));

  // 自分が送ったメッセージと、相手が送ったメッセージを、見分けられる。
  await expect(messages(alice).nth(0)).toHaveClass(/mine/);
  await expect(messages(alice).nth(1)).not.toHaveClass(/mine/);
  await expect(messages(bob).nth(0)).not.toHaveClass(/mine/);
  await expect(messages(bob).nth(1)).toHaveClass(/mine/);
});

test('WS-16: 成立していない会話を開くと、メッセージがないことが示される', async ({ browser, appURL }) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');
  await expect(alice.getByText('メッセージは、まだありません')).toBeVisible();
  await expect(messages(alice)).toHaveCount(0);

  // 相手を選んだだけでは、会話は成立しない。相手の側でも、メッセージがないことが示される。
  const bob = await openConversation(await browser.newContext(), appURL, 'ボブ', 'アリス');
  await expect(bob.getByText('メッセージは、まだありません')).toBeVisible();
});

test('WS-18: 本文は、入力された通りに示される。改行は、改行として示される', async ({ browser, appURL }) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');
  const bob = await openConversation(await browser.newContext(), appURL, 'ボブ', 'アリス');

  const body = '  1行目\n\n  3行目(前後の空白を含む)  \n';
  await send(alice, body);

  for (const page of [alice, bob]) {
    await expectBodies(page, [body]);
    const element = messages(page).locator('.body');
    // 改行と、連続する空白を、そのまま示す。
    await expect(element).toHaveCSS('white-space', 'pre-wrap');
  }

  // 開き直して、履歴として示された本文も、同じである。
  await selectPartner(bob, 'アリス');
  await expectBodies(bob, [body]);
});

test('WS-19: 3人の固定ユーザーから、1人を選べる。選び直せる。同じブラウザの2つの端末で、別の利用者を選べる', async ({
  browser,
  appURL,
}) => {
  const context = await browser.newContext();
  const first = await openApp(context, appURL);
  await expect(userButtons(first)).toHaveText(['アリス', 'ボブ', 'キャロル']);
  // 利用者を選ぶまでは、相手の候補を示さない。
  await expect(first.getByRole('region', { name: '相手の候補' })).toHaveCount(0);

  await selectUser(first, 'キャロル');
  await expect(userButtons(first).filter({ hasText: 'キャロル' })).toHaveAttribute('aria-pressed', 'true');

  // 選び直す。
  await selectUser(first, 'アリス');
  await expect(userButtons(first).filter({ hasText: 'アリス' })).toHaveAttribute('aria-pressed', 'true');
  await expect(userButtons(first).filter({ hasText: 'キャロル' })).toHaveAttribute('aria-pressed', 'false');

  // 同じブラウザの、もう1つの端末で、別の利用者を選び、同時に操作する。
  const second = await openApp(context, appURL);
  await selectUser(second, 'ボブ');
  await expect(userButtons(first).filter({ hasText: 'アリス' })).toHaveAttribute('aria-pressed', 'true');

  await selectPartner(first, 'ボブ');
  await selectPartner(second, 'アリス');
  await send(first, 'アリスから');
  await send(second, 'ボブから');
  await expectBodies(first, ['アリスから', 'ボブから']);
  await expectBodies(second, ['アリスから', 'ボブから']);
  await expect(messages(first).nth(0)).toHaveClass(/mine/);
  await expect(messages(second).nth(1)).toHaveClass(/mine/);
});

test('WS-20: 相手の候補として、自分を除く固定ユーザーが示され、選ぶと、会話が開く', async ({ browser, appURL }) => {
  const page = await openApp(await browser.newContext(), appURL);

  await selectUser(page, 'アリス');
  await expect(partnerButtons(page)).toHaveText(['ボブ', 'キャロル']);

  await selectUser(page, 'ボブ');
  await expect(partnerButtons(page)).toHaveText(['アリス', 'キャロル']);

  // 相手を選ぶまでは、会話と、入力を示さない。
  await expect(page.getByRole('textbox', { name: '本文' })).toHaveCount(0);

  await selectPartner(page, 'キャロル');
  await expect(page.getByRole('heading', { name: 'キャロル との会話' })).toBeVisible();
  await expect(partnerButtons(page).filter({ hasText: 'キャロル' })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('textbox', { name: '本文' })).toBeVisible();
});
