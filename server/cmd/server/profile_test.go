package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const (
	handleTakenBody   = `{"error":"handle_taken"}`
	bothInvalidBody   = `{"error":"input_invalid","fields":["handle","displayName"]}`
	handleInvalidBody = `{"error":"input_invalid","fields":["handle"]}`
	nameInvalidBody   = `{"error":"input_invalid","fields":["displayName"]}`
)

// wantProfile は、tb の利用者の、現在のプロフィールが、want であることを確かめる。
func (tb *tab) wantProfile(want profile) {
	tb.b.a.t.Helper()
	if got := tb.b.openTab().me; got != want {
		tb.b.a.t.Errorf("プロフィールが違う: got %+v, want %+v", got, want)
	}
}

// nextProfile は、配信の接続に、次に届いた、プロフィールの変更を返す。ほかのもの(プレゼンスの変化を除く)が、先に届けば、失敗とする。
func nextProfile(t *testing.T, conn *websocket.Conn) profile {
	t.Helper()
	f := nextButPresence(t, conn)
	if f.Type != "profile" {
		t.Fatalf("プロフィールの変更ではないものが、届いた: %+v", f)
	}
	return f.Profile
}

// PF-01、PF-02: 一方だけ、または、両方を書き換えられる。番号は、変更のたびに、1つ進む。起動し直した後も、残る。
// ログインし直さずに使い続けられ、連絡先と秘密は、変わらない。相手を指定する値も、変わらない。
func TestProfileEdit_Flow(t *testing.T) {
	a := startFileApp(t)
	alice, bob := pair(a)
	found := bob.find("alice_01")

	want := profile{ID: alice.me.ID, Handle: "alice_01", DisplayName: "新しいアリス", Seq: 1}
	if got := alice.edit("alice_01", "新しいアリス"); got != want {
		t.Errorf("表示名だけの編集の結果が違う: %+v", got)
	}
	want.Handle, want.Seq = "new_alice", 2
	if got := alice.edit("new_alice", "新しいアリス"); got != want {
		t.Errorf("識別名だけの編集の結果が違う: %+v", got)
	}
	want.Handle, want.DisplayName, want.Seq = "alice_03", "アリス三", 3
	cookie := alice.b.cookie
	if got := alice.edit("Alice_03", "  アリス三 "); got != want {
		t.Errorf("両方の編集の結果が違う: %+v", got)
	}
	if alice.b.cookie != cookie {
		t.Error("編集で、資格が変わった")
	}

	a.restart()
	alice.wantProfile(want)
	if got := a.browser().login("alice@example.com", secretOf+"alice").me; got != want {
		t.Errorf("ログインの応答のプロフィールが違う: %+v", got)
	}
	// 変更の前に得た、相手を指定する値で、会話を開け、送信できる。
	bob.send(found.ID, id2, "変更の後")
	if got := bob.history(found.ID); len(got) != 2 {
		t.Errorf("会話の履歴が違う: %+v", got)
	}
}

// PF-02: 以前の識別名での特定は、居ない場合と同じ応答になり、待たずに、ほかの利用者の変更と、登録に使える。元の識別名に戻せる。
// 特定の結果に、番号を添えない(PF-15)。
func TestProfileEdit_OldHandleIsReleased(t *testing.T) {
	a := startApp(t)
	alice, bob, carol := trio(a)
	notFound := carol.findRaw("nobody_99")

	alice.edit("new_alice", "アリス")
	if got := carol.findRaw("alice_01"); !got.same(notFound) {
		t.Errorf("以前の識別名への応答が、居ない場合と違う: %d %s", got.status, got.body)
	}
	found := carol.findRaw("new_alice")
	found.want(t, 200, `{"partner":{"id":"`+alice.me.ID+`","handle":"new_alice","displayName":"アリス"}}`)

	bob.edit("alice_01", "ボブ")
	if got := carol.find("alice_01"); got.ID != bob.me.ID {
		t.Errorf("使い始めた利用者が、返らない: %+v", got)
	}
	alice.editRaw("alice_01", "アリス").want(t, 409, handleTakenBody)
	bob.edit("bob_01", "ボブ")
	alice.edit("alice_01", "アリス")
	if got := carol.find("alice_01"); got.ID != alice.me.ID {
		t.Errorf("元の識別名に、戻せない: %+v", got)
	}
	// 手放された識別名で、登録できる。
	a.browser().completeRegistration(a.apply("dave@example.com"), "new_alice", "デイブ", validSecret).want(t, 200, `{}`)
}

