// Package memlock は、アダプター(出力側)として、利用者ごとの排他を、プロセスのメモリに保持する(ADR-0027)。
//
// 行うのは、待たせることと、返すことだけである。どの操作を、排他の中で行うかは、ユースケースが決める。
// 状態は、1つのサーバーの中だけにある。複数サーバー構成では、サーバーをまたぐ操作に、排他が働かないため、このパッケージを、差し替える。
package memlock

import (
	"context"
	"fmt"
	"sync"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// Lock は、outport.UserLock の実装。
type Lock struct {
	mu      sync.Mutex // entries と、項目の users を守る。待つ間は、持たない
	entries map[domain.UserID]*entry
}

// entry は、1人の利用者の排他。
type entry struct {
	held  chan struct{} // 容量1の待ち行列。入っている間は、排他が、得られている
	users int           // 排他を得ている要求と、待っている要求の数
}

var _ outport.UserLock = (*Lock)(nil)

// New は、Lock を作る。
func New() *Lock {
	return &Lock{entries: make(map[domain.UserID]*entry)}
}

// Acquire は、user の排他を得る。得られている間は、返されるか、ctx が終わるまで待つ。
func (l *Lock) Acquire(ctx context.Context, user domain.UserID) (func(), error) {
	// 空いている排他と、終わった ctx が揃うと、下の select は、どちらを選ぶか、決まらない。終わっている場合は、先に、失敗とする。
	if err := ctx.Err(); err != nil {
		return nil, acquireError(err)
	}
	e := l.enter(user)
	select {
	case e.held <- struct{}{}:
	case <-ctx.Done():
		l.leave(user, e)
		return nil, acquireError(ctx.Err())
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			<-e.held
			l.leave(user, e)
		})
	}
	// 待つ間に、ctx が終わり、同時に、排他が返された場合も、得ずに、失敗とする。
	if err := ctx.Err(); err != nil {
		release()
		return nil, acquireError(err)
	}
	return release, nil
}

// enter は、user の項目を、なければ作り、使っている要求に加わる。
func (l *Lock) enter(user domain.UserID) *entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[user]
	if !ok {
		e = &entry{held: make(chan struct{}, 1)}
		l.entries[user] = e
	}
	e.users++
	return e
}

// leave は、使っている要求から抜け、最後の1つであれば、項目を消す。
func (l *Lock) leave(user domain.UserID, e *entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e.users--
	if e.users == 0 {
		delete(l.entries, user)
	}
}

func acquireError(cause error) error {
	return fmt.Errorf("memlock: 利用者の排他を、得られなかった: %w", cause)
}
