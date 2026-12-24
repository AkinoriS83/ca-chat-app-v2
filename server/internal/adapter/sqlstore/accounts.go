package sqlstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// --- 利用者(outport.UserDirectory)

// Users は、outport.UserDirectory の実装。
type Users struct {
	db *sqldb.DB
}

var _ outport.UserDirectory = Users{}

// Users は、利用者の保管を返す。
func (s *Store) Users() Users { return Users{db: s.db} }

// userRow は、保管した利用者の、プロフィールの列の値。
type userRow struct {
	id, handle, displayName string
	profileSeq              int64
}

// dest は、列(id、handle、display_name、profile_seq の順)を読む先を返す。
func (r *userRow) dest() []any {
	return []any{&r.id, &r.handle, &r.displayName, &r.profileSeq}
}

// restore は、保管した値から、プロフィールを組み立て直す。検証を、やり直さない。
func (r userRow) restore() domain.User {
	return domain.User{
		ID:          domain.UserID(r.id),
		Handle:      domain.RestoreHandle(r.handle),
		DisplayName: domain.RestoreDisplayName(r.displayName),
		ProfileSeq:  r.profileSeq,
	}
}

// Find は、利用者を引く。
func (s Users) Find(ctx context.Context, id domain.UserID) (domain.User, bool, error) {
	var row userRow
	found, err := s.db.QueryRow(ctx,
		`SELECT id, handle, display_name, profile_seq FROM users WHERE id = $1`, string(id)).Scan(row.dest()...)
	if err != nil {
		return domain.User{}, false, fmt.Errorf("sqlstore: 利用者を引けなかった: %w", err)
	}
	if !found {
		return domain.User{}, false, nil
	}
	return row.restore(), true, nil
}

// FindByHandle は、識別名が、完全に一致する利用者を引く(RL-20)。
func (s Users) FindByHandle(ctx context.Context, handle domain.Handle) (domain.User, bool, error) {
	var row userRow
	found, err := s.db.QueryRow(ctx,
		`SELECT id, handle, display_name, profile_seq FROM users WHERE handle = $1`, handle.String()).Scan(row.dest()...)
	if err != nil {
		return domain.User{}, false, fmt.Errorf("sqlstore: 利用者を、識別名で引けなかった: %w", err)
	}
	if !found {
		return domain.User{}, false, nil
	}
	return row.restore(), true, nil
}

// --- アカウント(outport.AccountStore)

// Accounts は、outport.AccountStore の実装。
type Accounts struct {
	db *sqldb.DB
}

var _ outport.AccountStore = Accounts{}

// Accounts は、アカウントの保管を返す。
func (s *Store) Accounts() Accounts { return Accounts{db: s.db} }

// Find は、利用者のIDが一致するアカウントを引く。
func (s Accounts) Find(ctx context.Context, id domain.UserID) (domain.Account, bool, error) {
	return scanAccount(s.db.QueryRow(ctx,
		`SELECT id, handle, display_name, profile_seq, contact, secret_hash FROM users WHERE id = $1`, string(id)))
}

// FindByContact は、連絡先が一致するアカウントを引く。
func (s Accounts) FindByContact(ctx context.Context, contact domain.Contact) (domain.Account, bool, error) {
	return scanAccount(s.db.QueryRow(ctx,
		`SELECT id, handle, display_name, profile_seq, contact, secret_hash FROM users WHERE contact = $1`, contact.String()))
}

// scanAccount は、引いた行から、アカウントを組み立て直す。
func scanAccount(result sqldb.Row) (domain.Account, bool, error) {
	var row userRow
	var storedContact, secretHash string
	found, err := result.Scan(append(row.dest(), &storedContact, &secretHash)...)
	if err != nil {
		return domain.Account{}, false, fmt.Errorf("sqlstore: アカウントを引けなかった: %w", err)
	}
	if !found {
		return domain.Account{}, false, nil
	}
	return domain.Account{
		User:       row.restore(),
		Contact:    domain.RestoreContact(storedContact),
		SecretHash: domain.NewSecretHash(secretHash),
	}, true, nil
}

// errUserNotInserted は、利用者が、制約に当たって、入らなかったことを、トランザクションの外へ伝える。
var errUserNotInserted = errors.New("sqlstore: 利用者が、制約に当たって、入らなかった")

