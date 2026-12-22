package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// wantPresence は、配信の接続に、次に届くものが、user の変化であることを確かめ、番号を返す。
func wantPresence(t *testing.T, conn *websocket.Conn, user string, online bool) uint64 {
	t.Helper()
	f := nextAnyFrame(t, conn)
	if f.Type != "presence" || f.Presence.UserID != user || f.Presence.Online != online {
		t.Fatalf("届いたものが違う: %+v(want %s online=%v)", f, user, online)
	}
	return f.Presence.Seq
}

// wantNoPresence は、それまでに、変化が届いていないことを、時間を待たずに確かめる。
// from から、tb へ、メッセージを送り、tb の接続 conn に、次に届くものが、それであることを確かめる。
func wantNoPresence(t *testing.T, conn *websocket.Conn, from, tb *tab, sendID string) {
	t.Helper()
	sent := from.send(tb.me.ID, sendID, "確かめるための送信")
	if f := nextAnyFrame(t, conn); f.Type != "message" || f.Message.Position != sent.Position {
		t.Fatalf("メッセージより先に、届いた: %+v", f)
	}
}

// shown は、tb の一覧が返す、user のプレゼンスを返す。一覧にない場合は、ok が false になる。
func shown(tb *tab, user string) (p presence, ok bool) {
	tb.b.a.t.Helper()
	convs, _ := tb.conversations(nil)
	for _, c := range convs {
		if c.Partner.ID == user {
			return c.Presence, true
		}
	}
	return presence{}, false
}

