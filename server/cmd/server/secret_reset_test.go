package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// newSecret は、置き換えた後の秘密。テストのための値であり、実際の資格情報では、ない。
const newSecret = "a replaced test passphrase"

const (
	resetInvalidBody  = `{"error":"reset_invalid"}`
	secretInvalidBody = `{"error":"input_invalid","fields":["secret"]}`
)

// want は、応答が、状態コード status と、本体 body であることを確かめる。
func (r response) want(t *testing.T, status int, body string) {
	t.Helper()
	if r.status != status || strings.TrimSpace(r.body) != body {
		t.Errorf("応答が違う: got %d %s, want %d %s", r.status, r.body, status, body)
	}
}

// applyReset は、新しいブラウザから、再設定を申し込み、案内の資格を返す。
func (a *app) applyReset(contact string) string {
	a.t.Helper()
	a.browser().requestReset(contact).want(a.t, 200, `{}`)
	return resetCredentialIn(a.t, a.lastGuidance())
}

// loggedIn は、ブラウザに、有効なログイン状態があるかを返す。
func (b *browser) loggedIn() bool {
	b.a.t.Helper()
	return parseSession(b.a.t, b.do("GET", "/api/session", "", nil)) != nil
}

// wantOnlySecret は、alice が、secret でログインでき、others では、ログインできないことを確かめる。
func (a *app) wantOnlySecret(secret string, others ...string) {
	a.t.Helper()
	for _, other := range others {
		a.browser().loginRaw("alice@example.com", other).want(a.t, 401, `{"error":"login_failed"}`)
	}
	a.browser().login("alice@example.com", secret)
}

// together は、要求を、同時に送り、応答を、渡した順に返す。
func together(requests ...func() response) []response {
	responses := make([]response, len(requests))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, send := range requests {
		wg.Go(func() {
			<-start
			responses[i] = send()
		})
	}
	close(start)
	wg.Wait()
	return responses
}

// SR-01、SR-02、SR-15: 申し込みでは、案内が送られるだけで、何も変わらない。案内の資格で、秘密を置き換えられる。
// 完了は、別の利用者がログインしているブラウザでも行え、ログイン状態を与えず、そのブラウザのログイン状態を、変えない。
// 置き換えた秘密は、起動し直した後も、残る。
func TestSecretReset_Flow(t *testing.T) {
	a := startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	before := len(a.guidances())

	applicant := a.browser()
	applicant.requestReset("ALICE@Example.com").want(t, 200, `{}`)
	if got := len(a.guidances()); got != before+1 {
		t.Fatalf("案内が、1通、書き出されていない: %d", got-before)
	}
	guidance := a.lastGuidance()
	if !strings.Contains(guidance, "To: alice@example.com\n") || strings.Count(guidance, "To: ") != 1 {
		t.Errorf("案内の宛先が違う: %s", guidance)
	}
	if want := "有効期限: " + t0.Add(time.Hour).Format("2006/01/02 15:04") + "(協定世界時)"; !strings.Contains(guidance, want) {
		t.Errorf("案内の有効期限が違う: %s", guidance)
	}
	for _, name := range []string{"alice_01", "アリス"} {
		if strings.Contains(guidance, name) {
			t.Errorf("案内に、識別名、または、表示名がある: %s", guidance)
		}
	}
	credential := resetCredentialIn(t, guidance)

	// 申し込みと、行き先を開くことでは、何も変わらない。
	applicant.checkReset(credential).want(t, 200, `{}`)
	a.wantOnlySecret(secretOf+"alice", newSecret)
	if !alice.b.loggedIn() {
		t.Error("申し込みだけで、ログイン状態が、無効になった")
	}

	// ボブがログインしているブラウザで、完了する。
	resp := bob.b.completeReset(credential, newSecret)
	resp.want(t, 200, `{}`)
	if len(resp.header.Values("Set-Cookie")) != 0 {
		t.Error("完了の応答が、Cookie を変えた")
	}
	if got := bob.b.openTab(); got.me != bob.me || got.mark != bob.mark {
		t.Errorf("完了したブラウザの、ボブのログイン状態が、変わった: %+v", got)
	}
	if alice.b.loggedIn() {
		t.Error("完了の後に、以前のログイン状態が、有効である")
	}
	a.wantOnlySecret(newSecret, secretOf+"alice")
	a.browser().login("bob@example.com", secretOf+"bob") // 変わるのは、アリスの秘密だけである(SR-19)

	a.restart()
	a.wantOnlySecret(newSecret, secretOf+"alice")
	a.browser().completeReset(credential, validSecret).want(t, 422, resetInvalidBody)
}

