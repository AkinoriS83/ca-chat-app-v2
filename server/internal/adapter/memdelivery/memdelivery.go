// Package memdelivery は、アダプター(出力側)として、配信の宛先と、利用者ごとの状態(オンラインかどうかと、猶予)を、
// プロセスのメモリに保持する。
//
// 保持するのは、通信の接続ではなく、端末へ届ける口である。通信方式を知らず、メッセージを、通信の形に直さない(ADR-0007)。
// 利用者の状態は、渡された関数が決める。このパッケージは、状態の中を見て判定せず、時刻を取得しない(ADR-0024)。
// どちらも、1つのサーバーの中だけにある。複数サーバー構成では、このパッケージを、差し替える(WS-32)。
package memdelivery

import (
	"sync"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// entry は、登録された口と、結び付けた利用者、ログイン状態。
type entry struct {
	user    domain.UserID
	session domain.SessionMark
	sink    outport.MessageSink
}

// Registry は、登録された口を保持する、outport.DeliveryRegistry の実装。
// メッセージの宛先は、利用者で引き、無効の知らせの宛先は、ログイン状態で引く(ADR-0013)。
type Registry struct {
	mu        sync.RWMutex
	nextID    uint64
	entries   map[uint64]entry
	byUser    map[domain.UserID]map[uint64]struct{}
	bySession map[domain.SessionMark]map[uint64]struct{}
	// presences は、利用者の状態。オフラインになっても、消さない。消すと、次にオンラインになったときに、番号が、初めに戻り、
	// 前の番号を持つタブが、変化を採らないためである(ADR-0026「番号」)。
	presences map[domain.UserID]domain.Presence
}

var _ outport.DeliveryRegistry = (*Registry)(nil)

// New は、空の Registry を作る。
func New() *Registry {
	return &Registry{
		entries:   make(map[uint64]entry),
		byUser:    make(map[domain.UserID]map[uint64]struct{}),
		bySession: make(map[domain.SessionMark]map[uint64]struct{}),
		presences: make(map[domain.UserID]domain.Presence),
	}
}

// Register は、口を、利用者と、ログイン状態に結び付けて、登録し、利用者の状態に、step を当てる。
//
// 戻り値の関数は、その口だけを取り除く。同じ利用者の、ほかの口は、残る。何度呼んでもよい。
func (r *Registry) Register(user domain.UserID, session domain.SessionMark, sink outport.MessageSink, step outport.PresenceStep) (
	func(outport.PresenceStep) (domain.Presence, bool), domain.Presence, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	id := r.nextID
	r.entries[id] = entry{user: user, session: session, sink: sink}
	if r.byUser[user] == nil {
		r.byUser[user] = make(map[uint64]struct{})
	}
	r.byUser[user][id] = struct{}{}
	if r.bySession[session] == nil {
		r.bySession[session] = make(map[uint64]struct{})
	}
	r.bySession[session][id] = struct{}{}

	unregister := func(step outport.PresenceStep) (domain.Presence, bool) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.remove(id) {
			return r.presences[user], false
		}
		return r.apply(user, step)
	}
	after, changed := r.apply(user, step)
	return unregister, after, changed
}

// apply は、利用者の状態に、step を当てて、置き換える。ロックを持って呼ぶ。
func (r *Registry) apply(user domain.UserID, step outport.PresenceStep) (domain.Presence, bool) {
	next, changed := step(r.presences[user])
	r.presences[user] = next
	return next, changed
}

// remove は、口を取り除く。ロックを持って呼ぶ。既に取り除いた口には、何もせず、false を返す。
func (r *Registry) remove(id uint64) bool {
	e, ok := r.entries[id]
	if !ok {
		return false
	}
	delete(r.entries, id)
	delete(r.byUser[e.user], id)
	if len(r.byUser[e.user]) == 0 {
		delete(r.byUser, e.user)
	}
	delete(r.bySession[e.session], id)
	if len(r.bySession[e.session]) == 0 {
		delete(r.bySession, e.session)
	}
	return true
}

