package sqlstore

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// プロフィールの書き換えと、更新の日時の、出力ポートの約束を確かめる。保管先の用意は、targets_test.go にある。

// newHandle は、2人が求める、新しい識別名。
const newHandle = "wanted_99"

// edited は、a の、プロフィールを書き換えた後の値を作る。
func edited(a domain.Account, handle, displayName string, at time.Time) domain.Account {
	a.User.Handle = domain.RestoreHandle(handle)
	a.User.DisplayName = domain.RestoreDisplayName(displayName)
	a.User.UpdatedAt = at
	return a
}

// wantProfile は、want のプロフィールが、どちらの引き方でも引け、連絡先と秘密が、want のままであることを確かめる。
func wantProfile(t *testing.T, s *Store, want domain.Account) {
	t.Helper()
	wantHash(t, s, want, want.SecretHash)
	if got, found, err := s.Users().FindByHandle(ctx, want.User.Handle); err != nil || !found || got != want.User {
		t.Errorf("識別名で引いた利用者が違う: got %+v(%v %v), want %+v", got, found, err, want.User)
	}
}

// updateAlice は、alice の識別名を newHandle に、表示名も合わせて書き換える。
func updateAlice(s *Store) error {
	return s.Users().UpdateProfile(ctx, edited(secretAlice, newHandle, "求めた表示名", t0).User)
}

// wantProfileFailure は、err が、処理の失敗であり、文面に、識別名と表示名を含まないことを確かめる(PF-16)。
func wantProfileFailure(t *testing.T, err error) {
	t.Helper()
	if err == nil || errors.Is(err, outport.ErrHandleTaken) {
		t.Fatalf("処理の失敗が返らない: %v", err)
	}
	for _, value := range []string{newHandle, "求めた表示名", "alice_01", "アリス"} {
		if strings.Contains(err.Error(), value) {
			t.Errorf("エラーの文面に、識別名、または、表示名が含まれている: %v", err)
		}
	}
}

// wantProfileRefused は、書き換えられなかった alice の結果 err が、重複か、処理の失敗であり、何も変わっておらず、
// やり直すと、重複になることを確かめる(PF-04)。
func wantProfileRefused(t *testing.T, s *Store, err error) {
	t.Helper()
	if !errors.Is(err, outport.ErrHandleTaken) {
		wantProfileFailure(t, err)
	}
	wantProfile(t, s, secretAlice)
	if err := updateAlice(s); !errors.Is(err, outport.ErrHandleTaken) {
		t.Errorf("やり直しの結果が違う: %v", err)
	}
	wantProfile(t, s, secretAlice)
}

