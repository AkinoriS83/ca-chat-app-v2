// Package argon2hasher は、アダプター(出力側)として、秘密を、Argon2id で変換し、照合する(ADR-0012)。
//
// golang.org/x/crypto を import できるのは、このパッケージだけである。
// 秘密と、変換した値を、エラーの文面と、ログに含めない(RL-26)。
package argon2hasher

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// 計算の量。OWASP の Password Storage Cheat Sheet が、最小として、最初に挙げる構成である(ADR-0012「計算の量」)。
const (
	memoryKiB   = 19456 // 19 MiB
	iterations  = 2
	parallelism = 1
	saltLength  = 16
	keyLength   = 32
)

// Concurrency は、同時に行う計算の数。計算に使うメモリを、約 76 MiB に限る値である。
const Concurrency = 4

// 保管した値から読む、計算の量の上限。保管データが、書き換えられていた場合に、際限のない計算を行わないためである。
const (
	maxMemoryKiB  = 1 << 20 // 1 GiB
	maxIterations = 16
)

// Hasher は、outport.SecretHasher の実装。
type Hasher struct {
	slots chan struct{} // 数を限った待ち行列。入っている数が、行っている計算の数である
}

var _ outport.SecretHasher = (*Hasher)(nil)

// New は、Hasher を作る。
func New() *Hasher {
	return &Hasher{slots: make(chan struct{}, Concurrency)}
}

// Acquire は、計算の枠を、1つ得る。空きがなければ、空くか、ctx が終わるまで待つ。
func (h *Hasher) Acquire(ctx context.Context) (outport.HashSlot, error) {
	select {
	case h.slots <- struct{}{}:
		return &slot{hasher: h}, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("argon2hasher: 計算の枠を、得られなかった: %w", ctx.Err())
	}
}

// slot は、計算の枠(outport.HashSlot の実装)。
type slot struct {
	hasher   *Hasher
	released sync.Once
}

var _ outport.HashSlot = (*slot)(nil)

// Release は、枠を返す。何度呼んでもよい。
func (s *slot) Release() {
	s.released.Do(func() { <-s.hasher.slots })
}

// Hash は、秘密を変換する。呼ぶたびに、新しいソルトを作る。
//
// 保管する形は、$argon2id$v=19$m=19456,t=2,p=1$<ソルト>$<値>(ソルトと値は、詰め物なしの Base64)である。
// 計算の量を、後で上げても、保管済みの値を、照合できる。
func (s *slot) Hash(secret domain.Secret) (domain.SecretHash, error) {
	salt := make([]byte, saltLength)
	// crypto/rand の Read は、失敗を返さない(取得できない場合は、プロセスを止める)。
	_, _ = rand.Read(salt)
	key := argon2.IDKey([]byte(secret.Reveal()), salt, iterations, memoryKiB, parallelism, keyLength)
	encoded := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memoryKiB, iterations, parallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
	return domain.NewSecretHash(encoded), nil
}

// Verify は、保管した値の、計算の量と、ソルトで変換し、保管した値と比べる。
// 比べる処理は、一致する位置によって、かかる時間が変わらない。読めない値は、エラーとする。
func (s *slot) Verify(secret string, hash domain.SecretHash) (bool, error) {
	p, err := parse(hash.String())
	if err != nil {
		return false, err
	}
	key := argon2.IDKey([]byte(secret), p.salt, p.iterations, p.memoryKiB, p.parallelism, uint32(len(p.key)))
	return subtle.ConstantTimeCompare(key, p.key) == 1, nil
}

// spendSalt は、Spend が使う、決まったソルト。結果は、捨てるため、推測できる値でよい。
var spendSalt = make([]byte, saltLength)

// Spend は、今の計算の量で、1回の計算を行い、結果を捨てる。
func (s *slot) Spend(secret string) {
	_ = argon2.IDKey([]byte(secret), spendSalt, iterations, memoryKiB, parallelism, keyLength)
}

// errMalformed は、保管した値を、読めなかった。文面に、値を含めない。
var errMalformed = errors.New("argon2hasher: 保管した値の形が、正しくない")

type params struct {
	memoryKiB, iterations uint32
	parallelism           uint8
	salt, key             []byte
}

// parse は、保管した文字列から、計算の量、ソルト、変換した値を読む。
func parse(encoded string) (params, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return params{}, errMalformed
	}
	var version int
	if n, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || n != 1 || version != argon2.Version {
		return params{}, errMalformed
	}
	var p params
	if n, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memoryKiB, &p.iterations, &p.parallelism); err != nil || n != 3 {
		return params{}, errMalformed
	}
	if p.memoryKiB == 0 || p.memoryKiB > maxMemoryKiB || p.iterations == 0 || p.iterations > maxIterations || p.parallelism == 0 {
		return params{}, errMalformed
	}
	var err error
	if p.salt, err = base64.RawStdEncoding.DecodeString(parts[4]); err != nil || len(p.salt) == 0 {
		return params{}, errMalformed
	}
	if p.key, err = base64.RawStdEncoding.DecodeString(parts[5]); err != nil || len(p.key) == 0 {
		return params{}, errMalformed
	}
	return p, nil
}
