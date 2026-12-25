package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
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
