package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

const newSecret = "brand-new-secret"

func resetRequestKeys(contact string) []domain.RateKey {
	return []domain.RateKey{
		{Limit: domain.LimitSecretResetRequestPerSource, Unit: testSource},
		{Limit: domain.LimitSecretResetRequestPerContact, Unit: contact},
	}
}

// SR-01、SR-04: 申し込みは、上限、登録の確認、排他の中での引き直しと、資格の保管、案内の順に行う。連絡先は、揃えた形で扱う。
func TestRequestSecretReset_StoresCredentialThenSendsGuidance(t *testing.T) {
	fx := newFixture()
	fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
	in := inport.RequestSecretResetInput{Source: testSource, Contact: "ALICE@Example.com", Language: "ja"}
	if err := fx.requestSecretReset().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	if want := []string{"limiter.take", "accounts.findByContact", "lock.acquire", "accounts.find", "resets.replace", "lock.release", "guidance.secret_reset"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	if !slices.Equal(fx.limiter.taken[0], resetRequestKeys(aliceContact)) {
		t.Errorf("数えた単位が違う: %+v", fx.limiter.taken)
	}
	sent := fx.guidance.sent[0]
	if sent.kind != "secret_reset" || sent.to.String() != aliceContact || sent.language != domain.LanguageJapanese || len(sent.credential.Reveal()) != 43 {
		t.Errorf("案内が違う: %+v", sent)
	}
	want := domain.SecretReset{User: "alice", Digest: sent.credential.Digest(), ExpiresAt: t0.Add(time.Hour)}
	if got := fx.resets.replaced[0]; got != want || !sent.expiresAt.Equal(want.ExpiresAt) {
		t.Errorf("保管した資格が違う: got %+v, want %+v", got, want)
	}

	// 対応する言語でない場合は、英語とし、拒否しない(SR-08)。
	in.Language = "fr"
	if err := fx.requestSecretReset().Execute(ctx, in); err != nil || fx.guidance.sent[1].language != domain.LanguageEnglish {
		t.Errorf("案内の言語が違う: %v %+v", err, fx.guidance.sent[1])
	}
}

// SR-03: 登録されていない連絡先でも、同じ結果を返す。上限を数えるほかに、何も保管せず、送らず、記録しない。
func TestRequestSecretReset_UnknownContact(t *testing.T) {
	fx := newFixture()
	if err := fx.requestSecretReset().Execute(ctx, inport.RequestSecretResetInput{Source: testSource, Contact: "nobody@example.com"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"limiter.take", "accounts.findByContact"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しが違う: got %v, want %v", fx.calls, want)
	}
}

// CC-11: 排他を待つ間に、連絡先が置き換わった場合は、登録されていない連絡先と同じ結果を返し、保管せず、送らず、記録しない。
// その連絡先を、ほかの利用者が得ていても、同じである。
func TestRequestSecretReset_ContactReplacedWhileWaiting(t *testing.T) {
	contact, err := domain.NewContact(aliceContact)
	if err != nil {
		t.Fatal(err)
	}
	for name, during := range map[string]func(*fixture){
		"置き換わった": func(*fixture) {},
		"置き換わった後に、ほかの利用者が得た": func(fx *fixture) { fx.addAccount(t, testUsers[1], aliceContact, "bob-secret") },
	} {
		fx := newFixture()
		fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
		fx.locks.onAcquire = func() {
			delete(fx.accounts.byContact, contact)
			fx.addAccount(t, testUsers[0], newContact, aliceSecret)
			during(fx)
		}
		if err := fx.requestSecretReset().Execute(ctx, inport.RequestSecretResetInput{Source: testSource, Contact: aliceContact}); err != nil {
			t.Errorf("%s: 結果が違う: %v", name, err)
		}
		if want := []string{"limiter.take", "accounts.findByContact", "lock.acquire", "accounts.find", "lock.release"}; !slices.Equal(fx.calls, want) {
			t.Errorf("%s: 呼び出しの順が違う: got %v, want %v", name, fx.calls, want)
		}
		if !slices.Equal(fx.locks.users, []domain.UserID{"alice"}) {
			t.Errorf("%s: 排他を得た利用者が違う: %v", name, fx.locks.users)
		}
	}
}

// CC-11: 有効期限は、排他を得た時点から数える。
func TestRequestSecretReset_ExpiryCountsFromLock(t *testing.T) {
	fx := newFixture()
	fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
	fx.locks.onAcquire = func() { fx.clock.at = t0.Add(time.Second) }
	if err := fx.requestSecretReset().Execute(ctx, inport.RequestSecretResetInput{Source: testSource, Contact: aliceContact}); err != nil {
		t.Fatal(err)
	}
	want := t0.Add(time.Second + domain.ResetTTL)
	if !fx.resets.replaced[0].ExpiresAt.Equal(want) || !fx.guidance.sent[0].expiresAt.Equal(want) {
		t.Errorf("有効期限が違う: %v %v", fx.resets.replaced[0].ExpiresAt, fx.guidance.sent[0].expiresAt)
	}
}

// SR-06、SR-07: 正しくない連絡先は、数えずに拒否する。上限の拒否では、アカウントを引かず、以前の資格を残す。
func TestRequestSecretReset_Rejections(t *testing.T) {
	fx := newFixture()
	err := fx.requestSecretReset().Execute(ctx, inport.RequestSecretResetInput{Source: testSource, Contact: "a@@example.com"})
	wantRejected(t, err, inport.ReasonContactInvalid)
	if len(fx.calls) != 0 {
		t.Errorf("拒否したのに、出力ポートを呼んだ: %v", fx.calls)
	}

	for _, key := range resetRequestKeys(aliceContact) {
		fx := newFixture()
		fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
		fx.limiter.exceeded[key] = true
		err := fx.requestSecretReset().Execute(ctx, inport.RequestSecretResetInput{Source: testSource, Contact: aliceContact})
		wantRejected(t, err, inport.ReasonRateLimited)
		if want := []string{"limiter.take", "record"}; !slices.Equal(fx.calls, want) {
			t.Errorf("%s: 呼び出しが違う: %v", key.Limit.Name, fx.calls)
		}
		fx.wantRecorded(t, outport.Event{Kind: outport.EventRateLimited, Source: testSource, Limit: key.Limit.Name})
	}
}

// SR-09、SR-24: 案内の送信の失敗は、記録して、結果に表さない。そのほかの失敗では、案内を送らない。
func TestRequestSecretReset_PortFailures(t *testing.T) {
	boom := errors.New("障害")
	in := inport.RequestSecretResetInput{Source: testSource, Contact: aliceContact}
	fx := newFixture()
	fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
	fx.guidance.err = boom
	if err := fx.requestSecretReset().Execute(ctx, in); err != nil {
		t.Errorf("案内の失敗が、結果に表れた: %v", err)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventGuidanceFailed, Source: testSource, Err: boom})
	if len(fx.resets.rows) != 1 {
		t.Error("保管した資格を、取り消した")
	}

	for name, inject := range map[string]func(*fixture){
		"上限を判定できない":  func(fx *fixture) { fx.limiter.takeErr = boom },
		"アカウントを引けない": func(fx *fixture) { fx.accounts.findErr = boom },
		"排他を得られない":   func(fx *fixture) { fx.locks.acquireErr = boom },
		"引き直せない":     func(fx *fixture) { fx.locks.onAcquire = func() { fx.accounts.findErr = boom } },
		"資格を保管できない":  func(fx *fixture) { fx.resets.replaceErr = boom },
	} {
		fx := newFixture()
		fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
		inject(fx)
		wantFailure(t, fx.requestSecretReset().Execute(ctx, in))
		if len(fx.guidance.sent) != 0 {
			t.Errorf("%s: 失敗したのに、案内を送った", name)
		}
		fx.wantReleased(t, name)
	}
}

// SR-05、SR-21: 有効な資格では、記録せずに成功する。無効な資格は、理由に依らず、同じ理由で拒否し、記録する。
func TestCheckSecretReset(t *testing.T) {
	fx := newFixture()
	credential := fx.addReset("alice")
	in := inport.CheckSecretResetInput{Source: testSource, Credential: credential}
	fx.clock.at = t0.Add(time.Hour - time.Nanosecond)
	if err := fx.checkSecretReset().Execute(ctx, in); err != nil {
		t.Errorf("期限の直前に、拒否された: %v", err)
	}
	fx.wantRecorded(t)

	fx.clock.at = t0.Add(time.Hour)
	wantRejected(t, fx.checkSecretReset().Execute(ctx, in), inport.ReasonResetInvalid)
	in.Credential = "unknown"
	wantRejected(t, fx.checkSecretReset().Execute(ctx, in), inport.ReasonResetInvalid)
	fx.wantRecorded(t,
		outport.Event{Kind: outport.EventSecretResetRejected, Source: testSource, User: "alice"},
		outport.Event{Kind: outport.EventSecretResetRejected, Source: testSource})

	fx.resets.findErr = errors.New("障害")
	wantFailure(t, fx.checkSecretReset().Execute(ctx, in))
}

// resetFixture は、アリスのアカウントと、有効な、再設定の資格がある。
func resetFixture(t *testing.T) (*fixture, inport.CompleteSecretResetInput) {
	t.Helper()
	fx := presenceFixture()
	fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
	return fx, inport.CompleteSecretResetInput{Source: testSource, Credential: fx.addReset("alice"), Secret: newSecret}
}

// SR-02、SR-05、SR-10、SR-15: 排他、枠の順に得て、比べてから、照合に使った値を添えて置き換える。
// 枠を返した後に書き込み、排他を返した後に、知らせ、記録、ログインの、連絡先ごとの数を消すことの順に行う。
func TestCompleteSecretReset_Success(t *testing.T) {
	fx, in := resetFixture(t)
	fx.accounts.ended = []domain.SessionMark{"mark-alice", "mark-alice-phone"}
	if err := fx.completeSecretReset().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	want := []string{"resets.find", "lock.acquire", "resets.find", "accounts.find", "hasher.acquire", "slot.verify", "slot.hash", "slot.release",
		"accounts.resetSecret", "lock.release", "delivery.invalidate", "delivery.invalidate", "record", "limiter.reset"}
	if !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	wantReplace := replaceCall{
		user: "alice", from: domain.NewSecretHash("hash:" + aliceSecret), to: domain.NewSecretHash("hash:" + newSecret), reset: digestOf(in.Credential),
	}
	if !slices.Equal(fx.accounts.replaces, []replaceCall{wantReplace}) {
		t.Errorf("置き換えが違う: %+v", fx.accounts.replaces)
	}
	if !slices.Equal(fx.locks.users, []domain.UserID{"alice"}) {
		t.Errorf("排他を得た利用者が違う: %v", fx.locks.users)
	}
	if want := []endedCall{{"alice", "mark-alice"}, {"alice", "mark-alice-phone"}}; !slices.Equal(fx.delivery.ended, want) {
		t.Errorf("知らせの宛先が違う: %v", fx.delivery.ended)
	}
	perContact, _ := loginKeys(aliceContact)
	if !slices.Equal(fx.limiter.resets, []domain.RateKey{perContact}) {
		t.Errorf("消した単位が違う: %+v", fx.limiter.resets)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventSecretResetCompleted, Source: testSource, User: "alice"})
}

