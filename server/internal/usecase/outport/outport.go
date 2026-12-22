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

// UserDirectory は、利用者(プロフィール)を引く。連絡先と、秘密を、扱わない。
type UserDirectory interface {
	// Find は、利用者を引く。見つからない場合は、found が false になる。
	Find(ctx context.Context, id domain.UserID) (user domain.User, found bool, err error)
	// FindByHandle は、識別名が、完全に一致する利用者を引く。
	FindByHandle(ctx context.Context, handle domain.Handle) (user domain.User, found bool, err error)
}

// 登録の完了(AccountStore.Register)の結果を表すエラー。
var (
	// ErrApplicationNotFound は、申し込みがない。または、その連絡先が、登録済みである。
	ErrApplicationNotFound = errors.New("outport: 申し込みがない。または、連絡先が、登録済みである")
	// ErrHandleTaken は、識別名が、使われている。
	ErrHandleTaken = errors.New("outport: 識別名が、使われている")
)

// AccountStore は、利用者と、認証に必要な情報を保管する。扱うのは、登録の完了と、ログインの照合だけである。
type AccountStore interface {
	// FindByContact は、連絡先が一致するアカウントを引く。
	FindByContact(ctx context.Context, contact domain.Contact) (account domain.Account, found bool, err error)
	// Register は、1つのトランザクションで、申し込みを消し(使用済み)、利用者を作る。
	//   - 申し込みがない場合と、連絡先が登録済みの場合は、作らず、ErrApplicationNotFound を返す。
	//   - 識別名が使われている場合は、作らず、申し込みを残して、ErrHandleTaken を返す。
	//   - 同じ申し込み、または、同じ識別名で、同時に呼ばれた場合、成功するのは、1つだけである。
	//   - 途中で失敗した場合は、利用者を作らず、申し込みを残す。
	Register(ctx context.Context, application domain.CredentialDigest, account domain.Account) error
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
)

// Event は、記録する出来事。入力の内容(連絡先、秘密、資格)を入れる項目を、持たない(RL-27、RL-D7)。
type Event struct {
	Kind   EventKind
	Source string        // 送信元。要求に依らない出来事では、空
	User   domain.UserID // 分かる場合。分からない場合は、空
	Limit  string        // 上限の超過の場合の、上限の名前
	Err    error         // 処理の失敗(案内の送信、プレゼンスの変化を届ける処理)の場合の、エラー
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
	// SessionInvalidated は、ログイン状態が無効になったことを届ける。
	SessionInvalidated()
}

// DeliveryRegistry は、配信の宛先を保持し、届ける。
type DeliveryRegistry interface {
	// Register は、口を、利用者と、ログイン状態に結び付けて、登録する。戻り値の関数は、登録を解除する。何度呼んでもよい。
	Register(user domain.UserID, session domain.SessionMark, sink MessageSink) (unregister func())
	// Deliver は、宛先の利用者に結び付いた、すべての口へ、メッセージを渡す。失敗を返さない。
	Deliver(recipients []domain.UserID, msg domain.Message)
	// Invalidate は、sessions に結び付いた、すべての口へ、無効になったことを届け、登録を解除する。失敗を返さない。
	Invalidate(sessions []domain.SessionMark)
}
