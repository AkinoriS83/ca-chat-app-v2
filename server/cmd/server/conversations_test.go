package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 会話の一覧と履歴の仕様の、会話の一覧の基準(CL-01〜)。

// laterThan は、送信の日時が、ミリ秒の単位で、前の送信と同じにならないように、待つ。
// 一覧の並びは、送信の日時で決まり、同じ日時の会話の順は、相手のIDで決まるためである(CL-04 は、保管のアダプターで確かめる)。
func laterThan() { time.Sleep(3 * time.Millisecond) }

// CL-01: アリスが、ボブ、キャロルの順にやり取りした後、一覧は、キャロル、ボブの順であり、表示名と識別名を含む。
// 最後のメッセージを、アリスが送った場合も、相手が送った場合も、同じである。
func TestConversations_List(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	alice.send(bob.me.ID, id1, "アリスからボブへ")
	laterThan()
	reply := bob.send(alice.me.ID, id2, "ボブからアリスへ")
	laterThan()
	last := alice.send(carol.me.ID, id3, "アリスからキャロルへ")

	convs, next := alice.conversations(nil)
	if next != nil || !slices.Equal(partnerIDs(convs), []string{carol.me.ID, bob.me.ID}) {
		t.Fatalf("一覧が違う: %+v %v", convs, next)
	}
	if convs[0].Partner != carol.me || convs[0].LastPosition != last.Position || convs[0].LastSentAt != last.SentAt {
		t.Errorf("キャロルとの会話が違う: %+v", convs[0])
	}
	if convs[1].Partner != bob.me || convs[1].LastPosition != reply.Position || convs[1].LastSentAt != reply.SentAt {
		t.Errorf("ボブとの会話が違う: %+v", convs[1])
	}
	// 一度も変更していない利用者の、更新の日時は、保管されている 0 である(ADR-0029)。ログインの応答と、一覧で、同じである。
	if bob.me.UpdatedAt != "1970-01-01T00:00:00.000Z" {
		t.Errorf("更新の日時が違う: %+v", bob.me)
	}
	// ボブから見ると、アリスとの会話である。
	if convs, _ := bob.conversations(nil); len(convs) != 1 || convs[0].Partner != alice.me {
		t.Errorf("ボブの一覧が違う: %+v", convs)
	}
}

// CL-02: ほかの2人の会話は、一覧に現れない。特定しただけ、開いただけ、最初の送信を拒否された相手は、2人のどちらの一覧にもない。
func TestConversations_OnlyEstablished(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	dave := a.user("dave", "デイブ")
	alice.send(bob.me.ID, id1, "アリスとボブの会話")

	alice.find("carol_01")
	alice.history(dave.me.ID)
	if resp := alice.sendRaw(carol.me.ID, sendBody(t, id2, "")); resp.status != 422 {
		t.Fatalf("拒否されなかった: %d", resp.status)
	}
	if convs, _ := alice.conversations(nil); !slices.Equal(partnerIDs(convs), []string{bob.me.ID}) {
		t.Errorf("アリスの一覧が違う: %+v", convs)
	}
	for _, tb := range []*tab{carol, dave} {
		if convs, _ := tb.conversations(nil); len(convs) != 0 {
			t.Errorf("%s の一覧に、会話がある: %+v", tb.me.Handle, convs)
		}
	}
}

// CL-05: 相手の特定の上限に達した後も、一覧の値で、会話を開き、送信できる。
// ボブは、アリスを特定したことがなくても、一覧の値で、返信できる。一覧の取得は、上限に数えない。
func TestConversations_OpenWithoutLookup(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	alice.send(alice.find("bob_01").ID, id1, "最初の送信")
	for range 29 {
		alice.find("bob_01")
	}
	if resp := alice.findRaw("bob_01"); resp.status != 429 {
		t.Fatalf("上限に達していない: %d", resp.status)
	}
	for range 3 {
		alice.conversations(nil)
	}

	convs, _ := bob.conversations(nil)
	if len(convs) != 1 {
		t.Fatalf("ボブの一覧が違う: %+v", convs)
	}
	bob.history(convs[0].Partner.ID)
	bob.send(convs[0].Partner.ID, id2, "返信")

	convs, _ = alice.conversations(nil)
	if got := alice.history(convs[0].Partner.ID); len(got) != 2 || got[1].Body != "返信" {
		t.Errorf("一覧の値で開いた履歴が違う: %+v", got)
	}
	alice.send(convs[0].Partner.ID, id3, "上限の後の送信")
}

