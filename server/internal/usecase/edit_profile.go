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

// EditProfile は、ログインしている利用者の、識別名と表示名を書き換える(UC-05)。
type EditProfile struct {
	sessions      outport.SessionStore
	accounts      outport.AccountStore
	limiter       outport.RateLimiter
	conversations outport.ConversationDirectory
	delivery      outport.DeliveryRegistry
	events        outport.EventRecorder
	now           func() time.Time
}

var _ inport.EditProfile = (*EditProfile)(nil)

// NewEditProfile は、EditProfile を作る。
func NewEditProfile(sessions outport.SessionStore, accounts outport.AccountStore, limiter outport.RateLimiter,
	conversations outport.ConversationDirectory, delivery outport.DeliveryRegistry, events outport.EventRecorder, now func() time.Time) *EditProfile {
	return &EditProfile{
		sessions: sessions, accounts: accounts, limiter: limiter,
		conversations: conversations, delivery: delivery, events: events, now: now,
	}
}

// Execute は、ログイン状態、入力の検証、上限、今の値との比較、識別名の重複の順に判定して、保存し、変更を届ける(PF-D3、PF-D2)。
//
// 利用者の排他は、通さない。保存は、1つの文であり、同時の求めの前後は、保管先が決める(ADR-0029)。
func (uc *EditProfile) Execute(ctx context.Context, in inport.EditProfileInput) (inport.NumberedProfileOutput, error) {
	at := uc.now()
	session, _, err := resolveSession(ctx, uc.sessions, uc.events, at, in.Caller)
	if err != nil {
		return inport.NumberedProfileOutput{}, err
	}
	user := session.User

	// 1. 識別名と表示名を、ともに検証し、正しくない項目を、まとめて拒否する(PF-03)。数えない。
	var invalid []inport.Field
	handle, err := domain.NewHandle(in.Handle)
	if err != nil {
		invalid = append(invalid, inport.FieldHandle)
	}
	displayName, err := domain.NewDisplayName(in.DisplayName)
	if err != nil {
		invalid = append(invalid, inport.FieldDisplayName)
	}
	if len(invalid) > 0 {
		return inport.NumberedProfileOutput{}, &inport.RejectedError{Reason: inport.ReasonInputInvalid, Fields: invalid}
	}

	// 2. 上限。比較と、重複の判定より先に、数に加える。
	//    何も変えない求めと、識別名が使われている求めも数え、超えた求めへの応答を、識別名の有無に依らないものにするためである(PF-05)。
	ok, exceeded, err := uc.limiter.Take(ctx, at, domain.RateKey{Limit: domain.LimitProfileEditPerUser, Unit: string(user.ID)})
	if err != nil {
		return inport.NumberedProfileOutput{}, fmt.Errorf("プロフィールの編集の上限を判定できなかった: %w", err)
	}
	if !ok {
		return inport.NumberedProfileOutput{}, rateLimited(ctx, uc.events, in.Caller.Source, user.ID, exceeded)
	}

	// 3. 揃えた後の値が、どちらも今の値と同じであれば、保存せず、届けず、今のプロフィールを返す(PF-06)。
	//    今の値は、ログイン状態とともに引いたものである。引いた後に、同時の求めが保存した場合は、この求めが、先に行われた場合と、同じ結果になる。
	if handle == user.Handle && displayName == user.DisplayName {
		return toNumberedProfileOutput(user), nil
	}

	// 4. 保存する。規則は、ReplaceProfile の約束にある(PF-04、PF-07)。
	seq, err := uc.accounts.ReplaceProfile(ctx, user.ID, handle, displayName)
	switch {
	case errors.Is(err, outport.ErrHandleTaken):
		return inport.NumberedProfileOutput{}, rejected(inport.ReasonHandleTaken)
	case err != nil:
		return inport.NumberedProfileOutput{}, fmt.Errorf("プロフィールを保存できなかった: %w", err)
	}

	// 5. 変更を届ける。届けられなくても、保存と、応答を、変えない(PF-19)。
	edited := domain.User{ID: user.ID, Handle: handle, DisplayName: displayName, ProfileSeq: seq}
	uc.deliver(ctx, edited)
	return toNumberedProfileOutput(edited), nil
}

// deliver は、変更後のプロフィールを、本人と、その時点で、本人と会話が成立している利用者へ届ける(PF-08、PF-09、PF-15)。
//
// 相手を引けなかった場合は、記録して、本人にだけ届ける(PF-19)。記録には、利用者のIDと、送信元を添えない。
// この失敗が起きるのは、保存が済んだ後だけであり、添えると、利用者が、いつ、プロフィールを変えたかが、ログに残る(PF-D4)。
//
// 変更は、既に保存されている。端末が、応答を待たずに接続を切っても、変更が届くように、ctx の取り消しを外して使う。
func (uc *EditProfile) deliver(ctx context.Context, edited domain.User) {
	ctx = context.WithoutCancel(ctx)
	partners, err := uc.conversations.Partners(ctx, edited.ID)
	if err != nil {
		uc.events.Record(ctx, outport.Event{
			Kind: outport.EventProfileDeliveryFailed, Err: fmt.Errorf("プロフィールの変更の宛先を、引けなかった: %w", err),
		})
		partners = nil
	}
	uc.delivery.DeliverProfile(append([]domain.UserID{edited.ID}, partners...), edited)
}