// SR-03: 登録されていない連絡先と、登録を完了していない連絡先への応答は、登録されている場合と同じである。案内は、送られない。
func TestSecretReset_UnregisteredLooksTheSame(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")
	pending := a.apply("pending@example.com")
	registered := a.browser().requestReset("alice@example.com")
	before := len(a.guidances())

	for _, contact := range []string{"nobody@example.com", "pending@example.com"} {
		if resp := a.browser().requestReset(contact); !resp.same(registered) || resp.status != 200 {
			t.Errorf("%s: 応答が違う: %+v / %+v", contact, resp, registered)
		}
	}
	if got := len(a.guidances()); got != before {
		t.Errorf("登録されていない連絡先に、案内を送った: %d", got-before)
	}
	// 登録の申し込みは、有効なまま残る。
	if resp := a.browser().completeRegistration(pending, "pending_01", "途中の人", validSecret); resp.status != 200 {
		t.Errorf("登録の申し込みが、使えなくなった: %d %s", resp.status, resp.body)
	}
}

// SR-04、SR-05、SR-11: 無効な資格では、何も変わらず、応答は、理由に依らず、同じであり、入力の検証の結果を示さない。
// 1時間の直前までは、使える。期限を過ぎた資格を消した後も、応答は、変わらない。
func TestSecretReset_InvalidCredentials(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	a.register("bob", "ボブ")
	a.register("carol", "キャロル")

	replaced := a.applyReset("alice@example.com")
	expiring := a.applyReset("alice@example.com")
	used := a.applyReset("bob@example.com")
	a.browser().completeReset(used, newSecret).want(t, 200, `{}`)
	justInTime := a.applyReset("carol@example.com")

	a.clock.advance(time.Hour - time.Nanosecond)
	a.browser().checkReset(expiring).want(t, 200, `{}`)
	a.browser().completeReset(justInTime, newSecret).want(t, 200, `{}`)
	a.clock.advance(time.Nanosecond)

	wantInvalid := func() {
		t.Helper()
		for name, credential := range map[string]string{
			"1時間が経った": expiring, "使用済み": used, "後の申し込みで使えなくなった": replaced, "正しくない": "wrong", "空": "",
		} {
			for _, resp := range []response{
				a.browser().checkReset(credential),
				a.browser().completeReset(credential, newSecret),
				a.browser().completeReset(credential, "short"),
				a.browser().completeReset(credential, secretOf+"alice"), // 以前の秘密と同じ
			} {
				if resp.status != 422 || strings.TrimSpace(resp.body) != resetInvalidBody {
					t.Errorf("%s: 応答が違う: %d %s", name, resp.status, resp.body)
				}
			}
		}
	}
	wantInvalid()
	a.runSweep()
	wantInvalid()

	if !alice.b.loggedIn() {
		t.Error("無効な資格で、ログイン状態が、無効になった")
	}
	a.wantOnlySecret(secretOf+"alice", newSecret)
	// 申し込み直せる。
	a.browser().completeReset(a.applyReset("alice@example.com"), newSecret).want(t, 200, `{}`)
}

// SR-06: 入力の検証。拒否では、何も変わらず、同じ案内のまま、入力し直せる。
func TestSecretReset_Validation(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	before := len(a.guidances())
	for _, contact := range []string{"", "not-a-contact", "a@@example.com"} {
		a.browser().requestReset(contact).want(t, 422, `{"error":"contact_invalid"}`)
	}
	if got := len(a.guidances()); got != before {
		t.Errorf("正しくない連絡先に、案内を送った: %d", got-before)
	}

	credential := a.applyReset("alice@example.com")
	for name, secret := range map[string]string{
		"9文字": "123456789", "129文字": strings.Repeat("a", 129), "U+007F": "abcdefghij\x7f", "ASCII でない": "パスワードとして長い文字列",
		"以前の秘密と同じ": secretOf + "alice",
	} {
		resp := a.browser().completeReset(credential, secret)
		if resp.status != 422 || strings.TrimSpace(resp.body) != secretInvalidBody {
			t.Errorf("%s: 応答が違う: %d %s", name, resp.status, resp.body)
		}
	}
	if !alice.b.loggedIn() {
		t.Error("検証の拒否で、ログイン状態が、無効になった")
	}
	a.browser().checkReset(credential).want(t, 200, `{}`)

	shortest, longest := "0123456789", strings.Repeat("z", 128)
	a.browser().completeReset(credential, shortest).want(t, 200, `{}`)
	a.wantOnlySecret(shortest, secretOf+"alice")
	a.browser().completeReset(a.applyReset("alice@example.com"), longest).want(t, 200, `{}`)
	a.wantOnlySecret(longest, shortest)
}