// Register は、1つのトランザクションで、申し込みを消し、利用者を作る。約束は、出力ポートにある。
//
// 申し込みの行を消すことを、最初の書き込みとする。PostgreSQL では、同じ申し込みでの、同時の呼び出しは、行を消す時点で、
// 先のトランザクションの終わりを待ち、後のものは、消えた行がなくなる。同じ識別名での、同時の呼び出しは、
// 利用者を入れる時点で、先のトランザクションの終わりを待ち、後のものは、入らない。どちらも、1つだけが成功する。
// SQLite では、書き込みが、1つずつ順に行われるため、1つだけが成功する。
// 重複は、「制約に当たれば、何もしない」書き方と、入った行の数で見分ける。エラーの中身は、見ない。
func (s Accounts) Register(ctx context.Context, application domain.CredentialDigest, account domain.Account) error {
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		// 1. 申し込みを消す(使用済み)。消えた行がなければ、申し込みは、ない。
		deleted, err := tx.Exec(ctx, `DELETE FROM applications WHERE credential_digest = $1`, application.String())
		if err != nil {
			return fmt.Errorf("sqlstore: 申し込みを消せなかった: %w", err)
		}
		if deleted == 0 {
			return outport.ErrApplicationNotFound
		}
		// 2. 利用者を入れる。連絡先、または、識別名の制約に当たった場合は、何もしない。
		inserted, err := tx.Exec(ctx, `
INSERT INTO users (id, contact, handle, display_name, profile_seq, secret_hash) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT DO NOTHING`,
			string(account.User.ID), account.Contact.String(), account.User.Handle.String(),
			account.User.DisplayName.String(), account.User.ProfileSeq, account.SecretHash.String())
		if err != nil {
			return fmt.Errorf("sqlstore: 利用者を保管できなかった: %w", err)
		}
		// 3. 入らなかった場合は、取り消す(申し込みを、残す)。
		if inserted == 0 {
			return errUserNotInserted
		}
		return nil
	})
	if errors.Is(err, errUserNotInserted) {
		// 当たった制約を、見分ける。連絡先が登録済みであれば、申し込みは、使えない。そうでなければ、識別名が、使われている。
		_, registered, err := s.FindByContact(ctx, account.Contact)
		if err != nil {
			return err
		}
		if registered {
			return outport.ErrApplicationNotFound
		}
		return outport.ErrHandleTaken
	}
	return err
}

// ResetSecret は、1つのトランザクションで、再設定の資格を消し、秘密を置き換え、すべてのログイン状態を消す。約束は、出力ポートにある。
//
// 資格の行を消すことを、最初の書き込みとする。PostgreSQL では、同じ資格での、同時の呼び出しは、行を消す時点で、
// 先のトランザクションの終わりを待ち、後のものは、消える行がなくなる。SQLite では、書き込みが、1つずつ順に行われる。
func (s Accounts) ResetSecret(ctx context.Context, reset domain.CredentialDigest, user domain.UserID, from, to domain.SecretHash) ([]domain.SessionMark, error) {
	var ended []domain.SessionMark
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) (err error) {
		ended, err = resetSecret(ctx, tx, reset, user, from, to)
		return err
	})
	if err != nil {
		return nil, err
	}
	return ended, nil
}

func resetSecret(ctx context.Context, tx *sqldb.Tx, reset domain.CredentialDigest, user domain.UserID, from, to domain.SecretHash) ([]domain.SessionMark, error) {
	deleted, err := tx.Exec(ctx,
		`DELETE FROM secret_resets WHERE credential_digest = $1 AND user_id = $2`, reset.String(), string(user))
	if err != nil {
		return nil, fmt.Errorf("sqlstore: 再設定の資格を消せなかった: %w", err)
	}
	if deleted == 0 {
		return nil, outport.ErrResetNotFound
	}
	// 除くログイン状態は、ない。変換した資格は、空にならないため、空の値は、どの行とも一致しない。
	return replaceSecret(ctx, tx, user, from, to, domain.CredentialDigest{})
}

// ChangeSecret は、1つのトランザクションで、秘密を置き換え、keep を除く、ログイン状態を消す。約束は、出力ポートにある。
func (s Accounts) ChangeSecret(ctx context.Context, user domain.UserID, from, to domain.SecretHash, keep domain.CredentialDigest) ([]domain.SessionMark, error) {
	var ended []domain.SessionMark
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) (err error) {
		ended, err = replaceSecret(ctx, tx, user, from, to, keep)
		return err
	})
	if err != nil {
		return nil, err
	}
	return ended, nil
}

