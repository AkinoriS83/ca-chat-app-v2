package domain

import "time"

// Draft は、保管する前のメッセージ。
type Draft struct {
	Pair   Pair
	Sender UserID
	Body   Body
	SendID SendID
}

// Message は、保管したメッセージ。
type Message struct {
	Pair   Pair
	Sender UserID
	Body   Body
	SendID SendID
	// Position は、保管した順の位置。会話ごとの、1から始まる連番である。
	// 規則は、出力ポートが、保管の操作の約束として定める。
	Position int64
	// SentAt は、送信の日時。保管の時点である(WS-D3)。
	SentAt time.Time
}
