// 状態と手順。1つのタブの状態を持ち、利用者の操作と、通信の結果に応じて、状態を進める。
// Svelte と、ブラウザの通信の機能に依らない。ui/ と api/ を、import しない(ADR-0004)。

import type {
  ChatState,
  FormError,
  Language,
  Profile,
  Result,
  Transport,
} from './types';
import { Connection } from './connection';
import { OpenConversation } from './conversation';
import { ConversationList } from './list';
import { isSessionInvalid, WAIT_MS } from './request';
import { noConversation, noList, Store } from './store';

export { ALIVE_WAIT_MS, RETRY_DELAYS_MS } from './connection';
export { MAX_BODY_LENGTH } from './conversation';
export { WAIT_MS };

// 案内の行き先の、場所の断片の、先頭。続く部分が、確認のための資格である。
export const REGISTER_FRAGMENT = '#register=';

export type ChatDeps = {
  transport: Transport;
  // 送信の識別子を作る関数。起動のときに、ブラウザの標準の機能を渡す。
  newSendId: () => string;
};

export class Chat {
  private readonly store = new Store();
  private readonly connection: Connection;
  private readonly list: ConversationList;
  private readonly conversation: OpenConversation;

  // 起動のときに受け取った、場所の断片。起動を、やり直すときに使う。
  private fragment = '';
  // 場所の断片から読んだ、確認のための資格。状態には、含めない(画面に示さないため)。
  private credential = '';
  // 画面の操作を始めるたびと、画面を替えるたびに、進める。前の操作の結果を、捨てるためである。
  private op = 0;

  constructor(private readonly deps: ChatDeps) {
    this.list = new ConversationList(this.store, deps.transport, { sessionLost: () => this.sessionLost() });
    this.conversation = new OpenConversation(this.store, deps.transport, {
      // 送信が完了した。一覧に当てる。
      sent: (message) => this.list.merge(message),
      sessionLost: () => this.sessionLost(),
      newSendId: deps.newSendId,
    });
    this.connection = new Connection(this.store, deps.transport, {
      // 接続が成り立った。一覧、会話の順に、試みを渡す。
      established: (attempt) => {
        this.list.sync(attempt);
        this.conversation.sync(attempt);
      },
      // 試みが失敗した。一覧、会話の順に、合わせるための取得を、やめさせる。
      failed: () => {
        this.list.abandonSync();
        this.conversation.abandonSync();
      },
      // メッセージが届いた。開いている会話に当て、続けて、一覧に当てる。
      arrived: (message) => {
        this.conversation.merge(message);
        this.list.merge(message);
      },
      sessionLost: () => this.sessionLost(),
    });
  }

  getState(): ChatState {
    return this.store.state;
  }

  // 状態が変わるたびに、新しい値を知らせる。戻り値は、知らせを止める関数。
  subscribe(listener: (state: ChatState) => void): () => void {
    return this.store.subscribe(listener);
  }

  // 起動。fragment は、開いた場所の断片である。省くと、前に受け取った断片で、やり直す。
  //
  // 断片が、案内の行き先のものである場合は、資格を確かめ、登録の入力の画面を示す。ログイン状態は、確かめない。
  // そのほかの場合は、現在のログイン状態を取得し、あればチャットを、なければログインの画面を示す。
  start(fragment: string = this.fragment): void {
    this.fragment = fragment;
    this.store.update({ screen: 'starting', startFailed: false });

    if (fragment.startsWith(REGISTER_FRAGMENT)) {
      this.credential = fragment.slice(REGISTER_FRAGMENT.length);
      this.run(
        (signal) => this.deps.transport.checkRegistration(this.credential, signal),
        (result) => {
          if (result.kind === 'ok') return { screen: 'registration-form', registration: 'input' };
          if (result.kind === 'rejected') return { screen: 'registration-form', registration: 'invalid' };
          return { startFailed: true };
        },
      );
      return;
    }

    this.run(
      (signal) => this.deps.transport.currentSession(signal),
      (result) => {
        if (result.kind !== 'ok') return { startFailed: true };
        if (result.value === null) return { screen: 'login' };
        this.enterChat(result.value);
        return null;
      },
    );
  }

