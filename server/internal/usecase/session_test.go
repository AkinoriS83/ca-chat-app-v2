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
	aliceContact = "alice@example.com"
	aliceSecret  = "correct-secret"
)

func loginKeys(contact string) (perContact, perSource domain.RateKey) {
	return domain.RateKey{Limit: domain.LimitLoginFailurePerContact, Unit: contact},
		domain.RateKey{Limit: domain.LimitLoginFailurePerSource, Unit: testSource}
}

// RL-12、RL-16、RL-17、SR-17: 枠、判定、照合の順に行い、枠を返した後に、利用者の排他の中で、秘密を引き直す。成功で、連絡先ごとの数を消して、新しいログイン状態を与える。
func TestLogin_Success(t *testing.T) {
	fx := newFixture()
	user := testUsers[0]
	user.ProfileSeq = 3
	fx.addAccount(t, user, aliceContact, aliceSecret)
	out, err := fx.login().Execute(ctx, inport.LoginInput{Source: testSource, Contact: "Alice@Example.com", Secret: aliceSecret})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"hasher.acquire", "limiter.check", "accounts.findByContact", "slot.verify", "slot.release",
		"lock.acquire", "accounts.find", "limiter.reset", "sessions.create", "record", "lock.release"}
	if !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	perContact, perSource := loginKeys(aliceContact)
	if !slices.Equal(fx.limiter.checked[0], []domain.RateKey{perContact, perSource}) {
		t.Errorf("判定した単位が違う: %+v", fx.limiter.checked)
	}
	// 消すのは、連絡先ごとの数だけである。
	if !slices.Equal(fx.limiter.resets, []domain.RateKey{perContact}) {
		t.Errorf("消した単位が違う: %+v", fx.limiter.resets)
	}
	if out.Session.Me != (inport.NumberedProfileOutput{Profile: inport.ProfileOutput{ID: "alice", Handle: "alice_01", DisplayName: "アリス"}, Seq: 3}) {
		t.Errorf("本人のプロフィールが違う: %+v", out.Session.Me)
	}
	if len(out.Credential) != 43 || len(out.Session.SessionMark) != 32 {
		t.Errorf("資格、または、見分ける値の形が違う: %d, %d", len(out.Credential), len(out.Session.SessionMark))
	}
	if want := t0.Add(14 * 24 * time.Hour); !out.ExpiresAt.Equal(want) {
		t.Errorf("有効期限が違う: %v", out.ExpiresAt)
	}
	// 保管したログイン状態は、資格を変換した値で引ける。
	session, ok := fx.sessions.rows[digestOf(out.Credential)]
	if !ok || string(session.Mark) != out.Session.SessionMark || session.User.ID != "alice" || !session.ExpiresAt.Equal(out.ExpiresAt) {
		t.Errorf("保管したログイン状態が違う: %+v", session)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventLoginSucceeded, Source: testSource, User: "alice"})
	if !slices.Equal(fx.locks.users, []domain.UserID{"alice"}) {
		t.Errorf("排他を得た利用者が違う: %v", fx.locks.users)
	}
	fx.wantReleased(t, "成功")
}

