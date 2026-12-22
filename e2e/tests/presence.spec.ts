// プレゼンス(UC-12)。オフラインは、ログアウトで作る。接続を失ってからの時間に依る基準(PS-02 など)は、サーバーのテストで確かめる。

import { ALICE, BOB, CAROL, expect, recordStreamFrames, registerUsers, test } from './fixtures';

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB, CAROL);
});

test('PS-01、PS-07、PS-08: 相手のログインとログアウトが、すべてのタブと、別の端末に、操作なしに反映される', async ({
  browser,
  app,
  ui,
  t,
}) => {
  // アリスは、ボブ、キャロルの順に、最初のメッセージを送る。2人とも、ログインしていない。
  const context = await browser.newContext();
  const withBob = await ui.openConversation(context, app, ALICE, BOB);
  await ui.send(withBob, 'ボブへ');
  await ui.expectConversations(withBob, [BOB]);
  const withCarol = await ui.openLoggedInTab(context, app, ALICE);
  await ui.openPartner(withCarol, CAROL);
  await ui.send(withCarol, 'キャロルへ');
  const withNone = await ui.openLoggedInTab(context, app, ALICE);
  const otherDevice = await ui.login(await browser.newContext(), app, ALICE);

  // ボブとの会話を開いているタブ、別の会話を開いているタブ、会話を開いていないタブ、別の端末。
  const pages = [withBob, withCarol, withNone, otherDevice];
  const expectBob = async (text: string) => {
    for (const page of pages) {
      await expect(ui.presenceInList(page, BOB)).toHaveText(text);
      await expect(ui.presenceInList(page, CAROL)).toHaveText(t.offline);
      await ui.expectConversations(page, [CAROL, BOB]); // 並びは、変わらない。
    }
    await expect(ui.presenceInConversation(withBob, BOB)).toHaveText(text);
    await expect(ui.presenceInConversation(withCarol, CAROL)).toHaveText(t.offline);
  };
  await expectBob(t.offline);

  const bob = await ui.login(await browser.newContext(), app, BOB);
  await expectBob(t.online);
  // ボブが、アプリを開いた時点で、既にオンラインであるアリスは、オンラインと示される。
  await expect(ui.presenceInList(bob, ALICE)).toHaveText(t.online);
  await ui.openFromList(bob, ALICE);
  await expect(ui.presenceInConversation(bob, ALICE)).toHaveText(t.online);

  await bob.getByRole('button', { name: t.logout }).click();
  await expectBob(t.offline);
});

test('PS-09: 会話が成立していない相手には、示されない。最初のメッセージで、双方に示され、以後の変化が届く', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const carol = await ui.openLoginScreen(await browser.newContext(), app);
  const carolFrames = recordStreamFrames(carol);
  await ui.loginOn(carol, CAROL);
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, CAROL);
  await ui.openPartner(carol, ALICE);

  // 最初のメッセージの送信が、拒否された後も、同じである。
  await ui.send(alice, '');
  await expect(ui.outgoing(alice)).toContainText(t.bodyEmpty);
  for (const page of [alice, carol]) {
    await expect(page.getByRole('heading', { name: t.conversations, exact: true })).toBeVisible();
    await expect(page.locator('.presence')).toHaveCount(0);
    await expect(page.getByText(t.online, { exact: true })).toHaveCount(0);
    await expect(page.getByText(t.offline, { exact: true })).toHaveCount(0);
  }
  expect(carolFrames).toEqual([]);

  await ui.send(alice, 'はじめまして');
  await expect(ui.presenceInList(alice, CAROL)).toHaveText(t.online);
  await expect(ui.presenceInConversation(alice, CAROL)).toHaveText(t.online);
  await expect(ui.presenceInList(carol, ALICE)).toHaveText(t.online);
  await expect(ui.presenceInConversation(carol, ALICE)).toHaveText(t.online);

  await alice.getByRole('button', { name: t.logout }).click();
  await expect(ui.presenceInList(carol, ALICE)).toHaveText(t.offline);
  await expect(ui.presenceInConversation(carol, ALICE)).toHaveText(t.offline);
});
