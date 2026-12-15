package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// ウォーキングスケルトンから引き継ぐ基準(WS-01〜)。利用者は、登録とログインで用意する。確かめる内容は、変えていない。

// trio は、アリス、ボブ、キャロルを登録して、それぞれのタブを返す。
func trio(a *app) (alice, bob, carol *tab) {
	a.t.Helper()
	return a.user("alice", "アリス"), a.user("bob", "ボブ"), a.user("carol", "キャロル")
}

// noSuchUser は、どの利用者のものでもない、相手を指定する値。
const noSuchUser = "ffffffffffffffffffffffffffffffff"

// WS-01、WS-05: 送信の完了の応答の後、メッセージは、履歴に含まれる。相手から見た履歴にも、含まれる。
func TestSendThenHistory(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	aliceID, bobID := alice.me.ID, bob.me.ID

	if got := alice.history(bobID); len(got) != 0 {
		t.Fatalf("送信の前に、履歴がある: %+v", got)
	}

	sent := alice.send(bobID, id1, "こんにちは\r\nボブ")
	if sent.PartnerID != bobID || sent.SenderID != aliceID || sent.Position != 1 || sent.SendID != id1 || sent.Body != "こんにちは\nボブ" {
		t.Errorf("完了したメッセージが違う: %+v", sent)
	}
	if _, err := time.Parse("2006-01-02T15:04:05.000Z", sent.SentAt); err != nil {
		t.Errorf("送信の日時の形が違う: %q", sent.SentAt)
	}
	reply := bob.send(aliceID, id2, "やあ")

	aliceView := alice.history(bobID)
	if len(aliceView) != 2 || aliceView[0] != sent || aliceView[1].Body != "やあ" || aliceView[1].SenderID != bobID || aliceView[1].SendID != "" {
		t.Errorf("アリスから見た履歴が違う: %+v", aliceView)
	}
	bobView := bob.history(aliceID)
	if len(bobView) != 2 || bobView[1] != reply || bobView[0].PartnerID != aliceID || bobView[0].Body != "こんにちは\nボブ" || bobView[0].SendID != "" {
		t.Errorf("ボブから見た履歴が違う: %+v", bobView)
	}
	// 2人の端末で、順序と、送信の日時が、同じである(WS-12)。
	for i := range aliceView {
		if aliceView[i].Position != bobView[i].Position || aliceView[i].SentAt != bobView[i].SentAt || aliceView[i].Body != bobView[i].Body {
			t.Errorf("%d件目が、2人の間で違う: %+v / %+v", i+1, aliceView[i], bobView[i])
		}
	}
}

// WS-02、WS-03、WS-31: 配信の接続に、メッセージが届く。送信者の、ほかのタブにも届く。キャロルの接続には、届かない。
func TestDelivery(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	bobStream := bob.stream()
	aliceOther := alice.b.openTab().stream()
	carolStream := carol.stream()

	sent := alice.send(bob.me.ID, id1, "アリスからボブへ")

	if got := next(t, bobStream); got.PartnerID != alice.me.ID || got.SenderID != alice.me.ID || got.Body != "アリスからボブへ" ||
		got.Position != sent.Position || got.SentAt != sent.SentAt || got.SendID != "" {
		t.Errorf("ボブに届いたメッセージが違う: %+v", got)
	}
	// 送信者の、ほかのタブには、送信の識別子を含めて届く。
	if got := next(t, aliceOther); got != sent {
		t.Errorf("アリスの、ほかのタブに届いたメッセージが違う: got %+v, want %+v", got, sent)
	}

	// 「届かない」ことは、時間を待たずに確かめる。届かないはずのメッセージの後に、届くはずのメッセージを送り、
	// 最初に届くものが、後者であることを確かめる。
	alice.send(carol.me.ID, id2, "アリスからキャロルへ")
	if got := next(t, carolStream); got.Body != "アリスからキャロルへ" || got.PartnerID != alice.me.ID {
		t.Errorf("キャロルの接続に、アリスとボブの会話のメッセージが届いた: %+v", got)
	}
}

// WS-31: 配信の接続を閉じた後は、その接続の利用者に宛てたメッセージは、届かない。
func TestDelivery_AfterStreamClosed(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	asBob := bob.stream()
	_ = asBob.Close(websocket.StatusNormalClosure, "")
	asCarol := carol.stream()

	alice.send(bob.me.ID, id1, "ボブに宛てたメッセージ")
	alice.send(carol.me.ID, id2, "キャロルに宛てたメッセージ")
	if got := next(t, asCarol); got.Body != "キャロルに宛てたメッセージ" {
		t.Errorf("ほかの利用者に宛てたメッセージが届いた: %+v", got)
	}
}

