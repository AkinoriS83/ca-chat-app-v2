package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// RL-15: 照合の失敗への応答は、アカウントがない、秘密が違う、登録を完了していない、入力の形式が正しくない、のどの場合も、同じである。
func TestLogin_FailuresLookTheSame(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")
	a.apply("pending@example.com") // 登録を、完了していない

	want := a.browser().loginRaw("alice@example.com", "wrong-secret-00")
	if want.status != 401 || strings.TrimSpace(want.body) != `{"error":"login_failed"}` {
		t.Fatalf("照合の失敗の応答が違う: %d %s", want.status, want.body)
	}
	if len(want.header.Values("Set-Cookie")) != 0 {
		t.Error("照合の失敗で、Cookie が置かれた")
	}
	cases := map[string][2]string{
		"アカウントがない":     {"nobody@example.com", secretOf + "alice"},
		"登録を完了していない":   {"pending@example.com", secretOf + "alice"},
		"連絡先の形式が正しくない": {"alice", secretOf + "alice"},
		"秘密が短い":        {"alice@example.com", "short"},
		"秘密が129文字":     {"alice@example.com", strings.Repeat("a", 129)},
		"秘密が空":         {"alice@example.com", ""},
	}
	for name, in := range cases {
		if got := a.browser().loginRaw(in[0], in[1]); !got.same(want) {
			t.Errorf("%s: 応答が違う: %+v / %+v", name, got, want)
		}
	}
}

// RL-16: 同じ連絡先での照合の失敗が、15分の間に10回に達すると、11回目は、秘密が正しくても、拒否される。
// 応答は、アカウントのない連絡先でも、同じである。最初の失敗から15分が経つと、受け付けられる。
func TestLogin_LimitPerContact(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")

	var limited [2]response
	for n, contact := range []string{"alice@example.com", "nobody@example.com"} {
		for i := 1; i <= 10; i++ {
			// 送信元は、試行ごとに、変える(送信元を変えながら行う総当たり)。
			if resp := a.browser().loginRaw(contact, "wrong-secret-00"); resp.status != 401 {
				t.Fatalf("%s: %d回目の失敗への応答が違う: %d %s", contact, i, resp.status, resp.body)
			}
			if i == 1 {
				a.clock.advance(time.Minute)
			}
		}
		limited[n] = a.browser().loginRaw(strings.ToUpper(contact), secretOf+"alice")
		if limited[n].status != 429 || limited[n].errorCode(t) != "rate_limited" {
			t.Errorf("%s: 11回目が、拒否されていない: %d %s", contact, limited[n].status, limited[n].body)
		}
		a.clock.advance(-time.Minute)
	}
	if !limited[0].same(limited[1]) {
		t.Errorf("アカウントの有無で、応答が違う: %+v / %+v", limited[0], limited[1])
	}
	// 最初の失敗から、15分の直前は、拒否し、15分が経つと、受け付ける。
	a.clock.advance(15*time.Minute - time.Nanosecond)
	if resp := a.browser().loginRaw("alice@example.com", secretOf+"alice"); resp.status != 429 {
		t.Errorf("15分の直前に、受け付けた: %d", resp.status)
	}
	a.clock.advance(time.Nanosecond)
	a.browser().login("alice@example.com", secretOf+"alice")

	logs := a.logs.String()
	if !strings.Contains(logs, "limit=login_failure_per_contact") {
		t.Errorf("上限の超過が、記録されていない: %s", logs)
	}
}

// RL-16: 9回の失敗の後に、ログインに成功すると、連絡先ごとの数は消える。
func TestLogin_SuccessResetsContactCount(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")
	for i := 0; i < 9; i++ {
		if resp := a.browser().loginRaw("alice@example.com", "wrong-secret-00"); resp.status != 401 {
			t.Fatalf("失敗への応答が違う: %d", resp.status)
		}
	}
	a.browser().login("alice@example.com", secretOf+"alice")
	// 数が消えていなければ、次の失敗で、10回に達し、その次は、上限の拒否になる。
	for i := 0; i < 2; i++ {
		if resp := a.browser().loginRaw("alice@example.com", "wrong-secret-00"); resp.status != 401 {
			t.Errorf("成功の後の、%d回目の失敗への応答が違う: %d %s", i+1, resp.status, resp.body)
		}
	}
}

