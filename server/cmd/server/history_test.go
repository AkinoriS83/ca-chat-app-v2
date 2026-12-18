package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// 会話の一覧と履歴の仕様の、履歴を遡ることの基準(CL-11〜)。

// CL-11、CL-20: 101件のメッセージがある会話を開くと、最新の50件が示され、2度遡ると、すべてが、1度ずつ、会話の順序で返る。
// 加わったメッセージにも、送信者、送信の日時、本文がある。
func TestHistory_WalkBack(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	alice.sendMany(bob.me.ID, 1, 101)

	var all []message
	msgs, next := historyPage(t, bob.historyRaw(alice.me.ID))
	for range 3 {
		if len(msgs) > 50 {
			t.Fatalf("1回の応答が、50件を超えた: %d", len(msgs))
		}
		all = append(msgs, all...)
		if next == nil {
			break
		}
		msgs, next = historyPage(t, bob.olderRaw(alice.me.ID, *next))
	}
	if next != nil || len(all) != 101 {
		t.Fatalf("遡った結果が違う: %d件 %v", len(all), next)
	}
	for i, m := range all {
		if m.Position != int64(i+1) || m.Body != fmt.Sprintf("本文%d", i+1) || m.SenderID != alice.me.ID || m.SentAt == "" || m.PartnerID != alice.me.ID {
			t.Fatalf("%d件目が違う: %+v", i+1, m)
		}
	}
}

// CL-18: キャロルが、アリスとボブの会話から得た起点を使っても、返るのは、キャロルの会話のメッセージだけである。
// 存在しない相手と、自分自身を指定して遡ると、会話を開く操作と、同じ応答で拒否される。
func TestHistory_CursorDoesNotGrantAccess(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	alice.sendMany(bob.me.ID, 1, 60)
	carol.send(alice.me.ID, id1, "キャロルからアリスへ")

	_, next := historyPage(t, alice.historyRaw(bob.me.ID))
	if next == nil {
		t.Fatal("起点がない")
	}
	for _, partner := range []string{alice.me.ID, bob.me.ID} {
		msgs, _ := historyPage(t, carol.olderRaw(partner, *next))
		for _, m := range msgs {
			if m.Body != "キャロルからアリスへ" {
				t.Errorf("キャロルに、ほかの会話のメッセージが返った(相手 %s): %+v", partner, m)
			}
		}
	}
	for _, partner := range []string{noSuchUser, carol.me.ID} {
		if got, want := carol.olderRaw(partner, *next), carol.historyRaw(partner); !got.same(want) || got.status == 200 {
			t.Errorf("相手 %q: 遡る操作と、会話を開く操作で、応答が違う: %+v / %+v", partner, got, want)
		}
	}
}

// CL-19: 形式が正しくない起点を添えた要求を拒否する。メッセージを返さず、その後の要求にも応える。
func TestHistory_InvalidCursor(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	alice.sendMany(bob.me.ID, 1, 3)

	for _, raw := range []string{"", "' OR '1'='1", "1; DROP TABLE messages", strings.Repeat("9", 1000), "9223372036854775808", "0", "-1", "01"} {
		resp := alice.olderRaw(bob.me.ID, raw)
		if resp.status != 400 || strings.TrimSpace(resp.body) != `{"error":"invalid_request"}` {
			t.Errorf("%q: 拒否の応答が違う: %d %s", raw, resp.status, resp.body)
		}
	}
	// 読めない問い合わせも、拒否する。起点がないものとしては、扱わない。
	for _, query := range []string{"?before=%zz", "?before=1;x"} {
		if resp := alice.do("GET", messagesPath(bob.me.ID)+query, nil); resp.status != 400 {
			t.Errorf("%q: 拒否されていない: %d %s", query, resp.status, resp.body)
		}
	}
	if msgs, _ := historyPage(t, alice.historyRaw(bob.me.ID)); len(msgs) != 3 {
		t.Errorf("その後の要求に、応えていない: %d", len(msgs))
	}
}

// CL-20: 履歴の応答は、起点の有無と、値に依らず、50件までである。
func TestHistory_AtMost50(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	alice.sendMany(bob.me.ID, 1, 120)
	for _, before := range []string{"1", "2", "51", "52", "121", "1000", "9223372036854775807"} {
		msgs, _ := historyPage(t, alice.olderRaw(bob.me.ID, before))
		if len(msgs) > 50 {
			t.Errorf("起点 %s: 50件を超えた: %d", before, len(msgs))
		}
	}
}

// CL-23: 保管先の失敗では、遡る操作も、処理の失敗を返し、記録する。応答に、内部の情報を含めない。
func TestHistory_StoreFailure(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	resp := alice.olderRaw(bob.me.ID, "5")
	if resp.status != 500 || strings.TrimSpace(resp.body) != `{"error":"internal"}` {
		t.Errorf("処理の失敗の応答が違う: %d %s", resp.status, resp.body)
	}
	if !strings.Contains(a.logs.String(), "route=read_history") {
		t.Errorf("処理の失敗が、記録されていない: %s", a.logs.String())
	}
}
