// Package domain は、ドメイン(利用者、会話、メッセージと、それらが常に満たす規則)を置く。
//
// 通信方式、保管先、時刻の取得、乱数の取得、誰が操作しているかを、知らない(ADR-0003)。
package domain

import (
	"encoding/hex"
	"time"
)

// UserID は、利用者のID。登録の完了で作る、128ビットの乱数(16進の小文字、32文字)である。
//
// 識別名とは、別の値である。識別名を変えても、会話とメッセージは、書き換えずに済む。
// 相手を指定する値(RL-D6)としても使う。推測も、列挙も、できない(RL-24)。
type UserID string

// NewUserID は、乱数から、利用者のIDを作る。
func NewUserID(entropy [16]byte) UserID {
	return UserID(hex.EncodeToString(entropy[:]))
}

// userIDLength は、利用者のIDの文字数。
const userIDLength = 32

// ParseUserID は、raw が、利用者のIDの形(16進の小文字、32文字)である場合にだけ、値を返す。
//
// 使うのは、端末から受け取った起点の読み取りである。要求が指定する相手は、形を調べずに引く(RL-24)。
func ParseUserID(raw string) (UserID, bool) {
	if len(raw) != userIDLength {
		return "", false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", false
		}
	}
	return UserID(raw), true
}

// User は、利用者のプロフィール。連絡先と、秘密を、持たない(PRV-2)。
type User struct {
	ID          UserID
	Handle      Handle
	DisplayName DisplayName
	// UpdatedAt は、プロフィールの、更新の日時。一度も変更していない利用者では、1970-01-01 00:00:00(協定世界時)である(ADR-0029)。
	UpdatedAt time.Time
}

// ProfileChange は、プロフィールのうち、変えた項目。値を、持たない(PF-16)。
type ProfileChange struct {
	Handle      bool
	DisplayName bool
}

// Any は、どちらかの項目を変えたかどうかを返す。
func (c ProfileChange) Any() bool { return c.Handle || c.DisplayName }

// Edit は、識別名と表示名を、handle と displayName に書き換えた利用者と、変えた項目を返す。
//   - 今の値と同じ項目は、変えた項目に含めない。比べるのは、揃えた後の値である(PF-D1)。
//   - どの項目も変えない場合は、u を、そのまま返す。更新の日時は、進めない。
//   - 変える場合は、更新の日時を、at にする。今の値とは、比べない(ADR-0029)。
func (u User) Edit(handle Handle, displayName DisplayName, at time.Time) (User, ProfileChange) {
	change := ProfileChange{Handle: handle != u.Handle, DisplayName: displayName != u.DisplayName}
	if !change.Any() {
		return u, change
	}
	u.Handle, u.DisplayName, u.UpdatedAt = handle, displayName, at
	return u, change
}

// Account は、利用者と、認証に必要な情報。登録の完了と、ログインの照合だけが、扱う。
type Account struct {
	User       User
	Contact    Contact
	SecretHash SecretHash
}

// SecretHash は、変換した秘密。計算の量、ソルト、変換した値を、1つの文字列にまとめたものである(ADR-0012)。
// 中身を読むのは、秘密のアダプターだけである。
type SecretHash struct {
	encoded string
}

// NewSecretHash は、まとめた文字列から、変換した秘密を作る。形を、確かめない。
// 使うのは、秘密のアダプターと、保管のアダプターの、保管からの再現に限る。
func NewSecretHash(encoded string) SecretHash { return SecretHash{encoded: encoded} }

// String は、まとめた文字列を返す。
func (h SecretHash) String() string { return h.encoded }
