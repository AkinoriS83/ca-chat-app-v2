// 状態と手順のテスト。Transport を、偽の実装に替える。10秒の待ちは、時計を進めて確かめる。

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Chat, MAX_BODY_LENGTH, WAIT_MS } from './chat';
import type { Message, Result, Transport, User } from './types';

const USERS: User[] = [
  { id: 'alice', displayName: 'アリス' },
  { id: 'bob', displayName: 'ボブ' },
  { id: 'carol', displayName: 'キャロル' },
];

type Deferred<T> = { promise: Promise<T>; resolve: (value: T) => void };

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

type SendCall = { me: string; partner: string; sendId: string; body: string; result: Deferred<Result<Message>> };
type HistoryCall = { me: string; partner: string; signal: AbortSignal; result: Deferred<Result<Message[]>> };
type StreamCall = { me: string; onMessage: (m: Message) => void; closed: boolean };

class FakeTransport implements Transport {
  usersResult: Result<User[]> = { kind: 'ok', value: USERS };
  sends: SendCall[] = [];
  histories: HistoryCall[] = [];
  streams: StreamCall[] = [];

  listUsers(): Promise<Result<User[]>> {
    return Promise.resolve(this.usersResult);
  }

  readHistory(me: string, partner: string, signal: AbortSignal): Promise<Result<Message[]>> {
    const result = deferred<Result<Message[]>>();
    this.histories.push({ me, partner, signal, result });
    return result.promise;
  }

  sendMessage(me: string, partner: string, sendId: string, body: string): Promise<Result<Message>> {
    const result = deferred<Result<Message>>();
    this.sends.push({ me, partner, sendId, body, result });
    return result.promise;
  }

  openStream(me: string, onMessage: (m: Message) => void): () => void {
    const call: StreamCall = { me, onMessage, closed: false };
    this.streams.push(call);
    return () => {
      call.closed = true;
    };
  }

  lastSend(): SendCall {
    const call = this.sends.at(-1);
    if (!call) throw new Error('送信の要求がない');
    return call;
  }

  lastHistory(): HistoryCall {
    const call = this.histories.at(-1);
    if (!call) throw new Error('履歴の要求がない');
    return call;
  }

  lastStream(): StreamCall {
    const call = this.streams.at(-1);
    if (!call) throw new Error('配信の接続がない');
    return call;
  }
}

function message(position: number, overrides: Partial<Message> = {}): Message {
  return {
    partnerId: 'bob',
    position,
    senderId: 'bob',
    body: `本文${position}`,
    sentAt: '2026-12-10T04:05:06.000Z',
    ...overrides,
  };
}

// 約束の結果が、状態に反映されるまで、待つ。
async function settle(): Promise<void> {
  await vi.advanceTimersByTimeAsync(0);
}

let transport: FakeTransport;
let chat: Chat;
let nextId: number;

// アリスを選び、ボブとの会話を開いて、空の履歴を読み終えた状態にする。
async function openConversation(): Promise<void> {
  await chat.start();
  chat.selectUser('alice');
  chat.selectPartner('bob');
  transport.lastHistory().result.resolve({ kind: 'ok', value: [] });
  await settle();
}

beforeEach(() => {
  vi.useFakeTimers();
  transport = new FakeTransport();
  nextId = 0;
  chat = new Chat({ transport, newSendId: () => `send-${++nextId}` });
});

afterEach(() => {
  vi.useRealTimers();
});

