package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

var ctx = context.Background()

// WS-01: 保管の後に配信し、送信者から見たメッセージを返す。
func TestSendMessage_SavesThenDelivers(t *testing.T) {
	fx := newFixture()
	out, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{
		Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "こんにちは\r\nボブ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"find", "save", "deliver"}; !slices.Equal(fx.events, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.events, want)
	}
	if out.PartnerID != "bob" || out.SenderID != "alice" || out.Position != 1 || out.SendID != sendID1 {
		t.Errorf("結果が違う: %+v", out)
	}
	if out.Body != "こんにちは\nボブ" {
		t.Errorf("本文が、改行を揃えた形になっていない: %q", out.Body)
	}
	if out.SentAt.IsZero() {
		t.Error("送信の日時がない")
	}
}

// WS-31、WS-D5: 宛先は、会話の2人だけである。
func TestSendMessage_RecipientsAreThePairOnly(t *testing.T) {
	fx := newFixture()
	if _, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{
		Caller: callerOf("bob"), PartnerID: "alice", SendID: sendID1, Body: "a",
	}); err != nil {
		t.Fatal(err)
	}
	if len(fx.delivery.delivered) != 1 {
		t.Fatalf("配信の回数が違う: %d", len(fx.delivery.delivered))
	}
	got := slices.Clone(fx.delivery.delivered[0].recipients)
	slices.Sort(got)
	if want := []domain.UserID{"alice", "bob"}; !slices.Equal(got, want) {
		t.Errorf("宛先が違う: got %v, want %v", got, want)
	}
}

// WS-01、WS-27: 保管に失敗した場合は、完了を返さず、配信を行わない。
func TestSendMessage_SaveFailure(t *testing.T) {
	fx := newFixture()
	fx.store.saveErr = errors.New("保管先の障害")
	_, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{
		Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a",
	})
	wantFailure(t, err)
	if len(fx.delivery.delivered) != 0 {
		t.Error("保管に失敗したのに、配信した")
	}
}

// WS-27: 同じ送信かどうかを確かめられなかった場合は、保管も、配信も、行わない。
func TestSendMessage_FindFailure(t *testing.T) {
	fx := newFixture()
	fx.store.findErr = errors.New("保管先の障害")
	_, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{
		Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a",
	})
	wantFailure(t, err)
	if len(fx.store.savedDrafts) != 0 || len(fx.delivery.delivered) != 0 {
		t.Error("失敗したのに、保管、または、配信した")
	}
}

// WS-27: 利用者を引けなかった(認可を判定できなかった)操作は、行わない。拒否ではなく、処理の失敗として返す。
func TestSendMessage_UserLookupFailure(t *testing.T) {
	fx := newFixture()
	fx.sessions.findErr = errors.New("ログイン状態の保管先の障害")
	_, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{
		Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a",
	})
	wantFailure(t, err)
	if len(fx.events) != 0 {
		t.Errorf("ログイン状態を引けなかったのに、保管先、または、配信を呼んだ: %v", fx.events)
	}
}

