package usecase

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// hexID は、実際と同じ形(16進の小文字、32文字)の、利用者のIDを作る。
func hexID(n int) domain.UserID {
	return domain.UserID(fmt.Sprintf("%032x", n))
}

// fillConversations は、アリスの一覧に、n 件の会話を、並びの順に用意する。1件目が、最も新しい。
func fillConversations(fx *fixture, n int) {
	for i := 1; i <= n; i++ {
		fx.conversations.convs["alice"] = append(fx.conversations.convs["alice"], domain.Conversation{
			Partner:      domain.User{ID: hexID(n - i + 1), Handle: domain.RestoreHandle(fmt.Sprintf("u_%d", i)), DisplayName: domain.RestoreDisplayName(fmt.Sprintf("利用者%d", i))},
			LastPosition: int64(i),
			LastSentAt:   t0.Add(-time.Duration(i) * time.Millisecond),
		})
	}
}

// 結果の項目は、相手のプロフィールと、最後のメッセージの位置と日時である。操作している利用者で、一覧を引く。
func TestListConversations_Output(t *testing.T) {
	fx := newFixture()
	fillConversations(fx, 2)
	out, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("alice")})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Conversations) != 2 || out.Next != "" {
		t.Fatalf("結果が違う: %+v", out)
	}
	first := out.Conversations[0]
	if first.Partner.Profile != (inport.ProfileOutput{ID: string(hexID(2)), Handle: "u_1", DisplayName: "利用者1"}) ||
		first.LastPosition != 1 || !first.LastSentAt.Equal(t0.Add(-time.Millisecond)) {
		t.Errorf("1件目が違う: %+v", first)
	}
	if want := []string{"conversations.list:alice"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しが違う: %v", fx.calls)
	}
	// 続きの有無を知るために、上限より1件多く求める。最初の取得には、起点がない。
	if fx.conversations.lastLimit != 51 || fx.conversations.lastAfter != nil {
		t.Errorf("件数か、起点が違う: %d %v", fx.conversations.lastLimit, fx.conversations.lastAfter)
	}
	// 会話のない利用者には、空の配列を返す。
	out, err = fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("bob")})
	if err != nil || out.Conversations == nil || len(out.Conversations) != 0 || out.Next != "" {
		t.Errorf("空の結果ではない: %#v %v", out, err)
	}
}

// CL-03、CL-20: 1回に返すのは、50件までである。続きがある場合だけ、Next に、返した最後の会話の並びの値を入れる。
// Next を、そのまま添えると、その後ろを返す。
func TestListConversations_Next(t *testing.T) {
	tests := []struct {
		total     int
		wantPages []int
	}{
		{0, []int{0}},
		{1, []int{1}},
		{50, []int{50}},
		{51, []int{50, 1}},
		{101, []int{50, 50, 1}},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.total), func(t *testing.T) {
			fx := newFixture()
			fillConversations(fx, tt.total)
			var after *string
			var all []string
			for i, want := range tt.wantPages {
				out, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("alice"), After: after})
				if err != nil {
					t.Fatal(err)
				}
				if len(out.Conversations) != want {
					t.Fatalf("%d回目の件数が違う: %d", i+1, len(out.Conversations))
				}
				for _, c := range out.Conversations {
					all = append(all, c.Partner.Profile.ID)
				}
				last := i == len(tt.wantPages)-1
				if (out.Next == "") != last {
					t.Fatalf("%d回目の起点が違う: %q", i+1, out.Next)
				}
				if !last {
					end := out.Conversations[len(out.Conversations)-1]
					if want := strconv.FormatInt(end.LastSentAt.UnixMilli(), 10) + "_" + end.Partner.Profile.ID; out.Next != want {
						t.Errorf("起点の形が違う: %q, want %q", out.Next, want)
					}
				}
				next := out.Next
				after = &next
			}
			for i, id := range all {
				if id != string(hexID(tt.total-i)) {
					t.Fatalf("%d件目が違う: %s", i+1, id)
				}
			}
			if len(all) != tt.total {
				t.Errorf("件数の合計が違う: %d", len(all))
			}
		})
	}
}

