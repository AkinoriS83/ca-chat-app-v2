package usecase

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

func TestReadHistory_ReturnsMessagesFromViewersSide(t *testing.T) {
	fx := newFixture()
	send := fx.sendMessage()
	if _, err := send.Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := send.Execute(ctx, inport.SendMessageInput{Caller: callerOf("bob"), PartnerID: "alice", SendID: sendID2, Body: "2"}); err != nil {
		t.Fatal(err)
	}

	out, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("bob"), PartnerID: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	outs := out.Messages
	if len(outs) != 2 || out.Next != "" {
		t.Fatalf("件数が違う: %d", len(outs))
	}
	// 相手(アリス)が送ったメッセージには、送信の識別子を入れない。自分(ボブ)が送ったものには、入れる。
	if outs[0].PartnerID != "alice" || outs[0].SenderID != "alice" || outs[0].SendID != "" || outs[0].Body != "1" || outs[0].Position != 1 {
		t.Errorf("1件目が違う: %+v", outs[0])
	}
	if outs[1].PartnerID != "alice" || outs[1].SenderID != "bob" || outs[1].SendID != sendID2 || outs[1].Body != "2" || outs[1].Position != 2 {
		t.Errorf("2件目が違う: %+v", outs[1])
	}
	// 続きの有無を知るために、上限より1件多く求める。会話を開く取得には、起点がない。
	if fx.store.latestLimit != 51 || fx.store.latestBefore != nil {
		t.Errorf("取得する件数か、起点が違う: %d %v", fx.store.latestLimit, fx.store.latestBefore)
	}
}

// WS-05: 履歴の取得は、保管を呼ばない(会話を、成立させない)。会話が成立していない場合は、空を返す。
func TestReadHistory_DoesNotSave(t *testing.T) {
	fx := newFixture()
	out, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "bob"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Messages == nil || len(out.Messages) != 0 || out.Next != "" {
		t.Errorf("空の結果ではない: %#v", out)
	}
	if want := []string{"latest"}; !slices.Equal(fx.events, want) {
		t.Errorf("呼び出しが違う: got %v, want %v", fx.events, want)
	}
}

// WS-17、WS-21: 拒否の理由は、送信の場合と同じである。拒否のときに、保管先を呼ばない。
func TestReadHistory_Rejections(t *testing.T) {
	tests := []struct {
		name string
		in   inport.ReadHistoryInput
		want inport.Reason
	}{
		{"ログイン状態がない", inport.ReadHistoryInput{Caller: callerOf(""), PartnerID: "bob"}, inport.ReasonSessionInvalid},
		{"無効な資格", inport.ReadHistoryInput{Caller: callerOf("mallory"), PartnerID: "bob"}, inport.ReasonSessionInvalid},
		{"自分自身が相手", inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "alice"}, inport.ReasonPartnerIsSelf},
		{"存在しない相手", inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "dave"}, inport.ReasonPartnerNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture()
			out, err := fx.readHistory().Execute(ctx, tt.in)
			wantRejected(t, err, tt.want)
			if out.Messages != nil || out.Next != "" {
				t.Error("拒否したのに、メッセージを返した")
			}
			if len(fx.events) != 0 {
				t.Errorf("拒否したのに、保管先を呼んだ: %v", fx.events)
			}
		})
	}
}

// WS-27、RL-31: ログイン状態を引けなかった場合と、取得に失敗した場合は、処理の失敗として返す。
func TestReadHistory_Failures(t *testing.T) {
	t.Run("ログイン状態を引けない", func(t *testing.T) {
		fx := newFixture()
		fx.sessions.findErr = errors.New("障害")
		_, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "bob"})
		wantFailure(t, err)
		if len(fx.events) != 0 {
			t.Errorf("ログイン状態を引けなかったのに、保管先を呼んだ: %v", fx.events)
		}
	})
	t.Run("取得に失敗", func(t *testing.T) {
		fx := newFixture()
		fx.store.latestErr = errors.New("障害")
		_, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "bob"})
		wantFailure(t, err)
	})
}

// WS-30: 取得に渡す2人の組は、常に、操作している利用者を含む。
func TestReadHistory_PairAlwaysIncludesActor(t *testing.T) {
	fx := newFixture()
	if _, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "アリスとボブの会話"}); err != nil {
		t.Fatal(err)
	}
	for _, partner := range []string{"alice", "bob"} {
		out, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("carol"), PartnerID: partner})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Messages) != 0 {
			t.Errorf("キャロルの履歴に、アリスとボブの会話のメッセージが含まれた: %+v", out)
		}
	}
	for _, p := range fx.store.latestPairs {
		if _, ok := p.Other("carol"); !ok {
			t.Errorf("キャロルを含まない会話を、取得の対象にした: %+v", p)
		}
	}
}

// WS-30: 保管が、操作している利用者を含まない会話のメッセージを返した場合は、渡さずに、処理の失敗とする。
func TestReadHistory_RefusesMessagesOfOtherConversation(t *testing.T) {
	fx := newFixture()
	other := domain.Message{Pair: mustPair(t, "alice", "bob"), Sender: "alice", Body: domain.RestoreBody("x"), Position: 1}
	fx.store.byPair[mustPair(t, "carol", "alice")] = []domain.Message{other}
	out, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("carol"), PartnerID: "alice"})
	wantFailure(t, err)
	if out.Messages != nil {
		t.Error("ほかの会話のメッセージを返した")
	}
}

