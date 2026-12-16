package fileguidance

import (
	"embed"
	"fmt"
	"strings"
	"text/template"
)

// templates は、案内の雛形のファイル(ADR-0017)。ファイルは、1つずつ名前で指定する。
// ディレクトリの単位で指定すると、ファイルを欠いても、コンパイルが通るためである。
//
//go:embed texts/ja/registration.txt
//go:embed texts/ja/already_registered.txt
var templates embed.FS

// 案内の種類。雛形のファイルの名前(拡張子を除く)である。
const (
	kindRegistration      = "registration"
	kindAlreadyRegistered = "already_registered"
)

// registrationValues は、登録の案内に差し込む値。
type registrationValues struct {
	Link      string // 行き先
	ExpiresAt string // 有効期限。書式を整えたもの
}

// alreadyRegisteredValues は、登録済みの案内に差し込む値。差し込む値は、ない。
type alreadyRegisteredValues struct{}

// templateFor は、種類の、雛形のファイルの内容を返す。
func templateFor(kind string) (string, error) {
	data, err := templates.ReadFile("texts/ja/" + kind + ".txt")
	if err != nil {
		return "", fmt.Errorf("雛形のファイルを、読めなかった(kind=%s): %w", kind, err)
	}
	return string(data), nil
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
