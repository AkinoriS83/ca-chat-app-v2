// 状態と手順のテスト。Transport を、偽の実装に替える。10秒の待ちは、時計を進めて確かめる。

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Chat, MAX_BODY_LENGTH, WAIT_MS } from './chat';
import type { ChatState, Language, Message, Profile, Result, Transport } from './types';

const ALICE: Profile = { id: 'id-alice', handle: 'alice_01', displayName: 'アリス' };
const BOB: Profile = { id: 'id-bob', handle: 'bob_02', displayName: 'ボブ' };
const CAROL: Profile = { id: 'id-carol', handle: 'carol_03', displayName: 'キャロル' };

type Deferred<T> = { promise: Promise<T>; resolve: (value: T) => void };

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

// 画面の操作の、1回の呼び出し。
type OpCall<T> = { name: string; args: string[]; signal: AbortSignal; result: Deferred<Result<T>> };
type SendCall = { partner: string; sendId: string; body: string; result: Deferred<Result<Message>> };
type HistoryCall = { partner: string; signal: AbortSignal; result: Deferred<Result<Message[]>> };
type StreamCall = { onMessage: (m: Message) => void; onInvalidated: () => void; closed: boolean };

class FakeTransport implements Transport {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  ops: OpCall<any>[] = [];
  sends: SendCall[] = [];
  histories: HistoryCall[] = [];
  streams: StreamCall[] = [];
  forgotten = 0;

  private op<T>(name: string, args: string[], signal: AbortSignal): Promise<Result<T>> {
    const result = deferred<Result<T>>();
    this.ops.push({ name, args, signal, result });
    return result.promise;
  }

  currentSession(signal: AbortSignal): Promise<Result<Profile | null>> {
    return this.op('currentSession', [], signal);
  }

  login(contact: string, secret: string, signal: AbortSignal): Promise<Result<Profile>> {
    return this.op('login', [contact, secret], signal);
  }

  logout(signal: AbortSignal): Promise<Result<null>> {
    return this.op('logout', [], signal);
  }

  requestRegistration(contact: string, language: Language, signal: AbortSignal): Promise<Result<null>> {
    return this.op('requestRegistration', [contact, language], signal);
  }

  checkRegistration(credential: string, signal: AbortSignal): Promise<Result<null>> {
    return this.op('checkRegistration', [credential], signal);
  }

  completeRegistration(
    credential: string,
    handle: string,
    displayName: string,
    secret: string,
    signal: AbortSignal,
  ): Promise<Result<null>> {
    return this.op('completeRegistration', [credential, handle, displayName, secret], signal);
  }

  findPartner(handle: string, signal: AbortSignal): Promise<Result<Profile>> {
    return this.op('findPartner', [handle], signal);
  }

  readHistory(partner: string, signal: AbortSignal): Promise<Result<Message[]>> {
    const result = deferred<Result<Message[]>>();
    this.histories.push({ partner, signal, result });
    return result.promise;
  }

  sendMessage(partner: string, sendId: string, body: string): Promise<Result<Message>> {
    const result = deferred<Result<Message>>();
    this.sends.push({ partner, sendId, body, result });
    return result.promise;
  }

  openStream(onMessage: (m: Message) => void, onInvalidated: () => void): () => void {
    const call: StreamCall = { onMessage, onInvalidated, closed: false };
    this.streams.push(call);
    return () => {
      call.closed = true;
    };
  }

  forgetSession(): void {
    this.forgotten++;
  }

