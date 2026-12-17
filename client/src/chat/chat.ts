// 状態と手順。1つのタブの状態を持ち、利用者の操作と、通信の結果に応じて、状態を進める。
// Svelte と、ブラウザの通信の機能に依らない。ui/ と api/ を、import しない(ADR-0004)。

import type {
  ChatState,
  Conversation,
  FormError,
  Language,
  Message,
  Outgoing,
  Profile,
  RejectReason,
  Result,
  Transport,
} from './types';

// 本文の長さの上限(符号位置の数)。端末が持つ、検証の写しは、これだけである。正は、サーバーである。
export const MAX_BODY_LENGTH = 4000;

// 操作の完了を待つ時間(仕様「値」)。
export const WAIT_MS = 10_000;

// 案内の行き先の、場所の断片の、先頭。続く部分が、確認のための資格である。
export const REGISTER_FRAGMENT = '#register=';

// ログイン状態がない、または、無効な操作の拒否の符号。
const SESSION_INVALID = 'session_invalid';

const KNOWN_REASONS: readonly RejectReason[] = [
  'body_empty',
  'body_too_long',
  'body_invalid_char',
  'partner_is_self',
  'partner_not_found',
];

export type ChatDeps = {
  transport: Transport;
  // 送信の識別子を作る関数。起動のときに、ブラウザの標準の機能を渡す。
  newSendId: () => string;
};

type Listener = (state: ChatState) => void;

// 会話についての状態の、空の値。
const noConversation = {
  partner: null,
  history: 'none',
  older: 'unknown',
  messages: [],
  outgoing: [],
  inputError: null,
} satisfies Partial<ChatState>;

// 会話の一覧についての状態の、空の値。
const noList = {
  conversations: [],
  conversationList: 'none',
  moreConversations: 'none',
} satisfies Partial<ChatState>;

const initialState: ChatState = {
  screen: 'starting',
  startFailed: false,
  me: null,
  pending: false,
  formError: null,
  invalidFields: [],
  requestAccepted: false,
  registration: 'input',
  loggingOut: false,
  ...noList,
  ...noConversation,
};

export class Chat {
  private state: ChatState = initialState;
  private readonly listeners = new Set<Listener>();