// Deliver は、宛先の利用者に結び付いた、すべての口へ、メッセージを渡す。
func (r *Registry) Deliver(recipients []domain.UserID, msg domain.Message) {
	for _, sink := range r.sinksOf(recipients) {
		sink.Deliver(msg)
	}
}

// DeliverPresence は、宛先の利用者に結び付いた、すべての口へ、プレゼンスの変化を渡す。
func (r *Registry) DeliverPresence(recipients []domain.UserID, p domain.UserPresence) {
	for _, sink := range r.sinksOf(recipients) {
		sink.DeliverPresence(p)
	}
}

// DeliverProfile は、宛先の利用者に結び付いた、すべての口へ、プロフィールの変更を渡す。
func (r *Registry) DeliverProfile(recipients []domain.UserID, user domain.User) {
	for _, sink := range r.sinksOf(recipients) {
		sink.DeliverProfile(user)
	}
}

// sinksOf は、利用者に結び付いた、すべての口を返す。
//
// 口は、ロックを放した後に呼ぶ。口の中から、解除が呼ばれても、止まらないようにするためである。
func (r *Registry) sinksOf(users []domain.UserID) []outport.MessageSink {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var sinks []outport.MessageSink
	for _, user := range users {
		for id := range r.byUser[user] {
			sinks = append(sinks, r.entries[id].sink)
		}
	}
	return sinks
}

// Invalidate は、session に結び付いた、すべての口へ、無効になったことを届けて、登録を解除し、利用者の状態に、step を当てる。
//
// 解除を、先に行う。この後の Deliver、DeliverPresence、DeliverProfile は、これらの口へ、何も渡さない(RL-18)。
func (r *Registry) Invalidate(user domain.UserID, session domain.SessionMark, step outport.PresenceStep) (domain.Presence, bool) {
	sinks, after, changed := r.removeAndApply(user, session, step)
	for _, sink := range sinks {
		sink.SessionInvalidated()
	}
	return after, changed
}

func (r *Registry) removeAndApply(user domain.UserID, session domain.SessionMark, step outport.PresenceStep) (
	[]outport.MessageSink, domain.Presence, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sinks := r.removeSessions([]domain.SessionMark{session})
	after, changed := r.apply(user, step)
	return sinks, after, changed
}

// InvalidateExpired は、sessions に結び付いた、すべての口へ、無効になったことを届け、登録を解除する。状態を、変えない。
func (r *Registry) InvalidateExpired(sessions []domain.SessionMark) {
	r.mu.Lock()
	sinks := r.removeSessions(sessions)
	r.mu.Unlock()

	for _, sink := range sinks {
		sink.SessionInvalidated()
	}
}

// removeSessions は、ログイン状態に結び付いた、すべての口を取り除いて、返す。ロックを持って呼ぶ。
func (r *Registry) removeSessions(sessions []domain.SessionMark) []outport.MessageSink {
	var sinks []outport.MessageSink
	for _, session := range sessions {
		for id := range r.bySession[session] {
			sinks = append(sinks, r.entries[id].sink)
			r.remove(id)
		}
	}
	return sinks
}

// AdvancePresence は、保持している、すべての利用者の状態に、step を当て、変化があった利用者と、その状態を返す。
func (r *Registry) AdvancePresence(step outport.PresenceStep) map[domain.UserID]domain.Presence {
	r.mu.Lock()
	defer r.mu.Unlock()
	turned := make(map[domain.UserID]domain.Presence)
	for user := range r.presences {
		if after, changed := r.apply(user, step); changed {
			turned[user] = after
		}
	}
	return turned
}

// Presences は、保持している状態を、そのまま返す。状態のない利用者は、何もない値とする。
func (r *Registry) Presences(users []domain.UserID) map[domain.UserID]domain.Presence {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[domain.UserID]domain.Presence, len(users))
	for _, user := range users {
		out[user] = r.presences[user]
	}
	return out
}
