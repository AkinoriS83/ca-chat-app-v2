// テストが探す、画面と案内の文言(2つの表示言語)。
// クライアントの対応表を import せずに、ここに書く。誤った文言を、テストが、そのまま探して通ることがないようにするためである。

export type Lang = 'ja' | 'en';

export type Texts = {
  lang: Lang;
  title: string; // タブの題と、見出し
  languageChoice: string; // 表示言語を選ぶ操作の名前
  login: string; // ログインの見出しと、ボタン
  contact: string;
  secret: string;
  toRequest: string;
  request: string; // 申し込みの見出し
  requestButton: string;
  accepted: string; // 申し込みを受け付けた表示の一部
  registration: string; // 登録の入力の見出し
  handle: string;
  displayName: string;
  register: string;
  completed: string;
  invalid: string; // 使えない案内の表示の一部
  toLogin: string;
  loginFailed: string;
  partnerNotFound: string;
  partnerIsSelf: string;
  fieldHandle: string;
  fieldSecret: string;
  me: string;
  logout: string;
  partner: string; // 相手の特定の見出し
  partnerHandle: string;
  openConversation: string;
  conversationWith: (displayName: string) => string;
  empty: string;
  conversations: string; // 会話の一覧の見出しと、名前
  noConversations: string;
  online: string; // 相手のプレゼンス
  offline: string;
  older: string; // 遡る操作
  noOlder: string;
  messages: string;
  body: string;
  send: string;
  sendFailed: string;
  bodyEmpty: string;
  bodyTooLong: string;
  dismiss: string;
  connectionLost: string; // 切断の表示
  dateTime: RegExp; // 送信の日時の形(ML-D4)
  subjectRegistration: string; // 案内の件名
  toReset: string; // 再設定の申し込みへ進む操作
  resetRequest: string; // 再設定の申し込みの見出し
  resetRequestButton: string;
  reset: string; // 再設定の入力の見出し
  newSecret: string; // 新しい秘密。再設定と変更で、同じである
  resetButton: string;
  resetCompleted: string;
  resetSecretInvalid: string;
  openSecretChange: string; // 秘密の変更の欄を、開く操作
  secretChange: string; // 秘密の変更の見出し
  currentSecret: string;
  changeButton: string;
  changed: string;
  changeSecretInvalid: string;
  subjectReset: string;
  openContactChange: string; // 連絡先の変更の欄を、開く操作
  contactChange: string; // 連絡先の変更の見出し
  newContact: string;
  contactChangeButton: string;
  contactChangeRequested: string;
  contactInvalid: string;
  contactUnchanged: string;
  contactConfirm: string; // 確認の画面の見出し
  contactConfirmButton: string;
  contactChanged: string;
  toChat: string;
  subjectContactChange: string;
  openProfileEdit: string; // プロフィールの編集の欄を、開く操作
  profileEdit: string; // プロフィールの編集の見出し
  saveProfile: string;
  closeProfileEdit: string;
  profileSaved: string;
  handleTaken: string;
  fieldDisplayName: string;
};

