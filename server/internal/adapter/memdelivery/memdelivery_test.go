package memdelivery

import (
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

type recSink struct {
	mu          sync.Mutex
	got         []domain.Message
	presences   []domain.UserPresence
	profiles    []domain.User
	invalidated int
	onDeliver   func()
	onInvalid   func()
}

func (s *recSink) SessionInvalidated() {
	s.mu.Lock()
	s.invalidated++
	s.mu.Unlock()
	if s.onInvalid != nil {
		s.onInvalid()
	}
}

func (s *recSink) invalidatedCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.invalidated
}

func (s *recSink) Deliver(msg domain.Message) {
	s.mu.Lock()
	s.got = append(s.got, msg)
	s.mu.Unlock()
	if s.onDeliver != nil {
		s.onDeliver()
	}
}

func (s *recSink) DeliverPresence(p domain.UserPresence) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.presences = append(s.presences, p)
}

func (s *recSink) DeliverProfile(user domain.User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profiles = append(s.profiles, user)
}

func (s *recSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.got)
}

var t0 = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

const ttl = time.Hour

func joined(session domain.SessionMark) outport.PresenceStep {
	return func(p domain.Presence) (domain.Presence, bool) { return p.Joined(session, t0.Add(ttl), t0) }
}

func left(session domain.SessionMark) outport.PresenceStep {
	return func(p domain.Presence) (domain.Presence, bool) { return p.Left(session, t0) }
}

func ended(session domain.SessionMark) outport.PresenceStep {
	return func(p domain.Presence) (domain.Presence, bool) { return p.SessionEnded(session, t0) }
}

func elapsed(at time.Time) outport.PresenceStep {
	return func(p domain.Presence) (domain.Presence, bool) { return p.Elapsed(at) }
}

// register は、実際の変わり方を渡して、登録し、解除する関数を返す。
func register(r *Registry, user domain.UserID, session domain.SessionMark, sink outport.MessageSink) func() {
	unregister, _, _ := r.Register(user, session, sink, joined(session))
	return func() { unregister(left(session)) }
}

func message(t *testing.T, position int64) domain.Message {
	t.Helper()
	pair, err := domain.NewPair("alice", "bob")
	if err != nil {
		t.Fatal(err)
	}
	return domain.Message{Pair: pair, Sender: "alice", Body: domain.RestoreBody("x"), Position: position}
}

// 宛先の利用者の、すべての口に渡す。宛先でない利用者の口には、渡さない(WS-31)。
func TestDeliver_ToAllSinksOfRecipientsOnly(t *testing.T) {
	r := New()
	alice1, alice2, bob, carol := &recSink{}, &recSink{}, &recSink{}, &recSink{}
	register(r, "alice", "session-alice", alice1)
	register(r, "alice", "session-alice", alice2)
	register(r, "bob", "session-bob", bob)
	register(r, "carol", "session-carol", carol)

	r.Deliver([]domain.UserID{"alice", "bob"}, message(t, 1))

	if alice1.count() != 1 || alice2.count() != 1 || bob.count() != 1 {
		t.Errorf("宛先の口に、渡っていない: alice1=%d alice2=%d bob=%d", alice1.count(), alice2.count(), bob.count())
	}
	if carol.count() != 0 {
		t.Errorf("宛先でない利用者の口に、渡した: %d", carol.count())
	}
	if alice1.got[0].Position != 1 {
		t.Errorf("渡したメッセージが違う: %+v", alice1.got[0])
	}
}

// 解除の後は、渡さない。解除は、その口だけを取り除く。何度呼んでもよい(WS-31)。
func TestUnregister(t *testing.T) {
	r := New()
	first, second := &recSink{}, &recSink{}
	unregisterFirst := register(r, "alice", "session-alice", first)
	register(r, "alice", "session-alice", second)

	unregisterFirst()
	unregisterFirst()
	r.Deliver([]domain.UserID{"alice"}, message(t, 1))

	if first.count() != 0 {
		t.Error("解除した口に、渡した")
	}
	if second.count() != 1 {
		t.Error("同じ利用者の、ほかの口が、取り除かれた")
	}
}

