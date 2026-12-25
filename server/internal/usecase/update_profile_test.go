package usecase

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

var editKey = domain.RateKey{Limit: domain.LimitProfileEditPerUser, Unit: "alice"}

func editInput(handle, displayName string) inport.UpdateProfileInput {
	return inport.UpdateProfileInput{Caller: callerOf("alice"), Handle: handle, DisplayName: displayName}
}

// PF-01、PF-08、PF-12、PF-14、PF-16: 揃えた値と、渡した時刻を、ログイン状態の利用者に保存し、変えた項目を記録し、相手と本人へ届ける。
func TestUpdateProfile_SavesRecordsAndDelivers(t *testing.T) {
	tests := []struct {
		name                string
		handle, displayName string
		wantHandle          string
		wantName            string
		change              domain.ProfileChange
	}{
		{"表示名だけ", "alice_01", " 新しい名 ", "alice_01", "新しい名", domain.ProfileChange{DisplayName: true}},
		{"識別名だけ", "ALICE_99", "アリス", "alice_99", "アリス", domain.ProfileChange{Handle: true}},
		{"両方", "alice_99", "新しい名", "alice_99", "新しい名", domain.ProfileChange{Handle: true, DisplayName: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := presenceFixture()
			at := t0.Add(5 * time.Minute)
			fx.clock.at = at
			out, err := fx.updateProfile().Execute(ctx, editInput(tt.handle, tt.displayName))
			if err != nil {
				t.Fatal(err)
			}
			if want := (inport.ProfileOutput{ID: "alice", Handle: tt.wantHandle, DisplayName: tt.wantName, UpdatedAt: at}); out != want {
				t.Errorf("結果が違う: got %+v, want %+v", out, want)
			}
			saved := domain.User{
				ID: "alice", Handle: domain.RestoreHandle(tt.wantHandle), DisplayName: domain.RestoreDisplayName(tt.wantName), UpdatedAt: at,
			}
			if !slices.Equal(fx.users.updates, []domain.User{saved}) {
				t.Errorf("保存したものが違う: %+v", fx.users.updates)
			}
			want := []string{"limiter.take", "users.updateProfile", "record", "conversations.partners:alice", "delivery.profile"}
			if !slices.Equal(fx.calls, want) {
				t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
			}
			if !slices.Equal(fx.limiter.taken[0], []domain.RateKey{editKey}) || !fx.limiter.times[0].Equal(at) {
				t.Errorf("数えた単位、または、時刻が違う: %+v %v", fx.limiter.taken, fx.limiter.times)
			}
			if len(fx.delivery.profiles) != 1 || fx.delivery.profiles[0].user != saved ||
				!slices.Equal(fx.delivery.profiles[0].recipients, []domain.UserID{"bob", "alice"}) {
				t.Errorf("届けたものが違う: %+v", fx.delivery.profiles)
			}
			fx.wantRecorded(t, outport.Event{Kind: outport.EventProfileChanged, Source: testSource, User: "alice", Profile: tt.change})
		})
	}
}

