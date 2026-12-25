package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// 送信の要求から、仮の身元、相手、送信の識別子、本文を取り出して、入力に入れる(WS-21)。
func TestSend_PassesInput(t *testing.T) {
	fx := newFixture(t)
	fx.send.out = inport.MessageOutput{
		PartnerID: "bob", Position: 12, SenderID: "alice", Body: "こんにちは",
		SentAt: time.Date(2026, 12, 10, 13, 5, 6, 123_000_000, time.FixedZone("JST", 9*60*60)), SendID: validSendID,
	}
	rec := fx.do(sendRequest(validSendBody()))
	if rec.Code != http.StatusOK {
		t.Fatalf("状態コードが違う: %d %s", rec.Code, rec.Body.String())
	}
	want := inport.SendMessageInput{Caller: aliceCaller, PartnerID: "bob", SendID: validSendID, Body: "こんにちは"}
	if len(fx.send.calls) != 1 || fx.send.calls[0] != want {
		t.Errorf("入力が違う: %+v", fx.send.calls)
	}
	// 送信の完了の応答の形。送信の日時は、協定世界時の、RFC 3339 の形(ミリ秒まで)である。
	wantBody := `{"message":{"partnerId":"bob","position":12,"senderId":"alice","body":"こんにちは","sentAt":"2026-12-10T04:05:06.123Z","sendId":"` + validSendID + `"}}`
	if got := strings.TrimSpace(rec.Body.String()); got != wantBody {
		t.Errorf("応答の本体が違う:\n got %s\nwant %s", got, wantBody)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type が違う: %q", ct)
	}
}

// RL-25: Cookie と、見分ける値がない要求は、空の値を、入力に入れる。ログイン状態は、ユースケースが確かめる(WS-D7)。
// 拒否の応答で、Cookie を破棄させない(RL-38)。
func TestSend_NoCredential(t *testing.T) {
	fx := newFixture(t)
	fx.send.err = &inport.RejectedError{Reason: inport.ReasonSessionInvalid}
	req := newRequest(http.MethodPost, "/api/partners/bob/messages", validSendBody())
	rec := fx.do(req)
	wantError(t, rec, http.StatusUnauthorized, "session_invalid")
	if len(fx.send.calls) != 1 || fx.send.calls[0].Caller != (inport.Caller{Source: testSource}) {
		t.Errorf("入力の、呼び出した側が違う: %+v", fx.send.calls)
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("拒否の応答が、Cookie を変えた: %v", got)
	}
}

// 要求の形が正しくない場合は、ユースケースを呼ばずに、拒否する。
func TestSend_InvalidRequests(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		status int
		code   string
	}{
		{"JSON として読めない", `{"sendId":`, http.StatusBadRequest, "invalid_request"},
		{"本体がない", ``, http.StatusBadRequest, "invalid_request"},
		{"オブジェクトでない", `["a"]`, http.StatusBadRequest, "invalid_request"},
		{"sendId がない", `{"body":"a"}`, http.StatusBadRequest, "invalid_request"},
		{"body がない", `{"sendId":"` + validSendID + `"}`, http.StatusBadRequest, "invalid_request"},
		{"body が null", `{"sendId":"` + validSendID + `","body":null}`, http.StatusBadRequest, "invalid_request"},
		{"body が文字列でない", `{"sendId":"` + validSendID + `","body":1}`, http.StatusBadRequest, "invalid_request"},
		{"sendId が文字列でない", `{"sendId":{"a":1},"body":"a"}`, http.StatusBadRequest, "invalid_request"},
		{"JSON の後に、余分なデータがある", validSendBody() + `{}`, http.StatusBadRequest, "invalid_request"},
		{"本体が、大きすぎる", `{"sendId":"` + validSendID + `","body":"` + strings.Repeat("a", 65536) + `"}`, http.StatusRequestEntityTooLarge, "request_too_large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			rec := fx.do(sendRequest(tt.body))
			wantError(t, rec, tt.status, tt.code)
			if len(fx.send.calls) != 0 {
				t.Error("要求の形が正しくないのに、ユースケースを呼んだ")
			}
		})
	}
}

