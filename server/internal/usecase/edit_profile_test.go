package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

var profileEdits = domain.RateKey{Limit: domain.LimitProfileEditPerUser, Unit: "alice"}

// editFixture は、アリスのプロフィールの番号が、3 であり、次の保存が、4 を返す。アリスは、ボブとキャロルと、会話が成立している。
func editFixture() *fixture {
	fx := newFixture()
	fx.conversations.convs["alice"] = []domain.Conversation{{Partner: userByID("bob")}, {Partner: userByID("carol")}}
	session := fx.sessions.rows[digestOf("cred-alice")]
	session.User.ProfileSeq = 3
	fx.sessions.rows[digestOf("cred-alice")] = session
	fx.accounts.profileSeq = 4
	return fx
}

func editInput(handle, displayName string) inport.EditProfileInput {
	return inport.EditProfileInput{Caller: callerOf("alice"), Handle: handle, DisplayName: displayName}
}

// wantProfileDelivered は、want を、recipients へ、1度だけ届けたことを確かめる。
func (fx *fixture) wantProfileDelivered(t *testing.T, want inport.NumberedProfileOutput, recipients ...domain.UserID) {
	t.Helper()
	if len(fx.delivery.profiles) != 1 {
		t.Fatalf("届けた回数が違う: %+v", fx.delivery.profiles)
	}
	got := fx.delivery.profiles[0]
	if !slices.Equal(got.recipients, recipients) || toNumberedProfileOutput(got.user) != want {
		t.Errorf("届けたものが違う: got %+v, want %v %+v", got, recipients, want)
	}
}

func aliceProfile(handle, displayName string, seq int64) inport.NumberedProfileOutput {
	return inport.NumberedProfileOutput{Profile: inport.ProfileOutput{ID: "alice", Handle: handle, DisplayName: displayName}, Seq: seq}
}

// savedCalls は、保存して、届ける求めの、出力ポートの呼び出しの順。
var savedCalls = []string{"limiter.take", "accounts.replaceProfile", "conversations.partners:alice", "delivery.profile"}

// PF-01、PF-03、PF-05、PF-14: 上限を数えてから、ログイン状態の利用者の、揃えた2つの値を保存し、保存が返した番号とともに返す。
// PF-08、PF-09: 保存の後に、返すものと同じプロフィールと番号を、本人と、会話が成立している相手へ届ける。
// 利用者の排他を、通さず、変更を、記録しない(PF-16)。
func TestEditProfile_Saves(t *testing.T) {
	for name, tt := range map[string]struct {
		handle, displayName         string
		wantHandle, wantDisplayName string
	}{
		"表示名だけ":   {"alice_01", "新しいアリス", "alice_01", "新しいアリス"},
		"識別名だけ":   {"new_alice", "アリス", "new_alice", "アリス"},
		"両方":      {"new_alice", "新しいアリス", "new_alice", "新しいアリス"},
		"揃えて保存する": {"New_Alice", "  新しいアリス ", "new_alice", "新しいアリス"},
	} {
		t.Run(name, func(t *testing.T) {
			fx := editFixture()
			out, err := fx.editProfile().Execute(ctx, editInput(tt.handle, tt.displayName))
			if err != nil {
				t.Fatal(err)
			}
			if want := aliceProfile(tt.wantHandle, tt.wantDisplayName, 4); out != want {
				t.Errorf("結果が違う: got %+v, want %+v", out, want)
			}
			if !slices.Equal(fx.calls, savedCalls) {
				t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, savedCalls)
			}
			if len(fx.limiter.taken) != 1 || !slices.Equal(fx.limiter.taken[0], []domain.RateKey{profileEdits}) {
				t.Errorf("数えた単位が違う: %+v", fx.limiter.taken)
			}
			want := profileReplaceCall{user: "alice", handle: domain.RestoreHandle(tt.wantHandle), displayName: domain.RestoreDisplayName(tt.wantDisplayName)}
			if !slices.Equal(fx.accounts.profileReplaces, []profileReplaceCall{want}) {
				t.Errorf("保存が違う: %+v", fx.accounts.profileReplaces)
			}
			fx.wantProfileDelivered(t, out, "alice", "bob", "carol")
			fx.wantRecorded(t)
		})
	}
}

