// Package outport は、出力ポート(ユースケースが、外側に求めるインターフェイス)を置く。
//
// 出力側の境界であり、ドメインの型を、そのまま使う(ADR-0003)。
// 置くのは、本スライスのフローが通過する境界のものだけである(WS-35)。
package outport

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

// UserDirectory は、利用者を引く。本スライスでは、固定ユーザー(WS-T1)が、背後にある。
type UserDirectory interface {
	// Find は、利用者を引く。見つからない場合は、found が false になる。
	Find(ctx context.Context, id domain.UserID) (user domain.User, found bool, err error)
	// List は、すべての利用者を返す。仮実装(WS-T2、WS-T3)のための操作であり、フェーズ1で取り除く。
	List(ctx context.Context) ([]domain.User, error)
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
	// 会話が成立していない場合は、空を返す。
	Latest(ctx context.Context, pair domain.Pair, limit int) ([]domain.Message, error)
}

// MessageSink は、出力ポートが定義する、端末へ届ける口。ユースケースが実装する。呼び出した側を、待たせない。
type MessageSink interface {
	Deliver(msg domain.Message)
}

// DeliveryRegistry は、配信の宛先を保持し、届ける。
type DeliveryRegistry interface {
	// Register は、口を、利用者に結び付けて、登録する。戻り値の関数は、登録を解除する。何度呼んでもよい。
	Register(user domain.UserID, sink MessageSink) (unregister func())
	// Deliver は、宛先の利用者に結び付いた、すべての口へ、メッセージを渡す。
	Deliver(recipients []domain.UserID, msg domain.Message)
}