// RL-16: 同じ送信元からの照合の失敗が、15分の間に30回に達すると、その送信元からの試行は、連絡先に依らず、拒否される。
// 形式が正しくない入力は、送信元ごとにだけ数える。送信元ごとの数は、成功では、消えない。
func TestLogin_LimitPerSource(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")
	b := a.browser()
	for i := 1; i <= 29; i++ {
		if resp := b.loginRaw(fmt.Sprintf("bad-format-%d", i), "x"); resp.status != 401 {
			t.Fatalf("%d回目の失敗への応答が違う: %d %s", i, resp.status, resp.body)
		}
	}
	// 29回の後は、まだ、ログインできる。成功しても、送信元ごとの数は、消えない。
	b.login("alice@example.com", secretOf+"alice")
	if resp := b.loginRaw("alice@example.com", strings.Repeat("a", 129)); resp.status != 401 {
		t.Fatalf("30回目の失敗への応答が違う: %d", resp.status)
	}
	for _, contact := range []string{"alice@example.com", "nobody@example.com", "bad-format"} {
		if resp := b.loginRaw(contact, secretOf+"alice"); resp.status != 429 || resp.errorCode(t) != "rate_limited" {
			t.Errorf("%s: 30回に達した送信元からの試行が、拒否されていない: %d %s", contact, resp.status, resp.body)
		}
	}
	// ほかの送信元からは、ログインできる(形式が正しくない入力は、連絡先ごとには、数えていない)。
	a.browser().login("alice@example.com", secretOf+"alice")
}

// RL-13、RL-14、RL-19: 同じブラウザの、新しいタブは、ログインし直さずに使える。別のブラウザのログイン状態は、
// 一方のログアウトの後も、有効である。ログアウトの後は、写し取った資格でも、操作できない。
func TestSessions_TabsBrowsersAndLogout(t *testing.T) {
	a := startApp(t)
	bob := a.user("bob", "ボブ")
	alice1 := a.user("alice", "アリス")
	alice2 := a.browser().login("alice@example.com", secretOf+"alice")
	if alice1.b.cookie == alice2.b.cookie || alice1.mark == alice2.mark {
		t.Fatal("2つのブラウザの、資格、または、見分ける値が、同じである")
	}

	// 新しいタブ。資格は、同じであり、見分ける値も、同じである。
	newTab := alice1.b.openTab()
	if newTab.mark != alice1.mark || newTab.me != alice1.me {
		t.Errorf("新しいタブのログイン状態が違う: %+v", newTab)
	}
	newTab.find("bob_01")

	stolen := alice1.b.cookie
	resp := alice1.logout()
	if resp.status != 200 || alice1.b.cookie != "" {
		t.Fatalf("ログアウトできない。または、Cookie が残った: %d %s", resp.status, resp.body)
	}
	if raw := resp.header.Get("Set-Cookie"); !strings.Contains(raw, "chat_session=;") || !strings.Contains(raw, "Max-Age=0") {
		t.Errorf("Cookie を、破棄させる応答でない: %q", raw)
	}
	// ログアウトしたブラウザに、ログイン状態は、ない。
	if s := parseSession(t, alice1.b.do("GET", "/api/session", "", nil)); s != nil {
		t.Errorf("ログアウトの後に、ログイン状態がある: %+v", s)
	}
	// 写し取った資格を示した要求も、拒否される。
	thief := a.browser()
	thief.cookie = stolen
	for name, resp := range map[string]response{
		"相手の特定": thief.post("/api/partner-lookup", alice1.mark, map[string]string{"handle": "bob_01"}),
		"履歴":    thief.do("GET", messagesPath(bob.me.ID), alice1.mark, nil),
		"送信":    thief.do("POST", messagesPath(bob.me.ID), alice1.mark, sendBody(t, id1, "a")),
		"ログアウト": thief.do("POST", "/api/session/logout", alice1.mark, []byte(`{}`)),
	} {
		if resp.status != 401 || resp.errorCode(t) != "session_invalid" {
			t.Errorf("%s: 写し取った資格で、操作できた: %d %s", name, resp.status, resp.body)
		}
	}
	if status := a.streamStatus(stolen, alice1.mark); status != 401 {
		t.Errorf("写し取った資格で、配信の接続を開けた: %d", status)
	}
	if s := parseSession(t, thief.do("GET", "/api/session", "", nil)); s != nil {
		t.Errorf("写し取った資格で、ログイン状態が返った: %+v", s)
	}
	// もう一方のブラウザは、そのまま使える。
	alice2.send(bob.me.ID, id2, "もう一方のブラウザから")
	if got := bob.history(alice2.me.ID); len(got) != 1 {
		t.Errorf("もう一方のブラウザの送信が、保管されていない: %+v", got)
	}
}

