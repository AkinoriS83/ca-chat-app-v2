package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

const validCompleteBody = `{"credential":"application-credential","handle":"New_User","displayName":"新しい人","secret":"correct-secret"}`

func wantBody(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("状態コードが違う: %d %s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("応答の本体が違う:\n got %s\nwant %s", got, want)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control が違う: %q", cc)
	}
}

// 登録の申し込み、資格の確認、登録の完了: 要求の読み取りと、成功の応答({})。完了の応答に、Cookie がない(RL-02)。
func TestRegistration_PassesInputAndRespondsEmpty(t *testing.T) {
	fx := newFixture(t)

	rec := fx.do(newRequest(http.MethodPost, "/api/registrations", `{"contact":"Someone@Example.com"}`))
	wantBody(t, rec, `{}`)
	if want := (inport.RequestRegistrationInput{Source: testSource, Contact: "Someone@Example.com"}); len(fx.request.calls) != 1 || fx.request.calls[0] != want {
		t.Errorf("申し込みの入力が違う: %+v", fx.request.calls)
	}

	rec = fx.do(newRequest(http.MethodPost, "/api/registrations/check", `{"credential":"application-credential"}`))
	wantBody(t, rec, `{}`)
	if len(fx.check.calls) != 1 || fx.check.calls[0].Credential != "application-credential" {
		t.Errorf("資格の確認の入力が違う: %+v", fx.check.calls)
	}

	rec = fx.do(newRequest(http.MethodPost, "/api/registrations/complete", validCompleteBody))
	wantBody(t, rec, `{}`)
	want := inport.CompleteRegistrationInput{
		Source: testSource, Credential: "application-credential", Handle: "New_User", DisplayName: "新しい人", Secret: "correct-secret",
	}
	if len(fx.complete.calls) != 1 || fx.complete.calls[0] != want {
		t.Errorf("登録の完了の入力が違う: %+v", fx.complete.calls)
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("登録の完了の応答に、Cookie がある: %v", got)
	}
}

// ML-14: 表示言語は、文字列であれば、そのまま渡す。ない場合と、文字列でない場合は、空の文字列を渡し、拒否しない。
func TestRequestRegistration_Language(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "ja", body: `{"contact":"a@example.com","language":"ja"}`, want: "ja"},
		{name: "判定しない", body: `{"contact":"a@example.com","language":"JA-jp"}`, want: "JA-jp"},
		{name: "空", body: `{"contact":"a@example.com","language":""}`, want: ""},
		{name: "ない", body: `{"contact":"a@example.com"}`, want: ""},
		{name: "null", body: `{"contact":"a@example.com","language":null}`, want: ""},
		{name: "数値", body: `{"contact":"a@example.com","language":1}`, want: ""},
		{name: "真偽値", body: `{"contact":"a@example.com","language":true}`, want: ""},
		{name: "配列", body: `{"contact":"a@example.com","language":["ja"]}`, want: ""},
		{name: "オブジェクト", body: `{"contact":"a@example.com","language":{"code":"ja"}}`, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			rec := fx.do(newRequest(http.MethodPost, "/api/registrations", tt.body))
			wantBody(t, rec, `{}`)
			if len(fx.request.calls) != 1 || fx.request.calls[0].Language != tt.want {
				t.Errorf("表示言語が違う: %+v", fx.request.calls)
			}
		})
	}
}

