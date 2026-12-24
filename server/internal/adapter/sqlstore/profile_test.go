package sqlstore

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// プロフィールの保存(ReplaceProfile)と、番号の、出力ポートの約束を確かめる。保管先の用意は、targets_test.go にある。

// 保存で使う値。どちらも、prepareContacts の利用者は、使っていない。
const (
	newHandle      = "new_handle"
	newDisplayName = "新しい名前"
)

// saveProfile は、a のプロフィールの保存を呼ぶ。
func saveProfile(s *Store, a domain.Account, handle, displayName string) (int64, error) {
	return s.Accounts().ReplaceProfile(ctx, a.User.ID, domain.RestoreHandle(handle), domain.RestoreDisplayName(displayName))
}

func mustSaveProfile(t *testing.T, s *Store, a domain.Account, handle, displayName string) int64 {
	t.Helper()
	seq, err := saveProfile(s, a, handle, displayName)
	if err != nil {
		t.Fatal(err)
	}
	return seq
}

// withProfile は、a の、プロフィールと番号だけを替えたものを返す。
func withProfile(a domain.Account, handle, displayName string, seq int64) domain.Account {
	a.User.Handle, a.User.DisplayName, a.User.ProfileSeq = domain.RestoreHandle(handle), domain.RestoreDisplayName(displayName), seq
	return a
}

// wantAccount は、保管されているアカウントが、プロフィール、番号、連絡先、秘密を含めて、want であることを確かめる。
func wantAccount(t *testing.T, s *Store, want domain.Account) {
	t.Helper()
	wantHash(t, s, want, want.SecretHash)
}

func wantHandle(t *testing.T, s *Store, handle string, want domain.UserID) {
	t.Helper()
	got, found, err := s.Users().FindByHandle(ctx, domain.RestoreHandle(handle))
	if err != nil || found != (want != "") || got.ID != want {
		t.Errorf("識別名 %s の利用者が違う: got %q(%v %v), want %q", handle, got.ID, found, err, want)
	}
}

// wantSaveFailure は、err が、重複でない、処理の失敗であり、文面に、識別名と表示名を含まないことを確かめる(PF-16)。
func wantSaveFailure(t *testing.T, err error) {
	t.Helper()
	if err == nil || errors.Is(err, outport.ErrHandleTaken) {
		t.Fatalf("処理の失敗が返らない: %v", err)
	}
	for _, value := range []string{newHandle, newDisplayName} {
		if strings.Contains(err.Error(), value) {
			t.Errorf("エラーの文面に、保存しようとした値が含まれている: %v", err)
		}
	}
}

// wantSaveRefused は、newHandle への、a の保存の結果 err が、重複か、処理の失敗であり、a の行が変わっておらず、
// やり直すと、重複になることを確かめる(PF-04)。
func wantSaveRefused(t *testing.T, s *Store, a domain.Account, err error) {
	t.Helper()
	if !errors.Is(err, outport.ErrHandleTaken) {
		wantSaveFailure(t, err)
	}
	wantAccount(t, s, a)
	if _, err := saveProfile(s, a, newHandle, newDisplayName); !errors.Is(err, outport.ErrHandleTaken) {
		t.Errorf("やり直しの結果が違う: %v", err)
	}
	wantAccount(t, s, a)
}