  // 最後の、画面の操作。名前が違う場合は、失敗させる。
  lastOp(name: string): OpCall<unknown> {
    const call = this.ops.at(-1);
    if (!call || call.name !== name) throw new Error(`最後の操作が、${name} でない: ${call?.name}`);
    return call;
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
    partnerId: BOB.id,
    position,
    senderId: BOB.id,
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

// 画面の操作の結果を返して、状態に反映されるまで、待つ。
async function resolveOp(name: string, result: Result<unknown>): Promise<void> {
  transport.lastOp(name).result.resolve(result);
  await settle();
}

// ログイン状態がないブラウザで、アプリを開いた状態(ログインの画面)にする。
async function openLoginScreen(): Promise<void> {
  chat.start('');
  await resolveOp('currentSession', { kind: 'ok', value: null });
}

// アリスとして、ログインした状態にする。
async function loginAsAlice(): Promise<void> {
  await openLoginScreen();
  chat.login('alice@example.com', 'correct-horse');
  await resolveOp('login', { kind: 'ok', value: ALICE });
}

// 相手を特定して、会話を開く。履歴の結果は、まだ届いていない。
async function findPartner(partner: Profile): Promise<void> {
  chat.findPartner(partner.handle);
  await resolveOp('findPartner', { kind: 'ok', value: partner });
}

// アリスとしてログインし、ボブとの会話を開いて、空の履歴を読み終えた状態にする。
async function openConversation(): Promise<void> {
  await loginAsAlice();
  await findPartner(BOB);
  transport.lastHistory().result.resolve({ kind: 'ok', value: [] });
  await settle();
}

// ログインの画面に替わり、示していた内容が、消えていることを確かめる。
function expectLoggedOut(state: ChatState): void {
  expect(state).toMatchObject({
    screen: 'login',
    me: null,
    partner: null,
    history: 'none',
    messages: [],
    outgoing: [],
    inputError: null,
    pending: false,
    formError: null,
  });
}

const UNAVAILABLE: Result<never>[] = [{ kind: 'failed' }, { kind: 'unreachable' }];

beforeEach(() => {
  vi.useFakeTimers();
  transport = new FakeTransport();
  nextId = 0;
  chat = new Chat({ transport, newSendId: () => `send-${++nextId}` });
});

afterEach(() => {
  vi.useRealTimers();
});

describe('起動', () => {
  it('ログイン状態がない場合は、ログインの画面を示す', async () => {
    expect(chat.getState().screen).toBe('starting');
    chat.start('');
    expect(chat.getState()).toMatchObject({ screen: 'starting', startFailed: false });
    await resolveOp('currentSession', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({ screen: 'login', me: null, pending: false });
    expect(transport.streams).toHaveLength(0);
  });

  it('ログイン状態がある場合は、ログインを求めずに、チャットの画面を示し、配信の接続を開く(RL-13)', async () => {
    chat.start('');
    await resolveOp('currentSession', { kind: 'ok', value: ALICE });
    expect(chat.getState()).toMatchObject({ screen: 'chat', me: ALICE, partner: null, pending: false });
    expect(transport.streams).toHaveLength(1);
  });

  it.each(UNAVAILABLE)('ログイン状態を取得できなかった場合($kind)は、操作できなかったことを示し、やり直せる', async (result) => {
    chat.start('');
    await resolveOp('currentSession', result);
    expect(chat.getState()).toMatchObject({ screen: 'starting', startFailed: true, pending: false });

    chat.start();
    expect(chat.getState().startFailed).toBe(false);
    await resolveOp('currentSession', { kind: 'ok', value: null });
    expect(chat.getState().screen).toBe('login');
  });

  it('10秒のうちに、結果が届かない場合は、操作できなかったことを示し、要求を取り消す', async () => {
    chat.start('');
    const call = transport.lastOp('currentSession');
    await vi.advanceTimersByTimeAsync(WAIT_MS - 1);
    expect(chat.getState().startFailed).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState()).toMatchObject({ screen: 'starting', startFailed: true });
    expect(call.signal.aborted).toBe(true);

    // 待ちが尽きた後に届いた結果は、捨てる。
    call.result.resolve({ kind: 'ok', value: ALICE });
    await settle();
    expect(chat.getState()).toMatchObject({ screen: 'starting', me: null });
  });

  it('案内の行き先から開いた場合は、資格を確かめ、有効なら、登録の入力を示す。ログイン状態は、確かめない', async () => {
    chat.start('#register=credential-1');
    expect(transport.ops.map((o) => o.name)).toEqual(['checkRegistration']);
    expect(transport.lastOp('checkRegistration').args).toEqual(['credential-1']);
    await resolveOp('checkRegistration', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({ screen: 'registration-form', registration: 'input' });
  });

  it('資格が無効な場合は、無効であることを示す', async () => {
    chat.start('#register=credential-1');
    await resolveOp('checkRegistration', { kind: 'rejected', reason: 'registration_invalid' });
    expect(chat.getState()).toMatchObject({ screen: 'registration-form', registration: 'invalid' });
  });

  it.each(UNAVAILABLE)('資格を確かめられなかった場合($kind)は、操作できなかったことを示す', async (result) => {
    chat.start('#register=credential-1');
    await resolveOp('checkRegistration', result);
    expect(chat.getState()).toMatchObject({ screen: 'starting', startFailed: true });

    // やり直すと、同じ資格を、確かめ直す。
    chat.start();
    expect(transport.lastOp('checkRegistration').args).toEqual(['credential-1']);
  });
});

describe('登録の申し込み', () => {
  async function openRequestScreen(): Promise<void> {
    await openLoginScreen();
    chat.showRegistrationRequest();
  }

  it('ログインの画面から、登録の申し込みへ進み、戻れる', async () => {
    await openRequestScreen();
    expect(chat.getState().screen).toBe('registration-request');
    chat.showLogin();
    expect(chat.getState().screen).toBe('login');
  });

  it('申し込みが受け付けられると、案内を送ったことを示す。申し込みには、操作した時点の表示言語を添える(ML-13)', async () => {
    await openRequestScreen();
    chat.requestRegistration('alice@example.com', 'ja');
    expect(chat.getState()).toMatchObject({ pending: true, requestAccepted: false });
    expect(transport.lastOp('requestRegistration').args).toEqual(['alice@example.com', 'ja']);
    await resolveOp('requestRegistration', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({ pending: false, requestAccepted: true, formError: null });

    // もう一度、申し込める。申し込み直すと、前の表示を消す。
    chat.requestRegistration('alice@example.com', 'en');
    expect(chat.getState().requestAccepted).toBe(false);
    expect(transport.ops.filter((o) => o.name === 'requestRegistration')).toHaveLength(2);
    expect(transport.lastOp('requestRegistration').args).toEqual(['alice@example.com', 'en']);
  });

  it.each(['contact_invalid', 'rate_limited'] as const)('拒否(%s)を、理由として示す', async (reason) => {
    await openRequestScreen();
    chat.requestRegistration('x', 'ja');
    await resolveOp('requestRegistration', { kind: 'rejected', reason });
    expect(chat.getState()).toMatchObject({ pending: false, requestAccepted: false, formError: reason });
  });

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示す(RL-31)', async (result) => {
    await openRequestScreen();
    chat.requestRegistration('alice@example.com', 'ja');
    await resolveOp('requestRegistration', result);
    expect(chat.getState()).toMatchObject({ pending: false, requestAccepted: false, formError: 'unavailable' });
  });

  it('10秒のうちに、結果が届かない場合は、操作できなかったことを示す。後から届いた結果は、捨てる', async () => {
    await openRequestScreen();
    chat.requestRegistration('alice@example.com', 'ja');
    const call = transport.lastOp('requestRegistration');
    await vi.advanceTimersByTimeAsync(WAIT_MS - 1);
    expect(chat.getState()).toMatchObject({ pending: true, formError: null });
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState()).toMatchObject({ pending: false, formError: 'unavailable' });
    expect(call.signal.aborted).toBe(true);

    call.result.resolve({ kind: 'ok', value: null });
    await settle();
    expect(chat.getState()).toMatchObject({ requestAccepted: false, formError: 'unavailable' });
  });

  it('完了を待っている間は、重ねて、申し込まない', async () => {
    await openRequestScreen();
    chat.requestRegistration('alice@example.com', 'ja');
    chat.requestRegistration('alice@example.com', 'ja');
    expect(transport.ops.filter((o) => o.name === 'requestRegistration')).toHaveLength(1);
  });

  it('画面を替えた後に届いた結果は、捨てる', async () => {
    await openRequestScreen();
    chat.requestRegistration('x', 'ja');
    const call = transport.lastOp('requestRegistration');
    chat.showLogin();
    call.result.resolve({ kind: 'rejected', reason: 'contact_invalid' });
    await settle();
    expect(chat.getState()).toMatchObject({ screen: 'login', pending: false, formError: null });
  });
});

describe('登録の完了', () => {
  async function openRegistrationForm(): Promise<void> {
    chat.start('#register=credential-1');
    await resolveOp('checkRegistration', { kind: 'ok', value: null });
  }

  it('完了すると、完了を示す。ログイン状態は、与えられない(配信の接続を、開かない)', async () => {
    await openRegistrationForm();
    chat.completeRegistration('alice_01', 'アリス', 'correct-horse');
    expect(transport.lastOp('completeRegistration').args).toEqual([
      'credential-1',
      'alice_01',
      'アリス',
      'correct-horse',
    ]);
    await resolveOp('completeRegistration', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({
      screen: 'registration-form',
      registration: 'completed',
      me: null,
      pending: false,
    });
    expect(transport.streams).toHaveLength(0);
  });

  it('正しくない項目を、すべて示し、同じ案内のまま、入力し直せる(RL-05)', async () => {
    await openRegistrationForm();
    chat.completeRegistration('a-b', '', 'short');
    await resolveOp('completeRegistration', {
      kind: 'rejected',
      reason: 'input_invalid',
      fields: ['handle', 'displayName', 'secret'],
    });
    expect(chat.getState()).toMatchObject({
      registration: 'input',
      formError: 'input_invalid',
      invalidFields: ['handle', 'displayName', 'secret'],
    });

    // 入力し直すと、前の理由を消し、同じ資格で、求め直す。
    chat.completeRegistration('alice_01', 'アリス', 'correct-horse');
    expect(chat.getState()).toMatchObject({ formError: null, invalidFields: [] });
    expect(transport.lastOp('completeRegistration').args[0]).toBe('credential-1');
  });

  it.each(['handle_taken', 'rate_limited'] as const)('拒否(%s)を、理由として示し、入力し直せる', async (reason) => {
    await openRegistrationForm();
    chat.completeRegistration('alice_01', 'アリス', 'correct-horse');
    await resolveOp('completeRegistration', { kind: 'rejected', reason });
    expect(chat.getState()).toMatchObject({ registration: 'input', formError: reason, invalidFields: [] });
  });

  it('資格が無効であるとして拒否された場合は、無効であることを示す', async () => {
    await openRegistrationForm();
    chat.completeRegistration('alice_01', 'アリス', 'correct-horse');
    await resolveOp('completeRegistration', { kind: 'rejected', reason: 'registration_invalid' });
    expect(chat.getState()).toMatchObject({ registration: 'invalid', formError: null });
  });

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示す(RL-31)', async (result) => {
    await openRegistrationForm();
    chat.completeRegistration('alice_01', 'アリス', 'correct-horse');
    await resolveOp('completeRegistration', result);
    expect(chat.getState()).toMatchObject({ registration: 'input', formError: 'unavailable', pending: false });
  });
});