// 登録した口がない利用者への配信は、何もしない。
func TestDeliver_NoSinks(t *testing.T) {
	r := New()
	unregister := register(r, "alice", "session-alice", &recSink{})
	unregister()
	r.Deliver([]domain.UserID{"alice", "bob"}, message(t, 1))
	if len(r.entries) != 0 || len(r.byUser) != 0 || len(r.bySession) != 0 {
		t.Errorf("解除の後に、項目が残っている: %v", r.entries)
	}
}

// 口の中から、解除が呼ばれても、止まらない。
func TestDeliver_UnregisterFromInsideSink(t *testing.T) {
	r := New()
	sink := &recSink{}
	var unregister func()
	sink.onDeliver = func() { unregister() }
	unregister = register(r, "alice", "session-alice", sink)

	r.Deliver([]domain.UserID{"alice"}, message(t, 1))
	r.Deliver([]domain.UserID{"alice"}, message(t, 2))

	if sink.count() != 1 {
		t.Errorf("解除の後に、渡した: %d", sink.count())
	}
}

// 登録、解除、配信を、並行して行っても、誤りがない(-race で確かめる)。
func TestConcurrentUse(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				unregister := register(r, "alice", "session-alice", &recSink{})
				r.Deliver([]domain.UserID{"alice", "bob"}, message(t, int64(j)))
				unregister()
			}
		}()
	}
	wg.Wait()
}

// RL-18: 無効になったログイン状態に結び付いた、すべての口へ届け、登録を解除する。その後は、メッセージを渡さない。
// 同じ利用者の、ほかのログイン状態の口と、ほかの利用者の口には、届けない。
func TestInvalidate(t *testing.T) {
	r := New()
	tab1, tab2, otherBrowser, bob := &recSink{}, &recSink{}, &recSink{}, &recSink{}
	register(r, "alice", "session-1", tab1)
	register(r, "alice", "session-1", tab2)
	register(r, "alice", "session-2", otherBrowser)
	register(r, "bob", "session-3", bob)

	r.InvalidateExpired([]domain.SessionMark{"session-1", "session-unknown"})

	if tab1.invalidatedCount() != 1 || tab2.invalidatedCount() != 1 {
		t.Errorf("無効になったログイン状態の口に、届いていない: %d %d", tab1.invalidatedCount(), tab2.invalidatedCount())
	}
	if otherBrowser.invalidatedCount() != 0 || bob.invalidatedCount() != 0 {
		t.Errorf("ほかのログイン状態の口に、届いた: %d %d", otherBrowser.invalidatedCount(), bob.invalidatedCount())
	}

	r.Deliver([]domain.UserID{"alice", "bob"}, message(t, 1))
	if tab1.count() != 0 || tab2.count() != 0 {
		t.Errorf("無効にした後に、メッセージを渡した: %d %d", tab1.count(), tab2.count())
	}
	if otherBrowser.count() != 1 || bob.count() != 1 {
		t.Errorf("有効なログイン状態の口に、渡っていない: %d %d", otherBrowser.count(), bob.count())
	}

	// 2度目は、何も届けない。複数のログイン状態を、まとめて、無効にできる。
	r.InvalidateExpired([]domain.SessionMark{"session-1"})
	r.InvalidateExpired([]domain.SessionMark{"session-2", "session-3"})
	if tab1.invalidatedCount() != 1 || otherBrowser.invalidatedCount() != 1 || bob.invalidatedCount() != 1 {
		t.Errorf("届いた回数が違う: %d %d %d", tab1.invalidatedCount(), otherBrowser.invalidatedCount(), bob.invalidatedCount())
	}
	if len(r.entries) != 0 || len(r.byUser) != 0 || len(r.bySession) != 0 {
		t.Errorf("登録が、残っている: %d %d %d", len(r.entries), len(r.byUser), len(r.bySession))
	}
}

// 口の中から、解除が呼ばれても、止まらない。無効にした後の解除は、何もしない。
func TestInvalidate_UnregisterInsideSink(t *testing.T) {
	r := New()
	sink := &recSink{}
	unregister := register(r, "alice", "session-1", sink)
	sink.onInvalid = unregister
	r.InvalidateExpired([]domain.SessionMark{"session-1"})
	unregister()
	if sink.invalidatedCount() != 1 {
		t.Errorf("届いた回数が違う: %d", sink.invalidatedCount())
	}

	// 解除した口には、届けない。
	other := &recSink{}
	register(r, "alice", "session-1", other)()
	r.InvalidateExpired([]domain.SessionMark{"session-1"})
	if other.invalidatedCount() != 0 {
		t.Error("解除した口に、届いた")
	}
}

