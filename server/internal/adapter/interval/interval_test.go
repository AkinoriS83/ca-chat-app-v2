package interval

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// fakeSweep は、入力ポートの、偽の実装。呼ばれるたびに、called に、1つ入れる。
type fakeSweep struct {
	called chan struct{}
	err    error
}

func (f *fakeSweep) Execute(context.Context, inport.SweepInput) error {
	f.called <- struct{}{}
	return f.err
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func waitCalls(t *testing.T, f *fakeSweep, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case <-f.called:
		case <-time.After(5 * time.Second):
			t.Fatalf("%d回目が、呼ばれなかった", i+1)
		}
	}
}

// 間隔を置いて呼び、失敗の後も、続ける。失敗は、ログに書く。停止の合図で、終わる。
func TestRun(t *testing.T) {
	sweep := &fakeSweep{called: make(chan struct{}, 100), err: errors.New("テストのための失敗")}
	logs := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, sweep, 5*time.Millisecond, slog.New(slog.NewTextHandler(logs, nil)))
	}()

	// 失敗を返しても、次の回を呼ぶ。
	waitCalls(t, sweep, 3)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("停止の合図で、終わらない")
	}
	if got := logs.String(); !strings.Contains(got, "処理に失敗した") || !strings.Contains(got, "route=sweep") || !strings.Contains(got, "テストのための失敗") {
		t.Errorf("失敗が、ログに書かれていない: %s", got)
	}
}

// 最初の間隔が経つまでは、呼ばない。
func TestRun_WaitsForPeriod(t *testing.T) {
	sweep := &fakeSweep{called: make(chan struct{}, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, sweep, time.Hour, slog.New(slog.NewTextHandler(&syncBuffer{}, nil)))
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	<-done
	if len(sweep.called) != 0 {
		t.Error("間隔が経つ前に、呼んだ")
	}
	if Period != time.Minute {
		t.Errorf("間隔の値が違う: %v", Period)
	}
}

type fakeAdvance struct{ called chan struct{} }

func (f *fakeAdvance) Execute(context.Context, inport.AdvancePresenceInput) { f.called <- struct{}{} }

// 間隔を置いて呼び、停止の合図で、終わる。間隔は、1秒以下である(ADR-0024)。
func TestRunPresence(t *testing.T) {
	advance := &fakeAdvance{called: make(chan struct{}, 100)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		RunPresence(ctx, advance, 5*time.Millisecond)
	}()
	for i := range 3 {
		select {
		case <-advance.called:
		case <-time.After(5 * time.Second):
			t.Fatalf("%d回目が、呼ばれなかった", i+1)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("停止の合図で、終わらない")
	}
	if PresencePeriod != time.Second {
		t.Errorf("間隔の値が違う: %v", PresencePeriod)
	}
}