// PF-03: 検証の境界(RL-05)と、示される項目。欠けた項目と、文字列でない値も、その項目が正しくないものとして、拒否する。
// 拒否では、どちらの項目も変わらず、数えない(PF-05)。
func TestProfileEdit_Validation(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	long := strings.Repeat("あ", 31)
	for _, tt := range []struct {
		body any
		want string
	}{
		{map[string]any{"handle": "al", "displayName": "新しい名前"}, handleInvalidBody},
		{map[string]any{"handle": strings.Repeat("a", 21), "displayName": "新しい名前"}, handleInvalidBody},
		{map[string]any{"handle": "new-alice", "displayName": "新しい名前"}, handleInvalidBody},
		{map[string]any{"handle": "new_alice", "displayName": long}, nameInvalidBody},
		{map[string]any{"handle": "new_alice", "displayName": "  "}, nameInvalidBody},
		{map[string]any{"handle": "new_alice", "displayName": "a\nb"}, nameInvalidBody},
		{map[string]any{"handle": "al", "displayName": long}, bothInvalidBody},
		{map[string]any{"handle": "new_alice"}, nameInvalidBody},
		{map[string]any{"displayName": "新しい名前"}, handleInvalidBody},
		{map[string]any{}, bothInvalidBody},
		{map[string]any{"handle": 12345, "displayName": "新しい名前"}, handleInvalidBody},
		{map[string]any{"handle": "new_alice", "displayName": []string{"名前"}}, nameInvalidBody},
	} {
		alice.b.post("/api/account/profile", alice.mark, tt.body).want(t, 422, tt.want)
	}
	alice.wantProfile(alice.me)

	// 境界の内側は、受け付ける。上の12回の拒否は、上限(10回)の数に、入っていない。
	for i, in := range [][2]string{{"abc", "あ"}, {strings.Repeat("a", 20), strings.Repeat("あ", 30)}} {
		want := profile{ID: alice.me.ID, Handle: in[0], DisplayName: in[1], Seq: int64(i + 1)}
		if got := alice.edit(in[0], in[1]); got != want {
			t.Errorf("境界の値の結果が違う: %+v", got)
		}
	}
}

// PF-04: ほかの利用者の識別名(大文字と小文字だけが違うものを含む)は、拒否され、表示名も変わらない。同じ表示名は、使える。
func TestProfileEdit_HandleTaken(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	a.register("bob", "ボブ")
	for _, handle := range []string{"bob_01", "BOB_01"} {
		alice.editRaw(handle, "新しい名前").want(t, 409, handleTakenBody)
	}
	alice.wantProfile(alice.me)
	alice.edit("alice_01", "ボブ")
}

