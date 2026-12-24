package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// RequestSecretReset は、秘密の再設定を申し込む(UC-04)。
type RequestSecretReset struct {
	accounts outport.AccountStore
	resets   outport.ResetStore
	locks    outport.UserLock
	limiter  outport.RateLimiter
	guidance outport.GuidanceSender
	events   outport.EventRecorder
	now      func() time.Time
}

var _ inport.RequestSecretReset = (*RequestSecretReset)(nil)

// NewRequestSecretReset は、RequestSecretReset を作る。
func NewRequestSecretReset(accounts outport.AccountStore, resets outport.ResetStore, locks outport.UserLock,
	limiter outport.RateLimiter, guidance outport.GuidanceSender, events outport.EventRecorder, now func() time.Time) *RequestSecretReset {
	return &RequestSecretReset{accounts: accounts, resets: resets, locks: locks, limiter: limiter, guidance: guidance, events: events, now: now}
}

// Execute は、申し込みを受け付けて、連絡先が登録されている場合に限り、案内を送る。
//
// 結果は、連絡先が登録されているかどうかと、案内の送信の成否に依らない(SR-03、SR-09)。
func (uc *RequestSecretReset) Execute(ctx context.Context, in inport.RequestSecretResetInput) error {
	at := uc.now()

	// 1. 連絡先を検証する。正しくない場合は、数えない。
	contact, err := domain.NewContact(in.Contact)
	if err != nil {
		return rejected(inport.ReasonContactInvalid)
	}

	// 2. 上限を、送信元ごと、宛先ごとの順に判定する。宛先ごとの数は、登録されているかどうかに依らない(SR-D2)。
	ok, exceeded, err := uc.limiter.Take(ctx, at,
		domain.RateKey{Limit: domain.LimitSecretResetRequestPerSource, Unit: in.Source},
		domain.RateKey{Limit: domain.LimitSecretResetRequestPerContact, Unit: contact.String()})
	if err != nil {
		return fmt.Errorf("再設定の申し込みの上限を判定できなかった: %w", err)
	}
	if !ok {
		return rateLimited(ctx, uc.events, in.Source, "", exceeded)
	}

	// 3. 登録されていない場合は、何も保管せず、案内を送らずに、同じ結果を返す。
	account, registered, err := uc.accounts.FindByContact(ctx, contact)
	if err != nil {
		return fmt.Errorf("連絡先が、登録されているかを確かめられなかった: %w", err)
	}
	if !registered {
		return nil
	}

	// 4. 資格を保管してから、案内を送る。以前の資格は、置き換えられて、無効になる(SR-04)。
	reset, credential, stored, err := uc.store(ctx, account.User.ID, contact)
	if err != nil || !stored {
		return err
	}
	// 案内は、排他を返した後に送る。案内の送信の失敗は、記録して、結果には、表さない(SR-09)。保管した資格は、取り消さない。
	if err := uc.guidance.SendSecretReset(ctx, contact, guidanceLanguage(in.Language), credential, reset.ExpiresAt); err != nil {
		uc.events.Record(ctx, outport.Event{Kind: outport.EventGuidanceFailed, Source: in.Source, Err: err})
	}
	return nil
}

// store は、user の排他の中で、アカウントを引き直し、連絡先が contact のままである場合に限って、再設定の資格を保管する。
// 連絡先が置き換わっていた場合は、保管せず、stored は false になる。登録されていない連絡先と、同じ扱いである。
//
// 引き直すのは、連絡先を引いてから保管するまでの間に、連絡先が置き換わった場合に、以前の連絡先へ送る資格を、残さないためである(CC-11、ADR-0028)。
// 連絡先ではなく、利用者のIDで引くのは、その連絡先を、後から得た、ほかの利用者を引かないためである。
func (uc *RequestSecretReset) store(ctx context.Context, user domain.UserID, contact domain.Contact) (reset domain.SecretReset, credential domain.Credential, stored bool, err error) {
	fail := func(err error) (domain.SecretReset, domain.Credential, bool, error) {
		return domain.SecretReset{}, domain.Credential{}, false, err
	}
	release, err := uc.locks.Acquire(ctx, user)
	if err != nil {
		return fail(fmt.Errorf("利用者の排他を得られなかった: %w", err))
	}
	defer release()
	// 有効期限は、排他を得た時点から数える。
	at := uc.now()

	account, err := findAccount(ctx, uc.accounts, user)
	if err != nil {
		return fail(err)
	}
	if account.Contact != contact {
		return fail(nil)
	}
	credential = newCredential()
	reset = domain.SecretReset{User: user, Digest: credential.Digest(), ExpiresAt: at.Add(domain.ResetTTL)}
	if err := uc.resets.Replace(ctx, reset); err != nil {
		return fail(fmt.Errorf("再設定の資格を保管できなかった: %w", err))
	}
	return reset, credential, true, nil
}

