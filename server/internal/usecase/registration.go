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

// RequestRegistration は、登録を申し込む(UC-01 基本フロー 1〜3、A1、A2)。
type RequestRegistration struct {
	accounts     outport.AccountStore
	applications outport.ApplicationStore
	limiter      outport.RateLimiter
	guidance     outport.GuidanceSender
	events       outport.EventRecorder
	now          func() time.Time
}

var _ inport.RequestRegistration = (*RequestRegistration)(nil)

// NewRequestRegistration は、RequestRegistration を作る。
func NewRequestRegistration(accounts outport.AccountStore, applications outport.ApplicationStore, limiter outport.RateLimiter,
	guidance outport.GuidanceSender, events outport.EventRecorder, now func() time.Time) *RequestRegistration {
	return &RequestRegistration{accounts: accounts, applications: applications, limiter: limiter, guidance: guidance, events: events, now: now}
}

// Execute は、申し込みを受け付けて、連絡先へ、案内を送る。
//
// 結果は、連絡先が登録済みかどうかと、案内の送信の成否に依らない(RL-03、RL-11)。
// 添えられた表示言語にも、依らない(ML-D3)。
func (uc *RequestRegistration) Execute(ctx context.Context, in inport.RequestRegistrationInput) error {
	at := uc.now()

	// 案内の言語は、添えられた表示言語とする。対応する言語でない場合と、ない場合は、英語とする(ML-D3)。拒否しない。
	language, ok := domain.ParseLanguage(in.Language)
	if !ok {
		language = domain.LanguageEnglish
	}

	// 1. 連絡先を検証する。正しくない場合は、数えない。
	contact, err := domain.NewContact(in.Contact)
	if err != nil {
		return rejected(inport.ReasonContactInvalid)
	}

	// 2. 上限を、送信元ごと、宛先ごとの順に判定する。宛先ごとの数は、登録済みかどうかに依らない(RL-D5)。
	ok, exceeded, err := uc.limiter.Take(ctx, at,
		domain.RateKey{Limit: domain.LimitRegistrationRequestPerSource, Unit: in.Source},
		domain.RateKey{Limit: domain.LimitRegistrationRequestPerContact, Unit: contact.String()})
	if err != nil {
		return fmt.Errorf("申し込みの上限を判定できなかった: %w", err)
	}
	if !ok {
		return rateLimited(ctx, uc.events, in.Source, "", exceeded)
	}

	// 3. 登録済みの場合は、申し込みを保管せず、登録済みであることを伝える案内を送る。
	//    そうでない場合は、申し込みを保管してから、登録を続けるための案内を送る。
	_, registered, err := uc.accounts.FindByContact(ctx, contact)
	if err != nil {
		return fmt.Errorf("連絡先が、登録済みかを確かめられなかった: %w", err)
	}
	var sendErr error
	if registered {
		sendErr = uc.guidance.SendAlreadyRegistered(ctx, contact, language)
	} else {
		credential := newCredential()
		app := domain.Application{Contact: contact, Digest: credential.Digest(), ExpiresAt: at.Add(domain.ApplicationTTL)}
		if err := uc.applications.Replace(ctx, app); err != nil {
			return fmt.Errorf("申し込みを保管できなかった: %w", err)
		}
		sendErr = uc.guidance.SendRegistration(ctx, contact, language, credential, app.ExpiresAt)
	}

	// 4. 案内の送信の失敗は、記録して、結果には、表さない(RL-11)。保管した申し込みは、取り消さない。
	if sendErr != nil {
		uc.events.Record(ctx, outport.Event{Kind: outport.EventGuidanceFailed, Source: in.Source, Err: sendErr})
	}
	return nil
}

// CheckRegistration は、確認のための資格が、有効かを確かめる(UC-01 基本フロー 4)。数えず、記録しない。
type CheckRegistration struct {
	applications outport.ApplicationStore
	now          func() time.Time
}

var _ inport.CheckRegistration = (*CheckRegistration)(nil)

// NewCheckRegistration は、CheckRegistration を作る。
func NewCheckRegistration(applications outport.ApplicationStore, now func() time.Time) *CheckRegistration {
	return &CheckRegistration{applications: applications, now: now}
}