// 拒否の理由と、拒否のときに、保管と配信を呼ばないこと(WS-07、WS-08、WS-09、RL-25、WS-D2)。
func TestSendMessage_Rejections(t *testing.T) {
	valid := inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a"}
	tests := []struct {
		name       string
		mutate     func(*inport.SendMessageInput)
		want       inport.Reason
		wantEvents []string // 拒否までに呼んでよいもの
	}{
		{"ログイン状態がない", func(in *inport.SendMessageInput) { in.Caller = callerOf("") }, inport.ReasonSessionInvalid, nil},
		{"無効な資格", func(in *inport.SendMessageInput) { in.Caller = callerOf("mallory") }, inport.ReasonSessionInvalid, nil},
		{"送信の識別子の形式が、正しくない", func(in *inport.SendMessageInput) { in.SendID = "x" }, inport.ReasonSendID, nil},
		{"自分自身が相手", func(in *inport.SendMessageInput) { in.PartnerID = "alice" }, inport.ReasonPartnerIsSelf, []string{"find"}},
		{"存在しない相手", func(in *inport.SendMessageInput) { in.PartnerID = "dave" }, inport.ReasonPartnerNotFound, []string{"find"}},
		{"相手の指定がない", func(in *inport.SendMessageInput) { in.PartnerID = "" }, inport.ReasonPartnerNotFound, []string{"find"}},
		{"本文が、使えない文字を含む", func(in *inport.SendMessageInput) { in.Body = "a\x00" }, inport.ReasonBodyInvalidChar, []string{"find"}},
		{"本文が、空", func(in *inport.SendMessageInput) { in.Body = " \n" }, inport.ReasonBodyEmpty, []string{"find"}},
		{"本文が、上限を超える", func(in *inport.SendMessageInput) { in.Body = strings.Repeat("a", 4001) }, inport.ReasonBodyTooLong, []string{"find"}},
		// 判定の順序。
		{"ログイン状態は、送信の識別子より先", func(in *inport.SendMessageInput) { in.Caller = callerOf(""); in.SendID = "x" }, inport.ReasonSessionInvalid, nil},
		{"送信の識別子は、相手より先", func(in *inport.SendMessageInput) { in.SendID = "x"; in.PartnerID = "dave" }, inport.ReasonSendID, nil},
		{"相手は、本文より先", func(in *inport.SendMessageInput) { in.PartnerID = "dave"; in.Body = "" }, inport.ReasonPartnerNotFound, []string{"find"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture()
			in := valid
			tt.mutate(&in)
			_, err := fx.sendMessage().Execute(ctx, in)
			wantRejected(t, err, tt.want)
			if !slices.Equal(fx.events, tt.wantEvents) {
				t.Errorf("拒否までの呼び出しが違う: got %v, want %v", fx.events, tt.wantEvents)
			}
		})
	}
}

// WS-11、WS-D2: 同じ送信は、相手と本文を検証せずに、最初に保管したメッセージについて、完了を返す。配信は、行わない。
func TestSendMessage_SameSendReturnsFirstMessage(t *testing.T) {
	fx := newFixture()
	uc := fx.sendMessage()
	first, err := uc.Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "最初の本文"})
	if err != nil {
		t.Fatal(err)
	}

	retries := []inport.SendMessageInput{
		{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "最初の本文"},
		{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "別の本文"},
		{Caller: callerOf("alice"), PartnerID: "carol", SendID: sendID1, Body: "別の相手"},
		{Caller: callerOf("alice"), PartnerID: "dave", SendID: sendID1, Body: "存在しない相手"},
		{Caller: callerOf("alice"), PartnerID: "alice", SendID: sendID1, Body: "自分自身"},
		{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: ""},
	}
	for _, in := range retries {
		fx.events = nil
		got, err := uc.Execute(ctx, in)
		if err != nil {
			t.Fatalf("同じ送信が、完了にならなかった(%+v): %v", in.PartnerID, err)
		}
		if got != first {
			t.Errorf("最初に保管したメッセージが返っていない: got %+v, want %+v", got, first)
		}
		if want := []string{"find"}; !slices.Equal(fx.events, want) {
			t.Errorf("同じ送信で、保管、または、配信を呼んだ: %v", fx.events)
		}
	}
	if len(fx.store.savedDrafts) != 1 || len(fx.delivery.delivered) != 1 {
		t.Errorf("保管と配信は、最初の1回だけのはず: 保管 %d, 配信 %d", len(fx.store.savedDrafts), len(fx.delivery.delivered))
	}
}

// WS-D2: 同じ識別子でも、送信者が違えば、別の送信である。
func TestSendMessage_SameSendIDFromOtherSenderIsDifferentSend(t *testing.T) {
	fx := newFixture()
	uc := fx.sendMessage()
	if _, err := uc.Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(ctx, inport.SendMessageInput{Caller: callerOf("bob"), PartnerID: "alice", SendID: sendID1, Body: "b"}); err != nil {
		t.Fatal(err)
	}
	if len(fx.store.savedDrafts) != 2 {
		t.Errorf("保管の回数が違う: %d", len(fx.store.savedDrafts))
	}
}

