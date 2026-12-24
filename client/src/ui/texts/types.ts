// 画面の文言の一覧(ADR-0017)。日本語と英語の対応表は、どちらも、この型の値として書く。
// 一方の言語に、文言を欠くと、型の検査が失敗する(ML-10)。値を差し込む文言は、値を受け取る関数とする。

import type { Field, FormError } from '../../chat/types';

// 送信の拒否の、文言を区別する理由。RejectReason の残りの値は、other の文言を引く。
export type RejectText = 'body_empty' | 'body_too_long' | 'body_invalid_char' | 'rate_limited' | 'other';

export type Texts = {
  title: string; // タブの題と、見出し
  languageChoice: string; // 表示言語を選ぶ操作の名前(読み上げ)
  loading: string;
  tryAgain: string;
  connection: {
    lost: string; // 配信の接続が切れていて、再接続を試みている
    restored: string; // 切れた後に、復帰した。画面には見えず、読み上げる道具にだけ伝える
  };
  login: {
    heading: string;
    contact: string;
    secret: string;
    submit: string;
    toRequest: string; // 登録へ進む案内
    toRequestButton: string;
    toReset: string; // 再設定へ進む案内
    toResetButton: string;
  };
  request: {
    heading: string;
    contact: string;
    submit: string;
    accepted: string;
    toLogin: string;
  };
  registration: {
    heading: string;
    handle: string;
    displayName: string;
    secret: string;
    submit: string;
    completed: string;
    invalid: string;
    toLogin: string;
  };
  resetRequest: {
    heading: string;
    contact: string;
    submit: string;
    accepted: string; // 登録されていない連絡先でも、同じである
    toLogin: string;
  };
  reset: {
    heading: string;
    secret: string;
    submit: string;
    completed: string;
    invalid: string;
    secretInvalid: string; // 新しい秘密の条件。以前の秘密と同じ場合を含む
    toLogin: string;
  };
  formError: Record<FormError, string>;
  fieldError: Record<Field, string>;
  me: {
    heading: string;
    logout: string;
  };
  secretChange: {
    open: string;
    heading: string;
    currentSecret: string;
    newSecret: string;
    submit: string;
    close: string;
    changed: string;
    newSecretInvalid: string; // 新しい秘密の条件。現在の秘密と同じ場合を含む
    mismatch: string; // 現在の秘密が違う
  };
  contactChange: {
    open: string;
    heading: string;
    currentSecret: string;
    newContact: string;
    submit: string;
    close: string;
    requested: string; // ほかの利用者の連絡先でも、同じである
    unchanged: string; // 今の連絡先と同じである
  };
  // 項目の名前と、完了しなかった理由は、registration、fieldError、formError の文言を使う。
  profileEdit: {
    open: string;
    heading: string;
    submit: string;
    close: string;
    saved: string; // 何も変えない求めでも、同じである
  };
  contactConfirm: {
    heading: string;
    description: string;
    submit: string;
    completed: string;
    invalid: string; // 理由を、区別しない
    toChat: string;
  };
  partner: {
    heading: string; // 見出しと、入力の名前(読み上げ)
    handle: string;
    submit: string;
  };
  conversations: {
    heading: string; // 一覧の見出しと、名前(読み上げ)
    empty: string;
    failed: string;
    more: string; // 続きを求める操作
    moreFailed: string;
  };
  presence: {
    online: string; // オンラインの相手
    offline: string; // オフラインの相手
  };
  conversation: {
    heading: (displayName: string) => string;
    historyFailed: string;
    empty: string;
    older: string; // 遡る操作
    olderFailed: string;
    noOlder: string; // それ以上ない
    messages: string; // 一覧の名前(読み上げ)
    sending: string;
    sendFailed: string;
    sendRejected: (reason: string) => string;
    reject: Record<RejectText, string>;
    retry: string;
    dismiss: string;
  };
  composer: {
    label: string; // 入力の名前(読み上げ)
    body: string; // 本文の入力欄の名前(読み上げ)
    submit: string;
  };
};