// opened は、tb が user との会話を開く取得の応答の、プレゼンスを返す。添えられていない場合は、nil を返す。
func opened(t *testing.T, tb *tab, user string) *presence {
	t.Helper()
	resp := tb.historyRaw(user)
	var v struct {
		Presence *presence `json:"presence"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil || resp.status != http.StatusOK || !strings.Contains(resp.body, `"presence":`) {
		t.Fatalf("履歴の応答が違う: %d %s", resp.status, resp.body)
	}
	return v.Presence
}

// wantShown は、tb の一覧と、会話を開く取得の、両方が、user の同じプレゼンスを返すことを確かめる。
func wantShown(t *testing.T, tb *tab, user string, online bool) {
	t.Helper()
	listed, ok := shown(tb, user)
	if !ok || listed.UserID != user || listed.Online != online {
		t.Errorf("一覧のプレゼンスが違う: %+v(want %s online=%v)", listed, user, online)
	}
	if p := opened(t, tb, user); p == nil || *p != listed {
		t.Errorf("会話を開く取得のプレゼンスが、一覧と違う: %+v、%+v", p, listed)
	}
}

// pair は、会話が成立している、アリスとボブを返す。どちらも、接続していない。
func pair(a *app) (alice, bob *tab) {
	a.t.Helper()
	alice, bob = a.user("alice", "アリス"), a.user("bob", "ボブ")
	alice.send(bob.me.ID, id1, "最初")
	return alice, bob
}

// waitOffline は、接続を閉じた user の、猶予が終わったことが届くまで、時間を進める。
//
// 接続を閉じた後の解除は、ハンドラーの中で、並行して行われ、済んだことを、外から知る手段がない。
// 進めた後に、解除が行われると、猶予は、進めた時刻から始まるため、届くまで、繰り返し進める。
func (a *app) waitOffline(t *testing.T, conn *websocket.Conn, user string) {
	t.Helper()
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			a.passTime(30 * time.Second)
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
	defer func() { close(stop); <-stopped }()
	wantPresence(t, conn, user, false)
}

// passTimeAfterClose は、接続を閉じた後に、変化が届かないことを確かめる前に、時間を進める。
//
// 解除が済んだことは、テストから待てない(waitOffline)。1度に進めると、解除が、その後になった回は、
// 誤って始まった猶予が、テストの中で終わらず、誤りを見逃す。このため、短い実時間の待ちを挟んで、繰り返し進める。
func (a *app) passTimeAfterClose() {
	a.t.Helper()
	for range 20 {
		time.Sleep(5 * time.Millisecond)
		a.passTime(time.Minute)
	}
}

// PS-01、PS-02: 接続が成り立つと、相手に、オンラインが届く。閉じると、30秒の直前までは、届かず、その後、オフラインが届く。
func TestPresence_OnlineAndGrace(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()

	conn := alice.stream()
	first := wantPresence(t, watching, alice.me.ID, true)
	_ = conn.CloseNow()
	a.passTime(30*time.Second - time.Nanosecond)
	wantNoPresence(t, watching, alice, bob, id2)
	wantShown(t, bob, alice.me.ID, true)
	a.waitOffline(t, watching, alice.me.ID)
	wantShown(t, bob, alice.me.ID, false)

	// ログイン状態が有効なまま、開き直した場合も、同じである。番号は、進む。
	alice.b.openTab().stream()
	if again := wantPresence(t, watching, alice.me.ID, true); again <= first {
		t.Errorf("番号が、進んでいない: %d → %d", first, again)
	}
}

// PS-02、PS-04: 猶予の間に開き直した場合と、同じブラウザの2つの接続の一方を閉じた場合は、30秒を過ぎても、届かない。
func TestPresence_NoChangeWhileConnected(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()
	conn := alice.stream()
	wantPresence(t, watching, alice.me.ID, true)

	_ = conn.CloseNow()
	reopened := alice.b.openTab().stream()
	a.passTime(time.Minute)
	wantNoPresence(t, watching, alice, bob, id2)

	alice.stream()
	_ = reopened.CloseNow()
	a.passTimeAfterClose()
	wantNoPresence(t, watching, alice, bob, id3)
}

// PS-04、PS-05: 2つのブラウザの一方でログアウトしても、届かない。もう一方でもログアウトすると、時間を進めずに、オフラインが届く。
func TestPresence_Logout(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()
	alice.stream()
	alice.b.openTab().stream() // 同じブラウザの、2つ目のタブ
	wantPresence(t, watching, alice.me.ID, true)
	phone := a.browser().login("alice@example.com", secretOf+"alice")
	phone.stream()

	if resp := alice.logout(); resp.status != http.StatusOK {
		t.Fatal(resp.body)
	}
	a.passTime(time.Minute)
	wantNoPresence(t, watching, phone, bob, id2)

	if resp := phone.logout(); resp.status != http.StatusOK {
		t.Fatal(resp.body)
	}
	wantPresence(t, watching, alice.me.ID, false)
}

// PS-05: 一方の端末を閉じた後、猶予の間に、もう一方の端末(接続がない)でログアウトすると、その時点で、オフラインが届く。
func TestPresence_LogoutDuringGrace(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()
	phone := a.browser().login("alice@example.com", secretOf+"alice")
	conn := alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	_ = conn.CloseNow()

	// 解除が済む前のログアウトは、残る接続のために、オフラインとしない。このため、済むまで、ログアウトを繰り返す。
	deadline := time.Now().Add(5 * time.Second)
	for i := 0; ; i++ {
		if resp := phone.logout(); resp.status != http.StatusOK {
			t.Fatal(resp.body)
		}
		if time.Now().After(deadline) {
			t.Fatal("ログアウトの時点で、オフラインにならない")
		}
		// 時刻は、進めていない。届いていれば、猶予の終わりによるものではない。
		alice.send(bob.me.ID, sendIDOf(i+100), "区切り")
		if f := nextAnyFrame(t, watching); f.Type == "presence" {
			if f.Presence.UserID != alice.me.ID || f.Presence.Online {
				t.Fatalf("届いた変化が違う: %+v", f)
			}
			return
		}
		phone = a.browser().login("alice@example.com", secretOf+"alice")
	}
}

// PS-05: アリスのブラウザで、キャロルがログインすると、アリスは、その時点で、オフラインになる。
func TestPresence_AnotherUserLogsInSameBrowser(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	a.register("carol", "キャロル")
	watching := bob.stream()
	alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	alice.b.login("carol@example.com", secretOf+"carol")
	wantPresence(t, watching, alice.me.ID, false)
}

// PS-05: ログイン状態が、有効期限に達した時点で、オフラインになる。定期的な処理(1分ごと)を、待たない。
func TestPresence_Expiry(t *testing.T) {
	a := startApp(t)
	alice, _ := pair(a)
	a.clock.advance(time.Hour)
	bob := a.browser().login("bob@example.com", secretOf+"bob")
	watching := bob.stream()
	alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	a.passTime(14*24*time.Hour - time.Hour - time.Nanosecond)
	wantNoPresence(t, watching, alice, bob, id2)
	a.passTime(time.Nanosecond)
	wantPresence(t, watching, alice.me.ID, false)
}

// PS-06、PS-11: サーバーを起動し直すと、オフラインから始まり、接続し直した利用者のオンラインが、届く。
func TestPresence_Restart(t *testing.T) {
	a := startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
	alice, bob := pair(a)
	watching := bob.stream()
	alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	a.restart()
	wantShown(t, bob, alice.me.ID, false)
	wantShown(t, alice, bob.me.ID, false)
	aliceAgain := alice.stream()
	watching = bob.stream()
	wantPresence(t, aliceAgain, bob.me.ID, true)
	wantNoPresence(t, watching, alice, bob, id2)
	// 登録より前の変化は、配信に届かず、取得に含まれる(PS-11)。
	wantShown(t, bob, alice.me.ID, true)
}

// PS-08、PS-09、PS-13: 変化は、会話が成立している相手の、すべての接続に届く。成立していない相手には、成立するまで届かない。
func TestPresence_Recipients(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	carol := a.user("carol", "キャロル")
	carolConn := carol.stream()
	watching := []*websocket.Conn{alice.stream(), alice.b.openTab().stream(),
		a.browser().login("alice@example.com", secretOf+"alice").stream()}
	alice.history(carol.me.ID) // 特定して、開いただけでは、成立しない

	bob.stream()
	for _, conn := range watching {
		wantPresence(t, conn, bob.me.ID, true)
	}
	carolPhone := a.browser().login("carol@example.com", secretOf+"carol")
	if resp := carol.logout(); resp.status != http.StatusOK {
		t.Fatal(resp.body)
	}
	if f := nextAnyFrame(t, carolConn); f.Type != "session_invalidated" {
		t.Fatalf("成立していない相手の変化が、届いた: %+v", f)
	}
	carolConn = carolPhone.stream()

	// 最初のメッセージで、成立する。それまでの、アリスとボブと、キャロルの変化は、互いに届いていない。
	wantNoPresence(t, carolConn, alice, carolPhone, id2)
	for _, conn := range watching {
		if f := nextAnyFrame(t, conn); f.Type != "message" {
			t.Fatalf("成立する前の変化が、届いた: %+v", f)
		}
	}
	if resp := carolPhone.logout(); resp.status != http.StatusOK {
		t.Fatal(resp.body)
	}
	for _, conn := range watching {
		wantPresence(t, conn, carol.me.ID, false)
	}
}

// PS-14: 無効になった接続に、以後の変化が届かない。見分ける値のない、または、合わない要求では、誰も、オンラインにならない。
func TestPresence_InvalidSessions(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	bobPhone := a.browser().login("bob@example.com", secretOf+"bob")
	loggedOut, watching := bob.stream(), bobPhone.stream()
	if resp := bob.logout(); resp.status != http.StatusOK {
		t.Fatal(resp.body)
	}

	// 第三者のサイトのページからの要求には、Cookie が付くことがあるが、見分ける値は、分からない。
	header := http.Header{"Origin": {"http://evil.example"}, "Cookie": {"chat_session=" + alice.b.cookie}}
	conn, resp, err := websocket.Dial(t.Context(), a.wsURL+"/api/stream", &websocket.DialOptions{HTTPHeader: header})
	if err == nil {
		_ = conn.CloseNow()
		t.Fatal("別のオリジンからの、見分ける値のない要求が、受け付けられた")
	}
	if resp == nil {
		t.Fatalf("応答がない: %v", err)
	}
	_ = resp.Body.Close()
	for _, mark := range []string{"", bob.mark} {
		if status := a.streamStatus(alice.b.cookie, mark); status != http.StatusUnauthorized {
			t.Errorf("見分ける値 %q の要求が、拒否されない: %d", mark, status)
		}
	}
	wantNoPresence(t, watching, alice, bobPhone, id2)

	alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	// 無効になった接続に届くのは、知らせだけである。
	if f := nextAnyFrame(t, loggedOut); f.Type != "session_invalidated" {
		t.Errorf("知らせではないものが、届いた: %+v", f)
	}
	if _, data, err := loggedOut.Read(t.Context()); err == nil {
		t.Errorf("知らせの後に、届いた: %s", data)
	}
}

// PS-16: プレゼンスの変化は、記録に加えない。増えるのは、ログインとログアウトの記録だけである。
func TestPresence_IsNotLogged(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()
	before := strings.Count(a.logs.String(), "\n")
	conn := alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	_ = conn.CloseNow()
	a.waitOffline(t, watching, alice.me.ID)
	if got := strings.Count(a.logs.String(), "\n"); got != before {
		t.Errorf("接続と、猶予の終わりで、記録が増えた: %s", a.logs.String())
	}
	alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	if resp := alice.logout(); resp.status != http.StatusOK {
		t.Fatal(resp.body)
	}
	wantPresence(t, watching, alice.me.ID, false)
	if got := strings.Count(a.logs.String(), "\n") - before; got != 1 || strings.Contains(a.logs.String(), "presence") {
		t.Errorf("ログアウトのほかに、記録が増えた: %s", a.logs.String())
	}
}

// PS-09、PS-13: 成立していない相手についての応答は、相手がオンラインでも、オフラインでも、同じであり、プレゼンスを含まない。
// 拒否された送信の後も、同じである。最初の送信が完了すると、双方の取得が、互いの状態を返す。
func TestPresence_NotShownToOthers(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	carol := a.user("carol", "キャロル")
	responses := func() []response {
		return []response{
			carol.findRaw("alice_01"),
			carol.historyRaw(alice.me.ID),
			carol.olderRaw(alice.me.ID, "5"),
			carol.sendRaw(alice.me.ID, sendBody(t, id2, "")), // 拒否される
			carol.conversationsRaw(nil),
		}
	}
	offline := responses()
	watching := bob.stream()
	alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	for i, online := range responses() {
		if !online.same(offline[i]) {
			t.Errorf("%d番目の応答が、相手の状態で変わる: %d %s / %d %s", i+1, offline[i].status, offline[i].body, online.status, online.body)
		}
	}
	if offline[3].status != http.StatusUnprocessableEntity {
		t.Errorf("送信が、拒否されていない: %d", offline[3].status)
	}
	if p := opened(t, carol, alice.me.ID); p != nil {
		t.Errorf("成立していない相手のプレゼンスが、返った: %+v", p)
	}
	if p := opened(t, alice, carol.me.ID); p != nil {
		t.Errorf("成立していない相手のプレゼンスが、返った: %+v", p)
	}
	if _, ok := shown(alice, carol.me.ID); ok {
		t.Error("拒否された送信で、会話が、一覧に現れた")
	}

	resp := carol.sendRaw(alice.me.ID, sendBody(t, id3, "最初"))
	if resp.status != http.StatusOK || strings.Contains(resp.body, "presence") {
		t.Errorf("送信の応答が違う: %d %s", resp.status, resp.body)
	}
	wantShown(t, carol, alice.me.ID, true)
	wantShown(t, alice, carol.me.ID, false)
	// キャロルの一覧が返すのは、成立している相手だけである。
	if convs, _ := carol.conversations(nil); len(convs) != 1 {
		t.Errorf("一覧の件数が違う: %+v", convs)
	}
	// 遡る取得の応答は、成立した後も、プレゼンスを含まない。
	if resp := carol.olderRaw(alice.me.ID, "5"); !strings.Contains(resp.body, `"presence":null`) {
		t.Errorf("遡る取得に、プレゼンスが添えられた: %s", resp.body)
	}
}
