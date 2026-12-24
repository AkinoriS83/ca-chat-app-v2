package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	contactChangeInvalidBody = `{"error":"contact_change_invalid"}`
	contactUnchangedBody     = `{"error":"contact_unchanged"}`
	contactInvalidBody       = `{"error":"contact_invalid"}`
	rateLimitedBody          = `{"error":"rate_limited"}`
	loginFailedBody          = `{"error":"login_failed"}`
	registrationInvalidBody  = `{"error":"registration_invalid"}`
)

// secret は、タブの利用者が、登録で決めた秘密を返す。秘密を置き換えた後には、使えない。
func (tb *tab) secret() string { return secretOf + strings.TrimSuffix(tb.me.Handle, "_01") }

// applyContact は、連絡先の変更を求めて、案内の資格を返す。
func (tb *tab) applyContact(contact string) string {
	tb.b.a.t.Helper()
	tb.requestContact(tb.secret(), contact).want(tb.b.a.t, 200, `{}`)
	guidance := tb.b.a.lastGuidance()
	if !strings.Contains(guidance, "To: "+strings.ToLower(contact)+"\n") {
		tb.b.a.t.Fatalf("最新の案内が、この連絡先のものでない: %s", guidance)
	}
	return contactCredentialIn(tb.b.a.t, guidance)
}

// wantContact は、tb の利用者が、contact でログインでき、others では、ログインできないことを確かめる。
func (tb *tab) wantContact(contact string, others ...string) {
	a := tb.b.a
	a.t.Helper()
	for _, other := range others {
		a.browser().loginRaw(other, tb.secret()).want(a.t, 401, loginFailedBody)
	}
	if got := a.browser().login(contact, tb.secret()); got.me != tb.me {
		a.t.Errorf("%s が、別の利用者の連絡先である: %+v", contact, got.me)
	}
}

// startFileApp は、一時的なファイルを、保管の場所として、組み立てる。
func startFileApp(t *testing.T) *app {
	t.Helper()
	return startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
}

// CC-01、CC-02、CC-12、CC-16: 求めでは、案内が送られるだけで、何も変わらない。別のブラウザでも、完了できる。
// 置き換わるのは、連絡先だけであり、秘密と、すべてのログイン状態は、変わらず、ほかの利用者に示されるものも、変わらない。
// 置き換えた連絡先は、起動し直した後も、残る。
func TestContactChange_Flow(t *testing.T) {
	const oldContact, newContact = "alice@example.com", "alice-new@example.com"
	a := startFileApp(t)
	alice, bob := pair(a)
	other := a.browser().login(oldContact, alice.secret())
	watching := bob.stream()
	conversations := bob.conversationsRaw(nil)
	before := len(a.guidances())

	alice.requestContact(alice.secret(), "ALICE-New@Example.com").want(t, 200, `{}`)
	if got := len(a.guidances()); got != before+1 {
		t.Fatalf("案内が、1通、書き出されていない: %d", got-before)
	}
	guidance := a.lastGuidance()
	if !strings.Contains(guidance, "To: "+newContact+"\n") || strings.Count(guidance, "To: ") != 1 {
		t.Errorf("案内の宛先が違う: %s", guidance)
	}
	for _, hidden := range []string{"alice_01", "アリス", oldContact} {
		if strings.Contains(guidance, hidden) {
			t.Errorf("案内に、%q がある: %s", hidden, guidance)
		}
	}
	credential := contactCredentialIn(t, guidance)

	// 求めただけでは、何も変わらない。新しい連絡先は、登録されていない連絡先として扱われる。
	alice.wantContact(oldContact, newContact)
	a.applyReset(oldContact)
	before = len(a.guidances())
	a.browser().requestReset(newContact).want(t, 200, `{}`)
	if got := len(a.guidances()); got != before {
		t.Error("確認を待つ連絡先に、再設定の案内を送った")
	}
	a.apply(newContact)
	if got := subjectOf(t, a.lastGuidance()); got != subjectRegistrationJa {
		t.Errorf("確認を待つ連絡先が、登録済みとして扱われた: %s", got)
	}

	// 求めたブラウザとは、別のブラウザで、完了する。
	cookie := other.b.cookie
	resp := other.completeContact(credential)
	resp.want(t, 200, `{}`)
	if len(resp.header.Values("Set-Cookie")) != 0 || other.b.cookie != cookie {
		t.Error("完了の応答が、Cookie を変えた")
	}
	alice.wantContact(newContact, oldContact)
	unregistered := a.browser().loginRaw("nobody@example.com", alice.secret())
	if got := a.browser().loginRaw(oldContact, alice.secret()); !got.same(unregistered) {
		t.Errorf("以前の連絡先でのログインの応答が、登録されていない場合と違う: %+v / %+v", got, unregistered)
	}
	other.history(bob.me.ID)

	if got := bob.conversationsRaw(nil); !got.same(conversations) {
		t.Errorf("ボブの一覧が、変わった: %s / %s", got.body, conversations.body)
	}
	if got := bob.find("alice_01"); got != alice.me {
		t.Errorf("アリスのプロフィールが、変わった: %+v", got)
	}
	// 求めたブラウザのログイン状態は、有効なままであり、ボブには、この送信のほかに、何も届いていない。
	wantNoPresence(t, watching, alice, bob, id2)

	a.restart()
	alice.wantContact(newContact, oldContact)
	if !alice.b.loggedIn() || !other.b.loggedIn() {
		t.Error("置き換えで、ログイン状態が、無効になった")
	}
}

