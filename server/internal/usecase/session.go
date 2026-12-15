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

// Login は、ログインする(UC-02)。
type Login struct {
	accounts outport.AccountStore
	sessions outport.SessionStore
	limiter  outport.RateLimiter
	hasher   outport.SecretHasher
	delivery outport.DeliveryRegistry
	events   outport.EventRecorder
	now      func() time.Time
}

var _ inport.Login = (*Login)(nil)

// NewLogin は、Login を作る。
func NewLogin(accounts outport.AccountStore, sessions outport.SessionStore, limiter outport.RateLimiter, hasher outport.SecretHasher,
	delivery outport.DeliveryRegistry, events outport.EventRecorder, now func() time.Time) *Login {
	return &Login{accounts: accounts, sessions: sessions, limiter: limiter, hasher: hasher, delivery: delivery, events: events, now: now}
}

// Execute は、連絡先と秘密を照合し、新しいログイン状態を与える。
//
// 上限は、計算の枠を得た後、照合の前に判定し、失敗した後に、数に加える(ADR-0015「ログインでの順」)。
// 照合の失敗は、理由に依らず、同じ理由で拒否する(RL-15)。
func (uc *Login) Execute(ctx context.Context, in inport.LoginInput) (inport.LoginOutput, error) {
	at := uc.now()
	perSource := domain.RateKey{Limit: domain.LimitLoginFailurePerSource, Unit: in.Source}

	// 1. 形式が正しくない連絡先と、129文字以上の秘密は、照合せずに、照合の失敗として扱い、送信元ごとにだけ数える。
	//    計算の枠を得ず、計算を行わない。
	contact, err := domain.NewContact(in.Contact)
	if err != nil || utf8.RuneCountInString(in.Secret) > domain.MaxSecretLength {
		ok, exceeded, err := uc.limiter.Check(ctx, at, perSource)
		if err != nil {
			return inport.LoginOutput{}, fmt.Errorf("ログインの上限を判定できなかった: %w", err)
		}
		if !ok {
			return inport.LoginOutput{}, rateLimited(ctx, uc.events, in.Source, "", exceeded)
		}
		if err := uc.limiter.Add(ctx, at, perSource); err != nil {
			return inport.LoginOutput{}, fmt.Errorf("照合の失敗を、数えられなかった: %w", err)
		}
		uc.events.Record(ctx, outport.Event{Kind: outport.EventLoginFailed, Source: in.Source})
		return inport.LoginOutput{}, rejected(inport.ReasonLoginFailed)
	}
	perContact := domain.RateKey{Limit: domain.LimitLoginFailurePerContact, Unit: contact.String()}

	// 2. 計算の枠を得る。以後、どの経路でも、枠を返す。
	slot, err := uc.hasher.Acquire(ctx)
	if err != nil {
		return inport.LoginOutput{}, fmt.Errorf("照合の、計算の枠を得られなかった: %w", err)
	}
	defer slot.Release()

	// 3. 上限を、連絡先ごと、送信元ごとの順に判定する。達していれば、秘密が正しくても、照合しない。アカウントを、引かない。
	ok, exceeded, err := uc.limiter.Check(ctx, at, perContact, perSource)
	if err != nil {
		return inport.LoginOutput{}, fmt.Errorf("ログインの上限を判定できなかった: %w", err)
	}
	if !ok {
		return inport.LoginOutput{}, rateLimited(ctx, uc.events, in.Source, "", exceeded)
	}

	// 4. 照合する。アカウントがない場合も、1回の計算を行う(ADR-0012「アカウントがない場合」)。
	account, found, err := uc.accounts.FindByContact(ctx, contact)
	if err != nil {
		return inport.LoginOutput{}, fmt.Errorf("アカウントを引けなかった: %w", err)
	}
	matched := false
	if found {
		matched, err = slot.Verify(in.Secret, account.SecretHash)
		if err != nil {
			return inport.LoginOutput{}, fmt.Errorf("照合できなかった: %w", err)
		}
	} else {
		slot.Spend(in.Secret)
	}

	// 5. 照合に失敗した場合は、数に加え、記録して、拒否する。連絡先ごとの数は、アカウントの有無に依らない。
	//    枠は、数に加えた後に、返す(手順2の defer)。次の試行が、枠を得て判定する時点で、この失敗が、数に入っているようにするためである。
	//    先に返すと、同時に届いた試行の超過が、同時に行う計算の数から1を引いた数に、収まらない(ADR-0015)。
	if !matched {
		if err := uc.limiter.Add(ctx, at, perContact, perSource); err != nil {
			return inport.LoginOutput{}, fmt.Errorf("照合の失敗を、数えられなかった: %w", err)
		}
		failed := outport.Event{Kind: outport.EventLoginFailed, Source: in.Source}
		if found {
			failed.User = account.User.ID
		}
		uc.events.Record(ctx, failed)
		return inport.LoginOutput{}, rejected(inport.ReasonLoginFailed)
	}
	// 成功の経路では、保管の前に、枠を返す。保管先への書き込みの間、ほかの照合の計算を、待たせないためである。
	slot.Release()

	// 6. 成功。連絡先ごとの数を消す。送信元ごとの数は、消さない(RL-D5)。
	if err := uc.limiter.Reset(ctx, perContact); err != nil {
		return inport.LoginOutput{}, fmt.Errorf("連絡先ごとの数を、消せなかった: %w", err)
	}
	// 要求に付いていた資格が示すログイン状態(同じブラウザの、前のログイン状態)を、無効にする。資格としては、採らない(RL-17)。
	// 新しいログイン状態を保管する前に消すのは、途中で失敗した場合に、ログイン状態が、増える側ではなく、減る側に倒すためである。
	if in.PriorCredential != "" {
		prior, existed, err := uc.sessions.Delete(ctx, domain.PresentedCredential(in.PriorCredential).Digest())
		if err != nil {
			return inport.LoginOutput{}, fmt.Errorf("前のログイン状態を、無効にできなかった: %w", err)
		}
		if existed {
			uc.delivery.Invalidate([]domain.SessionMark{prior.Mark})
		}
	}
	credential := newCredential()
	session := domain.Session{Mark: newSessionMark(), User: account.User, ExpiresAt: at.Add(domain.SessionTTL)}
	if err := uc.sessions.Create(ctx, credential.Digest(), session); err != nil {
		return inport.LoginOutput{}, fmt.Errorf("ログイン状態を保管できなかった: %w", err)
	}
	uc.events.Record(ctx, outport.Event{Kind: outport.EventLoginSucceeded, Source: in.Source, User: account.User.ID})
	return inport.LoginOutput{
		Credential: credential.Reveal(),
		ExpiresAt:  session.ExpiresAt,
		Session:    inport.SessionOutput{SessionMark: string(session.Mark), Me: toProfileOutput(account.User)},
	}, nil
}