// 4,000 文字の本文は、最も長い表記(1つの符号位置が、12バイト)でも、本体の大きさの上限に収まる。
func TestSend_LongestEncodingOf4000CharsFits(t *testing.T) {
	fx := newFixture(t)
	// U+1F600 を、サロゲートの組の表記で、4,000 個。
	escaped := strings.Repeat(`\`+`ud83d\`+`ude00`, 4000)
	rec := fx.do(sendRequest(`{"sendId":"` + validSendID + `","body":"` + escaped + `"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("状態コードが違う: %d %s", rec.Code, rec.Body.String())
	}
	if got := fx.send.calls[0].Body; got != strings.Repeat("😀", 4000) {
		t.Errorf("本文が、そのまま渡っていない: 長さ %d", len(got))
	}
}

// WS-08: 文字列として正しくない並びは、ハンドラーでは調べない。JSON の変換が、U+FFFD に置き換えた本文が、
// 入力ポートに渡る(ドメインの検証が、使えない文字を含むものとして、拒否する)。
func TestSend_InvalidSequencesBecomeReplacementChar(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"UTF-8 として正しくない並び", `{"sendId":"` + validSendID + `","body":"a` + "\xff" + `b"}`},
		{"対にならないサロゲートの表記", `{"sendId":"` + validSendID + `","body":"a\` + `ud800b"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			rec := fx.do(sendRequest(tt.body))
			if rec.Code != http.StatusOK {
				t.Fatalf("状態コードが違う: %d %s", rec.Code, rec.Body.String())
			}
			if len(fx.send.calls) != 1 || fx.send.calls[0].Body != "a\uFFFDb" {
				t.Errorf("U+FFFD に置き換わった本文が、渡っていない: %+q", fx.send.calls)
			}
		})
	}
}

// 理由から、応答への対応。送信と、履歴の取得は、同じ理由を、同じ状態コードと、同じ本体で返す(WS-07、WS-08、WS-09、WS-17、WS-21)。
func TestRejections_SameResponseForSendAndHistory(t *testing.T) {
	tests := []struct {
		reason inport.Reason
		status int
		code   string
	}{
		{inport.ReasonSessionInvalid, http.StatusUnauthorized, "session_invalid"},
		{inport.ReasonLoginFailed, http.StatusUnauthorized, "login_failed"},
		{inport.ReasonHandleTaken, http.StatusConflict, "handle_taken"},
		{inport.ReasonContactInvalid, http.StatusUnprocessableEntity, "contact_invalid"},
		{inport.ReasonRegistrationInvalid, http.StatusUnprocessableEntity, "registration_invalid"},
		{inport.ReasonResetInvalid, http.StatusUnprocessableEntity, "reset_invalid"},
		{inport.ReasonSecretMismatch, http.StatusUnprocessableEntity, "secret_mismatch"},
		{inport.ReasonRateLimited, http.StatusTooManyRequests, "rate_limited"},
		{inport.ReasonSendID, http.StatusBadRequest, "invalid_request"},
		{inport.ReasonCursorInvalid, http.StatusBadRequest, "invalid_request"},
		{inport.ReasonPartnerIsSelf, http.StatusUnprocessableEntity, "partner_is_self"},
		{inport.ReasonPartnerNotFound, http.StatusNotFound, "partner_not_found"},
		{inport.ReasonBodyInvalidChar, http.StatusUnprocessableEntity, "body_invalid_char"},
		{inport.ReasonBodyEmpty, http.StatusUnprocessableEntity, "body_empty"},
		{inport.ReasonBodyTooLong, http.StatusUnprocessableEntity, "body_too_long"},
		{inport.Reason(999), http.StatusInternalServerError, "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			fx := newFixture(t)
			rej := &inport.RejectedError{Reason: tt.reason}
			fx.send.err = rej
			fx.history.err = rej

			sendRec := fx.do(sendRequest(validSendBody()))
			wantError(t, sendRec, tt.status, tt.code)

			historyRec := fx.do(asAlice(newRequest(http.MethodGet, "/api/partners/bob/messages", "")))
			wantError(t, historyRec, tt.status, tt.code)

			if sendRec.Body.String() != historyRec.Body.String() {
				t.Errorf("送信と、履歴の取得で、応答の本体が違う: %s / %s", sendRec.Body.String(), historyRec.Body.String())
			}
		})
	}
}