// PF-01、PF-12: 2つの項目が、ともに替わり、番号が、1つ進む。ほかの項目、ログイン状態、資格、ほかの利用者は、変わらない。
func TestReplaceProfile(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		wantAccount(t, s, secretAlice) // 登録の完了で入れた番号は、渡した値(0)である。

		if seq := mustSaveProfile(t, s, secretAlice, newHandle, newDisplayName); seq != 1 {
			t.Errorf("返った番号が違う: %d", seq)
		}
		wantAccount(t, s, withProfile(secretAlice, newHandle, newDisplayName, 1))
		wantAccount(t, s, secretBob)
		wantSessions(t, s, "ca1", "ca2", "cb1")
		wantReset(t, s, "reset-a", true)
		wantChange(t, s, "change-a", true)

		// 表示名だけ、識別名だけ、同じ値の保存も、番号を、1つ増やす。自分の今の識別名は、重複としない(PF-04)。
		for i, profile := range [][2]string{{newHandle, "表示名だけ"}, {"handle_only", "表示名だけ"}, {"handle_only", "表示名だけ"}} {
			want := int64(i) + 2
			if seq := mustSaveProfile(t, s, secretAlice, profile[0], profile[1]); seq != want {
				t.Errorf("返った番号が違う: got %d, want %d", seq, want)
			}
			wantAccount(t, s, withProfile(secretAlice, profile[0], profile[1], want))
		}
	})
}

// PF-12: 登録の完了は、番号を、渡された値で入れる。
func TestRegister_StoresProfileSeq(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		a := secretAlice
		a.User.ProfileSeq = 7
		register(t, s, a)
		wantAccount(t, s, a)
	})
}

// PF-12: 利用者を引く、すべての操作が、その時点のプロフィールと番号を、ともに返す。
func TestProfileSeqIsReadWithProfile(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareSecrets(t, s)
		mustSave(t, s, draft(t, secretAlice.User.ID, secretBob.User.ID, 1, "本文"))
		mustSaveProfile(t, s, secretAlice, "alice_x", "途中の名前")
		mustSaveProfile(t, s, secretAlice, newHandle, newDisplayName)
		want := withProfile(secretAlice, newHandle, newDisplayName, 2)

		check := func(name string, got domain.User, found bool, err error) {
			t.Helper()
			if err != nil || !found || got != want.User {
				t.Errorf("%s: 返った利用者が違う: %+v %v %v", name, got, found, err)
			}
		}
		user, found, err := s.Users().Find(ctx, want.User.ID)
		check("Users.Find", user, found, err)
		user, found, err = s.Users().FindByHandle(ctx, want.User.Handle)
		check("Users.FindByHandle", user, found, err)
		account, found, err := s.Accounts().Find(ctx, want.User.ID)
		check("Accounts.Find", account.User, found, err)
		account, found, err = s.Accounts().FindByContact(ctx, want.Contact)
		check("Accounts.FindByContact", account.User, found, err)
		session, found, err := s.Sessions().Find(ctx, digest("ca1"))
		check("Sessions.Find", session.User, found, err)
		session, found, err = s.Sessions().Delete(ctx, digest("ca1"))
		check("Sessions.Delete", session.User, found, err)
		convs, err := s.Conversations().List(ctx, secretBob.User.ID, nil, 50)
		if err != nil || len(convs) != 1 {
			t.Fatalf("会話の一覧が違う: %+v %v", convs, err)
		}
		check("Conversations.List", convs[0].Partner, true, nil)
	})
}

// PF-02: 以前の識別名では、引けない。以前の識別名は、待たずに、ほかの利用者の保存と、登録の完了が使える。元の識別名に戻せる。
func TestReplaceProfile_ReleasesOldHandle(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		aliceHandle, bobHandle := secretAlice.User.Handle.String(), secretBob.User.Handle.String()

		mustSaveProfile(t, s, secretAlice, newHandle, newDisplayName)
		wantHandle(t, s, aliceHandle, "")
		wantHandle(t, s, newHandle, secretAlice.User.ID)

		mustSaveProfile(t, s, secretAlice, aliceHandle, newDisplayName)
		wantHandle(t, s, newHandle, "")
		wantHandle(t, s, aliceHandle, secretAlice.User.ID)

		mustSaveProfile(t, s, secretAlice, newHandle, newDisplayName)
		mustSaveProfile(t, s, secretBob, aliceHandle, newDisplayName) // 同じ表示名は、保存できる(PF-04)。
		wantHandle(t, s, aliceHandle, secretBob.User.ID)
		register(t, s, account("id-carol", "carol@example.com", bobHandle, "キャロル"))
		wantHandle(t, s, bobHandle, "id-carol")
	})
}

