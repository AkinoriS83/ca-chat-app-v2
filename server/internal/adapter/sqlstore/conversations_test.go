package sqlstore

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

// 会話の一覧と、履歴を遡る取得の、出力ポートの約束を確かめる。保管先の用意は、targets_test.go にある。

// listFixture は、利用者を登録し、会話を用意する。
type listFixture struct {
	t    *testing.T
	s    *Store
	sent int // 送信の識別子の、次の番号
}

func newListFixture(t *testing.T, s *Store) *listFixture {
	return &listFixture{t: t, s: s, sent: 1}
}

// userID は、実際と同じ形(16進の小文字、32文字)の、利用者のIDを作る。prefix は、先頭に置く文字である。
func userID(prefix string, n int) domain.UserID {
	return domain.UserID(prefix + fmt.Sprintf("%0*x", 32-len(prefix), n))
}

// user は、利用者を登録する。
func (f *listFixture) user(id domain.UserID) domain.UserID {
	f.t.Helper()
	register(f.t, f.s, account(string(id), string(id)+"@example.com", "h_"+string(id), "名前-"+string(id)))
	return id
}

// send は、sender から partner へ、メッセージを保管する。
func (f *listFixture) send(sender, partner domain.UserID) domain.Message {
	f.t.Helper()
	f.sent++
	return mustSave(f.t, f.s, draft(f.t, sender, partner, f.sent, "本文"))
}

// setSentAt は、保管したメッセージの、送信の日時を書き換える。日時が同じ会話と、日時の順を、用意するために使う。
func (f *listFixture) setSentAt(msg domain.Message, at time.Time) {
	f.t.Helper()
	n, err := f.s.db.Exec(ctx, `
UPDATE messages SET sent_at_ms = $1
WHERE position = $2 AND conversation_id = (SELECT id FROM conversations WHERE user_low = $3 AND user_high = $4)`,
		at.UnixMilli(), msg.Position, string(msg.Pair.Low()), string(msg.Pair.High()))
	if err != nil || n != 1 {
		f.t.Fatalf("送信の日時を、書き換えられなかった: %d %v", n, err)
	}
}

func (f *listFixture) list(user domain.UserID, after *domain.ConversationRank, limit int) []domain.Conversation {
	f.t.Helper()
	convs, err := f.s.Conversations().List(ctx, user, after, limit)
	if err != nil {
		f.t.Fatal(err)
	}
	if convs == nil {
		f.t.Fatal("一覧が、nil である")
	}
	return convs
}

// listAll は、limit 件ずつ、起点をつないで、すべてを取得する。
func (f *listFixture) listAll(user domain.UserID, limit int) (pages [][]domain.Conversation) {
	f.t.Helper()
	var after *domain.ConversationRank
	for range 100 {
		page := f.list(user, after, limit)
		if len(page) > limit {
			f.t.Fatalf("件数が、上限を超えた: %d", len(page))
		}
		if len(page) == 0 {
			return pages
		}
		pages = append(pages, page)
		rank := page[len(page)-1].Rank()
		after = &rank
	}
	f.t.Fatal("取得が、終わらない")
	return nil
}

func partners(convs []domain.Conversation) []domain.UserID {
	ids := make([]domain.UserID, len(convs))
	for i, c := range convs {
		ids[i] = c.Partner.ID
	}
	return ids
}

var base = time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

