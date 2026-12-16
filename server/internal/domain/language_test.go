package domain

import "testing"

// ML-D3: 2つの値の、どちらかと、完全に一致する場合にだけ、言語になる。
func TestParseLanguage(t *testing.T) {
	tests := []struct {
		value  string
		want   Language
		wantOK bool
	}{
		{value: "ja", want: LanguageJapanese, wantOK: true},
		{value: "en", want: LanguageEnglish, wantOK: true},
		{value: ""},
		{value: "fr"},
		{value: "JA"},
		{value: "En"},
		{value: "ja-JP"},
		{value: "en-US"},
		{value: " ja"},
		{value: "ja\n"},
	}
	for _, tt := range tests {
		got, ok := ParseLanguage(tt.value)
		if ok != tt.wantOK || got != tt.want {
			t.Errorf("ParseLanguage(%q) = %v, %v; want %v, %v", tt.value, got, ok, tt.want, tt.wantOK)
		}
	}
	if LanguageJapanese.String() != "ja" || LanguageEnglish.String() != "en" || (Language{}).String() != "" {
		t.Error("String が、返す値が違う")
	}
}
