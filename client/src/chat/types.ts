// 状態と手順が使う型。Svelte と、ブラウザの通信の機能に依らない。

// 表示言語(R-7)。日本語と、英語の2つである。端末で保つ値と、登録と再設定の申し込み、連絡先の変更の求めに添える値も、同じである。
export type Language = 'ja' | 'en';

// プロフィール。id は、相手を指定する値でもある。連絡先は、含まない。
export type Profile = { id: string; handle: string; displayName: string };

// 通信から受け取るプロフィール。updatedAt は、更新の日時であり、新しい方を採るためにだけ使い、画面には、示さない(ADR-0030)。
// Message の sentAt と同じ形(桁が揃い、文字列の順が、日時の順と一致する)である。一度も変更していない利用者のものも、入る。
export type DatedProfile = Profile & { updatedAt: string };

export type Message = {
  partnerId: string; // この端末の利用者から見た、会話の相手
  position: number; // 保管した順の位置(会話ごとの連番)
  senderId: string;
  body: string;
  sentAt: string; // 協定世界時の、RFC 3339 の形
  sendId?: string; // 自分が送信者である場合にだけ、入る
};

// 会話の一覧の、1つの会話。この端末の利用者から見た形である。
export type Conversation = {
  partnerId: string; // 会話の相手。表示名と識別名は、状態の profiles から引く
  lastPosition: number; // 最後のメッセージの位置
  lastSentAt: string; // 最後のメッセージの送信の日時。Message の sentAt と同じ形(桁が揃い、文字列の順が、日時の順と一致する)
};

// 分けて取得した結果。next は、続きを求める起点であり、続きがなければ、null である。端末は、中身を解釈しない。
export type Page<T> = { items: T[]; next: string | null };

// 利用者のプレゼンス。seq は、その利用者の状態が変わるたびに増える番号であり、大きい方が、新しい。
export type Presence = { userId: string; online: boolean; seq: number };

// 一覧を取得した結果。presences は、返った会話の相手のプレゼンス、partners は、その相手のプロフィールである。
// me は、この端末の利用者自身のプロフィールであり、続きの取得と、会話がない場合にも入る。
export type ConversationPage = Page<Conversation> & {
  presences: Presence[];
  partners: DatedProfile[];
  me: DatedProfile;
};

// 履歴を取得した結果。presence と partner は、会話を開く取得で、会話が成立している場合にだけ入る、相手のプレゼンスと、プロフィールである。
export type HistoryPage = Page<Message> & { presence: Presence | null; partner: DatedProfile | null };

export type RejectReason =
  | 'body_empty'
  | 'body_too_long'
  | 'body_invalid_char'
  | 'partner_is_self'
  | 'partner_not_found'
  | 'rate_limited' // 送信の回数が、上限を超えた。この理由の場合に限り、送り直せる
  | 'other';

// 完了を待っている、または、完了しなかった送信。会話の順序には、含めない(WS-D3)。
export type Outgoing = {
  sendId: string;
  body: string;
  status: 'sending' | 'failed' | 'rejected';
  reason?: RejectReason;
};

// 画面。1つのページの中で、状態に応じて、切り替える。
export type Screen =
  | 'starting'
  | 'login'
  | 'registration-request'
  | 'registration-form'
  | 'reset-request'
  | 'reset-form'
  | 'contact-change-confirm'
  | 'chat';

// 案内の行き先から開く画面(登録の入力、再設定の入力、連絡先の変更の確認)が示すもの。
// 入力(確認の画面では、置き換えの操作)を求めている、資格が無効である、完了した。
export type GuidedStep = 'input' | 'invalid' | 'completed';

// 秘密の変更の欄が示すもの。閉じている、入力を求めている、変更した。
export type SecretChangeStep = 'closed' | 'input' | 'changed';

// 秘密の変更が、完了しなかった理由。input_invalid は、新しい秘密が、条件を満たさないことを表す。
export type SecretChangeError = 'rate_limited' | 'input_invalid' | 'secret_mismatch' | 'unavailable';

// 連絡先の変更の欄が示すもの。閉じている、入力を求めている、求めが受け付けられた。
export type ContactChangeStep = 'closed' | 'input' | 'requested';

// 連絡先の変更の求めが、受け付けられなかった理由。contact_unchanged は、今の連絡先と同じであることを表す。
export type ContactChangeError =
  | 'rate_limited'
  | 'contact_invalid'
  | 'secret_mismatch'
  | 'contact_unchanged'
  | 'unavailable';