// PF-04: 同じ識別名への、2人の同時の変更と、変更と登録の完了の同時で、その識別名を持つ利用者は、1人だけである。
// 保存できなかった側は、重複か、処理の失敗で拒否され、プロフィールは変わらず、やり直すと、重複になる。
func TestProfileEdit_ConcurrentSameHandle(t *testing.T) {
	a := startFileApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	wantLost := func(resp response) {
		t.Helper()
		if resp.status == 500 {
			resp.want(t, 500, `{"error":"internal"}`)
		} else {
			resp.want(t, 409, handleTakenBody)
		}
	}
	tabs := [2]*tab{alice, bob}
	for round := range 3 {
		handle := fmt.Sprintf("shared_%d", round)
		before := [2]profile{alice.b.openTab().me, bob.b.openTab().me}
		got := together(
			func() response { return alice.editRaw(handle, "競う人") },
			func() response { return bob.editRaw(handle, "競う人") },
		)
		won := 0
		if got[1].status == 200 {
			won = 1
		}
		if got[won].status != 200 {
			t.Fatalf("どちらも、保存できなかった: %+v", got)
		}
		lost := 1 - won
		wantLost(got[lost])
		tabs[lost].wantProfile(before[lost])
		tabs[lost].editRaw(handle, "競う人").want(t, 409, handleTakenBody)
		if me := tabs[won].b.openTab().me; me.Handle != handle || me.Seq != before[won].Seq+1 {
			t.Errorf("保存した側のプロフィールが違う: %+v", me)
		}
	}
	a.clock.advance(time.Hour)

	for round := range 3 {
		handle := fmt.Sprintf("racer_%d", round)
		credential, registrant := a.apply(fmt.Sprintf("racer%d@example.com", round)), a.browser()
		before := alice.b.openTab().me
		register := func() response { return registrant.completeRegistration(credential, handle, "競う人", validSecret) }
		got := together(func() response { return alice.editRaw(handle, "競う人") }, register)
		if (got[0].status == 200) == (got[1].status == 200) {
			t.Fatalf("保存できたのが、1人でない: %+v", got)
		}
		if got[0].status == 200 {
			wantLost(got[1])
			register().want(t, 409, handleTakenBody)
			continue
		}
		wantLost(got[0])
		alice.wantProfile(before)
		alice.editRaw(handle, "競う人").want(t, 409, handleTakenBody)
	}
}

// PF-05: 編集の求めは、1時間の間に、10回目を受け付け、11回目を拒否する。識別名が使われている求めと、何も変えない求めを数える。
// 超えた求めへの応答は、識別名が使われているかどうかに依らない。ほかの利用者の求めと、相手の特定は、影響を受けない。
func TestProfileEdit_Limit(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	for i := range 10 {
		switch i % 3 {
		case 0:
			alice.edit("alice_01", fmt.Sprintf("アリス%d", i))
		case 1:
			alice.editRaw("bob_01", "アリス").want(t, 409, handleTakenBody)
		case 2:
			alice.editRaw("alice_01", fmt.Sprintf("アリス%d", i-2)).want(t, 200, profileBody(alice.b.openTab().me))
		}
		if i == 0 {
			a.clock.advance(time.Minute)
		}
	}
	last := alice.b.openTab().me
	for _, handle := range []string{"bob_01", "new_alice", "alice_01"} {
		alice.editRaw(handle, "超えた求め").want(t, 429, rateLimitedBody)
	}
	// 検証は、上限より先に判定する。
	alice.editRaw("al", "超えた求め").want(t, 422, handleInvalidBody)
	// 同じ利用者の、別のブラウザも、同じ数である。
	a.browser().login("alice@example.com", secretOf+"alice").editRaw("new_alice", "超えた求め").want(t, 429, rateLimitedBody)
	alice.wantProfile(last)
	bob.edit("bob_01", "新しいボブ")
	alice.find("bob_01")
	if line := "event=rate_limited source=" + alice.b.ip + " user_id=" + alice.me.ID + " limit=profile_edit_per_user"; !strings.Contains(a.logs.String(), line) {
		t.Errorf("上限の超過が、記録されていない: %s", a.logs.String())
	}

	// 最初の求めから、1時間の直前と、ちょうど。
	a.clock.advance(59*time.Minute - time.Nanosecond)
	alice.editRaw("new_alice", "アリス").want(t, 429, rateLimitedBody)
	a.clock.advance(time.Nanosecond)
	alice.edit("new_alice", "アリス")
	alice.editRaw("newer_alice", "アリス").want(t, 429, rateLimitedBody)
}

