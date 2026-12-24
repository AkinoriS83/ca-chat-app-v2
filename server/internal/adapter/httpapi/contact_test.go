package httpapi

import (
	"net/http"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

const validContactChangeBody = `{"currentSecret":"current-secret","newContact":"new@example.com"}`

// 連絡先の変更の2つの経路: 要求の読み取りと、成功の応答({})。呼び出した側を、要求から取り出す。
// Cookie を、書かない(CC-02)。挙げた項目のほかは、読まない(CC-15)。
func TestContactOperations_PassInputAndRespondEmpty(t *testing.T) {
	fx := newFixture(t)
	post := func(path, body string) {
		t.Helper()
		rec := fx.do(asAlice(newRequest(http.MethodPost, path, body)))
		wantBody(t, rec, `{}`)
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("%s: Cookie を、変えた: %v", path, got)
		}
	}

	const request, complete = "/api/account/contact-changes", "/api/account/contact-changes/complete"
	post(request, `{"currentSecret":"current-secret","newContact":"New@Example.com","language":"en","userId":"bob"}`)
	want := inport.RequestContactChangeInput{Caller: aliceCaller, CurrentSecret: "current-secret", NewContact: "New@Example.com", Language: "en"}
	if len(fx.contactRequest.calls) != 1 || fx.contactRequest.calls[0] != want {
		t.Errorf("求めの入力が違う: %+v", fx.contactRequest.calls)
	}
	// 表示言語が、ない場合と、文字列でない場合は、空の文字列を渡し、拒否しない(CC-12)。
	for _, body := range []string{validContactChangeBody, `{"currentSecret":"s","newContact":"a@example.com","language":["ja"]}`} {
		post(request, body)
		if got := fx.contactRequest.calls[len(fx.contactRequest.calls)-1]; got.Language != "" {
			t.Errorf("表示言語が違う: %+v", got)
		}
	}

	post(complete, `{"credential":"change-credential","newContact":"b@example.com","userId":"bob"}`)
	if want := (inport.CompleteContactChangeInput{Caller: aliceCaller, Credential: "change-credential"}); len(fx.contactComplete.calls) != 1 || fx.contactComplete.calls[0] != want {
		t.Errorf("完了の入力が違う: %+v", fx.contactComplete.calls)
	}
}

// 拒否の理由と、応答の対応。符号だけを返し、Cookie を、破棄させない(RL-38)。
func TestContactOperations_Rejections(t *testing.T) {
	for _, tt := range []struct {
		reason inport.Reason
		status int
		code   string
	}{
		{inport.ReasonSessionInvalid, http.StatusUnauthorized, "session_invalid"},
		{inport.ReasonContactInvalid, http.StatusUnprocessableEntity, "contact_invalid"},
		{inport.ReasonSecretMismatch, http.StatusUnprocessableEntity, "secret_mismatch"},
		{inport.ReasonContactUnchanged, http.StatusUnprocessableEntity, "contact_unchanged"},
		{inport.ReasonContactChangeInvalid, http.StatusUnprocessableEntity, "contact_change_invalid"},
		{inport.ReasonRateLimited, http.StatusTooManyRequests, "rate_limited"},
	} {
		fx := newFixture(t)
		rejection := &inport.RejectedError{Reason: tt.reason}
		fx.contactRequest.err, fx.contactComplete.err = rejection, rejection
		for path, body := range map[string]string{
			"/api/account/contact-changes":          validContactChangeBody,
			"/api/account/contact-changes/complete": `{"credential":"c"}`,
		} {
			rec := fx.do(asAlice(newRequest(http.MethodPost, path, body)))
			wantError(t, rec, tt.status, tt.code)
			if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
				t.Errorf("%s: 拒否の応答が、Cookie を変えた: %v", tt.code, got)
			}
		}
	}
}
