package sqlstore

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// 確認を待つ、連絡先の変更と、連絡先の置き換えの、出力ポートの約束を確かめる。保管先の用意は、targets_test.go にある。

const newContact = "new@example.com"

// changeFor は、a の、contact への変更を作る。変更の資格は、credential である。
func changeFor(a domain.Account, contact, credential string) domain.ContactChange {
	return domain.ContactChange{
		User: a.User.ID, Contact: domain.RestoreContact(contact), Digest: digest(credential), ExpiresAt: t0.Add(domain.ContactChangeTTL),
	}
}

func mustReplaceChange(t *testing.T, s *Store, change domain.ContactChange) {
	t.Helper()
	if err := s.ContactChanges().Replace(ctx, change); err != nil {
		t.Fatal(err)
	}
}

// prepareContacts は、prepareSecrets に加えて、alice と bob に、同じ連絡先(newContact)への変更(change-a、change-b)を持たせる。
func prepareContacts(t *testing.T, s *Store) {
	t.Helper()
	prepareSecrets(t, s)
	mustReplaceChange(t, s, changeFor(secretAlice, newContact, "change-a"))
	mustReplaceChange(t, s, changeFor(secretBob, newContact, "change-b"))
}

// wantContact は、a の、保管されている連絡先が、want であり、秘密を含む、ほかの項目が、変わっていないことを確かめる。
func wantContact(t *testing.T, s *Store, a domain.Account, want string) {
	t.Helper()
	a.Contact = domain.RestoreContact(want)
	wantHash(t, s, a, a.SecretHash)
}

func wantChange(t *testing.T, s *Store, credential string, want bool) {
	t.Helper()
	if _, found, err := s.ContactChanges().Find(ctx, digest(credential)); err != nil || found != want {
		t.Errorf("変更の資格 %s の有無が違う: got %v(%v), want %v", credential, found, err, want)
	}
}

// wantNotReplaced は、alice の、連絡先、再設定の資格、変更の資格、ログイン状態が、prepareContacts のままであることを確かめる。
func wantNotReplaced(t *testing.T, s *Store) {
	t.Helper()
	wantContact(t, s, secretAlice, "alice@example.com")
	wantReset(t, s, "reset-a", true)
	wantChange(t, s, "change-a", true)
	wantSessions(t, s, "ca1", "ca2", "cb1")
}

// CC-05、CC-10、CC-14: 同じ利用者の変更は、置き換える。以前の資格では、引けず、以前の値は、保管データに残らない。
// 2人の利用者が、同じ連絡先への変更を、ともに持てる。列には、変換した資格だけが入る。
func TestContactChanges_ReplaceFindDelete(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		register(t, s, secretAlice)
		register(t, s, secretBob)
		mustReplaceChange(t, s, changeFor(secretBob, newContact, "change-b"))
		mustReplaceChange(t, s, changeFor(secretAlice, "first@example.com", "first"))
		second := changeFor(secretAlice, newContact, "second")
		second.ExpiresAt = t0.Add(3 * time.Hour)
		mustReplaceChange(t, s, second)

		wantChange(t, s, "first", false)
		got, found, err := s.ContactChanges().Find(ctx, digest("second"))
		if err != nil || !found || got.User != second.User || got.Contact != second.Contact || got.Digest != second.Digest || !got.ExpiresAt.Equal(second.ExpiresAt) {
			t.Errorf("再現した変更が違う: %+v %v %v", got, found, err)
		}
		if n := count(t, s, "contact_changes"); n != 2 {
			t.Errorf("変更の数が違う: %d", n)
		}
		var stored string
		if _, err := s.db.QueryRow(ctx, `SELECT credential_digest FROM contact_changes WHERE user_id = $1`, "id-alice").Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != digest("second").String() || stored == "second" {
			t.Errorf("資格の列が、変換した値でない: %q", stored)
		}
		if err := s.Accounts().ReplaceContact(ctx, digest("first"), "id-alice"); !errors.Is(err, outport.ErrContactChangeNotFound) {
			t.Errorf("以前の資格の結果が違う: %v", err)
		}

		// 利用者を指定して消す。ほかの利用者の変更は、残る。なくても、失敗としない。
		for range 2 {
			if err := s.ContactChanges().Delete(ctx, "id-alice"); err != nil {
				t.Fatal(err)
			}
			wantChange(t, s, "second", false)
			wantChange(t, s, "change-b", true)
		}
	})
}