// プロフィールの編集の欄が示すもの。閉じている、入力を求めている、保存した(何も変えない求めを含む)。
export type ProfileEditStep = 'closed' | 'input' | 'saved';

// プロフィールの編集が、完了しなかった理由。
export type ProfileEditError = 'rate_limited' | 'input_invalid' | 'handle_taken' | 'unavailable';

// 登録の完了と、プロフィールの編集で、サーバーが、正しくないとした項目。再設定と変更の、新しい秘密は、secret である。
export type Field = 'handle' | 'displayName' | 'secret';

// 画面の操作(ログイン、ログアウト、登録と再設定の申し込みと完了、連絡先の変更の確認、相手の特定)が、完了しなかった理由。
// unavailable は、操作できなかったこと(処理の失敗、応答がない、応答を得られなかった)を表す。
export type FormError =
  | 'contact_invalid'
  | 'rate_limited'
  | 'input_invalid'
  | 'handle_taken'
  | 'login_failed'
  | 'partner_not_found'
  | 'partner_is_self'
  | 'unavailable';

export type ChatState = {
  screen: Screen;
  startFailed: boolean; // 起動の操作が、できなかった(screen は starting のまま)
  me: string | null; // ログインした利用者のID。プロフィールは、profiles から引く
  pending: boolean; // 画面の操作の完了を、待っている
  formError: FormError | null; // 今の画面の操作が、完了しなかった理由
  invalidFields: Field[]; // formError が input_invalid の場合の、正しくない項目
  requestAccepted: boolean; // 今の画面の申し込み(登録、再設定)が、受け付けられた
  registration: GuidedStep; // screen が registration-form の場合に、示すもの
  reset: GuidedStep; // screen が reset-form の場合に、示すもの
  contactConfirm: GuidedStep; // screen が contact-change-confirm の場合に、示すもの
  loggingOut: boolean; // pending のうち、ログアウトの完了を待っている
  secretChange: SecretChangeStep; // チャットの画面の、秘密の変更の欄
  secretChangeError: SecretChangeError | null; // 変更が、完了しなかった理由。formError は、相手の特定の欄が示すため、分ける
  changingSecret: boolean; // pending のうち、秘密の変更の完了を待っている
  contactChange: ContactChangeStep; // チャットの画面の、連絡先の変更の欄
  contactChangeError: ContactChangeError | null; // 求めが、受け付けられなかった理由。秘密の変更の欄とは、分ける
  requestingContactChange: boolean; // pending のうち、連絡先の変更の求めの完了を待っている
  profileEdit: ProfileEditStep; // チャットの画面の、プロフィールの編集の欄。入力欄の内容は、状態に含めない
  profileEditError: ProfileEditError | null; // 編集が、完了しなかった理由。ほかの欄とは、分ける
  invalidProfileFields: Field[]; // profileEditError が input_invalid の場合の、正しくない項目
  savingProfile: boolean; // pending のうち、プロフィールの編集の完了を待っている
  conversations: Conversation[]; // 会話の一覧。並びの順
  conversationList: 'none' | 'loading' | 'loaded' | 'failed'; // 一覧の、最初の取得
  moreConversations: 'none' | 'available' | 'loading' | 'failed'; // 一覧の続き(ない、求められる、待っている、取得できなかった)
  // 利用者のIDごとの、オンラインかどうか。状態を持たない相手は、項目がなく、オンラインとも、オフラインとも、示さない。
  presence: Readonly<Record<string, boolean>>;
  // 利用者のIDごとの、プロフィール。チャットの画面では、me、partner、conversations にあるIDのものは、必ずある。示していない相手のものも、持つ。
  profiles: Readonly<Record<string, Profile>>;
  partner: string | null; // 開いている会話の相手のID。プロフィールは、profiles から引く
  history: 'none' | 'loading' | 'loaded' | 'failed';
  // より古いメッセージ。unknown は、会話を開く取得が、まだ成功していないこと(続きの有無が、分からない)を表す。
  older: 'unknown' | 'none' | 'available' | 'loading' | 'failed';
  messages: Message[]; // 開いている会話の、完了したメッセージ。position の昇順
  outgoing: Outgoing[]; // 送信を求めた順
  inputError: 'body_too_long' | null; // 送る前に、端末が示す理由
  // 配信の接続の表示。none は、示していない(チャットの画面に替えてから、まだ切れていない)。
  // lost は、切れていて、再接続を試みている。restored は、切れた後に、復帰した(画面には、見えない文言を置く)。
  connection: 'none' | 'lost' | 'restored';
};

