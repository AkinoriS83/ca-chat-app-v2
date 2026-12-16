// Package fileguidance は、アダプター(出力側)として、連絡先への案内を、サーバーの手元のファイルに書き出す(ADR-0014)。
//
// ローカルの開発環境と、テストのための実装である。外部へ、何も送らない(RL-34)。メールとしては、送らない。
// 書き出したファイルは、宛先の受信箱の代わりであり、システムは、消さない。
// 案内の内容(資格と、連絡先を含む)を、ログと、エラーの文面に、書かない(RL-26、RL-D7)。
package fileguidance

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// Sender は、outport.GuidanceSender の実装。
type Sender struct {
	dir       string // 案内を書き出す場所
	publicURL string // 行き先に含める、アプリの場所。末尾の「/」を除いたもの

	mu   sync.Mutex
	last time.Time // 最後に、ファイルの名前に使った時刻
}

var _ outport.GuidanceSender = (*Sender)(nil)

// New は、Sender を作る。
//
// publicURL は、起動時の指定で受け取る。要求が宛てた名前(Host)からは、作らない(ADR-0014)。
func New(dir, publicURL string) *Sender {
	return &Sender{dir: dir, publicURL: strings.TrimRight(publicURL, "/")}
}

// expiryLayout は、有効期限を示す形。協定世界時で示す(宛先の、時刻の基準が、分からないため)。
const expiryLayout = "2006-01-02 15:04"

// SendRegistration は、登録を続けるための案内を書き出す。
//
// 行き先は、<アプリの場所>/#register=<資格> とする。資格を、場所の断片(「#」より後)に置くため、
// ブラウザは、サーバーへの要求に、資格を含めない。
func (s *Sender) SendRegistration(_ context.Context, to domain.Contact, credential domain.Credential, expiresAt time.Time) error {
	return s.send(to, kindRegistration, registrationValues{
		Link:      s.publicURL + "/#register=" + credential.Reveal(),
		ExpiresAt: expiresAt.UTC().Format(expiryLayout),
	})
}

// SendAlreadyRegistered は、登録済みであることを伝える案内を書き出す。行き先と、資格を、含めない(RL-03)。
func (s *Sender) SendAlreadyRegistered(_ context.Context, to domain.Contact) error {
	return s.send(to, kindAlreadyRegistered, alreadyRegisteredValues{})
}

// send は、案内を組み立てて、書き出す。
func (s *Sender) send(to domain.Contact, kind string, values any) error {
	tmpl, err := templateFor(kind)
	if err != nil {
		return fmt.Errorf("fileguidance: %w", err)
	}
	subject, body, err := compose(tmpl, values)
	if err != nil {
		return fmt.Errorf("fileguidance: 案内を、組み立てられなかった(kind=%s): %w", kind, err)
	}
	return s.write(to.String(), subject, body)
}

// nameLayout は、ファイルの名前に使う、書いた時刻の形。名前の順が、書いた順になる。
const nameLayout = "20060102T150405.000000000Z"

// stamp は、ファイルの名前に使う時刻を返す。前に返した時刻より、必ず、後にする。
// 端末の時計が、後戻りした場合にも、名前の順が、書いた順になるようにするためである。
func (s *Sender) stamp() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if !now.After(s.last) {
		now = s.last.Add(time.Nanosecond)
	}
	s.last = now
	return now
}

// write は、1通を、1つのファイルに書く。宛先、件名、本文だけを受け取り、案内の種類を知らない。
//
// ファイルの名前は、書いた時刻と、乱数から作り、宛先を含めない。名前に使う時刻は、置き場所の中での並びのためのものであり、
// 判定には、使わない。エラーの文面に、案内の内容を含めない。
func (s *Sender) write(to, subject, body string) error {
	content := "宛先: " + to + "\n" + "件名: " + subject + "\n" + "\n" + body
	suffix := make([]byte, 8)
	_, _ = rand.Read(suffix)
	name := s.stamp().Format(nameLayout) + "-" + hex.EncodeToString(suffix) + ".txt"
	// 既にあるファイルを、書き換えない。読めるのは、所有者だけとする。
	f, err := os.OpenFile(filepath.Join(s.dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("fileguidance: 案内のファイルを、作れなかった: %w", err)
	}
	_, werr := f.WriteString(content)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		return fmt.Errorf("fileguidance: 案内を、書き出せなかった: %w", err)
	}
	return nil
}