// SR-07: 宛先ごとの上限。登録されていない連絡先でも、同じである。登録の申し込みとは、別に数える。
func TestSecretReset_LimitPerContact(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス") // 登録の申し込みを、1回、数えている

	for _, contact := range []string{"alice@example.com", "nobody@example.com"} {
		registered := contact == "alice@example.com"
		// 登録の申し込みが、上限に達していても、再設定を申し込める。
		for a.browser().requestRegistration(contact).status != 429 {
		}
		a.browser().requestReset(contact).want(t, 200, `{}`)
		a.clock.advance(time.Hour)
		for range 4 {
			a.browser().requestReset(contact).want(t, 200, `{}`)
		}
		fifth, before := a.lastGuidance(), len(a.guidances())
		a.browser().requestReset(strings.ToUpper(contact)).want(t, 429, `{"error":"rate_limited"}`)
		if len(a.guidances()) != before {
			t.Errorf("%s: 拒否した申し込みで、案内を送った", contact)
		}
		if registered {
			// 以前の資格は、有効なまま残る。
			a.browser().checkReset(resetCredentialIn(t, fifth)).want(t, 200, `{}`)
		}
		a.clock.advance(23*time.Hour - time.Nanosecond)
		a.browser().requestReset(contact).want(t, 429, `{"error":"rate_limited"}`)
		a.clock.advance(time.Nanosecond)
		a.browser().requestReset(contact).want(t, 200, `{}`)
	}

	// 逆に、再設定の申し込みが、上限に達していても、登録を申し込める。
	for range 5 {
		a.browser().requestReset("newcomer@example.com").want(t, 200, `{}`)
	}
	a.browser().requestReset("newcomer@example.com").want(t, 429, `{"error":"rate_limited"}`)
	a.browser().requestRegistration("newcomer@example.com").want(t, 200, `{}`)
	if !strings.Contains(a.logs.String(), "limit=secret_reset_request_per_contact") {
		t.Errorf("上限の超過が、記録されていない: %s", a.logs.String())
	}
}

// SR-07: 送信元ごとの上限。正しくない連絡先は、数えない。登録の申し込みとは、別に数える。完了は、数えない。
func TestSecretReset_LimitPerSource(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")
	b := a.browser()
	for i := range 20 {
		b.requestReset("not-a-contact").want(t, 422, `{"error":"contact_invalid"}`)
		b.requestRegistration(fmt.Sprintf("user%d@example.com", i)).want(t, 200, `{}`)
		b.requestReset(fmt.Sprintf("user%d@example.com", i)).want(t, 200, `{}`)
	}
	b.requestReset("alice@example.com").want(t, 429, `{"error":"rate_limited"}`)
	if !strings.Contains(a.logs.String(), "limit=secret_reset_request_per_source") {
		t.Errorf("上限の超過が、記録されていない: %s", a.logs.String())
	}

	// ほかの送信元は、受け付ける。上限に達した送信元からも、完了は、何度でも試せる。
	credential := a.applyReset("alice@example.com")
	for range 40 {
		b.completeReset("wrong", newSecret).want(t, 422, resetInvalidBody)
		b.completeReset(credential, "short").want(t, 422, secretInvalidBody)
	}
	b.completeReset(credential, newSecret).want(t, 200, `{}`)
	a.clock.advance(time.Hour)
	b.requestReset("alice@example.com").want(t, 200, `{}`)
}

const (
	subjectSecretResetJa = "パスワードの再設定のご案内"
	subjectSecretResetEn = "Instructions for resetting your password"
)