// replaceSecret は、変換した秘密を、from のままである場合に限って書き換え、user のログイン状態を、keep を除いて消す。
//
// PostgreSQL では、同じ利用者での、同時の呼び出しは、書き換える時点で、先のトランザクションの終わりを待ち、
// 後のものは、条件に合う行がなくなる。
func replaceSecret(ctx context.Context, tx *sqldb.Tx, user domain.UserID, from, to domain.SecretHash, keep domain.CredentialDigest) ([]domain.SessionMark, error) {
	updated, err := tx.Exec(ctx,
		`UPDATE users SET secret_hash = $1 WHERE id = $2 AND secret_hash = $3`, to.String(), string(user), from.String())
	if err != nil {
		return nil, fmt.Errorf("sqlstore: 秘密を書き換えられなかった: %w", err)
	}
	if updated == 0 {
		return nil, outport.ErrSecretChanged
	}
	var ended []domain.SessionMark
	err = tx.Query(ctx, collectMarks(&ended),
		`DELETE FROM sessions WHERE user_id = $1 AND credential_digest <> $2 RETURNING mark`, string(user), keep.String())
	if err != nil {
		return nil, fmt.Errorf("sqlstore: 利用者のログイン状態を、消せなかった: %w", err)
	}
	return ended, nil
}

// ReplaceContact は、1つのトランザクションで、変更の資格と、再設定の資格を消し、連絡先を置き換える。約束は、出力ポートにある。
//
// 利用者の行は、資格の行の後に書く。再設定(resetSecret)と、同じ順にして、互いを待って止まることを、避けるためである(ADR-0028)。
// PostgreSQL では、同じ資格での、同時の呼び出しは、行を消す時点で、先のトランザクションの終わりを待ち、後のものは、消える行がなくなる。
// SQLite では、書き込みが、1つずつ順に行われる。
func (s Accounts) ReplaceContact(ctx context.Context, change domain.CredentialDigest, user domain.UserID) error {
	return s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		// 1. 変更の資格を消し(使用済み)、置き換わる先の連絡先を受け取る。
		var newContact string
		found, err := tx.QueryRow(ctx,
			`DELETE FROM contact_changes WHERE credential_digest = $1 AND user_id = $2 RETURNING new_contact`,
			change.String(), string(user)).Scan(&newContact)
		if err != nil {
			return fmt.Errorf("sqlstore: 連絡先の変更の資格を消せなかった: %w", err)
		}
		if !found {
			return outport.ErrContactChangeNotFound
		}
		// 2. 以前の連絡先へ送った、再設定の資格を消す。なくてもよい。
		if _, err := tx.Exec(ctx, `DELETE FROM secret_resets WHERE user_id = $1`, string(user)); err != nil {
			return fmt.Errorf("sqlstore: 利用者の、再設定の資格を消せなかった: %w", err)
		}
		// 3. その連絡先の利用者がいない場合に限って、書き換える。
		//    PostgreSQL では、同じ連絡先への、同時の書き込みは、変わった行の数に現れず、制約に当たって、文が失敗する。
		//    失敗の理由は、見分けず、処理の失敗とする(ADR-0028)。
		updated, err := tx.Exec(ctx, `
UPDATE users SET contact = $1
WHERE id = $2 AND NOT EXISTS (SELECT 1 FROM users AS holder WHERE holder.contact = $1)`, newContact, string(user))
		if err != nil {
			return fmt.Errorf("sqlstore: 連絡先を書き換えられなかった: %w", err)
		}
		if updated == 0 {
			return outport.ErrContactTaken
		}
		return nil
	})
}

