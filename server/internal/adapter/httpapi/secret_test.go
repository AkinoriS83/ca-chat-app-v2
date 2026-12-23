package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

const (
	validResetBody  = `{"credential":"reset-credential","secret":"new-secret-00"}`
	validChangeBody = `{"currentSecret":"current-secret","newSecret":"new-secret-00"}`
)

// 再設定の3つの経路: 要求の読み取りと、成功の応答({})。ブラウザのログイン状態に依らず、Cookie を、書かない(SR-02、SR-15)。
// 変更: 呼び出した側を、要求から取り出す。Cookie を、書かない(SR-16)。挙げた項目のほかは、読まない(SR-19)。
func TestSecretOperations_PassInputAndRespondEmpty(t *testing.T) {
	fx := newFixture(t)
	post := func(path, body string) {
		t.Helper()
		rec := fx.do(asAlice(newRequest(http.MethodPost, path, body)))
		wantBody(t, rec, `{}`)
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("%s: Cookie を、変えた: %v", path, got)
		}
	}

	post("/api/secret-resets", `{"contact":"Someone@Example.com","language":"en"}`)
	if want := (inport.RequestSecretResetInput{Source: testSource, Contact: "Someone@Example.com", Language: "en"}); len(fx.resetRequest.calls) != 1 || fx.resetRequest.calls[0] != want {
		t.Errorf("申し込みの入力が違う: %+v", fx.resetRequest.calls)
	}
	// 表示言語が、ない場合と、文字列でない場合は、空の文字列を渡し、拒否しない(SR-08)。
	for _, body := range []string{`{"contact":"a@example.com"}`, `{"contact":"a@example.com","language":["ja"]}`} {
		post("/api/secret-resets", body)
		if got := fx.resetRequest.calls[len(fx.resetRequest.calls)-1]; got.Language != "" {
			t.Errorf("表示言語が違う: %+v", got)
		}
	}

	post("/api/secret-resets/check", `{"credential":"reset-credential"}`)
	if want := (inport.CheckSecretResetInput{Source: testSource, Credential: "reset-credential"}); len(fx.resetCheck.calls) != 1 || fx.resetCheck.calls[0] != want {
		t.Errorf("資格の確認の入力が違う: %+v", fx.resetCheck.calls)
	}

	post("/api/secret-resets/complete", `{"credential":"reset-credential","secret":"new-secret-00","contact":"b@example.com","userId":"bob"}`)
	if want := (inport.CompleteSecretResetInput{Source: testSource, Credential: "reset-credential", Secret: "new-secret-00"}); len(fx.resetComplete.calls) != 1 || fx.resetComplete.calls[0] != want {
		t.Errorf("完了の入力が違う: %+v", fx.resetComplete.calls)
	}

	post("/api/account/secret", `{"currentSecret":"current-secret","newSecret":"new-secret-00","userId":"bob"}`)
	if want := (inport.ChangeSecretInput{Caller: aliceCaller, Current: "current-secret", New: "new-secret-00"}); len(fx.change.calls) != 1 || fx.change.calls[0] != want {
		t.Errorf("変更の入力が違う: %+v", fx.change.calls)
	}
}

// 拒否の応答。新しい秘密の拒否は、項目の名前だけを含み、入力の内容を含まない。Cookie を、破棄させない(RL-38)。
func TestSecretOperations_Rejections(t *testing.T) {
	fx := newFixture(t)
	invalid := &inport.RejectedError{Reason: inport.ReasonInputInvalid, Fields: []inport.Field{inport.FieldSecret}}
	fx.resetComplete.err, fx.change.err = invalid, invalid
	for path, body := range map[string]string{"/api/secret-resets/complete": validResetBody, "/api/account/secret": validChangeBody} {
		rec := fx.do(asAlice(newRequest(http.MethodPost, path, body)))
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusUnprocessableEntity || got != `{"error":"input_invalid","fields":["secret"]}` {
			t.Errorf("%s: 応答が違う: %d %s", path, rec.Code, got)
		}
	}

	for _, tt := range []struct {
		reason inport.Reason
		status int
		code   string
	}{
		{inport.ReasonSessionInvalid, http.StatusUnauthorized, "session_invalid"},
		{inport.ReasonSecretMismatch, http.StatusUnprocessableEntity, "secret_mismatch"},
		{inport.ReasonRateLimited, http.StatusTooManyRequests, "rate_limited"},
	} {
		fx.change.err = &inport.RejectedError{Reason: tt.reason}
		rec := fx.do(asAlice(newRequest(http.MethodPost, "/api/account/secret", validChangeBody)))
		wantError(t, rec, tt.status, tt.code)
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("%s: 拒否の応答が、Cookie を変えた: %v", tt.code, got)
		}
	}
}

// 端末が、要求を取り消す(接続を閉じる)と、処理に渡した ctx が終わる。
// 利用者の排他を待つ要求が、端末が去った後に、残り続けないことは、これに依る。実際の通信を通して確かめる。
func TestClientCancel_EndsRequestContext(t *testing.T) {
	fx := newFixture(t)
	started, ended := make(chan struct{}), make(chan struct{})
	fx.change.during = func(ctx context.Context) {
		close(started)
		select {
		case <-ctx.Done():
			close(ended)
		case <-time.After(20 * time.Second):
		}
	}
	srv := httptest.NewServer(fx.handler)
	defer srv.Close()

	ctx, cancel := context.WithCancel(testContext(t))
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/api/account/secret", strings.NewReader(validChangeBody))
	if err != nil {
		t.Fatal(err)
	}
	failed := make(chan error, 1)
	go func() {
		resp, err := srv.Client().Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		failed <- err
	}()

	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("要求が、処理に届かない")
	}
	cancel()
	if err := <-failed; err == nil {
		t.Error("取り消した要求が、応答を得た")
	}
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("端末が、要求を取り消しても、ctx が終わらない")
	}
}
