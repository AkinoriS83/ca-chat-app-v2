package usecase

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// Subscribe は、配信を受け始める(UC-09 基本フロー 3、UC-11 A1)。
type Subscribe struct {
	sessions outport.SessionStore
	events   outport.EventRecorder
	delivery outport.DeliveryRegistry
	now      func() time.Time
}

var _ inport.Subscribe = (*Subscribe)(nil)

// NewSubscribe は、Subscribe を作る。
func NewSubscribe(sessions outport.SessionStore, events outport.EventRecorder, delivery outport.DeliveryRegistry, now func() time.Time) *Subscribe {
	return &Subscribe{sessions: sessions, events: events, delivery: delivery, now: now}
}

// Execute は、sink を、操作している利用者と、ログイン状態に結び付けて、配信の宛先として登録し、登録を解除する関数を返す。
func (uc *Subscribe) Execute(ctx context.Context, in inport.SubscribeInput, sink inport.DeliverySink) (func(), error) {
	session, digest, err := resolveSession(ctx, uc.sessions, uc.events, uc.now(), in.Caller)
	if err != nil {
		return nil, err
	}
	unregister := uc.delivery.Register(session.User.ID, session.Mark,
		&sessionSink{viewer: session.User.ID, expiresAt: session.ExpiresAt, now: uc.now, sink: sink})

	// 登録の後に、もう一度、ログイン状態を引く。決定と、登録の間に、無効にされた場合に、口が残らないようにするためである(RL-18)。
	_, found, err := uc.sessions.Find(ctx, digest)
	if err != nil {
		unregister()
		return nil, fmt.Errorf("ログイン状態を、確かめ直せなかった: %w", err)
	}
	if !found {
		unregister()
		uc.events.Record(ctx, outport.Event{Kind: outport.EventSessionRejected, Source: in.Caller.Source})
		return nil, rejected(inport.ReasonSessionInvalid)
	}
	return unregister, nil
}

// sessionSink は、ハンドラーの口(inport.DeliverySink)を、出力ポートの口(outport.MessageSink)に包む。
// 端末へ届ける口の、2つの境界をつなぐ変換である(ADR-0007、ADR-0013)。
type sessionSink struct {
	viewer    domain.UserID // 登録した利用者
	expiresAt time.Time     // 登録したログイン状態の、有効期限
	now       func() time.Time
	sink      inport.DeliverySink
	notified  sync.Once // 知らせは、1度だけ渡す
}

var _ outport.MessageSink = (*sessionSink)(nil)

// Deliver は、メッセージを、登録した利用者から見た形に変換して、ハンドラーの口へ渡す。
//
// 有効期限を過ぎていれば、メッセージを渡さず、無効になったことを知らせる。配信は、期限の時点で止まる(RL-18)。
// メッセージの会話の2人に、登録した利用者が含まれない場合は、何もしない(AC-6)。
// 宛先の絞り込みは、SendMessage が行う。ここでの確認は、届ける時点の、最後の確認である(R-4)。
func (s *sessionSink) Deliver(msg domain.Message) {
	if !s.now().Before(s.expiresAt) {
		s.SessionInvalidated()
		return
	}
	out, ok := toMessageOutput(msg, s.viewer)
	if !ok {
		return
	}
	s.sink.Deliver(out)
}

// SessionInvalidated は、ログイン状態が無効になったことを、ハンドラーの口へ知らせる。
func (s *sessionSink) SessionInvalidated() {
	s.notified.Do(func() { s.sink.Notify(inport.NoticeSessionInvalidated) })
}
