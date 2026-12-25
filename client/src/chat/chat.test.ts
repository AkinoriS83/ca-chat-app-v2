// 状態と手順のテスト。Transport を、偽の実装に替える。10秒の待ちは、時計を進めて確かめる。

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ALIVE_WAIT_MS, Chat, MAX_BODY_LENGTH, RETRY_DELAYS_MS, WAIT_MS } from './chat';
import type {
  ChatState,
  Conversation,
  ConversationPage,
  DatedProfile,
  HistoryPage,
  Language,
  Message,
  Page,
  Presence,
  Profile,
  Result,
  StreamHandlers,
  Transport,
} from './types';

// 一度も変更していない利用者の、更新の日時。
const NEVER = '1970-01-01T00:00:00.000Z';

const ALICE: DatedProfile = { id: 'id-alice', handle: 'alice_01', displayName: 'アリス', updatedAt: NEVER };
const BOB: DatedProfile = { id: 'id-bob', handle: 'bob_02', displayName: 'ボブ', updatedAt: NEVER };
const CAROL: DatedProfile = { id: 'id-carol', handle: 'carol_03', displayName: 'キャロル', updatedAt: NEVER };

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
type HistoryCall = { partner: string; before: string | null; signal: AbortSignal; result: Deferred<Result<HistoryPage>> };
// streamsOpened は、要求の時点で、開いていた配信の接続の数である。
// streamClosed は、要求の時点で、最後に開いた配信の接続が、閉じられていたことを示す(接続が成り立たなかった試みの後の取得)。
type ListCall = {
  after: string | null;
  signal: AbortSignal;
  streamsOpened: number;
  streamClosed: boolean;
  result: Deferred<Result<ConversationPage>>;
};
type StreamCall = StreamHandlers & { closed: boolean };

class FakeTransport implements Transport {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  ops: OpCall<any>[] = [];
  sends: SendCall[] = [];
  histories: HistoryCall[] = [];
  lists: ListCall[] = [];
  streams: StreamCall[] = [];
  forgotten = 0;

  private op<T>(name: string, args: string[], signal: AbortSignal): Promise<Result<T>> {
    const result = deferred<Result<T>>();
    this.ops.push({ name, args, signal, result });
    return result.promise;
  }

  currentSession(signal: AbortSignal): Promise<Result<DatedProfile | null>> {
    return this.op('currentSession', [], signal);
  }

  login(contact: string, secret: string, signal: AbortSignal): Promise<Result<DatedProfile>> {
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

  requestSecretReset(contact: string, language: Language, signal: AbortSignal): Promise<Result<null>> {
    return this.op('requestSecretReset', [contact, language], signal);
  }

  checkSecretReset(credential: string, signal: AbortSignal): Promise<Result<null>> {
    return this.op('checkSecretReset', [credential], signal);
  }

  completeSecretReset(credential: string, secret: string, signal: AbortSignal): Promise<Result<null>> {
    return this.op('completeSecretReset', [credential, secret], signal);
  }

  changeSecret(currentSecret: string, newSecret: string, signal: AbortSignal): Promise<Result<null>> {
    return this.op('changeSecret', [currentSecret, newSecret], signal);
  }

  requestContactChange(
    currentSecret: string,
    newContact: string,
    language: Language,
    signal: AbortSignal,
  ): Promise<Result<null>> {
    return this.op('requestContactChange', [currentSecret, newContact, language], signal);
  }

  completeContactChange(credential: string, signal: AbortSignal): Promise<Result<null>> {
    return this.op('completeContactChange', [credential], signal);
  }

  updateProfile(handle: string, displayName: string, signal: AbortSignal): Promise<Result<DatedProfile>> {
    return this.op('updateProfile', [handle, displayName], signal);
  }

  findPartner(handle: string, signal: AbortSignal): Promise<Result<DatedProfile>> {
    return this.op('findPartner', [handle], signal);
  }

  listConversations(after: string | null, signal: AbortSignal): Promise<Result<ConversationPage>> {
    const result = deferred<Result<ConversationPage>>();
    this.lists.push({
      after,
      signal,
      streamsOpened: this.streams.length,
      streamClosed: this.streams.at(-1)?.closed ?? false,
      result,
    });
    return result.promise;
  }

  readHistory(partner: string, before: string | null, signal: AbortSignal): Promise<Result<HistoryPage>> {
    const result = deferred<Result<HistoryPage>>();
    this.histories.push({ partner, before, signal, result });
    return result.promise;
  }

  sendMessage(partner: string, sendId: string, body: string): Promise<Result<Message>> {
    const result = deferred<Result<Message>>();
    this.sends.push({ partner, sendId, body, result });
    return result.promise;
  }

  openStream(handlers: StreamHandlers): () => void {
    const call: StreamCall = { ...handlers, closed: false };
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

  lastList(): ListCall {
    const call = this.lists.at(-1);
    if (!call) throw new Error('一覧の要求がない');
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

// 一度も変更していない場合の、利用者のプロフィール。
function neverChanged(id: string): DatedProfile {
  return [ALICE, BOB, CAROL].find((profile) => profile.id === id) ?? user(id);
}

// 一覧と、履歴の、どちらの結果にも使う。プロフィールは、変更していないものを、一覧の結果にだけ添える。プレゼンスは、添えない。
// 違うものを添える場合は、presences、partners、me か、presence、partner を、上書きする。
function page<T extends { partnerId: string }>(
  items: T[],
  next: string | null = null,
): Page<T> & Omit<ConversationPage, 'items'> & Omit<HistoryPage, 'items'> {
  return {
    items,
    next,
    presences: [],
    partners: items.map((item) => neverChanged(item.partnerId)),
    me: ALICE,
    presence: null,
    partner: null,
  };
}

// 状態に持つ形。更新の日時を、含まない。
function shown({ id, handle, displayName }: DatedProfile): Profile {
  return { id, handle, displayName };
}

// 約束の結果が、状態に反映されるまで、待つ。
async function settle(): Promise<void> {
  await vi.advanceTimersByTimeAsync(0);
}

let transport: FakeTransport;
let chat: Chat;
let nextId: number;
// チャットの画面で、状態を知らせた時点に、状態にIDがあって、プロフィールがなかった利用者。どのテストでも、生じない。
let withoutProfile: string[];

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
async function findPartner(partner: DatedProfile): Promise<void> {
  chat.findPartner(partner.handle);
  await resolveOp('findPartner', { kind: 'ok', value: partner });
}

// アリスとしてログインし、ボブとの会話を開いて、空の履歴を読み終えた状態にする。
async function openConversation(): Promise<void> {
  await loginAsAlice();
  await findPartner(BOB);
  transport.lastHistory().result.resolve({ kind: 'ok', value: page([]) });
  await settle();
}

// ログインの画面に替わり、示していた内容が、消えていることを確かめる。
function expectLoggedOut(state: ChatState): void {
  expect(state).toMatchObject({
    screen: 'login',
    me: null,
    partner: null,
    history: 'none',
    older: 'unknown',
    messages: [],
    outgoing: [],
    inputError: null,
    pending: false,
    loggingOut: false,
    formError: null,
    secretChange: 'closed',
    secretChangeError: null,
    changingSecret: false,
    contactChange: 'closed',
    contactChangeError: null,
    requestingContactChange: false,
    profileEdit: 'closed',
    profileEditError: null,
    invalidProfileFields: [],
    savingProfile: false,
    conversations: [],
    conversationList: 'none',
    moreConversations: 'none',
  });
  expect(state.presence).toEqual({});
  expect(state.profiles).toEqual({});
}

const UNAVAILABLE: Result<never>[] = [{ kind: 'failed' }, { kind: 'unreachable' }];

beforeEach(() => {
  vi.useFakeTimers();
  transport = new FakeTransport();
  nextId = 0;
  chat = new Chat({ transport, newSendId: () => `send-${++nextId}` });
  withoutProfile = [];
  chat.subscribe(({ screen, me, partner, conversations, profiles }) => {
    if (screen !== 'chat') return;
    const ids = [me, partner, ...conversations.map((c) => c.partnerId)];
    withoutProfile.push(...ids.filter((id) => id !== null && profiles[id] === undefined).map(String));
  });
});

afterEach(() => {
  vi.useRealTimers();
  expect(withoutProfile).toEqual([]);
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
    expect(chat.getState()).toMatchObject({ screen: 'chat', me: ALICE.id, partner: null, pending: false });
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
    expect(chat.getState()).toMatchObject({ screen: 'chat', me: ALICE.id, partner: null, history: 'none', pending: false });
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
    expect(chat.getState()).toMatchObject({ screen: 'chat', me: ALICE.id, partner: BOB.id, formError: 'unavailable' });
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
    expect(chat.getState()).toMatchObject({ partner: BOB.id, history: 'loading', pending: false });
    expect(chat.getState().profiles[BOB.id]).toEqual(shown(BOB));
    expect(transport.lastHistory().partner).toBe(BOB.id);
  });

  it.each(['partner_not_found', 'partner_is_self', 'rate_limited'] as const)(
    '拒否(%s)を、理由として示し、開いている会話は、そのまま残す',
    async (reason) => {
      await openConversation();
      transport.lastStream().onMessage(message(1));
      chat.findPartner('nobody');
      await resolveOp('findPartner', { kind: 'rejected', reason });
      expect(chat.getState()).toMatchObject({ formError: reason, partner: BOB.id, pending: false });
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
    expect(chat.getState()).toMatchObject({ screen: 'chat', me: BOB.id, partner: null, messages: [], outgoing: [] });
    expect(transport.streams).toHaveLength(2);

    // 閉じた接続から届いたメッセージは、捨てる。
    await findPartner(ALICE);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([]) });
    await settle();
    oldStream.onMessage(message(2, { partnerId: ALICE.id, senderId: ALICE.id }));
    expect(chat.getState().messages).toEqual([]);
  });
});

describe('履歴', () => {
  it('相手を特定すると、履歴を取得して、位置の順に示す', async () => {
    await loginAsAlice();
    await findPartner(BOB);
    expect(chat.getState()).toMatchObject({ partner: BOB.id, history: 'loading' });
    expect(transport.lastHistory()).toMatchObject({ partner: BOB.id });

    transport.lastHistory().result.resolve({ kind: 'ok', value: page([message(2), message(1), message(3)]) });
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
    call.result.resolve({ kind: 'ok', value: page([message(1)]) });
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

    bobHistory.result.resolve({ kind: 'ok', value: page([message(1)]) });
    await settle();
    expect(chat.getState()).toMatchObject({ history: 'loading', messages: [] });

    carolHistory.result.resolve({ kind: 'ok', value: page([message(1, { partnerId: CAROL.id, senderId: CAROL.id })]) });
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
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([message(1), message(2), message(3)]) });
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

  it('別の会話のメッセージと、会話を開いていないときのメッセージは、開いている会話に加えない', async () => {
    await loginAsAlice();
    const stream = transport.lastStream();
    stream.onMessage(message(1));
    expect(chat.getState().messages).toEqual([]);

    await findPartner(BOB);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([]) });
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

  it('上限を超えた拒否は、送り直せる送信として示し、送り直しは、同じ識別子と、同じ本文を使う(RC-12)', async () => {
    await openConversation();
    chat.send('上限を超えた本文');
    transport.lastSend().result.resolve({ kind: 'rejected', reason: 'rate_limited' });
    await settle();
    expect(chat.getState().outgoing).toEqual([
      { sendId: 'send-1', body: '上限を超えた本文', status: 'rejected', reason: 'rate_limited' },
    ]);
    // 時間を置いても、自動では、送り直さない(RC-D4)。
    await vi.advanceTimersByTimeAsync(60_000);
    expect(transport.sends).toHaveLength(1);

    chat.retry('send-1');
    expect(chat.getState().outgoing).toEqual([{ sendId: 'send-1', body: '上限を超えた本文', status: 'sending' }]);
    expect(transport.sends).toHaveLength(2);
    expect(transport.lastSend()).toMatchObject({ partner: BOB.id, sendId: 'send-1', body: '上限を超えた本文' });

    transport.lastSend().result.resolve({
      kind: 'ok',
      value: message(1, { senderId: ALICE.id, body: '上限を超えた本文', sendId: 'send-1' }),
    });
    await settle();
    expect(chat.getState().outgoing).toEqual([]);
    expect(chat.getState().messages.map((m) => m.body)).toEqual(['上限を超えた本文']);
  });

  it('上限を超えた拒否の後に、送り直して、再び拒否された場合は、再び送り直せる', async () => {
    await openConversation();
    chat.send('a');
    transport.lastSend().result.resolve({ kind: 'rejected', reason: 'rate_limited' });
    await settle();
    chat.retry('send-1');
    transport.lastSend().result.resolve({ kind: 'rejected', reason: 'rate_limited' });
    await settle();
    expect(chat.getState().outgoing[0]).toMatchObject({ status: 'rejected', reason: 'rate_limited' });
    chat.retry('send-1');
    expect(transport.sends).toHaveLength(3);
  });

  it.each(['body_invalid_char', 'partner_not_found', 'forbidden'])(
    '上限のほかの拒否(%s)は、送り直せない',
    async (reason) => {
      await openConversation();
      chat.send('a');
      transport.lastSend().result.resolve({ kind: 'rejected', reason });
      await settle();
      chat.retry('send-1');
      expect(transport.sends).toHaveLength(1);
      expect(chat.getState().outgoing[0]?.status).toBe('rejected');
    },
  );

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
    // 配信の接続を成り立たせ、合わせ終えておく(待つ間に、接続が、成り立たないとして閉じられないようにする)。
    await connect();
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
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([]) });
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

// --- 会話の一覧と履歴(CL)

// 相手のIDが、実際と同じ形(16進の小文字)の、利用者。並びの、相手のIDの順を確かめるために使う。
function user(id: string, name = id): DatedProfile {
  return { id, handle: `h_${id}`, displayName: name, updatedAt: NEVER };
}

const T1 = '2026-12-10T04:05:01.000Z';
const T2 = '2026-12-10T04:05:02.000Z';
const T3 = '2026-12-10T04:05:03.000Z';
const T4 = '2026-12-10T04:05:04.000Z';
const T5 = '2026-12-10T04:05:05.000Z';

function conv(partner: DatedProfile, lastPosition: number, lastSentAt: string): Conversation {
  return { partnerId: partner.id, lastPosition, lastSentAt };
}

// partner から届いた(または、partner へ送った)メッセージ。
function messageWith(partner: DatedProfile, position: number, sentAt: string, overrides: Partial<Message> = {}): Message {
  return { partnerId: partner.id, position, senderId: partner.id, body: `本文${position}`, sentAt, ...overrides };
}

function listedIds(): string[] {
  return chat.getState().conversations.map((c) => c.partnerId);
}

// 一覧の取得のうち、接続が成り立たなかった試みの後の、ログイン状態を知るための取得を除いたもの。
function listsExceptProbes(): ListCall[] {
  return transport.lists.filter((call) => !call.streamClosed);
}

// 一覧の取得の結果を返して、状態に反映されるまで、待つ。
async function resolveList(call: ListCall, result: Result<ConversationPage>): Promise<void> {
  call.result.resolve(result);
  await settle();
}

// アリスとしてログインし、一覧の最初の取得を、items と next で終えた状態にする。
async function loginWithList(items: Conversation[], next: string | null = null): Promise<void> {
  await loginAsAlice();
  await resolveList(transport.lastList(), { kind: 'ok', value: page(items, next) });
}

