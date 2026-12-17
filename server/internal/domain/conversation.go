package domain

import "time"

// Conversation は、ある利用者から見た、成立している1on1会話。
type Conversation struct {
	// Partner は、会話の相手のプロフィール。
	Partner User
	// LastPosition は、最後のメッセージ(位置が最も大きいもの)の位置。
	LastPosition int64
	// LastSentAt は、最後のメッセージの送信の日時。
	LastSentAt time.Time
}

// ConversationRank は、会話の一覧の並びの値(ADR-0019)。
//
// 最後のメッセージの送信の日時、相手のIDの順に比べ、どちらも、大きい方を先に並べる。
// 同じ規則を、端末も持つ。変える場合は、保管の問い合わせと、端末を、あわせて直す。
type ConversationRank struct {
	LastSentAt time.Time
	PartnerID  UserID
}

// Rank は、会話の、並びの値を返す。
func (c Conversation) Rank() ConversationRank {
	return ConversationRank{LastSentAt: c.LastSentAt, PartnerID: c.Partner.ID}
}
