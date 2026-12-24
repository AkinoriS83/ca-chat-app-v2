package usecase

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

const (
	newContact = "alice-new@example.com"
	bobContact = "bob@example.com"
)

func contactRequestKeys(contact string) []domain.RateKey {
	return []domain.RateKey{
		{Limit: domain.LimitContactChangeRequestPerUser, Unit: "alice"},
		{Limit: domain.LimitContactChangeRequestPerContact, Unit: contact},
	}
}

// contactRequestFixture は、アリスとボブのアカウントがある。入力は、正しい現在の秘密での、登録されていない連絡先への、変更の求めである。
func contactRequestFixture(t *testing.T) (*fixture, inport.RequestContactChangeInput) {
	t.Helper()
	fx := newFixture()
	fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
	fx.addAccount(t, testUsers[1], bobContact, "bob-secret-1")
	return fx, inport.RequestContactChangeInput{Caller: callerOf("alice"), CurrentSecret: aliceSecret, NewContact: newContact, Language: "ja"}
}

// CC-01、CC-05、CC-06、CC-09: 排他の中で、照合の失敗の上限、照合、数を消すこと、送信の上限、登録の確認、保管の順に行い、
// 排他を返した後に、案内を送る。連絡先は、揃えた形で扱い、置き換えない。
func TestRequestContactChange_StoresChangeThenSendsGuidance(t *testing.T) {
	fx, in := contactRequestFixture(t)
	in.NewContact = "ALICE-New@Example.com"
	if err := fx.requestContactChange().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	want := []string{"lock.acquire", "limiter.check", "accounts.find", "hasher.acquire", "slot.verify", "slot.release", "limiter.reset",
		"limiter.take", "accounts.findByContact", "contactChanges.replace", "lock.release", "guidance.contact_change"}
	if !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	if !slices.Equal(fx.locks.users, []domain.UserID{"alice"}) {
		t.Errorf("排他を得た利用者が違う: %v", fx.locks.users)
	}
	if !slices.Equal(fx.limiter.checked[0], []domain.RateKey{changeFailures}) || !slices.Equal(fx.limiter.resets, []domain.RateKey{changeFailures}) {
		t.Errorf("照合の失敗の単位が違う: %+v %+v", fx.limiter.checked, fx.limiter.resets)
	}
	if !slices.Equal(fx.limiter.taken[0], contactRequestKeys(newContact)) {
		t.Errorf("数えた単位が違う: %+v", fx.limiter.taken)
	}
	sent := fx.guidance.sent[0]
	if sent.to.String() != newContact || sent.language != domain.LanguageJapanese || len(sent.credential.Reveal()) != 43 {
		t.Errorf("案内が違う: %+v", sent)
	}
	stored := domain.ContactChange{User: "alice", Contact: sent.to, Digest: sent.credential.Digest(), ExpiresAt: t0.Add(time.Hour)}
	if got := fx.changes.replaced[0]; got != stored || !sent.expiresAt.Equal(stored.ExpiresAt) {
		t.Errorf("保管した変更が違う: got %+v, want %+v", got, stored)
	}
	fx.wantRecorded(t)

	// 対応する言語でない場合は、英語とし、拒否しない(CC-12)。
	in.Language = "fr"
	if err := fx.requestContactChange().Execute(ctx, in); err != nil || fx.guidance.sent[1].language != domain.LanguageEnglish {
		t.Errorf("案内の言語が違う: %v %+v", err, fx.guidance.sent[1])
	}
}

// CC-08: 時刻は、排他を得た時点で、取り直したものを使う。
func TestRequestContactChange_UsesTimeAfterLock(t *testing.T) {
	fx, in := contactRequestFixture(t)
	at := t0.Add(time.Second)
	fx.locks.onAcquire = func() { fx.clock.at = at }
	if err := fx.requestContactChange().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	for _, got := range fx.limiter.times {
		if !got.Equal(at) {
			t.Errorf("上限に渡した時刻が違う: %v", got)
		}
	}
	if got := fx.changes.replaced[0].ExpiresAt; !got.Equal(at.Add(domain.ContactChangeTTL)) {
		t.Errorf("有効期限が違う: %v", got)
	}
}

