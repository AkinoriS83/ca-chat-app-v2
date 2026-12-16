package domain

// Language は、対応する言語(R-7)。日本語と、英語の2つである。
//
// 中身を公開しない。文字列から作るのは、ParseLanguage だけであり、要求に由来する、照合を通らない値は、この型に入らない(ML-14)。
// 値を入れていない Language(ゼロ値)は、どちらの言語でもない。
type Language struct {
	code string
}

// 対応する言語。
var (
	LanguageJapanese = Language{code: "ja"}
	LanguageEnglish  = Language{code: "en"}
)

// ParseLanguage は、value が、「ja」か「en」と、完全に一致する場合にだけ、言語を返す(ML-D3)。
// 大文字と小文字の違い、地域を付けた値(「ja-JP」など)は、一致しない。一致しない場合の扱いは、呼ぶ側が決める。
func ParseLanguage(value string) (Language, bool) {
	switch value {
	case LanguageJapanese.code:
		return LanguageJapanese, true
	case LanguageEnglish.code:
		return LanguageEnglish, true
	}
	return Language{}, false
}

// String は、「ja」か「en」を返す。値を入れていない場合は、空である。
func (l Language) String() string {
	return l.code
}
