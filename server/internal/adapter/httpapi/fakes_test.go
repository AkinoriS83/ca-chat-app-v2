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

// fakeOp は、結果を持たない口(登録と再設定の、申し込み、資格の確認、完了と、秘密の変更、連絡先の変更の求めと完了、ログアウト)に、共通の部分。
type fakeOp[In any] struct {
	calls []In
	err   error
}

type fakeRequestRegistration struct {
	fakeOp[inport.RequestRegistrationInput]
}

func (f *fakeRequestRegistration) Execute(_ context.Context, in inport.RequestRegistrationInput) error {
	f.calls = append(f.calls, in)
	return f.err
}

type fakeCheckRegistration struct {
	fakeOp[inport.CheckRegistrationInput]
}

func (f *fakeCheckRegistration) Execute(_ context.Context, in inport.CheckRegistrationInput) error {
	f.calls = append(f.calls, in)
	return f.err
}

type fakeCompleteRegistration struct {
	fakeOp[inport.CompleteRegistrationInput]
}

func (f *fakeCompleteRegistration) Execute(_ context.Context, in inport.CompleteRegistrationInput) error {
	f.calls = append(f.calls, in)
	return f.err
}

type fakeRequestSecretReset struct {
	fakeOp[inport.RequestSecretResetInput]
}

func (f *fakeRequestSecretReset) Execute(_ context.Context, in inport.RequestSecretResetInput) error {
	f.calls = append(f.calls, in)
	return f.err
}

type fakeCheckSecretReset struct {
	fakeOp[inport.CheckSecretResetInput]
}

func (f *fakeCheckSecretReset) Execute(_ context.Context, in inport.CheckSecretResetInput) error {
	f.calls = append(f.calls, in)
	return f.err
}

type fakeCompleteSecretReset struct {
	fakeOp[inport.CompleteSecretResetInput]
}

func (f *fakeCompleteSecretReset) Execute(_ context.Context, in inport.CompleteSecretResetInput) error {
	f.calls = append(f.calls, in)
	return f.err
}

type fakeChangeSecret struct {
	fakeOp[inport.ChangeSecretInput]
	during func(ctx context.Context) // あれば、処理の間に呼ぶ
}

func (f *fakeChangeSecret) Execute(ctx context.Context, in inport.ChangeSecretInput) error {
	f.calls = append(f.calls, in)
	if f.during != nil {
		f.during(ctx)
	}
	return f.err
}

type fakeRequestContactChange struct {
	fakeOp[inport.RequestContactChangeInput]
}

func (f *fakeRequestContactChange) Execute(_ context.Context, in inport.RequestContactChangeInput) error {
	f.calls = append(f.calls, in)
	return f.err
}

type fakeCompleteContactChange struct {
	fakeOp[inport.CompleteContactChangeInput]
}

func (f *fakeCompleteContactChange) Execute(_ context.Context, in inport.CompleteContactChangeInput) error {
	f.calls = append(f.calls, in)
	return f.err
}

type fakeEditProfile struct {
	calls []inport.EditProfileInput
	out   inport.NumberedProfileOutput
	err   error
}

func (f *fakeEditProfile) Execute(_ context.Context, in inport.EditProfileInput) (inport.NumberedProfileOutput, error) {
	f.calls = append(f.calls, in)
	return f.out, f.err
}

type fakeLogout struct{ fakeOp[inport.LogoutInput] }

func (f *fakeLogout) Execute(_ context.Context, in inport.LogoutInput) error {
	f.calls = append(f.calls, in)
	return f.err
}

type fakeLogin struct {
	calls []inport.LoginInput
	out   inport.LoginOutput
	err   error
}

func (f *fakeLogin) Execute(_ context.Context, in inport.LoginInput) (inport.LoginOutput, error) {
	f.calls = append(f.calls, in)
	return f.out, f.err
}

type fakeCurrentSession struct {
	calls    []inport.CurrentSessionInput
	out      inport.SessionOutput
	loggedIn bool
	err      error
}

func (f *fakeCurrentSession) Execute(_ context.Context, in inport.CurrentSessionInput) (inport.SessionOutput, bool, error) {
	f.calls = append(f.calls, in)
	return f.out, f.loggedIn, f.err
}

type fakeFindPartner struct {
	calls []inport.FindPartnerInput
	out   inport.ProfileOutput
	err   error
}

func (f *fakeFindPartner) Execute(_ context.Context, in inport.FindPartnerInput) (inport.ProfileOutput, error) {
	f.calls = append(f.calls, in)
	return f.out, f.err
}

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
	out   inport.HistoryOutput
	err   error
}

