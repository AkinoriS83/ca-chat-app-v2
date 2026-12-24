// Package inport は、入力ポート(入力側のアダプターが呼ぶ口、配信でハンドラーが実装する口と、受け渡すデータ構造)を置く。
//
// 入力側の境界であり、サーバーの中のパッケージを、import しない。手順を、置かない(ADR-0003)。
// どの口のメソッドも、引数か戻り値に、このパッケージが定義する型を含む。
// 入力ポートを import できないパッケージが、口を実装できないようにするためである。
package inport

import (
	"context"
	"time"
)

// Caller は、ログイン状態が要る操作を、呼び出した側。ハンドラーが、要求から取り出して、そのまま入れる。
// 操作している利用者は、ユースケースが、操作のたびに、ここから決める(RL-25)。
type Caller struct {
	Source      string // 送信元(接続の相手のアドレス。ポートの番号を除く)
	Credential  string // Cookie の資格。なければ、空
	SessionMark string // タブが示した、見分ける値。なければ、空
}

// RequestRegistration は、登録を申し込む(UC-01 基本フロー 1〜3)。
type RequestRegistration interface {
	Execute(ctx context.Context, in RequestRegistrationInput) error
}

// CheckRegistration は、確認のための資格が、有効かを確かめる(UC-01 基本フロー 4)。
type CheckRegistration interface {
	Execute(ctx context.Context, in CheckRegistrationInput) error
}

// CompleteRegistration は、登録を完了する(UC-01 基本フロー 4〜5)。
type CompleteRegistration interface {
	Execute(ctx context.Context, in CompleteRegistrationInput) error
}

// Login は、ログインする(UC-02)。
type Login interface {
	Execute(ctx context.Context, in LoginInput) (LoginOutput, error)
}

// Logout は、ログアウトする(UC-03)。
type Logout interface {
	Execute(ctx context.Context, in LogoutInput) error
}

// RequestSecretReset は、秘密の再設定を申し込む(UC-04)。
type RequestSecretReset interface {
	// Execute は、連絡先が登録されていない場合も、登録されている場合と、同じ結果を返す(SR-03)。
	Execute(ctx context.Context, in RequestSecretResetInput) error
}

// CheckSecretReset は、再設定の資格が、有効かを確かめる(UC-04)。
type CheckSecretReset interface {
	Execute(ctx context.Context, in CheckSecretResetInput) error
}

// CompleteSecretReset は、秘密の再設定を完了する(UC-04)。
type CompleteSecretReset interface {
	Execute(ctx context.Context, in CompleteSecretResetInput) error
}

// ChangeSecret は、ログインしている利用者の秘密を変更する(UC-07)。
type ChangeSecret interface {
	Execute(ctx context.Context, in ChangeSecretInput) error
}

// RequestContactChange は、連絡先の変更を求める(UC-06 基本フロー 1〜4)。
type RequestContactChange interface {
	// Execute は、新しい連絡先が、ほかの利用者の連絡先である場合も、そうでない場合と、同じ結果を返す(CC-04)。
	Execute(ctx context.Context, in RequestContactChangeInput) error
}

// CompleteContactChange は、連絡先の変更の、確認を完了する(UC-06 基本フロー 5〜6)。
type CompleteContactChange interface {
	Execute(ctx context.Context, in CompleteContactChangeInput) error
}

// EditProfile は、ログインしている利用者の、識別名と表示名を書き換える(UC-05)。
type EditProfile interface {
	// Execute は、その時点の、本人のプロフィールを返す。何も変えない求めも、成功として返す(PF-D1)。
	Execute(ctx context.Context, in EditProfileInput) (NumberedProfileOutput, error)
}

// CurrentSession は、現在のログイン状態を返す。
type CurrentSession interface {
	// Execute は、ログイン状態がない、または、無効な場合は、拒否とせず、loggedIn を false にする。
	Execute(ctx context.Context, in CurrentSessionInput) (out SessionOutput, loggedIn bool, err error)
}

// FindPartner は、識別名から、相手を特定する(UC-08)。
type FindPartner interface {
	Execute(ctx context.Context, in FindPartnerInput) (ProfileOutput, error)
}

// SendMessage は、メッセージを送る(UC-09)。
type SendMessage interface {
	Execute(ctx context.Context, in SendMessageInput) (MessageOutput, error)
}

// ReadHistory は、会話を開いて、履歴を読む。起点を添えると、より古いメッセージへ遡る(UC-11)。
type ReadHistory interface {
	Execute(ctx context.Context, in ReadHistoryInput) (HistoryOutput, error)
}

