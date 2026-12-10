package fixeduser

import (
	"context"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

func TestDirectory(t *testing.T) {
	d := New()
	ctx := context.Background()

	list, err := d.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.User{{ID: "alice", DisplayName: "アリス"}, {ID: "bob", DisplayName: "ボブ"}, {ID: "carol", DisplayName: "キャロル"}}
	if len(list) != len(want) {
		t.Fatalf("人数が違う: %d", len(list))
	}
	for i, w := range want {
		if list[i] != w {
			t.Errorf("%d人目が違う: got %+v, want %+v", i+1, list[i], w)
		}
		got, found, err := d.Find(ctx, w.ID)
		if err != nil || !found || got != w {
			t.Errorf("Find(%q) = %+v, %v, %v", w.ID, got, found, err)
		}
	}
	if _, found, err := d.Find(ctx, "dave"); err != nil || found {
		t.Errorf("固定ユーザーでないIDが、見つかった: %v, %v", found, err)
	}
	if _, found, _ := d.Find(ctx, ""); found {
		t.Error("空のIDが、見つかった")
	}
}