// SR-18: 接続中の、すべてのログイン状態が無効になると、猶予を置かずに、オフラインを、1度だけ届ける。
func TestCompleteSecretReset_TurnsOffline(t *testing.T) {
	fx, in := resetFixture(t)
	fx.addSession("alice-phone", "alice", t0.Add(domain.SessionTTL))
	fx.open(t, "alice")
	fx.open(t, "alice-phone")
	fx.accounts.ended = []domain.SessionMark{"mark-alice", "mark-alice-phone"}
	if err := fx.completeSecretReset().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	fx.wantPresences(t, "再設定", true, false)
}

// SR-05、SR-06: 排他を得る前の拒否。資格を、入力の検証より先に判定する。どの拒否でも、排他と、枠を得ない。
func TestCompleteSecretReset_RejectedBeforeLock(t *testing.T) {
	tests := []struct {
		name       string
		credential string // 空の場合は、有効な資格
		secret     string
		at         time.Time
		want       inport.Reason
		recorded   []outport.Event
	}{
		{"引けない資格", "unknown", "short", t0, inport.ReasonResetInvalid,
			[]outport.Event{{Kind: outport.EventSecretResetRejected, Source: testSource}}},
		{"期限ちょうど", "", "short", t0.Add(time.Hour), inport.ReasonResetInvalid,
			[]outport.Event{{Kind: outport.EventSecretResetRejected, Source: testSource, User: "alice"}}},
		{"新しい秘密が短い", "", "short", t0, inport.ReasonInputInvalid, nil},
		{"新しい秘密が長い", "", strings.Repeat("a", 129), t0, inport.ReasonInputInvalid, nil},
	}
	for _, tt := range tests {
		fx, in := resetFixture(t)
		if tt.credential != "" {
			in.Credential = tt.credential
		}
		in.Secret = tt.secret
		fx.clock.at = tt.at
		err := fx.completeSecretReset().Execute(ctx, in)
		wantRejected(t, err, tt.want)
		if tt.want == inport.ReasonInputInvalid {
			wantSecretField(t, err)
		}
		if slices.Contains(fx.calls, "lock.acquire") || slices.Contains(fx.calls, "hasher.acquire") {
			t.Errorf("%s: 排他、または、枠を得た: %v", tt.name, fx.calls)
		}
		fx.wantRecorded(t, tt.recorded...)
	}
}

