// Package sqlitestore は、アダプター(出力側)として、メッセージと会話の保管を、SQLite で実装する。
//
// SQL と、SQLite に固有の記述は、このパッケージの外に出さない(ADR-0006)。
// 値は、すべて、プレースホルダーで渡す。文字列の連結で、問い合わせを組み立てない(WS-24)。
// ドメインの規則による判定(検証、認可)は、行わない。ドメインの型を、データとして受け取り、組み立て直して返す(ADR-0003)。
package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	// SQLite のドライバ(名前は "sqlite")を、登録する。
	_ "modernc.org/sqlite"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// InMemory は、インメモリデータベースを表す、保管の場所の指定。
const InMemory = ":memory:"

// connParams は、接続の指定(DSN)に含めて、接続のたびに効かせる指定。
//
//   - 書き込みを待つ時間は、5秒とする。端末が、送信の完了を待つ時間(10秒)より短くし、
//     待ちが尽きた場合に、処理の失敗の応答が、端末の待ちより先に、届くようにするためである。
//   - 外部キーを、強制する。
//   - トランザクションは、書き込みとして始める。読み取りで始めて、途中で書き込みに切り替える処理は、
//     待つ時間を指定しても、失敗することがあるためである(ADR-0006「同時の書き込み」)。
const connParams = "_busy_timeout=5000&_foreign_keys=1&_txlock=immediate"

// schema は、表の定義。起動時に、なければ作る。
//
//   - conversations の user_low、user_high は、domain.Pair が並べ直した順の、2人のIDである。
//     2人の組の、重複を許さない制約が、同じ2人の間の会話を、1つにする(WS-06)。id は、このパッケージの外に出さない。
//   - messages の主キー(会話と、位置)が、会話の順序を定め、最新から、件数を限って取得するための索引になる(WS-15)。
//   - 送信者と、送信の識別子の組の、重複を許さない制約が、同じ送信を、1つにする(WS-11)。
//   - sent_at_ms は、協定世界時の、1970-01-01 00:00:00 からの経過を、ミリ秒の整数で持つ(WS-D3)。
const schema = `
CREATE TABLE IF NOT EXISTS conversations (
  id        INTEGER PRIMARY KEY,
  user_low  TEXT NOT NULL,
  user_high TEXT NOT NULL,
  UNIQUE (user_low, user_high)
);

CREATE TABLE IF NOT EXISTS messages (
  conversation_id INTEGER NOT NULL REFERENCES conversations (id),
  position        INTEGER NOT NULL,
  sender_id       TEXT NOT NULL,
  send_id         TEXT NOT NULL,
  body            TEXT NOT NULL,
  sent_at_ms      INTEGER NOT NULL,
  PRIMARY KEY (conversation_id, position),
  UNIQUE (sender_id, send_id)
);
`

// Store は、outport.MessageStore の、SQLite による実装。
type Store struct {
	db *sql.DB
}

var _ outport.MessageStore = (*Store)(nil)

// Open は、保管先を開き、表がなければ作る。
//
// location は、ファイルの場所、または、InMemory である。ファイルの場所に、「?」を含めることは、できない。
func Open(ctx context.Context, location string) (*Store, error) {
	if location == "" {
		return nil, errors.New("sqlitestore: 保管の場所が、指定されていない")
	}
	if strings.Contains(location, "?") {
		return nil, errors.New("sqlitestore: 保管の場所に、「?」を含めることは、できない")
	}
	db, err := sql.Open("sqlite", location+"?"+connParams)
	if err != nil {
		return nil, fmt.Errorf("sqlitestore: 保管先を開けなかった: %w", err)
	}
	if location == InMemory {
		// インメモリデータベースは、接続ごとに、別のデータベースになる。接続を、1つにし、閉じさせない
		// (閉じると、保管データが消えるため)。自動テストと、E2Eテストだけに関わる指定である(ADR-0006)。
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxLifetime(0)
		db.SetConnMaxIdleTime(0)
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlitestore: 表を作れなかった: %w", err)
	}
	return &Store{db: db}, nil
}

