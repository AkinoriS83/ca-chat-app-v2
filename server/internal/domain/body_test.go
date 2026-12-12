package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNewBody(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string // 受け付ける場合の、保管する形
		wantErr error
	}{
		{name: "1文字", raw: "a", want: "a"},
		{name: "4,000文字", raw: strings.Repeat("あ", 4000), want: strings.Repeat("あ", 4000)},
		{name: "4,001文字", raw: strings.Repeat("あ", 4001), wantErr: ErrBodyTooLong},
		{name: "符号位置で数える(絵文字は、1文字)", raw: strings.Repeat("😀", 4000), want: strings.Repeat("😀", 4000)},
		{
			name: "CRLF を揃えて、4,000文字",
			raw:  strings.Repeat("a\r\n", 2000),
			want: strings.Repeat("a\n", 2000),
		},
		{name: "CRLF を揃えて、4,001文字", raw: strings.Repeat("a\r\n", 2000) + "a", wantErr: ErrBodyTooLong},
		{name: "単独の CR を、LF に揃える", raw: "a\rb\r\nc\nd", want: "a\nb\nc\nd"},
		{name: "前後の空白を、そのまま保つ", raw: "  a\n ", want: "  a\n "},
		{name: "タブと改行は、使える", raw: "a\tb\nc", want: "a\tb\nc"},
		{name: "長さが0", raw: "", wantErr: ErrBodyEmpty},
		{name: "半角の空白だけ", raw: "   ", wantErr: ErrBodyEmpty},
		{name: "改行だけ", raw: "\n\r\n\r", wantErr: ErrBodyEmpty},
		{name: "全角の空白だけ(U+3000)", raw: "\u3000\u3000", wantErr: ErrBodyEmpty},
		{name: "改行しない空白だけ(U+00A0)", raw: "\u00A0", wantErr: ErrBodyEmpty},
		{name: "行の区切りだけ(U+2028)", raw: "\u2028", wantErr: ErrBodyEmpty},
		{name: "段落の区切りだけ(U+2029)", raw: "\u2029", wantErr: ErrBodyEmpty},
		{name: "White_Space の、そのほかの文字だけ", raw: "\u1680\u2000\u200A\u202F\u205F", wantErr: ErrBodyEmpty},
		{name: "幅のない文字だけ", raw: "\u200B\u200C\u200D\u2060\uFEFF", wantErr: ErrBodyEmpty},
		{name: "空白と、幅のない文字と、改行だけ", raw: " \u200B\n\u3000\t", wantErr: ErrBodyEmpty},
		{name: "上限を超える数の空白だけは、空として拒否する", raw: strings.Repeat(" ", 4001), wantErr: ErrBodyEmpty},
		{name: "本文の途中の U+200D(絵文字の合成)", raw: "👨\u200D👩\u200D👧", want: "👨\u200D👩\u200D👧"},
		{name: "制御文字(NUL)", raw: "a\x00b", wantErr: ErrBodyInvalidChar},
		{name: "制御文字(ESC)", raw: "a\x1bb", wantErr: ErrBodyInvalidChar},
		{name: "制御文字(垂直タブ)", raw: "a\vb", wantErr: ErrBodyInvalidChar},
		{name: "制御文字(DEL)", raw: "a\x7fb", wantErr: ErrBodyInvalidChar},
		{name: "制御文字(C1、U+0085)", raw: "a\u0085b", wantErr: ErrBodyInvalidChar},
		{name: "向きを変える書式文字(U+202A)", raw: "a\u202Ab", wantErr: ErrBodyInvalidChar},
		{name: "向きを変える書式文字(U+202E)", raw: "a\u202Eb", wantErr: ErrBodyInvalidChar},
		{name: "向きを変える書式文字(U+2066)", raw: "a\u2066b", wantErr: ErrBodyInvalidChar},
		{name: "向きを変える書式文字(U+2069)", raw: "a\u2069b", wantErr: ErrBodyInvalidChar},
		{name: "範囲の隣の U+202F(幅の狭い空白)は、使える", raw: "a\u202Fb", want: "a\u202Fb"},
		{name: "置き換えの文字(U+FFFD)", raw: "a\uFFFDb", wantErr: ErrBodyInvalidChar},
		{name: "UTF-8 として正しくない並び", raw: "a\xffb", wantErr: ErrBodyInvalidChar},
		{name: "UTF-8 として正しくない並び(途中で切れた文字)", raw: "a\xe3\x81", wantErr: ErrBodyInvalidChar},
		{name: "使えない文字は、空より先に確かめる", raw: " \x00 ", wantErr: ErrBodyInvalidChar},
		{name: "使えない文字は、長さより先に確かめる", raw: strings.Repeat("a", 4001) + "\x00", wantErr: ErrBodyInvalidChar},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewBody(tt.raw)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("エラーが違う: got %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && got.String() != tt.want {
				t.Errorf("保管する形が違う: 長さ got %d, want %d", len(got.String()), len(tt.want))
			}
		})
	}
}

// 拒否の理由の文面に、本文を含めない(WS-33)。
func TestNewBody_ErrorDoesNotContainBody(t *testing.T) {
	const secret = "秘密の本文"
	_, err := NewBody(secret + "\x00")
	if err == nil {
		t.Fatal("拒否されなかった")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("エラーの文面に、本文が含まれている: %v", err)
	}
}

func TestRestoreBody_DoesNotValidate(t *testing.T) {
	// 規則を改めた後も、保管済みのメッセージを、読めるようにする。
	if got := RestoreBody("a\x00b").String(); got != "a\x00b" {
		t.Errorf("保管した値が、そのまま再現されていない: %q", got)
	}
}
