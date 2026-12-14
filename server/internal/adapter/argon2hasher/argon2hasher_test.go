package argon2hasher

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

var ctx = context.Background()

func secret(t *testing.T, raw string) domain.Secret {
	t.Helper()
	s, err := domain.NewSecret(raw)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// RL-26: 変換した値は、秘密を含まず、決めた形であり、同じ秘密から、異なる値になる。照合は、正しい秘密だけを通す。
func TestHashAndVerify(t *testing.T) {
	h := New()
	slot, err := h.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer slot.Release()

	const raw = "correct horse battery staple"
	first, err := slot.Hash(secret(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	second, err := slot.Hash(secret(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	// 形: 計算の量を、文字列から読める。ソルトは16バイト(22文字)、値は32バイト(43文字)。
	form := regexp.MustCompile(`^\$argon2id\$v=19\$m=19456,t=2,p=1\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`)
	for _, got := range []string{first.String(), second.String()} {
		if !form.MatchString(got) {
			t.Errorf("保管する形が違う: %q", got)
		}
		if strings.Contains(got, raw) {
			t.Error("変換した値が、秘密を含む")
		}
	}
	if first == second {
		t.Error("同じ秘密から、同じ値になった")
	}

	for _, hash := range []domain.SecretHash{first, second} {
		if ok, err := slot.Verify(raw, hash); err != nil || !ok {
			t.Errorf("正しい秘密が、照合を通らない: %v %v", ok, err)
		}
	}
	for _, wrong := range []string{"", raw + " ", "Correct horse battery staple", strings.Repeat("a", 200)} {
		if ok, err := slot.Verify(wrong, first); err != nil || ok {
			t.Errorf("違う秘密 %q が、照合を通った: %v %v", wrong, ok, err)
		}
	}
	// 128文字の秘密を、そのまま変換できる。
	long := strings.Repeat("x", 128)
	hash, err := slot.Hash(secret(t, long))
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := slot.Verify(long, hash); !ok {
		t.Error("128文字の秘密が、照合を通らない")
	}
	if ok, _ := slot.Verify(long[:127], hash); ok {
		t.Error("127文字までが同じ秘密が、照合を通った")
	}
	// Spend は、結果を返さない。止まらずに、終わる。
	slot.Spend(raw)
}

// 保管した値の、計算の量と、ソルトで、照合する(計算の量を、後で上げても、保管済みの値を、照合できる)。
func TestVerify_UsesStoredParameters(t *testing.T) {
	// 小さい計算の量で作った値(m=8、t=1、p=1。ソルトは、8バイトの 0x01。秘密は "password-for-test")。
	// 値は、このテストの中で、同じライブラリから作る。
	h := New()
	slot, _ := h.Acquire(ctx)
	defer slot.Release()
	stored := encodeForTest(t, "password-for-test", 8, 1, 1)
	if ok, err := slot.Verify("password-for-test", stored); err != nil || !ok {
		t.Errorf("保管した計算の量で、照合できない: %v %v", ok, err)
	}
	if ok, _ := slot.Verify("password-for-tesT", stored); ok {
		t.Error("違う秘密が、照合を通った")
	}
}

// 読めない値は、エラーとする。エラーの文面に、値を含めない。
func TestVerify_Malformed(t *testing.T) {
	h := New()
	slot, _ := h.Acquire(ctx)
	defer slot.Release()
	valid, _ := slot.Hash(secret(t, "correct-secret"))
	parts := strings.Split(valid.String(), "$")
	malformed := []string{
		"",
		"plain-text-secret",
		"$2a$10$abcdefghijklmnopqrstuv", // 別の手段の形
		strings.Replace(valid.String(), "argon2id", "argon2i", 1),
		strings.Replace(valid.String(), "v=19", "v=16", 1),
		strings.Replace(valid.String(), "m=19456", "m=0", 1),
		strings.Replace(valid.String(), "m=19456", "m=99999999", 1), // 際限のない計算を、行わない
		strings.Replace(valid.String(), "t=2", "t=0", 1),
		strings.Replace(valid.String(), "t=2", "t=1000", 1),
		strings.Replace(valid.String(), "p=1", "p=0", 1),
		strings.Join(parts[:5], "$"),                      // 値がない
		strings.Join(parts[:5], "$") + "$",                // 値が、空
		strings.Join(parts[:4], "$") + "$!!!$" + parts[5], // ソルトが、Base64 でない
		valid.String() + "$extra",
	}
	for _, m := range malformed {
		ok, err := slot.Verify("correct-secret", domain.NewSecretHash(m))
		if err == nil || ok {
			t.Errorf("読めない値 %q が、エラーにならない: %v", m, ok)
			continue
		}
		if m != "" && strings.Contains(err.Error(), m) {
			t.Errorf("エラーの文面に、値が含まれている: %v", err)
		}
	}
}

// 枠の数: 同時に得られるのは、Concurrency 個までである。返すと、次が得られる。Release は、何度呼んでもよい。
func TestAcquire_LimitsConcurrency(t *testing.T) {
	h := New()
	slots := make([]interface{ Release() }, 0, Concurrency)
	for i := 0; i < Concurrency; i++ {
		s, err := h.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		slots = append(slots, s)
	}
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := h.Acquire(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("枠が、上限を超えて、得られた: %v", err)
	}

	// 待っている間に、枠が返ると、得られる。
	got := make(chan error, 1)
	go func() {
		s, err := h.Acquire(ctx)
		if err == nil {
			s.Release()
		}
		got <- err
	}()
	slots[0].Release()
	slots[0].Release() // 2度目は、何もしない
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("枠が返ったのに、得られない")
	}
	// 2度の Release が、枠を、2つ返していない。残りは、Concurrency-1 個が、使われたままである。
	s, err := h.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	short2, cancel2 := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel2()
	if _, err := h.Acquire(short2); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Release を、2度呼ぶと、枠が、余分に返る: %v", err)
	}
	s.Release()
	for _, s := range slots[1:] {
		s.Release()
	}
}