// CL-01: 一覧は、最後のメッセージの送信の日時が、新しい順である。最後の送信者が、自分でも、相手でも、同じである。
// 相手のプロフィールと、最後のメッセージ(位置が最も大きいもの)の、位置と日時を返す。
func TestConversations_ListOrderAndContents(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		f := newListFixture(t, tg.open(t))
		a, b, c := f.user(userID("a", 1)), f.user(userID("b", 2)), f.user(userID("c", 3))

		// A と B: 最後は、B が送った。A と C: 最後は、A が送った。C との会話の方が、新しい。
		f.setSentAt(f.send(a, b), base.Add(1*time.Second))
		lastAB := f.send(b, a)
		f.setSentAt(lastAB, base.Add(2*time.Second))
		f.setSentAt(f.send(c, a), base.Add(3*time.Second))
		lastAC := f.send(a, c)
		f.setSentAt(lastAC, base.Add(4*time.Second))

		got := f.list(a, nil, 50)
		if !slices.Equal(partners(got), []domain.UserID{c, b}) {
			t.Fatalf("並びが違う: %v", partners(got))
		}
		if got[0].Partner.Handle.String() != "h_"+string(c) || got[0].Partner.DisplayName.String() != "名前-"+string(c) {
			t.Errorf("相手のプロフィールが違う: %+v", got[0].Partner)
		}
		if got[0].LastPosition != lastAC.Position || !got[0].LastSentAt.Equal(base.Add(4*time.Second)) || got[0].LastSentAt.Location() != time.UTC {
			t.Errorf("最後のメッセージの値が違う: %+v", got[0])
		}
		if got[1].LastPosition != lastAB.Position {
			t.Errorf("最後のメッセージの位置が違う: %+v", got[1])
		}
		// B から見ても、A との会話が返る。
		if got := f.list(b, nil, 50); !slices.Equal(partners(got), []domain.UserID{a}) {
			t.Errorf("B の一覧が違う: %v", partners(got))
		}

		// 最後のメッセージは、送信の日時ではなく、位置で決める。古い日時の、後のメッセージが、最後である。
		f.setSentAt(f.send(b, a), base)
		got = f.list(a, nil, 50)
		if !slices.Equal(partners(got), []domain.UserID{c, b}) || !got[1].LastSentAt.Equal(base) || got[1].LastPosition != lastAB.Position+1 {
			t.Errorf("最後のメッセージを、位置で決めていない: %+v", got)
		}
	})
}

// CL-02: ほかの2人の会話は、含まない。会話のない利用者には、空を返す。
func TestConversations_ListOnlyOwnConversations(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		f := newListFixture(t, tg.open(t))
		a, b, c := f.user(userID("a", 1)), f.user(userID("b", 2)), f.user(userID("c", 3))
		f.send(a, b)

		if got := f.list(c, nil, 50); len(got) != 0 {
			t.Errorf("ほかの2人の会話が、含まれた: %v", partners(got))
		}
		// 起点を、どこに置いても、同じである。
		if got := f.list(c, &domain.ConversationRank{LastSentAt: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), PartnerID: a}, 50); len(got) != 0 {
			t.Errorf("起点を置いた取得で、ほかの2人の会話が、含まれた: %v", partners(got))
		}
		if got := f.list(a, nil, 50); !slices.Equal(partners(got), []domain.UserID{b}) {
			t.Errorf("A の一覧が違う: %v", partners(got))
		}
	})
}

// CL-03、CL-20: 101件の会話を、50件ずつ、起点をつないで取得すると、すべてが、1度ずつ、並びの通りに返る。
func TestConversations_ListPages(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		f := newListFixture(t, tg.open(t))
		a := f.user(userID("a", 0))
		var want []domain.UserID
		for i := 1; i <= 101; i++ {
			p := f.user(userID("b", i))
			f.setSentAt(f.send(p, a), base.Add(time.Duration(i)*time.Second))
			want = append([]domain.UserID{p}, want...) // 新しいものが先
		}

		pages := f.listAll(a, 50)
		if len(pages) != 3 || len(pages[0]) != 50 || len(pages[1]) != 50 || len(pages[2]) != 1 {
			t.Fatalf("分け方が違う: %d", len(pages))
		}
		if got := partners(slices.Concat(pages...)); !slices.Equal(got, want) {
			t.Errorf("並びか、欠けか、重複がある: %v", got)
		}
	})
}