// ReplaceProfile は、識別名と表示名を、ともに書き換え、番号を、1つ増やす。約束は、出力ポートにある。
//
// 1つの文で行う。その識別名の、ほかの利用者がいない場合に限って書き換え、書き換えたかどうかを、返った行の有無で見分ける。
// 同じ利用者での、同時の呼び出しは、書き換える時点で、先のものの完了を待ち、後のものが、2つの項目を、ともに書く。
// PostgreSQL では、同じ識別名への、同時の書き込みは、返る行の有無に現れず、制約に当たって、文が失敗する。
// 失敗の理由は、見分けず、処理の失敗とする(ADR-0029)。
func (s Accounts) ReplaceProfile(ctx context.Context, user domain.UserID, handle domain.Handle, displayName domain.DisplayName) (int64, error) {
	var seq int64
	found, err := s.db.QueryRow(ctx, `
UPDATE users SET handle = $2, display_name = $3, profile_seq = profile_seq + 1
WHERE id = $1 AND NOT EXISTS (SELECT 1 FROM users AS holder WHERE holder.handle = $2 AND holder.id <> $1)
RETURNING profile_seq`, string(user), handle.String(), displayName.String()).Scan(&seq)
	if err != nil {
		return 0, fmt.Errorf("sqlstore: プロフィールを書き換えられなかった: %w", err)
	}
	if !found {
		return 0, outport.ErrHandleTaken
	}
	return seq, nil
}

// --- 申し込み(outport.ApplicationStore)

// Applications は、outport.ApplicationStore の実装。
type Applications struct {
	db *sqldb.DB
}

var _ outport.ApplicationStore = Applications{}

// Applications は、申し込みの保管を返す。
func (s *Store) Applications() Applications { return Applications{db: s.db} }

// Replace は、申し込みを保管する。同じ連絡先の申し込みがあれば、資格と期限を書き換える。1つの文で行う。
func (a Applications) Replace(ctx context.Context, app domain.Application) error {
	if _, err := a.db.Exec(ctx, `
INSERT INTO applications (contact, credential_digest, expires_at_ms) VALUES ($1, $2, $3)
ON CONFLICT (contact) DO UPDATE SET credential_digest = excluded.credential_digest, expires_at_ms = excluded.expires_at_ms`,
		app.Contact.String(), app.Digest.String(), app.ExpiresAt.UnixMilli()); err != nil {
		return fmt.Errorf("sqlstore: 申し込みを保管できなかった: %w", err)
	}
	return nil
}

// Find は、変換した資格が一致する申し込みを引く。有効期限を、判定しない。
func (a Applications) Find(ctx context.Context, digest domain.CredentialDigest) (domain.Application, bool, error) {
	var contact, storedDigest string
	var expiresAtMs int64
	found, err := a.db.QueryRow(ctx,
		`SELECT contact, credential_digest, expires_at_ms FROM applications WHERE credential_digest = $1`, digest.String()).Scan(
		&contact, &storedDigest, &expiresAtMs)
	if err != nil {
		return domain.Application{}, false, fmt.Errorf("sqlstore: 申し込みを引けなかった: %w", err)
	}
	if !found {
		return domain.Application{}, false, nil
	}
	return domain.Application{
		Contact:   domain.RestoreContact(contact),
		Digest:    domain.RestoreCredentialDigest(storedDigest),
		ExpiresAt: time.UnixMilli(expiresAtMs).UTC(),
	}, true, nil
}

// DeleteExpired は、有効期限が、at 以前の申し込みを消す(RL-10)。
func (a Applications) DeleteExpired(ctx context.Context, at time.Time) error {
	if _, err := a.db.Exec(ctx, `DELETE FROM applications WHERE expires_at_ms <= $1`, at.UnixMilli()); err != nil {
		return fmt.Errorf("sqlstore: 期限を過ぎた申し込みを、消せなかった: %w", err)
	}
	return nil
}

// --- 秘密の再設定の資格(outport.ResetStore)

// Resets は、outport.ResetStore の実装。
type Resets struct {
	db *sqldb.DB
}

var _ outport.ResetStore = Resets{}

// Resets は、再設定の資格の保管を返す。
func (s *Store) Resets() Resets { return Resets{db: s.db} }

// replaceReset は、資格を保管する文。同じ利用者の資格があれば、資格と期限を書き換える。
const replaceReset = `
INSERT INTO secret_resets (user_id, credential_digest, expires_at_ms) VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE SET credential_digest = excluded.credential_digest, expires_at_ms = excluded.expires_at_ms`

// Replace は、資格を保管する。1つの文で行う。
func (r Resets) Replace(ctx context.Context, reset domain.SecretReset) error {
	if _, err := r.db.Exec(ctx, replaceReset, string(reset.User), reset.Digest.String(), reset.ExpiresAt.UnixMilli()); err != nil {
		return fmt.Errorf("sqlstore: 再設定の資格を保管できなかった: %w", err)
	}
	return nil
}

