package usecase

import "strconv"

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