  // ログインの画面から、登録の申し込みの画面へ進む。
  showRegistrationRequest(): void {
    if (this.store.state.screen !== 'login') return;
    this.switchScreen('registration-request');
  }

  // 登録の申し込みの画面から、ログインの画面へ戻る。
  showLogin(): void {
    if (this.store.state.screen !== 'registration-request') return;
    this.switchScreen('login');
  }

  // 登録を申し込む。応答は、連絡先が登録済みかどうかに依らない。
  // language は、操作した時点の表示言語である。状態には、持たない。
  requestRegistration(contact: string, language: Language): void {
    if (this.store.state.screen !== 'registration-request' || this.store.state.pending) return;
    this.store.update({ requestAccepted: false });
    this.run(
      (signal) => this.deps.transport.requestRegistration(contact, language, signal),
      (result) =>
        result.kind === 'ok'
          ? { requestAccepted: true }
          : { formError: toFormError(result, ['contact_invalid', 'rate_limited']) },
    );
  }

  // 登録を完了する。ログイン状態は、与えられない。訪問者は、続けて、ログインする。
  completeRegistration(handle: string, displayName: string, secret: string): void {
    const { screen, registration, pending } = this.store.state;
    if (screen !== 'registration-form' || registration !== 'input' || pending) return;
    this.run(
      (signal) =>
        this.deps.transport.completeRegistration(this.credential, handle, displayName, secret, signal),
      (result) => {
        if (result.kind === 'ok') return { registration: 'completed' };
        // 資格が無効な場合は、入力を、求め直さない。
        if (result.kind === 'rejected' && result.reason === 'registration_invalid') {
          return { registration: 'invalid' };
        }
        const formError = toFormError(result, ['input_invalid', 'handle_taken', 'rate_limited']);
        const invalidFields =
          formError === 'input_invalid' && result.kind === 'rejected' ? (result.fields ?? []) : [];
        return { formError, invalidFields };
      },
    );
  }

  // ログインする。成功すると、チャットの画面に替え、配信の接続を開く。会話は、開いていない。
  login(contact: string, secret: string): void {
    if (this.store.state.screen !== 'login' || this.store.state.pending) return;
    this.run(
      (signal) => this.deps.transport.login(contact, secret, signal),
      (result) => {
        if (result.kind !== 'ok') return { formError: toFormError(result, ['login_failed', 'rate_limited']) };
        this.enterChat(result.value);
        return null;
      },
    );
  }

  // ログアウトする。
  logout(): void {
    if (this.store.state.screen !== 'chat' || this.store.state.pending) return;
    this.run(
      (signal) => this.deps.transport.logout(signal),
      (result) => {
        // ログイン状態が、既に無効であった場合も、ログアウトした場合と、同じ扱いにする。
        if (result.kind === 'ok' || isSessionInvalid(result)) {
          this.sessionLost();
          return null;
        }
        return { formError: 'unavailable', loggingOut: false };
      },
    );
    this.store.update({ loggingOut: true });
  }

  // 相手を特定して、会話を開く。同じ相手を特定し直すと、会話を開き直す。
  findPartner(handle: string): void {
    if (this.store.state.screen !== 'chat' || this.store.state.pending) return;
    this.run(
      (signal) => this.deps.transport.findPartner(handle, signal),
      (result) => {
        if (result.kind === 'ok') {
          this.store.update({ pending: false });
          this.conversation.open(result.value);
          return null;
        }
        if (isSessionInvalid(result)) {
          this.sessionLost();
          return null;
        }
        return { formError: toFormError(result, ['partner_not_found', 'partner_is_self', 'rate_limited']) };
      },
    );
  }

  retryConversations(): void {
    this.list.retry();
  }

  loadMoreConversations(): void {
    this.list.loadMore();
  }

  loadOlder(): void {
    this.conversation.loadOlder();
  }

  inputChanged(): void {
    this.conversation.inputChanged();
  }

  send(body: string): boolean {
    return this.conversation.send(body);
  }

  retry(sendId: string): void {
    this.conversation.retry(sendId);
  }

  dismiss(sendId: string): void {
    this.conversation.dismiss(sendId);
  }