describe('会話の一覧(CL-01、CL-03、CL-04、CL-10、CL-23)', () => {
  it('ログインすると、配信の接続を開いた後に、一覧を、先頭から取得し、並びの順に示す', async () => {
    await loginAsAlice();
    expect(transport.lists).toHaveLength(1);
    expect(transport.lastList()).toMatchObject({ after: null, streamsOpened: 1 });
    expect(chat.getState()).toMatchObject({ conversationList: 'loading', moreConversations: 'none', conversations: [] });

    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(CAROL, 1, T2), conv(BOB, 3, T1)]) });
    expect(chat.getState()).toMatchObject({ conversationList: 'loaded', moreConversations: 'none' });
    expect(chat.getState().conversations).toEqual([conv(CAROL, 1, T2), conv(BOB, 3, T1)]);
  });

  it('ログイン状態がある端末で開いた場合も、一覧を取得する', async () => {
    chat.start('');
    await resolveOp('currentSession', { kind: 'ok', value: ALICE });
    expect(transport.lastList()).toMatchObject({ after: null, streamsOpened: 1 });
  });

  it('会話がない場合は、ないことを示せる状態にする(CL-10)', async () => {
    await loginWithList([]);
    expect(chat.getState()).toMatchObject({ conversationList: 'loaded', conversations: [], moreConversations: 'none' });
  });

  it('日時が同じ会話は、相手のIDの大きい順に並べる(サーバーの並びと揃える。CL-04)', async () => {
    const low = user('0a0a'), digit = user('9f00'), letter = user('a000');
    await loginWithList([conv(low, 1, T1), conv(letter, 1, T1), conv(digit, 1, T1), conv(BOB, 1, T2)]);
    expect(listedIds()).toEqual([BOB.id, letter.id, digit.id, low.id]);
  });

  it.each([{ kind: 'failed' }, { kind: 'unreachable' }, { kind: 'rejected', reason: 'internal' }] as const)(
    '取得できなかった場合($kind)は、会話がない場合と区別して示し、やり直せる(CL-23)',
    async (result) => {
      await loginAsAlice();
      await resolveList(transport.lastList(), result);
      expect(chat.getState()).toMatchObject({ conversationList: 'failed', conversations: [] });
      // 相手の特定は、妨げない。
      chat.findPartner('bob_02');
      expect(transport.lastOp('findPartner').args).toEqual(['bob_02']);

      chat.retryConversations();
      expect(transport.lists).toHaveLength(2);
      expect(chat.getState().conversationList).toBe('loading');
      chat.retryConversations();
      expect(transport.lists).toHaveLength(2);
      await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T1)]) });
      expect(chat.getState()).toMatchObject({ conversationList: 'loaded', conversations: [conv(BOB, 1, T1)] });
    },
  );

  it('取得できた後は、やり直さない', async () => {
    await loginWithList([]);
    chat.retryConversations();
    expect(transport.lists).toHaveLength(1);
  });

  it('10秒のうちに、結果が届かない場合は、取得できなかったものとし、要求を取り消す。後から届いた結果は、捨てる', async () => {
    await loginAsAlice();
    const call = transport.lastList();
    await vi.advanceTimersByTimeAsync(WAIT_MS - 1);
    expect(chat.getState().conversationList).toBe('loading');
    expect(call.signal.aborted).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState().conversationList).toBe('failed');
    expect(call.signal.aborted).toBe(true);
    await resolveList(call, { kind: 'ok', value: page([conv(BOB, 1, T1)]) });
    expect(chat.getState()).toMatchObject({ conversationList: 'failed', conversations: [] });
  });

  it('続きがある場合は、求めるたびに、前の起点を添えて取得し、加える。続きがなくなると、求められない(CL-03)', async () => {
    await loginWithList([conv(BOB, 1, T3)], 'c1');
    expect(chat.getState().moreConversations).toBe('available');

    chat.loadMoreConversations();
    expect(transport.lastList().after).toBe('c1');
    expect(chat.getState().moreConversations).toBe('loading');
    // 待つ間に、重ねて求めても、要求は1つである。
    chat.loadMoreConversations();
    expect(transport.lists).toHaveLength(2);
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(CAROL, 1, T2)], 'c2') });
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
    expect(chat.getState().moreConversations).toBe('available');

    chat.loadMoreConversations();
    expect(transport.lastList().after).toBe('c2');
    const dave = user('dddd');
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(dave, 1, T1)]) });
    expect(listedIds()).toEqual([BOB.id, CAROL.id, dave.id]);
    expect(chat.getState().moreConversations).toBe('none');
    chat.loadMoreConversations();
    expect(transport.lists).toHaveLength(3);
  });

  it('続きを取得できなかった場合は、示しているものを残し、同じ起点で、やり直せる(CL-23)', async () => {
    await loginWithList([conv(BOB, 1, T3)], 'c1');
    chat.loadMoreConversations();
    await resolveList(transport.lastList(), { kind: 'failed' });
    expect(chat.getState()).toMatchObject({ moreConversations: 'failed', conversations: [conv(BOB, 1, T3)] });
    chat.loadMoreConversations();
    const retried = transport.lastList();
    expect(retried.after).toBe('c1');
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState().moreConversations).toBe('failed');
    expect(retried.signal.aborted).toBe(true);
    chat.loadMoreConversations();
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(CAROL, 1, T2)]) });
    expect(chat.getState()).toMatchObject({ moreConversations: 'none' });
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
  });

  it('続きがない場合と、最初の取得の前は、求めても、取得しない', async () => {
    await loginAsAlice();
    chat.loadMoreConversations();
    expect(transport.lists).toHaveLength(1);
    await resolveList(transport.lastList(), { kind: 'ok', value: page([]) });
    chat.loadMoreConversations();
    expect(transport.lists).toHaveLength(1);
  });

  it('会話を替えても、一覧の取得の結果は、捨てない', async () => {
    await loginWithList([conv(BOB, 1, T3)], 'c1');
    chat.loadMoreConversations();
    await findPartner(CAROL);
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(CAROL, 1, T2)]) });
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
  });
});

describe('一覧から会話を開く(CL-05)', () => {
  it('一覧のプロフィールを相手として、相手の特定を呼ばずに、会話を開く', async () => {
    await loginWithList([conv(BOB, 2, T1)]);
    chat.openFromList(BOB.id);
    expect(transport.ops.filter((o) => o.name === 'findPartner')).toHaveLength(0);
    expect(chat.getState()).toMatchObject({ partner: BOB.id, history: 'loading' });
    expect(chat.getState().profiles[BOB.id]).toEqual(shown(BOB));
    expect(transport.lastHistory()).toMatchObject({ partner: BOB.id, before: null });
  });

  it('一覧にない相手は、開かない', async () => {
    await loginWithList([conv(BOB, 2, T1)]);
    chat.openFromList(CAROL.id);
    expect(chat.getState().partner).toBeNull();
  });

  it('相手の特定の失敗の表示を、消す', async () => {
    await loginWithList([conv(BOB, 2, T1)]);
    chat.findPartner('nobody');
    await resolveOp('findPartner', { kind: 'rejected', reason: 'partner_not_found' });
    chat.openFromList(BOB.id);
    expect(chat.getState()).toMatchObject({ formError: null, partner: BOB.id });
  });

  it.each<Result<DatedProfile>>([
    { kind: 'ok', value: CAROL },
    { kind: 'rejected', reason: 'partner_not_found' },
    { kind: 'failed' },
  ])('相手の特定を待つ間に開くと、待ちを終え、後から届いた結果($kind)で、会話も、失敗の表示も、替わらない', async (result) => {
    await loginWithList([conv(BOB, 2, T1)]);
    chat.findPartner('carol_03');
    const call = transport.lastOp('findPartner');
    expect(chat.getState().pending).toBe(true);
    chat.openFromList(BOB.id);
    expect(chat.getState()).toMatchObject({ pending: false, partner: BOB.id });
    call.result.resolve(result);
    await settle();
    expect(chat.getState()).toMatchObject({ pending: false, partner: BOB.id, formError: null });
    expect(transport.histories).toHaveLength(1);
    // 待ちが尽きる時点でも、替わらない。
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState()).toMatchObject({ partner: BOB.id, formError: null });
  });

  it('ログアウトの完了を待つ間は、開けない', async () => {
    await loginWithList([conv(BOB, 2, T1)]);
    chat.logout();
    expect(chat.getState()).toMatchObject({ pending: true, loggingOut: true });
    chat.openFromList(BOB.id);
    expect(chat.getState().partner).toBeNull();
    // ログアウトが、完了しなかった場合は、開ける。
    await resolveOp('logout', { kind: 'failed' });
    expect(chat.getState()).toMatchObject({ pending: false, loggingOut: false, formError: 'unavailable' });
    chat.openFromList(BOB.id);
    expect(chat.getState().partner).toBe(BOB.id);
  });
});

describe('再設定の申し込み(SR-01)', () => {
  async function openResetRequest(): Promise<void> {
    await openLoginScreen();
    chat.showResetRequest();
  }

  it('ログインの画面から、再設定の申し込みへ進み、戻れる', async () => {
    await openResetRequest();
    expect(chat.getState().screen).toBe('reset-request');
    chat.showLogin();
    expect(chat.getState().screen).toBe('login');
  });

  it('申し込みが受け付けられると、案内を送ったことを示す。申し込みには、操作した時点の表示言語を添える(SR-08)', async () => {
    await openResetRequest();
    chat.requestSecretReset('alice@example.com', 'ja');
    expect(chat.getState()).toMatchObject({ pending: true, requestAccepted: false });
    expect(transport.lastOp('requestSecretReset').args).toEqual(['alice@example.com', 'ja']);
    // 完了を待っている間は、重ねて、申し込まない。
    chat.requestSecretReset('alice@example.com', 'ja');
    expect(transport.ops.filter((o) => o.name === 'requestSecretReset')).toHaveLength(1);
    await resolveOp('requestSecretReset', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({ pending: false, requestAccepted: true, formError: null });

    // もう一度、申し込める。申し込み直すと、前の表示を消す。
    chat.requestSecretReset('alice@example.com', 'en');
    expect(chat.getState().requestAccepted).toBe(false);
    expect(transport.lastOp('requestSecretReset').args).toEqual(['alice@example.com', 'en']);
  });

  it('受け付けた表示は、画面を替えると、消える。登録の申し込みの画面には、現れない', async () => {
    await openResetRequest();
    chat.requestSecretReset('alice@example.com', 'ja');
    await resolveOp('requestSecretReset', { kind: 'ok', value: null });
    chat.showLogin();
    chat.showRegistrationRequest();
    expect(chat.getState()).toMatchObject({ screen: 'registration-request', requestAccepted: false });
  });

  it.each(['contact_invalid', 'rate_limited'] as const)('拒否(%s)を、理由として示す', async (reason) => {
    await openResetRequest();
    chat.requestSecretReset('x', 'ja');
    await resolveOp('requestSecretReset', { kind: 'rejected', reason });
    expect(chat.getState()).toMatchObject({ pending: false, requestAccepted: false, formError: reason });
  });

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示す(SR-24)', async (result) => {
    await openResetRequest();
    chat.requestSecretReset('alice@example.com', 'ja');
    await resolveOp('requestSecretReset', result);
    expect(chat.getState()).toMatchObject({ pending: false, requestAccepted: false, formError: 'unavailable' });
  });
});

describe('再設定の入力(SR-02、SR-05、SR-06)', () => {
  async function openResetForm(): Promise<void> {
    chat.start('#reset=credential-1');
    await resolveOp('checkSecretReset', { kind: 'ok', value: null });
  }

  it('案内の行き先から開くと、資格を確かめ、有効なら、入力を示す。ログイン状態は、確かめない', async () => {
    chat.start('#reset=credential-1');
    expect(transport.ops.map((o) => o.name)).toEqual(['checkSecretReset']);
    expect(transport.lastOp('checkSecretReset').args).toEqual(['credential-1']);
    await resolveOp('checkSecretReset', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({ screen: 'reset-form', reset: 'input' });
  });

  it('資格が無効な場合は、無効であることを示し、完了を求めない', async () => {
    chat.start('#reset=credential-1');
    await resolveOp('checkSecretReset', { kind: 'rejected', reason: 'reset_invalid' });
    expect(chat.getState()).toMatchObject({ screen: 'reset-form', reset: 'invalid' });
    chat.completeSecretReset('battery-staple');
    expect(transport.ops.filter((o) => o.name === 'completeSecretReset')).toHaveLength(0);
  });

  it.each(UNAVAILABLE)('資格を確かめられなかった場合($kind)は、操作できなかったことを示し、やり直せる', async (result) => {
    chat.start('#reset=credential-1');
    await resolveOp('checkSecretReset', result);
    expect(chat.getState()).toMatchObject({ screen: 'starting', startFailed: true });
    chat.start();
    expect(transport.lastOp('checkSecretReset').args).toEqual(['credential-1']);
  });

  it('完了すると、終えたことを示す。ログイン状態は、与えられない(配信の接続を、開かない)', async () => {
    await openResetForm();
    chat.completeSecretReset('battery-staple');
    expect(transport.lastOp('completeSecretReset').args).toEqual(['credential-1', 'battery-staple']);
    await resolveOp('completeSecretReset', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({ screen: 'reset-form', reset: 'completed', me: null, pending: false });
    expect(transport.streams).toHaveLength(0);
  });

  it('新しい秘密が、条件を満たさない場合は、理由を示し、同じ案内のまま、入力し直せる', async () => {
    await openResetForm();
    chat.completeSecretReset('short');
    await resolveOp('completeSecretReset', { kind: 'rejected', reason: 'input_invalid', fields: ['secret'] });
    expect(chat.getState()).toMatchObject({ reset: 'input', formError: 'input_invalid', pending: false });
    chat.completeSecretReset('battery-staple');
    expect(chat.getState().formError).toBeNull();
    expect(transport.lastOp('completeSecretReset').args).toEqual(['credential-1', 'battery-staple']);
  });

  it('資格が無効であるとして拒否された場合は、入力を求め直さず、無効であることを示す', async () => {
    await openResetForm();
    chat.completeSecretReset('battery-staple');
    await resolveOp('completeSecretReset', { kind: 'rejected', reason: 'reset_invalid' });
    expect(chat.getState()).toMatchObject({ reset: 'invalid', formError: null, pending: false });
  });

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示す(SR-24)', async (result) => {
    await openResetForm();
    chat.completeSecretReset('battery-staple');
    await resolveOp('completeSecretReset', result);
    expect(chat.getState()).toMatchObject({ reset: 'input', formError: 'unavailable', pending: false });
  });
});

