package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"time"
)

// 有効期限(仕様「値」)。
const (
	// ApplicationTTL は、確認のための資格(申し込み)の有効期限(CC-25)。
	ApplicationTTL = time.Hour
	// SessionTTL は、ログイン状態の有効期限。操作によって、延ばさない(RL-D4)。
	SessionTTL = 14 * 24 * time.Hour
	// ResetTTL は、再設定の資格の有効期限。
	ResetTTL = time.Hour
	// ContactChangeTTL は、連絡先の変更の資格の有効期限(CC-D2)。
	ContactChangeTTL = time.Hour
)

// Credential は、資格。ログイン状態を示す資格、確認のための資格、再設定の資格、連絡先の変更の資格は、同じ形である。
//
// サーバーが作る資格は、256ビットの乱数を、URL に使える Base64(詰め物なし、43文字)で表す。
// 保管先には、資格そのものを置かず、変換した値(Digest)だけを置く(ADR-0013「保管する形」)。
// 中身を取り出す操作は、Reveal だけである。ログと、書式の指定に、誤って渡した場合の扱いは、Secret と同じである(RL-26)。
type Credential struct {
	value string
}

// maskedCredential は、資格の代わりに書く文字列。
const maskedCredential = "(資格)"

// NewCredential は、乱数から、資格を作る。
func NewCredential(entropy [32]byte) Credential {
	return Credential{value: base64.RawURLEncoding.EncodeToString(entropy[:])}
}

// PresentedCredential は、端末が示した値を、資格として扱う。形を、確かめない。
// 正しくない値は、変換した値で、何も引けない。
func PresentedCredential(raw string) Credential { return Credential{value: raw} }

// Reveal は、資格を、文字列で返す。渡してよいのは、Cookie と、案内の行き先だけである(RL-26)。
func (c Credential) Reveal() string { return c.value }

// Format は、どの書式でも、中身ではなく、決まった文字列を書く(fmt.Formatter の実装)。
func (c Credential) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, maskedCredential) }

// Digest は、資格を、一方向に変換する(SHA-256、16進の64文字)。
func (c Credential) Digest() CredentialDigest {
	sum := sha256.Sum256([]byte(c.value))
	return CredentialDigest{value: hex.EncodeToString(sum[:])}
}

// CredentialDigest は、変換した資格。保管の出力ポートは、この値だけを受け取る。
type CredentialDigest struct {
	value string
}

// RestoreCredentialDigest は、保管した値から、変換した資格を再現する。保管からの再現に限って使う。
func RestoreCredentialDigest(stored string) CredentialDigest { return CredentialDigest{value: stored} }

// String は、変換した資格を、文字列で返す。
func (d CredentialDigest) String() string { return d.value }

// Application は、登録の申し込み。
type Application struct {
	Contact   Contact
	Digest    CredentialDigest // 確認のための資格を、変換した値
	ExpiresAt time.Time
}

// ValidAt は、t の時点で、有効期限の内であるかを返す。期限の時刻ちょうどは、無効である(CC-25)。
func (a Application) ValidAt(t time.Time) bool { return t.Before(a.ExpiresAt) }

// SecretReset は、秘密の再設定の申し込み。
type SecretReset struct {
	User      UserID
	Digest    CredentialDigest // 再設定の資格を、変換した値
	ExpiresAt time.Time
}

// ValidAt は、t の時点で、有効期限の内であるかを返す。期限の時刻ちょうどは、無効である(SR-05)。
func (r SecretReset) ValidAt(t time.Time) bool { return t.Before(r.ExpiresAt) }

// ContactChange は、確認を待つ、連絡先の変更。
type ContactChange struct {
	User      UserID
	Contact   Contact          // 新しい連絡先
	Digest    CredentialDigest // 変更の資格を、変換した値
	ExpiresAt time.Time
}

// ValidAt は、t の時点で、有効期限の内であるかを返す。期限の時刻ちょうどは、無効である(CC-08)。
func (c ContactChange) ValidAt(t time.Time) bool { return t.Before(c.ExpiresAt) }

// SessionMark は、ログイン状態を見分ける値。128ビットの乱数(16進の小文字、32文字)である。
//
// 資格ではない。値だけでは、操作できない(ADR-0013「ログイン状態を見分ける値」)。
// 配信の登録で、ログイン状態を指す値にも使う。
type SessionMark string

// NewSessionMark は、乱数から、見分ける値を作る。
func NewSessionMark(entropy [16]byte) SessionMark {
	return SessionMark(hex.EncodeToString(entropy[:]))
}

// Session は、ログイン状態。
type Session struct {
	Mark      SessionMark
	User      User
	ExpiresAt time.Time
}

// ValidAt は、t の時点で、有効期限の内であるかを返す。期限の時刻ちょうどは、無効である(RL-17)。
func (s Session) ValidAt(t time.Time) bool { return t.Before(s.ExpiresAt) }
