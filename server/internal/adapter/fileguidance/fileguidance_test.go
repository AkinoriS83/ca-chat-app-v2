package fileguidance

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

var languages = []domain.Language{domain.LanguageJapanese, domain.LanguageEnglish}

// ML-13、ML-15: 登録を続けるための案内は、言語ごとの件名と本文で書く。宛先は1つ、行き先は、起動時の指定の場所と、資格から作る。
// 有効期限は、言語ごとの形で、協定世界時で示し、協定世界時であることを、その言語で示す。
func TestSendRegistration(t *testing.T) {
	cred := credential()
	jst := time.FixedZone("JST", 9*60*60)
	link := "http://localhost:8080/#register=" + cred.Reveal()
	tests := []struct {
		language  domain.Language
		expiresAt time.Time
		want      string
	}{
		{
			language:  domain.LanguageJapanese,
			expiresAt: time.Date(2026, 1, 5, 9, 3, 59, 0, jst), // 協定世界時の 2026-01-05 00:03
			want: "To: someone+tag@example.com\n" +
				"Subject: 登録の手続きのご案内\n" +
				"\n" +
				"次の行き先を開いて、登録を続けてください。\n" +
				link + "\n" +
				"\n" +
				"有効期限: 2026/01/05 00:03(協定世界時)\n" +
				"この案内に、心当たりがない場合は、何もしなくて構いません。\n",
		},
		{
			language:  domain.LanguageEnglish,
			expiresAt: time.Date(2026, 1, 5, 9, 3, 59, 0, jst),
			want: "To: someone+tag@example.com\n" +
				"Subject: Instructions for your registration\n" +
				"\n" +
				"Open the following link to continue your registration.\n" +
				link + "\n" +
				"\n" +
				"Valid until: Jan 5, 2026, 12:03 AM (Coordinated Universal Time, UTC)\n" +
				"If you did not request this, you do not need to do anything.\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.language.String(), func(t *testing.T) {
			dir := t.TempDir()
			// アプリの場所の、末尾の「/」は、あっても、なくても、同じ行き先になる。
			s := New(dir, "http://localhost:8080/")
			if err := s.SendRegistration(ctx, domain.RestoreContact("someone+tag@example.com"), tt.language, cred, tt.expiresAt); err != nil {
				t.Fatal(err)
			}
			contents := readAll(t, dir)
			if len(contents) != 1 {
				t.Fatalf("ファイルの数が違う: %d", len(contents))
			}
			if contents[0] != tt.want {
				t.Errorf("案内の内容が違う:\n%s\nwant:\n%s", contents[0], tt.want)
			}
			// RL-29: 宛先は、渡した連絡先の、1つだけである。
			if n := strings.Count(contents[0], "To: "); n != 1 {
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
		})
	}
}

// SR-08: 再設定の案内は、言語ごとの件名と本文で書き、行き先、有効期限、心当たりがない場合の扱いだけを含む。宛先は、1つである。
func TestSendSecretReset(t *testing.T) {
	cred := credential()
	link := "http://localhost:8080/#reset=" + cred.Reveal()
	expiresAt := time.Date(2026, 1, 5, 9, 3, 59, 0, time.FixedZone("JST", 9*60*60)) // 協定世界時の 2026-01-05 00:03
	wants := map[domain.Language]string{
		domain.LanguageJapanese: "To: someone+tag@example.com\n" +
			"Subject: パスワードの再設定のご案内\n" +
			"\n" +
			"次の行き先を開いて、新しいパスワードを設定してください。\n" +
			link + "\n" +
			"\n" +
			"有効期限: 2026/01/05 00:03(協定世界時)\n" +
			"この案内に、心当たりがない場合は、何もしなくて構いません。パスワードは、変わりません。\n",
		domain.LanguageEnglish: "To: someone+tag@example.com\n" +
			"Subject: Instructions for resetting your password\n" +
			"\n" +
			"Open the following link to set a new password.\n" +
			link + "\n" +
			"\n" +
			"Valid until: Jan 5, 2026, 12:03 AM (Coordinated Universal Time, UTC)\n" +
			"If you did not request this, you do not need to do anything. Your password will not change.\n",
	}
	for _, language := range languages {
		dir := t.TempDir()
		s := New(dir, "http://localhost:8080/")
		if err := s.SendSecretReset(ctx, domain.RestoreContact("someone+tag@example.com"), language, cred, expiresAt); err != nil {
			t.Fatal(err)
		}
		contents := readAll(t, dir)
		if len(contents) != 1 || contents[0] != wants[language] {
			t.Errorf("%s: 案内の内容が違う: %q\nwant: %q", language, contents, wants[language])
		}
	}
}

