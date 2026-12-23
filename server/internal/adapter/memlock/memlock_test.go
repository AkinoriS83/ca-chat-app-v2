package memlock

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

const (
	userA = domain.UserID("a")
	userB = domain.UserID("b")
)

// testContext は、排他が返されない誤りがあっても、テストが止まり続けないように、期限を付ける。
func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func mustAcquire(t *testing.T, l *Lock, user domain.UserID) func() {
	t.Helper()
	release, err := l.Acquire(testContext(t), user)
	if err != nil {
		t.Fatalf("排他を得られなかった: %v", err)
	}
	return release
}

// users は、user の排他を得ている要求と、待っている要求の数を返す。
func (l *Lock) users(user domain.UserID) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.entries[user]; ok {
		return e.users
	}
	return 0
}

// waitUsers は、使っている要求の数が、want になるまで待つ。
func waitUsers(t *testing.T, l *Lock, user domain.UserID, want int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); l.users(user) != want; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("使っている要求の数が、%d にならない: %d", want, l.users(user))
		}
	}
}

func wantEmpty(t *testing.T, l *Lock) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) != 0 {
		t.Errorf("使われていない項目が、残っている: %d", len(l.entries))
	}
}

// SR-17: 同じ利用者の排他は、先の要求が返すまで、待つ。ほかの利用者の排他は、待たない。
func TestAcquire_WaitsForSameUserOnly(t *testing.T) {
	l := New()
	releaseA := mustAcquire(t, l, userA)

	acquired := make(chan func(), 1)
	ctx := testContext(t)
	go func() {
		release, err := l.Acquire(ctx, userA)
		if err != nil {
			t.Errorf("待った後に、排他を得られなかった: %v", err)
			release = func() {}
		}
		acquired <- release
	}()
	waitUsers(t, l, userA, 2)

	mustAcquire(t, l, userB)() // userA の排他が得られている間も、得られる

	select {
	case <-acquired:
		t.Fatal("返す前に、同じ利用者の排他を、得られた")
	case <-time.After(50 * time.Millisecond):
	}
	releaseA()
	(<-acquired)()
	wantEmpty(t, l)
}

// SR-17: 同時に求めても、排他の中にいるのは、1つだけである。検査は、並行の誤りの検出(-race)にも拠る。
func TestAcquire_Exclusive(t *testing.T) {
	l := New()
	ctx := testContext(t)
	const workers, rounds = 16, 50
	count := 0 // 排他だけで守る
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range rounds {
				release, err := l.Acquire(ctx, userA)
				if err != nil {
					t.Errorf("排他を得られなかった: %v", err)
					return
				}
				count++
				release()
			}
		})
	}
	wg.Wait()
	if count != workers*rounds {
		t.Errorf("排他の中の処理が、重なった: %d", count)
	}
	wantEmpty(t, l)
}

// SR-24: 待つ間に、要求が取り消された場合は、得ずに、失敗を返す。先の要求の排他と、後の要求に、影響しない。
func TestAcquire_Canceled(t *testing.T) {
	l := New()
	release := mustAcquire(t, l, userA)

	ctx, cancel := context.WithCancel(context.Background())
	failed := make(chan error, 1)
	go func() {
		_, err := l.Acquire(ctx, userA)
		failed <- err
	}()
	waitUsers(t, l, userA, 2)
	cancel()
	select {
	case err := <-failed:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("取り消しの失敗でない: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("取り消しても、待ち続けている")
	}
	waitUsers(t, l, userA, 1) // 先の要求の項目は、残る

	release()
	wantEmpty(t, l)

	// 既に終わっている ctx では、空いていても、得ない。
	for range 100 {
		if _, err := l.Acquire(ctx, userA); !errors.Is(err, context.Canceled) {
			t.Fatalf("終わった ctx で、排他を得た: %v", err)
		}
	}
	wantEmpty(t, l)
}

// 返す関数は、何度呼んでもよい。後の要求が得た排他を、返さない。
func TestRelease_Twice(t *testing.T) {
	l := New()
	first := mustAcquire(t, l, userA)
	first()
	second := mustAcquire(t, l, userA)
	first()
	if got := l.users(userA); got != 1 {
		t.Fatalf("2度目の呼び出しが、後の要求の排他を、返した: %d", got)
	}
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := l.Acquire(short, userA); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("後の要求の排他が、働いていない: %v", err)
	}
	second()
	wantEmpty(t, l)
}
