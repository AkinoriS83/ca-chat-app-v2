package usecase

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

var lookupKey = domain.RateKey{Limit: domain.LimitPartnerLookupPerUser, Unit: "alice"}

// RL-20、RL-21: 揃えた識別名で、完全に一致する利用者を引く。保管と、配信を、呼ばない。
func TestFindPartner_Found(t *testing.T) {
	fx := newFixture()
	out, err := fx.findPartner().Execute(ctx, inport.FindPartnerInput{Caller: callerOf("alice"), Handle: "BOB_02"})
	if err != nil {
		t.Fatal(err)
	}
	if out != (inport.ProfileOutput{ID: "bob", Handle: "bob_02", DisplayName: "ボブ", UpdatedAt: t0.Add(-2 * time.Hour)}) {
		t.Errorf("結果が違う: %+v", out)
	}
	if want := []string{"limiter.take", "users.findByHandle:bob_02"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しが違う: got %v, want %v", fx.calls, want)
	}
	if !slices.Equal(fx.limiter.taken[0], []domain.RateKey{lookupKey}) {
		t.Errorf("数えた単位が違う: %+v", fx.limiter.taken)
	}
	if len(fx.events) != 0 {
		t.Errorf("特定で、保管、または、配信を呼んだ: %v", fx.events)
	}
}

// RL-22、RL-23: 居ない場合と、形式が正しくない場合は、同じ理由になる。自分の識別名は、相手にできない。どれも、数える。
func TestFindPartner_Rejections(t *testing.T) {
	tests := []struct {
		name, handle string
		want         inport.Reason
	}{
		{"一致する利用者が居ない", "nobody_99", inport.ReasonPartnerNotFound},
		{"識別名の一部", "bob", inport.ReasonPartnerNotFound},
		{"形式が正しくない", "bob-02", inport.ReasonPartnerNotFound},
		{"空", "", inport.ReasonPartnerNotFound},
		{"自分の識別名", "Alice_01", inport.ReasonPartnerIsSelf},
	}
	for _, tt := range tests {
		fx := newFixture()
		_, err := fx.findPartner().Execute(ctx, inport.FindPartnerInput{Caller: callerOf("alice"), Handle: tt.handle})
		wantRejected(t, err, tt.want)
		if len(fx.limiter.taken) != 1 {
			t.Errorf("%s: 数えていない", tt.name)
		}
	}
}

func TestFindPartner_RateLimitedAndFailures(t *testing.T) {
	fx := newFixture()
	fx.limiter.exceeded[lookupKey] = true
	_, err := fx.findPartner().Execute(ctx, inport.FindPartnerInput{Caller: callerOf("alice"), Handle: "bob_02"})
	wantRejected(t, err, inport.ReasonRateLimited)
	if want := []string{"limiter.take", "record"}; !slices.Equal(fx.calls, want) {
		t.Errorf("上限の拒否の後に、利用者を引いた: %v", fx.calls)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventRateLimited, Source: testSource, User: "alice", Limit: domain.LimitPartnerLookupPerUser.Name})

	// RL-31: 上限を判定できなかった場合と、利用者を引けなかった場合は、処理の失敗とする。
	fx = newFixture()
	fx.limiter.takeErr = errors.New("障害")
	_, err = fx.findPartner().Execute(ctx, inport.FindPartnerInput{Caller: callerOf("alice"), Handle: "bob_02"})
	wantFailure(t, err)
	if want := []string{"limiter.take"}; !slices.Equal(fx.calls, want) {
		t.Errorf("判定できなかったのに、利用者を引いた: %v", fx.calls)
	}
	fx = newFixture()
	fx.users.findErr = errors.New("障害")
	_, err = fx.findPartner().Execute(ctx, inport.FindPartnerInput{Caller: callerOf("alice"), Handle: "bob_02"})
	wantFailure(t, err)
}
