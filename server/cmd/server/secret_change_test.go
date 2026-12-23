package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const mismatchBody = `{"error":"secret_mismatch"}`

// SR-12、SR-16: 秘密を変えると、ほかの端末のログイン状態だけが、無効になる。操作したブラウザのタブは、そのまま使え、
// 資格と有効期限は、変わらない。変えた秘密は、起動し直した後も、残る。
func TestSecretChange_Flow(t *testing.T) {
	a := startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
	alice, bob := pair(a)
	otherTab := alice.b.openTab()
	other := a.browser().login("alice@example.com", secretOf+"alice")
	stream, tabStream, otherStream := alice.stream(), otherTab.stream(), other.stream()
	a.clock.advance(24 * time.Hour)

	cookie := alice.b.cookie
	resp := alice.changeSecret(secretOf+"alice", newSecret)
	resp.want(t, 200, `{}`)
	if len(resp.header.Values("Set-Cookie")) != 0 || alice.b.cookie != cookie {
		t.Error("変更で、操作したブラウザの資格が、変わった")
	}
	wantNoticeThenClosed(t, otherStream)
	if got := other.historyRaw(bob.me.ID); got.status != 401 || got.errorCode(t) != "session_invalid" {
		t.Errorf("ほかの端末が、使える: %d %s", got.status, got.body)
	}

	otherTab.send(bob.me.ID, id2, "変更の後")
	if got := next(t, stream); got.Body != "変更の後" {
		t.Errorf("操作したタブに、届かない: %+v", got)
	}
	if got := next(t, tabStream); got.Body != "変更の後" {
		t.Errorf("同じブラウザのタブに、届かない: %+v", got)
	}
	a.wantOnlySecret(newSecret, secretOf+"alice")

	a.restart()
	a.wantOnlySecret(newSecret, secretOf+"alice")
	// 有効期限は、ログインから14日のままである。
	a.clock.advance(13*24*time.Hour - time.Nanosecond)
	alice.history(bob.me.ID)
	a.clock.advance(time.Nanosecond)
	if got := alice.historyRaw(bob.me.ID); got.status != 401 {
		t.Errorf("変更で、有効期限が延びた: %d", got.status)
	}
}

// SR-13: 現在の秘密が違う変更は、拒否され、15分の間に10回に達すると、11回目は、正しくても、拒否される。
// 上限に達していても、ログインでき、ログイン状態は、変わらない。
func TestSecretChange_Limit(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	other := a.browser().login("alice@example.com", secretOf+"alice")

	// 利用者ごとに数えるため、どのブラウザからの失敗も、同じ数になる。129文字以上も、数える。
	for i := range 5 {
		alice.changeSecret("wrong-secret-00", newSecret).want(t, 422, mismatchBody)
		if i == 0 {
			a.clock.advance(time.Minute)
		}
		other.changeSecret(strings.Repeat("a", 129), newSecret).want(t, 422, mismatchBody)
	}
	alice.changeSecret(secretOf+"alice", newSecret).want(t, 429, `{"error":"rate_limited"}`)
	alice.changeSecret("wrong-secret-00", newSecret).want(t, 429, `{"error":"rate_limited"}`)
	if !alice.b.loggedIn() || !other.b.loggedIn() {
		t.Error("変更の失敗で、ログイン状態が、無効になった")
	}
	a.wantOnlySecret(secretOf+"alice", newSecret)
	if !strings.Contains(a.logs.String(), "limit=secret_change_failure_per_user") {
		t.Errorf("上限の超過が、記録されていない: %s", a.logs.String())
	}

	a.clock.advance(14*time.Minute - time.Nanosecond)
	alice.changeSecret(secretOf+"alice", newSecret).want(t, 429, `{"error":"rate_limited"}`)
	a.clock.advance(time.Nanosecond)
	alice.changeSecret(secretOf+"alice", newSecret).want(t, 200, `{}`)
	a.wantOnlySecret(newSecret, secretOf+"alice")
}

// SR-13: 変更の成功で、失敗の数が消える。ログインの失敗が、上限に達していても、変更でき、変更は、その数を消さない。
func TestSecretChange_CountsAreSeparateAndReset(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	for range 10 {
		a.browser().loginRaw("alice@example.com", "wrong-secret-00").want(t, 401, `{"error":"login_failed"}`)
	}
	for range 9 {
		alice.changeSecret("wrong-secret-00", newSecret).want(t, 422, mismatchBody)
	}
	alice.changeSecret(secretOf+"alice", newSecret).want(t, 200, `{}`)
	// 数が消えていなければ、次の失敗で、10回に達し、その次は、上限の拒否になる。
	for range 2 {
		alice.changeSecret("wrong-secret-00", validSecret).want(t, 422, mismatchBody)
	}
	a.browser().loginRaw("alice@example.com", newSecret).want(t, 429, `{"error":"rate_limited"}`)
}

