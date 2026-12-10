package main

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/coder/websocket"
)

// ハンドラーから保管までを通すテスト。組み立ての関数で、実際の部品を組み立て、HTTP と WebSocket の要求を送る。
// 保管先は、インメモリであり、テストごとに、新しく作る(WS-37)。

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

type app struct {
	t       *testing.T
	url     string
	logs    *syncBuffer
	cleanup func(context.Context) error
}

const indexHTML = "<!doctype html><title>テストの配布物</title>"

func startApp(t *testing.T) *app {
	t.Helper()
	static := t.TempDir()
	if err := os.WriteFile(filepath.Join(static, "index.html"), []byte(indexHTML), 0o600); err != nil {
		t.Fatal(err)
	}
	logs := &syncBuffer{}
	handler, cleanup, err := build(context.Background(), options{
		db: ":memory:", static: static, allowedHosts: []string{"localhost", "127.0.0.1"},
	}, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	a := &app{t: t, url: srv.URL, logs: logs, cleanup: cleanup}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = cleanup(ctx)
		srv.Close()
	})
	return a
}

type message struct {
	PartnerID string `json:"partnerId"`
	Position  int64  `json:"position"`
	SenderID  string `json:"senderId"`
	Body      string `json:"body"`
	SentAt    string `json:"sentAt"`
	SendID    string `json:"sendId"`
}

type response struct {
	status int
	body   string
}

func (r response) errorCode(t *testing.T) string {
	t.Helper()
	var v struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(r.body), &v); err != nil {
		t.Fatalf("応答を読めない: %s", r.body)
	}
	return v.Error
}

func (a *app) request(method, path, user string, body []byte) response {
	a.t.Helper()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, a.url+path, r)
	if err != nil {
		a.t.Fatal(err)
	}
	if user != "" {
		req.Header.Set("X-Provisional-User", user)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	return response{status: resp.StatusCode, body: string(data)}
}