// CheckSecretReset は、再設定の資格が、有効かを確かめる(UC-04)。
type CheckSecretReset struct {
	resets outport.ResetStore
	events outport.EventRecorder
	now    func() time.Time
}

var _ inport.CheckSecretReset = (*CheckSecretReset)(nil)

// NewCheckSecretReset は、CheckSecretReset を作る。
func NewCheckSecretReset(resets outport.ResetStore, events outport.EventRecorder, now func() time.Time) *CheckSecretReset {
	return &CheckSecretReset{resets: resets, events: events, now: now}
}

// Execute は、資格が無効な場合に、記録して、拒否する。
func (uc *CheckSecretReset) Execute(ctx context.Context, in inport.CheckSecretResetInput) error {
	reset, valid, err := findReset(ctx, uc.resets, uc.now(), domain.PresentedCredential(in.Credential).Digest())
	if err != nil {
		return err
	}
	if !valid {
		return resetInvalid(ctx, uc.events, in.Source, reset.User)
	}
	return nil
}

// CompleteSecretReset は、秘密の再設定を完了する(UC-04)。ログイン状態は、与えない。
type CompleteSecretReset struct {
	resets   outport.ResetStore
	accounts outport.AccountStore
	locks    outport.UserLock
	limiter  outport.RateLimiter
	hasher   outport.SecretHasher
	presence presenceAnnouncer
	events   outport.EventRecorder
	now      func() time.Time
}

var _ inport.CompleteSecretReset = (*CompleteSecretReset)(nil)

// NewCompleteSecretReset は、CompleteSecretReset を作る。
func NewCompleteSecretReset(resets outport.ResetStore, accounts outport.AccountStore, locks outport.UserLock, limiter outport.RateLimiter,
	hasher outport.SecretHasher, delivery outport.DeliveryRegistry, conversations outport.ConversationDirectory,
	events outport.EventRecorder, now func() time.Time) *CompleteSecretReset {
	return &CompleteSecretReset{
		resets: resets, accounts: accounts, locks: locks, limiter: limiter, hasher: hasher,
		presence: presenceAnnouncer{conversations: conversations, delivery: delivery, events: events}, events: events, now: now,
	}
}

// Execute は、資格、新しい秘密の順に判定して、秘密を置き換え、利用者の、すべてのログイン状態を無効にする。
func (uc *CompleteSecretReset) Execute(ctx context.Context, in inport.CompleteSecretResetInput) error {
	digest := domain.PresentedCredential(in.Credential).Digest()

	// 1. 資格を確かめる。無効な場合は、入力の検証の結果を、示さない(SR-05)。
	reset, valid, err := findReset(ctx, uc.resets, uc.now(), digest)
	if err != nil {
		return err
	}
	if !valid {
		return resetInvalid(ctx, uc.events, in.Source, reset.User)
	}

	// 2. 新しい秘密の形を検証する。正しくない入力に、排他と、計算の枠を使わない。資格は、使用済みにしない(SR-06)。
	secret, err := domain.NewSecret(in.Secret)
	if err != nil {
		return newSecretInvalid()
	}

	// 3. 利用者の排他の中で、以前の秘密と比べて、置き換える。以後の時刻は、排他を得た時点のものを使う。
	account, ended, at, err := uc.replace(ctx, in.Source, digest, reset.User, secret)
	if err != nil {
		return err
	}

	// 4. 排他を返した後に、知らせ、記録、数を消すことの順に行う。数を消せなかった場合にも、完了の記録を残すためである。
	uc.presence.endSessions(ctx, account.User.ID, ended, at)
	uc.events.Record(ctx, outport.Event{Kind: outport.EventSecretResetCompleted, Source: in.Source, User: account.User.ID})
	// ログインの、連絡先ごとの数を消す。送信元ごとの数は、消さない(SR-D2)。
	if err := uc.limiter.Reset(ctx, domain.RateKey{Limit: domain.LimitLoginFailurePerContact, Unit: account.Contact.String()}); err != nil {
		return fmt.Errorf("再設定は完了したが、連絡先ごとの数を、消せなかった: %w", err)
	}
	return nil
}