// fillHistory は、アリスとボブの会話に、n 件のメッセージを用意する。
func fillHistory(t *testing.T, fx *fixture, n int) {
	t.Helper()
	p := mustPair(t, "alice", "bob")
	for i := 1; i <= n; i++ {
		fx.store.byPair[p] = append(fx.store.byPair[p], domain.Message{
			Pair: p, Sender: "alice", Body: domain.RestoreBody(fmt.Sprint(i)), Position: int64(i), SentAt: t0,
		})
	}
}

func ptr[T any](v T) *T { return &v }

// CL-11、CL-12、CL-20: 1回に返すのは、50件までである。続きがある場合だけ、Next に、返した最も古いメッセージの位置を入れる。
// Next を、そのまま添えると、そのすぐ前から遡る。
func TestReadHistory_Next(t *testing.T) {
	tests := []struct {
		total     int
		wantCount int
		wantNext  string
	}{
		{1, 1, ""},
		{50, 50, ""},
		{51, 50, "2"},
		{100, 50, "51"},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.total), func(t *testing.T) {
			fx := newFixture()
			fillHistory(t, fx, tt.total)
			out, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("bob"), PartnerID: "alice"})
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Messages) != tt.wantCount || out.Next != tt.wantNext {
				t.Fatalf("件数か、起点が違う: %d %q", len(out.Messages), out.Next)
			}
			if last := out.Messages[len(out.Messages)-1]; last.Position != int64(tt.total) {
				t.Errorf("最新のメッセージが、含まれていない: %+v", last)
			}
			if out.Next == "" {
				return
			}
			// 遡る。
			older, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("bob"), PartnerID: "alice", Before: ptr(out.Next)})
			if err != nil {
				t.Fatal(err)
			}
			if fx.store.latestBefore == nil || *fx.store.latestBefore != out.Messages[0].Position || fx.store.latestLimit != 51 {
				t.Errorf("出力ポートに渡す起点が違う: %v %d", fx.store.latestBefore, fx.store.latestLimit)
			}
			wantOlder := tt.total - tt.wantCount
			if len(older.Messages) != wantOlder || older.Next != "" || older.Messages[wantOlder-1].Position != out.Messages[0].Position-1 {
				t.Errorf("遡った結果が違う: %d %q", len(older.Messages), older.Next)
			}
		})
	}
}

// CL-19: 形式が正しくない起点は、拒否し、保管先を呼ばない。
func TestReadHistory_InvalidCursor(t *testing.T) {
	for _, raw := range []string{
		"", "0", "-1", "+1", "01", " 1", "1 ", "1.0", "1e3", "0x10", "abc",
		"1' OR '1'='1", "1; DROP TABLE messages", strings.Repeat("1", 1000),
		"9223372036854775808", "99999999999999999999",
	} {
		t.Run(raw, func(t *testing.T) {
			fx := newFixture()
			out, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("bob"), PartnerID: "alice", Before: ptr(raw)})
			wantRejected(t, err, inport.ReasonCursorInvalid)
			if out.Messages != nil || len(fx.events) != 0 {
				t.Errorf("拒否したのに、取得した: %+v %v", out, fx.events)
			}
		})
	}
	// 扱える最大の位置は、正しい形式である。
	fx := newFixture()
	if _, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("bob"), PartnerID: "alice", Before: ptr(strconv.FormatInt(math.MaxInt64, 10))}); err != nil {
		t.Errorf("最大の位置を、拒否した: %v", err)
	}
}

// 仕様「判定の順序」: ログイン状態、起点の形式、相手の順に判定する。
func TestReadHistory_RejectionOrder(t *testing.T) {
	bad := ptr("x")
	fx := newFixture()
	_, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf(""), PartnerID: "dave", Before: bad})
	wantRejected(t, err, inport.ReasonSessionInvalid)
	_, err = fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "dave", Before: bad})
	wantRejected(t, err, inport.ReasonCursorInvalid)
	_, err = fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "alice", Before: bad})
	wantRejected(t, err, inport.ReasonCursorInvalid)
	// 正しい起点では、相手の判定に進む。会話を開く操作と、同じ理由である(CL-18)。
	_, err = fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "dave", Before: ptr("5")})
	wantRejected(t, err, inport.ReasonPartnerNotFound)
	_, err = fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "alice", Before: ptr("5")})
	wantRejected(t, err, inport.ReasonPartnerIsSelf)
}

// PF-10、PF-11、PF-15: 会話を開く取得は、会話が成立している場合にだけ、相手のプロフィールを添える。遡る取得には、添えない。
func TestReadHistory_Partner(t *testing.T) {
	fx := newFixture()
	fillHistory(t, fx, 2) // アリスとボブの会話
	tests := []struct {
		name            string
		caller, partner string
		before          *string
		want            *inport.ProfileOutput
	}{
		{"成立している相手", "bob", "alice", nil, &inport.ProfileOutput{ID: "alice", Handle: "alice_01", DisplayName: "アリス", UpdatedAt: t0.Add(-3 * time.Hour)}},
		{"もう一方から見た相手", "alice", "bob", nil, &inport.ProfileOutput{ID: "bob", Handle: "bob_02", DisplayName: "ボブ", UpdatedAt: t0.Add(-2 * time.Hour)}},
		{"成立していない相手", "carol", "alice", nil, nil},
		{"成立していない相手の、遡る取得", "carol", "alice", ptr("2"), nil},
		{"遡る取得", "bob", "alice", ptr("2"), nil},
		{"遡る取得で、結果がない", "bob", "alice", ptr("1"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf(tt.caller), PartnerID: tt.partner, Before: tt.before})
			if err != nil {
				t.Fatal(err)
			}
			if (out.Partner == nil) != (tt.want == nil) || (tt.want != nil && *out.Partner != *tt.want) {
				t.Errorf("相手のプロフィールが違う: got %+v, want %+v", out.Partner, tt.want)
			}
		})
	}
}