describe('起動と、利用者の選択', () => {
  it('起動すると、固定ユーザーの一覧を取得する', async () => {
    expect(chat.getState().users).toBe('loading');
    await chat.start();
    expect(chat.getState().users).toEqual(USERS);
  });

  it('一覧を得られなかった場合は、failed にする', async () => {
    for (const result of [{ kind: 'unreachable' }, { kind: 'failed' }] as const) {
      transport.usersResult = result;
      await chat.start();
      expect(chat.getState().users).toBe('failed');
    }
  });

  it('利用者を選ぶと、その利用者で、配信の接続を開く', async () => {
    await chat.start();
    chat.selectUser('alice');
    expect(chat.getState().me).toEqual(USERS[0]);
    expect(transport.streams).toHaveLength(1);
    expect(transport.lastStream().me).toBe('alice');
  });

  it('一覧にない利用者は、選べない', async () => {
    await chat.start();
    chat.selectUser('mallory');
    expect(chat.getState().me).toBeNull();
    expect(transport.streams).toHaveLength(0);
  });

  it('利用者を選び直すと、接続を閉じ、会話についての状態を消し、新しい利用者で、接続を開く(WS-31)', async () => {
    await openConversation();
    chat.send('完了を待つ送信');
    const oldStream = transport.lastStream();
    oldStream.onMessage(message(1));
    expect(chat.getState().messages).toHaveLength(1);

    chat.selectUser('carol');

    expect(oldStream.closed).toBe(true);
    expect(transport.lastStream().me).toBe('carol');
    expect(chat.getState()).toMatchObject({
      me: USERS[2],
      partner: null,
      history: 'none',
      messages: [],
      outgoing: [],
    });

    // 閉じた接続から届いたメッセージは、捨てる。キャロルが、ボブとの会話を開いていても、示さない。
    chat.selectPartner('bob');
    transport.lastHistory().result.resolve({ kind: 'ok', value: [] });
    await settle();
    oldStream.onMessage(message(2, { body: 'アリスに宛てたメッセージ' }));
    expect(chat.getState().messages).toEqual([]);
  });

  it('自分自身は、相手に選べない', async () => {
    await chat.start();
    chat.selectUser('alice');
    chat.selectPartner('alice');
    expect(chat.getState().partner).toBeNull();
    expect(transport.histories).toHaveLength(0);
  });
});

describe('履歴', () => {
  it('相手を選ぶと、履歴を取得して、位置の順に示す', async () => {
    await chat.start();
    chat.selectUser('alice');
    chat.selectPartner('bob');
    expect(chat.getState()).toMatchObject({ partner: USERS[1], history: 'loading' });
    expect(transport.lastHistory()).toMatchObject({ me: 'alice', partner: 'bob' });

    transport.lastHistory().result.resolve({ kind: 'ok', value: [message(2), message(1), message(3)] });
    await settle();
    expect(chat.getState().history).toBe('loaded');
    expect(chat.getState().messages.map((m) => m.position)).toEqual([1, 2, 3]);
  });

  it.each([{ kind: 'unreachable' }, { kind: 'failed' }, { kind: 'rejected', reason: 'partner_not_found' }] as const)(
    '取得できなかった場合($kind)は、failed にする(WS-38)',
    async (result) => {
      await chat.start();
      chat.selectUser('alice');
      chat.selectPartner('bob');
      transport.lastHistory().result.resolve(result);
      await settle();
      expect(chat.getState().history).toBe('failed');
    },
  );

  it('10秒のうちに、結果が届かない場合は、failed にして、要求を取り消す(WS-38)', async () => {
    await chat.start();
    chat.selectUser('alice');
    chat.selectPartner('bob');
    const call = transport.lastHistory();

    await vi.advanceTimersByTimeAsync(WAIT_MS - 1);
    expect(chat.getState().history).toBe('loading');
    expect(call.signal.aborted).toBe(false);

    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState().history).toBe('failed');
    expect(call.signal.aborted).toBe(true);

    // 待ちが尽きた後に届いた結果は、捨てる。
    call.result.resolve({ kind: 'ok', value: [message(1)] });
    await settle();
    expect(chat.getState().history).toBe('failed');
    expect(chat.getState().messages).toEqual([]);
  });

  it('10秒より前に、結果が届いた場合は、後から failed にならない', async () => {
    await openConversation();
    await vi.advanceTimersByTimeAsync(WAIT_MS * 2);
    expect(chat.getState().history).toBe('loaded');
  });

  it('相手を替えた後に届いた、替える前の履歴は、捨てる', async () => {
    await chat.start();
    chat.selectUser('alice');
    chat.selectPartner('bob');
    const bobHistory = transport.lastHistory();
    chat.selectPartner('carol');
    const carolHistory = transport.lastHistory();

    bobHistory.result.resolve({ kind: 'ok', value: [message(1)] });
    await settle();
    expect(chat.getState()).toMatchObject({ history: 'loading', messages: [] });

    carolHistory.result.resolve({ kind: 'ok', value: [message(1, { partnerId: 'carol', senderId: 'carol' })] });
    await settle();
    expect(chat.getState().history).toBe('loaded');
    expect(chat.getState().messages).toEqual([message(1, { partnerId: 'carol', senderId: 'carol' })]);
  });

  it('同じ相手を選び直すと、会話を開き直す', async () => {
    await openConversation();
    transport.lastStream().onMessage(message(1));
    chat.selectPartner('bob');
    expect(chat.getState()).toMatchObject({ history: 'loading', messages: [] });
    expect(transport.histories).toHaveLength(2);
  });

  it('履歴の取得の途中に届いた配信も、同じ手順で合わせる', async () => {
    await chat.start();
    chat.selectUser('alice');
    chat.selectPartner('bob');
    transport.lastStream().onMessage(message(3));
    transport.lastHistory().result.resolve({ kind: 'ok', value: [message(1), message(2), message(3)] });
    await settle();
    expect(chat.getState().messages.map((m) => m.position)).toEqual([1, 2, 3]);
  });
});