// PF-06: 揃えた後の値が、どちらも今の値と同じ求めは、数えるだけで、今のプロフィールを返す。
func TestUpdateProfile_NothingChanged(t *testing.T) {
	for _, in := range []inport.UpdateProfileInput{editInput("alice_01", "アリス"), editInput("Alice_01", "　アリス ")} {
		fx := presenceFixture()
		out, err := fx.updateProfile().Execute(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if out != toProfileOutput(testUsers[0]) {
			t.Errorf("今のプロフィールでない: %+v", out)
		}
		if want := []string{"limiter.take"}; !slices.Equal(fx.calls, want) {
			t.Errorf("呼び出しが違う: got %v, want %v", fx.calls, want)
		}
	}
}

// PF-03: 2つの項目を、どちらも検証し、まとめて拒否する。数えず、保存と、配信を、呼ばない。
func TestUpdateProfile_InvalidInput(t *testing.T) {
	tests := []struct {
		handle, displayName string
		want                []inport.Field
	}{
		{"al", "アリス", []inport.Field{inport.FieldHandle}},
		{"", "アリス", []inport.Field{inport.FieldHandle}},
		{"alice_01", "a\nb", []inport.Field{inport.FieldDisplayName}},
		{"alice_01", "", []inport.Field{inport.FieldDisplayName}},
		{"alice-01", " ", []inport.Field{inport.FieldHandle, inport.FieldDisplayName}},
	}
	for _, tt := range tests {
		fx := presenceFixture()
		// 上限に達していても、検証の拒否が、先である(PF-D3)。
		fx.limiter.exceeded[editKey] = true
		_, err := fx.updateProfile().Execute(ctx, editInput(tt.handle, tt.displayName))
		wantRejected(t, err, inport.ReasonInputInvalid)
		var rej *inport.RejectedError
		if !errors.As(err, &rej) || !slices.Equal(rej.Fields, tt.want) {
			t.Errorf("%q %q: 正しくない項目が違う: %+v", tt.handle, tt.displayName, rej)
		}
		if len(fx.calls) != 0 {
			t.Errorf("検証の拒否で、出力ポートを呼んだ: %v", fx.calls)
		}
	}
}

// PF-04、PF-05、PF-14、PF-16、PF-19: 拒否と失敗では、変更を記録せず、届けない。
func TestUpdateProfile_RejectionsAndFailures(t *testing.T) {
	broken := errors.New("障害")
	limited := outport.Event{Kind: outport.EventRateLimited, Source: testSource, User: "alice", Limit: editKey.Limit.Name}
	tests := []struct {
		name     string
		caller   inport.Caller
		prepare  func(fx *fixture)
		want     inport.Reason // 0 は、処理の失敗
		calls    []string
		recorded []outport.Event
	}{
		{"ログイン状態がない", callerOf(""), func(*fixture) {}, inport.ReasonSessionInvalid,
			[]string{"record"}, []outport.Event{{Kind: outport.EventSessionRejected, Source: testSource}}},
		{"上限", callerOf("alice"), func(fx *fixture) { fx.limiter.exceeded[editKey] = true }, inport.ReasonRateLimited,
			[]string{"limiter.take", "record"}, []outport.Event{limited}},
		{"識別名が使われている", callerOf("alice"), func(fx *fixture) { fx.users.updateErr = fmt.Errorf("保管: %w", outport.ErrHandleTaken) },
			inport.ReasonHandleTaken, []string{"limiter.take", "users.updateProfile"}, nil},
		{"ログイン状態を引けない", callerOf("alice"), func(fx *fixture) { fx.sessions.findErr = broken }, 0, nil, nil},
		{"上限を判定できない", callerOf("alice"), func(fx *fixture) { fx.limiter.takeErr = broken }, 0, []string{"limiter.take"}, nil},
		{"保存できない", callerOf("alice"), func(fx *fixture) { fx.users.updateErr = broken }, 0,
			[]string{"limiter.take", "users.updateProfile"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := presenceFixture()
			tt.prepare(fx)
			in := editInput("bob_02", "新しい名")
			in.Caller = tt.caller
			_, err := fx.updateProfile().Execute(ctx, in)
			if tt.want == 0 {
				wantFailure(t, err)
			} else {
				wantRejected(t, err, tt.want)
			}
			if !slices.Equal(fx.calls, tt.calls) {
				t.Errorf("呼び出しが違う: got %v, want %v", fx.calls, tt.calls)
			}
			fx.wantRecorded(t, tt.recorded...)
		})
	}
}

// PF-15、PF-19: 宛先は、変更のたびに引く。会話がなければ、本人にだけ届ける。引けない場合は、記録して、本人にだけ届け、応答を変えない。
func TestUpdateProfile_Recipients(t *testing.T) {
	fx := newFixture()
	edit := func(name string) {
		t.Helper()
		out, err := fx.updateProfile().Execute(ctx, editInput("alice_01", name))
		if err != nil || out.DisplayName != name {
			t.Fatalf("応答が違う: %+v %v", out, err)
		}
	}
	edit("1回目")
	fx.conversations.convs["alice"] = []domain.Conversation{{Partner: userByID("bob")}, {Partner: userByID("carol")}}
	edit("2回目")
	fx.conversations.err = errors.New("障害")
	edit("3回目")

	want := [][]domain.UserID{{"alice"}, {"bob", "carol", "alice"}, {"alice"}}
	if len(fx.delivery.profiles) != len(want) {
		t.Fatalf("届けた数が違う: %+v", fx.delivery.profiles)
	}
	for i := range want {
		if got := fx.delivery.profiles[i].recipients; !slices.Equal(got, want[i]) {
			t.Errorf("%d回目の宛先が違う: got %v, want %v", i+1, got, want[i])
		}
	}
	changed := outport.Event{Kind: outport.EventProfileChanged, Source: testSource, User: "alice", Profile: domain.ProfileChange{DisplayName: true}}
	fx.wantRecorded(t, changed, changed, changed,
		outport.Event{Kind: outport.EventProfileDeliveryFailed, Source: testSource, User: "alice", Err: fx.conversations.err})
}

// cancelledConversations は、ctx が取り消されていれば、保管先と同じく、失敗する。
type cancelledConversations struct{ *fakeConversations }

func (c cancelledConversations) Partners(ctx context.Context, user domain.UserID) ([]domain.UserID, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.fakeConversations.Partners(ctx, user)
}

// 保存の後に、端末が接続を切っても、相手へ届ける。
func TestUpdateProfile_DeliversAfterClientLeft(t *testing.T) {
	fx := presenceFixture()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	uc := NewUpdateProfile(fx.sessions, fx.users, cancelledConversations{fx.conversations}, fx.delivery, fx.limiter, fx.recorder, fx.clock.now)
	if _, err := uc.Execute(cancelled, editInput("alice_01", "新しい名")); err != nil {
		t.Fatal(err)
	}
	if len(fx.delivery.profiles) != 1 || !slices.Equal(fx.delivery.profiles[0].recipients, []domain.UserID{"bob", "alice"}) {
		t.Errorf("届けたものが違う: %+v", fx.delivery.profiles)
	}
}