describe('ログインとログアウト', () => {
  it('ログインすると、チャットの画面に替え、本人のプロフィールを持ち、配信の接続を開く。会話は、開いていない', async () => {
    await openLoginScreen();
    chat.login('alice@example.com', 'correct-horse');
    expect(chat.getState().pending).toBe(true);
    expect(transport.lastOp('login').args).toEqual(['alice@example.com', 'correct-horse']);
    await resolveOp('login', { kind: 'ok', value: ALICE });
    expect(chat.getState()).toMatchObject({ screen: 'chat', me: ALICE, partner: null, history: 'none', pending: false });
    expect(transport.streams).toHaveLength(1);
    expect(transport.histories).toHaveLength(0);
  });

  it.each(['login_failed', 'rate_limited'] as const)('拒否(%s)を、理由として示す', async (reason) => {
    await openLoginScreen();
    chat.login('alice@example.com', 'wrong');
    await resolveOp('login', { kind: 'rejected', reason });
    expect(chat.getState()).toMatchObject({ screen: 'login', me: null, formError: reason, pending: false });
    expect(transport.streams).toHaveLength(0);
  });

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示す(RL-31)', async (result) => {
    await openLoginScreen();
    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', result);
    expect(chat.getState()).toMatchObject({ screen: 'login', formError: 'unavailable', pending: false });
  });

  it('10秒のうちに、結果が届かない場合は、操作できなかったことを示す。後から届いた成功は、ログインとして扱わない', async () => {
    await openLoginScreen();
    chat.login('alice@example.com', 'correct-horse');
    const call = transport.lastOp('login');
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState()).toMatchObject({ screen: 'login', formError: 'unavailable', pending: false });

    call.result.resolve({ kind: 'ok', value: ALICE });
    await settle();
    expect(chat.getState()).toMatchObject({ screen: 'login', me: null });
    expect(transport.streams).toHaveLength(0);
  });

  it('知らない符号の拒否は、操作できなかったこととして示す', async () => {
    await openLoginScreen();
    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'rejected', reason: 'forbidden' });
    expect(chat.getState().formError).toBe('unavailable');
  });

  it('ログアウトすると、配信の接続を閉じ、見分ける値と、示していた内容を消して、ログインの画面に替える(RL-19)', async () => {
    await openConversation();
    transport.lastStream().onMessage(message(1));
    chat.send('完了を待つ送信');

    chat.logout();
    await resolveOp('logout', { kind: 'ok', value: null });
    expectLoggedOut(chat.getState());
    expect(transport.lastStream().closed).toBe(true);
    expect(transport.forgotten).toBe(1);
  });

  it.each(UNAVAILABLE)('ログアウトできなかった場合($kind)は、操作できなかったことを示し、チャットの画面のまま残る', async (result) => {
    await openConversation();
    chat.logout();
    await resolveOp('logout', result);
    expect(chat.getState()).toMatchObject({ screen: 'chat', me: ALICE, partner: BOB, formError: 'unavailable' });
    expect(transport.lastStream().closed).toBe(false);
  });
});