// PF-04: ほかの利用者の識別名は、重複であり、表示名も、番号も、変わらない。利用者の行がない場合も、同じ結果である。
func TestReplaceProfile_HandleTakenChangesNothing(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		if _, err := saveProfile(s, secretAlice, secretBob.User.Handle.String(), newDisplayName); !errors.Is(err, outport.ErrHandleTaken) {
			t.Errorf("重複の結果が違う: %v", err)
		}
		nobody := account("id-nobody", "nobody@example.com", "nobody", "居ない")
		if _, err := saveProfile(s, nobody, newHandle, newDisplayName); !errors.Is(err, outport.ErrHandleTaken) {
			t.Errorf("行がない場合の結果が違う: %v", err)
		}
		wantAccount(t, s, secretAlice)
		wantAccount(t, s, secretBob)
		if n := count(t, s, "users"); n != 2 {
			t.Errorf("利用者の数が違う: %d", n)
		}
	})
}

// PF-19: 書き換えが失敗した場合は、行が変わらない。失敗の後に、やり直せる。
func TestReplaceProfile_FailureChangesNothing(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		tg.failWrites(t, s, userUpdates)
		_, err := saveProfile(s, secretAlice, newHandle, newDisplayName)
		wantSaveFailure(t, err)
		wantAccount(t, s, secretAlice)
		tg.allowWrites(t, s)
		if seq := mustSaveProfile(t, s, secretAlice, newHandle, newDisplayName); seq != 1 {
			t.Errorf("失敗の後の番号が違う: %d", seq)
		}
	})
}

// PF-17: 問い合わせとして解釈されうる文字列を、そのまま保存し、引ける。
func TestProfileValuesAreNotInterpretedAsSQL(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s := tg.open(t)
		prepareContacts(t, s)
		const evilHandle, evilName = `x' OR '1'='1`, `'; DELETE FROM sessions; UPDATE users SET handle = 'x'; --`
		mustSaveProfile(t, s, secretAlice, evilHandle, evilName)
		wantAccount(t, s, withProfile(secretAlice, evilHandle, evilName, 1))
		wantHandle(t, s, evilHandle, secretAlice.User.ID)

		probe := account(evilHandle, "probe@example.com", "probe", "")
		if _, err := saveProfile(s, probe, newHandle, newDisplayName); !errors.Is(err, outport.ErrHandleTaken) {
			t.Errorf("問い合わせとして解釈された: %v", err)
		}
		wantAccount(t, s, secretBob)
		wantSessions(t, s, "ca1", "ca2", "cb1")
	})
}

// PF-01: 閉じて、開き直した後に、保存したプロフィールと番号が残り、番号は、続きから進む。
func TestProfilesSurviveReopen(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, reopen := tg.openDurable(t)
		prepareContacts(t, s)
		mustSaveProfile(t, s, secretAlice, newHandle, newDisplayName)
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		reopened := reopen(t)
		wantAccount(t, reopened, withProfile(secretAlice, newHandle, newDisplayName, 1))
		if seq := mustSaveProfile(t, reopened, secretAlice, newHandle, newDisplayName); seq != 2 {
			t.Errorf("開き直した後の番号が違う: %d", seq)
		}
	})
}

// PF-04: 2人が、同じ識別名へ、同時に保存しても、保存されるのは、一方だけである。
func TestConcurrentReplaceProfileSameHandle(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for range 20 {
			s, _ := tg.openDurable(t)
			prepareContacts(t, s)
			save := func(a domain.Account) func() error {
				return func() error { _, err := saveProfile(s, a, newHandle, newDisplayName); return err }
			}
			errs := together(save(secretAlice), save(secretBob))
			winner, loser, err := secretAlice, secretBob, errs[1]
			if errs[0] != nil {
				winner, loser, err = secretBob, secretAlice, errs[0]
			}
			if (errs[0] == nil) == (errs[1] == nil) {
				t.Fatalf("成功したのが、一方だけでない: %v", errs)
			}
			wantAccount(t, s, withProfile(winner, newHandle, newDisplayName, 1))
			wantSaveRefused(t, s, loser, err)
		}
	})
}