// SR-14: 新しい秘密の検証。応答は、現在の秘密の正否に依らず、失敗として数えない。
func TestSecretChange_Validation(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	for name, secret := range map[string]string{
		"9文字": "123456789", "129文字": strings.Repeat("a", 129), "U+007F": "abcdefghij\x7f", "ASCII でない": "パスワードとして長い文字列",
	} {
		for _, current := range []string{secretOf + "alice", "wrong-secret-00", ""} {
			resp := alice.changeSecret(current, secret)
			if resp.status != 422 || strings.TrimSpace(resp.body) != secretInvalidBody {
				t.Errorf("%s: 応答が違う: %d %s", name, resp.status, resp.body)
			}
		}
	}
	for _, same := range []string{secretOf + "alice", "wrong-secret-00"} {
		alice.changeSecret(same, same).want(t, 422, secretInvalidBody)
	}
	a.wantOnlySecret(secretOf+"alice", "wrong-secret-00")

	// 14回の拒否は、数えられていない。
	shortest, longest := "0123456789", strings.Repeat("z", 128)
	alice.changeSecret(secretOf+"alice", shortest).want(t, 200, `{}`)
	alice.changeSecret(shortest, longest).want(t, 200, `{}`)
	a.wantOnlySecret(longest, shortest)
}

// SR-19: 変わるのは、ログイン状態から決めた利用者の秘密だけである。ほかの利用者を指す値を添えても、使われない。
// ログイン状態がない、または、無効な要求の拒否は、TestOperationsRequireSession と TestStaleTabAfterAnotherUserLogsIn が確かめる。
func TestSecretOperations_IgnoreOtherUserInBody(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	extra := map[string]string{
		"userId": bob.me.ID, "user": bob.me.ID, "handle": "bob_01", "contact": "bob@example.com",
		"currentSecret": secretOf + "alice", "newSecret": newSecret,
	}
	alice.do("POST", "/api/account/secret", jsonBody(t, extra)).want(t, 200, `{}`)
	a.wantOnlySecret(newSecret, secretOf+"alice")

	extra["credential"], extra["secret"] = a.applyReset("alice@example.com"), validSecret
	a.browser().post("/api/secret-resets/complete", "", extra).want(t, 200, `{}`)
	a.wantOnlySecret(validSecret, newSecret)

	a.browser().login("bob@example.com", secretOf+"bob")
	if !bob.b.loggedIn() {
		t.Error("ほかの利用者のログイン状態が、無効になった")
	}
}

// SR-18: 2つの端末の一方で変更しても、オンラインのままであり、相手に、変化は届かない。
func TestSecretChange_PresenceStaysOnline(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()
	alice.stream()
	wantPresence(t, watching, alice.me.ID, true)
	otherStream := a.browser().login("alice@example.com", secretOf+"alice").stream()

	alice.changeSecret(secretOf+"alice", newSecret).want(t, 200, `{}`)
	wantNoticeThenClosed(t, otherStream)
	wantNoPresence(t, watching, alice, bob, id2)
	wantShown(t, bob, alice.me.ID, true)
}

// SR-17: 2つの端末からの、同時の変更は、一方だけが成り立つ。有効に残るのは、その端末のログイン状態だけである。
// 同時に行われた、以前の秘密でのログインも、有効なログイン状態を残さない。
func TestSecretChange_Concurrent(t *testing.T) {
	a := startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
	a.register("alice", "アリス")
	current := secretOf + "alice"
	for round := range 5 {
		tabs := []*tab{a.browser().login("alice@example.com", current), a.browser().login("alice@example.com", current)}
		secrets := []string{fmt.Sprintf("first-secret-%d", round), fmt.Sprintf("second-secret-%d", round)}
		visitor := a.browser()
		got := together(
			func() response { return tabs[0].changeSecret(current, secrets[0]) },
			func() response { return tabs[1].changeSecret(current, secrets[1]) },
			func() response { return visitor.loginRaw("alice@example.com", current) },
		)
		won := 0
		if got[1].status == 200 {
			won = 1
		}
		lost := 1 - won
		got[won].want(t, 200, `{}`)
		// 後の要求は、ログイン状態の判定が、置き換えの前であれば、照合で、後であれば、ログイン状態で、拒否される。
		if code := got[lost].errorCode(t); code != "secret_mismatch" && code != "session_invalid" {
			t.Errorf("成り立たなかった変更の応答が違う: %d %s", got[lost].status, got[lost].body)
		}
		if !tabs[won].b.loggedIn() || tabs[lost].b.loggedIn() {
			t.Errorf("有効に残るログイン状態が違う: %v %v", tabs[won].b.loggedIn(), tabs[lost].b.loggedIn())
		}
		wantOldLoginsGone(t, got[2:], visitor)
		a.wantOnlySecret(secrets[won], secrets[lost], current)
		current = secrets[won]
	}
}