// CC-03: ほかの利用者のログイン状態で示された資格は、無効な資格と、同じ応答で拒否され、有効なまま残る。
// ログイン状態がない要求の拒否は、TestOperationsRequireSession が確かめる。
func TestContactChange_CredentialOfAnotherUser(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	credential := alice.applyContact("alice-new@example.com")

	got, invalid := bob.completeContact(credential), bob.completeContact("wrong")
	got.want(t, 422, contactChangeInvalidBody)
	if !got.same(invalid) {
		t.Errorf("無効な資格と、応答が違う: %+v / %+v", got, invalid)
	}
	alice.wantContact("alice@example.com", "alice-new@example.com")
	bob.wantContact("bob@example.com")

	// 同じタブで、アリスが、以前の連絡先でログインすると、完了できる。
	bob.b.login("alice@example.com", alice.secret()).completeContact(credential).want(t, 200, `{}`)
	alice.wantContact("alice-new@example.com", "alice@example.com")
}

// CC-04: ほかの利用者の連絡先への求めの応答は、どの利用者のものでもない場合と、同じである。案内は、送られない。
// 先に求めた変更の資格は、使えなくなる。
func TestContactChange_ContactOfAnotherUserLooksTheSame(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	free := alice.requestContact(alice.secret(), "alice-new@example.com")
	earlier := contactCredentialIn(t, a.lastGuidance())
	before := len(a.guidances())

	for _, contact := range []string{"bob@example.com", "BOB@Example.com"} {
		if got := alice.requestContact(alice.secret(), contact); got.status != 200 || !got.same(free) {
			t.Errorf("%s: 応答が違う: %+v / %+v", contact, got, free)
		}
	}
	if got := len(a.guidances()); got != before {
		t.Errorf("ほかの利用者の連絡先に、案内を送った: %d", got-before)
	}
	alice.completeContact(earlier).want(t, 422, contactChangeInvalidBody)
	alice.wantContact("alice@example.com", "alice-new@example.com")
	bob.wantContact("bob@example.com")
}

// CC-05: 再び求めると、以前の案内の資格では、完了できず、後の案内の資格では、後に求めた連絡先に置き換わる。
func TestContactChange_LaterRequestReplacesEarlier(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	first := alice.applyContact("first@example.com")
	again := alice.applyContact("first@example.com")
	second := alice.applyContact("second@example.com")
	for _, credential := range []string{first, again} {
		alice.completeContact(credential).want(t, 422, contactChangeInvalidBody)
	}
	alice.completeContact(second).want(t, 200, `{}`)
	alice.wantContact("second@example.com", "alice@example.com", "first@example.com")
}

// CC-05: 2つの端末から、同時に求めても、完了できる資格は、1つであり、その資格を送った連絡先に置き換わる。
func TestContactChange_ConcurrentRequests(t *testing.T) {
	a := startFileApp(t)
	alice := a.user("alice", "アリス")
	other := a.browser().login("alice@example.com", alice.secret())
	for round := range 4 {
		before := len(a.guidances())
		got := together(
			func() response {
				return alice.requestContact(alice.secret(), fmt.Sprintf("first%d@example.com", round))
			},
			func() response {
				return other.requestContact(other.secret(), fmt.Sprintf("second%d@example.com", round))
			},
		)
		got[0].want(t, 200, `{}`)
		got[1].want(t, 200, `{}`)
		sent := a.guidances()[before:]
		if len(sent) != 2 {
			t.Fatalf("案内の数が違う: %d", len(sent))
		}
		completed := 0
		for _, guidance := range sent {
			resp := alice.completeContact(contactCredentialIn(t, guidance))
			if resp.status != 200 {
				resp.want(t, 422, contactChangeInvalidBody)
				continue
			}
			completed++
			_, rest, _ := strings.Cut(guidance, "To: ")
			contact, _, _ := strings.Cut(rest, "\n")
			alice.wantContact(contact)
		}
		if completed != 1 {
			t.Errorf("完了できた資格の数が違う: %d", completed)
		}
		a.clock.advance(time.Hour)
	}
}