// PF-04: 保存と、同じ識別名での登録の完了が、同時でも、その識別名の利用者は、1人だけである。
func TestConcurrentReplaceProfileAndRegister(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		carol := account("id-carol", "carol@example.com", newHandle, "キャロル")
		for range 20 {
			s, _ := tg.openDurable(t)
			prepareContacts(t, s)
			apply(t, s, "carol@example.com", "cred-carol")
			errs := together(
				func() error { _, err := saveProfile(s, secretAlice, newHandle, newDisplayName); return err },
				func() error { return s.Accounts().Register(ctx, digest("cred-carol"), carol) },
			)
			switch {
			case errs[0] == nil && errors.Is(errs[1], outport.ErrHandleTaken):
				wantHandle(t, s, newHandle, secretAlice.User.ID)
				if n := count(t, s, "users"); n != 2 {
					t.Errorf("利用者の数が違う: %d", n)
				}
			case errs[0] != nil && errs[1] == nil:
				wantAccount(t, s, carol)
				wantSaveRefused(t, s, secretAlice, errs[0])
			default:
				t.Fatalf("成功したのが、一方だけでない: %v", errs)
			}
		}
	})
}

// PF-07: 同じ利用者の、異なる値での、同時の保存で、残るのは、番号の大きい方の、1つの呼び出しの組であり、番号は、2つ進む。
func TestConcurrentReplaceProfileSameUser(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		for range 20 {
			s, _ := tg.openDurable(t)
			prepareContacts(t, s)
			profiles := [2][2]string{{"first_handle", "1つ目"}, {"second_handle", "2つ目"}}
			var seqs [2]int64
			save := func(i int) func() error {
				return func() (err error) {
					seqs[i], err = saveProfile(s, secretAlice, profiles[i][0], profiles[i][1])
					return err
				}
			}
			if err := errors.Join(together(save(0), save(1))...); err != nil {
				t.Fatal(err)
			}
			if sorted := slices.Sorted(slices.Values(seqs[:])); !slices.Equal(sorted, []int64{1, 2}) {
				t.Fatalf("返った番号が違う: %v", seqs)
			}
			last := profiles[slices.Index(seqs[:], 2)]
			wantAccount(t, s, withProfile(secretAlice, last[0], last[1], 2))
		}
	})
}

// userWrites は、alice の行を書く、利用者の排他を通す操作と、それが書き換えた後のアカウント。
var userWrites = []struct {
	name string
	run  func(s *Store) error
	want func() domain.Account
}{
	{"ReplaceContact", func(s *Store) error {
		return s.Accounts().ReplaceContact(ctx, digest("change-a"), secretAlice.User.ID)
	}, func() domain.Account {
		a := secretAlice
		a.Contact = domain.RestoreContact(newContact)
		return a
	}},
	{"ChangeSecret", func(s *Store) error {
		_, err := s.Accounts().ChangeSecret(ctx, secretAlice.User.ID, secretAlice.SecretHash, newHash, digest("ca1"))
		return err
	}, aliceWithNewHash},
	{"ResetSecret", func(s *Store) error {
		_, err := s.Accounts().ResetSecret(ctx, digest("reset-a"), secretAlice.User.ID, secretAlice.SecretHash, newHash)
		return err
	}, aliceWithNewHash},
}

func aliceWithNewHash() domain.Account {
	a := secretAlice
	a.SecretHash = newHash
	return a
}

