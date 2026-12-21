// 画面の操作。起動、登録の申し込みと完了、ログイン、ログアウト、相手の特定を行い、画面と、操作の待ちと、完了しなかった理由を持つ。
// 状態と手順の、ほかの部分のファイルを、import しない。またがる出来事は、窓口(chat.ts)が配る。

import { isSessionInvalid, WAIT_MS } from './request';
import type { StoreFor } from './store';
import type { ChatState, FormError, Language, Profile, Result, Transport } from './types';

// 案内の行き先の、場所の断片の、先頭。続く部分が、確認のための資格である。
const REGISTER_FRAGMENT = '#register=';

// 画面の操作が書ける、状態の項目。
type Own =
  | 'screen'
  | 'startFailed'
  | 'pending'
  | 'formError'
  | 'invalidFields'
  | 'requestAccepted'
  | 'registration'
  | 'loggingOut';
type Patch = Partial<Pick<ChatState, Own>>;

// 窓口から受け取る関数。
export type OperationEvents = {
  // チャットの画面に替える(起動で、ログイン状態があった。ログインに成功した)。
  enterChat: (me: Profile) => void;
  // 相手を特定した。
  partnerFound: (partner: Profile) => void;
  // ログイン状態を失った。
  sessionLost: () => void;
};

export class Operations {
  // 起動のときに受け取った、場所の断片。起動を、やり直すときに使う。
  private fragment = '';
  // 場所の断片から読んだ、確認のための資格。状態には、含めない(画面に示さないため)。
  private credential = '';
  // 画面の操作を始めるたびと、画面を替えるたびに、進める。前の操作の結果を、捨てるためである。
  private op = 0;

  constructor(
    private readonly store: StoreFor<Own>,
    private readonly transport: Transport,
    private readonly events: OperationEvents,
  ) {}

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
        (signal) => this.transport.checkRegistration(this.credential, signal),
        (result) => {
          if (result.kind === 'ok') return { screen: 'registration-form', registration: 'input' };
          if (result.kind === 'rejected') return { screen: 'registration-form', registration: 'invalid' };
          return { startFailed: true };
        },
      );
      return;
    }

    this.run(
      (signal) => this.transport.currentSession(signal),
      (result) => {
        if (result.kind !== 'ok') return { startFailed: true };
        if (result.value === null) return { screen: 'login' };
        this.events.enterChat(result.value);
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
      (signal) => this.transport.requestRegistration(contact, language, signal),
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
        this.transport.completeRegistration(this.credential, handle, displayName, secret, signal),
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
      (signal) => this.transport.login(contact, secret, signal),
      (result) => {
        if (result.kind !== 'ok') return { formError: toFormError(result, ['login_failed', 'rate_limited']) };
        this.events.enterChat(result.value);
        return null;
      },
    );
  }

  // ログアウトする。
  logout(): void {
    if (this.store.state.screen !== 'chat' || this.store.state.pending) return;
    this.run(
      (signal) => this.transport.logout(signal),
      (result) => {
        // ログイン状態が、既に無効であった場合も、ログアウトした場合と、同じ扱いにする。
        if (result.kind === 'ok' || isSessionInvalid(result)) {
          this.events.sessionLost();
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
      (signal) => this.transport.findPartner(handle, signal),
      (result) => {
        if (result.kind === 'ok') {
          this.store.update({ pending: false });
          this.events.partnerFound(result.value);
          return null;
        }
        if (isSessionInvalid(result)) {
          this.events.sessionLost();
          return null;
        }
        return { formError: toFormError(result, ['partner_not_found', 'partner_is_self', 'rate_limited']) };
      },
    );
  }

  // 待っている画面の操作の結果を、捨てる(ログイン状態を失った)。状態は、変えない。
  discard(): void {
    this.op++;
  }

  // 待っている画面の操作(相手の特定)の結果を、捨て、待ちと、失敗の表示を消す(一覧から、会話を開いた)。
  cancel(): void {
    this.op++;
    this.store.update({ pending: false, formError: null, invalidFields: [] });
  }

  // 画面の操作を、1つ行う。10秒のうちに、結果が届かない場合は、応答を得られなかったものとして扱い、要求を取り消す。
  // done は、結果から、状態に加える変更を返す。状態を、自分で進めた場合は、null を返す。
  // 後の操作を始めた後と、画面を替えた後に届いた結果は、捨てる。
  private run<T>(
    call: (signal: AbortSignal) => Promise<Result<T>>,
    done: (result: Result<T>) => Patch | null,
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
}

// 完了しなかった操作の結果を、画面が示す理由に直す。
// その操作が示す理由(known)のほかの拒否と、処理の失敗、応答を得られなかった場合は、操作できなかったこととする。
function toFormError(result: Result<unknown>, known: readonly FormError[]): FormError {
  if (result.kind === 'rejected' && (known as readonly string[]).includes(result.reason)) {
    return result.reason as FormError;
  }
  return 'unavailable';
}
