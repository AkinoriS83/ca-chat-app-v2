package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// プロフィールの編集の仕様の基準(PF-01〜)。

// listedMe は、一覧の応答に添えられた、本人のプロフィールを返す。
func listedMe(tb *tab, after *string) profile {
	tb.b.a.t.Helper()
	resp := tb.conversationsRaw(after)
	var v struct {
		Me *profile `json:"me"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil || resp.status != http.StatusOK || v.Me == nil {
		tb.b.a.t.Fatalf("一覧の応答が違う: %d %s", resp.status, resp.body)
	}
	return *v.Me
}

// partnerIn は、履歴の応答に添えられた、相手のプロフィールを返す。添えられていない場合は、nil を返す。
func partnerIn(t *testing.T, resp response) *profile {
	t.Helper()
	var v struct {
		Partner *profile `json:"partner"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil || resp.status != http.StatusOK || !strings.Contains(resp.body, `"partner":`) {
		t.Fatalf("履歴の応答が違う: %d %s", resp.status, resp.body)
	}
	return v.Partner
}

// PF-10、PF-13、PF-15: 一覧の取得は、本人のプロフィールを、会話を開く取得は、会話が成立している相手のプロフィールを添える。
// 成立していない相手の、どの取得の応答にも、その相手のプロフィールがない。遡る取得には、添えない。
func TestProfile_AttachedToFetches(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	carol := a.user("carol", "キャロル")

	after := "0_" + alice.me.ID
	for _, tb := range []*tab{alice, bob, carol} {
		if got := listedMe(tb, nil); got != tb.me {
			t.Errorf("一覧の、本人のプロフィールが違う: %+v, want %+v", got, tb.me)
		}
		if got := listedMe(tb, &after); got != tb.me {
			t.Errorf("続きの取得の、本人のプロフィールが違う: %+v, want %+v", got, tb.me)
		}
	}
	if got := partnerIn(t, bob.historyRaw(alice.me.ID)); got == nil || *got != alice.me {
		t.Errorf("会話を開く取得の、相手のプロフィールが違う: %+v", got)
	}
	if got := partnerIn(t, bob.olderRaw(alice.me.ID, "5")); got != nil {
		t.Errorf("遡る取得に、相手のプロフィールが添えられた: %+v", got)
	}

	for _, resp := range []response{carol.historyRaw(alice.me.ID), carol.olderRaw(alice.me.ID, "5"), carol.conversationsRaw(nil)} {
		if resp.status != http.StatusOK || strings.Contains(resp.body, alice.me.Handle) || strings.Contains(resp.body, alice.me.DisplayName) {
			t.Errorf("成立していない相手のプロフィールが、返った: %d %s", resp.status, resp.body)
		}
	}
	// 最初のメッセージで、会話が成立すると、双方の取得に添えられる(PF-11)。
	carol.send(alice.me.ID, id2, "最初")
	if got := partnerIn(t, carol.historyRaw(alice.me.ID)); got == nil || *got != alice.me {
		t.Errorf("成立した後の、相手のプロフィールが違う: %+v", got)
	}
	if got := partnerIn(t, alice.historyRaw(carol.me.ID)); got == nil || *got != carol.me {
		t.Errorf("成立した後の、相手のプロフィールが違う: %+v", got)
	}
}

const (
	handleTakenBody    = `{"error":"handle_taken"}`
	handleInvalidBody  = `{"error":"input_invalid","fields":["handle"]}`
	nameInvalidBody    = `{"error":"input_invalid","fields":["displayName"]}`
	profileInvalidBody = `{"error":"input_invalid","fields":["handle","displayName"]}`
)

// profileOf は、編集の求めの、成功の応答から、プロフィールを取り出す。
func profileOf(t *testing.T, resp response) profile {
	t.Helper()
	var v struct {
		Profile profile `json:"profile"`
	}
	if err := json.Unmarshal([]byte(resp.body), &v); err != nil || resp.status != http.StatusOK || v.Profile.ID == "" {
		t.Fatalf("編集の応答が違う: %d %s", resp.status, resp.body)
	}
	return v.Profile
}

// change は、時刻を1秒進めてから、プロフィールを変え、返されたものを確かめて返す。
// 時刻を進めるのは、順に行われた変更の、更新の日時を、保存の順に大きくするためである(ADR-0029)。
func (tb *tab) change(handle, displayName string) profile {
	a := tb.b.a
	a.t.Helper()
	a.clock.advance(time.Second)
	got := profileOf(a.t, tb.edit(handle, displayName))
	want := profile{
		ID: tb.me.ID, Handle: handle, DisplayName: displayName, UpdatedAt: a.clock.now().UTC().Format("2006-01-02T15:04:05.000Z"),
	}
	if got != want {
		a.t.Fatalf("変更後のプロフィールが違う: got %+v, want %+v", got, want)
	}
	return got
}

// nextProfile は、配信の接続に、次に届いた(プレゼンスのほかの)ものが、プロフィールの変更であることを確かめて返す。
func nextProfile(t *testing.T, conn *websocket.Conn) profile {
	t.Helper()
	f := nextFrame(t, conn)
	if f.Type != "profile" {
		t.Fatalf("プロフィールの変更ではないものが、届いた: %+v", f)
	}
	return f.Profile
}

func wantProfile(t *testing.T, conn *websocket.Conn, want profile) {
	t.Helper()
	if got := nextProfile(t, conn); got != want {
		t.Errorf("届いたプロフィールが違う: got %+v, want %+v", got, want)
	}
}

// wantNoProfile は、それまでに、プロフィールの変更が届いていないことを、時間を待たずに確かめる。
// from から to へ、メッセージを送り、2人の接続 conns に、次に届く(プレゼンスのほかの)ものが、それであることを確かめる。
func wantNoProfile(t *testing.T, from, to *tab, n int, conns ...*websocket.Conn) {
	t.Helper()
	sent := from.send(to.me.ID, sendIDOf(n), "確かめるための送信")
	for _, conn := range conns {
		if f := nextFrame(t, conn); f.Type != "message" || f.Message.Position != sent.Position {
			t.Errorf("メッセージより先に、届いた: %+v", f)
		}
	}
}

// PF-01: 表示名だけ、識別名だけ、両方を書き換えられる。書き換えていない項目、ログイン状態、秘密、連絡先は、変わらない。
// 変更は、起動し直した後も、残る。
func TestProfile_Edit(t *testing.T) {
	a := startFileApp(t)
	alice := a.user("alice", "アリス")
	cookie := alice.b.cookie

	alice.change("alice_01", "新しい名")
	alice.change("alice_02", "新しい名")
	last := alice.change("alice_03", "三度目")
	if alice.b.cookie != cookie {
		t.Error("編集の応答が、Cookie を変えた")
	}
	if got := listedMe(alice, nil); got != last {
		t.Errorf("一覧の、本人のプロフィールが違う: %+v", got)
	}

	a.restart()
	if got := alice.b.openTab(); got.me != last || got.mark != alice.mark {
		t.Errorf("起動し直した後の、ログイン状態が違う: %+v", got)
	}
	if got := a.browser().login("alice@example.com", alice.secret()); got.me != last {
		t.Errorf("同じ連絡先と秘密でログインした利用者が違う: %+v", got.me)
	}
}

// PF-02: 以前の識別名は、居ない場合と同じ応答になり、待たずに、変更と、登録に使える。使われていなければ、戻せる。
// 変更の前に得た、相手を指定する値は、変更の後も、同じ利用者を指す。
func TestProfile_OldHandleIsReleased(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	carol := a.user("carol", "キャロル")

	changed := alice.change("alice_02", "アリス")
	if old, nobody := carol.findRaw("alice_01"), carol.findRaw("nobody_99"); old.status != 404 || !old.same(nobody) {
		t.Errorf("以前の識別名への応答が、居ない場合と違う: %+v / %+v", old, nobody)
	}
	if got := carol.find("alice_02"); got != changed {
		t.Errorf("新しい識別名で、特定した相手が違う: %+v", got)
	}

	taken := bob.change("alice_01", "ボブ")
	if got := carol.find("alice_01"); got != taken {
		t.Errorf("識別名を使い始めた利用者が、特定されない: %+v", got)
	}
	alice.edit("alice_01", "アリス").want(t, 409, handleTakenBody)
	if resp := a.browser().completeRegistration(a.apply("dave@example.com"), "bob_01", "デイブ", validSecret); resp.status != 200 {
		t.Errorf("以前の識別名で、登録できない: %d %s", resp.status, resp.body)
	}
	bob.edit("bob_01", "ボブ").want(t, 409, handleTakenBody)
	bob.change("bob_02", "ボブ")
	back := alice.change("alice_01", "アリス")

	// 特定した時点の値で、送信と、履歴の取得ができる。
	bob.send(alice.me.ID, id2, "変更の後")
	if got := bob.history(alice.me.ID); len(got) != 2 || got[0].SenderID != alice.me.ID {
		t.Errorf("変更の後の、履歴が違う: %+v", got)
	}
	if got := partnerIn(t, bob.historyRaw(alice.me.ID)); got == nil || *got != back {
		t.Errorf("相手を指定する値が、同じ利用者を指していない: %+v", got)
	}
}

// PF-03: 入力の検証の境界(RL-05)。どの拒否でも、何も変わらず、何も届かない。揃えた形で、保存される。
func TestProfile_Validation(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching, own := bob.stream(), alice.stream()

	for _, handle := range []any{"", "ab", strings.Repeat("a", 21), "alice-01", "アリス", " alice_01", "alice_01\n", 12345, nil, []string{"alice_02"}} {
		alice.editRaw(map[string]any{"handle": handle, "displayName": "変更後"}).want(t, 422, handleInvalidBody)
	}
	for _, name := range []any{"", " \u3000", "\u200b", strings.Repeat("あ", 31), "a\nb", "a\tb", "a\x00b", 1, nil, map[string]string{"a": "b"}} {
		alice.editRaw(map[string]any{"handle": "alice_02", "displayName": name}).want(t, 422, nameInvalidBody)
	}
	alice.editRaw(map[string]any{"displayName": "変更後"}).want(t, 422, handleInvalidBody)
	alice.editRaw(map[string]any{"handle": "alice_02"}).want(t, 422, nameInvalidBody)
	alice.editRaw(map[string]any{}).want(t, 422, profileInvalidBody)
	alice.edit("a", "").want(t, 422, profileInvalidBody)
	alice.editRaw(nil).want(t, 400, `{"error":"invalid_request"}`)

	if got := listedMe(alice, nil); got != alice.me {
		t.Errorf("拒否した求めで、プロフィールが変わった: %+v", got)
	}
	wantNoProfile(t, alice, bob, 100, watching, own)

	// 境界の内側は、受け付ける。拒否した求めは、上限に数えていない(PF-05)。
	for _, tt := range []struct{ handle, name string }{
		{"abc", "a"}, {strings.Repeat("a", 20), strings.Repeat("あ", 30)}, {"0_9", strings.Repeat("😀", 30)},
	} {
		alice.change(tt.handle, tt.name)
	}
	if got := profileOf(t, alice.edit("ALICE_Z9", " \u3000前後の 空白\u3000 ")); got.Handle != "alice_z9" || got.DisplayName != "前後の 空白" {
		t.Errorf("揃えた形で、保存されていない: %+v", got)
	}
}

// PF-04: 使われている識別名では、表示名も、変わらない。自分の今の識別名は、当たらない。同じ表示名は、受け付ける。
func TestProfile_HandleTaken(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()
	for _, handle := range []string{"bob_01", "BOB_01"} {
		alice.edit(handle, "変更後").want(t, 409, handleTakenBody)
	}
	if got := listedMe(alice, nil); got != alice.me {
		t.Errorf("拒否した求めで、プロフィールが変わった: %+v", got)
	}
	wantNoProfile(t, alice, bob, 100, watching)
	wantProfile(t, watching, alice.change("alice_01", "ボブ"))
}

// PF-04: 同じ識別名への、同時の変更と、同時の登録の完了では、その識別名の利用者は、1人だけになる。
// 保存できなかった側は、変わらず、やり直すと、識別名が使われているとして拒否される。
func TestProfile_ConcurrentSameHandle(t *testing.T) {
	a := startFileApp(t)
	alice, bob := pair(a)
	carol := a.user("carol", "キャロル")
	// lost は、識別名が使われているとしての拒否か、処理の失敗である。
	lost := func(resp response) bool { return resp.status == 409 || resp.status == 500 }

	for round := range 4 {
		handle := fmt.Sprintf("wanted_%d", round)
		tabs := []*tab{alice, bob}
		before := []profile{listedMe(alice, nil), listedMe(bob, nil)}
		got := together(
			func() response { return alice.edit(handle, "アリス") },
			func() response { return bob.edit(handle, "ボブ") },
		)
		won := slices.IndexFunc(got, func(r response) bool { return r.status == 200 })
		if won < 0 || !lost(got[1-won]) {
			t.Fatalf("一方だけが、保存されていない: %+v", got)
		}
		if found := carol.find(handle); found.ID != tabs[won].me.ID {
			t.Errorf("識別名の利用者が違う: %+v", found)
		}
		if me := listedMe(tabs[1-won], nil); me != before[1-won] {
			t.Errorf("保存できなかった側が、変わった: %+v", me)
		}
		tabs[1-won].edit(handle, "やり直し").want(t, 409, handleTakenBody)

		handle = fmt.Sprintf("joined_%d", round)
		credential := a.apply(fmt.Sprintf("new%d@example.com", round))
		current := listedMe(alice, nil)
		complete := func() response { return a.browser().completeRegistration(credential, handle, "新規", validSecret) }
		// browser は、並行して呼べないため、同時に呼ぶのは、登録の側だけである。
		got = together(func() response { return alice.edit(handle, "アリス") }, complete)
		found := carol.find(handle)
		switch {
		case got[0].status == 200 && lost(got[1]):
			if found.ID != alice.me.ID {
				t.Errorf("識別名の利用者が違う: %+v", found)
			}
			complete().want(t, 409, handleTakenBody)
		case got[1].status == 200 && lost(got[0]):
			if found.ID == alice.me.ID || listedMe(alice, nil) != current {
				t.Errorf("保存できなかった側が、変わった: %+v", found)
			}
			alice.edit(handle, "アリス").want(t, 409, handleTakenBody)
		default:
			t.Fatalf("一方だけが、成り立っていない: %+v", got)
		}
		a.clock.advance(time.Hour)
	}
}

// PF-05: 10回目を受け付け、11回目を拒否し、最初の求めから1時間が経つと、受け付ける。使われている識別名と、何も変えない求めを、数え、
// 検証の拒否は、数えない。上限の応答は、識別名が使われているかに依らない。ほかの利用者と、相手の特定は、別に数える。
func TestProfile_Limit(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()

	alice.edit("bob_01", "アリス").want(t, 409, handleTakenBody) // 1回目
	a.clock.advance(time.Minute)
	if got := profileOf(t, alice.edit("alice_01", "アリス")); got != alice.me { // 2回目
		t.Errorf("何も変えない求めの応答が違う: %+v", got)
	}
	for range 12 {
		alice.edit("-", "アリス").want(t, 422, handleInvalidBody)
	}
	var last profile
	for i := range 8 { // 3回目から、10回目
		last = alice.change("alice_01", fmt.Sprintf("変更%d", i))
		wantProfile(t, watching, last)
	}
	for _, handle := range []string{"bob_01", "free_01", "alice_01"} {
		alice.edit(handle, "超過").want(t, 429, rateLimitedBody)
	}
	alice.edit("-", "超過").want(t, 422, handleInvalidBody)
	if got := listedMe(alice, nil); got != last {
		t.Errorf("上限を超えた求めで、変わった: %+v", got)
	}
	wantNoProfile(t, alice, bob, 100, watching)
	if !strings.Contains(a.logs.String(), "event=rate_limited source="+alice.b.ip+" user_id="+alice.me.ID+" limit=profile_edit_per_user") {
		t.Errorf("上限の超過が、記録されていない: %s", a.logs.String())
	}
	bob.change("bob_01", "ボブ2")
	alice.find("bob_01")

	// 最初の求めは、t0 である。その1時間後の直前まで、拒否する。
	a.clock.advance(t0.Add(time.Hour - time.Nanosecond).Sub(a.clock.now()))
	alice.edit("alice_01", "超過").want(t, 429, rateLimitedBody)
	a.clock.advance(time.Nanosecond)
	if got := profileOf(t, alice.edit("alice_01", "1時間後")); got.DisplayName != "1時間後" {
		t.Errorf("1時間後の求めの応答が違う: %+v", got)
	}
	alice.edit("alice_01", "超過").want(t, 429, rateLimitedBody)
}

// PF-06: 揃えた後の値が、どちらも今の値と同じ求めは、成功として応え、更新の日時を進めず、どの接続にも、何も届けない。
func TestProfile_NothingChanged(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	other := a.browser().login("alice@example.com", alice.secret())
	watching, own := bob.stream(), other.stream()
	a.clock.advance(time.Minute)
	for _, in := range [][2]string{{"alice_01", "アリス"}, {"ALICE_01", "\u3000アリス "}} {
		if got := profileOf(t, alice.edit(in[0], in[1])); got != alice.me {
			t.Errorf("何も変えない求めの応答が違う: %+v", got)
		}
	}
	wantNoProfile(t, alice, bob, 100, watching, own)
	if strings.Contains(a.logs.String(), "event=profile_changed") {
		t.Errorf("何も変えない求めが、変更として記録された: %s", a.logs.String())
	}
}

// PF-07: 2つの端末からの、同時の求めで、保存されたものと、届いたものは、どれも、一方の求めの組である。
// 時刻が同じであるため、届いたものと、保存されたものの一致は、確かめない(PF-07 が、許す場合である)。
func TestProfile_ConcurrentEdits(t *testing.T) {
	a := startFileApp(t)
	alice, bob := pair(a)
	other := a.browser().login("alice@example.com", alice.secret())
	watching := bob.stream()
	for round := range 4 {
		a.clock.advance(time.Hour)
		handles := [2]string{fmt.Sprintf("first_%d", round), fmt.Sprintf("second_%d", round)}
		names := [2]string{"一方", "もう一方"}
		got := together(
			func() response { return alice.edit(handles[0], names[0]) },
			func() response { return other.edit(handles[1], names[1]) },
		)
		sets := []profile{profileOf(t, got[0]), profileOf(t, got[1])}
		for i, p := range sets {
			if p.Handle != handles[i] || p.DisplayName != names[i] {
				t.Errorf("応答が、求めの組でない: %+v", p)
			}
		}
		if saved := listedMe(alice, nil); !slices.Contains(sets, saved) {
			t.Errorf("保存されたものが、一方の求めの組でない: %+v", saved)
		}
		for range 2 {
			if p := nextProfile(t, watching); !slices.Contains(sets, p) {
				t.Errorf("届いたものが、一方の求めの組でない: %+v", p)
			}
		}
	}
}

// PF-08、PF-09、PF-12: 変更は、相手の、すべての接続と、本人の、操作したタブを含む、すべての接続に、保存した順に届く。
// 一覧の並びは、変わらず、開き直さずに、送受信できる。
func TestProfile_DeliveredToPartnersAndSelf(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	carol := a.user("carol", "キャロル")
	a.clock.advance(time.Second)
	carol.send(bob.me.ID, id2, "後の会話")
	bobPhone := a.browser().login("bob@example.com", bob.secret())
	alicePhone := a.browser().login("alice@example.com", alice.secret())
	conns := []*websocket.Conn{bob.stream(), bob.b.openTab().stream(), bobPhone.stream(), alice.stream(), alice.b.openTab().stream(), alicePhone.stream()}
	order := func() []string {
		convs, _ := bob.conversations(nil)
		return partnerIDs(convs)
	}
	before := order()

	first, second := alice.change("alice_02", "一度目"), alice.change("alice_03", "二度目")
	if first.UpdatedAt >= second.UpdatedAt {
		t.Errorf("更新の日時が、文字列の順で、進んでいない: %q %q", first.UpdatedAt, second.UpdatedAt)
	}
	for _, conn := range conns {
		wantProfile(t, conn, first)
		wantProfile(t, conn, second)
	}
	if got := order(); !slices.Equal(got, before) {
		t.Errorf("一覧の並びが、変わった: %v / %v", got, before)
	}
	wantNoProfile(t, bob, alice, 100, conns...)
	wantNoProfile(t, alice, bob, 101, conns...)
}

// PF-10、PF-13: 変更の後にログインした相手と、本人の別の端末の取得は、変更後のプロフィールを返す。以前の値は、どの応答にもない。
func TestProfile_FetchedAfterChange(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	alicePhone := a.browser().login("alice@example.com", alice.secret())
	bob.logout().want(t, 200, `{}`)
	changed := alice.change("renamed_01", "改名後")

	bob = a.browser().login("bob@example.com", secretOf+"bob")
	convs, _ := bob.conversations(nil)
	if len(convs) != 1 || convs[0].Partner != changed {
		t.Errorf("一覧の、相手のプロフィールが違う: %+v", convs)
	}
	if got := partnerIn(t, bob.historyRaw(alice.me.ID)); got == nil || *got != changed {
		t.Errorf("会話を開く取得の、相手のプロフィールが違う: %+v", got)
	}
	if got := listedMe(alicePhone, nil); got != changed {
		t.Errorf("別の端末の、本人のプロフィールが違う: %+v", got)
	}
	for _, resp := range []response{
		bob.conversationsRaw(nil), bob.historyRaw(alice.me.ID), bob.olderRaw(alice.me.ID, "5"), alicePhone.conversationsRaw(nil),
	} {
		if strings.Contains(resp.body, "alice_01") || strings.Contains(resp.body, "アリス") {
			t.Errorf("以前の値が、応答にある: %s", resp.body)
		}
	}
}

// PF-11、PF-15: 会話が成立していない利用者には、特定していても、届かず、どの取得の応答にも、含まれない。
// 特定し直すか、最初のメッセージで会話が成立すると、変更後のものを得て、以後の変更が届く。
func TestProfile_NotSharedWithoutConversation(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	carol := a.user("carol", "キャロル")
	found := carol.find("alice_01")
	carol.history(found.ID)
	watching := carol.stream()

	changed := alice.change("alice_02", "変更後")
	wantNoProfile(t, bob, carol, 100, watching)
	for _, resp := range []response{carol.historyRaw(found.ID), carol.olderRaw(found.ID, "5"), carol.conversationsRaw(nil), carol.findRaw("alice_01")} {
		for _, hidden := range []string{"alice_0", "アリス", "変更後"} {
			if strings.Contains(resp.body, hidden) {
				t.Errorf("成立していない相手の %q が、応答にある: %s", hidden, resp.body)
			}
		}
	}
	if got := carol.find("alice_02"); got != changed {
		t.Errorf("特定し直した相手が違う: %+v", got)
	}

	carol.send(found.ID, id3, "最初")
	if got := next(t, watching); got.PartnerID != alice.me.ID {
		t.Errorf("送信が、届かない: %+v", got)
	}
	convs, _ := carol.conversations(nil)
	if i := slices.Index(partnerIDs(convs), alice.me.ID); i < 0 || convs[i].Partner != changed {
		t.Errorf("成立した後の、一覧が違う: %+v", convs)
	}
	wantProfile(t, watching, alice.change("alice_03", "成立の後"))
}

// PF-15: 無効になったログイン状態の接続には、届かない。期限を過ぎた接続には、変更の代わりに、知らせが届く。
func TestProfile_NotDeliveredToInvalidSessions(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	loggedOut, expired := a.browser().login("bob@example.com", bob.secret()), bob.stream()
	ended := loggedOut.stream()
	a.clock.advance(time.Hour)
	later := a.browser().login("alice@example.com", alice.secret())

	loggedOut.logout().want(t, 200, `{}`)
	later.change("alice_02", "ログアウトの後")
	wantNoticeThenClosed(t, ended)
	if got := nextProfile(t, expired); got.DisplayName != "ログアウトの後" {
		t.Errorf("有効な接続に届いたものが違う: %+v", got)
	}

	a.clock.advance(14*24*time.Hour - time.Hour)
	later.change("alice_03", "期限の後")
	wantNoticeThenClosed(t, expired)
}

// PF-14、PF-15: ほかの利用者を指す値を添えても、変わるのは、ログイン状態の利用者だけである。応答に、連絡先がない。
func TestProfile_OnlyOwnProfile(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	resp := alice.editRaw(map[string]any{
		"handle": "alice_02", "displayName": "変更後", "id": bob.me.ID, "userId": bob.me.ID, "updatedAt": "2099-01-01T00:00:00.000Z",
	})
	if got := profileOf(t, resp); got.ID != alice.me.ID || strings.HasPrefix(got.UpdatedAt, "2099") {
		t.Errorf("変わった利用者、または、更新の日時が違う: %+v", got)
	}
	if strings.Contains(resp.body, "@") {
		t.Errorf("応答に、連絡先がある: %s", resp.body)
	}
	if got := listedMe(bob, nil); got != bob.me {
		t.Errorf("ほかの利用者のプロフィールが、変わった: %+v", got)
	}
}

// PF-16、PF-17: 変更は、変えた項目の名前とともに記録される。表示名と識別名(拒否された入力を含む)は、ログに現れない。
// 解釈されうる文字列は、そのまま保存され、届き、ログの行を増やさない。
func TestProfile_LogsAndInterpretation(t *testing.T) {
	a := startApp(t)
	alice, bob := pair(a)
	watching := bob.stream()
	before := strings.Count(a.logs.String(), "\n")

	changes := []struct{ handle, name, changed string }{
		{"alice_01", "<img src=x onerror=alert(1)>", "display_name"},
		{"logged_02", "<img src=x onerror=alert(1)>", "handle"},
		{"logged_03", "'; DROP TABLE users; --", "handle,display_name"},
		{"logged_03", `a" event=logout user_id=forged`, "display_name"},
	}
	for _, c := range changes {
		wantProfile(t, watching, alice.change(c.handle, c.name))
	}
	alice.edit("logged_03", "x\nevent=forged").want(t, 422, nameInvalidBody)
	alice.edit("rejected'--", "拒否された名").want(t, 422, handleInvalidBody)
	alice.edit("bob_01", "拒否された名").want(t, 409, handleTakenBody)

	logs := a.logs.String()
	for _, c := range changes {
		if line := "event=profile_changed source=" + alice.b.ip + " user_id=" + alice.me.ID + " changed=" + c.changed + "\n"; !strings.Contains(logs, line) {
			t.Errorf("%q が、記録されていない: %s", line, logs)
		}
	}
	if got := strings.Count(logs, "\n") - before; got != len(changes) {
		t.Errorf("記録の行の数が違う: got %d, want %d: %s", got, len(changes), logs)
	}
	for _, hidden := range []string{"alice_0", "bob_0", "logged_0", "アリス", "onerror", "DROP", "forged", "rejected", "拒否された名"} {
		if strings.Contains(logs, hidden) {
			t.Errorf("ログに、%q が現れた: %s", hidden, logs)
		}
	}
}
