package sqlstore

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// 利用者、申し込み、ログイン状態の、出力ポートの約束を確かめる。保管先の用意は、targets_test.go にある。

var t0 = time.Date(2026, 12, 14, 4, 5, 6, 0, time.UTC)

func digest(credential string) domain.CredentialDigest {
	return domain.PresentedCredential(credential).Digest()
}

// account は、一度もプロフィールを変更していない利用者の、アカウントを作る。
func account(id, contact, handle, displayName string) domain.Account {
	return domain.Account{
		User: domain.User{
			ID: domain.UserID(id), Handle: domain.RestoreHandle(handle), DisplayName: domain.RestoreDisplayName(displayName),
			UpdatedAt: time.UnixMilli(0).UTC(),
		},
		Contact:    domain.RestoreContact(contact),
		SecretHash: domain.NewSecretHash("$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA-" + id),
	}
}

// apply は、申し込みを保管する。確認のための資格は、credential である。
func apply(t *testing.T, s *Store, contact, credential string) {
	t.Helper()
	app := domain.Application{Contact: domain.RestoreContact(contact), Digest: digest(credential), ExpiresAt: t0.Add(domain.ApplicationTTL)}
	if err := s.Applications().Replace(ctx, app); err != nil {
		t.Fatal(err)
	}
}

// register は、申し込みを保管して、登録を完了する。
func register(t *testing.T, s *Store, a domain.Account) {
	t.Helper()
	credential := "credential-of-" + string(a.User.ID)
	apply(t, s, a.Contact.String(), credential)
	if err := s.Accounts().Register(ctx, digest(credential), a); err != nil {
		t.Fatal(err)
	}
}

// RL-32: 新しい保管先に、利用者は、ない。
func TestNewStoreHasNoUsers(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		for _, table := range []string{"users", "applications", "secret_resets", "contact_changes", "sessions"} {
			if n := count(t, s, table); n != 0 {
				t.Errorf("新しい保管先の %s に、行がある: %d", table, n)
			}
		}
		if _, found, err := s.Accounts().FindByContact(ctx, domain.RestoreContact("admin@example.com")); err != nil || found {
			t.Errorf("あらかじめ用意したアカウントがある: %v %v", found, err)
		}
	})
}

// RL-02、RL-10: 登録の完了で、申し込みを消し、利用者を作る。保管した値から、同じアカウントが再現される。
func TestRegister_CreatesUserAndConsumesApplication(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		alice := account("id-alice", "alice@example.com", "alice_01", "アリス")
		apply(t, s, "alice@example.com", "cred-a")

		if err := s.Accounts().Register(ctx, digest("cred-a"), alice); err != nil {
			t.Fatal(err)
		}
		if n := count(t, s, "applications"); n != 0 {
			t.Errorf("完了した申し込みが、残っている: %d", n)
		}
		got, found, err := s.Accounts().FindByContact(ctx, alice.Contact)
		if err != nil || !found || got != alice {
			t.Errorf("再現したアカウントが違う: %+v %v %v", got, found, err)
		}
		user, found, err := s.Users().Find(ctx, "id-alice")
		if err != nil || !found || user != alice.User {
			t.Errorf("再現した利用者が違う: %+v %v %v", user, found, err)
		}
		if _, found, _ := s.Users().Find(ctx, "alice_01"); found {
			t.Error("識別名で、IDとして引けた")
		}

		// 使用済みの資格では、もう、完了できない(RL-08)。
		again := account("id-alice2", "alice@example.com", "alice_02", "アリス2")
		if err := s.Accounts().Register(ctx, digest("cred-a"), again); !errors.Is(err, outport.ErrApplicationNotFound) {
			t.Errorf("使用済みの申し込みで、完了できた: %v", err)
		}
		// 申し込みがない資格。
		if err := s.Accounts().Register(ctx, digest("never-issued"), again); !errors.Is(err, outport.ErrApplicationNotFound) {
			t.Errorf("申し込みがないのに、完了できた: %v", err)
		}
		if n := count(t, s, "users"); n != 1 {
			t.Errorf("利用者の数が違う: %d", n)
		}
	})
}