// CL-04: 日時が同じ会話が、50件目と51件目にまたがる場合も、すべてが、1度ずつ返る。
// 日時が同じ会話は、相手のIDの、大きい方が先である。IDは、実際と同じ形で、数字と英字が、並びの境目に混ざる。
func TestConversations_ListSameSentAt(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		f := newListFixture(t, tg.open(t))
		a := f.user(userID("0", 0))
		same := base.Add(time.Hour)
		var ids []domain.UserID
		// 日時の新しい会話が1件、英字で始まるIDが49件、数字で始まるIDが10件。2文字目にも、数字と英字を混ぜる。
		for i := range 49 {
			ids = append(ids, userID(string("abcdef"[i%6])+string("9a0f"[i%4]), i+1))
		}
		for i := range 10 {
			ids = append(ids, userID(string("123456789"[i%9])+string("f0"[i%2]), i+100))
		}
		for _, id := range ids {
			f.setSentAt(f.send(a, f.user(id)), same)
		}
		// 日時の異なる会話も、前後に置く。
		newer, older := f.user(userID("1", 1000)), f.user(userID("f", 1001))
		f.setSentAt(f.send(newer, a), same.Add(time.Millisecond))
		f.setSentAt(f.send(older, a), same.Add(-time.Millisecond))

		slices.SortFunc(ids, func(x, y domain.UserID) int { return strings.Compare(string(y), string(x)) })
		want := slices.Concat([]domain.UserID{newer}, ids, []domain.UserID{older})

		pages := f.listAll(a, 50)
		if got := partners(slices.Concat(pages...)); !slices.Equal(got, want) {
			t.Errorf("並びが、日時と、IDのバイトの順でない:\n got %v\nwant %v", got, want)
		}
		// 境目: 1回目の末尾は、英字で始まる最後のID、2回目は、数字で始まるIDから始まる(日時が同じ会話が、またがる)。
		if len(pages) != 2 || len(pages[0]) != 50 {
			t.Fatalf("分け方が違う: %d", len(pages))
		}
		if last, next := pages[0][49].Partner.ID, pages[1][0].Partner.ID; last[0] < 'a' || next[0] > '9' {
			t.Errorf("境目に、数字と英字が混ざっていない: %s | %s", last, next)
		}
		// 取得し直しても、順は変わらない。
		if again := partners(slices.Concat(f.listAll(a, 50)...)); !slices.Equal(again, want) {
			t.Errorf("取得し直すと、順が変わった: %v", again)
		}
	})
}

// CL-09: 取得の間に、起点の会話と、続きの会話に、メッセージを保管しても、続きの取得に、欠けと重複がない。
// 動いた2つの会話は、先頭に移り、続きには含まれない(端末へは、配信で届く)。
// 起点の会話がない、または、起点が、会話を指していなくてもよい。
func TestConversations_ListWhileOrderChanges(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		f := newListFixture(t, tg.open(t))
		a := f.user(userID("a", 0))
		var want []domain.UserID
		for i := 1; i <= 60; i++ {
			p := f.user(userID("b", i))
			f.setSentAt(f.send(p, a), base.Add(time.Duration(i)*time.Second))
			want = append([]domain.UserID{p}, want...)
		}

		first := f.list(a, nil, 50)
		if !slices.Equal(partners(first), want[:50]) {
			t.Fatalf("1回目が違う: %v", partners(first))
		}
		cursor := first[49].Rank()
		// 起点の会話(50件目)と、続きにある会話(55件目)に、メッセージが届く。
		f.send(want[49], a)
		f.send(a, want[54])

		rest := f.list(a, &cursor, 50)
		wantRest := slices.DeleteFunc(slices.Clone(want[50:]), func(id domain.UserID) bool { return id == want[54] })
		if !slices.Equal(partners(rest), wantRest) {
			t.Errorf("続きが違う: %v", partners(rest))
		}
		// 先頭からの取得では、動いた2つの会話が、先頭にある。
		head := partners(f.list(a, nil, 2))
		if !slices.Equal(head, []domain.UserID{want[54], want[49]}) && !slices.Equal(head, []domain.UserID{want[49], want[54]}) {
			t.Errorf("動いた会話が、先頭にない: %v", head)
		}

		// 会話を指していない起点でも、その後ろを返す。
		between := domain.ConversationRank{LastSentAt: base.Add(10*time.Second + 500*time.Millisecond), PartnerID: userID("f", 9999)}
		got := f.list(a, &between, 50)
		if !slices.Equal(partners(got), wantRest) {
			t.Errorf("会話を指していない起点の、後ろが違う: %v", partners(got))
		}
	})
}

// WS-24、CL-19: 起点の相手のIDが、問い合わせとして解釈されない。
func TestConversations_AfterIsNotInterpretedAsSQL(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		f := newListFixture(t, tg.open(t))
		a, b := f.user(userID("a", 1)), f.user(userID("b", 2))
		f.setSentAt(f.send(a, b), base)
		evil := domain.ConversationRank{LastSentAt: base, PartnerID: `' OR '1'='1`}
		// 前後の判定は、照合順序に依るため、確かめない。返るのは、A の会話だけであり、表は、変わらない。
		got := f.list(a, &evil, 50)
		if len(got) > 1 || (len(got) == 1 && got[0].Partner.ID != b) {
			t.Errorf("問い合わせとして解釈された: %v", partners(got))
		}
		if n := count(t, f.s, "users"); n != 2 {
			t.Errorf("利用者の数が変わった: %d", n)
		}
	})
}