// Find は、変換した資格が一致するものを引く。有効期限を、判定しない。
func (r Resets) Find(ctx context.Context, digest domain.CredentialDigest) (domain.SecretReset, bool, error) {
	var user, storedDigest string
	var expiresAtMs int64
	found, err := r.db.QueryRow(ctx,
		`SELECT user_id, credential_digest, expires_at_ms FROM secret_resets WHERE credential_digest = $1`, digest.String()).Scan(
		&user, &storedDigest, &expiresAtMs)
	if err != nil {
		return domain.SecretReset{}, false, fmt.Errorf("sqlstore: 再設定の資格を引けなかった: %w", err)
	}
	if !found {
		return domain.SecretReset{}, false, nil
	}
	return domain.SecretReset{
		User:      domain.UserID(user),
		Digest:    domain.RestoreCredentialDigest(storedDigest),
		ExpiresAt: time.UnixMilli(expiresAtMs).UTC(),
	}, true, nil
}

// DeleteExpired は、有効期限が、at 以前の資格を消す(SR-11)。
func (r Resets) DeleteExpired(ctx context.Context, at time.Time) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM secret_resets WHERE expires_at_ms <= $1`, at.UnixMilli()); err != nil {
		return fmt.Errorf("sqlstore: 期限を過ぎた、再設定の資格を、消せなかった: %w", err)
	}
	return nil
}

// --- 確認を待つ、連絡先の変更(outport.ContactChangeStore)

// ContactChanges は、outport.ContactChangeStore の実装。
type ContactChanges struct {
	db *sqldb.DB
}

var _ outport.ContactChangeStore = ContactChanges{}

// ContactChanges は、確認を待つ変更の保管を返す。
func (s *Store) ContactChanges() ContactChanges { return ContactChanges{db: s.db} }

// Replace は、変更を保管する。同じ利用者の変更があれば、連絡先、資格、期限を書き換える。1つの文で行う。
func (c ContactChanges) Replace(ctx context.Context, change domain.ContactChange) error {
	if _, err := c.db.Exec(ctx, `
INSERT INTO contact_changes (user_id, new_contact, credential_digest, expires_at_ms) VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id) DO UPDATE SET
  new_contact = excluded.new_contact, credential_digest = excluded.credential_digest, expires_at_ms = excluded.expires_at_ms`,
		string(change.User), change.Contact.String(), change.Digest.String(), change.ExpiresAt.UnixMilli()); err != nil {
		return fmt.Errorf("sqlstore: 連絡先の変更を保管できなかった: %w", err)
	}
	return nil
}

// Find は、変換した資格が一致するものを引く。有効期限と、利用者を、判定しない。
func (c ContactChanges) Find(ctx context.Context, digest domain.CredentialDigest) (domain.ContactChange, bool, error) {
	var user, newContact, storedDigest string
	var expiresAtMs int64
	found, err := c.db.QueryRow(ctx,
		`SELECT user_id, new_contact, credential_digest, expires_at_ms FROM contact_changes WHERE credential_digest = $1`, digest.String()).Scan(
		&user, &newContact, &storedDigest, &expiresAtMs)
	if err != nil {
		return domain.ContactChange{}, false, fmt.Errorf("sqlstore: 連絡先の変更を引けなかった: %w", err)
	}
	if !found {
		return domain.ContactChange{}, false, nil
	}
	return domain.ContactChange{
		User:      domain.UserID(user),
		Contact:   domain.RestoreContact(newContact),
		Digest:    domain.RestoreCredentialDigest(storedDigest),
		ExpiresAt: time.UnixMilli(expiresAtMs).UTC(),
	}, true, nil
}

// Delete は、user の変更を消す。なくても、失敗としない。
func (c ContactChanges) Delete(ctx context.Context, user domain.UserID) error {
	if _, err := c.db.Exec(ctx, `DELETE FROM contact_changes WHERE user_id = $1`, string(user)); err != nil {
		return fmt.Errorf("sqlstore: 利用者の、連絡先の変更を、消せなかった: %w", err)
	}
	return nil
}

// DeleteExpired は、有効期限が、at 以前の変更を消す(CC-14)。
func (c ContactChanges) DeleteExpired(ctx context.Context, at time.Time) error {
	if _, err := c.db.Exec(ctx, `DELETE FROM contact_changes WHERE expires_at_ms <= $1`, at.UnixMilli()); err != nil {
		return fmt.Errorf("sqlstore: 期限を過ぎた、連絡先の変更を、消せなかった: %w", err)
	}
	return nil
}

// --- ログイン状態(outport.SessionStore)

// Sessions は、outport.SessionStore の実装。
type Sessions struct {
	db *sqldb.DB
}

var _ outport.SessionStore = Sessions{}

// Sessions は、ログイン状態の保管を返す。
func (s *Store) Sessions() Sessions { return Sessions{db: s.db} }

// sessionRow は、保管したログイン状態と、その利用者のプロフィールの、列の値。
type sessionRow struct {
	mark        string
	expiresAtMs int64
	user        userRow
}

func (r *sessionRow) dest() []any {
	return append([]any{&r.mark, &r.expiresAtMs}, r.user.dest()...)
}

func (r sessionRow) restore() domain.Session {
	return domain.Session{Mark: domain.SessionMark(r.mark), User: r.user.restore(), ExpiresAt: time.UnixMilli(r.expiresAtMs).UTC()}
}

// Create は、ログイン状態を保管する。
func (s Sessions) Create(ctx context.Context, digest domain.CredentialDigest, session domain.Session) error {
	if _, err := s.db.Exec(ctx,
		`INSERT INTO sessions (credential_digest, mark, user_id, expires_at_ms) VALUES ($1, $2, $3, $4)`,
		digest.String(), string(session.Mark), string(session.User.ID), session.ExpiresAt.UnixMilli()); err != nil {
		return fmt.Errorf("sqlstore: ログイン状態を保管できなかった: %w", err)
	}
	return nil
}

// Find は、変換した資格が一致するログイン状態を引く。有効期限を、判定しない。
func (s Sessions) Find(ctx context.Context, digest domain.CredentialDigest) (domain.Session, bool, error) {
	var row sessionRow
	found, err := s.db.QueryRow(ctx, `
