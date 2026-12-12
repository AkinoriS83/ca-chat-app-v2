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

// Registry は、利用者ごとに、登録された口を保持する、outport.DeliveryRegistry の実装。
type Registry struct {
	mu     sync.RWMutex
	nextID uint64
	sinks  map[domain.UserID]map[uint64]outport.MessageSink
}

var _ outport.DeliveryRegistry = (*Registry)(nil)

// New は、空の Registry を作る。
func New() *Registry {
	return &Registry{sinks: make(map[domain.UserID]map[uint64]outport.MessageSink)}
}

// Register は、口を、利用者に結び付けて、登録する。
//
// 戻り値の関数は、その口だけを取り除く。同じ利用者の、ほかの端末の口は、残る。何度呼んでもよい。
func (r *Registry) Register(user domain.UserID, sink outport.MessageSink) func() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	id := r.nextID
	if r.sinks[user] == nil {
		r.sinks[user] = make(map[uint64]outport.MessageSink)
	}
	r.sinks[user][id] = sink

	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.sinks[user], id)
		if len(r.sinks[user]) == 0 {
			delete(r.sinks, user)
		}
	}
}

// Deliver は、宛先の利用者に結び付いた、すべての口へ、メッセージを渡す。
//
// ロックを持ったまま、口を呼ばない。口の中から、解除が呼ばれても、止まらないようにするためである。
func (r *Registry) Deliver(recipients []domain.UserID, msg domain.Message) {
	r.mu.RLock()
	var targets []outport.MessageSink
	for _, user := range recipients {
		for _, sink := range r.sinks[user] {
			targets = append(targets, sink)
		}
	}
	r.mu.RUnlock()

	for _, sink := range targets {
		sink.Deliver(msg)
	}
}
