package sqlitestore

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

var ctx = context.Background()

// openMemory は、テストごとに、新しいインメモリデータベースを開く(WS-37)。
func openMemory(t *testing.T) *Store {
	t.Helper()
	s, err := Open(ctx, InMemory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// openFile は、テストごとの、一時的なファイルを開く。接続の指定は、通常の起動と同じである。
func openFile(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chat.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func pair(t *testing.T, a, b domain.UserID) domain.Pair {
	t.Helper()
	p, err := domain.NewPair(a, b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// sendID は、n から、形式の正しい、送信の識別子を作る。
func sendID(t *testing.T, n int) domain.SendID {
	t.Helper()
	id, err := domain.NewSendID(fmt.Sprintf("00000000-0000-4000-8000-%012d", n))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func draft(t *testing.T, sender, partner domain.UserID, n int, body string) domain.Draft {
	t.Helper()
	return domain.Draft{Pair: pair(t, sender, partner), Sender: sender, Body: domain.RestoreBody(body), SendID: sendID(t, n)}
}

func mustSave(t *testing.T, s *Store, d domain.Draft) domain.Message {
	t.Helper()
	msg, created, err := s.Messages().Save(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatalf("新たに保管されなかった: %+v", d.SendID)
	}
	return msg
}

// count は、表の行の数を返す。文は、口に、定数として渡す。
func count(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	var err error
	switch table {
	case "conversations":
		_, err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM conversations`).Scan(&n)
	case "messages":
		_, err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM messages`).Scan(&n)
	case "users":
		_, err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	case "applications":
		_, err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM applications`).Scan(&n)
	case "sessions":
		_, err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&n)
	default:
		t.Fatalf("知らない表: %s", table)
	}
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// WS-05: 最初の保管で、会話ができる。取得と、送信を引く操作では、会話は、できない。
func TestSave_FirstMessageCreatesConversation(t *testing.T) {
	s := openMemory(t)

	if msgs, err := s.Messages().Latest(ctx, pair(t, "alice", "bob"), 50); err != nil || len(msgs) != 0 || msgs == nil {
		t.Fatalf("成立していない会話の取得が、空を返さない: %#v, %v", msgs, err)
	}
	if _, found, err := s.Messages().FindBySend(ctx, "alice", sendID(t, 1)); err != nil || found {
		t.Fatalf("保管していない送信が、見つかった: %v, %v", found, err)
	}
	if n := count(t, s, "conversations"); n != 0 {
		t.Fatalf("保管の前に、会話がある: %d", n)
	}

	before := time.Now().Add(-time.Second)
	msg := mustSave(t, s, draft(t, "alice", "bob", 1, "こんにちは"))
	after := time.Now().Add(time.Second)

	if n := count(t, s, "conversations"); n != 1 {
		t.Errorf("会話の数が違う: %d", n)
	}
	if msg.Position != 1 || msg.Sender != "alice" || msg.Body.String() != "こんにちは" || msg.Pair != pair(t, "bob", "alice") {
		t.Errorf("保管したメッセージが違う: %+v", msg)
	}
	if msg.SentAt.Before(before) || msg.SentAt.After(after) {
		t.Errorf("送信の日時が、保管の時点でない: %v", msg.SentAt)
	}
	if msg.SentAt.Location() != time.UTC || msg.SentAt.Nanosecond()%int(time.Millisecond) != 0 {
		t.Errorf("送信の日時が、協定世界時の、ミリ秒の精度でない: %v", msg.SentAt)
	}

	// 保管した値から、同じメッセージが再現される。
	got, found, err := s.Messages().FindBySend(ctx, "alice", sendID(t, 1))
	if err != nil || !found {
		t.Fatalf("保管した送信が、見つからない: %v, %v", found, err)
	}
	if got != msg {
		t.Errorf("再現したメッセージが違う: got %+v, want %+v", got, msg)
	}
}

// WS-06: 同じ2人の間の会話は、どちらが送っても、1つである。
func TestSave_OneConversationPerPair(t *testing.T) {
	s := openMemory(t)
	mustSave(t, s, draft(t, "alice", "bob", 1, "a"))
	mustSave(t, s, draft(t, "bob", "alice", 2, "b"))
	if n := count(t, s, "conversations"); n != 1 {
		t.Errorf("会話の数が違う: %d", n)
	}
	msgs, err := s.Messages().Latest(ctx, pair(t, "bob", "alice"), 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Body.String() != "a" || msgs[1].Body.String() != "b" {
		t.Errorf("両方のメッセージが、1つの会話に入っていない: %+v", msgs)
	}
}

// WS-12、出力ポートの約束: 位置は、会話ごとの、1から始まる連番であり、保管した順に、1ずつ増える。
func TestSave_PositionIsPerConversationSequence(t *testing.T) {
	s := openMemory(t)
	var ab, ac []int64
	for i := 0; i < 5; i++ {
		ab = append(ab, mustSave(t, s, draft(t, "alice", "bob", 100+i, "ab")).Position)
		ac = append(ac, mustSave(t, s, draft(t, "carol", "alice", 200+i, "ac")).Position)
	}
	for i := 0; i < 5; i++ {
		if ab[i] != int64(i+1) || ac[i] != int64(i+1) {
			t.Fatalf("位置が、会話ごとの、1からの連番でない: ab=%v ac=%v", ab, ac)
		}
	}
}

// WS-11: 同じ送信は、新たに保管せず、最初に保管したメッセージを返す。本文や相手が違っても、同じである。
func TestSave_SameSendReturnsFirst(t *testing.T) {
	s := openMemory(t)
	first := mustSave(t, s, draft(t, "alice", "bob", 1, "最初の本文"))

	again, created, err := s.Messages().Save(ctx, draft(t, "alice", "bob", 1, "別の本文"))
	if err != nil {
		t.Fatal(err)
	}
	if created || again != first {
		t.Errorf("最初に保管したメッセージが返っていない: created=%v, %+v", created, again)
	}

	// 相手を変えた、同じ送信。新しい会話を、残さない。
	other, created, err := s.Messages().Save(ctx, draft(t, "alice", "carol", 1, "別の相手"))
	if err != nil {
		t.Fatal(err)
	}
	if created || other != first {
		t.Errorf("最初に保管したメッセージが返っていない: created=%v, %+v", created, other)
	}
	if n := count(t, s, "conversations"); n != 1 {
		t.Errorf("保管しなかった送信の会話が、残っている: %d", n)
	}
	if n := count(t, s, "messages"); n != 1 {
		t.Errorf("メッセージの数が違う: %d", n)
	}

	// 送信者が違えば、同じ識別子でも、別の送信である。
	mustSave(t, s, draft(t, "bob", "alice", 1, "ボブの送信"))
}

// WS-14、WS-15: 51件を保管して、最新の50件が、会話の順序の通りに返る。
func TestLatest_ReturnsNewestInConversationOrder(t *testing.T) {
	s := openMemory(t)
	for i := 1; i <= 51; i++ {
		sender, partner := domain.UserID("alice"), domain.UserID("bob")
		if i%2 == 0 {
			sender, partner = partner, sender
		}
		mustSave(t, s, draft(t, sender, partner, i, fmt.Sprintf("本文%d", i)))
	}
	// ほかの会話のメッセージは、含まれない。
	mustSave(t, s, draft(t, "carol", "alice", 1000, "キャロルの会話"))

	msgs, err := s.Messages().Latest(ctx, pair(t, "alice", "bob"), 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 50 {
		t.Fatalf("件数が違う: %d", len(msgs))
	}
	for i, msg := range msgs {
		want := int64(i + 2) // 2〜51
		if msg.Position != want || msg.Body.String() != fmt.Sprintf("本文%d", want) {
			t.Fatalf("%d件目が違う: 位置 %d, 本文 %q", i+1, msg.Position, msg.Body.String())
		}
		if msg.Pair != pair(t, "alice", "bob") {
			t.Fatalf("ほかの会話のメッセージが含まれた: %+v", msg.Pair)
		}
	}
	if msgs[0].Sender != "bob" || msgs[1].Sender != "alice" {
		t.Errorf("送信者が違う: %q, %q", msgs[0].Sender, msgs[1].Sender)
	}

	few, err := s.Messages().Latest(ctx, pair(t, "alice", "bob"), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(few) != 3 || few[0].Position != 49 || few[2].Position != 51 {
		t.Errorf("件数を限った取得が違う: %+v", few)
	}
}

// WS-24: 問い合わせとして解釈されうる文字列(本文、相手、送信の識別子)が、問い合わせの一部として解釈されない。
func TestSave_ValuesAreNotInterpretedAsSQL(t *testing.T) {
	s := openMemory(t)
	const evil = `'; DROP TABLE messages; --`
	const evil2 = `" OR 1=1; DELETE FROM conversations; --`

	mustSave(t, s, draft(t, "alice", "bob", 1, "先にあるメッセージ"))

	// 相手と、送信の識別子は、ドメインの検証を通らない値でも、保管のアダプターは、値として扱う。
	d := domain.Draft{
		Pair:   pair(t, "alice", evil),
		Sender: "alice",
		Body:   domain.RestoreBody(evil + "\n" + evil2),
		SendID: domain.RestoreSendID(evil2),
	}
	msg := mustSave(t, s, d)
	if msg.Body.String() != evil+"\n"+evil2 {
		t.Errorf("本文が、入力された通りに保管されていない: %q", msg.Body.String())
	}

	got, found, err := s.Messages().FindBySend(ctx, "alice", domain.RestoreSendID(evil2))
	if err != nil || !found || got.Body.String() != evil+"\n"+evil2 {
		t.Errorf("保管した値を、そのまま引けない: %v, %v", found, err)
	}
	if _, found, err := s.Messages().FindBySend(ctx, evil, domain.RestoreSendID(`x' OR '1'='1`)); err != nil || found {
		t.Errorf("問い合わせとして解釈された: %v, %v", found, err)
	}
	msgs, err := s.Messages().Latest(ctx, pair(t, evil, "alice"), 50)
	if err != nil || len(msgs) != 1 || msgs[0].Body.String() != evil+"\n"+evil2 {
		t.Errorf("保管した本文が、そのまま返らない: %+v, %v", msgs, err)
	}
	if msgs, err := s.Messages().Latest(ctx, pair(t, "alice", `bob' OR '1'='1`), 50); err != nil || len(msgs) != 0 {
		t.Errorf("問い合わせとして解釈された: %+v, %v", msgs, err)
	}

	// 表と、先にあったメッセージは、残っている。
	if n := count(t, s, "messages"); n != 2 {
		t.Errorf("メッセージの数が違う: %d", n)
	}
	if n := count(t, s, "conversations"); n != 2 {
		t.Errorf("会話の数が違う: %d", n)
	}
}

// WS-27: メッセージの保管が、途中で失敗した場合に、会話が残らない。
func TestSave_FailureLeavesNoConversation(t *testing.T) {
	s := openMemory(t)
	// メッセージを入れる手順を、失敗させる。
	if _, err := s.db.Exec(ctx,
		`CREATE TRIGGER fail_insert BEFORE INSERT ON messages BEGIN SELECT RAISE(ABORT, 'テストのための失敗'); END`); err != nil {
		t.Fatal(err)
	}
	const secret = "秘密の本文"
	_, created, err := s.Messages().Save(ctx, draft(t, "alice", "bob", 1, secret))
	if err == nil || created {
		t.Fatalf("失敗が返らなかった: created=%v", created)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("エラーの文面に、本文が含まれている: %v", err)
	}
	if n := count(t, s, "conversations"); n != 0 {
		t.Errorf("保管に失敗したのに、会話が残っている: %d", n)
	}

	// 失敗の後も、保管先は、使える。
	if _, err := s.db.Exec(ctx, `DROP TRIGGER fail_insert`); err != nil {
		t.Fatal(err)
	}
	mustSave(t, s, draft(t, "alice", "bob", 1, "やり直し"))
}

// インメモリ(接続は、1つ)で、複数の操作を、並行して通しても、止まらない。
func TestMemory_ConcurrentOperations(t *testing.T) {
	s := openMemory(t)
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := s.Messages().Save(ctx, draft(t, "alice", "bob", i, "x")); err != nil {
				errs <- err
			}
			if _, err := s.Messages().Latest(ctx, pair(t, "alice", "bob"), 50); err != nil {
				errs <- err
			}
			if _, _, err := s.Messages().FindBySend(ctx, "alice", sendID(t, i)); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if n := count(t, s, "messages"); n != 16 {
		t.Errorf("メッセージの数が違う: %d", n)
	}
}

// WS-13: 閉じて、開き直した後に、取得できる(ファイル)。
func TestFile_SurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chat.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	saved := mustSave(t, s, draft(t, "alice", "bob", 1, "再起動の前のメッセージ"))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	msgs, err := reopened.Messages().Latest(ctx, pair(t, "alice", "bob"), 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0] != saved {
		t.Errorf("開き直した後に、保管したメッセージが返らない: %+v", msgs)
	}
	// 開き直した後の保管は、位置が続く。
	if next := mustSave(t, reopened, draft(t, "bob", "alice", 2, "再起動の後")); next.Position != 2 {
		t.Errorf("位置が続いていない: %d", next.Position)
	}
}

// WS-06(ファイル): 2人が、同時に、最初のメッセージを保管しても、会話は1つであり、両方のメッセージが、その会話に入る。
func TestFile_ConcurrentFirstMessages(t *testing.T) {
	for round := 0; round < 20; round++ {
		s, _ := openFile(t)
		start := make(chan struct{})
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for i, d := range []domain.Draft{draft(t, "alice", "bob", 1, "アリスの最初"), draft(t, "bob", "alice", 2, "ボブの最初")} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if _, created, err := s.Messages().Save(ctx, d); err != nil || !created {
					errs <- fmt.Errorf("保管 %d: created=%v err=%w", i, created, err)
				}
			}()
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		if n := count(t, s, "conversations"); n != 1 {
			t.Fatalf("会話の数が違う: %d", n)
		}
		msgs, err := s.Messages().Latest(ctx, pair(t, "alice", "bob"), 50)
		if err != nil {
			t.Fatal(err)
		}
		if len(msgs) != 2 || msgs[0].Position != 1 || msgs[1].Position != 2 {
			t.Fatalf("両方のメッセージが、1つの会話に入っていない: %+v", msgs)
		}
	}
}

// WS-11(ファイル): 同じ送信を、同時に保管しても、保管するメッセージは1つであり、どの呼び出しも、同じメッセージを返す。
func TestFile_ConcurrentSameSend(t *testing.T) {
	s, _ := openFile(t)
	const n = 16
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]domain.Message, n)
	createdCount := 0
	var mu sync.Mutex
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			msg, created, err := s.Messages().Save(ctx, draft(t, "alice", "bob", 1, fmt.Sprintf("本文%d", i)))
			if err != nil {
				errs <- err
				return
			}
			mu.Lock()
			results[i] = msg
			if created {
				createdCount++
			}
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if createdCount != 1 {
		t.Errorf("新たに保管した回数が違う: %d", createdCount)
	}
	if c := count(t, s, "messages"); c != 1 {
		t.Errorf("メッセージの数が違う: %d", c)
	}
	for i := 1; i < n; i++ {
		if results[i] != results[0] {
			t.Fatalf("呼び出しによって、返るメッセージが違う: %+v, %+v", results[0], results[i])
		}
	}
}

// WS-12(ファイル): 同時の保管で、位置が重複せず、1から、抜けなく並ぶ。待ちが尽きて、失敗することもない。
func TestFile_ConcurrentSavesGetDistinctPositions(t *testing.T) {
	s, _ := openFile(t)
	const workers, each = 8, 25
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, workers*each)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			sender, partner := domain.UserID("alice"), domain.UserID("bob")
			if w%2 == 1 {
				sender, partner = partner, sender
			}
			for i := 0; i < each; i++ {
				if _, created, err := s.Messages().Save(ctx, draft(t, sender, partner, w*1000+i, "x")); err != nil || !created {
					errs <- fmt.Errorf("created=%v err=%w", created, err)
					return
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	msgs, err := s.Messages().Latest(ctx, pair(t, "alice", "bob"), workers*each+10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != workers*each {
		t.Fatalf("件数が違う: %d", len(msgs))
	}
	for i, msg := range msgs {
		if msg.Position != int64(i+1) {
			t.Fatalf("位置が、1からの連番でない: %d番目が %d", i+1, msg.Position)
		}
		if i > 0 && msg.SentAt.Before(msgs[i-1].SentAt) {
			t.Fatalf("位置の順と、日時の順が、食い違っている: %v の後に %v", msgs[i-1].SentAt, msg.SentAt)
		}
	}
}

func TestOpen_RejectsBadLocation(t *testing.T) {
	for _, loc := range []string{"", "a?b"} {
		if s, err := Open(ctx, loc); err == nil {
			_ = s.Close()
			t.Errorf("保管の場所 %q が、受け付けられた", loc)
		}
	}
}
