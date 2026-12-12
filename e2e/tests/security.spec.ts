// 非機能(SEC-4、AC-6)。

import type { Page } from '@playwright/test';
import {
  expect,
  expectBodies,
  messages,
  openApp,
  openConversation,
  selectPartner,
  selectUser,
  send,
  test,
} from './fixtures';

// 端末に届いた、配信のデータを、すべて記録する。画面に示されたかどうかに、依らない。
function recordStreamFrames(page: Page): string[] {
  const frames: string[] = [];
  page.on('websocket', (socket) => {
    socket.on('framereceived', (frame) => {
      frames.push(typeof frame.payload === 'string' ? frame.payload : frame.payload.toString('utf8'));
    });
  });
  return frames;
}

test('WS-23: 画面の記述として解釈されうる本文が、文字として示され、実行されない', async ({ browser, appURL }) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');
  const bob = await openConversation(await browser.newContext(), appURL, 'ボブ', 'アリス');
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
  await selectPartner(bob, 'アリス');
  await expectBodies(bob, [body]);
  await expect(messages(bob).locator('.body *')).toHaveCount(0);
  expect(await bob.evaluate(() => (window as unknown as { __executed?: boolean }).__executed)).toBeUndefined();
});

test('WS-31: アリスとボブの会話のメッセージは、キャロルの端末には、届かない', async ({ browser, appURL }) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');
  const bob = await openConversation(await browser.newContext(), appURL, 'ボブ', 'アリス');

  const carol = await openApp(await browser.newContext(), appURL);
  const carolFrames = recordStreamFrames(carol);
  await selectUser(carol, 'キャロル');
  await selectPartner(carol, 'アリス');

  await send(alice, 'アリスとボブだけのメッセージ');
  await expectBodies(bob, ['アリスとボブだけのメッセージ']);

  // 「届かない」ことは、時間を待たずに確かめる。届かないはずのメッセージの後に、届くはずのメッセージを送り、
  // キャロルの端末に、最初に届くものが、後者であることを確かめる。
  await selectPartner(alice, 'キャロル');
  await send(alice, 'アリスからキャロルへ');
  await expectBodies(carol, ['アリスからキャロルへ']);

  // 画面に示されないだけでなく、端末に届く情報に、含まれない。
  expect(carolFrames).toHaveLength(1);
  expect(carolFrames.join('\n')).not.toContain('アリスとボブだけのメッセージ');
  expect(carolFrames[0]).toContain('アリスからキャロルへ');
});

test('WS-31: 利用者を選び直した後は、前の利用者に宛てたメッセージは、その端末に届かない', async ({ browser, appURL }) => {
  const alice = await openConversation(await browser.newContext(), appURL, 'アリス', 'ボブ');

  // この端末は、ボブを選んだ後、キャロルに選び直す。
  const device = await openApp(await browser.newContext(), appURL);
  const frames = recordStreamFrames(device);
  await selectUser(device, 'ボブ');
  await selectPartner(device, 'アリス');
  await send(alice, '選び直す前の、ボブへのメッセージ');
  await expectBodies(device, ['選び直す前の、ボブへのメッセージ']);

  await selectUser(device, 'キャロル');
  const framesBefore = frames.length;
  await selectPartner(device, 'アリス');
  // 選び直すと、前の利用者の会話は、示されない。
  await expect(messages(device)).toHaveCount(0);

  await send(alice, '選び直した後の、ボブへのメッセージ');
  await expectBodies(alice, ['選び直す前の、ボブへのメッセージ', '選び直した後の、ボブへのメッセージ']);
  await selectPartner(alice, 'キャロル');
  await send(alice, 'キャロルへのメッセージ');
  await expectBodies(device, ['キャロルへのメッセージ']);

  const framesAfter = frames.slice(framesBefore);
  expect(framesAfter).toHaveLength(1);
  expect(framesAfter.join('\n')).not.toContain('ボブへのメッセージ');
});
