package sqlstore

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlstore/sqldb"
)

// dialect は、保管先によって、文を変える必要がある操作(ADR-0016)。
//
// 保管先ごとに、実装を、1つ置く(postgresDialect、sqliteDialect)。どの実装を使うかは、保管先を開く操作
// (OpenPostgres、OpenSQLite)が決める。保管先の種類を見て、条件文で、文を選ぶことは、しない。
// 実装は、自分の保管先の文を、定数として、口に渡す。文を、値として持たない。
// 両方の保管先が受け付ける文で足りる操作は、ここに置かず、出力ポートを実装する型に、1度だけ書く(レビューで確かめる)。
type dialect interface {
	// createTables は、表がなければ作る。
	createTables(ctx context.Context, db *sqldb.DB) error
	// conversationForSave は、メッセージの保管のために、2人の会話の行(id)を引く。
	// 戻った後、トランザクションの終わりまで、同じ会話への、ほかの保管が、次の位置を決めないことを、保証する。
	conversationForSave(ctx context.Context, tx *sqldb.Tx, low, high string) sqldb.Row
}

// lockTimeout は、PostgreSQL で、ロックを待つ時間。SQLite の、書き込みを待つ時間(sqldb)と同じ、5秒とする。
// 端末が、操作の完了を待つ時間(10秒)より短くし、待ちが尽きた場合に、処理の失敗の応答が、端末の待ちより先に、届くようにするためである。
const lockTimeout = 5 * time.Second

// postgresDialect は、PostgreSQL の実装。
type postgresDialect struct{}

var _ dialect = postgresDialect{}

func (postgresDialect) createTables(ctx context.Context, db *sqldb.DB) error {
	_, err := db.Exec(ctx, schemaPostgres)
	return err
}

// PostgreSQL は、書き込みを、並行して行うため、会話の行を、ロックして引く。
// 同じ会話への保管は、ロックを得る時点で、先のトランザクションの終わりを待つ。
func (postgresDialect) conversationForSave(ctx context.Context, tx *sqldb.Tx, low, high string) sqldb.Row {
	return tx.QueryRow(ctx, `SELECT id FROM conversations WHERE user_low = $1 AND user_high = $2 FOR UPDATE`, low, high)
}

// sqliteDialect は、SQLite の実装。
type sqliteDialect struct{}

var _ dialect = sqliteDialect{}

func (sqliteDialect) createTables(ctx context.Context, db *sqldb.DB) error {
	_, err := db.Exec(ctx, schemaSQLite)
	return err
}

// SQLite は、トランザクションを、書き込みとして始めるため(sqldb)、書き込みが、1つずつ順に行われる。
// 行のロックは、要らず、文法にもない。
func (sqliteDialect) conversationForSave(ctx context.Context, tx *sqldb.Tx, low, high string) sqldb.Row {
	return tx.QueryRow(ctx, `SELECT id FROM conversations WHERE user_low = $1 AND user_high = $2`, low, high)
}