// RL-17: ログイン状態は、ログインから14日の直前まで有効で、14日が経つと、無効になる。操作によって、延びない。
func TestSession_Expiry(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")

	// 13日目に、操作する。期限は、延びない。
	a.clock.advance(13 * 24 * time.Hour)
	alice.send(bob.me.ID, id1, "13日目")
	alice.b.openTab()
	a.clock.advance(24*time.Hour - time.Nanosecond)
	alice.history(bob.me.ID)

	a.clock.advance(time.Nanosecond)
	if resp := alice.historyRaw(bob.me.ID); resp.status != 401 || resp.errorCode(t) != "session_invalid" {
		t.Errorf("14日が経ったのに、操作できた: %d %s", resp.status, resp.body)
	}
	if resp := alice.findRaw("bob_01"); resp.status != 401 {
		t.Errorf("14日が経ったのに、相手を特定できた: %d", resp.status)
	}
	if s := parseSession(t, alice.b.do("GET", "/api/session", "", nil)); s != nil {
		t.Errorf("14日が経ったのに、ログイン状態が返った: %+v", s)
	}
	if status := a.streamStatus(alice.b.cookie, alice.mark); status != 401 {
		t.Errorf("14日が経ったのに、配信の接続を開けた: %d", status)
	}
	// 定期的な処理が、期限を過ぎたログイン状態を消す。その後も、拒否される。
	a.runSweep()
	if resp := alice.historyRaw(bob.me.ID); resp.status != 401 {
		t.Errorf("消した後に、操作できた: %d", resp.status)
	}
	// ログインし直すと、使える。
	a.browser().login("alice@example.com", secretOf+"alice").history(bob.me.ID)
}

// RL-17: ログインのたびに、新しい資格が与えられる。ログインの前に、端末が示した資格は、ログイン状態として受け付けられない。
func TestLogin_IssuesNewCredentialEveryTime(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")
	b := a.browser()
	const planted = "attacker-planted-credential"
	b.cookie = planted
	tab1 := b.login("alice@example.com", secretOf+"alice")
	if b.cookie == planted || len(b.cookie) != 43 {
		t.Fatalf("ログインの前に示した資格が、採られた: %q", b.cookie)
	}
	attacker := a.browser()
	attacker.cookie = planted
	if s := parseSession(t, attacker.do("GET", "/api/session", "", nil)); s != nil {
		t.Errorf("示した資格が、ログイン状態になった: %+v", s)
	}
	first := b.cookie
	tab2 := b.login("alice@example.com", secretOf+"alice")
	if b.cookie == first || tab2.mark == tab1.mark {
		t.Error("2度目のログインで、資格、または、見分ける値が、変わっていない")
	}
}

// RL-18: 無効になったログイン状態を使うタブには、その時点から、メッセージが届かず、知らせが届く(ログアウト)。
// 同じブラウザの、すべてのタブに、知らせる。ほかのブラウザのタブには、知らせない。
func TestSessionInvalidated_Logout(t *testing.T) {
	a := startApp(t)
	bob := a.user("bob", "ボブ")
	alice := a.user("alice", "アリス")
	tab1, tab2 := alice.stream(), alice.b.openTab().stream()
	otherBrowser := a.browser().login("alice@example.com", secretOf+"alice")
	other := otherBrowser.stream()

	if resp := alice.logout(); resp.status != 200 {
		t.Fatal(resp.body)
	}
	wantNoticeThenClosed(t, tab1)
	wantNoticeThenClosed(t, tab2)

	// 後のメッセージは、ログアウトしたブラウザのタブには、届かず、ほかのブラウザのタブには、届く。
	bob.send(alice.me.ID, id1, "ログアウトの後")
	if got := next(t, other); got.Body != "ログアウトの後" {
		t.Errorf("ほかのブラウザのタブに、届かない: %+v", got)
	}
}

