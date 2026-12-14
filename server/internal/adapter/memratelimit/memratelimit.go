// Package memratelimit は、アダプター(出力側)として、頻度の上限を数えるための値を、プロセスのメモリに保持する。
//
// 行うのは、数えることと、消すことだけである。どの操作に、どの上限を当てるかと、上限の値は、内側の層が決める(ADR-0015)。
// 時刻は、引数で受け取り、自分では、取得しない。
// 状態は、1つのサーバーの中だけにあり、起動し直すと、消える。複数サーバー構成では、このパッケージを、差し替える。
package memratelimit

import (
	"context"
	"sync"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// Limiter は、数える単位ごとに、加えた時刻を保持する、outport.RateLimiter の実装。
type Limiter struct {
	mu    sync.Mutex
	times map[domain.RateKey][]time.Time
}

var _ outport.RateLimiter = (*Limiter)(nil)

// New は、空の Limiter を作る。
func New() *Limiter {
	return &Limiter{times: make(map[domain.RateKey][]time.Time)}
}

// count は、key の、at から遡って、Window の間(at-Window より後)に加えた時刻の数を返す。ロックを持って呼ぶ。
func (l *Limiter) count(key domain.RateKey, at time.Time) int {
	since := at.Add(-key.Limit.Window)
	n := 0
	for _, t := range l.times[key] {
		if t.After(since) {
			n++
		}
	}
	return n
}

// firstExceeded は、keys の順で、上限に達している、最初のものを返す。ロックを持って呼ぶ。
func (l *Limiter) firstExceeded(at time.Time, keys []domain.RateKey) (domain.RateKey, bool) {
	for _, key := range keys {
		if l.count(key, at) >= key.Limit.Max {
			return key, true
		}
	}
	return domain.RateKey{}, false
}

// Take は、keys のすべてが、上限に達していない場合にだけ、すべてに、at を加える。
// 判定と、加えることを、1つのロックの中で行うため、同時の要求が、上限を超えて、通ることはない。
func (l *Limiter) Take(_ context.Context, at time.Time, keys ...domain.RateKey) (bool, domain.RateKey, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if exceeded, ok := l.firstExceeded(at, keys); ok {
		return false, exceeded, nil
	}
	for _, key := range keys {
		l.times[key] = append(l.times[key], at)
	}
	return true, domain.RateKey{}, nil
}

// Check は、Take と同じ判定だけを行い、加えない。
func (l *Limiter) Check(_ context.Context, at time.Time, keys ...domain.RateKey) (bool, domain.RateKey, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if exceeded, ok := l.firstExceeded(at, keys); ok {
		return false, exceeded, nil
	}
	return true, domain.RateKey{}, nil
}

// Add は、判定せずに、keys のすべてに、at を加える。
func (l *Limiter) Add(_ context.Context, at time.Time, keys ...domain.RateKey) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, key := range keys {
		l.times[key] = append(l.times[key], at)
	}
	return nil
}

// Reset は、key の数を消す。
func (l *Limiter) Reset(_ context.Context, key domain.RateKey) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.times, key)
	return nil
}

// Purge は、Window を過ぎた時刻と、空になった単位を、すべて消す(RL-10)。
func (l *Limiter) Purge(_ context.Context, at time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, times := range l.times {
		since := at.Add(-key.Limit.Window)
		kept := times[:0]
		for _, t := range times {
			if t.After(since) {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(l.times, key)
		} else {
			l.times[key] = kept
		}
	}
	return nil
}
