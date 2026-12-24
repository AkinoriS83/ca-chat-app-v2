package sqlstore

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// 秘密の再設定の資格と、秘密の置き換えの、出力ポートの約束を確かめる。保管先の用意は、targets_test.go にある。

var (
	secretAlice = account("id-alice", "alice@example.com", "alice_01", "アリス")
	secretBob   = account("id-bob", "bob@example.com", "bob_02", "ボブ")
	newHash     = domain.NewSecretHash("$argon2id$v=19$m=19456,t=2,p=1$bmV3$bmV3")
)

// resetFor は、a の、再設定の資格 credential を作る。
func resetFor(a domain.Account, credential string) domain.SecretReset {
	return domain.SecretReset{User: a.User.ID, Digest: digest(credential), ExpiresAt: t0.Add(domain.ResetTTL)}
}

func mustReplaceReset(t *testing.T, s *Store, reset domain.SecretReset) {
	t.Helper()
	if err := s.Resets().Replace(ctx, reset); err != nil {
		t.Fatal(err)
	}
}

// logIn は、a のログイン状態を保管する。見分ける値は、「mark-」に、資格を続けた値である。
func logIn(t *testing.T, s *Store, a domain.Account, credentials ...string) {
	t.Helper()
	for _, credential := range credentials {
		session := domain.Session{Mark: domain.SessionMark("mark-" + credential), User: a.User, ExpiresAt: t0.Add(domain.SessionTTL)}
		if err := s.Sessions().Create(ctx, digest(credential), session); err != nil {
			t.Fatal(err)
		}
	}
}

// prepareSecrets は、alice に、ログイン状態を2つ(ca1、ca2)と、再設定の資格(reset-a)を、bob に、同じく、cb1 と reset-b を持たせる。
func prepareSecrets(t *testing.T, s *Store) {
	t.Helper()
	register(t, s, secretAlice)
	register(t, s, secretBob)
	logIn(t, s, secretAlice, "ca1", "ca2")
	logIn(t, s, secretBob, "cb1")
	mustReplaceReset(t, s, resetFor(secretAlice, "reset-a"))
	mustReplaceReset(t, s, resetFor(secretBob, "reset-b"))
}

// wantHash は、a の、保管されている、変換した秘密が、want であり、ほかの項目が、変わっていないことを確かめる。
func wantHash(t *testing.T, s *Store, a domain.Account, want domain.SecretHash) {
	t.Helper()
	a.SecretHash = want
	got, found, err := s.Accounts().Find(ctx, a.User.ID)
	if err != nil || !found || got != a {
		t.Errorf("保管されているアカウントが違う: got %+v(%v %v), want %+v", got, found, err, a)
	}
}

// wantSessions は、資格 credentials のログイン状態だけが、残っていることを確かめる。
func wantSessions(t *testing.T, s *Store, credentials ...string) {
	t.Helper()
	for _, credential := range credentials {
		got, found, err := s.Sessions().Find(ctx, digest(credential))
		if err != nil || !found || got.Mark != domain.SessionMark("mark-"+credential) || !got.ExpiresAt.Equal(t0.Add(domain.SessionTTL)) {
			t.Errorf("ログイン状態 %s が、そのまま残っていない: %+v %v %v", credential, got, found, err)
		}
	}
	if n := count(t, s, "sessions"); n != len(credentials) {
		t.Errorf("ログイン状態の数が違う: got %d, want %d", n, len(credentials))
	}
}

func wantReset(t *testing.T, s *Store, credential string, want bool) {
	t.Helper()
	if _, found, err := s.Resets().Find(ctx, digest(credential)); err != nil || found != want {
		t.Errorf("再設定の資格 %s の有無が違う: got %v(%v), want %v", credential, found, err, want)
	}
}

func wantMarks(t *testing.T, got []domain.SessionMark, want ...domain.SessionMark) {
	t.Helper()
	got = slices.Clone(got)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("消したログイン状態の、見分ける値が違う: got %v, want %v", got, want)
	}
}