// CC-12: 連絡先の変更の案内は、言語ごとの件名と本文で書き、行き先、有効期限、ログインした状態で開くこと、
// 心当たりがない場合の扱いだけを含む。宛先は、渡した連絡先の、1つである。
func TestSendContactChange(t *testing.T) {
	cred := credential()
	link := "http://localhost:8080/#contact-change=" + cred.Reveal()
	expiresAt := time.Date(2026, 1, 5, 9, 3, 59, 0, time.FixedZone("JST", 9*60*60)) // 協定世界時の 2026-01-05 00:03
	wants := map[domain.Language]string{
		domain.LanguageJapanese: "To: someone+tag@example.com\n" +
			"Subject: メールアドレスの変更のご案内\n" +
			"\n" +
			"ログインした状態で、次の行き先を開いて、メールアドレスの変更を完了してください。\n" +
			link + "\n" +
			"\n" +
			"有効期限: 2026/01/05 00:03(協定世界時)\n" +
			"この案内に、心当たりがない場合は、何もしなくて構いません。何も変わりません。\n",
		domain.LanguageEnglish: "To: someone+tag@example.com\n" +
			"Subject: Instructions for changing your email address\n" +
			"\n" +
			"Open the following link while logged in to complete the change of your email address.\n" +
			link + "\n" +
			"\n" +
			"Valid until: Jan 5, 2026, 12:03 AM (Coordinated Universal Time, UTC)\n" +
			"If you did not request this, you do not need to do anything. Nothing will change.\n",
	}
	for _, language := range languages {
		dir := t.TempDir()
		s := New(dir, "http://localhost:8080/")
		if err := s.SendContactChange(ctx, domain.RestoreContact("someone+tag@example.com"), language, cred, expiresAt); err != nil {
			t.Fatal(err)
		}
		contents := readAll(t, dir)
		if len(contents) != 1 || contents[0] != wants[language] {
			t.Errorf("%s: 案内の内容が違う: %q\nwant: %q", language, contents, wants[language])
		}
	}
}

// ML-D4、ML-15: 有効期限の形。協定世界時でない時刻を渡しても、協定世界時で示す。午前0時と、正午の表記。
func TestFormatExpiry(t *testing.T) {
	jst := time.FixedZone("JST", 9*60*60)
	tests := []struct {
		at     time.Time
		ja, en string
	}{
		{at: time.Date(2026, 1, 5, 9, 3, 0, 0, jst), ja: "2026/01/05 00:03", en: "Jan 5, 2026, 12:03 AM"},
		{at: time.Date(2026, 1, 5, 18, 3, 0, 0, jst), ja: "2026/01/05 09:03", en: "Jan 5, 2026, 9:03 AM"},
		{at: time.Date(2026, 12, 16, 23, 5, 0, 0, jst), ja: "2026/12/16 14:05", en: "Dec 16, 2026, 2:05 PM"},
		{at: time.Date(2026, 12, 16, 21, 0, 0, 0, jst), ja: "2026/12/16 12:00", en: "Dec 16, 2026, 12:00 PM"},
		{at: time.Date(2026, 12, 17, 9, 0, 0, 0, jst), ja: "2026/12/17 00:00", en: "Dec 17, 2026, 12:00 AM"},
	}
	for _, tt := range tests {
		ja, err := formatExpiry(domain.LanguageJapanese, tt.at)
		if err != nil || ja != tt.ja {
			t.Errorf("日本語の形が違う: %q, %v; want %q", ja, err, tt.ja)
		}
		en, err := formatExpiry(domain.LanguageEnglish, tt.at)
		if err != nil || en != tt.en {
			t.Errorf("英語の形が違う: %q, %v; want %q", en, err, tt.en)
		}
	}
}