// PS-08、PS-13: 変化は、宛先の利用者の、すべての口へ渡し、ほかの利用者の口には、渡さない。
func TestDeliverPresence_ToAllSinksOfRecipientsOnly(t *testing.T) {
	r := New()
	tab, other, carol := &recSink{}, &recSink{}, &recSink{}
	register(r, "bob", "session-1", tab)
	register(r, "bob", "session-2", other)
	register(r, "carol", "session-3", carol)

	change := domain.UserPresence{User: "alice", Online: true, Seq: 1}
	r.DeliverPresence([]domain.UserID{"bob", "dave"}, change)
	for name, sink := range map[string]*recSink{"1つ目": tab, "2つ目": other} {
		if len(sink.presences) != 1 || sink.presences[0] != change {
			t.Errorf("%s: 渡した変化が違う: %+v", name, sink.presences)
		}
	}
	if len(carol.presences) != 0 {
		t.Errorf("宛先でない利用者の口に、渡した: %+v", carol.presences)
	}
}

// PF-08、PF-09、PF-11: 変更は、宛先の利用者の、すべての口へ渡し、ほかの利用者の口と、無効にした口には、渡さない。
func TestDeliverProfile_ToAllSinksOfRecipientsOnly(t *testing.T) {
	r := New()
	self, tab, other, ended1, carol := &recSink{}, &recSink{}, &recSink{}, &recSink{}, &recSink{}
	register(r, "alice", "session-0", self)
	register(r, "bob", "session-1", tab)
	register(r, "bob", "session-2", other)
	register(r, "bob", "session-3", ended1)
	register(r, "carol", "session-4", carol)
	r.Invalidate("bob", "session-3", ended("session-3"))

	change := domain.User{
		ID: "alice", Handle: domain.RestoreHandle("new_alice"), DisplayName: domain.RestoreDisplayName("新しいアリス"), ProfileSeq: 1,
	}
	r.DeliverProfile([]domain.UserID{"alice", "bob", "dave"}, change)
	for name, sink := range map[string]*recSink{"本人": self, "1つ目": tab, "2つ目": other} {
		if len(sink.profiles) != 1 || sink.profiles[0] != change {
			t.Errorf("%s: 渡した変更が違う: %+v", name, sink.profiles)
		}
	}
	for name, sink := range map[string]*recSink{"宛先でない利用者": carol, "無効にした口": ended1} {
		if len(sink.profiles) != 0 {
			t.Errorf("%s: 渡した: %+v", name, sink.profiles)
		}
	}
}

// 登録、解除、無効にする操作は、口の増減と合わせて、状態を変え、変化を返す。既に除かれた口の解除は、状態を変えない。
func TestPresence_FollowsRegistrations(t *testing.T) {
	r := New()
	want := func(when string, p domain.Presence, changed, wantOnline, wantChanged bool) {
		t.Helper()
		if p.Online() != wantOnline || changed != wantChanged {
			t.Errorf("%s: online=%v changed=%v", when, p.Online(), changed)
		}
		if got := r.Presences([]domain.UserID{"alice"})["alice"]; got.Online() != p.Online() || got.Seq() != p.Seq() {
			t.Errorf("%s: 保持している状態と、返した状態が違う", when)
		}
	}
	first, p, changed := r.Register("alice", "session-1", &recSink{}, joined("session-1"))
	want("1つ目の登録", p, changed, true, true)
	second, p, changed := r.Register("alice", "session-1", &recSink{}, joined("session-1"))
	want("2つ目の登録", p, changed, true, false)

	p, changed = first(left("session-1"))
	want("1つ目の解除", p, changed, true, false)
	// 2度目の解除を数えると、残る口を失ったことになり、猶予が始まる。
	p, changed = first(left("session-1"))
	want("2度目の解除", p, changed, true, false)
	if turned := r.AdvancePresence(elapsed(t0.Add(domain.PresenceGrace))); len(turned) != 0 {
		t.Errorf("口が残っているのに、変わった: %v", turned)
	}

	p, changed = r.Invalidate("alice", "session-1", ended("session-1"))
	want("無効", p, changed, false, true)
	if len(r.entries) != 0 {
		t.Errorf("口が、残っている: %d", len(r.entries))
	}
	register(r, "alice", "session-2", &recSink{})
	called := false
	_, changed = second(func(p domain.Presence) (domain.Presence, bool) { called = true; return p, true })
	if called || changed {
		t.Error("無効にする操作で除かれた口の解除が、状態に触れた")
	}
}

