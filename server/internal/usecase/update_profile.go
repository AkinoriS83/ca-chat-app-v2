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

// UpdateProfile は、ログインしている利用者の、表示名と識別名を書き換える(UC-05)。
//
// 利用者の排他(UserLock)を、通さない。1つの文で書き換えるためである(ADR-0029)。
type UpdateProfile struct {
	sessions      outport.SessionStore
	users         outport.UserStore
	conversations outport.ConversationDirectory
	delivery      outport.DeliveryRegistry
	limiter       outport.RateLimiter
	events        outport.EventRecorder
	now           func() time.Time
}

var _ inport.UpdateProfile = (*UpdateProfile)(nil)

// NewUpdateProfile は、UpdateProfile を作る。
func NewUpdateProfile(sessions outport.SessionStore, users outport.UserStore, conversations outport.ConversationDirectory,
	delivery outport.DeliveryRegistry, limiter outport.RateLimiter, events outport.EventRecorder, now func() time.Time) *UpdateProfile {
	return &UpdateProfile{
		sessions: sessions, users: users, conversations: conversations, delivery: delivery, limiter: limiter, events: events, now: now,
	}
}

// Execute は、ログイン状態、入力の検証、上限、識別名の重複の順に判定して(PF-D3)、保存し、変更を届ける。
//
// 変えるのは、ログイン状態から決めた利用者だけである(PF-14)。
// 今の値と比べるのは、ログイン状態とともに引いたプロフィールである。同時の求めの間では、最新のものと限らない(ADR-0029「帰結」)。
func (uc *UpdateProfile) Execute(ctx context.Context, in inport.UpdateProfileInput) (inport.ProfileOutput, error) {
	// 同じ時刻を、ログイン状態の判定、上限、更新の日時に使う。
	at := uc.now()
	session, _, err := resolveSession(ctx, uc.sessions, uc.events, at, in.Caller)
	if err != nil {
		return inport.ProfileOutput{}, err
	}
	current := session.User

	handle, displayName, err := parseProfile(in)
	if err != nil {
		return inport.ProfileOutput{}, err
	}

	// 上限は、何も変えない求めと、識別名が使われている求めも、数える。応答は、識別名が使われているかに依らない(PF-05)。
	ok, exceeded, err := uc.limiter.Take(ctx, at, domain.RateKey{Limit: domain.LimitProfileEditPerUser, Unit: string(current.ID)})
	if err != nil {
		return inport.ProfileOutput{}, fmt.Errorf("編集の上限を判定できなかった: %w", err)
	}
	if !ok {
		return inport.ProfileOutput{}, rateLimited(ctx, uc.events, in.Caller.Source, current.ID, exceeded)
	}

	edited, change := current.Edit(handle, displayName, at)
	if !change.Any() {
		return toProfileOutput(current), nil
	}
	if err := uc.users.UpdateProfile(ctx, edited); err != nil {
		if errors.Is(err, outport.ErrHandleTaken) {
			return inport.ProfileOutput{}, rejected(inport.ReasonHandleTaken)
		}
		return inport.ProfileOutput{}, fmt.Errorf("プロフィールを保存できなかった: %w", err)
	}

	// 保存は、済んでいる。端末が、応答を待たずに接続を切っても、変更が届くように、ctx の取り消しを外して使う。
	ctx = context.WithoutCancel(ctx)
	uc.events.Record(ctx, outport.Event{Kind: outport.EventProfileChanged, Source: in.Caller.Source, User: edited.ID, Profile: change})
	uc.deliver(ctx, in.Caller.Source, edited)
	return toProfileOutput(edited), nil
}

// parseProfile は、2つの項目を、どちらも検証し、正しくない項目を、まとめて拒否する(PF-03)。
func parseProfile(in inport.UpdateProfileInput) (domain.Handle, domain.DisplayName, error) {
	var fields []inport.Field
	handle, err := domain.NewHandle(in.Handle)
	if err != nil {
		fields = append(fields, inport.FieldHandle)
	}
	displayName, err := domain.NewDisplayName(in.DisplayName)
	if err != nil {
		fields = append(fields, inport.FieldDisplayName)
	}
	if len(fields) > 0 {
		return domain.Handle{}, domain.DisplayName{}, &inport.RejectedError{Reason: inport.ReasonInputInvalid, Fields: fields}
	}
	return handle, displayName, nil
}

// deliver は、変更後のプロフィールを、その時点で、会話が成立している利用者と、本人へ届ける(PF-D2、D-2、AC-6)。
//
// 相手を引けなかった場合は、記録して、本人にだけ届ける。失敗を返さない。保存と、応答を、変えないためである(PF-19)。
func (uc *UpdateProfile) deliver(ctx context.Context, source string, user domain.User) {
	recipients, err := uc.conversations.Partners(ctx, user.ID)
	if err != nil {
		uc.events.Record(ctx, outport.Event{
			Kind: outport.EventProfileDeliveryFailed, Source: source, User: user.ID,
			Err: fmt.Errorf("プロフィールの変更の宛先を、引けなかった: %w", err),
		})
		recipients = nil
	}
	uc.delivery.DeliverProfile(append(recipients, user.ID), user)
}
