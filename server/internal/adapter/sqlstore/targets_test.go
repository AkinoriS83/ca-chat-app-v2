package sqlstore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 出力ポートの約束を確かめるテストは、1組であり、同じテストを、両方の保管先に対して実行する(ADR-0016)。
//
//   - テストは、本体を、onEachStore に渡す。本体は、保管先ごとの、サブテスト(postgres、sqlite)として、順に呼ばれる。
//     保管先は、本体が受け取る target から開く。保管先の種類で、本体を分けない。
//   - 片方の保管先だけに関わるテストは、名前を TestPostgres_、TestSQLite_ で始め、onEachStore を使わない。
//   - PostgreSQL は、テストのための PostgreSQL(compose.yaml の postgres-test)である。独立した保管データは、
//     開くたびに、すべての表を空にして、用意する(WS-37)。このため、このパッケージのテストは、並行させない(t.Parallel を、呼ばない)。
//     接続の指定がない場合は、飛ばさずに、失敗する。PostgreSQL に対するテストを、実行し忘れないためである。
//   - SQLite は、開くたびに、新しいインメモリデータベース、または、一時的なファイルを作る(WS-37)。
//   - 結果が、保管先の振る舞いで決まる受け入れ基準(一致の仕方、並び順、取得の範囲、重複を許さないこと、同時の書き込み)は、
//     ここのテストで確かめる。基準が、区別を求める値を入れ、確かめる基準のIDを、コメントに書く(ADR-0016)。

var ctx = context.Background()

// target は、テストの対象とする、保管先。
type target struct {
	name string
	// open は、空の保管先を開く。SQLite では、インメモリ(接続は、1つ)である。
	open func(t *testing.T) *Store
	// openDurable は、空の保管先を、通常の起動と同じ、接続の指定で開く。SQLite では、一時的なファイルである。
	// 同時の書き込みと、開き直しのテストが使う。reopen は、同じ保管データを、もう1度開く。
	openDurable func(t *testing.T) (s *Store, reopen func(t *testing.T) *Store)
	// failInserts は、table への、行の追加を、失敗させる。allowInserts は、元に戻す。
	failInserts  func(t *testing.T, s *Store, table string)
	allowInserts func(t *testing.T, s *Store)
	// failWrites は、write(sessionDeletes、userUpdates)を、失敗させる。allowWrites は、元に戻す。
	failWrites  func(t *testing.T, s *Store, write string)
	allowWrites func(t *testing.T, s *Store)
}

// failWrites で、失敗させる書き込み。
const (
	sessionDeletes = "ログイン状態の行を消す"
	userUpdates    = "利用者の行を書き換える"
)

var targets = []target{
	{
		name: "postgres",
		open: openPostgres,
		openDurable: func(t *testing.T) (*Store, func(t *testing.T) *Store) {
			return openPostgres(t), connectPostgres
		},
		failInserts:  failInsertsPostgres,
		allowInserts: allowInsertsPostgres,

		failWrites:  failWritesPostgres,
		allowWrites: allowWritesPostgres,
	},
	{
		name: "sqlite",
		open: func(t *testing.T) *Store { return openSQLite(t, InMemory) },
		openDurable: func(t *testing.T) (*Store, func(t *testing.T) *Store) {
			path := filepath.Join(t.TempDir(), "chat.db")
			return openSQLite(t, path), func(t *testing.T) *Store { return openSQLite(t, path) }
		},
		failInserts:  failInsertsSQLite,
		allowInserts: allowInsertsSQLite,

		failWrites:  failWritesSQLite,
		allowWrites: allowWritesSQLite,
	},
}

// onEachStore は、test を、保管先ごとの、サブテストとして、順に呼ぶ。
func onEachStore(t *testing.T, test func(t *testing.T, tg target)) {
	t.Helper()
	for _, tg := range targets {
		t.Run(tg.name, func(t *testing.T) { test(t, tg) })
	}
}

// postgresTarget は、テストのための PostgreSQL の、接続の指定と、パスワードを返す。指定がない場合は、失敗する。
func postgresTarget(t *testing.T) (url, password string) {
	t.Helper()
	url = os.Getenv("CHAT_TEST_PG_URL")
	file := os.Getenv("CHAT_TEST_PG_PASSWORD_FILE")
	if url == "" || file == "" {
		t.Fatal("CHAT_TEST_PG_URL と、CHAT_TEST_PG_PASSWORD_FILE が、指定されていない。make server-test で実行する")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("パスワードのファイルを、読めない: %v", err)
	}
	return url, strings.TrimRight(string(raw), "\r\n")
}

