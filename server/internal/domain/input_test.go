package domain

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// RL-05、RL-06: 連絡先の、揃え方と、検証の境界。
func TestNewContact(t *testing.T) {
	// 254文字: 「@」の前が 242文字、後ろが 11文字。
	long := strings.Repeat("a", 242) + "@example.com"
	if len(long) != 254 {
		t.Fatalf("テストの値の長さが違う: %d", len(long))
	}
	accepted := map[string]string{
		"a@b.c":                 "a@b.c",
		"Alice@Example.COM":     "alice@example.com",
		"a.b+tag@sub.ex.org":    "a.b+tag@sub.ex.org",
		"!#$%&'*/=?^_`{|}~@x.y": "!#$%&'*/=?^_`{|}~@x.y",
		long:                    long,
	}
	for raw, want := range accepted {
		got, err := NewContact(raw)
		if err != nil || got.String() != want {
			t.Errorf("%q: got %q, %v", raw, got.String(), err)
		}
	}
	rejected := []string{
		"",
		"a" + long,       // 255文字
		"a@@example.com", // 「@」が2つ
		"a@b@example.com",
		"abc.example.com", // 「@」がない
		"@example.com",    // 「@」の前が、空
		"a@example",       // 「.」を含まない
		"a@.example.com",  // 「.」で始まる
		"a@example.com.",  // 「.」で終わる
		"a b@example.com", // U+0020
		"a\n@example.com",
		"a\x7f@example.com", // U+007F
		"あ@example.com",     // U+007F 以降
		"a@exämple.com",     // U+007F 以降
		"a,b@example.com",   // 宛先の並びと区切りに使われる記号
		"a;b@example.com",
		"<a@example.com>",
		`"a"@example.com`,
		"a(b)@example.com",
		"a:b@example.com",
		"a[b]@example.com",
		`a\b@example.com`,
		"a@example.com\xff", // 正しくない並び
	}
	for _, raw := range rejected {
		if got, err := NewContact(raw); err != ErrContactInvalid {
			t.Errorf("%q が、受け付けられた: %q, %v", raw, got.String(), err)
		}
	}
	// 小文字にするのは、英字の大文字(U+0041〜U+005A)だけである。
	if RestoreContact("Stored@Example.com").String() != "Stored@Example.com" {
		t.Error("保管からの再現が、値を変えた")
	}
}

// RL-05、RL-06: 識別名。
func TestNewHandle(t *testing.T) {
	accepted := map[string]string{
		"abc":                   "abc", // 3文字
		strings.Repeat("a", 20): strings.Repeat("a", 20),
		"Alice_01":              "alice_01",
		"___":                   "___",
		"0123456789":            "0123456789",
	}
	for raw, want := range accepted {
		got, err := NewHandle(raw)
		if err != nil || got.String() != want {
			t.Errorf("%q: got %q, %v", raw, got.String(), err)
		}
	}
	for _, raw := range []string{"", "ab", strings.Repeat("a", 21), "a-b", "a b", "ab.", "あいう", "abc\n", "ａｂｃ", "abc\xff"} {
		if got, err := NewHandle(raw); err != ErrHandleInvalid {
			t.Errorf("%q が、受け付けられた: %q, %v", raw, got.String(), err)
		}
	}
}

// RL-05、RL-06: 表示名。前後の空白を除いた後で、数える。
func TestNewDisplayName(t *testing.T) {
	const fullWidthSpace = "\u3000"
	accepted := map[string]string{
		"あ":                                  "あ", // 1文字
		strings.Repeat("あ", 30):              strings.Repeat("あ", 30),
		"  アリス" + fullWidthSpace:             "アリス",
		" " + strings.Repeat("a", 30) + "\n": strings.Repeat("a", 30), // 除いた後で、30文字
		"山田 太郎":                              "山田 太郎",
		"<b>太郎</b>":                          "<b>太郎</b>",
		"👨\u200d👩\u200d👧":                    "👨\u200d👩\u200d👧", // 幅のない接合子(U+200D)を含む、絵文字の合成
	}
	for raw, want := range accepted {
		got, err := NewDisplayName(raw)
		if err != nil || got.String() != want {
			t.Errorf("%q: got %q, %v", raw, got.String(), err)
		}
	}
	rejected := []string{
		"",
		strings.Repeat("あ", 31),
		fullWidthSpace + fullWidthSpace, // 全角の空白だけ
		" \t ",
		"\u200b",        // 幅のない文字だけ
		" \u200b\u200d", // 空白と、幅のない文字だけ
		"a\nb",          // 改行
		"a\tb",          // タブ
		"a\x00b",        // 制御文字
		"a\u202eb",      // 表示の向きを変える書式文字
		"a\ufffdb",      // 置き換えの文字
		"a\xffb",        // 正しくない並び
	}
	for _, raw := range rejected {
		if got, err := NewDisplayName(raw); err != ErrDisplayNameInvalid {
			t.Errorf("%q が、受け付けられた: %q, %v", raw, got.String(), err)
		}
	}
}

// RL-05: 秘密。揃えない。
func TestNewSecret(t *testing.T) {
	for _, raw := range []string{strings.Repeat("a", 10), strings.Repeat("a", 128), " ~ leading and trailing ~ ", "Aa1!Aa1!Aa"} {
		got, err := NewSecret(raw)
		if err != nil || got.Reveal() != raw {
			t.Errorf("%q: got %q, %v", raw, got.Reveal(), err)
		}
	}
	for _, raw := range []string{"", strings.Repeat("a", 9), strings.Repeat("a", 129), "パスワードは日本語です", "aaaaaaaaa\n", "aaaaaaaaa\x7f", "aaaaaaaaaé"} {
		if _, err := NewSecret(raw); err != ErrSecretInvalid {
			t.Errorf("%q が、受け付けられた: %v", raw, err)
		}
	}
}

// RL-26: 秘密を、書式の指定と、ログに、誤って渡しても、中身が現れない。
func TestSecret_FormattingHidesValue(t *testing.T) {
	const raw = "my-password-1"
	secret, err := NewSecret(raw)
	if err != nil {
		t.Fatal(err)
	}
	wantHidden(t, raw, secret)
}

// wantHidden は、value を、書式の指定と、ログに渡しても、中身(raw)が現れないことを確かめる。
func wantHidden(t *testing.T, raw string, value any) {
	t.Helper()
	outputs := map[string]string{}
	for _, format := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		outputs[format] = fmt.Sprintf(format, value)
	}
	var text, json bytes.Buffer
	slog.New(slog.NewTextHandler(&text, nil)).Info("x", "value", value)
	slog.New(slog.NewJSONHandler(&json, nil)).Info("x", "value", value)
	outputs["slog(TextHandler)"] = text.String()
	outputs["slog(JSONHandler)"] = json.String()

	for name, got := range outputs {
		if strings.Contains(got, raw) || strings.Contains(got, fmt.Sprintf("%x", raw)) {
			t.Errorf("%s で、中身が現れた: %s", name, got)
		}
	}
}
