package domain

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 登録の入力の検証の、拒否の理由(RL-D3)。項目ごとに、1つである。文面に、入力の内容を含めない。
var (
	ErrContactInvalid     = errors.New("domain: 連絡先が、正しくない")
	ErrHandleInvalid      = errors.New("domain: 識別名が、正しくない")
	ErrDisplayNameInvalid = errors.New("domain: 表示名が、正しくない")
	ErrSecretInvalid      = errors.New("domain: 秘密が、正しくない")
)

// 入力の長さの境界(RL-D3)。Unicode の符号位置の数である。
const (
	MaxContactLength     = 254
	MinHandleLength      = 3
	MaxHandleLength      = 20
	MaxDisplayNameLength = 30
	MinSecretLength      = 10
	MaxSecretLength      = 128
)

// Contact は、検証を通った連絡先。英字の大文字を、小文字に揃えた形で持つ。
type Contact struct {
	value string
}

// NewContact は、揃えて、検証する(RL-D3)。
func NewContact(raw string) (Contact, error) {
	value := lowerASCII(raw)
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxContactLength {
		return Contact{}, ErrContactInvalid
	}
	at := -1
	for i, r := range value {
		// U+0021〜U+007E のうち、宛先の並びと区切りに使われる記号を除く。
		if r < 0x21 || r > 0x7E || strings.ContainsRune(`"(),:;<>[\]`, r) {
			return Contact{}, ErrContactInvalid
		}
		if r == '@' {
			if at >= 0 {
				return Contact{}, ErrContactInvalid
			}
			at = i
		}
	}
	if at < 1 {
		// 「@」がない。または、「@」の前が、空である。
		return Contact{}, ErrContactInvalid
	}
	domainPart := value[at+1:]
	if !strings.Contains(domainPart, ".") || strings.HasPrefix(domainPart, ".") || strings.HasSuffix(domainPart, ".") {
		return Contact{}, ErrContactInvalid
	}
	return Contact{value: value}, nil
}

// RestoreContact は、保管した値から、連絡先を再現する。検証を、やり直さない。保管からの再現に限って使う。
func RestoreContact(stored string) Contact { return Contact{value: stored} }

// String は、連絡先を、文字列で返す。
func (c Contact) String() string { return c.value }

// Handle は、検証を通った識別名。英字の大文字を、小文字に揃えた形で持つ。
type Handle struct {
	value string
}

// NewHandle は、揃えて、検証する(RL-D3)。
func NewHandle(raw string) (Handle, error) {
	value := lowerASCII(raw)
	// 使える文字は、どれも、1バイトであるため、バイトの数が、文字の数になる。
	if len(value) < MinHandleLength || len(value) > MaxHandleLength {
		return Handle{}, ErrHandleInvalid
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return Handle{}, ErrHandleInvalid
		}
	}
	return Handle{value: value}, nil
}

// RestoreHandle は、保管した値から、識別名を再現する。検証を、やり直さない。保管からの再現に限って使う。
func RestoreHandle(stored string) Handle { return Handle{value: stored} }

// String は、識別名を、文字列で返す。
func (h Handle) String() string { return h.value }

// DisplayName は、検証を通った表示名。前後の空白を除いた形で持つ。
type DisplayName struct {
	value string
}

// NewDisplayName は、揃えて、検証する(RL-D3)。
//
// 使えない文字の判定は、本文の検証と、同じ関数(isForbidden)を使う。表示名では、改行とタブも、使えない。
func NewDisplayName(raw string) (DisplayName, error) {
	if !utf8.ValidString(raw) {
		return DisplayName{}, ErrDisplayNameInvalid
	}
	value := strings.TrimFunc(raw, func(r rune) bool { return unicode.Is(unicode.White_Space, r) })
	blank := true
	count := 0
	for _, r := range value {
		if r == '\n' || r == '\t' || isForbidden(r) {
			return DisplayName{}, ErrDisplayNameInvalid
		}
		if !isBlank(r) {
			blank = false
		}
		count++
	}
	// 空白と、幅のない文字だけからなるものは、空として拒否する。
	if blank || count > MaxDisplayNameLength {
		return DisplayName{}, ErrDisplayNameInvalid
	}
	return DisplayName{value: value}, nil
}

// RestoreDisplayName は、保管した値から、表示名を再現する。検証を、やり直さない。保管からの再現に限って使う。
func RestoreDisplayName(stored string) DisplayName { return DisplayName{value: stored} }

// String は、表示名を、文字列で返す。
func (d DisplayName) String() string { return d.value }

// Secret は、検証を通った秘密。揃えない。
//
// 中身を取り出す操作は、Reveal だけである。ログと、書式の指定に、誤って渡した場合は、Format が、決まった文字列を書く(RL-26)。
// Format がなければ、fmt と slog は、公開しない項目の中身を、そのまま書く。
// ほかの構造体の、公開しない項目に入れて、その構造体ごと渡した場合は、Format が呼ばれず、中身が現れる。
type Secret struct {
	value string
}

// maskedSecret は、秘密の代わりに書く文字列。
const maskedSecret = "(秘密)"

// NewSecret は、検証する(RL-D3)。
func NewSecret(raw string) (Secret, error) {
	// 使える文字は、どれも、1バイトであるため、バイトの数が、文字の数になる。
	if len(raw) < MinSecretLength || len(raw) > MaxSecretLength {
		return Secret{}, ErrSecretInvalid
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] > 0x7E {
			return Secret{}, ErrSecretInvalid
		}
	}
	return Secret{value: raw}, nil
}

// Reveal は、秘密を、文字列で返す。使うのは、秘密のアダプターの、変換だけである。
func (s Secret) Reveal() string { return s.value }

// Format は、どの書式でも、中身ではなく、決まった文字列を書く(fmt.Formatter の実装)。
func (s Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, maskedSecret) }

// lowerASCII は、英字の大文字(U+0041〜U+005A)だけを、小文字にする。ほかの文字は、変えない。
func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}