// ListConversations は、会話の一覧を、並びの順に返す。起点を添えると、続きを返す(UC-10)。
type ListConversations interface {
	Execute(ctx context.Context, in ListConversationsInput) (ConversationListOutput, error)
}

// Subscribe は、配信を受け始める。
type Subscribe interface {
	// Execute は、sink を、操作している利用者の、配信の宛先として登録する。
	// 戻り値の関数は、登録を解除する。何度呼んでもよい。
	Execute(ctx context.Context, in SubscribeInput, sink DeliverySink) (cancel func(), err error)
}

// Sweep は、定期的な処理。期限を過ぎたログイン状態、申し込み、再設定の資格、上限を数えるための値を消す(RL-10、RL-18、SR-11)。
type Sweep interface {
	Execute(ctx context.Context, in SweepInput) error
}

// AdvancePresence は、時間の経過による、プレゼンスの変化を進める(PS-D2、PS-D3)。定期的な処理の入口が、短い間隔で呼ぶ。
type AdvancePresence interface {
	// Execute は、失敗を返さない。変化を届ける処理の失敗は、ユースケースが記録し、ほかに、失敗する処理がないためである。
	Execute(ctx context.Context, in AdvancePresenceInput)
}

// RequestRegistrationInput は、登録の申し込みの入力。
type RequestRegistrationInput struct {
	Source  string
	Contact string
	// Language は、端末が添えた表示言語。対応する言語でなくてよい。ない場合と、文字列でない場合は、空とする。
	Language string
}

// CheckRegistrationInput は、資格の確認の入力。
type CheckRegistrationInput struct {
	Credential string
}

// CompleteRegistrationInput は、登録の完了の入力。
type CompleteRegistrationInput struct {
	Source      string
	Credential  string
	Handle      string
	DisplayName string
	Secret      string
}

// LoginInput は、ログインの入力。PriorCredential は、要求に付いていた資格である。ログイン状態としては、採らない(RL-17)。
type LoginInput struct {
	Source          string
	Contact         string
	Secret          string
	PriorCredential string
}

// LogoutInput は、ログアウトの入力。
type LogoutInput struct {
	Caller Caller
}

// RequestSecretResetInput は、秘密の再設定の申し込みの入力。
type RequestSecretResetInput struct {
	Source   string
	Contact  string
	Language string // 扱いは、RequestRegistrationInput と同じである
}

// CheckSecretResetInput は、再設定の資格の確認の入力。Source は、無効な資格の拒否を記録するために使う。
type CheckSecretResetInput struct {
	Source     string
	Credential string
}

// CompleteSecretResetInput は、秘密の再設定の完了の入力。
type CompleteSecretResetInput struct {
	Source     string
	Credential string
	Secret     string // 新しい秘密
}

// ChangeSecretInput は、秘密の変更の入力。
type ChangeSecretInput struct {
	Caller  Caller
	Current string // 現在の秘密
	New     string // 新しい秘密
}

// RequestContactChangeInput は、連絡先の変更の求めの入力。
type RequestContactChangeInput struct {
	Caller        Caller
	CurrentSecret string // 現在の秘密
	NewContact    string // 新しい連絡先
	Language      string // 扱いは、RequestRegistrationInput と同じである
}

// CompleteContactChangeInput は、連絡先の変更の、確認の完了の入力。
// 置き換える利用者と、置き換わる先の連絡先を指す項目を、置かない(CC-15)。
type CompleteContactChangeInput struct {
	Caller     Caller
	Credential string // 変更の資格
}

// EditProfileInput は、編集の求めの入力。書き換える利用者を指す項目を、置かない(PF-14)。
type EditProfileInput struct {
	Caller      Caller
	Handle      string // 項目がない場合と、文字列でない場合は、空とする
	DisplayName string // 同上
}

// CurrentSessionInput は、現在のログイン状態を返す操作の入力。見分ける値を、求めない。
type CurrentSessionInput struct {
	Credential string
}

// FindPartnerInput は、相手の特定の入力。
type FindPartnerInput struct {
	Caller Caller
	Handle string
}

// SendMessageInput は、メッセージを送る操作の入力。
type SendMessageInput struct {
	Caller    Caller
	PartnerID string
	SendID    string
	Body      string
}

// ReadHistoryInput は、履歴を読む操作の入力。
type ReadHistoryInput struct {
	Caller    Caller
	PartnerID string
	// Before は、起点。前の結果の Next を、そのまま渡す。会話を開くときは、nil とする。
	// nil と、空の文字列を、区別する。空の文字列は、形式が正しくない起点である。
	Before *string
}

