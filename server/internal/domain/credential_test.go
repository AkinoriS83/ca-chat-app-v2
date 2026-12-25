package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestCredential(t *testing.T) {
	var entropy [32]byte
	for i := range entropy {
		entropy[i] = byte(i * 7)
	}
	c := NewCredential(entropy)
	// 256ビットの乱数を、URL に使える Base64(詰め物なし)で表すと、43文字になる。
	if len(c.Reveal()) != 43 {
		t.Errorf("資格の長さが違う: %d", len(c.Reveal()))
	}
	const urlSafe = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	for _, r := range c.Reveal() {
		if !strings.ContainsRune(urlSafe, r) {
			t.Errorf("資格に、URL に使えない文字がある: %q", r)
		}
	}
	// 変換は、SHA-256(16進の64文字)である。端末が示した、同じ値からは、同じ値になる。
	sum := sha256.Sum256([]byte(c.Reveal()))
	if got := c.Digest().String(); got != hex.EncodeToString(sum[:]) || len(got) != 64 {
		t.Errorf("変換した値が違う: %q", got)
	}
	if PresentedCredential(c.Reveal()).Digest() != c.Digest() {
		t.Error("示された資格の変換が、一致しない")
	}
	if PresentedCredential("other").Digest() == c.Digest() {
		t.Error("別の値の変換が、一致した")
	}
	if RestoreCredentialDigest(c.Digest().String()) != c.Digest() {
		t.Error("保管からの再現が、一致しない")
	}
}

// RL-26: 資格を、書式の指定と、ログに、誤って渡しても、中身が現れない。
func TestCredential_FormattingHidesValue(t *testing.T) {
	const raw = "my-credential-1"
	wantHidden(t, raw, PresentedCredential(raw))
}

func TestIDs(t *testing.T) {
	var entropy [16]byte
	entropy[0], entropy[15] = 0xAB, 0x01
	if got := NewUserID(entropy); got != "ab000000000000000000000000000001" {
		t.Errorf("利用者のIDの形が違う: %q", got)
	}
	if got := NewSessionMark(entropy); got != "ab000000000000000000000000000001" {
		t.Errorf("見分ける値の形が違う: %q", got)
	}
}

// RL-17、SR-05、CC-08、CC-25: 有効期限の境界。期限の時刻ちょうどは、無効である。
func TestValidAt(t *testing.T) {
	issued := time.Date(2026, 12, 14, 4, 5, 6, 0, time.UTC)

	app := Application{ExpiresAt: issued.Add(ApplicationTTL)}
	if !app.ValidAt(issued) || !app.ValidAt(issued.Add(time.Hour-time.Nanosecond)) {
		t.Error("申し込みが、1時間の直前に、無効である")
	}
	if app.ValidAt(issued.Add(time.Hour)) || app.ValidAt(issued.Add(2*time.Hour)) {
		t.Error("申し込みが、1時間が経った時点で、有効である")
	}

	session := Session{ExpiresAt: issued.Add(SessionTTL)}
	if !session.ValidAt(issued.Add(14*24*time.Hour - time.Nanosecond)) {
		t.Error("ログイン状態が、14日の直前に、無効である")
	}
	if session.ValidAt(issued.Add(14 * 24 * time.Hour)) {
		t.Error("ログイン状態が、14日が経った時点で、有効である")
	}

	reset := SecretReset{ExpiresAt: issued.Add(ResetTTL)}
	if !reset.ValidAt(issued) || !reset.ValidAt(issued.Add(time.Hour-time.Nanosecond)) {
		t.Error("再設定の資格が、1時間の直前に、無効である")
	}
	if reset.ValidAt(issued.Add(time.Hour)) || reset.ValidAt(issued.Add(2*time.Hour)) {
		t.Error("再設定の資格が、1時間が経った時点で、有効である")
	}

	change := ContactChange{ExpiresAt: issued.Add(ContactChangeTTL)}
	if !change.ValidAt(issued) || !change.ValidAt(issued.Add(time.Hour-time.Nanosecond)) {
		t.Error("連絡先の変更の資格が、1時間の直前に、無効である")
	}
	if change.ValidAt(issued.Add(time.Hour)) || change.ValidAt(issued.Add(2*time.Hour)) {
		t.Error("連絡先の変更の資格が、1時間が経った時点で、有効である")
	}
}

// 上限の値(仕様「値」)。
func TestRateLimits(t *testing.T) {
	want := map[RateLimit][2]any{
		LimitRegistrationRequestPerContact:  {5, 24 * time.Hour},
		LimitRegistrationRequestPerSource:   {20, time.Hour},
		LimitRegistrationCompletePerSource:  {30, time.Hour},
		LimitLoginFailurePerContact:         {10, 15 * time.Minute},
		LimitLoginFailurePerSource:          {30, 15 * time.Minute},
		LimitPartnerLookupPerUser:           {30, time.Hour},
		LimitSendPerUser:                    {60, time.Minute},
		LimitSecretResetRequestPerContact:   {5, 24 * time.Hour},
		LimitSecretResetRequestPerSource:    {20, time.Hour},
		LimitSecretChangeFailurePerUser:     {10, 15 * time.Minute},
		LimitContactChangeRequestPerUser:    {5, time.Hour},
		LimitContactChangeRequestPerContact: {5, 24 * time.Hour},
		LimitProfileEditPerUser:             {10, time.Hour},
	}
	if len(want) != 13 {
		t.Fatal("上限の名前が、重なっている")
	}
	for limit, w := range want {
		if limit.Max != w[0] || limit.Window != w[1] || limit.Name == "" {
			t.Errorf("上限の値が違う: %+v", limit)
		}
	}
}
