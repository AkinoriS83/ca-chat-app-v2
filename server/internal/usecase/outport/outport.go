// Package outport は、出力ポート(ユースケースが、外側に求めるインターフェイス)を置く。
//
// 出力側の境界であり、ドメインの型を、そのまま使う(ADR-0003)。
// 置くのは、現にあるフローが通過する境界のものだけである(WS-35)。
package outport

import (
	"context"
	"errors"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

// UserStore は、利用者(プロフィール)を保管する。連絡先と、秘密を、扱わない。
//
// 返す User の更新の日時は、保管されている値である。利用者を返す、ほかの操作(AccountStore、SessionStore、ConversationDirectory)も、同じである。
type UserStore interface {
	// Find は、利用者を引く。見つからない場合は、found が false になる。
	Find(ctx context.Context, id domain.UserID) (user domain.User, found bool, err error)
	// FindByHandle は、識別名が、完全に一致する利用者を引く。
	FindByHandle(ctx context.Context, handle domain.Handle) (user domain.User, found bool, err error)
	// UpdateProfile は、1つの文で、user.ID の利用者の、識別名、表示名、更新の日時を、user のものに書き換える(ADR-0029)。
	//   - user.Handle が、ほかの利用者の識別名であれば、何も変えず、ErrHandleTaken を返す。その利用者自身の、今の識別名は、当たらない。
	//   - 利用者の行がない場合も、ErrHandleTaken を返す。呼ぶ側は、ログイン状態から決めた利用者を渡す。
	//   - 更新の日時は、user.UpdatedAt を、そのまま書く。保管されている値と比べず、時刻を取得しない。
	//   - 同じ利用者で、同時に呼ばれた場合は、順に行い、残るのは、後の呼び出しの、3つの値の組である。
	//   - 同じ識別名への、同時の書き込み(ほかの利用者の UpdateProfile、AccountStore.Register)があっても、その識別名の利用者は、
	//     1人だけである。書き換えられなかった呼び出しは、何も変えず、ErrHandleTaken か、そのほかの失敗を返す。
	//     失敗のエラーの文面は、識別名と表示名を含まない。
	//   - 失敗した場合は、何も変えない。連絡先、秘密、ログイン状態を、変えない。以前の値を、どこにも残さない(PF-16)。
	UpdateProfile(ctx context.Context, user domain.User) error
}

// 登録の完了(AccountStore.Register)と、プロフィールの書き換え(UserStore.UpdateProfile)の結果を表すエラー。
var (
	// ErrApplicationNotFound は、申し込みがない。または、その連絡先が、登録済みである。
	ErrApplicationNotFound = errors.New("outport: 申し込みがない。または、連絡先が、登録済みである")
	// ErrHandleTaken は、識別名が、使われている。
	ErrHandleTaken = errors.New("outport: 識別名が、使われている")
)

// 秘密の置き換え(AccountStore の ResetSecret、ChangeSecret)の結果を表すエラー。
var (
	// ErrResetNotFound は、再設定の資格の行がない。
	ErrResetNotFound = errors.New("outport: 再設定の資格がない")
	// ErrSecretChanged は、保管されている、変換した秘密が、照合に使った値と異なる。
	ErrSecretChanged = errors.New("outport: 保管されている秘密が、照合に使った値と異なる")
)

// 連絡先の置き換え(AccountStore.ReplaceContact)の結果を表すエラー。
var (
	// ErrContactChangeNotFound は、変更の資格の行がない。
	ErrContactChangeNotFound = errors.New("outport: 連絡先の変更の資格がない")
	// ErrContactTaken は、新しい連絡先が、ほかの利用者の連絡先である。
	ErrContactTaken = errors.New("outport: 新しい連絡先が、ほかの利用者の連絡先である")
)

// AccountStore は、利用者と、認証に必要な情報を保管する。扱うのは、登録の完了、ログインの照合、秘密の置き換え、連絡先の置き換えだけである。
//
// 秘密の置き換え(ResetSecret、ChangeSecret)は、1つのトランザクションで、変換した秘密を、to に書き換え、
// user のログイン状態を消して、消したものの、見分ける値を返す(ADR-0027)。どちらも、次を約束する。
//   - 保管されている、変換した秘密が、from と同じでなければ、何も変えず、ErrSecretChanged を返す。
//   - 途中で失敗した場合は、何も変えない。
//   - 秘密の照合と、有効期限を、判定しない。呼ぶ側は、user の排他(UserLock)の中で判定し、呼ぶ。
type AccountStore interface {
	// Find は、利用者のIDが一致するアカウントを引く。
	Find(ctx context.Context, id domain.UserID) (account domain.Account, found bool, err error)
	// FindByContact は、連絡先が一致するアカウントを引く。
	FindByContact(ctx context.Context, contact domain.Contact) (account domain.Account, found bool, err error)
	// Register は、1つのトランザクションで、申し込みを消し(使用済み)、利用者を作る。
	//   - 申し込みがない場合と、連絡先が登録済みの場合は、作らず、ErrApplicationNotFound を返す。
	//   - 識別名が使われている場合は、作らず、申し込みを残して、ErrHandleTaken を返す。
	//   - 同じ申し込み、または、同じ識別名で、同時に呼ばれた場合、成功するのは、1つだけである。
	//   - 同じ識別名への、同時の UserStore.UpdateProfile があっても、その識別名の利用者は、1人だけである。
	//   - 途中で失敗した場合は、利用者を作らず、申し込みを残す。
	Register(ctx context.Context, application domain.CredentialDigest, account domain.Account) error
	// ResetSecret は、再設定の資格を消し(使用済み)、秘密を置き換え、user の、すべてのログイン状態を消す。
	//   - 資格の行(変換した資格と、user が、ともに一致するもの)がなければ、何も変えず、ErrResetNotFound を返す。
	//   - ErrSecretChanged の場合は、資格の行も、残す。
	//   - 同じ資格で、同時に呼ばれた場合、成功するのは、1つだけである。
	ResetSecret(ctx context.Context, reset domain.CredentialDigest, user domain.UserID, from, to domain.SecretHash) (ended []domain.SessionMark, err error)
	// ChangeSecret は、秘密を置き換え、user のログイン状態を、keep のものを除いて消す。keep の行を、書き換えない。
	// 同じ from で、同時に呼ばれた場合、成功するのは、1つだけである。
	ChangeSecret(ctx context.Context, user domain.UserID, from, to domain.SecretHash, keep domain.CredentialDigest) (ended []domain.SessionMark, err error)
	// ReplaceContact は、1つのトランザクションで、変更の資格を消し(使用済み)、user の、再設定の資格を消し、
	// user の連絡先を置き換える(ADR-0028)。
	//   - 置き換わる先は、消した資格の行が持つ、新しい連絡先である(CC-15)。
	//   - 資格の行(変換した資格と、user が、ともに一致するもの)がなければ、何も変えず、ErrContactChangeNotFound を返す。
	//   - 新しい連絡先が、ほかの利用者の連絡先であれば、何も変えず(資格の行も、残す)、ErrContactTaken を返す。
	//   - 同じ資格で、同時に呼ばれた場合、成功するのは、1つだけである。
	//   - 同じ連絡先への、同時の書き込み(ほかの利用者の ReplaceContact、Register)があっても、その連絡先の利用者は、
	//     1人だけである。置き換えられなかった呼び出しは、何も変えず、ErrContactTaken か、そのほかの失敗を返す。
	//     失敗のエラーの文面は、連絡先を含まない。
	//   - 途中で失敗した場合は、何も変えない。
	//   - 秘密と、ログイン状態を、変えない。有効期限を、判定しない。呼ぶ側は、user の排他(UserLock)の中で判定し、呼ぶ。
	ReplaceContact(ctx context.Context, change domain.CredentialDigest, user domain.UserID) error
}

// ApplicationStore は、登録の申し込みを保管する。
type ApplicationStore interface {
	// Replace は、申し込みを保管する。同じ連絡先の申し込みがあれば、置き換える(以前の資格では、引けなくなる)。1つの操作として行う。
	Replace(ctx context.Context, app domain.Application) error
	// Find は、変換した資格が一致する申し込みを引く。有効期限を、判定しない。
	Find(ctx context.Context, digest domain.CredentialDigest) (app domain.Application, found bool, err error)
	// DeleteExpired は、有効期限が、at 以前の申し込みを消す。
	DeleteExpired(ctx context.Context, at time.Time) error
}

// ResetStore は、秘密の再設定の資格を保管する。
type ResetStore interface {
	// Replace は、資格を保管する。同じ利用者の資格があれば、置き換える(以前の資格では、引けなくなる)。1つの操作として行う。
	// 呼ぶ側は、利用者の排他(UserLock)の中で、案内を送る連絡先が、利用者の連絡先のままであることを確かめてから、呼ぶ(ADR-0028)。
	Replace(ctx context.Context, reset domain.SecretReset) error
	// Find は、変換した資格が一致するものを引く。有効期限を、判定しない。
	Find(ctx context.Context, digest domain.CredentialDigest) (reset domain.SecretReset, found bool, err error)
	// DeleteExpired は、有効期限が、at 以前のものを消す。
	DeleteExpired(ctx context.Context, at time.Time) error
}

// ContactChangeStore は、確認を待つ、連絡先の変更を保管する。
type ContactChangeStore interface {
	// Replace は、変更を保管する。同じ利用者の変更があれば、置き換える(以前の資格では、引けなくなる)。1つの操作として行う。
	Replace(ctx context.Context, change domain.ContactChange) error
	// Find は、変換した資格が一致するものを引く。有効期限と、利用者を、判定しない。
	Find(ctx context.Context, digest domain.CredentialDigest) (change domain.ContactChange, found bool, err error)
	// Delete は、user の変更を消す。なくても、失敗としない。
	Delete(ctx context.Context, user domain.UserID) error
	// DeleteExpired は、有効期限が、at 以前のものを消す。
	DeleteExpired(ctx context.Context, at time.Time) error
}

// UserLock は、利用者ごとの排他(ADR-0027)。
// 秘密を置き換える操作、連絡先を置き換える操作、ログイン状態の保管、再設定の資格の保管は、その利用者の排他の中で行う(ADR-0028)。この約束は、機械的に検査されない。
type UserLock interface {
	// Acquire は、user の排他を得る。ほかの要求が得ている間は、返されるか、ctx が終わるまで待つ。
	// ctx が終わった場合は、得ずに、失敗を返す。ほかの利用者の排他を、待たない。
	//
	// 戻り値の関数は、排他を返す。何度呼んでもよい。
	// 1つの要求が、同時に得るのは、1人の利用者の排他だけとする。得たまま、同じ利用者の排他を得ようとすると、止まる。
	Acquire(ctx context.Context, user domain.UserID) (release func(), err error)
}

// SessionStore は、ログイン状態を保管する。
type SessionStore interface {
	// Create は、ログイン状態を保管する。
	Create(ctx context.Context, digest domain.CredentialDigest, session domain.Session) error
	// Find は、変換した資格が一致するログイン状態を引く。有効期限を、判定しない。
	Find(ctx context.Context, digest domain.CredentialDigest) (session domain.Session, found bool, err error)
	// Delete は、ログイン状態を消し、消したものを返す。
	Delete(ctx context.Context, digest domain.CredentialDigest) (session domain.Session, found bool, err error)
	// DeleteExpired は、有効期限が、at 以前のログイン状態を消し、消したものの、見分ける値を返す。
	DeleteExpired(ctx context.Context, at time.Time) ([]domain.SessionMark, error)
}

// MessageStore は、メッセージと、会話を保管する。
type MessageStore interface {
	// FindBySend は、送信者と、送信の識別子が同じメッセージを、既に保管していれば、返す(WS-D2)。
	FindBySend(ctx context.Context, sender domain.UserID, sendID domain.SendID) (msg domain.Message, found bool, err error)
	// Save は、会話がなければ成立させ、メッセージを保管する。1つのトランザクションで行う。
	// 保管したメッセージの Position は、会話ごとの、1から始まる連番とする。保管した順に、1ずつ増え、同時の保管でも、重複しない。
	// 同じ送信を、既に保管していた場合は、新たに保管せず、最初に保管したメッセージを返し、created は false になる。
	Save(ctx context.Context, draft domain.Draft) (msg domain.Message, created bool, err error)
	// Latest は、会話の、最新のメッセージから遡って、limit 件までを、会話の順序(古いものが先)で返す。
	// before を指定した場合は、位置が、before より小さいメッセージだけを、対象とする。その位置のメッセージは、なくてもよい。
	// before が nil の場合は、起点がない。会話が成立していない場合は、空を返す。
	Latest(ctx context.Context, pair domain.Pair, before *int64, limit int) ([]domain.Message, error)
}

// ConversationDirectory は、会話の一覧と、会話の相手を引く。
type ConversationDirectory interface {
	// List は、user が含まれる、成立している会話だけを、user から見た形で返す。
	//   - 並びは、最後のメッセージの送信の日時、相手のIDの順に比べ、どちらも、大きい方を先とする。
	//     最後のメッセージは、位置が最も大きいものである。
	//   - after を指定した場合は、並びの値が、after より後ろにあるものだけを返す。after と同じ値の会話は、含めない。
	//     after が指す会話は、なくてもよい。after が nil の場合は、起点がない。
	//   - limit 件までを返す。ない場合は、空を返す。
	List(ctx context.Context, user domain.UserID, after *domain.ConversationRank, limit int) ([]domain.Conversation, error)
	// Partners は、user と、会話が成立している、すべての利用者のIDを返す。件数を、限らない。
	// 順は、定めない。同じ利用者を、重ねて返さず、user を含めない。ない場合は、空を返す。
	Partners(ctx context.Context, user domain.UserID) ([]domain.UserID, error)
}

// SecretHasher は、秘密を、復元できない形に変換し、照合する(ADR-0012)。
// 変換と照合は、計算の枠を得てから行う。枠を得ずに、計算する操作は、ない。
type SecretHasher interface {
	// Acquire は、計算の枠を、1つ得る。空きがなければ、空くか、ctx が終わるまで待つ。
	Acquire(ctx context.Context) (HashSlot, error)
}

// HashSlot は、計算の枠。
type HashSlot interface {
	// Hash は、秘密を変換する。呼ぶたびに、新しいソルトを作る。
	Hash(secret domain.Secret) (domain.SecretHash, error)
	// Verify は、保管した値の、計算の量と、ソルトで変換し、かかる時間が、一致する位置に依らない比べ方で、比べる。
	Verify(secret string, hash domain.SecretHash) (matched bool, err error)
	// Spend は、アカウントがない場合のために、今の計算の量で、1回の計算を行い、結果を捨てる。
	Spend(secret string)
	// Release は、枠を返す。何度呼んでもよい。
	Release()
}

// GuidanceSender は、連絡先へ、案内を送る(ADR-0014、ADR-0018)。行き先と、文面は、アダプターが組み立てる。
//
// 件名と本文は、language の言語で書く。失敗を返す場合は、エラーの文面に、言語を、language=ja、language=en の形で含める。
// 宛先と資格は、含めない。
type GuidanceSender interface {
	// SendRegistration は、登録を続けるための案内を送る。credential は、行き先に含める資格である。
	SendRegistration(ctx context.Context, to domain.Contact, language domain.Language, credential domain.Credential, expiresAt time.Time) error
	// SendAlreadyRegistered は、登録済みであることを伝える案内を送る。
	SendAlreadyRegistered(ctx context.Context, to domain.Contact, language domain.Language) error
	// SendSecretReset は、秘密の再設定を続けるための案内を送る。credential は、行き先に含める資格である。
	SendSecretReset(ctx context.Context, to domain.Contact, language domain.Language, credential domain.Credential, expiresAt time.Time) error
	// SendContactChange は、連絡先の変更を続けるための案内を、新しい連絡先へ送る。credential は、行き先に含める資格である。
	SendContactChange(ctx context.Context, to domain.Contact, language domain.Language, credential domain.Credential, expiresAt time.Time) error
}

// RateLimiter は、頻度の上限を数える(ADR-0015)。
// 数えるのは、at から遡って、Window の間(at-Window より後)に加えた時刻である。
type RateLimiter interface {
	// Take は、keys のすべてが、上限に達していない場合にだけ、すべてに、at を加える。
	// 達しているものがあれば、何も加えず、keys の順で、最初のものを返す(ok は false)。1つの操作として行う。
	Take(ctx context.Context, at time.Time, keys ...domain.RateKey) (ok bool, exceeded domain.RateKey, err error)
	// Check は、Take と同じ判定だけを行い、加えない。
	Check(ctx context.Context, at time.Time, keys ...domain.RateKey) (ok bool, exceeded domain.RateKey, err error)
	// Add は、判定せずに、keys のすべてに、at を加える。
	Add(ctx context.Context, at time.Time, keys ...domain.RateKey) error
	// Reset は、key の数を消す。
	Reset(ctx context.Context, key domain.RateKey) error
	// Purge は、Window を過ぎた時刻と、空になった単位を、すべて消す。
	Purge(ctx context.Context, at time.Time) error
}

// EventKind は、記録する出来事の種類(仕様「記録」)。
type EventKind int

// 出来事の種類の値。
const (
	EventLoginSucceeded         EventKind = iota + 1 // ログインの成功
	EventLoginFailed                                 // 照合の失敗
	EventLogout                                      // ログアウト
	EventRegistrationCompleted                       // 登録の完了
	EventSessionRejected                             // ログイン状態がない、または、無効な操作の拒否
	EventRateLimited                                 // 上限の超過
	EventGuidanceFailed                              // 案内の送信の失敗
	EventPresenceDeliveryFailed                      // プレゼンスの変化を届ける処理の失敗(PS-15)
	EventSecretResetCompleted                        // 秘密の再設定の完了
	EventSecretResetRejected                         // 無効な、再設定の資格を示した要求の拒否
	EventSecretChanged                               // 秘密の変更
	EventSecretChangeFailed                          // 秘密の変更での、現在の秘密の照合の失敗
	EventContactChangeFailed                         // 連絡先の変更の求めでの、現在の秘密の照合の失敗
	EventContactChanged                              // 連絡先の置き換え
	EventContactChangeRejected                       // 無効な、連絡先の変更の資格を示した要求の拒否
	EventProfileChanged                              // プロフィールの変更(PF-D4)
	EventProfileDeliveryFailed                       // プロフィールの変更を届ける処理の失敗(PF-19)
)

// Event は、記録する出来事。入力の内容(連絡先、秘密、資格、表示名と識別名)を入れる項目を、持たない(RL-27、RL-D7、PF-16)。
type Event struct {
	Kind   EventKind
	Source string        // 送信元。要求に依らない出来事では、空
	User   domain.UserID // 分かる場合。分からない場合は、空
	Limit  string        // 上限の超過の場合の、上限の名前
	Err    error         // 処理の失敗(案内の送信、プレゼンスの変化と、プロフィールの変更を届ける処理)の場合の、エラー
	// Profile は、プロフィールの変更の場合の、変えた項目。
	Profile domain.ProfileChange
}

// EventRecorder は、出来事を記録する。
type EventRecorder interface {
	// Record は、出来事を、発生時刻とともに記録する。失敗を返さない。
	Record(ctx context.Context, event Event)
}

// MessageSink は、出力ポートが定義する、端末へ届ける口。ユースケースが実装する。呼び出した側を、待たせない。
type MessageSink interface {
	// Deliver は、メッセージを届ける。
	Deliver(msg domain.Message)
	// DeliverPresence は、ほかの利用者のプレゼンスの変化を届ける。
	DeliverPresence(p domain.UserPresence)
	// DeliverProfile は、利用者(本人か、ほかの利用者)のプロフィールの変更を届ける。
	DeliverProfile(user domain.User)
	// SessionInvalidated は、ログイン状態が無効になったことを届ける。
	SessionInvalidated()
}

// PresenceStep は、利用者の状態の変わり方。ユースケースが、ドメインの変わり方に、時刻と、出来事の値を入れて作る(ADR-0024)。
// 次の状態と、変化があったか(番号が進んだか)を返す。
//
// 配信のアダプターが、排他の中で呼ぶ。このため、出力ポートを呼ばず、待つ処理を行わない。
// また、同じ状態には、同じ結果を返す。この約束は、機械的に検査されない。
type PresenceStep func(current domain.Presence) (next domain.Presence, changed bool)

// DeliveryRegistry は、配信の宛先と、利用者ごとの状態(オンラインかどうかと、猶予)を保持し、届ける。
//
// 状態は、渡された関数が決める。実装は、状態の中を見て判定せず、時刻を取得しない(ADR-0024)。
// 状態を変える操作は、口の増減、関数の実行、返った状態への置き換えを、1つの操作として行い、
// 置き換えた後の状態(after)と、関数が返した、変化があったか(changed)を、そのまま返す。変化を届けるのは、呼び出した側である。
type DeliveryRegistry interface {
	// Register は、口を、利用者と、ログイン状態に結び付けて、登録し、user の状態に、step を当てる。
	//
	// 戻り値の関数は、その口の登録を解除し、user の状態に、渡された step を当てる。何度呼んでもよい。
	// 既に除かれた口(2度目の呼び出し、無効にする操作の後)では、step を当てず、changed は false になる。
	Register(user domain.UserID, session domain.SessionMark, sink MessageSink, step PresenceStep) (
		unregister func(step PresenceStep) (after domain.Presence, changed bool), after domain.Presence, changed bool)
	// Deliver は、宛先の利用者に結び付いた、すべての口へ、メッセージを渡す。失敗を返さない。
	Deliver(recipients []domain.UserID, msg domain.Message)
	// DeliverPresence は、宛先の利用者に結び付いた、すべての口へ、プレゼンスの変化を渡す。失敗を返さない。
	DeliverPresence(recipients []domain.UserID, p domain.UserPresence)
	// DeliverProfile は、宛先の利用者に結び付いた、すべての口へ、プロフィールの変更を渡す。失敗を返さない。
	DeliverProfile(recipients []domain.UserID, user domain.User)
	// Invalidate は、session に結び付いた、すべての口へ、無効になったことを届けて、登録を解除し、user の状態に、step を当てる。
	// user は、session の利用者である。口がない場合も、step を当てる。
	Invalidate(user domain.UserID, session domain.SessionMark, step PresenceStep) (after domain.Presence, changed bool)
	// InvalidateExpired は、有効期限を過ぎた sessions に結び付いた、すべての口へ、無効になったことを届け、登録を解除する。
	// 状態を、変えない。状態の中の、有効期限を過ぎた登録は、時間の経過の変わり方が除く。
	InvalidateExpired(sessions []domain.SessionMark)
	// AdvancePresence は、保持している、すべての利用者の状態に、step を当て、変化があった利用者と、その状態を返す。
	AdvancePresence(step PresenceStep) (changed map[domain.UserID]domain.Presence)
	// Presences は、保持している状態を、そのまま返す。時刻で、判定しない。状態のない利用者は、何もない値とする。
	Presences(users []domain.UserID) map[domain.UserID]domain.Presence
}