// CL-19: 形式が正しくない起点は、拒否し、一覧を引かない。
func TestListConversations_InvalidCursor(t *testing.T) {
	id := strings.Repeat("a", 32)
	for _, raw := range []string{
		"", "_", "1", "1_", "_" + id, "1_" + id + "_", "1__" + id,
		"01_" + id, "+1_" + id, "-1_" + id, " 1_" + id, "1.0_" + id,
		"1_" + strings.ToUpper(id), "1_" + id[:31], "1_" + id + "a", "1_" + id[:31] + "g",
		"9223372036854775808_" + id, "99999999999999999999_" + id,
		"1_' OR '1'='1", "1_" + id + "; DROP TABLE users", strings.Repeat("1", 1000),
	} {
		t.Run(raw, func(t *testing.T) {
			fx := newFixture()
			out, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("alice"), After: &raw})
			wantRejected(t, err, inport.ReasonCursorInvalid)
			if out.Conversations != nil || len(fx.calls) != 0 {
				t.Errorf("拒否したのに、一覧を引いた: %+v %v", out, fx.calls)
			}
		})
	}
	// 境界の値は、正しい形式であり、出力ポートに、並びの値として渡す。
	for _, tt := range []struct {
		raw string
		ms  int64
	}{{"0_" + id, 0}, {"9223372036854775807_" + id, 9223372036854775807}, {"1765339506123_" + id, 1765339506123}} {
		fx := newFixture()
		raw := tt.raw
		if _, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("alice"), After: &raw}); err != nil {
			t.Errorf("%q を、拒否した: %v", raw, err)
			continue
		}
		got := fx.conversations.lastAfter
		if got == nil || got.LastSentAt.UnixMilli() != tt.ms || got.PartnerID != domain.UserID(id) || got.LastSentAt.Location() != time.UTC {
			t.Errorf("%q: 出力ポートに渡す起点が違う: %+v", raw, got)
		}
	}
}

// 仕様「判定の順序」: ログイン状態、起点の形式の順に判定する。
func TestListConversations_RejectionOrder(t *testing.T) {
	bad := "x"
	for _, caller := range []inport.Caller{callerOf(""), callerOf("mallory")} {
		fx := newFixture()
		_, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: caller, After: &bad})
		wantRejected(t, err, inport.ReasonSessionInvalid)
		if len(fx.calls) != 1 || fx.calls[0] != "record" {
			t.Errorf("呼び出しが違う: %v", fx.calls)
		}
	}
}

// RL-31: ログイン状態を引けなかった場合と、一覧を引けなかった場合は、処理の失敗として返す。
// 保管が、操作している利用者から見た形でない会話を返した場合も、渡さずに、失敗とする。
func TestListConversations_Failures(t *testing.T) {
	t.Run("ログイン状態を引けない", func(t *testing.T) {
		fx := newFixture()
		fx.sessions.findErr = errors.New("障害")
		_, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("alice")})
		wantFailure(t, err)
		if slices.Contains(fx.calls, "conversations.list:alice") {
			t.Error("ログイン状態を引けなかったのに、一覧を引いた")
		}
	})
	t.Run("一覧を引けない", func(t *testing.T) {
		fx := newFixture()
		fx.conversations.err = errors.New("障害")
		_, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("alice")})
		wantFailure(t, err)
	})
	t.Run("相手が、自分自身", func(t *testing.T) {
		fx := newFixture()
		fx.conversations.convs["alice"] = []domain.Conversation{{Partner: userByID("alice"), LastPosition: 1, LastSentAt: t0}}
		out, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("alice")})
		wantFailure(t, err)
		if out.Conversations != nil {
			t.Error("正しくない会話を返した")
		}
	})
}

// PF-10: 一覧は、先頭からの取得にも、続きの取得にも、操作している利用者と、各会話の相手の、番号のあるプロフィールを入れる。
func TestListConversations_NumberedProfiles(t *testing.T) {
	fx := editFixture()
	fx.conversations.convs["alice"] = nil
	fillConversations(fx, 51)
	convs := fx.conversations.convs["alice"]
	for i := range convs {
		convs[i].Partner.ProfileSeq = int64(100 + i)
	}
	var after *string
	seen := 0
	for range 2 {
		out, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("alice"), After: after})
		if err != nil {
			t.Fatal(err)
		}
		if want := aliceProfile("alice_01", "アリス", 3); out.Me != want {
			t.Errorf("操作している利用者が違う: got %+v, want %+v", out.Me, want)
		}
		for _, c := range out.Conversations {
			if want := toNumberedProfileOutput(convs[seen].Partner); c.Partner != want {
				t.Errorf("%d件目の相手が違う: got %+v, want %+v", seen+1, c.Partner, want)
			}
			seen++
		}
		after = &out.Next
	}
	if seen != 51 {
		t.Errorf("件数の合計が違う: %d", seen)
	}
	// 会話のない利用者にも、本人のプロフィールを返す。
	out, err := fx.listConversations().Execute(ctx, inport.ListConversationsInput{Caller: callerOf("bob")})
	if err != nil || out.Me.Profile.ID != "bob" {
		t.Errorf("会話のない利用者の結果が違う: %+v %v", out, err)
	}
}