describe('秘密の変更(SR-12〜SR-14、SR-16)', () => {
  // 会話が1つある一覧を示し、変更の欄を開いた状態にする。
  async function openSecretChange(): Promise<void> {
    await loginWithList([conv(BOB, 2, T1)]);
    chat.openSecretChange();
  }

  it('欄を開いて、変更すると、変更したことを示す。チャットの画面と、配信の接続は、そのまま使える', async () => {
    await loginWithList([conv(BOB, 2, T1)]);
    expect(chat.getState().secretChange).toBe('closed');
    // 欄を開いていない間は、変更を求めない。
    chat.changeSecret('correct-horse', 'battery-staple');
    expect(transport.ops.filter((o) => o.name === 'changeSecret')).toHaveLength(0);

    chat.openSecretChange();
    expect(chat.getState().secretChange).toBe('input');
    chat.changeSecret('correct-horse', 'battery-staple');
    expect(chat.getState()).toMatchObject({ pending: true, changingSecret: true, loggingOut: false });
    expect(transport.lastOp('changeSecret').args).toEqual(['correct-horse', 'battery-staple']);
    await resolveOp('changeSecret', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({
      screen: 'chat',
      me: ALICE.id,
      secretChange: 'changed',
      secretChangeError: null,
      changingSecret: false,
      pending: false,
    });
    expect(transport.streams).toHaveLength(1);
    expect(transport.lastStream().closed).toBe(false);
    expect(transport.forgotten).toBe(0);
  });

  it.each(['secret_mismatch', 'input_invalid', 'rate_limited'] as const)(
    '拒否(%s)を、変更の欄の理由として示し、入力し直せる。相手の特定の欄には、示さない',
    async (reason) => {
      await openSecretChange();
      chat.changeSecret('wrong-secret', 'battery-staple');
      await resolveOp('changeSecret', { kind: 'rejected', reason });
      expect(chat.getState()).toMatchObject({
        secretChange: 'input',
        secretChangeError: reason,
        formError: null,
        changingSecret: false,
        pending: false,
      });
      chat.changeSecret('correct-horse', 'battery-staple');
      expect(chat.getState()).toMatchObject({ secretChangeError: null, pending: true });
    },
  );

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示す(SR-24)', async (result) => {
    await openSecretChange();
    chat.changeSecret('correct-horse', 'battery-staple');
    await resolveOp('changeSecret', result);
    expect(chat.getState()).toMatchObject({
      screen: 'chat',
      secretChange: 'input',
      secretChangeError: 'unavailable',
      changingSecret: false,
      pending: false,
    });
  });

  it('10秒のうちに、結果が届かない場合は、操作できなかったことを示し、要求を取り消す', async () => {
    await openSecretChange();
    chat.changeSecret('correct-horse', 'battery-staple');
    const call = transport.lastOp('changeSecret');
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState()).toMatchObject({ secretChangeError: 'unavailable', changingSecret: false, pending: false });
    expect(call.signal.aborted).toBe(true);
  });

  it('欄を閉じると、表示を消す。開き直すと、入力を求める', async () => {
    await openSecretChange();
    chat.changeSecret('wrong-secret', 'battery-staple');
    await resolveOp('changeSecret', { kind: 'rejected', reason: 'secret_mismatch' });
    chat.closeSecretChange();
    expect(chat.getState()).toMatchObject({ secretChange: 'closed', secretChangeError: null });
    chat.openSecretChange();
    expect(chat.getState()).toMatchObject({ secretChange: 'input', secretChangeError: null });
  });

  it('変更の完了を待つ間は、欄を閉じず、重ねて求めず、ログアウトと、相手の特定を、行わない', async () => {
    await openSecretChange();
    chat.changeSecret('correct-horse', 'battery-staple');
    const count = transport.ops.length;
    chat.closeSecretChange();
    chat.changeSecret('correct-horse', 'battery-staple');
    chat.logout();
    chat.findPartner('carol_03');
    expect(transport.ops).toHaveLength(count);
    expect(chat.getState()).toMatchObject({ secretChange: 'input', changingSecret: true });
  });

  it('変更の完了を待つ間に、一覧から会話を開いても、待ちは続き、変更の結果を示す(SR-12)', async () => {
    await openSecretChange();
    chat.changeSecret('correct-horse', 'battery-staple');
    chat.openFromList(BOB.id);
    expect(chat.getState()).toMatchObject({ partner: BOB.id, pending: true, changingSecret: true });
    await resolveOp('changeSecret', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({ partner: BOB.id, secretChange: 'changed', pending: false });
  });

  it('session_invalid で拒否されると、ログインの画面に替え、欄の状態も消す(RL-38)', async () => {
    await openSecretChange();
    chat.changeSecret('correct-horse', 'battery-staple');
    await resolveOp('changeSecret', { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
    expect(transport.forgotten).toBe(1);
  });

  it('変更の完了を待つ間に、ログイン状態を失うと、ログインの画面に替え、後から届いた結果を捨てる', async () => {
    await openSecretChange();
    chat.changeSecret('correct-horse', 'battery-staple');
    const call = transport.lastOp('changeSecret');
    transport.lastStream().onInvalidated();
    expectLoggedOut(chat.getState());
    call.result.resolve({ kind: 'ok', value: null });
    await settle();
    expectLoggedOut(chat.getState());
  });
});

describe('連絡先の変更の求め(CC-01、CC-06、CC-07、CC-09、CC-21)', () => {
  // 会話が1つある一覧を示し、変更の欄を開いた状態にする。
  async function openContactChange(): Promise<void> {
    await loginWithList([conv(BOB, 2, T1)]);
    chat.openContactChange();
  }

  it('欄を開いて、求めると、案内を送ったことを示す。求めには、操作した時点の表示言語を添える', async () => {
    await loginWithList([conv(BOB, 2, T1)]);
    expect(chat.getState().contactChange).toBe('closed');
    // 欄を開いていない間は、変更を求めない。
    chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
    expect(transport.ops.filter((o) => o.name === 'requestContactChange')).toHaveLength(0);

    chat.openContactChange();
    expect(chat.getState()).toMatchObject({ contactChange: 'input', secretChange: 'closed' });
    chat.requestContactChange('correct-horse', 'new@example.com', 'en');
    expect(chat.getState()).toMatchObject({ pending: true, requestingContactChange: true, changingSecret: false });
    expect(transport.lastOp('requestContactChange').args).toEqual(['correct-horse', 'new@example.com', 'en']);
    await resolveOp('requestContactChange', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({
      screen: 'chat',
      me: ALICE.id,
      contactChange: 'requested',
      contactChangeError: null,
      requestingContactChange: false,
      pending: false,
    });
    expect(transport.streams).toHaveLength(1);
    expect(transport.lastStream().closed).toBe(false);
  });

  it.each(['secret_mismatch', 'contact_invalid', 'contact_unchanged', 'rate_limited'] as const)(
    '拒否(%s)を、変更の欄の理由として示し、入力し直せる。ほかの欄には、示さない',
    async (reason) => {
      await openContactChange();
      chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
      await resolveOp('requestContactChange', { kind: 'rejected', reason });
      expect(chat.getState()).toMatchObject({
        contactChange: 'input',
        contactChangeError: reason,
        secretChangeError: null,
        formError: null,
        requestingContactChange: false,
        pending: false,
      });
      chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
      expect(chat.getState()).toMatchObject({ contactChangeError: null, pending: true });
    },
  );

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示す(CC-21)', async (result) => {
    await openContactChange();
    chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
    await resolveOp('requestContactChange', result);
    expect(chat.getState()).toMatchObject({
      screen: 'chat',
      contactChange: 'input',
      contactChangeError: 'unavailable',
      requestingContactChange: false,
      pending: false,
    });
  });

  it('10秒のうちに、結果が届かない場合は、操作できなかったことを示し、要求を取り消す(CC-21)', async () => {
    await openContactChange();
    chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
    const call = transport.lastOp('requestContactChange');
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState()).toMatchObject({
      contactChangeError: 'unavailable',
      requestingContactChange: false,
      pending: false,
    });
    expect(call.signal.aborted).toBe(true);
  });

  it('欄を閉じると、表示を消す。開き直すと、入力を求める', async () => {
    await openContactChange();
    chat.requestContactChange('wrong-secret', 'new@example.com', 'ja');
    await resolveOp('requestContactChange', { kind: 'rejected', reason: 'secret_mismatch' });
    chat.closeContactChange();
    expect(chat.getState()).toMatchObject({ contactChange: 'closed', contactChangeError: null });
    chat.openContactChange();
    expect(chat.getState()).toMatchObject({ contactChange: 'input', contactChangeError: null });
  });

  it('完了を待つ間は、欄を閉じず、重ねて求めず、秘密の変更、ログアウト、相手の特定を、行わない', async () => {
    await openContactChange();
    chat.openSecretChange();
    chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
    const count = transport.ops.length;
    chat.closeContactChange();
    chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
    chat.changeSecret('correct-horse', 'battery-staple');
    chat.logout();
    chat.findPartner('carol_03');
    expect(transport.ops).toHaveLength(count);
    expect(chat.getState()).toMatchObject({ contactChange: 'input', requestingContactChange: true });
  });

  it('完了を待つ間に、一覧から会話を開いても、待ちは続き、求めの結果を示す', async () => {
    await openContactChange();
    chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
    chat.openFromList(BOB.id);
    expect(chat.getState()).toMatchObject({ partner: BOB.id, pending: true, requestingContactChange: true });
    await resolveOp('requestContactChange', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({ partner: BOB.id, contactChange: 'requested', pending: false });
  });

  it('session_invalid で拒否されると、ログインの画面に替え、欄の状態も消す(RL-38)', async () => {
    await openContactChange();
    chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
    await resolveOp('requestContactChange', { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
    expect(transport.forgotten).toBe(1);

    // 案内の行き先から開いていないタブでは、ログインの後に、チャットの画面を示す。
    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    expect(chat.getState().screen).toBe('chat');
  });
});

describe('連絡先の変更の確認(CC-02、CC-03、CC-08、CC-20、CC-21)', () => {
  const completions = () => transport.ops.filter((o) => o.name === 'completeContactChange');

  // ログイン状態があるブラウザで、案内の行き先を開いた状態にする。
  async function openConfirm(): Promise<void> {
    chat.start('#contact-change=credential-1');
    await resolveOp('currentSession', { kind: 'ok', value: ALICE });
  }

  it('ログイン状態がある場合は、確認の画面を示す。開いただけでは、完了を求めず、配信の接続と、一覧の取得を、始めない(CC-02、CC-20)', async () => {
    await openConfirm();
    expect(chat.getState()).toMatchObject({
      screen: 'contact-change-confirm',
      contactConfirm: 'input',
      me: null,
      pending: false,
    });
    expect(transport.ops.map((o) => o.name)).toEqual(['currentSession']);
    expect(transport.streams).toHaveLength(0);
    expect(transport.lists).toHaveLength(0);
  });

  it('置き換えを求めると、資格を示して完了し、置き換えたことを示す。重ねて求めない(CC-02)', async () => {
    await openConfirm();
    chat.completeContactChange();
    expect(chat.getState().pending).toBe(true);
    expect(transport.lastOp('completeContactChange').args).toEqual(['credential-1']);
    chat.completeContactChange();
    expect(completions()).toHaveLength(1);
    await resolveOp('completeContactChange', { kind: 'ok', value: null });
    expect(chat.getState()).toMatchObject({
      screen: 'contact-change-confirm',
      contactConfirm: 'completed',
      formError: null,
      pending: false,
    });
    chat.completeContactChange();
    expect(completions()).toHaveLength(1);
    expect(transport.forgotten).toBe(0);
  });

  it('ログイン状態がない場合は、ログインを求め、ログインの後に、開き直さずに、確認の画面を示す(CC-03)', async () => {
    chat.start('#contact-change=credential-1');
    await resolveOp('currentSession', { kind: 'ok', value: null });
    expect(chat.getState().screen).toBe('login');
    chat.completeContactChange();
    expect(completions()).toHaveLength(0);

    // ログインに失敗しても、資格を持ち続ける。
    chat.login('alice@example.com', 'wrong-secret');
    await resolveOp('login', { kind: 'rejected', reason: 'login_failed' });
    expect(chat.getState()).toMatchObject({ screen: 'login', formError: 'login_failed' });

    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    expect(chat.getState()).toMatchObject({
      screen: 'contact-change-confirm',
      contactConfirm: 'input',
      formError: null,
      pending: false,
    });
    expect(transport.streams).toHaveLength(0);
    chat.completeContactChange();
    expect(transport.lastOp('completeContactChange').args).toEqual(['credential-1']);
  });

  it('session_invalid で拒否されると、ログインの画面に替え、ログインの後に、確認の画面に戻る(CC-03)', async () => {
    await openConfirm();
    chat.completeContactChange();
    await resolveOp('completeContactChange', { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
    expect(transport.forgotten).toBe(1);

    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    expect(chat.getState()).toMatchObject({ screen: 'contact-change-confirm', contactConfirm: 'input' });
    chat.completeContactChange();
    expect(transport.lastOp('completeContactChange').args).toEqual(['credential-1']);
  });

  it('資格が無効であるとして拒否された場合は、操作を求め直さず、無効であることを示す(CC-08)', async () => {
    await openConfirm();
    chat.completeContactChange();
    await resolveOp('completeContactChange', { kind: 'rejected', reason: 'contact_change_invalid' });
    expect(chat.getState()).toMatchObject({ contactConfirm: 'invalid', formError: null, pending: false });
    chat.completeContactChange();
    expect(completions()).toHaveLength(1);
  });

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示し、やり直せる(CC-21)', async (result) => {
    await openConfirm();
    chat.completeContactChange();
    await resolveOp('completeContactChange', result);
    expect(chat.getState()).toMatchObject({ contactConfirm: 'input', formError: 'unavailable', pending: false });
    chat.completeContactChange();
    expect(chat.getState().formError).toBeNull();
    expect(transport.lastOp('completeContactChange').args).toEqual(['credential-1']);
    expect(completions()).toHaveLength(2);
  });

  it('10秒のうちに、結果が届かない場合は、操作できなかったことを示し、要求を取り消す(CC-21)', async () => {
    await openConfirm();
    chat.completeContactChange();
    const call = transport.lastOp('completeContactChange');
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState()).toMatchObject({ contactConfirm: 'input', formError: 'unavailable', pending: false });
    expect(call.signal.aborted).toBe(true);
  });

  it.each(UNAVAILABLE)('ログイン状態を取得できなかった場合($kind)は、操作できなかったことを示し、やり直すと、確認の画面を示す', async (result) => {
    chat.start('#contact-change=credential-1');
    await resolveOp('currentSession', result);
    expect(chat.getState()).toMatchObject({ screen: 'starting', startFailed: true });
    chat.start();
    await resolveOp('currentSession', { kind: 'ok', value: ALICE });
    expect(chat.getState().screen).toBe('contact-change-confirm');
  });
});

describe('一覧への反映(CL-06〜CL-09)', () => {
  it('一覧にない相手から届くと、先頭から取得し直し、加える。会話を開いていない場合(CL-06)', async () => {
    await loginWithList([conv(CAROL, 1, T1)], 'c1');
    transport.lastStream().onMessage(messageWith(BOB, 1, T2));
    expect(transport.lists).toHaveLength(2);
    expect(transport.lastList().after).toBeNull();
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T2), conv(CAROL, 1, T1)], 'other') });
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
    // 取得し直した結果で、続きの有無と、起点を、変えない。
    expect(chat.getState().moreConversations).toBe('available');
    chat.loadMoreConversations();
    expect(transport.lastList().after).toBe('c1');
  });

  it('一覧にない相手から届くと、別の会話を開いている場合も、取得し直す(CL-06)', async () => {
    await loginWithList([conv(CAROL, 1, T1)]);
    chat.openFromList(CAROL.id);
    transport.lastStream().onMessage(messageWith(BOB, 1, T2));
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T2), conv(CAROL, 1, T1)]) });
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
    expect(chat.getState().messages).toEqual([]);
  });

  it('最初の送信の完了の応答でも、取得し直して、加える。開いている会話の相手でも、取得の結果で加える(CL-06)', async () => {
    await loginWithList([]);
    await findPartner(BOB);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([]) });
    await settle();
    chat.send('はじめまして');
    transport.lastSend().result.resolve({
      kind: 'ok',
      value: messageWith(BOB, 1, T1, { senderId: ALICE.id, sendId: 'send-1' }),
    });
    await settle();
    expect(listedIds()).toEqual([]);
    expect(transport.lists).toHaveLength(2);
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T1)]) });
    expect(listedIds()).toEqual([BOB.id]);
  });

  it('一覧にある相手から届くと、取得せずに、並べ替える。別の会話を開いている間も、同じである(CL-07)', async () => {
    await loginWithList([conv(CAROL, 1, T2), conv(BOB, 4, T1)]);
    chat.openFromList(CAROL.id);
    transport.lastStream().onMessage(messageWith(BOB, 5, T3));
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
    expect(chat.getState().conversations[0]).toEqual(conv(BOB, 5, T3));
    expect(transport.lists).toHaveLength(1);
  });

  it('送信は、完了の応答で、並べ替える。完了の前、失敗、拒否では、替わらない(CL-07)', async () => {
    await loginWithList([conv(CAROL, 1, T2), conv(BOB, 4, T1)]);
    chat.openFromList(BOB.id);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([]) });
    await settle();

    chat.send('送信中');
    expect(listedIds()).toEqual([CAROL.id, BOB.id]);
    transport.lastSend().result.resolve({ kind: 'failed' });
    await settle();
    chat.send('拒否される');
    transport.lastSend().result.resolve({ kind: 'rejected', reason: 'body_invalid_char' });
    await settle();
    expect(listedIds()).toEqual([CAROL.id, BOB.id]);

    chat.send('完了する');
    transport.lastSend().result.resolve({ kind: 'ok', value: messageWith(BOB, 5, T3, { senderId: ALICE.id, sendId: 'send-3' }) });
    await settle();
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
  });

  it('会話を替えた後に届いた、送信の完了の応答では、替えない。同じ送信の配信で、替える', async () => {
    await loginWithList([conv(CAROL, 1, T2), conv(BOB, 4, T1)]);
    chat.openFromList(BOB.id);
    chat.send('送る');
    chat.openFromList(CAROL.id);
    const sent = messageWith(BOB, 5, T3, { senderId: ALICE.id, sendId: 'send-1' });
    transport.lastSend().result.resolve({ kind: 'ok', value: sent });
    await settle();
    expect(listedIds()).toEqual([CAROL.id, BOB.id]);
    transport.lastStream().onMessage(sent);
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
  });

  it('取得した履歴では、一覧を変えない', async () => {
    await loginWithList([conv(CAROL, 1, T2), conv(BOB, 4, T1)]);
    chat.openFromList(BOB.id);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([messageWith(BOB, 9, T5)]) });
    await settle();
    expect(listedIds()).toEqual([CAROL.id, BOB.id]);
  });

  it('2つの会話のメッセージと、1つの会話の2つのメッセージが、逆の順に届いても、並びは、開き直したときと同じである(CL-08)', async () => {
    await loginWithList([conv(CAROL, 1, T1), conv(BOB, 1, T1)]);
    const stream = transport.lastStream();
    // 保管した順: ボブ 2(T2)、キャロル 2(T3)、キャロル 3(T4)。逆の順に届ける。
    stream.onMessage(messageWith(CAROL, 3, T4));
    stream.onMessage(messageWith(CAROL, 2, T3));
    stream.onMessage(messageWith(BOB, 2, T2));
    expect(chat.getState().conversations).toEqual([conv(CAROL, 3, T4), conv(BOB, 2, T2)]);
  });

  it('取得し直しの結果と、届いたメッセージは、位置の大きい方を採る。届く順に依らない', async () => {
    await loginWithList([conv(CAROL, 1, T1)]);
    const stream = transport.lastStream();
    stream.onMessage(messageWith(BOB, 2, T3));
    const refetch = transport.lastList();
    // 取得の間に、ボブから、もう1通届く。
    stream.onMessage(messageWith(BOB, 3, T4));
    await resolveList(refetch, { kind: 'ok', value: page([conv(BOB, 2, T3), conv(CAROL, 1, T1)]) });
    expect(chat.getState().conversations[0]).toEqual(conv(BOB, 3, T4));
    expect(transport.lists).toHaveLength(2);
  });

  it('取得し直しは、重ねて行わない。取得の間に届き、結果にない相手がある場合に限り、終わった後に、もう一度取得し直す(CL-09)', async () => {
    const dave = user('dddd');
    await loginWithList([conv(CAROL, 1, T1)]);
    const stream = transport.lastStream();
    stream.onMessage(messageWith(BOB, 1, T2));
    expect(transport.lists).toHaveLength(2);
    stream.onMessage(messageWith(dave, 1, T3));
    expect(transport.lists).toHaveLength(2);
    // 結果は、デイブを含まない(取得の後に保管された)。もう一度取得し直す。
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T2), conv(CAROL, 1, T1)]) });
    expect(transport.lists).toHaveLength(3);
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(dave, 1, T3), conv(BOB, 1, T2), conv(CAROL, 1, T1)]) });
    expect(listedIds()).toEqual([dave.id, BOB.id, CAROL.id]);
    expect(transport.lists).toHaveLength(3);
  });

  it('取得を始める前に届いた相手が、結果にない場合は、取得し直さない(取得し直しを、繰り返さない)', async () => {
    await loginWithList([conv(CAROL, 1, T1)]);
    transport.lastStream().onMessage(messageWith(BOB, 1, T2));
    // サーバーの時計が戻り、届いた会話が、先頭の50件に入らなかった。
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(CAROL, 1, T1)]) });
    expect(transport.lists).toHaveLength(2);
    await vi.advanceTimersByTimeAsync(WAIT_MS * 2);
    // 待つ間に、配信の接続が成り立たないとして、ログイン状態を知るための取得が加わる。それを除く。
    expect(listsExceptProbes()).toHaveLength(2);
  });

  it('最初の取得の間に届いたメッセージも、同じ手順で扱う(取得し直しは、重ねない)', async () => {
    await loginAsAlice();
    const initial = transport.lastList();
    transport.lastStream().onMessage(messageWith(BOB, 2, T3));
    expect(transport.lists).toHaveLength(1);
    // 結果は、届いたメッセージより前の、ボブとの会話を含む。
    await resolveList(initial, { kind: 'ok', value: page([conv(CAROL, 1, T2), conv(BOB, 1, T1)]) });
    expect(chat.getState().conversations).toEqual([conv(BOB, 2, T3), conv(CAROL, 1, T2)]);
    expect(transport.lists).toHaveLength(1);
    // 結果にない場合は、取得し直す。
    const dave = user('dddd');
    chat.logout();
    await resolveOp('logout', { kind: 'ok', value: null });
    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    transport.lastStream().onMessage(messageWith(dave, 1, T4));
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(CAROL, 1, T2)]) });
    expect(transport.lastList().after).toBeNull();
    expect(transport.lists).toHaveLength(3);
  });

  it('最初の取得に失敗している間に届いたメッセージでは、取得し直さない。やり直した結果に、届いた位置を当てる', async () => {
    await loginAsAlice();
    await resolveList(transport.lastList(), { kind: 'failed' });
    transport.lastStream().onMessage(messageWith(BOB, 2, T3));
    expect(transport.lists).toHaveLength(1);
    expect(chat.getState().conversationList).toBe('failed');
    chat.retryConversations();
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T1)]) });
    expect(chat.getState().conversations).toEqual([conv(BOB, 2, T3)]);
  });

  it('取得し直しに失敗しても、示さない。自動では、やり直さない', async () => {
    await loginWithList([conv(CAROL, 1, T1)]);
    transport.lastStream().onMessage(messageWith(BOB, 1, T2));
    await resolveList(transport.lastList(), { kind: 'failed' });
    expect(chat.getState()).toMatchObject({ conversationList: 'loaded', moreConversations: 'none' });
    expect(listedIds()).toEqual([CAROL.id]);
    await vi.advanceTimersByTimeAsync(WAIT_MS * 2);
    // 待つ間に、配信の接続が成り立たないとして、ログイン状態を知るための取得が加わる。それを除く。
    expect(listsExceptProbes()).toHaveLength(2);
  });

  describe('まだ示していない会話に届いた場合(CL-09)', () => {
    // 3件の会話のうち、2件を示している(起点 c1)。続きには、デイブ(T1)がある。
    const dave = user('dddd');
    const shown = [conv(CAROL, 1, T3), conv(BOB, 1, T2)];

    it('先頭に現れ、その後に続きを求めても、2つ示さない', async () => {
      await loginWithList(shown, 'c1');
      transport.lastStream().onMessage(messageWith(dave, 2, T5));
      await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(dave, 2, T5), conv(CAROL, 1, T3)], 'x') });
      expect(listedIds()).toEqual([dave.id, CAROL.id, BOB.id]);
      // 続きの結果が、古い位置のデイブを含んでも、先頭に留まり、1つである。
      chat.loadMoreConversations();
      expect(transport.lastList().after).toBe('c1');
      await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(dave, 1, T1)]) });
      expect(chat.getState().conversations).toEqual([conv(dave, 2, T5), conv(CAROL, 1, T3), conv(BOB, 1, T2)]);
    });

    it('示している末尾の会話が、先頭に移った場合も、続きに、欠けと重複がない', async () => {
      await loginWithList(shown, 'c1');
      transport.lastStream().onMessage(messageWith(BOB, 2, T5));
      expect(listedIds()).toEqual([BOB.id, CAROL.id]);
      chat.loadMoreConversations();
      await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(dave, 1, T1)]) });
      expect(listedIds()).toEqual([BOB.id, CAROL.id, dave.id]);
    });

    it.each(['取得し直しが先', '続きが先'])('続きを待つ間に、続きの会話に届いた場合も、先頭に留まる(%s)', async (order) => {
      await loginWithList(shown, 'c1');
      chat.loadMoreConversations();
      const more = transport.lastList();
      // 重ねて求めても、要求は1つである。
      chat.loadMoreConversations();
      transport.lastStream().onMessage(messageWith(dave, 2, T5));
      const refetch = transport.lastList();
      expect(transport.lists).toHaveLength(3);
      const refetched: Result<ConversationPage> = { kind: 'ok', value: page([conv(dave, 2, T5), conv(CAROL, 1, T3)], 'x') };
      // 続きの結果は、メッセージが届く前の、デイブを含む。
      const continued: Result<ConversationPage> = { kind: 'ok', value: page([conv(dave, 1, T1)]) };
      if (order === '取得し直しが先') {
        await resolveList(refetch, refetched);
        await resolveList(more, continued);
      } else {
        await resolveList(more, continued);
        await resolveList(refetch, refetched);
      }
      expect(chat.getState().conversations).toEqual([conv(dave, 2, T5), conv(CAROL, 1, T3), conv(BOB, 1, T2)]);
      expect(chat.getState().moreConversations).toBe('none');
      expect(transport.lists).toHaveLength(3);
    });
  });
});