// RL-07: 識別名が使われている場合は、作らず、申し込みを残す。別の識別名で、同じ申し込みのまま、完了できる。
func TestRegister_HandleTakenKeepsApplication(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		register(t, s, account("id-alice", "alice@example.com", "alice_01", "アリス"))
		apply(t, s, "bob@example.com", "cred-b")

		bob := account("id-bob", "bob@example.com", "alice_01", "ボブ")
		if err := s.Accounts().Register(ctx, digest("cred-b"), bob); !errors.Is(err, outport.ErrHandleTaken) {
			t.Fatalf("識別名の重複が、ErrHandleTaken にならない: %v", err)
		}
		if _, found, _ := s.Applications().Find(ctx, digest("cred-b")); !found {
			t.Fatal("識別名の重複で、申し込みが消えた")
		}
		if n := count(t, s, "users"); n != 1 {
			t.Errorf("利用者の数が違う: %d", n)
		}
		bob.User.Handle = domain.RestoreHandle("bob_02")
		if err := s.Accounts().Register(ctx, digest("cred-b"), bob); err != nil {
			t.Errorf("同じ申し込みのまま、完了できない: %v", err)
		}
	})
}

// RL-03、RL-08: 連絡先が、既に登録されていた場合は、利用者を作らず、資格が無効な場合と、同じ結果にする。
func TestRegister_ContactAlreadyRegistered(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		register(t, s, account("id-alice", "alice@example.com", "alice_01", "アリス"))
		// 申し込みの判定と保管の間の、同時の要求で、登録済みの連絡先の申し込みが残った場合。
		apply(t, s, "alice@example.com", "cred-late")
		late := account("id-late", "alice@example.com", "late_99", "後から")
		if err := s.Accounts().Register(ctx, digest("cred-late"), late); !errors.Is(err, outport.ErrApplicationNotFound) {
			t.Errorf("登録済みの連絡先が、ErrApplicationNotFound にならない: %v", err)
		}
		if n := count(t, s, "users"); n != 1 {
			t.Errorf("利用者の数が違う: %d", n)
		}
	})
}

// RL-31: 途中で失敗した場合は、利用者を作らず、申し込みを残す。
func TestRegister_FailureKeepsApplication(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		apply(t, s, "alice@example.com", "cred-a")
		tg.failInserts(t, s, "users")
		alice := account("id-alice", "alice@example.com", "alice_01", "アリス")
		err := s.Accounts().Register(ctx, digest("cred-a"), alice)
		if err == nil || errors.Is(err, outport.ErrApplicationNotFound) || errors.Is(err, outport.ErrHandleTaken) {
			t.Fatalf("処理の失敗が返らない: %v", err)
		}
		if strings.Contains(err.Error(), "alice@example.com") || strings.Contains(err.Error(), alice.SecretHash.String()) {
			t.Errorf("エラーの文面に、連絡先、または、変換した秘密が含まれている: %v", err)
		}
		if n := count(t, s, "users"); n != 0 {
			t.Errorf("失敗したのに、利用者がある: %d", n)
		}
		if _, found, _ := s.Applications().Find(ctx, digest("cred-a")); !found {
			t.Error("失敗したのに、申し込みが消えた(資格が、使用済みになった)")
		}
		tg.allowInserts(t, s)
		if err := s.Accounts().Register(ctx, digest("cred-a"), alice); err != nil {
			t.Errorf("失敗の後に、やり直せない: %v", err)
		}
	})
}