// RL-17、RL-18: ログイン済みのブラウザで、ログインすると、前のログイン状態は、無効になり、そのタブに、知らせが届く。
// ログインの画面を示す2つのタブで、順にログインした場合も、同じである。後のログイン状態だけが、有効に残る。
func TestSessionInvalidated_LaterLoginInSameBrowser(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")
	bob := a.user("bob", "ボブ")
	b := a.browser()
	first := b.login("alice@example.com", secretOf+"alice")
	firstCredential := b.cookie
	firstStream := first.stream()

	// 同じブラウザの、別のタブで、同じ利用者が、ログインする。
	second := b.login("alice@example.com", secretOf+"alice")
	wantNoticeThenClosed(t, firstStream)

	// 前の資格は、無効である。前のタブの見分ける値を示した操作も、拒否される。
	old := a.browser()
	old.cookie = firstCredential
	if resp := old.do("GET", messagesPath(bob.me.ID), first.mark, nil); resp.status != 401 {
		t.Errorf("前の資格で、操作できた: %d", resp.status)
	}
	if resp := first.historyRaw(bob.me.ID); resp.status != 401 || resp.errorCode(t) != "session_invalid" {
		t.Errorf("前のタブが、操作できた: %d %s", resp.status, resp.body)
	}
	// 後のログイン状態は、有効である。メッセージは、後のタブにだけ届く。
	secondStream := second.stream()
	bob.send(second.me.ID, id1, "後のログインの後")
	if got := next(t, secondStream); got.Body != "後のログインの後" {
		t.Errorf("後のタブに、届かない: %+v", got)
	}
	// 開き直したタブは、後のログイン状態で使える。
	if reopened := b.openTab(); reopened.mark != second.mark {
		t.Errorf("開き直したタブの、見分ける値が違う: %q", reopened.mark)
	}
}

// RL-18: 有効期限。配信は、期限の時点で止まる。メッセージが届かないタブには、定期的な処理が、知らせる。
func TestSessionInvalidated_Expiry(t *testing.T) {
	a := startApp(t)
	bob := a.user("bob", "ボブ")
	alice := a.user("alice", "アリス")
	// ボブは、後で、ログインし直す。
	a.clock.advance(time.Hour)
	bobLater := a.browser().login("bob@example.com", secretOf+"bob")
	receiving, idle := alice.stream(), a.browser().login("alice@example.com", secretOf+"alice").stream()
	bobOld := bob.stream()

	a.clock.advance(14*24*time.Hour - time.Hour - time.Nanosecond)
	bobLater.send(alice.me.ID, id1, "期限の直前")
	for name, conn := range map[string]*websocket.Conn{"アリスの1つ目": receiving, "アリスの2つ目": idle, "ボブの古いタブ": bobOld} {
		if got := next(t, conn); got.Body != "期限の直前" {
			t.Fatalf("%s: 期限の直前に、届かない: %+v", name, got)
		}
	}
	a.clock.advance(time.Nanosecond)

	// アリスの最初のログイン状態と、ボブの最初のログイン状態は、期限を過ぎた。アリスの2つ目は、1時間後までである。
	// 期限の後に届くはずのメッセージは、渡されず、知らせが届く。
	bobLater.send(alice.me.ID, id2, "期限の後")
	wantNoticeThenClosed(t, receiving)
	if got := next(t, idle); got.Body != "期限の後" {
		t.Errorf("期限の内のタブに、届かない: %+v", got)
	}
	// ボブの古いタブ(送信者の、ほかのタブ)も、期限を過ぎており、メッセージの代わりに、知らせが届く。
	wantNoticeThenClosed(t, bobOld)

	// メッセージが届かないタブには、定期的な処理が、知らせる。
	a.clock.advance(time.Hour)
	a.runSweep()
	wantNoticeThenClosed(t, idle)
}