describe('一覧と、ログイン状態(CL-17)', () => {
  it('最初の取得、続きの取得、取得し直しが、session_invalid で拒否されると、ログインの画面に替え、一覧を消す', async () => {
    await loginAsAlice();
    await resolveList(transport.lastList(), { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());

    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T1)], 'c1') });
    chat.loadMoreConversations();
    await resolveList(transport.lastList(), { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());

    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T1)]) });
    transport.lastStream().onMessage(messageWith(CAROL, 1, T2));
    await resolveList(transport.lastList(), { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
  });

  it('ログアウトすると、一覧を消す。替わる前の取得の結果は、捨てる', async () => {
    await loginWithList([conv(BOB, 1, T1)], 'c1');
    chat.loadMoreConversations();
    const more = transport.lastList();
    chat.logout();
    await resolveOp('logout', { kind: 'ok', value: null });
    expectLoggedOut(chat.getState());
    await resolveList(more, { kind: 'ok', value: page([conv(CAROL, 1, T1)]) });
    expectLoggedOut(chat.getState());

    // 別の利用者でログインしても、前の取得の結果は、加わらない。
    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    const initial = transport.lastList();
    await resolveList(more, { kind: 'ok', value: page([conv(CAROL, 1, T1)]) });
    expect(chat.getState().conversations).toEqual([]);
    await resolveList(initial, { kind: 'ok', value: page([]) });
    expect(chat.getState()).toMatchObject({ conversationList: 'loaded', conversations: [] });
  });
});

describe('履歴を遡る(CL-11〜CL-15、CL-23)', () => {
  // ボブとの会話を開き、最新の2件(位置 51、52)と、起点 '51' を、取得した状態にする。
  async function openWithOlder(): Promise<void> {
    await loginWithList([conv(BOB, 52, T1)]);
    chat.openFromList(BOB.id);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([message(51), message(52)], '51') });
    await settle();
  }

  it('続きがなければ、それ以上ないことを示せる状態にする。あれば、遡れる(CL-12)', async () => {
    await openConversation();
    expect(chat.getState().older).toBe('none');
    await openWithOlder();
    expect(chat.getState().older).toBe('available');
  });

  it('会話を開く取得の、途中と、失敗の後は、配信が届いても、「ない」にならず、遡らない(CL-12)', async () => {
    await loginWithList([conv(BOB, 1, T1)]);
    chat.openFromList(BOB.id);
    transport.lastStream().onMessage(message(2));
    expect(chat.getState()).toMatchObject({ older: 'unknown', messages: [message(2)] });
    chat.loadOlder();
    expect(transport.histories).toHaveLength(1);
    transport.lastHistory().result.resolve({ kind: 'failed' });
    await settle();
    transport.lastStream().onMessage(message(3));
    expect(chat.getState()).toMatchObject({ history: 'failed', older: 'unknown' });
    chat.loadOlder();
    expect(transport.histories).toHaveLength(1);
  });

  it('遡るたびに、前の起点を添えて取得し、会話の順序で加える。最も古いものに達すると、ないことを示す(CL-11)', async () => {
    await openWithOlder();
    chat.loadOlder();
    expect(transport.lastHistory()).toMatchObject({ partner: BOB.id, before: '51' });
    expect(chat.getState().older).toBe('loading');
    const older = Array.from({ length: 50 }, (_, i) => message(i + 1));
    transport.lastHistory().result.resolve({ kind: 'ok', value: page(older.slice(1), '2') });
    await settle();
    expect(chat.getState().older).toBe('available');
    chat.loadOlder();
    expect(transport.lastHistory().before).toBe('2');
    transport.lastHistory().result.resolve({ kind: 'ok', value: page(older.slice(0, 1)) });
    await settle();
    expect(chat.getState().older).toBe('none');
    expect(chat.getState().messages.map((m) => m.position)).toEqual(Array.from({ length: 52 }, (_, i) => i + 1));
    chat.loadOlder();
    expect(transport.histories).toHaveLength(3);
  });

  it('待つ間に、配信と、完了が届いても、重ねて求めても、欠けも重複もない(CL-13)', async () => {
    await openWithOlder();
    chat.loadOlder();
    chat.loadOlder();
    expect(transport.histories).toHaveLength(2);
    const call = transport.lastHistory();
    transport.lastStream().onMessage(message(53));
    chat.send('送る');
    transport.lastSend().result.resolve({ kind: 'ok', value: message(54, { senderId: ALICE.id, sendId: 'send-1' }) });
    await settle();
    call.result.resolve({ kind: 'ok', value: page([message(49), message(50)], '49') });
    await settle();
    expect(chat.getState().messages.map((m) => m.position)).toEqual([49, 50, 51, 52, 53, 54]);
    expect(chat.getState().outgoing).toEqual([]);
  });

  it('結果が届く前に、別の会話を開くと、前の会話のメッセージは、示されない(CL-15)', async () => {
    await loginWithList([conv(BOB, 52, T2), conv(CAROL, 1, T1)]);
    chat.openFromList(BOB.id);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([message(52)], '52') });
    await settle();
    chat.loadOlder();
    const older = transport.lastHistory();
    chat.openFromList(CAROL.id);
    older.result.resolve({ kind: 'ok', value: page([message(51)]) });
    await settle();
    expect(chat.getState()).toMatchObject({ partner: CAROL.id, messages: [] });
  });

  it.each(['別の会話を開いて戻った', '続けて開き直した'])(
    '同じ会話を開き直した場合(%s)も、開き直す前に求めた結果は、加わらない(CL-15)',
    async (how) => {
      await openWithOlder();
      chat.loadOlder();
      const older = transport.lastHistory();
      if (how === '別の会話を開いて戻った') {
        await findPartner(CAROL);
      }
      chat.openFromList(BOB.id);
      expect(chat.getState()).toMatchObject({ older: 'unknown', messages: [] });
      older.result.resolve({ kind: 'ok', value: page([message(50)]) });
      await settle();
      expect(chat.getState().messages).toEqual([]);
      transport.lastHistory().result.resolve({ kind: 'ok', value: page([message(51), message(52)], '51') });
      await settle();
      expect(chat.getState().messages.map((m) => m.position)).toEqual([51, 52]);
      expect(chat.getState().older).toBe('available');
    },
  );

  it.each(UNAVAILABLE)('取得できなかった場合($kind)は、示しているものを残し、同じ起点で、やり直せる(CL-23)', async (result) => {
    await openWithOlder();
    chat.loadOlder();
    transport.lastHistory().result.resolve(result);
    await settle();
    expect(chat.getState()).toMatchObject({ older: 'failed' });
    expect(chat.getState().messages.map((m) => m.position)).toEqual([51, 52]);
    chat.loadOlder();
    expect(transport.lastHistory().before).toBe('51');
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([message(50)]) });
    await settle();
    expect(chat.getState().older).toBe('none');
    expect(chat.getState().messages.map((m) => m.position)).toEqual([50, 51, 52]);
  });

  it('10秒のうちに、結果が届かない場合は、取得できなかったものとし、要求を取り消す。後から届いた結果は、捨てる', async () => {
    await openWithOlder();
    chat.loadOlder();
    const call = transport.lastHistory();
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState().older).toBe('failed');
    expect(call.signal.aborted).toBe(true);
    call.result.resolve({ kind: 'ok', value: page([message(50)]) });
    await settle();
    expect(chat.getState().messages.map((m) => m.position)).toEqual([51, 52]);
  });

  it('session_invalid で拒否されると、ログインの画面に替える(CL-17)', async () => {
    await openWithOlder();
    chat.loadOlder();
    transport.lastHistory().result.resolve({ kind: 'rejected', reason: 'session_invalid' });
    await settle();
    expectLoggedOut(chat.getState());
  });
});

// --- 切断からの復帰(RC)