// CC-04: ほかの利用者の連絡先でも、同じ結果を返し、同じだけ数える。以前の変更を消すだけで、保管と、案内を、呼ばない。
func TestRequestContactChange_ContactOfOther(t *testing.T) {
	fx, in := contactRequestFixture(t)
	in.NewContact = bobContact
	if err := fx.requestContactChange().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	want := []string{"lock.acquire", "limiter.check", "accounts.find", "hasher.acquire", "slot.verify", "slot.release", "limiter.reset",
		"limiter.take", "accounts.findByContact", "contactChanges.delete", "lock.release"}
	if !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	if !slices.Equal(fx.changes.deleted, []domain.UserID{"alice"}) {
		t.Errorf("消した変更の利用者が違う: %v", fx.changes.deleted)
	}
	if !slices.Equal(fx.limiter.taken[0], contactRequestKeys(bobContact)) {
		t.Errorf("数えた単位が違う: %+v", fx.limiter.taken)
	}
}

// CC-06、CC-07、CC-09、CC-15: 拒否の理由と、判定の順。どの拒否でも、確認を待つ変更に触れず、案内を送らない。
func TestRequestContactChange_Rejections(t *testing.T) {
	const invalid = "a@@example.com"
	perUser, perContact := contactRequestKeys(newContact)[0], contactRequestKeys(newContact)[1]
	limited := func(key domain.RateKey) []outport.Event {
		return []outport.Event{{Kind: outport.EventRateLimited, Source: testSource, User: "alice", Limit: key.Limit.Name}}
	}
	mismatch := []outport.Event{{Kind: outport.EventContactChangeFailed, Source: testSource, User: "alice"}}
	verified := []string{"lock.acquire", "limiter.check", "accounts.find", "hasher.acquire", "slot.verify", "slot.release"}
	matched := append(slices.Clone(verified), "limiter.reset")
	tests := []struct {
		name             string
		caller           inport.Caller
		current, contact string
		exceeded         []domain.RateKey
		want             inport.Reason
		wantCalls        []string
		recorded         []outport.Event
	}{
		{"ログイン状態がない", callerOf(""), aliceSecret, newContact, nil, inport.ReasonSessionInvalid,
			[]string{"record"}, []outport.Event{{Kind: outport.EventSessionRejected, Source: testSource}}},
		{"照合の失敗の上限。現在の秘密が正しい", callerOf("alice"), aliceSecret, newContact, []domain.RateKey{changeFailures}, inport.ReasonRateLimited,
			[]string{"lock.acquire", "limiter.check", "record", "lock.release"}, limited(changeFailures)},
		{"照合の失敗の上限は、連絡先の検証より先", callerOf("alice"), aliceSecret, invalid, []domain.RateKey{changeFailures}, inport.ReasonRateLimited,
			[]string{"lock.acquire", "limiter.check", "record", "lock.release"}, limited(changeFailures)},
		{"正しくない連絡先。現在の秘密が正しい", callerOf("alice"), aliceSecret, invalid, nil, inport.ReasonContactInvalid,
			[]string{"lock.acquire", "limiter.check", "lock.release"}, nil},
		{"正しくない連絡先。現在の秘密が違う", callerOf("alice"), "wrong-secret", invalid, nil, inport.ReasonContactInvalid,
			[]string{"lock.acquire", "limiter.check", "lock.release"}, nil},
		{"現在の秘密が違う", callerOf("alice"), "wrong-secret", newContact, nil, inport.ReasonSecretMismatch,
			append(slices.Clone(verified), "limiter.add", "record", "lock.release"), mismatch},
		{"現在の秘密が129文字", callerOf("alice"), strings.Repeat("a", 129), newContact, nil, inport.ReasonSecretMismatch,
			[]string{"lock.acquire", "limiter.check", "limiter.add", "record", "lock.release"}, mismatch},
		{"今の連絡先と同じ。現在の秘密が違う", callerOf("alice"), "wrong-secret", aliceContact, nil, inport.ReasonSecretMismatch,
			append(slices.Clone(verified), "limiter.add", "record", "lock.release"), mismatch},
		{"今の連絡先と、大文字と小文字だけが違う。送信の上限に達している", callerOf("alice"), aliceSecret, strings.ToUpper(aliceContact), []domain.RateKey{perUser},
			inport.ReasonContactUnchanged, append(slices.Clone(matched), "lock.release"), nil},
		{"利用者ごとの、送信の上限が先", callerOf("alice"), aliceSecret, newContact, []domain.RateKey{perUser, perContact}, inport.ReasonRateLimited,
			append(slices.Clone(matched), "limiter.take", "record", "lock.release"), limited(perUser)},
		{"宛先ごとの、送信の上限", callerOf("alice"), aliceSecret, newContact, []domain.RateKey{perContact}, inport.ReasonRateLimited,
			append(slices.Clone(matched), "limiter.take", "record", "lock.release"), limited(perContact)},
	}
	for _, tt := range tests {
		fx, _ := contactRequestFixture(t)
		for _, key := range tt.exceeded {
			fx.limiter.exceeded[key] = true
		}
		err := fx.requestContactChange().Execute(ctx, inport.RequestContactChangeInput{Caller: tt.caller, CurrentSecret: tt.current, NewContact: tt.contact})
		wantRejected(t, err, tt.want)
		if !slices.Equal(fx.calls, tt.wantCalls) {
			t.Errorf("%s: 呼び出しの順が違う: got %v, want %v", tt.name, fx.calls, tt.wantCalls)
		}
		counted := tt.want == inport.ReasonSecretMismatch
		if counted != (len(fx.limiter.added) == 1) || (counted && !slices.Equal(fx.limiter.added[0], []domain.RateKey{changeFailures})) {
			t.Errorf("%s: 数えた単位が違う: %+v", tt.name, fx.limiter.added)
		}
		fx.wantRecorded(t, tt.recorded...)
	}
}