// RL-17: ログインの前に、端末が示した資格を、採らない。示された資格のログイン状態は、無効にして、知らせる。
func TestLogin_InvalidatesPriorSession(t *testing.T) {
	fx := newFixture()
	fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)

	// ボブのログイン状態を示して、アリスとしてログインする。
	out, err := fx.login().Execute(ctx, inport.LoginInput{Source: testSource, Contact: aliceContact, Secret: aliceSecret, PriorCredential: "cred-bob"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Credential == "cred-bob" {
		t.Error("示された資格を、採った")
	}
	if _, ok := fx.sessions.rows[digestOf("cred-bob")]; ok {
		t.Error("前のログイン状態が、残っている")
	}
	if want := []endedCall{{user: "bob", session: "mark-bob"}}; !slices.Equal(fx.delivery.ended, want) {
		t.Errorf("前のログイン状態への知らせが違う: %v", fx.delivery.ended)
	}
	// 前のログイン状態を消すのは、新しいものを保管する前である。
	if i, j := slices.Index(fx.calls, "sessions.delete"), slices.Index(fx.calls, "sessions.create"); i < 0 || i > j {
		t.Errorf("消す順が違う: %v", fx.calls)
	}

	// どのログイン状態のものでもない資格を示した場合は、知らせない。攻撃者が決めた値は、資格にならない。
	fx.delivery.ended = nil
	out2, err := fx.login().Execute(ctx, inport.LoginInput{Source: testSource, Contact: aliceContact, Secret: aliceSecret, PriorCredential: "attacker-chosen"})
	if err != nil {
		t.Fatal(err)
	}
	if out2.Credential == "attacker-chosen" || out2.Credential == out.Credential || len(fx.delivery.ended) != 0 {
		t.Errorf("示された資格の扱いが違う: %v", fx.delivery.ended)
	}
	if _, ok := fx.sessions.rows[digestOf("attacker-chosen")]; ok {
		t.Error("示された資格が、ログイン状態になった")
	}
}

// RL-15、RL-16: 照合の失敗は、同じ理由で拒否し、連絡先ごとと、送信元ごとに数える。記録は、アカウントがある場合に、利用者のIDを含む。
func TestLogin_Failures(t *testing.T) {
	perSource := domain.RateKey{Limit: domain.LimitLoginFailurePerSource, Unit: testSource}
	tests := []struct {
		name            string
		contact, secret string
		wantCalls       []string
		wantAdded       []domain.RateKey
		wantUser        domain.UserID
	}{
		{"秘密が違う", aliceContact, "wrong-secret",
			[]string{"hasher.acquire", "limiter.check", "accounts.findByContact", "slot.verify", "limiter.add", "record", "slot.release"},
			[]domain.RateKey{{Limit: domain.LimitLoginFailurePerContact, Unit: aliceContact}, perSource}, "alice"},
		{"9文字以下の秘密も、照合する", aliceContact, "short",
			[]string{"hasher.acquire", "limiter.check", "accounts.findByContact", "slot.verify", "limiter.add", "record", "slot.release"},
			[]domain.RateKey{{Limit: domain.LimitLoginFailurePerContact, Unit: aliceContact}, perSource}, "alice"},
		{"アカウントがない(登録を完了していない)", "nobody@example.com", aliceSecret,
			[]string{"hasher.acquire", "limiter.check", "accounts.findByContact", "slot.spend", "limiter.add", "record", "slot.release"},
			[]domain.RateKey{{Limit: domain.LimitLoginFailurePerContact, Unit: "nobody@example.com"}, perSource}, ""},
		// 形式が正しくない入力は、枠を得ず、計算を行わず、送信元ごとにだけ数える。
		{"連絡先の形式が、正しくない", "not-a-contact", aliceSecret,
			[]string{"limiter.check", "limiter.add", "record"}, []domain.RateKey{perSource}, ""},
		{"129文字の秘密", aliceContact, strings.Repeat("a", 129),
			[]string{"limiter.check", "limiter.add", "record"}, []domain.RateKey{perSource}, ""},
	}
	for _, tt := range tests {
		fx := newFixture()
		fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
		_, err := fx.login().Execute(ctx, inport.LoginInput{Source: testSource, Contact: tt.contact, Secret: tt.secret})
		wantRejected(t, err, inport.ReasonLoginFailed)
		if !slices.Equal(fx.calls, tt.wantCalls) {
			t.Errorf("%s: 呼び出しの順が違う: got %v, want %v", tt.name, fx.calls, tt.wantCalls)
		}
		if len(fx.limiter.added) != 1 || !slices.Equal(fx.limiter.added[0], tt.wantAdded) {
			t.Errorf("%s: 数えた単位が違う: %+v", tt.name, fx.limiter.added)
		}
		fx.wantRecorded(t, outport.Event{Kind: outport.EventLoginFailed, Source: testSource, User: tt.wantUser})
		if len(fx.sessions.rows) != len(testUsers) {
			t.Errorf("%s: 失敗したのに、ログイン状態を与えた", tt.name)
		}
	}
}

// RL-16: 上限に達している間は、秘密が正しくても、照合せずに拒否する。アカウントを、引かない。
func TestLogin_RateLimited(t *testing.T) {
	perContact, perSource := loginKeys(aliceContact)
	for _, key := range []domain.RateKey{perContact, perSource} {
		fx := newFixture()
		fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
		fx.limiter.exceeded[key] = true
		_, err := fx.login().Execute(ctx, inport.LoginInput{Source: testSource, Contact: aliceContact, Secret: aliceSecret})
		wantRejected(t, err, inport.ReasonRateLimited)
		// 判定は、枠を得た後である(ADR-0015「ログインでの順」)。
		if want := []string{"hasher.acquire", "limiter.check", "record", "slot.release"}; !slices.Equal(fx.calls, want) {
			t.Errorf("%s: 呼び出しの順が違う: got %v, want %v", key.Limit.Name, fx.calls, want)
		}
		fx.wantRecorded(t, outport.Event{Kind: outport.EventRateLimited, Source: testSource, Limit: key.Limit.Name})
	}

	// 形式が正しくない入力も、送信元ごとの上限に達していれば、上限の拒否になり、数に加えない。
	fx := newFixture()
	fx.limiter.exceeded[perSource] = true
	_, err := fx.login().Execute(ctx, inport.LoginInput{Source: testSource, Contact: "not-a-contact", Secret: aliceSecret})
	wantRejected(t, err, inport.ReasonRateLimited)
	if len(fx.limiter.added) != 0 {
		t.Error("拒否した試行を、数えた")
	}
}

// RL-31: 出力ポートの失敗で、ログイン状態を与えない。枠は、返す。エラーの文面に、秘密を含めない。
func TestLogin_PortFailures(t *testing.T) {
	boom := errors.New("障害")
	tests := []struct {
		name   string
		secret string
		inject func(*fixture)
	}{
		{"枠を得られない", aliceSecret, func(fx *fixture) { fx.hasher.acquireErr = boom }},
		{"上限を判定できない", aliceSecret, func(fx *fixture) { fx.limiter.checkErr = boom }},
		{"アカウントを引けない", aliceSecret, func(fx *fixture) { fx.accounts.findErr = boom }},
		{"照合できない", aliceSecret, func(fx *fixture) { fx.hasher.verifyErr = boom }},
		{"失敗を数えられない", "wrong-secret", func(fx *fixture) { fx.limiter.addErr = boom }},
		{"排他を得られない", aliceSecret, func(fx *fixture) { fx.locks.acquireErr = boom }},
		{"アカウントを引き直せない", aliceSecret, func(fx *fixture) { fx.locks.onAcquire = func() { fx.accounts.findErr = boom } }},
		{"数を消せない", aliceSecret, func(fx *fixture) { fx.limiter.resetErr = boom }},
		{"前のログイン状態を消せない", aliceSecret, func(fx *fixture) { fx.sessions.deleteErr = boom }},
		{"ログイン状態を保管できない", aliceSecret, func(fx *fixture) { fx.sessions.createErr = boom }},
	}
	for _, tt := range tests {
		fx := newFixture()
		fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
		tt.inject(fx)
		out, err := fx.login().Execute(ctx, inport.LoginInput{Source: testSource, Contact: aliceContact, Secret: tt.secret, PriorCredential: "cred-bob"})
		wantFailure(t, err)
		if strings.Contains(err.Error(), tt.secret) || strings.Contains(err.Error(), aliceContact) {
			t.Errorf("%s: エラーの文面に、秘密、または、連絡先が含まれている: %v", tt.name, err)
		}
		if out.Credential != "" || slices.Contains(fx.calls, "record") {
			t.Errorf("%s: 失敗したのに、資格を返した、または、成功を記録した: %v", tt.name, fx.calls)
		}
		// ログイン状態は、増えない。
		if len(fx.sessions.rows) > len(testUsers) {
			t.Errorf("%s: 失敗したのに、ログイン状態が増えた", tt.name)
		}
		fx.wantReleased(t, tt.name)
	}
}

// SR-17: 照合の後、ログイン状態を保管する前に、秘密が置き換わった場合は、照合の失敗として、数え、記録し、拒否する。
// ログインの失敗の数と、同じブラウザの、前のログイン状態は、消さない。
func TestLogin_SecretReplacedAfterVerify(t *testing.T) {
	perContact, perSource := loginKeys(aliceContact)
	replaced := map[string]func(fx *fixture){
		"秘密が置き換わった": func(fx *fixture) { fx.addAccount(t, testUsers[0], aliceContact, "replaced-secret") },
		"アカウントがない":  func(fx *fixture) { clear(fx.accounts.byContact) },
	}
	for name, during := range replaced {
		fx := newFixture()
		fx.addAccount(t, testUsers[0], aliceContact, aliceSecret)
		fx.locks.onAcquire = func() { during(fx) }
		_, err := fx.login().Execute(ctx, inport.LoginInput{Source: testSource, Contact: aliceContact, Secret: aliceSecret, PriorCredential: "cred-bob"})
		wantRejected(t, err, inport.ReasonLoginFailed)
		want := []string{"hasher.acquire", "limiter.check", "accounts.findByContact", "slot.verify", "slot.release",
			"lock.acquire", "accounts.find", "limiter.add", "record", "lock.release"}
		if !slices.Equal(fx.calls, want) {
			t.Errorf("%s: 呼び出しの順が違う: got %v, want %v", name, fx.calls, want)
		}
		if len(fx.limiter.added) != 1 || !slices.Equal(fx.limiter.added[0], []domain.RateKey{perContact, perSource}) {
			t.Errorf("%s: 数えた単位が違う: %+v", name, fx.limiter.added)
		}
		fx.wantRecorded(t, outport.Event{Kind: outport.EventLoginFailed, Source: testSource, User: "alice"})
		if len(fx.sessions.rows) != len(testUsers) || len(fx.delivery.ended) != 0 {
			t.Errorf("%s: 拒否したのに、ログイン状態が変わった", name)
		}
	}
}

// RL-18、RL-19: ログアウトは、ログイン状態を消し、結び付いた口へ知らせて、記録する。
func TestLogout(t *testing.T) {
	fx := newFixture()
	if err := fx.logout().Execute(ctx, inport.LogoutInput{Caller: callerOf("alice")}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"sessions.delete", "delivery.invalidate", "record"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	if _, ok := fx.sessions.rows[digestOf("cred-alice")]; ok {
		t.Error("ログイン状態が、残っている")
	}
	if want := []endedCall{{user: "alice", session: "mark-alice"}}; !slices.Equal(fx.delivery.ended, want) {
		t.Errorf("知らせの宛先が違う: %v", fx.delivery.ended)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventLogout, Source: testSource, User: "alice"})

	// ログアウトの後、同じ資格では、拒否される(写し取った資格を含む)。
	err := fx.logout().Execute(ctx, inport.LogoutInput{Caller: callerOf("alice")})
	wantRejected(t, err, inport.ReasonSessionInvalid)

	fx = newFixture()
	fx.sessions.deleteErr = errors.New("障害")
	wantFailure(t, fx.logout().Execute(ctx, inport.LogoutInput{Caller: callerOf("bob")}))
	if len(fx.delivery.ended) != 0 {
		t.Error("消せなかったのに、知らせた")
	}
}

// RL-25、RL-38、RL-17: 操作している利用者の決定。4つの場合を、同じ理由で拒否し、記録する。
func TestResolveSession_Rejections(t *testing.T) {
	stale := callerOf("alice")
	stale.SessionMark = "mark-of-earlier-session"
	noMark := callerOf("alice")
	noMark.SessionMark = ""
	tests := []struct {
		name   string
		caller inport.Caller
		at     time.Time
	}{
		{"資格がない", callerOf(""), t0},
		{"引けない資格", callerOf("mallory"), t0},
		{"有効期限(14日)ちょうど", callerOf("alice"), t0.Add(14 * 24 * time.Hour)},
		{"見分ける値が合わない(先の利用者のタブ)", stale, t0},
		{"見分ける値がない", noMark, t0},
	}
	for _, tt := range tests {
		fx := newFixture()
		fx.clock.at = tt.at
		// 5つの操作が、同じ理由で拒否する。相手の有無に、依らない。
		_, err1 := fx.sendMessage().Execute(ctx, inport.SendMessageInput{Caller: tt.caller, PartnerID: "bob", SendID: sendID1, Body: "a"})
		_, err2 := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: tt.caller, PartnerID: "nobody"})
		_, err3 := fx.findPartner().Execute(ctx, inport.FindPartnerInput{Caller: tt.caller, Handle: "bob_02"})
		_, err4 := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: tt.caller}, &fakeSink{})
		err5 := fx.logout().Execute(ctx, inport.LogoutInput{Caller: tt.caller})
		for i, err := range []error{err1, err2, err3, err4, err5} {
			if err == nil {
				t.Fatalf("%s: 操作 %d が、拒否されなかった", tt.name, i+1)
			}
			wantRejected(t, err, inport.ReasonSessionInvalid)
		}
		// 拒否のたびに、記録する。ほかの出力ポートは、呼ばない。
		if want := slices.Repeat([]string{"record"}, 5); !slices.Equal(fx.calls, want) || len(fx.events) != 0 {
			t.Errorf("%s: 拒否のほかに、出力ポートを呼んだ: %v %v", tt.name, fx.calls, fx.events)
		}
		for _, e := range fx.recorder.events {
			if e.Kind != outport.EventSessionRejected || e.Source != testSource {
				t.Errorf("%s: 記録が違う: %+v", tt.name, e)
			}
		}
		// ログイン状態は、消さない。見分ける値が合わない場合のログイン状態は、後の利用者のものである(RL-38)。
		if len(fx.sessions.rows) != len(testUsers) {
			t.Errorf("%s: 拒否で、ログイン状態を消した", tt.name)
		}
	}
}