// PF-01、PF-19: 同じ利用者の、保存と、排他を通す操作が、同時でも、互いの書き込みは失われず、互いを待って失敗することもない(ADR-0029)。
func TestConcurrentReplaceProfileAndUserWrites(t *testing.T) {
	for _, write := range userWrites {
		t.Run(write.name, func(t *testing.T) {
			onEachStore(t, func(t *testing.T, tg target) {
				for range 15 {
					s, _ := tg.openDurable(t)
					prepareContacts(t, s)
					if err := errors.Join(together(
						func() error { _, err := saveProfile(s, secretAlice, newHandle, newDisplayName); return err },
						func() error { return write.run(s) },
					)...); err != nil {
						t.Fatal(err)
					}
					wantAccount(t, s, withProfile(write.want(), newHandle, newDisplayName, 1))
				}
			})
		})
	}
}

// PF-01、PF-19: 上と同じことを、順を決めて確かめる。先の書き込みの完了を待った、後の書き込みは、先の書き込みを、消さない。
func TestReplaceProfileAndUserWritesInOrder(t *testing.T) {
	saveInTx := func(tx *sqldb.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE users SET handle = $2, display_name = $3, profile_seq = profile_seq + 1 WHERE id = $1`,
			string(secretAlice.User.ID), newHandle, newDisplayName)
		return err
	}
	for _, write := range userWrites {
		t.Run("保存の後に、"+write.name, func(t *testing.T) {
			onEachStore(t, func(t *testing.T, tg target) {
				s, _ := tg.openDurable(t)
				prepareContacts(t, s)
				if err := whileInTx(t, s, nil, saveInTx, func() error { return write.run(s) }); err != nil {
					t.Fatal(err)
				}
				wantAccount(t, s, withProfile(write.want(), newHandle, newDisplayName, 1))
			})
		})
	}
	t.Run("秘密の置き換えの後に、保存", func(t *testing.T) {
		onEachStore(t, func(t *testing.T, tg target) {
			s, _ := tg.openDurable(t)
			prepareContacts(t, s)
			if err := whileInTx(t, s, nil, func(tx *sqldb.Tx) error {
				_, err := resetSecret(ctx, tx, digest("reset-a"), secretAlice.User.ID, secretAlice.SecretHash, newHash)
				return err
			}, func() error { _, err := saveProfile(s, secretAlice, newHandle, newDisplayName); return err }); err != nil {
				t.Fatal(err)
			}
			wantAccount(t, s, withProfile(aliceWithNewHash(), newHandle, newDisplayName, 1))
		})
	})
}

// saveWhileHandleWritten は、先のトランザクションが、write で、newHandle を書いて保つ間に、同じ識別名への、alice の保存を呼び、その結果を返す。
func saveWhileHandleWritten(t *testing.T, s *Store, write func(tx *sqldb.Tx) error) error {
	t.Helper()
	return whileInTx(t, s, nil, write, func() error { _, err := saveProfile(s, secretAlice, newHandle, newDisplayName); return err })
}

// handleWrites は、newHandle を書く、先の書き込み。bob の保存と、carol の登録の完了に当たる。
var handleWrites = map[string]func(tx *sqldb.Tx) error{
	"保存": func(tx *sqldb.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE users SET handle = $1 WHERE id = $2`, newHandle, string(secretBob.User.ID))
		return err
	},
	"登録の完了": func(tx *sqldb.Tx) error {
		_, err := tx.Exec(ctx, `
INSERT INTO users (id, contact, handle, display_name, profile_seq, secret_hash) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT DO NOTHING`, "id-carol", "carol@example.com", newHandle, "キャロル", 0, "hash")
		return err
	},
}

// PF-04、PF-16: 順を決めた、同時の書き込みで、保存できなかった側は、何も変えず、エラーの文面に、値を含まない。
func TestReplaceProfileWhileHandleWritten(t *testing.T) {
	for name, write := range handleWrites {
		t.Run(name, func(t *testing.T) {
			onEachStore(t, func(t *testing.T, tg target) {
				s, _ := tg.openDurable(t)
				prepareContacts(t, s)
				wantSaveRefused(t, s, secretAlice, saveWhileHandleWritten(t, s, write))
			})
		})
	}
}