// RL-20: 識別名は、完全に一致する場合にだけ、引ける。
func TestFindByHandle_ExactMatchOnly(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		alice := account("id-alice", "alice@example.com", "alice_01", "アリス")
		register(t, s, alice)
		register(t, s, account("id-alice2", "alice2@example.com", "alice_012", "アリス2"))

		got, found, err := s.Users().FindByHandle(ctx, domain.RestoreHandle("alice_01"))
		if err != nil || !found || got != alice.User {
			t.Errorf("完全に一致する識別名で、引けない: %+v %v %v", got, found, err)
		}
		for _, partial := range []string{"alice", "alice_0", "lice_01", "alice_01%", "%", "_____01", "ALICE_01", ""} {
			if _, found, err := s.Users().FindByHandle(ctx, domain.RestoreHandle(partial)); err != nil || found {
				t.Errorf("識別名 %q で、引けた: %v %v", partial, found, err)
			}
		}
	})
}

// RL-04: 同じ連絡先の申し込みは、置き換える。以前の変換した値では、引けない。
func TestApplications_ReplaceAndFind(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		apps := s.Applications()
		first := domain.Application{Contact: domain.RestoreContact("alice@example.com"), Digest: digest("first"), ExpiresAt: t0.Add(24 * time.Hour)}
		if err := apps.Replace(ctx, first); err != nil {
			t.Fatal(err)
		}
		got, found, err := apps.Find(ctx, digest("first"))
		if err != nil || !found || got.Contact != first.Contact || got.Digest != first.Digest || !got.ExpiresAt.Equal(first.ExpiresAt) {
			t.Errorf("再現した申し込みが違う: %+v %v %v", got, found, err)
		}

		second := domain.Application{Contact: first.Contact, Digest: digest("second"), ExpiresAt: t0.Add(30 * time.Hour)}
		if err := apps.Replace(ctx, second); err != nil {
			t.Fatal(err)
		}
		if _, found, _ := apps.Find(ctx, digest("first")); found {
			t.Error("置き換えた後に、以前の資格で、引けた")
		}
		if got, found, _ := apps.Find(ctx, digest("second")); !found || !got.ExpiresAt.Equal(second.ExpiresAt) {
			t.Errorf("後の申し込みを、引けない: %+v", got)
		}
		if n := count(t, s, "applications"); n != 1 {
			t.Errorf("同じ連絡先の申し込みが、1つでない: %d", n)
		}
		// 以前の資格では、完了できず、後の資格では、完了できる。
		a := account("id-alice", "alice@example.com", "alice_01", "アリス")
		if err := s.Accounts().Register(ctx, digest("first"), a); !errors.Is(err, outport.ErrApplicationNotFound) {
			t.Errorf("以前の資格で、完了できた: %v", err)
		}
		if err := s.Accounts().Register(ctx, digest("second"), a); err != nil {
			t.Errorf("後の資格で、完了できない: %v", err)
		}
	})
}

// RL-26: 資格の列には、変換した値だけが入る。
func TestCredentialColumnsHoldDigestsOnly(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		alice := account("id-alice", "alice@example.com", "alice_01", "アリス")
		register(t, s, alice)
		apply(t, s, "bob@example.com", "application-credential")
		session := domain.Session{Mark: "mark-1", User: alice.User, ExpiresAt: t0.Add(domain.SessionTTL)}
		if err := s.Sessions().Create(ctx, digest("session-credential"), session); err != nil {
			t.Fatal(err)
		}
		var stored string
		if _, err := s.db.QueryRow(ctx, `SELECT credential_digest FROM applications`).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != digest("application-credential").String() || stored == "application-credential" {
			t.Errorf("申し込みの資格の列が、変換した値でない: %q", stored)
		}
		if _, err := s.db.QueryRow(ctx, `SELECT credential_digest FROM sessions`).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != digest("session-credential").String() || stored == "session-credential" {
			t.Errorf("ログイン状態の資格の列が、変換した値でない: %q", stored)
		}
	})
}

