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

// conversationListLimit は、一覧で、1回に返す会話の件数(仕様「値」)。
const conversationListLimit = 50

// ListConversations は、会話の一覧を、並びの順に返す(UC-10)。
type ListConversations struct {
	sessions      outport.SessionStore
	events        outport.EventRecorder
	conversations outport.ConversationDirectory
	now           func() time.Time
}

var _ inport.ListConversations = (*ListConversations)(nil)

// NewListConversations は、ListConversations を作る。
func NewListConversations(sessions outport.SessionStore, events outport.EventRecorder,
	conversations outport.ConversationDirectory, now func() time.Time) *ListConversations {
	return &ListConversations{sessions: sessions, events: events, conversations: conversations, now: now}
}

// Execute は、操作している利用者が参加する会話を、並びの順に、50件まで返す。起点があれば、その後ろを返す。
//
// 判定は、ログイン状態、起点の形式の順に行う(仕様「判定の順序」)。
// 返す会話は、操作している利用者で決める。起点は、並びの中の位置としてだけ使い、認可には使わない(ADR-0019)。
// 続きの有無を知るために、上限より1件多く求め、多い1件は、返さない。
func (uc *ListConversations) Execute(ctx context.Context, in inport.ListConversationsInput) (inport.ConversationListOutput, error) {
	session, _, err := resolveSession(ctx, uc.sessions, uc.events, uc.now(), in.Caller)
	if err != nil {
		return inport.ConversationListOutput{}, err
	}
	actor := session.User
	var after *domain.ConversationRank
	if in.After != nil {
		rank, ok := parseRankCursor(*in.After)
		if !ok {
			return inport.ConversationListOutput{}, rejected(inport.ReasonCursorInvalid)
		}
		after = &rank
	}
	convs, err := uc.conversations.List(ctx, actor.ID, after, conversationListLimit+1)
	if err != nil {
		return inport.ConversationListOutput{}, fmt.Errorf("会話の一覧を取得できなかった: %w", err)
	}
	more := len(convs) > conversationListLimit
	if more {
		convs = convs[:conversationListLimit]
	}
	outs := make([]inport.ConversationOutput, 0, len(convs))
	for _, c := range convs {
		if c.Partner.ID == actor.ID || c.Partner.ID == "" {
			// 保管が、操作している利用者から見た形でない会話を返した。渡さずに、失敗とする。
			return inport.ConversationListOutput{}, errors.New("取得した会話の相手が、正しくない")
		}
		outs = append(outs, inport.ConversationOutput{
			Partner:      toProfileOutput(c.Partner),
			LastPosition: c.LastPosition,
			LastSentAt:   c.LastSentAt,
		})
	}
	result := inport.ConversationListOutput{Conversations: outs}
	if more {
		// 次の起点は、返すものの、並びの最後の会話の、並びの値である。
		result.Next = formatRankCursor(convs[len(convs)-1].Rank())
	}
	return result, nil
}
