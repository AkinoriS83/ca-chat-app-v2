package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// RequestContactChange は、連絡先の変更を求める(UC-06 基本フロー 1〜4)。
type RequestContactChange struct {
	sessions outport.SessionStore
	accounts outport.AccountStore
	changes  outport.ContactChangeStore
	locks    outport.UserLock
	limiter  outport.RateLimiter
	hasher   outport.SecretHasher
	guidance outport.GuidanceSender
	events   outport.EventRecorder
	now      func() time.Time
}

var _ inport.RequestContactChange = (*RequestContactChange)(nil)

// NewRequestContactChange は、RequestContactChange を作る。
func NewRequestContactChange(sessions outport.SessionStore, accounts outport.AccountStore, changes outport.ContactChangeStore,
	locks outport.UserLock, limiter outport.RateLimiter, hasher outport.SecretHasher, guidance outport.GuidanceSender,
	events outport.EventRecorder, now func() time.Time) *RequestContactChange {
	return &RequestContactChange{
		sessions: sessions, accounts: accounts, changes: changes, locks: locks, limiter: limiter, hasher: hasher,
		guidance: guidance, events: events, now: now,
	}
}

// Execute は、現在の秘密を照合して、確認を待つ変更を保管し、新しい連絡先へ、案内を送る。連絡先は、置き換えない。
//
// 結果は、新しい連絡先が、ほかの利用者の連絡先であるかどうかと、案内の送信の成否に依らない(CC-04、CC-13)。
func (uc *RequestContactChange) Execute(ctx context.Context, in inport.RequestContactChangeInput) error {
	session, _, err := resolveSession(ctx, uc.sessions, uc.events, uc.now(), in.Caller)
	if err != nil {
		return err
	}
	user := session.User.ID

	change, credential, stored, err := uc.store(ctx, in, user)
	if err != nil || !stored {
		return err
	}

	// 案内は、排他を返した後に送る。送信の失敗は、記録して、結果には、表さない(CC-13)。保管した変更は、取り消さない。
	if err := uc.guidance.SendContactChange(ctx, change.Contact, guidanceLanguage(in.Language), credential, change.ExpiresAt); err != nil {
		uc.events.Record(ctx, outport.Event{Kind: outport.EventGuidanceFailed, Source: in.Caller.Source, User: user, Err: err})
	}
	return nil
}