// CC-06: 現在の秘密が違う求めは、拒否され、15分の間に10回に達すると、11回目は、正しくても、拒否される。
// 案内は送られず、確認を待つ変更は、有効なまま残る。ログインと、ログイン状態は、変わらない。
func TestContactChange_FailureLimit(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	other := a.browser().login("alice@example.com", alice.secret())
	pending := alice.applyContact("alice-new@example.com")
	before := len(a.guidances())

	// 利用者ごとに数えるため、どのブラウザからの失敗も、同じ数になる。129文字以上も、数える。
	for i := range 5 {
		alice.requestContact("wrong-secret-00", "x@example.com").want(t, 422, mismatchBody)
		if i == 0 {
			a.clock.advance(time.Minute)
		}
		other.requestContact(strings.Repeat("a", 129), "x@example.com").want(t, 422, mismatchBody)
	}
	alice.requestContact(alice.secret(), "x@example.com").want(t, 429, rateLimitedBody)
	alice.requestContact("wrong-secret-00", "x@example.com").want(t, 429, rateLimitedBody)
	if got := len(a.guidances()); got != before {
		t.Errorf("拒否した求めで、案内を送った: %d", got-before)
	}
	if !alice.b.loggedIn() || !other.b.loggedIn() {
		t.Error("照合の失敗で、ログイン状態が、無効になった")
	}
	alice.wantContact("alice@example.com")

	a.clock.advance(14*time.Minute - time.Nanosecond)
	alice.requestContact(alice.secret(), "alice@example.com").want(t, 429, rateLimitedBody)
	a.clock.advance(time.Nanosecond)
	// 今の連絡先での求めは、照合まで進むが、確認を待つ変更を、破棄しない。
	alice.requestContact(alice.secret(), "alice@example.com").want(t, 422, contactUnchangedBody)
	alice.completeContact(pending).want(t, 200, `{}`)
}

// CC-06: 秘密の変更での失敗と、合わせて数える。照合の成功で、数が消える。その求めが、上限を超えたとして、拒否された場合も、消える。
func TestContactChange_FailuresAreSharedWithSecretChange(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	for range 6 {
		alice.changeSecret("wrong-secret-00", newSecret).want(t, 422, mismatchBody)
	}
	for range 4 {
		alice.requestContact("wrong-secret-00", "x@example.com").want(t, 422, mismatchBody)
	}
	alice.requestContact(alice.secret(), "x@example.com").want(t, 429, rateLimitedBody)
	alice.changeSecret(alice.secret(), newSecret).want(t, 429, rateLimitedBody)
	a.clock.advance(15 * time.Minute)

	fail := func(n int) {
		t.Helper()
		for range n {
			alice.requestContact("wrong-secret-00", "x@example.com").want(t, 422, mismatchBody)
		}
	}
	for i := range 5 {
		alice.applyContact(fmt.Sprintf("new%d@example.com", i))
	}
	fail(9)
	alice.requestContact(alice.secret(), "x@example.com").want(t, 429, rateLimitedBody) // 送信の上限
	if !strings.Contains(a.logs.String(), "limit=contact_change_request_per_user") {
		t.Fatalf("送信の上限による拒否でない: %s", a.logs.String())
	}
	// 数が消えていなければ、1回目の失敗で、10回に達し、2回目は、上限の拒否になる。
	fail(9)
	alice.changeSecret(alice.secret(), newSecret).want(t, 200, `{}`)
	fail(2)
}

// CC-07: 新しい連絡先の検証。応答は、現在の秘密の正否に依らず、数えない。今の連絡先と同じ場合は、現在の秘密が正しいときにだけ、示す。
// どの拒否でも、案内は送られず、確認を待つ変更は、有効なまま残る。
func TestContactChange_Validation(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	pending := alice.applyContact("alice-new@example.com")
	before := len(a.guidances())

	const domainPart = "@example.com"
	tooLong := strings.Repeat("a", 255-len(domainPart)) + domainPart
	for _, contact := range []string{"", "not-a-contact", "a@@example.com", "あ@example.com", "a\x7f@example.com", tooLong} {
		for _, current := range []string{alice.secret(), "wrong-secret-00"} {
			alice.requestContact(current, contact).want(t, 422, contactInvalidBody)
		}
	}
	for _, contact := range []string{"alice@example.com", "ALICE@Example.com"} {
		alice.requestContact("wrong-secret-00", contact).want(t, 422, mismatchBody)
		alice.requestContact(alice.secret(), contact).want(t, 422, contactUnchangedBody)
	}
	if got := len(a.guidances()); got != before {
		t.Errorf("拒否した求めで、案内を送った: %d", got-before)
	}
	alice.completeContact(pending).want(t, 200, `{}`)

	// 254文字は、受け付ける。
	longest := tooLong[1:]
	alice.completeContact(alice.applyContact(longest)).want(t, 200, `{}`)
	alice.wantContact(longest, "alice-new@example.com")
}

