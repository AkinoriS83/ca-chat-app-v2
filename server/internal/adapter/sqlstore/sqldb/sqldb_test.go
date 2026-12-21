package sqldb

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 橋渡しだけで決まる振る舞いを、同じテストで、両方の保管先に対して確かめる(ADR-0016)。形は、保管のアダプター(sqlstore)のテストと同じである。
// PostgreSQL は、テストのための PostgreSQL(compose.yaml の postgres-test)である。保管のアダプターのテストと、
// 同時に実行されるため、このパッケージだけが使う表(sqldb_test_items)を使う。接続の指定がない場合は、飛ばさずに、失敗する。
// SQLite は、テストごとの、新しいインメモリデータベース(接続は、1つ)である。

var ctx = context.Background()

// opens は、保管先ごとの、空の表(sqldb_test_items)を用意して開く手続き。
var opens = []struct {
	name string
	open func(t *testing.T) *DB
}{
	{"postgres", openPostgres},
	{"sqlite", openSQLite},
}

// onEachDB は、test を、保管先ごとの、サブテストとして、順に呼ぶ。
func onEachDB(t *testing.T, test func(t *testing.T, d *DB)) {
	t.Helper()
	for _, o := range opens {
		t.Run(o.name, func(t *testing.T) { test(t, o.open(t)) })
	}
}

func openSQLite(t *testing.T) *DB {
	t.Helper()
	d, err := OpenSQLite(ctx, InMemory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := d.Exec(ctx, `CREATE TABLE sqldb_test_items (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE)`); err != nil {
		t.Fatal(err)
	}
	return d
}

func openPostgres(t *testing.T) *DB {
	t.Helper()
	url := os.Getenv("CHAT_TEST_PG_URL")
	file := os.Getenv("CHAT_TEST_PG_PASSWORD_FILE")
	if url == "" || file == "" {
		t.Fatal("CHAT_TEST_PG_URL と、CHAT_TEST_PG_PASSWORD_FILE が、指定されていない。make server-test で実行する")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("パスワードのファイルを、読めない: %v", err)
	}
	d, err := OpenPostgres(ctx, url, strings.TrimRight(string(raw), "\r\n"), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := d.Exec(ctx, `CREATE TABLE IF NOT EXISTS sqldb_test_items (id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name TEXT NOT NULL UNIQUE)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(ctx, `TRUNCATE sqldb_test_items RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return d
}

func names(t *testing.T, q Queryer) []string {
	t.Helper()
	var got []string
	err := q.Query(ctx, func(scan func(dest ...any) error) error {
		var name string
		if err := scan(&name); err != nil {
			return err
		}
		got = append(got, name)
		return nil
	}, `SELECT name FROM sqldb_test_items ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// 橋渡しだけで決まる振る舞い: 変わった行の数、行がない場合、複数の行。
func TestExecQueryRowQuery(t *testing.T) {
	onEachDB(t, testExecQueryRowQuery)
}

func testExecQueryRowQuery(t *testing.T, d *DB) {
	if n, err := d.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1), ($2)`, "a", "b"); err != nil || n != 2 {
		t.Fatalf("変わった行の数が違う: %d %v", n, err)
	}
	// 制約に当たれば、何もしない書き方では、変わった行の数が、0 になる。
	if n, err := d.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1) ON CONFLICT DO NOTHING`, "a"); err != nil || n != 0 {
		t.Fatalf("変わった行の数が違う: %d %v", n, err)
	}

	var name string
	if found, err := d.QueryRow(ctx, `SELECT name FROM sqldb_test_items WHERE name = $1`, "b").Scan(&name); err != nil || !found || name != "b" {
		t.Errorf("行を読めない: %v %v %q", found, err, name)
	}
	// 行がない場合は、エラーとせず、found が false になる。
	if found, err := d.QueryRow(ctx, `SELECT name FROM sqldb_test_items WHERE name = $1`, "zzz").Scan(&name); err != nil || found {
		t.Errorf("行がない場合の結果が違う: %v %v", found, err)
	}
	// 文の誤りは、エラーになる。
	if _, err := d.QueryRow(ctx, `SELECT nothing FROM sqldb_test_items`).Scan(&name); err == nil {
		t.Error("文の誤りが、エラーにならない")
	}

	if got := names(t, d); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("複数の行が違う: %v", got)
	}
	// each が、エラーを返した場合は、そこで、やめて、そのエラーを返す。読み終えた後に、次の問い合わせを行える(接続が、1つでも)。
	stop := errors.New("やめる")
	calls := 0
	err := d.Query(ctx, func(func(dest ...any) error) error { calls++; return stop }, `SELECT name FROM sqldb_test_items`)
	if !errors.Is(err, stop) || calls != 1 {
		t.Errorf("each のエラーの扱いが違う: %v %d", err, calls)
	}
	if got := names(t, d); len(got) != 2 {
		t.Errorf("読み終えた後の問い合わせが違う: %v", got)
	}
	// 消した行を返す文を、読める。
	if found, err := d.QueryRow(ctx, `DELETE FROM sqldb_test_items WHERE name = $1 RETURNING name`, "a").Scan(&name); err != nil || !found || name != "a" {
		t.Errorf("消した行を、読めない: %v %v", found, err)
	}
}

// トランザクション: 関数が、エラーを返した場合は、取り消して、そのエラーを、そのまま返す。
func TestInTx(t *testing.T) {
	onEachDB(t, testInTx)
}

func testInTx(t *testing.T, d *DB) {
	if err := d.InTx(ctx, func(tx *Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1)`, "committed"); err != nil {
			return err
		}
		// トランザクションの中で、自分の書き込みを、読める。
		if got := names(t, tx); len(got) != 1 {
			t.Errorf("トランザクションの中で、読めない: %v", got)
		}
		var name string
		if found, err := tx.QueryRow(ctx, `SELECT name FROM sqldb_test_items`).Scan(&name); err != nil || !found {
			t.Errorf("トランザクションの中で、1行を読めない: %v %v", found, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	sentinel := errors.New("取り消す")
	err := d.InTx(ctx, func(tx *Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1)`, "rolled back"); err != nil {
			return err
		}
		return sentinel
	})
	if err != sentinel {
		t.Errorf("関数のエラーが、そのまま返らない: %v", err)
	}
	// 異常(パニック)でも、取り消す。接続は、返る。
	func() {
		defer func() { _ = recover() }()
		_ = d.InTx(ctx, func(tx *Tx) error {
			_, _ = tx.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1)`, "panicked")
			panic("テストのための異常")
		})
	}()
	if got := names(t, d); len(got) != 1 || got[0] != "committed" {
		t.Errorf("取り消したはずの行が、残っている: %v", got)
	}
}