// SR-04、SR-11、SR-20: 同じ利用者の資格は、置き換える。以前の資格では、引けず、保管データに残らない。列には、変換した値だけが入る。
func TestResets_ReplaceAndFind(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		register(t, s, secretAlice)
		register(t, s, secretBob)
		mustReplaceReset(t, s, resetFor(secretBob, "reset-b"))
		mustReplaceReset(t, s, resetFor(secretAlice, "first"))
		second := resetFor(secretAlice, "second")
		second.ExpiresAt = t0.Add(3 * time.Hour)
		mustReplaceReset(t, s, second)

		wantReset(t, s, "first", false)
		got, found, err := s.Resets().Find(ctx, digest("second"))
		if err != nil || !found || got.User != second.User || got.Digest != second.Digest || !got.ExpiresAt.Equal(second.ExpiresAt) {
			t.Errorf("再現した資格が違う: %+v %v %v", got, found, err)
		}
		wantReset(t, s, "reset-b", true)
		if n := count(t, s, "secret_resets"); n != 2 {
			t.Errorf("資格の数が違う: %d", n)
		}
		var stored string
		if _, err := s.db.QueryRow(ctx, `SELECT credential_digest FROM secret_resets WHERE user_id = $1`, "id-alice").Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != digest("second").String() || stored == "second" {
			t.Errorf("資格の列が、変換した値でない: %q", stored)
		}

		// 以前の資格では、置き換えられず、後の資格では、置き換えられる。
		if _, err := s.Accounts().ResetSecret(ctx, digest("first"), "id-alice", secretAlice.SecretHash, newHash); !errors.Is(err, outport.ErrResetNotFound) {
			t.Errorf("以前の資格の結果が違う: %v", err)
		}
		if _, err := s.Accounts().ResetSecret(ctx, digest("second"), "id-alice", secretAlice.SecretHash, newHash); err != nil {
			t.Errorf("後の資格で、置き換えられない: %v", err)
		}
	})
}

// SR-11: 有効期限が、at 以前の資格を消す。
func TestResets_DeleteExpired(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		register(t, s, secretAlice)
		register(t, s, secretBob)
		a, b := resetFor(secretAlice, "reset-a"), resetFor(secretBob, "reset-b")
		b.ExpiresAt = a.ExpiresAt.Add(time.Millisecond)
		mustReplaceReset(t, s, a)
		mustReplaceReset(t, s, b)

		if err := s.Resets().DeleteExpired(ctx, a.ExpiresAt.Add(-time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		wantReset(t, s, "reset-a", true)
		if err := s.Resets().DeleteExpired(ctx, a.ExpiresAt); err != nil {
			t.Fatal(err)
		}
		wantReset(t, s, "reset-a", false)
		wantReset(t, s, "reset-b", true)
	})
}

// SR-15、SR-11、SR-20: 再設定は、秘密を置き換え、資格を消し、その利用者の、すべてのログイン状態を消して、返す。
func TestResetSecret(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)

		ended, err := s.Accounts().ResetSecret(ctx, digest("reset-a"), "id-alice", secretAlice.SecretHash, newHash)
		if err != nil {
			t.Fatal(err)
		}
		wantMarks(t, ended, "mark-ca1", "mark-ca2")
		wantHash(t, s, secretAlice, newHash)
		wantReset(t, s, "reset-a", false)
		// ほかの利用者は、変わらない。
		wantSessions(t, s, "cb1")
		wantHash(t, s, secretBob, secretBob.SecretHash)
		wantReset(t, s, "reset-b", true)

		// ログイン状態がない利用者でも、置き換えられる。
		mustReplaceReset(t, s, resetFor(secretAlice, "reset-a2"))
		ended, err = s.Accounts().ResetSecret(ctx, digest("reset-a2"), "id-alice", newHash, secretAlice.SecretHash)
		if err != nil {
			t.Fatal(err)
		}
		wantMarks(t, ended)
	})
}

// 出力ポートの約束: 資格の行がない場合と、保管されている秘密が from と異なる場合は、何も変えない。
func TestResetSecret_RejectionsChangeNothing(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)
		for _, c := range []struct {
			name  string
			reset string
			from  domain.SecretHash
			want  error
		}{
			{"資格がない", "never-issued", secretAlice.SecretHash, outport.ErrResetNotFound},
			{"別の利用者の資格", "reset-b", secretAlice.SecretHash, outport.ErrResetNotFound},
			{"秘密が変わっている", "reset-a", secretBob.SecretHash, outport.ErrSecretChanged},
		} {
			ended, err := s.Accounts().ResetSecret(ctx, digest(c.reset), "id-alice", c.from, newHash)
			if !errors.Is(err, c.want) || ended != nil {
				t.Errorf("%s: 結果が違う: %v %v", c.name, ended, err)
			}
		}
		wantHash(t, s, secretAlice, secretAlice.SecretHash)
		wantSessions(t, s, "ca1", "ca2", "cb1")
		wantReset(t, s, "reset-a", true)
		wantReset(t, s, "reset-b", true)
	})
}