export type Result<T> =
  | { kind: 'ok'; value: T }
  | { kind: 'rejected'; reason: string; fields?: Field[] } // 拒否の応答。fields は、input_invalid の場合に入る
  | { kind: 'failed' } // 処理の失敗の応答
  | { kind: 'unreachable' }; // 応答を得られなかった

// 配信の接続の出来事。
export type StreamHandlers = {
  onOpen: () => void; // 接続が成り立った
  onAlive: () => void; // 届いていることを示す合図を、受け取った
  onMessage: (m: Message) => void;
  onPresence: (p: Presence) => void; // プレゼンスの変化を、受け取った
  onProfile: (p: DatedProfile) => void; // プロフィールの変更(本人か、相手のもの)を、受け取った
  onInvalidated: () => void; // ログイン状態が無効になった知らせを、受け取った
  onClose: () => void; // 閉じられた。成り立たなかった場合を含む
};

// 通信に求める操作。api/ が実装する。
//
// ログイン状態を見分ける値は、通信が、login と currentSession の結果から受け取って、自分で持ち、
// 以後の要求と、配信の接続に付ける。状態と手順は、この値を扱わない。
export interface Transport {
  // 現在のログイン状態を返す。ない場合は、null を返す。
  currentSession(signal: AbortSignal): Promise<Result<DatedProfile | null>>;
  login(contact: string, secret: string, signal: AbortSignal): Promise<Result<DatedProfile>>;
  logout(signal: AbortSignal): Promise<Result<null>>;
  // language は、申し込む時点の表示言語である。案内の言語になる(ML-D3)。
  requestRegistration(contact: string, language: Language, signal: AbortSignal): Promise<Result<null>>;
  checkRegistration(credential: string, signal: AbortSignal): Promise<Result<null>>;
  completeRegistration(
    credential: string,
    handle: string,
    displayName: string,
    secret: string,
    signal: AbortSignal,
  ): Promise<Result<null>>;
  // language は、登録の申し込みと、同じ扱いである。
  requestSecretReset(contact: string, language: Language, signal: AbortSignal): Promise<Result<null>>;
  checkSecretReset(credential: string, signal: AbortSignal): Promise<Result<null>>;
  completeSecretReset(credential: string, secret: string, signal: AbortSignal): Promise<Result<null>>;
  // ログインした利用者の秘密を変える。この端末のログイン状態は、変わらない。
  changeSecret(currentSecret: string, newSecret: string, signal: AbortSignal): Promise<Result<null>>;
  // ログインした利用者の、連絡先の変更を求める。結果は、新しい連絡先が、ほかの利用者のものかどうかに依らない。
  // language は、登録の申し込みと、同じ扱いである。
  requestContactChange(
    currentSecret: string,
    newContact: string,
    language: Language,
    signal: AbortSignal,
  ): Promise<Result<null>>;
  // 連絡先の変更の、確認を完了する。この端末のログイン状態は、変わらない。
  completeContactChange(credential: string, signal: AbortSignal): Promise<Result<null>>;
  // ログインした利用者の、識別名と表示名を書き換える。結果は、保存した(何も変えない求めでは、今の)プロフィールである。
  updateProfile(handle: string, displayName: string, signal: AbortSignal): Promise<Result<DatedProfile>>;
  findPartner(handle: string, signal: AbortSignal): Promise<Result<DatedProfile>>;
  // 会話の一覧を、並びの順に取得する。after は、前の結果の next であり、先頭から取得する場合は、null である。
  listConversations(after: string | null, signal: AbortSignal): Promise<Result<ConversationPage>>;
  // 会話を開いて、履歴を取得する。before は、前の結果の next であり、会話を開く場合は、null である。
  readHistory(partner: string, before: string | null, signal: AbortSignal): Promise<Result<HistoryPage>>;
  sendMessage(partner: string, sendId: string, body: string): Promise<Result<Message>>;
  // 配信の接続を開き、接続の出来事を伝える。戻り値は、接続を閉じる関数であり、呼んだ後は、どの出来事も、伝えない。
  // 待ち(成り立つまで、受け取らない時間)は、持たない。状態と手順が持つ。
  openStream(handlers: StreamHandlers): () => void;
  // 持っている、ログイン状態を見分ける値を、消す。ログイン状態を失ったときに呼ぶ。
  forgetSession(): void;
}