// RL-38: A がログインしているブラウザで、B がログインした後に、A の内容を示しているタブが行った操作は、
// ログイン状態が無効な操作として拒否される。B の操作としては、行われず、B のログイン状態は、有効なまま残る。
func TestStaleTabAfterAnotherUserLogsIn(t *testing.T) {
	a := startApp(t)
	a.register("bob", "ボブ")
	carol := a.user("carol", "キャロル")
	b := a.browser()
	aliceTab := a.userIn(b, "alice", "アリス")
	// 配信の接続が切れていて、知らせを受けていないタブである(接続を、開いていない)。
	bobTab := b.login("bob@example.com", secretOf+"bob")

	// ボブの、確認を待つ変更。資格が有効でも、アリスのタブからは、完了できない(CC-15)。
	pending := bobTab.applyContact("bob-new@example.com")

	// アリスのタブは、ブラウザの Cookie(ボブの資格)と、自分の見分ける値で、要求する。
	responses := map[string]response{
		"相手の特定":     aliceTab.findRaw("carol_01"),
		"会話を開く操作":   aliceTab.historyRaw(carol.me.ID),
		"遡る操作":      aliceTab.olderRaw(carol.me.ID, "5"),
		"一覧の取得":     aliceTab.conversationsRaw(nil),
		"送信":        aliceTab.sendRaw(carol.me.ID, sendBody(t, id1, "アリスのつもりの送信")),
		"秘密の変更":     aliceTab.changeSecret(secretOf+"bob", validSecret),
		"連絡先の変更の求め": aliceTab.requestContact(secretOf+"bob", "new@example.com"),
		"連絡先の変更の完了": aliceTab.completeContact(pending),
		"編集":        aliceTab.editRaw("new_alice", "アリスのつもりの編集"),
		"ログアウト":     aliceTab.logout(),
	}
	want := responses["相手の特定"]
	for name, resp := range responses {
		if resp.status != 401 || resp.errorCode(t) != "session_invalid" || !resp.same(want) {
			t.Errorf("%s: 拒否されていない: %d %s", name, resp.status, resp.body)
		}
		// 拒否で、Cookie を、破棄させない。ブラウザの資格は、ボブのものである。
		if len(resp.header.Values("Set-Cookie")) != 0 {
			t.Errorf("%s: 拒否の応答が、Cookie を変えた", name)
		}
	}
	if status := a.streamStatus(b.cookie, aliceTab.mark); status != 401 {
		t.Errorf("配信の接続が、拒否されていない: %d", status)
	}
	// 相手が、存在しなくても、応答は、同じである(RL-25)。
	if resp := aliceTab.historyRaw(noSuchUser); !resp.same(want) {
		t.Errorf("相手の有無で、応答が違う: %+v", resp)
	}

	// 操作は、ボブの操作として、行われていない。ボブのログイン状態は、有効なまま残る。
	if got := carol.history(bobTab.me.ID); len(got) != 0 {
		t.Errorf("先の利用者のタブの送信が、ボブの送信として、保管された: %+v", got)
	}
	if b.cookie == "" {
		t.Fatal("ボブの資格が、破棄された")
	}
	bobTab.send(carol.me.ID, id2, "ボブの送信")
	a.browser().login("bob@example.com", secretOf+"bob") // ボブの秘密と、連絡先は、変わっていない
	if s := parseSession(t, b.do("GET", "/api/session", "", nil)); s == nil || s.Me.Handle != "bob_01" {
		t.Errorf("ボブのログイン状態が、残っていない: %+v", s)
	}
	if !strings.Contains(a.logs.String(), "event=session_rejected") {
		t.Errorf("拒否が、記録されていない: %s", a.logs.String())
	}
}

// RL-25: ログイン状態がない要求と、無効なログイン状態を示した要求を、拒否する。応答は、相手の有無に依らない。
func TestOperationsRequireSession(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")

	pending := alice.applyContact("alice-new@example.com")

	type attempt struct{ cookie, mark string }
	attempts := map[string]attempt{
		"資格も、見分ける値もない":    {"", ""},
		"見分ける値だけ":         {"", alice.mark},
		"資格だけ(見分ける値がない)":  {alice.b.cookie, ""},
		"無効な資格":           {"no-such-credential", alice.mark},
		"ほかの利用者の見分ける値":    {alice.b.cookie, bob.mark},
		"利用者のIDを、資格として示す": {alice.me.ID, alice.mark},
	}
	var want *response
	for name, at := range attempts {
		b := a.browser()
		b.cookie = at.cookie
		for op, resp := range map[string]response{
			"相手の特定":            b.post("/api/partner-lookup", at.mark, map[string]string{"handle": "bob_01"}),
			"会話を開く操作":          b.do("GET", messagesPath(bob.me.ID), at.mark, nil),
			"会話を開く操作(居ない)":     b.do("GET", messagesPath(noSuchUser), at.mark, nil),
			"遡る操作":             b.do("GET", messagesPath(bob.me.ID)+"?before=5", at.mark, nil),
			"遡る操作(起点の形式)":      b.do("GET", messagesPath(bob.me.ID)+"?before=x", at.mark, nil),
			"一覧の取得":            b.do("GET", "/api/conversations", at.mark, nil),
			"一覧の続き(起点の形式)":     b.do("GET", "/api/conversations?after=x", at.mark, nil),
			"送信":               b.do("POST", messagesPath(bob.me.ID), at.mark, sendBody(t, id1, "a")),
			"送信(居ない)":          b.do("POST", messagesPath(noSuchUser), at.mark, sendBody(t, id1, "a")),
			"秘密の変更":            (&tab{b: b, mark: at.mark}).changeSecret(secretOf+"alice", validSecret),
			"秘密の変更(形式)":        (&tab{b: b, mark: at.mark}).changeSecret("", "short"),
			"連絡先の変更の求め":        (&tab{b: b, mark: at.mark}).requestContact(secretOf+"alice", "new@example.com"),
			"連絡先の変更の求め(形式)":    (&tab{b: b, mark: at.mark}).requestContact("", "bad"),
			"連絡先の変更の完了":        (&tab{b: b, mark: at.mark}).completeContact(pending),
			"連絡先の変更の完了(資格が無効)": (&tab{b: b, mark: at.mark}).completeContact("wrong"),
			"編集":        (&tab{b: b, mark: at.mark}).editRaw("new_alice", "新しいアリス"),
			"編集(形式)":    (&tab{b: b, mark: at.mark}).editRaw("", ""),
			"編集(項目がない)": b.post("/api/account/profile", at.mark, map[string]string{}),
			"ログアウト":     b.do("POST", "/api/session/logout", at.mark, []byte(`{}`)),
		} {
			if want == nil {
				want = &resp
			}
			if resp.status != 401 || resp.errorCode(t) != "session_invalid" || !resp.same(*want) {
				t.Errorf("%s / %s: 拒否の応答が違う: %d %s", name, op, resp.status, resp.body)
			}
		}
		if status := a.streamStatus(at.cookie, at.mark); status != 401 {
			t.Errorf("%s: 配信の接続が、拒否されていない: %d", name, status)
		}
	}
	if got := bob.history(alice.me.ID); len(got) != 0 {
		t.Errorf("拒否した送信が、保管された: %+v", got)
	}
	// 拒否の後も、アリスのログイン状態は、有効である。秘密と、連絡先は、変わっていない。
	alice.history(bob.me.ID)
	if got := a.browser().login("alice@example.com", secretOf+"alice").me; got != alice.me {
		t.Errorf("拒否した編集で、プロフィールが変わった: %+v", got)
	}
}