// Close は、保管先を閉じる。
func (s *Store) Close() error {
	return s.db.Close()
}

// queryer は、*sql.DB と、*sql.Tx に共通の、1行を引く操作。
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

const selectBySend = `
SELECT c.user_low, c.user_high, m.position, m.sender_id, m.send_id, m.body, m.sent_at_ms
FROM messages AS m
JOIN conversations AS c ON c.id = m.conversation_id
WHERE m.sender_id = ? AND m.send_id = ?`

// FindBySend は、送信者と、送信の識別子が同じメッセージを、既に保管していれば、返す。
func (s *Store) FindBySend(ctx context.Context, sender domain.UserID, sendID domain.SendID) (domain.Message, bool, error) {
	return findBySend(ctx, s.db, sender, sendID)
}

func findBySend(ctx context.Context, q queryer, sender domain.UserID, sendID domain.SendID) (domain.Message, bool, error) {
	var row messageRow
	err := q.QueryRowContext(ctx, selectBySend, string(sender), sendID.String()).Scan(
		&row.userLow, &row.userHigh, &row.position, &row.senderID, &row.sendID, &row.body, &row.sentAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Message{}, false, nil
	}
	if err != nil {
		return domain.Message{}, false, fmt.Errorf("sqlitestore: 送信を引けなかった: %w", err)
	}
	msg, err := row.restore()
	if err != nil {
		return domain.Message{}, false, err
	}
	return msg, true, nil
}

