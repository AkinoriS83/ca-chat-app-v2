package usecase

import (
	"errors"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

func TestListUsers(t *testing.T) {
	fx := newFixture()
	outs, err := NewListUsers(fx.users).Execute(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []inport.UserOutput{{ID: "alice", DisplayName: "アリス"}, {ID: "bob", DisplayName: "ボブ"}, {ID: "carol", DisplayName: "キャロル"}}
	if len(outs) != len(want) {
		t.Fatalf("件数が違う: %d", len(outs))
	}
	for i := range want {
		if outs[i] != want[i] {
			t.Errorf("%d件目が違う: got %+v, want %+v", i+1, outs[i], want[i])
		}
	}
}

func TestListUsers_Failure(t *testing.T) {
	fx := newFixture()
	fx.users.listErr = errors.New("障害")
	_, err := NewListUsers(fx.users).Execute(ctx)
	wantFailure(t, err)
}