// RL-20、RL-21、RL-22: 相手の特定。大文字で入力しても、特定できる。識別名の一部では、特定できない。
// 特定しただけ、会話を開いただけでは、会話は成立せず、相手には、何も届かない。
func TestFindPartner(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	bobStream := bob.stream()

	if got := alice.find("BOB_01"); got != bob.me {
		t.Errorf("大文字の入力で、特定した相手が違う: %+v", got)
	}
	notFound := alice.findRaw("nobody_99")
	if notFound.status != 404 || notFound.errorCode(t) != "partner_not_found" {
		t.Fatalf("居ない利用者への応答が違う: %d %s", notFound.status, notFound.body)
	}
	for _, handle := range []string{"bob", "bob_0", "ob_01", "bob_01x", "bob-01", "bob_01%", "", "ボブ", "bob@example.com"} {
		if resp := alice.findRaw(handle); !resp.same(notFound) {
			t.Errorf("識別名 %q への応答が、居ない場合と違う: %d %s", handle, resp.status, resp.body)
		}
	}
	if resp := alice.findRaw("Alice_01"); resp.status != 422 || resp.errorCode(t) != "partner_is_self" {
		t.Errorf("自分の識別名への応答が違う: %d %s", resp.status, resp.body)
	}

	// 特定と、会話を開く操作では、会話は成立せず、ボブには、何も届かない。
	alice.history(bob.me.ID)
	if got := bob.history(alice.me.ID); len(got) != 0 {
		t.Errorf("特定しただけで、会話が成立した: %+v", got)
	}
	alice.send(bob.me.ID, id1, "最初に届くもの")
	if got := next(t, bobStream); got.Body != "最初に届くもの" {
		t.Errorf("特定、または、会話を開いた時点で、何かが届いた: %+v", got)
	}
	// 既にある会話では、履歴が示される。
	if got := bob.history(bob.find("alice_01").ID); len(got) != 1 {
		t.Errorf("既にある会話の履歴が、示されない: %+v", got)
	}
}