// RL-03、ML-13: 登録済みの案内は、言語ごとの件名と本文で書き、行き先と、資格を含まない。
func TestSendAlreadyRegistered(t *testing.T) {
	wants := map[domain.Language]string{
		domain.LanguageJapanese: "To: alice@example.com\n" +
			"Subject: 登録についてのお知らせ\n" +
			"\n" +
			"このメールアドレスは、既に登録されています。ログインの画面から、ログインできます。\n",
		domain.LanguageEnglish: "To: alice@example.com\n" +
			"Subject: About your registration\n" +
			"\n" +
			"This email address is already registered. You can log in from the login screen.\n",
	}
	for _, language := range languages {
		dir := t.TempDir()
		s := New(dir, "http://localhost:8080")
		if err := s.SendAlreadyRegistered(ctx, domain.RestoreContact("alice@example.com"), language); err != nil {
			t.Fatal(err)
		}
		contents := readAll(t, dir)
		if len(contents) != 1 || contents[0] != wants[language] {
			t.Errorf("%s: 案内の内容が違う: %q", language, contents)
		}
		if strings.Contains(contents[0], "register=") || strings.Contains(contents[0], "http") {
			t.Errorf("%s: 登録済みの案内に、行き先が含まれている", language)
		}
	}
}

// ML-10: 置き場所にある雛形のファイルの組が、2つの言語で一致し、どれも、埋め込まれている。
// 埋め込んだものではなく、置き場所のファイルを比べる。一方の言語にだけ置き、埋め込む指定に加え忘れたファイルも、見つけるためである。
func TestTemplates_SameFilesForEachLanguage(t *testing.T) {
	dirs, err := os.ReadDir("texts")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, d := range dirs {
		found = append(found, d.Name())
	}
	if want := []string{"en", "ja"}; !slices.Equal(found, want) {
		t.Fatalf("言語の置き場所が違う: %v, want %v", found, want)
	}
	files := map[string][]string{}
	for _, language := range found {
		entries, err := os.ReadDir(filepath.Join("texts", language))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			files[language] = append(files[language], e.Name())
			onDisk, err := os.ReadFile(filepath.Join("texts", language, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			embedded, err := templates.ReadFile("texts/" + language + "/" + e.Name())
			if err != nil || string(embedded) != string(onDisk) {
				t.Errorf("埋め込まれていない: texts/%s/%s", language, e.Name())
			}
		}
	}
	if !slices.Equal(files["ja"], files["en"]) {
		t.Errorf("2つの言語で、ファイルの組が違う: ja %v, en %v", files["ja"], files["en"])
	}
	if want := []string{kindAlreadyRegistered + ".txt", kindContactChange + ".txt", kindRegistration + ".txt", kindSecretReset + ".txt"}; !slices.Equal(files["ja"], want) {
		t.Errorf("ファイルの組が、案内の種類と違う: %v, want %v", files["ja"], want)
	}
}

// ML-10: どの言語と種類の雛形も、件名と本文が空でなく、差し込む値の名前を誤らず、差し込む値をすべて使う。
func TestTemplates_ComposeEveryLanguageAndKind(t *testing.T) {
	// 差し込む値ごとに、ほかに現れない文字列を渡し、件名か本文に現れることを確かめる。
	kinds := []struct {
		kind    string
		values  any
		markers []string
	}{
		{kind: kindRegistration, values: linkValues{Link: "@@link@@", ExpiresAt: "@@expires@@"}, markers: []string{"@@link@@", "@@expires@@"}},
		{kind: kindSecretReset, values: linkValues{Link: "@@link@@", ExpiresAt: "@@expires@@"}, markers: []string{"@@link@@", "@@expires@@"}},
		{kind: kindContactChange, values: linkValues{Link: "@@link@@", ExpiresAt: "@@expires@@"}, markers: []string{"@@link@@", "@@expires@@"}},
		{kind: kindAlreadyRegistered, values: alreadyRegisteredValues{}},
	}
	for _, language := range languages {
		for _, k := range kinds {
			tmpl, err := templateFor(language, k.kind)
			if err != nil {
				t.Fatal(err)
			}
			subject, body, err := compose(tmpl, k.values)
			if err != nil {
				t.Errorf("%s/%s: 組み立てられない: %v", language, k.kind, err)
				continue
			}
			if strings.TrimSpace(subject) == "" || strings.TrimSpace(body) == "" {
				t.Errorf("%s/%s: 件名か本文が、空である: %q, %q", language, k.kind, subject, body)
			}
			if strings.Contains(subject, "\n") {
				t.Errorf("%s/%s: 件名が、1行でない: %q", language, k.kind, subject)
			}
			for _, m := range k.markers {
				if !strings.Contains(subject+body, m) {
					t.Errorf("%s/%s: 差し込む値が、使われていない: %s", language, k.kind, m)
				}
			}
		}
	}
}

// 差し込んだ値は、変換されずに、そのまま書かれる。
func TestCompose_WritesValuesAsIs(t *testing.T) {
	_, body, err := compose(`{{define "subject"}}s{{end}}{{define "body"}}{{.Link}}{{end}}`, linkValues{Link: "<b>&</b>"})
	if err != nil || body != "<b>&</b>" {
		t.Errorf("値が、そのまま書かれない: %q, %v", body, err)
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
		if err := s.SendAlreadyRegistered(ctx, domain.RestoreContact(fmt.Sprintf("user%02d@example.com", i)), domain.LanguageEnglish); err != nil {
			t.Fatal(err)
		}
	}
	contents := readAll(t, dir)
	if len(contents) != n {
		t.Fatalf("ファイルの数が違う: %d", len(contents))
	}
	for i, content := range contents {
		if !strings.Contains(content, fmt.Sprintf("To: user%02d@example.com\n", i)) {
			t.Fatalf("ファイルが、書いた順に並んでいない(%d番目): %q", i, content)
		}
	}
}

// linkSenders は、資格を含む行き先を示す案内を書き出す、3つの操作を返す。
func linkSenders(s *Sender) []func(context.Context, domain.Contact, domain.Language, domain.Credential, time.Time) error {
	return []func(context.Context, domain.Contact, domain.Language, domain.Credential, time.Time) error{s.SendRegistration, s.SendSecretReset, s.SendContactChange}
}

// RL-11、ML-16、SR-09、CC-13: 書けない場合は、失敗を返す。エラーの文面に、言語を含め、宛先と、資格を含めない。
func TestWrite_Failure(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "missing"), "http://localhost:8080")
	cred := credential()
	for _, language := range languages {
		want := "language=" + language.String()
		for _, send := range linkSenders(s) {
			err := send(ctx, domain.RestoreContact("someone@example.com"), language, cred, time.Now())
			if err == nil {
				t.Fatal("置き場所がないのに、失敗が返らない")
			}
			if !strings.Contains(err.Error(), want) {
				t.Errorf("エラーの文面に、%s がない: %v", want, err)
			}
			if strings.Contains(err.Error(), "someone@example.com") || strings.Contains(err.Error(), cred.Reveal()) {
				t.Errorf("エラーの文面に、宛先、または、資格が含まれている: %v", err)
			}
		}
		err := s.SendAlreadyRegistered(ctx, domain.RestoreContact("someone@example.com"), language)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("置き場所がないのに、言語を含む失敗が返らない: %v", err)
		}
	}
}