// PF-01、PF-02、PF-16: 3つの値を、ともに書き換え、ほかを変えない。以前の識別名では引けず、以前の値は、利用者の表に残らない。
// 以前の識別名は、ほかの利用者の変更と、登録の完了に、すぐに使え、空いていれば、戻せる。
func TestUpdateProfile(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		after := edited(secretAlice, "alice_new", "ありす", t0.Add(123*time.Millisecond))
		if err := s.Users().UpdateProfile(ctx, after.User); err != nil {
			t.Fatal(err)
		}
		wantProfile(t, s, after)
		wantProfile(t, s, secretBob)
		wantSessions(t, s, "ca1", "ca2", "cb1")
		wantReset(t, s, "reset-a", true)
		wantChange(t, s, "change-a", true)
		if _, found, err := s.Users().FindByHandle(ctx, secretAlice.User.Handle); err != nil || found {
			t.Errorf("以前の識別名で、引けた: %v %v", found, err)
		}
		var old int
		if _, err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE handle = $1 OR display_name = $2`,
			secretAlice.User.Handle.String(), secretAlice.User.DisplayName.String()).Scan(&old); err != nil || old != 0 {
			t.Errorf("以前の値が、残っている: %d %v", old, err)
		}

		// 以前の識別名を、bob が使い、手放した後に、登録の完了が使う。
		bob := edited(secretBob, "alice_01", "ボブ", t0)
		if err := s.Users().UpdateProfile(ctx, bob.User); err != nil {
			t.Fatal(err)
		}
		wantProfile(t, s, bob)
		if err := s.Users().UpdateProfile(ctx, edited(secretBob, "bob_02", "ボブ", t0).User); err != nil {
			t.Fatal(err)
		}
		register(t, s, account("id-carol", "carol@example.com", "alice_01", "キャロル"))

		// 空いた識別名に、戻せる。
		if err := s.Users().UpdateProfile(ctx, edited(secretAlice, "alice_02", "アリス", t0).User); err != nil {
			t.Fatal(err)
		}
		if err := s.Users().UpdateProfile(ctx, after.User); err != nil {
			t.Fatal(err)
		}
		wantProfile(t, s, after)
	})
}

// PF-04: ほかの利用者の識別名と、行のない利用者では、何も変えない。自分の、今の識別名は、重複に当たらない。同じ表示名は、使える。
func TestUpdateProfile_HandleTaken(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)
		if err := s.Users().UpdateProfile(ctx, edited(secretAlice, "bob_02", "ありす", t0).User); !errors.Is(err, outport.ErrHandleTaken) {
			t.Errorf("重複の結果が違う: %v", err)
		}
		nobody := account("id-nobody", "nobody@example.com", newHandle, "いない")
		if err := s.Users().UpdateProfile(ctx, nobody.User); !errors.Is(err, outport.ErrHandleTaken) {
			t.Errorf("行のない利用者の結果が違う: %v", err)
		}
		wantProfile(t, s, secretAlice)
		wantProfile(t, s, secretBob)
		if n := count(t, s, "users"); n != 2 {
			t.Errorf("利用者の数が違う: %d", n)
		}

		sameName := edited(secretAlice, "alice_01", "ボブ", t0)
		if err := s.Users().UpdateProfile(ctx, sameName.User); err != nil {
			t.Fatal(err)
		}
		wantProfile(t, s, sameName)
	})
}

// ADR-0029: 更新の日時は、渡された時刻のままとし、保管されている値と、比べない。
func TestUpdateProfile_StoresGivenTime(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		register(t, s, secretAlice)
		for i, at := range []time.Time{t0, t0, t0.Add(-time.Hour), t0.Add(time.Millisecond)} {
			want := edited(secretAlice, "alice_01", fmt.Sprintf("アリス%d", i), at)
			if err := s.Users().UpdateProfile(ctx, want.User); err != nil {
				t.Fatal(err)
			}
			wantProfile(t, s, want)
		}
	})
}

// 利用者を返す操作は、すべて、保管されている更新の日時を入れる。変更していない利用者では、1970-01-01 00:00:00 である(ADR-0029)。
func TestUserUpdatedAtIsReturnedByEveryOperation(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)
		mustSave(t, s, draft(t, "id-alice", "id-bob", 1, "本文"))
		after := edited(secretAlice, "alice_new", "ありす", t0.Add(456*time.Millisecond))
		if err := s.Users().UpdateProfile(ctx, after.User); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			user       domain.Account
			partner    domain.UserID
			credential string
		}{
			{after, "id-bob", "ca1"},
			{secretBob, "id-alice", "cb1"},
		} {
			want := tc.user.User
			check := func(name string, got domain.User, found bool, err error) {
				t.Helper()
				if err != nil || !found || got != want {
					t.Errorf("%s: 返った利用者が違う: got %+v(%v %v), want %+v", name, got, found, err, want)
				}
			}
			user, found, err := s.Users().Find(ctx, want.ID)
			check("Users.Find", user, found, err)
			user, found, err = s.Users().FindByHandle(ctx, want.Handle)
			check("Users.FindByHandle", user, found, err)
			a, found, err := s.Accounts().Find(ctx, want.ID)
			check("Accounts.Find", a.User, found, err)
			a, found, err = s.Accounts().FindByContact(ctx, tc.user.Contact)
			check("Accounts.FindByContact", a.User, found, err)
			session, found, err := s.Sessions().Find(ctx, digest(tc.credential))
			check("Sessions.Find", session.User, found, err)
			session, found, err = s.Sessions().Delete(ctx, digest(tc.credential))
			check("Sessions.Delete", session.User, found, err)
			convs, err := s.Conversations().List(ctx, tc.partner, nil, 10)
			if len(convs) != 1 {
				t.Fatalf("一覧の件数が違う: %d %v", len(convs), err)
			}
			check("Conversations.List", convs[0].Partner, true, err)
		}
	})
}

// PF-16、PF-19: 失敗した場合は、何も変えない。エラーの文面に、識別名と表示名を含まない。失敗の後に、やり直せる。
func TestUpdateProfile_FailureChangesNothing(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)
		tg.failWrites(t, s, userUpdates)
		wantProfileFailure(t, updateAlice(s))
		wantProfile(t, s, secretAlice)
		tg.allowWrites(t, s)
		if err := updateAlice(s); err != nil {
			t.Errorf("失敗の後に、やり直せない: %v", err)
		}
	})
}

// PF-17: 問い合わせとして解釈されうる文字列が、問い合わせの一部として解釈されない。
func TestProfileValuesAreNotInterpretedAsSQL(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)
		evil := edited(secretAlice, `x', display_name = 'y`, `'; DELETE FROM sessions; --`, t0)
		if err := s.Users().UpdateProfile(ctx, evil.User); err != nil {
			t.Fatal(err)
		}
		wantProfile(t, s, evil)
		probe := evil.User
		probe.ID = `x' OR '1'='1`
		if err := s.Users().UpdateProfile(ctx, probe); !errors.Is(err, outport.ErrHandleTaken) {
			t.Errorf("問い合わせとして解釈された: %v", err)
		}
		wantProfile(t, s, evil)
		wantProfile(t, s, secretBob)
		wantSessions(t, s, "ca1", "ca2", "cb1")
	})
}

