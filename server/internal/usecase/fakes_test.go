package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// 出力ポートの、偽の実装。呼ばれた順を、events に残す。

type fakeUsers struct {
	findErr error
	listErr error
}

var fixedUsers = []domain.User{
	{ID: "alice", DisplayName: "アリス"},
	{ID: "bob", DisplayName: "ボブ"},
	{ID: "carol", DisplayName: "キャロル"},
}

func (f *fakeUsers) Find(_ context.Context, id domain.UserID) (domain.User, bool, error) {
	if f.findErr != nil {
		return domain.User{}, false, f.findErr
	}
	for _, u := range fixedUsers {
		if u.ID == id {
			return u, true, nil
		}
	}
	return domain.User{}, false, nil
}

func (f *fakeUsers) List(context.Context) ([]domain.User, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return fixedUsers, nil
}

type sendKey struct {
	sender domain.UserID
	sendID domain.SendID
}

type fakeStore struct {
	events *[]string

	saved       map[sendKey]domain.Message
	byPair      map[domain.Pair][]domain.Message
	savedDrafts []domain.Draft
	latestPairs []domain.Pair
	latestLimit int

	findErr   error
	saveErr   error
	latestErr error
	// raceMsg を入れると、Save は、同じ送信を、既に保管していたものとして、これを返す(created は false)。
	raceMsg *domain.Message
}

func newFakeStore(events *[]string) *fakeStore {
	return &fakeStore{events: events, saved: map[sendKey]domain.Message{}, byPair: map[domain.Pair][]domain.Message{}}
}

func (f *fakeStore) FindBySend(_ context.Context, sender domain.UserID, sendID domain.SendID) (domain.Message, bool, error) {
	*f.events = append(*f.events, "find")
	if f.findErr != nil {
		return domain.Message{}, false, f.findErr
	}
	msg, ok := f.saved[sendKey{sender, sendID}]
	return msg, ok, nil
}

func (f *fakeStore) Save(_ context.Context, d domain.Draft) (domain.Message, bool, error) {
	*f.events = append(*f.events, "save")
	f.savedDrafts = append(f.savedDrafts, d)
	if f.saveErr != nil {
		return domain.Message{}, false, f.saveErr
	}
	if f.raceMsg != nil {
		return *f.raceMsg, false, nil
	}
	msg := domain.Message{
		Pair: d.Pair, Sender: d.Sender, Body: d.Body, SendID: d.SendID,
		Position: int64(len(f.byPair[d.Pair]) + 1),
		SentAt:   time.Date(2026, 12, 10, 4, 5, 6, 0, time.UTC),
	}
	f.saved[sendKey{d.Sender, d.SendID}] = msg
	f.byPair[d.Pair] = append(f.byPair[d.Pair], msg)
	return msg, true, nil
}

func (f *fakeStore) Latest(_ context.Context, pair domain.Pair, limit int) ([]domain.Message, error) {
	*f.events = append(*f.events, "latest")
	f.latestPairs = append(f.latestPairs, pair)
	f.latestLimit = limit
	if f.latestErr != nil {
		return nil, f.latestErr
	}
	return f.byPair[pair], nil
}

type delivered struct {
	recipients []domain.UserID
	msg        domain.Message
}

type fakeDelivery struct {
	events *[]string

	delivered    []delivered
	registered   map[domain.UserID][]outport.MessageSink
	unregistered int
}

func newFakeDelivery(events *[]string) *fakeDelivery {
	return &fakeDelivery{events: events, registered: map[domain.UserID][]outport.MessageSink{}}
}

func (f *fakeDelivery) Register(user domain.UserID, sink outport.MessageSink) func() {
	*f.events = append(*f.events, "register")
	f.registered[user] = append(f.registered[user], sink)
	return func() { f.unregistered++ }
}

func (f *fakeDelivery) Deliver(recipients []domain.UserID, msg domain.Message) {
	*f.events = append(*f.events, "deliver")
	f.delivered = append(f.delivered, delivered{recipients: recipients, msg: msg})
}

// 入力ポートの、端末へ届ける口の、偽の実装。
type fakeSink struct {
	got []inport.MessageOutput
}

func (f *fakeSink) Deliver(out inport.MessageOutput) { f.got = append(f.got, out) }

type fixture struct {
	events   []string
	users    *fakeUsers
	store    *fakeStore
	delivery *fakeDelivery
}

func newFixture() *fixture {
	fx := &fixture{users: &fakeUsers{}}
	fx.store = newFakeStore(&fx.events)
	fx.delivery = newFakeDelivery(&fx.events)
	return fx
}

func (fx *fixture) sendMessage() *SendMessage {
	return NewSendMessage(fx.users, fx.store, fx.delivery)
}

func (fx *fixture) readHistory() *ReadHistory { return NewReadHistory(fx.users, fx.store) }

func (fx *fixture) subscribe() *Subscribe { return NewSubscribe(fx.users, fx.delivery) }

// wantRejected は、err が、理由 want の拒否であることを確かめる。
func wantRejected(t *testing.T, err error, want inport.Reason) {
	t.Helper()
	var rej *inport.RejectedError
	if !errors.As(err, &rej) {
		t.Fatalf("拒否ではない: %v", err)
	}
	if rej.Reason != want {
		t.Fatalf("拒否の理由が違う: got %d, want %d", rej.Reason, want)
	}
}

// wantFailure は、err が、拒否ではないエラー(処理の失敗)であることを確かめる。
func wantFailure(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("エラーが返らなかった")
	}
	var rej *inport.RejectedError
	if errors.As(err, &rej) {
		t.Fatalf("処理の失敗ではなく、拒否が返った: %v", err)
	}
}

func mustPair(t *testing.T, a, b domain.UserID) domain.Pair {
	t.Helper()
	p, err := domain.NewPair(a, b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const (
	sendID1 = "11111111-1111-4111-8111-111111111111"
	sendID2 = "22222222-2222-4222-8222-222222222222"
)