// RL-10: 有効期限が、at 以前の申し込みを消す。
func TestApplications_DeleteExpired(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		apps := s.Applications()
		for i, expiresAt := range []time.Time{t0, t0.Add(time.Millisecond), t0.Add(time.Hour)} {
			app := domain.Application{Contact: domain.RestoreContact(fmt.Sprintf("u%d@example.com", i)), Digest: digest(fmt.Sprintf("c%d", i)), ExpiresAt: expiresAt}
			if err := apps.Replace(ctx, app); err != nil {
				t.Fatal(err)
			}
		}
		if err := apps.DeleteExpired(ctx, t0.Add(-time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		if n := count(t, s, "applications"); n != 3 {
			t.Fatalf("期限の前の申し込みを、消した: %d", n)
		}
		if err := apps.DeleteExpired(ctx, t0); err != nil {
			t.Fatal(err)
		}
		if _, found, _ := apps.Find(ctx, digest("c0")); found {
			t.Error("期限ちょうどの申し込みが、残っている")
		}
		if n := count(t, s, "applications"); n != 2 {
			t.Errorf("申し込みの数が違う: %d", n)
		}
	})
}

// ログイン状態: 保管、再現、消して返すこと、期限を過ぎたものを消すこと。
func TestSessions(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		sessions := s.Sessions()
		alice := account("id-alice", "alice@example.com", "alice_01", "アリス")
		bob := account("id-bob", "bob@example.com", "bob_02", "ボブ")
		register(t, s, alice)
		register(t, s, bob)

		a1 := domain.Session{Mark: "mark-a1", User: alice.User, ExpiresAt: t0.Add(domain.SessionTTL)}
		a2 := domain.Session{Mark: "mark-a2", User: alice.User, ExpiresAt: t0.Add(time.Hour)}
		b1 := domain.Session{Mark: "mark-b1", User: bob.User, ExpiresAt: t0.Add(time.Hour + time.Millisecond)}
		for credential, session := range map[string]domain.Session{"ca1": a1, "ca2": a2, "cb1": b1} {
			if err := sessions.Create(ctx, digest(credential), session); err != nil {
				t.Fatal(err)
			}
		}

		got, found, err := sessions.Find(ctx, digest("ca1"))
		if err != nil || !found || got.Mark != a1.Mark || got.User != alice.User || !got.ExpiresAt.Equal(a1.ExpiresAt) {
			t.Errorf("再現したログイン状態が違う: %+v %v %v", got, found, err)
		}
		// 資格そのもの(変換していない値)と、見分ける値では、引けない。
		for _, d := range []domain.CredentialDigest{domain.RestoreCredentialDigest("ca1"), domain.RestoreCredentialDigest("mark-a1"), digest("unknown")} {
			if _, found, err := sessions.Find(ctx, d); err != nil || found {
				t.Errorf("引けないはずの値で、引けた: %v %v", found, err)
			}
		}

		// 消して、消したものを返す。もう一度は、ない。ほかのログイン状態は、残る(RL-14)。
		deleted, found, err := sessions.Delete(ctx, digest("ca1"))
		if err != nil || !found || deleted.Mark != a1.Mark || deleted.User != alice.User || !deleted.ExpiresAt.Equal(a1.ExpiresAt) {
			t.Errorf("消したログイン状態が違う: %+v %v %v", deleted, found, err)
		}
		if _, found, err := sessions.Delete(ctx, digest("ca1")); err != nil || found {
			t.Errorf("消したものを、もう一度、消せた: %v %v", found, err)
		}
		if _, found, _ := sessions.Find(ctx, digest("ca1")); found {
			t.Error("消したログイン状態を、引けた")
		}
		if _, found, _ := sessions.Find(ctx, digest("ca2")); !found {
			t.Error("同じ利用者の、ほかのログイン状態が、消えた")
		}

		// 期限が、at 以前のものを消し、見分ける値を返す。
		marks, err := sessions.DeleteExpired(ctx, t0.Add(time.Hour-time.Millisecond))
		if err != nil || len(marks) != 0 {
			t.Fatalf("期限の前のログイン状態を、消した: %v %v", marks, err)
		}
		marks, err = sessions.DeleteExpired(ctx, t0.Add(time.Hour))
		if err != nil || len(marks) != 1 || marks[0] != "mark-a2" {
			t.Errorf("期限ちょうどのログイン状態の扱いが違う: %v %v", marks, err)
		}
		if _, found, _ := sessions.Find(ctx, digest("cb1")); !found {
			t.Error("期限の前のログイン状態が、消えた")
		}
	})
}