// CC-08、CC-14: 無効な資格では、置き換わらず、応答は、理由に依らず、同じである。1時間の直前には、完了できる。
// 期限を過ぎた変更を、定期的な処理が消した後も、応答は、変わらず、求め直せる。
func TestContactChange_InvalidCredentials(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := a.user("alice", "アリス"), a.user("bob", "ボブ"), a.user("carol", "キャロル")
	replaced := alice.applyContact("alice-new@example.com")
	expiring := alice.applyContact("alice-new@example.com")
	used := bob.applyContact("bob-new@example.com")
	bob.completeContact(used).want(t, 200, `{}`)
	justInTime := carol.applyContact("carol-new@example.com")

	a.clock.advance(time.Hour - time.Nanosecond)
	carol.completeContact(justInTime).want(t, 200, `{}`)
	a.clock.advance(time.Nanosecond)

	wantInvalid := func() {
		t.Helper()
		alice.completeContact(expiring).want(t, 422, contactChangeInvalidBody)
		alice.completeContact(replaced).want(t, 422, contactChangeInvalidBody)
		bob.completeContact(used).want(t, 422, contactChangeInvalidBody)
		alice.completeContact("wrong").want(t, 422, contactChangeInvalidBody)
		alice.completeContact("").want(t, 422, contactChangeInvalidBody)
	}
	wantInvalid()
	a.runSweep()
	wantInvalid()

	alice.wantContact("alice@example.com", "alice-new@example.com")
	bob.wantContact("bob-new@example.com", "bob@example.com")
	alice.completeContact(alice.applyContact("alice-new@example.com")).want(t, 200, `{}`)
}

// CC-08: 同じ資格での、同時の2つの完了は、一方だけが成り立ち、もう一方は、無効な資格として、拒否される。
func TestContactChange_ConcurrentCompletions(t *testing.T) {
	a := startFileApp(t)
	alice := a.user("alice", "アリス")
	other := a.browser().login("alice@example.com", alice.secret())
	for round := range 4 {
		contact := fmt.Sprintf("alice%d@example.com", round)
		credential := alice.applyContact(contact)
		got := together(
			func() response { return alice.completeContact(credential) },
			func() response { return other.completeContact(credential) },
		)
		won := 0
		if got[1].status == 200 {
			won = 1
		}
		got[won].want(t, 200, `{}`)
		got[1-won].want(t, 422, contactChangeInvalidBody)
		alice.wantContact(contact)
	}
}

// CC-09: 利用者ごとの上限。5回目を受け付け、6回目を拒否し、最初の求めから1時間が経つと、受け付ける。ほかの利用者の連絡先も、数える。
// 照合の失敗、検証による拒否、今の連絡先と同じ連絡先での拒否、完了は、数えない。拒否では、確認を待つ変更は、有効なまま残る。
func TestContactChange_LimitPerUser(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	a.register("bob", "ボブ")
	for range 6 {
		alice.requestContact("wrong-secret-00", "x@example.com").want(t, 422, mismatchBody)
		alice.requestContact(alice.secret(), "bad").want(t, 422, contactInvalidBody)
		alice.requestContact(alice.secret(), "alice@example.com").want(t, 422, contactUnchangedBody)
		alice.completeContact("wrong").want(t, 422, contactChangeInvalidBody)
	}

	alice.requestContact(alice.secret(), "bob@example.com").want(t, 200, `{}`)
	a.clock.advance(time.Minute)
	var pending string
	for i := range 4 {
		pending = alice.applyContact(fmt.Sprintf("new%d@example.com", i))
	}
	before := len(a.guidances())
	for _, contact := range []string{"new9@example.com", "bob@example.com"} {
		alice.requestContact(alice.secret(), contact).want(t, 429, rateLimitedBody)
	}
	// 上限に達していても、今の連絡先と同じであることは、示す。
	alice.requestContact(alice.secret(), "alice@example.com").want(t, 422, contactUnchangedBody)
	a.clock.advance(59*time.Minute - time.Nanosecond)
	alice.requestContact(alice.secret(), "new9@example.com").want(t, 429, rateLimitedBody)
	if got := len(a.guidances()); got != before {
		t.Errorf("拒否した求めで、案内を送った: %d", got-before)
	}
	alice.completeContact(pending).want(t, 200, `{}`)
	a.clock.advance(time.Nanosecond)
	alice.applyContact("new9@example.com")
	if !strings.Contains(a.logs.String(), "limit=contact_change_request_per_user") {
		t.Errorf("上限の超過が、記録されていない: %s", a.logs.String())
	}
}

