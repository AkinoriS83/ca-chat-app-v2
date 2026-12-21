package main

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// 切断からの復帰(RC-04、RC-08、RC-14、RC-15)。タブが、配信の接続を開き直した後に、今ある取得で合わせられることを、サーバーの側で確かめる。
// タブの手順(検知、試み、合わせ方)は、client/src/chat のテストが確かめる。

// RC-04: 接続を閉じている間に、相手が送ったメッセージと、自分が別の端末から送ったメッセージは、
// 接続を開き直した後の取得に、会話の順序で含まれる。その後の送信は、開き直した接続に届く。
func TestReconnect_FetchAfterReopenContainsMissedMessages(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	cut := alice.stream()
	_ = cut.Close(websocket.StatusNormalClosure, "")

	fromBob := bob.send(alice.me.ID, id1, "切断中のボブの送信")
	otherDevice := a.browser().login("alice@example.com", secretOf+"alice")
	fromAlice := otherDevice.send(bob.me.ID, id2, "切断中の、別の端末からの送信")

	// 接続を開き直してから、取得する(接続が成り立った後に、取得を求める)。
	reopened := alice.stream()
	got := alice.history(bob.me.ID)
	if len(got) != 2 || got[0].Position != fromBob.Position || got[0].Body != fromBob.Body ||
		got[1] != fromAlice || got[0].Position+1 != got[1].Position {
		t.Errorf("開き直した後の取得が違う: %+v", got)
	}
	convs, _ := alice.conversations(nil)
	if len(convs) != 1 || convs[0].Partner.ID != bob.me.ID || convs[0].LastPosition != fromAlice.Position {
		t.Errorf("開き直した後の一覧が違う: %+v", convs)
	}

	after := bob.send(alice.me.ID, id3, "復帰の後")
	if m := next(t, reopened); m.Position != after.Position || m.Body != "復帰の後" {
		t.Errorf("開き直した接続に、その後の送信が届かない: %+v", m)
	}
}

// RC-08: 切断中に、ログイン状態が無効になった場合(同じブラウザの別のタブでのログアウト、有効期限)、
// 再接続の試み(配信の接続)と、試みの後の一覧の取得は、ログイン状態が無効なものとして、拒否される。
// 同じブラウザでの、後の利用者のログインは、TestStaleTabAfterAnotherUserLogsIn が確かめる。
func TestReconnect_RejectedAfterSessionInvalidated(t *testing.T) {
	t.Run("同じブラウザの別のタブでのログアウト", func(t *testing.T) {
		a := startApp(t)
		alice := a.user("alice", "アリス")
		cutTab := alice.b.openTab()
		cut := cutTab.stream()
		_ = cut.Close(websocket.StatusNormalClosure, "")

		if resp := alice.logout(); resp.status != http.StatusOK {
			t.Fatal(resp.body)
		}
		wantSessionInvalid(t, a, cutTab)
	})
	t.Run("有効期限", func(t *testing.T) {
		a := startApp(t)
		alice := a.user("alice", "アリス")
		cut := alice.stream()
		_ = cut.Close(websocket.StatusNormalClosure, "")

		a.clock.advance(14 * 24 * time.Hour)
		wantSessionInvalid(t, a, alice)
	})
}

// wantSessionInvalid は、タブの、配信の接続の要求と、一覧の取得が、ログイン状態が無効なものとして、拒否されることを確かめる。
func wantSessionInvalid(t *testing.T, a *app, tb *tab) {
	t.Helper()
	if status := a.streamStatus(tb.b.cookie, tb.mark); status != http.StatusUnauthorized {
		t.Errorf("配信の接続が、拒否されていない: %d", status)
	}
	if resp := tb.conversationsRaw(nil); resp.status != http.StatusUnauthorized || resp.errorCode(t) != "session_invalid" {
		t.Errorf("一覧の取得が、拒否されていない: %d %s", resp.status, resp.body)
	}
}

// startRestartableApp は、一時的なファイルの SQLite で、組み立てる。restart で、同じ保管の場所を使って、組み立て直せる。
func startRestartableApp(t *testing.T) *app {
	t.Helper()
	return startAppAt(t, filepath.Join(t.TempDir(), "chat.db"), t.TempDir())
}

// RC-14: 起動し直した後に、同じ送信の識別子で送り直すと、止まる前に保管されていた場合も、いなかった場合も、
// 保管されるメッセージは、1つである。
func TestRestart_ResendKeepsOneMessage(t *testing.T) {
	a := startRestartableApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")

	// 保管されていた場合。完了の応答を、タブが受け取る前に、サーバーが止まった。
	stored := alice.send(bob.me.ID, id1, "止まる前に保管された送信")
	a.restart()

	if got := alice.send(bob.me.ID, id1, "止まる前に保管された送信"); got != stored {
		t.Errorf("保管されていた送信の送り直しに、保管したメッセージが返っていない: got %+v, want %+v", got, stored)
	}
	// 保管されていなかった場合。要求が、止まる前に届かなかった。
	first := alice.send(bob.me.ID, id2, "止まる前に届かなかった送信")
	if got := alice.send(bob.me.ID, id2, "止まる前に届かなかった送信"); got != first {
		t.Errorf("送り直しに、最初に保管したメッセージが返っていない: %+v", got)
	}

	got := bob.history(alice.me.ID)
	if len(got) != 2 || got[0].Position != stored.Position || got[1].Position != first.Position ||
		got[0].Body != stored.Body || got[1].Body != first.Body {
		t.Errorf("保管されたメッセージが違う: %+v", got)
	}
}

// RC-15: 起動し直すと、開いていたタブは、ログインし直さずに、同じ資格と、見分ける値で、
// 配信の接続、取得、送信、受信ができる。
func TestRestart_TabsResumeWithoutLogin(t *testing.T) {
	a := startRestartableApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	before := alice.send(bob.me.ID, id1, "止まる前")
	old := bob.stream()

	a.restart()

	// 開いていた接続は、閉じられている。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		_, data, err := old.Read(ctx)
		if err != nil {
			break
		}
		if f := string(data); f != `{"type":"alive"}` {
			t.Fatalf("止まる前の接続に、データが届いた: %s", f)
		}
	}

	// ログインし直さずに、配信の接続を開き、取得し、送信と受信ができる。
	reopened := bob.stream()
	if got := bob.history(alice.me.ID); len(got) != 1 || got[0].Position != before.Position {
		t.Errorf("起動し直した後の取得が違う: %+v", got)
	}
	if convs, _ := bob.conversations(nil); len(convs) != 1 || convs[0].Partner.ID != alice.me.ID {
		t.Errorf("起動し直した後の一覧が違う: %+v", convs)
	}
	after := alice.send(bob.me.ID, id2, "起動し直した後")
	if m := next(t, reopened); m.Position != after.Position || m.Body != "起動し直した後" {
		t.Errorf("起動し直した後の配信が違う: %+v", m)
	}
	reply := bob.send(alice.me.ID, id3, "返信")
	if got := alice.history(bob.me.ID); len(got) != 3 || got[2].Position != reply.Position {
		t.Errorf("起動し直した後の送信が、保管されていない: %+v", got)
	}
	if s := parseSession(t, bob.b.do(http.MethodGet, "/api/session", "", nil)); s == nil || s.Mark != bob.mark {
		t.Errorf("ログイン状態が、残っていない: %+v", s)
	}
}