// RL-17: 14日の直前までは、有効である。操作によって、延びない。
func TestResolveSession_ValidUntilJustBeforeExpiry(t *testing.T) {
	fx := newFixture()
	fx.clock.at = t0.Add(14*24*time.Hour - time.Nanosecond)
	if _, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "bob"}); err != nil {
		t.Fatalf("14日の直前に、拒否された: %v", err)
	}
	if got := fx.sessions.rows[digestOf("cred-alice")].ExpiresAt; !got.Equal(t0.Add(domain.SessionTTL)) {
		t.Errorf("操作で、有効期限が変わった: %v", got)
	}
	if slices.Contains(fx.calls, "sessions.create") {
		t.Error("操作で、ログイン状態を、保管し直した")
	}
}

func TestCurrentSession(t *testing.T) {
	fx := newFixture()
	session := fx.sessions.rows[digestOf("cred-bob")]
	session.User.ProfileSeq = 4
	fx.sessions.rows[digestOf("cred-bob")] = session
	out, loggedIn, err := fx.currentSession().Execute(ctx, inport.CurrentSessionInput{Credential: "cred-bob"})
	if err != nil || !loggedIn {
		t.Fatalf("ログイン状態が、返らない: %v %v", loggedIn, err)
	}
	if out.SessionMark != "mark-bob" || out.Me != (inport.NumberedProfileOutput{Profile: inport.ProfileOutput{ID: "bob", Handle: "bob_02", DisplayName: "ボブ"}, Seq: 4}) {
		t.Errorf("結果が違う: %+v", out)
	}
	// ない場合と、無効な場合は、拒否とせず、記録もしない。
	for _, credential := range []string{"", "unknown"} {
		if _, loggedIn, err := fx.currentSession().Execute(ctx, inport.CurrentSessionInput{Credential: credential}); err != nil || loggedIn {
			t.Errorf("資格 %q: 結果が違う: %v %v", credential, loggedIn, err)
		}
	}
	fx.clock.at = t0.Add(domain.SessionTTL)
	if _, loggedIn, err := fx.currentSession().Execute(ctx, inport.CurrentSessionInput{Credential: "cred-bob"}); err != nil || loggedIn {
		t.Errorf("期限の後: 結果が違う: %v %v", loggedIn, err)
	}
	if len(fx.calls) != 0 {
		t.Errorf("記録した、または、ほかの出力ポートを呼んだ: %v", fx.calls)
	}
	fx.sessions.findErr = errors.New("障害")
	if _, loggedIn, err := fx.currentSession().Execute(ctx, inport.CurrentSessionInput{Credential: "cred-bob"}); err == nil || loggedIn {
		t.Error("引けなかったのに、失敗が返らない")
	}
}