// store は、user の排他の中で、求めを判定して、確認を待つ変更を保管する。
// 新しい連絡先が、ほかの利用者の連絡先である場合は、保管せず、stored は false になる。
//
// 上限の判定から、失敗を数に加えるまでを、排他の中で行うのは、秘密の変更と、同じ数を、同じ保証で数えるためである(ADR-0028)。
// 保管までを行うのは、同時の求めの、保管の順を、排他の順に揃えるためである(CC-05)。
func (uc *RequestContactChange) store(ctx context.Context, in inport.RequestContactChangeInput, user domain.UserID) (change domain.ContactChange, credential domain.Credential, stored bool, err error) {
	fail := func(err error) (domain.ContactChange, domain.Credential, bool, error) {
		return domain.ContactChange{}, domain.Credential{}, false, err
	}
	failures := domain.RateKey{Limit: domain.LimitSecretChangeFailurePerUser, Unit: string(user)}

	release, err := uc.locks.Acquire(ctx, user)
	if err != nil {
		return fail(fmt.Errorf("利用者の排他を得られなかった: %w", err))
	}
	defer release()
	// 排他を待った後の、判定、数、有効期限の時刻は、取り直したものを使う。
	at := uc.now()

	// 1. 照合の失敗の上限。秘密の変更と、合わせて数える(CC-06)。達していれば、現在の秘密が正しくても、照合しない。
	ok, exceeded, err := uc.limiter.Check(ctx, at, failures)
	if err != nil {
		return fail(fmt.Errorf("照合の失敗の上限を判定できなかった: %w", err))
	}
	if !ok {
		return fail(rateLimited(ctx, uc.events, in.Caller.Source, user, exceeded))
	}

	// 2. 新しい連絡先。照合の前に判定し、数えない。応答から、現在の秘密の正否を、知られないためである(CC-07)。
	contact, err := domain.NewContact(in.NewContact)
	if err != nil {
		return fail(rejected(inport.ReasonContactInvalid))
	}

	// 3. 現在の秘密。成功した場合は、後の判定で拒否する求めでも、失敗の数を消す(CC-06)。
	account, matched, err := uc.verify(ctx, user, in.CurrentSecret)
	if err != nil {
		return fail(err)
	}
	if !matched {
		if err := uc.limiter.Add(ctx, at, failures); err != nil {
			return fail(fmt.Errorf("照合の失敗を、数えられなかった: %w", err))
		}
		uc.events.Record(ctx, outport.Event{Kind: outport.EventContactChangeFailed, Source: in.Caller.Source, User: user})
		return fail(rejected(inport.ReasonSecretMismatch))
	}
	if err := uc.limiter.Reset(ctx, failures); err != nil {
		return fail(fmt.Errorf("照合の失敗の数を、消せなかった: %w", err))
	}

	// 4. 今の連絡先との比較。送信の上限の前に判定し、数えない(CC-09)。
	if contact == account.Contact {
		return fail(rejected(inport.ReasonContactUnchanged))
	}

	// 5. 送信の上限を、利用者ごと、宛先ごとの順に判定する。宛先ごとの数は、ほかの利用者の連絡先かどうかに依らない(CC-09)。
	ok, exceeded, err = uc.limiter.Take(ctx, at,
		domain.RateKey{Limit: domain.LimitContactChangeRequestPerUser, Unit: string(user)},
		domain.RateKey{Limit: domain.LimitContactChangeRequestPerContact, Unit: contact.String()})
	if err != nil {
		return fail(fmt.Errorf("変更の求めの上限を判定できなかった: %w", err))
	}
	if !ok {
		return fail(rateLimited(ctx, uc.events, in.Caller.Source, user, exceeded))
	}

	// 6. ほかの利用者の連絡先である場合は、保管も、案内もしない。以前の変更は、保管する場合と同じく、使えなくする(CC-04)。
	_, taken, err := uc.accounts.FindByContact(ctx, contact)
	if err != nil {
		return fail(fmt.Errorf("新しい連絡先が、登録されているかを確かめられなかった: %w", err))
	}
	if taken {
		if err := uc.changes.Delete(ctx, user); err != nil {
			return fail(fmt.Errorf("以前の、確認を待つ変更を、消せなかった: %w", err))
		}
		return fail(nil)
	}
	credential = newCredential()
	change = domain.ContactChange{User: user, Contact: contact, Digest: credential.Digest(), ExpiresAt: at.Add(domain.ContactChangeTTL)}
	if err := uc.changes.Replace(ctx, change); err != nil {
		return fail(fmt.Errorf("確認を待つ変更を、保管できなかった: %w", err))
	}
	return change, credential, true, nil
}

// verify は、現在の秘密を照合する。129文字以上の場合は、枠を得ず、照合せずに、失敗とする。
func (uc *RequestContactChange) verify(ctx context.Context, user domain.UserID, current string) (account domain.Account, matched bool, err error) {
	if utf8.RuneCountInString(current) > domain.MaxSecretLength {
		return domain.Account{}, false, nil
	}
	account, err = findAccount(ctx, uc.accounts, user)
	if err != nil {
		return domain.Account{}, false, err
	}
	// 計算の枠は、排他の後に得る(秘密の変更と同じ)。
	slot, err := uc.hasher.Acquire(ctx)
	if err != nil {
		return domain.Account{}, false, fmt.Errorf("秘密の照合の、計算の枠を得られなかった: %w", err)
	}
	defer slot.Release()
	matched, err = slot.Verify(current, account.SecretHash)
	if err != nil {
		return domain.Account{}, false, fmt.Errorf("現在の秘密を照合できなかった: %w", err)
	}
	return account, matched, nil
}

