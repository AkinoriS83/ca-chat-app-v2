package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// 切断からの復帰の仕様の、送信の上限の基準(RC-10〜RC-12、RC-17、RC-18)。

// sendIDOf は、番号 n から、送信の識別子を作る。
func sendIDOf(n int) string {
	return fmt.Sprintf("99999999-0000-4000-8000-%012d", n)
}

// RC-10、RC-17、RC-18: 送信は、1分の間に、60回目を受け付け、61回目を拒否する。別の相手、別のタブ、別のブラウザからの
// 送信を、合わせて数え、別の利用者は、数に依らない。拒否された送信は、保管されず、届かない。最初の送信から1分ちょうどで、
// 受け付ける。拒否の応答の本体は、符号だけであり、記録に、上限の名前と、利用者のIDがあり、本文がない。
func TestSendLimit(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	otherTab := alice.b.openTab()
	otherBrowser := a.browser().login("alice@example.com", secretOf+"alice")
	bobStream := bob.stream()

	senders := []struct {
		from    *tab
		partner string
	}{{alice, bob.me.ID}, {otherTab, carol.me.ID}, {otherBrowser, bob.me.ID}}
	for i := 1; i <= 60; i++ {
		s := senders[i%len(senders)]
		if resp := s.from.sendRaw(s.partner, sendBody(t, sendIDOf(i), "a")); resp.status != 200 {
			t.Fatalf("%d回目が、受け付けられなかった: %d %s", i, resp.status, resp.body)
		}
		a.clock.advance(time.Second / 2) // 60回目は、最初の送信から、29.5秒後である
	}
	for range 40 {
		next(t, bobStream) // ボブに届いた分を、読み捨てる
	}

	const secret = "上限を超えた送信の本文"
	a.clock.advance(59*time.Second - 30*time.Second) // 最初の送信から、59秒後
	for _, s := range senders {
		resp := s.from.sendRaw(s.partner, sendBody(t, sendIDOf(61), secret))
		if resp.status != 429 || strings.TrimSpace(resp.body) != `{"error":"rate_limited"}` {
			t.Errorf("61回目が、拒否されていない: %d %s", resp.status, resp.body)
		}
	}
	// 別の利用者は、アリスの数に依らない。
	bob.send(alice.me.ID, id1, "ボブからアリスへ")
	if got := next(t, bobStream); got.Body != "ボブからアリスへ" {
		t.Errorf("拒否された送信が、届いた: %+v", got)
	}
	for _, m := range append(bob.history(alice.me.ID), carol.history(alice.me.ID)...) {
		if m.Body == secret {
			t.Errorf("拒否された送信が、保管された: %+v", m)
		}
	}

	// 最初の送信から、1分ちょうどで、最初の1回分を、受け付ける。
	a.clock.advance(time.Second)
	if got := alice.send(bob.me.ID, sendIDOf(61), "1分後"); got.Body != "1分後" {
		t.Errorf("1分後の送信が違う: %+v", got)
	}
	if resp := alice.sendRaw(bob.me.ID, sendBody(t, sendIDOf(62), "a")); resp.status != 429 {
		t.Errorf("1分後の2回目は、まだ数に入っている送信があり、拒否されるはず: %d %s", resp.status, resp.body)
	}

	logs := a.logs.String()
	if !strings.Contains(logs, "limit=send_per_user") || !strings.Contains(logs, "user_id="+alice.me.ID) {
		t.Errorf("上限の超過が、記録されていない: %s", logs)
	}
	if strings.Contains(logs, secret) {
		t.Errorf("記録に、本文が含まれている: %s", logs)
	}
}

// RC-11: 上限に達している間、既に保管している送信の送り直しには、完了を返し、数は増えない。
// 存在しない相手、自分自身、正しくない本文の、新しい送信への応答は、上限を超えた正しい送信への応答と、同じである。
// 存在しない相手への送信と、正しくない本文の送信も、数に入る。
func TestSendLimit_OrderAndCounting(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")

	first := alice.send(bob.me.ID, sendIDOf(1), "保管した送信")
	invalid := []struct{ partner, body string }{
		{noSuchUser, "a"}, {alice.me.ID, "a"}, {bob.me.ID, ""}, {bob.me.ID, strings.Repeat("a", 4001)},
	}
	for i := 2; i <= 60; i++ {
		v := invalid[i%len(invalid)]
		if resp := alice.sendRaw(v.partner, sendBody(t, sendIDOf(i), v.body)); resp.status == 429 || resp.status == 200 {
			t.Fatalf("%d回目が、検証で拒否されていない: %d %s", i, resp.status, resp.body)
		}
	}

	// 検証で拒否された送信も数えたため、正しい送信を、拒否する。
	want := alice.sendRaw(bob.me.ID, sendBody(t, sendIDOf(100), "正しい送信"))
	if want.status != 429 {
		t.Fatalf("正しい送信が、拒否されていない: %d %s", want.status, want.body)
	}
	for _, v := range invalid {
		if got := alice.sendRaw(v.partner, sendBody(t, sendIDOf(101), v.body)); !got.same(want) {
			t.Errorf("相手 %q、本文の長さ %d: 応答が、上限を超えた正しい送信と違う: %d %s", v.partner, len(v.body), got.status, got.body)
		}
	}

	// 送り直しは、上限に達していても、完了を返す。
	resend := func() {
		t.Helper()
		for range 3 {
			if got := alice.send(bob.me.ID, sendIDOf(1), "保管した送信"); got != first {
				t.Errorf("送り直しに、保管したメッセージが返っていない: %+v", got)
			}
		}
	}
	resend()

	// 送り直しは、数えない。1分後の、新しい期間に、送り直しを挟んでも、新しい送信は、60回目まで受け付け、61回目を拒否する。
	// 送り直しを数えていれば、58回目から、拒否される。
	a.clock.advance(time.Minute)
	alice.sendMany(bob.me.ID, 2, 57)
	resend()
	alice.sendMany(bob.me.ID, 3, 3)
	if resp := alice.sendRaw(bob.me.ID, sendBody(t, sendIDOf(102), "a")); resp.status != 429 {
		t.Errorf("新しい期間の61回目が、拒否されていない: %d %s", resp.status, resp.body)
	}
}

// RC-12: 上限を超えた送信を、時間を置いて、同じ識別子と、同じ本文で送り直すと、保管されるメッセージは、1つである。
func TestSendLimit_RetryAfterWait(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	alice.sendMany(bob.me.ID, 1, 60)

	if resp := alice.sendRaw(bob.me.ID, sendBody(t, sendIDOf(1), "61件目")); resp.status != 429 {
		t.Fatalf("61件目が、拒否されていない: %d %s", resp.status, resp.body)
	}
	a.clock.advance(time.Minute)
	first := alice.send(bob.me.ID, sendIDOf(1), "61件目")
	if got := alice.send(bob.me.ID, sendIDOf(1), "61件目"); got != first {
		t.Errorf("送り直しが、別のメッセージになった: %+v / %+v", got, first)
	}
	count := 0
	for _, m := range alice.history(bob.me.ID) {
		if m.Body == "61件目" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("保管されたメッセージの数が違う: %d", count)
	}
}