// profileBody は、編集の応答の本体を返す。表示名は、JSON の変換が、表記を直さないものに限る。
func profileBody(p profile) string {
	return fmt.Sprintf(`{"profile":{"id":"%s","handle":"%s","displayName":"%s","seq":%d}}`, p.ID, p.Handle, p.DisplayName, p.Seq)
}

// PF-06: 揃えた後の値が、どちらも今の値と同じ求めは、成功として応え、番号が進まない。
func TestProfileEdit_Unchanged(t *testing.T) {
	a := startApp(t)
	alice := a.user("alice", "アリス")
	want := alice.edit("alice_01", "新しいアリス")
	for _, in := range [][2]string{{"alice_01", "新しいアリス"}, {"ALICE_01", " 新しいアリス "}} {
		if got := alice.edit(in[0], in[1]); got != want {
			t.Errorf("何も変えない求めの結果が違う: %+v", got)
		}
	}
	alice.wantProfile(want)
}

// PF-08、PF-09、PF-11、PF-13、PF-15: 変更は、本人と、会話が成立している相手の、接続中の、すべての接続に届く。
// 会話が成立していない利用者には、届かず、成立した後の変更が、届く。ログアウトした接続には、届かない。
func TestProfileEdit_Delivered(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	carol := a.user("carol", "キャロル")
	bobOther := a.browser().login("bob@example.com", secretOf+"bob")
	aliceConns := []*websocket.Conn{alice.stream(), a.browser().login("alice@example.com", secretOf+"alice").stream()}
	bobConn, bobOtherConn, carolConn := bob.stream(), bobOther.stream(), carol.stream()
	wantAll := func(want profile, conns ...*websocket.Conn) {
		t.Helper()
		for i, conn := range conns {
			if got := nextProfile(t, conn); got != want {
				t.Errorf("接続%d に届いた変更が違う: got %+v, want %+v", i, got, want)
			}
		}
	}

	wantAll(alice.edit("new_alice", "新しいアリス"), append(aliceConns, bobConn, bobOtherConn)...)

	// キャロルが、最初のメッセージを送る。キャロルに、先に届くものは、自分のメッセージであり、変更は、届いていない。
	carol.send(alice.me.ID, id2, "はじめまして")
	for _, conn := range append(aliceConns, carolConn) {
		if f := nextButPresence(t, conn); f.Type != "message" {
			t.Errorf("メッセージより先に、届いた: %+v", f)
		}
	}
	bobOther.logout().want(t, 200, `{}`)
	wantNoticeThenClosed(t, bobOtherConn)
	wantAll(alice.edit("newer_alice", "新しいアリス"), append(aliceConns, bobConn, carolConn)...)
}

// PF-03、PF-04、PF-05、PF-06: 何も変えない求めと、拒否された求めでは、本人にも、相手にも、何も届かない。
func TestProfileEdit_NothingDeliveredWithoutChange(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	conns := []*websocket.Conn{alice.stream(), a.browser().login("alice@example.com", secretOf+"alice").stream(), bob.stream()}

	alice.edit("ALICE_01", " アリス ")
	alice.editRaw("al", "新しいアリス").want(t, 422, handleInvalidBody)
	for range 9 {
		alice.editRaw("bob_01", "新しいアリス").want(t, 409, handleTakenBody)
	}
	alice.editRaw("new_alice", "新しいアリス").want(t, 429, rateLimitedBody)

	// 変更は、応答より先に、待ち行列に入る。後から送ったメッセージが、先に届けば、変更は、届いていない。
	bob.send(alice.me.ID, id2, "後のメッセージ")
	for i, conn := range conns {
		if f := nextButPresence(t, conn); f.Type != "message" {
			t.Errorf("接続%d に、変更が届いた: %+v", i, f)
		}
	}
}

