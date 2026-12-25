package httpapi

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
)

// WS-25: 別の名前の Host を宛てた要求を、配布物、操作、配信の接続の、すべてで拒否する(DNS rebinding)。
func TestHostCheck_RejectsOtherHosts(t *testing.T) {
	requests := map[string]func() *http.Request{
		"配布物":       func() *http.Request { return newRequest(http.MethodGet, "/", "") },
		"現在のログイン状態": func() *http.Request { return newRequest(http.MethodGet, "/api/session", "") },
		"ログイン": func() *http.Request {
			return newRequest(http.MethodPost, "/api/session/login", `{"contact":"a@example.com","secret":"s"}`)
		},
		"履歴の取得": func() *http.Request {
			return asAlice(newRequest(http.MethodGet, "/api/partners/bob/messages", ""))
		},
		"送信": func() *http.Request { return sendRequest(validSendBody()) },
		"プロフィールの編集": func() *http.Request {
			return asAlice(newRequest(http.MethodPost, "/api/account/profile", validProfileBody))
		},
		"配信の接続": func() *http.Request {
			r := newRequest(http.MethodGet, "/api/stream?mark=mark-alice", "")
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", "websocket")
			r.Header.Set("Sec-WebSocket-Version", "13")
			// 接続の要求に要る、16バイトの値。秘密では、ない。
			r.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString(make([]byte, 16)))
			return r
		},
	}
	for name, build := range requests {
		for _, host := range []string{"evil.example", "evil.example:8080", "localhost.evil.example", "127.0.0.1.evil.example:8080", ""} {
			t.Run(name+"/"+host, func(t *testing.T) {
				fx := newFixture(t)
				req := build()
				req.Host = host
				// DNS rebinding では、Origin も、同じ第三者のドメインになる。
				if host != "" {
					req.Header.Set("Origin", "http://"+host)
				}
				rec := fx.do(req)
				wantError(t, rec, http.StatusForbidden, "forbidden")
				if fx.send.callCount() != 0 || len(fx.history.calls) != 0 || len(fx.subscribe.calls) != 0 ||
					len(fx.current.calls) != 0 || len(fx.login.calls) != 0 || len(fx.profile.calls) != 0 {
					t.Error("拒否したのに、ユースケースを呼んだ")
				}
			})
		}
	}
}

// 受け付ける名前は、ポートの番号を含めずに、大文字と小文字を区別せずに、比べる。
func TestHostCheck_AcceptsAllowedHosts(t *testing.T) {
	for _, host := range []string{"localhost", "localhost:8080", "LOCALHOST:3000", "127.0.0.1", "127.0.0.1:49152"} {
		fx := newFixture(t)
		req := newRequest(http.MethodGet, "/api/session", "")
		req.Host = host
		if rec := fx.do(req); rec.Code != http.StatusOK {
			t.Errorf("Host %q が、拒否された: %d", host, rec.Code)
		}
	}
}

// WS-25: 別のオリジンからの送信を、拒否する。ユースケースを、呼ばない。
func TestCrossOrigin_SendIsRejected(t *testing.T) {
	tests := []struct {
		name   string
		header map[string]string
	}{
		{"Origin が、別のオリジン", map[string]string{"Origin": "http://evil.example"}},
		{"Origin が、別のポートではなく、別の名前", map[string]string{"Origin": "http://localhost.evil.example:8080"}},
		{"Sec-Fetch-Site が cross-site", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "http://evil.example"}},
		{"Sec-Fetch-Site が same-site(別のオリジン)", map[string]string{"Sec-Fetch-Site": "same-site"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			req := sendRequest(validSendBody())
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			rec := fx.do(req)
			wantError(t, rec, http.StatusForbidden, "forbidden")
			if fx.send.callCount() != 0 {
				t.Error("別のオリジンからの送信で、ユースケースを呼んだ")
			}
		})
	}
}

// 同じオリジンからの送信は、受け付ける。
func TestSameOrigin_SendIsAccepted(t *testing.T) {
	for _, header := range []map[string]string{
		{"Origin": "http://localhost:8080"},
		{"Sec-Fetch-Site": "same-origin", "Origin": "http://localhost:8080"},
		{}, // ブラウザでない端末(どちらの情報もない)
	} {
		fx := newFixture(t)
		req := sendRequest(validSendBody())
		for k, v := range header {
			req.Header.Set(k, v)
		}
		if rec := fx.do(req); rec.Code != http.StatusOK {
			t.Errorf("同じオリジンからの送信が、拒否された(%v): %d", header, rec.Code)
		}
	}
}

// WS-25: どの応答にも、別のオリジンからの利用を許可する応答(CORS の許可)を、付けない。
// 第三者のサイトのページは、履歴の取得の応答を、読めない。
func TestNoCORSHeaders(t *testing.T) {
	fx := newFixture(t)
	build := []func() *http.Request{
		func() *http.Request { return newRequest(http.MethodGet, "/", "") },
		func() *http.Request { return newRequest(http.MethodGet, "/api/session", "") },
		func() *http.Request {
			return newRequest(http.MethodPost, "/api/session/login", `{"contact":"a@example.com","secret":"s"}`)
		},
		func() *http.Request { return newRequest(http.MethodGet, "/api/partners/bob/messages", "") },
		func() *http.Request { return newRequest(http.MethodGet, "/api/partners/bob/messages?before=5", "") },
		func() *http.Request { return newRequest(http.MethodGet, "/api/conversations", "") },
		func() *http.Request { return newRequest(http.MethodGet, "/api/conversations?after=1_x", "") },
		func() *http.Request { return newRequest(http.MethodOptions, "/api/conversations", "") },
		func() *http.Request { return sendRequest(validSendBody()) },
		func() *http.Request { return newRequest(http.MethodOptions, "/api/partners/bob/messages", "") },
		func() *http.Request { return newRequest(http.MethodPost, "/api/account/profile", validProfileBody) },
		func() *http.Request { return newRequest(http.MethodOptions, "/api/account/profile", "") },
		func() *http.Request { return newRequest(http.MethodGet, "/api/unknown", "") },
	}
	for _, b := range build {
		req := b()
		req.Header.Set("Origin", "http://evil.example")
		req.Header.Set("Access-Control-Request-Method", "POST")
		rec := fx.do(req)
		for name := range rec.Header() {
			if strings.HasPrefix(strings.ToLower(name), "access-control-") {
				t.Errorf("%s %s: CORS の許可が、付いている: %s", req.Method, req.URL.Path, name)
			}
		}
	}
}

// WS-25: 状態を変える操作(送信)を、GET で受け付けない。GET の要求は、本体があっても、履歴の取得である。
func TestSend_NotAcceptedByGET(t *testing.T) {
	fx := newFixture(t)
	fx.do(asAlice(newRequest(http.MethodGet, "/api/partners/bob/messages", validSendBody())))
	if fx.send.callCount() != 0 {
		t.Error("GET の要求で、送信を呼んだ")
	}
	if len(fx.history.calls) != 1 {
		t.Error("GET の要求が、履歴の取得として扱われていない")
	}
}