// PF-01: 閉じて、開き直した後に、書き換えたプロフィールと、更新の日時が残る。
func TestProfileSurvivesReopen(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, reopen := tg.openDurable(t)
		prepareSecrets(t, s)
		after := edited(secretAlice, "alice_new", "ありす", t0)
		if err := s.Users().UpdateProfile(ctx, after.User); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		reopened := reopen(t)
		wantProfile(t, reopened, after)
		wantProfile(t, reopened, secretBob)
	})
}

// PF-07: 同じ利用者の、同時の書き換えは、どれも成功し、残るのは、どれか1つの呼び出しの、3つの値の組である。
func TestConcurrentUpdateProfileSameUser(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for round := 0; round < 10; round++ {
			s, _ := tg.openDurable(t)
			register(t, s, secretAlice)
			candidates := map[domain.User]bool{}
			var fns []func() error
			for i := range 8 {
				user := edited(secretAlice, fmt.Sprintf("alice_%d", i), fmt.Sprintf("アリス%d", i), t0.Add(time.Duration(i)*time.Second)).User
				candidates[user] = true
				fns = append(fns, func() error { return s.Users().UpdateProfile(ctx, user) })
			}
			if err := errors.Join(together(fns...)...); err != nil {
				t.Fatal(err)
			}
			if got, found, err := s.Users().Find(ctx, "id-alice"); err != nil || !found || !candidates[got] {
				t.Fatalf("残った値が、1つの呼び出しの組でない: %+v %v %v", got, found, err)
			}
		}
	})
}

// PF-04: 2人が、同じ識別名へ、同時に書き換えても、書き換わるのは、一方だけである。
func TestConcurrentUpdateProfileSameHandle(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		bob := edited(secretBob, newHandle, "ぼぶ", t0)
		for round := 0; round < 20; round++ {
			s, _ := tg.openDurable(t)
			prepareSecrets(t, s)
			errs := together(
				func() error { return updateAlice(s) },
				func() error { return s.Users().UpdateProfile(ctx, bob.User) },
			)
			switch {
			case errs[0] == nil && errs[1] != nil:
				if !errors.Is(errs[1], outport.ErrHandleTaken) {
					wantProfileFailure(t, errs[1])
				}
				wantProfile(t, s, edited(secretAlice, newHandle, "求めた表示名", t0))
				wantProfile(t, s, secretBob)
			case errs[0] != nil && errs[1] == nil:
				wantProfile(t, s, bob)
				wantProfileRefused(t, s, errs[0])
			default:
				t.Fatalf("成功したのが、一方だけでない: %v", errs)
			}
		}
	})
}