// HistoryOutput は、履歴を読む操作の結果。
type HistoryOutput struct {
	Messages []MessageOutput // 会話の順序(古いものが先)
	Next     string          // より古いメッセージを求める起点。なければ、空
	// Presence は、相手のプレゼンス。会話を開く取得(起点なし)で、会話が成立している場合にだけ、入れる。そのほかは、nil とする。
	Presence *PresenceOutput
	// Partner は、相手のプロフィール。入れる条件は、Presence と同じである。会話が成立していない相手のものを、渡さない(PF-15)。
	Partner *NumberedProfileOutput
}

// ListConversationsInput は、会話の一覧を取得する操作の入力。
type ListConversationsInput struct {
	Caller Caller
	// After は、起点。前の結果の Next を、そのまま渡す。最初の取得では、nil とする。
	// nil と、空の文字列を、区別する。空の文字列は、形式が正しくない起点である。
	After *string
}

// ConversationListOutput は、会話の一覧の結果。
type ConversationListOutput struct {
	Conversations []ConversationOutput  // 並びの順
	Next          string                // 続きを求める起点。続きがなければ、空
	Me            NumberedProfileOutput // 操作している利用者。続きの取得にも、入れる(ADR-0030)
}

// ConversationOutput は、操作した利用者から見た、1つの会話。
type ConversationOutput struct {
	Partner      NumberedProfileOutput
	LastPosition int64          // 最後のメッセージの位置
	LastSentAt   time.Time      // 最後のメッセージの送信の日時
	Presence     PresenceOutput // 相手のプレゼンス
}

// SubscribeInput は、配信を受け始める操作の入力。
type SubscribeInput struct {
	Caller Caller
}

// SweepInput は、定期的な処理の入力。項目を持たない。口のメソッドに、入力ポートの型を含めるために置く(ADR-0003)。
type SweepInput struct{}

// AdvancePresenceInput は、時間の経過を進める操作の入力。項目を持たない(SweepInput と同じ)。
type AdvancePresenceInput struct{}

// ProfileOutput は、利用者のプロフィール。連絡先を、含めない(RL-28)。
// ID は、相手を指定する値でもある(RL-D6)。
type ProfileOutput struct {
	ID          string
	Handle      string
	DisplayName string
}

// NumberedProfileOutput は、番号を添えたプロフィール。本人と、会話が成立している相手にだけ、渡す(PF-15)。
type NumberedProfileOutput struct {
	Profile ProfileOutput
	Seq     int64 // プロフィールが保存されるたびに増える番号。端末は、大きい方を採る(ADR-0030)
}

// SessionOutput は、ログイン状態。資格を、含めない。
type SessionOutput struct {
	SessionMark string // ログイン状態を見分ける値。タブが、以後の要求に付ける
	Me          NumberedProfileOutput
}

// LoginOutput は、ログインの結果。
type LoginOutput struct {
	Credential string // 新しい資格。ハンドラーは、Cookie にだけ入れる
	ExpiresAt  time.Time
	Session    SessionOutput
}

// MessageOutput は、端末へ渡すメッセージ。受け取る利用者から見た形である。
// 送信の完了の応答、履歴、配信の、3つで使う。
type MessageOutput struct {
	PartnerID string // この結果を受け取る利用者から見た、会話の相手
	Position  int64  // 保管した順の位置
	SenderID  string
	Body      string
	SentAt    time.Time
	SendID    string // 受け取る利用者が、送信者である場合にだけ、入れる。そのほかは、空
}

// PresenceOutput は、端末へ渡す、ある利用者のプレゼンス。
type PresenceOutput struct {
	UserID string
	Online bool
	Seq    uint64 // 状態が変わるたびに増える番号。端末は、大きい方を採る(ADR-0026)
}

// Notice は、端末へ届ける知らせ。
type Notice int

// 知らせの値。
const (
	NoticeSessionInvalidated Notice = iota + 1 // ログイン状態が、無効になった(RL-18)
)

// DeliverySink は、入力ポートが定義する、端末へ届ける口。
// ハンドラーが、配信の接続ごとに実装する。どの操作も、呼び出した側を、待たせない。
type DeliverySink interface {
	Deliver(out MessageOutput)
	DeliverPresence(out PresenceOutput)
	DeliverProfile(out NumberedProfileOutput)
	Notify(n Notice)
}