// RL-05: 入力の検証の拒否は、正しくない項目の名前だけを、fields に含む。
func TestCompleteRegistration_InvalidFields(t *testing.T) {
	fx := newFixture(t)
	fx.complete.err = &inport.RejectedError{
		Reason: inport.ReasonInputInvalid,
		Fields: []inport.Field{inport.FieldHandle, inport.FieldDisplayName, inport.FieldSecret},
	}
	rec := fx.do(newRequest(http.MethodPost, "/api/registrations/complete", validCompleteBody))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("状態コードが違う: %d", rec.Code)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"error":"input_invalid","fields":["handle","displayName","secret"]}`; got != want {
		t.Errorf("応答の本体が違う: got %s, want %s", got, want)
	}
	// 入力の内容(秘密、資格)を、応答に含めない。
	for _, leak := range []string{"correct-secret", "application-credential", "New_User"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("応答に、入力の内容(%q)が含まれている", leak)
		}
	}

	fx.complete.err = &inport.RejectedError{Reason: inport.ReasonInputInvalid, Fields: []inport.Field{inport.FieldSecret}}
	rec = fx.do(newRequest(http.MethodPost, "/api/registrations/complete", validCompleteBody))
	if got, want := strings.TrimSpace(rec.Body.String()), `{"error":"input_invalid","fields":["secret"]}`; got != want {
		t.Errorf("応答の本体が違う: got %s, want %s", got, want)
	}
	// ほかの理由の拒否には、fields を、付けない。
	fx.complete.err = &inport.RejectedError{Reason: inport.ReasonHandleTaken, Fields: []inport.Field{inport.FieldHandle}}
	wantError(t, fx.do(newRequest(http.MethodPost, "/api/registrations/complete", validCompleteBody)), http.StatusConflict, "handle_taken")
}

// 加えた操作の、要求の形の誤り。ユースケースを、呼ばない。
func TestNewOperations_InvalidRequests(t *testing.T) {
	routes := map[string]string{
		"/api/registrations":                    `{"contact":"a@example.com"}`,
		"/api/registrations/check":              `{"credential":"c"}`,
		"/api/registrations/complete":           validCompleteBody,
		"/api/secret-resets":                    `{"contact":"a@example.com"}`,
		"/api/secret-resets/check":              `{"credential":"c"}`,
		"/api/secret-resets/complete":           validResetBody,
		"/api/account/secret":                   validChangeBody,
		"/api/account/contact-changes":          validContactChangeBody,
		"/api/account/contact-changes/complete": `{"credential":"c"}`,
		"/api/session/login":                    `{"contact":"a@example.com","secret":"s"}`,
		"/api/partner-lookup":                   `{"handle":"bob_02"}`,
	}
	for path, valid := range routes {
		fx := newFixture(t)
		for _, body := range []string{``, `{`, `[]`, `{}`, `null`, strings.Replace(valid, `:"`, `:1,"x":"`, 1)} {
			rec := fx.do(asAlice(newRequest(http.MethodPost, path, body)))
			wantError(t, rec, http.StatusBadRequest, "invalid_request")
		}
		// 8,192 バイトを超える本体は、読まない。
		rec := fx.do(asAlice(newRequest(http.MethodPost, path, `{"pad":"`+strings.Repeat("a", 8192)+`"}`)))
		wantError(t, rec, http.StatusRequestEntityTooLarge, "request_too_large")
		if len(fx.request.calls)+len(fx.check.calls)+len(fx.complete.calls)+len(fx.login.calls)+len(fx.find.calls)+fx.secretCalls()+fx.contactCalls() != 0 {
			t.Errorf("%s: 形の正しくない要求で、ユースケースを呼んだ", path)
		}
	}
}

// 登録の完了の、最も大きい入力は、JSON の、どの表記でも、8,192 バイトに収まる。
func TestCompleteRegistration_LongestEncodingFits(t *testing.T) {
	fx := newFixture(t)
	// 1文字を、6バイトの表記(\uXXXX)で書く。サロゲートの組になる文字は、12バイトになる。
	escaped := func(n int) string { return strings.Repeat(`\ud83d\ude00`, n) }
	body := `{"credential":"` + strings.Repeat("c", 43) + `","handle":"` + strings.Repeat(`\u0061`, 20) +
		`","displayName":"` + escaped(30) + `","secret":"` + strings.Repeat(`\u0061`, 128) + `"}`
	if len(body) > maxFormBodyBytes {
		t.Fatalf("テストの本体が、上限を超えている: %d", len(body))
	}
	rec := fx.do(newRequest(http.MethodPost, "/api/registrations/complete", body))
	wantBody(t, rec, `{}`)
	if got := fx.complete.calls[0]; got.Handle != strings.Repeat("a", 20) || got.Secret != strings.Repeat("a", 128) {
		t.Errorf("入力が違う: %+v", got)
	}
}

var loginOut = inport.LoginOutput{
	Credential: "new-session-credential",
	ExpiresAt:  time.Date(2026, 12, 28, 13, 5, 6, 0, time.FixedZone("JST", 9*60*60)),
	Session: inport.SessionOutput{
		SessionMark: "mark-new",
		Me: inport.ProfileOutput{ID: "0123abcd", Handle: "alice_01", DisplayName: "アリス",
			UpdatedAt: time.Date(2026, 12, 25, 13, 5, 6, 120_000_000, time.FixedZone("JST", 9*60*60))},
	},
}

// RL-13、RL-17、RL-26、RL-30: ログインの成功。資格は、Cookie にだけ入れ、応答の本体に、含めない。Cookie の属性。
func TestLogin_SetsCookie(t *testing.T) {
	fx := newFixture(t)
	fx.login.out = loginOut
	req := newRequest(http.MethodPost, "/api/session/login", `{"contact":"Alice@Example.com","secret":"correct-secret"}`)
	// 要求に付いていた資格(同じブラウザの、前のログイン状態)は、PriorCredential として渡す。
	req.AddCookie(&http.Cookie{Name: "chat_session", Value: "prior-credential"})
	rec := fx.do(req)
	wantBody(t, rec, `{"session":{"mark":"mark-new","me":{"id":"0123abcd","handle":"alice_01","displayName":"アリス","updatedAt":"2026-12-25T04:05:06.120Z"}}}`)
	if strings.Contains(rec.Body.String(), "new-session-credential") {
		t.Error("応答の本体に、資格が含まれている")
	}
	want := inport.LoginInput{Source: testSource, Contact: "Alice@Example.com", Secret: "correct-secret", PriorCredential: "prior-credential"}
	if len(fx.login.calls) != 1 || fx.login.calls[0] != want {
		t.Errorf("入力が違う: %+v", fx.login.calls)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("Cookie の数が違う: %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != "chat_session" || c.Value != "new-session-credential" || c.Path != "/" {
		t.Errorf("Cookie が違う: %+v", c)
	}
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("HttpOnly、または、SameSite=Strict が、付いていない: %+v", c)
	}
	if c.Domain != "" || c.Secure {
		t.Errorf("Domain、または、Secure が、付いている: %+v", c)
	}
	// 期限は、ログイン状態の有効期限である。ブラウザを閉じても、残る。
	if !c.Expires.Equal(loginOut.ExpiresAt) {
		t.Errorf("Cookie の期限が違う: %v", c.Expires)
	}
	if raw := rec.Header().Get("Set-Cookie"); !strings.Contains(raw, "Expires=Mon, 28 Dec 2026 04:05:06 GMT") || !strings.Contains(raw, "SameSite=Strict") {
		t.Errorf("Set-Cookie の表記が違う: %q", raw)
	}
}

// RL-15: ログインの失敗は、Cookie を置かない。Cookie がない要求では、PriorCredential は、空である。
func TestLogin_FailureSetsNoCookie(t *testing.T) {
	for reason, want := range map[inport.Reason][2]any{
		inport.ReasonLoginFailed: {http.StatusUnauthorized, "login_failed"},
		inport.ReasonRateLimited: {http.StatusTooManyRequests, "rate_limited"},
	} {
		fx := newFixture(t)
		fx.login.err = &inport.RejectedError{Reason: reason}
		rec := fx.do(newRequest(http.MethodPost, "/api/session/login", `{"contact":"a@example.com","secret":"wrong-secret"}`))
		wantError(t, rec, want[0].(int), want[1].(string))
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("失敗の応答に、Cookie がある: %v", got)
		}
		if fx.login.calls[0].PriorCredential != "" {
			t.Errorf("Cookie がないのに、資格を渡した: %+v", fx.login.calls[0])
		}
	}
}

