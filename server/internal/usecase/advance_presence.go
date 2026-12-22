package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// AdvancePresence は、時間の経過による、プレゼンスの変化を進める。入力側のアダプター(interval)が、短い間隔で呼ぶ。
type AdvancePresence struct {
	delivery outport.DeliveryRegistry
	presence presenceAnnouncer
	now      func() time.Time
}

var _ inport.AdvancePresence = (*AdvancePresence)(nil)

// NewAdvancePresence は、AdvancePresence を作る。
func NewAdvancePresence(delivery outport.DeliveryRegistry, conversations outport.ConversationDirectory, events outport.EventRecorder,
	now func() time.Time) *AdvancePresence {
	return &AdvancePresence{
		delivery: delivery, presence: presenceAnnouncer{conversations: conversations, delivery: delivery, events: events}, now: now,
	}
}

// Execute は、猶予が終わった利用者と、登録が、有効期限の到来で、なくなった利用者を、オフラインにして、届ける(PS-D2、PS-D3)。
//
// 1人の変化を届けられなくても、残りを届ける。
func (uc *AdvancePresence) Execute(ctx context.Context, _ inport.AdvancePresenceInput) {
	for user, after := range uc.delivery.AdvancePresence(elapsedStep(uc.now())) {
		uc.presence.announce(ctx, user, after, true)
	}
}
