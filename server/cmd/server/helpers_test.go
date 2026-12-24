package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// ハンドラーから保管までを通すテスト。組み立ての関数で、実際の部品を組み立て、HTTP と WebSocket の要求を送る。
//
//   - 保管先は、SQLite のインメモリであり、テストごとに、新しく作る(WS-37)。
//   - 秘密のアダプターは、実際のものであり、登録とログインのたびに、実際の計算を行う。
//   - 案内は、テストごとの、一時的な場所に書き出させて、読む。
//   - 現在の時刻は、進められる関数を渡す。
//   - 操作の要求は、ハンドラーに、直接渡す。送信元(接続の相手のアドレス)を、要求ごとに決めるためである。
//     配信の接続は、実際の通信を通す。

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

// testClock は、進められる時刻。
type testClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

var t0 = time.Date(2026, 12, 14, 4, 5, 6, 0, time.UTC)

type app struct {
	t           *testing.T
	handler     http.Handler
	sweep       inport.Sweep
	advance     inport.AdvancePresence
	wsURL       string
	logs        *syncBuffer
	clock       *testClock
	guidanceDir string
	db          string // 保管の場所
	static      string
	srv         *httptest.Server
	cleanup     func(context.Context) error
	nextIP      int
}

const indexHTML = "<!doctype html><title>テストの配布物</title>"

const publicURL = "http://localhost:8080"

func startApp(t *testing.T) *app {
	t.Helper()
	return startAppWithGuidance(t, t.TempDir())
}

func startAppWithGuidance(t *testing.T, guidanceDir string) *app {
	t.Helper()
	return startAppAt(t, ":memory:", guidanceDir)
}

// startAppAt は、保管の場所 db で、組み立てる。起動し直しを確かめるテストは、一時的なファイルの場所を渡す。
func startAppAt(t *testing.T, db, guidanceDir string) *app {
	t.Helper()
	static := t.TempDir()
	if err := os.WriteFile(filepath.Join(static, "index.html"), []byte(indexHTML), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &app{t: t, logs: &syncBuffer{}, clock: &testClock{at: t0}, guidanceDir: guidanceDir, db: db, static: static}
	a.start()
	t.Cleanup(a.stop)
	return a
}

// start は、組み立てて、配信の接続を受け付ける。
func (a *app) start() {
	a.t.Helper()
	handler, sweep, advance, cleanup, err := build(context.Background(), options{
		db: a.db, static: a.static, allowedHosts: []string{"localhost", "127.0.0.1"},
		guidanceDir: a.guidanceDir, publicURL: publicURL, now: a.clock.now,
	}, slog.New(slog.NewTextHandler(a.logs, nil)))
	if err != nil {
		a.t.Fatal(err)
	}
	a.handler, a.sweep, a.advance, a.cleanup = handler, sweep, advance, cleanup
	a.srv = httptest.NewServer(handler)
	a.wsURL = "ws" + strings.TrimPrefix(a.srv.URL, "http")
}

// stop は、配信の接続を閉じ、保管先を閉じる。
func (a *app) stop() {
	if a.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = a.cleanup(ctx)
	a.srv.Close()
	a.srv = nil
}

// restart は、サーバーを起動し直す。保管の場所、時刻、案内の場所は、同じものを使う。
// メモリの上にあるもの(配信の宛先、頻度の上限の数)は、失われる。ブラウザとタブは、そのまま使える。
func (a *app) restart() {
	a.t.Helper()
	a.stop()
	a.start()
}

// runSweep は、定期的な処理の口を、直接呼ぶ。
func (a *app) runSweep() {
	a.t.Helper()
	if err := a.sweep.Execute(context.Background(), inport.SweepInput{}); err != nil {
		a.t.Fatalf("定期的な処理が、失敗した: %v", err)
	}
}

// passTime は、時刻を d だけ進め、時間の経過による、プレゼンスの変化を進める口を、直接呼ぶ。
func (a *app) passTime(d time.Duration) {
	a.t.Helper()
	a.clock.advance(d)
	a.advance.Execute(context.Background(), inport.AdvancePresenceInput{})
}

// guidances は、書き出された案内を、書いた順に返す。
func (a *app) guidances() []string {
	a.t.Helper()
	entries, err := os.ReadDir(a.guidanceDir)
	if err != nil {
		a.t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	contents := make([]string, 0, len(names))
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(a.guidanceDir, name))
		if err != nil {
			a.t.Fatal(err)
		}
		contents = append(contents, string(data))
	}
	return contents
}