// CC-09: 宛先ごとの上限。求めた利用者に依らず、5回目を受け付け、6回目を拒否し、最初の求めから24時間が経つと、受け付ける。
// ほかの利用者の連絡先でも、同じである。登録と、再設定の申し込みとは、別に数える。
func TestContactChange_LimitPerContact(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := a.user("alice", "アリス"), a.user("bob", "ボブ"), a.user("carol", "キャロル")
	a.register("dave", "デイブ")

	for _, contact := range []string{"free@example.com", "dave@example.com"} {
		// 登録と、再設定の申し込みが、上限に達していても、変更を求められる。
		for a.browser().requestRegistration(contact).status != 429 {
		}
		for a.browser().requestReset(contact).status != 429 {
		}
		alice.requestContact(alice.secret(), contact).want(t, 200, `{}`)
		a.clock.advance(time.Hour)
		for _, tb := range []*tab{alice, alice, bob, bob} {
			tb.requestContact(tb.secret(), contact).want(t, 200, `{}`)
		}
		before := len(a.guidances())
		carol.requestContact(carol.secret(), strings.ToUpper(contact)).want(t, 429, rateLimitedBody)
		a.clock.advance(23*time.Hour - time.Nanosecond)
		carol.requestContact(carol.secret(), contact).want(t, 429, rateLimitedBody)
		if got := len(a.guidances()); got != before {
			t.Errorf("%s: 拒否した求めで、案内を送った: %d", contact, got-before)
		}
		a.clock.advance(time.Nanosecond)
		carol.requestContact(carol.secret(), contact).want(t, 200, `{}`)
	}
	if !strings.Contains(a.logs.String(), "limit=contact_change_request_per_contact") {
		t.Errorf("上限の超過が、記録されていない: %s", a.logs.String())
	}

	// 逆に、変更の求めが、上限に達していても、登録と、再設定を申し込める。
	a.clock.advance(time.Hour)
	for range 5 {
		alice.requestContact(alice.secret(), "newcomer@example.com").want(t, 200, `{}`)
	}
	bob.requestContact(bob.secret(), "newcomer@example.com").want(t, 429, rateLimitedBody)
	a.browser().requestRegistration("newcomer@example.com").want(t, 200, `{}`)
	a.browser().requestReset("newcomer@example.com").want(t, 200, `{}`)
}

// CC-10: 1つの連絡先を、2人の利用者の連絡先にできない(順に求めた場合)。先に完了したのが、置き換えでも、登録でも、同じである。
func TestContactChange_ContactTakenBeforeCompletion(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")

	// 置き換えの前に受け付けた、登録の申し込みは、置き換えの後には、完了できない。
	registration := a.apply("shared@example.com")
	first, second := alice.applyContact("shared@example.com"), bob.applyContact("shared@example.com")
	alice.completeContact(first).want(t, 200, `{}`)
	bob.completeContact(second).want(t, 422, contactChangeInvalidBody)
	a.browser().completeRegistration(registration, "carol_01", "キャロル", secretOf+"carol").want(t, 422, registrationInvalidBody)
	alice.wantContact("shared@example.com", "alice@example.com")
	bob.wantContact("bob@example.com")
	a.browser().loginRaw("shared@example.com", secretOf+"carol").want(t, 401, loginFailedBody)

	// 登録の完了が、先の場合。
	late := bob.applyContact("carol@example.com")
	a.register("carol", "キャロル")
	bob.completeContact(late).want(t, 422, contactChangeInvalidBody)
	bob.wantContact("bob@example.com")
	a.browser().login("carol@example.com", secretOf+"carol")
}

// CC-10: 同じ連絡先への、同時の2つの完了と、登録の完了。その連絡先の利用者は、1人だけである。
// 成り立たなかった側は、無効な資格の応答か、処理の失敗になり、やり直すと、無効な資格の応答になる。
func TestContactChange_ConcurrentSameContact(t *testing.T) {
	const internalBody = `{"error":"internal"}`
	a := startFileApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")

	// decide は、2つの要求を、同時に送り、成り立たなかった側を確かめて、成り立った側の番号を返す。
	decide := func(invalid [2]string, requests [2]func() response) int {
		t.Helper()
		got := together(requests[0], requests[1])
		won := 0
		if got[1].status == 200 {
			won = 1
		}
		lost := 1 - won
		got[won].want(t, 200, `{}`)
		if got[lost].status == 500 {
			got[lost].want(t, 500, internalBody)
		} else {
			got[lost].want(t, 422, invalid[lost])
		}
		requests[lost]().want(t, 422, invalid[lost])
		return won
	}

	contacts := [2]string{"alice@example.com", "bob@example.com"}
	tabs := [2]*tab{alice, bob}
	for round := range 4 {
		contact := fmt.Sprintf("shared%d@example.com", round)
		credentials := [2]string{alice.applyContact(contact), bob.applyContact(contact)}
		won := decide([2]string{contactChangeInvalidBody, contactChangeInvalidBody}, [2]func() response{
			func() response { return alice.completeContact(credentials[0]) },
			func() response { return bob.completeContact(credentials[1]) },
		})
		contacts[won] = contact
		tabs[0].wantContact(contacts[0])
		tabs[1].wantContact(contacts[1])
	}
	a.clock.advance(time.Hour)

	for round := range 4 {
		name := fmt.Sprintf("racer%d", round)
		contact := name + "@example.com"
		registration, change := a.apply(contact), alice.applyContact(contact)
		registrant := a.browser()
		won := decide([2]string{contactChangeInvalidBody, registrationInvalidBody}, [2]func() response{
			func() response { return alice.completeContact(change) },
			func() response {
				return registrant.completeRegistration(registration, name+"_01", "競う人", secretOf+name)
			},
		})
		if won == 0 {
			alice.wantContact(contact, contacts[0])
			contacts[0] = contact
			continue
		}
		alice.wantContact(contacts[0])
		if got := a.browser().login(contact, secretOf+name); got.me.Handle != name+"_01" {
			t.Errorf("登録した利用者でない: %+v", got.me)
		}
	}
}