// PS-09、PS-13: 返すのは、その利用者を含む、成立している会話の相手だけである。本人と、ほかの2人の会話の相手を、含まない。
// 件数を、一覧の1回の件数(50件)で、限らない。IDは、完全に一致するものだけを、同じ利用者とする。
func TestConversations_Partners(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		f := newListFixture(t, tg.open(t))
		partnersOf := func(user domain.UserID) []domain.UserID {
			t.Helper()
			ids, err := f.s.Conversations().Partners(ctx, user)
			if err != nil {
				t.Fatal(err)
			}
			if ids == nil {
				t.Fatal("相手が、nil である")
			}
			slices.Sort(ids)
			return ids
		}
		// A は、組の中で、先にも、後にもなる。
		smaller, a, larger := f.user(userID("1", 1)), f.user(userID("a", 2)), f.user(userID("f", 3))
		other, stranger := f.user(userID("b", 4)), f.user(userID("c", 5))

		if got := partnersOf(a); len(got) != 0 {
			t.Errorf("会話がないのに、相手が返った: %v", got)
		}
		f.send(a, smaller)
		f.send(smaller, a) // 同じ会話の、2件目。重ねて返さない
		f.send(larger, a)
		f.send(other, smaller) // A を含まない会話

		for _, tt := range []struct {
			user domain.UserID
			want []domain.UserID
		}{
			{a, []domain.UserID{smaller, larger}},
			{smaller, []domain.UserID{a, other}},
			{larger, []domain.UserID{a}},
			{other, []domain.UserID{smaller}},
			{stranger, nil},
			{domain.UserID(strings.ToUpper(string(a))), nil},
			{domain.UserID(`' OR '1'='1`), nil},
		} {
			if got := partnersOf(tt.user); !slices.Equal(got, tt.want) {
				t.Errorf("%s の相手が違う: got %v, want %v", tt.user, got, tt.want)
			}
		}

		want := []domain.UserID{smaller, larger}
		for i := range 51 {
			p := f.user(userID("d", i+10))
			f.send(p, a)
			want = append(want, p)
		}
		slices.Sort(want)
		if got := partnersOf(a); !slices.Equal(got, want) {
			t.Errorf("51人以上の相手を、すべて返していない: %d人(want %d人)", len(got), len(want))
		}
	})
}

// CL-11: 101件のメッセージを、50件ずつ、起点(返した最も古いメッセージの位置)をつないで遡ると、すべてが、1度ずつ返る。
// 起点の位置のメッセージは、含まない。起点の位置のメッセージは、なくてもよい。
func TestLatest_Before(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		for i := 1; i <= 101; i++ {
			mustSave(t, s, draft(t, "alice", "bob", i, fmt.Sprintf("本文%d", i)))
		}
		mustSave(t, s, draft(t, "carol", "alice", 1000, "ほかの会話"))
		p := pair(t, "alice", "bob")

		var all []domain.Message
		var before *int64
		for range 10 {
			msgs, err := s.Messages().Latest(ctx, p, before, 50)
			if err != nil {
				t.Fatal(err)
			}
			if len(msgs) == 0 {
				break
			}
			if len(msgs) > 50 {
				t.Fatalf("件数が、上限を超えた: %d", len(msgs))
			}
			all = append(slices.Clone(msgs), all...)
			oldest := msgs[0].Position
			before = &oldest
		}
		if len(all) != 101 {
			t.Fatalf("件数が違う: %d", len(all))
		}
		for i, msg := range all {
			if msg.Position != int64(i+1) || msg.Pair != p {
				t.Fatalf("%d件目が違う: %+v", i+1, msg)
			}
		}

		// 起点の位置の、すぐ前から、遡る。
		pos := int64(52)
		msgs, err := s.Messages().Latest(ctx, p, &pos, 50)
		if err != nil || len(msgs) != 50 || msgs[0].Position != 2 || msgs[49].Position != 51 {
			t.Errorf("起点の前の50件が違う: %d %v", len(msgs), err)
		}
		// 位置のメッセージがない起点でも、その前を返す。
		pos = 1000
		if msgs, err := s.Messages().Latest(ctx, p, &pos, 50); err != nil || len(msgs) != 50 || msgs[49].Position != 101 {
			t.Errorf("メッセージのない位置の前が違う: %d %v", len(msgs), err)
		}
		pos = 1
		if msgs, err := s.Messages().Latest(ctx, p, &pos, 50); err != nil || len(msgs) != 0 || msgs == nil {
			t.Errorf("最も古いメッセージより前が、空でない: %v %v", msgs, err)
		}
	})
}
