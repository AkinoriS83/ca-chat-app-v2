package usecase

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// presenceFixture は、アリスとボブの会話が成立している。
func presenceFixture() *fixture {
	fx := newFixture()
	fx.conversations.convs["alice"] = []domain.Conversation{{Partner: userByID("bob")}}
	fx.conversations.convs["bob"] = []domain.Conversation{{Partner: userByID("alice")}}
	return fx
}

// open は、name のログイン状態で、配信の接続を登録し、解除する関数を返す。
func (fx *fixture) open(t *testing.T, name string) func() {
	t.Helper()
	cancel, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf(name)}, &fakeSink{})
	if err != nil {
		t.Fatal(err)
	}
	return cancel
}

// addSession は、user の、もう1つのログイン状態(別の端末)を加える。callerOf(name) で示せる。
func (fx *fixture) addSession(name string, user domain.UserID, expiresAt time.Time) {
	fx.sessions.rows[digestOf("cred-"+name)] = domain.Session{
		Mark: domain.SessionMark("mark-" + name), User: userByID(user), ExpiresAt: expiresAt,
	}
}

func (fx *fixture) advanceTo(at time.Time) {
	fx.clock.at = at
	fx.advancePresence().Execute(ctx, inport.AdvancePresenceInput{})
}

// wantPresences は、届けた変化が、すべてボブだけに宛てた、アリスの、want の通りの列であることを確かめる。
// 番号は、1から、1つずつ進む。
func (fx *fixture) wantPresences(t *testing.T, when string, want ...bool) {
	t.Helper()
	if len(fx.delivery.presences) != len(want) {
		t.Fatalf("%s: 届けた変化の数が違う: got %+v, want %v", when, fx.delivery.presences, want)
	}
	for i, online := range want {
		got := fx.delivery.presences[i]
		if !slices.Equal(got.recipients, []domain.UserID{"bob"}) {
			t.Errorf("%s: 宛先が違う: %v", when, got.recipients)
		}
		if w := (domain.UserPresence{User: "alice", Online: online, Seq: uint64(i + 1)}); got.presence != w {
			t.Errorf("%s: 変化が違う: got %+v, want %+v", when, got.presence, w)
		}
	}
}

// PS-01、PS-02、PS-13: 登録で、オンラインを、相手だけに届ける。解除の後、30秒の直前までは届けず、30秒で、オフラインを届ける。
func TestPresence_JoinAndGrace(t *testing.T) {
	fx := presenceFixture()
	cancel := fx.open(t, "alice")
	fx.wantPresences(t, "登録", true)

	cancel()
	cancel() // 2度目は、何もしない
	fx.advanceTo(t0.Add(30*time.Second - time.Nanosecond))
	fx.wantPresences(t, "30秒の直前", true)
	fx.advanceTo(t0.Add(30 * time.Second))
	fx.wantPresences(t, "30秒", true, false)
	fx.advanceTo(t0.Add(time.Hour))
	fx.wantPresences(t, "その後", true, false)
}

// PS-02: 猶予の間に登録すると、変化を届けない。
func TestPresence_RejoinWithinGrace(t *testing.T) {
	fx := presenceFixture()
	fx.open(t, "alice")()
	fx.clock.at = t0.Add(29 * time.Second)
	fx.open(t, "alice")
	fx.advanceTo(t0.Add(time.Hour))
	fx.wantPresences(t, "開き直した後", true)
}

// 猶予が終わった後、時間の経過を進める前に登録すると、最後の状態(オンライン)だけを、進んだ番号で届ける。
func TestPresence_RejoinJustAfterGrace(t *testing.T) {
	fx := presenceFixture()
	fx.open(t, "alice")()
	fx.clock.at = t0.Add(30 * time.Second)
	fx.open(t, "alice")
	if n := len(fx.delivery.presences); n != 2 {
		t.Fatalf("届けた変化の数が違う: %+v", fx.delivery.presences)
	}
	if got := fx.delivery.presences[1].presence; got != (domain.UserPresence{User: "alice", Online: true, Seq: 3}) {
		t.Errorf("変化が違う: %+v", got)
	}
}

