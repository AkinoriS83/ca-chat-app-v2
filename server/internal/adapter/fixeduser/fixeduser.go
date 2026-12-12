// Package fixeduser は、アダプター(出力側)として、固定ユーザーを返す。
//
// パッケージの全体が、仮実装である(WS-T1)。フェーズ1で、登録した利用者を保管するアダプターに、パッケージごと替える。
package fixeduser

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// users は、3人の固定ユーザー(仕様「仮実装」)。利用者のIDには、識別名を、そのまま使う。保管先には、置かない。
var users = [...]domain.User{
	{ID: "alice", DisplayName: "アリス"},
	{ID: "bob", DisplayName: "ボブ"},
	{ID: "carol", DisplayName: "キャロル"},
}

// Directory は、固定ユーザーを返す、outport.UserDirectory の実装。
type Directory struct{}

var _ outport.UserDirectory = Directory{}

// New は、Directory を作る。
func New() Directory { return Directory{} }

// Find は、IDが一致する固定ユーザーを返す。
func (Directory) Find(_ context.Context, id domain.UserID) (domain.User, bool, error) {
	for _, u := range users {
		if u.ID == id {
			return u, true, nil
		}
	}
	return domain.User{}, false, nil
}

// List は、3人を、決まった順(alice、bob、carol)で返す。
func (Directory) List(context.Context) ([]domain.User, error) {
	return users[:], nil
}
