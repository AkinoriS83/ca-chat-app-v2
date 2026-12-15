package pgdb

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// 橋渡しだけで決まる振る舞いを、テストのための PostgreSQL(compose.yaml の postgres-test)に対して確かめる。
// 保管のアダプター(pgstore)のテストと、同時に実行されるため、このパッケージだけが使う表(pgdb_test_items)を使う。

var ctx = context.Background()

func open(t *testing.T) *DB {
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
	d, err := Open(ctx, url, strings.TrimRight(string(raw), "\r\n"), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := d.Exec(ctx, `CREATE TABLE IF NOT EXISTS pgdb_test_items (id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name TEXT NOT NULL UNIQUE)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(ctx, `TRUNCATE pgdb_test_items RESTART IDENTITY`); err != nil {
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
	}, `SELECT name FROM pgdb_test_items ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// 橋渡しだけで決まる振る舞い: 変わった行の数、行がない場合、複数の行。
func TestExecQueryRowQuery(t *testing.T) {
	d := open(t)
	if n, err := d.Exec(ctx, `INSERT INTO pgdb_test_items (name) VALUES ($1), ($2)`, "a", "b"); err != nil || n != 2 {
		t.Fatalf("変わった行の数が違う: %d %v", n, err)
	}
	// 制約に当たれば、何もしない書き方では、変わった行の数が、0 になる。
	if n, err := d.Exec(ctx, `INSERT INTO pgdb_test_items (name) VALUES ($1) ON CONFLICT DO NOTHING`, "a"); err != nil || n != 0 {
		t.Fatalf("変わった行の数が違う: %d %v", n, err)
	}

	var name string
	if found, err := d.QueryRow(ctx, `SELECT name FROM pgdb_test_items WHERE name = $1`, "b").Scan(&name); err != nil || !found || name != "b" {
		t.Errorf("行を読めない: %v %v %q", found, err, name)
	}
	// 行がない場合は、エラーとせず、found が false になる。
	if found, err := d.QueryRow(ctx, `SELECT name FROM pgdb_test_items WHERE name = $1`, "zzz").Scan(&name); err != nil || found {
		t.Errorf("行がない場合の結果が違う: %v %v", found, err)
	}
	// 文の誤りは、エラーになる。
	if _, err := d.QueryRow(ctx, `SELECT nothing FROM pgdb_test_items`).Scan(&name); err == nil {
		t.Error("文の誤りが、エラーにならない")
	}

	if got := names(t, d); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("複数の行が違う: %v", got)
	}
	// each が、エラーを返した場合は、そこで、やめて、そのエラーを返す。
	stop := errors.New("やめる")
	calls := 0
	err := d.Query(ctx, func(func(dest ...any) error) error { calls++; return stop }, `SELECT name FROM pgdb_test_items`)
	if !errors.Is(err, stop) || calls != 1 {
		t.Errorf("each のエラーの扱いが違う: %v %d", err, calls)
	}
	// 消した行を返す文を、読める。
	if found, err := d.QueryRow(ctx, `DELETE FROM pgdb_test_items WHERE name = $1 RETURNING name`, "a").Scan(&name); err != nil || !found || name != "a" {
		t.Errorf("消した行を、読めない: %v %v", found, err)
	}
}

// トランザクション: 関数が、エラーを返した場合は、取り消して、そのエラーを、そのまま返す。
func TestInTx(t *testing.T) {
	d := open(t)
	if err := d.InTx(ctx, func(tx *Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO pgdb_test_items (name) VALUES ($1)`, "committed"); err != nil {
			return err
		}
		// トランザクションの中で、自分の書き込みを、読める。
		if got := names(t, tx); len(got) != 1 {
			t.Errorf("トランザクションの中で、読めない: %v", got)
		}
		var name string
		if found, err := tx.QueryRow(ctx, `SELECT name FROM pgdb_test_items`).Scan(&name); err != nil || !found {
			t.Errorf("トランザクションの中で、1行を読めない: %v %v", found, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	sentinel := errors.New("取り消す")
	err := d.InTx(ctx, func(tx *Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO pgdb_test_items (name) VALUES ($1)`, "rolled back"); err != nil {
			return err
		}
		return sentinel
	})
	if err != sentinel {
		t.Errorf("関数のエラーが、そのまま返らない: %v", err)
	}
	// 異常(パニック)でも、取り消す。
	func() {
		defer func() { _ = recover() }()
		_ = d.InTx(ctx, func(tx *Tx) error {
			_, _ = tx.Exec(ctx, `INSERT INTO pgdb_test_items (name) VALUES ($1)`, "panicked")
			panic("テストのための異常")
		})
	}()
	if got := names(t, d); len(got) != 1 || got[0] != "committed" {
		t.Errorf("取り消したはずの行が、残っている: %v", got)
	}
}

// パスワードと、ロックを待つ時間を、接続の設定として渡せる。
func TestOpen_Settings(t *testing.T) {
	d := open(t)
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
	_, err := Open(ctx, bad, "x", time.Second)
	if err == nil {
		t.Fatal("読めない指定が、受け付けられた")
	}
	if strings.Contains(err.Error(), "embedded-password") {
		t.Errorf("エラーの文面に、接続の指定の内容が含まれている: %v", err)
	}
}