// PostgreSQL: パスワードと、ロックを待つ時間を、接続の設定として渡せる。
func TestPostgres_Settings(t *testing.T) {
	d := openPostgres(t)
	// 複数の接続を、同時に取り出して、それぞれで確かめる。
	conns := make([]interface{ Close() error }, 0, 3)
	for i := 0; i < 3; i++ {
		conn, err := d.db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
		var value string
		if err := conn.QueryRowContext(ctx, `SHOW lock_timeout`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		if value != "5s" {
			t.Errorf("接続 %d の、ロックを待つ時間が違う: %q", i, value)
		}
	}
	for _, c := range conns {
		_ = c.Close()
	}

	// 接続の指定を読めない場合のエラーは、指定の内容を、含めない。
	const bad = "postgres://user:embedded-password@host:notaport/db"
	_, err := OpenPostgres(ctx, bad, "x", time.Second)
	if err == nil {
		t.Fatal("読めない指定が、受け付けられた")
	}
	if strings.Contains(err.Error(), "embedded-password") {
		t.Errorf("エラーの文面に、接続の指定の内容が含まれている: %v", err)
	}
}

// PostgreSQL: 接続の数が、上限に達している間の要求は、失敗せずに、接続が空くまで待つ(ADR-0022)。
func TestPostgres_WaitsAtConnectionLimit(t *testing.T) {
	d := openPostgres(t)
	if got := d.db.Stats().MaxOpenConnections; got != postgresMaxOpenConns {
		t.Fatalf("接続の数の上限が違う: %d", got)
	}

	// 上限の数のトランザクションを、開いたままにする。
	release := make(chan struct{})
	started := make(chan struct{}, postgresMaxOpenConns)
	held := make(chan error, postgresMaxOpenConns)
	for i := 0; i < postgresMaxOpenConns; i++ {
		go func() {
			held <- d.InTx(ctx, func(tx *Tx) error {
				if _, err := tx.Exec(ctx, `SELECT 1`); err != nil {
					return err
				}
				started <- struct{}{}
				<-release
				return nil
			})
		}()
	}
	for i := 0; i < postgresMaxOpenConns; i++ {
		select {
		case <-started:
		case err := <-held:
			close(release)
			t.Fatalf("トランザクションを、開いたままにできなかった: %v", err)
		case <-time.After(10 * time.Second):
			close(release)
			t.Fatal("トランザクションが、始まらない")
		}
	}

	// 上限に達している間の要求は、待つ。
	done := make(chan error, 1)
	go func() {
		_, err := d.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ('待った要求')`)
		done <- err
	}()
	select {
	case err := <-done:
		close(release)
		t.Fatalf("上限に達している間の要求が、待たずに終わった: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if got := d.db.Stats(); got.OpenConnections != postgresMaxOpenConns || got.WaitCount == 0 {
		t.Errorf("接続の状態が違う: 開いている %d、待った回数 %d", got.OpenConnections, got.WaitCount)
	}

	// 接続が空くと、待っていた要求は、成功する。
	close(release)
	for i := 0; i < postgresMaxOpenConns; i++ {
		if err := <-held; err != nil {
			t.Errorf("開いていたトランザクションが、失敗した: %v", err)
		}
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("待っていた要求が、失敗した: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("接続が空いても、待っていた要求が、終わらない")
	}
	if got := names(t, d); len(got) != 1 || got[0] != "待った要求" {
		t.Errorf("待っていた要求の結果が違う: %v", got)
	}

	// 要求の ctx が終わると、待つのを、やめる。
	hold := make(chan struct{})
	for i := 0; i < postgresMaxOpenConns; i++ {
		go func() {
			held <- d.InTx(ctx, func(tx *Tx) error {
				if _, err := tx.Exec(ctx, `SELECT 1`); err != nil {
					return err
				}
				started <- struct{}{}
				<-hold
				return nil
			})
		}()
	}
	for i := 0; i < postgresMaxOpenConns; i++ {
		<-started
	}
	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if _, err := d.Exec(short, `SELECT 1`); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("ctx が終わった要求の結果が違う: %v", err)
	}
	close(hold)
	for i := 0; i < postgresMaxOpenConns; i++ {
		if err := <-held; err != nil {
			t.Errorf("開いていたトランザクションが、失敗した: %v", err)
		}
	}
}

// SQLite: 接続の指定が、接続のたびに効いている(ファイル)。
func TestSQLite_ConnectionSettings(t *testing.T) {
	d, err := OpenSQLite(ctx, filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	// 複数の接続を、同時に取り出して、それぞれで確かめる。
	conns := make([]interface{ Close() error }, 0, 3)
	for i := 0; i < 3; i++ {
		conn, err := d.db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
		var timeout, fk int
		if err := conn.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&timeout); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if timeout != 5000 || fk != 1 {
			t.Errorf("接続 %d の指定が違う: busy_timeout=%d foreign_keys=%d", i, timeout, fk)
		}
	}
	for _, c := range conns {
		_ = c.Close()
	}
}

// SQLite: 保管の場所の誤りは、開く時点で、失敗する。
func TestSQLite_RejectsBadLocation(t *testing.T) {
	for _, loc := range []string{"", "a?b"} {
		if d, err := OpenSQLite(ctx, loc); err == nil {
			_ = d.Close()
			t.Errorf("保管の場所 %q が、受け付けられた", loc)
		}
	}
}
