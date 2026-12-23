package usecase

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// ChangeSecret は、ログインしている利用者の秘密を変更する(UC-07)。
type ChangeSecret struct {
	sessions outport.SessionStore
	accounts outport.AccountStore
	locks    outport.UserLock
	limiter  outport.RateLimiter
	hasher   outport.SecretHasher
	presence presenceAnnouncer
	events   outport.EventRecorder
	now      func() time.Time
}

var _ inport.ChangeSecret = (*ChangeSecret)(nil)

// NewChangeSecret は、ChangeSecret を作る。
func NewChangeSecret(sessions outport.SessionStore, accounts outport.AccountStore, locks outport.UserLock, limiter outport.RateLimiter,
	hasher outport.SecretHasher, delivery outport.DeliveryRegistry, conversations outport.ConversationDirectory,
	events outport.EventRecorder, now func() time.Time) *ChangeSecret {
	return &ChangeSecret{
		sessions: sessions, accounts: accounts, locks: locks, limiter: limiter, hasher: hasher,
		presence: presenceAnnouncer{conversations: conversations, delivery: delivery, events: events}, events: events, now: now,
	}
}

// Execute は、秘密を置き換え、操作したブラウザのものを除く、利用者の、すべてのログイン状態を無効にする。
//
// ログイン状態の判定は、操作の初めの、1度だけとする。排他を待つ間に無効になっても、変更を続ける。
// 続けられるのは、その時点で保管されている秘密を、現在の秘密として示した要求だけである。
func (uc *ChangeSecret) Execute(ctx context.Context, in inport.ChangeSecretInput) error {
	at := uc.now()
	session, keep, err := resolveSession(ctx, uc.sessions, uc.events, at, in.Caller)
	if err != nil {
		return err
	}
	user := session.User.ID
	failures := domain.RateKey{Limit: domain.LimitSecretChangeFailurePerUser, Unit: string(user)}

	ended, at, err := uc.replace(ctx, in, user, keep, failures)
	if err != nil {
		return err
	}

	// 排他を返した後の順は、再設定の完了と同じである。時刻は、排他を得た時点のものを使う。
	uc.presence.endSessions(ctx, user, ended, at)
	uc.events.Record(ctx, outport.Event{Kind: outport.EventSecretChanged, Source: in.Caller.Source, User: user})
	if err := uc.limiter.Reset(ctx, failures); err != nil {
		return fmt.Errorf("変更は完了したが、失敗の数を、消せなかった: %w", err)
	}
	return nil
}

// replace は、user の排他の中で、上限、新しい秘密の検証、現在の秘密の照合の順に判定して、置き換える。
//
// 上限の判定から、失敗を数に加えるまでを、排他の中で行うため、同時に届いた要求でも、上限を超えて、照合しない(SR-13)。
// 排他を得た時点の時刻を、併せて返す。
func (uc *ChangeSecret) replace(ctx context.Context, in inport.ChangeSecretInput, user domain.UserID, keep domain.CredentialDigest, failures domain.RateKey) ([]domain.SessionMark, time.Time, error) {
	fail := func(err error) ([]domain.SessionMark, time.Time, error) { return nil, time.Time{}, err }

	release, err := uc.locks.Acquire(ctx, user)
	if err != nil {
		return fail(fmt.Errorf("利用者の排他を得られなかった: %w", err))
	}
	defer release()
	// 排他を待った後の、上限の判定と、失敗を数える時刻は、取り直したものを使う。
	at := uc.now()

	// 1. 上限。達していれば、現在の秘密が正しくても、照合しない。
	ok, exceeded, err := uc.limiter.Check(ctx, at, failures)
	if err != nil {
		return fail(fmt.Errorf("変更の上限を判定できなかった: %w", err))
	}
	if !ok {
		return fail(rateLimited(ctx, uc.events, in.Caller.Source, user, exceeded))
	}

	// 2. 新しい秘密。入力された現在の秘密と同じ場合も、条件を満たさない(SR-D3)。
	//    照合の前に判定し、数えない。応答から、現在の秘密の正否を、知られないためである(SR-14)。
	secret, err := domain.NewSecret(in.New)
	if err != nil || in.New == in.Current {
		return fail(newSecretInvalid())
	}

	// 3. 現在の秘密。129文字以上の場合は、枠を得ず、照合せずに、失敗とする。
	if utf8.RuneCountInString(in.Current) > domain.MaxSecretLength {
		return fail(uc.mismatch(ctx, at, in.Caller.Source, user, failures))
	}
	account, err := findAccount(ctx, uc.accounts, user)
	if err != nil {
		return fail(err)
	}
	// 計算の枠は、排他の後に得る(再設定の完了と同じ)。
	slot, err := uc.hasher.Acquire(ctx)
	if err != nil {
		return fail(fmt.Errorf("秘密の照合の、計算の枠を得られなかった: %w", err))
	}
	defer slot.Release()
	matched, err := slot.Verify(in.Current, account.SecretHash)
	if err != nil {
		return fail(fmt.Errorf("現在の秘密を照合できなかった: %w", err))
	}
	if !matched {
		return fail(uc.mismatch(ctx, at, in.Caller.Source, user, failures))
	}
	hash, err := slot.Hash(secret)
	if err != nil {
		return fail(fmt.Errorf("秘密を変換できなかった: %w", err))
	}
	slot.Release()

	// 4. 置き換える。操作したブラウザのログイン状態は、残す(SR-16)。
	ended, err := uc.accounts.ChangeSecret(ctx, user, account.SecretHash, hash, keep)
	if err != nil {
		return fail(fmt.Errorf("秘密を置き換えられなかった: %w", err))
	}
	return ended, at, nil
}

// mismatch は、現在の秘密の照合の失敗を、数に加え、記録して、拒否を返す。
func (uc *ChangeSecret) mismatch(ctx context.Context, at time.Time, source string, user domain.UserID, failures domain.RateKey) error {
	if err := uc.limiter.Add(ctx, at, failures); err != nil {
		return fmt.Errorf("照合の失敗を、数えられなかった: %w", err)
	}
	uc.events.Record(ctx, outport.Event{Kind: outport.EventSecretChangeFailed, Source: source, User: user})
	return rejected(inport.ReasonSecretMismatch)
}
