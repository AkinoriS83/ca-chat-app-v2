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

// historyLimit は、1回に返す、メッセージの件数(仕様「値」)。
const historyLimit = 50

// ReadHistory は、会話を開いて、履歴を読む。起点があれば、より古いメッセージへ遡る(UC-11)。
type ReadHistory struct {
	sessions outport.SessionStore
	events   outport.EventRecorder
	users    outport.UserDirectory
	store    outport.MessageStore
	delivery outport.DeliveryRegistry
	now      func() time.Time
}

var _ inport.ReadHistory = (*ReadHistory)(nil)

// NewReadHistory は、ReadHistory を作る。
func NewReadHistory(sessions outport.SessionStore, events outport.EventRecorder, users outport.UserDirectory,
	store outport.MessageStore, delivery outport.DeliveryRegistry, now func() time.Time) *ReadHistory {
	return &ReadHistory{sessions: sessions, events: events, users: users, store: store, delivery: delivery, now: now}
}

// Execute は、操作している利用者と、相手の間の会話の、最新の(起点があれば、起点より前の)メッセージを、会話の順序で返す。
//
// 判定は、ログイン状態、起点の形式、相手の順に行う(仕様「判定の順序」)。
// 会話が成立していない場合は、空の結果を返す。会話は、成立させない(WS-05)。
// 続きの有無を知るために、上限より1件多く求め、多い1件(最も古いもの)は、返さない。
//
// 会話を開く取得(起点なし)には、会話が成立している場合に限り、相手のプレゼンスと、番号のあるプロフィールを添える(PS-09、PS-13、PF-10、PF-15)。
// 会話は、最初のメッセージの保管と同時に成立するため、メッセージが1件以上あることで、成立していると分かる。
func (uc *ReadHistory) Execute(ctx context.Context, in inport.ReadHistoryInput) (inport.HistoryOutput, error) {
	session, _, err := resolveSession(ctx, uc.sessions, uc.events, uc.now(), in.Caller)
	if err != nil {
		return inport.HistoryOutput{}, err
	}
	actor := session.User
	var before *int64
	if in.Before != nil {
		position, ok := parsePositionCursor(*in.Before)
		if !ok {
			return inport.HistoryOutput{}, rejected(inport.ReasonCursorInvalid)
		}
		before = &position
	}
	pair, partner, err := resolveConversation(ctx, uc.users, actor, in.PartnerID)
	if err != nil {
		return inport.HistoryOutput{}, err
	}
	msgs, err := uc.store.Latest(ctx, pair, before, historyLimit+1)
	if err != nil {
		return inport.HistoryOutput{}, fmt.Errorf("履歴を取得できなかった: %w", err)
	}
	more := len(msgs) > historyLimit
	if more {
		msgs = msgs[len(msgs)-historyLimit:]
	}
	outs := make([]inport.MessageOutput, 0, len(msgs))
	for _, msg := range msgs {
		out, ok := toMessageOutput(msg, actor.ID)
		if !ok {
			// 保管が、操作している利用者を含まない会話のメッセージを返した。渡さずに、失敗とする(WS-30)。
			return inport.HistoryOutput{}, errors.New("取得したメッセージの会話に、操作している利用者が含まれていない")
		}
		outs = append(outs, out)
	}
	result := inport.HistoryOutput{Messages: outs}
	if more {
		// 次の起点は、返すものの、最も古いメッセージの位置である。
		result.Next = formatPositionCursor(outs[0].Position)
	}
	if before == nil && len(outs) > 0 {
		presence := toPresenceOutput(userPresence(partner.ID, uc.delivery.Presences([]domain.UserID{partner.ID})[partner.ID]))
		profile := toNumberedProfileOutput(partner)
		result.Presence, result.Partner = &presence, &profile
	}
	return result, nil
}