// WS-11: 同じ送信を、複数回受けても、保管するメッセージは1つであり、それぞれに、完了を返す。配信は、1回である。
func TestSameSend(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	bobStream := bob.stream()

	first := alice.send(bob.me.ID, id1, "最初の本文")
	for _, retry := range []struct{ partner, body string }{
		{bob.me.ID, "最初の本文"}, {bob.me.ID, "別の本文"}, {carol.me.ID, "別の相手"}, {noSuchUser, "存在しない相手"}, {bob.me.ID, ""},
	} {
		if got := alice.send(retry.partner, id1, retry.body); got != first {
			t.Errorf("同じ送信に、最初に保管したメッセージが返っていない: %+v", got)
		}
	}
	alice.send(bob.me.ID, id2, "次の送信")

	if got := alice.history(bob.me.ID); len(got) != 2 || got[0] != first || got[1].Body != "次の送信" {
		t.Errorf("履歴が違う: %+v", got)
	}
	if got := alice.history(carol.me.ID); len(got) != 0 {
		t.Errorf("保管しなかった送信が、別の会話に入った: %+v", got)
	}
	// ボブには、送り直しの分は、配信されない。
	if got := next(t, bobStream); got.Body != "最初の本文" {
		t.Errorf("1件目の配信が違う: %+v", got)
	}
	if got := next(t, bobStream); got.Body != "次の送信" {
		t.Errorf("送り直しが、配信された: %+v", got)
	}
}