// PF-06: 揃えた後の値が、どちらも今の値と同じ求めは、数えるが、保存せず、届けず、今のプロフィールと番号を返す。
func TestEditProfile_Unchanged(t *testing.T) {
	for _, in := range [][2]string{{"alice_01", "アリス"}, {"ALICE_01", " アリス  "}} {
		fx := editFixture()
		out, err := fx.editProfile().Execute(ctx, editInput(in[0], in[1]))
		if err != nil {
			t.Fatal(err)
		}
		if want := aliceProfile("alice_01", "アリス", 3); out != want {
			t.Errorf("%v: 結果が違う: got %+v, want %+v", in, out, want)
		}
		if want := []string{"limiter.take"}; !slices.Equal(fx.calls, want) {
			t.Errorf("%v: 呼び出しが違う: got %v, want %v", in, fx.calls, want)
		}
	}
}

// PF-03、PF-04、PF-05、PF-14: 拒否の理由と、判定の順。検証の拒否は、数えない。上限の超過は、識別名が使われていても、同じである。
func TestEditProfile_Rejections(t *testing.T) {
	limited := outport.Event{Kind: outport.EventRateLimited, Source: testSource, User: "alice", Limit: "profile_edit_per_user"}
	both := []inport.Field{inport.FieldHandle, inport.FieldDisplayName}
	for _, tt := range []struct {
		name      string
		in        inport.EditProfileInput
		exceeded  bool
		taken     bool // 求めた識別名が、使われている
		want      inport.Reason
		fields    []inport.Field
		wantCalls []string
		recorded  []outport.Event
	}{
		{"ログイン状態の判定は、検証より先", inport.EditProfileInput{Caller: callerOf("")}, false, false, inport.ReasonSessionInvalid, nil,
			[]string{"record"}, []outport.Event{{Kind: outport.EventSessionRejected, Source: testSource}}},
		{"識別名が正しくない", editInput("al", "新しいアリス"), false, false, inport.ReasonInputInvalid, both[:1], nil, nil},
		{"表示名が正しくない", editInput("new_alice", " "), false, false, inport.ReasonInputInvalid, both[1:], nil, nil},
		{"両方が正しくない", editInput("", ""), false, false, inport.ReasonInputInvalid, both, nil, nil},
		{"検証は、上限より先", editInput("al", "アリス"), true, false, inport.ReasonInputInvalid, both[:1], nil, nil},
		{"上限。使われていない識別名", editInput("new_alice", "アリス"), true, false, inport.ReasonRateLimited, nil,
			[]string{"limiter.take", "record"}, []outport.Event{limited}},
		{"上限。使われている識別名", editInput("bob_02", "アリス"), true, true, inport.ReasonRateLimited, nil,
			[]string{"limiter.take", "record"}, []outport.Event{limited}},
		{"上限は、今の値との比較より先", editInput("alice_01", "アリス"), true, false, inport.ReasonRateLimited, nil,
			[]string{"limiter.take", "record"}, []outport.Event{limited}},
		{"識別名が使われている", editInput("bob_02", "新しいアリス"), false, true, inport.ReasonHandleTaken, nil,
			[]string{"limiter.take", "accounts.replaceProfile"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fx := editFixture()
			fx.limiter.exceeded[profileEdits] = tt.exceeded
			if tt.taken {
				fx.accounts.profileErr = outport.ErrHandleTaken
			}
			out, err := fx.editProfile().Execute(ctx, tt.in)
			wantRejected(t, err, tt.want)
			var rej *inport.RejectedError
			if errors.As(err, &rej) && !slices.Equal(rej.Fields, tt.fields) {
				t.Errorf("正しくない項目が違う: got %v, want %v", rej.Fields, tt.fields)
			}
			if out != (inport.NumberedProfileOutput{}) {
				t.Errorf("拒否したのに、プロフィールを返した: %+v", out)
			}
			if !slices.Equal(fx.calls, tt.wantCalls) {
				t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, tt.wantCalls)
			}
			fx.wantRecorded(t, tt.recorded...)
		})
	}
}