// PF-07: 2つの端末から、同時に、異なる値で求めても、保存されるのは、一方の求めの組であり、番号は、2つ進む。
// 本人と相手に届いた変更のうち、番号の最も大きいものが、保管されたものと一致する。
func TestProfileEdit_ConcurrentSameUser(t *testing.T) {
	a := startFileApp(t)
	alice, bob := pair(a)
	other := a.browser().login("alice@example.com", secretOf+"alice")
	conns := []*websocket.Conn{alice.stream(), bob.stream()}
	for round := range 4 {
		inputs := [2][2]string{{fmt.Sprintf("first_%d", round), fmt.Sprintf("一方%d", round)}, {fmt.Sprintf("second_%d", round), fmt.Sprintf("他方%d", round)}}
		got := together(
			func() response { return alice.editRaw(inputs[0][0], inputs[0][1]) },
			func() response { return other.editRaw(inputs[1][0], inputs[1][1]) },
		)
		saved := alice.b.openTab().me
		if saved.Seq != int64(2*round+2) {
			t.Errorf("番号が違う: %+v", saved)
		}
		// 保管されたプロフィールは、番号の大きい方の応答と、一致する。
		matched := 0
		for i, resp := range got {
			var v struct {
				Profile profile `json:"profile"`
			}
			if err := json.Unmarshal([]byte(resp.body), &v); err != nil || resp.status != 200 {
				t.Fatalf("同時の求めが、成功しない: %d %s", resp.status, resp.body)
			}
			if v.Profile.Handle != inputs[i][0] || v.Profile.DisplayName != inputs[i][1] {
				t.Errorf("応答が、求めの組でない: %+v", v.Profile)
			}
			if v.Profile == saved {
				matched++
			}
		}
		if matched != 1 {
			t.Errorf("保管されたプロフィールが、一方の求めの組でない: %+v / %+v", saved, got)
		}
		// 届く順は、定まらない。届いた2つのうち、番号の大きいものが、保管されたものである。
		for i, conn := range conns {
			latest := nextProfile(t, conn)
			if second := nextProfile(t, conn); second.Seq > latest.Seq {
				latest = second
			}
			if latest != saved {
				t.Errorf("接続%d に届いた、番号の最も大きい変更が、保管と違う: got %+v, want %+v", i, latest, saved)
			}
		}
	}
}

// PF-14: ほかの利用者を指す値を、本体に添えても、変わるのは、ログイン状態の利用者だけである。
// ログイン状態がない、または、無効な要求の拒否は、TestOperationsRequireSession と TestStaleTabAfterAnotherUserLogsIn が確かめる。
func TestProfileEdit_IgnoresOtherUserInBody(t *testing.T) {
	a := startApp(t)
	alice, bob := a.user("alice", "アリス"), a.user("bob", "ボブ")
	resp := alice.b.post("/api/account/profile", alice.mark, map[string]any{
		"handle": "new_alice", "displayName": "新しいアリス",
		"id": bob.me.ID, "userId": bob.me.ID, "user": bob.me.ID, "partnerId": bob.me.ID, "seq": 99,
	})
	want := profile{ID: alice.me.ID, Handle: "new_alice", DisplayName: "新しいアリス", Seq: 1}
	resp.want(t, 200, profileBody(want))
	alice.wantProfile(want)
	bob.wantProfile(bob.me)
}

