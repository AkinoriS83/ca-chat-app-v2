// Package sqlitestore は、アダプター(出力側)として、保管を、SQLite で実装する。自動テストと、E2Eテストの保管先である(ADR-0011)。
//
// SQL と、SQLite に固有の記述は、このパッケージの外に出さない(ADR-0006)。
// 問い合わせは、口(sqlitedb)を通して発行する。文は、定数として書き、値は、すべて、プレースホルダーで渡す(WS-24、RL-29)。
// 定数の文の中に、値を書かない。
// ドメインの規則による判定(検証、認可、有効期限)は、行わない。ドメインの型を、データとして受け取り、組み立て直して返す(ADR-0003)。
package sqlitestore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlitestore/sqlitedb"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// InMemory は、インメモリデータベースを表す、保管の場所の指定。
const InMemory = sqlitedb.InMemory

// schema は、表の定義。起動時に、なければ作る。あらかじめ入れる行は、ない(RL-32)。
//
//   - users の、連絡先と、識別名の、重複を許さない制約が、重複を防ぐ(RL-07、RL-08)。値は、揃えた形で入る(RL-06)。
//   - applications の主キー(連絡先)が、同じ連絡先の、有効な申し込みを、1つにする(RL-04)。
//   - 資格の列(credential_digest)には、変換した値だけが入る(RL-26)。
//   - conversations の user_low、user_high は、domain.Pair が並べ直した順の、2人のIDである。
//     2人の組の、重複を許さない制約が、同じ2人の間の会話を、1つにする(WS-06)。id は、このパッケージの外に出さない。
//   - messages の主キー(会話と、位置)が、会話の順序を定め、最新から、件数を限って取得するための索引になる(WS-15)。
//   - 送信者と、送信の識別子の組の、重複を許さない制約が、同じ送信を、1つにする(WS-11)。
//   - 時刻(sent_at_ms、expires_at_ms)は、協定世界時の、1970-01-01 00:00:00 からの経過を、ミリ秒の整数で持つ(WS-D3)。
const schema = `
CREATE TABLE IF NOT EXISTS users (
  id           TEXT PRIMARY KEY,
  contact      TEXT NOT NULL UNIQUE,
  handle       TEXT NOT NULL UNIQUE,
  display_name TEXT NOT NULL,
  secret_hash  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS applications (
  contact           TEXT PRIMARY KEY,
  credential_digest TEXT NOT NULL UNIQUE,
  expires_at_ms     BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
  credential_digest TEXT PRIMARY KEY,
  mark              TEXT NOT NULL UNIQUE,
  user_id           TEXT NOT NULL REFERENCES users (id),
  expires_at_ms     BIGINT NOT NULL
);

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

// Store は、開いた保管先。出力ポートを、自身では、実装しない。
//
// 出力ポートごとに、実装する型を、1つ置く(Users、Accounts、Applications、Sessions、Messages)。
// 1つの型が、複数の出力ポートを実装する形にしない。出力ポートが、同じ名前の操作を持つと、実装できなくなるためである。
// どの型も、Store と、同じ保管先を指す。
type Store struct {
	db *sqlitedb.DB
}

// Open は、保管先を開き、表がなければ作る。
//
// location は、ファイルの場所、または、InMemory である。ファイルの場所に、「?」を含めることは、できない。
func Open(ctx context.Context, location string) (*Store, error) {
	db, err := sqlitedb.Open(ctx, location)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlitestore: 表を作れなかった: %w", err)
	}
	return &Store{db: db}, nil
}

// Close は、保管先を閉じる。
func (s *Store) Close() error {
	return s.db.Close()
}

// --- メッセージと、会話(outport.MessageStore)

// Messages は、outport.MessageStore の、SQLite による実装。
type Messages struct {
	db *sqlitedb.DB
}

var _ outport.MessageStore = Messages{}

// Messages は、メッセージと、会話の保管を返す。
func (s *Store) Messages() Messages { return Messages{db: s.db} }

// FindBySend は、送信者と、送信の識別子が同じメッセージを、既に保管していれば、返す。
func (s Messages) FindBySend(ctx context.Context, sender domain.UserID, sendID domain.SendID) (domain.Message, bool, error) {
	var row messageRow
	found, err := s.db.QueryRow(ctx, `
