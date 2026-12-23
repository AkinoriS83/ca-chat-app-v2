package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// 出来事ごとに、利用者の状態に当てる変わり方(ADR-0024「出来事と、状態」)。
// 時刻と、ログイン状態は、作る時点で入れる。配信のアダプターの、排他の中で呼ばれるため、出力ポートを呼ばず、時刻も取得しない。

// joinedStep は、接続の登録。
func joinedStep(session domain.Session, at time.Time) outport.PresenceStep {
	return func(current domain.Presence) (domain.Presence, bool) {
		return current.Joined(session.Mark, session.ExpiresAt, at)
	}
}

// leftStep は、接続の登録の解除。ほかに登録がなければ、猶予を置く(PS-D2)。
func leftStep(session domain.SessionMark, at time.Time) outport.PresenceStep {
	return func(current domain.Presence) (domain.Presence, bool) { return current.Left(session, at) }
}

// sessionEndedStep は、ログイン状態が無効になったこと。猶予を置かない(PS-D3)。
func sessionEndedStep(session domain.SessionMark, at time.Time) outport.PresenceStep {
	return func(current domain.Presence) (domain.Presence, bool) { return current.SessionEnded(session, at) }
}

// elapsedStep は、時間の経過。
func elapsedStep(at time.Time) outport.PresenceStep {
	return func(current domain.Presence) (domain.Presence, bool) { return current.Elapsed(at) }
}

// presenceAnnouncer は、プレゼンスの変化を、見せてよい利用者へ届ける、共通の手順。
// 状態を変える出力ポートの操作を呼んだユースケースが、その直後に使う。
type presenceAnnouncer struct {
	conversations outport.ConversationDirectory
	delivery      outport.DeliveryRegistry
	events        outport.EventRecorder
}

// announce は、変化があった場合に、user の状態 after を、その時点で、user と会話が成立している利用者へ届ける(D-2、AC-6)。
//
// 宛先を引けなかった場合は、届けずに、記録する(PS-15)。失敗を返さないのは、ログイン、ログアウト、配信の接続の結果を、
// 変えないためである。記録には、利用者のIDを添えない。添えると、その利用者の状態が変わった時刻が、ログに残る(PS-16)。
//
// 状態は、既に変わっている。要求が終わったこと(端末が、応答を待たずに接続を切った、など)で、変化が届かなくならないように、
// ctx の取り消しを外して使う。
func (a presenceAnnouncer) announce(ctx context.Context, user domain.UserID, after domain.Presence, changed bool) {
	if !changed {
		return
	}
	ctx = context.WithoutCancel(ctx)
	partners, err := a.conversations.Partners(ctx, user)
	if err != nil {
		a.events.Record(ctx, outport.Event{
			Kind: outport.EventPresenceDeliveryFailed, Err: fmt.Errorf("プレゼンスの変化の宛先を、引けなかった: %w", err),
		})
		return
	}
	if len(partners) == 0 {
		return
	}
	a.delivery.DeliverPresence(partners, userPresence(user, after))
}

// endSessions は、秘密の置き換えが消した、user のログイン状態 ended ごとに、結び付いた口へ知らせ、プレゼンスの変化を届ける(SR-15、SR-18)。
// 保管先で消した後に、利用者の排他を返してから呼ぶ。失敗を返さない。届けられなくても、置き換えを、取り消さない(SR-24)。
func (a presenceAnnouncer) endSessions(ctx context.Context, user domain.UserID, ended []domain.SessionMark, at time.Time) {
	for _, mark := range ended {
		after, changed := a.delivery.Invalidate(user, mark, sessionEndedStep(mark, at))
		a.announce(ctx, user, after, changed)
	}
}

// userPresence は、user の状態 p から、見る側へ届けるものを作る。
func userPresence(user domain.UserID, p domain.Presence) domain.UserPresence {
	return domain.UserPresence{User: user, Online: p.Online(), Seq: p.Seq()}
}

func toPresenceOutput(p domain.UserPresence) inport.PresenceOutput {
	return inport.PresenceOutput{UserID: string(p.User), Online: p.Online, Seq: p.Seq}
}