  // 一覧から、会話を開く。一覧が持つプロフィールを相手として、相手の特定の成功と、同じ手順で開く(相手の特定を、呼ばない)。
  //
  // 相手の特定の完了を待つ間も、開ける。待ちを終え、後から届いた特定の結果は、捨てる。特定の失敗の表示は、消す。
  // ログアウトの完了を待つ間は、開けない(仕様「会話の一覧を見る」5)。
  openFromList(partnerId: string): void {
    if (this.store.state.screen !== 'chat' || this.store.state.loggingOut) return;
    const conversation = this.store.state.conversations.find((c) => c.partner.id === partnerId);
    if (!conversation) return;
    // 待っている画面の操作(相手の特定)の結果を、捨てる。
    this.op++;
    this.store.update({ pending: false, formError: null, invalidFields: [] });
    this.conversation.open(conversation.partner);
  }

  // 画面の操作を、1つ行う。10秒のうちに、結果が届かない場合は、応答を得られなかったものとして扱い、要求を取り消す。
  // done は、結果から、状態に加える変更を返す。状態を、自分で進めた場合は、null を返す。
  // 後の操作を始めた後と、画面を替えた後に届いた結果は、捨てる。
  private run<T>(
    call: (signal: AbortSignal) => Promise<Result<T>>,
    done: (result: Result<T>) => Partial<ChatState> | null,
  ): void {
    this.op++;
    const op = this.op;
    this.store.update({ pending: true, formError: null, invalidFields: [] });

    const controller = new AbortController();
    const finish = (result: Result<T>) => {
      clearTimeout(timer);
      if (this.op !== op) return;
      // 同じ操作の、後から届いた結果(待ちが尽きた後の応答)を、捨てる。
      this.op++;
      const patch = done(result);
      if (patch !== null) this.store.update({ pending: false, ...patch });
    };
    const timer = setTimeout(() => {
      finish({ kind: 'unreachable' });
      controller.abort();
    }, WAIT_MS);
    void call(controller.signal).then(finish);
  }

  private switchScreen(screen: 'login' | 'registration-request'): void {
    this.op++;
    this.store.update({ screen, pending: false, formError: null, invalidFields: [], requestAccepted: false });
  }

  // チャットの画面に替え、配信の接続を開き、続けて、会話の一覧を、先頭から取得する。
  // 配信の接続が成り立つのを、待たない。接続が成り立たない場合にも、一覧を示すためである。
  // 接続が成り立つと、この取得の結果を捨てて、合わせるための取得を求める(成り立つ前に求めた結果を、後から当てると、
  // 古い内容が、新しい内容に重なりうる)。
  private enterChat(me: Profile): void {
    this.connection.reset();
    this.conversation.reset();
    this.list.reset();
    this.store.update({
      screen: 'chat',
      me,
      pending: false,
      loggingOut: false,
      formError: null,
      invalidFields: [],
      ...noList,
      ...noConversation,
      connection: 'none',
    });
    this.connection.startAttempt();
    this.list.fetchFirst();
  }

  // ログイン状態を失ったとき(ログアウト、操作の拒否、配信の知らせ。RL-18、RL-38)。
  //
  // 配信の接続を閉じ、再接続の試みと、その待ちを、すべてやめる(RC-08)。
  // 見分ける値と、会話の一覧と、会話についての状態を、すべて消して、ログインの画面に替える。
  // この後に届いた、前の要求の結果は、捨てる。
  private sessionLost(): void {
    this.connection.reset();
    this.deps.transport.forgetSession();

    this.op++;
    this.conversation.reset();
    this.list.reset();
    this.store.update({
      screen: 'login',
      me: null,
      pending: false,
      loggingOut: false,
      formError: null,
      invalidFields: [],
      requestAccepted: false,
      ...noList,
      ...noConversation,
      connection: 'none',
    });
  }
}

// 完了しなかった操作の結果を、画面が示す理由に直す。
// その操作が示す理由(known)のほかの拒否と、処理の失敗、応答を得られなかった場合は、操作できなかったこととする。
function toFormError(result: Result<unknown>, known: readonly FormError[]): FormError {
  if (result.kind === 'rejected' && (known as readonly string[]).includes(result.reason)) {
    return result.reason as FormError;
  }
  return 'unavailable';
}

