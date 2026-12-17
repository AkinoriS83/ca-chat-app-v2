package usecase

import (
	"strconv"
	"strings"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
)

// 起点の文字列(端末が、中身を解釈せずに、次の要求に添える値)と、出力ポートに渡す値の間の変換。
//
// 起点は、端末が、既に持つ値だけからなる。ほかの会話の有無も、送信の量も、推し量れない(ADR-0005「帰結」、ADR-0019)。
// 起点は、並びの中の位置を示すだけであり、どの会話とメッセージを返してよいかの判定には、使わない(ADR-0019)。
// 数は、余分な0と符号のない、10進で書く。読み取った値を書き直して、元の文字列と一致する場合だけ、正しい形式とする。

// formatPositionCursor は、履歴の起点(位置)を作る。
func formatPositionCursor(position int64) string {
	return strconv.FormatInt(position, 10)
}

// parsePositionCursor は、履歴の起点を読み取る。位置は、1以上である。
func parsePositionCursor(raw string) (int64, bool) {
	position, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || position < 1 || formatPositionCursor(position) != raw {
		return 0, false
	}
	return position, true
}

// formatRankCursor は、一覧の起点を作る。形は、<日時>_<相手のID> であり、日時は、1970-01-01 00:00:00 からのミリ秒である。
func formatRankCursor(rank domain.ConversationRank) string {
	return strconv.FormatInt(rank.LastSentAt.UnixMilli(), 10) + "_" + string(rank.PartnerID)
}

// parseRankCursor は、一覧の起点を読み取る。日時は、0以上、相手のIDは、利用者のIDの形である。
func parseRankCursor(raw string) (domain.ConversationRank, bool) {
	rawMs, rawID, found := strings.Cut(raw, "_")
	if !found {
		return domain.ConversationRank{}, false
	}
	ms, err := strconv.ParseInt(rawMs, 10, 64)
	if err != nil || ms < 0 || strconv.FormatInt(ms, 10) != rawMs {
		return domain.ConversationRank{}, false
	}
	partner, ok := domain.ParseUserID(rawID)
	if !ok {
		return domain.ConversationRank{}, false
	}
	return domain.ConversationRank{LastSentAt: time.UnixMilli(ms).UTC(), PartnerID: partner}, true
}