// PF-04: 書き換えと、同じ識別名での登録の完了が、同時でも、その識別名の利用者は、1人だけである。
func TestConcurrentUpdateProfileAndRegister(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		carol := account("id-carol", "carol@example.com", newHandle, "キャロル")
		for round := 0; round < 20; round++ {
			s, _ := tg.openDurable(t)
			prepareSecrets(t, s)
			apply(t, s, "carol@example.com", "cred-carol")
			errs := together(
				func() error { return updateAlice(s) },
				func() error { return s.Accounts().Register(ctx, digest("cred-carol"), carol) },
			)
			switch {
			case errs[0] == nil && errors.Is(errs[1], outport.ErrHandleTaken):
				wantProfile(t, s, edited(secretAlice, newHandle, "求めた表示名", t0))
				if n := count(t, s, "users"); n != 2 {
					t.Errorf("利用者の数が違う: %d", n)
				}
				if _, found, err := s.Applications().Find(ctx, digest("cred-carol")); err != nil || !found {
					t.Errorf("重複で拒否された申し込みが、消えた: %v %v", found, err)
				}
			case errs[0] != nil && errs[1] == nil:
				wantProfile(t, s, carol)
				wantProfileRefused(t, s, errs[0])
			default:
				t.Fatalf("成功したのが、一方だけでない: %v", errs)
			}
		}
	})
}

// updateWhileHandleWritten は、先のトランザクションが、bob の識別名を、newHandle に書き換えて保つ間に、
// 同じ識別名への、alice の書き換えを呼び、その結果を返す。
func updateWhileHandleWritten(t *testing.T, s *Store) error {
	t.Helper()
	return whileInTx(t, s, nil, func(tx *sqldb.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE users SET handle = $1 WHERE id = $2`, newHandle, "id-bob")
		return err
	}, func() error { return updateAlice(s) })
}

// PF-04、PF-16: 順を決めた、同時の書き換えで、書き換えられなかった側は、何も変えず、エラーの文面に、識別名と表示名を含まない。
func TestUpdateProfileWhileHandleWritten(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, _ := tg.openDurable(t)
		prepareSecrets(t, s)
		wantProfileRefused(t, s, updateWhileHandleWritten(t, s))
	})
}

// PF-04、PF-16: PostgreSQL では、上の場合は、重複ではなく、文の失敗になる(ADR-0029)。
// 上のテストが、文の失敗の経路を、通っていることを確かめる。
func TestPostgres_UpdateProfileWhileHandleWrittenFails(t *testing.T) {
	s := openPostgres(t)
	prepareSecrets(t, s)
	wantProfileFailure(t, updateWhileHandleWritten(t, s))
}

// ADR-0029: 更新の日時の列がない、既にある利用者の表に、開いた時点で、列を加える。既にある行は、残り、値は、0 になる。
// もう1度開いても、書き換えた値は、変わらない。
func TestPostgres_AddsProfileUpdatedAtColumn(t *testing.T) {
	s := openPostgres(t)
	// 後の失敗で、列がないまま残っても、次に開いた時点で、加わる。
	if _, err := s.db.Exec(ctx, `ALTER TABLE users DROP COLUMN profile_updated_at_ms`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO users (id, contact, handle, display_name, secret_hash) VALUES ($1, $2, $3, $4, $5)`,
		string(secretAlice.User.ID), secretAlice.Contact.String(), secretAlice.User.Handle.String(),
		secretAlice.User.DisplayName.String(), secretAlice.SecretHash.String()); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := connectPostgres(t)
	wantProfile(t, reopened, secretAlice)
	after := edited(secretAlice, "alice_new", "ありす", t0)
	if err := reopened.Users().UpdateProfile(ctx, after.User); err != nil {
		t.Fatal(err)
	}
	wantProfile(t, connectPostgres(t), after)
}
