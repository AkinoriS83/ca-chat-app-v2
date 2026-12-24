// 画面の操作。起動、登録と再設定の申し込みと完了、ログイン、ログアウト、秘密の変更、
// 連絡先の変更の求めと確認、プロフィールの編集、相手の特定を行い、
// 画面と、操作の待ちと、完了しなかった理由を持つ。
// 状態と手順の、ほかの部分のファイルを、import しない。またがる出来事は、窓口(chat.ts)が配る。

import { isSessionInvalid, WAIT_MS } from './request';
import { noContactChange, noProfileEdit, noSecretChange, type StoreFor } from './store';
import type {
  ChatState,
  ContactChangeError,
  Field,
  FormError,
  GuidedStep,
  Language,
  NumberedProfile,
  Profile,
  ProfileEditError,
  Result,
  SecretChangeError,
  Transport,
} from './types';

// 案内の行き先の、場所の断片の、先頭。続く部分が、資格(確認のための資格、再設定の資格、変更の資格)である。
const REGISTER_FRAGMENT = '#register=';
const RESET_FRAGMENT = '#reset=';
const CONTACT_CHANGE_FRAGMENT = '#contact-change=';

// 画面の操作が書ける、状態の項目。
type Own =
  | 'screen'
  | 'startFailed'
  | 'pending'
  | 'formError'
  | 'invalidFields'
  | 'requestAccepted'
  | 'registration'
  | 'reset'
  | 'contactConfirm'
  | 'loggingOut'
  | 'secretChange'
  | 'secretChangeError'
  | 'changingSecret'
  | 'contactChange'
  | 'contactChangeError'
  | 'requestingContactChange'
  | 'profileEdit'
  | 'profileEditError'
  | 'profileEditInvalidFields'
  | 'editingProfile';
type Patch = Partial<Pick<ChatState, Own>>;

// 窓口から受け取る関数。
export type OperationEvents = {
  // チャットの画面に替える(起動で、ログイン状態があった。ログインに成功した)。
  enterChat: (me: NumberedProfile) => void;
  // プロフィールの編集が、完了した。me は、応答の、本人のプロフィールである。
  profileEdited: (me: NumberedProfile) => void;
  // 相手を特定した。
  partnerFound: (partner: Profile) => void;
  // ログイン状態を失った。
  sessionLost: () => void;
};

export class Operations {
  // 起動のときに受け取った、場所の断片。起動を、やり直すときに使う。
  private fragment = '';
  // 場所の断片から読んだ、登録か、再設定の資格。状態には、含めない(画面に示さないため)。
  private credential = '';
  // 場所の断片から読んだ、連絡先の変更の資格。なければ、null である。状態には、含めない。
  // 持っている間は、ログイン状態があると分かると、チャットの画面ではなく、確認の画面を示す。
  // ログインを求める間も、持ち続ける。ログインの後に、行き先を開き直さずに、確認するためである(CC-03)。
  private contactChange: string | null = null;
  // 画面の操作を始めるたびと、画面を替えるたびに、進める。前の操作の結果を、捨てるためである。
  private op = 0;

  constructor(
    private readonly store: StoreFor<Own>,
    private readonly transport: Transport,
    private readonly events: OperationEvents,
  ) {}