SELECT s.mark, s.expires_at_ms, u.id, u.handle, u.display_name, u.profile_seq
FROM sessions AS s
JOIN users AS u ON u.id = s.user_id
WHERE s.credential_digest = $1`, digest.String()).Scan(row.dest()...)
	if err != nil {
		return domain.Session{}, false, fmt.Errorf("sqlstore: ログイン状態を引けなかった: %w", err)
	}
	if !found {
		return domain.Session{}, false, nil
	}
	return row.restore(), true, nil
}

// Delete は、ログイン状態を消し、消したものを返す。消した行を返す、1つの文で行う。
func (s Sessions) Delete(ctx context.Context, digest domain.CredentialDigest) (domain.Session, bool, error) {
	var row sessionRow
	found, err := s.db.QueryRow(ctx, `
DELETE FROM sessions WHERE credential_digest = $1
RETURNING mark, expires_at_ms, user_id,
  (SELECT handle FROM users WHERE users.id = sessions.user_id),
  (SELECT display_name FROM users WHERE users.id = sessions.user_id),
  (SELECT profile_seq FROM users WHERE users.id = sessions.user_id)`, digest.String()).Scan(row.dest()...)
	if err != nil {
		return domain.Session{}, false, fmt.Errorf("sqlstore: ログイン状態を消せなかった: %w", err)
	}
	if !found {
		return domain.Session{}, false, nil
	}
	return row.restore(), true, nil
}

// DeleteExpired は、有効期限が、at 以前のログイン状態を消し、消したものの、見分ける値を返す。
func (s Sessions) DeleteExpired(ctx context.Context, at time.Time) ([]domain.SessionMark, error) {
	var marks []domain.SessionMark
	err := s.db.Query(ctx, collectMarks(&marks), `DELETE FROM sessions WHERE expires_at_ms <= $1 RETURNING mark`, at.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("sqlstore: 期限を過ぎたログイン状態を、消せなかった: %w", err)
	}
	return marks, nil
}

// collectMarks は、消した行の、見分ける値を、marks に加える関数を返す。
func collectMarks(marks *[]domain.SessionMark) func(scan func(dest ...any) error) error {
	return func(scan func(dest ...any) error) error {
		var mark string
		if err := scan(&mark); err != nil {
			return err
		}
		*marks = append(*marks, domain.SessionMark(mark))
		return nil
	}
}