// ML-16、SR-09、CC-13: 組み立てに失敗した場合は、何も書き出さず、エラーの文面に、言語を含める。
func TestCompose_Failure(t *testing.T) {
	broken := []string{
		`{{define "body"}}本文{{end}}`,                                       // 件名がない
		`{{define "subject"}}件名{{end}}`,                                    // 本文がない
		`{{define "subject"}}{{.Missing}}{{end}}{{define "body"}}b{{end}}`, // 値の名前を誤った
		`{{define "subject"}}{{end`,                                        // 解釈できない
	}
	cred := credential()
	for _, language := range languages {
		for _, tmpl := range broken {
			dir := t.TempDir()
			s := New(dir, "http://localhost:8080")
			s.template = func(domain.Language, string) (string, error) { return tmpl, nil }
			want := "language=" + language.String()
			for _, send := range linkSenders(s) {
				err := send(ctx, domain.RestoreContact("someone@example.com"), language, cred, time.Now())
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("%q: 言語を含む失敗が返らない: %v", tmpl, err)
				}
				if err != nil && (strings.Contains(err.Error(), "someone@example.com") || strings.Contains(err.Error(), cred.Reveal())) {
					t.Errorf("エラーの文面に、宛先、または、資格が含まれている: %v", err)
				}
			}
			err := s.SendAlreadyRegistered(ctx, domain.RestoreContact("someone@example.com"), language)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%q: 言語を含む失敗が返らない: %v", tmpl, err)
			}
			if n := len(readAll(t, dir)); n != 0 {
				t.Errorf("組み立てに失敗したのに、書き出した: %d", n)
			}
		}
	}
	// 値を入れていない言語は、雛形を選べず、失敗する。
	s := New(t.TempDir(), "http://localhost:8080")
	if err := s.SendAlreadyRegistered(ctx, domain.RestoreContact("someone@example.com"), domain.Language{}); err == nil {
		t.Error("値を入れていない言語で、失敗が返らない")
	}
}