func sendBody(t *testing.T, sendID, body string) []byte {
	t.Helper()
	data, err := json.Marshal(map[string]string{"sendId": sendID, "body": body})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (a *app) sendRaw(user, partner string, body []byte) response {
	a.t.Helper()
	return a.request(http.MethodPost, "/api/partners/"+partner+"/messages", user, body)
}

// send は、送信して、完了したメッセージを返す。
func (a *app) send(user, partner, sendID, body string) message {
	a.t.Helper()
	resp := a.sendRaw(user, partner, sendBody(a.t, sendID, body))
	if resp.status != http.StatusOK {
		a.t.Fatalf("送信が、完了しなかった: %d %s", resp.status, resp.body)
	}
	var v struct {
		Message message `json:"message"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil {
		a.t.Fatal(err)
	}
	return v.Message
}

// history は、履歴を取得する。
func (a *app) history(user, partner string) []message {
	a.t.Helper()
	resp := a.request(http.MethodGet, "/api/partners/"+partner+"/messages", user, nil)
	if resp.status != http.StatusOK {
		a.t.Fatalf("履歴を、取得できなかった: %d %s", resp.status, resp.body)
	}
	var v struct {
		Messages []message `json:"messages"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil {
		a.t.Fatal(err)
	}
	return v.Messages
}

func (a *app) wsURL(query string) string {
	return "ws" + strings.TrimPrefix(a.url, "http") + "/api/stream" + query
}

// stream は、配信の接続を開く。
func (a *app) stream(user string) *websocket.Conn {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, a.wsURL("?user="+user), nil)
	if err != nil {
		a.t.Fatalf("配信の接続を、開けなかった: %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	a.t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

// next は、配信の接続に、次に届いたメッセージを返す。
func next(t *testing.T, conn *websocket.Conn) message {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("配信が、届かなかった: %v", err)
	}
	var frame struct {
		Type    string  `json:"type"`
		Message message `json:"message"`
	}
	if err := json.Unmarshal(data, &frame); err != nil || frame.Type != "message" {
		t.Fatalf("配信の形が違う: %s", data)
	}
	return frame.Message
}

const (
	id1 = "11111111-1111-4111-8111-111111111111"
	id2 = "22222222-2222-4222-8222-222222222222"
	id3 = "33333333-3333-4333-8333-333333333333"
	id4 = "44444444-4444-4444-8444-444444444444"
)

// WS-01、WS-05: 送信の完了の応答の後、メッセージは、履歴に含まれる。相手から見た履歴にも、含まれる。
func TestSendThenHistory(t *testing.T) {
	a := startApp(t)

	if got := a.history("alice", "bob"); len(got) != 0 {
		t.Fatalf("送信の前に、履歴がある: %+v", got)
	}

	sent := a.send("alice", "bob", id1, "こんにちは\r\nボブ")
	if sent.PartnerID != "bob" || sent.SenderID != "alice" || sent.Position != 1 || sent.SendID != id1 || sent.Body != "こんにちは\nボブ" {
		t.Errorf("完了したメッセージが違う: %+v", sent)
	}
	if _, err := time.Parse("2006-01-02T15:04:05.000Z", sent.SentAt); err != nil {
		t.Errorf("送信の日時の形が違う: %q", sent.SentAt)
	}
	reply := a.send("bob", "alice", id2, "やあ")

	alice := a.history("alice", "bob")
	if len(alice) != 2 || alice[0] != sent || alice[1].Body != "やあ" || alice[1].SenderID != "bob" || alice[1].SendID != "" {
		t.Errorf("アリスから見た履歴が違う: %+v", alice)
	}
	bob := a.history("bob", "alice")
	if len(bob) != 2 || bob[1] != reply || bob[0].PartnerID != "alice" || bob[0].Body != "こんにちは\nボブ" || bob[0].SendID != "" {
		t.Errorf("ボブから見た履歴が違う: %+v", bob)
	}
	// 2人の端末で、順序と、送信の日時が、同じである(WS-12)。
	for i := range alice {
		if alice[i].Position != bob[i].Position || alice[i].SentAt != bob[i].SentAt || alice[i].Body != bob[i].Body {
			t.Errorf("%d件目が、2人の間で違う: %+v / %+v", i+1, alice[i], bob[i])
		}
	}
}

// WS-02、WS-03、WS-31: 配信の接続に、メッセージが届く。送信者の、ほかの端末にも届く。キャロルの接続には、届かない。
func TestDelivery(t *testing.T) {
	a := startApp(t)
	bob := a.stream("bob")
	aliceOther := a.stream("alice")
	carol := a.stream("carol")

	sent := a.send("alice", "bob", id1, "アリスからボブへ")

	if got := next(t, bob); got.PartnerID != "alice" || got.SenderID != "alice" || got.Body != "アリスからボブへ" ||
		got.Position != sent.Position || got.SentAt != sent.SentAt || got.SendID != "" {
		t.Errorf("ボブに届いたメッセージが違う: %+v", got)
	}
	// 送信者の、ほかの端末には、送信の識別子を含めて届く。
	if got := next(t, aliceOther); got != sent {
		t.Errorf("アリスの、ほかの端末に届いたメッセージが違う: got %+v, want %+v", got, sent)
	}

	// 「届かない」ことは、時間を待たずに確かめる。届かないはずのメッセージの後に、届くはずのメッセージを送り、
	// 最初に届くものが、後者であることを確かめる。
	a.send("alice", "carol", id2, "アリスからキャロルへ")
	if got := next(t, carol); got.Body != "アリスからキャロルへ" || got.PartnerID != "alice" {
		t.Errorf("キャロルの接続に、アリスとボブの会話のメッセージが届いた: %+v", got)
	}
}

// WS-31: 配信の接続を閉じた後(利用者を選び直した後)は、前の利用者に宛てたメッセージは、その端末に届かない。
func TestDelivery_AfterReselect(t *testing.T) {
	a := startApp(t)
	// 端末は、ボブを選んで、接続を開き、キャロルに選び直す(接続を閉じて、キャロルとして、開き直す)。
	asBob := a.stream("bob")
	_ = asBob.Close(websocket.StatusNormalClosure, "")
	asCarol := a.stream("carol")

	a.send("alice", "bob", id1, "ボブに宛てたメッセージ")
	a.send("alice", "carol", id2, "キャロルに宛てたメッセージ")
	if got := next(t, asCarol); got.Body != "キャロルに宛てたメッセージ" {
		t.Errorf("選び直した後に、前の利用者に宛てたメッセージが届いた: %+v", got)
	}
}

// WS-11: 同じ送信を、複数回受けても、保管するメッセージは1つであり、それぞれに、完了を返す。配信は、1回である。
func TestSameSend(t *testing.T) {
	a := startApp(t)
	bob := a.stream("bob")

	first := a.send("alice", "bob", id1, "最初の本文")
	for _, retry := range []struct{ partner, body string }{
		{"bob", "最初の本文"}, {"bob", "別の本文"}, {"carol", "別の相手"}, {"dave", "存在しない相手"}, {"bob", ""},
	} {
		if got := a.send("alice", retry.partner, id1, retry.body); got != first {
			t.Errorf("同じ送信に、最初に保管したメッセージが返っていない: %+v", got)
		}
	}
	a.send("alice", "bob", id2, "次の送信")

	if got := a.history("alice", "bob"); len(got) != 2 || got[0] != first || got[1].Body != "次の送信" {
		t.Errorf("履歴が違う: %+v", got)
	}
	if got := a.history("alice", "carol"); len(got) != 0 {
		t.Errorf("保管しなかった送信が、別の会話に入った: %+v", got)
	}
	// ボブには、送り直しの分は、配信されない。
	if got := next(t, bob); got.Body != "最初の本文" {
		t.Errorf("1件目の配信が違う: %+v", got)
	}
	if got := next(t, bob); got.Body != "次の送信" {
		t.Errorf("送り直しが、配信された: %+v", got)
	}
}

// WS-07、WS-08、WS-09、WS-17: 拒否の応答。拒否した送信は、保管されず、届かない。会話は、成立しない。
func TestRejections(t *testing.T) {
	a := startApp(t)
	bob := a.stream("bob")

	tests := []struct {
		name    string
		partner string
		body    []byte
		status  int
		code    string
	}{
		{"空の本文", "bob", sendBody(t, id1, ""), 422, "body_empty"},
		{"全角の空白だけ", "bob", sendBody(t, id1, "\u3000\u3000"), 422, "body_empty"},
		{"4,001文字", "bob", sendBody(t, id1, strings.Repeat("あ", 4001)), 422, "body_too_long"},
		{"制御文字", "bob", sendBody(t, id1, "a\x00b"), 422, "body_invalid_char"},
		{"UTF-8 として正しくない並び", "bob", []byte(`{"sendId":"` + id1 + `","body":"a` + "\xff" + `b"}`), 422, "body_invalid_char"},
		{"対にならないサロゲートの表記", "bob", []byte(`{"sendId":"` + id1 + `","body":"a\` + `ud800b"}`), 422, "body_invalid_char"},
		{"存在しない相手", "dave", sendBody(t, id1, "a"), 404, "partner_not_found"},
		{"自分自身", "alice", sendBody(t, id1, "a"), 422, "partner_is_self"},
		{"送信の識別子の形式", "bob", sendBody(t, "x", "a"), 400, "invalid_request"},
	}
	for _, tt := range tests {
		resp := a.sendRaw("alice", tt.partner, tt.body)
		if resp.status != tt.status || resp.errorCode(t) != tt.code {
			t.Errorf("%s: 応答が違う: %d %s", tt.name, resp.status, resp.body)
		}
	}

	// WS-17: 会話を開く操作への応答は、送信への応答と同じである。
	for partner, want := range map[string]response{
		"dave":  a.sendRaw("alice", "dave", sendBody(t, id2, "a")),
		"alice": a.sendRaw("alice", "alice", sendBody(t, id2, "a")),
	} {
		got := a.request(http.MethodGet, "/api/partners/"+partner+"/messages", "alice", nil)
		if got != want {
			t.Errorf("相手 %q: 会話を開く操作と、送信で、応答が違う: %+v / %+v", partner, got, want)
		}
	}

	// 境界の値は、受け付ける。拒否した識別子は、新しい要求として検証される。
	a.send("alice", "bob", id1, "a")
	a.send("alice", "bob", id3, strings.Repeat("あ", 4000))
	a.send("alice", "bob", id4, strings.Repeat("a\r\n", 2000))

	got := a.history("alice", "bob")
	if len(got) != 3 || got[0].Body != "a" || got[2].Body != strings.Repeat("a\n", 2000) {
		t.Errorf("拒否した送信が、保管された。または、受け付けるはずの送信が、保管されていない: %d件", len(got))
	}
	if first := next(t, bob); first.Body != "a" {
		t.Errorf("拒否した送信が、届いた: %+v", first)
	}
}

// WS-21: 仮の身元がない操作と、固定ユーザーでない身元を示した操作を、拒否する。利用者の一覧は、拒否しない。
func TestIdentity(t *testing.T) {
	a := startApp(t)
	for _, user := range []string{"", "mallory", "ALICE", "alice2"} {
		if resp := a.sendRaw(user, "bob", sendBody(t, id1, "a")); resp.status != 401 || resp.errorCode(t) != "identity_invalid" {
			t.Errorf("身元 %q の送信が、拒否されていない: %d %s", user, resp.status, resp.body)
		}
		if resp := a.request(http.MethodGet, "/api/partners/bob/messages", user, nil); resp.status != 401 || resp.errorCode(t) != "identity_invalid" {
			t.Errorf("身元 %q の履歴の取得が、拒否されていない: %d %s", user, resp.status, resp.body)
		}
	}
	for _, query := range []string{"", "?user=", "?user=mallory"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		conn, resp, err := websocket.Dial(ctx, a.wsURL(query), nil)
		cancel()
		if err == nil {
			_ = conn.CloseNow()
			t.Errorf("身元 %q の配信の接続が、受け付けられた", query)
			continue
		}
		if resp == nil || resp.StatusCode != 401 {
			t.Errorf("身元 %q の配信の接続への応答が違う: %v", query, resp)
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
	}
	if got := a.history("alice", "bob"); len(got) != 0 {
		t.Errorf("拒否した送信が、保管された: %+v", got)
	}

	resp := a.request(http.MethodGet, "/api/users", "", nil)
	want := `{"users":[{"id":"alice","displayName":"アリス"},{"id":"bob","displayName":"ボブ"},{"id":"carol","displayName":"キャロル"}]}`
	if resp.status != 200 || strings.TrimSpace(resp.body) != want {
		t.Errorf("利用者の一覧が違う: %d %s", resp.status, resp.body)
	}
}

// WS-24: 問い合わせとして解釈されうる文字列の本文が、そのまま返る。相手と、送信の識別子に入れても、解釈されない。
func TestSQLLikeValues(t *testing.T) {
	a := startApp(t)
	const evil = `'; DROP TABLE messages; -- " OR 1=1`
	a.send("alice", "bob", id1, "先にあるメッセージ")
	sent := a.send("alice", "bob", id2, evil)
	if sent.Body != evil {
		t.Errorf("本文が、入力された通りに返っていない: %q", sent.Body)
	}
	if resp := a.sendRaw("alice", "bob'%20OR%20'1'='1", sendBody(t, id3, "a")); resp.status != 404 {
		t.Errorf("相手に入れた文字列への応答が違う: %d %s", resp.status, resp.body)
	}
	if resp := a.sendRaw("alice", "bob", sendBody(t, "' OR '1'='1", "a")); resp.status != 400 {
		t.Errorf("送信の識別子に入れた文字列への応答が違う: %d %s", resp.status, resp.body)
	}
	got := a.history("bob", "alice")
	if len(got) != 2 || got[0].Body != "先にあるメッセージ" || got[1].Body != evil {
		t.Errorf("履歴が違う: %+v", got)
	}
}

// WS-30: キャロルが、どの相手を指定して、どの操作を行っても、結果は、キャロルを一方とする会話に限られる。
func TestCarolCannotReachOthersConversation(t *testing.T) {
	a := startApp(t)
	a.send("alice", "bob", id1, "アリスとボブの会話")

	for _, partner := range []string{"alice", "bob"} {
		if got := a.history("carol", partner); len(got) != 0 {
			t.Errorf("キャロルの履歴に、アリスとボブの会話のメッセージが含まれた(相手 %s): %+v", partner, got)
		}
	}
	a.send("carol", "alice", id2, "キャロルからアリスへ")
	a.send("carol", "bob", id3, "キャロルからボブへ")

	if got := a.history("alice", "bob"); len(got) != 1 || got[0].Body != "アリスとボブの会話" {
		t.Errorf("キャロルの送信が、アリスとボブの会話に入った: %+v", got)
	}
	if got := a.history("bob", "alice"); len(got) != 1 {
		t.Errorf("キャロルの送信が、アリスとボブの会話に入った: %+v", got)
	}
	if got := a.history("carol", "alice"); len(got) != 1 || got[0].Body != "キャロルからアリスへ" || got[0].Position != 1 {
		t.Errorf("キャロルとアリスの会話が違う: %+v", got)
	}
	if got := a.history("bob", "carol"); len(got) != 1 || got[0].Body != "キャロルからボブへ" {
		t.Errorf("キャロルとボブの会話が違う: %+v", got)
	}
}

// WS-33: 成功、拒否、処理の失敗の、それぞれで、ログに、本文が現れない。
func TestLogsDoNotContainBody(t *testing.T) {
	a := startApp(t)
	const secret = "ログに書いてはならない本文"

	// 成功。配信も行う。
	bob := a.stream("bob")
	a.send("alice", "bob", id1, secret)
	next(t, bob)
	a.history("alice", "bob")

	// 拒否。
	for _, body := range []string{secret + "\x00", secret + strings.Repeat("あ", 4001)} {
		if resp := a.sendRaw("alice", "bob", sendBody(t, id2, body)); resp.status != 422 {
			t.Fatalf("拒否されなかった: %d", resp.status)
		}
	}
	if resp := a.sendRaw("alice", "dave", sendBody(t, id2, secret)); resp.status != 404 {
		t.Fatalf("拒否されなかった: %d", resp.status)
	}
	if resp := a.sendRaw("alice", "bob", []byte(`{"sendId":1,"body":"`+secret+`"}`)); resp.status != 400 {
		t.Fatalf("拒否されなかった: %d", resp.status)
	}

	// 処理の失敗。保管先を閉じて、保管を失敗させる。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	resp := a.sendRaw("alice", "bob", sendBody(t, id3, secret))
	if resp.status != 500 || resp.errorCode(t) != "internal" {
		t.Fatalf("処理の失敗の応答が違う: %d %s", resp.status, resp.body)
	}
	if strings.TrimSpace(resp.body) != `{"error":"internal"}` {
		t.Errorf("処理の失敗の応答に、符号のほかが含まれている: %s", resp.body)
	}
	if resp := a.request(http.MethodGet, "/api/partners/bob/messages", "alice", nil); resp.status != 500 {
		t.Fatalf("処理の失敗の応答が違う: %d %s", resp.status, resp.body)
	}

	logs := a.logs.String()
	if !strings.Contains(logs, "処理に失敗した") || !strings.Contains(logs, "route=send_message") {
		t.Errorf("処理の失敗が、ログに記録されていない: %s", logs)
	}
	if strings.Contains(logs, secret) {
		t.Errorf("ログに、本文が現れた: %s", logs)
	}
}

// クライアントの配布物を、同じオリジンで返す。
func TestStatic(t *testing.T) {
	a := startApp(t)
	if resp := a.request(http.MethodGet, "/", "", nil); resp.status != 200 || resp.body != indexHTML {
		t.Errorf("配布物が返らない: %d %q", resp.status, resp.body)
	}
}

func TestParseOptions(t *testing.T) {
	opts, err := parseOptions([]string{"-db", ":memory:", "-static", "/dist"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	// 既定では、自分自身を指すアドレスで待ち受ける(WS-D9)。
	if opts.addr != "127.0.0.1:8080" {
		t.Errorf("待ち受けるアドレスの既定が違う: %q", opts.addr)
	}
	if len(opts.allowedHosts) != 2 || opts.allowedHosts[0] != "localhost" || opts.allowedHosts[1] != "127.0.0.1" {
		t.Errorf("受け付ける名前の既定が違う: %v", opts.allowedHosts)
	}

	opts, err = parseOptions([]string{"-addr", "0.0.0.0:8080", "-db", "/data/chat.db", "-static", "/dist", "-allowed-hosts", "chat.test, localhost"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.addr != "0.0.0.0:8080" || opts.db != "/data/chat.db" || len(opts.allowedHosts) != 2 || opts.allowedHosts[0] != "chat.test" {
		t.Errorf("引数の読み取りが違う: %+v", opts)
	}

	for _, args := range [][]string{
		{},
		{"-db", ":memory:"},
		{"-static", "/dist"},
		{"-db", ":memory:", "-static", "/dist", "-allowed-hosts", " , "},
		{"-db", ":memory:", "-static", "/dist", "extra"},
		{"-unknown"},
	} {
		if _, err := parseOptions(args, io.Discard); err == nil {
			t.Errorf("引数 %v が、受け付けられた", args)
		}
	}
}
