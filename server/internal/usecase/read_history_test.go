package usecase

import (
	"errors"
	"slices"
	"testing"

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

	outs, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("bob"), PartnerID: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if len(outs) != 2 {
		t.Fatalf("件数が違う: %d", len(outs))
	}
	// 相手(アリス)が送ったメッセージには、送信の識別子を入れない。自分(ボブ)が送ったものには、入れる。
	if outs[0].PartnerID != "alice" || outs[0].SenderID != "alice" || outs[0].SendID != "" || outs[0].Body != "1" || outs[0].Position != 1 {
		t.Errorf("1件目が違う: %+v", outs[0])
	}
	if outs[1].PartnerID != "alice" || outs[1].SenderID != "bob" || outs[1].SendID != sendID2 || outs[1].Body != "2" || outs[1].Position != 2 {
		t.Errorf("2件目が違う: %+v", outs[1])
	}
	if fx.store.latestLimit != 50 {
		t.Errorf("取得する件数が違う: %d", fx.store.latestLimit)
	}
}

// WS-05: 履歴の取得は、保管を呼ばない(会話を、成立させない)。会話が成立していない場合は、空を返す。
func TestReadHistory_DoesNotSave(t *testing.T) {
	fx := newFixture()
	outs, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("alice"), PartnerID: "bob"})
	if err != nil {
		t.Fatal(err)
	}
	if outs == nil || len(outs) != 0 {
		t.Errorf("空の結果ではない: %#v", outs)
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
			outs, err := fx.readHistory().Execute(ctx, tt.in)
			wantRejected(t, err, tt.want)
			if outs != nil {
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
		outs, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("carol"), PartnerID: partner})
		if err != nil {
			t.Fatal(err)
		}
		if len(outs) != 0 {
			t.Errorf("キャロルの履歴に、アリスとボブの会話のメッセージが含まれた: %+v", outs)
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
	outs, err := fx.readHistory().Execute(ctx, inport.ReadHistoryInput{Caller: callerOf("carol"), PartnerID: "alice"})
	wantFailure(t, err)
	if outs != nil {
		t.Error("ほかの会話のメッセージを返した")
	}
}