// wantSecretField は、正しくない項目が、秘密だけであることを確かめる。
func wantSecretField(t *testing.T, err error) {
	t.Helper()
	var rej *inport.RejectedError
	if !errors.As(err, &rej) || !slices.Equal(rej.Fields, []inport.Field{inport.FieldSecret}) {
		t.Errorf("正しくない項目が違う: %v", err)
	}
}

// SR-06: 以前の秘密と同じ場合は、条件を満たさないものとして拒否し、置き換えない。
func TestCompleteSecretReset_SameAsPrevious(t *testing.T) {
	fx, in := resetFixture(t)
	in.Secret = aliceSecret
	err := fx.completeSecretReset().Execute(ctx, in)
	wantRejected(t, err, inport.ReasonInputInvalid)
	wantSecretField(t, err)
	if len(fx.accounts.replaces) != 0 || slices.Contains(fx.calls, "slot.hash") {
		t.Errorf("拒否したのに、置き換えに進んだ: %v", fx.calls)
	}
	fx.wantReleased(t, "以前と同じ")
	fx.wantRecorded(t)
}

// SR-05: 排他を待つ間に、資格が無効になった場合は、以前の秘密と同じかどうかを示さず、無効な資格として拒否する。
func TestCompleteSecretReset_InvalidatedWhileWaiting(t *testing.T) {
	for name, during := range map[string]func(*fixture){
		"ほかの完了が、置き換えた": func(fx *fixture) { clear(fx.resets.rows) },
		"期限が来た":        func(fx *fixture) { fx.clock.at = t0.Add(domain.ResetTTL) },
	} {
		fx, in := resetFixture(t)
		in.Secret = aliceSecret
		fx.locks.onAcquire = func() { during(fx) }
		wantRejected(t, fx.completeSecretReset().Execute(ctx, in), inport.ReasonResetInvalid)
		if slices.Contains(fx.calls, "slot.verify") || len(fx.accounts.replaces) != 0 {
			t.Errorf("%s: 比べた、または、置き換えた: %v", name, fx.calls)
		}
		fx.wantReleased(t, name)
		fx.wantRecorded(t, outport.Event{Kind: outport.EventSecretResetRejected, Source: testSource, User: "alice"})
	}

	// 引き直しの後に、資格がなくなった(排他が働かない場合か、定期的な処理が、期限を過ぎた資格を、先に消した場合)。
	fx, in := resetFixture(t)
	fx.accounts.replaceErr = outport.ErrResetNotFound
	wantRejected(t, fx.completeSecretReset().Execute(ctx, in), inport.ReasonResetInvalid)
	fx.wantReleased(t, "資格がなくなった")
	fx.wantRecorded(t, outport.Event{Kind: outport.EventSecretResetRejected, Source: testSource, User: "alice"})
}

