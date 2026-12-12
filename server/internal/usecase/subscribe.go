package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// Subscribe は、配信を受け始める(UC-09 基本フロー 3、UC-11 A1)。
type Subscribe struct {
	users    outport.UserDirectory
	delivery outport.DeliveryRegistry
}

var _ inport.Subscribe = (*Subscribe)(nil)

// NewSubscribe は、Subscribe を作る。
func NewSubscribe(users outport.UserDirectory, delivery outport.DeliveryRegistry) *Subscribe {
	return &Subscribe{users: users, delivery: delivery}
}

// Execute は、sink を、操作している利用者の、配信の宛先として登録し、登録を解除する関数を返す。
func (uc *Subscribe) Execute(ctx context.Context, in inport.SubscribeInput, sink inport.DeliverySink) (func(), error) {
	actor, err := resolveActor(ctx, uc.users, in.Identity)
	if err != nil {
		return nil, err
	}
	return uc.delivery.Register(actor.ID, &viewerSink{viewer: actor.ID, sink: sink}), nil
}

// viewerSink は、ハンドラーの口(inport.DeliverySink)を、出力ポートの口(outport.MessageSink)に包む。
// 端末へ届ける口の、2つの境界をつなぐ変換である(ADR-0007)。
type viewerSink struct {
	viewer domain.UserID // 登録した利用者
	sink   inport.DeliverySink
}

var _ outport.MessageSink = (*viewerSink)(nil)

// Deliver は、メッセージを、登録した利用者から見た形に変換して、ハンドラーの口へ渡す。
//
// メッセージの会話の2人に、登録した利用者が含まれない場合は、何もしない(AC-6)。
// 宛先の絞り込みは、SendMessage が行う。ここでの確認は、届ける時点の、最後の確認である(R-4)。
func (s *viewerSink) Deliver(msg domain.Message) {
	out, ok := toMessageOutput(msg, s.viewer)
	if !ok {
		return
	}
	s.sink.Deliver(out)
}