func (f *fakeReadHistory) Execute(_ context.Context, in inport.ReadHistoryInput) (inport.HistoryOutput, error) {
	f.calls = append(f.calls, in)
	return f.out, f.err
}

type fakeListConversations struct {
	calls []inport.ListConversationsInput
	out   inport.ConversationListOutput
	err   error
}

func (f *fakeListConversations) Execute(_ context.Context, in inport.ListConversationsInput) (inport.ConversationListOutput, error) {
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
	request         *fakeRequestRegistration
	check           *fakeCheckRegistration
	complete        *fakeCompleteRegistration
	resetRequest    *fakeRequestSecretReset
	resetCheck      *fakeCheckSecretReset
	resetComplete   *fakeCompleteSecretReset
	change          *fakeChangeSecret
	contactRequest  *fakeRequestContactChange
	contactComplete *fakeCompleteContactChange
	edit            *fakeEditProfile
	login           *fakeLogin
	logout          *fakeLogout
	current         *fakeCurrentSession
	find            *fakeFindPartner
	send            *fakeSendMessage
	history         *fakeReadHistory
	list            *fakeListConversations
	subscribe       *fakeSubscribe
	logs            *syncBuffer
	staticDir       string
	handler         *Handler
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
		request:         &fakeRequestRegistration{},
		check:           &fakeCheckRegistration{},
		complete:        &fakeCompleteRegistration{},
		resetRequest:    &fakeRequestSecretReset{},
		resetCheck:      &fakeCheckSecretReset{},
		resetComplete:   &fakeCompleteSecretReset{},
		change:          &fakeChangeSecret{},
		contactRequest:  &fakeRequestContactChange{},
		contactComplete: &fakeCompleteContactChange{},
		edit:            &fakeEditProfile{},
		login:           &fakeLogin{},
		logout:          &fakeLogout{},
		current:         &fakeCurrentSession{},
		find:            &fakeFindPartner{},
		send:            &fakeSendMessage{},
		history:         &fakeReadHistory{},
		list:            &fakeListConversations{},
		subscribe:       &fakeSubscribe{cancelled: make(chan struct{}, 16)},
		logs:            &syncBuffer{},
		staticDir:       t.TempDir(),
	}
	if err := os.WriteFile(filepath.Join(fx.staticDir, "index.html"), []byte(indexHTML), 0o600); err != nil {
		t.Fatal(err)
	}
	fx.handler = New(Config{
		RequestRegistration:   fx.request,
		CheckRegistration:     fx.check,
		CompleteRegistration:  fx.complete,
		RequestSecretReset:    fx.resetRequest,
		CheckSecretReset:      fx.resetCheck,
		CompleteSecretReset:   fx.resetComplete,
		ChangeSecret:          fx.change,
		RequestContactChange:  fx.contactRequest,
		CompleteContactChange: fx.contactComplete,
		EditProfile:           fx.edit,
		Login:                 fx.login,
		Logout:                fx.logout,
		CurrentSession:        fx.current,
		FindPartner:           fx.find,
		SendMessage:           fx.send,
		ReadHistory:           fx.history,
		ListConversations:     fx.list,
		Subscribe:             fx.subscribe,
		StaticDir:             fx.staticDir,
		AllowedHosts:          []string{"localhost", "127.0.0.1"},
		Logger:                slog.New(slog.NewTextHandler(fx.logs, nil)),
	})
	return fx
}

// secretCalls は、秘密の再設定と変更の口が、呼ばれた数を返す。
func (fx *fixture) secretCalls() int {
	return len(fx.resetRequest.calls) + len(fx.resetCheck.calls) + len(fx.resetComplete.calls) + len(fx.change.calls)
}

// contactCalls は、連絡先の変更の口が、呼ばれた数を返す。
func (fx *fixture) contactCalls() int {
	return len(fx.contactRequest.calls) + len(fx.contactComplete.calls)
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

// testSource は、httptest.NewRequest が作る要求の、接続の相手のアドレス(192.0.2.1:1234)から、ポートの番号を除いたもの。
const testSource = "192.0.2.1"

// aliceCaller は、asAlice を通した要求から、ハンドラーが取り出すはずの、呼び出した側。
var aliceCaller = inport.Caller{Source: testSource, Credential: "cred-alice", SessionMark: "mark-alice"}

// asAlice は、要求に、Cookie の資格と、ログイン状態を見分ける値を付ける。値が正しいかは、ユースケースが確かめる。
func asAlice(req *http.Request) *http.Request {
	req.AddCookie(&http.Cookie{Name: "chat_session", Value: "cred-alice"})
	req.Header.Set("X-Session-Mark", "mark-alice")
	return req
}

func sendRequest(body string) *http.Request {
	return asAlice(newRequest(http.MethodPost, "/api/partners/bob/messages", body))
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