// WS-11、WS-D2: 最初の要求を拒否した場合、同じ識別子の次の要求は、新しい要求として検証する。
func TestSendMessage_SameSendIDAfterRejectionIsValidatedAgain(t *testing.T) {
	fx := newFixture()
	uc := fx.sendMessage()
	_, err := uc.Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: ""})
	wantRejected(t, err, inport.ReasonBodyEmpty)

	_, err = uc.Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: strings.Repeat("a", 4001)})
	wantRejected(t, err, inport.ReasonBodyTooLong)

	out, err := uc.Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Body != "a" || len(fx.store.savedDrafts) != 1 {
		t.Errorf("拒否の後の要求が、新しい要求として保管されていない: %+v", out)
	}
}

// WS-11: 2つの要求が、ほぼ同時に届き、保管が、同じ送信を見分けた場合(created が false)は、
// 最初に保管したメッセージについて、完了を返し、配信を行わない。
func TestSendMessage_SaveDetectsSameSend(t *testing.T) {
	fx := newFixture()
	first := domain.Message{
		Pair: mustPair(t, "alice", "bob"), Sender: "alice",
		Body: domain.RestoreBody("最初の本文"), SendID: domain.RestoreSendID(sendID1), Position: 7,
	}
	fx.store.raceMsg = &first
	out, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "後の本文"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Body != "最初の本文" || out.Position != 7 {
		t.Errorf("最初に保管したメッセージが返っていない: %+v", out)
	}
	if len(fx.delivery.delivered) != 0 {
		t.Error("新たに保管していないのに、配信した")
	}
}

// WS-30: 保管に渡す2人の組は、常に、操作している利用者を含む。
func TestSendMessage_PairAlwaysIncludesActor(t *testing.T) {
	for _, partner := range []string{"alice", "bob"} {
		fx := newFixture()
		if _, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{Caller: callerOf("carol"), PartnerID: partner, SendID: sendID1, Body: "a"}); err != nil {
			t.Fatal(err)
		}
		d := fx.store.savedDrafts[0]
		if _, ok := d.Pair.Other("carol"); !ok || d.Sender != "carol" {
			t.Errorf("キャロルの送信が、キャロルを含まない会話に入った: %+v", d)
		}
		if d.Pair == mustPair(t, "alice", "bob") {
			t.Error("キャロルの送信が、アリスとボブの会話に入った")
		}
	}
}

// 拒否と、処理の失敗の、エラーの文面に、本文を含めない(WS-33)。
func TestSendMessage_ErrorsDoNotContainBody(t *testing.T) {
	const secret = "秘密の本文"
	cases := map[string]func(*fixture, *inport.SendMessageInput){
		"拒否(使えない文字)": func(_ *fixture, in *inport.SendMessageInput) { in.Body += "\x00" },
		"拒否(相手)":     func(_ *fixture, in *inport.SendMessageInput) { in.PartnerID = "dave" },
		"保管の失敗":      func(fx *fixture, _ *inport.SendMessageInput) { fx.store.saveErr = errors.New("障害") },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			fx := newFixture()
			in := inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: secret}
			setup(fx, &in)
			_, err := fx.sendMessage().Execute(ctx, in)
			if err == nil {
				t.Fatal("エラーが返らなかった")
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("エラーの文面に、本文が含まれている: %v", err)
			}
		})
	}
}

// sendLimitKey は、アリスの、送信の上限の単位である。
var sendLimitKey = domain.RateKey{Limit: domain.LimitSendPerUser, Unit: "alice"}

// RC-10: 送信の上限は、利用者を単位として数え、相手に依らない。操作の初めの時刻で数える。
func TestSendMessage_RateLimitKey(t *testing.T) {
	fx := newFixture()
	uc := fx.sendMessage()
	for i, partner := range []string{"bob", "carol"} {
		in := inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: partner, SendID: []string{sendID1, sendID2}[i], Body: "a"}
		if _, err := uc.Execute(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if len(fx.limiter.taken) != 2 {
		t.Fatalf("数えた回数が違う: %d", len(fx.limiter.taken))
	}
	for _, keys := range fx.limiter.taken {
		if !slices.Equal(keys, []domain.RateKey{sendLimitKey}) {
			t.Errorf("数えた単位が違う: %+v", keys)
		}
	}
	for _, at := range fx.limiter.times {
		if !at.Equal(t0) {
			t.Errorf("数えた時刻が違う: %v", at)
		}
	}
}

// RC-10、RC-17: 上限に達している場合は、保管せず、配信せず、上限の超過を記録して、拒否する。
func TestSendMessage_RateLimited(t *testing.T) {
	fx := newFixture()
	fx.limiter.exceeded[sendLimitKey] = true
	_, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "秘密の本文"})
	wantRejected(t, err, inport.ReasonRateLimited)
	if want := []string{"find"}; !slices.Equal(fx.events, want) {
		t.Errorf("上限の拒否の後に、保管、または、配信を呼んだ: %v", fx.events)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventRateLimited, Source: testSource, User: "alice", Limit: domain.LimitSendPerUser.Name})
	if strings.Contains(err.Error(), "秘密の本文") {
		t.Errorf("エラーの文面に、本文が含まれている: %v", err)
	}

	// 別の利用者は、アリスの数に依らない。
	if _, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{Caller: callerOf("bob"), PartnerID: "alice", SendID: sendID1, Body: "a"}); err != nil {
		t.Errorf("ボブの送信が、アリスの上限で拒否された: %v", err)
	}
}

