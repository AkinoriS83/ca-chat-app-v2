// 状態と手順。1つのタブの状態を持ち、利用者の操作と、通信の結果に応じて、状態を進める。
// Svelte と、ブラウザの通信の機能に依らない。ui/ と api/ を、import しない(ADR-0004)。

import type { Attempt, Sync } from './attempt';
import type {
  ChatState,
  Conversation,
  FormError,
  Language,
  Message,
  Outgoing,
  Page,
  Profile,
  RejectReason,
  Result,
  Transport,
} from './types';
import { fetchWithin, isSessionInvalid, WAIT_MS } from './request';
import { noConversation, noList, Store } from './store';

export { WAIT_MS };

// 本文の長さの上限(符号位置の数)。端末が持つ、検証の写しは、これだけである。正は、サーバーである。
export const MAX_BODY_LENGTH = 4000;

// 配信の接続から、合図も、メッセージも受け取らない場合に、切れたものとして扱うまでの時間。
// 30秒(仕様「値」)より短く、サーバーが合図を送る間隔(10秒)の2倍より長い。間隔を変える場合は、両方を見直す。
export const ALIVE_WAIT_MS = 25_000;

// 再接続を試みるまでの待ち(RC-D2)。失敗が続いた回数の位置の値を使い、尽きた後は、最後の値を使う。
export const RETRY_DELAYS_MS: readonly number[] = [1_000, 2_000, 4_000, 8_000, 16_000, 30_000];

// 案内の行き先の、場所の断片の、先頭。続く部分が、確認のための資格である。
export const REGISTER_FRAGMENT = '#register=';

const KNOWN_REASONS: readonly RejectReason[] = [
  'body_empty',
  'body_too_long',
  'body_invalid_char',
  'partner_is_self',
  'partner_not_found',
  'rate_limited',
];

export type ChatDeps = {
  transport: Transport;
  // 送信の識別子を作る関数。起動のときに、ブラウザの標準の機能を渡す。
  newSendId: () => string;
};

type Timer = ReturnType<typeof setTimeout> | undefined;

// 再接続の、1回の試み。閉じた接続と、終えた試みから届いたものを、見分ける目印でもある。
type Trial = {
  connected: boolean; // 配信の接続が成り立った
  syncing: number; // 結果を待っている、合わせるための取得の数
};

export class Chat {
  private readonly store = new Store();

  // 起動のときに受け取った、場所の断片。起動を、やり直すときに使う。
  private fragment = '';
  // 場所の断片から読んだ、確認のための資格。状態には、含めない(画面に示さないため)。
  private credential = '';
  // 画面の操作を始めるたびと、画面を替えるたびに、進める。前の操作の結果を、捨てるためである。
  private op = 0;
  // 相手を替えるたびと、ログイン状態を失うたびに、進める。替える前の要求の結果を、捨てるためである。
  private epoch = 0;
  private closeStream: (() => void) | null = null;
  // 今の試み。試みていない間(次の試みを待っている、止めた)は、null である。
  private trial: Trial | null = null;
  // 続けて失敗した試みの数。復帰すると、0 に戻す。
  private failures = 0;
  // 接続が成り立つまでの待ち、受け取らない時間の待ち、次の試みまでの待ち。
  private connectTimer: Timer;
  private aliveTimer: Timer;
  private retryTimer: Timer;
  // 引き受けている、合わせるための、一覧の取得。引き受けていなければ、null である。
  private listSync: Sync | null = null;
  // 合わせるための、一覧の取得を求めてから、置き換えるまでの間に届いたメッセージ。相手ごとに、位置の最も大きいもの。
  private arrivedDuringSync = new Map<string, Message>();
  // 引き受けている、合わせるための、会話を開く取得。引き受けていなければ、null である。
  private conversationSync: Sync | null = null;
  // 会話を開く取得と、合わせるための取得を求めるたびに、進める。それより前に求めた、会話を開く取得の結果を、捨てるためである。
  private headGen = 0;
  // 置き換えるたびに、進める。それより前に求めた、遡る取得の結果を、捨てるためである。
  private olderGen = 0;
  // 開いている会話で、取得した範囲(会話を開く取得と、遡る取得の結果)の、最も古い位置。
  // 会話を開く取得が、まだ成功していない場合は、null である。結果が、メッセージがないことを示した場合は、1 とする。
  // 取得した範囲より古いメッセージを加えないための判定に使う。位置で判定すれば、遡る起点の中身を、端末が解釈せずに済む。
  private oldestFetched: number | null = null;
  // 接続が成り立たなかった試みの後の、ログイン状態を知るための取得を、待っている。重ねては、求めない。
  private probing = false;
  // 送信の識別子ごとの、送信を求めた回数。送り直す前の要求の、失敗の結果を、捨てるためである。
  private readonly attempts = new Map<string, number>();
  // ログイン状態が替わるたびに、進める。替わる前の、ログイン状態を知るための取得の結果を、捨てるためである。
  private session = 0;
  // ログイン状態が替わるたびと、合わせるための一覧の取得を求めた時点と、その結果で置き換えた時点で、進める。
  // それより前に求めた、一覧の取得(最初の取得、取得し直し、続き)の結果を、捨てるためである。会話を替えても、進めない。
  private listGen = 0;
  // 一覧の続きの取得を求めた時点の listGen。
  private moreGen = -1;
  // 一覧の続きを求める起点と、より古いメッセージを求める起点。状態には、含めない(画面に示さないため)。
  private moreAfter: string | null = null;
  private olderBefore: string | null = null;
  // 先頭からの取得(最初の取得と、取得し直し)を、待っている。重ねては、取得しない。
  private headFetching = false;
  // 先頭からの取得の間に、一覧にない相手から届いた、相手のID。
  private arrivedDuringHead = new Set<string>();
  // 一覧にない相手から届いた、最も大きい位置のメッセージ。その相手が、どの取得の結果で一覧に加わっても、当てる。
  private readonly arrived = new Map<string, Message>();