// CC-13、CC-21: 案内の送信の失敗は、記録して、結果に表さない。そのほかの失敗は、処理の失敗とし、案内を送らない。
// 枠と、排他は、返す。エラーの文面に、入力を含めない。
func TestRequestContactChange_PortFailures(t *testing.T) {
	boom := errors.New("障害")
	fx, in := contactRequestFixture(t)
	fx.guidance.err = boom
	if err := fx.requestContactChange().Execute(ctx, in); err != nil {
		t.Errorf("案内の失敗が、結果に表れた: %v", err)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventGuidanceFailed, Source: testSource, User: "alice", Err: boom})
	if len(fx.changes.rows) != 1 {
		t.Error("保管した変更を、取り消した")
	}

	for name, inject := range map[string]func(*fixture, *inport.RequestContactChangeInput){
		"ログイン状態を引けない":  func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.sessions.findErr = boom },
		"排他を得られない":     func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.locks.acquireErr = boom },
		"失敗の上限を判定できない": func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.limiter.checkErr = boom },
		"アカウントを引けない":   func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.accounts.findErr = boom },
		"枠を得られない":      func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.hasher.acquireErr = boom },
		"照合できない":       func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.hasher.verifyErr = boom },
		"失敗を数えられない": func(fx *fixture, in *inport.RequestContactChangeInput) {
			in.CurrentSecret = "wrong-secret"
			fx.limiter.addErr = boom
		},
		"数を消せない":       func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.limiter.resetErr = boom },
		"送信の上限を判定できない": func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.limiter.takeErr = boom },
		// 先の照合の Find は、通す。新しい連絡先が、登録されているかを確かめられない求めを、保管と、案内に進ませない(CC-04)。
		"新しい連絡先のアカウントを引けない": func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.accounts.findByContactErr = boom },
		"以前の変更を消せない": func(fx *fixture, in *inport.RequestContactChangeInput) {
			in.NewContact = bobContact
			fx.changes.deleteErr = boom
		},
		"変更を保管できない": func(fx *fixture, _ *inport.RequestContactChangeInput) { fx.changes.replaceErr = boom },
	} {
		fx, in := contactRequestFixture(t)
		inject(fx, &in)
		err := fx.requestContactChange().Execute(ctx, in)
		wantFailure(t, err)
		if strings.Contains(err.Error(), in.CurrentSecret) || strings.Contains(err.Error(), in.NewContact) {
			t.Errorf("%s: エラーの文面に、入力が含まれている: %v", name, err)
		}
		if len(fx.guidance.sent) != 0 || len(fx.changes.rows) != 0 || len(fx.recorder.events) != 0 {
			t.Errorf("%s: 失敗したのに、先に進んだ: %v", name, fx.calls)
		}
		fx.wantReleased(t, name)
	}
}