// CC-14: 有効期限が、at 以前の変更を消す。
func TestContactChanges_DeleteExpired(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		register(t, s, secretAlice)
		register(t, s, secretBob)
		a, b := changeFor(secretAlice, newContact, "change-a"), changeFor(secretBob, newContact, "change-b")
		b.ExpiresAt = a.ExpiresAt.Add(time.Millisecond)
		mustReplaceChange(t, s, a)
		mustReplaceChange(t, s, b)

		if err := s.ContactChanges().DeleteExpired(ctx, a.ExpiresAt.Add(-time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		wantChange(t, s, "change-a", true)
		if err := s.ContactChanges().DeleteExpired(ctx, a.ExpiresAt); err != nil {
			t.Fatal(err)
		}
		wantChange(t, s, "change-a", false)
		wantChange(t, s, "change-b", true)
	})
}

// CC-02、CC-11、CC-14、CC-15: 置き換わる先は、消した行の連絡先である。再設定の資格と、変更の資格を消し、秘密と、ログイン状態を、変えない。
func TestReplaceContact(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)

		if err := s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice"); err != nil {
			t.Fatal(err)
		}
		wantContact(t, s, secretAlice, newContact)
		wantReset(t, s, "reset-a", false)
		wantChange(t, s, "change-a", false)
		wantSessions(t, s, "ca1", "ca2", "cb1")
		if _, found, err := s.Accounts().FindByContact(ctx, secretAlice.Contact); err != nil || found {
			t.Errorf("以前の連絡先で、引けた: %v %v", found, err)
		}
		// ほかの利用者は、変わらない。
		wantContact(t, s, secretBob, "bob@example.com")
		wantReset(t, s, "reset-b", true)
		wantChange(t, s, "change-b", true)

		// 使用済みの資格では、もう、置き換えられない(CC-08)。
		if err := s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice"); !errors.Is(err, outport.ErrContactChangeNotFound) {
			t.Errorf("使用済みの資格の結果が違う: %v", err)
		}
		// 再設定の資格がない利用者でも、置き換えられる。以前の連絡先は、ほかの利用者が使える。
		mustReplaceChange(t, s, changeFor(secretAlice, "newer@example.com", "change-a2"))
		if err := s.Accounts().ReplaceContact(ctx, digest("change-a2"), "id-alice"); err != nil {
			t.Fatal(err)
		}
		register(t, s, account("id-carol", "alice@example.com", "carol_03", "キャロル"))
	})
}

// CC-03、CC-08、CC-10: 資格の行がない場合と、新しい連絡先が、ほかの利用者の連絡先である場合は、何も変えない。
func TestReplaceContact_RejectionsChangeNothing(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		for name, credential := range map[string]string{"資格がない": "never-issued", "別の利用者の資格": "change-b"} {
			if err := s.Accounts().ReplaceContact(ctx, digest(credential), "id-alice"); !errors.Is(err, outport.ErrContactChangeNotFound) {
				t.Errorf("%s: 結果が違う: %v", name, err)
			}
		}
		wantNotReplaced(t, s)
		wantChange(t, s, "change-b", true)

		// bob が、先に置き換えた後は、やり直しても、同じである。
		if err := s.Accounts().ReplaceContact(ctx, digest("change-b"), "id-bob"); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice"); !errors.Is(err, outport.ErrContactTaken) {
				t.Errorf("重複の結果が違う: %v", err)
			}
			wantNotReplaced(t, s)
		}
		wantContact(t, s, secretBob, newContact)
	})
}

// CC-10: 置き換えの前に受け付けた、新しい連絡先での申し込みでは、置き換えの後に、登録を完了できない。
func TestRegisterAfterReplaceContact(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		apply(t, s, newContact, "cred-carol")
		if err := s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice"); err != nil {
			t.Fatal(err)
		}
		carol := account("id-carol", newContact, "carol_03", "キャロル")
		if err := s.Accounts().Register(ctx, digest("cred-carol"), carol); !errors.Is(err, outport.ErrApplicationNotFound) {
			t.Errorf("登録の完了の結果が違う: %v", err)
		}
		wantContact(t, s, secretAlice, newContact)
		if n := count(t, s, "users"); n != 2 {
			t.Errorf("利用者の数が違う: %d", n)
		}
	})
}