  // 起動のときに受け取った、場所の断片。起動を、やり直すときに使う。
  private fragment = '';
  // 場所の断片から読んだ、確認のための資格。状態には、含めない(画面に示さないため)。
  private credential = '';
  // 画面の操作を始めるたびと、画面を替えるたびに、進める。前の操作の結果を、捨てるためである。
  private op = 0;
  // 相手を替えるたびと、ログイン状態を失うたびに、進める。替える前の要求の結果を、捨てるためである。
  private epoch = 0;
  private closeStream: (() => void) | null = null;
  // 開いている配信の接続の、目印。閉じた接続から届いたものを、見分ける。
  private streamToken: object | null = null;
  // 送信の識別子ごとの、送信を求めた回数。送り直す前の要求の、失敗の結果を、捨てるためである。
  private readonly attempts = new Map<string, number>();
  // ログイン状態が替わるたびに、進める。替わる前の、一覧の取得の結果を、捨てるためである。会話を替えても、進めない。
  private session = 0;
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
    return this.state;
  }

  // 状態が変わるたびに、新しい値を知らせる。戻り値は、知らせを止める関数。
  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  // 起動。fragment は、開いた場所の断片である。省くと、前に受け取った断片で、やり直す。
  //
  // 断片が、案内の行き先のものである場合は、資格を確かめ、登録の入力の画面を示す。ログイン状態は、確かめない。
  // そのほかの場合は、現在のログイン状態を取得し、あればチャットを、なければログインの画面を示す。
  start(fragment: string = this.fragment): void {
    this.fragment = fragment;
    this.update({ screen: 'starting', startFailed: false });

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
    if (this.state.screen !== 'login') return;
    this.switchScreen('registration-request');
  }

  // 登録の申し込みの画面から、ログインの画面へ戻る。
  showLogin(): void {
    if (this.state.screen !== 'registration-request') return;
    this.switchScreen('login');
  }

  // 登録を申し込む。応答は、連絡先が登録済みかどうかに依らない。
  // language は、操作した時点の表示言語である。状態には、持たない。
  requestRegistration(contact: string, language: Language): void {
    if (this.state.screen !== 'registration-request' || this.state.pending) return;
    this.update({ requestAccepted: false });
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
    const { screen, registration, pending } = this.state;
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
    if (this.state.screen !== 'login' || this.state.pending) return;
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
    if (this.state.screen !== 'chat' || this.state.pending) return;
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
    this.update({ loggingOut: true });
  }

  // 相手を特定して、会話を開く。同じ相手を特定し直すと、会話を開き直す。
  findPartner(handle: string): void {
    if (this.state.screen !== 'chat' || this.state.pending) return;
    this.run(
      (signal) => this.deps.transport.findPartner(handle, signal),
      (result) => {
        if (result.kind === 'ok') {
          this.update({ pending: false });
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
    if (this.state.screen !== 'chat' || this.state.loggingOut) return;
    const conversation = this.state.conversations.find((c) => c.partner.id === partnerId);
    if (!conversation) return;
    // 待っている画面の操作(相手の特定)の結果を、捨てる。
    this.op++;
    this.update({ pending: false, formError: null, invalidFields: [] });
    this.openConversation(conversation.partner);
  }

  // 一覧の最初の取得を、やり直す。取得できなかった場合にだけ、行う。
  retryConversations(): void {
    if (this.state.screen !== 'chat' || this.state.conversationList !== 'failed') return;
    this.fetchHead(true);
  }

  // 一覧の続きを、取得する。続きが求められる場合と、取得できなかった場合にだけ、行う。重ねては、取得しない。
  loadMoreConversations(): void {
    const { screen, moreConversations } = this.state;
    if (screen !== 'chat' || (moreConversations !== 'available' && moreConversations !== 'failed')) return;
    const session = this.session;
    this.update({ moreConversations: 'loading' });
    this.fetchWithin(
      (signal) => this.deps.transport.listConversations(this.moreAfter, signal),
      (result) => {
        // ログイン状態が替わった後に届いた結果は、捨てる。会話を替えても、捨てない。
        if (this.session !== session) return;
        if (isSessionInvalid(result)) {
          this.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          this.update({ moreConversations: 'failed' });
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
    const { partner, older } = this.state;
    if (!partner || (older !== 'available' && older !== 'failed')) return;
    const epoch = this.epoch;
    this.update({ older: 'loading' });
    this.fetchWithin(
      (signal) => this.deps.transport.readHistory(partner.id, this.olderBefore, signal),
      (result) => {
        // 会話を開き直した後(同じ会話を含む)と、ログイン状態を失った後に届いた結果は、捨てる(CL-15)。
        if (this.epoch !== epoch) return;
        if (isSessionInvalid(result)) {
          this.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          this.update({ older: 'failed' });
          return;
        }
        this.olderBefore = result.value.next;
        for (const message of result.value.items) this.merge(message);
        this.update({ older: result.value.next === null ? 'none' : 'available' });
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
    this.update({ pending: true, formError: null, invalidFields: [] });

    const controller = new AbortController();
    const finish = (result: Result<T>) => {
      clearTimeout(timer);
      if (this.op !== op) return;
      // 同じ操作の、後から届いた結果(待ちが尽きた後の応答)を、捨てる。
      this.op++;
      const patch = done(result);
      if (patch !== null) this.update({ pending: false, ...patch });
    };
    const timer = setTimeout(() => {
      finish({ kind: 'unreachable' });
      controller.abort();
    }, WAIT_MS);
    void call(controller.signal).then(finish);
  }

  private switchScreen(screen: 'login' | 'registration-request'): void {
    this.op++;
    this.update({ screen, pending: false, formError: null, invalidFields: [], requestAccepted: false });
  }

  // チャットの画面に替え、配信の接続を開き、続けて、会話の一覧を、先頭から取得する。
  // 配信の接続が、受け付けられるのを、待たない。
  private enterChat(me: Profile): void {
    this.closeStream?.();
    this.epoch++;
    this.resetList();
    this.attempts.clear();
    this.update({
      screen: 'chat',
      me,
      pending: false,
      loggingOut: false,
      formError: null,
      invalidFields: [],
      ...noList,
      ...noConversation,
    });

    const token = {};
    this.streamToken = token;
    this.closeStream = this.deps.transport.openStream(
      (message) => {
        // 閉じた接続から届いたメッセージは、捨てる。
        if (this.streamToken !== token) return;
        this.merge(message);
        this.mergeIntoList(message);
      },
      () => {
        if (this.streamToken !== token) return;
        this.sessionLost();
      },
    );
    this.fetchHead(true);
  }

  // 一覧についての、状態に含めない値を、消す。前の取得の結果を、捨てるようにする。
  private resetList(): void {
    this.session++;
    this.moreAfter = null;
    this.headFetching = false;
    this.arrivedDuringHead = new Set();
    this.arrived.clear();
  }

  // 会話の一覧を、先頭から取得する。initial は、最初の取得(やり直しを含む)であり、そのほかは、取得し直しである(ADR-0020)。
  //
  // 取得し直しでは、続きの有無と、起点を、変えず、失敗を示さない。
  // 取得の間に、一覧にない相手から届き、その相手が、結果にもない場合に限り、終わった後に、もう一度取得し直す。
  // 取得を始める前に届いた相手が、結果にない場合は、取得し直さない(サーバーの時計が戻った場合に、繰り返さないため)。
  private fetchHead(initial: boolean): void {
    const session = this.session;
    this.headFetching = true;
    this.arrivedDuringHead = new Set();
    if (initial) this.update({ conversationList: 'loading', moreConversations: 'none' });
    this.fetchWithin(
      (signal) => this.deps.transport.listConversations(null, signal),
      (result) => {
        if (this.session !== session) return;
        this.headFetching = false;
        if (isSessionInvalid(result)) {
          this.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          if (initial) this.update({ conversationList: 'failed' });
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

  // 加える取得(一覧の、先頭からの取得と、続きの取得、遡る取得)を、行う。
  // 10秒のうちに、結果が届かない場合は、取得できなかったものとし、要求を取り消す。待ちが尽きた後の結果は、捨てる。
  private fetchWithin<T>(call: (signal: AbortSignal) => Promise<Result<T>>, done: (result: Result<T>) => void): void {
    const controller = new AbortController();
    let finished = false;
    const timer = setTimeout(() => {
      finished = true;
      controller.abort();
      done({ kind: 'unreachable' });
    }, WAIT_MS);
    void call(controller.signal).then((result) => {
      if (finished) return;
      finished = true;
      clearTimeout(timer);
      done(result);
    });
  }

  private inList(partnerId: string): boolean {
    return this.state.conversations.some((c) => c.partner.id === partnerId);
  }

  // 取得の結果を、一覧に合わせる。相手ごとに、位置の大きい方を採り、並べ直す。結果の届く順には、依らない。
  // 一覧にない相手から届いて、覚えていたメッセージは、その相手が加わるときに、当てる。
  private mergeConversations(incoming: Conversation[], patch: Partial<ChatState>): void {
    const byPartner = new Map(this.state.conversations.map((c) => [c.partner.id, c]));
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
    this.update({ conversations: [...byPartner.values()].sort(compareConversations), ...patch });
  }

  // 届いたメッセージ(配信と、送信の完了の応答)を、一覧に合わせる。開いている会話のものに、限らない。
  //
  // 一覧にある相手であれば、位置の大きい方を採り、並べ直す。
  // 一覧にない相手であれば、覚えておき、先頭から取得し直す。開いている会話の相手でも、同じである。
  // 最初の取得が、取得できなかった間は、取得し直さない。利用者がやり直せば、結果に含まれる。
  private mergeIntoList(message: Message): void {
    if (this.state.screen !== 'chat') return;
    const id = message.partnerId;
    const current = this.state.conversations.find((c) => c.partner.id === id);
    if (current) {
      if (message.position <= current.lastPosition) return;
      const updated = { ...current, lastPosition: message.position, lastSentAt: message.sentAt };
      this.update({
        conversations: this.state.conversations.map((c) => (c === current ? updated : c)).sort(compareConversations),
      });
      return;
    }
    const known = this.arrived.get(id);
    if (!known || message.position > known.position) this.arrived.set(id, message);
    if (this.headFetching) {
      this.arrivedDuringHead.add(id);
      return;
    }
    if (this.state.conversationList === 'loaded') this.fetchHead(false);
  }

  // ログイン状態を失ったとき(ログアウト、操作の拒否、配信の知らせ。RL-18、RL-38)。
  //
  // 配信の接続を閉じ、見分ける値と、会話の一覧と、会話についての状態を、すべて消して、ログインの画面に替える。
  // この後に届いた、前の要求の結果は、捨てる。
  private sessionLost(): void {
    this.closeStream?.();
    this.closeStream = null;
    this.streamToken = null;
    this.deps.transport.forgetSession();

    this.op++;
    this.epoch++;
    this.resetList();
    this.attempts.clear();
    this.update({
      screen: 'login',
      me: null,
      pending: false,
      loggingOut: false,
      formError: null,
      invalidFields: [],
      requestAccepted: false,
      ...noList,
      ...noConversation,
    });
  }

  // 会話を開く。履歴を取得する。
  private openConversation(partner: Profile): void {
    this.epoch++;
    const epoch = this.epoch;
    this.attempts.clear();
    this.olderBefore = null;
    this.update({ partner, history: 'loading', older: 'unknown', messages: [], outgoing: [], inputError: null });

    const controller = new AbortController();
    // 10秒のうちに、結果が届かない場合は、取得できなかったことを示し、要求を取り消す(WS-38)。
    const timer = setTimeout(() => {
      if (this.epoch !== epoch || this.state.history !== 'loading') return;
      this.update({ history: 'failed' });
      controller.abort();
    }, WAIT_MS);

    void this.deps.transport.readHistory(partner.id, null, controller.signal).then((result) => {
      clearTimeout(timer);
      // 替える前の要求の結果は、捨てる。
      if (this.epoch !== epoch) return;
      if (isSessionInvalid(result)) {
        this.sessionLost();
        return;
      }
      // 待ちが尽きた後の結果は、捨てる。
      if (this.state.history !== 'loading') return;
      if (result.kind !== 'ok') {
        this.update({ history: 'failed' });
        return;
      }
      for (const message of result.value.items) this.merge(message);
      this.olderBefore = result.value.next;
      this.update({ history: 'loaded', older: result.value.next === null ? 'none' : 'available' });
    });
  }

  // 入力欄の内容が変わったときに、送る前に示した理由を消す。
  inputChanged(): void {
    if (this.state.inputError !== null) this.update({ inputError: null });
  }

  // 送信する。受け付けた場合(入力欄を、空にしてよい場合)に、true を返す。
  send(body: string): boolean {
    if (!this.state.me || !this.state.partner) return false;

    // 長さは、サーバーと同じく、改行を揃えた後の、符号位置の数で数える。
    if (countCodePoints(body.replace(/\r\n?/g, '\n')) > MAX_BODY_LENGTH) {
      this.update({ inputError: 'body_too_long' });
      return false;
    }

    const sendId = this.deps.newSendId();
    this.update({
      inputError: null,
      outgoing: [...this.state.outgoing, { sendId, body, status: 'sending' }],
    });
    this.dispatch(sendId, body);
    return true;
  }

  // 送り直す。同じ送信の識別子、同じ本文のまま、送信を求め直す(WS-D2)。
  retry(sendId: string): void {
    const target = this.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status !== 'failed') return;
    this.replaceOutgoing(sendId, { sendId, body: target.body, status: 'sending' });
    this.dispatch(sendId, target.body);
  }

  // 送信できなかったメッセージと、拒否されたメッセージの表示を消す。
  dismiss(sendId: string): void {
    const target = this.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status === 'sending') return;
    this.attempts.delete(sendId);
    this.update({ outgoing: this.state.outgoing.filter((o) => o.sendId !== sendId) });
  }

  private dispatch(sendId: string, body: string): void {
    const { me, partner } = this.state;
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
        if (!this.state.outgoing.some((o) => o.sendId === sendId)) return;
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
    const target = this.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status !== 'sending') return;
    this.replaceOutgoing(sendId, { sendId, body: target.body, status: 'failed' });
  }

  // 開いている会話に、メッセージを合わせる(完了の応答、履歴、配信に、共通の手順)。
  // 一覧への反映は、別の手順(mergeIntoList)で行う。
  private merge(message: Message): void {
    const partner = this.state.partner;
    // 開いている会話のものでないメッセージは、開いている会話には、加えない。
    if (!partner || message.partnerId !== partner.id) return;

    let messages = this.state.messages;
    // 同じ位置のメッセージが、既にある場合は、加えない。ない場合は、位置の昇順の位置に加える。届いた順には、依らない(WS-12)。
    if (!messages.some((m) => m.position === message.position)) {
      const index = messages.findIndex((m) => m.position > message.position);
      messages =
        index === -1
          ? [...messages, message]
          : [...messages.slice(0, index), message, ...messages.slice(index)];
    }
    // 同じ送信の識別子の、完了を待っている送信は、取り除く(完了)。
    // 完了の応答と、同じメッセージの配信は、どちらが先に届いても、1つのメッセージになる(WS-11)。
    let outgoing = this.state.outgoing;
    if (message.sendId !== undefined && outgoing.some((o) => o.sendId === message.sendId)) {
      outgoing = outgoing.filter((o) => o.sendId !== message.sendId);
      this.attempts.delete(message.sendId);
    }
    if (messages !== this.state.messages || outgoing !== this.state.outgoing) {
      this.update({ messages, outgoing });
    }
  }

  private removeOutgoing(sendId: string): void {
    this.attempts.delete(sendId);
    if (this.state.outgoing.some((o) => o.sendId === sendId)) {
      this.update({ outgoing: this.state.outgoing.filter((o) => o.sendId !== sendId) });
    }
  }

  private replaceOutgoing(sendId: string, next: Outgoing): void {
    this.update({ outgoing: this.state.outgoing.map((o) => (o.sendId === sendId ? next : o)) });
  }

  private bodyOf(sendId: string): string {
    return this.state.outgoing.find((o) => o.sendId === sendId)?.body ?? '';
  }

  private update(patch: Partial<ChatState>): void {
    this.state = { ...this.state, ...patch };
    for (const listener of this.listeners) listener(this.state);
  }
}

// 一覧の並び(ADR-0019)。最後のメッセージの送信の日時、相手のIDの順に、文字列のまま比べ、どちらも、大きい方を先とする。
// サーバーの問い合わせと、同じ規則である。変える場合は、両方を直す。
function compareConversations(a: Conversation, b: Conversation): number {
  if (a.lastSentAt !== b.lastSentAt) return a.lastSentAt > b.lastSentAt ? -1 : 1;
  if (a.partner.id !== b.partner.id) return a.partner.id > b.partner.id ? -1 : 1;
  return 0;
}

function isSessionInvalid(result: Result<unknown>): boolean {
  return result.kind === 'rejected' && result.reason === SESSION_INVALID;
}

// 完了しなかった操作の結果を、画面が示す理由に直す。
// その操作が示す理由(known)のほかの拒否と、処理の失敗、応答を得られなかった場合は、操作できなかったこととする。
function toFormError(result: Result<unknown>, known: readonly FormError[]): FormError {
  if (result.kind === 'rejected' && (known as readonly string[]).includes(result.reason)) {
    return result.reason as FormError;
  }
  return 'unavailable';
}

function toRejectReason(code: string): RejectReason {
  return (KNOWN_REASONS as readonly string[]).includes(code) ? (code as RejectReason) : 'other';
}

// Unicode の符号位置の数を数える。
export function countCodePoints(text: string): number {
  return Array.from(text).length;
}