  // 起動。fragment は、開いた場所の断片である。省くと、前に受け取った断片で、やり直す。
  //
  // 断片が、案内の行き先のものである場合は、資格を確かめ、登録か、再設定の、入力の画面を示す。ログイン状態は、確かめない。
  // そのほかの場合は、現在のログイン状態を取得し、あればチャットを、なければログインの画面を示す。
  // 連絡先の変更の案内の行き先も、同じであり、チャットに替えて、確認の画面を示す。資格は、確かめない(CC-D2)。
  start(fragment: string = this.fragment): void {
    this.fragment = fragment;
    this.store.update({ screen: 'starting', startFailed: false });

    if (fragment.startsWith(REGISTER_FRAGMENT)) {
      this.credential = fragment.slice(REGISTER_FRAGMENT.length);
      this.check(
        (signal) => this.transport.checkRegistration(this.credential, signal),
        (step) => ({ screen: 'registration-form', registration: step }),
      );
      return;
    }
    if (fragment.startsWith(RESET_FRAGMENT)) {
      this.credential = fragment.slice(RESET_FRAGMENT.length);
      this.check(
        (signal) => this.transport.checkSecretReset(this.credential, signal),
        (step) => ({ screen: 'reset-form', reset: step }),
      );
      return;
    }

    this.contactChange = fragment.startsWith(CONTACT_CHANGE_FRAGMENT)
      ? fragment.slice(CONTACT_CHANGE_FRAGMENT.length)
      : null;
    this.run(
      (signal) => this.transport.currentSession(signal),
      (result) => {
        if (result.kind !== 'ok') return { startFailed: true };
        if (result.value === null) return { screen: 'login' };
        return this.enter(result.value);
      },
    );
  }

  // ログインの画面から、登録の申し込みの画面へ進む。
  showRegistrationRequest(): void {
    if (this.store.state.screen !== 'login') return;
    this.switchScreen('registration-request');
  }

  // ログインの画面から、再設定の申し込みの画面へ進む。
  showResetRequest(): void {
    if (this.store.state.screen !== 'login') return;
    this.switchScreen('reset-request');
  }

  // 登録か、再設定の、申し込みの画面から、ログインの画面へ戻る。
  showLogin(): void {
    const { screen } = this.store.state;
    if (screen !== 'registration-request' && screen !== 'reset-request') return;
    this.switchScreen('login');
  }

  // 登録を申し込む。応答は、連絡先が登録済みかどうかに依らない。
  // language は、操作した時点の表示言語である。状態には、持たない。
  requestRegistration(contact: string, language: Language): void {
    if (this.store.state.screen !== 'registration-request' || this.store.state.pending) return;
    this.request((signal) => this.transport.requestRegistration(contact, language, signal));
  }