// SR-16: 変更は、keep を除く、その利用者のログイン状態を消して、返す。keep の行(有効期限を含む)と、再設定の資格は、変えない。
func TestChangeSecret(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)

		// 保管されている秘密が、from と異なる場合と、利用者がない場合は、何も変えない。
		for _, user := range []domain.UserID{"id-alice", "id-unknown"} {
			ended, err := s.Accounts().ChangeSecret(ctx, user, secretBob.SecretHash, newHash, digest("ca1"))
			if !errors.Is(err, outport.ErrSecretChanged) || ended != nil {
				t.Errorf("%s: 結果が違う: %v %v", user, ended, err)
			}
		}
		wantHash(t, s, secretAlice, secretAlice.SecretHash)
		wantSessions(t, s, "ca1", "ca2", "cb1")

		ended, err := s.Accounts().ChangeSecret(ctx, "id-alice", secretAlice.SecretHash, newHash, digest("ca1"))
		if err != nil {
			t.Fatal(err)
		}
		wantMarks(t, ended, "mark-ca2")
		wantHash(t, s, secretAlice, newHash)
		wantSessions(t, s, "ca1", "cb1")
		wantHash(t, s, secretBob, secretBob.SecretHash)
		wantReset(t, s, "reset-a", true)
	})
}

// SR-24: 途中で失敗した場合は、秘密を置き換えず、ログイン状態と、資格を残す。失敗の後に、やり直せる。
func TestReplaceSecret_FailureChangesNothing(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)
		reset := func() ([]domain.SessionMark, error) {
			return s.Accounts().ResetSecret(ctx, digest("reset-a"), "id-alice", secretAlice.SecretHash, newHash)
		}
		change := func() ([]domain.SessionMark, error) {
			return s.Accounts().ChangeSecret(ctx, "id-alice", secretAlice.SecretHash, newHash, digest("ca1"))
		}

		tg.failWrites(t, s, sessionDeletes)
		for name, replace := range map[string]func() ([]domain.SessionMark, error){"再設定": reset, "変更": change} {
			ended, err := replace()
			if err == nil || errors.Is(err, outport.ErrResetNotFound) || errors.Is(err, outport.ErrSecretChanged) || ended != nil {
				t.Fatalf("%s: 処理の失敗が返らない: %v %v", name, ended, err)
			}
			if strings.Contains(err.Error(), newHash.String()) || strings.Contains(err.Error(), secretAlice.SecretHash.String()) {
				t.Errorf("%s: エラーの文面に、変換した秘密が含まれている: %v", name, err)
			}
			wantHash(t, s, secretAlice, secretAlice.SecretHash)
			wantSessions(t, s, "ca1", "ca2", "cb1")
			wantReset(t, s, "reset-a", true)
		}
		tg.allowWrites(t, s)
		if _, err := reset(); err != nil {
			t.Errorf("失敗の後に、やり直せない: %v", err)
		}
	})
}

// SR-22: 問い合わせとして解釈されうる文字列が、問い合わせの一部として解釈されない。
func TestSecretValuesAreNotInterpretedAsSQL(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)
		evil := account(`'; DROP TABLE users; --`, "evil@example.com", "evil_03", "イヴ")
		register(t, s, evil)
		mustReplaceReset(t, s, resetFor(evil, "reset-evil"))

		const probe = `x' OR '1'='1`
		if _, found, err := s.Accounts().Find(ctx, probe); err != nil || found {
			t.Errorf("問い合わせとして解釈された: %v %v", found, err)
		}
		if _, found, err := s.Resets().Find(ctx, domain.RestoreCredentialDigest(probe)); err != nil || found {
			t.Errorf("問い合わせとして解釈された: %v %v", found, err)
		}
		if _, err := s.Accounts().ResetSecret(ctx, domain.RestoreCredentialDigest(probe), probe, secretAlice.SecretHash, newHash); !errors.Is(err, outport.ErrResetNotFound) {
			t.Errorf("問い合わせとして解釈された: %v", err)
		}
		if _, err := s.Accounts().ChangeSecret(ctx, probe, domain.NewSecretHash(probe), newHash, domain.RestoreCredentialDigest(probe)); !errors.Is(err, outport.ErrSecretChanged) {
			t.Errorf("問い合わせとして解釈された: %v", err)
		}

		evilHash := domain.NewSecretHash(`" OR 1=1; DELETE FROM sessions; --`)
		if _, err := s.Accounts().ResetSecret(ctx, digest("reset-evil"), evil.User.ID, evil.SecretHash, evilHash); err != nil {
			t.Fatal(err)
		}
		wantHash(t, s, evil, evilHash)
		wantHash(t, s, secretAlice, secretAlice.SecretHash)
		wantSessions(t, s, "ca1", "ca2", "cb1")
	})
}

