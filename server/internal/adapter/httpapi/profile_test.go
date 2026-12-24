package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

const (
	profilePath      = "/api/account/profile"
	validProfileBody = `{"handle":"New_Alice","displayName":" 新しいアリス "}`
)

// PF-01、PF-14、PF-15: 要求の読み取りと、成功の応答。揃えずに渡し、挙げた項目のほかは、読まない。
// 応答は、番号を添えたプロフィールだけであり、Cookie を、書かない。
func TestEditProfile_PassesInputAndRespondsProfile(t *testing.T) {
	fx := newFixture(t)
	fx.edit.out = inport.NumberedProfileOutput{Profile: inport.ProfileOutput{ID: "0123abcd", Handle: "new_alice", DisplayName: "<b>アリス</b>"}, Seq: 4}
	rec := fx.do(asAlice(newRequest(http.MethodPost, profilePath, `{"handle":"New_Alice","displayName":" 新しいアリス ","id":"bob","userId":"bob","seq":99}`)))
	wantBody(t, rec, `{"profile":{"id":"0123abcd","handle":"new_alice","displayName":"\u003cb\u003eアリス\u003c/b\u003e","seq":4}}`)
	if want := (inport.EditProfileInput{Caller: aliceCaller, Handle: "New_Alice", DisplayName: " 新しいアリス "}); len(fx.edit.calls) != 1 || fx.edit.calls[0] != want {
		t.Errorf("入力が違う: %+v", fx.edit.calls)
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("Cookie を、変えた: %v", got)
	}
}

// PF-03: 項目がない場合と、文字列でない場合は、空の文字列を渡す。ハンドラーでは、拒否しない。
func TestEditProfile_MissingAndNonStringItems(t *testing.T) {
	for body, want := range map[string][2]string{
		`{"displayName":"アリス"}`:            {"", "アリス"},
		`{"handle":"alice_01"}`:            {"alice_01", ""},
		`{}`:                               {"", ""},
		`{"handle":1,"displayName":"アリス"}`: {"", "アリス"},
		`{"handle":["alice_01"],"displayName":{"value":"アリス"}}`: {"", ""},
		`{"handle":"alice_01","displayName":null}`:              {"alice_01", ""},
	} {
		fx := newFixture(t)
		if rec := fx.do(asAlice(newRequest(http.MethodPost, profilePath, body))); rec.Code != http.StatusOK {
			t.Errorf("%s: ハンドラーが、拒否した: %d %s", body, rec.Code, rec.Body.String())
		}
		if len(fx.edit.calls) != 1 || fx.edit.calls[0] != (inport.EditProfileInput{Caller: aliceCaller, Handle: want[0], DisplayName: want[1]}) {
			t.Errorf("%s: 入力が違う: %+v", body, fx.edit.calls)
		}
	}
}

// 本体が、JSON のオブジェクトとして読めない場合と、大きすぎる場合は、ユースケースを呼ばずに、拒否する。
func TestEditProfile_UnreadableBody(t *testing.T) {
	fx := newFixture(t)
	for _, body := range []string{``, `{`, `[]`, `"alice_01"`} {
		wantError(t, fx.do(asAlice(newRequest(http.MethodPost, profilePath, body))), http.StatusBadRequest, "invalid_request")
	}
	rec := fx.do(asAlice(newRequest(http.MethodPost, profilePath, `{"pad":"`+strings.Repeat("a", 8192)+`"}`)))
	wantError(t, rec, http.StatusRequestEntityTooLarge, "request_too_large")
	if len(fx.edit.calls) != 0 {
		t.Error("読めない要求で、ユースケースを呼んだ")
	}
}

// 拒否の理由と、応答の対応。入力の検証の拒否だけが、項目の名前を含む(PF-03、PF-17)。
func TestEditProfile_Rejections(t *testing.T) {
	fx := newFixture(t)
	fx.edit.err = &inport.RejectedError{Reason: inport.ReasonInputInvalid, Fields: []inport.Field{inport.FieldHandle, inport.FieldDisplayName}}
	rec := fx.do(asAlice(newRequest(http.MethodPost, profilePath, validProfileBody)))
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
		fx.edit.err = &inport.RejectedError{Reason: tt.reason}
		rec := fx.do(asAlice(newRequest(http.MethodPost, profilePath, validProfileBody)))
		wantError(t, rec, tt.status, tt.code)
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("%s: 拒否の応答が、Cookie を変えた: %v", tt.code, got)
		}
	}
}