// PF-16、PF-19: 出力ポートの失敗は、処理の失敗とし、その先を行わない。エラーの文面に、入力を含めない。
func TestEditProfile_PortFailures(t *testing.T) {
	boom := errors.New("障害")
	for name, tt := range map[string]struct {
		inject    func(*fixture)
		wantCalls []string
	}{
		"ログイン状態を引けない": {func(fx *fixture) { fx.sessions.findErr = boom }, nil},
		"上限を判定できない":   {func(fx *fixture) { fx.limiter.takeErr = boom }, []string{"limiter.take"}},
		"保存できない":      {func(fx *fixture) { fx.accounts.profileErr = boom }, []string{"limiter.take", "accounts.replaceProfile"}},
	} {
		fx := editFixture()
		tt.inject(fx)
		_, err := fx.editProfile().Execute(ctx, editInput("new_alice", "新しいアリス"))
		wantFailure(t, err)
		if strings.Contains(err.Error(), "new_alice") || strings.Contains(err.Error(), "新しいアリス") {
			t.Errorf("%s: エラーの文面に、入力が含まれている: %v", name, err)
		}
		if !slices.Equal(fx.calls, tt.wantCalls) {
			t.Errorf("%s: 呼び出しの順が違う: got %v, want %v", name, fx.calls, tt.wantCalls)
		}
	}
}

// PF-16、PF-19: 相手を引けなかった場合は、利用者のIDと、送信元を添えずに記録し、本人にだけ届け、成功を返す。
func TestEditProfile_PartnerLookupFailure(t *testing.T) {
	failure := errors.New("障害")
	fx := editFixture()
	fx.conversations.err = failure
	out, err := fx.editProfile().Execute(ctx, editInput("new_alice", "新しいアリス"))
	if err != nil {
		t.Fatalf("編集の結果が、変わった: %v", err)
	}
	if want := aliceProfile("new_alice", "新しいアリス", 4); out != want {
		t.Errorf("結果が違う: got %+v, want %+v", out, want)
	}
	fx.wantProfileDelivered(t, out, "alice")
	fx.wantRecorded(t, outport.Event{Kind: outport.EventProfileDeliveryFailed, Err: failure})
}

// 会話が成立している相手がいなくても、本人には届ける(PF-09)。要求が終わっていても、届ける。
func TestEditProfile_DeliversAfterRequestEnds(t *testing.T) {
	fx := editFixture()
	fx.conversations.convs = nil
	ended, end := context.WithCancel(ctx)
	end()
	conversations := &oneFailure{fakeConversations: fx.conversations}
	uc := NewEditProfile(fx.sessions, fx.accounts, fx.limiter, conversations, fx.delivery, fx.recorder, fx.clock.now)
	out, err := uc.Execute(ended, editInput("new_alice", "新しいアリス"))
	if err != nil {
		t.Fatal(err)
	}
	fx.wantProfileDelivered(t, out, "alice")
	if conversations.ctxErr != nil {
		t.Errorf("終わった要求の取り消しを、引く操作に渡した: %v", conversations.ctxErr)
	}
}

// PF-15: 包む口は、有効期限の時点から、変更を渡さず、無効を、1度だけ知らせる。
func TestEditProfile_SinkStopsAtExpiry(t *testing.T) {
	fx := editFixture()
	sink := &fakeSink{}
	if _, err := fx.subscribe().Execute(ctx, inport.SubscribeInput{Caller: callerOf("bob")}, sink); err != nil {
		t.Fatal(err)
	}
	registered := fx.delivery.registered["bob"][0]
	change := userByID("alice")
	change.ProfileSeq = 7

	fx.clock.at = t0.Add(domain.SessionTTL - time.Nanosecond)
	registered.DeliverProfile(change)
	if want := []inport.NumberedProfileOutput{aliceProfile("alice_01", "アリス", 7)}; !slices.Equal(sink.profiles, want) {
		t.Errorf("渡した内容が違う: %+v", sink.profiles)
	}
	fx.clock.at = t0.Add(domain.SessionTTL)
	registered.DeliverProfile(change)
	registered.DeliverProfile(change)
	if len(sink.profiles) != 1 || !slices.Equal(sink.notices, []inport.Notice{inport.NoticeSessionInvalidated}) {
		t.Errorf("期限の後の扱いが違う: %+v %v", sink.profiles, sink.notices)
	}
}
