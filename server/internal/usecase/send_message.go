package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// SendMessage は、メッセージを送る(UC-09)。
type SendMessage struct {
	sessions outport.SessionStore
	events   outport.EventRecorder
	users    outport.UserDirectory
	store    outport.MessageStore
	delivery outport.DeliveryRegistry
	now      func() time.Time
}

var _ inport.SendMessage = (*SendMessage)(nil)

// NewSendMessage は、SendMessage を作る。
func NewSendMessage(sessions outport.SessionStore, events outport.EventRecorder, users outport.UserDirectory,
	store outport.MessageStore, delivery outport.DeliveryRegistry, now func() time.Time) *SendMessage {
	return &SendMessage{sessions: sessions, events: events, users: users, store: store, delivery: delivery, now: now}
}

// Execute は、メッセージを保管し、会話の2人に配信して、送信者から見たメッセージを返す。
//
// 判定の順序は、WS-D2 が定める。同じ送信かどうかを、操作している利用者を決めた後、相手と本文を検証する前に、判定する。
func (uc *SendMessage) Execute(ctx context.Context, in inport.SendMessageInput) (inport.MessageOutput, error) {
	// 1. 操作している利用者を決める。
	session, _, err := resolveSession(ctx, uc.sessions, uc.events, uc.now(), in.Caller)
	if err != nil {
		return inport.MessageOutput{}, err
	}
	actor := session.User

	// 2. 送信の識別子の形式を検証する。
	sendID, err := domain.NewSendID(in.SendID)
	if err != nil {
		if errors.Is(err, domain.ErrSendIDInvalid) {
			return inport.MessageOutput{}, rejected(inport.ReasonSendID)
		}
		return inport.MessageOutput{}, fmt.Errorf("送信の識別子を検証できなかった: %w", err)
	}

	// 3. 同じ送信を、既に保管していれば、そのメッセージを返す。相手と本文は、検証しない。配信も、行わない。
	existing, found, err := uc.store.FindBySend(ctx, actor.ID, sendID)
	if err != nil {
		return inport.MessageOutput{}, fmt.Errorf("同じ送信を、保管しているかを確かめられなかった: %w", err)
	}
	if found {
		return uc.outputFor(existing, actor.ID)
	}

	// 4. 会話を決める。
	pair, err := resolveConversation(ctx, uc.users, actor, in.PartnerID)
	if err != nil {
		return inport.MessageOutput{}, err
	}

	// 5. 本文を検証する。
	body, err := domain.NewBody(in.Body)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrBodyInvalidChar):
			return inport.MessageOutput{}, rejected(inport.ReasonBodyInvalidChar)
		case errors.Is(err, domain.ErrBodyEmpty):
			return inport.MessageOutput{}, rejected(inport.ReasonBodyEmpty)
		case errors.Is(err, domain.ErrBodyTooLong):
			return inport.MessageOutput{}, rejected(inport.ReasonBodyTooLong)
		}
		return inport.MessageOutput{}, fmt.Errorf("本文を検証できなかった: %w", err)
	}

	// 6. 保管する。失敗した場合は、完了を返さず、配信を行わない(WS-27)。
	msg, created, err := uc.store.Save(ctx, domain.Draft{Pair: pair, Sender: actor.ID, Body: body, SendID: sendID})
	if err != nil {
		return inport.MessageOutput{}, fmt.Errorf("メッセージを保管できなかった: %w", err)
	}

	// 7. 新たに保管した場合に、会話の2人を宛先として、配信する。ほかの利用者を、宛先に含めない(WS-31)。
	//    送信者を含めるのは、送信者の、ほかの端末に届けるためである(WS-D5)。
	if created {
		uc.delivery.Deliver([]domain.UserID{msg.Pair.Low(), msg.Pair.High()}, msg)
	}

	// 8. 送信者から見た形で返す。
	return uc.outputFor(msg, actor.ID)
}

func (uc *SendMessage) outputFor(msg domain.Message, actor domain.UserID) (inport.MessageOutput, error) {
	out, ok := toMessageOutput(msg, actor)
	if !ok {
		// 保管が、送信者を含まない会話のメッセージを返した。出力ポートの約束に反する。
		return inport.MessageOutput{}, errors.New("保管したメッセージの会話に、送信者が含まれていない")
	}
	return out, nil
}
