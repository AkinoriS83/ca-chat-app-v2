// 画面の文言(日本語)。

import type { Texts } from './types';

const unavailable = '操作できませんでした。もう一度お試しください';

export const ja: Texts = {
  title: 'チャット',
  languageChoice: '表示言語',
  loading: '読み込んでいます',
  tryAgain: 'もう一度試す',
  connection: {
    lost: 'サーバーとの接続が、切れています。再接続を試みています',
    restored: 'サーバーとの接続が、戻りました',
  },
  login: {
    heading: 'ログイン',
    contact: 'メールアドレス',
    secret: 'パスワード',
    submit: 'ログイン',
    toRequest: 'アカウントがない場合は、登録を申し込んでください。',
    toRequestButton: '登録の申し込みへ',
    toReset: 'パスワードを忘れた場合は、再設定を申し込んでください。',
    toResetButton: 'パスワードの再設定へ',
  },
  request: {
    heading: '登録の申し込み',
    contact: 'メールアドレス',
    submit: '登録を申し込む',
    accepted: '案内を送りました。案内の行き先を開いて、登録を続けてください。届かない場合は、もう一度、申し込んでください',
    toLogin: 'ログインの画面へ',
  },
  registration: {
    heading: '登録',
    handle: '識別名',
    displayName: '表示名',
    secret: 'パスワード',
    submit: '登録する',
    completed: '登録が完了しました。ログインしてください',
    invalid: 'この案内は、使えません。もう一度、登録を申し込んでください。登録を済ませている場合は、ログインできます',
    toLogin: 'ログインの画面へ',
  },
  resetRequest: {
    heading: 'パスワードの再設定の申し込み',
    contact: 'メールアドレス',
    submit: '再設定を申し込む',
    accepted:
      '案内を送りました。案内の行き先を開いて、新しいパスワードを設定してください。届かない場合は、もう一度、申し込んでください',
    toLogin: 'ログインの画面へ',
  },
  reset: {
    heading: 'パスワードの再設定',
    secret: '新しいパスワード',
    submit: '再設定する',
    completed: 'パスワードを再設定しました。新しいパスワードで、ログインしてください',
    invalid:
      'この案内は、使えません。もう一度、再設定を申し込んでください。再設定を済ませている場合は、新しいパスワードで、ログインできます',
    secretInvalid:
      'パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください。これまでのパスワードと同じものは、使えません',
    toLogin: 'ログインの画面へ',
  },
  formError: {
    contact_invalid: 'メールアドレスの形式が、正しくありません',
    rate_limited: '回数の上限を超えました。時間を置いて、もう一度お試しください',
    input_invalid: '入力に、正しくない項目があります',
    handle_taken: 'この識別名は、使われています。別の識別名を入力してください',
    login_failed: 'メールアドレスか、パスワードが違います',
    partner_not_found: '利用者が、見つかりません',
    partner_is_self: '自分自身は、相手にできません',
    unavailable,
  },
  fieldError: {
    handle: '識別名は、3〜20文字の、英字の小文字、数字、「_」で入力してください',
    displayName: '表示名は、1〜30文字で入力してください。改行などの、使えない文字は、含められません',
    secret: 'パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください',
  },
  me: {
    heading: 'ログインした利用者',
    logout: 'ログアウト',
  },
  secretChange: {
    open: 'パスワードを変更する',
    heading: 'パスワードの変更',
    currentSecret: '現在のパスワード',
    newSecret: '新しいパスワード',
    submit: '変更する',
    close: '閉じる',
    changed: 'パスワードを変更しました。ほかの端末は、ログアウトされました',
    newSecretInvalid:
      'パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください。現在のパスワードと同じものは、使えません',
    mismatch: '現在のパスワードが違います',
  },
  contactChange: {
    open: 'メールアドレスを変更する',
    heading: 'メールアドレスの変更',
    currentSecret: '現在のパスワード',
    newContact: '新しいメールアドレス',
    submit: '案内を送る',
    close: '閉じる',
    requested:
      '新しいメールアドレスへ、案内を送りました。ログインした状態で、案内の行き先を開いて、変更を完了してください。届かない場合は、もう一度、お試しください',
    unchanged: '今のメールアドレスと同じです。別のメールアドレスを入力してください',
  },
  profileEdit: {
    open: 'プロフィールを編集する',
    heading: 'プロフィールの編集',
    submit: '保存する',
    close: '閉じる',
    saved: 'プロフィールを保存しました',
  },
  contactConfirm: {
    heading: 'メールアドレスの変更の確認',
    description: 'ログインしているアカウントのメールアドレスを、この案内を受け取ったメールアドレスに置き換えます',
    submit: '置き換える',
    completed:
      'メールアドレスを変更しました。今後のログインと、パスワードの再設定には、新しいメールアドレスを使ってください',
    invalid:
      'この案内は、使えません。もう一度、メールアドレスの変更を、お試しください。変更を済ませている場合は、新しいメールアドレスで、ログインできます',
    toChat: 'チャットへ',
  },
  partner: {
    heading: '相手の特定',
    handle: '相手の識別名',
    submit: '会話を開く',
  },
  conversations: {
    heading: '会話の一覧',
    empty: '会話は、まだありません。相手を特定すると、始められます',
    failed: '会話の一覧を、取得できませんでした',
    more: '続きを表示',
    moreFailed: '会話の続きを、取得できませんでした。もう一度お試しください',
  },
  presence: {
    online: 'オンライン',
    offline: 'オフライン',
  },
  conversation: {
    heading: (displayName) => `${displayName} との会話`,
    historyFailed: '履歴を取得できませんでした。会話を開き直してください',
    empty: 'メッセージは、まだありません',
    older: '以前のメッセージを表示',
    olderFailed: '以前のメッセージを、取得できませんでした。もう一度お試しください',
    noOlder: 'これより古いメッセージは、ありません',
    messages: 'メッセージ',
    sending: '送信中',
    sendFailed: '送信できませんでした',
    sendRejected: (reason) => `送信できませんでした:${reason}`,
    reject: {
      body_too_long: '本文が、長さの上限(4,000文字)を超えています',
      body_empty: '本文が、空です',
      body_invalid_char: '本文に、使えない文字が含まれています',
      rate_limited: '送信の回数が、上限を超えました。時間を置いて、送り直してください',
      other: '送信が、拒否されました',
    },
    retry: '送り直す',
    dismiss: '消す',
  },
  composer: {
    label: '入力',
    body: '本文',
    submit: '送信',
  },
};
