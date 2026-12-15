package argon2hasher

import (
	"encoding/base64"
	"fmt"
	"testing"

	"golang.org/x/crypto/argon2"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

// encodeForTest は、今の計算の量とは違う量で、保管する形の値を作る。
func encodeForTest(t *testing.T, secret string, memoryKiB, iterations uint32, parallelism uint8) domain.SecretHash {
	t.Helper()
	salt := []byte{1, 1, 1, 1, 1, 1, 1, 1}
	key := argon2.IDKey([]byte(secret), salt, iterations, memoryKiB, parallelism, 16)
	return domain.NewSecretHash(fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", memoryKiB, iterations, parallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)))
}
