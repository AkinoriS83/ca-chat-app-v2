package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// validSecret は、検証を通る秘密。テストのための値であり、実際の資格情報では、ない。
const validSecret = "a valid test passphrase"

// apply は、新しいブラウザから、登録を申し込み、案内の資格を返す。
func (a *app) apply(contact string) string {
	a.t.Helper()
	if resp := a.browser().requestRegistration(contact); resp.status != 200 {
		a.t.Fatalf("申し込めなかった: %d %s", resp.status, resp.body)
	}
	return credentialIn(a.t, a.lastGuidance())
}

// RL-32、RL-01、RL-02: 新しい保管先では、誰も、ログインできない。申し込みでは、案内が書き出されるだけで、アカウントは、できない。
// 完了の後に、ログインできる。完了では、ログイン状態は、与えられない。
func TestRegistrationFlow(t *testing.T) {
	a := startApp(t)
	bob := a.user("bob", "ボブ")

	// 登録の前は、どの連絡先でも、ログインできない。
	for _, contact := range []string{"alice@example.com", "admin@example.com", "root@localhost.localdomain"} {
		if resp := a.browser().loginRaw(contact, validSecret); resp.status != 401 || resp.errorCode(t) != "login_failed" {
			t.Errorf("登録していない連絡先 %q で、ログインできた: %d %s", contact, resp.status, resp.body)
		}
	}

	before := len(a.guidances())
	applicant := a.browser()
	resp := applicant.requestRegistration("alice@example.com")
	if resp.status != 200 || strings.TrimSpace(resp.body) != `{}` {
		t.Fatalf("申し込みの応答が違う: %d %s", resp.status, resp.body)
	}
	if got := len(a.guidances()); got != before+1 {
		t.Fatalf("案内が、1通、書き出されていない: %d", got-before)
	}
	guidance := a.lastGuidance()
	if !strings.Contains(guidance, "宛先: alice@example.com\n") || strings.Count(guidance, "宛先: ") != 1 {
		t.Errorf("案内の宛先が違う: %s", guidance)
	}
	// 有効期限は、申し込みから、24時間である(協定世界時)。
	if want := "有効期限: " + t0.Add(24*time.Hour).Format("2006-01-02 15:04") + "(協定世界時)"; !strings.Contains(guidance, want) {
		t.Errorf("案内の有効期限が違う: %s", guidance)
	}
	credential := credentialIn(t, guidance)

	// 完了の前は、ログインできず、入力しようとしている識別名は、特定されない。
	if resp := a.browser().loginRaw("alice@example.com", validSecret); resp.status != 401 {
		t.Errorf("完了の前に、ログインできた: %d", resp.status)
	}
	if resp := bob.findRaw("alice_01"); resp.status != 404 {
		t.Errorf("完了の前に、識別名が特定された: %d %s", resp.status, resp.body)
	}
	if resp := applicant.checkRegistration(credential); resp.status != 200 {
		t.Errorf("有効な資格が、無効とされた: %d %s", resp.status, resp.body)
	}

	// 申し込んだブラウザとは、別のブラウザで、完了する。
	completer := a.browser()
	resp = completer.completeRegistration(credential, "alice_01", "アリス", validSecret)
	if resp.status != 200 || strings.TrimSpace(resp.body) != `{}` {
		t.Fatalf("完了の応答が違う: %d %s", resp.status, resp.body)
	}
	if len(resp.header.Values("Set-Cookie")) != 0 || completer.cookie != "" {
		t.Error("完了で、ログイン状態が与えられた")
	}
	if s := parseSession(t, completer.do("GET", "/api/session", "", nil)); s != nil {
		t.Errorf("完了したブラウザが、ログインしている: %+v", s)
	}

	// RL-12: ログインすると、本人のプロフィールが返り、特定、会話を開く操作、送信ができる。連絡先の大文字と小文字は、区別されない。
	alice := a.browser().login("ALICE@Example.COM", validSecret)
	if alice.me.Handle != "alice_01" || alice.me.DisplayName != "アリス" || len(alice.me.ID) != 32 {
		t.Errorf("本人のプロフィールが違う: %+v", alice.me)
	}
	found := alice.find("bob_01")
	if found != bob.me {
		t.Errorf("特定した相手が違う: %+v", found)
	}
	if got := alice.history(found.ID); len(got) != 0 {
		t.Errorf("成立していない会話に、メッセージがある: %+v", got)
	}
	if sent := alice.send(found.ID, id1, "はじめまして"); sent.SenderID != alice.me.ID || sent.PartnerID != bob.me.ID {
		t.Errorf("送信の結果が違う: %+v", sent)
	}

	// RL-08: 使用済みの資格では、完了できない。
	if resp := a.browser().completeRegistration(credential, "alice_02", "アリス2", validSecret); resp.status != 422 || resp.errorCode(t) != "registration_invalid" {
		t.Errorf("使用済みの資格で、完了できた: %d %s", resp.status, resp.body)
	}
	if resp := a.browser().checkRegistration(credential); resp.status != 422 || resp.errorCode(t) != "registration_invalid" {
		t.Errorf("使用済みの資格が、有効とされた: %d %s", resp.status, resp.body)
	}
}

