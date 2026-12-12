package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 本文の検証の、拒否の理由(WS-D4)。文面に、本文を含めない(WS-33)。
var (
	ErrBodyInvalidChar = errors.New("domain: 本文が、使えない文字を含む")
	ErrBodyEmpty       = errors.New("domain: 本文が、空である")
	ErrBodyTooLong     = errors.New("domain: 本文が、長さの上限を超える")
)

// MaxBodyLength は、本文の長さの上限。改行を揃えた後の、Unicode の符号位置の数である(WS-D4)。
const MaxBodyLength = 4000

// Body は、検証を通った本文。改行を揃えた形で、前後の空白を含めて、そのまま持つ。
type Body struct {
	text string
}

// NewBody は、改行を揃えて、検証する(WS-D4)。
//
// 複数の理由に当たる本文は、使えない文字、空、長さの順で、最初に当たった理由で拒否する。
// 使えない文字を、最初に確かめるのは、正しくない並びを含む文字列は、符号位置を数えられないためである。
// 空を、長さより先に確かめるのは、上限を超える数の空白だけからなる本文を、「空である」と示すためである。
func NewBody(raw string) (Body, error) {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	if !utf8.ValidString(text) {
		return Body{}, ErrBodyInvalidChar
	}
	blank := true
	count := 0
	for _, r := range text {
		if isForbidden(r) {
			return Body{}, ErrBodyInvalidChar
		}
		if !isBlank(r) {
			blank = false
		}
		count++
	}
	if blank {
		return Body{}, ErrBodyEmpty
	}
	if count > MaxBodyLength {
		return Body{}, ErrBodyTooLong
	}
	return Body{text: text}, nil
}

// RestoreBody は、保管した値から、本文を再現する。検証を、やり直さない。
//
// 保管からの再現に限って使う。規則を改めた後も、保管済みのメッセージを、読めるようにするためである。
func RestoreBody(stored string) Body { return Body{text: stored} }

// String は、本文を、文字列で返す。
func (b Body) String() string { return b.text }

// isForbidden は、使えない文字であるかを返す。
func isForbidden(r rune) bool {
	switch {
	case r == '\n' || r == '\t':
		return false
	case unicode.Is(unicode.Cc, r):
		// 改行とタブを除く、制御文字。
		return true
	case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
		// 表示の向きを変える書式文字。
		return true
	case r == utf8.RuneError:
		// 置き換えの文字(U+FFFD)。正しくない並びが、受け渡しの途中で置き換わったものを含む。
		return true
	default:
		return false
	}
}

// isBlank は、空白(Unicode の White_Space)、または、幅のない文字であるかを返す。
func isBlank(r rune) bool {
	switch r {
	case 0x200B, 0x200C, 0x200D, 0x2060, 0xFEFF:
		return true
	}
	return unicode.Is(unicode.White_Space, r)
}