// CC-11: 置き換えの後は、以前の連絡先による再設定ができず、置き換えの前の案内の資格も、使えない。
// 新しい連絡先では、再設定でき、以前の連絡先では、別のアカウントを登録できる。
func TestContactChange_InvalidatesSecretReset(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	old := a.applyReset("alice@example.com")
	a.browser().checkReset(old).want(t, 200, `{}`)
	registered := a.browser().requestReset("alice@example.com")
	latest := resetCredentialIn(t, a.lastGuidance())
	alice.completeContact(alice.applyContact("alice-new@example.com")).want(t, 200, `{}`)

	for _, credential := range []string{old, latest} {
		a.browser().checkReset(credential).want(t, 422, resetInvalidBody)
		a.browser().completeReset(credential, newSecret).want(t, 422, resetInvalidBody)
	}
	before := len(a.guidances())
	if got := a.browser().requestReset("alice@example.com"); !got.same(registered) {
		t.Errorf("以前の連絡先での申し込みの応答が違う: %+v / %+v", got, registered)
	}
	if got := len(a.guidances()); got != before {
		t.Error("以前の連絡先へ、再設定の案内を送った")
	}
	alice.wantContact("alice-new@example.com")

	a.browser().completeReset(a.applyReset("alice-new@example.com"), newSecret).want(t, 200, `{}`)
	if got := a.browser().login("alice-new@example.com", newSecret); got.me != alice.me {
		t.Errorf("再設定した利用者が違う: %+v", got.me)
	}

	a.browser().completeRegistration(a.apply("alice@example.com"), "newcomer_01", "新しい人", validSecret).want(t, 200, `{}`)
	if got := a.browser().login("alice@example.com", validSecret); got.me.Handle != "newcomer_01" || got.me.ID == alice.me.ID {
		t.Errorf("以前の連絡先で登録した利用者が違う: %+v", got.me)
	}
}

// CC-11: 置き換えと同時に、以前の連絡先で、再設定を申し込んでも、送られた案内の資格では、再設定を完了できない。
// 実物の排他のもとで、どちらが先になっても、成り立つ条件だけを確かめる。
func TestContactChange_ConcurrentResetRequest(t *testing.T) {
	a := startFileApp(t)
	alice := a.user("alice", "アリス")
	current := "alice@example.com"
	for round := range 10 {
		contact := fmt.Sprintf("alice%d@example.com", round)
		credential := alice.applyContact(contact)
		before := len(a.guidances())
		b1, b2 := a.browser(), a.browser()
		got := together(
			func() response { return alice.completeContact(credential) },
			func() response { return b1.requestReset(current) },
			func() response { return b2.requestReset(current) },
		)
		for _, resp := range got {
			resp.want(t, 200, `{}`)
		}
		for _, guidance := range a.guidances()[before:] {
			reset := resetCredentialIn(t, guidance)
			a.browser().checkReset(reset).want(t, 422, resetInvalidBody)
			a.browser().completeReset(reset, newSecret).want(t, 422, resetInvalidBody)
		}
		alice.wantContact(contact, current)
		current = contact
		a.clock.advance(time.Hour)
	}
}