// SR-08: 案内は、申し込みに添えた表示言語で書かれる。ない場合と、対応する言語でない場合は、英語になり、値は、どこにも現れない。
func TestSecretReset_GuidanceLanguage(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")

	a.browser().requestResetIn("alice@example.com", "ja").want(t, 200, `{}`)
	if g := a.lastGuidance(); subjectOf(t, g) != subjectSecretResetJa || !strings.Contains(g, "有効期限: 2026/12/14 05:05(協定世界時)") {
		t.Errorf("日本語の案内が違う: %s", g)
	}
	a.browser().requestResetIn("alice@example.com", "en").want(t, 200, `{}`)
	english := a.lastGuidance()
	if subjectOf(t, english) != subjectSecretResetEn || !strings.Contains(english, "Valid until: Dec 14, 2026, 5:05 AM (Coordinated Universal Time, UTC)") {
		t.Errorf("英語の案内が違う: %s", english)
	}

	long := strings.Repeat("x", 99) + "Z"
	tricky := "ja\n<script>alert(1)</script>&\"\x1b[31m"
	for i, v := range []any{"fr", "JA", "ja-JP", "", long, tricky, 1, true, []any{"ja"}, map[string]any{"code": "ja"}, nil} {
		// 宛先ごとの上限と、有効期限の表記が、変わらないように、連絡先を替える。
		name := fmt.Sprintf("user%02d", i)
		a.register(name, "利用者")
		a.browser().requestResetIn(name+"@example.com", v).want(t, 200, `{}`)
		if got, want := withoutVariable(t, a.lastGuidance()), withoutVariable(t, english); got != want {
			t.Errorf("%v: 案内が、英語を添えた場合と違う:\n%s\nwant:\n%s", v, got, want)
		}
	}
	a.browser().post("/api/secret-resets", "", map[string]any{"contact": "alice@example.com"}).want(t, 200, `{}`)
	if got, want := withoutVariable(t, a.lastGuidance()), withoutVariable(t, english); got != want {
		t.Errorf("表示言語がない申し込みの案内が違う: %s", got)
	}
	everything := a.logs.String() + strings.Join(a.guidances(), "\n")
	for _, v := range []string{long, "<script>", "\x1b[31m"} {
		if strings.Contains(everything, v) {
			t.Errorf("添えた値が、ログ、または、案内に現れた: %q", v)
		}
	}
}

// SR-09: 案内の送信に失敗しても、応答は、同じである。失敗は、言語とともに、記録される。
func TestSecretReset_GuidanceFailureIsHidden(t *testing.T) {
	// 登録では、案内を書き出せる場所を使い、その後、書けない場所に替えて、起動し直す。
	a := startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
	a.register("alice", "アリス")
	a.guidanceDir = filepath.Join(t.TempDir(), "missing")
	a.restart()

	for _, language := range []string{"ja", "en"} {
		a.browser().requestResetIn("alice@example.com", language).want(t, 200, `{}`)
		found := false
		for _, line := range strings.Split(a.logs.String(), "\n") {
			found = found || strings.Contains(line, "event=guidance_failed") && strings.Contains(line, "language="+language)
		}
		if !found {
			t.Errorf("案内の送信の失敗の記録に、language=%s がない: %s", language, a.logs.String())
		}
	}
	if strings.Contains(a.logs.String(), "alice@example.com") {
		t.Errorf("記録に、連絡先が現れた: %s", a.logs.String())
	}
}

// SR-10: 再設定の完了で、ログインの失敗の、連絡先ごとの数が消える。送信元ごとの数は、消えない。
func TestSecretReset_ClearsLoginFailuresOfContact(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")
	b := a.browser()
	for range 10 {
		b.loginRaw("alice@example.com", "wrong-secret-00").want(t, 401, `{"error":"login_failed"}`)
	}
	for range 20 {
		b.loginRaw("bad-format", "x").want(t, 401, `{"error":"login_failed"}`)
	}
	a.browser().loginRaw("alice@example.com", secretOf+"alice").want(t, 429, `{"error":"rate_limited"}`)

	b.completeReset(a.applyReset("alice@example.com"), newSecret).want(t, 200, `{}`)
	a.browser().login("alice@example.com", newSecret)
	b.loginRaw("alice@example.com", newSecret).want(t, 429, `{"error":"rate_limited"}`)
}

// SR-15: 再設定の時点で、その利用者の、すべてのログイン状態が、無効になり、接続中のタブに、知らせが届く。
// 完了したブラウザのログイン状態と、写し取った資格も、使えない。ほかの利用者には、及ばない。
func TestSecretReset_InvalidatesAllSessions(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	second := a.browser().login("alice@example.com", secretOf+"alice")
	firstStream, secondStream, bobStream := alice.stream(), second.stream(), bob.stream()
	idle := alice.b.openTab() // 配信の接続がなく、知らせが届かないタブ(SR-24)
	stolen := &browser{a: a, ip: "203.0.113.9", cookie: second.b.cookie}

	second.b.completeReset(a.applyReset("alice@example.com"), newSecret).want(t, 200, `{}`)
	wantNoticeThenClosed(t, firstStream)
	wantNoticeThenClosed(t, secondStream)

	for name, tb := range map[string]*tab{"1つ目": alice, "完了したブラウザ": second, "知らせが届かないタブ": idle, "写し取った資格": {b: stolen, mark: second.mark}} {
		if resp := tb.historyRaw(bob.me.ID); resp.status != 401 || resp.errorCode(t) != "session_invalid" {
			t.Errorf("%s: 無効になっていない: %d %s", name, resp.status, resp.body)
		}
		if status := a.streamStatus(tb.b.cookie, tb.mark); status != 401 {
			t.Errorf("%s: 配信の接続を開けた: %d", name, status)
		}
	}

	again := a.browser().login("alice@example.com", newSecret)
	again.send(bob.me.ID, id2, "再設定の後")
	if got := next(t, bobStream); got.Body != "再設定の後" {
		t.Errorf("ボブのタブに、届かない: %+v", got)
	}
}