// lastGuidance は、最新の案内を返す。
func (a *app) lastGuidance() string {
	a.t.Helper()
	all := a.guidances()
	if len(all) == 0 {
		a.t.Fatal("案内が、書き出されていない")
	}
	return all[len(all)-1]
}

// credentialIn は、案内の行き先から、確認のための資格を取り出す。
func credentialIn(t *testing.T, guidance string) string {
	t.Helper()
	return linkCredential(t, guidance, "register")
}

// resetCredentialIn は、案内の行き先から、再設定の資格を取り出す。
func resetCredentialIn(t *testing.T, guidance string) string {
	t.Helper()
	return linkCredential(t, guidance, "reset")
}

// contactCredentialIn は、案内の行き先から、連絡先の変更の資格を取り出す。
func contactCredentialIn(t *testing.T, guidance string) string {
	t.Helper()
	return linkCredential(t, guidance, "contact-change")
}

func linkCredential(t *testing.T, guidance, name string) string {
	t.Helper()
	marker := publicURL + "/#" + name + "="
	i := strings.Index(guidance, marker)
	if i < 0 {
		t.Fatalf("案内に、行き先がない: %s", guidance)
	}
	rest := guidance[i+len(marker):]
	return rest[:strings.IndexByte(rest, '\n')]
}

// browser は、1つのブラウザ。Cookie を、1つ持つ。送信元は、接続の相手のアドレスである。
type browser struct {
	a      *app
	ip     string
	cookie string // ログイン状態を示す資格。なければ、空
}

// browser は、新しいブラウザを返す。送信元は、ブラウザごとに、別のアドレスにする。
func (a *app) browser() *browser {
	a.nextIP++
	return &browser{a: a, ip: fmt.Sprintf("198.51.100.%d", a.nextIP)}
}

type response struct {
	status int
	body   string
	header http.Header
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

// same は、状態コードと、本体が、同じであるかを返す。
func (r response) same(o response) bool { return r.status == o.status && r.body == o.body }

// do は、要求を送る。mark は、タブが示す、見分ける値である。応答の Set-Cookie を、ブラウザの Cookie に反映する。
func (b *browser) do(method, path, mark string, body []byte) response {
	b.a.t.Helper()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req := httptest.NewRequest(method, publicURL+path, r)
	req.RemoteAddr = b.ip + ":40000"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if b.cookie != "" {
		req.AddCookie(&http.Cookie{Name: "chat_session", Value: b.cookie})
	}
	if mark != "" {
		req.Header.Set("X-Session-Mark", mark)
	}
	rec := httptest.NewRecorder()
	b.a.handler.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.Name != "chat_session" {
			continue
		}
		if c.MaxAge < 0 {
			b.cookie = ""
		} else {
			b.cookie = c.Value
		}
	}
	return response{status: rec.Code, body: rec.Body.String(), header: rec.Header()}
}