// SR-02、SR-12: 閉じて、開き直した後に、再設定の資格と、置き換えた秘密が残る。消したログイン状態は、戻らない。
func TestSecretsSurviveReopen(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, reopen := tg.openDurable(t)
		prepareSecrets(t, s)
		if _, err := s.Accounts().ChangeSecret(ctx, "id-alice", secretAlice.SecretHash, newHash, digest("ca1")); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}

		reopened := reopen(t)
		wantHash(t, reopened, secretAlice, newHash)
		wantSessions(t, reopened, "ca1", "cb1")
		if _, err := reopened.Accounts().ResetSecret(ctx, digest("reset-a"), "id-alice", newHash, secretAlice.SecretHash); err != nil {
			t.Errorf("開き直した後に、資格で、置き換えられない: %v", err)
		}
		wantHash(t, reopened, secretAlice, secretAlice.SecretHash)
	})
}

// hashOf は、同時の呼び出しの、i 番目が書き込む値を返す。
func hashOf(i int) domain.SecretHash { return domain.NewSecretHash(fmt.Sprintf("hash-%d", i)) }

// replaceConcurrently は、replace を、n 個、同時に呼び、成功した、ただ1つの番号と、それが返した値を返す。
// ほかの呼び出しは、すべて、lost を返すことを確かめる。
func replaceConcurrently(t *testing.T, n int, lost error, replace func(i int) ([]domain.SessionMark, error)) (winner int, ended []domain.SessionMark) {
	t.Helper()
	marks := make([][]domain.SessionMark, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			marks[i], errs[i] = replace(i)
		}()
	}
	close(start)
	wg.Wait()

	winner = -1
	for i, err := range errs {
		switch {
		case err == nil && winner == -1:
			winner = i
		case errors.Is(err, lost):
		default:
			t.Fatalf("結果が違う: %d 番目: %v(成功した番号 %d)", i, err, winner)
		}
	}
	if winner == -1 {
		t.Fatal("どれも、成功しなかった")
	}
	return winner, marks[winner]
}

// SR-05: 同じ資格で、同時に置き換えても、成功するのは、1つだけであり、その値が残る。
func TestConcurrentResetSecretSameReset(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for round := 0; round < 10; round++ {
			s, _ := tg.openDurable(t)
			prepareSecrets(t, s)
			winner, ended := replaceConcurrently(t, 8, outport.ErrResetNotFound, func(i int) ([]domain.SessionMark, error) {
				return s.Accounts().ResetSecret(ctx, digest("reset-a"), "id-alice", secretAlice.SecretHash, hashOf(i))
			})
			wantMarks(t, ended, "mark-ca1", "mark-ca2")
			wantHash(t, s, secretAlice, hashOf(winner))
			wantSessions(t, s, "cb1")
		}
	})
}

// SR-17: 同じ from で、同時に変更しても、成功するのは、1つだけであり、残るログイン状態は、その keep だけである。
func TestConcurrentChangeSecretSameFrom(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for round := 0; round < 10; round++ {
			s, _ := tg.openDurable(t)
			prepareSecrets(t, s)
			keeps := []string{"ca1", "ca2"}
			winner, ended := replaceConcurrently(t, 8, outport.ErrSecretChanged, func(i int) ([]domain.SessionMark, error) {
				return s.Accounts().ChangeSecret(ctx, "id-alice", secretAlice.SecretHash, hashOf(i), digest(keeps[i%2]))
			})
			wantMarks(t, ended, domain.SessionMark("mark-"+keeps[1-winner%2]))
			wantHash(t, s, secretAlice, hashOf(winner))
			wantSessions(t, s, keeps[winner%2], "cb1")
		}
	})
}

// errCanceled は、whileInTx の、先のトランザクションを、取り消させる。
var errCanceled = errors.New("テストのための取り消し")

// whileInTx は、first を、トランザクションの中で行い、終える前に、second を、別の接続で始める。
// second が、トランザクションの終わりを待つことを確かめ、second の結果を返す。
// 先のトランザクションは、end が nil であれば、完了し、errCanceled であれば、取り消す。
func whileInTx(t *testing.T, s *Store, end error, first func(tx *sqldb.Tx) error, second func() error) error {
	t.Helper()
	result := make(chan error, 1)
	if err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		if err := first(tx); err != nil {
			return err
		}
		go func() { result <- second() }()
		select {
		case err := <-result:
			return fmt.Errorf("後の操作が、先のトランザクションの終わりを、待たなかった(結果: %v)", err)
		case <-time.After(200 * time.Millisecond):
			return end
		}
	}); !errors.Is(err, end) {
		t.Fatal(err)
	}
	return <-result
}