// SR-18: 再設定で、接続中のログイン状態が、すべて無効になると、相手には、時間の経過を待たずに、オフラインが届く。
func TestSecretReset_PresenceGoesOffline(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()
	alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	a.browser().completeReset(a.applyReset("alice@example.com"), newSecret).want(t, 200, `{}`)
	wantPresence(t, watching, alice.me.ID, false)
	wantShown(t, bob, alice.me.ID, false)
}

// SR-05: 同じ資格での、同時の2つの完了は、一方だけが成り立ち、もう一方は、無効な資格として、拒否される。
// 一方が、以前の秘密と同じ場合は、もう一方だけが成り立ち、同じであると示されるのは、置き換えの前に限る。
func TestSecretReset_ConcurrentCompletions(t *testing.T) {
	a := startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
	a.register("alice", "アリス")
	current := secretOf + "alice"
	for round := range 4 {
		credential := a.applyReset("alice@example.com")
		secrets := []string{fmt.Sprintf("first-secret-%d", round), fmt.Sprintf("second-secret-%d", round)}
		b1, b2 := a.browser(), a.browser()
		got := together(
			func() response { return b1.completeReset(credential, secrets[0]) },
			func() response { return b2.completeReset(credential, secrets[1]) },
		)
		won := 0
		if got[1].status == 200 {
			won = 1
		}
		got[won].want(t, 200, `{}`)
		got[1-won].want(t, 422, resetInvalidBody)
		a.wantOnlySecret(secrets[won], secrets[1-won], current)
		current = secrets[won]
		a.clock.advance(24 * time.Hour)
	}

	credential := a.applyReset("alice@example.com")
	b1, b2 := a.browser(), a.browser()
	got := together(
		func() response { return b1.completeReset(credential, current) },
		func() response { return b2.completeReset(credential, newSecret) },
	)
	got[1].want(t, 200, `{}`)
	if body := strings.TrimSpace(got[0].body); got[0].status != 422 || body != secretInvalidBody && body != resetInvalidBody {
		t.Errorf("以前の秘密と同じ完了の応答が違う: %d %s", got[0].status, got[0].body)
	}
	a.wantOnlySecret(newSecret, current)
}

// SR-17: 再設定と同時に、以前の秘密でログインしても、そのログイン状態は、有効に残らない。
func TestSecretReset_ConcurrentLogin(t *testing.T) {
	a := startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
	a.register("alice", "アリス")
	current := secretOf + "alice"
	for round := range 5 {
		credential := a.applyReset("alice@example.com")
		secret := fmt.Sprintf("reset-secret-%d", round)
		resetter, b1, b2 := a.browser(), a.browser(), a.browser()
		got := together(
			func() response { return resetter.completeReset(credential, secret) },
			func() response { return b1.loginRaw("alice@example.com", current) },
			func() response { return b2.loginRaw("alice@example.com", current) },
		)
		got[0].want(t, 200, `{}`)
		wantOldLoginsGone(t, got[1:], b1, b2)
		a.wantOnlySecret(secret, current)
		current = secret
		a.clock.advance(24 * time.Hour)
	}
}

// wantOldLoginsGone は、置き換えと同時の、以前の秘密でのログインが、拒否されたか、得たログイン状態が、既に無効であることを確かめる。
func wantOldLoginsGone(t *testing.T, responses []response, browsers ...*browser) {
	t.Helper()
	for i, resp := range responses {
		if resp.status != 200 {
			resp.want(t, 401, `{"error":"login_failed"}`)
		}
		if browsers[i].loggedIn() {
			t.Errorf("以前の秘密によるログイン状態が、残った: %d", resp.status)
		}
	}
}