// PS-04: 同じログイン状態の2つの接続、2つのログイン状態の接続の、一方を失っても、届けない。
func TestPresence_OtherConnectionRemains(t *testing.T) {
	fx := presenceFixture()
	first := fx.open(t, "alice")
	fx.open(t, "alice")
	first()
	fx.advanceTo(t0.Add(time.Hour))
	fx.wantPresences(t, "2つのタブの一方を閉じた", true)

	fx = presenceFixture()
	fx.addSession("alice-phone", "alice", t0.Add(domain.SessionTTL))
	fx.open(t, "alice")
	fx.open(t, "alice-phone")
	if err := fx.logout().Execute(ctx, inport.LogoutInput{Caller: callerOf("alice")}); err != nil {
		t.Fatal(err)
	}
	fx.advanceTo(t0.Add(time.Hour))
	fx.wantPresences(t, "2つの端末の一方でログアウトした", true)
}

// PS-05: ログアウトは、時間を置かずに、オフラインを届ける。同じブラウザの、ほかの接続と、進んでいた猶予も、続けない。
func TestPresence_Logout(t *testing.T) {
	logout := func(t *testing.T, fx *fixture, name string) {
		t.Helper()
		if err := fx.logout().Execute(ctx, inport.LogoutInput{Caller: callerOf(name)}); err != nil {
			t.Fatal(err)
		}
	}
	fx := presenceFixture()
	fx.open(t, "alice")
	fx.open(t, "alice")
	logout(t, fx, "alice")
	fx.wantPresences(t, "2つのタブがある", true, false)

	// 一方の端末を閉じて、猶予の間に、接続のない、もう一方の端末でログアウトする。
	fx = presenceFixture()
	fx.addSession("alice-phone", "alice", t0.Add(domain.SessionTTL))
	fx.open(t, "alice")()
	logout(t, fx, "alice-phone")
	fx.wantPresences(t, "猶予の間", true, false)

	// 接続したことのない利用者のログアウトは、何も届けない。
	fx = presenceFixture()
	logout(t, fx, "alice")
	fx.wantPresences(t, "接続がない")
}

// PS-05: ログインで、前のログイン状態を消した場合、オフラインになるのは、前のログイン状態の利用者である。
func TestPresence_LoginEndsPriorSession(t *testing.T) {
	fx := presenceFixture()
	fx.addAccount(t, userByID("carol"), "carol@example.com", aliceSecret)
	fx.open(t, "alice")
	in := inport.LoginInput{Source: testSource, Contact: "carol@example.com", Secret: aliceSecret, PriorCredential: "cred-alice"}
	if _, err := fx.login().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	fx.wantPresences(t, "キャロルのログイン", true, false)
}

// PS-05、R-1: 登録の有効期限の到来で、オフラインを届ける。定期的な処理(Sweep)は、変化を届けない。
func TestPresence_Expiry(t *testing.T) {
	fx := presenceFixture()
	fx.open(t, "alice")
	fx.advanceTo(t0.Add(domain.SessionTTL - time.Nanosecond))
	fx.wantPresences(t, "期限の直前", true)
	fx.clock.at = t0.Add(domain.SessionTTL)
	fx.sessions.expired = []domain.SessionMark{"mark-alice"}
	if err := fx.sweep().Execute(ctx, inport.SweepInput{}); err != nil {
		t.Fatal(err)
	}
	fx.wantPresences(t, "定期的な処理", true)
	fx.advanceTo(t0.Add(domain.SessionTTL))
	fx.wantPresences(t, "期限", true, false)
}

// PS-03、PS-14: 登録の後の確かめ直しで、無効と分かった場合は、猶予を置かず、引けなかった場合は、猶予を置く。
func TestPresence_RecheckAfterRegister(t *testing.T) {
	recheck := func(afterFirst func(fx *fixture)) *fixture {
		fx := presenceFixture()
		finds := 0
		fx.sessions.afterFind = func() {
			if finds++; finds == 1 {
				afterFirst(fx)
			}
		}
		if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("alice")}, &fakeSink{}); err == nil {
			t.Fatal("登録が、残った")
		}
		return fx
	}
	fx := recheck(func(fx *fixture) { delete(fx.sessions.rows, digestOf("cred-alice")) })
	fx.wantPresences(t, "無効と分かった", true, false)

	fx = recheck(func(fx *fixture) { fx.sessions.findErr = errors.New("障害") })
	fx.wantPresences(t, "引けなかった", true)
	fx.advanceTo(t0.Add(30 * time.Second))
	fx.wantPresences(t, "引けなかった後の30秒", true, false)
}