describe('相手の特定', () => {
  it('特定すると、結果のプロフィールを相手として、会話を開く(RL-20、RL-21)', async () => {
    await loginAsAlice();
    chat.findPartner('BOB_02');
    expect(transport.lastOp('findPartner').args).toEqual(['BOB_02']);
    expect(transport.histories).toHaveLength(0);
    await resolveOp('findPartner', { kind: 'ok', value: BOB });
    expect(chat.getState()).toMatchObject({ partner: BOB, history: 'loading', pending: false });
    expect(transport.lastHistory().partner).toBe(BOB.id);
  });

  it.each(['partner_not_found', 'partner_is_self', 'rate_limited'] as const)(
    '拒否(%s)を、理由として示し、開いている会話は、そのまま残す',
    async (reason) => {
      await openConversation();
      transport.lastStream().onMessage(message(1));
      chat.findPartner('nobody');
      await resolveOp('findPartner', { kind: 'rejected', reason });
      expect(chat.getState()).toMatchObject({ formError: reason, partner: BOB, pending: false });
      expect(chat.getState().messages).toHaveLength(1);
      expect(transport.histories).toHaveLength(1);
    },
  );

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示す(RL-31)', async (result) => {
    await loginAsAlice();
    chat.findPartner('bob_02');
    await resolveOp('findPartner', result);
    expect(chat.getState()).toMatchObject({ formError: 'unavailable', partner: null, pending: false });
  });

  it('10秒のうちに、結果が届かない場合は、操作できなかったことを示す。後から届いた結果では、会話を開かない', async () => {
    await loginAsAlice();
    chat.findPartner('bob_02');
    const call = transport.lastOp('findPartner');
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState()).toMatchObject({ formError: 'unavailable', pending: false });
    call.result.resolve({ kind: 'ok', value: BOB });
    await settle();
    expect(chat.getState().partner).toBeNull();
    expect(transport.histories).toHaveLength(0);
  });
});