// RL-19: ログアウトの成功で、Cookie を破棄させる。失敗と、拒否では、破棄させない(RL-38)。
func TestLogout_ExpiresCookie(t *testing.T) {
	fx := newFixture(t)
	rec := fx.do(asAlice(newRequest(http.MethodPost, "/api/session/logout", `{}`)))
	wantBody(t, rec, `{}`)
	if len(fx.logout.calls) != 1 || fx.logout.calls[0].Caller != aliceCaller {
		t.Errorf("入力が違う: %+v", fx.logout.calls)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "chat_session" || cookies[0].Value != "" || cookies[0].MaxAge >= 0 || cookies[0].Path != "/" {
		t.Errorf("Cookie を、破棄させていない: %+v", cookies)
	}

	// 本体のない要求も、受け付ける。
	if rec := fx.do(asAlice(newRequest(http.MethodPost, "/api/session/logout", ""))); rec.Code != http.StatusOK {
		t.Errorf("本体のないログアウトが、拒否された: %d", rec.Code)
	}

	for _, err := range []error{&inport.RejectedError{Reason: inport.ReasonSessionInvalid}, errors.New("障害")} {
		fx := newFixture(t)
		fx.logout.err = err
		rec := fx.do(asAlice(newRequest(http.MethodPost, "/api/session/logout", `{}`)))
		if rec.Code == http.StatusOK {
			t.Fatal("失敗が、成功として返った")
		}
		if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("ログアウトできなかったのに、Cookie を破棄させた: %v", got)
		}
	}
}