// RC-11: 上限は、相手と本文の検証より先に判定する。上限に達している間の応答は、相手の有無と、本文の正否に依らない。
// 判定を通った要求は、その後に、検証で拒否されても、数える。
func TestSendMessage_RateLimitBeforeValidation(t *testing.T) {
	invalid := map[string]func(*inport.SendMessageInput){
		"存在しない相手": func(in *inport.SendMessageInput) { in.PartnerID = "dave" },
		"自分自身":    func(in *inport.SendMessageInput) { in.PartnerID = "alice" },
		"正しくない本文": func(in *inport.SendMessageInput) { in.Body = "" },
	}
	for name, mutate := range invalid {
		t.Run(name, func(t *testing.T) {
			in := inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a"}
			mutate(&in)

			// 達していない場合は、数えてから、検証で拒否する。
			fx := newFixture()
			_, err := fx.sendMessage().Execute(ctx, in)
			var rej *inport.RejectedError
			if !errors.As(err, &rej) || rej.Reason == inport.ReasonRateLimited {
				t.Fatalf("検証で拒否されていない: %v", err)
			}
			if len(fx.limiter.taken) != 1 {
				t.Errorf("検証で拒否された要求を、数えていない: %+v", fx.limiter.taken)
			}

			// 達している場合は、上限を超えた正しい送信と、同じ応答である。
			fx = newFixture()
			fx.limiter.exceeded[sendLimitKey] = true
			_, err = fx.sendMessage().Execute(ctx, in)
			wantRejected(t, err, inport.ReasonRateLimited)
		})
	}
}

// RC-11: 既に保管している送信の送り直しは、上限を判定せず、数えず、上限に達していても、完了を返す。
func TestSendMessage_SameSendIsNotCounted(t *testing.T) {
	fx := newFixture()
	uc := fx.sendMessage()
	first, err := uc.Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a"})
	if err != nil {
		t.Fatal(err)
	}
	fx.limiter.exceeded[sendLimitKey] = true
	fx.calls = nil
	got, err := uc.Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a"})
	if err != nil {
		t.Fatalf("上限に達している間の送り直しが、完了にならなかった: %v", err)
	}
	if got != first {
		t.Errorf("最初に保管したメッセージが返っていない: got %+v, want %+v", got, first)
	}
	if slices.Contains(fx.calls, "limiter.take") {
		t.Errorf("送り直しで、上限を判定した: %v", fx.calls)
	}
}

// RC-18、RL-31: 上限を判定できなかった場合は、処理の失敗とし、保管も、配信も、行わない。
func TestSendMessage_RateLimitFailure(t *testing.T) {
	fx := newFixture()
	fx.limiter.takeErr = errors.New("障害")
	_, err := fx.sendMessage().Execute(ctx, inport.SendMessageInput{Caller: callerOf("alice"), PartnerID: "bob", SendID: sendID1, Body: "a"})
	wantFailure(t, err)
	if want := []string{"find"}; !slices.Equal(fx.events, want) {
		t.Errorf("判定できなかったのに、保管、または、配信を呼んだ: %v", fx.events)
	}
	if len(fx.recorder.events) != 0 {
		t.Errorf("判定できなかったのに、上限の超過を記録した: %+v", fx.recorder.events)
	}
}