describe('ログイン状態を失ったとき(RL-18、RL-38)', () => {
  // 会話を開き、メッセージと、完了を待つ送信を、示した状態にする。
  async function openConversationWithContent(): Promise<void> {
    await openConversation();
    transport.lastStream().onMessage(message(1));
    chat.send('完了を待つ送信');
  }

  function expectSessionLost(): void {
    expectLoggedOut(chat.getState());
    expect(transport.lastStream().closed).toBe(true);
    expect(transport.forgotten).toBe(1);
  }

  it('配信の知らせを受けると、操作なしに、ログインの画面に替え、示していた内容を消す', async () => {
    await openConversationWithContent();
    transport.lastStream().onInvalidated();
    expectSessionLost();
  });

  it('相手の特定が、session_invalid で拒否されると、ログインの画面に替える', async () => {
    await openConversationWithContent();
    chat.findPartner('carol_03');
    await resolveOp('findPartner', { kind: 'rejected', reason: 'session_invalid' });
    expectSessionLost();
  });

  it('会話を開く操作が、session_invalid で拒否されると、ログインの画面に替える', async () => {
    await loginAsAlice();
    await findPartner(BOB);
    transport.lastHistory().result.resolve({ kind: 'rejected', reason: 'session_invalid' });
    await settle();
    expectSessionLost();
  });

  it('送信が、session_invalid で拒否されると、ログインの画面に替える', async () => {
    await openConversationWithContent();
    transport.lastSend().result.resolve({ kind: 'rejected', reason: 'session_invalid' });
    await settle();
    expectSessionLost();
  });

  it('ログアウトが、session_invalid で拒否されると、ログインの画面に替える', async () => {
    await openConversationWithContent();
    chat.logout();
    await resolveOp('logout', { kind: 'rejected', reason: 'session_invalid' });
    expectSessionLost();
  });

  it('失った後に届いた、前の要求の結果と、閉じた接続からのメッセージは、捨てる', async () => {
    await openConversationWithContent();
    const oldStream = transport.lastStream();
    const oldSend = transport.lastSend();
    chat.findPartner('carol_03');
    const oldFind = transport.lastOp('findPartner');
    oldStream.onInvalidated();
    expectLoggedOut(chat.getState());

    oldSend.result.resolve({ kind: 'ok', value: message(2, { senderId: ALICE.id, sendId: 'send-1' }) });
    oldFind.result.resolve({ kind: 'ok', value: CAROL });
    oldStream.onMessage(message(3));
    oldStream.onInvalidated();
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expectLoggedOut(chat.getState());
    expect(transport.forgotten).toBe(1);
  });

  it('失った後に、ログインし直すと、新しい接続を開き、前の利用者の内容を、示さない', async () => {
    await openConversationWithContent();
    const oldStream = transport.lastStream();
    oldStream.onInvalidated();

    chat.login('bob@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: BOB });
    expect(chat.getState()).toMatchObject({ screen: 'chat', me: BOB, partner: null, messages: [], outgoing: [] });
    expect(transport.streams).toHaveLength(2);

    // 閉じた接続から届いたメッセージは、捨てる。
    await findPartner(ALICE);
    transport.lastHistory().result.resolve({ kind: 'ok', value: [] });
    await settle();
    oldStream.onMessage(message(2, { partnerId: ALICE.id, senderId: ALICE.id }));
    expect(chat.getState().messages).toEqual([]);
  });
});

describe('履歴', () => {
  it('相手を特定すると、履歴を取得して、位置の順に示す', async () => {
    await loginAsAlice();
    await findPartner(BOB);
    expect(chat.getState()).toMatchObject({ partner: BOB, history: 'loading' });
    expect(transport.lastHistory()).toMatchObject({ partner: BOB.id });

    transport.lastHistory().result.resolve({ kind: 'ok', value: [message(2), message(1), message(3)] });
    await settle();
    expect(chat.getState().history).toBe('loaded');
    expect(chat.getState().messages.map((m) => m.position)).toEqual([1, 2, 3]);
  });

  it.each([{ kind: 'unreachable' }, { kind: 'failed' }, { kind: 'rejected', reason: 'partner_not_found' }] as const)(
    '取得できなかった場合($kind)は、failed にする(WS-38)',
    async (result) => {
      await loginAsAlice();
      await findPartner(BOB);
      transport.lastHistory().result.resolve(result);
      await settle();
      expect(chat.getState().history).toBe('failed');
    },
  );

  it('10秒のうちに、結果が届かない場合は、failed にして、要求を取り消す(WS-38)', async () => {
    await loginAsAlice();
    await findPartner(BOB);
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
    await loginAsAlice();
    await findPartner(BOB);
    const bobHistory = transport.lastHistory();
    await findPartner(CAROL);
    const carolHistory = transport.lastHistory();

    bobHistory.result.resolve({ kind: 'ok', value: [message(1)] });
    await settle();
    expect(chat.getState()).toMatchObject({ history: 'loading', messages: [] });

    carolHistory.result.resolve({ kind: 'ok', value: [message(1, { partnerId: CAROL.id, senderId: CAROL.id })] });
    await settle();
    expect(chat.getState().history).toBe('loaded');
    expect(chat.getState().messages).toEqual([message(1, { partnerId: CAROL.id, senderId: CAROL.id })]);
  });

  it('同じ相手を特定し直すと、会話を開き直す', async () => {
    await openConversation();
    transport.lastStream().onMessage(message(1));
    await findPartner(BOB);
    expect(chat.getState()).toMatchObject({ history: 'loading', messages: [] });
    expect(transport.histories).toHaveLength(2);
  });

  it('履歴の取得の途中に届いた配信も、同じ手順で合わせる', async () => {
    await loginAsAlice();
    await findPartner(BOB);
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

  it('別の会話のメッセージと、会話を開いていないときのメッセージは、捨てる(WS-D5)', async () => {
    await loginAsAlice();
    const stream = transport.lastStream();
    stream.onMessage(message(1));
    expect(chat.getState().messages).toEqual([]);

    await findPartner(BOB);
    transport.lastHistory().result.resolve({ kind: 'ok', value: [] });
    await settle();
    stream.onMessage(message(1, { partnerId: CAROL.id, senderId: CAROL.id }));
    expect(chat.getState().messages).toEqual([]);
  });
});

describe('送信', () => {
  it('送信の識別子を作り、完了を待つ送信として示す。完了すると、保管した順の位置に示す', async () => {
    await openConversation();
    transport.lastStream().onMessage(message(1));

    expect(chat.send('こんにちは')).toBe(true);
    expect(chat.getState().outgoing).toEqual([{ sendId: 'send-1', body: 'こんにちは', status: 'sending' }]);
    expect(transport.lastSend()).toMatchObject({ partner: BOB.id, sendId: 'send-1', body: 'こんにちは' });
    // 完了を待っている送信は、会話の順序に含めない(WS-D3)。
    expect(chat.getState().messages.map((m) => m.position)).toEqual([1]);

    // 完了の前に、相手のメッセージが保管された。
    transport.lastStream().onMessage(message(3));
    transport.lastSend().result.resolve({
      kind: 'ok',
      value: message(2, { senderId: ALICE.id, body: 'こんにちは', sendId: 'send-1' }),
    });
    await settle();
    expect(chat.getState().outgoing).toEqual([]);
    expect(chat.getState().messages.map((m) => m.position)).toEqual([1, 2, 3]);
  });

  it('ログインして、会話を開くまでは、送らない', async () => {
    await openLoginScreen();
    expect(chat.send('a')).toBe(false);
    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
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
    transport.lastSend().result.resolve({ kind: 'rejected', reason: 'forbidden' });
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
    expect(transport.lastSend()).toMatchObject({ partner: BOB.id, sendId: 'send-1', body: '送り直す本文' });

    transport.lastSend().result.resolve({
      kind: 'ok',
      value: message(1, { senderId: ALICE.id, body: '送り直す本文', sendId: 'send-1' }),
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
      value: message(1, { senderId: ALICE.id, body: '遅れて完了する本文', sendId: 'send-1' }),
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
    const completed = message(1, { senderId: ALICE.id, body: 'a', sendId: 'send-1' });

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
    const second = message(2, { senderId: ALICE.id, body: 'b', sendId: 'send-2' });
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
    transport.lastStream().onMessage(message(1, { senderId: ALICE.id, body: 'a', sendId: 'send-1' }));
    expect(chat.getState().outgoing).toEqual([]);
    expect(chat.getState().messages).toHaveLength(1);
  });

  it('相手を替えた後に届いた、替える前の送信の結果は、捨てる', async () => {
    await openConversation();
    chat.send('ボブへ');
    const toBob = transport.lastSend();
    await findPartner(CAROL);
    transport.lastHistory().result.resolve({ kind: 'ok', value: [] });
    await settle();

    toBob.result.resolve({ kind: 'ok', value: message(1, { senderId: ALICE.id, body: 'ボブへ', sendId: 'send-1' }) });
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
    await loginAsAlice();
    expect(seen.length).toBeGreaterThanOrEqual(2);
    expect(seen.at(-1)).toBe(chat.getState());
    expect(new Set(seen).size).toBe(seen.length);

    unsubscribe();
    const count = seen.length;
    chat.findPartner('bob_02');
    expect(seen).toHaveLength(count);
  });
});