describe('配信', () => {
  it('開いている会話のメッセージを、届いた順に依らず、位置の順に示す(WS-12)', async () => {
    await openConversation();
    const stream = transport.lastStream();
    stream.onMessage(message(2));
    stream.onMessage(message(1));
    stream.onMessage(message(4));
    stream.onMessage(message(3));
    expect(chat.getState().messages.map((m) => m.position)).toEqual([1, 2, 3, 4]);
  });

  it('同じ位置のメッセージは、1つだけ示す', async () => {
    await openConversation();
    const stream = transport.lastStream();
    stream.onMessage(message(1));
    stream.onMessage(message(1));
    expect(chat.getState().messages).toHaveLength(1);
  });

  it('別の会話のメッセージと、相手を選んでいないときのメッセージは、捨てる(WS-D5)', async () => {
    await chat.start();
    chat.selectUser('alice');
    const stream = transport.lastStream();
    stream.onMessage(message(1));
    expect(chat.getState().messages).toEqual([]);

    chat.selectPartner('bob');
    transport.lastHistory().result.resolve({ kind: 'ok', value: [] });
    await settle();
    stream.onMessage(message(1, { partnerId: 'carol', senderId: 'carol' }));
    expect(chat.getState().messages).toEqual([]);
  });
});

describe('送信', () => {
  it('送信の識別子を作り、完了を待つ送信として示す。完了すると、保管した順の位置に示す', async () => {
    await openConversation();
    transport.lastStream().onMessage(message(1));

    expect(chat.send('こんにちは')).toBe(true);
    expect(chat.getState().outgoing).toEqual([{ sendId: 'send-1', body: 'こんにちは', status: 'sending' }]);
    expect(transport.lastSend()).toMatchObject({ me: 'alice', partner: 'bob', sendId: 'send-1', body: 'こんにちは' });
    // 完了を待っている送信は、会話の順序に含めない(WS-D3)。
    expect(chat.getState().messages.map((m) => m.position)).toEqual([1]);

    // 完了の前に、相手のメッセージが保管された。
    transport.lastStream().onMessage(message(3));
    transport.lastSend().result.resolve({
      kind: 'ok',
      value: message(2, { senderId: 'alice', body: 'こんにちは', sendId: 'send-1' }),
    });
    await settle();
    expect(chat.getState().outgoing).toEqual([]);
    expect(chat.getState().messages.map((m) => m.position)).toEqual([1, 2, 3]);
  });

  it('利用者と相手を選ぶまでは、送らない', async () => {
    await chat.start();
    expect(chat.send('a')).toBe(false);
    chat.selectUser('alice');
    expect(chat.send('a')).toBe(false);
    expect(transport.sends).toHaveLength(0);
  });

  it('4,000文字を超える本文は、送らずに、理由を示す。4,000文字は、送る', async () => {
    await openConversation();
    expect(chat.send('あ'.repeat(MAX_BODY_LENGTH + 1))).toBe(false);
    expect(chat.getState().inputError).toBe('body_too_long');
    expect(chat.getState().outgoing).toEqual([]);
    expect(transport.sends).toHaveLength(0);

    // 入力欄の内容が変わると、理由を消す。
    chat.inputChanged();
    expect(chat.getState().inputError).toBeNull();

    // 符号位置で数える(絵文字は、1文字)。改行は、揃えた後で数える。
    expect(chat.send('😀'.repeat(MAX_BODY_LENGTH))).toBe(true);
    expect(chat.send('a\r\n'.repeat(MAX_BODY_LENGTH / 2))).toBe(true);
    expect(transport.sends).toHaveLength(2);
  });

  it('空の本文は、端末では検証せず、サーバーの拒否を示す', async () => {
    await openConversation();
    expect(chat.send('')).toBe(true);
    transport.lastSend().result.resolve({ kind: 'rejected', reason: 'body_empty' });
    await settle();
    expect(chat.getState().outgoing).toEqual([{ sendId: 'send-1', body: '', status: 'rejected', reason: 'body_empty' }]);
  });

  it('知らない符号の拒否は、other とする', async () => {
    await openConversation();
    chat.send('a');
    transport.lastSend().result.resolve({ kind: 'rejected', reason: 'identity_invalid' });
    await settle();
    expect(chat.getState().outgoing[0]).toMatchObject({ status: 'rejected', reason: 'other' });
  });

  it.each([{ kind: 'failed' }, { kind: 'unreachable' }] as const)(
    '処理の失敗の応答と、応答を得られない場合($kind)は、10秒を待たずに、送信できなかったことを示す(WS-10)',
    async (result) => {
      await openConversation();
      chat.send('a');
      transport.lastSend().result.resolve(result);
      await settle();
      expect(chat.getState().outgoing).toEqual([{ sendId: 'send-1', body: 'a', status: 'failed' }]);
    },
  );

  it('10秒のうちに、結果が届かない場合は、送信できなかったことを示す(WS-10)', async () => {
    await openConversation();
    chat.send('a');
    await vi.advanceTimersByTimeAsync(WAIT_MS - 1);
    expect(chat.getState().outgoing[0]?.status).toBe('sending');
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState().outgoing[0]?.status).toBe('failed');
  });

  it('送り直しは、同じ送信の識別子と、同じ本文を使う(WS-10、WS-D2)', async () => {
    await openConversation();
    chat.send('送り直す本文');
    transport.lastSend().result.resolve({ kind: 'unreachable' });
    await settle();

    chat.retry('send-1');
    expect(chat.getState().outgoing).toEqual([{ sendId: 'send-1', body: '送り直す本文', status: 'sending' }]);
    expect(transport.sends).toHaveLength(2);
    expect(transport.lastSend()).toMatchObject({ me: 'alice', partner: 'bob', sendId: 'send-1', body: '送り直す本文' });

    transport.lastSend().result.resolve({
      kind: 'ok',
      value: message(1, { senderId: 'alice', body: '送り直す本文', sendId: 'send-1' }),
    });
    await settle();
    expect(chat.getState().outgoing).toEqual([]);
    expect(chat.getState().messages).toHaveLength(1);
  });

  it('送り直せるのは、送信できなかった送信だけである', async () => {
    await openConversation();
    chat.send('a');
    chat.retry('send-1'); // 送信中
    expect(transport.sends).toHaveLength(1);
    transport.lastSend().result.resolve({ kind: 'rejected', reason: 'body_empty' });
    await settle();
    chat.retry('send-1'); // 拒否された
    expect(transport.sends).toHaveLength(1);
  });

  it('送信できなかったことを示した後に、完了が届いた場合は、完了したメッセージとして示す(WS-10)', async () => {
    await openConversation();
    chat.send('遅れて完了する本文');
    const first = transport.lastSend();
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState().outgoing[0]?.status).toBe('failed');

    first.result.resolve({
      kind: 'ok',
      value: message(1, { senderId: 'alice', body: '遅れて完了する本文', sendId: 'send-1' }),
    });
    await settle();
    expect(chat.getState().outgoing).toEqual([]);
    expect(chat.getState().messages.map((m) => m.body)).toEqual(['遅れて完了する本文']);
  });

  it('送信できなかったことを示した後に、拒否が届いた場合は、拒否として示す', async () => {
    await openConversation();
    chat.send('a');
    const first = transport.lastSend();
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    first.result.resolve({ kind: 'rejected', reason: 'body_invalid_char' });
    await settle();
    expect(chat.getState().outgoing[0]).toMatchObject({ status: 'rejected', reason: 'body_invalid_char' });
  });

  it('送り直した後に届いた、元の要求の失敗は、送り直した要求の結果を待つ', async () => {
    await openConversation();
    chat.send('a');
    const first = transport.lastSend();
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    chat.retry('send-1');
    first.result.resolve({ kind: 'unreachable' });
    await settle();
    expect(chat.getState().outgoing[0]?.status).toBe('sending');

    // 送り直した要求の、10秒の待ちは、送り直した時点から数える。
    await vi.advanceTimersByTimeAsync(WAIT_MS - 1);
    expect(chat.getState().outgoing[0]?.status).toBe('sending');
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState().outgoing[0]?.status).toBe('failed');
  });

  it('完了の応答と、同じメッセージの配信は、どちらが先に届いても、1つになる(WS-11)', async () => {
    const completed = message(1, { senderId: 'alice', body: 'a', sendId: 'send-1' });

    // 配信が先。
    await openConversation();
    chat.send('a');
    transport.lastStream().onMessage(completed);
    expect(chat.getState().outgoing).toEqual([]);
    expect(chat.getState().messages).toEqual([completed]);
    transport.lastSend().result.resolve({ kind: 'ok', value: completed });
    await settle();
    expect(chat.getState().messages).toEqual([completed]);

    // 完了の応答が先。
    const second = message(2, { senderId: 'alice', body: 'b', sendId: 'send-2' });
    chat.send('b');
    transport.lastSend().result.resolve({ kind: 'ok', value: second });
    await settle();
    transport.lastStream().onMessage(second);
    expect(chat.getState().outgoing).toEqual([]);
    expect(chat.getState().messages).toEqual([completed, second]);
  });

  it('送信できなかったことを示した後に、同じメッセージの配信が届いた場合も、完了として示す', async () => {
    await openConversation();
    chat.send('a');
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    transport.lastStream().onMessage(message(1, { senderId: 'alice', body: 'a', sendId: 'send-1' }));
    expect(chat.getState().outgoing).toEqual([]);
    expect(chat.getState().messages).toHaveLength(1);
  });

  it('相手を替えた後に届いた、替える前の送信の結果は、捨てる', async () => {
    await openConversation();
    chat.send('ボブへ');
    const toBob = transport.lastSend();
    chat.selectPartner('carol');
    transport.lastHistory().result.resolve({ kind: 'ok', value: [] });
    await settle();

    toBob.result.resolve({ kind: 'ok', value: message(1, { senderId: 'alice', body: 'ボブへ', sendId: 'send-1' }) });
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState()).toMatchObject({ messages: [], outgoing: [] });
  });

  it('送信できなかった送信と、拒否された送信の表示を、消せる。送信中のものは、消せない', async () => {
    await openConversation();
    chat.send('失敗する');
    chat.send('拒否される');
    chat.send('送信中');
    transport.sends[0]?.result.resolve({ kind: 'failed' });
    transport.sends[1]?.result.resolve({ kind: 'rejected', reason: 'body_empty' });
    await settle();

    chat.dismiss('send-3');
    expect(chat.getState().outgoing).toHaveLength(3);
    chat.dismiss('send-1');
    chat.dismiss('send-2');
    expect(chat.getState().outgoing).toEqual([{ sendId: 'send-3', body: '送信中', status: 'sending' }]);
  });
});

describe('状態の知らせ', () => {
  it('状態が変わるたびに、新しい値を知らせる', async () => {
    const seen: unknown[] = [];
    const unsubscribe = chat.subscribe((state) => seen.push(state));
    await chat.start();
    chat.selectUser('alice');
    expect(seen.length).toBeGreaterThanOrEqual(2);
    expect(seen.at(-1)).toBe(chat.getState());
    expect(new Set(seen).size).toBe(seen.length);

    unsubscribe();
    const count = seen.length;
    chat.selectUser('bob');
    expect(seen).toHaveLength(count);
  });
});