// Save は、会話がなければ成立させ、メッセージを保管する。1つのトランザクションで行う。
//
// 位置は、出力ポートの約束の通り、会話ごとの、1から始まる連番とする。
// 重複なく決められるのは、トランザクションを、書き込みとして始めるため、書き込みが、1つずつ順に行われるためである。
// 主キーの制約が、手順の誤りに対する保証になる。
func (s *Store) Save(ctx context.Context, draft domain.Draft) (domain.Message, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Message{}, false, fmt.Errorf("sqlitestore: トランザクションを始められなかった: %w", err)
	}
	// 途中で失敗した場合は、取り消す。会話だけが残ることは、ない(WS-27)。コミットの後では、何もしない。
	defer func() { _ = tx.Rollback() }()

	low, high := string(draft.Pair.Low()), string(draft.Pair.High())

	// 1. 会話を入れる。2人の組の制約に当たった場合は、何もしない(既にある会話に、メッセージを入れる。WS-06)。
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO conversations (user_low, user_high) VALUES (?, ?)
		 ON CONFLICT (user_low, user_high) DO NOTHING`, low, high); err != nil {
		return domain.Message{}, false, fmt.Errorf("sqlitestore: 会話を保管できなかった: %w", err)
	}
	var conversationID int64
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM conversations WHERE user_low = ? AND user_high = ?`, low, high).Scan(&conversationID); err != nil {
		return domain.Message{}, false, fmt.Errorf("sqlitestore: 会話を引けなかった: %w", err)
	}

	// 2. 次の位置を決める。メッセージがない場合は、1とする。
	var position int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position), 0) + 1 FROM messages WHERE conversation_id = ?`, conversationID).Scan(&position); err != nil {
		return domain.Message{}, false, fmt.Errorf("sqlitestore: 位置を決められなかった: %w", err)
	}

	// 3. 送信の日時を決める。トランザクションの中で取るのは、位置の順と、日時の順が、食い違わないようにするためである。
	sentAt := time.Now().UTC().Truncate(time.Millisecond)

	// 4. メッセージを入れる。送信者と、送信の識別子の組の制約に当たった場合は、何もしない。
	res, err := tx.ExecContext(ctx,
		`INSERT INTO messages (conversation_id, position, sender_id, send_id, body, sent_at_ms)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (sender_id, send_id) DO NOTHING`,
		conversationID, position, string(draft.Sender), draft.SendID.String(), draft.Body.String(), sentAt.UnixMilli())
	if err != nil {
		return domain.Message{}, false, fmt.Errorf("sqlitestore: メッセージを保管できなかった: %w", err)
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return domain.Message{}, false, fmt.Errorf("sqlitestore: 保管の結果を確かめられなかった: %w", err)
	}

	// 5. 入った場合は、コミットする。入らなかった場合は、同じ送信を、既に保管している。
	//    トランザクションを取り消し(手順1で入れた会話を、残さないため)、最初に保管したメッセージを返す。
	if inserted == 0 {
		if err := tx.Rollback(); err != nil {
			return domain.Message{}, false, fmt.Errorf("sqlitestore: トランザクションを取り消せなかった: %w", err)
		}
		first, found, err := findBySend(ctx, s.db, draft.Sender, draft.SendID)
		if err != nil {
			return domain.Message{}, false, err
		}
		if !found {
			return domain.Message{}, false, errors.New("sqlitestore: 同じ送信の、最初に保管したメッセージが、見つからない")
		}
		return first, false, nil
	}
	if err := tx.Commit(); err != nil {
		return domain.Message{}, false, fmt.Errorf("sqlitestore: コミットできなかった: %w", err)
	}
	return domain.Message{
		Pair:     draft.Pair,
		Sender:   draft.Sender,
		Body:     draft.Body,
		SendID:   draft.SendID,
		Position: position,
		SentAt:   sentAt,
	}, true, nil
}

// Latest は、会話の、最新のメッセージから遡って、limit 件までを、会話の順序(古いものが先)で返す。
func (s *Store) Latest(ctx context.Context, pair domain.Pair, limit int) (msgs []domain.Message, err error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT c.user_low, c.user_high, m.position, m.sender_id, m.send_id, m.body, m.sent_at_ms
FROM messages AS m
JOIN conversations AS c ON c.id = m.conversation_id
WHERE c.user_low = ? AND c.user_high = ?
ORDER BY m.position DESC
LIMIT ?`, string(pair.Low()), string(pair.High()), limit)
	if err != nil {
		return nil, fmt.Errorf("sqlitestore: 履歴を引けなかった: %w", err)
	}
	// 行を読み終えて、閉じてから、戻る。行を読んでいる途中で、別の問い合わせを行わない(接続が1つのときに、止まるため)。
	defer func() {
		if cerr := rows.Close(); cerr != nil && err == nil {
			msgs, err = nil, fmt.Errorf("sqlitestore: 履歴を読み終えられなかった: %w", cerr)
		}
	}()

	msgs = []domain.Message{}
	for rows.Next() {
		var row messageRow
		if err := rows.Scan(&row.userLow, &row.userHigh, &row.position, &row.senderID, &row.sendID, &row.body, &row.sentAtMs); err != nil {
			return nil, fmt.Errorf("sqlitestore: 履歴の行を読めなかった: %w", err)
		}
		msg, err := row.restore()
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlitestore: 履歴を読めなかった: %w", err)
	}
	// 位置の大きい順に取得したものを、会話の順序に並べ直す。
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, nil
}

// messageRow は、保管した1件のメッセージの、列の値。
type messageRow struct {
	userLow, userHigh string
	position          int64
	senderID          string
	sendID            string
	body              string
	sentAtMs          int64
}

// restore は、保管した値から、メッセージを組み立て直す。本文と、送信の識別子の検証を、やり直さない。
func (r messageRow) restore() (domain.Message, error) {
	pair, err := domain.NewPair(domain.UserID(r.userLow), domain.UserID(r.userHigh))
	if err != nil {
		return domain.Message{}, fmt.Errorf("sqlitestore: 保管した会話の2人を、再現できなかった: %w", err)
	}
	return domain.Message{
		Pair:     pair,
		Sender:   domain.UserID(r.senderID),
		Body:     domain.RestoreBody(r.body),
		SendID:   domain.RestoreSendID(r.sendID),
		Position: r.position,
		SentAt:   time.UnixMilli(r.sentAtMs).UTC(),
	}, nil
}