// SR-20、SR-24: 出力ポートの失敗は、処理の失敗とし、知らせず、記録しない。枠と、排他は、返す。エラーの文面に、入力を含めない。
func TestCompleteSecretReset_PortFailures(t *testing.T) {
	boom := errors.New("障害")
	for name, inject := range map[string]func(*fixture){
		"資格を引けない":     func(fx *fixture) { fx.resets.findErr = boom },
		"排他を得られない":    func(fx *fixture) { fx.locks.acquireErr = boom },
		"資格を引き直せない":   func(fx *fixture) { fx.locks.onAcquire = func() { fx.resets.findErr = boom } },
		"アカウントを引けない":  func(fx *fixture) { fx.accounts.findErr = boom },
		"アカウントがない":    func(fx *fixture) { clear(fx.accounts.byContact) },
		"枠を得られない":     func(fx *fixture) { fx.hasher.acquireErr = boom },
		"比べられない":      func(fx *fixture) { fx.hasher.verifyErr = boom },
		"変換できない":      func(fx *fixture) { fx.hasher.hashErr = boom },
		"置き換えられない":    func(fx *fixture) { fx.accounts.replaceErr = boom },
		"保管された値が変わった": func(fx *fixture) { fx.accounts.replaceErr = outport.ErrSecretChanged },
	} {
		fx, in := resetFixture(t)
		inject(fx)
		err := fx.completeSecretReset().Execute(ctx, in)
		wantFailure(t, err)
		if strings.Contains(err.Error(), in.Secret) || strings.Contains(err.Error(), in.Credential) {
			t.Errorf("%s: エラーの文面に、入力が含まれている: %v", name, err)
		}
		if len(fx.delivery.ended) != 0 || len(fx.recorder.events) != 0 || len(fx.limiter.resets) != 0 {
			t.Errorf("%s: 失敗したのに、完了の後の処理を行った: %v", name, fx.calls)
		}
		fx.wantReleased(t, name)
	}
}