// CC-11: 置き換えと同時の、再設定の完了。成り立つのは、一方だけである。
// 再設定が先であれば、ログイン状態が無効になって、置き換えが拒否され、置き換えが先であれば、再設定の資格が無効になる。
func TestContactChange_ConcurrentResetCompletion(t *testing.T) {
	a := startFileApp(t)
	for round := range 5 {
		name := fmt.Sprintf("user%d", round)
		oldContact, contact := name+"@example.com", name+"-new@example.com"
		tb := a.user(name, "利用者")
		change, reset := tb.applyContact(contact), a.applyReset(oldContact)
		b := a.browser()
		// 後に渡した要求が、先に進みやすいため、渡す順を、回ごとに入れ替える。
		requests := []func() response{
			func() response { return tb.completeContact(change) },
			func() response { return b.completeReset(reset, newSecret) },
		}
		if round%2 == 1 {
			slices.Reverse(requests)
		}
		got := together(requests...)
		if round%2 == 1 {
			slices.Reverse(got)
		}
		if got[0].status == 200 {
			got[1].want(t, 422, resetInvalidBody)
			tb.wantContact(contact, oldContact)
			continue
		}
		got[0].want(t, 401, `{"error":"session_invalid"}`)
		got[1].want(t, 200, `{}`)
		a.browser().loginRaw(contact, newSecret).want(t, 401, loginFailedBody)
		a.browser().login(oldContact, newSecret)
	}
}

const (
	subjectContactChangeJa = "メールアドレスの変更のご案内"
	subjectContactChangeEn = "Instructions for changing your email address"
)

// CC-12: 案内は、求めに添えた表示言語で書かれる。ない場合と、対応する言語でない場合は、英語になり、応答は変わらず、値は、どこにも現れない。
func TestContactChange_GuidanceLanguage(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	alice.requestContactIn(alice.secret(), "alice-new@example.com", "ja").want(t, 200, `{}`)
	if g := a.lastGuidance(); subjectOf(t, g) != subjectContactChangeJa || !strings.Contains(g, "有効期限: 2026/12/14 05:05(協定世界時)") {
		t.Errorf("日本語の案内が違う: %s", g)
	}
	alice.requestContactIn(alice.secret(), "alice-new@example.com", "en").want(t, 200, `{}`)
	english := a.lastGuidance()
	if subjectOf(t, english) != subjectContactChangeEn || !strings.Contains(english, "Valid until: Dec 14, 2026, 5:05 AM (Coordinated Universal Time, UTC)") {
		t.Errorf("英語の案内が違う: %s", english)
	}

	alice.b.post("/api/account/contact-changes", alice.mark, map[string]any{"currentSecret": alice.secret(), "newContact": "alice-new@example.com"}).want(t, 200, `{}`)
	if got, want := withoutVariable(t, a.lastGuidance()), withoutVariable(t, english); got != want {
		t.Errorf("表示言語がない求めの案内が違う: %s", got)
	}
	long := strings.Repeat("x", 99) + "Z"
	tricky := "ja\n<script>alert(1)</script>&\"\x1b[31m"
	for i, v := range []any{"fr", "JA", "En", "ja-JP", "en-US", "", long, tricky, 1, 1.5, true, []any{"ja"}, map[string]any{"code": "ja"}, nil} {
		// 利用者ごとの上限と、有効期限の表記が、変わらないように、利用者と、連絡先を替える。
		name := fmt.Sprintf("user%02d", i)
		tb := a.user(name, "利用者")
		tb.requestContactIn(tb.secret(), name+"-new@example.com", v).want(t, 200, `{}`)
		if got, want := withoutVariable(t, a.lastGuidance()), withoutVariable(t, english); got != want {
			t.Errorf("%v: 案内が、英語を添えた場合と違う:\n%s\nwant:\n%s", v, got, want)
		}
	}
	everything := a.logs.String() + strings.Join(a.guidances(), "\n")
	for _, v := range []string{long, "<script>", "\x1b[31m"} {
		if strings.Contains(everything, v) {
			t.Errorf("添えた値が、ログ、または、案内に現れた: %q", v)
		}
	}
}

// CC-13: 案内の送信に失敗しても、応答は、同じである。失敗は、言語とともに、記録される。
func TestContactChange_GuidanceFailureIsHidden(t *testing.T) {
	// 登録では、案内を書き出せる場所を使い、その後、書けない場所に替えて、起動し直す。
	a := startFileApp(t)
	alice := a.user("alice", "アリス")
	a.guidanceDir = filepath.Join(t.TempDir(), "missing")
	a.restart()

	for _, language := range []string{"ja", "en"} {
		alice.requestContactIn(alice.secret(), "alice-new@example.com", language).want(t, 200, `{}`)
		found := false
		for _, line := range strings.Split(a.logs.String(), "\n") {
			found = found || strings.Contains(line, "event=guidance_failed") && strings.Contains(line, "language="+language)
		}
		if !found {
			t.Errorf("案内の送信の失敗の記録に、language=%s がない: %s", language, a.logs.String())
		}
	}
	if strings.Contains(a.logs.String(), "alice-new@example.com") {
		t.Errorf("記録に、連絡先が現れた: %s", a.logs.String())
	}
}

