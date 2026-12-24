package usecase

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// RL-10、RL-18、SR-11、CC-14: 期限を過ぎたログイン状態を消して、知らせ、申し込みと、再設定の資格と、確認を待つ連絡先の変更と、数えるための値を消す。時刻は、渡された現在の時刻である。
func TestSweep(t *testing.T) {
	fx := newFixture()
	fx.clock.at = t0.Add(time.Hour)
	fx.sessions.expired = []domain.SessionMark{"mark-x", "mark-y"}
	if err := fx.sweep().Execute(ctx, inport.SweepInput{}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"sessions.deleteExpired", "delivery.invalidateExpired", "applications.deleteExpired", "resets.deleteExpired", "contactChanges.deleteExpired", "limiter.purge"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	if !slices.Equal(fx.delivery.expired[0], fx.sessions.expired) {
		t.Errorf("知らせの宛先が違う: %v", fx.delivery.expired)
	}
	at := fx.clock.at
	if !fx.sessions.expiredAt[0].Equal(at) || !fx.applications.purgedAt[0].Equal(at) || !fx.resets.purgedAt[0].Equal(at) || !fx.changes.purgedAt[0].Equal(at) || !fx.limiter.times[0].Equal(at) {
		t.Error("渡した時刻が、現在の時刻でない")
	}

	// 消したものがなければ、知らせない。
	fx = newFixture()
	if err := fx.sweep().Execute(ctx, inport.SweepInput{}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(fx.calls, "delivery.invalidateExpired") {
		t.Error("消したログイン状態がないのに、知らせた")
	}
}

// 1つが失敗しても、残りを行い、最初の失敗を返す。
func TestSweep_ContinuesAfterFailure(t *testing.T) {
	first, second := errors.New("ログイン状態の障害"), errors.New("申し込みの障害")
	fx := newFixture()
	fx.sessions.expireErr = first
	fx.applications.expireErr = second
	err := fx.sweep().Execute(ctx, inport.SweepInput{})
	if !errors.Is(err, first) || errors.Is(err, second) {
		t.Errorf("最初の失敗が返っていない: %v", err)
	}
	if want := []string{"sessions.deleteExpired", "applications.deleteExpired", "resets.deleteExpired", "contactChanges.deleteExpired", "limiter.purge"}; !slices.Equal(fx.calls, want) {
		t.Errorf("失敗の後に、残りを行っていない: %v", fx.calls)
	}

	fx = newFixture()
	fx.resets.expireErr = first
	if err := fx.sweep().Execute(ctx, inport.SweepInput{}); !errors.Is(err, first) || !slices.Contains(fx.calls, "limiter.purge") {
		t.Errorf("再設定の資格を消せない: 失敗が返っていない、または、残りを行っていない: %v %v", err, fx.calls)
	}

	fx = newFixture()
	fx.changes.expireErr = first
	if err := fx.sweep().Execute(ctx, inport.SweepInput{}); !errors.Is(err, first) || !slices.Contains(fx.calls, "limiter.purge") {
		t.Errorf("確認を待つ変更を消せない: 失敗が返っていない、または、残りを行っていない: %v %v", err, fx.calls)
	}

	fx = newFixture()
	fx.limiter.purgeErr = first
	if err := fx.sweep().Execute(ctx, inport.SweepInput{}); !errors.Is(err, first) {
		t.Errorf("失敗が返っていない: %v", err)
	}
}