// RL-29: 問い合わせとして解釈されうる文字列が、問い合わせの一部として解釈されない。
func TestAccountValuesAreNotInterpretedAsSQL(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		const evil = `'; DROP TABLE users; --`
		const evil2 = `" OR 1=1; DELETE FROM sessions; --`
		register(t, s, account("id-alice", "alice@example.com", "alice_01", "アリス"))

		// ドメインの検証を通らない値でも、保管のアダプターは、値として扱う。
		mallory := account(evil, evil2+"@example.com", evil, evil+evil2)
		register(t, s, mallory)
		got, found, err := s.Accounts().FindByContact(ctx, mallory.Contact)
		if err != nil || !found || got != mallory {
			t.Errorf("保管した値が、そのまま返らない: %+v %v %v", got, found, err)
		}
		if got, found, _ := s.Users().FindByHandle(ctx, domain.RestoreHandle(evil)); !found || got.DisplayName.String() != evil+evil2 {
			t.Errorf("表示名が、入力された通りに返らない: %+v", got)
		}
		for _, probe := range []string{`x' OR '1'='1`, `alice_01' --`, `%`} {
			if _, found, err := s.Users().FindByHandle(ctx, domain.RestoreHandle(probe)); err != nil || found {
				t.Errorf("問い合わせとして解釈された: %q %v %v", probe, found, err)
			}
			if _, found, err := s.Accounts().FindByContact(ctx, domain.RestoreContact(probe)); err != nil || found {
				t.Errorf("問い合わせとして解釈された: %q %v %v", probe, found, err)
			}
			if _, found, err := s.Users().Find(ctx, domain.UserID(probe)); err != nil || found {
				t.Errorf("問い合わせとして解釈された: %q %v %v", probe, found, err)
			}
			if _, found, err := s.Sessions().Find(ctx, domain.RestoreCredentialDigest(probe)); err != nil || found {
				t.Errorf("問い合わせとして解釈された: %q %v %v", probe, found, err)
			}
			if _, found, err := s.Applications().Find(ctx, domain.RestoreCredentialDigest(probe)); err != nil || found {
				t.Errorf("問い合わせとして解釈された: %q %v %v", probe, found, err)
			}
		}
		session := domain.Session{Mark: domain.SessionMark(evil), User: mallory.User, ExpiresAt: t0}
		if err := s.Sessions().Create(ctx, domain.RestoreCredentialDigest(evil2), session); err != nil {
			t.Fatal(err)
		}
		if got, found, _ := s.Sessions().Find(ctx, domain.RestoreCredentialDigest(evil2)); !found || got.Mark != session.Mark {
			t.Errorf("保管した値を、そのまま引けない: %+v", got)
		}
		if n := count(t, s, "users"); n != 2 {
			t.Errorf("利用者の数が違う: %d", n)
		}
	})
}