// CC-15: 変わるのは、ログイン状態から決めた利用者の連絡先だけであり、置き換わる先は、求めで保管した連絡先である。
// ほかの利用者を指す値と、連絡先を、完了の本体に添えても、使われない。
// ログイン状態がない、または、無効な要求の拒否は、TestOperationsRequireSession と TestStaleTabAfterAnotherUserLogsIn が確かめる。
func TestContactChange_IgnoresOtherValuesInBody(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	extra := map[string]string{
		"userId": bob.me.ID, "user": bob.me.ID, "handle": "bob_01", "contact": "other@example.com",
		"currentSecret": alice.secret(), "newContact": "alice-new@example.com", "language": "ja",
	}
	alice.b.post("/api/account/contact-changes", alice.mark, extra).want(t, 200, `{}`)
	extra["credential"], extra["newContact"] = contactCredentialIn(t, a.lastGuidance()), "other@example.com"
	alice.b.post("/api/account/contact-changes/complete", alice.mark, extra).want(t, 200, `{}`)

	alice.wantContact("alice-new@example.com", "alice@example.com", "other@example.com")
	bob.wantContact("bob@example.com")
}

// CC-16、CC-17、CC-18、CC-19、CC-21: 記録と、応答。
//   - 出来事が、発生時刻と、送信元とともに、記録される。連絡先、秘密、資格は、記録と、応答に、現れない。
//   - 記録の区切りや、問い合わせとして解釈されうる入力が、そのように解釈されない。
//   - 処理の失敗の応答は、符号だけであり、連絡先は置き換わらず、変更の資格と、再設定の資格は、有効なまま残る。
func TestContactChange_RecordsAndResponses(t *testing.T) {
	a := startFileApp(t)
	alice := a.user("alice", "アリス")
	var bodies []string
	keep := func(resp response) response {
		bodies = append(bodies, resp.body)
		return resp
	}

	keep(alice.requestContact("wrong-secret-00", "first@example.com")).want(t, 422, mismatchBody)
	keep(alice.requestContact(alice.secret(), "first@example.com")).want(t, 200, `{}`)
	used := contactCredentialIn(t, a.lastGuidance())
	keep(alice.completeContact(used)).want(t, 200, `{}`)
	keep(alice.completeContact(used)).want(t, 422, contactChangeInvalidBody)
	keep(alice.requestContact(alice.secret(), "first@example.com")).want(t, 422, contactUnchangedBody)
	for _, event := range []string{"contact_change_failed", "contact_changed", "contact_change_rejected"} {
		if line := "event=" + event + " source=" + alice.b.ip + " user_id=" + alice.me.ID; !strings.Contains(a.logs.String(), line) {
			t.Errorf("出来事 %q が、記録されていない: %s", line, a.logs.String())
		}
	}

	// 解釈されうる入力。記録は、出来事ごとに、1行だけ増える(連絡先の検証の拒否は、記録しない)。
	before := strings.Count(a.logs.String(), "\n")
	for _, hostile := range []string{"x\nevent=logout user_id=forged", "' OR '1'='1", "'; DROP TABLE contact_changes; --", "<script>alert(1)</script>"} {
		keep(alice.requestContact(alice.secret(), hostile)).want(t, 422, contactInvalidBody)
		keep(alice.requestContact(hostile, "second@example.com")).want(t, 422, mismatchBody)
		keep(alice.completeContact(hostile)).want(t, 422, contactChangeInvalidBody)
	}
	if got := strings.Count(a.logs.String(), "\n") - before; got != 8 {
		t.Errorf("記録の行の数が違う(照合の失敗と、無効な資格の拒否ごとに、1行のはずである): %d", got)
	}
	if strings.Contains(a.logs.String(), "forged") {
		t.Errorf("入力の内容が、記録に現れた: %s", a.logs.String())
	}

	// 処理の失敗(保管先を閉じる)。
	pending, reset := alice.applyContact("second@example.com"), a.applyReset("first@example.com")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	keep(alice.requestContact(alice.secret(), "third@example.com")).want(t, 500, `{"error":"internal"}`)
	keep(alice.completeContact(pending)).want(t, 500, `{"error":"internal"}`)
	a.restart()
	alice.wantContact("first@example.com", "second@example.com")
	a.browser().checkReset(reset).want(t, 200, `{}`)
	alice.completeContact(pending).want(t, 200, `{}`)

	logs := a.logs.String()
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		if !strings.HasPrefix(line, "time=") || strings.Contains(line, "event=") && !strings.Contains(line, "source=") {
			t.Errorf("記録に、発生時刻、または、送信元がない: %s", line)
		}
	}
	for name, value := range map[string]string{
		"以前の連絡先": "alice@example.com", "今の連絡先": "first@example.com", "確認を待つ連絡先": "second@example.com", "保管できなかった連絡先": "third@example.com",
		"秘密": alice.secret(), "誤った秘密": "wrong-secret-00", "使用済みの資格": used, "使っていない資格": pending,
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
