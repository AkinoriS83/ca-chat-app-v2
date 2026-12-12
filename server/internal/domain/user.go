// Package domain は、ドメイン(利用者、会話、メッセージと、それらが常に満たす規則)を置く。
//
// 通信方式、保管先、時刻の取得、誰が操作しているかを、知らない(ADR-0003)。
package domain

// UserID は、利用者のID。
//
// 本スライスでは、固定ユーザーの識別名を、そのまま使う(仮実装、WS-T1)。
type UserID string

// User は、利用者。
type User struct {
	ID          UserID
	DisplayName string
}
