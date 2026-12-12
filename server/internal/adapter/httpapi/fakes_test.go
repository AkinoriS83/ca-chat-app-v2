package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// 入力ポートの、偽の実装。ハンドラーだけで決まる振る舞いを、ユースケースなしで確かめる。

type fakeListUsers struct {
	out []inport.UserOutput
	err error
}

func (f *fakeListUsers) Execute(context.Context) ([]inport.UserOutput, error) { return f.out, f.err }

type fakeSendMessage struct {
	mu    sync.Mutex
	calls []inport.SendMessageInput
	out   inport.MessageOutput
	err   error
	panic bool
}

func (f *fakeSendMessage) Execute(_ context.Context, in inport.SendMessageInput) (inport.MessageOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, in)
	if f.panic {
		panic("テストのための異常: " + in.Body)
	}
	return f.out, f.err
}

func (f *fakeSendMessage) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type fakeReadHistory struct {
	calls []inport.ReadHistoryInput
	out   []inport.MessageOutput
	err   error
}

func (f *fakeReadHistory) Execute(_ context.Context, in inport.ReadHistoryInput) ([]inport.MessageOutput, error) {
	f.calls = append(f.calls, in)
	return f.out, f.err
}

type fakeSubscribe struct {
	mu        sync.Mutex
	calls     []inport.SubscribeInput
	sinks     []inport.DeliverySink
	err       error
	cancelled chan struct{} // 解除の関数が呼ばれるたびに、1つ入る
}

func (f *fakeSubscribe) Execute(_ context.Context, in inport.SubscribeInput, sink inport.DeliverySink) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, in)
	if f.err != nil {
		return nil, f.err
	}
	f.sinks = append(f.sinks, sink)
	return func() { f.cancelled <- struct{}{} }, nil
}

// waitSink は、n 番目の口が、登録されるまで待つ。
func (f *fakeSubscribe) waitSink(t *testing.T, n int) inport.DeliverySink {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		if len(f.sinks) > n {
			s := f.sinks[n]
			f.mu.Unlock()
			return s
		}
		f.mu.Unlock()
		time.Sleep(time.Millisecond)
	}
	t.Fatal("口が、登録されなかった")
	return nil
}

func (f *fakeSubscribe) waitCancelled(t *testing.T) {
	t.Helper()
	select {
	case <-f.cancelled:
	case <-time.After(20 * time.Second):
		t.Fatal("登録が、解除されなかった")
	}
}

type fixture struct {
	list      *fakeListUsers
	send      *fakeSendMessage
	history   *fakeReadHistory
	subscribe *fakeSubscribe
	logs      *syncBuffer
	staticDir string
	handler   *Handler
}

// syncBuffer は、並行して書き込める、ログの書き込み先。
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

const indexHTML = "<!doctype html><title>テストの配布物</title>"

func newFixture(t *testing.T) *fixture {
	t.Helper()
	fx := &fixture{
		list:      &fakeListUsers{},
		send:      &fakeSendMessage{},
		history:   &fakeReadHistory{},
		subscribe: &fakeSubscribe{cancelled: make(chan struct{}, 16)},
		logs:      &syncBuffer{},
		staticDir: t.TempDir(),
	}
	if err := os.WriteFile(filepath.Join(fx.staticDir, "index.html"), []byte(indexHTML), 0o600); err != nil {
		t.Fatal(err)
	}
	fx.handler = New(Config{
		ListUsers:    fx.list,
		SendMessage:  fx.send,
		ReadHistory:  fx.history,
		Subscribe:    fx.subscribe,
		StaticDir:    fx.staticDir,
		AllowedHosts: []string{"localhost", "127.0.0.1"},
		Logger:       slog.New(slog.NewTextHandler(fx.logs, nil)),
	})
	return fx
}

// do は、要求を、ハンドラーに渡して、応答を返す。Host は、既定で、localhost:8080 である。
func (fx *fixture) do(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	fx.handler.ServeHTTP(rec, req)
	return rec
}

func newRequest(method, path, body string) *http.Request {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "http://localhost:8080"+path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

const validSendID = "11111111-1111-4111-8111-111111111111"

func sendRequest(body string) *http.Request {
	req := newRequest(http.MethodPost, "/api/partners/bob/messages", body)
	req.Header.Set("X-Provisional-User", "alice")
	return req
}

func validSendBody() string {
	return `{"sendId":"` + validSendID + `","body":"こんにちは"}`
}

// wantError は、応答が、状態コード status で、本体が、符号 code だけであることを確かめる(WS-26)。
func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("状態コードが違う: got %d, want %d", rec.Code, status)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"error":"`+code+`"}`; got != want {
		t.Errorf("応答の本体が違う: got %s, want %s", got, want)
	}
}