// PF-04、PF-16: PostgreSQL では、上の場合は、重複ではなく、文の失敗になる(ADR-0029)。
// 上のテストが、文の失敗の経路を、通っていることを確かめる。
func TestPostgres_ReplaceProfileWhileHandleWrittenFails(t *testing.T) {
	for name, write := range handleWrites {
		t.Run(name, func(t *testing.T) {
			s := openPostgres(t)
			prepareContacts(t, s)
			wantSaveFailure(t, saveWhileHandleWritten(t, s, write))
		})
	}
}

// PF-04: 保存の完了を待った、同じ識別名での登録の完了は、識別名が使われていることを返し、申し込みを残す。
func TestRegisterWhileHandleWritten(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, _ := tg.openDurable(t)
		prepareContacts(t, s)
		apply(t, s, "carol@example.com", "cred-carol")
		err := whileInTx(t, s, nil, handleWrites["保存"], func() error {
			return s.Accounts().Register(ctx, digest("cred-carol"), account("id-carol", "carol@example.com", newHandle, "キャロル"))
		})
		if !errors.Is(err, outport.ErrHandleTaken) {
			t.Errorf("登録の完了の結果が違う: %v", err)
		}
		if _, found, err := s.Applications().Find(ctx, digest("cred-carol")); err != nil || !found {
			t.Errorf("申し込みが、残っていない: %v %v", found, err)
		}
	})
}

// releaseBobHandle は、bob の識別名を、手放す書き換え。
func releaseBobHandle(tx *sqldb.Tx) error {
	_, err := tx.Exec(ctx, `UPDATE users SET handle = $1 WHERE id = $2`, "released", string(secretBob.User.ID))
	return err
}

// PF-02、PF-12: 書き換えの完了の前は、待たずに、以前のプロフィールと番号の組を、後は、新しい組を引く。
func TestProfileReadWhileWritten(t *testing.T) {
	onEachStore(t, func(t *testing.T, tg target) {
		s, _ := tg.openDurable(t)
		prepareContacts(t, s)
		if err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE users SET handle = $2, display_name = $3, profile_seq = profile_seq + 1 WHERE id = $1`,
				string(secretAlice.User.ID), newHandle, newDisplayName); err != nil {
				return err
			}
			wantAccount(t, s, secretAlice)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		wantAccount(t, s, withProfile(secretAlice, newHandle, newDisplayName, 1))
	})
}

// PF-02: 識別名を手放す書き換えの、完了の前の保存は、PostgreSQL では、待たずに、重複になる。完了の後は、使える(ADR-0029)。
func TestPostgres_ReplaceProfileWhileHandleReleased(t *testing.T) {
	s := openPostgres(t)
	prepareContacts(t, s)
	handle := secretBob.User.Handle.String()
	if err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		if err := releaseBobHandle(tx); err != nil {
			return err
		}
		if _, err := saveProfile(s, secretAlice, handle, newDisplayName); !errors.Is(err, outport.ErrHandleTaken) {
			t.Errorf("完了の前の結果が違う: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	mustSaveProfile(t, s, secretAlice, handle, newDisplayName)
	wantHandle(t, s, handle, secretAlice.User.ID)
}

// PF-02: SQLite では、上の保存は、完了を待って、書き換わる(ADR-0029)。
func TestSQLite_ReplaceProfileWhileHandleReleased(t *testing.T) {
	s := openSQLite(t, t.TempDir()+"/chat.db")
	prepareContacts(t, s)
	handle := secretBob.User.Handle.String()
	if err := whileInTx(t, s, nil, releaseBobHandle, func() error {
		_, err := saveProfile(s, secretAlice, handle, newDisplayName)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	wantHandle(t, s, handle, secretAlice.User.ID)
}
