package memratelimit

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

var (
	ctx = context.Background()
	t0  = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	// 3回まで、10分の間。
	limit = domain.RateLimit{Name: "test", Max: 3, Window: 10 * time.Minute}
)

func key(unit string) domain.RateKey { return domain.RateKey{Limit: limit, Unit: unit} }

func mustTake(t *testing.T, l *Limiter, at time.Time, want bool, keys ...domain.RateKey) domain.RateKey {
	t.Helper()
	ok, exceeded, err := l.Take(ctx, at, keys...)
	if err != nil || ok != want {
		t.Fatalf("Take の結果が違う: ok=%v err=%v", ok, err)
	}
	return exceeded
}

// N 回目を受け付け、N+1 回目を拒否する。拒否した要求は、数えない。最初の要求から、T が経つと、受け付ける。
func TestTake_Boundary(t *testing.T) {
	l := New()
	mustTake(t, l, t0, true, key("a"))
	mustTake(t, l, t0.Add(1*time.Minute), true, key("a"))
	mustTake(t, l, t0.Add(2*time.Minute), true, key("a")) // 3回目
	if exceeded := mustTake(t, l, t0.Add(3*time.Minute), false, key("a")); exceeded != key("a") {
		t.Errorf("超えた単位が違う: %+v", exceeded)
	}
	// ほかの単位は、数えない。
	mustTake(t, l, t0.Add(3*time.Minute), true, key("b"))

	// 最初の要求から、10分の直前は、まだ、3回ある。
	mustTake(t, l, t0.Add(10*time.Minute-time.Nanosecond), false, key("a"))
	// 10分が経つと、最初の要求は、数えない。拒否した要求を、数えていれば、ここで、拒否になる。
	mustTake(t, l, t0.Add(10*time.Minute), true, key("a"))
	mustTake(t, l, t0.Add(10*time.Minute), false, key("a"))
}

// 複数の上限: すべてが通った場合にだけ、すべてに加える。超えたものは、渡した順で、最初のものを返す。
func TestTake_MultipleKeys(t *testing.T) {
	l := New()
	for i := 0; i < 3; i++ {
		mustTake(t, l, t0, true, key("contact"))
	}
	// contact が、上限に達している。source には、加えない。
	for i := 0; i < 5; i++ {
		if exceeded := mustTake(t, l, t0, false, key("source"), key("contact")); exceeded != key("contact") {
			t.Fatalf("超えた単位が違う: %+v", exceeded)
		}
	}
	for i := 0; i < 3; i++ {
		mustTake(t, l, t0, true, key("source"))
	}
	// 両方が達している場合は、先に渡したものを返す。
	if exceeded := mustTake(t, l, t0, false, key("source"), key("contact")); exceeded != key("source") {
		t.Errorf("超えた単位が違う: %+v", exceeded)
	}
	if exceeded := mustTake(t, l, t0, false, key("contact"), key("source")); exceeded != key("contact") {
		t.Errorf("超えた単位が違う: %+v", exceeded)
	}
	// 上限が違えば、同じ名前の単位でも、別に数える。
	other := domain.RateKey{Limit: domain.RateLimit{Name: "other", Max: 1, Window: time.Minute}, Unit: "source"}
	mustTake(t, l, t0, true, other)
	mustTake(t, l, t0, false, other)
}

// Check は、加えない。Add は、判定せずに加える。Reset は、その単位だけを消す。
func TestCheckAddReset(t *testing.T) {
	l := New()
	for i := 0; i < 10; i++ {
		if ok, _, err := l.Check(ctx, t0, key("a")); err != nil || !ok {
			t.Fatalf("Check が、数に加えた: %v %v", ok, err)
		}
	}
	for i := 0; i < 3; i++ {
		if err := l.Add(ctx, t0, key("a"), key("b")); err != nil {
			t.Fatal(err)
		}
	}
	if ok, exceeded, _ := l.Check(ctx, t0, key("b"), key("a")); ok || exceeded != key("b") {
		t.Errorf("Check の結果が違う: %v %+v", ok, exceeded)
	}
	// 上限に達した後も、Add は、加える。
	if err := l.Add(ctx, t0.Add(5*time.Minute), key("a")); err != nil {
		t.Fatal(err)
	}
	if ok, _, _ := l.Check(ctx, t0.Add(10*time.Minute), key("a")); !ok {
		t.Error("期間を過ぎた時刻を、数えた")
	}
	if err := l.Add(ctx, t0.Add(11*time.Minute), key("a"), key("a")); err != nil {
		t.Fatal(err)
	}
	if ok, _, _ := l.Check(ctx, t0.Add(11*time.Minute), key("a")); ok {
		t.Error("加えた時刻を、数えていない")
	}

	if err := l.Reset(ctx, key("a")); err != nil {
		t.Fatal(err)
	}
	if ok, _, _ := l.Check(ctx, t0.Add(11*time.Minute), key("a")); !ok {
		t.Error("Reset の後に、数が残っている")
	}
	if ok, _, _ := l.Check(ctx, t0, key("b")); ok {
		t.Error("Reset が、ほかの単位を消した")
	}
}

// 同時の Take が、上限を超えて、通らない。
func TestTake_Concurrent(t *testing.T) {
	l := New()
	const workers = 64
	var wg sync.WaitGroup
	var mu sync.Mutex
	passed := 0
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ok, _, err := l.Take(ctx, t0, key("a"), key("b"))
			if err != nil {
				t.Error(err)
			}
			if ok {
				mu.Lock()
				passed++
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	if passed != limit.Max {
		t.Errorf("通った数が違う: %d", passed)
	}
}

// RL-10: Purge は、期間を過ぎた時刻と、空になった単位(連絡先を含む)を、消す。
func TestPurge(t *testing.T) {
	l := New()
	long := domain.RateKey{Limit: domain.RateLimit{Name: "long", Max: 5, Window: 24 * time.Hour}, Unit: "someone@example.com"}
	mustTake(t, l, t0, true, key("old"), long)
	mustTake(t, l, t0.Add(5*time.Minute), true, key("mixed"))
	mustTake(t, l, t0.Add(12*time.Minute), true, key("mixed"))

	// 期間の直前では、消えない。
	if err := l.Purge(ctx, t0.Add(10*time.Minute-time.Nanosecond)); err != nil {
		t.Fatal(err)
	}
	if len(l.times) != 3 {
		t.Fatalf("期間の内の単位を、消した: %d", len(l.times))
	}
	if err := l.Purge(ctx, t0.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, ok := l.times[key("old")]; ok {
		t.Error("空になった単位が、残っている")
	}
	if got := l.times[key("mixed")]; len(got) != 1 || !got[0].Equal(t0.Add(12*time.Minute)) {
		t.Errorf("期間を過ぎた時刻が、残っている: %v", got)
	}
	if _, ok := l.times[long]; !ok {
		t.Error("期間の長い上限の単位を、消した")
	}
	if err := l.Purge(ctx, t0.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if len(l.times) != 0 {
		t.Errorf("単位が、残っている: %d", len(l.times))
	}
}