  constructor(private readonly deps: ChatDeps) {}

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
          this.openConversation(result.value);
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
    this.openConversation(conversation.partner);
  }

  // 一覧の最初の取得を、やり直す。取得できなかった場合にだけ、行う。
  retryConversations(): void {
    if (this.store.state.screen !== 'chat' || this.store.state.conversationList !== 'failed') return;
    this.fetchHead(true);
  }

  // 一覧の続きを、取得する。続きが求められる場合と、取得できなかった場合にだけ、行う。重ねては、取得しない。
  loadMoreConversations(): void {
    const { screen, moreConversations } = this.store.state;
    if (screen !== 'chat' || (moreConversations !== 'available' && moreConversations !== 'failed')) return;
    const gen = this.listGen;
    this.moreGen = gen;
    this.store.update({ moreConversations: 'loading' });
    fetchWithin(
      (signal) => this.deps.transport.listConversations(this.moreAfter, signal),
      (result) => {
        // ログイン状態が替わった後と、合わせるための取得を求めた後に届いた結果は、捨てる。会話を替えても、捨てない。
        // 置き換える前の起点の続きを当てると、起点が、古いものに替わるためである(RC-07)。
        if (this.listGen !== gen) return;
        if (isSessionInvalid(result)) {
          this.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          this.store.update({ moreConversations: 'failed' });
          return;
        }
        this.moreAfter = result.value.next;
        this.mergeConversations(result.value.items, {
          moreConversations: result.value.next === null ? 'none' : 'available',
        });
      },
    );
  }

  // より古いメッセージへ遡る。遡れる場合と、取得できなかった場合にだけ、行う。重ねては、取得しない。
  loadOlder(): void {
    const { partner, older } = this.store.state;
    if (!partner || (older !== 'available' && older !== 'failed')) return;
    const epoch = this.epoch;
    const olderGen = this.olderGen;
    this.store.update({ older: 'loading' });
    fetchWithin(
      (signal) => this.deps.transport.readHistory(partner.id, this.olderBefore, signal),
      (result) => {
        // 会話を開き直した後(同じ会話を含む)と、ログイン状態を失った後に届いた結果は、捨てる(CL-15)。
        // 復帰で置き換えた後に届いた結果も、捨てる。取り除いた範囲より古いメッセージが戻り、起点が、古いものに替わって、
        // 間のメッセージが示されなくなるためである(RC-05)。
        if (this.epoch !== epoch || this.olderGen !== olderGen) return;
        if (isSessionInvalid(result)) {
          this.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          this.store.update({ older: 'failed' });
          return;
        }
        this.olderBefore = result.value.next;
        const oldest = oldestPosition(result.value.items);
        if (oldest !== null && this.oldestFetched !== null && oldest < this.oldestFetched) this.oldestFetched = oldest;
        for (const message of result.value.items) this.merge(message);
        this.store.update({ older: result.value.next === null ? 'none' : 'available' });
      },
    );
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
    this.resetConnection();
    this.resetConversation();
    this.resetList();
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
    this.startAttempt();
    this.fetchHead(true);
  }

  // 再接続の1回の試みを始める(RC-D2)。チャットの画面に替えたときの、最初の接続も、試みとして扱う。
  // 接続を開き、成り立つのを、10秒まで待つ。成り立つと、受け取らない時間の待ちを始め、合わせるための取得を求める。
  private startAttempt(): void {
    this.retryTimer = undefined;
    const trial: Trial = { connected: false, syncing: 0 };
    this.trial = trial;
    const current = () => this.trial === trial;
    this.connectTimer = setTimeout(() => {
      if (current()) this.attemptFailed();
    }, WAIT_MS);
    this.closeStream = this.deps.transport.openStream({
      onOpen: () => {
        if (!current() || trial.connected) return;
        clearTimeout(this.connectTimer);
        trial.connected = true;
        this.restartAliveWait();
        const attempt = this.attemptOf(trial);
        // 知らせの間は、自分も加わっておく。加わり終える前に、合わせ終えたことにしないためである。
        const joining = attempt.join();
        this.syncList(attempt);
        this.syncConversation(attempt);
        joining.done();
      },
      onAlive: () => {
        if (current() && trial.connected) this.restartAliveWait();
      },
      onMessage: (message) => {
        // 閉じた接続から届いたメッセージは、捨てる。合わせ終える前でも、届いたものは、今の通りに合わせる(RC-18)。
        if (!current()) return;
        if (trial.connected) this.restartAliveWait();
        this.merge(message);
        this.mergeIntoList(message);
      },
      onInvalidated: () => {
        if (current()) this.sessionLost();
      },
      onClose: () => {
        if (current()) this.attemptFailed();
      },
    });
  }

  // 受け取らない時間の待ちを、始め直す。尽きると、閉じられた場合と、同じに扱う(RC-D1)。
  private restartAliveWait(): void {
    clearTimeout(this.aliveTimer);
    const trial = this.trial;
    this.aliveTimer = setTimeout(() => {
      if (this.trial === trial) this.attemptFailed();
    }, ALIVE_WAIT_MS);
  }

  // 配信の接続を閉じ、試みの待ちを、すべてやめる。この後に、閉じた接続から届いたものは、捨てる。
  private stopStream(): void {
    clearTimeout(this.connectTimer);
    clearTimeout(this.aliveTimer);
    clearTimeout(this.retryTimer);
    this.connectTimer = this.aliveTimer = this.retryTimer = undefined;
    this.closeStream?.();
    this.closeStream = null;
    this.trial = null;
  }

  // 配信の接続を閉じ、試みと、その待ちを、すべてやめて、接続についての、状態に含めない値を、消す。
  // 前の、ログイン状態を知るための取得の結果を、捨てるようにする。
  private resetConnection(): void {
    this.stopStream();
    this.failures = 0;
    this.session++;
    this.probing = false;
  }

  // 成り立った試みを、合わせるための取得に渡す形にする。約束は、attempt.ts にある。
  private attemptOf(trial: Trial): Attempt {
    return {
      join: () => {
        trial.syncing++;
        return {
          // 終えた試み(失敗した、止めた)への結果は、捨てる。
          done: () => {
            if (this.trial !== trial) return;
            trial.syncing--;
            if (trial.syncing === 0) this.synced();
          },
          fail: () => {
            if (this.trial === trial) this.attemptFailed();
          },
        };
      },
    };
  }

  // 接続が切れた、または、試みが失敗した(閉じられた。10秒のうちに成り立たない。受け取らない時間の待ちが尽きた。
  // 合わせるための取得が失敗した)。示していた内容は、変えない(RC-01)。
  //
  // 接続を閉じ、合わせるための取得を、やめさせ、切断を示して、次の試みを待つ。待ちは、失敗した時点から数える。
  // 復帰している状態で切れた場合と、最初の接続が成り立たない場合は、続けて失敗した数が0であり、1秒後に試みる。
  private attemptFailed(): void {
    const wasConnected = this.trial?.connected ?? false;
    this.stopStream();
    this.abandonListSync();
    this.abandonConversationSync();
    if (this.store.state.connection !== 'lost') this.store.update({ connection: 'lost' });
    const delay = RETRY_DELAYS_MS[Math.min(this.failures, RETRY_DELAYS_MS.length - 1)];
    this.failures++;
    this.retryTimer = setTimeout(() => this.startAttempt(), delay);
    if (!wasConnected) this.probeSession();
  }

  // 合わせ終えた(加わった、合わせるための取得が、すべて終わった)。続けて失敗した数を、0 に戻し、切断を示していれば、
  // 復帰を示す。それより前には、表示を変えない(RC-18)。
  private synced(): void {
    this.failures = 0;
    if (this.store.state.connection === 'lost') this.store.update({ connection: 'restored' });
  }

  // 接続が成り立たなかった試みの後に、一覧を、先頭から1度取得して、ログイン状態が無効であるかを知る。
  //
  // 結果は、画面に示さない。示すと、切断を示している間、試みのたびに、一覧を置き換え、続きとして示していた会話を、
  // 繰り返し外すためである。ログイン状態が無効であるとして拒否された場合だけ、ログイン状態を失ったものとして扱う。
  // ほかの結果は、成功を含めて、捨て、試みの成否と、次の試みの時点を、変えない。次の試みと重なっても、扱いは、変えない。
  private probeSession(): void {
    if (this.probing) return;
    this.probing = true;
    const session = this.session;
    fetchWithin(
      (signal) => this.deps.transport.listConversations(null, signal),
      (result) => {
        if (this.session !== session) return;
        this.probing = false;
        if (isSessionInvalid(result)) this.sessionLost();
      },
    );
  }

  // 合わせるための、一覧の取得を求める(RC-D3)。結果で、一覧、続きの有無、起点を、置き換える。
  //
  // 求めた時点で、待っている、ほかの一覧の取得(最初の取得、取得し直し、続き)の結果を捨てる。
  // 取得できなかったことを示している一覧は、待っている表示に替える。
  private syncList(attempt: Attempt): void {
    const sync = attempt.join();
    this.listSync = sync;
    this.listGen++;
    // 先頭からの取得を待っている間と同じく、一覧にない相手から届いても、取得し直さない。置き換えた後に、当て直す。
    this.headFetching = true;
    this.arrivedDuringHead = new Set();
    this.arrivedDuringSync = new Map();
    if (this.store.state.conversationList === 'failed') this.store.update({ conversationList: 'loading' });
    fetchWithin(
      (signal) => this.deps.transport.listConversations(null, signal),
      (result) => {
        // 手放した取得(試みが失敗した、ログイン状態が替わった)の結果は、捨てる。
        if (this.listSync !== sync) return;
        if (isSessionInvalid(result)) {
          this.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          // 片付けは、試みが失敗したことの知らせを受けて、行う(abandonListSync)。
          sync.fail();
          return;
        }
        this.replaceList(result.value);
        sync.done();
      },
    );
  }

  // 合わせるための、一覧の取得の結果で、置き換える。
  //
  // 置き換えた時点でも、待っている、ほかの一覧の取得の結果を捨てる。前の起点の続きが混ざると、起点が、古いものに替わる。
  // 求めてから置き換えるまでの間に届いたメッセージは、届いたときと同じ手順で、当て直す。結果にない会話は、一覧から外れ、
  // そこに届いたメッセージは、一覧にない相手から届いた場合の、取得し直しになり、欠けない。
  private replaceList(result: Page<Conversation>): void {
    this.listGen++;
    this.listSync = null;
    this.headFetching = false;
    this.arrivedDuringHead = new Set();
    this.moreAfter = result.next;
    this.mergeConversations(
      result.items,
      { conversationList: 'loaded', moreConversations: result.next === null ? 'none' : 'available' },
      [],
    );
    const replay = [...this.arrivedDuringSync.values()];
    this.arrivedDuringSync = new Map();
    let missing = false;
    for (const message of replay) {
      if (this.inList(message.partnerId)) {
        this.mergeIntoList(message);
        continue;
      }
      const known = this.arrived.get(message.partnerId);
      if (!known || message.position > known.position) this.arrived.set(message.partnerId, message);
      missing = true;
    }
    if (missing) this.fetchHead(false);
  }

  // 合わせるための、一覧の取得を、やめる(試みが失敗した)。手放して、結果を捨てる。
  // 求めた時点で結果を捨てた、一覧の最初の取得と、続きの取得は、取得できなかったことを示す。
  private abandonListSync(): void {
    if (!this.listSync) return;
    this.listSync = null;
    this.headFetching = false;
    this.arrivedDuringSync = new Map();
    const patch: Partial<ChatState> = {};
    if (this.store.state.conversationList === 'loading') patch.conversationList = 'failed';
    if (this.store.state.moreConversations === 'loading' && this.moreGen !== this.listGen) {
      patch.moreConversations = 'failed';
    }
    this.store.update(patch);
  }

  // 一覧についての、状態に含めない値を、消す。前の取得の結果を、捨てるようにする。
  private resetList(): void {
    this.listGen++;
    this.moreAfter = null;
    this.headFetching = false;
    this.arrivedDuringHead = new Set();
    this.arrived.clear();
    this.listSync = null;
    this.arrivedDuringSync = new Map();
  }

  // 会話の一覧を、先頭から取得する。initial は、最初の取得(やり直しを含む)であり、そのほかは、取得し直しである(ADR-0020)。
  //
  // 取得し直しでは、続きの有無と、起点を、変えず、失敗を示さない。
  // 取得の間に、一覧にない相手から届き、その相手が、結果にもない場合に限り、終わった後に、もう一度取得し直す。
  // 取得を始める前に届いた相手が、結果にない場合は、取得し直さない(サーバーの時計が戻った場合に、繰り返さないため)。
  private fetchHead(initial: boolean): void {
    const gen = this.listGen;
    this.headFetching = true;
    this.arrivedDuringHead = new Set();
    if (initial) this.store.update({ conversationList: 'loading', moreConversations: 'none' });
    fetchWithin(
      (signal) => this.deps.transport.listConversations(null, signal),
      (result) => {
        if (this.listGen !== gen) return;
        this.headFetching = false;
        if (isSessionInvalid(result)) {
          this.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          if (initial) this.store.update({ conversationList: 'failed' });
          return;
        }
        if (initial) this.moreAfter = result.value.next;
        this.mergeConversations(
          result.value.items,
          initial
            ? { conversationList: 'loaded', moreConversations: result.value.next === null ? 'none' : 'available' }
            : {},
        );
        const missing = [...this.arrivedDuringHead].some((id) => !this.inList(id));
        if (missing) this.fetchHead(false);
      },
    );
  }

  private inList(partnerId: string): boolean {
    return this.store.state.conversations.some((c) => c.partner.id === partnerId);
  }

  // 取得の結果を、一覧に合わせる。相手ごとに、位置の大きい方を採り、並べ直す。結果の届く順には、依らない。
  // 一覧にない相手から届いて、覚えていたメッセージは、その相手が加わるときに、当てる。
  // base は、合わせる先の一覧であり、置き換える場合は、空である。
  private mergeConversations(
    incoming: Conversation[],
    patch: Partial<ChatState>,
    base: Conversation[] = this.store.state.conversations,
  ): void {
    const byPartner = new Map(base.map((c) => [c.partner.id, c]));
    for (const conversation of incoming) {
      let next = conversation;
      const pending = this.arrived.get(conversation.partner.id);
      if (pending) {
        this.arrived.delete(conversation.partner.id);
        if (pending.position > next.lastPosition) {
          next = { ...next, lastPosition: pending.position, lastSentAt: pending.sentAt };
        }
      }
      const current = byPartner.get(conversation.partner.id);
      if (!current || next.lastPosition > current.lastPosition) byPartner.set(conversation.partner.id, next);
    }
    this.store.update({ conversations: [...byPartner.values()].sort(compareConversations), ...patch });
  }

  // 届いたメッセージ(配信と、送信の完了の応答)を、一覧に合わせる。開いている会話のものに、限らない。
  //
  // 一覧にある相手であれば、位置の大きい方を採り、並べ直す。
  // 一覧にない相手であれば、覚えておき、先頭から取得し直す。開いている会話の相手でも、同じである。
  // 最初の取得が、取得できなかった間は、取得し直さない。利用者がやり直せば、結果に含まれる。
  private mergeIntoList(message: Message): void {
    if (this.store.state.screen !== 'chat') return;
    const id = message.partnerId;
    if (this.listSync) {
      const during = this.arrivedDuringSync.get(id);
      if (!during || message.position > during.position) this.arrivedDuringSync.set(id, message);
    }
    const current = this.store.state.conversations.find((c) => c.partner.id === id);
    if (current) {
      if (message.position <= current.lastPosition) return;
      const updated = { ...current, lastPosition: message.position, lastSentAt: message.sentAt };
      this.store.update({
        conversations: this.store.state.conversations.map((c) => (c === current ? updated : c)).sort(compareConversations),
      });
      return;
    }
    const known = this.arrived.get(id);
    if (!known || message.position > known.position) this.arrived.set(id, message);
    if (this.headFetching) {
      this.arrivedDuringHead.add(id);
      return;
    }
    if (this.store.state.conversationList === 'loaded') this.fetchHead(false);
  }

  // ログイン状態を失ったとき(ログアウト、操作の拒否、配信の知らせ。RL-18、RL-38)。
  //
  // 配信の接続を閉じ、再接続の試みと、その待ちを、すべてやめる(RC-08)。
  // 見分ける値と、会話の一覧と、会話についての状態を、すべて消して、ログインの画面に替える。
  // この後に届いた、前の要求の結果は、捨てる。
  private sessionLost(): void {
    this.resetConnection();
    this.deps.transport.forgetSession();

    this.op++;
    this.resetConversation();
    this.resetList();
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

  // 会話を開く。履歴を取得する。
  //
  // 合わせるための、会話を開く取得を引き受けていた場合は、結果を待たずに、終えたことにして手放し、求め直さない。開き直した
  // 取得は、接続が成り立った後に求めたものであり、配信との間に、欠けを生じない。試みは、残りの取得だけで、合わせ終える。
  // 開き直した取得の成否を、試みの成否に含めると、利用者の操作の失敗で、接続を閉じることになる。
  private openConversation(partner: Profile): void {
    this.epoch++;
    this.attempts.clear();
    this.olderBefore = null;
    this.oldestFetched = null;
    const epoch = this.epoch;
    this.store.update({ partner, history: 'loading', older: 'unknown', messages: [], outgoing: [], inputError: null });
    const gen = this.fetchHeadOfConversation(partner, (result) => {
      // 替える前の要求の結果と、合わせるための取得を求めた後に届いた結果は、捨てる。
      if (this.epoch !== epoch || this.headGen !== gen) return;
      if (isSessionInvalid(result)) {
        this.sessionLost();
        return;
      }
      // 10秒のうちに、結果が届かない場合も、取得できなかったことを示す(WS-38)。
      if (result.kind !== 'ok') {
        this.store.update({ history: 'failed' });
        return;
      }
      this.applyHead(result.value);
    });
    const sync = this.conversationSync;
    if (sync) {
      this.conversationSync = null;
      sync.done();
    }
  }

  // 開いている会話についての、状態に含めない値を、消す。前の要求の結果を、捨てるようにする。
  private resetConversation(): void {
    this.epoch++;
    this.attempts.clear();
    this.conversationSync = null;
  }

  // 合わせるための、会話を開く取得を求める(RC-D3)。開いている会話がある場合にだけ、求める。
  //
  // 求めた時点で、待っている、会話を開く取得の結果を捨てる。接続が成り立つ前に求めた結果を、後から当てると、
  // 古い内容が、新しい内容に重なりうるためである。取得できなかったことを示している会話は、待っている表示に替える。
  private syncConversation(attempt: Attempt): void {
    const partner = this.store.state.partner;
    if (!partner) return;
    const sync = attempt.join();
    this.conversationSync = sync;
    if (this.store.state.history === 'failed') this.store.update({ history: 'loading' });
    this.fetchHeadOfConversation(partner, (result) => {
      // 手放した取得(試みが失敗した、会話を開き直した、ログイン状態が替わった)の結果は、捨てる。
      if (this.conversationSync !== sync) return;
      if (isSessionInvalid(result)) {
        this.sessionLost();
        return;
      }
      if (result.kind !== 'ok') {
        // 片付けは、試みが失敗したことの知らせを受けて、行う(abandonConversationSync)。
        sync.fail();
        return;
      }
      this.conversationSync = null;
      this.applyHead(result.value);
      sync.done();
    });
  }

  // 合わせるための、会話を開く取得を、やめる(試みが失敗した)。手放して、結果を捨てる。
  // 求めた時点で結果を捨てた、会話を開く取得を待っていた会話は、取得できなかったことを示す。
  private abandonConversationSync(): void {
    if (!this.conversationSync) return;
    this.conversationSync = null;
    if (this.store.state.history === 'loading') this.store.update({ history: 'failed' });
  }

  // 会話を開く取得(起点なし)を求める。戻り値は、求めた時点の目印であり、結果を当てる前に、今のものと比べる。
  private fetchHeadOfConversation(partner: Profile, done: (result: Result<Page<Message>>) => void): number {
    this.headGen++;
    const gen = this.headGen;
    fetchWithin((signal) => this.deps.transport.readHistory(partner.id, null, signal), done);
    return gen;
  }

  // 会話を開く取得の結果を、開いている会話に当てる。会話を開いたときと、合わせるときに、共通の手順である。
  //
  // 会話を開く取得が、まだ成功していない場合と、結果の最も古い位置が、基準の次の位置より後ろにある場合
  // (前に示していたものとの間に、取得していないメッセージがある)は、置き換える。結果より古い位置のメッセージを取り除き、
  // 遡るための起点と、遡れるかどうかを、結果のものにする。そのほかの場合は、加える。起点と、遡る操作の状態は、変えない。
  private applyHead(result: Page<Message>): void {
    const oldest = oldestPosition(result.items);
    const replace =
      this.store.state.history !== 'loaded' ||
      (oldest !== null && oldest > contiguousEnd(this.store.state.messages, this.oldestFetched ?? 1) + 1);
    if (!replace) {
      for (const message of result.items) this.merge(message);
      return;
    }
    this.olderGen++;
    this.olderBefore = result.next;
    this.oldestFetched = oldest ?? 1;
    if (oldest !== null) this.store.update({ messages: this.store.state.messages.filter((m) => m.position >= oldest) });
    for (const message of result.items) this.merge(message);
    this.store.update({ history: 'loaded', older: result.next === null ? 'none' : 'available' });
  }

  // 入力欄の内容が変わったときに、送る前に示した理由を消す。
  inputChanged(): void {
    if (this.store.state.inputError !== null) this.store.update({ inputError: null });
  }

  // 送信する。受け付けた場合(入力欄を、空にしてよい場合)に、true を返す。
  send(body: string): boolean {
    if (!this.store.state.me || !this.store.state.partner) return false;

    // 長さは、サーバーと同じく、改行を揃えた後の、符号位置の数で数える。
    if (countCodePoints(body.replace(/\r\n?/g, '\n')) > MAX_BODY_LENGTH) {
      this.store.update({ inputError: 'body_too_long' });
      return false;
    }

    const sendId = this.deps.newSendId();
    this.store.update({
      inputError: null,
      outgoing: [...this.store.state.outgoing, { sendId, body, status: 'sending' }],
    });
    this.dispatch(sendId, body);
    return true;
  }

  // 送り直す。同じ送信の識別子、同じ本文のまま、送信を求め直す(WS-D2)。
  // 送り直せるのは、送信できなかった送信と、上限を超えて拒否された送信である。ほかの拒否(本文、相手)は、
  // 同じ内容を送り直しても通らないが、上限は、時間を置けば通る。時間を置いて、自動で送り直すことは、しない(RC-D4)。
  retry(sendId: string): void {
    const target = this.store.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || !canRetry(target)) return;
    this.replaceOutgoing(sendId, { sendId, body: target.body, status: 'sending' });
    this.dispatch(sendId, target.body);
  }

  // 送信できなかったメッセージと、拒否されたメッセージの表示を消す。
  dismiss(sendId: string): void {
    const target = this.store.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status === 'sending') return;
    this.attempts.delete(sendId);
    this.store.update({ outgoing: this.store.state.outgoing.filter((o) => o.sendId !== sendId) });
  }

  private dispatch(sendId: string, body: string): void {
    const { me, partner } = this.store.state;
    if (!me || !partner) return;
    const epoch = this.epoch;
    const attempt = (this.attempts.get(sendId) ?? 0) + 1;
    this.attempts.set(sendId, attempt);
    const isCurrentAttempt = () => this.epoch === epoch && this.attempts.get(sendId) === attempt;

    // 10秒のうちに、結果が届かない場合は、送信できなかったことを示す。要求は、取り消さない(WS-10)。
    const timer = setTimeout(() => {
      if (isCurrentAttempt()) this.markFailed(sendId);
    }, WAIT_MS);

    void this.deps.transport.sendMessage(partner.id, sendId, body).then((result) => {
      clearTimeout(timer);
      // 相手を替えた後と、ログイン状態を失った後に届いた結果は、捨てる。
      if (this.epoch !== epoch) return;
      if (isSessionInvalid(result)) {
        this.sessionLost();
        return;
      }
      this.applySendResult(sendId, result, isCurrentAttempt());
    });
  }

  private applySendResult(sendId: string, result: Result<Message>, currentAttempt: boolean): void {
    switch (result.kind) {
      case 'ok':
        // 完了。送信できなかったことを示した後に届いた場合も、完了として扱う。
        this.merge(result.value);
        this.removeOutgoing(sendId);
        this.mergeIntoList(result.value);
        return;
      case 'rejected':
        if (!this.store.state.outgoing.some((o) => o.sendId === sendId)) return;
        this.replaceOutgoing(sendId, {
          sendId,
          body: this.bodyOf(sendId),
          status: 'rejected',
          reason: toRejectReason(result.reason),
        });
        return;
      case 'failed':
      case 'unreachable':
        // 処理の失敗の応答と、応答を得られなかった場合は、10秒を待たずに示す(WS-10)。
        // 送り直す前の要求の失敗は、送り直した要求の結果を、待つ。
        if (currentAttempt) this.markFailed(sendId);
        return;
    }
  }

  private markFailed(sendId: string): void {
    const target = this.store.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status !== 'sending') return;
    this.replaceOutgoing(sendId, { sendId, body: target.body, status: 'failed' });
  }

  // 開いている会話に、メッセージを合わせる(完了の応答、履歴、配信に、共通の手順)。
  // 一覧への反映は、別の手順(mergeIntoList)で行う。
  private merge(message: Message): void {
    const partner = this.store.state.partner;
    // 開いている会話のものでないメッセージは、開いている会話には、加えない。
    if (!partner || message.partnerId !== partner.id) return;

    let messages = this.store.state.messages;
    // 同じ位置のメッセージが、既にある場合は、加えない。ない場合は、位置の昇順の位置に加える。届いた順には、依らない(WS-12)。
    // 取得した範囲より古い位置のメッセージ(復帰で置き換えた後に、完了した送信など)は、加えない。加えると、間が欠けて見える。
    // 遡ると、会話の順序の位置に示される。完了を待っている表示は、取り除く。
    const beforeFetched = this.oldestFetched !== null && message.position < this.oldestFetched;
    if (!beforeFetched && !messages.some((m) => m.position === message.position)) {
      const index = messages.findIndex((m) => m.position > message.position);
      messages =
        index === -1
          ? [...messages, message]
          : [...messages.slice(0, index), message, ...messages.slice(index)];
    }
    // 同じ送信の識別子の、完了を待っている送信は、取り除く(完了)。
    // 完了の応答と、同じメッセージの配信は、どちらが先に届いても、1つのメッセージになる(WS-11)。
    let outgoing = this.store.state.outgoing;
    if (message.sendId !== undefined && outgoing.some((o) => o.sendId === message.sendId)) {
      outgoing = outgoing.filter((o) => o.sendId !== message.sendId);
      this.attempts.delete(message.sendId);
    }
    if (messages !== this.store.state.messages || outgoing !== this.store.state.outgoing) {
      this.store.update({ messages, outgoing });
    }
  }

  private removeOutgoing(sendId: string): void {
    this.attempts.delete(sendId);
    if (this.store.state.outgoing.some((o) => o.sendId === sendId)) {
      this.store.update({ outgoing: this.store.state.outgoing.filter((o) => o.sendId !== sendId) });
    }
  }

  private replaceOutgoing(sendId: string, next: Outgoing): void {
    this.store.update({ outgoing: this.store.state.outgoing.map((o) => (o.sendId === sendId ? next : o)) });
  }

  private bodyOf(sendId: string): string {
    return this.store.state.outgoing.find((o) => o.sendId === sendId)?.body ?? '';
  }
}