// RL-03、RL-06: 登録済みの連絡先での申し込みへの応答は、登録されていない場合と、同じである。案内は、資格を含まない。
// 大文字と小文字だけが違う連絡先は、登録済みとして扱う。既存のアカウントは、変わらない。
func TestRegistration_AlreadyRegistered(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")

	fresh := a.browser().requestRegistration("newcomer@example.com")
	again := a.browser().requestRegistration("Alice@EXAMPLE.com")
	if !again.same(fresh) || again.status != 200 {
		t.Errorf("登録済みの連絡先への応答が違う: %+v / %+v", again, fresh)
	}
	guidance := a.lastGuidance()
	if !strings.Contains(guidance, "宛先: alice@example.com\n") || !strings.Contains(guidance, "既に登録されています") {
		t.Errorf("登録済みであることを伝える案内でない: %s", guidance)
	}
	if strings.Contains(guidance, "register=") || strings.Contains(guidance, publicURL) {
		t.Errorf("登録済みの案内に、行き先が含まれている: %s", guidance)
	}
	// 既存のアカウントで、ログインできる。
	a.browser().login("alice@example.com", secretOf+"alice")
}

// RL-04: 同じ連絡先で、再び申し込むと、以前の案内の資格では、完了できず、後の案内の資格では、完了できる。
func TestRegistration_LaterApplicationReplacesEarlier(t *testing.T) {
	a := startApp(t)
	first := a.apply("alice@example.com")
	second := a.apply("alice@example.com")
	if first == second {
		t.Fatal("2つの申し込みの資格が、同じである")
	}
	if resp := a.browser().completeRegistration(first, "alice_01", "アリス", validSecret); resp.status != 422 || resp.errorCode(t) != "registration_invalid" {
		t.Errorf("以前の資格で、完了できた: %d %s", resp.status, resp.body)
	}
	if resp := a.browser().completeRegistration(second, "alice_01", "アリス", validSecret); resp.status != 200 {
		t.Errorf("後の資格で、完了できない: %d %s", resp.status, resp.body)
	}
}