// replace は、user の排他の中で、資格を引き直し、以前の秘密と比べて、置き換える。排他を得た時点の時刻を、併せて返す。
//
// 資格の判定と、比較を、排他の中で行うのは、同じ資格での、同時の完了に、置き換えの前の秘密と同じかどうかを、
// 重ねて示さないためである(SR-05、ADR-0027)。
func (uc *CompleteSecretReset) replace(ctx context.Context, source string, digest domain.CredentialDigest, user domain.UserID, secret domain.Secret) (domain.Account, []domain.SessionMark, time.Time, error) {
	fail := func(err error) (domain.Account, []domain.SessionMark, time.Time, error) {
		return domain.Account{}, nil, time.Time{}, err
	}

	release, err := uc.locks.Acquire(ctx, user)
	if err != nil {
		return fail(fmt.Errorf("利用者の排他を得られなかった: %w", err))
	}
	defer release()

	// 排他を待つ間に、期限が来ることがあるため、時刻を取り直す。
	at := uc.now()
	_, valid, err := findReset(ctx, uc.resets, at, digest)
	if err != nil {
		return fail(err)
	}
	if !valid {
		return fail(resetInvalid(ctx, uc.events, source, user))
	}
	account, err := findAccount(ctx, uc.accounts, user)
	if err != nil {
		return fail(err)
	}

	// 計算の枠は、排他の後に得る。先に得ると、排他を待つ要求が、枠を塞ぎ、ほかの利用者の照合を待たせる。
	slot, err := uc.hasher.Acquire(ctx)
	if err != nil {
		return fail(fmt.Errorf("秘密の照合の、計算の枠を得られなかった: %w", err))
	}
	defer slot.Release()
	same, err := slot.Verify(secret.Reveal(), account.SecretHash)
	if err != nil {
		return fail(fmt.Errorf("以前の秘密と、比べられなかった: %w", err))
	}
	if same {
		return fail(newSecretInvalid())
	}
	hash, err := slot.Hash(secret)
	if err != nil {
		return fail(fmt.Errorf("秘密を変換できなかった: %w", err))
	}
	slot.Release()

	ended, err := uc.accounts.ResetSecret(ctx, digest, user, account.SecretHash, hash)
	if errors.Is(err, outport.ErrResetNotFound) {
		// 通るのは、排他が働かない場合か、定期的な処理(Sweep)が、期限を過ぎた資格を、先に消した場合である。
		// 資格を書き換える、ほかの操作は、どれも、この排他の中で行う。定期的な処理は、排他を通らず、
		// 上の判定の後、秘密の計算の間に、期限が来ると、資格を消す。
		return fail(resetInvalid(ctx, uc.events, source, user))
	}
	if err != nil {
		return fail(fmt.Errorf("秘密を置き換えられなかった: %w", err))
	}
	return account, ended, at, nil
}

// findReset は、変換した資格が一致する、再設定の資格を引き、at の時点で有効かを返す。
// 有効期限を過ぎている場合も、記録に利用者を添えられるように、引いたものを返す。
func findReset(ctx context.Context, resets outport.ResetStore, at time.Time, digest domain.CredentialDigest) (reset domain.SecretReset, valid bool, err error) {
	reset, found, err := resets.Find(ctx, digest)
	if err != nil {
		return domain.SecretReset{}, false, fmt.Errorf("再設定の資格を引けなかった: %w", err)
	}
	return reset, found && reset.ValidAt(at), nil
}

// resetInvalid は、無効な、再設定の資格を示した要求を記録して、拒否を返す。無効である理由を、区別しない(SR-05)。
// user は、資格の利用者である。分からない場合は、空とする。
func resetInvalid(ctx context.Context, events outport.EventRecorder, source string, user domain.UserID) error {
	events.Record(ctx, outport.Event{Kind: outport.EventSecretResetRejected, Source: source, User: user})
	return rejected(inport.ReasonResetInvalid)
}