// SR-05、SR-24: 同じ資格での、先の置き換えが、取り消された場合は、待っていた、後の置き換えが、成功する。
func TestResetSecretAfterCanceledOne(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, _ := tg.openDurable(t)
		prepareSecrets(t, s)
		var ended []domain.SessionMark
		err := whileInTx(t, s, errCanceled, func(tx *sqldb.Tx) error {
			_, err := resetSecret(ctx, tx, digest("reset-a"), "id-alice", secretAlice.SecretHash, hashOf(1))
			return err
		}, func() (err error) {
			ended, err = s.Accounts().ResetSecret(ctx, digest("reset-a"), "id-alice", secretAlice.SecretHash, hashOf(2))
			return err
		})
		if err != nil {
			t.Fatalf("取り消された後の、置き換えに失敗した: %v", err)
		}
		wantMarks(t, ended, "mark-ca1", "mark-ca2")
		wantHash(t, s, secretAlice, hashOf(2))
		wantSessions(t, s, "cb1")
	})
}

// ADR-0027: 排他を通さない申し込み(Replace)と、再設定が、同時になっても、どちらかが先に終わった場合の、どちらかになる。
func TestReplaceResetWhileResetSecret(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		next := resetFor(secretAlice, "reset-next")

		t.Run("申し込みが先", func(t *testing.T) {
			s, _ := tg.openDurable(t)
			prepareSecrets(t, s)
			err := whileInTx(t, s, nil, func(tx *sqldb.Tx) error {
				_, err := tx.Exec(ctx, replaceReset, string(next.User), next.Digest.String(), next.ExpiresAt.UnixMilli())
				return err
			}, func() error {
				_, err := s.Accounts().ResetSecret(ctx, digest("reset-a"), "id-alice", secretAlice.SecretHash, newHash)
				return err
			})
			if !errors.Is(err, outport.ErrResetNotFound) {
				t.Errorf("以前の資格での、再設定の結果が違う: %v", err)
			}
			wantHash(t, s, secretAlice, secretAlice.SecretHash)
			wantSessions(t, s, "ca1", "ca2", "cb1")
			wantReset(t, s, "reset-next", true)
		})

		t.Run("置き換えが先", func(t *testing.T) {
			s, _ := tg.openDurable(t)
			prepareSecrets(t, s)
			err := whileInTx(t, s, nil, func(tx *sqldb.Tx) error {
				_, err := resetSecret(ctx, tx, digest("reset-a"), "id-alice", secretAlice.SecretHash, newHash)
				return err
			}, func() error { return s.Resets().Replace(ctx, next) })
			if err != nil {
				t.Errorf("申し込みに失敗した: %v", err)
			}
			wantHash(t, s, secretAlice, newHash)
			wantSessions(t, s, "cb1")
			wantReset(t, s, "reset-a", false)
			wantReset(t, s, "reset-next", true)
		})

		t.Run("順を決めない", func(t *testing.T) {
			for round := 0; round < 10; round++ {
				s, _ := tg.openDurable(t)
				prepareSecrets(t, s)
				start := make(chan struct{})
				var replaceErr, resetErr error
				var wg sync.WaitGroup
				wg.Add(2)
				go func() {
					defer wg.Done()
					<-start
					replaceErr = s.Resets().Replace(ctx, next)
				}()
				go func() {
					defer wg.Done()
					<-start
					_, resetErr = s.Accounts().ResetSecret(ctx, digest("reset-a"), "id-alice", secretAlice.SecretHash, newHash)
				}()
				close(start)
				wg.Wait()

				if replaceErr != nil {
					t.Fatalf("申し込みに失敗した: %v", replaceErr)
				}
				switch {
				case resetErr == nil:
					wantHash(t, s, secretAlice, newHash)
					wantSessions(t, s, "cb1")
				case errors.Is(resetErr, outport.ErrResetNotFound):
					wantHash(t, s, secretAlice, secretAlice.SecretHash)
					wantSessions(t, s, "ca1", "ca2", "cb1")
				default:
					t.Fatalf("再設定の結果が違う: %v", resetErr)
				}
				wantReset(t, s, "reset-a", false)
				wantReset(t, s, "reset-next", true)
			}
		})
	})
}