// Logout は、ログアウトする(UC-03)。
type Logout struct {
	sessions outport.SessionStore
	delivery outport.DeliveryRegistry
	events   outport.EventRecorder
	now      func() time.Time
}

var _ inport.Logout = (*Logout)(nil)

// NewLogout は、Logout を作る。
func NewLogout(sessions outport.SessionStore, delivery outport.DeliveryRegistry, events outport.EventRecorder, now func() time.Time) *Logout {
	return &Logout{sessions: sessions, delivery: delivery, events: events, now: now}
}

// Execute は、ログイン状態を無効にし、そのログイン状態を使うタブへ、知らせる(RL-18、RL-19)。
func (uc *Logout) Execute(ctx context.Context, in inport.LogoutInput) error {
	session, digest, err := resolveSession(ctx, uc.sessions, uc.events, uc.now(), in.Caller)
	if err != nil {
		return err
	}
	if _, _, err := uc.sessions.Delete(ctx, digest); err != nil {
		return fmt.Errorf("ログイン状態を、無効にできなかった: %w", err)
	}
	uc.delivery.Invalidate([]domain.SessionMark{session.Mark})
	uc.events.Record(ctx, outport.Event{Kind: outport.EventLogout, Source: in.Caller.Source, User: session.User.ID})
	return nil
}

// CurrentSession は、現在のログイン状態を返す。アプリを開いたタブが、最初に呼ぶ(ADR-0013「帰結」)。
type CurrentSession struct {
	sessions outport.SessionStore
	now      func() time.Time
}

var _ inport.CurrentSession = (*CurrentSession)(nil)

// NewCurrentSession は、CurrentSession を作る。
func NewCurrentSession(sessions outport.SessionStore, now func() time.Time) *CurrentSession {
	return &CurrentSession{sessions: sessions, now: now}
}

// Execute は、資格が示すログイン状態と、見分ける値を返す。
//
// ログイン状態がない、または、無効な場合は、拒否とせず、loggedIn を false にする。記録もしない。
// アプリを開くたびに呼ぶ操作であり、訪問者が開くたびに、認可の拒否が、記録に残らないようにするためである。
func (uc *CurrentSession) Execute(ctx context.Context, in inport.CurrentSessionInput) (inport.SessionOutput, bool, error) {
	if in.Credential == "" {
		return inport.SessionOutput{}, false, nil
	}
	session, found, err := uc.sessions.Find(ctx, domain.PresentedCredential(in.Credential).Digest())
	if err != nil {
		return inport.SessionOutput{}, false, fmt.Errorf("ログイン状態を引けなかった: %w", err)
	}
	if !found || !session.ValidAt(uc.now()) {
		return inport.SessionOutput{}, false, nil
	}
	return inport.SessionOutput{SessionMark: string(session.Mark), Me: toProfileOutput(session.User)}, true, nil
}