// Execute は、資格が無効な場合に、拒否する。
func (uc *CheckRegistration) Execute(ctx context.Context, in inport.CheckRegistrationInput) error {
	_, err := findValidApplication(ctx, uc.applications, uc.now(), in.Credential)
	return err
}

// CompleteRegistration は、登録を完了する(UC-01 基本フロー 4〜5)。ログイン状態は、与えない。
type CompleteRegistration struct {
	applications outport.ApplicationStore
	accounts     outport.AccountStore
	limiter      outport.RateLimiter
	hasher       outport.SecretHasher
	events       outport.EventRecorder
	now          func() time.Time
}

var _ inport.CompleteRegistration = (*CompleteRegistration)(nil)

// NewCompleteRegistration は、CompleteRegistration を作る。
func NewCompleteRegistration(applications outport.ApplicationStore, accounts outport.AccountStore, limiter outport.RateLimiter,
	hasher outport.SecretHasher, events outport.EventRecorder, now func() time.Time) *CompleteRegistration {
	return &CompleteRegistration{applications: applications, accounts: accounts, limiter: limiter, hasher: hasher, events: events, now: now}
}

// Execute は、資格、上限、入力の検証、識別名の重複の順に判定して、利用者を作る(仕様「登録する」3)。
func (uc *CompleteRegistration) Execute(ctx context.Context, in inport.CompleteRegistrationInput) error {
	at := uc.now()

	// 1. 資格を確かめる。無効な場合は、入力の検証の結果と、識別名の重複を、示さない(RL-08)。
	app, err := findValidApplication(ctx, uc.applications, at, in.Credential)
	if err != nil {
		return err
	}

	// 2. 上限を判定する。数えるのは、資格が有効な要求である(RL-D5)。
	ok, exceeded, err := uc.limiter.Take(ctx, at, domain.RateKey{Limit: domain.LimitRegistrationCompletePerSource, Unit: in.Source})
	if err != nil {
		return fmt.Errorf("登録の完了の上限を判定できなかった: %w", err)
	}
	if !ok {
		return rateLimited(ctx, uc.events, in.Source, "", exceeded)
	}

	// 3. 識別名、表示名、秘密を、すべて検証し、正しくない項目を、まとめて拒否する(RL-05)。
	var invalid []inport.Field
	handle, err := domain.NewHandle(in.Handle)
	if err != nil {
		invalid = append(invalid, inport.FieldHandle)
	}
	displayName, err := domain.NewDisplayName(in.DisplayName)
	if err != nil {
		invalid = append(invalid, inport.FieldDisplayName)
	}
	secret, err := domain.NewSecret(in.Secret)
	if err != nil {
		invalid = append(invalid, inport.FieldSecret)
	}
	if len(invalid) > 0 {
		return &inport.RejectedError{Reason: inport.ReasonInputInvalid, Fields: invalid}
	}

	// 4. 計算の枠を得て、秘密を変換し、枠を返す。
	slot, err := uc.hasher.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("秘密の変換の、計算の枠を得られなかった: %w", err)
	}
	hash, err := slot.Hash(secret)
	slot.Release()
	if err != nil {
		return fmt.Errorf("秘密を変換できなかった: %w", err)
	}

	// 5. 申し込みを使用済みにして、利用者を作る。規則は、Register の約束にある(RL-07、RL-08)。
	user := domain.User{ID: newUserID(), Handle: handle, DisplayName: displayName}
	err = uc.accounts.Register(ctx, app.Digest, domain.Account{User: user, Contact: app.Contact, SecretHash: hash})
	switch {
	case errors.Is(err, outport.ErrApplicationNotFound):
		return rejected(inport.ReasonRegistrationInvalid)
	case errors.Is(err, outport.ErrHandleTaken):
		return rejected(inport.ReasonHandleTaken)
	case err != nil:
		return fmt.Errorf("利用者を作れなかった: %w", err)
	}
	uc.events.Record(ctx, outport.Event{Kind: outport.EventRegistrationCompleted, Source: in.Source, User: user.ID})
	return nil
}