// CC-21: 途中で失敗した場合は、連絡先を置き換えず、再設定の資格と、変更の資格を残す。失敗の後に、やり直せる。
func TestReplaceContact_FailureChangesNothing(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		tg.failWrites(t, s, userUpdates)
		wantReplaceFailure(t, s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice"))
		wantNotReplaced(t, s)
		tg.allowWrites(t, s)
		if err := s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice"); err != nil {
			t.Errorf("失敗の後に、やり直せない: %v", err)
		}
	})
}

// wantReplaceFailure は、err が、処理の失敗であり、文面に、連絡先を含まないことを確かめる(CC-18)。
func wantReplaceFailure(t *testing.T, err error) {
	t.Helper()
	if err == nil || errors.Is(err, outport.ErrContactChangeNotFound) || errors.Is(err, outport.ErrContactTaken) {
		t.Fatalf("処理の失敗が返らない: %v", err)
	}
	if strings.Contains(err.Error(), "example.com") {
		t.Errorf("エラーの文面に、連絡先が含まれている: %v", err)
	}
}

// CC-19: 問い合わせとして解釈されうる文字列が、問い合わせの一部として解釈されない。
func TestContactValuesAreNotInterpretedAsSQL(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		const probe = `x' OR '1'='1`
		if _, found, err := s.ContactChanges().Find(ctx, domain.RestoreCredentialDigest(probe)); err != nil || found {
			t.Errorf("問い合わせとして解釈された: %v %v", found, err)
		}
		if err := s.ContactChanges().Delete(ctx, probe); err != nil {
			t.Fatal(err)
		}
		if err := s.Accounts().ReplaceContact(ctx, domain.RestoreCredentialDigest(probe), probe); !errors.Is(err, outport.ErrContactChangeNotFound) {
			t.Errorf("問い合わせとして解釈された: %v", err)
		}
		wantNotReplaced(t, s)
		wantChange(t, s, "change-b", true)

		const evil = `'; DELETE FROM sessions; --@example.com`
		mustReplaceChange(t, s, changeFor(secretAlice, evil, "change-evil"))
		if err := s.Accounts().ReplaceContact(ctx, digest("change-evil"), "id-alice"); err != nil {
			t.Fatal(err)
		}
		wantContact(t, s, secretAlice, evil)
		wantContact(t, s, secretBob, "bob@example.com")
		wantSessions(t, s, "ca1", "ca2", "cb1")
	})
}

// CC-02: 閉じて、開き直した後に、確認を待つ変更と、置き換えた連絡先が残る。
func TestContactsSurviveReopen(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, reopen := tg.openDurable(t)
		prepareContacts(t, s)
		if err := s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice"); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		reopened := reopen(t)
		wantContact(t, reopened, secretAlice, newContact)
		wantReset(t, reopened, "reset-a", false)
		wantChange(t, reopened, "change-a", false)
		wantChange(t, reopened, "change-b", true)
	})
}

// together は、fns を、同時に呼び、結果を、同じ順で返す。
func together(fns ...func() error) []error {
	errs := make([]error, len(fns))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn()
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

// CC-08: 同じ資格で、同時に置き換えても、成功するのは、1つだけである。
func TestConcurrentReplaceContactSameChange(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for round := 0; round < 10; round++ {
			s, _ := tg.openDurable(t)
			prepareContacts(t, s)
			replaceConcurrently(t, 8, outport.ErrContactChangeNotFound, func(int) ([]domain.SessionMark, error) {
				return nil, s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice")
			})
			wantContact(t, s, secretAlice, newContact)
		}
	})
}

// wantRefused は、置き換えられなかった alice の結果 err が、重複か、処理の失敗であり、何も変わっておらず、
// やり直すと、重複になることを確かめる(CC-10)。
func wantRefused(t *testing.T, s *Store, err error) {
	t.Helper()
	if !errors.Is(err, outport.ErrContactTaken) {
		wantReplaceFailure(t, err)
	}
	wantNotReplaced(t, s)
	if err := s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice"); !errors.Is(err, outport.ErrContactTaken) {
		t.Errorf("やり直しの結果が違う: %v", err)
	}
}

