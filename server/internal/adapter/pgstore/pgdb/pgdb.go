// Package pgdb は、PostgreSQL の保管のアダプター(pgstore)の、問い合わせを発行する口を置く。
//
// 保管に関わる標準ライブラリ(database/sql)と、ドライバ(pgx)を import できるのは、口のパッケージだけである(ADR-0011)。
// 口は、問い合わせの文を、パッケージの外に名前を公開しない、文字列の型(statement)で受け取る。
// 口の外から渡せる文は、文字列の定数に限られ、値の連結や、書式の指定で作った文は、コンパイルできない。値は、文とは別の引数で渡す。
//
// 口は、database/sql への橋渡しだけを行う。文を、生成しない。この中で、文を組み立てない(レビューで確かめる)。
package pgdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// statement は、問い合わせの文。名前を公開しないため、口の外からは、文字列の定数だけを渡せる。
type statement string

// Queryer は、DB と、Tx に共通の操作。
type Queryer interface {
	// Exec は、文を実行し、変わった行の数を返す。
	Exec(ctx context.Context, query statement, args ...any) (affected int64, err error)
	// QueryRow は、1行を読む。読むのは、戻り値の Scan を呼んだ時点である。
	QueryRow(ctx context.Context, query statement, args ...any) Row
	// Query は、複数の行を、行ごとに、each に渡し、読み終えて、閉じる。each が、エラーを返した場合は、そこで、やめる。
	Query(ctx context.Context, each func(scan func(dest ...any) error) error, query statement, args ...any) error
}

// runner は、*sql.DB と、*sql.Tx に共通の操作。
type runner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// DB は、開いた保管先。
type DB struct {
	db *sql.DB
}

// Tx は、1つのトランザクション。InTx の関数の中でだけ、使える。
type Tx struct {
	tx *sql.Tx
}

var (
	_ Queryer = (*DB)(nil)
	_ Queryer = (*Tx)(nil)
)

// Row は、QueryRow の結果。
type Row struct {
	row *sql.Row
}

// Scan は、行を、dest に読む。行がない場合は、エラーとせず、found を false にする。
func (r Row) Scan(dest ...any) (found bool, err error) {
	err = r.row.Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// Open は、保管先を開き、接続できることを確かめる。
//
// url は、接続の指定(postgres://<利用者>@<名前>:<ポート>/<データベース>)であり、パスワードを、含めない。
// パスワードと、ロックを待つ時間は、接続の設定に入れる。エラーの文面に、接続の指定と、パスワードを含めない。
func Open(ctx context.Context, url, password string, lockTimeout time.Duration) (*DB, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		// pgx のエラーは、接続の指定の内容を含みうるため、包まない。
		return nil, errors.New("pgdb: 接続の指定を、読めなかった")
	}
	cfg.Password = password
	// ロックを待つ時間は、接続のたびに効かせる。単位を省いた値は、ミリ秒である。
	cfg.RuntimeParams["lock_timeout"] = strconv.FormatInt(lockTimeout.Milliseconds(), 10)
	db := stdlib.OpenDB(*cfg)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("pgdb: 保管先に、接続できなかった: %w", err)
	}
	return &DB{db: db}, nil
}

// Close は、保管先を閉じる。
func (d *DB) Close() error { return d.db.Close() }

// Exec は、文を実行し、変わった行の数を返す。
func (d *DB) Exec(ctx context.Context, query statement, args ...any) (int64, error) {
	return execOn(ctx, d.db, query, args)
}

// QueryRow は、1行を読む。
func (d *DB) QueryRow(ctx context.Context, query statement, args ...any) Row {
	return Row{row: d.db.QueryRowContext(ctx, string(query), args...)}
}

// Query は、複数の行を、行ごとに、each に渡す。
func (d *DB) Query(ctx context.Context, each func(scan func(dest ...any) error) error, query statement, args ...any) error {
	return queryOn(ctx, d.db, each, query, args)
}

// InTx は、fn を、1つのトランザクションの中で呼ぶ。
//
// fn が、エラーを返した場合は、取り消して、そのエラーを、そのまま返す。返さなかった場合は、コミットする。
func (d *DB) InTx(ctx context.Context, fn func(tx *Tx) error) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("pgdb: トランザクションを始められなかった: %w", err)
	}
	// コミットの後では、何もしない。fn の中の異常(パニック)でも、取り消す。
	defer func() { _ = tx.Rollback() }()
	if err := fn(&Tx{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("pgdb: コミットできなかった: %w", err)
	}
	return nil
}

// Exec は、文を実行し、変わった行の数を返す。
func (t *Tx) Exec(ctx context.Context, query statement, args ...any) (int64, error) {
	return execOn(ctx, t.tx, query, args)
}

// QueryRow は、1行を読む。
func (t *Tx) QueryRow(ctx context.Context, query statement, args ...any) Row {
	return Row{row: t.tx.QueryRowContext(ctx, string(query), args...)}
}

// Query は、複数の行を、行ごとに、each に渡す。
func (t *Tx) Query(ctx context.Context, each func(scan func(dest ...any) error) error, query statement, args ...any) error {
	return queryOn(ctx, t.tx, each, query, args)
}

func execOn(ctx context.Context, r runner, query statement, args []any) (int64, error) {
	res, err := r.ExecContext(ctx, string(query), args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// queryOn は、行を読み終えて、閉じてから、戻る。
func queryOn(ctx context.Context, r runner, each func(scan func(dest ...any) error) error, query statement, args []any) (err error) {
	rows, err := r.QueryContext(ctx, string(query), args...)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	for rows.Next() {
		if err := each(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}
