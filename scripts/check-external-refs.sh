#!/bin/sh
# 配布物が、外部のオリジンを指していないことを確かめる(WS-28)。
#
#   使い方: check-external-refs.sh <配布物の置き場所>
#
# - HTML と CSS: 読み込みに当たる参照(src、href、url()、@import)が、外部を指していないこと。
# - JavaScript: http://、https://、// で始まる文字列を、すべて挙げ、下の「許す一覧」と比べる。
#   一覧にないものがあれば、失敗とする。
#
# 許す一覧には、読み込みに使われない文字列だけを挙げる。依存物の版を上げて、一覧にない文字列が現れた場合は、
# 配布物を確かめ、読み込みに使われないものであれば、理由を添えて、一覧に加える。

set -eu

dist="${1:?配布物の置き場所を、指定してください}"
if [ ! -d "$dist" ]; then
  echo "配布物の置き場所が、ない: $dist" >&2
  exit 1
fi

# 許す一覧(2026-12-11 に、配布物を確かめた)。1行に、1つ。行の全体が一致するか、「*」の前までが一致すれば、許す。
allowed() {
  cat <<'LIST'
http://www.w3.org/1999/xhtml
http://www.w3.org/1999/xlink
https://svelte.dev/e/*
LIST
}
# - http://www.w3.org/...: 要素と属性の、名前空間を表す文字列(Svelte の実行時の部分)。取得には、使われない。
# - https://svelte.dev/e/...: Svelte の実行時の部分が、エラーの文面に添える、説明のページの場所。取得には、使われない。

is_allowed() {
  ref="$1"
  allowed | while IFS= read -r pattern; do
    case "$pattern" in
      *'*') prefix="${pattern%\*}"; case "$ref" in "$prefix"*) echo yes; break ;; esac ;;
      *) if [ "$ref" = "$pattern" ]; then echo yes; break; fi ;;
    esac
  done
}

status=0
found="$(mktemp)"
trap 'rm -f "$found"' EXIT

report() {
  # $1: 種類、$2: ファイル、$3: 参照
  echo "外部を指す参照($1): $3  [$2]" >&2
  status=1
}

# --- HTML: src と href
find "$dist" -type f -name '*.html' | while IFS= read -r file; do
  grep -oiE "(src|href)[[:space:]]*=[[:space:]]*[\"']?[^\"' >]+" "$file" 2>/dev/null \
    | sed -E "s/^[^=]*=[[:space:]]*[\"']?//" \
    | grep -iE '^(https?:)?//' \
    | while IFS= read -r ref; do printf 'HTML\t%s\t%s\n' "$file" "$ref"; done || true
done >>"$found"

# --- CSS(HTML の中の、style の記述を含む): url() と @import
find "$dist" -type f \( -name '*.css' -o -name '*.html' \) | while IFS= read -r file; do
  {
    grep -oiE "url\\([[:space:]]*[\"']?[^\"')]+" "$file" 2>/dev/null \
      | sed -E "s/^url\\([[:space:]]*[\"']?//I" || true
    grep -oiE "@import[[:space:]]+[\"'][^\"']+" "$file" 2>/dev/null \
      | sed -E "s/^@import[[:space:]]+[\"']//I" || true
  } \
    | grep -iE '^(https?:)?//' \
    | while IFS= read -r ref; do printf 'CSS\t%s\t%s\n' "$file" "$ref"; done || true
done >>"$found"

# --- JavaScript: http://、https:// で始まる文字列と、引用符の直後の //
find "$dist" -type f \( -name '*.js' -o -name '*.mjs' \) | while IFS= read -r file; do
  {
    grep -oiE "https?://[A-Za-z0-9._~:/?#@!&*+,;=%-]*" "$file" 2>/dev/null || true
    grep -oE "[\"'\`]//[A-Za-z0-9][A-Za-z0-9._~:/?#@!&*+,;=%-]*" "$file" 2>/dev/null | sed -E 's/^.//' || true
  } | sort -u | while IFS= read -r ref; do
    if [ -z "$(is_allowed "$ref")" ]; then printf 'JavaScript\t%s\t%s\n' "$file" "$ref"; fi
  done
done >>"$found"

if [ -s "$found" ]; then
  while IFS="$(printf '\t')" read -r kind file ref; do
    report "$kind" "$file" "$ref"
  done <"$found"
fi

files="$(find "$dist" -type f | wc -l | tr -d ' ')"
if [ "$status" -ne 0 ]; then
  echo "失敗: 配布物に、外部のオリジンを指す参照がある" >&2
  exit 1
fi
echo "OK: 配布物(${files} ファイル)に、外部のオリジンを指す参照は、ない"