// RL-02、RL-13: 閉じて、開き直した後に、利用者と、ログイン状態が残る。消したログイン状態は、戻らない。
func TestAccountsSurviveReopen(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, reopen := tg.openDurable(t)
		alice := account("id-alice", "alice@example.com", "alice_01", "アリス")
		register(t, s, alice)
		kept := domain.Session{Mark: "mark-kept", User: alice.User, ExpiresAt: t0.Add(domain.SessionTTL)}
		gone := domain.Session{Mark: "mark-gone", User: alice.User, ExpiresAt: t0.Add(domain.SessionTTL)}
		for credential, session := range map[string]domain.Session{"kept": kept, "gone": gone} {
			if err := s.Sessions().Create(ctx, digest(credential), session); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, err := s.Sessions().Delete(ctx, digest("gone")); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}

		reopened := reopen(t)
		if got, found, err := reopened.Accounts().FindByContact(ctx, alice.Contact); err != nil || !found || got != alice {
			t.Errorf("開き直した後に、アカウントが残っていない: %+v %v %v", got, found, err)
		}
		if got, found, err := reopened.Sessions().Find(ctx, digest("kept")); err != nil || !found || got.Mark != kept.Mark {
			t.Errorf("開き直した後に、ログイン状態を引けない: %+v %v %v", got, found, err)
		}
		if _, found, _ := reopened.Sessions().Find(ctx, digest("gone")); found {
			t.Error("無効にしたログイン状態が、開き直した後に、戻った")
		}
	})
}

// RL-07: 同じ識別名の、同時の登録の完了は、1つだけ成功し、もう一方の申し込みが残る。
func TestConcurrentRegisterSameHandle(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for round := 0; round < 10; round++ {
			s, _ := tg.openDurable(t)
			const n = 8
			for i := 0; i < n; i++ {
				apply(t, s, fmt.Sprintf("u%d@example.com", i), fmt.Sprintf("cred-%d", i))
			}
			results := make([]error, n)
			start := make(chan struct{})
			var wg sync.WaitGroup
			for i := 0; i < n; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					results[i] = s.Accounts().Register(ctx, digest(fmt.Sprintf("cred-%d", i)),
						account(fmt.Sprintf("id-%d", i), fmt.Sprintf("u%d@example.com", i), "same_handle", "同じ識別名"))
				}()
			}
			close(start)
			wg.Wait()

			succeeded := 0
			for i, err := range results {
				switch {
				case err == nil:
					succeeded++
				case errors.Is(err, outport.ErrHandleTaken):
					if _, found, _ := s.Applications().Find(ctx, digest(fmt.Sprintf("cred-%d", i))); !found {
						t.Fatalf("重複で拒否された申し込みが、消えた: %d", i)
					}
				default:
					t.Fatalf("結果が違う: %v", err)
				}
			}
			if succeeded != 1 || count(t, s, "users") != 1 || count(t, s, "applications") != n-1 {
				t.Fatalf("成功した数が違う: %d(利用者 %d、申し込み %d)", succeeded, count(t, s, "users"), count(t, s, "applications"))
			}
		}
	})
}

// RL-08: 同じ申し込みの、同時の登録の完了で、作られる利用者は、1つである。
func TestConcurrentRegisterSameApplication(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for round := 0; round < 10; round++ {
			s, _ := tg.openDurable(t)
			apply(t, s, "alice@example.com", "cred-a")
			const n = 8
			results := make([]error, n)
			start := make(chan struct{})
			var wg sync.WaitGroup
			for i := 0; i < n; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					// 識別名は、呼び出しごとに違う。重複は、申し込みで、防がれる。
					results[i] = s.Accounts().Register(ctx, digest("cred-a"),
						account(fmt.Sprintf("id-%d", i), "alice@example.com", fmt.Sprintf("handle_%d", i), "アリス"))
				}()
			}
			close(start)
			wg.Wait()

			succeeded := 0
			for _, err := range results {
				switch {
				case err == nil:
					succeeded++
				case errors.Is(err, outport.ErrApplicationNotFound):
				default:
					t.Fatalf("結果が違う: %v", err)
				}
			}
			if succeeded != 1 || count(t, s, "users") != 1 || count(t, s, "applications") != 0 {
				t.Fatalf("成功した数が違う: %d(利用者 %d)", succeeded, count(t, s, "users"))
			}
		}
	})
}