// RL-23、CL-16: 相手の特定は、1時間の間に、30回目を受け付け、31回目を拒否する。居ない利用者と、形式が正しくない識別名も、数える。
func TestFindPartner_Limit(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	handles := []string{"bob_01", "nobody_99", "bad-format", "alice_01"}
	for i := 1; i <= 30; i++ {
		if resp := alice.findRaw(handles[i%len(handles)]); resp.status == 429 {
			t.Fatalf("%d回目が、拒否された", i)
		}
	}
	if resp := alice.findRaw("bob_01"); resp.status != 429 || resp.errorCode(t) != "rate_limited" {
		t.Errorf("31回目が、拒否されていない: %d %s", resp.status, resp.body)
	}
	// 利用者ごとに数える。ほかの利用者と、アリスの、ほかの操作は、影響を受けない。
	bob.find("alice_01")
	alice.history(bob.me.ID)
	// 同じ利用者の、別のブラウザも、同じ数である。
	if resp := a.browser().login("alice@example.com", secretOf+"alice").findRaw("bob_01"); resp.status != 429 {
		t.Errorf("別のブラウザで、上限を逃れた: %d", resp.status)
	}
	a.clock.advance(time.Hour)
	alice.find("bob_01")
	if !strings.Contains(a.logs.String(), "limit=partner_lookup_per_user") || !strings.Contains(a.logs.String(), "user_id="+alice.me.ID) {
		t.Errorf("上限の超過が、記録されていない: %s", a.logs.String())
	}
}

// RL-24: 会話を開く操作と、送信は、相手を指定する値でない値を、存在しない相手と同じ応答で拒否する。
// 相手を指定する値は、誰が特定しても、同じである。
func TestPartnerValueIsNotGuessable(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)

	fromAlice, fromCarol := alice.find("bob_01"), carol.find("bob_01")
	if fromAlice.ID != fromCarol.ID || fromAlice.ID != bob.me.ID {
		t.Errorf("特定した値が、利用者によって違う: %q / %q", fromAlice.ID, fromCarol.ID)
	}
	// 値は、識別名でも、連番でもない。
	if len(fromAlice.ID) != 32 || strings.Contains(fromAlice.ID, "bob") {
		t.Errorf("相手を指定する値の形が違う: %q", fromAlice.ID)
	}

	wantHistory := alice.historyRaw(noSuchUser)
	wantSend := alice.sendRaw(noSuchUser, sendBody(t, id1, "a"))
	if wantHistory.status != 404 || wantSend.status != 404 {
		t.Fatalf("存在しない相手への応答が違う: %d %d", wantHistory.status, wantSend.status)
	}
	for _, guess := range []string{"bob_01", "BOB_01", "bob", "1", "2", "3", "0", strings.ToUpper(bob.me.ID), bob.me.ID[:31], bob.me.ID + "0", "bob@example.com"} {
		if resp := alice.historyRaw(guess); !resp.same(wantHistory) {
			t.Errorf("値 %q: 会話を開く操作への応答が、存在しない相手と違う: %d %s", guess, resp.status, resp.body)
		}
		if resp := alice.sendRaw(guess, sendBody(t, id1, "a")); !resp.same(wantSend) {
			t.Errorf("値 %q: 送信への応答が、存在しない相手と違う: %d %s", guess, resp.status, resp.body)
		}
	}
	if got := bob.history(alice.me.ID); len(got) != 0 {
		t.Errorf("推測した値で、送信できた: %+v", got)
	}
}

