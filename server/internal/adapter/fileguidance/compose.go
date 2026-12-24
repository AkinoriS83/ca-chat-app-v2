package fileguidance

import (
	"embed"
	"fmt"
	"strings"
	"text/template"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

// templates は、案内の雛形のファイル(ADR-0017)。置き場所は、texts/<言語>/<種類>.txt である。
// ファイルは、1つずつ名前で指定する。ディレクトリの単位で指定すると、ファイルを欠いても、コンパイルが通るためである。
//
//go:embed texts/ja/registration.txt
//go:embed texts/ja/already_registered.txt
//go:embed texts/ja/secret_reset.txt
//go:embed texts/ja/contact_change.txt
//go:embed texts/en/registration.txt
//go:embed texts/en/already_registered.txt
//go:embed texts/en/secret_reset.txt
//go:embed texts/en/contact_change.txt
var templates embed.FS

// 案内の種類。雛形のファイルの名前(拡張子を除く)である。
const (
	kindRegistration      = "registration"
	kindAlreadyRegistered = "already_registered"
	kindSecretReset       = "secret_reset"
	kindContactChange     = "contact_change"
)

// linkValues は、資格を含む行き先を示す案内(登録の案内、再設定の案内、連絡先の変更の案内)に差し込む値。
type linkValues struct {
	Link      string // 行き先
	ExpiresAt string // 有効期限。言語ごとの形に整えたもの
}

// alreadyRegisteredValues は、登録済みの案内に差し込む値。差し込む値は、ない。
type alreadyRegisteredValues struct{}

// templateFor は、言語と種類の、雛形のファイルの内容を返す。
func templateFor(language domain.Language, kind string) (string, error) {
	data, err := templates.ReadFile("texts/" + language.String() + "/" + kind + ".txt")
	if err != nil {
		return "", fmt.Errorf("雛形のファイルを、読めなかった: %w", err)
	}
	return string(data), nil
}

// formatExpiry は、有効期限を、言語ごとの形(ML-D4)で、協定世界時で示す。
// 協定世界時とするのは、宛先の、時刻の基準が、分からないためである。
func formatExpiry(language domain.Language, at time.Time) (string, error) {
	switch language {
	case domain.LanguageJapanese:
		return at.UTC().Format("2006/01/02 15:04"), nil
	case domain.LanguageEnglish:
		return at.UTC().Format("Jan 2, 2006, 3:04 PM"), nil
	}
	return "", fmt.Errorf("日時の形が、定められていない言語である")
}

// compose は、雛形に、値を差し込んで、件名と本文を組み立てる。
//
// 雛形は、名前を付けた2つの部分、subject と body を持つ。どちらかを欠く場合と、値の名前を誤った場合は、失敗を返す。
// 値は、そのまま書き、変換しない(HTML として、扱わない)。
func compose(tmpl string, values any) (subject, body string, err error) {
	t, err := template.New("").Parse(tmpl)
	if err != nil {
		return "", "", fmt.Errorf("雛形を、解釈できなかった: %w", err)
	}
	var s, b strings.Builder
	if err := t.ExecuteTemplate(&s, "subject", values); err != nil {
		return "", "", fmt.Errorf("件名を、組み立てられなかった: %w", err)
	}
	if err := t.ExecuteTemplate(&b, "body", values); err != nil {
		return "", "", fmt.Errorf("本文を、組み立てられなかった: %w", err)
	}
	return s.String(), b.String(), nil
}
