package usecase

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

func TestSubscribe_RegistersForActorAndConverts(t *testing.T) {
	fx := newFixture()
	sink := &fakeSink{}
	cancel, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("bob")}, sink)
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
	if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("alice")}, sink); err != nil {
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
	if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("carol")}, sink); err != nil {
		t.Fatal(err)
	}
	fx.delivery.registered["carol"][0].Deliver(domain.Message{
		Pair: mustPair(t, "alice", "bob"), Sender: "alice", Body: domain.RestoreBody("秘密"), Position: 1,
	})
	if len(sink.got) != 0 {
		t.Errorf("参加者でない利用者に、渡した: %+v", sink.got)
	}
}

// RL-25: ログイン状態がない、無効な資格の場合は、登録しない。
func TestSubscribe_Rejections(t *testing.T) {
	for _, identity := range []string{"", "mallory"} {
		fx := newFixture()
		cancel, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf(identity)}, &fakeSink{})
		wantRejected(t, err, inport.ReasonSessionInvalid)
		if cancel != nil || len(fx.delivery.registered) != 0 {
			t.Errorf("拒否したのに、登録した(%q)", identity)
		}
	}
}

// WS-27、RL-31: ログイン状態を引けなかった場合は、登録しない。
func TestSubscribe_UserLookupFailure(t *testing.T) {
	fx := newFixture()
	fx.sessions.findErr = errors.New("障害")
	_, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("alice")}, &fakeSink{})
	wantFailure(t, err)
	if len(fx.delivery.registered) != 0 {
		t.Error("ログイン状態を引けなかったのに、登録した")
	}
}

// RL-18: 登録には、ログイン状態を結び付ける。包む口は、有効期限の後に、メッセージを渡さず、知らせを、1度だけ渡す。
func TestSubscribe_SinkStopsAtExpiry(t *testing.T) {
	fx := newFixture()
	sink := &fakeSink{}
	if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("bob")}, sink); err != nil {
		t.Fatal(err)
	}
	if len(fx.delivery.sessions) != 1 || fx.delivery.sessions[0] != "mark-bob" {
		t.Fatalf("登録に、ログイン状態が結び付いていない: %v", fx.delivery.sessions)
	}
	registered := fx.delivery.registered["bob"][0]
	msg := domain.Message{Pair: mustPair(t, "alice", "bob"), Sender: "alice", Body: domain.RestoreBody("やあ"), Position: 1}

	fx.clock.at = t0.Add(domain.SessionTTL - time.Nanosecond)
	registered.Deliver(msg)
	if len(sink.got) != 1 || len(sink.notices) != 0 {
		t.Fatalf("期限の直前に、渡っていない: %v %v", sink.got, sink.notices)
	}

	fx.clock.at = t0.Add(domain.SessionTTL)
	registered.Deliver(msg)
	registered.Deliver(msg)
	registered.SessionInvalidated()
	if len(sink.got) != 1 {
		t.Errorf("期限の後に、メッセージを渡した: %v", sink.got)
	}
	if len(sink.notices) != 1 || sink.notices[0] != inport.NoticeSessionInvalidated {
		t.Errorf("知らせが、1度だけ渡っていない: %v", sink.notices)
	}
}

// RL-18: 無効になったことを届けられると、知らせを渡す。
func TestSubscribe_SinkNotifiesOnInvalidation(t *testing.T) {
	fx := newFixture()
	sink := &fakeSink{}
	if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("bob")}, sink); err != nil {
		t.Fatal(err)
	}
	fx.delivery.registered["bob"][0].SessionInvalidated()
	if len(sink.notices) != 1 || sink.notices[0] != inport.NoticeSessionInvalidated {
		t.Errorf("知らせが違う: %v", sink.notices)
	}
}

// RL-18: 決定と、登録の間に、無効にされた場合は、登録を解除して、拒否する。口を、残さない。
func TestSubscribe_RechecksAfterRegister(t *testing.T) {
	fx := newFixture()
	finds := 0
	fx.sessions.afterFind = func() {
		finds++
		if finds == 1 {
			// 最初の Find の後(登録の前)に、ログアウトされた。
			delete(fx.sessions.rows, digestOf("cred-bob"))
		}
	}
	cancel, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("bob")}, &fakeSink{})
	wantRejected(t, err, inport.ReasonSessionInvalid)
	if cancel != nil || fx.delivery.unregistered != 1 {
		t.Errorf("登録を、解除していない: %d", fx.delivery.unregistered)
	}

	// 確かめ直せなかった場合も、解除して、処理の失敗とする(RL-31)。
	fx = newFixture()
	finds = 0
	fx.sessions.afterFind = func() {
		finds++
		if finds == 1 {
			fx.sessions.findErr = errors.New("障害")
		}
	}
	_, err = fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("bob")}, &fakeSink{})
	wantFailure(t, err)
	if fx.delivery.unregistered != 1 {
		t.Error("登録を、解除していない")
	}
}

// PF-15、RL-18: 包む口は、プロフィールの変更を、更新の日時とともに渡し、有効期限の時点から、渡さず、無効を、1度だけ知らせる。
func TestProfile_SinkStopsAtExpiry(t *testing.T) {
	fx := newFixture()
	sink := &fakeSink{}
	if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("bob")}, sink); err != nil {
		t.Fatal(err)
	}
	registered := fx.delivery.registered["bob"][0]
	change := domain.User{
		ID: "alice", Handle: domain.RestoreHandle("alice_new"), DisplayName: domain.RestoreDisplayName("新しいアリス"), UpdatedAt: t0.Add(time.Minute),
	}

	fx.clock.at = t0.Add(domain.SessionTTL - time.Nanosecond)
	registered.DeliverProfile(change)
	want := []inport.ProfileOutput{{ID: "alice", Handle: "alice_new", DisplayName: "新しいアリス", UpdatedAt: t0.Add(time.Minute)}}
	if !slices.Equal(sink.profiles, want) {
		t.Errorf("渡した内容が違う: %+v", sink.profiles)
	}
	fx.clock.at = t0.Add(domain.SessionTTL)
	registered.DeliverProfile(change)
	registered.DeliverProfile(change)
	if len(sink.profiles) != 1 || !slices.Equal(sink.notices, []inport.Notice{inport.NoticeSessionInvalidated}) {
		t.Errorf("期限の後の扱いが違う: %+v %v", sink.profiles, sink.notices)
	}
}