SELECT c.user_low, c.user_high, m.position, m.sender_id, m.send_id, m.body, m.sent_at_ms
FROM messages AS m
JOIN conversations AS c ON c.id = m.conversation_id
WHERE m.sender_id = ? AND m.send_id = ?`, string(sender), sendID.String()).Scan(
		&row.userLow, &row.userHigh, &row.position, &row.senderID, &row.sendID, &row.body, &row.sentAtMs)
	if err != nil {
		return domain.Message{}, false, fmt.Errorf("sqlitestore: 送信を引けなかった: %w", err)
	}
	if !found {
		return domain.Message{}, false, nil
	}
	msg, err := row.restore()
	if err != nil {
		return domain.Message{}, false, err
	}
	return msg, true, nil
}

// errSameSend は、同じ送信を、既に保管していたことを、トランザクションの外へ伝える。
var errSameSend = errors.New("sqlitestore: 同じ送信を、既に保管している")

// Save は、会話がなければ成立させ、メッセージを保管する。1つのトランザクションで行う。
//
// 位置は、出力ポートの約束の通り、会話ごとの、1から始まる連番とする。
// 重複なく決められるのは、トランザクションを、書き込みとして始めるため、書き込みが、1つずつ順に行われるためである。
// 主キーの制約が、手順の誤りに対する保証になる。
// 途中で失敗した場合は、取り消す。会話だけが残ることは、ない(WS-27)。
func (s Messages) Save(ctx context.Context, draft domain.Draft) (domain.Message, bool, error) {
	low, high := string(draft.Pair.Low()), string(draft.Pair.High())
	var position int64
	var sentAt time.Time

	err := s.db.InTx(ctx, func(tx *sqlitedb.Tx) error {
		// 1. 会話を入れる。2人の組の制約に当たった場合は、何もしない(既にある会話に、メッセージを入れる。WS-06)。
		if _, err := tx.Exec(ctx, `
INSERT INTO conversations (user_low, user_high) VALUES (?, ?)
ON CONFLICT (user_low, user_high) DO NOTHING`, low, high); err != nil {
			return fmt.Errorf("sqlitestore: 会話を保管できなかった: %w", err)
		}
		var conversationID int64
		if found, err := tx.QueryRow(ctx,
			`SELECT id FROM conversations WHERE user_low = ? AND user_high = ?`, low, high).Scan(&conversationID); err != nil || !found {
			return fmt.Errorf("sqlitestore: 会話を引けなかった: %w", errors.Join(err, errNotFound(found)))
		}

		// 2. 次の位置を決める。メッセージがない場合は、1とする。
		if _, err := tx.QueryRow(ctx,
			`SELECT COALESCE(MAX(position), 0) + 1 FROM messages WHERE conversation_id = ?`, conversationID).Scan(&position); err != nil {
			return fmt.Errorf("sqlitestore: 位置を決められなかった: %w", err)
		}

		// 3. 送信の日時を決める。トランザクションの中で取るのは、位置の順と、日時の順が、食い違わないようにするためである。
		sentAt = time.Now().UTC().Truncate(time.Millisecond)

		// 4. メッセージを入れる。送信者と、送信の識別子の組の制約に当たった場合は、何もしない。
		inserted, err := tx.Exec(ctx, `
INSERT INTO messages (conversation_id, position, sender_id, send_id, body, sent_at_ms)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (sender_id, send_id) DO NOTHING`,
			conversationID, position, string(draft.Sender), draft.SendID.String(), draft.Body.String(), sentAt.UnixMilli())
		if err != nil {
			return fmt.Errorf("sqlitestore: メッセージを保管できなかった: %w", err)
		}
		// 5. 入らなかった場合は、同じ送信を、既に保管している。取り消す(手順1で入れた会話を、残さないため)。
		if inserted == 0 {
			return errSameSend
		}
		return nil
	})
	if errors.Is(err, errSameSend) {
		// 最初に保管したメッセージを返す。
		first, found, err := s.FindBySend(ctx, draft.Sender, draft.SendID)
		if err != nil {
			return domain.Message{}, false, err
		}
		if !found {
			return domain.Message{}, false, errors.New("sqlitestore: 同じ送信の、最初に保管したメッセージが、見つからない")
		}
		return first, false, nil
	}
	if err != nil {
		return domain.Message{}, false, err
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
func (s Messages) Latest(ctx context.Context, pair domain.Pair, limit int) ([]domain.Message, error) {
	msgs := []domain.Message{}
	err := s.db.Query(ctx, func(scan func(dest ...any) error) error {
		var row messageRow
		if err := scan(&row.userLow, &row.userHigh, &row.position, &row.senderID, &row.sendID, &row.body, &row.sentAtMs); err != nil {
			return err
		}
		msg, err := row.restore()
		if err != nil {
			return err
		}
		msgs = append(msgs, msg)
		return nil
	}, `
SELECT c.user_low, c.user_high, m.position, m.sender_id, m.send_id, m.body, m.sent_at_ms
FROM messages AS m
JOIN conversations AS c ON c.id = m.conversation_id
WHERE c.user_low = ? AND c.user_high = ?
ORDER BY m.position DESC
LIMIT ?`, string(pair.Low()), string(pair.High()), limit)
	if err != nil {
		return nil, fmt.Errorf("sqlitestore: 履歴を引けなかった: %w", err)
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

// errNotFound は、あるはずの行が、なかった場合のエラーを返す。found が true の場合は、nil を返す。
func errNotFound(found bool) error {
	if found {
		return nil
	}
	return errors.New("行がない")
}