// PF-10、PF-15、PF-16、PF-17、PF-19: 記録と、応答。
//   - 変更の後、どの取得の応答にも、以前の値がない。応答に、連絡先がない。
//   - 変更は、記録しない。拒否と失敗の記録に、識別名と表示名がなく、記録の区切りとして解釈されうる入力で、記録が偽られない。
//   - 問い合わせや、画面の記述として解釈されうる表示名を、そのままの文字として保存する。
//   - 処理の失敗の応答は、符号だけであり、プロフィールは変わらない。
func TestProfileEdit_RecordsAndResponses(t *testing.T) {
	a := startFileApp(t)
	alice, bob := pair(a)
	lines := func() int { return strings.Count(a.logs.String(), "\n") }
	before := lines()

	const hostile = "'; DROP TABLE users; --<b>"
	alice.edit("first_alice", "最初の変更")
	if got := alice.edit("second_alice", hostile); got.DisplayName != hostile {
		t.Errorf("表示名が、そのままの文字でない: %q", got.DisplayName)
	}
	alice.editRaw("bob_01", "拒否された名前").want(t, 409, handleTakenBody)
	alice.editRaw("x\nevent=logout user_id=forged", "偽\nevent=logout").want(t, 422, bothInvalidBody)
	if got := lines() - before; got != 0 {
		t.Errorf("変更、または、検証と重複の拒否が、記録に加わった: %s", a.logs.String())
	}

	convs, _ := bob.conversations(nil)
	if len(convs) != 1 || convs[0].Partner.Handle != "second_alice" || convs[0].Partner.DisplayName != hostile {
		t.Errorf("一覧の相手が、変更後のものでない: %+v", convs)
	}
	var bodies strings.Builder
	for _, resp := range []response{
		alice.b.do("GET", "/api/session", "", nil), alice.conversationsRaw(nil), alice.historyRaw(bob.me.ID),
		bob.conversationsRaw(nil), bob.historyRaw(alice.me.ID), bob.findRaw("second_alice"), bob.findRaw("alice_01"),
		alice.editRaw("second_alice", hostile),
	} {
		bodies.WriteString(resp.body)
	}
	for _, old := range []string{"alice_01", "アリス", "first_alice", "最初の変更", "@example.com"} {
		if strings.Contains(bodies.String(), old) {
			t.Errorf("応答に、%q がある: %s", old, bodies.String())
		}
	}

	// 上限の超過(ここまでに、4回を数えている)と、処理の失敗(保管先を閉じる)。
	for range 6 {
		alice.edit("second_alice", hostile)
	}
	alice.editRaw("over_alice", "超えた名前").want(t, 429, rateLimitedBody)
	a.clock.advance(time.Hour)
	saved := alice.b.openTab().me
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	alice.editRaw("failed_alice", "失敗した名前").want(t, 500, `{"error":"internal"}`)
	a.restart()
	alice.wantProfile(saved)

	logs := a.logs.String()
	for _, want := range []string{"event=rate_limited", "route=edit_profile"} {
		if !strings.Contains(logs, want) {
			t.Errorf("%q が、記録されていない: %s", want, logs)
		}
	}
	for _, value := range []string{
		"alice_01", "アリス", "first_alice", "最初の変更", "second_alice", "DROP TABLE", "bob_01", "拒否された名前",
		"forged", "偽", "over_alice", "超えた名前", "failed_alice", "失敗した名前",
	} {
		if strings.Contains(logs, value) {
			t.Errorf("記録に、%q が現れた", value)
		}
	}
}