// CL-18: キャロルが、アリスの一覧から得た起点を使っても、返るのは、キャロルの会話だけである。
func TestConversations_CursorDoesNotGrantAccess(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	alice.send(bob.me.ID, id1, "アリスとボブの会話")
	carol.send(alice.me.ID, id2, "キャロルとアリスの会話")
	convs, _ := alice.conversations(nil)
	// 起点を、アリスの一覧の、どの会話の位置に置いても、キャロルに返るのは、キャロルの会話だけである。
	for _, c := range convs {
		at, err := time.Parse("2006-01-02T15:04:05.000Z", c.LastSentAt)
		if err != nil {
			t.Fatal(err)
		}
		for _, ms := range []int64{at.UnixMilli(), at.UnixMilli() + 1, 9223372036854775807} {
			cursor := strconv.FormatInt(ms, 10) + "_" + c.Partner.ID
			got, _ := carol.conversations(&cursor)
			for _, g := range got {
				if g.Partner.ID != alice.me.ID {
					t.Errorf("キャロルに、ほかの会話が返った: %+v", g)
				}
			}
		}
	}
}

// CL-19: 形式が正しくない起点を添えた要求を拒否する。会話を返さず、その後の要求にも応える。
func TestConversations_InvalidCursor(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	alice.send(bob.me.ID, id1, "a")
	id := bob.me.ID
	for _, raw := range []string{"", "' OR '1'='1", "1_" + id + "' OR '1'='1", strings.Repeat("1", 1000),
		"9223372036854775808_" + id, "1_" + strings.ToUpper(id), "-1_" + id, "01_" + id} {
		resp := alice.conversationsRaw(&raw)
		if resp.status != 400 || strings.TrimSpace(resp.body) != `{"error":"invalid_request"}` {
			t.Errorf("%q: 拒否の応答が違う: %d %s", raw, resp.status, resp.body)
		}
	}
	for _, query := range []string{"?after=%zz", "?after=1;x"} {
		if resp := alice.do("GET", "/api/conversations"+query, nil); resp.status != 400 {
			t.Errorf("%q: 拒否されていない: %d %s", query, resp.status, resp.body)
		}
	}
	if convs, _ := alice.conversations(nil); len(convs) != 1 {
		t.Errorf("その後の要求に、応えていない: %+v", convs)
	}
}

// CL-21: 一覧の応答に、連絡先と、本文は含まれない。アリスとボブの会話の成立は、キャロルの配信に届かない。
func TestConversations_DoesNotLeak(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	carolStream := carol.stream()
	alice.send(bob.me.ID, id1, "一覧に含めない本文")
	bob.send(carol.me.ID, id2, "ボブからキャロルへ")

	for _, tb := range []*tab{alice, bob} {
		resp := tb.conversationsRaw(nil)
		for _, leak := range []string{"@example.com", "一覧に含めない本文", "ボブからキャロルへ"} {
			if strings.Contains(resp.body, leak) {
				t.Errorf("%s の一覧の応答に、%q が含まれた: %s", tb.me.Handle, leak, resp.body)
			}
		}
	}
	if got := next(t, carolStream); got.Body != "ボブからキャロルへ" {
		t.Errorf("キャロルの配信に、アリスとボブの会話が届いた: %+v", got)
	}
}

// CL-23: 保管先の失敗では、一覧の取得も、処理の失敗を返し、記録する。応答に、内部の情報を含めない。
func TestConversations_StoreFailure(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	resp := alice.conversationsRaw(nil)
	if resp.status != 500 || strings.TrimSpace(resp.body) != `{"error":"internal"}` {
		t.Errorf("処理の失敗の応答が違う: %d %s", resp.status, resp.body)
	}
	if !strings.Contains(a.logs.String(), "route=list_conversations") {
		t.Errorf("処理の失敗が、記録されていない: %s", a.logs.String())
	}
}