// RL-26、RL-27、RL-28: 記録と、応答。
//   - 「記録」の出来事が、発生時刻とともに、記録される。
//   - 記録に、連絡先、秘密、資格は、現れない。改行を含む入力で、記録が、複数の記録に見える形にならない。
//   - 特定の結果、メッセージ、配信、拒否と失敗の応答に、連絡先、秘密、資格は、現れない。
func TestRecordsAndResponsesHideSecrets(t *testing.T) {
	a := startApp(t)
	var bodies []string
	keep := func(resp response) response {
		bodies = append(bodies, resp.body)
		return resp
	}

	applicant := a.browser()
	keep(applicant.requestRegistration("alice@example.com"))
	applicationCredential := credentialIn(t, a.lastGuidance())
	keep(applicant.completeRegistration(applicationCredential, "x", "", "short")) // 入力の検証の拒否
	keep(applicant.completeRegistration(applicationCredential, "alice_01", "アリス", secretOf+"alice"))
	keep(applicant.completeRegistration(applicationCredential, "alice_01", "アリス", secretOf+"alice")) // 資格が無効
	bob := a.user("bob", "ボブ")

	b := a.browser()
	keep(b.loginRaw("alice@example.com", "wrong-secret-00"))
	keep(b.loginRaw("nobody@example.com", "wrong-secret-00"))
	loginResp := keep(b.loginRaw("alice@example.com", secretOf+"alice"))
	alice := &tab{b: b, mark: parseSession(t, loginResp).Mark, me: parseSession(t, loginResp).Me}
	sessionCredential := b.cookie

	bobStream := bob.stream()
	keep(alice.findRaw("bob_01"))
	keep(alice.findRaw("nobody_99"))
	keep(alice.sendRaw(bob.me.ID, sendBody(t, id1, "こんにちは")))
	keep(alice.historyRaw(bob.me.ID))
	delivered := nextFrame(t, bobStream)
	bodies = append(bodies, fmt.Sprintf("%+v", delivered))
	keep(a.browser().do("GET", messagesPath(bob.me.ID), "", nil)) // ログイン状態がない操作の拒否
	keep(b.do("GET", "/api/session", "", nil))

	// 改行を含む入力。記録は、出来事ごとに、1行だけ増える。
	countLines := func() int { return strings.Count(a.logs.String(), "\n") }
	before := countLines()
	forged := "x@example.com\ntime=2026-12-14T00:00:00Z level=INFO msg=出来事を記録した event=login_succeeded user_id=forged"
	keep(a.browser().loginRaw(forged, "secret\nevent=logout"))
	keep(alice.findRaw("bob_01\nevent=logout"))
	if got := countLines() - before; got != 1 {
		t.Errorf("改行を含む入力で、記録の行の数が違う(照合の失敗の、1行だけのはずである): %d", got)
	}
	if strings.Contains(a.logs.String(), "user_id=forged") {
		t.Errorf("入力の内容が、記録に現れた: %s", a.logs.String())
	}

	// 上限の超過。
	for i := 0; i < 61; i++ {
		alice.findRaw("nobody_99")
	}
	keep(alice.findRaw("bob_01"))
	keep(alice.logout())

	// 処理の失敗(保管先を閉じる)。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	for _, resp := range []response{
		keep(a.browser().loginRaw("alice@example.com", secretOf+"alice")),
		keep(a.browser().requestRegistration("carol@example.com")),
		keep(a.browser().completeRegistration(applicationCredential, "carol_01", "キャロル", secretOf+"carol")),
		keep(bob.findRaw("alice_01")),
		keep(bob.logout()),
	} {
		// RL-31: 保管先を使えない場合は、処理の失敗として応え、ログイン状態を与えない。
		if resp.status != 500 || strings.TrimSpace(resp.body) != `{"error":"internal"}` {
			t.Errorf("処理の失敗の応答が違う: %d %s", resp.status, resp.body)
		}
		if len(resp.header.Values("Set-Cookie")) != 0 {
			t.Error("処理の失敗の応答が、Cookie を変えた")
		}
	}

	logs := a.logs.String()
	for _, event := range []string{
		"event=login_succeeded", "event=login_failed", "event=logout", "event=registration_completed",
		"event=session_rejected", "event=rate_limited", "処理に失敗した",
	} {
		if !strings.Contains(logs, event) {
			t.Errorf("出来事 %q が、記録されていない", event)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		if !strings.HasPrefix(line, "time=") {
			t.Errorf("記録に、発生時刻がない: %s", line)
		}
		if strings.Contains(line, "event=") && !strings.Contains(line, "source=198.51.100.") && !strings.Contains(line, "source=127.0.0.1") {
			t.Errorf("記録に、送信元がない: %s", line)
		}
	}
	// 照合の失敗の記録は、アカウントがある場合に、利用者のIDを含む(RL-D7)。
	if !strings.Contains(logs, "event=login_failed source="+b.ip+" user_id="+alice.me.ID) {
		t.Errorf("照合の失敗の記録に、利用者のIDがない: %s", logs)
	}

	hidden := map[string]string{
		"連絡先(アリス)":  "alice@example.com",
		"連絡先(ボブ)":   "bob@example.com",
		"連絡先(居ない)":  "nobody@example.com",
		"連絡先(申し込み)": "carol@example.com",
		"秘密(アリス)":   secretOf + "alice",
		"秘密(誤り)":    "wrong-secret-00",
		"確認のための資格":  applicationCredential,
		"ログイン状態の資格": sessionCredential,
		"ボブの資格":     bob.b.cookie,
		"変換した秘密の形":  "$argon2id$",
		"メッセージの本文":  "こんにちは",
	}
	for name, value := range hidden {
		if value == "" {
			t.Fatalf("%s: テストの値が、空である", name)
		}
		if strings.Contains(logs, value) {
			t.Errorf("記録に、%s が現れた", name)
		}
		if name == "メッセージの本文" {
			continue // 本文は、送信と、履歴の応答に、含まれる
		}
		for _, body := range bodies {
			if strings.Contains(body, value) {
				t.Errorf("応答に、%s が現れた: %s", name, body)
			}
		}
	}
}