// contactChangeFixture は、アリスのアカウントと、確認を待つ、有効な変更がある。
func contactChangeFixture(t *testing.T) (*fixture, inport.CompleteContactChangeInput) {
	t.Helper()
	fx := newFixture()
	fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
	contact, err := domain.NewContact(newContact)
	if err != nil {
		t.Fatal(err)
	}
	const credential = "contact-change-credential"
	fx.changes.rows[digestOf(credential)] = domain.ContactChange{
		User: "alice", Contact: contact, Digest: digestOf(credential), ExpiresAt: t0.Add(domain.ContactChangeTTL),
	}
	return fx, inport.CompleteContactChangeInput{Caller: callerOf("alice"), Credential: credential}
}

// CC-02、CC-08、CC-09、CC-18: 排他の中で、資格を引いて、置き換え、排他を返した後に、記録する。上限を、数えず、消さない。
// 期限の直前には、完了できる。
func TestCompleteContactChange_Success(t *testing.T) {
	fx, in := contactChangeFixture(t)
	fx.clock.at = t0.Add(domain.ContactChangeTTL - time.Nanosecond)
	if err := fx.completeContactChange().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	if want := []string{"lock.acquire", "contactChanges.find", "accounts.replaceContact", "lock.release", "record"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	if !slices.Equal(fx.locks.users, []domain.UserID{"alice"}) {
		t.Errorf("排他を得た利用者が違う: %v", fx.locks.users)
	}
	if want := []contactReplaceCall{{change: digestOf(in.Credential), user: "alice"}}; !slices.Equal(fx.accounts.contactReplaces, want) {
		t.Errorf("置き換えが違う: %+v", fx.accounts.contactReplaces)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventContactChanged, Source: testSource, User: "alice"})
}

// CC-03、CC-08、CC-10: 無効な資格は、理由に依らず、同じ理由で拒否し、同じ形で記録する。利用者は、ログイン状態の利用者である。
func TestCompleteContactChange_InvalidCredential(t *testing.T) {
	for name, tt := range map[string]struct {
		change   func(*fixture, *inport.CompleteContactChangeInput)
		user     domain.UserID
		replaces int
	}{
		"引けない資格":  {func(_ *fixture, in *inport.CompleteContactChangeInput) { in.Credential = "unknown" }, "alice", 0},
		"期限ちょうど":  {func(fx *fixture, _ *inport.CompleteContactChangeInput) { fx.clock.at = t0.Add(time.Hour) }, "alice", 0},
		"利用者が異なる": {func(_ *fixture, in *inport.CompleteContactChangeInput) { in.Caller = callerOf("bob") }, "bob", 0},
		"排他を待つ間に、期限が来た": {func(fx *fixture, _ *inport.CompleteContactChangeInput) {
			fx.locks.onAcquire = func() { fx.clock.at = t0.Add(time.Hour) }
		}, "alice", 0},
		"排他を待つ間に、ほかの完了が、使用済みにした": {func(fx *fixture, _ *inport.CompleteContactChangeInput) {
			fx.locks.onAcquire = func() { clear(fx.changes.rows) }
		}, "alice", 0},
		"置き換えの時点で、資格がない": {func(fx *fixture, _ *inport.CompleteContactChangeInput) {
			fx.accounts.contactErr = outport.ErrContactChangeNotFound
		}, "alice", 1},
		"新しい連絡先が、ほかの利用者の連絡先である": {func(fx *fixture, _ *inport.CompleteContactChangeInput) {
			fx.accounts.contactErr = outport.ErrContactTaken
		}, "alice", 1},
	} {
		fx, in := contactChangeFixture(t)
		tt.change(fx, &in)
		wantRejected(t, fx.completeContactChange().Execute(ctx, in), inport.ReasonContactChangeInvalid)
		if len(fx.accounts.contactReplaces) != tt.replaces {
			t.Errorf("%s: 置き換えの呼び出しの数が違う: %v", name, fx.calls)
		}
		fx.wantReleased(t, name)
		fx.wantRecorded(t, outport.Event{Kind: outport.EventContactChangeRejected, Source: testSource, User: tt.user})
	}
}