// WS-07、WS-08、WS-09、WS-17: 拒否の応答。拒否した送信は、保管されず、届かない。会話は、成立しない。
func TestRejections(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	bobStream := bob.stream()
	fullWidthSpace := string(rune(0x3000))

	tests := []struct {
		name    string
		partner string
		body    []byte
		status  int
		code    string
	}{
		{"空の本文", bob.me.ID, sendBody(t, id1, ""), 422, "body_empty"},
		{"全角の空白だけ", bob.me.ID, sendBody(t, id1, fullWidthSpace+fullWidthSpace), 422, "body_empty"},
		{"4,001文字", bob.me.ID, sendBody(t, id1, strings.Repeat("あ", 4001)), 422, "body_too_long"},
		{"制御文字", bob.me.ID, sendBody(t, id1, "a\x00b"), 422, "body_invalid_char"},
		{"UTF-8 として正しくない並び", bob.me.ID, []byte(`{"sendId":"` + id1 + `","body":"a` + "\xff" + `b"}`), 422, "body_invalid_char"},
		{"対にならないサロゲートの表記", bob.me.ID, []byte(`{"sendId":"` + id1 + `","body":"a\` + `ud800b"}`), 422, "body_invalid_char"},
		{"存在しない相手", noSuchUser, sendBody(t, id1, "a"), 404, "partner_not_found"},
		{"自分自身", alice.me.ID, sendBody(t, id1, "a"), 422, "partner_is_self"},
		{"送信の識別子の形式", bob.me.ID, sendBody(t, "x", "a"), 400, "invalid_request"},
	}
	for _, tt := range tests {
		resp := alice.sendRaw(tt.partner, tt.body)
		if resp.status != tt.status || resp.errorCode(t) != tt.code {
			t.Errorf("%s: 応答が違う: %d %s", tt.name, resp.status, resp.body)
		}
	}

	// WS-17: 会話を開く操作への応答は、送信への応答と同じである。
	for _, partner := range []string{noSuchUser, alice.me.ID} {
		want := alice.sendRaw(partner, sendBody(t, id2, "a"))
		if got := alice.historyRaw(partner); !got.same(want) {
			t.Errorf("相手 %q: 会話を開く操作と、送信で、応答が違う: %+v / %+v", partner, got, want)
		}
	}

	// 境界の値は、受け付ける。拒否した識別子は、新しい要求として検証される。
	alice.send(bob.me.ID, id1, "a")
	alice.send(bob.me.ID, id3, strings.Repeat("あ", 4000))
	alice.send(bob.me.ID, id4, strings.Repeat("a\r\n", 2000))

	got := alice.history(bob.me.ID)
	if len(got) != 3 || got[0].Body != "a" || got[2].Body != strings.Repeat("a\n", 2000) {
		t.Errorf("拒否した送信が、保管された。または、受け付けるはずの送信が、保管されていない: %d件", len(got))
	}
	if first := next(t, bobStream); first.Body != "a" {
		t.Errorf("拒否した送信が、届いた: %+v", first)
	}
}

// WS-24: 問い合わせとして解釈されうる文字列の本文が、そのまま返る。相手と、送信の識別子に入れても、解釈されない。
func TestSQLLikeValues(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	const evil = `'; DROP TABLE messages; -- " OR 1=1`
	alice.send(bob.me.ID, id1, "先にあるメッセージ")
	sent := alice.send(bob.me.ID, id2, evil)
	if sent.Body != evil {
		t.Errorf("本文が、入力された通りに返っていない: %q", sent.Body)
	}
	if resp := alice.sendRaw(bob.me.ID+"'%20OR%20'1'='1", sendBody(t, id3, "a")); resp.status != 404 {
		t.Errorf("相手に入れた文字列への応答が違う: %d %s", resp.status, resp.body)
	}
	if resp := alice.sendRaw(bob.me.ID, sendBody(t, "' OR '1'='1", "a")); resp.status != 400 {
		t.Errorf("送信の識別子に入れた文字列への応答が違う: %d %s", resp.status, resp.body)
	}
	got := bob.history(alice.me.ID)
	if len(got) != 2 || got[0].Body != "先にあるメッセージ" || got[1].Body != evil {
		t.Errorf("履歴が違う: %+v", got)
	}
}

// WS-30: キャロルが、どの相手を指定して、どの操作を行っても、結果は、キャロルを一方とする会話に限られる。
func TestCarolCannotReachOthersConversation(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	alice.send(bob.me.ID, id1, "アリスとボブの会話")

	for _, partner := range []string{alice.me.ID, bob.me.ID} {
		if got := carol.history(partner); len(got) != 0 {
			t.Errorf("キャロルの履歴に、アリスとボブの会話のメッセージが含まれた(相手 %s): %+v", partner, got)
		}
	}
	carol.send(alice.me.ID, id2, "キャロルからアリスへ")
	carol.send(bob.me.ID, id3, "キャロルからボブへ")

	if got := alice.history(bob.me.ID); len(got) != 1 || got[0].Body != "アリスとボブの会話" {
		t.Errorf("キャロルの送信が、アリスとボブの会話に入った: %+v", got)
	}
	if got := bob.history(alice.me.ID); len(got) != 1 {
		t.Errorf("キャロルの送信が、アリスとボブの会話に入った: %+v", got)
	}
	if got := carol.history(alice.me.ID); len(got) != 1 || got[0].Body != "キャロルからアリスへ" || got[0].Position != 1 {
		t.Errorf("キャロルとアリスの会話が違う: %+v", got)
	}
	if got := bob.history(carol.me.ID); len(got) != 1 || got[0].Body != "キャロルからボブへ" {
		t.Errorf("キャロルとボブの会話が違う: %+v", got)
	}
}

// WS-33: 成功、拒否、処理の失敗の、それぞれで、ログに、本文が現れない。
func TestLogsDoNotContainBody(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	const secret = "ログに書いてはならない本文"

	// 成功。配信も行う。
	bobStream := bob.stream()
	alice.send(bob.me.ID, id1, secret)
	next(t, bobStream)
	alice.history(bob.me.ID)

	// 拒否。
	for _, body := range []string{secret + "\x00", secret + strings.Repeat("あ", 4001)} {
		if resp := alice.sendRaw(bob.me.ID, sendBody(t, id2, body)); resp.status != 422 {
			t.Fatalf("拒否されなかった: %d", resp.status)
		}
	}
	if resp := alice.sendRaw(noSuchUser, sendBody(t, id2, secret)); resp.status != 404 {
		t.Fatalf("拒否されなかった: %d", resp.status)
	}
	if resp := alice.sendRaw(bob.me.ID, []byte(`{"sendId":1,"body":"`+secret+`"}`)); resp.status != 400 {
		t.Fatalf("拒否されなかった: %d", resp.status)
	}

	// 処理の失敗。保管先を閉じて、失敗させる。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	resp := alice.sendRaw(bob.me.ID, sendBody(t, id3, secret))
	if resp.status != 500 || resp.errorCode(t) != "internal" {
		t.Fatalf("処理の失敗の応答が違う: %d %s", resp.status, resp.body)
	}
	if strings.TrimSpace(resp.body) != `{"error":"internal"}` {
		t.Errorf("処理の失敗の応答に、符号のほかが含まれている: %s", resp.body)
	}
	if resp := alice.historyRaw(bob.me.ID); resp.status != 500 {
		t.Fatalf("処理の失敗の応答が違う: %d %s", resp.status, resp.body)
	}

	logs := a.logs.String()
	// 処理の失敗は、経路の名前と、送信元とともに、記録される(仕様「記録」)。
	if !strings.Contains(logs, "処理に失敗した") || !strings.Contains(logs, "route=send_message") || !strings.Contains(logs, "source="+alice.b.ip) {
		t.Errorf("処理の失敗が、ログに記録されていない: %s", logs)
	}
	if strings.Contains(logs, secret) {
		t.Errorf("ログに、本文が現れた: %s", logs)
	}
}
