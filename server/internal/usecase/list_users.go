package usecase

import (
	"context"
	"fmt"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// ListUsers は、固定ユーザーの一覧を返す。仮実装(WS-T2、WS-T3)であり、フェーズ1で、型ごと取り除く。
//
// 利用者を選ぶための操作であるため、仮の身元を、求めない。
type ListUsers struct {
	users outport.UserDirectory
}

var _ inport.ListUsers = (*ListUsers)(nil)

// NewListUsers は、ListUsers を作る。
func NewListUsers(users outport.UserDirectory) *ListUsers {
	return &ListUsers{users: users}
}

// Execute は、すべての固定ユーザーを返す。
func (uc *ListUsers) Execute(ctx context.Context) ([]inport.UserOutput, error) {
	users, err := uc.users.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("利用者の一覧を引けなかった: %w", err)
	}
	outs := make([]inport.UserOutput, 0, len(users))
	for _, u := range users {
		outs = append(outs, inport.UserOutput{ID: string(u.ID), DisplayName: u.DisplayName})
	}
	return outs, nil
}