// 現在のログイン状態。ない場合は、拒否とせず、null を返す。見分ける値を、求めず、渡さない。
func TestCurrentSession(t *testing.T) {
	fx := newFixture(t)
	rec := fx.do(newRequest(http.MethodGet, "/api/session", ""))
	wantBody(t, rec, `{"session":null}`)
	if len(fx.current.calls) != 1 || fx.current.calls[0].Credential != "" {
		t.Errorf("入力が違う: %+v", fx.current.calls)
	}

	fx.current.loggedIn = true
	fx.current.out = loginOut.Session
	rec = fx.do(asAlice(newRequest(http.MethodGet, "/api/session", "")))
	wantBody(t, rec, `{"session":{"mark":"mark-new","me":{"id":"0123abcd","handle":"alice_01","displayName":"アリス","updatedAt":"2026-12-25T04:05:06.120Z"}}}`)
	if fx.current.calls[1] != (inport.CurrentSessionInput{Credential: "cred-alice"}) {
		t.Errorf("入力が違う: %+v", fx.current.calls[1])
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("Cookie を、変えた: %v", got)
	}
}

// RL-20、RL-22、RL-28: 相手の特定。居ない場合と、形式が正しくない場合の応答は、同じである(ユースケースが、同じ理由を返す)。
func TestFindPartner(t *testing.T) {
	fx := newFixture(t)
	// 一度も変更していない利用者の、更新の日時も、桁を省かない(ADR-0030)。
	fx.find.out = inport.ProfileOutput{ID: "89abcdef", Handle: "bob_02", DisplayName: "<b>ボブ</b>", UpdatedAt: time.UnixMilli(0)}
	rec := fx.do(asAlice(newRequest(http.MethodPost, "/api/partner-lookup", `{"handle":"BOB_02"}`)))
	// 表示名は、入力された通りの文字として返す。JSON の変換が、「<」「>」を、表記に直す。
	wantBody(t, rec, `{"partner":{"id":"89abcdef","handle":"bob_02","displayName":"\u003cb\u003eボブ\u003c/b\u003e","updatedAt":"1970-01-01T00:00:00.000Z"}}`)
	if want := (inport.FindPartnerInput{Caller: aliceCaller, Handle: "BOB_02"}); len(fx.find.calls) != 1 || fx.find.calls[0] != want {
		t.Errorf("入力が違う: %+v", fx.find.calls)
	}

	fx.find.err = &inport.RejectedError{Reason: inport.ReasonPartnerNotFound}
	notFound := fx.do(asAlice(newRequest(http.MethodPost, "/api/partner-lookup", `{"handle":"nobody_99"}`)))
	badFormat := fx.do(asAlice(newRequest(http.MethodPost, "/api/partner-lookup", `{"handle":"bad-format!"}`)))
	wantError(t, notFound, http.StatusNotFound, "partner_not_found")
	if notFound.Code != badFormat.Code || notFound.Body.String() != badFormat.Body.String() {
		t.Errorf("居ない場合と、形式が正しくない場合で、応答が違う: %s / %s", notFound.Body.String(), badFormat.Body.String())
	}
	fx.find.err = &inport.RejectedError{Reason: inport.ReasonPartnerIsSelf}
	wantError(t, fx.do(asAlice(newRequest(http.MethodPost, "/api/partner-lookup", `{"handle":"alice_01"}`))), http.StatusUnprocessableEntity, "partner_is_self")
}

