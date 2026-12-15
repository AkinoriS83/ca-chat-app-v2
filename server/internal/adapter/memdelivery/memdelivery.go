// Package memdelivery は、アダプター(出力側)として、配信の宛先を、プロセスのメモリに保持する。
//
// 保持するのは、通信の接続ではなく、端末へ届ける口である。通信方式を知らず、メッセージを、通信の形に直さない(ADR-0007)。
// 状態は、1つのサーバーの中だけにある。複数サーバー構成では、このパッケージを、差し替える(WS-32)。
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
}

var _ outport.DeliveryRegistry = (*Registry)(nil)

// New は、空の Registry を作る。
func New() *Registry {
	return &Registry{
		entries:   make(map[uint64]entry),
		byUser:    make(map[domain.UserID]map[uint64]struct{}),
		bySession: make(map[domain.SessionMark]map[uint64]struct{}),
	}
}

// Register は、口を、利用者と、ログイン状態に結び付けて、登録する。
//
// 戻り値の関数は、その口だけを取り除く。同じ利用者の、ほかの口は、残る。何度呼んでもよい。
func (r *Registry) Register(user domain.UserID, session domain.SessionMark, sink outport.MessageSink) func() {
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

	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.remove(id)
	}
}

// remove は、口を取り除く。ロックを持って呼ぶ。既に取り除いた口には、何もしない。
func (r *Registry) remove(id uint64) {
	e, ok := r.entries[id]
	if !ok {
		return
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
}

// Deliver は、宛先の利用者に結び付いた、すべての口へ、メッセージを渡す。
//
// ロックを持ったまま、口を呼ばない。口の中から、解除が呼ばれても、止まらないようにするためである。
func (r *Registry) Deliver(recipients []domain.UserID, msg domain.Message) {
	r.mu.RLock()
	var targets []outport.MessageSink
	for _, user := range recipients {
		for id := range r.byUser[user] {
			targets = append(targets, r.entries[id].sink)
		}
	}
	r.mu.RUnlock()

	for _, sink := range targets {
		sink.Deliver(msg)
	}
}

// Invalidate は、sessions に結び付いた、すべての口へ、無効になったことを届け、登録を解除する。
//
// 解除を、先に行う。この後の Deliver は、これらの口へ、メッセージを渡さない(RL-18)。
// ロックを持ったまま、口を呼ばないことは、Deliver と同じである。
func (r *Registry) Invalidate(sessions []domain.SessionMark) {
	r.mu.Lock()
	var targets []outport.MessageSink
	for _, session := range sessions {
		for id := range r.bySession[session] {
			targets = append(targets, r.entries[id].sink)
			r.remove(id)
		}
	}
	r.mu.Unlock()

	for _, sink := range targets {
		sink.SessionInvalidated()
	}
}