// connectPostgres は、PostgreSQL を開く。表は、空にしない。
func connectPostgres(t *testing.T) *Store {
	t.Helper()
	url, password := postgresTarget(t)
	s, err := OpenPostgres(ctx, url, password)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// openPostgres は、PostgreSQL を開き、すべての表を空にする。
func openPostgres(t *testing.T) *Store {
	t.Helper()
	s := connectPostgres(t)
	if _, err := s.db.Exec(ctx, `TRUNCATE sessions, secret_resets, contact_changes, applications, messages, conversations, users RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return s
}

// openSQLite は、SQLite を開く。
func openSQLite(t *testing.T, location string) *Store {
	t.Helper()
	s, err := OpenSQLite(ctx, location)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// failInsertsPostgres は、PostgreSQL で、table への、行の追加を、失敗させる。テストの終わりに、元に戻す。
func failInsertsPostgres(t *testing.T, s *Store, table string) {
	t.Helper()
	if _, err := s.db.Exec(ctx, `
CREATE OR REPLACE FUNCTION fail_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'テストのための失敗';
END $$`); err != nil {
		t.Fatal(err)
	}
	var err error
	switch table {
	case "messages":
		_, err = s.db.Exec(ctx, `CREATE TRIGGER fail_insert BEFORE INSERT ON messages FOR EACH ROW EXECUTE FUNCTION fail_insert()`)
	case "users":
		_, err = s.db.Exec(ctx, `CREATE TRIGGER fail_insert BEFORE INSERT ON users FOR EACH ROW EXECUTE FUNCTION fail_insert()`)
	default:
		t.Fatalf("知らない表: %s", table)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { allowInsertsPostgres(t, s) })
}

// allowInsertsPostgres は、failInsertsPostgres を、元に戻す。何度呼んでもよい。
func allowInsertsPostgres(t *testing.T, _ *Store) {
	t.Helper()
	// 保管先を閉じた後の、後始末では、新しく開く。
	url, password := postgresTarget(t)
	fresh, err := OpenPostgres(ctx, url, password)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fresh.Close() }()
	if _, err := fresh.db.Exec(ctx, `DROP TRIGGER IF EXISTS fail_insert ON messages`); err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.db.Exec(ctx, `DROP TRIGGER IF EXISTS fail_insert ON users`); err != nil {
		t.Fatal(err)
	}
}

// failInsertsSQLite は、SQLite で、table への、行の追加を、失敗させる。保管データは、テストごとに、捨てるため、後始末は、しない。
func failInsertsSQLite(t *testing.T, s *Store, table string) {
	t.Helper()
	var err error
	switch table {
	case "messages":
		_, err = s.db.Exec(ctx, `CREATE TRIGGER fail_insert BEFORE INSERT ON messages BEGIN SELECT RAISE(ABORT, 'テストのための失敗'); END`)
	case "users":
		_, err = s.db.Exec(ctx, `CREATE TRIGGER fail_insert BEFORE INSERT ON users BEGIN SELECT RAISE(ABORT, 'テストのための失敗'); END`)
	default:
		t.Fatalf("知らない表: %s", table)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// allowInsertsSQLite は、failInsertsSQLite を、元に戻す。
func allowInsertsSQLite(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.db.Exec(ctx, `DROP TRIGGER fail_insert`); err != nil {
		t.Fatal(err)
	}
}

// failWritesPostgres は、PostgreSQL で、write を、失敗させる。テストの終わりに、元に戻す。
func failWritesPostgres(t *testing.T, s *Store, write string) {
	t.Helper()
	if _, err := s.db.Exec(ctx, `
CREATE OR REPLACE FUNCTION fail_write() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'テストのための失敗';
END $$`); err != nil {
		t.Fatal(err)
	}
	var err error
	switch write {
	case sessionDeletes:
		_, err = s.db.Exec(ctx, `CREATE TRIGGER fail_write BEFORE DELETE ON sessions FOR EACH ROW EXECUTE FUNCTION fail_write()`)
	case userUpdates:
		_, err = s.db.Exec(ctx, `CREATE TRIGGER fail_write BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION fail_write()`)
	default:
		t.Fatalf("知らない書き込み: %s", write)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { allowWritesPostgres(t, s) })
}

// allowWritesPostgres は、failWritesPostgres を、元に戻す。何度呼んでもよい。
func allowWritesPostgres(t *testing.T, _ *Store) {
	t.Helper()
	// 保管先を閉じた後の、後始末では、新しく開く。
	url, password := postgresTarget(t)
	fresh, err := OpenPostgres(ctx, url, password)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fresh.Close() }()
	if _, err := fresh.db.Exec(ctx, `DROP TRIGGER IF EXISTS fail_write ON sessions`); err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.db.Exec(ctx, `DROP TRIGGER IF EXISTS fail_write ON users`); err != nil {
		t.Fatal(err)
	}
}

// failWritesSQLite は、SQLite で、write を、失敗させる。後始末は、しない(failInsertsSQLite と同じ)。
func failWritesSQLite(t *testing.T, s *Store, write string) {
	t.Helper()
	var err error
	switch write {
	case sessionDeletes:
		_, err = s.db.Exec(ctx, `CREATE TRIGGER fail_write BEFORE DELETE ON sessions BEGIN SELECT RAISE(ABORT, 'テストのための失敗'); END`)
	case userUpdates:
		_, err = s.db.Exec(ctx, `CREATE TRIGGER fail_write BEFORE UPDATE ON users BEGIN SELECT RAISE(ABORT, 'テストのための失敗'); END`)
	default:
		t.Fatalf("知らない書き込み: %s", write)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// allowWritesSQLite は、failWritesSQLite を、元に戻す。
func allowWritesSQLite(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.db.Exec(ctx, `DROP TRIGGER fail_write`); err != nil {
		t.Fatal(err)
	}
}
