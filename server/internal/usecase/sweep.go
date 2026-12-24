package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// Sweep は、定期的な処理。入力側のアダプター(interval)が、間隔を置いて呼ぶ。
//
// 「期限、期間から1時間のうちに消す」(RL-10、SR-11、CC-14)と、有効期限の到来の知らせ(RL-18)は、ビジネスルールであり、
// アダプターの手順にだけは、書かない。
type Sweep struct {
	sessions     outport.SessionStore
	applications outport.ApplicationStore
	resets       outport.ResetStore
	changes      outport.ContactChangeStore
	limiter      outport.RateLimiter
	delivery     outport.DeliveryRegistry
	now          func() time.Time
}

var _ inport.Sweep = (*Sweep)(nil)

// NewSweep は、Sweep を作る。
func NewSweep(sessions outport.SessionStore, applications outport.ApplicationStore, resets outport.ResetStore,
	changes outport.ContactChangeStore, limiter outport.RateLimiter, delivery outport.DeliveryRegistry, now func() time.Time) *Sweep {
	return &Sweep{sessions: sessions, applications: applications, resets: resets, changes: changes, limiter: limiter, delivery: delivery, now: now}
}

// Execute は、期限を過ぎたログイン状態を消して、結び付いた口へ知らせ、期限を過ぎた申し込みと、再設定の資格、確認を待つ連絡先の変更、期間を過ぎた、数えるための値を消す。
//
// 期限を過ぎたログイン状態の利用者を、オフラインにするのは、AdvancePresence であり、この操作は、プレゼンスを変えない。
// 1つが失敗しても、残りを行い、最初の失敗を返す。
func (uc *Sweep) Execute(ctx context.Context, _ inport.SweepInput) error {
	at := uc.now()
	var first error
	keep := func(err error) {
		if first == nil {
			first = err
		}
	}

	expired, err := uc.sessions.DeleteExpired(ctx, at)
	if err != nil {
		keep(fmt.Errorf("期限を過ぎたログイン状態を、消せなかった: %w", err))
	} else if len(expired) > 0 {
		uc.delivery.InvalidateExpired(expired)
	}
	if err := uc.applications.DeleteExpired(ctx, at); err != nil {
		keep(fmt.Errorf("期限を過ぎた申し込みを、消せなかった: %w", err))
	}
	if err := uc.resets.DeleteExpired(ctx, at); err != nil {
		keep(fmt.Errorf("期限を過ぎた、再設定の資格を、消せなかった: %w", err))
	}
	if err := uc.changes.DeleteExpired(ctx, at); err != nil {
		keep(fmt.Errorf("期限を過ぎた、確認を待つ連絡先の変更を、消せなかった: %w", err))
	}
	if err := uc.limiter.Purge(ctx, at); err != nil {
		keep(fmt.Errorf("期間を過ぎた、数えるための値を、消せなかった: %w", err))
	}
	return first
}