  // 再設定を申し込む。応答は、連絡先が登録済みかどうかに依らない。language は、登録の申し込みと、同じ扱いである。
  requestSecretReset(contact: string, language: Language): void {
    if (this.store.state.screen !== 'reset-request' || this.store.state.pending) return;
    this.request((signal) => this.transport.requestSecretReset(contact, language, signal));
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
        const formError = toReason<FormError>(result, ['input_invalid', 'handle_taken', 'rate_limited']);
        return { formError, invalidFields: toInvalidFields(result) };
      },
    );
  }

  // 再設定を完了する。ログイン状態は、与えられない。利用者は、続けて、新しい秘密で、ログインする。
  completeSecretReset(secret: string): void {
    const { screen, reset, pending } = this.store.state;
    if (screen !== 'reset-form' || reset !== 'input' || pending) return;
    this.run(
      (signal) => this.transport.completeSecretReset(this.credential, secret, signal),
      (result) => {
        if (result.kind === 'ok') return { reset: 'completed' };
        // 資格が無効な場合は、入力を、求め直さない。
        if (result.kind === 'rejected' && result.reason === 'reset_invalid') return { reset: 'invalid' };
        return { formError: toReason<FormError>(result, ['input_invalid']) };
      },
    );
  }

  // ログインする。成功すると、チャットの画面に替え、配信の接続を開く。会話は、開いていない。
  // 連絡先の変更の資格を持っている間は、確認の画面に替える。
  login(contact: string, secret: string): void {
    if (this.store.state.screen !== 'login' || this.store.state.pending) return;
    this.run(
      (signal) => this.transport.login(contact, secret, signal),
      (result) => {
        if (result.kind !== 'ok') return { formError: toReason<FormError>(result, ['login_failed', 'rate_limited']) };
        return this.enter(result.value);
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

  // 秘密の変更の欄を開く。
  openSecretChange(): void {
    if (this.store.state.screen !== 'chat' || this.store.state.secretChange !== 'closed') return;
    this.store.update({ secretChange: 'input' });
  }

  // 秘密の変更の欄を閉じ、表示を消す。変更の完了を待つ間は、閉じない。結果を、画面に示すためである。
  closeSecretChange(): void {
    if (this.store.state.changingSecret) return;
    this.store.update(noSecretChange);
  }

  // ログインした利用者の秘密を変える。この端末のログイン状態と、配信の接続は、変わらない。
  changeSecret(currentSecret: string, newSecret: string): void {
    const { screen, secretChange, pending } = this.store.state;
    if (screen !== 'chat' || secretChange !== 'input' || pending) return;
    this.run(
      (signal) => this.transport.changeSecret(currentSecret, newSecret, signal),
      (result) => {
        if (result.kind === 'ok') return { secretChange: 'changed', changingSecret: false };
        if (isSessionInvalid(result)) {
          this.events.sessionLost();
          return null;
        }
        return {
          secretChangeError: toReason<SecretChangeError>(result, ['rate_limited', 'input_invalid', 'secret_mismatch']),
          changingSecret: false,
        };
      },
    );
    this.store.update({ changingSecret: true, secretChangeError: null });
  }

  // 連絡先の変更の欄を開く。
  openContactChange(): void {
    if (this.store.state.screen !== 'chat' || this.store.state.contactChange !== 'closed') return;
    this.store.update({ contactChange: 'input' });
  }

  // 連絡先の変更の欄を閉じ、表示を消す。求めの完了を待つ間は、閉じない。結果を、画面に示すためである。
  closeContactChange(): void {
    if (this.store.state.requestingContactChange) return;
    this.store.update(noContactChange);
  }

  // ログインした利用者の、連絡先の変更を求める。応答は、新しい連絡先が、ほかの利用者のものかどうかに依らない。
  // language は、登録の申し込みと、同じ扱いである。
  requestContactChange(currentSecret: string, newContact: string, language: Language): void {
    const { screen, contactChange, pending } = this.store.state;
    if (screen !== 'chat' || contactChange !== 'input' || pending) return;
    this.run(
      (signal) => this.transport.requestContactChange(currentSecret, newContact, language, signal),
      (result) => {
        if (result.kind === 'ok') return { contactChange: 'requested', requestingContactChange: false };
        if (isSessionInvalid(result)) {
          this.events.sessionLost();
          return null;
        }
        return {
          contactChangeError: toReason<ContactChangeError>(result, [
            'rate_limited',
            'contact_invalid',
            'secret_mismatch',
            'contact_unchanged',
          ]),
          requestingContactChange: false,
        };
      },
    );
    this.store.update({ requestingContactChange: true, contactChangeError: null });
  }

  // 連絡先の変更の、確認を完了する。確認の画面での、利用者の操作でだけ、呼ぶ(CC-02、CC-20)。
  // ログイン状態がないとして拒否された場合は、資格を持ったまま、ログインの画面に替わる。
  completeContactChange(): void {
    const { screen, contactConfirm, pending } = this.store.state;
    const credential = this.contactChange;
    if (screen !== 'contact-change-confirm' || contactConfirm !== 'input' || pending || credential === null) return;
    this.run(
      (signal) => this.transport.completeContactChange(credential, signal),
      (result) => {
        if (result.kind === 'ok') return { contactConfirm: 'completed' };
        if (isSessionInvalid(result)) {
          this.events.sessionLost();
          return null;
        }
        // 資格が無効な場合は、操作を、求め直さない。
        if (result.kind === 'rejected' && result.reason === 'contact_change_invalid') {
          return { contactConfirm: 'invalid' };
        }
        return { formError: 'unavailable' };
      },
    );
  }

  // プロフィールの編集の欄を開く。
  openProfileEdit(): void {
    if (this.store.state.screen !== 'chat' || this.store.state.profileEdit !== 'closed') return;
    this.store.update({ profileEdit: 'input' });
  }

  // プロフィールの編集の欄を閉じ、表示を消す。編集の完了を待つ間は、閉じない。結果を、画面に示すためである。
  closeProfileEdit(): void {
    if (this.store.state.editingProfile) return;
    this.store.update(noProfileEdit);
  }

  // ログインした利用者の、識別名と表示名を書き換える。何も変えない求めも、保存したこととして示す(PF-D1)。
  editProfile(handle: string, displayName: string): void {
    const { screen, profileEdit, pending } = this.store.state;
    if (screen !== 'chat' || profileEdit !== 'input' || pending) return;
    this.run(
      (signal) => this.transport.editProfile(handle, displayName, signal),
      (result) => {
        if (result.kind === 'ok') {
          // 保存したことより先に、プロフィールを当てる。
          this.events.profileEdited(result.value);
          return { profileEdit: 'saved', editingProfile: false };
        }
        if (isSessionInvalid(result)) {
          this.events.sessionLost();
          return null;
        }
        return {
          profileEditError: toReason<ProfileEditError>(result, ['rate_limited', 'input_invalid', 'handle_taken']),
          profileEditInvalidFields: toInvalidFields(result),
          editingProfile: false,
        };
      },
    );
    this.store.update({ editingProfile: true, profileEditError: null, profileEditInvalidFields: [] });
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
        return { formError: toReason<FormError>(result, ['partner_not_found', 'partner_is_self', 'rate_limited']) };
      },
    );
  }

  // 待っている画面の操作の結果を、捨てる(ログイン状態を失った)。状態は、変えない。
  discard(): void {
    this.op++;
  }

  // 待っている画面の操作(相手の特定)の結果を、捨て、待ちと、失敗の表示を消す(一覧から、会話を開いた)。
  // 秘密の変更、連絡先の変更の求め、プロフィールの編集を待っている場合は、何もしない。サーバーで行われた操作の結果を、捨てないためである。
  cancel(): void {
    const { changingSecret, requestingContactChange, editingProfile } = this.store.state;
    if (changingSecret || requestingContactChange || editingProfile) return;
    this.op++;
    this.store.update({ pending: false, formError: null, invalidFields: [] });
  }

  // ログイン状態があると分かった(起動、ログイン)。チャットの画面か、連絡先の変更の確認の画面に替える。
  // 確認の画面では、配信の接続と、一覧の取得を、始めない。戻り値は、状態に加える変更である(run の done)。
  private enter(me: NumberedProfile): Patch | null {
    if (this.contactChange !== null) return { screen: 'contact-change-confirm', contactConfirm: 'input' };
    this.events.enterChat(me);
    return null;
  }

  // 案内の行き先の資格を確かめ、有効なら、入力を、無効なら、無効であることを示す。
  private check(
    call: (signal: AbortSignal) => Promise<Result<null>>,
    show: (step: GuidedStep) => Patch,
  ): void {
    this.run(call, (result) => {
      if (result.kind === 'ok') return show('input');
      if (result.kind === 'rejected') return show('invalid');
      return { startFailed: true };
    });
  }

  // 申し込み(登録、再設定)を送り、受け付けられたかどうかを示す。
  private request(call: (signal: AbortSignal) => Promise<Result<null>>): void {
    this.store.update({ requestAccepted: false });
    this.run(call, (result) =>
      result.kind === 'ok'
        ? { requestAccepted: true }
        : { formError: toReason<FormError>(result, ['contact_invalid', 'rate_limited']) },
    );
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

  private switchScreen(screen: 'login' | 'registration-request' | 'reset-request'): void {
    this.op++;
    this.store.update({ screen, pending: false, formError: null, invalidFields: [], requestAccepted: false });
  }
}

// 完了しなかった操作の結果を、画面が示す理由に直す。
// その操作が示す理由(known)のほかの拒否と、処理の失敗、応答を得られなかった場合は、操作できなかったこととする。
function toReason<R extends string>(result: Result<unknown>, known: readonly R[]): R | 'unavailable' {
  if (result.kind !== 'rejected') return 'unavailable';
  return known.find((reason) => reason === result.reason) ?? 'unavailable';
}

// 入力の検証で拒否された結果から、正しくない項目を取り出す。そのほかの結果では、空である。
function toInvalidFields(result: Result<unknown>): Field[] {
  return result.kind === 'rejected' && result.reason === 'input_invalid' ? (result.fields ?? []) : [];
}