// Field は、登録、秘密の再設定、秘密の変更、プロフィールの編集の入力のうち、正しくない項目。
type Field int

// 項目の値。
const (
	FieldHandle Field = iota + 1
	FieldDisplayName
	FieldSecret // 再設定と変更では、新しい秘密
)

// Reason は、拒否の理由。
type Reason int

// 拒否の理由の値。
const (
	ReasonSessionInvalid       Reason = iota + 1 // ログイン状態がない、無効である、見分ける値が合わない(RL-25、RL-38)
	ReasonSendID                                 // 送信の識別子の形式が、正しくない(WS-D2)
	ReasonPartnerIsSelf                          // 自分自身を、相手に指定した(WS-07、WS-17、RL-22)
	ReasonPartnerNotFound                        // 相手が、存在しない。識別名の形式が、正しくない(WS-09、WS-17、RL-22)
	ReasonBodyInvalidChar                        // 本文が、使えない文字を含む(WS-08)
	ReasonBodyEmpty                              // 本文が、空である(WS-08)
	ReasonBodyTooLong                            // 本文が、長さの上限を超える(WS-08)
	ReasonContactInvalid                         // 申し込みの連絡先か、変更の、新しい連絡先が、正しくない(RL-05、CC-07)
	ReasonRegistrationInvalid                    // 確認のための資格が、無効である。理由を、区別しない(RL-08、CC-25)
	ReasonInputInvalid                           // 識別名、表示名、秘密が、正しくない(RL-05、SR-06、SR-14、PF-03)
	ReasonHandleTaken                            // 識別名が、使われている(RL-07、PF-04)
	ReasonLoginFailed                            // 照合の失敗。理由を、区別しない(RL-15)
	ReasonRateLimited                            // 上限を超えた。ログインの、連続した失敗を含む(RL-09、RL-16、RL-23)
	ReasonCursorInvalid                          // 起点の形式が、正しくない(CL-19)
	ReasonResetInvalid                           // 再設定の資格が、無効である。理由を、区別しない(SR-05)
	ReasonSecretMismatch                         // 秘密の変更か、連絡先の変更の求めで、現在の秘密が違う(SR-13、CC-06)
	ReasonContactChangeInvalid                   // 連絡先の変更の資格が、無効である。理由を、区別しない(CC-08、CC-10)
	ReasonContactUnchanged                       // 新しい連絡先が、今の連絡先と同じである(CC-07)
)

// RejectedError は、拒否を表すエラー。ユースケースが返す、これ以外のエラーは、すべて、処理の失敗である。
type RejectedError struct {
	Reason Reason
	Fields []Field // ReasonInputInvalid の場合の、正しくない項目のすべて
}

// Error は、エラーの文面を返す。入力の内容(本文、連絡先、秘密、資格など)を、含めない(WS-33、RL-26)。
func (e *RejectedError) Error() string {
	switch e.Reason {
	case ReasonSessionInvalid:
		return "拒否: ログイン状態がない。または、無効である"
	case ReasonSendID:
		return "拒否: 送信の識別子の形式が、正しくない"
	case ReasonPartnerIsSelf:
		return "拒否: 自分自身を、相手に指定した"
	case ReasonPartnerNotFound:
		return "拒否: 相手が、存在しない"
	case ReasonBodyInvalidChar:
		return "拒否: 本文が、使えない文字を含む"
	case ReasonBodyEmpty:
		return "拒否: 本文が、空である"
	case ReasonBodyTooLong:
		return "拒否: 本文が、長さの上限を超える"
	case ReasonContactInvalid:
		return "拒否: 連絡先が、正しくない"
	case ReasonRegistrationInvalid:
		return "拒否: 確認のための資格が、無効である"
	case ReasonInputInvalid:
		return "拒否: 入力が、正しくない"
	case ReasonHandleTaken:
		return "拒否: 識別名が、使われている"
	case ReasonLoginFailed:
		return "拒否: 照合に失敗した"
	case ReasonRateLimited:
		return "拒否: 上限を超えた"
	case ReasonCursorInvalid:
		return "拒否: 起点の形式が、正しくない"
	case ReasonResetInvalid:
		return "拒否: 再設定の資格が、無効である"
	case ReasonSecretMismatch:
		return "拒否: 現在の秘密が違う"
	case ReasonContactChangeInvalid:
		return "拒否: 連絡先の変更の資格が、無効である"
	case ReasonContactUnchanged:
		return "拒否: 新しい連絡先が、今の連絡先と同じである"
	default:
		return "拒否"
	}
}
