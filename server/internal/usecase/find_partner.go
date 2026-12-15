package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// FindPartner は、識別名から、相手を特定する(UC-08)。会話は、成立させず、相手には、何も届けない(RL-21)。
type FindPartner struct {
	sessions outport.SessionStore
	users    outport.UserDirectory
	limiter  outport.RateLimiter
	events   outport.EventRecorder
	now      func() time.Time
}

var _ inport.FindPartner = (*FindPartner)(nil)

// NewFindPartner は、FindPartner を作る。
func NewFindPartner(sessions outport.SessionStore, users outport.UserDirectory, limiter outport.RateLimiter,
	events outport.EventRecorder, now func() time.Time) *FindPartner {
	return &FindPartner{sessions: sessions, users: users, limiter: limiter, events: events, now: now}
}

// Execute は、識別名が、完全に一致する利用者の、プロフィールを返す。
func (uc *FindPartner) Execute(ctx context.Context, in inport.FindPartnerInput) (inport.ProfileOutput, error) {
	at := uc.now()
	session, _, err := resolveSession(ctx, uc.sessions, uc.events, at, in.Caller)
	if err != nil {
		return inport.ProfileOutput{}, err
	}
	actor := session.User

	// 上限は、識別名の検証より先に判定する。形式が正しくない識別名と、自分の識別名も、数える(RL-23)。
	ok, exceeded, err := uc.limiter.Take(ctx, at, domain.RateKey{Limit: domain.LimitPartnerLookupPerUser, Unit: string(actor.ID)})
	if err != nil {
		return inport.ProfileOutput{}, fmt.Errorf("相手の特定の上限を判定できなかった: %w", err)
	}
	if !ok {
		return inport.ProfileOutput{}, rateLimited(ctx, uc.events, in.Caller.Source, actor.ID, exceeded)
	}

	// 形式が正しくない識別名は、一致する利用者が居ない場合と、同じ理由で拒否する(RL-22)。
	handle, err := domain.NewHandle(in.Handle)
	if err != nil {
		return inport.ProfileOutput{}, rejected(inport.ReasonPartnerNotFound)
	}
	partner, found, err := uc.users.FindByHandle(ctx, handle)
	if err != nil {
		return inport.ProfileOutput{}, fmt.Errorf("相手を引けなかった: %w", err)
	}
	if !found {
		return inport.ProfileOutput{}, rejected(inport.ReasonPartnerNotFound)
	}
	if partner.ID == actor.ID {
		return inport.ProfileOutput{}, rejected(inport.ReasonPartnerIsSelf)
	}
	return toProfileOutput(partner), nil
}
