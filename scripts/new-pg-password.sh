#!/bin/sh
# ローカルの開発環境の、PostgreSQL のパスワードのファイルを作る(ADR-0011「開発環境」)。
#
#   使い方: new-pg-password.sh <場所>
#
# - <場所> は、リポジトリの外の、ファイルの場所である。場所は、環境ファイル(.env)の CHAT_PG_PASSWORD_FILE に書く(.env.sample)。
# - パスワードは、乱数から作る。画面には、示さない。
# - 置くディレクトリは、なければ、利用者だけが入れる許可(700)で作る。既にある場合は、許可を、変えない。
#   端末の、ほかの利用者から守るのは、このディレクトリの許可である。
# - ファイルは、ほかの利用者も読める許可(644)にする。コンテナの中の利用者は、端末の利用者と異なり、
#   Compose の secrets は、端末のファイルの許可を、そのまま見せるためである。
# - 既にある場合は、書き換えずに、失敗する。パスワードが効くのは、PostgreSQL の保管データを、初めて作るときだけであり、
#   後から替えると、既にある保管データに、接続できなくなるためである(替える手順は、README)。

set -eu

target="${1:?パスワードのファイルの場所を、指定してください(例: $HOME/.config/ca-chat-app-v2/pg-password)}"

if [ -e "$target" ]; then
  echo "既に、ある: $target(書き換えない。替える手順は、README にある)" >&2
  exit 1
fi

dir="$(dirname "$target")"
if [ ! -d "$dir" ]; then
  (umask 077 && mkdir -p "$dir")
fi

# 乱数 32 バイトを、16進の 64 文字にする。接続の指定で、特別な意味を持つ文字を、含まない。
umask 022
od -An -N32 -tx1 /dev/urandom | tr -d ' \n' > "$target"
echo >> "$target"
chmod 644 "$target"

if [ "$(wc -c < "$target")" -ne 65 ]; then
  rm -f "$target"
  echo "パスワードを、作れなかった" >&2
  exit 1
fi
echo "作った: $target"