// RL-05、RL-06、RL-07: 入力の検証と、識別名の重複。同じ案内のまま、入力し直せる。
func TestRegistration_ValidationAndHandleTaken(t *testing.T) {
	a := startApp(t)
	a.register("alice", "アリス")

	if resp := a.browser().requestRegistration("not-a-contact"); resp.status != 422 || resp.errorCode(t) != "contact_invalid" {
		t.Errorf("正しくない連絡先への応答が違う: %d %s", resp.status, resp.body)
	}
	before := len(a.guidances())
	if resp := a.browser().requestRegistration("a@@example.com"); resp.status != 422 || len(a.guidances()) != before {
		t.Errorf("正しくない連絡先に、案内を送った: %d", resp.status)
	}

	credential := a.apply("bob@example.com")
	b := a.browser()
	// 複数の項目が正しくない場合は、すべての項目が示される。
	resp := b.completeRegistration(credential, "bo", "a\nb", "123456789")
	if resp.status != 422 || strings.TrimSpace(resp.body) != `{"error":"input_invalid","fields":["handle","displayName","secret"]}` {
		t.Errorf("入力の検証の応答が違う: %d %s", resp.status, resp.body)
	}
	if resp := b.completeRegistration(credential, "bob-01", "ボブ", validSecret); strings.TrimSpace(resp.body) != `{"error":"input_invalid","fields":["handle"]}` {
		t.Errorf("入力の検証の応答が違う: %s", resp.body)
	}
	// 大文字と小文字だけが違う識別名は、使われているとして扱う。
	if resp := b.completeRegistration(credential, "ALICE_01", "ボブ", validSecret); resp.status != 409 || resp.errorCode(t) != "handle_taken" {
		t.Errorf("識別名の重複への応答が違う: %d %s", resp.status, resp.body)
	}
	// 同じ案内のまま、入力し直せる。大文字は、小文字に揃えて、登録される。表示名の前後の空白は、除かれる。
	if resp := b.completeRegistration(credential, "Bob_01", "  ボブ ", validSecret); resp.status != 200 {
		t.Fatalf("入力し直して、完了できない: %d %s", resp.status, resp.body)
	}
	bob := a.browser().login("bob@example.com", validSecret)
	if bob.me.Handle != "bob_01" || bob.me.DisplayName != "ボブ" {
		t.Errorf("揃えた形で、登録されていない: %+v", bob.me)
	}

	// RL-08: 資格が無効な場合は、入力の検証の結果と、識別名の重複を、示さない。
	for _, in := range [][3]string{{"x", "", "short"}, {"alice_01", "名前", validSecret}} {
		if resp := a.browser().completeRegistration("no-such-credential", in[0], in[1], in[2]); resp.status != 422 || strings.TrimSpace(resp.body) != `{"error":"registration_invalid"}` {
			t.Errorf("無効な資格への応答が違う: %d %s", resp.status, resp.body)
		}
	}
}

// RL-08: 資格は、24時間の直前まで有効で、24時間が経つと、無効になる。無効の応答は、理由に依らず、同じである。
func TestRegistration_CredentialExpiry(t *testing.T) {
	a := startApp(t)
	expiring := a.apply("alice@example.com")
	used := a.apply("bob@example.com")
	if resp := a.browser().completeRegistration(used, "bob_01", "ボブ", validSecret); resp.status != 200 {
		t.Fatal(resp.body)
	}
	replaced := a.apply("carol@example.com")
	a.apply("carol@example.com")

	a.clock.advance(24*time.Hour - time.Nanosecond)
	if resp := a.browser().checkRegistration(expiring); resp.status != 200 {
		t.Errorf("24時間の直前に、無効とされた: %d %s", resp.status, resp.body)
	}
	a.clock.advance(time.Nanosecond)
	b := a.browser()
	expired := b.completeRegistration(expiring, "alice_01", "アリス", validSecret)
	if expired.status != 422 || expired.errorCode(t) != "registration_invalid" {
		t.Errorf("24時間が経った資格で、完了できた: %d %s", expired.status, expired.body)
	}
	for name, credential := range map[string]string{"使用済み": used, "正しくない": "wrong", "後の申し込みで使えなくなった": replaced} {
		if resp := b.completeRegistration(credential, "someone_01", "誰か", validSecret); !resp.same(expired) {
			t.Errorf("%s: 無効の応答が、理由によって違う: %+v / %+v", name, resp, expired)
		}
		if resp := b.checkRegistration(credential); resp.status != expired.status || resp.body != expired.body {
			t.Errorf("%s: 資格の確認の応答が違う: %+v", name, resp)
		}
	}
	if resp := a.browser().loginRaw("alice@example.com", validSecret); resp.status != 401 {
		t.Errorf("完了していないのに、ログインできた: %d", resp.status)
	}

	// RL-10: 定期的な処理が、期限を過ぎた申し込みを消す。消した後も、応答は、変わらず、申し込み直せる。
	a.clock.advance(time.Minute)
	a.runSweep()
	if resp := b.checkRegistration(expiring); !resp.same(expired) {
		t.Errorf("消した後の応答が違う: %+v", resp)
	}
	renewed := a.apply("alice@example.com")
	if resp := a.browser().completeRegistration(renewed, "alice_01", "アリス", validSecret); resp.status != 200 {
		t.Errorf("申し込み直して、完了できない: %d %s", resp.status, resp.body)
	}
}