func jsonBody(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (b *browser) post(path, mark string, v any) response {
	b.a.t.Helper()
	return b.do(http.MethodPost, path, mark, jsonBody(b.a.t, v))
}

// requestRegistration は、登録を申し込む。表示言語は、日本語を添える。
func (b *browser) requestRegistration(contact string) response {
	b.a.t.Helper()
	return b.requestRegistrationIn(contact, "ja")
}

// requestRegistrationIn は、表示言語 language を添えて、登録を申し込む。
func (b *browser) requestRegistrationIn(contact string, language any) response {
	b.a.t.Helper()
	return b.post("/api/registrations", "", map[string]any{"contact": contact, "language": language})
}

func (b *browser) checkRegistration(credential string) response {
	b.a.t.Helper()
	return b.post("/api/registrations/check", "", map[string]string{"credential": credential})
}

func (b *browser) completeRegistration(credential, handle, displayName, secret string) response {
	b.a.t.Helper()
	return b.post("/api/registrations/complete", "", map[string]string{
		"credential": credential, "handle": handle, "displayName": displayName, "secret": secret,
	})
}

// requestReset は、秘密の再設定を申し込む。表示言語は、日本語を添える。
func (b *browser) requestReset(contact string) response {
	b.a.t.Helper()
	return b.requestResetIn(contact, "ja")
}

func (b *browser) requestResetIn(contact string, language any) response {
	b.a.t.Helper()
	return b.post("/api/secret-resets", "", map[string]any{"contact": contact, "language": language})
}

func (b *browser) checkReset(credential string) response {
	b.a.t.Helper()
	return b.post("/api/secret-resets/check", "", map[string]string{"credential": credential})
}

func (b *browser) completeReset(credential, secret string) response {
	b.a.t.Helper()
	return b.post("/api/secret-resets/complete", "", map[string]string{"credential": credential, "secret": secret})
}

func (b *browser) loginRaw(contact, secret string) response {
	b.a.t.Helper()
	return b.post("/api/session/login", "", map[string]string{"contact": contact, "secret": secret})
}

type profile struct {
	ID          string `json:"id"`
	Handle      string `json:"handle"`
	DisplayName string `json:"displayName"`
	Seq         int64  `json:"seq"` // 番号。添えられていなければ、0
}

type session struct {
	Mark string  `json:"mark"`
	Me   profile `json:"me"`
}

// tab は、1つのタブ。ブラウザの Cookie を使い、ログインの応答で得た、見分ける値を持つ。
type tab struct {
	b    *browser
	mark string
	me   profile
}

func parseSession(t *testing.T, resp response) *session {
	t.Helper()
	var v struct {
		Session *session `json:"session"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil {
		t.Fatalf("応答を読めない: %s", resp.body)
	}
	return v.Session
}

// login は、ログインして、タブを返す。
func (b *browser) login(contact, secret string) *tab {
	b.a.t.Helper()
	resp := b.loginRaw(contact, secret)
	if resp.status != http.StatusOK {
		b.a.t.Fatalf("ログインできなかった: %d %s", resp.status, resp.body)
	}
	s := parseSession(b.a.t, resp)
	if s == nil || b.cookie == "" {
		b.a.t.Fatalf("ログインの応答に、ログイン状態、または、Cookie がない: %s", resp.body)
	}
	return &tab{b: b, mark: s.Mark, me: s.Me}
}

// openTab は、ログイン済みのブラウザで、新しいタブを開く(現在のログイン状態を取得する)。
func (b *browser) openTab() *tab {
	b.a.t.Helper()
	s := parseSession(b.a.t, b.do(http.MethodGet, "/api/session", "", nil))
	if s == nil {
		b.a.t.Fatal("ログイン状態が、ない")
	}
	return &tab{b: b, mark: s.Mark, me: s.Me}
}

const secretOf = "secret-of-"

// register は、連絡先 <name>@example.com、識別名 <name>_01、秘密 secret-of-<name> で、登録を完了する。
// 案内を読んで、行き先の資格を使う。申し込むブラウザと、完了するブラウザは、別である。
func (a *app) register(name, displayName string) {
	a.t.Helper()
	contact := name + "@example.com"
	if resp := a.browser().requestRegistration(contact); resp.status != http.StatusOK {
		a.t.Fatalf("申し込めなかった: %d %s", resp.status, resp.body)
	}
	guidance := a.lastGuidance()
	if !strings.Contains(guidance, "To: "+contact+"\n") {
		entries, _ := os.ReadDir(a.guidanceDir)
		a.t.Fatalf("最新の案内が、この連絡先のものでない: %s\nファイル: %v\nログ: %s", guidance, entries, a.logs.String())
	}
	if resp := a.browser().completeRegistration(credentialIn(a.t, guidance), name+"_01", displayName, secretOf+name); resp.status != http.StatusOK {
		a.t.Fatalf("登録を完了できなかった: %d %s", resp.status, resp.body)
	}
}

// user は、登録を完了して、新しいブラウザで、ログインしたタブを返す。
func (a *app) user(name, displayName string) *tab {
	a.t.Helper()
	a.register(name, displayName)
	return a.browser().login(name+"@example.com", secretOf+name)
}

// userIn は、登録を完了して、ブラウザ b で、ログインしたタブを返す。
func (a *app) userIn(b *browser, name, displayName string) *tab {
	a.t.Helper()
	a.register(name, displayName)
	return b.login(name+"@example.com", secretOf+name)
}

func (tb *tab) do(method, path string, body []byte) response {
	tb.b.a.t.Helper()
	return tb.b.do(method, path, tb.mark, body)
}

func (tb *tab) findRaw(handle string) response {
	tb.b.a.t.Helper()
	return tb.do(http.MethodPost, "/api/partner-lookup", jsonBody(tb.b.a.t, map[string]string{"handle": handle}))
}

// find は、相手を特定して、プロフィールを返す。
func (tb *tab) find(handle string) profile {
	tb.b.a.t.Helper()
	resp := tb.findRaw(handle)
	if resp.status != http.StatusOK {
		tb.b.a.t.Fatalf("相手を、特定できなかった: %d %s", resp.status, resp.body)
	}
	var v struct {
		Partner profile `json:"partner"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil {
		tb.b.a.t.Fatal(err)
	}
	return v.Partner
}

func (tb *tab) changeSecret(current, secret string) response {
	tb.b.a.t.Helper()
	return tb.do(http.MethodPost, "/api/account/secret", jsonBody(tb.b.a.t, map[string]string{"currentSecret": current, "newSecret": secret}))
}

// requestContact は、連絡先の変更を求める。表示言語は、日本語を添える。
func (tb *tab) requestContact(current, contact string) response {
	tb.b.a.t.Helper()
	return tb.requestContactIn(current, contact, "ja")
}

func (tb *tab) requestContactIn(current, contact string, language any) response {
	tb.b.a.t.Helper()
	return tb.b.post("/api/account/contact-changes", tb.mark, map[string]any{"currentSecret": current, "newContact": contact, "language": language})
}

func (tb *tab) completeContact(credential string) response {
	tb.b.a.t.Helper()
	return tb.b.post("/api/account/contact-changes/complete", tb.mark, map[string]string{"credential": credential})
}

func (tb *tab) editRaw(handle, displayName string) response {
	tb.b.a.t.Helper()
	return tb.b.post("/api/account/profile", tb.mark, map[string]string{"handle": handle, "displayName": displayName})
}

// edit は、プロフィールを編集して、返されたプロフィールを返す。
func (tb *tab) edit(handle, displayName string) profile {
	tb.b.a.t.Helper()
	resp := tb.editRaw(handle, displayName)
	if resp.status != http.StatusOK {
		tb.b.a.t.Fatalf("プロフィールを、編集できなかった: %d %s", resp.status, resp.body)
	}
	var v struct {
		Profile profile `json:"profile"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil {
		tb.b.a.t.Fatal(err)
	}
	return v.Profile
}

func (tb *tab) logout() response {
	tb.b.a.t.Helper()
	return tb.do(http.MethodPost, "/api/session/logout", []byte(`{}`))
}

type message struct {
	PartnerID string `json:"partnerId"`
	Position  int64  `json:"position"`
	SenderID  string `json:"senderId"`
	Body      string `json:"body"`
	SentAt    string `json:"sentAt"`
	SendID    string `json:"sendId"`
}

func sendBody(t *testing.T, sendID, body string) []byte {
	t.Helper()
	return jsonBody(t, map[string]string{"sendId": sendID, "body": body})
}

func messagesPath(partner string) string { return "/api/partners/" + partner + "/messages" }

func (tb *tab) sendRaw(partner string, body []byte) response {
	tb.b.a.t.Helper()
	return tb.do(http.MethodPost, messagesPath(partner), body)
}

// send は、送信して、完了したメッセージを返す。
func (tb *tab) send(partner, sendID, body string) message {
	tb.b.a.t.Helper()
	resp := tb.sendRaw(partner, sendBody(tb.b.a.t, sendID, body))
	if resp.status != http.StatusOK {
		tb.b.a.t.Fatalf("送信が、完了しなかった: %d %s", resp.status, resp.body)
	}
	var v struct {
		Message message `json:"message"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil {
		tb.b.a.t.Fatal(err)
	}
	return v.Message
}

func (tb *tab) historyRaw(partner string) response {
	tb.b.a.t.Helper()
	return tb.do(http.MethodGet, messagesPath(partner), nil)
}

// olderRaw は、起点 before を添えて、より古いメッセージを求める。before は、問い合わせの値として、符号化して添える。
func (tb *tab) olderRaw(partner, before string) response {
	tb.b.a.t.Helper()
	return tb.do(http.MethodGet, messagesPath(partner)+"?before="+url.QueryEscape(before), nil)
}

// historyPage は、履歴の応答を読む。next は、続きがなければ、nil である。
func historyPage(t *testing.T, resp response) (msgs []message, next *string) {
	t.Helper()
	if resp.status != http.StatusOK {
		t.Fatalf("履歴を、取得できなかった: %d %s", resp.status, resp.body)
	}
	var v struct {
		Messages []message `json:"messages"`
		Next     *string   `json:"next"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.body, `"next":`) {
		t.Fatalf("next の項目がない: %s", resp.body)
	}
	return v.Messages, v.Next
}

type conversation struct {
	Partner      profile  `json:"partner"`
	LastPosition int64    `json:"lastPosition"`
	LastSentAt   string   `json:"lastSentAt"`
	Presence     presence `json:"presence"`
}

func (tb *tab) conversationsRaw(after *string) response {
	tb.b.a.t.Helper()
	path := "/api/conversations"
	if after != nil {
		path += "?after=" + url.QueryEscape(*after)
	}
	return tb.do(http.MethodGet, path, nil)
}

// conversations は、会話の一覧を取得する。next は、続きがなければ、nil である。
func (tb *tab) conversations(after *string) (convs []conversation, next *string) {
	tb.b.a.t.Helper()
	resp := tb.conversationsRaw(after)
	if resp.status != http.StatusOK {
		tb.b.a.t.Fatalf("一覧を、取得できなかった: %d %s", resp.status, resp.body)
	}
	var v struct {
		Conversations []conversation `json:"conversations"`
		Next          *string        `json:"next"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil {
		tb.b.a.t.Fatal(err)
	}
	if !strings.Contains(resp.body, `"next":`) || v.Conversations == nil {
		tb.b.a.t.Fatalf("一覧の応答の形が違う: %s", resp.body)
	}
	return v.Conversations, v.Next
}

// partnerIDs は、一覧の、相手のIDを、並びの順に返す。
func partnerIDs(convs []conversation) []string {
	ids := make([]string, len(convs))
	for i, c := range convs {
		ids[i] = c.Partner.ID
	}
	return ids
}

// sendMany は、n 件を送信する。送信の識別子は、seed と、番号から作る。
// 送信の上限(1分に60回)に当てないように、60件ごとに、時刻を1分進める。
func (tb *tab) sendMany(partner string, seed, n int) {
	tb.b.a.t.Helper()
	for i := 1; i <= n; i++ {
		if i > 1 && (i-1)%60 == 0 {
			tb.b.a.clock.advance(time.Minute)
		}
		tb.send(partner, fmt.Sprintf("%08d-0000-4000-8000-%012d", seed, i), fmt.Sprintf("本文%d", i))
	}
}

// history は、会話を開いて、履歴を取得する。
func (tb *tab) history(partner string) []message {
	tb.b.a.t.Helper()
	resp := tb.historyRaw(partner)
	if resp.status != http.StatusOK {
		tb.b.a.t.Fatalf("履歴を、取得できなかった: %d %s", resp.status, resp.body)
	}
	var v struct {
		Messages []message `json:"messages"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil {
		tb.b.a.t.Fatal(err)
	}
	return v.Messages
}

// dialStream は、配信の接続の要求を送る。Cookie と、見分ける値を、ブラウザと同じ場所に付ける。
func (a *app) dialStream(cookie, mark string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts := &websocket.DialOptions{HTTPHeader: http.Header{}}
	if cookie != "" {
		opts.HTTPHeader.Set("Cookie", "chat_session="+cookie)
	}
	query := ""
	if mark != "" {
		query = "?mark=" + mark
	}
	return websocket.Dial(ctx, a.wsURL+"/api/stream"+query, opts)
}

// stream は、配信の接続を開く。
func (tb *tab) stream() *websocket.Conn {
	tb.b.a.t.Helper()
	conn, resp, err := tb.b.a.dialStream(tb.b.cookie, tb.mark)
	if err != nil {
		tb.b.a.t.Fatalf("配信の接続を、開けなかった: %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	tb.b.a.t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

// streamStatus は、配信の接続の要求が、受け付けられなかった場合の、状態コードを返す。受け付けられた場合は、0 を返す。
func (a *app) streamStatus(cookie, mark string) int {
	a.t.Helper()
	conn, resp, err := a.dialStream(cookie, mark)
	if err == nil {
		_ = conn.CloseNow()
		return 0
	}
	if resp == nil {
		a.t.Fatalf("配信の接続の要求に、応答がない: %v", err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

type presence struct {
	UserID string `json:"userId"`
	Online bool   `json:"online"`
	Seq    uint64 `json:"seq"`
}

type frame struct {
	Type     string   `json:"type"`
	Message  message  `json:"message"`
	Presence presence `json:"presence"`
	Profile  profile  `json:"profile"`
}

// nextFrame は、配信の接続に、次に届いたものを返す。届いていることを示す合図(alive)、プレゼンスの変化、
// プロフィールの変更は、読み飛ばす。プレゼンスを確かめるテストは、nextAnyFrame を、変更を確かめるテストは、nextButPresence を使う。
func nextFrame(t *testing.T, conn *websocket.Conn) frame {
	t.Helper()
	return readFrame(t, conn, "presence", "profile")
}

// nextAnyFrame は、配信の接続に、次に届いたものを返す。合図と、プロフィールの変更を、読み飛ばす。
func nextAnyFrame(t *testing.T, conn *websocket.Conn) frame {
	t.Helper()
	return readFrame(t, conn, "profile")
}

// nextButPresence は、配信の接続に、次に届いたものを返す。合図と、プレゼンスの変化を、読み飛ばす。
func nextButPresence(t *testing.T, conn *websocket.Conn) frame {
	t.Helper()
	return readFrame(t, conn, "presence")
}

// readFrame は、配信の接続に、次に届いたものを返す。合図と、skipped の種類のものを、読み飛ばす。
func readFrame(t *testing.T, conn *websocket.Conn, skipped ...string) frame {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("配信が、届かなかった: %v", err)
		}
		var f frame
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatalf("配信の形が違う: %s", data)
		}
		if f.Type != "alive" && !slices.Contains(skipped, f.Type) {
			return f
		}
	}
}

// next は、配信の接続に、次に届いたメッセージを返す。
func next(t *testing.T, conn *websocket.Conn) message {
	t.Helper()
	f := nextFrame(t, conn)
	if f.Type != "message" {
		t.Fatalf("メッセージではないものが、届いた: %+v", f)
	}
	return f.Message
}

// wantNoticeThenClosed は、配信の接続に、次に届くものが、無効の知らせであり、その後、接続が閉じることを確かめる。
func wantNoticeThenClosed(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	if f := nextFrame(t, conn); f.Type != "session_invalidated" {
		t.Fatalf("知らせではないものが、届いた: %+v", f)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// 知らせの後は、合図も、届かない。
	if _, data, err := conn.Read(ctx); err == nil {
		t.Fatalf("知らせの後に、データが届いた: %s", data)
	}
}

const (
	id1 = "11111111-1111-4111-8111-111111111111"
	id2 = "22222222-2222-4222-8222-222222222222"
	id3 = "33333333-3333-4333-8333-333333333333"
	id4 = "44444444-4444-4444-8444-444444444444"
)