// 配信の接続を成り立たせ、合わせるための一覧の取得を、items と next で終える。
// 会話を開いていれば、合わせるための、会話を開く取得を、history で終える。省くと、示しているメッセージと同じ結果とする。
async function connect(
  items: Conversation[] = [],
  next: string | null = null,
  history: HistoryPage = page(chat.getState().messages),
): Promise<void> {
  const histories = transport.histories.length;
  transport.lastStream().onOpen();
  await resolveList(transport.lastList(), { kind: 'ok', value: page(items, next) });
  if (transport.histories.length > histories) {
    transport.lastHistory().result.resolve({ kind: 'ok', value: history });
    await settle();
  }
}

// アリスとしてログインし、一覧の最初の取得と、最初の接続の後に合わせることを、items で終えた状態にする。
async function loginConnected(items: Conversation[] = [], next: string | null = null): Promise<void> {
  await loginWithList(items, next);
  await connect(items, next);
}

// 最後に開いた配信の接続が、閉じられたことを伝える。
async function closeStream(): Promise<void> {
  transport.lastStream().onClose();
  await settle();
}

describe('切断の検知(RC-01、RC-02)', () => {
  it('閉じられたと伝わると、待たずに、切れていることを示す。示していた一覧と、会話と、完了を待っている送信は、残る(RC-01)', async () => {
    await loginConnected([conv(BOB, 1, T1)]);
    await findPartner(BOB);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([message(1)]) });
    await settle();
    chat.send('送信中');
    expect(chat.getState().connection).toBe('none');

    await closeStream();
    expect(chat.getState()).toMatchObject({
      screen: 'chat',
      connection: 'lost',
      conversations: [conv(BOB, 1, T1)],
      partner: BOB.id,
      history: 'loaded',
      messages: [message(1)],
      outgoing: [{ sendId: 'send-1', body: '送信中', status: 'sending' }],
    });
  });

  it('会話を開いていない場合も、切れていることを示す(RC-01)', async () => {
    await loginConnected();
    await closeStream();
    expect(chat.getState()).toMatchObject({ connection: 'lost', partner: null });
  });

  it('合図も、メッセージも受け取らない場合、25秒の直前までは示さず、25秒で示し、接続を閉じる(RC-02)', async () => {
    await loginConnected();
    const stream = transport.lastStream();
    await vi.advanceTimersByTimeAsync(ALIVE_WAIT_MS - 1);
    expect(chat.getState().connection).toBe('none');
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState().connection).toBe('lost');
    expect(stream.closed).toBe(true);
  });

  it('合図が10秒ごとに届く間は、メッセージが届かないまま、5分を過ぎても、示さない(RC-02)', async () => {
    await loginConnected();
    const stream = transport.lastStream();
    for (let elapsed = 0; elapsed < 5 * 60_000 + 10_000; elapsed += 10_000) {
      await vi.advanceTimersByTimeAsync(10_000);
      stream.onAlive();
    }
    expect(chat.getState().connection).toBe('none');
    expect(stream.closed).toBe(false);
    expect(transport.streams).toHaveLength(1);
  });

  it('メッセージを受け取っても、待ちを始め直す(RC-02)', async () => {
    await loginConnected();
    const stream = transport.lastStream();
    await vi.advanceTimersByTimeAsync(ALIVE_WAIT_MS - 1);
    stream.onMessage(messageWith(BOB, 1, T1));
    await vi.advanceTimersByTimeAsync(ALIVE_WAIT_MS - 1);
    expect(chat.getState().connection).toBe('none');
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState().connection).toBe('lost');
  });

  it('閉じた接続から、後で届いたものは、捨てる', async () => {
    await loginConnected();
    await findPartner(BOB);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([]) });
    await settle();
    const stream = transport.lastStream();
    await closeStream();
    stream.onMessage(message(1));
    stream.onInvalidated();
    stream.onOpen();
    expect(chat.getState()).toMatchObject({ screen: 'chat', messages: [], connection: 'lost' });
  });
});

describe('再接続を試みる間隔(RC-03)', () => {
  // 次の試みが、wait の直前までは始まらず、wait で始まることを確かめる。
  async function expectNextAttemptAfter(wait: number): Promise<void> {
    const before = transport.streams.length;
    await vi.advanceTimersByTimeAsync(wait - 1);
    expect(transport.streams).toHaveLength(before);
    await vi.advanceTimersByTimeAsync(1);
    expect(transport.streams).toHaveLength(before + 1);
  }

  it('検知から1秒後に試み、失敗した時点から、2、4、8、16、30、30秒の間隔で、試み続ける', async () => {
    await loginConnected();
    await closeStream();
    await expectNextAttemptAfter(1_000);
    for (const wait of [2_000, 4_000, 8_000, 16_000, 30_000, 30_000]) {
      await closeStream();
      await expectNextAttemptAfter(wait);
    }
    expect(RETRY_DELAYS_MS).toEqual([1_000, 2_000, 4_000, 8_000, 16_000, 30_000]);
    expect(chat.getState().connection).toBe('lost');
  });

  it('接続に応答がない試みは、10秒で、失敗とする', async () => {
    await loginConnected();
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    const attempt = transport.lastStream();
    await vi.advanceTimersByTimeAsync(WAIT_MS - 1);
    expect(attempt.closed).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect(attempt.closed).toBe(true);
    await expectNextAttemptAfter(2_000);
  });

  it('合わせるための取得に応答がない試みは、10秒で、失敗とし、要求を取り消す', async () => {
    await loginConnected();
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    const sync = transport.lastList();
    await vi.advanceTimersByTimeAsync(WAIT_MS - 1);
    expect(transport.lastStream().closed).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect(transport.lastStream().closed).toBe(true);
    expect(sync.signal.aborted).toBe(true);
    expect(chat.getState().connection).toBe('lost');
    await expectNextAttemptAfter(2_000);
  });

  it.each(UNAVAILABLE)('合わせるための取得が失敗した試み($kind)は、接続を閉じ、次の試みで、開き直す', async (result) => {
    await loginConnected();
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    await resolveList(transport.lastList(), result);
    expect(transport.lastStream().closed).toBe(true);
    expect(chat.getState().connection).toBe('lost');
    await expectNextAttemptAfter(2_000);
  });

  it('復帰した後の、次の切断では、1秒後から試みる', async () => {
    await loginConnected();
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    await closeStream();
    await vi.advanceTimersByTimeAsync(2_000);
    await connect();
    expect(chat.getState().connection).toBe('restored');
    await closeStream();
    await expectNextAttemptAfter(1_000);
  });

  it('チャットの画面に替えたときの、最初の接続が成り立たない場合も、切断として示し、1秒後から試みる', async () => {
    await loginWithList([]);
    await closeStream();
    expect(chat.getState().connection).toBe('lost');
    await expectNextAttemptAfter(1_000);
    await closeStream();
    await expectNextAttemptAfter(2_000);
  });

  it('最初の接続が、10秒のうちに成り立たない場合も、同じである', async () => {
    await loginAsAlice();
    await vi.advanceTimersByTimeAsync(WAIT_MS);
    expect(chat.getState().connection).toBe('lost');
    await expectNextAttemptAfter(1_000);
  });
});

describe('一覧に合わせる(RC-07、RC-18)', () => {
  it('接続が成り立つと、一覧を、先頭から取得し、合わせ終えた時点で、復帰を示す。それより前には、表示を変えない', async () => {
    await loginConnected([conv(BOB, 1, T1)]);
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    const sync = transport.lastList();
    expect(sync).toMatchObject({ after: null, streamClosed: false });
    expect(chat.getState().connection).toBe('lost');
    await resolveList(sync, { kind: 'ok', value: page([conv(CAROL, 1, T2), conv(BOB, 1, T1)]) });
    expect(chat.getState()).toMatchObject({ connection: 'restored', conversationList: 'loaded' });
    expect(listedIds()).toEqual([CAROL.id, BOB.id]);
  });

  it('最初の接続の後に合わせても、示していない状態のまま、表示を変えない', async () => {
    await loginWithList([]);
    await connect([conv(BOB, 1, T1)]);
    expect(chat.getState().connection).toBe('none');
    expect(listedIds()).toEqual([BOB.id]);
  });

  it('接続が成り立つ前に求めた、最初の取得の結果は、成り立った時点で捨てる', async () => {
    await loginAsAlice();
    const initial = transport.lastList();
    transport.lastStream().onOpen();
    const sync = transport.lastList();
    expect(sync).not.toBe(initial);
    await resolveList(sync, { kind: 'ok', value: page([conv(BOB, 2, T2)]) });
    await resolveList(initial, { kind: 'ok', value: page([conv(CAROL, 1, T1)], 'old') });
    expect(listedIds()).toEqual([BOB.id]);
    expect(chat.getState()).toMatchObject({ conversationList: 'loaded', moreConversations: 'none' });
  });

  it('続きを示していた一覧は、先頭の50件に戻り、続きは、結果の起点から求める。1度ずつ示される(RC-07)', async () => {
    const dave = user('dddd');
    const eve = user('eeee');
    await loginConnected([conv(CAROL, 1, T3), conv(BOB, 1, T2)], 'c1');
    chat.loadMoreConversations();
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(dave, 1, T1)]) });
    expect(listedIds()).toEqual([CAROL.id, BOB.id, dave.id]);

    // 切断中に、デイブとの会話が、先頭へ移った。
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    await connect([conv(dave, 2, T5), conv(CAROL, 1, T3)], 'c2');
    expect(listedIds()).toEqual([dave.id, CAROL.id]);
    expect(chat.getState().moreConversations).toBe('available');

    chat.loadMoreConversations();
    expect(transport.lastList().after).toBe('c2');
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T2), conv(eve, 1, T1)]) });
    expect(listedIds()).toEqual([dave.id, CAROL.id, BOB.id, eve.id]);
  });

  it('合わせるための取得を求める前と、その間に求めた、続きの取得の結果は、捨てる(RC-07)', async () => {
    await loginConnected([conv(CAROL, 1, T3)], 'c1');
    chat.loadMoreConversations();
    const before = transport.lastList();
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    const sync = transport.lastList();
    await resolveList(before, { kind: 'ok', value: page([conv(BOB, 1, T1)], 'old') });
    expect(listedIds()).toEqual([CAROL.id]);

    await resolveList(sync, { kind: 'ok', value: page([conv(CAROL, 1, T3)], 'c1') });
    expect(chat.getState().moreConversations).toBe('available');
    chat.loadMoreConversations();
    const during = transport.lastList();
    // 置き換えた後に、次の合わせる取得を求めた場合も、同じである。
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    const sync2 = transport.lastList();
    await resolveList(sync2, { kind: 'ok', value: page([conv(CAROL, 1, T3)], 'c1') });
    await resolveList(during, { kind: 'ok', value: page([conv(BOB, 1, T1)], 'old') });
    expect(listedIds()).toEqual([CAROL.id]);
    expect(chat.getState().moreConversations).toBe('available');
  });

  it('取得の間に届いたメッセージは、置き換えた後に、当て直す。結果にない相手からのものは、取得し直す(RC-07、RC-18)', async () => {
    const dave = user('dddd');
    await loginConnected([conv(BOB, 1, T1)]);
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    const stream = transport.lastStream();
    stream.onOpen();
    const sync = transport.lastList();
    // 合わせ終える前に届いたものも、今の通りに、一覧に合わせる。
    stream.onMessage(messageWith(BOB, 3, T4));
    expect(chat.getState().conversations).toEqual([conv(BOB, 3, T4)]);
    stream.onMessage(messageWith(dave, 1, T5));
    expect(transport.lists.at(-1)).toBe(sync);

    // 結果は、取得の後に保管された、ボブの3件目と、デイブとの会話を含まない。
    await resolveList(sync, { kind: 'ok', value: page([conv(CAROL, 1, T3), conv(BOB, 2, T2)]) });
    expect(chat.getState().conversations).toEqual([conv(BOB, 3, T4), conv(CAROL, 1, T3)]);
    const refetch = transport.lastList();
    expect(refetch).not.toBe(sync);
    expect(refetch.after).toBeNull();
    await resolveList(refetch, { kind: 'ok', value: page([conv(dave, 1, T5), conv(BOB, 3, T4), conv(CAROL, 1, T3)]) });
    expect(listedIds()).toEqual([dave.id, BOB.id, CAROL.id]);
    expect(chat.getState().connection).toBe('restored');
  });

  it('取得できなかったことを示している一覧は、求めた時点で、待っている表示に替え、復帰で示される(RC-07)', async () => {
    await loginAsAlice();
    await resolveList(transport.lastList(), { kind: 'failed' });
    expect(chat.getState().conversationList).toBe('failed');
    transport.lastStream().onOpen();
    expect(chat.getState().conversationList).toBe('loading');
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 1, T1)]) });
    expect(chat.getState()).toMatchObject({ conversationList: 'loaded', conversations: [conv(BOB, 1, T1)] });
  });

  it('合わせるための取得が失敗すると、捨てた取得を待っていた一覧と続きは、取得できなかったことを示す。示していた内容は、残る(RC-18)', async () => {
    await loginAsAlice();
    transport.lastStream().onOpen();
    await resolveList(transport.lastList(), { kind: 'failed' });
    expect(chat.getState()).toMatchObject({ conversationList: 'failed', connection: 'lost' });

    await vi.advanceTimersByTimeAsync(1_000);
    await connect([conv(BOB, 1, T1)], 'c1');
    chat.loadMoreConversations();
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    await resolveList(transport.lastList(), { kind: 'failed' });
    expect(chat.getState()).toMatchObject({
      conversationList: 'loaded',
      moreConversations: 'failed',
      conversations: [conv(BOB, 1, T1)],
    });
  });

  it('合わせるための取得が失敗した後に届いたメッセージと、次の試みの結果が、欠けも重複もなく並ぶ(RC-18)', async () => {
    await loginConnected([conv(BOB, 1, T1)]);
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    await resolveList(transport.lastList(), { kind: 'failed' });
    // 試みの間に、送信が完了した。
    await findPartner(CAROL);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([]) });
    await settle();
    chat.send('こんにちは');
    transport.lastSend().result.resolve({
      kind: 'ok',
      value: messageWith(CAROL, 1, T3, { senderId: ALICE.id, sendId: 'send-1' }),
    });
    await settle();
    await vi.advanceTimersByTimeAsync(2_000);
    await connect([conv(CAROL, 1, T3), conv(BOB, 2, T2)]);
    expect(chat.getState().conversations).toEqual([conv(CAROL, 1, T3), conv(BOB, 2, T2)]);
    expect(chat.getState().connection).toBe('restored');
  });

  it('切断を示している間も、利用者の操作は、サーバーへ求める(RC-D4)', async () => {
    await loginConnected();
    await closeStream();
    await findPartner(BOB);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page([]) });
    await settle();
    chat.send('切断中');
    expect(transport.lastSend()).toMatchObject({ partner: BOB.id, body: '切断中' });
  });
});