// SR-24: 置き換えの後に、数を消せなかった場合は、処理の失敗を返す。知らせと、完了の記録は、済んでいる。
func TestCompleteSecretReset_ResetCountFailure(t *testing.T) {
	fx, in := resetFixture(t)
	fx.accounts.ended = []domain.SessionMark{"mark-alice"}
	fx.limiter.resetErr = errors.New("障害")
	wantFailure(t, fx.completeSecretReset().Execute(ctx, in))
	if len(fx.delivery.ended) != 1 {
		t.Error("知らせていない")
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventSecretResetCompleted, Source: testSource, User: "alice"})
}

// SR-24: 置き換えの後に、要求が終わっていても、プレゼンスの変化を届け、完了を記録する。
func TestCompleteSecretReset_RequestEndedAfterReplace(t *testing.T) {
	fx, in := resetFixture(t)
	fx.open(t, "alice")
	fx.accounts.ended = []domain.SessionMark{"mark-alice"}
	ended, end := context.WithCancel(ctx)
	end()
	if err := fx.completeSecretReset().Execute(ended, in); err != nil {
		t.Fatal(err)
	}
	fx.wantPresences(t, "終わった要求", true, false)
	fx.wantRecorded(t, outport.Event{Kind: outport.EventSecretResetCompleted, Source: testSource, User: "alice"})
}
