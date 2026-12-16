// 非機能(SEC-4、AC-6)。

import {
  ALICE,
  BOB,
  CAROL,
  expect,
  recordStreamFrames,
  registerUsers,
  test,
} from './fixtures';

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB, CAROL);
});

test('WS-23: 画面の記述として解釈されうる本文が、文字として示され、実行されない', async ({ browser, app, ui }) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);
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
  await ui.send(alice, body);

  for (const page of [alice, bob]) {
    // 入力された通りの文字として、示される。
    await ui.expectBodies(page, [body]);
    // 本文から、要素が作られていない。
    await expect(ui.messages(page).locator('.body *')).toHaveCount(0);
    await expect(page.locator('main img, main script, main b, main a')).toHaveCount(0);
    expect(await page.evaluate(() => (window as unknown as { __executed?: boolean }).__executed)).toBeUndefined();
  }

  // 開き直して、履歴として示した場合も、同じである。
  await ui.openPartner(bob, ALICE);
  await ui.expectBodies(bob, [body]);
  await expect(ui.messages(bob).locator('.body *')).toHaveCount(0);
  expect(await bob.evaluate(() => (window as unknown as { __executed?: boolean }).__executed)).toBeUndefined();
});

test('WS-31: アリスとボブの会話のメッセージは、キャロルのタブには、届かない', async ({ browser, app, ui }) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  const bob = await ui.openConversation(await browser.newContext(), app, BOB, ALICE);

  const carol = await ui.openLoginScreen(await browser.newContext(), app);
  const carolFrames = recordStreamFrames(carol);
  await ui.loginOn(carol, CAROL);
  await ui.openPartner(carol, ALICE);

  await ui.send(alice, 'アリスとボブだけのメッセージ');
  await ui.expectBodies(bob, ['アリスとボブだけのメッセージ']);

  // 「届かない」ことは、時間を待たずに確かめる。届かないはずのメッセージの後に、届くはずのメッセージを送り、
  // キャロルのタブに、最初に届くものが、後者であることを確かめる。
  await ui.openPartner(alice, CAROL);
  await ui.send(alice, 'アリスからキャロルへ');
  await ui.expectBodies(carol, ['アリスからキャロルへ']);

  // 画面に示されないだけでなく、タブに届く情報に、含まれない。
  expect(carolFrames).toHaveLength(1);
  expect(carolFrames.join('\n')).not.toContain('アリスとボブだけのメッセージ');
  expect(carolFrames[0]).toContain('アリスからキャロルへ');
});

test('WS-31、RL-18: ログアウトして、別の利用者としてログインした後は、前の利用者に宛てたメッセージは、そのタブに届かない', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);

  // このタブは、ボブとしてログインした後、ログアウトして、キャロルとしてログインする。
  const device = await ui.openLoginScreen(await browser.newContext(), app);
  const frames = recordStreamFrames(device);
  await ui.loginOn(device, BOB);
  await ui.openPartner(device, ALICE);
  await ui.send(alice, 'ログアウトの前の、ボブへのメッセージ');
  await ui.expectBodies(device, ['ログアウトの前の、ボブへのメッセージ']);

  await device.getByRole('button', { name: t.logout }).click();
  // ログアウトすると、ログインの画面に替わり、前の利用者の会話は、示されない。
  await expect(ui.loginHeading(device)).toBeVisible();
  await expect(device.getByText('ログアウトの前の、ボブへのメッセージ')).toHaveCount(0);
  const framesBefore = frames.length;
  await ui.loginOn(device, CAROL);
  await ui.openPartner(device, ALICE);
  await expect(ui.messages(device)).toHaveCount(0);

  await ui.send(alice, 'ログアウトの後の、ボブへのメッセージ');
  await ui.expectBodies(alice, ['ログアウトの前の、ボブへのメッセージ', 'ログアウトの後の、ボブへのメッセージ']);
  await ui.openPartner(alice, CAROL);
  await ui.send(alice, 'キャロルへのメッセージ');
  await ui.expectBodies(device, ['キャロルへのメッセージ']);

  // ログアウトの知らせ(1件)の後に届いたものは、キャロルへのメッセージだけである。
  const framesAfter = frames.slice(framesBefore).filter((frame) => !frame.includes('session_invalidated'));
  expect(framesAfter).toHaveLength(1);
  expect(framesAfter.join('\n')).not.toContain('ボブへのメッセージ');
});