// PS-05、RL-18: 無効にする操作は、口へ届ける。口がないログイン状態でも、状態に当てる(進んでいる猶予をやめる)。
func TestInvalidate_AppliesWithoutSinks(t *testing.T) {
	r := New()
	sink, bob := &recSink{}, &recSink{}
	register(r, "alice", "session-1", sink)
	register(r, "bob", "session-9", bob)
	r.Invalidate("alice", "session-1", ended("session-1"))
	if sink.invalidatedCount() != 1 || bob.invalidatedCount() != 0 {
		t.Errorf("無効の知らせが違う: %d %d", sink.invalidatedCount(), bob.invalidatedCount())
	}

	register(r, "alice", "session-2", &recSink{})()
	if p, changed := r.Invalidate("alice", "session-3", ended("session-3")); p.Online() || !changed {
		t.Error("猶予が、続いている")
	}
}

// 有効期限の到来では、口の解除は、状態を変えず、時間の経過が、状態の中の登録を除く。その後の解除は、何もしない。
func TestInvalidateExpired_LeavesPresence(t *testing.T) {
	r := New()
	unregister := register(r, "alice", "session-1", &recSink{})
	r.InvalidateExpired([]domain.SessionMark{"session-1"})
	unregister()
	// 解除が状態に当たっていれば、ここで、猶予が終わる。
	if turned := r.AdvancePresence(elapsed(t0.Add(domain.PresenceGrace))); len(turned) != 0 {
		t.Errorf("口の解除が、状態を変えた: %v", turned)
	}
	turned := r.AdvancePresence(elapsed(t0.Add(ttl)))
	if p, ok := turned["alice"]; !ok || p.Online() {
		t.Errorf("有効期限の到来で、オフラインにならない: %v", turned)
	}
}

// PS-06、PS-10: 取得は、保持している状態を、そのまま返す。状態のない利用者は、オフラインである。
// 時間の経過が返すのは、変化があった利用者だけであり、オフラインになっても、番号を保つ。
func TestPresences_AndAdvance(t *testing.T) {
	r := New()
	users := []domain.UserID{"alice", "bob"}
	for user, p := range r.Presences(users) {
		if p.Online() || p.Seq() != 0 {
			t.Errorf("%s: 何もない状態でない", user)
		}
	}
	register(r, "alice", "session-1", &recSink{})()
	register(r, "bob", "session-2", &recSink{})
	// 猶予の間は、オンラインと返す。終わる時点を過ぎても、時間の経過を当てるまでは、変わらない。
	if !r.Presences(users)["alice"].Online() {
		t.Error("猶予の間に、オフラインと返した")
	}
	turned := r.AdvancePresence(elapsed(t0.Add(domain.PresenceGrace)))
	if len(turned) != 1 || turned["alice"].Online() || turned["alice"].Seq() != 2 {
		t.Errorf("変化があった利用者が違う: %v", turned)
	}
	register(r, "alice", "session-1", &recSink{})
	if got := r.Presences(users)["alice"]; !got.Online() || got.Seq() != 3 {
		t.Errorf("番号が、続いていない: %d", got.Seq())
	}
}

// 口の増減と、関数の実行が、1つの操作である。並行して、登録と解除を行った後、口がなければ、登録も残らず、猶予が終わる。
func TestPresence_ConcurrentUse(t *testing.T) {
	r := New()
	users := []domain.UserID{"alice", "bob"}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 200 {
				unregister := register(r, "alice", "session-1", &recSink{})
				if !r.Presences(users)["alice"].Online() {
					t.Error("登録している間に、オフラインになった")
				}
				r.AdvancePresence(elapsed(t0))
				unregister()
			}
		})
	}
	wg.Wait()
	if turned := r.AdvancePresence(elapsed(t0.Add(domain.PresenceGrace))); len(turned) != 1 || turned["alice"].Online() {
		t.Errorf("数え誤った登録が、残っている: %v", turned)
	}
}