// 送信元は、接続の相手のアドレスから、ポートの番号を除いたものである。ヘッダーが伝えるアドレスは、使わない(ADR-0015)。
func TestSource_IsPeerAddressWithoutPort(t *testing.T) {
	tests := map[string]string{
		"198.51.100.7:54321":  "198.51.100.7",
		"[2001:db8::1]:54321": "2001:db8::1",
		"[::1]:8080":          "::1",
	}
	for remote, want := range tests {
		fx := newFixture(t)
		req := newRequest(http.MethodPost, "/api/registrations", `{"contact":"a@example.com"}`)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", "203.0.113.99")
		req.Header.Set("Forwarded", "for=203.0.113.99")
		req.Header.Set("X-Real-IP", "203.0.113.99")
		fx.do(req)
		if len(fx.request.calls) != 1 || fx.request.calls[0].Source != want {
			t.Errorf("接続の相手 %q の送信元が違う: %+v", remote, fx.request.calls)
		}
	}
}

// RL-30: 加えた POST の経路は、すべて、別のオリジンからの要求を拒否する。ユースケースを、呼ばない。
func TestCrossOrigin_NewOperationsAreRejected(t *testing.T) {
	routes := map[string]string{
		"/api/registrations":                    `{"contact":"a@example.com"}`,
		"/api/registrations/check":              `{"credential":"c"}`,
		"/api/registrations/complete":           validCompleteBody,
		"/api/secret-resets":                    `{"contact":"a@example.com"}`,
		"/api/secret-resets/check":              `{"credential":"c"}`,
		"/api/secret-resets/complete":           validResetBody,
		"/api/account/secret":                   validChangeBody,
		"/api/account/contact-changes":          validContactChangeBody,
		"/api/account/contact-changes/complete": `{"credential":"c"}`,
		"/api/session/login":                    `{"contact":"a@example.com","secret":"s"}`,
		"/api/account/profile":                  validProfileBody,
		"/api/session/logout":                   `{}`,
		"/api/partner-lookup":                   `{"handle":"bob_02"}`,
	}
	headers := []map[string]string{
		{"Origin": "http://evil.example"},
		{"Sec-Fetch-Site": "cross-site", "Origin": "http://evil.example"},
		{"Sec-Fetch-Site": "same-site"},
	}
	for path, body := range routes {
		for _, header := range headers {
			fx := newFixture(t)
			req := asAlice(newRequest(http.MethodPost, path, body))
			for k, v := range header {
				req.Header.Set(k, v)
			}
			wantError(t, fx.do(req), http.StatusForbidden, "forbidden")
			if len(fx.request.calls)+len(fx.check.calls)+len(fx.complete.calls)+len(fx.login.calls)+len(fx.logout.calls)+len(fx.find.calls)+len(fx.profile.calls)+fx.secretCalls()+fx.contactCalls() != 0 {
				t.Errorf("%s(%v): 別のオリジンからの要求で、ユースケースを呼んだ", path, header)
			}
		}
		// 同じオリジンからの要求は、受け付ける。
		fx := newFixture(t)
		req := asAlice(newRequest(http.MethodPost, path, body))
		req.Header.Set("Origin", "http://localhost:8080")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if rec := fx.do(req); rec.Code != http.StatusOK {
			t.Errorf("%s: 同じオリジンからの要求が、拒否された: %d", path, rec.Code)
		}
	}
}