// fetchedProfiles は、一覧(after があれば、その続き)の応答の、本人と、相手のプロフィールを返す。
func (tb *tab) fetchedProfiles(after *string) (me profile, partners []profile) {
	tb.b.a.t.Helper()
	resp := tb.conversationsRaw(after)
	var v struct {
		Me            profile        `json:"me"`
		Conversations []conversation `json:"conversations"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil || resp.status != 200 {
		tb.b.a.t.Fatalf("一覧の応答が違う: %d %s", resp.status, resp.body)
	}
	for _, c := range v.Conversations {
		partners = append(partners, c.Partner)
	}
	return v.Me, partners
}

// openedPartner は、会話を開く取得の応答の、相手のプロフィールを返す。添えられていない場合は、nil を返す。
func (tb *tab) openedPartner(user string) *profile {
	tb.b.a.t.Helper()
	resp := tb.historyRaw(user)
	var v struct {
		Partner *profile `json:"partner"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil || resp.status != 200 || !strings.Contains(resp.body, `"partner":`) {
		tb.b.a.t.Fatalf("履歴の応答が違う: %d %s", resp.status, resp.body)
	}
	return v.Partner
}

// PF-10、PF-13: 変更の後に接続した相手と、本人の別の端末は、一覧と、会話を開く取得から、変更後のプロフィールと番号を得る。
// 接続より前の変更は、取得に含まれ、後の変更は、配信に届く。
func TestProfileEdit_FetchedAfterChange(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	want := alice.edit("new_alice", "新しいアリス")

	conn := bob.stream()
	me, partners := bob.fetchedProfiles(nil)
	if me != bob.me || len(partners) != 1 || partners[0] != want {
		t.Errorf("一覧のプロフィールが違う: %+v %+v, want %+v", me, partners, want)
	}
	if got := bob.openedPartner(alice.me.ID); got == nil || *got != want {
		t.Errorf("会話を開く取得の、相手が違う: %+v, want %+v", got, want)
	}
	other := a.browser().login("alice@example.com", secretOf+"alice")
	if me, _ := other.fetchedProfiles(nil); me != want {
		t.Errorf("一覧の、本人が違う: %+v, want %+v", me, want)
	}
	// 続きの取得にも、本人を入れる。
	after := "0_" + noSuchUser
	if me, partners := other.fetchedProfiles(&after); me != want || len(partners) != 0 {
		t.Errorf("続きの取得のプロフィールが違う: %+v %+v", me, partners)
	}
	// 遡る取得には、添えない。
	if resp := bob.olderRaw(alice.me.ID, "2"); !strings.Contains(resp.body, `"partner":null`) || strings.Contains(resp.body, "new_alice") {
		t.Errorf("遡る取得の応答が違う: %s", resp.body)
	}

	later := alice.edit("newer_alice", "新しいアリス")
	if got := nextProfile(t, conn); got != later || got.Seq <= want.Seq {
		t.Errorf("接続の後の変更が違う: %+v, want %+v", got, later)
	}
}

// PF-11、PF-15: 会話が成立していない間は、どの取得の応答にも、プロフィールがない。
// 特定では、変更後のものが、番号なしで返る。最初の送信の後は、一覧と、会話を開く取得が、番号のあるものを返し、以後の変更が届く。
func TestProfileEdit_NotFetchedBeforeConversation(t *testing.T) {
	a := startApp(t)
	alice, _ := pair(a)
	carol := a.user("carol", "キャロル")
	conn := carol.stream()
	want := alice.edit("new_alice", "新しいアリス")

	for i, resp := range []response{
		carol.historyRaw(alice.me.ID), carol.olderRaw(alice.me.ID, "1"), carol.olderRaw(alice.me.ID, "5"), carol.conversationsRaw(nil),
	} {
		if resp.status != 200 || strings.Contains(resp.body, "alice") || strings.Contains(resp.body, "アリス") || strings.Contains(resp.body, alice.me.ID) {
			t.Errorf("応答%d に、成立していない相手のプロフィールがある: %d %s", i, resp.status, resp.body)
		}
	}
	if got := carol.openedPartner(alice.me.ID); got != nil {
		t.Errorf("成立していない相手のプロフィールを、添えた: %+v", got)
	}
	unnumbered := want
	unnumbered.Seq = 0
	if got := carol.find("new_alice"); got != unnumbered {
		t.Errorf("特定の結果が違う: %+v", got)
	}

	carol.send(alice.me.ID, id2, "はじめまして")
	if f := nextButPresence(t, conn); f.Type != "message" {
		t.Errorf("メッセージより先に、届いた: %+v", f)
	}
	if _, partners := carol.fetchedProfiles(nil); len(partners) != 1 || partners[0] != want {
		t.Errorf("成立した後の一覧の相手が違う: %+v, want %+v", partners, want)
	}
	if got := carol.openedPartner(alice.me.ID); got == nil || *got != want {
		t.Errorf("成立した後の、会話を開く取得の相手が違う: %+v, want %+v", got, want)
	}
	later := alice.edit("newer_alice", "新しいアリス")
	if got := nextProfile(t, conn); got != later {
		t.Errorf("成立した後の変更が違う: %+v, want %+v", got, later)
	}
}