// CompleteContactChange は、連絡先の変更の、確認を完了する(UC-06 基本フロー 5〜6)。秘密と、ログイン状態は、変えない。
type CompleteContactChange struct {
	sessions outport.SessionStore
	accounts outport.AccountStore
	changes  outport.ContactChangeStore
	locks    outport.UserLock
	events   outport.EventRecorder
	now      func() time.Time
}

var _ inport.CompleteContactChange = (*CompleteContactChange)(nil)

// NewCompleteContactChange は、CompleteContactChange を作る。
func NewCompleteContactChange(sessions outport.SessionStore, accounts outport.AccountStore, changes outport.ContactChangeStore,
	locks outport.UserLock, events outport.EventRecorder, now func() time.Time) *CompleteContactChange {
	return &CompleteContactChange{sessions: sessions, accounts: accounts, changes: changes, locks: locks, events: events, now: now}
}

// Execute は、ログイン状態、資格の順に判定して、連絡先を置き換え、発行済みの、再設定の資格を無効にする。
func (uc *CompleteContactChange) Execute(ctx context.Context, in inport.CompleteContactChangeInput) error {
	session, _, err := resolveSession(ctx, uc.sessions, uc.events, uc.now(), in.Caller)
	if err != nil {
		return err
	}
	user := session.User.ID
	if err := uc.replace(ctx, in, user); err != nil {
		return err
	}
	uc.events.Record(ctx, outport.Event{Kind: outport.EventContactChanged, Source: in.Caller.Source, User: user})
	return nil
}

// replace は、user の排他の中で、ログイン状態を引き直し、資格を判定して、置き換える。
//
// ログイン状態を引き直すのは、排他を待つ間に、秘密の置き換えによって無効になったログイン状態で、置き換えさせないためである(ADR-0028)。
func (uc *CompleteContactChange) replace(ctx context.Context, in inport.CompleteContactChangeInput, user domain.UserID) error {
	release, err := uc.locks.Acquire(ctx, user)
	if err != nil {
		return fmt.Errorf("利用者の排他を得られなかった: %w", err)
	}
	defer release()
	// 排他を待つ間に、期限が来ることがあるため、時刻を取り直す。
	at := uc.now()

	if _, _, err := resolveSession(ctx, uc.sessions, uc.events, at, in.Caller); err != nil {
		return err
	}

	// 無効である理由を、応答でも、記録でも、区別しない(CC-08)。ほかの利用者の資格は、有効なまま残す(CC-03)。
	digest := domain.PresentedCredential(in.Credential).Digest()
	change, found, err := uc.changes.Find(ctx, digest)
	if err != nil {
		return fmt.Errorf("連絡先の変更の資格を引けなかった: %w", err)
	}
	if !found || !change.ValidAt(at) || change.User != user {
		return uc.invalid(ctx, in.Caller.Source, user)
	}

	err = uc.accounts.ReplaceContact(ctx, digest, user)
	if errors.Is(err, outport.ErrContactChangeNotFound) || errors.Is(err, outport.ErrContactTaken) {
		return uc.invalid(ctx, in.Caller.Source, user)
	}
	if err != nil {
		// 同時の書き込みによる、連絡先の重複を含む(CC-10)。
		return fmt.Errorf("連絡先を置き換えられなかった: %w", err)
	}
	return nil
}

// invalid は、無効な変更の資格を示した要求を記録して、拒否を返す。user は、ログイン状態の利用者である。
func (uc *CompleteContactChange) invalid(ctx context.Context, source string, user domain.UserID) error {
	uc.events.Record(ctx, outport.Event{Kind: outport.EventContactChangeRejected, Source: source, User: user})
	return rejected(inport.ReasonContactChangeInvalid)
}
