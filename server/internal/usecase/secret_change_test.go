package usecase

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

var changeFailures = domain.RateKey{Limit: domain.LimitSecretChangeFailurePerUser, Unit: "alice"}

// changeFixture は、アリスのアカウントがある。入力は、正しい現在の秘密での、変更である。
func changeFixture(t *testing.T) (*fixture, inport.ChangeSecretInput) {
	t.Helper()
	fx := presenceFixture()
	fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
	return fx, inport.ChangeSecretInput{Caller: callerOf("alice"), Current: aliceSecret, New: newSecret}
}

// SR-12、SR-13、SR-16: 排他の中で、上限、照合、置き換えの順に行う。操作したログイン状態を除くように求め、
// 排他を返した後に、知らせ、記録、変更の失敗の数を消すことの順に行う。
func TestChangeSecret_Success(t *testing.T) {
	fx, in := changeFixture(t)
	fx.accounts.ended = []domain.SessionMark{"mark-alice-phone"}
	if err := fx.changeSecret().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	want := []string{"lock.acquire", "limiter.check", "accounts.find", "hasher.acquire", "slot.verify", "slot.hash", "slot.release",
		"accounts.changeSecret", "lock.release", "delivery.invalidate", "record", "limiter.reset"}
	if !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	wantReplace := replaceCall{
		user: "alice", from: domain.NewSecretHash("hash:" + aliceSecret), to: domain.NewSecretHash("hash:" + newSecret), keep: digestOf("cred-alice"),
	}
	if !slices.Equal(fx.accounts.replaces, []replaceCall{wantReplace}) {
		t.Errorf("置き換えが違う: %+v", fx.accounts.replaces)
	}
	if !slices.Equal(fx.locks.users, []domain.UserID{"alice"}) {
		t.Errorf("排他を得た利用者が違う: %v", fx.locks.users)
	}
	if want := []endedCall{{"alice", "mark-alice-phone"}}; !slices.Equal(fx.delivery.ended, want) {
		t.Errorf("知らせの宛先が違う: %v", fx.delivery.ended)
	}
	if !slices.Equal(fx.limiter.checked[0], []domain.RateKey{changeFailures}) || !slices.Equal(fx.limiter.resets, []domain.RateKey{changeFailures}) {
		t.Errorf("判定した単位、または、消した単位が違う: %+v %+v", fx.limiter.checked, fx.limiter.resets)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventSecretChanged, Source: testSource, User: "alice"})
}

// SR-18: 2つの端末の一方で変更しても、オンラインのままであり、変化を届けない。
func TestChangeSecret_StaysOnline(t *testing.T) {
	fx, in := changeFixture(t)
	fx.addSession("alice-phone", "alice", t0.Add(domain.SessionTTL))
	fx.open(t, "alice")
	fx.open(t, "alice-phone")
	fx.accounts.ended = []domain.SessionMark{"mark-alice-phone"}
	if err := fx.changeSecret().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	fx.wantPresences(t, "変更", true)
}

// SR-13、SR-14、SR-19: 拒否の理由と、判定の順。数えるのは、現在の秘密の照合の失敗だけである。
func TestChangeSecret_Rejections(t *testing.T) {
	long := strings.Repeat("a", 129)
	limited := outport.Event{Kind: outport.EventRateLimited, Source: testSource, User: "alice", Limit: changeFailures.Limit.Name}
	mismatch := outport.Event{Kind: outport.EventSecretChangeFailed, Source: testSource, User: "alice"}
	tests := []struct {
		name         string
		caller       inport.Caller
		current, new string
		exceeded     bool
		want         inport.Reason
		wantCalls    []string
		recorded     []outport.Event
	}{
		{"ログイン状態がない", callerOf(""), aliceSecret, newSecret, false, inport.ReasonSessionInvalid,
			[]string{"record"}, []outport.Event{{Kind: outport.EventSessionRejected, Source: testSource}}},
		{"上限。現在の秘密が正しい", callerOf("alice"), aliceSecret, newSecret, true, inport.ReasonRateLimited,
			[]string{"lock.acquire", "limiter.check", "record", "lock.release"}, []outport.Event{limited}},
		{"上限は、新しい秘密の検証より先", callerOf("alice"), aliceSecret, "short", true, inport.ReasonRateLimited,
			[]string{"lock.acquire", "limiter.check", "record", "lock.release"}, []outport.Event{limited}},
		{"新しい秘密が短い。現在の秘密が正しい", callerOf("alice"), aliceSecret, "short", false, inport.ReasonInputInvalid,
			[]string{"lock.acquire", "limiter.check", "lock.release"}, nil},
		{"新しい秘密が短い。現在の秘密が違う", callerOf("alice"), "wrong-secret", "short", false, inport.ReasonInputInvalid,
			[]string{"lock.acquire", "limiter.check", "lock.release"}, nil},
		{"現在の秘密と同じ。現在の秘密が正しい", callerOf("alice"), aliceSecret, aliceSecret, false, inport.ReasonInputInvalid,
			[]string{"lock.acquire", "limiter.check", "lock.release"}, nil},
		{"現在の秘密と同じ。現在の秘密が違う", callerOf("alice"), "wrong-secret", "wrong-secret", false, inport.ReasonInputInvalid,
			[]string{"lock.acquire", "limiter.check", "lock.release"}, nil},
		{"現在の秘密が違う", callerOf("alice"), "wrong-secret", newSecret, false, inport.ReasonSecretMismatch,
			[]string{"lock.acquire", "limiter.check", "accounts.find", "hasher.acquire", "slot.verify", "limiter.add", "record", "slot.release", "lock.release"},
			[]outport.Event{mismatch}},
		{"現在の秘密が129文字", callerOf("alice"), long, newSecret, false, inport.ReasonSecretMismatch,
			[]string{"lock.acquire", "limiter.check", "limiter.add", "record", "lock.release"}, []outport.Event{mismatch}},
	}
	for _, tt := range tests {
		fx, _ := changeFixture(t)
		fx.limiter.exceeded[changeFailures] = tt.exceeded
		err := fx.changeSecret().Execute(ctx, inport.ChangeSecretInput{Caller: tt.caller, Current: tt.current, New: tt.new})
		wantRejected(t, err, tt.want)
		if tt.want == inport.ReasonInputInvalid {
			wantSecretField(t, err)
		}
		if !slices.Equal(fx.calls, tt.wantCalls) {
			t.Errorf("%s: 呼び出しの順が違う: got %v, want %v", tt.name, fx.calls, tt.wantCalls)
		}
		counted := tt.want == inport.ReasonSecretMismatch
		if counted != (len(fx.limiter.added) == 1) || (counted && !slices.Equal(fx.limiter.added[0], []domain.RateKey{changeFailures})) {
			t.Errorf("%s: 数えた単位が違う: %+v", tt.name, fx.limiter.added)
		}
		fx.wantRecorded(t, tt.recorded...)
		if len(fx.accounts.replaces) != 0 || len(fx.delivery.ended) != 0 {
			t.Errorf("%s: 拒否したのに、置き換えた、または、知らせた", tt.name)
		}
	}
}

