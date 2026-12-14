package fileguidance

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

var ctx = context.Background()

// readAll は、置き場所の、すべてのファイルの内容を、名前の順で返す。
func readAll(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var contents []string
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		contents = append(contents, string(data))
	}
	return contents
}

func credential() domain.Credential {
	var entropy [32]byte
	entropy[0] = 0xfb // Base64 で、「-」「_」になりうる値を含める
	entropy[1] = 0xff
	return domain.NewCredential(entropy)
}

// 登録を続けるための案内: 宛先は1つ、行き先は、起動時の指定の場所と、資格から作る。有効期限は、協定世界時で示す。
func TestSendRegistration(t *testing.T) {
	dir := t.TempDir()
	// アプリの場所の、末尾の「/」は、あっても、なくても、同じ行き先になる。
	s := New(dir, "http://localhost:8080/")
	to := domain.RestoreContact("someone+tag@example.com")
	cred := credential()
	jst := time.FixedZone("JST", 9*60*60)
	expiresAt := time.Date(2026, 12, 15, 13, 5, 59, 0, jst) // 協定世界時の 04:05

	if err := s.SendRegistration(ctx, to, cred, expiresAt); err != nil {
		t.Fatal(err)
	}
	contents := readAll(t, dir)
	if len(contents) != 1 {
		t.Fatalf("ファイルの数が違う: %d", len(contents))
	}
	want := "宛先: someone+tag@example.com\n" +
		"件名: 登録の手続きのご案内\n" +
		"\n" +
		"次の行き先を開いて、登録を続けてください。\n" +
		"http://localhost:8080/#register=" + cred.Reveal() + "\n" +
		"\n" +
		"有効期限: 2026-12-15 04:05(協定世界時)\n" +
		"この案内に、心当たりがない場合は、何もしなくて構いません。\n"
	if contents[0] != want {
		t.Errorf("案内の内容が違う:\n%s\nwant:\n%s", contents[0], want)
	}
	// RL-29: 宛先は、渡した連絡先の、1つだけである。
	if n := strings.Count(contents[0], "宛先: "); n != 1 {
		t.Errorf("宛先の数が違う: %d", n)
	}

	// ファイルの名前は、宛先と、資格を含まない。読めるのは、所有者だけである。
	entries, _ := os.ReadDir(dir)
	name := entries[0].Name()
	if strings.Contains(name, "someone") || strings.Contains(name, "example") || strings.Contains(name, cred.Reveal()) {
		t.Errorf("ファイルの名前に、宛先、または、資格が含まれている: %q", name)
	}
	info, err := entries[0].Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("ファイルの許可が違う: %v", info.Mode().Perm())
	}
}

// RL-03: 登録済みの案内は、行き先と、資格を含まない。
func TestSendAlreadyRegistered(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, "http://localhost:8080")
	if err := s.SendAlreadyRegistered(ctx, domain.RestoreContact("alice@example.com")); err != nil {
		t.Fatal(err)
	}
	contents := readAll(t, dir)
	want := "宛先: alice@example.com\n" +
		"件名: 登録についてのお知らせ\n" +
		"\n" +
		"この連絡先は、既に登録されています。ログインの画面から、ログインできます。\n"
	if len(contents) != 1 || contents[0] != want {
		t.Errorf("案内の内容が違う: %q", contents)
	}
	if strings.Contains(contents[0], "register=") || strings.Contains(contents[0], "http") {
		t.Error("登録済みの案内に、行き先が含まれている")
	}
}

// 1通を、1つのファイルに書く。名前の順が、書いた順になり、最新の1通を、選べる。
func TestWrite_OneFilePerGuidance(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, "http://localhost:8080")
	// 端末の時計が、後戻りしていても、名前の順は、書いた順になる。
	s.last = time.Now().UTC().Add(time.Hour)
	const n = 50
	for i := 0; i < n; i++ {
		if err := s.SendAlreadyRegistered(ctx, domain.RestoreContact(fmt.Sprintf("user%02d@example.com", i))); err != nil {
			t.Fatal(err)
		}
	}
	contents := readAll(t, dir)
	if len(contents) != n {
		t.Fatalf("ファイルの数が違う: %d", len(contents))
	}
	for i, content := range contents {
		if !strings.Contains(content, fmt.Sprintf("宛先: user%02d@example.com\n", i)) {
			t.Fatalf("ファイルが、書いた順に並んでいない(%d番目): %q", i, content)
		}
	}
}

// RL-11: 書けない場合は、失敗を返す。エラーの文面に、宛先と、資格を含めない。
func TestWrite_Failure(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "missing"), "http://localhost:8080")
	cred := credential()
	err := s.SendRegistration(ctx, domain.RestoreContact("someone@example.com"), cred, time.Now())
	if err == nil {
		t.Fatal("置き場所がないのに、失敗が返らない")
	}
	if strings.Contains(err.Error(), "someone@example.com") || strings.Contains(err.Error(), cred.Reveal()) {
		t.Errorf("エラーの文面に、宛先、または、資格が含まれている: %v", err)
	}
	if err := s.SendAlreadyRegistered(ctx, domain.RestoreContact("someone@example.com")); err == nil {
		t.Error("置き場所がないのに、失敗が返らない")
	}
}