// PS-14: 拒否された登録は、誰も、オンラインにしない。
func TestPresence_RejectedSubscribe(t *testing.T) {
	stale := callerOf("alice")
	stale.SessionMark = "mark-other"
	for _, caller := range []inport.Caller{callerOf(""), callerOf("mallory"), stale} {
		fx := presenceFixture()
		_, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: caller}, &fakeSink{})
		wantRejected(t, err, inport.ReasonSessionInvalid)
		if len(fx.delivery.states) != 0 || len(fx.delivery.presences) != 0 {
			t.Errorf("拒否したのに、状態が変わった: %+v", fx.delivery)
		}
	}
}

// PS-09、PS-13: 会話が成立している相手がいなければ、届けない。相手は、変化のたびに、引き直す。
func TestPresence_RecipientsAreLookedUpEachTime(t *testing.T) {
	fx := newFixture()
	fx.open(t, "alice")
	if len(fx.delivery.presences) != 0 {
		t.Fatalf("相手がいないのに、届けた: %+v", fx.delivery.presences)
	}
	fx.conversations.convs["alice"] = []domain.Conversation{{Partner: userByID("carol")}}
	if err := fx.logout().Execute(ctx, inport.LogoutInput{Caller: callerOf("alice")}); err != nil {
		t.Fatal(err)
	}
	if n := len(fx.delivery.presences); n != 1 || !slices.Equal(fx.delivery.presences[0].recipients, []domain.UserID{"carol"}) {
		t.Errorf("宛先が違う: %+v", fx.delivery.presences)
	}
}

// PS-15、PS-16: 宛先を引けなかった場合は、届けず、利用者のIDを添えずに記録し、操作の結果を変えない。
func TestPresence_PartnerLookupFailure(t *testing.T) {
	failure := errors.New("障害")
	failed := outport.Event{Kind: outport.EventPresenceDeliveryFailed, Err: failure}

	fx := presenceFixture()
	fx.conversations.err = failure
	cancel := fx.open(t, "alice")
	cancel()
	fx.advanceTo(t0.Add(30 * time.Second))
	fx.wantPresences(t, "接続と、猶予の終わり")
	fx.wantRecorded(t, failed, failed)

	fx = presenceFixture()
	fx.open(t, "alice")
	fx.conversations.err = failure
	if err := fx.logout().Execute(ctx, inport.LogoutInput{Caller: callerOf("alice")}); err != nil {
		t.Errorf("ログアウトの結果が、変わった: %v", err)
	}
	fx.wantRecorded(t, failed, outport.Event{Kind: outport.EventLogout, Source: testSource, User: "alice"})

	fx = presenceFixture()
	fx.addAccount(t, userByID("alice"), aliceContact, aliceSecret)
	fx.open(t, "alice")
	fx.conversations.err = failure
	out, err := fx.login().Execute(ctx, inport.LoginInput{Source: testSource, Contact: aliceContact, Secret: aliceSecret, PriorCredential: "cred-alice"})
	if err != nil || out.Credential == "" {
		t.Errorf("ログインの結果が、変わった: %v", err)
	}
	fx.wantRecorded(t, failed, outport.Event{Kind: outport.EventLoginSucceeded, Source: testSource, User: "alice"})
}

// oneFailure は、failFor の相手だけを、引けない。
type oneFailure struct {
	*fakeConversations
	failFor domain.UserID
	ctxErr  error // 最後に渡された ctx の、終わった理由
}

func (f *oneFailure) Partners(ctx context.Context, user domain.UserID) ([]domain.UserID, error) {
	f.ctxErr = ctx.Err()
	if user == f.failFor {
		return nil, errors.New("障害")
	}
	return f.fakeConversations.Partners(ctx, user)
}

// PS-15: 1人の変化を届けられなくても、残りの変化を届ける。要求が終わっていても、届ける。
func TestPresence_ContinuesAfterFailure(t *testing.T) {
	fx := presenceFixture()
	fx.open(t, "alice")()
	fx.open(t, "bob")()
	fx.delivery.presences = nil
	fx.clock.at = t0.Add(30 * time.Second)

	ended, end := context.WithCancel(ctx)
	end()
	conversations := &oneFailure{fakeConversations: fx.conversations, failFor: "bob"}
	NewAdvancePresence(fx.delivery, conversations, fx.recorder, fx.clock.now).Execute(ended, inport.AdvancePresenceInput{})
	if n := len(fx.delivery.presences); n != 1 || fx.delivery.presences[0].presence.User != "alice" {
		t.Errorf("残りの変化を、届けていない: %+v", fx.delivery.presences)
	}
	if len(fx.recorder.events) != 1 {
		t.Errorf("記録の数が違う: %+v", fx.recorder.events)
	}
	if conversations.ctxErr != nil {
		t.Errorf("終わった要求の取り消しを、引く操作に渡した: %v", conversations.ctxErr)
	}
}