// SR-17: 排他を待つ間に、もう一方の変更が終わっていれば、置き換えた後の秘密と照合し、拒否する。
func TestChangeSecret_ReplacedWhileWaiting(t *testing.T) {
	fx, in := changeFixture(t)
	fx.locks.onAcquire = func() { fx.addAccount(t, testUsers[0], aliceContact, "other-new-secret") }
	wantRejected(t, fx.changeSecret().Execute(ctx, in), inport.ReasonSecretMismatch)
	if len(fx.accounts.replaces) != 0 {
		t.Error("後の変更が、置き換えた")
	}
}

// SR-20、SR-24: 出力ポートの失敗は、処理の失敗とし、知らせず、記録しない。枠と、排他は、返す。エラーの文面に、入力を含めない。
func TestChangeSecret_PortFailures(t *testing.T) {
	boom := errors.New("障害")
	for name, inject := range map[string]func(*fixture, *inport.ChangeSecretInput){
		"ログイン状態を引けない": func(fx *fixture, _ *inport.ChangeSecretInput) { fx.sessions.findErr = boom },
		"排他を得られない":    func(fx *fixture, _ *inport.ChangeSecretInput) { fx.locks.acquireErr = boom },
		"上限を判定できない":   func(fx *fixture, _ *inport.ChangeSecretInput) { fx.limiter.checkErr = boom },
		"アカウントを引けない":  func(fx *fixture, _ *inport.ChangeSecretInput) { fx.accounts.findErr = boom },
		"枠を得られない":     func(fx *fixture, _ *inport.ChangeSecretInput) { fx.hasher.acquireErr = boom },
		"照合できない":      func(fx *fixture, _ *inport.ChangeSecretInput) { fx.hasher.verifyErr = boom },
		"失敗を数えられない": func(fx *fixture, in *inport.ChangeSecretInput) {
			in.Current = "wrong-secret"
			fx.limiter.addErr = boom
		},
		"変換できない":      func(fx *fixture, _ *inport.ChangeSecretInput) { fx.hasher.hashErr = boom },
		"置き換えられない":    func(fx *fixture, _ *inport.ChangeSecretInput) { fx.accounts.replaceErr = boom },
		"保管された値が変わった": func(fx *fixture, _ *inport.ChangeSecretInput) { fx.accounts.replaceErr = outport.ErrSecretChanged },
	} {
		fx, in := changeFixture(t)
		inject(fx, &in)
		err := fx.changeSecret().Execute(ctx, in)
		wantFailure(t, err)
		if strings.Contains(err.Error(), in.Current) || strings.Contains(err.Error(), in.New) {
			t.Errorf("%s: エラーの文面に、入力が含まれている: %v", name, err)
		}
		if len(fx.delivery.ended) != 0 || len(fx.recorder.events) != 0 || len(fx.limiter.resets) != 0 {
			t.Errorf("%s: 失敗したのに、完了の後の処理を行った: %v", name, fx.calls)
		}
		fx.wantReleased(t, name)
	}

	// 置き換えの後に、数を消せなかった場合は、知らせと、完了の記録は、済んでいる。
	fx, in := changeFixture(t)
	fx.accounts.ended = []domain.SessionMark{"mark-alice-phone"}
	fx.limiter.resetErr = boom
	wantFailure(t, fx.changeSecret().Execute(ctx, in))
	if len(fx.delivery.ended) != 1 {
		t.Error("知らせていない")
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventSecretChanged, Source: testSource, User: "alice"})
}
