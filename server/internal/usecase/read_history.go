package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// historyLimit は、会話を開いたときに返す、メッセージの件数(仕様「値」)。
const historyLimit = 50

// ReadHistory は、会話を開いて、履歴を読む(UC-11)。
type ReadHistory struct {
	sessions outport.SessionStore
	events   outport.EventRecorder
	users    outport.UserDirectory
	store    outport.MessageStore
	now      func() time.Time
}

var _ inport.ReadHistory = (*ReadHistory)(nil)

// NewReadHistory は、ReadHistory を作る。
func NewReadHistory(sessions outport.SessionStore, events outport.EventRecorder, users outport.UserDirectory,
	store outport.MessageStore, now func() time.Time) *ReadHistory {
	return &ReadHistory{sessions: sessions, events: events, users: users, store: store, now: now}
}

// Execute は、操作している利用者と、相手の間の会話の、最新のメッセージを、会話の順序で返す。
//
// 会話が成立していない場合は、空の結果を返す。会話は、成立させない(WS-05)。
func (uc *ReadHistory) Execute(ctx context.Context, in inport.ReadHistoryInput) ([]inport.MessageOutput, error) {
	session, _, err := resolveSession(ctx, uc.sessions, uc.events, uc.now(), in.Caller)
	if err != nil {
		return nil, err
	}
	actor := session.User
	pair, err := resolveConversation(ctx, uc.users, actor, in.PartnerID)
	if err != nil {
		return nil, err
	}
	msgs, err := uc.store.Latest(ctx, pair, nil, historyLimit)
	if err != nil {
		return nil, fmt.Errorf("履歴を取得できなかった: %w", err)
	}
	outs := make([]inport.MessageOutput, 0, len(msgs))
	for _, msg := range msgs {
		out, ok := toMessageOutput(msg, actor.ID)
		if !ok {
			// 保管が、操作している利用者を含まない会話のメッセージを返した。渡さずに、失敗とする(WS-30)。
			return nil, errors.New("取得したメッセージの会話に、操作している利用者が含まれていない")
		}
		outs = append(outs, out)
	}
	return outs, nil
}