export const TEXTS: Record<Lang, Texts> = {
  ja: {
    lang: 'ja',
    title: 'チャット',
    languageChoice: '表示言語',
    login: 'ログイン',
    contact: 'メールアドレス',
    secret: 'パスワード',
    toRequest: '登録の申し込みへ',
    request: '登録の申し込み',
    requestButton: '登録を申し込む',
    accepted: '案内を送りました',
    registration: '登録',
    handle: '識別名',
    displayName: '表示名',
    register: '登録する',
    completed: '登録が完了しました。ログインしてください',
    invalid: 'この案内は、使えません',
    toLogin: 'ログインの画面へ',
    loginFailed: 'メールアドレスか、パスワードが違います',
    partnerNotFound: '利用者が、見つかりません',
    partnerIsSelf: '自分自身は、相手にできません',
    fieldHandle: '識別名は、3〜20文字の、英字の小文字、数字、「_」で入力してください',
    fieldSecret: 'パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください',
    me: 'ログインした利用者',
    logout: 'ログアウト',
    partner: '相手の特定',
    partnerHandle: '相手の識別名',
    openConversation: '会話を開く',
    conversationWith: (displayName) => `${displayName} との会話`,
    empty: 'メッセージは、まだありません',
    conversations: '会話の一覧',
    noConversations: '会話は、まだありません。相手を特定すると、始められます',
    online: 'オンライン',
    offline: 'オフライン',
    older: '以前のメッセージを表示',
    noOlder: 'これより古いメッセージは、ありません',
    messages: 'メッセージ',
    body: '本文',
    send: '送信',
    sendFailed: '送信できませんでした',
    bodyEmpty: '本文が、空です',
    bodyTooLong: '本文が、長さの上限(4,000文字)を超えています',
    dismiss: '消す',
    connectionLost: 'サーバーとの接続が、切れています。再接続を試みています',
    dateTime: /^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}$/,
    subjectRegistration: '登録の手続きのご案内',
    toReset: 'パスワードの再設定へ',
    resetRequest: 'パスワードの再設定の申し込み',
    resetRequestButton: '再設定を申し込む',
    reset: 'パスワードの再設定',
    newSecret: '新しいパスワード',
    resetButton: '再設定する',
    resetCompleted: 'パスワードを再設定しました。新しいパスワードで、ログインしてください',
    resetSecretInvalid:
      'パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください。これまでのパスワードと同じものは、使えません',
    openSecretChange: 'パスワードを変更する',
    secretChange: 'パスワードの変更',
    currentSecret: '現在のパスワード',
    changeButton: '変更する',
    changed: 'パスワードを変更しました。ほかの端末は、ログアウトされました',
    changeSecretInvalid:
      'パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください。現在のパスワードと同じものは、使えません',
    subjectReset: 'パスワードの再設定のご案内',
    openContactChange: 'メールアドレスを変更する',
    contactChange: 'メールアドレスの変更',
    newContact: '新しいメールアドレス',
    contactChangeButton: '案内を送る',
    contactChangeRequested:
      '新しいメールアドレスへ、案内を送りました。ログインした状態で、案内の行き先を開いて、変更を完了してください。届かない場合は、もう一度、お試しください',
    contactInvalid: 'メールアドレスの形式が、正しくありません',
    contactUnchanged: '今のメールアドレスと同じです。別のメールアドレスを入力してください',
    contactConfirm: 'メールアドレスの変更の確認',
    contactConfirmButton: '置き換える',
    contactChanged:
      'メールアドレスを変更しました。今後のログインと、パスワードの再設定には、新しいメールアドレスを使ってください',
    toChat: 'チャットへ',
    subjectContactChange: 'メールアドレスの変更のご案内',
    openProfileEdit: 'プロフィールを編集',
    profileEdit: 'プロフィールの編集',
    saveProfile: '保存',
    closeProfileEdit: '閉じる',
    profileSaved: 'プロフィールを保存しました',
    handleTaken: 'この識別名は、使われています。別の識別名を入力してください',
    fieldDisplayName: '表示名は、1〜30文字で入力してください。改行などの、使えない文字は、含められません',
  },
  en: {
    lang: 'en',
    title: 'Chat',
    languageChoice: 'Display language',
    login: 'Log in',
    contact: 'Email address',
    secret: 'Password',
    toRequest: 'Go to registration',
    request: 'Registration request',
    requestButton: 'Request registration',
    accepted: 'We have sent you instructions',
    registration: 'Registration',
    handle: 'Username',
    displayName: 'Display name',
    register: 'Register',
    completed: 'Your registration is complete. Please log in',
    invalid: 'This link cannot be used',
    toLogin: 'Go to login',
    loginFailed: 'The email address or the password is incorrect',
    partnerNotFound: 'User not found',
    partnerIsSelf: 'You cannot choose yourself',
    fieldHandle: 'Enter a username of 3 to 20 characters, using lowercase English letters, digits, and "_"',
    fieldSecret: 'Enter a password of 10 to 128 characters, using English letters, digits, and symbols',
    me: 'Logged-in user',
    logout: 'Log out',
    partner: 'Find a user',
    partnerHandle: 'Username of the other user',
    openConversation: 'Open conversation',
    conversationWith: (displayName) => `Conversation with ${displayName}`,
    empty: 'No messages yet',
    conversations: 'Conversations',
    noConversations: 'No conversations yet. Find a user to start one',
    online: 'Online',
    offline: 'Offline',
    older: 'Show older messages',
    noOlder: 'There are no older messages',
    messages: 'Messages',
    body: 'Message',
    send: 'Send',
    sendFailed: 'The message could not be sent',
    bodyEmpty: 'The message is empty',
    bodyTooLong: 'The message exceeds the maximum length (4,000 characters)',
    dismiss: 'Remove',
    connectionLost: 'The connection to the server was lost. Trying to reconnect',
    // AM、PM の前の空白は、種類を問わない。
    dateTime: /^(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) [1-9]\d?, \d{4}, (1[0-2]|[1-9]):\d{2}\s(AM|PM)$/u,
    subjectRegistration: 'Instructions for your registration',
    toReset: 'Go to password reset',
    resetRequest: 'Password reset request',
    resetRequestButton: 'Request a password reset',
    reset: 'Password reset',
    newSecret: 'New password',
    resetButton: 'Reset password',
    resetCompleted: 'Your password has been reset. Please log in with your new password',
    resetSecretInvalid:
      'Enter a password of 10 to 128 characters, using English letters, digits, and symbols. You cannot reuse your previous password',
    openSecretChange: 'Change password',
    secretChange: 'Change password',
    currentSecret: 'Current password',
    changeButton: 'Change',
    changed: 'Your password has been changed. Your other devices have been logged out',
    changeSecretInvalid:
      'Enter a password of 10 to 128 characters, using English letters, digits, and symbols. It must be different from your current password',
    subjectReset: 'Instructions for resetting your password',
    openContactChange: 'Change email address',
    contactChange: 'Change email address',
    newContact: 'New email address',
    contactChangeButton: 'Send instructions',
    contactChangeRequested:
      'We have sent instructions to your new email address. Open the link in them while logged in to complete the change. If they do not arrive, try again',
    contactInvalid: 'The format of the email address is not valid',
    contactUnchanged: 'This is the same as your current email address. Enter a different one',
    contactConfirm: 'Confirm email address change',
    contactConfirmButton: 'Replace',
    contactChanged:
      'Your email address has been changed. From now on, use your new email address to log in and to reset your password',
    toChat: 'Go to chat',
    subjectContactChange: 'Instructions for changing your email address',
    openProfileEdit: 'Edit profile',
    profileEdit: 'Edit profile',
    saveProfile: 'Save',
    closeProfileEdit: 'Close',
    profileSaved: 'Your profile has been saved',
    handleTaken: 'This username is already in use. Enter a different username',
    fieldDisplayName:
      'Enter a display name of 1 to 30 characters. It cannot contain line breaks or other characters that are not allowed',
  },
};

// もう一方の表示言語の文言。
export function otherTexts(t: Texts): Texts {
  return TEXTS[t.lang === 'ja' ? 'en' : 'ja'];
}

// 表示言語に当たる、ブラウザの言語の設定(locale)。
export const LOCALES: Record<Lang, string> = { ja: 'ja-JP', en: 'en-US' };