// RL-09: 申し込みの上限(宛先ごと)。5回目を受け付け、6回目を拒否し、最初の申し込みから24時間が経つと、受け付ける。
// 拒否した申し込みでは、案内は送られず、以前の申し込みは、有効なまま残る。登録済みの連絡先でも、同じである。
func TestRegistration_LimitPerContact(t *testing.T) {
	a := startApp(t)
	a.register("bob", "ボブ")

	for _, contact := range []string{"alice@example.com", "Bob@example.com"} {
		// 送信元は、申し込みごとに、変える(送信元ごとの上限に、当てない)。
		if resp := a.browser().requestRegistration(contact); resp.status != 200 {
			t.Fatalf("1回目が、拒否された: %d", resp.status)
		}
		a.clock.advance(time.Hour)
		for i := 2; i <= 5; i++ {
			if resp := a.browser().requestRegistration(contact); resp.status != 200 {
				t.Fatalf("%s: %d回目が、拒否された: %d %s", contact, i, resp.status, resp.body)
			}
		}
		fifth := a.lastGuidance()
		before := len(a.guidances())
		resp := a.browser().requestRegistration(strings.ToUpper(contact))
		if resp.status != 429 || resp.errorCode(t) != "rate_limited" {
			t.Errorf("%s: 6回目が、拒否されていない: %d %s", contact, resp.status, resp.body)
		}
		if len(a.guidances()) != before {
			t.Errorf("%s: 拒否した申し込みで、案内を送った", contact)
		}
		if contact == "alice@example.com" {
			// 以前の申し込みは、有効なまま残る。
			if resp := a.browser().checkRegistration(credentialIn(t, fifth)); resp.status != 200 {
				t.Errorf("拒否した申し込みで、以前の申し込みが破棄された: %d", resp.status)
			}
		}
		// 最初の申し込みから、24時間の直前は、拒否し、24時間が経つと、受け付ける。
		a.clock.advance(23*time.Hour - time.Nanosecond)
		if resp := a.browser().requestRegistration(contact); resp.status != 429 {
			t.Errorf("%s: 24時間の直前に、受け付けた: %d", contact, resp.status)
		}
		a.clock.advance(time.Nanosecond)
		if resp := a.browser().requestRegistration(contact); resp.status != 200 {
			t.Errorf("%s: 24時間が経っても、拒否された: %d %s", contact, resp.status, resp.body)
		}
	}
	if !strings.Contains(a.logs.String(), "event=rate_limited") || !strings.Contains(a.logs.String(), "limit=registration_request_per_contact") {
		t.Errorf("上限の超過が、どの上限かとともに、記録されていない: %s", a.logs.String())
	}
}

