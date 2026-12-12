package memdelivery

import (
	"sync"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

type recSink struct {
	mu        sync.Mutex
	got       []domain.Message
	onDeliver func()
}

func (s *recSink) Deliver(msg domain.Message) {
	s.mu.Lock()
	s.got = append(s.got, msg)
	s.mu.Unlock()
	if s.onDeliver != nil {
		s.onDeliver()
	}
}

func (s *recSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.got)
}

func message(t *testing.T, position int64) domain.Message {
	t.Helper()
	pair, err := domain.NewPair("alice", "bob")
	if err != nil {
		t.Fatal(err)
	}
	return domain.Message{Pair: pair, Sender: "alice", Body: domain.RestoreBody("x"), Position: position}
}

// 宛先の利用者の、すべての口に渡す。宛先でない利用者の口には、渡さない(WS-31)。
func TestDeliver_ToAllSinksOfRecipientsOnly(t *testing.T) {
	r := New()
	alice1, alice2, bob, carol := &recSink{}, &recSink{}, &recSink{}, &recSink{}
	r.Register("alice", alice1)
	r.Register("alice", alice2)
	r.Register("bob", bob)
	r.Register("carol", carol)

	r.Deliver([]domain.UserID{"alice", "bob"}, message(t, 1))

	if alice1.count() != 1 || alice2.count() != 1 || bob.count() != 1 {
		t.Errorf("宛先の口に、渡っていない: alice1=%d alice2=%d bob=%d", alice1.count(), alice2.count(), bob.count())
	}
	if carol.count() != 0 {
		t.Errorf("宛先でない利用者の口に、渡した: %d", carol.count())
	}
	if alice1.got[0].Position != 1 {
		t.Errorf("渡したメッセージが違う: %+v", alice1.got[0])
	}
}

// 解除の後は、渡さない。解除は、その口だけを取り除く。何度呼んでもよい(WS-31)。
func TestUnregister(t *testing.T) {
	r := New()
	first, second := &recSink{}, &recSink{}
	unregisterFirst := r.Register("alice", first)
	r.Register("alice", second)

	unregisterFirst()
	unregisterFirst()
	r.Deliver([]domain.UserID{"alice"}, message(t, 1))

	if first.count() != 0 {
		t.Error("解除した口に、渡した")
	}
	if second.count() != 1 {
		t.Error("同じ利用者の、ほかの口が、取り除かれた")
	}
}

// 登録した口がない利用者への配信は、何もしない。
func TestDeliver_NoSinks(t *testing.T) {
	r := New()
	unregister := r.Register("alice", &recSink{})
	unregister()
	r.Deliver([]domain.UserID{"alice", "bob"}, message(t, 1))
	if len(r.sinks) != 0 {
		t.Errorf("解除の後に、利用者の項目が残っている: %v", r.sinks)
	}
}

// 口の中から、解除が呼ばれても、止まらない。
func TestDeliver_UnregisterFromInsideSink(t *testing.T) {
	r := New()
	sink := &recSink{}
	var unregister func()
	sink.onDeliver = func() { unregister() }
	unregister = r.Register("alice", sink)

	r.Deliver([]domain.UserID{"alice"}, message(t, 1))
	r.Deliver([]domain.UserID{"alice"}, message(t, 2))

	if sink.count() != 1 {
		t.Errorf("解除の後に、渡した: %d", sink.count())
	}
}

// 登録、解除、配信を、並行して行っても、誤りがない(-race で確かめる)。
func TestConcurrentUse(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				unregister := r.Register("alice", &recSink{})
				r.Deliver([]domain.UserID{"alice", "bob"}, message(t, int64(j)))
				unregister()
			}
		}()
	}
	wg.Wait()
}