// PS-14: 包む口は、有効期限の時点から、変化を渡さず、無効を、1度だけ知らせる。
func TestPresence_SinkStopsAtExpiry(t *testing.T) {
	fx := presenceFixture()
	sink := &fakeSink{}
	if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("bob")}, sink); err != nil {
		t.Fatal(err)
	}
	registered := fx.delivery.registered["bob"][0]
	change := domain.UserPresence{User: "alice", Online: true, Seq: 7}

	fx.clock.at = t0.Add(domain.SessionTTL - time.Nanosecond)
	registered.DeliverPresence(change)
	if want := []inport.PresenceOutput{{UserID: "alice", Online: true, Seq: 7}}; !slices.Equal(sink.presences, want) {
		t.Errorf("渡した内容が違う: %+v", sink.presences)
	}
	fx.clock.at = t0.Add(domain.SessionTTL)
	registered.DeliverPresence(change)
	registered.DeliverPresence(change)
	if len(sink.presences) != 1 || !slices.Equal(sink.notices, []inport.Notice{inport.NoticeSessionInvalidated}) {
		t.Errorf("期限の後の扱いが違う: %+v %v", sink.presences, sink.notices)
	}
}

// setOnline は、user を、接続の登録がある状態にする。番号は、1 になる。
func setOnline(fx *fixture, user domain.UserID) {
	fx.delivery.states[user], _ = domain.Presence{}.Joined("mark-of-"+domain.SessionMark(user), t0.Add(time.Hour), t0)
}

// PS-07、PS-17: 一覧の各会話に、相手の状態と番号を添える。続きにも、求めた時点の状態を添える。1回に返すのは、50件までである。
func TestListConversations_Presence(t *testing.T) {
	fx := newFixture()
	fillConversations(fx, 51)
	setOnline(fx, hexID(51)) // 1件目
	setOnline(fx, hexID(1))  // 51件目
	list := func(after *string) inport.ConversationListOutput {
		t.Helper()
		out, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("alice"), After: after})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range out.Conversations {
			want := inport.PresenceOutput{UserID: c.Partner.Profile.ID}
			if c.Partner.Profile.ID == string(hexID(51)) || c.Partner.Profile.ID == string(hexID(1)) {
				want.Online, want.Seq = true, 1
			}
			if c.Presence != want {
				t.Errorf("相手 %s のプレゼンスが違う: %+v", c.Partner.Profile.ID, c.Presence)
			}
		}
		return out
	}
	first := list(nil)
	if len(first.Conversations) != 50 || first.Next == "" {
		t.Fatalf("件数か、起点が違う: %d %q", len(first.Conversations), first.Next)
	}
	if rest := list(&first.Next); len(rest.Conversations) != 1 {
		t.Fatalf("続きの件数が違う: %d", len(rest.Conversations))
	}
}

// PS-07、PS-09、PS-13: 会話を開く取得は、会話が成立している場合にだけ、相手の状態を添える。遡る取得には、添えない。
func TestReadHistory_Presence(t *testing.T) {
	fx := newFixture()
	fillHistory(t, fx, 2) // アリスとボブの会話
	setOnline(fx, "alice")
	tests := []struct {
		name            string
		caller, partner string
		before          *string
		want            *inport.PresenceOutput
	}{
		{"オンラインの相手", "bob", "alice", nil, &inport.PresenceOutput{UserID: "alice", Online: true, Seq: 1}},
		{"オフラインの相手", "alice", "bob", nil, &inport.PresenceOutput{UserID: "bob"}},
		{"成立していない相手", "carol", "alice", nil, nil},
		{"遡る取得", "bob", "alice", ptr("2"), nil},
		{"遡る取得で、結果がない", "bob", "alice", ptr("1"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf(tt.caller), PartnerID: tt.partner, Before: tt.before})
			if err != nil {
				t.Fatal(err)
			}
			if (out.Presence == nil) != (tt.want == nil) || (tt.want != nil && *out.Presence != *tt.want) {
				t.Errorf("プレゼンスが違う: got %+v, want %+v", out.Presence, tt.want)
			}
		})
	}
}