// SR-20、SR-21、SR-22、SR-24: 記録と、応答。
//   - 出来事が、発生時刻と、送信元とともに、記録される。連絡先、秘密、資格は、記録と、応答に、現れない。
//   - 記録の区切りや、問い合わせとして解釈されうる入力が、そのように解釈されない。
//   - 処理の失敗の応答は、符号だけであり、秘密は、置き換わらない。
func TestSecretOperations_RecordsAndResponses(t *testing.T) {
	a := startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
	a.register("alice", "アリス")
	var bodies []string
	keep := func(resp response) response {
		bodies = append(bodies, resp.body)
		return resp
	}

	credential := a.applyReset("alice@example.com")
	b := a.browser()
	keep(b.completeReset(credential, "short"))
	keep(b.completeReset(credential, newSecret)).want(t, 200, `{}`)
	alice := a.browser().login("alice@example.com", newSecret)
	keep(alice.changeSecret("wrong-secret-00", validSecret)).want(t, 422, mismatchBody)
	keep(alice.changeSecret(newSecret, validSecret)).want(t, 200, `{}`)
	expired := a.applyReset("alice@example.com")
	a.clock.advance(time.Hour)
	keep(b.checkReset(expired)).want(t, 422, resetInvalidBody)
	keep(b.completeReset(expired, newSecret)).want(t, 422, resetInvalidBody)

	// 期限を過ぎた資格の拒否には、利用者のIDを添える。引けない資格の拒否には、添えない。
	for _, line := range []string{
		"event=secret_reset_completed source=" + b.ip + " user_id=" + alice.me.ID,
		"event=secret_reset_rejected source=" + b.ip + " user_id=" + alice.me.ID,
		"event=secret_changed source=" + alice.b.ip + " user_id=" + alice.me.ID,
		"event=secret_change_failed source=" + alice.b.ip + " user_id=" + alice.me.ID,
	} {
		if !strings.Contains(a.logs.String(), line) {
			t.Errorf("出来事 %q が、記録されていない: %s", line, a.logs.String())
		}
	}

	// 解釈されうる入力。記録は、出来事ごとに、1行だけ増える。
	before := strings.Count(a.logs.String(), "\n")
	for _, hostile := range []string{"x\nevent=logout user_id=forged", "' OR '1'='1", "'; DROP TABLE secret_resets; --", "<script>alert(1)</script>"} {
		keep(b.requestReset(hostile)).want(t, 422, `{"error":"contact_invalid"}`)
		keep(b.checkReset(hostile)).want(t, 422, resetInvalidBody)
		keep(b.completeReset(hostile, hostile)).want(t, 422, resetInvalidBody)
		keep(alice.changeSecret(hostile, newSecret)).want(t, 422, mismatchBody)
	}
	if got := strings.Count(a.logs.String(), "\n") - before; got != 12 {
		t.Errorf("記録の行の数が違う(拒否ごとに、1行のはずである): %d", got)
	}
	if strings.Contains(a.logs.String(), "forged") {
		t.Errorf("入力の内容が、記録に現れた: %s", a.logs.String())
	}
	// 記号を含む秘密は、入力の通りに、使える。
	const symbols = "' OR '1'='1; <b>--"
	keep(alice.changeSecret(validSecret, symbols)).want(t, 200, `{}`)
	a.wantOnlySecret(symbols, validSecret)

	// 処理の失敗(保管先を閉じる)。
	pending := a.applyReset("alice@example.com")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	for _, resp := range []response{
		keep(b.requestReset("alice@example.com")), keep(b.checkReset(pending)), keep(b.completeReset(pending, newSecret)),
		keep(alice.changeSecret(symbols, newSecret)),
	} {
		resp.want(t, 500, `{"error":"internal"}`)
	}
	a.restart()
	a.wantOnlySecret(symbols, newSecret)
	if !alice.b.loggedIn() {
		t.Error("処理の失敗で、ログイン状態が、無効になった")
	}
	a.browser().checkReset(pending).want(t, 200, `{}`)

	logs := a.logs.String()
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		if !strings.HasPrefix(line, "time=") || strings.Contains(line, "event=") && !strings.Contains(line, "source=") {
			t.Errorf("記録に、発生時刻、または、送信元がない: %s", line)
		}
	}
	for name, value := range map[string]string{
		"連絡先": "alice@example.com", "以前の秘密": secretOf + "alice", "再設定した秘密": newSecret, "変更した秘密": validSecret,
		"誤った秘密": "wrong-secret-00", "使用済みの資格": credential, "期限を過ぎた資格": expired, "使っていない資格": pending,
		"ログイン状態の資格": alice.b.cookie, "変換した秘密の形": "$argon2id$",
	} {
		if strings.Contains(logs, value) {
			t.Errorf("記録に、%s が現れた", name)
		}
		if strings.Contains(strings.Join(bodies, "\n"), value) {
			t.Errorf("応答に、%s が現れた", name)
		}
	}
}