// 一覧の並び(ADR-0019)。最後のメッセージの送信の日時、相手のIDの順に、文字列のまま比べ、どちらも、大きい方を先とする。
// サーバーの問い合わせと、同じ規則である。変える場合は、両方を直す。
function compareConversations(a: Conversation, b: Conversation): number {
  if (a.lastSentAt !== b.lastSentAt) return a.lastSentAt > b.lastSentAt ? -1 : 1;
  if (a.partner.id !== b.partner.id) return a.partner.id > b.partner.id ? -1 : 1;
  return 0;
}

// 完了しなかった操作の結果を、画面が示す理由に直す。
// その操作が示す理由(known)のほかの拒否と、処理の失敗、応答を得られなかった場合は、操作できなかったこととする。
function toFormError(result: Result<unknown>, known: readonly FormError[]): FormError {
  if (result.kind === 'rejected' && (known as readonly string[]).includes(result.reason)) {
    return result.reason as FormError;
  }
  return 'unavailable';
}

// 送り直せる送信か。
function canRetry(o: Outgoing): boolean {
  return o.status === 'failed' || (o.status === 'rejected' && o.reason === 'rate_limited');
}

function toRejectReason(code: string): RejectReason {
  return (KNOWN_REASONS as readonly string[]).includes(code) ? (code as RejectReason) : 'other';
}

// Unicode の符号位置の数を数える。
export function countCodePoints(text: string): number {
  return Array.from(text).length;
}

// メッセージの、最も古い位置。ない場合は、null である。
function oldestPosition(messages: Message[]): number | null {
  return messages.length === 0 ? null : Math.min(...messages.map((m) => m.position));
}

// 基準(RC-D3)。from から、示しているメッセージの位置が、欠けなく続いている範囲の、末尾の位置を返す。
// from のメッセージを示していなければ、from の前の位置を返す。messages は、位置の昇順である。
//
// 数え始めるのは、取得した範囲の、最も古い位置である。配信で届いたメッセージと、切断を示している間に完了した送信は、
// 離れた位置に加わりうるため、数え始める位置にしない。示している最新の位置を基準にすると、間のメッセージを、
// 取得済みと取り違える。
function contiguousEnd(messages: Message[], from: number): number {
  let end = from - 1;
  for (const m of messages) {
    if (m.position < from) continue;
    if (m.position !== end + 1) break;
    end = m.position;
  }
  return end;
}
