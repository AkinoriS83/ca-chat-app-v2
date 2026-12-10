package usecase

import (
	"errors"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

func TestSubscribe_RegistersForActorAndConverts(t *testing.T) {
	fx := newFixture()
	sink := &fakeSink{}
	cancel, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Identity: "bob"}, sink)
	if err != nil {
		t.Fatal(err)
	}
	if len(fx.delivery.registered["bob"]) != 1 || len(fx.delivery.registered) != 1 {
		t.Fatalf("ボブの宛先として登録されていない: %v", fx.delivery.registered)
	}

	// 登録した口は、メッセージを、ボブから見た形に変換して、ハンドラーの口へ渡す。
	msg := domain.Message{
		Pair: mustPair(t, "alice", "bob"), Sender: "alice",
		Body: domain.RestoreBody("やあ"), SendID: domain.RestoreSendID(sendID1), Position: 3,
	}
	fx.delivery.registered["bob"][0].Deliver(msg)
	if len(sink.got) != 1 {
		t.Fatalf("ハンドラーの口に渡っていない: %v", sink.got)
	}
	got := sink.got[0]
	if got.PartnerID != "alice" || got.SenderID != "alice" || got.Body != "やあ" || got.Position != 3 {
		t.Errorf("届ける内容が違う: %+v", got)
	}
	if got.SendID != "" {
		t.Errorf("送信者でない利用者に、送信の識別子を渡した: %q", got.SendID)
	}

	cancel()
	if fx.delivery.unregistered != 1 {
		t.Error("解除の関数が、登録を解除していない")
	}
}

// 送信者の、ほかの端末には、送信の識別子を入れて渡す(完了の応答と、配信の、突き合わせのため)。
func TestSubscribe_SenderGetsSendID(t *testing.T) {
	fx := newFixture()
	sink := &fakeSink{}
	if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Identity: "alice"}, sink); err != nil {
		t.Fatal(err)
	}
	fx.delivery.registered["alice"][0].Deliver(domain.Message{
		Pair: mustPair(t, "alice", "bob"), Sender: "alice",
		Body: domain.RestoreBody("やあ"), SendID: domain.RestoreSendID(sendID1), Position: 1,
	})
	if len(sink.got) != 1 || sink.got[0].SendID != sendID1 || sink.got[0].PartnerID != "bob" {
		t.Errorf("届ける内容が違う: %+v", sink.got)
	}
}

// WS-31、AC-6: 包む口は、会話の2人に含まれない利用者に、渡さない。
func TestSubscribe_SinkDropsMessagesOfOtherConversation(t *testing.T) {
	fx := newFixture()
	sink := &fakeSink{}
	if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Identity: "carol"}, sink); err != nil {
		t.Fatal(err)
	}
	fx.delivery.registered["carol"][0].Deliver(domain.Message{
		Pair: mustPair(t, "alice", "bob"), Sender: "alice", Body: domain.RestoreBody("秘密"), Position: 1,
	})
	if len(sink.got) != 0 {
		t.Errorf("参加者でない利用者に、渡した: %+v", sink.got)
	}
}

// WS-21: 仮の身元がない、固定ユーザーでない場合は、登録しない。
func TestSubscribe_Rejections(t *testing.T) {
	for _, identity := range []string{"", "mallory"} {
		fx := newFixture()
		cancel, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Identity: identity}, &fakeSink{})
		wantRejected(t, err, inport.ReasonIdentity)
		if cancel != nil || len(fx.delivery.registered) != 0 {
			t.Errorf("拒否したのに、登録した(身元 %q)", identity)
		}
	}
}

// WS-27: 利用者を引けなかった場合は、登録しない。
func TestSubscribe_UserLookupFailure(t *testing.T) {
	fx := newFixture()
	fx.users.findErr = errors.New("障害")
	_, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Identity: "alice"}, &fakeSink{})
	wantFailure(t, err)
	if len(fx.delivery.registered) != 0 {
		t.Error("利用者を引けなかったのに、登録した")
	}
}