describe('開いている会話に合わせる(RC-04〜RC-07、RC-09、RC-18)', () => {
  // ボブの、位置 from から to までのメッセージ。
  function range(from: number, to: number): Message[] {
    return Array.from({ length: to - from + 1 }, (_, i) => message(from + i));
  }

  function positions(): number[] {
    return chat.getState().messages.map((m) => m.position);
  }

  // ボブとの会話を開き、接続が成り立って合わせ終えた状態にする。会話を開く取得は、items と next で終える。
  async function openBobConnected(items: Message[], next: string | null = null): Promise<void> {
    await loginConnected([conv(BOB, items.at(-1)?.position ?? 1, T1)]);
    chat.openFromList(BOB.id);
    transport.lastHistory().result.resolve({ kind: 'ok', value: page(items, next) });
    await settle();
  }

  // 接続が切れたと伝え、1秒後の試みで、接続を成り立たせる。合わせるための取得は、まだ終えない。
  async function reopen(): Promise<{ list: ListCall; history: HistoryCall }> {
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    return { list: transport.lastList(), history: transport.lastHistory() };
  }

  async function resolveHistory(call: HistoryCall, result: Result<HistoryPage>): Promise<void> {
    call.result.resolve(result);
    await settle();
  }

  async function syncWith(history: HistoryPage): Promise<void> {
    const { list, history: call } = await reopen();
    await resolveList(list, { kind: 'ok', value: page([conv(BOB, 1, T1)]) });
    await resolveHistory(call, { kind: 'ok', value: history });
  }

  it('接続が成り立つと、開いている会話を、起点なしで取得する。会話を開いていなければ、取得しない', async () => {
    await loginConnected();
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    expect(transport.histories).toHaveLength(0);

    await openBobConnected(range(1, 2));
    const { history } = await reopen();
    expect(history).toMatchObject({ partner: BOB.id, before: null });
  });

  it('相手のメッセージと、別の端末から送ったメッセージが、順に加わり、その後に、復帰を示す。どちらかの取得を待つ間は、示さない(RC-04、RC-18)', async () => {
    await openBobConnected(range(1, 2));
    chat.inputChanged();
    const { list, history } = await reopen();
    await resolveList(list, { kind: 'ok', value: page([conv(BOB, 4, T2)]) });
    expect(chat.getState().connection).toBe('lost');
    const mine = message(4, { senderId: ALICE.id, sendId: 'other-tab' });
    await resolveHistory(history, { kind: 'ok', value: page([...range(1, 3), mine]) });
    expect(positions()).toEqual([1, 2, 3, 4]);
    expect(chat.getState().messages[3]).toEqual(mine);
    expect(chat.getState().connection).toBe('restored');
  });

  it('会話の取得が先に届いても、一覧の取得を待つ間は、復帰を示さない(RC-18)', async () => {
    await openBobConnected(range(1, 2));
    const { list, history } = await reopen();
    await resolveHistory(history, { kind: 'ok', value: page(range(1, 3)) });
    expect(positions()).toEqual([1, 2, 3]);
    expect(chat.getState().connection).toBe('lost');
    await resolveList(list, { kind: 'ok', value: page([conv(BOB, 3, T2)]) });
    expect(chat.getState().connection).toBe('restored');
  });

  it('50件の場合は、遡って示していたものを残して、続けて加える。遡る起点と状態は、変えない(RC-05)', async () => {
    await openBobConnected(range(51, 52), '51');
    chat.loadOlder();
    await resolveHistory(transport.lastHistory(), { kind: 'ok', value: page(range(50, 50), '50') });
    await syncWith(page(range(53, 102), '53'));
    expect(positions()).toEqual(range(50, 102).map((m) => m.position));
    expect(chat.getState().older).toBe('available');
    chat.loadOlder();
    expect(transport.lastHistory().before).toBe('50');
  });

  it('51件の場合は、最新の50件だけを示す。遡ると、すべてが1度ずつ示される(RC-05)', async () => {
    await openBobConnected(range(1, 2));
    // 位置 1〜2 を示している間に、3〜53 の51件が保管された。結果は、最新の50件(4〜53)であり、位置 3 が、間に残る。
    await syncWith(page(range(4, 53), '4'));
    expect(positions()).toEqual(range(4, 53).map((m) => m.position));
    expect(chat.getState()).toMatchObject({ history: 'loaded', older: 'available' });
    chat.loadOlder();
    expect(transport.lastHistory().before).toBe('4');
    await resolveHistory(transport.lastHistory(), { kind: 'ok', value: page(range(1, 3)) });
    expect(positions()).toEqual(range(1, 53).map((m) => m.position));
    expect(chat.getState().older).toBe('none');
  });

  it('0件の場合は、示しているメッセージを変えない(RC-05)', async () => {
    await openBobConnected(range(1, 2));
    await syncWith(page(range(1, 2)));
    expect(positions()).toEqual([1, 2]);
    expect(chat.getState()).toMatchObject({ older: 'none', connection: 'restored' });
  });

  it('メッセージがないことを示していた会話に、最初の1件が保管されていれば、示す(RC-05)', async () => {
    await openBobConnected([]);
    await syncWith(page(range(1, 1)));
    expect(positions()).toEqual([1]);
  });

  it('メッセージがないことを示していた会話に、51件以上と、切断中に完了した送信があっても、遡ると、すべてが示される(RC-05)', async () => {
    await openBobConnected([]);
    await closeStream();
    chat.send('切断中');
    transport.lastSend().result.resolve({ kind: 'ok', value: message(30, { senderId: ALICE.id, sendId: 'send-1' }) });
    await settle();
    expect(positions()).toEqual([30]);
    await vi.advanceTimersByTimeAsync(1_000);
    await connect([conv(BOB, 60, T2)], null, page(range(11, 60), '11'));
    expect(positions()).toEqual(range(11, 60).map((m) => m.position));
    chat.loadOlder();
    await resolveHistory(transport.lastHistory(), { kind: 'ok', value: page(range(1, 10)) });
    expect(positions()).toEqual(range(1, 60).map((m) => m.position));
  });

  it('取得の結果と、配信、送信の完了が、どの順に届いても、欠けも重複もなく並ぶ(RC-06)', async () => {
    await openBobConnected(range(1, 2));
    const { list, history } = await reopen();
    // 結果の前に、結果に含まれる配信と、結果より後の完了が届く。
    transport.lastStream().onMessage(message(3));
    chat.send('送る');
    transport.lastSend().result.resolve({ kind: 'ok', value: message(5, { senderId: ALICE.id, sendId: 'send-1' }) });
    await settle();
    await resolveList(list, { kind: 'ok', value: page([conv(BOB, 4, T2)]) });
    await resolveHistory(history, { kind: 'ok', value: page(range(1, 4)) });
    // 結果の後に、結果に含まれる配信が届く。
    transport.lastStream().onMessage(message(4));
    expect(positions()).toEqual([1, 2, 3, 4, 5]);
    expect(chat.getState().outgoing).toEqual([]);
  });

  it.each(['合わせるための取得の前', '合わせるための取得の後'])(
    '接続が成り立つ前に求めた、会話を開く取得の結果は、%sに届いても、捨てる。メッセージは、1つだけ示される(RC-06)',
    async (when) => {
      await loginWithList([conv(BOB, 1, T1)]);
      chat.openFromList(BOB.id);
      const opening = transport.lastHistory();
      transport.lastStream().onOpen();
      const sync = transport.lastHistory();
      expect(transport.histories).toHaveLength(2);
      expect(chat.getState().history).toBe('loading');
      await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 2, T2)]) });
      // 会話を開く取得の後、接続が成り立つ前に、位置 2 が保管された。配信では、届かない。
      if (when === '合わせるための取得の前') await resolveHistory(opening, { kind: 'ok', value: page(range(1, 1)) });
      expect(chat.getState()).toMatchObject({ history: 'loading', messages: [] });
      await resolveHistory(sync, { kind: 'ok', value: page(range(1, 2)) });
      if (when === '合わせるための取得の後') await resolveHistory(opening, { kind: 'ok', value: page(range(1, 1)) });
      expect(positions()).toEqual([1, 2]);
      expect(chat.getState().history).toBe('loaded');
    },
  );

  it('結果が届く前に、別の会話を開くと、前の会話のメッセージは示されず、一覧の取得だけで、合わせ終える(RC-06)', async () => {
    await loginWithList([conv(BOB, 2, T2), conv(CAROL, 1, T1)]);
    await connect([conv(BOB, 2, T2), conv(CAROL, 1, T1)]);
    chat.openFromList(BOB.id);
    await resolveHistory(transport.lastHistory(), { kind: 'ok', value: page(range(1, 2)) });
    const { list, history } = await reopen();
    await resolveList(list, { kind: 'ok', value: page([conv(BOB, 3, T3), conv(CAROL, 1, T1)]) });
    expect(chat.getState().connection).toBe('lost');
    chat.openFromList(CAROL.id);
    expect(chat.getState().connection).toBe('restored');
    await resolveHistory(history, { kind: 'ok', value: page(range(1, 3)) });
    expect(chat.getState()).toMatchObject({ partner: CAROL.id, messages: [], history: 'loading' });
    // 開き直した取得の失敗は、試みの失敗にしない。
    await resolveHistory(transport.lastHistory(), { kind: 'failed' });
    expect(chat.getState()).toMatchObject({ history: 'failed', connection: 'restored' });
    expect(transport.lastStream().closed).toBe(false);
  });

  it('取得できなかったことを示している会話は、求めた時点で、待っている表示に替え、復帰で示される(RC-07)', async () => {
    await loginConnected([conv(BOB, 2, T1)]);
    chat.openFromList(BOB.id);
    await resolveHistory(transport.lastHistory(), { kind: 'failed' });
    expect(chat.getState().history).toBe('failed');
    const { list, history } = await reopen();
    expect(chat.getState().history).toBe('loading');
    await resolveList(list, { kind: 'ok', value: page([conv(BOB, 2, T1)]) });
    await resolveHistory(history, { kind: 'ok', value: page(range(1, 2)) });
    expect(chat.getState()).toMatchObject({ history: 'loaded', older: 'none', connection: 'restored' });
    expect(positions()).toEqual([1, 2]);
  });

  it.each(UNAVAILABLE)(
    '会話の取得が失敗した試み($kind)は、接続を閉じ、捨てた取得を待っていた会話は、取得できなかったことを示す。示していた内容は、残る(RC-18)',
    async (result) => {
      await openBobConnected(range(1, 2));
      const { list, history } = await reopen();
      await resolveList(list, { kind: 'ok', value: page([conv(BOB, 2, T1)]) });
      await resolveHistory(history, result);
      expect(transport.lastStream().closed).toBe(true);
      expect(chat.getState()).toMatchObject({ connection: 'lost', history: 'loaded' });
      expect(positions()).toEqual([1, 2]);
    },
  );

  it('最初の接続の後の、会話の取得が失敗すると、捨てた取得を待っていた会話は、取得できなかったことを示す(RC-18)', async () => {
    await loginWithList([conv(BOB, 2, T1)]);
    chat.openFromList(BOB.id);
    transport.lastStream().onOpen();
    await resolveList(transport.lastList(), { kind: 'ok', value: page([conv(BOB, 2, T1)]) });
    await resolveHistory(transport.lastHistory(), { kind: 'failed' });
    expect(chat.getState()).toMatchObject({ connection: 'lost', history: 'failed' });
  });

  it('会話の取得が失敗した後に届いたメッセージと、次の試みの結果が、欠けも重複もなく並ぶ(RC-18)', async () => {
    await openBobConnected(range(1, 2));
    const first = await reopen();
    // 試みの間に、配信が届いた。
    transport.lastStream().onMessage(message(5));
    await resolveList(first.list, { kind: 'ok', value: page([conv(BOB, 5, T2)]) });
    await resolveHistory(first.history, { kind: 'failed' });
    expect(positions()).toEqual([1, 2, 5]);
    await vi.advanceTimersByTimeAsync(2_000);
    await connect([conv(BOB, 5, T2)], null, page(range(1, 5)));
    expect(positions()).toEqual([1, 2, 3, 4, 5]);
    expect(chat.getState().connection).toBe('restored');
  });

  it('合わせるための、会話の取得が、session_invalid で拒否されると、ログインの画面に替え、試みをやめる(RC-08)', async () => {
    await openBobConnected(range(1, 2));
    const { list, history } = await reopen();
    await resolveList(list, { kind: 'ok', value: page([conv(BOB, 2, T1)]) });
    await resolveHistory(history, { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
    const streams = transport.streams.length;
    await vi.advanceTimersByTimeAsync(60_000);
    expect(transport.streams).toHaveLength(streams);
  });

  it('送信できなかったと示した送信が、保管されていた場合は、完了したメッセージとして、1つだけ示す。求め直さない(RC-09)', async () => {
    await openBobConnected(range(1, 2));
    await closeStream();
    chat.send('切断中');
    transport.lastSend().result.resolve({ kind: 'unreachable' });
    await settle();
    expect(chat.getState().outgoing).toMatchObject([{ sendId: 'send-1', status: 'failed' }]);
    await vi.advanceTimersByTimeAsync(1_000);
    await connect([conv(BOB, 3, T2)], null, page([...range(1, 2), message(3, { senderId: ALICE.id, sendId: 'send-1' })]));
    expect(positions()).toEqual([1, 2, 3]);
    expect(chat.getState().outgoing).toEqual([]);
    expect(transport.sends).toHaveLength(1);
  });

  it('置き換える前に求めた、遡る取得の結果は、捨て、結果の起点から、遡れる(RC-05)', async () => {
    await openBobConnected(range(51, 52), '51');
    chat.loadOlder();
    const older = transport.lastHistory();
    await syncWith(page(range(60, 109), '60'));
    expect(chat.getState().older).toBe('available');
    await resolveHistory(older, { kind: 'ok', value: page(range(1, 50)) });
    expect(positions()).toEqual(range(60, 109).map((m) => m.position));
    chat.loadOlder();
    expect(transport.lastHistory().before).toBe('60');
  });

  it('置き換えた後に、結果より古い位置で完了した送信は、示しているメッセージに加えず、完了を待っている表示を取り除く', async () => {
    await openBobConnected(range(1, 2));
    await closeStream();
    chat.send('切断中');
    const send = transport.lastSend();
    await vi.advanceTimersByTimeAsync(1_000);
    await connect([conv(BOB, 60, T2)], null, page(range(11, 60), '11'));
    expect(chat.getState().outgoing).toMatchObject([{ sendId: 'send-1', status: 'sending' }]);
    send.result.resolve({ kind: 'ok', value: message(3, { senderId: ALICE.id, sendId: 'send-1' }) });
    await settle();
    expect(positions()).toEqual(range(11, 60).map((m) => m.position));
    expect(chat.getState().outgoing).toEqual([]);
    // 配信で届いた場合も、同じである。
    transport.lastStream().onMessage(message(4));
    expect(positions()).toEqual(range(11, 60).map((m) => m.position));
    chat.loadOlder();
    await resolveHistory(transport.lastHistory(), { kind: 'ok', value: page(range(1, 10)) });
    expect(positions()).toEqual(range(1, 60).map((m) => m.position));
  });
});

