package sqlitedb

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

var ctx = context.Background()

func openMemory(t *testing.T) *DB {
	t.Helper()
	d, err := Open(ctx, InMemory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := d.Exec(ctx, `CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE)`); err != nil {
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
	}, `SELECT name FROM items ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// 橋渡しだけで決まる振る舞い: 変わった行の数、行がない場合、複数の行。
func TestExecQueryRowQuery(t *testing.T) {
	d := openMemory(t)
	if n, err := d.Exec(ctx, `INSERT INTO items (name) VALUES (?), (?)`, "a", "b"); err != nil || n != 2 {
		t.Fatalf("変わった行の数が違う: %d %v", n, err)
	}
	// 制約に当たれば、何もしない書き方では、変わった行の数が、0 になる。
	if n, err := d.Exec(ctx, `INSERT INTO items (name) VALUES (?) ON CONFLICT DO NOTHING`, "a"); err != nil || n != 0 {
		t.Fatalf("変わった行の数が違う: %d %v", n, err)
	}

	var name string
	if found, err := d.QueryRow(ctx, `SELECT name FROM items WHERE name = ?`, "b").Scan(&name); err != nil || !found || name != "b" {
		t.Errorf("行を読めない: %v %v %q", found, err, name)
	}
	// 行がない場合は、エラーとせず、found が false になる。
	if found, err := d.QueryRow(ctx, `SELECT name FROM items WHERE name = ?`, "zzz").Scan(&name); err != nil || found {
		t.Errorf("行がない場合の結果が違う: %v %v", found, err)
	}
	// 文の誤りは、エラーになる。
	if _, err := d.QueryRow(ctx, `SELECT nothing FROM items`).Scan(&name); err == nil {
		t.Error("文の誤りが、エラーにならない")
	}

	if got := names(t, d); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("複数の行が違う: %v", got)
	}
	// each が、エラーを返した場合は、そこで、やめて、そのエラーを返す。読み終えた後に、次の問い合わせを行える(接続は、1つ)。
	stop := errors.New("やめる")
	calls := 0
	err := d.Query(ctx, func(func(dest ...any) error) error { calls++; return stop }, `SELECT name FROM items`)
	if !errors.Is(err, stop) || calls != 1 {
		t.Errorf("each のエラーの扱いが違う: %v %d", err, calls)
	}
	if got := names(t, d); len(got) != 2 {
		t.Errorf("読み終えた後の問い合わせが違う: %v", got)
	}
	// 消した行を返す文を、読める。
	if found, err := d.QueryRow(ctx, `DELETE FROM items WHERE name = ? RETURNING name`, "a").Scan(&name); err != nil || !found || name != "a" {
		t.Errorf("消した行を、読めない: %v %v", found, err)
	}
}

// トランザクション: 関数が、エラーを返した場合は、取り消して、そのエラーを、そのまま返す。
func TestInTx(t *testing.T) {
	d := openMemory(t)
	if err := d.InTx(ctx, func(tx *Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO items (name) VALUES (?)`, "committed"); err != nil {
			return err
		}
		// トランザクションの中で、自分の書き込みを、読める。
		if got := names(t, tx); len(got) != 1 {
			t.Errorf("トランザクションの中で、読めない: %v", got)
		}
		var name string
		if found, err := tx.QueryRow(ctx, `SELECT name FROM items`).Scan(&name); err != nil || !found {
			t.Errorf("トランザクションの中で、1行を読めない: %v %v", found, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	sentinel := errors.New("取り消す")
	err := d.InTx(ctx, func(tx *Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO items (name) VALUES (?)`, "rolled back"); err != nil {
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
			_, _ = tx.Exec(ctx, `INSERT INTO items (name) VALUES (?)`, "panicked")
			panic("テストのための異常")
		})
	}()
	if got := names(t, d); len(got) != 1 || got[0] != "committed" {
		t.Errorf("取り消したはずの行が、残っている: %v", got)
	}
}

// 接続の指定が、接続のたびに効いている(ファイル)。
func TestFile_ConnectionSettings(t *testing.T) {
	d, err := Open(ctx, filepath.Join(t.TempDir(), "chat.db"))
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

func TestOpen_RejectsBadLocation(t *testing.T) {
	for _, loc := range []string{"", "a?b"} {
		if d, err := Open(ctx, loc); err == nil {
			_ = d.Close()
			t.Errorf("保管の場所 %q が、受け付けられた", loc)
		}
	}
}