// 履歴の応答の項目(WS-14)。呼び出した側と、相手を、要求から取り出して、入力に入れる(RL-25)。
func TestHistory_ResponseShape(t *testing.T) {
	fx := newFixture(t)
	partner := inport.ProfileOutput{ID: "bob", Handle: "bob_02", DisplayName: "ボブ", UpdatedAt: time.Date(2026, 12, 25, 13, 5, 6, 120_000_000, time.FixedZone("JST", 9*60*60))}
	fx.history.out = inport.HistoryOutput{Next: "1", Presence: &inport.PresenceOutput{UserID: "bob", Online: true, Seq: 3}, Partner: &partner, Messages: []inport.MessageOutput{
		{PartnerID: "bob", Position: 1, SenderID: "bob", Body: "1行目\n2行目", SentAt: time.Date(2026, 12, 10, 4, 5, 6, 0, time.UTC)},
		{PartnerID: "bob", Position: 2, SenderID: "alice", Body: "<b>x</b>", SentAt: time.Date(2026, 12, 10, 4, 5, 7, 999_000_000, time.UTC), SendID: validSendID},
	}}
	req := newRequest(http.MethodGet, "/api/partners/bob/messages", "")
	asAlice(req)
	rec := fx.do(req)
	if rec.Code != http.StatusOK {
		t.Fatalf("状態コードが違う: %d", rec.Code)
	}
	if len(fx.history.calls) != 1 || fx.history.calls[0] != (inport.ReadHistoryInput{Caller: aliceCaller, PartnerID: "bob"}) {
		t.Errorf("入力が違う: %+v", fx.history.calls)
	}

	var got struct {
		Messages []map[string]any `json:"messages"`
		Next     any              `json:"next"`
		Presence map[string]any   `json:"presence"`
		Partner  map[string]any   `json:"partner"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Next != "1" {
		t.Errorf("起点が違う: %v", got.Next)
	}
	if len(got.Presence) != 3 || got.Presence["userId"] != "bob" || got.Presence["online"] != true || got.Presence["seq"] != float64(3) {
		t.Errorf("プレゼンスが違う: %v", got.Presence)
	}
	if len(got.Partner) != 4 || got.Partner["id"] != "bob" || got.Partner["handle"] != "bob_02" || got.Partner["displayName"] != "ボブ" ||
		got.Partner["updatedAt"] != "2026-12-25T04:05:06.120Z" {
		t.Errorf("相手のプロフィールが違う: %v", got.Partner)
	}
	if len(got.Messages) != 2 {
		t.Fatalf("件数が違う: %d", len(got.Messages))
	}
	first := got.Messages[0]
	if first["partnerId"] != "bob" || first["position"] != float64(1) || first["senderId"] != "bob" ||
		first["body"] != "1行目\n2行目" || first["sentAt"] != "2026-12-10T04:05:06.000Z" {
		t.Errorf("1件目が違う: %v", first)
	}
	// sendId は、空の場合に、項目ごと省く。
	if _, ok := first["sendId"]; ok {
		t.Errorf("空の sendId が、省かれていない: %v", first)
	}
	if len(first) != 5 {
		t.Errorf("項目の数が違う: %v", first)
	}
	second := got.Messages[1]
	if second["sendId"] != validSendID || second["body"] != "<b>x</b>" || second["sentAt"] != "2026-12-10T04:05:07.999Z" {
		t.Errorf("2件目が違う: %v", second)
	}
}

// 成立していない会話の履歴は、空の配列で返す(null にしない)。続きがない場合の起点と、添えないプレゼンスと、相手のプロフィールは、項目を省かずに、null とする。
func TestHistory_EmptyIsArray(t *testing.T) {
	fx := newFixture(t)
	rec := fx.do(newRequest(http.MethodGet, "/api/partners/bob/messages", ""))
	if got := strings.TrimSpace(rec.Body.String()); got != `{"messages":[],"next":null,"presence":null,"partner":null}` {
		t.Errorf("応答の本体が違う: %s", got)
	}
}

// 起点の読み取り。引数がなければ、起点なし、空の値と、読めない問い合わせは、空の起点、重なる場合は、最初の値である。
// 形式は、判定せずに、そのまま渡す。
func TestHistory_BeforeParam(t *testing.T) {
	tests := []struct {
		query string
		want  *string
	}{
		{"", nil},
		{"?other=1", nil},
		{"?before=12", ptr("12")},
		{"?before=", ptr("")},
		{"?before", ptr("")},
		{"?before=%zz", ptr("")},
		{"?before=1;x", ptr("")},
		{"?other=%zz", ptr("")},
		{"?before=3&before=4", ptr("3")},
		{"?before=%27%20OR%20%271%27%3D%271", ptr("' OR '1'='1")},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			fx := newFixture(t)
			fx.do(asAlice(newRequest(http.MethodGet, "/api/partners/bob/messages"+tt.query, "")))
			if len(fx.history.calls) != 1 {
				t.Fatalf("呼び出しの数が違う: %d", len(fx.history.calls))
			}
			got := fx.history.calls[0].Before
			if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Errorf("起点が違う: %v", got)
			}
		})
	}
}

func ptr(s string) *string { return &s }

// 一覧の応答の項目。本文を含めない(CL-21)。lastSentAt は、sentAt と同じ形である。
// 呼び出した側を、要求から取り出して、入力に入れる。起点の読み取りは、履歴と同じ関数である。
func TestConversations_ResponseShape(t *testing.T) {
	fx := newFixture(t)
	me := inport.ProfileOutput{ID: "alice", Handle: "alice_01", DisplayName: "アリス", UpdatedAt: time.UnixMilli(1)}
	fx.list.out = inport.ConversationListOutput{Me: me, Next: "1765339506123_" + strings.Repeat("a", 32), Conversations: []inport.ConversationOutput{
		{Partner: inport.ProfileOutput{ID: "bob", Handle: "bob_02", DisplayName: "<b>ボブ</b>", UpdatedAt: time.UnixMilli(0)}, LastPosition: 12,
			LastSentAt: time.Date(2026, 12, 10, 13, 5, 6, 123_000_000, time.FixedZone("JST", 9*60*60)),
			Presence:   inport.PresenceOutput{UserID: "bob", Online: true, Seq: 3}},
	}}
	rec := fx.do(asAlice(newRequest(http.MethodGet, "/api/conversations?after=x&after=y", "")))
	if rec.Code != http.StatusOK {
		t.Fatalf("状態コードが違う: %d", rec.Code)
	}
	if len(fx.list.calls) != 1 || fx.list.calls[0].Caller != aliceCaller || fx.list.calls[0].After == nil || *fx.list.calls[0].After != "x" {
		t.Errorf("入力が違う: %+v", fx.list.calls)
	}
	want := `{"conversations":[{"partner":{"id":"bob","handle":"bob_02","displayName":"\u003cb\u003eボブ\u003c/b\u003e","updatedAt":"1970-01-01T00:00:00.000Z"},` +
		`"lastPosition":12,"lastSentAt":"2026-12-10T04:05:06.123Z","presence":{"userId":"bob","online":true,"seq":3}}],"next":"1765339506123_` + strings.Repeat("a", 32) +
		`","me":{"id":"alice","handle":"alice_01","displayName":"アリス","updatedAt":"1970-01-01T00:00:00.001Z"}}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("応答の本体が違う:\n got %s\nwant %s", got, want)
	}
}

// 会話がない場合は、空の配列で返す。続きがない場合の起点は、null とする。引数がなければ、起点なしで呼ぶ。
// 読めない問い合わせは、空の起点として渡す。
func TestConversations_EmptyAndAfterParam(t *testing.T) {
	fx := newFixture(t)
	fx.list.out.Me = inport.ProfileOutput{ID: "alice", Handle: "alice_01", DisplayName: "アリス", UpdatedAt: time.UnixMilli(0)}
	rec := fx.do(asAlice(newRequest(http.MethodGet, "/api/conversations", "")))
	if got := strings.TrimSpace(rec.Body.String()); got != `{"conversations":[],"next":null,"me":{"id":"alice","handle":"alice_01","displayName":"アリス","updatedAt":"1970-01-01T00:00:00.000Z"}}` {
		t.Errorf("応答の本体が違う: %s", got)
	}
	fx.do(asAlice(newRequest(http.MethodGet, "/api/conversations?after=%zz", "")))
	if len(fx.list.calls) != 2 || fx.list.calls[0].After != nil || fx.list.calls[1].After == nil || *fx.list.calls[1].After != "" {
		t.Errorf("起点が違う: %+v", fx.list.calls)
	}
}

// 一覧は、GET でだけ受け付ける。
func TestConversations_OnlyGET(t *testing.T) {
	fx := newFixture(t)
	rec := fx.do(asAlice(newRequest(http.MethodPost, "/api/conversations", `{}`)))
	if rec.Code == http.StatusOK || len(fx.list.calls) != 0 {
		t.Errorf("POST を受け付けた: %d", rec.Code)
	}
}

// 相手のIDは、経路の中の値を、そのまま、入力に入れる。
func TestHistory_PartnerFromPathIsPassedAsIs(t *testing.T) {
	fx := newFixture(t)
	fx.do(newRequest(http.MethodGet, "/api/partners/%27%3B%20DROP%20TABLE%20messages%3B%20--/messages", ""))
	if len(fx.history.calls) != 1 || fx.history.calls[0].PartnerID != "'; DROP TABLE messages; --" {
		t.Errorf("相手が違う: %+v", fx.history.calls)
	}
}

// 利用者の一覧は、仮の身元を求めない。

// WS-26: 処理の失敗の応答の本体は、符号だけである。内部のエラーの文面を、含めない。ログには、文面と、経路の名前を書く。
func TestFailure_ResponseHasCodeOnly(t *testing.T) {
	internal := errors.New("sqlstore: no such table: messages (modernc.org/sqlite v1.64.0, store.go:123)")
	fx := newFixture(t)
	fx.request.err, fx.check.err, fx.complete.err = internal, internal, internal
	fx.login.err, fx.logout.err, fx.current.err, fx.find.err = internal, internal, internal, internal
	fx.resetRequest.err, fx.resetCheck.err, fx.resetComplete.err, fx.change.err = internal, internal, internal, internal
	fx.contactRequest.err, fx.contactComplete.err = internal, internal
	fx.profile.err = internal
	fx.send.err = internal
	fx.history.err = internal
	fx.list.err = internal
	fx.subscribe.err = internal

	requests := map[string]*http.Request{
		"request_registration":    newRequest(http.MethodPost, "/api/registrations", `{"contact":"a@example.com"}`),
		"check_registration":      newRequest(http.MethodPost, "/api/registrations/check", `{"credential":"c"}`),
		"complete_registration":   newRequest(http.MethodPost, "/api/registrations/complete", validCompleteBody),
		"request_secret_reset":    newRequest(http.MethodPost, "/api/secret-resets", `{"contact":"a@example.com"}`),
		"check_secret_reset":      newRequest(http.MethodPost, "/api/secret-resets/check", `{"credential":"c"}`),
		"complete_secret_reset":   newRequest(http.MethodPost, "/api/secret-resets/complete", validResetBody),
		"change_secret":           newRequest(http.MethodPost, "/api/account/secret", validChangeBody),
		"request_contact_change":  newRequest(http.MethodPost, "/api/account/contact-changes", validContactChangeBody),
		"complete_contact_change": newRequest(http.MethodPost, "/api/account/contact-changes/complete", `{"credential":"c"}`),
		"update_profile":          newRequest(http.MethodPost, "/api/account/profile", validProfileBody),
		"login":                   newRequest(http.MethodPost, "/api/session/login", `{"contact":"a@example.com","secret":"s"}`),
		"logout":                  newRequest(http.MethodPost, "/api/session/logout", `{}`),
		"current_session":         newRequest(http.MethodGet, "/api/session", ""),
		"find_partner":            newRequest(http.MethodPost, "/api/partner-lookup", `{"handle":"bob_02"}`),
		"send_message":            sendRequest(validSendBody()),
		"read_history":            newRequest(http.MethodGet, "/api/partners/bob/messages", ""),
		"list_conversations":      newRequest(http.MethodGet, "/api/conversations", ""),
		"stream":                  newRequest(http.MethodGet, "/api/stream?mark=mark-alice", ""),
	}
	for route, req := range requests {
		rec := fx.do(req)
		wantError(t, rec, http.StatusInternalServerError, "internal")
		for _, leak := range []string{"sqlite", "table", "store.go", "v1.64.0"} {
			if strings.Contains(rec.Body.String(), leak) {
				t.Errorf("%s: 応答に、内部の情報(%q)が含まれている: %s", route, leak, rec.Body.String())
			}
		}
		if !strings.Contains(fx.logs.String(), "route="+route) {
			t.Errorf("%s: ログに、経路の名前がない: %s", route, fx.logs.String())
		}
	}
	// 処理の失敗のログには、送信元を加える。
	if !strings.Contains(fx.logs.String(), "source="+testSource) {
		t.Errorf("ログに、送信元がない: %s", fx.logs.String())
	}
	if !strings.Contains(fx.logs.String(), "no such table") {
		t.Errorf("ログに、エラーの文面がない: %s", fx.logs.String())
	}
}

// 拒否は、処理の失敗ではないため、ログに書かない。
func TestRejection_IsNotLogged(t *testing.T) {
	fx := newFixture(t)
	fx.send.err = &inport.RejectedError{Reason: inport.ReasonBodyEmpty}
	fx.do(sendRequest(validSendBody()))
	if fx.logs.String() != "" {
		t.Errorf("拒否を、ログに書いた: %s", fx.logs.String())
	}
}

// WS-27: 処理の失敗と、処理の途中の異常(パニック)の後も、次の要求に応える。
func TestFailureAndPanic_ServerKeepsServing(t *testing.T) {
	fx := newFixture(t)

	fx.send.err = errors.New("障害")
	wantError(t, fx.do(sendRequest(validSendBody())), http.StatusInternalServerError, "internal")

	fx.send.err = nil
	fx.send.panic = true
	rec := fx.do(sendRequest(`{"sendId":"` + validSendID + `","body":"秘密の本文"}`))
	wantError(t, rec, http.StatusInternalServerError, "internal")
	if strings.Contains(rec.Body.String(), "異常") {
		t.Errorf("応答に、異常の内容が含まれている: %s", rec.Body.String())
	}
	// 異常の値は、入力の内容を含みうるため、ログに書かない(WS-33)。
	if strings.Contains(fx.logs.String(), "秘密の本文") {
		t.Errorf("ログに、本文が含まれている: %s", fx.logs.String())
	}
	if !strings.Contains(fx.logs.String(), "異常が起きた") {
		t.Errorf("ログに、異常が記録されていない: %s", fx.logs.String())
	}

	fx.send.panic = false
	if rec := fx.do(sendRequest(validSendBody())); rec.Code != http.StatusOK {
		t.Errorf("異常の後の要求に、応えていない: %d", rec.Code)
	}
}

// /api/ の下の、経路に当たらない要求は、拒否する。配布物を、返さない。
func TestUnknownAPIRoute(t *testing.T) {
	fx := newFixture(t)
	for _, req := range []*http.Request{
		newRequest(http.MethodGet, "/api/unknown", ""),
		newRequest(http.MethodGet, "/api/", ""),
		// 複数の利用者を返す経路は、ない(RL-24)。
		newRequest(http.MethodGet, "/api/users", ""),
		newRequest(http.MethodPost, "/api/users", ""),
		newRequest(http.MethodGet, "/api/partner-lookup?handle=bob_02", ""),
		newRequest(http.MethodGet, "/api/partners", ""),
		// 資格を含む要求と、状態を変える要求は、POST でだけ受け付ける。
		newRequest(http.MethodGet, "/api/registrations", ""),
		newRequest(http.MethodGet, "/api/registrations/check?credential=c", ""),
		newRequest(http.MethodGet, "/api/registrations/complete", ""),
		newRequest(http.MethodGet, "/api/secret-resets", ""),
		newRequest(http.MethodGet, "/api/secret-resets/check?credential=c", ""),
		newRequest(http.MethodGet, "/api/secret-resets/complete", ""),
		newRequest(http.MethodGet, "/api/account/secret", ""),
		newRequest(http.MethodGet, "/api/account/profile", ""),
		newRequest(http.MethodPost, "/api/account/profile/bob", validProfileBody),
		newRequest(http.MethodGet, "/api/account/contact-changes", ""),
		newRequest(http.MethodGet, "/api/account/contact-changes/complete?credential=c", ""),
		newRequest(http.MethodGet, "/api/session/login", ""),
		newRequest(http.MethodGet, "/api/session/logout", ""),
		newRequest(http.MethodPost, "/api/session", "{}"),
		newRequest(http.MethodPut, "/api/partners/bob/messages", validSendBody()),
		newRequest(http.MethodDelete, "/api/partners/bob/messages", ""),
		newRequest(http.MethodPost, "/api/stream?mark=mark-alice", ""),
	} {
		rec := fx.do(req)
		wantError(t, rec, http.StatusNotFound, "not_found")
	}
	if fx.send.callCount() != 0 || fx.secretCalls()+fx.contactCalls() != 0 || len(fx.login.calls) != 0 || len(fx.logout.calls) != 0 || len(fx.find.calls) != 0 ||
		len(fx.request.calls) != 0 || len(fx.check.calls) != 0 || len(fx.complete.calls) != 0 || len(fx.current.calls) != 0 || len(fx.profile.calls) != 0 {
		t.Error("経路に当たらない要求で、ユースケースを呼んだ")
	}
}

// そのほかの経路では、クライアントの配布物を返す。
func TestStaticFiles(t *testing.T) {
	fx := newFixture(t)
	rec := fx.do(newRequest(http.MethodGet, "/", ""))
	if rec.Code != http.StatusOK || rec.Body.String() != indexHTML {
		t.Errorf("配布物が返らない: %d %q", rec.Code, rec.Body.String())
	}
	if rec := fx.do(newRequest(http.MethodGet, "/missing.js", "")); rec.Code != http.StatusNotFound {
		t.Errorf("ない配布物への応答が違う: %d", rec.Code)
	}
}

// 配布物の、ディレクトリを指す要求に、ファイルの一覧を返さない。ない配布物と同じ応答にする。
func TestStaticFiles_NoDirectoryListing(t *testing.T) {
	fx := newFixture(t)
	const script = "console.log('テストの配布物')"
	if err := os.Mkdir(filepath.Join(fx.staticDir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fx.staticDir, "assets", "app.js"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	missing := fx.do(newRequest(http.MethodGet, "/missing.js", ""))
	for _, target := range []string{"/assets/", "/assets"} {
		rec := fx.do(newRequest(http.MethodGet, target, ""))
		if rec.Code != http.StatusNotFound || rec.Body.String() != missing.Body.String() {
			t.Errorf("%s への応答が、ない配布物への応答と違う: %d %q", target, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "app.js") {
			t.Errorf("%s への応答に、ファイルの名前が含まれている: %q", target, rec.Body.String())
		}
	}
	// ディレクトリの中のファイルと、index.html のあるディレクトリは、返す。
	if rec := fx.do(newRequest(http.MethodGet, "/assets/app.js", "")); rec.Code != http.StatusOK || rec.Body.String() != script {
		t.Errorf("ディレクトリの中の配布物が返らない: %d %q", rec.Code, rec.Body.String())
	}
	if rec := fx.do(newRequest(http.MethodGet, "/", "")); rec.Code != http.StatusOK || rec.Body.String() != indexHTML {
		t.Errorf("配布物が返らない: %d %q", rec.Code, rec.Body.String())
	}
}