describe('ログイン状態が無効である場合(RC-08)', () => {
  it('接続が成り立たなかった試みの後に、一覧を1度取得し、session_invalid であれば、ログインの画面に替え、試みをやめる', async () => {
    await loginConnected([conv(BOB, 1, T1)]);
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    // 閉じられたことから、切れたと分かった時点では、成り立っていた接続であり、取得しない。
    expect(transport.lists.filter((call) => call.streamClosed)).toHaveLength(0);
    await closeStream();
    const probe = transport.lastList();
    expect(probe).toMatchObject({ after: null, streamClosed: true });
    await resolveList(probe, { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
    expect(chat.getState().connection).toBe('none');
    const streams = transport.streams.length;
    await vi.advanceTimersByTimeAsync(5 * 60_000);
    expect(transport.streams).toHaveLength(streams);
  });

  it('そのほかの結果は、示さずに捨て、試みを続ける。待っている間は、重ねて求めない', async () => {
    await loginConnected([conv(BOB, 1, T1)], 'c1');
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    await closeStream();
    const probe = transport.lastList();
    await vi.advanceTimersByTimeAsync(2_000);
    await closeStream();
    expect(transport.lists.filter((call) => call.streamClosed)).toEqual([probe]);
    await resolveList(probe, { kind: 'ok', value: page([conv(CAROL, 1, T2)]) });
    expect(listedIds()).toEqual([BOB.id]);
    expect(chat.getState()).toMatchObject({ moreConversations: 'available', connection: 'lost' });
    await vi.advanceTimersByTimeAsync(4_000);
    await closeStream();
    expect(transport.lists.filter((call) => call.streamClosed)).toHaveLength(2);
    await resolveList(transport.lastList(), { kind: 'failed' });
    await vi.advanceTimersByTimeAsync(8_000);
    expect(transport.lastStream().closed).toBe(false);
  });

  it('最初の接続が成り立たない場合も、同じに取得する', async () => {
    await loginWithList([]);
    await closeStream();
    await resolveList(transport.lastList(), { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
  });

  it('合わせるための取得が、session_invalid で拒否されると、ログインの画面に替え、試みをやめる', async () => {
    await loginConnected();
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
    await resolveList(transport.lastList(), { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
    expect(transport.lastStream().closed).toBe(true);
    const streams = transport.streams.length;
    await vi.advanceTimersByTimeAsync(5 * 60_000);
    expect(transport.streams).toHaveLength(streams);
  });

  it('切断を示している間の、利用者の操作の拒否でも、試みをやめる', async () => {
    await loginConnected();
    await closeStream();
    chat.findPartner(BOB.handle);
    await resolveOp('findPartner', { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
    const streams = transport.streams.length;
    await vi.advanceTimersByTimeAsync(5 * 60_000);
    expect(transport.streams).toHaveLength(streams);
  });

  it('ログアウトした後は、試みをやめ、前の取得の結果を捨てる', async () => {
    await loginConnected();
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    await closeStream();
    const probe = transport.lastList();
    chat.logout();
    await resolveOp('logout', { kind: 'ok', value: null });
    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    await resolveList(probe, { kind: 'rejected', reason: 'session_invalid' });
    expect(chat.getState()).toMatchObject({ screen: 'chat', connection: 'none' });
  });
});

// --- プレゼンス(PS)

describe('プレゼンス', () => {
  const online = (partner: DatedProfile, seq: number): Presence => ({ userId: partner.id, online: true, seq });
  const offline = (partner: DatedProfile, seq: number): Presence => ({ userId: partner.id, online: false, seq });

  function listOf(items: Conversation[], presences: Presence[], next: string | null = null): Result<ConversationPage> {
    return { kind: 'ok', value: { ...page(items, next), presences } };
  }

  function historyOf(items: Message[], presence: Presence | null): Result<HistoryPage> {
    return { kind: 'ok', value: { ...page(items), presence } };
  }

  async function resolveHistory(call: HistoryCall, result: Result<HistoryPage>): Promise<void> {
    call.result.resolve(result);
    await settle();
  }

  // アリスとしてログインし、最初の接続が成り立って、合わせ終えた状態にする。
  async function loginWithPresences(items: Conversation[], presences: Presence[], next: string | null = null): Promise<void> {
    await loginAsAlice();
    transport.lastStream().onOpen();
    await resolveList(transport.lastList(), listOf(items, presences, next));
  }

  // 接続が切れたと伝え、1秒後の試みで、接続を成り立たせる。
  async function reopen(): Promise<void> {
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
  }

  const BOB_CAROL = [conv(BOB, 1, T2), conv(CAROL, 1, T1)];

  it('一覧の取得の結果が、相手の状態になる。届いた変化が、操作なしに現れ、一覧の並びは、変わらない(PS-01、PS-07、PS-08)', async () => {
    await loginWithPresences(BOB_CAROL, [online(BOB, 1), offline(CAROL, 2)]);
    expect(chat.getState().presence).toEqual({ [BOB.id]: true, [CAROL.id]: false });

    // 会話を開いていない場合。
    transport.lastStream().onPresence(online(CAROL, 3));
    expect(chat.getState().presence).toEqual({ [BOB.id]: true, [CAROL.id]: true });

    // 別の会話を開いている場合。
    chat.openFromList(BOB.id);
    transport.lastStream().onPresence(offline(CAROL, 4));
    expect(chat.getState().presence).toEqual({ [BOB.id]: true, [CAROL.id]: false });
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
    expect(transport.lists).toHaveLength(2);
  });

  it('接続が成り立つ前でも、一覧の最初の取得の結果で、示す(PS-07)', async () => {
    await loginAsAlice();
    await resolveList(transport.lastList(), listOf([conv(BOB, 1, T1)], [online(BOB, 1)]));
    expect(chat.getState().presence).toEqual({ [BOB.id]: true });
  });

  it('続きで加わった相手の状態を示し、以後の変化も、反映する(PS-07)', async () => {
    await loginWithPresences([conv(BOB, 1, T2)], [online(BOB, 1)], 'c1');
    chat.loadMoreConversations();
    await resolveList(transport.lastList(), listOf([conv(CAROL, 1, T1)], [online(CAROL, 1)]));
    expect(chat.getState().presence).toEqual({ [BOB.id]: true, [CAROL.id]: true });
    transport.lastStream().onPresence(offline(CAROL, 2));
    expect(chat.getState().presence[CAROL.id]).toBe(false);
  });

  it('一覧にない相手との会話を開くと、会話を開く取得に添えられた状態を示す(PS-07)', async () => {
    await loginWithPresences([conv(BOB, 1, T2)], [online(BOB, 1)], 'c1');
    await findPartner(CAROL);
    await resolveHistory(transport.lastHistory(), historyOf([messageWith(CAROL, 1, T1)], online(CAROL, 5)));
    expect(chat.getState().presence).toEqual({ [BOB.id]: true, [CAROL.id]: true });
  });

  it('会話が成立していない相手は、状態を持たない。最初の送信の後の、一覧の取得し直しで、持つ(PS-09)', async () => {
    await loginWithPresences([], []);
    await findPartner(BOB);
    await resolveHistory(transport.lastHistory(), historyOf([], null));
    expect(chat.getState().presence).toEqual({});

    chat.send('最初');
    transport.lastSend().result.resolve({
      kind: 'ok',
      value: messageWith(BOB, 1, T1, { senderId: ALICE.id, sendId: 'send-1' }),
    });
    await settle();
    expect(chat.getState().presence).toEqual({});
    await resolveList(transport.lastList(), listOf([conv(BOB, 1, T1)], [online(BOB, 1)]));
    expect(chat.getState().presence).toEqual({ [BOB.id]: true });
  });

  it('変化が、起きた順と逆の順に届いても、最後の状態を示す(PS-10)', async () => {
    await loginWithPresences([conv(BOB, 1, T1)], [online(BOB, 1)]);
    transport.lastStream().onPresence(online(BOB, 3));
    transport.lastStream().onPresence(offline(BOB, 2));
    expect(chat.getState().presence[BOB.id]).toBe(true);
  });

  it('変化より後に当たった、古い取得の結果(一覧、会話)は、採らない。新しい結果は、採る(PS-10)', async () => {
    await loginAsAlice();
    transport.lastStream().onOpen();
    const sync = transport.lastList();
    transport.lastStream().onPresence(offline(BOB, 2));
    await resolveList(sync, listOf([conv(BOB, 1, T1)], [online(BOB, 1)]));
    expect(chat.getState().presence[BOB.id]).toBe(false);

    chat.openFromList(BOB.id);
    await resolveHistory(transport.lastHistory(), historyOf([message(1)], online(BOB, 1)));
    expect(chat.getState().presence[BOB.id]).toBe(false);
    chat.openFromList(BOB.id);
    await resolveHistory(transport.lastHistory(), historyOf([message(1)], online(BOB, 3)));
    expect(chat.getState().presence[BOB.id]).toBe(true);
  });

  it('一覧にない相手の変化の後に、続きの古い結果が届いても、最後の状態を示す(PS-10)', async () => {
    await loginWithPresences([conv(BOB, 1, T2)], [online(BOB, 1)], 'c1');
    chat.loadMoreConversations();
    transport.lastStream().onPresence(offline(CAROL, 2));
    await resolveList(transport.lastList(), listOf([conv(CAROL, 1, T1)], [online(CAROL, 1)]));
    expect(chat.getState().presence[CAROL.id]).toBe(false);
  });

  it('捨てる取得の結果からは、採らない(前の会話を開く取得)', async () => {
    await loginWithPresences(BOB_CAROL, [online(BOB, 1), online(CAROL, 1)]);
    chat.openFromList(BOB.id);
    const old = transport.lastHistory();
    chat.openFromList(CAROL.id);
    await resolveHistory(old, historyOf([message(1)], offline(BOB, 2)));
    expect(chat.getState().presence[BOB.id]).toBe(true);
  });

  it('切断を示している間は、状態を残す。復帰では、番号が小さくても、取得の結果を採り、その後に、復帰を示す(PS-11)', async () => {
    await loginWithPresences(BOB_CAROL, [online(BOB, 7), online(CAROL, 5)]);
    chat.openFromList(BOB.id);
    await resolveHistory(transport.lastHistory(), historyOf([message(1)], online(BOB, 7)));

    await reopen();
    expect(chat.getState()).toMatchObject({ connection: 'lost', presence: { [BOB.id]: true, [CAROL.id]: true } });

    // 状態を知らせるたびに、復帰を示しているのに、前の状態が残っていないことを確かめる。
    const restoredWith: (boolean | undefined)[] = [];
    chat.subscribe((state) => {
      if (state.connection === 'restored') restoredWith.push(state.presence[BOB.id]);
    });
    await resolveList(transport.lastList(), listOf(BOB_CAROL, [offline(BOB, 0), offline(CAROL, 0)]));
    expect(chat.getState()).toMatchObject({ connection: 'lost', presence: { [BOB.id]: false, [CAROL.id]: false } });
    await resolveHistory(transport.lastHistory(), historyOf([message(1)], offline(BOB, 0)));
    expect(chat.getState().connection).toBe('restored');
    expect(restoredWith).toEqual([false]);

    // その接続で届く変化は、初めに戻った番号と比べる。
    transport.lastStream().onPresence(online(BOB, 1));
    expect(chat.getState().presence[BOB.id]).toBe(true);
  });

  it('最初の接続が成り立つ前に求めた取得の結果は、成り立った後には、採らない(PS-11)', async () => {
    await loginAsAlice();
    const initial = transport.lastList();
    await findPartner(BOB);
    const opening = transport.lastHistory();
    transport.lastStream().onOpen();
    await resolveList(initial, listOf([conv(BOB, 1, T1)], [online(BOB, 9)]));
    await resolveHistory(opening, historyOf([message(1)], online(BOB, 9)));
    expect(chat.getState().presence).toEqual({});

    await resolveList(transport.lastList(), listOf([conv(BOB, 1, T1)], [offline(BOB, 2)]));
    await resolveHistory(transport.lastHistory(), historyOf([message(1)], offline(BOB, 2)));
    expect(chat.getState().presence).toEqual({ [BOB.id]: false });
    transport.lastStream().onPresence(online(BOB, 3));
    expect(chat.getState().presence).toEqual({ [BOB.id]: true });
  });

  it('閉じた接続から、後で届いた変化は、捨てる', async () => {
    await loginWithPresences([conv(BOB, 1, T1)], [online(BOB, 1)]);
    const old = transport.lastStream();
    await closeStream();
    old.onPresence(offline(BOB, 2));
    expect(chat.getState().presence[BOB.id]).toBe(true);
  });

  it('変化を受け取っても、受け取らない時間の待ちを、始め直す', async () => {
    await loginWithPresences([conv(BOB, 1, T1)], [online(BOB, 1)]);
    await vi.advanceTimersByTimeAsync(ALIVE_WAIT_MS - 1);
    transport.lastStream().onPresence(offline(BOB, 2));
    await vi.advanceTimersByTimeAsync(ALIVE_WAIT_MS - 1);
    expect(chat.getState().connection).toBe('none');
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState().connection).toBe('lost');
  });

  it('ログイン状態を失うと、状態が消え、後から届いた変化を、捨てる。次のログインでは、前の番号と、比べない(PS-14)', async () => {
    await loginWithPresences([conv(BOB, 1, T1)], [online(BOB, 5)]);
    const old = transport.lastStream();
    old.onInvalidated();
    expectLoggedOut(chat.getState());
    old.onPresence(online(BOB, 6));
    expect(chat.getState().presence).toEqual({});

    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    await resolveList(transport.lastList(), listOf([conv(BOB, 1, T1)], [offline(BOB, 1)]));
    expect(chat.getState().presence).toEqual({ [BOB.id]: false });
  });

  it.each(UNAVAILABLE)('取得できなかった相手は、状態を持たない(オフラインと示さない。$kind。PS-15)', async (result) => {
    await loginWithPresences([conv(BOB, 1, T2)], [online(BOB, 1)], 'c1');
    chat.loadMoreConversations();
    await resolveList(transport.lastList(), result);
    await findPartner(CAROL);
    await resolveHistory(transport.lastHistory(), result);
    expect(chat.getState().presence).toEqual({ [BOB.id]: true });
  });
});

describe('プロフィール', () => {
  // ボブの、順に行われた、2つの変更の後のプロフィール。
  const BOB_1: DatedProfile = { ...BOB, handle: 'bob_new1', displayName: 'ボブ1', updatedAt: T1 };
  const BOB_2: DatedProfile = { ...BOB, handle: 'bob_new2', displayName: 'ボブ2', updatedAt: T2 };
  const ALICE_1: DatedProfile = { ...ALICE, handle: 'alice_new', displayName: 'アリス1', updatedAt: T1 };
  const CAROL_1: DatedProfile = { ...CAROL, displayName: 'キャロル1', updatedAt: T1 };
  const BOB_CAROL = [conv(BOB, 1, T2), conv(CAROL, 1, T1)];

  // 一覧の取得の結果。partners は、変更した相手のものであり、そのほかの相手は、変更していないものとする。
  function listOf(
    items: Conversation[],
    partners: DatedProfile[] = [],
    me: DatedProfile = ALICE,
    next: string | null = null,
  ): Result<ConversationPage> {
    const base = page(items, next);
    const replaced = base.partners.map((p) => partners.find((changed) => changed.id === p.id) ?? p);
    return { kind: 'ok', value: { ...base, partners: replaced, me } };
  }

  function historyOf(items: Message[], partner: DatedProfile | null, next: string | null = null): Result<HistoryPage> {
    return { kind: 'ok', value: { ...page(items, next), partner } };
  }

  async function resolveHistory(call: HistoryCall, result: Result<HistoryPage>): Promise<void> {
    call.result.resolve(result);
    await settle();
  }

  function profileOf(id: string): Profile | undefined {
    return chat.getState().profiles[id];
  }

  // 接続が切れたと伝え、1秒後の試みで、接続を成り立たせる。
  async function reopen(): Promise<void> {
    await closeStream();
    await vi.advanceTimersByTimeAsync(1_000);
    transport.lastStream().onOpen();
  }

  it.each([
    ['その相手との会話を開いている', BOB.id],
    ['別の会話を開いている', CAROL.id],
    ['会話を開いていない', null],
  ])('相手の変更が届くと、操作なしに替わる。一覧の並びと、開いている会話は、変わらない(PF-08。%s)', async (_, open) => {
    await loginConnected(BOB_CAROL);
    if (open !== null) {
      chat.openFromList(open);
      await resolveHistory(transport.lastHistory(), historyOf([], null));
      chat.send('完了を待つ');
    }
    const { profiles, ...before } = chat.getState();
    const requests = [transport.lists.length, transport.histories.length, transport.ops.length];

    transport.lastStream().onProfile(BOB_1);
    const { profiles: after, ...rest } = chat.getState();
    expect(after).toEqual({ ...profiles, [BOB.id]: shown(BOB_1) });
    expect(rest).toEqual(before);
    expect([transport.lists.length, transport.histories.length, transport.ops.length]).toEqual(requests);
  });

  it('相手の変更が届いた後も、会話を開き直さずに、送信でき、メッセージを受け取れる(PF-08)', async () => {
    await loginConnected(BOB_CAROL);
    chat.openFromList(BOB.id);
    await resolveHistory(transport.lastHistory(), historyOf([message(1)], BOB));
    transport.lastStream().onProfile(BOB_1);

    chat.send('続き');
    expect(transport.lastSend()).toMatchObject({ partner: BOB.id, body: '続き' });
    transport.lastStream().onMessage(message(2));
    expect(chat.getState().messages.map((m) => m.position)).toEqual([1, 2]);
  });

  it('本人の変更が届くと、本人のプロフィールが替わる。開いている欄は、変わらない(PF-09)', async () => {
    await loginConnected(BOB_CAROL);
    chat.openSecretChange();
    transport.lastStream().onProfile(ALICE_1);
    expect(profileOf(ALICE.id)).toEqual(shown(ALICE_1));
    expect(chat.getState()).toMatchObject({ screen: 'chat', me: ALICE.id, secretChange: 'input' });
  });

  it('一覧と、会話を開く取得の、その時点のプロフィールを示す。遡っても、変わらない(PF-10)', async () => {
    await loginAsAlice();
    transport.lastStream().onOpen();
    await resolveList(transport.lastList(), listOf([conv(BOB, 51, T1)], [BOB_1], ALICE_1));
    expect(chat.getState().profiles).toEqual({ [ALICE.id]: shown(ALICE_1), [BOB.id]: shown(BOB_1) });

    chat.openFromList(BOB.id);
    await resolveHistory(transport.lastHistory(), historyOf([message(51)], BOB_2, '51'));
    expect(profileOf(BOB.id)).toEqual(shown(BOB_2));
    chat.loadOlder();
    await resolveHistory(transport.lastHistory(), historyOf([message(50)], null));
    expect(profileOf(BOB.id)).toEqual(shown(BOB_2));
  });

  it('会話が成立していない相手は、特定した時点のものを示す。最初の送信の後の、一覧の取得し直しで替わる(PF-11)', async () => {
    await loginConnected();
    await findPartner(BOB);
    await resolveHistory(transport.lastHistory(), historyOf([], null));
    expect(profileOf(BOB.id)).toEqual(shown(BOB));

    chat.send('最初');
    transport.lastSend().result.resolve({
      kind: 'ok',
      value: messageWith(BOB, 1, T1, { senderId: ALICE.id, sendId: 'send-1' }),
    });
    await settle();
    expect(profileOf(BOB.id)).toEqual(shown(BOB));
    await resolveList(transport.lastList(), listOf([conv(BOB, 1, T1)], [BOB_1]));
    expect(chat.getState().partner).toBe(BOB.id);
    expect(profileOf(BOB.id)).toEqual(shown(BOB_1));
    transport.lastStream().onProfile(BOB_2);
    expect(profileOf(BOB.id)).toEqual(shown(BOB_2));
  });

  it('特定し直すと、変更の後のプロフィールを示す(PF-11)', async () => {
    await loginConnected();
    await findPartner(BOB);
    await findPartner(BOB_1);
    expect(profileOf(BOB.id)).toEqual(shown(BOB_1));
  });

  it('変更が、保存された順と逆の順に届いても、最後のものを示す(PF-12)', async () => {
    await loginConnected(BOB_CAROL);
    transport.lastStream().onProfile(BOB_2);
    transport.lastStream().onProfile(BOB_1);
    expect(profileOf(BOB.id)).toEqual(shown(BOB_2));
  });

  it('変更より後に当たった、古い取得の結果(一覧、会話、相手の特定)は、採らない(PF-12)', async () => {
    await loginAsAlice();
    transport.lastStream().onOpen();
    transport.lastStream().onProfile(BOB_2);
    transport.lastStream().onProfile(ALICE_1);
    await resolveList(transport.lastList(), listOf([conv(BOB, 1, T1)], [BOB_1], ALICE));
    expect(chat.getState().profiles).toEqual({ [ALICE.id]: shown(ALICE_1), [BOB.id]: shown(BOB_2) });

    chat.openFromList(BOB.id);
    await resolveHistory(transport.lastHistory(), historyOf([message(1)], BOB_1));
    expect(profileOf(BOB.id)).toEqual(shown(BOB_2));
    await findPartner(BOB_1);
    expect(profileOf(BOB.id)).toEqual(shown(BOB_2));
  });

  it('示していない相手の変更の後に、一覧の続きの、古い結果が届いても、最後のものを示す(PF-12)', async () => {
    await loginConnected([conv(BOB, 1, T2)], 'c1');
    chat.loadMoreConversations();
    transport.lastStream().onProfile(CAROL_1);
    await resolveList(transport.lastList(), listOf([conv(CAROL, 1, T1)]));
    expect(listedIds()).toEqual([BOB.id, CAROL.id]);
    expect(profileOf(CAROL.id)).toEqual(shown(CAROL_1));
  });

  it('切断を示している間は、残す。復帰で、本人、一覧、開いている会話の相手が合った後に、復帰を示す(PF-13)', async () => {
    // 開いている会話の相手(キャロル)は、復帰の取得の結果の、一覧にない。
    await loginConnected(BOB_CAROL);
    chat.openFromList(CAROL.id);
    await resolveHistory(transport.lastHistory(), historyOf([messageWith(CAROL, 1, T1)], CAROL));
    const before = chat.getState().profiles;
    await reopen();
    expect(chat.getState()).toMatchObject({ connection: 'lost' });
    expect(chat.getState().profiles).toEqual(before);

    // 復帰を示した時点の、プロフィール。
    const restoredWith: ChatState['profiles'][] = [];
    chat.subscribe((state) => {
      if (state.connection === 'restored') restoredWith.push(state.profiles);
    });
    await resolveList(transport.lastList(), listOf([conv(BOB, 1, T2)], [BOB_1], ALICE_1, 'c1'));
    expect(chat.getState().connection).toBe('lost');
    await resolveHistory(transport.lastHistory(), historyOf([messageWith(CAROL, 1, T1)], CAROL_1));
    expect(chat.getState().connection).toBe('restored');
    expect(restoredWith).toEqual([
      { [ALICE.id]: shown(ALICE_1), [BOB.id]: shown(BOB_1), [CAROL.id]: shown(CAROL_1) },
    ]);
  });

  it('接続が成り立っても、持っているものを捨てず、古い結果を採らない(PF-13)', async () => {
    await loginConnected(BOB_CAROL);
    transport.lastStream().onProfile(BOB_2);
    await reopen();
    await resolveList(transport.lastList(), listOf(BOB_CAROL, [BOB_1]));
    expect(profileOf(BOB.id)).toEqual(shown(BOB_2));
  });

  it('最初の接続が成り立つ前に取得したプロフィールは、合わせるための取得で替わる(PF-13)', async () => {
    await loginWithList([conv(BOB, 1, T1)]);
    expect(profileOf(BOB.id)).toEqual(shown(BOB));
    transport.lastStream().onOpen();
    await resolveList(transport.lastList(), listOf([conv(BOB, 1, T1)], [BOB_1], ALICE_1));
    expect(chat.getState().profiles).toEqual({ [ALICE.id]: shown(ALICE_1), [BOB.id]: shown(BOB_1) });
  });

  it('捨てる取得の結果と、閉じた接続から後で届いた変更は、採らない', async () => {
    await loginConnected(BOB_CAROL);
    chat.openFromList(BOB.id);
    const old = transport.lastHistory();
    chat.openFromList(CAROL.id);
    await resolveHistory(old, historyOf([message(1)], BOB_1));
    expect(profileOf(BOB.id)).toEqual(shown(BOB));

    const stream = transport.lastStream();
    await closeStream();
    stream.onProfile(BOB_1);
    expect(profileOf(BOB.id)).toEqual(shown(BOB));
  });

  it('変更を受け取っても、受け取らない時間の待ちを、始め直す', async () => {
    await loginConnected(BOB_CAROL);
    await vi.advanceTimersByTimeAsync(ALIVE_WAIT_MS - 1);
    transport.lastStream().onProfile(BOB_1);
    await vi.advanceTimersByTimeAsync(ALIVE_WAIT_MS - 1);
    expect(chat.getState().connection).toBe('none');
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState().connection).toBe('lost');
  });

  it('画面を替える更新が、プロフィールも替える。チャットの画面のほかでは、プロフィールを持たない', async () => {
    const held: ChatState['profiles'][] = [];
    chat.subscribe((state) => {
      if (state.screen !== 'chat') held.push(state.profiles);
    });
    await loginConnected(BOB_CAROL);
    transport.lastStream().onInvalidated();
    expectLoggedOut(chat.getState());
    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    expect(chat.getState().screen).toBe('chat');
    expect(held.length).toBeGreaterThan(0);
    expect(held.filter((profiles) => Object.keys(profiles).length > 0)).toEqual([]);
  });

  it('ログイン状態を失うと、すべて消える。次のログインでは、前に持っていた更新の日時と、比べない', async () => {
    await loginConnected(BOB_CAROL);
    transport.lastStream().onProfile(BOB_2);
    const old = transport.lastStream();
    old.onInvalidated();
    expectLoggedOut(chat.getState());
    old.onProfile(BOB_2);
    expect(chat.getState().profiles).toEqual({});

    chat.login('alice@example.com', 'correct-horse');
    await resolveOp('login', { kind: 'ok', value: ALICE });
    expect(chat.getState().profiles).toEqual({ [ALICE.id]: shown(ALICE) });
    await resolveList(transport.lastList(), listOf([conv(BOB, 1, T1)], [BOB_1]));
    expect(profileOf(BOB.id)).toEqual(shown(BOB_1));
  });
});

describe('プロフィールの編集(PF-01、PF-03〜PF-05、PF-09、PF-19)', () => {
  const EDITED: DatedProfile = { ...ALICE, handle: 'alice_new', displayName: 'アリス1', updatedAt: T1 };
  const LATER: DatedProfile = { ...ALICE, handle: 'alice_later', displayName: 'アリス2', updatedAt: T2 };

  // 会話が1つある一覧を示し、編集の欄を開いた状態にする。
  async function openProfileEdit(): Promise<void> {
    await loginWithList([conv(BOB, 2, T1)]);
    chat.openProfileEdit();
  }

  it('欄を開いて、求めると、保存したことと、返されたプロフィールを示す(PF-01)', async () => {
    await loginWithList([conv(BOB, 2, T1)]);
    expect(chat.getState().profileEdit).toBe('closed');
    // 欄を開いていない間は、編集を求めない。
    chat.updateProfile('Alice_New', ' アリス1 ');
    expect(transport.ops.filter((o) => o.name === 'updateProfile')).toHaveLength(0);

    chat.openProfileEdit();
    expect(chat.getState()).toMatchObject({ profileEdit: 'input', secretChange: 'closed', contactChange: 'closed' });
    chat.updateProfile('Alice_New', ' アリス1 ');
    expect(chat.getState()).toMatchObject({ pending: true, savingProfile: true });
    // 入力した通りに求める。揃えるのは、サーバーである。応答が届くまで、表示は、変えない。
    expect(transport.lastOp('updateProfile').args).toEqual(['Alice_New', ' アリス1 ']);
    expect(chat.getState().profiles[ALICE.id]).toEqual(shown(ALICE));

    // 保存したことを示した時点で、プロフィールは、替わっている。
    const savedWith: (Profile | undefined)[] = [];
    chat.subscribe((state) => {
      if (state.profileEdit === 'saved') savedWith.push(state.profiles[ALICE.id]);
    });
    await resolveOp('updateProfile', { kind: 'ok', value: EDITED });
    expect(savedWith).toEqual([shown(EDITED)]);
    expect(chat.getState()).toMatchObject({
      screen: 'chat',
      me: ALICE.id,
      profileEdit: 'saved',
      profileEditError: null,
      savingProfile: false,
      pending: false,
    });
    expect(transport.streams).toHaveLength(1);
    expect(transport.lastStream().closed).toBe(false);
  });

  it('応答より先に、後の変更が届いていた場合は、保存したことを示し、新しい方のプロフィールを残す(PF-12)', async () => {
    await openProfileEdit();
    chat.updateProfile('alice_new', 'アリス1');
    transport.lastStream().onProfile(LATER);
    await resolveOp('updateProfile', { kind: 'ok', value: EDITED });
    expect(chat.getState().profileEdit).toBe('saved');
    expect(chat.getState().profiles[ALICE.id]).toEqual(shown(LATER));
  });

  it('正しくない項目を、すべて示し、入力し直せる(PF-03)', async () => {
    await openProfileEdit();
    chat.updateProfile('a', '');
    await resolveOp('updateProfile', {
      kind: 'rejected',
      reason: 'input_invalid',
      fields: ['handle', 'displayName'],
    });
    expect(chat.getState()).toMatchObject({
      profileEdit: 'input',
      profileEditError: 'input_invalid',
      invalidProfileFields: ['handle', 'displayName'],
      invalidFields: [],
      savingProfile: false,
      pending: false,
    });
    expect(chat.getState().profiles[ALICE.id]).toEqual(shown(ALICE));

    chat.updateProfile('alice_new', 'アリス1');
    expect(chat.getState()).toMatchObject({ profileEditError: null, invalidProfileFields: [], pending: true });
  });

  it.each(['handle_taken', 'rate_limited'] as const)(
    '拒否(%s)を、編集の欄の理由として示し、入力し直せる。ほかの欄には、示さない(PF-04、PF-05)',
    async (reason) => {
      await openProfileEdit();
      chat.updateProfile('bob_02', 'アリス1');
      await resolveOp('updateProfile', { kind: 'rejected', reason });
      expect(chat.getState()).toMatchObject({
        profileEdit: 'input',
        profileEditError: reason,
        invalidProfileFields: [],
        secretChangeError: null,
        contactChangeError: null,
        formError: null,
        savingProfile: false,
        pending: false,
      });
      expect(chat.getState().profiles[ALICE.id]).toEqual(shown(ALICE));
      chat.updateProfile('alice_new', 'アリス1');
      expect(chat.getState()).toMatchObject({ profileEditError: null, pending: true });
    },
  );

  it.each(UNAVAILABLE)('処理の失敗と、応答を得られない場合($kind)は、操作できなかったことを示す(PF-19)', async (result) => {
    await openProfileEdit();
    chat.updateProfile('alice_new', 'アリス1');
    await resolveOp('updateProfile', result);
    expect(chat.getState()).toMatchObject({
      screen: 'chat',
      profileEdit: 'input',
      profileEditError: 'unavailable',
      savingProfile: false,
      pending: false,
    });
  });

  it('10秒のうちに、結果が届かない場合は、操作できなかったことを示し、要求を取り消す(PF-19)', async () => {
    await openProfileEdit();
    chat.updateProfile('alice_new', 'アリス1');
    const call = transport.lastOp('updateProfile');
    await vi.advanceTimersByTimeAsync(WAIT_MS - 1);
    expect(chat.getState()).toMatchObject({ profileEditError: null, savingProfile: true });
    await vi.advanceTimersByTimeAsync(1);
    expect(chat.getState()).toMatchObject({
      profileEdit: 'input',
      profileEditError: 'unavailable',
      savingProfile: false,
      pending: false,
    });
    expect(call.signal.aborted).toBe(true);
  });

  it('欄を閉じると、表示を消す。開き直すと、入力を求める', async () => {
    await openProfileEdit();
    chat.updateProfile('a', 'アリス1');
    await resolveOp('updateProfile', { kind: 'rejected', reason: 'input_invalid', fields: ['handle'] });
    chat.closeProfileEdit();
    expect(chat.getState()).toMatchObject({ profileEdit: 'closed', profileEditError: null, invalidProfileFields: [] });
    chat.openProfileEdit();
    chat.updateProfile('alice_new', 'アリス1');
    await resolveOp('updateProfile', { kind: 'ok', value: EDITED });
    chat.closeProfileEdit();
    chat.openProfileEdit();
    expect(chat.getState()).toMatchObject({ profileEdit: 'input', profileEditError: null });
  });

  it('完了を待つ間は、欄を閉じず、重ねて求めず、ほかの画面の操作を、行わない', async () => {
    await openProfileEdit();
    chat.openSecretChange();
    chat.openContactChange();
    chat.updateProfile('alice_new', 'アリス1');
    const count = transport.ops.length;
    chat.closeProfileEdit();
    chat.updateProfile('alice_new', 'アリス1');
    chat.changeSecret('correct-horse', 'battery-staple');
    chat.requestContactChange('correct-horse', 'new@example.com', 'ja');
    chat.logout();
    chat.findPartner('carol_03');
    expect(transport.ops).toHaveLength(count);
    expect(chat.getState()).toMatchObject({ profileEdit: 'input', savingProfile: true });
  });

  it('完了を待つ間に、一覧から会話を開いても、待ちは続き、編集の結果を示す', async () => {
    await openProfileEdit();
    chat.updateProfile('alice_new', 'アリス1');
    chat.openFromList(BOB.id);
    expect(chat.getState()).toMatchObject({ partner: BOB.id, pending: true, savingProfile: true });
    await resolveOp('updateProfile', { kind: 'ok', value: EDITED });
    expect(chat.getState()).toMatchObject({ partner: BOB.id, profileEdit: 'saved', pending: false });
    expect(chat.getState().profiles[ALICE.id]).toEqual(shown(EDITED));
  });

  it('ほかのタブでの変更が届いても、編集の欄の状態と、示している理由は、変わらない(PF-09)', async () => {
    await openProfileEdit();
    chat.updateProfile('bob_02', 'アリス1');
    await resolveOp('updateProfile', { kind: 'rejected', reason: 'handle_taken' });
    transport.lastStream().onProfile(LATER);
    expect(chat.getState().profiles[ALICE.id]).toEqual(shown(LATER));
    expect(chat.getState()).toMatchObject({ profileEdit: 'input', profileEditError: 'handle_taken' });
  });

  it('session_invalid で拒否されると、ログインの画面に替え、欄の状態も消す(RL-38)', async () => {
    await openProfileEdit();
    chat.updateProfile('alice_new', 'アリス1');
    await resolveOp('updateProfile', { kind: 'rejected', reason: 'session_invalid' });
    expectLoggedOut(chat.getState());
    expect(transport.forgotten).toBe(1);
  });
});
