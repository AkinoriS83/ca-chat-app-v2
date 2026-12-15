// 非機能(SEC-4、AC-6)。

import {
  ALICE,
  BOB,
  CAROL,
  expect,
  expectBodies,
  loginHeading,
  loginOn,
  messages,
  openConversation,
  openLoginScreen,
  openPartner,
  recordStreamFrames,
  registerUsers,
  send,
  test,
} from './fixtures';

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB, CAROL);
});

test('WS-23: 画面の記述として解釈されうる本文が、文字として示され、実行されない', async ({ browser, app }) => {
  const alice = await openConversation(await browser.newContext(), app, ALICE, BOB);
  const bob = await openConversation(await browser.newContext(), app, BOB, ALICE);
  for (const page of [alice, bob]) {
    page.on('dialog', () => {
      throw new Error('本文が、プログラムとして実行された');
    });
  }

  const body = [
    '<script>window.__executed = true</script>',
    '<img src=x onerror="window.__executed = true">',
    '<b>太字</b> &amp; {@html x} ${1 + 1}',
    '<a href="javascript:window.__executed = true">リンク</a>',
  ].join('\n');
  await send(alice, body);

  for (const page of [alice, bob]) {
    // 入力された通りの文字として、示される。
    await expectBodies(page, [body]);
    // 本文から、要素が作られていない。
    await expect(messages(page).locator('.body *')).toHaveCount(0);
    await expect(page.locator('main img, main script, main b, main a')).toHaveCount(0);
    expect(await page.evaluate(() => (window as unknown as { __executed?: boolean }).__executed)).toBeUndefined();
  }

  // 開き直して、履歴として示した場合も、同じである。
  await openPartner(bob, ALICE);
  await expectBodies(bob, [body]);
  await expect(messages(bob).locator('.body *')).toHaveCount(0);
  expect(await bob.evaluate(() => (window as unknown as { __executed?: boolean }).__executed)).toBeUndefined();
});

test('WS-31: アリスとボブの会話のメッセージは、キャロルのタブには、届かない', async ({ browser, app }) => {
  const alice = await openConversation(await browser.newContext(), app, ALICE, BOB);
  const bob = await openConversation(await browser.newContext(), app, BOB, ALICE);

  const carol = await openLoginScreen(await browser.newContext(), app);
  const carolFrames = recordStreamFrames(carol);
  await loginOn(carol, CAROL);
  await openPartner(carol, ALICE);

  await send(alice, 'アリスとボブだけのメッセージ');
  await expectBodies(bob, ['アリスとボブだけのメッセージ']);

  // 「届かない」ことは、時間を待たずに確かめる。届かないはずのメッセージの後に、届くはずのメッセージを送り、
  // キャロルのタブに、最初に届くものが、後者であることを確かめる。
  await openPartner(alice, CAROL);
  await send(alice, 'アリスからキャロルへ');
  await expectBodies(carol, ['アリスからキャロルへ']);

  // 画面に示されないだけでなく、タブに届く情報に、含まれない。
  expect(carolFrames).toHaveLength(1);
  expect(carolFrames.join('\n')).not.toContain('アリスとボブだけのメッセージ');
  expect(carolFrames[0]).toContain('アリスからキャロルへ');
});

test('WS-31、RL-18: ログアウトして、別の利用者としてログインした後は、前の利用者に宛てたメッセージは、そのタブに届かない', async ({
  browser,
  app,
}) => {
  const alice = await openConversation(await browser.newContext(), app, ALICE, BOB);

  // このタブは、ボブとしてログインした後、ログアウトして、キャロルとしてログインする。
  const device = await openLoginScreen(await browser.newContext(), app);
  const frames = recordStreamFrames(device);
  await loginOn(device, BOB);
  await openPartner(device, ALICE);
  await send(alice, 'ログアウトの前の、ボブへのメッセージ');
  await expectBodies(device, ['ログアウトの前の、ボブへのメッセージ']);

  await device.getByRole('button', { name: 'ログアウト' }).click();
  // ログアウトすると、ログインの画面に替わり、前の利用者の会話は、示されない。
  await expect(loginHeading(device)).toBeVisible();
  await expect(device.getByText('ログアウトの前の、ボブへのメッセージ')).toHaveCount(0);
  const framesBefore = frames.length;
  await loginOn(device, CAROL);
  await openPartner(device, ALICE);
  await expect(messages(device)).toHaveCount(0);

  await send(alice, 'ログアウトの後の、ボブへのメッセージ');
  await expectBodies(alice, ['ログアウトの前の、ボブへのメッセージ', 'ログアウトの後の、ボブへのメッセージ']);
  await openPartner(alice, CAROL);
  await send(alice, 'キャロルへのメッセージ');
  await expectBodies(device, ['キャロルへのメッセージ']);

  // ログアウトの知らせ(1件)の後に届いたものは、キャロルへのメッセージだけである。
  const framesAfter = frames.slice(framesBefore).filter((frame) => !frame.includes('session_invalidated'));
  expect(framesAfter).toHaveLength(1);
  expect(framesAfter.join('\n')).not.toContain('ボブへのメッセージ');
});