// CC-03、CC-15: ログイン状態がない要求は、資格を引かずに拒否する。排他を待つ間に、ログイン状態が無効になった場合も、同じ理由で拒否する。
func TestCompleteContactChange_SessionInvalid(t *testing.T) {
	stale := callerOf("bob")
	stale.SessionMark = "mark-alice"
	for name, tt := range map[string]struct {
		caller    inport.Caller
		onAcquire func(*fixture)
		wantCalls []string
	}{
		"ログイン状態がない":   {callerOf(""), nil, []string{"record"}},
		"見分ける値が合わない":  {stale, nil, []string{"record"}},
		"待つ間に、無効になった": {callerOf("alice"), func(fx *fixture) { clear(fx.sessions.rows) }, []string{"lock.acquire", "record", "lock.release"}},
		"待つ間に、期限が来た":  {callerOf("alice"), func(fx *fixture) { fx.clock.at = t0.Add(domain.SessionTTL) }, []string{"lock.acquire", "record", "lock.release"}},
	} {
		fx, in := contactChangeFixture(t)
		in.Caller = tt.caller
		if tt.onAcquire != nil {
			fx.locks.onAcquire = func() { tt.onAcquire(fx) }
		}
		wantRejected(t, fx.completeContactChange().Execute(ctx, in), inport.ReasonSessionInvalid)
		if !slices.Equal(fx.calls, tt.wantCalls) {
			t.Errorf("%s: 呼び出しの順が違う: got %v, want %v", name, fx.calls, tt.wantCalls)
		}
		fx.wantRecorded(t, outport.Event{Kind: outport.EventSessionRejected, Source: testSource})
	}
}

// CC-10、CC-21: 出力ポートの失敗は、処理の失敗とし、記録しない。同時の書き込みによる、連絡先の重複を含む。排他は、返す。
func TestCompleteContactChange_PortFailures(t *testing.T) {
	boom := errors.New("障害")
	for name, inject := range map[string]func(*fixture){
		"ログイン状態を引けない":   func(fx *fixture) { fx.sessions.findErr = boom },
		"排他を得られない":      func(fx *fixture) { fx.locks.acquireErr = boom },
		"ログイン状態を引き直せない": func(fx *fixture) { fx.locks.onAcquire = func() { fx.sessions.findErr = boom } },
		"資格を引けない":       func(fx *fixture) { fx.changes.findErr = boom },
		"置き換えられない":      func(fx *fixture) { fx.accounts.contactErr = boom },
	} {
		fx, in := contactChangeFixture(t)
		inject(fx)
		err := fx.completeContactChange().Execute(ctx, in)
		wantFailure(t, err)
		if strings.Contains(err.Error(), in.Credential) {
			t.Errorf("%s: エラーの文面に、資格が含まれている: %v", name, err)
		}
		if name != "置き換えられない" && len(fx.accounts.contactReplaces) != 0 {
			t.Errorf("%s: 失敗したのに、置き換えに進んだ: %v", name, fx.calls)
		}
		fx.wantRecorded(t)
		fx.wantReleased(t, name)
	}
}
