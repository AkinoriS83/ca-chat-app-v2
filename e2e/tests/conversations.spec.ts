// 会話の一覧(UC-10)と、履歴を遡ること(UC-11 基本フロー 3)。

import type { Page } from '@playwright/test';
import { ALICE, BOB, CAROL, expect, registerUsers, sendFromPage, test, type Ui } from './fixtures';

test.beforeEach(async ({ app }) => {
  await registerUsers(app, ALICE, BOB, CAROL);
});

test('CL-10、CL-06、CL-01: 会話がない利用者には、ないことが示される。最初のメッセージで、送った側の2つのタブと、受け取った側の一覧に、操作なしに現れる', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const aliceContext = await browser.newContext();
  const alice = await ui.login(aliceContext, app, ALICE);
  const aliceOther = await ui.openLoggedInTab(aliceContext, app, ALICE);
  const bob = await ui.login(await browser.newContext(), app, BOB);
  for (const page of [alice, aliceOther, bob]) {
    await expect(ui.conversationSection(page)).toContainText(t.noConversations);
  }

  // 相手を特定して、会話を開くだけでは、現れない。
  await ui.openPartner(alice, BOB);
  await expect(ui.conversationSection(alice)).toContainText(t.noConversations);

  await ui.send(alice, 'はじめまして');
  await ui.expectConversations(bob, [ALICE]);
  await ui.expectConversations(alice, [BOB]);
  await ui.expectConversations(aliceOther, [BOB]);
  await expect(ui.conversationSection(bob)).not.toContainText(t.noConversations);

  // キャロルから届くと、先頭に現れる。アプリを開き直しても、同じ順である。
  const carol = await ui.openConversation(await browser.newContext(), app, CAROL, ALICE);
  await ui.send(carol, 'キャロルです');
  await ui.expectConversations(alice, [CAROL, BOB]);
  await alice.reload();
  await ui.expectConversations(alice, [CAROL, BOB]);
});

test('CL-05、CL-07: 一覧から会話を開いて、返信できる。別の会話を開いている間に届くと、並びが替わる', async ({
  browser,
  app,
  ui,
}) => {
  const alice = await ui.openConversation(await browser.newContext(), app, ALICE, BOB);
  await ui.send(alice, 'ボブへ');
  const carol = await ui.openConversation(await browser.newContext(), app, CAROL, ALICE);
  await ui.send(carol, 'キャロルから');
  await ui.expectConversations(alice, [CAROL, BOB]);

  // ボブは、アリスを特定したことがない。一覧から会話を開いて、返信する。
  const bob = await ui.login(await browser.newContext(), app, BOB);
  await ui.expectConversations(bob, [ALICE]);
  await ui.openFromList(bob, ALICE);
  await ui.expectBodies(bob, ['ボブへ']);

  // アリスは、キャロルとの会話を、一覧から開いている。開いている会話を、見分けられる。
  await ui.openFromList(alice, CAROL);
  await expect(ui.conversationList(alice).locator('[aria-current="true"]')).toContainText(CAROL.handle);
  await ui.send(bob, '返信です');
  await ui.expectConversations(alice, [BOB, CAROL]);
  await ui.expectBodies(alice, ['キャロルから']);

  await ui.openFromList(alice, BOB);
  await ui.expectBodies(alice, ['ボブへ', '返信です']);
});

// 101件のメッセージがある会話を、一覧から開く。送信の上限(1分に60回)に当てないように、
// 会話の2人が、50件ずつ送る(README「101件のメッセージを用意する」と同じ手順)。
async function openWith101(page: Page, bob: Page, ui: Ui): Promise<void> {
  await ui.openPartner(page, BOB);
  await ui.send(page, 'メッセージ 0');
  await ui.expectBodies(page, ['メッセージ 0']);
  await sendFromPage(page, 1, 50);
  await ui.expectConversations(bob, [ALICE]);
  await sendFromPage(bob, 51, 50);
  await page.reload();
  await ui.openFromList(page, BOB);
  await expect(ui.messages(page)).toHaveCount(50);
}

// 遡る前に、先頭にあったメッセージの、画面の中での縦の位置。
async function firstMessageTop(page: Page, ui: Ui): Promise<{ position: string; top: number }> {
  return ui
    .messages(page)
    .first()
    .evaluate((element) => ({
      position: (element as HTMLElement).dataset.position ?? '',
      top: element.getBoundingClientRect().top,
    }));
}

async function topOf(page: Page, position: string): Promise<number> {
  return page.locator(`li[data-position="${position}"]`).evaluate((element) => element.getBoundingClientRect().top);
}

const all101 = ['メッセージ 0', ...Array.from({ length: 100 }, (_, i) => `メッセージ ${i + 1}`)];

test('CL-11、CL-14: 101件のメッセージがある会話を、ページの先頭で遡ると、見ていたメッセージは動かず、すべてが示される', async ({
  browser,
  app,
  ui,
  t,
}) => {
  const alice = await ui.login(await browser.newContext(), app, ALICE);
  const bob = await ui.login(await browser.newContext(), app, BOB);
  await openWith101(alice, bob, ui);
  await ui.expectBodies(alice, all101.slice(51));

  for (const remaining of [100, 101]) {
    await alice.evaluate(() => window.scrollTo(0, 0));
    const before = await firstMessageTop(alice, ui);
    await alice.getByRole('button', { name: t.older }).click();
    await expect(ui.messages(alice)).toHaveCount(remaining);
    expect(Math.abs((await topOf(alice, before.position)) - before.top)).toBeLessThanOrEqual(1);
  }
  await ui.expectBodies(alice, all101);
  await expect(alice.getByText(t.noOlder)).toBeVisible();
  await expect(alice.getByRole('button', { name: t.older })).toHaveCount(0);
  // 加わったメッセージにも、送信者の表示名と、送信の日時が示される。
  await expect(ui.messages(alice).first().locator('.sender')).toHaveText(ALICE.displayName);
  await expect(ui.messages(alice).first().locator('time')).toHaveText(t.dateTime);
});

test('CL-14: 途中まで送ってから遡っても、見ていたメッセージは、見えたまま残る', async ({ browser, app, ui, t }) => {
  const alice = await ui.login(await browser.newContext(), app, ALICE);
  const bob = await ui.login(await browser.newContext(), app, BOB);
  await openWith101(alice, bob, ui);

  const older = alice.getByRole('button', { name: t.older });
  // 遡るボタンが、画面の上端の近くに来るまで、送る。
  await older.evaluate((button) => window.scrollBy(0, button.getBoundingClientRect().top - 10));
  expect(await alice.evaluate(() => window.scrollY)).toBeGreaterThan(0);
  const before = await firstMessageTop(alice, ui);
  await older.click();
  await expect(ui.messages(alice)).toHaveCount(100);
  const after = await topOf(alice, before.position);
  expect(Math.abs(after - before.top)).toBeLessThanOrEqual(1);
  expect(after).toBeGreaterThanOrEqual(0);
  expect(after).toBeLessThan(alice.viewportSize()?.height ?? 0);
});
