package sqlstore

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// --- 会話の一覧と、会話の相手(outport.ConversationDirectory)

// Conversations は、outport.ConversationDirectory の実装。
type Conversations struct {
	db *sqldb.DB
}

var _ outport.ConversationDirectory = Conversations{}

// Conversations は、会話の一覧を返す。
func (s *Store) Conversations() Conversations { return Conversations{db: s.db} }

// List は、user が含まれる、成立している会話を、並びの順に、limit 件まで返す(ADR-0019)。
//
//   - 並びの値は、取得のたびに、保管しているメッセージから求める。写しを持たない。
//   - 会話ごとの最後のメッセージは、主キー(会話と、位置)の索引で、位置の最大の1件を引く。全体を、集計しない。
//   - 並びの値を、起点の組と、行の値の比較で比べる。日時と、相手のIDの、どちらも大きい方を先とする。
//     相手のIDの大小は、PostgreSQL では、照合順序に依る。今のIDの形(16進の小文字)では、バイトの順と一致する。
//   - 文は、起点の有無で、分けない。起点がない場合は、どの日時よりも大きい値を渡す。
func (s Conversations) List(ctx context.Context, user domain.UserID, after *domain.ConversationRank, limit int) ([]domain.Conversation, error) {
	afterMs, afterID := int64(math.MaxInt64), ""
	if after != nil {
		afterMs, afterID = after.LastSentAt.UnixMilli(), string(after.PartnerID)
	}
	convs := []domain.Conversation{}
	err := s.db.Query(ctx, func(scan func(dest ...any) error) error {
		var row userRow
		var position, sentAtMs int64
		if err := scan(&row.id, &row.handle, &row.displayName, &row.updatedAtMs, &position, &sentAtMs); err != nil {
			return err
		}
		convs = append(convs, domain.Conversation{
			Partner:      row.restore(),
			LastPosition: position,
			LastSentAt:   time.UnixMilli(sentAtMs).UTC(),
		})
		return nil
	}, `
SELECT u.id, u.handle, u.display_name, u.profile_updated_at_ms, l.position, l.sent_at_ms
FROM (
  SELECT CASE WHEN c.user_low = $1 THEN c.user_high ELSE c.user_low END AS partner_id,
         m.position, m.sent_at_ms
  FROM conversations AS c
  JOIN messages AS m ON m.conversation_id = c.id
   AND m.position = (SELECT MAX(x.position) FROM messages AS x WHERE x.conversation_id = c.id)
  WHERE c.user_low = $1 OR c.user_high = $1
) AS l
JOIN users AS u ON u.id = l.partner_id
WHERE (l.sent_at_ms, l.partner_id) < ($2, $3)
ORDER BY l.sent_at_ms DESC, l.partner_id DESC
LIMIT $4`, string(user), afterMs, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("sqlstore: 会話の一覧を引けなかった: %w", err)
	}
	return convs, nil
}

// Partners は、user と、会話が成立している、すべての利用者のIDを返す(ADR-0026「届ける宛先」)。
//
// 会話の行は、最初のメッセージと、同じトランザクションで作る(Messages.Save)ため、行があることが、成立していることである。
func (s Conversations) Partners(ctx context.Context, user domain.UserID) ([]domain.UserID, error) {
	ids := []domain.UserID{}
	err := s.db.Query(ctx, func(scan func(dest ...any) error) error {
		var id string
		if err := scan(&id); err != nil {
			return err
		}
		ids = append(ids, domain.UserID(id))
		return nil
	}, `
SELECT CASE WHEN c.user_low = $1 THEN c.user_high ELSE c.user_low END
FROM conversations AS c
WHERE c.user_low = $1 OR c.user_high = $1`, string(user))
	if err != nil {
		return nil, fmt.Errorf("sqlstore: 会話の相手を引けなかった: %w", err)
	}
	return ids, nil
}
