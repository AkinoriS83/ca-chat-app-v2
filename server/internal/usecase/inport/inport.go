// Package inport は、入力ポート(ハンドラーが呼ぶ口、配信でハンドラーが実装する口と、受け渡すデータ構造)を置く。
//
// 入力側の境界であり、サーバーの中のパッケージを、import しない。手順を、置かない(ADR-0003)。
// どの口のメソッドも、引数か戻り値に、このパッケージが定義する型を含む。
// 入力ポートを import できないパッケージが、口を実装できないようにするためである。
package inport

import (
	"context"
	"time"
)

// ListUsers は、固定ユーザーの一覧を返す。仮実装(WS-T2、WS-T3)のための口であり、フェーズ1で取り除く。
type ListUsers interface {
	Execute(ctx context.Context) ([]UserOutput, error)
}

// SendMessage は、メッセージを送る(UC-09)。
type SendMessage interface {
	Execute(ctx context.Context, in SendMessageInput) (MessageOutput, error)
}

// ReadHistory は、会話を開いて、履歴を読む(UC-11)。
type ReadHistory interface {
	Execute(ctx context.Context, in ReadHistoryInput) ([]MessageOutput, error)
}

// Subscribe は、配信を受け始める。
type Subscribe interface {
	// Execute は、sink を、操作している利用者の、配信の宛先として登録する。
	// 戻り値の関数は、登録を解除する。何度呼んでもよい。
	Execute(ctx context.Context, in SubscribeInput, sink DeliverySink) (cancel func(), err error)
}

// SendMessageInput は、メッセージを送る操作の入力。Identity は、端末が示した、仮の身元である(WS-D7)。
type SendMessageInput struct {
	Identity  string
	PartnerID string
	SendID    string
	Body      string
}

// ReadHistoryInput は、履歴を読む操作の入力。
type ReadHistoryInput struct {
	Identity  string
	PartnerID string
}

// SubscribeInput は、配信を受け始める操作の入力。
type SubscribeInput struct {
	Identity string
}

// UserOutput は、利用者。仮実装の一覧のための結果であり、フェーズ1で取り除く。
type UserOutput struct {
	ID          string
	DisplayName string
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

// DeliverySink は、入力ポートが定義する、端末へ届ける口。
// ハンドラーが、配信の接続ごとに実装する。呼び出した側を、待たせない。
type DeliverySink interface {
	Deliver(out MessageOutput)
}

// Reason は、拒否の理由。
type Reason int

// 拒否の理由の値。
const (
	ReasonIdentity        Reason = iota + 1 // 仮の身元がない。固定ユーザーでない(WS-21)
	ReasonSendID                            // 送信の識別子の形式が、正しくない(WS-D2)
	ReasonPartnerIsSelf                     // 自分自身を、相手に指定した(WS-07、WS-17)
	ReasonPartnerNotFound                   // 相手が、存在しない(WS-09、WS-17)
	ReasonBodyInvalidChar                   // 本文が、使えない文字を含む(WS-08)
	ReasonBodyEmpty                         // 本文が、空である(WS-08)
	ReasonBodyTooLong                       // 本文が、長さの上限を超える(WS-08)
)

// RejectedError は、拒否を表すエラー。ユースケースが返す、これ以外のエラーは、すべて、処理の失敗である。
type RejectedError struct {
	Reason Reason
}

// Error は、エラーの文面を返す。入力の内容(本文など)を、含めない(WS-33)。
func (e *RejectedError) Error() string {
	switch e.Reason {
	case ReasonIdentity:
		return "拒否: 仮の身元が、正しくない"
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
	default:
		return "拒否"
	}
}