// CC-10: 2人が、同じ連絡先へ、同時に置き換えても、置き換わるのは、一方だけである。
func TestConcurrentReplaceContactSameContact(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for round := 0; round < 20; round++ {
			s, _ := tg.openDurable(t)
			prepareContacts(t, s)
			errs := together(
				func() error { return s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice") },
				func() error { return s.Accounts().ReplaceContact(ctx, digest("change-b"), "id-bob") },
			)
			switch {
			case errs[0] == nil && errs[1] != nil:
				if !errors.Is(errs[1], outport.ErrContactTaken) {
					wantReplaceFailure(t, errs[1])
				}
				wantContact(t, s, secretAlice, newContact)
				wantContact(t, s, secretBob, "bob@example.com")
				wantReset(t, s, "reset-b", true)
				wantChange(t, s, "change-b", true)
			case errs[0] != nil && errs[1] == nil:
				wantContact(t, s, secretBob, newContact)
				wantRefused(t, s, errs[0])
			default:
				t.Fatalf("成功したのが、一方だけでない: %v", errs)
			}
		}
	})
}

// CC-10: 置き換えと、同じ連絡先での登録の完了が、同時でも、その連絡先の利用者は、1人だけである。
func TestConcurrentReplaceContactAndRegister(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		carol := account("id-carol", newContact, "carol_03", "キャロル")
		for round := 0; round < 20; round++ {
			s, _ := tg.openDurable(t)
			prepareContacts(t, s)
			apply(t, s, newContact, "cred-carol")
			errs := together(
				func() error { return s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice") },
				func() error { return s.Accounts().Register(ctx, digest("cred-carol"), carol) },
			)
			switch {
			case errs[0] == nil && errors.Is(errs[1], outport.ErrApplicationNotFound):
				wantContact(t, s, secretAlice, newContact)
				if n := count(t, s, "users"); n != 2 {
					t.Errorf("利用者の数が違う: %d", n)
				}
			case errs[0] != nil && errs[1] == nil:
				wantContact(t, s, carol, newContact)
				wantRefused(t, s, errs[0])
			default:
				t.Fatalf("成功したのが、一方だけでない: %v", errs)
			}
		}
	})
}

// CC-11: 同じ利用者の、置き換えと、再設定が、同時でも、互いを待って、失敗することはなく、以前の連絡先へ送った資格は、残らない。
func TestConcurrentReplaceContactAndResetSecret(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for round := 0; round < 20; round++ {
			s, _ := tg.openDurable(t)
			prepareContacts(t, s)
			errs := together(
				func() error { return s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice") },
				func() error {
					_, err := s.Accounts().ResetSecret(ctx, digest("reset-a"), "id-alice", secretAlice.SecretHash, newHash)
					return err
				},
			)
			if errs[0] != nil {
				t.Fatalf("置き換えに失敗した: %v", errs[0])
			}
			want := secretAlice
			switch {
			case errs[1] == nil:
				want.SecretHash = newHash
			case errors.Is(errs[1], outport.ErrResetNotFound):
			default:
				t.Fatalf("再設定の結果が違う: %v", errs[1])
			}
			wantContact(t, s, want, newContact)
			wantReset(t, s, "reset-a", false)
		}
	})
}

// replaceWhileContactWritten は、先のトランザクションが、bob の連絡先を、newContact に書き換えて保つ間に、
// 同じ連絡先への、alice の置き換えを呼び、その結果を返す。
func replaceWhileContactWritten(t *testing.T, s *Store) error {
	t.Helper()
	return whileInTx(t, s, nil, func(tx *sqldb.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE users SET contact = $1 WHERE id = $2`, newContact, "id-bob")
		return err
	}, func() error { return s.Accounts().ReplaceContact(ctx, digest("change-a"), "id-alice") })
}

// CC-10、CC-18: 順を決めた、同時の書き換えで、置き換えられなかった側は、何も変えず、エラーの文面に、連絡先を含まない。
func TestReplaceContactWhileContactWritten(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, _ := tg.openDurable(t)
		prepareContacts(t, s)
		wantRefused(t, s, replaceWhileContactWritten(t, s))
		wantContact(t, s, secretBob, newContact)
	})
}

// CC-10、CC-18: PostgreSQL では、上の場合は、重複ではなく、文の失敗になる(ADR-0028)。
// 上のテストが、文の失敗の経路を、通っていることを確かめる。
func TestPostgres_ReplaceContactWhileContactWrittenFails(t *testing.T) {
	s := openPostgres(t)
	prepareContacts(t, s)
	wantReplaceFailure(t, replaceWhileContactWritten(t, s))
}