// RL-09: 申し込みと、登録の完了の上限(送信元ごと)。
func TestRegistration_LimitPerSource(t *testing.T) {
	a := startApp(t)

	// 申し込み: 20回目を受け付け、21回目を拒否する。正しくない連絡先は、数えない。
	b := a.browser()
	for i := 1; i <= 20; i++ {
		if resp := b.requestRegistration("not-a-contact"); resp.status != 422 {
			t.Fatalf("正しくない連絡先への応答が違う: %d", resp.status)
		}
		if resp := b.requestRegistration(fmt.Sprintf("user%d@example.com", i)); resp.status != 200 {
			t.Fatalf("%d回目の申し込みが、拒否された: %d %s", i, resp.status, resp.body)
		}
	}
	if resp := b.requestRegistration("user21@example.com"); resp.status != 429 || resp.errorCode(t) != "rate_limited" {
		t.Errorf("21回目の申し込みが、拒否されていない: %d %s", resp.status, resp.body)
	}
	// ほかの送信元は、受け付ける。送信元ごとで拒否した申し込みは、宛先ごとの数に、残らない。
	for i := 0; i < 5; i++ {
		if resp := a.browser().requestRegistration("user21@example.com"); resp.status != 200 {
			t.Errorf("ほかの送信元からの申し込みが、拒否された: %d", resp.status)
		}
	}

	// 登録の完了: 資格が有効な要求を数え、30回目を受け付け、31回目を拒否する。
	// 入力の検証で拒否した要求も、数える。資格が無効な要求は、数えない。計算を、行わせないために、識別名を、正しくないものにする。
	credential := credentialIn(t, a.lastGuidance())
	c := a.browser()
	for i := 1; i <= 30; i++ {
		if resp := c.completeRegistration("wrong-credential", "user_21", "利用者", validSecret); resp.status != 422 || resp.errorCode(t) != "registration_invalid" {
			t.Fatalf("無効な資格への応答が違う: %d %s", resp.status, resp.body)
		}
		if resp := c.completeRegistration(credential, "x", "利用者", validSecret); resp.status != 422 || resp.errorCode(t) != "input_invalid" {
			t.Fatalf("%d回目の完了が、入力の検証まで、進んでいない: %d %s", i, resp.status, resp.body)
		}
	}
	if resp := c.completeRegistration(credential, "user_21", "利用者", validSecret); resp.status != 429 || resp.errorCode(t) != "rate_limited" {
		t.Errorf("31回目の完了が、拒否されていない: %d %s", resp.status, resp.body)
	}
	if resp := a.browser().completeRegistration(credential, "user_21", "利用者", validSecret); resp.status != 200 {
		t.Errorf("ほかの送信元からの完了が、拒否された: %d %s", resp.status, resp.body)
	}
	// RL-10: 期間を過ぎた、数えるための値を、定期的な処理が消す。消した後も、上限は、効く。
	a.clock.advance(time.Hour)
	a.runSweep()
	if resp := b.requestRegistration("user22@example.com"); resp.status != 200 {
		t.Errorf("1時間が経っても、申し込みが拒否された: %d", resp.status)
	}
}

// RL-11: 案内の送信に失敗した場合も、申し込みへの応答は、同じである。失敗は、記録される。
func TestRegistration_GuidanceFailureIsHidden(t *testing.T) {
	ok := startApp(t)
	want := ok.browser().requestRegistration("alice@example.com")

	// 置き場所が、ない(書けない)。
	failing := startAppWithGuidance(t, filepath.Join(t.TempDir(), "missing"))
	got := failing.browser().requestRegistration("alice@example.com")
	if !got.same(want) {
		t.Errorf("案内の失敗で、応答が変わった: %+v / %+v", got, want)
	}
	logs := failing.logs.String()
	if !strings.Contains(logs, "event=guidance_failed") || !strings.Contains(logs, "level=ERROR") {
		t.Errorf("案内の送信の失敗が、記録されていない: %s", logs)
	}
	if strings.Contains(logs, "alice@example.com") {
		t.Errorf("記録に、連絡先が現れた: %s", logs)
	}
	if _, err := os.Stat(failing.guidanceDir); err == nil {
		t.Error("テストの前提が違う: 置き場所が、ある")
	}
}
