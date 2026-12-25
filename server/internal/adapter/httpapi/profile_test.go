package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

const validProfileBody = `{"handle":"alice_02","displayName":"変更後"}`

func editRequest(body string) *http.Request {
	return asAlice(newRequest(http.MethodPost, "/api/account/profile", body))
}

// PF-01、PF-03、PF-14: 要求の読み取りと、成功の応答。欠けた項目と、文字列でない値は、空の文字列として渡す。
// 挙げた項目のほかは、読まない。値は、揃えずに、そのまま渡す。
func TestUpdateProfile_PassesInput(t *testing.T) {
	for _, tt := range []struct{ name, body, handle, displayName string }{
		{"両方", `{"handle":"Alice_02","displayName":" 変更後 "}`, "Alice_02", " 変更後 "},
		{"ほかの項目を添える", `{"handle":"alice_02","displayName":"変更後","id":"bob","userId":"bob","updatedAt":"2099-01-01T00:00:00.000Z"}`, "alice_02", "変更後"},
		{"識別名がない", `{"displayName":"変更後"}`, "", "変更後"},
		{"表示名がない", `{"handle":"alice_02"}`, "alice_02", ""},
		{"どちらもない", `{}`, "", ""},
		{"文字列でない", `{"handle":123,"displayName":["変更後"]}`, "", ""},
		{"null", `{"handle":null,"displayName":{"a":"b"}}`, "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			fx.profile.out = inport.ProfileOutput{ID: "alice", Handle: "alice_02", DisplayName: "変更後",
				UpdatedAt: time.Date(2026, 12, 25, 13, 5, 6, 120_000_000, time.FixedZone("JST", 9*60*60))}
			rec := fx.do(editRequest(tt.body))
			wantBody(t, rec, `{"profile":{"id":"alice","handle":"alice_02","displayName":"変更後","updatedAt":"2026-12-25T04:05:06.120Z"}}`)
			if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
				t.Errorf("Cookie を、変えた: %v", got)
			}
			want := inport.UpdateProfileInput{Caller: aliceCaller, Handle: tt.handle, DisplayName: tt.displayName}
			if len(fx.profile.calls) != 1 || fx.profile.calls[0] != want {
				t.Errorf("入力が違う: %+v", fx.profile.calls)
			}
		})
	}
}

// 本体が、JSON のオブジェクトでない要求と、大きさの上限を超える要求は、ユースケースを呼ばずに、拒否する。
func TestUpdateProfile_InvalidRequests(t *testing.T) {
	fx := newFixture(t)
	for _, body := range []string{``, `{`, `[]`, `null`, `"alice_02"`, `1`} {
		wantError(t, fx.do(editRequest(body)), http.StatusBadRequest, "invalid_request")
	}
	wantError(t, fx.do(editRequest(`{"pad":"`+strings.Repeat("a", 8192)+`"}`)), http.StatusRequestEntityTooLarge, "request_too_large")
	if len(fx.profile.calls) != 0 {
		t.Errorf("形の正しくない要求で、ユースケースを呼んだ: %+v", fx.profile.calls)
	}
}

// PF-03、PF-17: 拒否の応答は、符号と、正しくない項目の名前だけである。Cookie を、破棄させない(RL-38)。
func TestUpdateProfile_Rejections(t *testing.T) {
	fx := newFixture(t)
	fx.profile.err = &inport.RejectedError{Reason: inport.ReasonInputInvalid, Fields: []inport.Field{inport.FieldHandle, inport.FieldDisplayName}}
	rec := fx.do(editRequest(validProfileBody))
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusUnprocessableEntity || got != `{"error":"input_invalid","fields":["handle","displayName"]}` {
		t.Errorf("応答が違う: %d %s", rec.Code, got)
	}
	for _, tt := range []struct {
		reason inport.Reason
		status int
		code   string
	}{
		{inport.ReasonSessionInvalid, http.StatusUnauthorized, "session_invalid"},
		{inport.ReasonRateLimited, http.StatusTooManyRequests, "rate_limited"},
		{inport.ReasonHandleTaken, http.StatusConflict, "handle_taken"},
	} {
		fx.profile.err = &inport.RejectedError{Reason: tt.reason}
		rec := fx.do(editRequest(validProfileBody))
		wantError(t, rec, tt.status, tt.code)
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("%s: 拒否の応答が、Cookie を変えた: %v", tt.code, got)
		}
	}
}
