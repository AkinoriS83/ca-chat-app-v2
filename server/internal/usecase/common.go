// Package usecase は、ユースケース(操作ごとの手順)を置く。
//
// 操作ごとに、型を1つ置く。それぞれが、入力ポートの口を1つ実装し、使う出力ポートだけを受け取る。
// 通信方式と、保管先を、知らない(ADR-0003)。
package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

func rejected(reason inport.Reason) error {
	return &inport.RejectedError{Reason: reason}
}

// resolveActor は、仮の身元から、操作している利用者を決める(WS-D7)。
//
// 仮実装(WS-T2)であり、フェーズ1で、認証に置き換える。
// 引けなかった場合は、処理の失敗とし、呼び出した側は、操作を行わない(WS-27)。
func resolveActor(ctx context.Context, users outport.UserDirectory, identity string) (domain.User, error) {
	if identity == "" {
		return domain.User{}, rejected(inport.ReasonIdentity)
	}
	user, found, err := users.Find(ctx, domain.UserID(identity))
	if err != nil {
		return domain.User{}, fmt.Errorf("操作している利用者を引けなかった: %w", err)
	}
	if !found {
		return domain.User{}, rejected(inport.ReasonIdentity)
	}
	return user, nil
}

// resolveConversation は、操作している利用者と、指定された相手から、会話の2人を決める(WS-D8)。
//
// 送信と、履歴の取得は、この同じ関数を通るため、同じ理由で拒否する(WS-17)。
// 戻り値の2人は、常に、操作している利用者を含む(WS-30)。
func resolveConversation(ctx context.Context, users outport.UserDirectory, actor domain.User, partnerID string) (domain.Pair, error) {
	pair, err := domain.NewPair(actor.ID, domain.UserID(partnerID))
	if err != nil {
		if errors.Is(err, domain.ErrSelfPair) {
			return domain.Pair{}, rejected(inport.ReasonPartnerIsSelf)
		}
		return domain.Pair{}, fmt.Errorf("会話の2人を決められなかった: %w", err)
	}
	_, found, err := users.Find(ctx, domain.UserID(partnerID))
	if err != nil {
		return domain.Pair{}, fmt.Errorf("相手を引けなかった: %w", err)
	}
	if !found {
		return domain.Pair{}, rejected(inport.ReasonPartnerNotFound)
	}
	return pair, nil
}

// toMessageOutput は、メッセージを、viewer から見た、端末へ渡す形に変換する。
//
// viewer が、会話の2人のどちらでもない場合は、ok が false になる。呼び出した側は、その利用者に、渡さない(AC-6)。
func toMessageOutput(msg domain.Message, viewer domain.UserID) (out inport.MessageOutput, ok bool) {
	partner, ok := msg.Pair.Other(viewer)
	if !ok {
		return inport.MessageOutput{}, false
	}
	out = inport.MessageOutput{
		PartnerID: string(partner),
		Position:  msg.Position,
		SenderID:  string(msg.Sender),
		Body:      msg.Body.String(),
		SentAt:    msg.SentAt,
	}
	// 送信の識別子は、完了の応答と、配信を、突き合わせるためのものであり、送信者にだけ渡す。
	if msg.Sender == viewer {
		out.SendID = msg.SendID.String()
	}
	return out, true
}