// 配信の接続の要求から、Cookie の資格と、問い合わせの引数の、見分ける値を取り出す。
func TestStream_PassesCookieAndMark(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)
	conn, resp, err := websocket.Dial(ctx, startServer(t, fx)+"/api/stream?mark=mark-alice", &websocket.DialOptions{
		HTTPHeader: http.Header{"Cookie": []string{"chat_session=cred-alice"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	defer func() { _ = conn.CloseNow() }()
	fx.subscribe.waitSink(t, 0)
	want := inport.SubscribeInput{Caller: inport.Caller{Source: "127.0.0.1", Credential: "cred-alice", SessionMark: "mark-alice"}}
	if got := fx.subscribe.calls[0]; got != want {
		t.Errorf("入力が違う: %+v", got)
	}
}

// RL-18: 知らせを受けると、待ち行列に残るメッセージを書かずに、知らせを書き込み、接続を閉じて、登録を解除する。
func TestStream_NoticeIsWrittenAndConnectionClosed(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)
	conn := dial(t, ctx, startServer(t, fx)+"/api/stream?mark=mark-bob")
	sink := fx.subscribe.waitSink(t, 0)

	// 1件目が届いた後に、知らせる。
	sink.Deliver(inport.MessageOutput{PartnerID: "alice", Position: 1, SenderID: "alice", Body: "知らせの前"})
	if _, data, err := conn.Read(ctx); err != nil || !strings.Contains(string(data), "知らせの前") {
		t.Fatalf("知らせの前のメッセージが、届かない: %s %v", data, err)
	}
	sink.Notify(inport.NoticeSessionInvalidated)
	sink.Notify(inport.NoticeSessionInvalidated) // 2度目は、何もしない
	// 知らせの後のメッセージは、書かない。
	sink.Deliver(inport.MessageOutput{PartnerID: "alice", Position: 2, SenderID: "alice", Body: "知らせの後"})
	sink.DeliverPresence(inport.PresenceOutput{UserID: "alice", Online: true, Seq: 1}) // PS-14
	sink.DeliverProfile(inport.ProfileOutput{ID: "alice"})                             // PF-15

	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("知らせが、届かない: %v", err)
	}
	if got := strings.TrimSpace(string(data)); got != `{"type":"session_invalidated"}` {
		t.Errorf("知らせの形が違う: %s", got)
	}
	if _, data, err := conn.Read(ctx); err == nil {
		t.Errorf("知らせの後に、データが届いた: %s", data)
	}
	fx.subscribe.waitCancelled(t)
}

// RL-18: 待ち行列に、メッセージが残っていても、知らせを、先に書く。残りは、書かない。
func TestStreamSink_NoticeStopsDelivery(t *testing.T) {
	sink := newStreamSink()
	sink.Deliver(inport.MessageOutput{Position: 1})
	sink.Notify(inport.Notice(999)) // 知らない知らせは、読み飛ばす
	select {
	case <-sink.invalidated:
		t.Fatal("知らない知らせで、無効になった")
	default:
	}
	sink.Notify(inport.NoticeSessionInvalidated)
	select {
	case <-sink.invalidated:
	default:
		t.Fatal("知らせが、記録されていない")
	}
	sink.Deliver(inport.MessageOutput{Position: 2})
	sink.DeliverPresence(inport.PresenceOutput{UserID: "alice"})
	sink.DeliverProfile(inport.ProfileOutput{ID: "alice"})
	if len(sink.queue) != 1 {
		t.Errorf("知らせの後に届いたものを、待ち行列に入れた: %d", len(sink.queue))
	}
}
