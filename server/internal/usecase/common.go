// Package usecase は、ユースケース(操作ごとの手順)を置く。
//
// 操作ごとに、型を1つ置く。それぞれが、入力ポートの口を1つ実装し、使う出力ポートだけを受け取る。
// 通信方式と、保管先を、知らない(ADR-0003)。
//
// 時刻を使う型は、現在の時刻を返す関数(now)を、組み立てから受け取る。出力ポートの操作には、時刻を、引数で渡す。
// どの操作も、出力ポートが失敗を返した場合は、処理の失敗として返し、その先を行わない(RL-31)。
package usecase

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

func rejected(reason inport.Reason) error {
	return &inport.RejectedError{Reason: reason}
}

// 乱数の取得。暗号に使える乱数(標準ライブラリの crypto/rand)から作る。
// 出力ポートにしないのは、差し替える実装が、テストを含めて、ないためである。
// crypto/rand の Read は、失敗を返さない(取得できない場合は、プロセスを止める)。

func newCredential() domain.Credential {
	var entropy [32]byte
	_, _ = rand.Read(entropy[:])
	return domain.NewCredential(entropy)
}

func newSessionMark() domain.SessionMark {
	var entropy [16]byte
	_, _ = rand.Read(entropy[:])
	return domain.NewSessionMark(entropy)
}

func newUserID() domain.UserID {
	var entropy [16]byte
	_, _ = rand.Read(entropy[:])
	return domain.NewUserID(entropy)
}

// resolveSession は、呼び出した側から、ログイン状態と、操作している利用者を決める(WS-D7、RL-25)。
//
// 資格がない場合、変換した値で引けない場合、有効期限を過ぎている場合、見分ける値が合わない場合は、
// 拒否の出来事を記録して、同じ理由で拒否する。4つの場合を、区別しない。
// 見分ける値が合わない場合に、ログイン状態を消さない。後の利用者のものであるためである(RL-38)。
// 引けなかった場合は、処理の失敗とし、呼び出した側は、操作を行わない(RL-31)。
func resolveSession(ctx context.Context, sessions outport.SessionStore, events outport.EventRecorder, at time.Time, caller inport.Caller) (domain.Session, domain.CredentialDigest, error) {
	reject := func() (domain.Session, domain.CredentialDigest, error) {
		events.Record(ctx, outport.Event{Kind: outport.EventSessionRejected, Source: caller.Source})
		return domain.Session{}, domain.CredentialDigest{}, rejected(inport.ReasonSessionInvalid)
	}
	if caller.Credential == "" {
		return reject()
	}
	digest := domain.PresentedCredential(caller.Credential).Digest()
	session, found, err := sessions.Find(ctx, digest)
	if err != nil {
		return domain.Session{}, domain.CredentialDigest{}, fmt.Errorf("ログイン状態を引けなかった: %w", err)
	}
	if !found || !session.ValidAt(at) || string(session.Mark) != caller.SessionMark {
		return reject()
	}
	return session, digest, nil
}

// resolveConversation は、操作している利用者と、指定された相手から、会話の2人を決める(WS-D8)。
//
// 送信と、履歴の取得は、この同じ関数を通るため、同じ理由で拒否する(WS-17)。
// 戻り値の2人は、常に、操作している利用者を含む(WS-30)。
// あわせて、引いた相手を返す。会話が成立しているかどうかは、判定していない。そのプロフィールを渡す側が、確かめる(PF-15)。
// 相手を指定する値でない値(識別名そのものなど)は、利用者を引けず、存在しない相手と同じ理由になる(RL-24)。
func resolveConversation(ctx context.Context, users outport.UserDirectory, actor domain.User, partnerID string) (domain.Pair, domain.User, error) {
	pair, err := domain.NewPair(actor.ID, domain.UserID(partnerID))
	if err != nil {
		if errors.Is(err, domain.ErrSelfPair) {
			return domain.Pair{}, domain.User{}, rejected(inport.ReasonPartnerIsSelf)
		}
		return domain.Pair{}, domain.User{}, fmt.Errorf("会話の2人を決められなかった: %w", err)
	}
	partner, found, err := users.Find(ctx, domain.UserID(partnerID))
	if err != nil {
		return domain.Pair{}, domain.User{}, fmt.Errorf("相手を引けなかった: %w", err)
	}
	if !found {
		return domain.Pair{}, domain.User{}, rejected(inport.ReasonPartnerNotFound)
	}
	return pair, partner, nil
}

// findValidApplication は、確認のための資格から、有効な申し込みを引く。
//
// 申し込みがない場合(正しくない、使用済み、後の申し込みで置き換えられた)と、有効期限を過ぎている場合を、
// 同じ理由で拒否する(RL-08)。
func findValidApplication(ctx context.Context, applications outport.ApplicationStore, at time.Time, credential string) (domain.Application, error) {
	app, found, err := applications.Find(ctx, domain.PresentedCredential(credential).Digest())
	if err != nil {
		return domain.Application{}, fmt.Errorf("申し込みを引けなかった: %w", err)
	}
	if !found || !app.ValidAt(at) {
		return domain.Application{}, rejected(inport.ReasonRegistrationInvalid)
	}
	return app, nil
}

// findAccount は、操作の対象の利用者の、アカウントを引く。利用者の排他の中で呼ぶ。
//
// 利用者は、再設定の資格、ログイン状態、先に引いたアカウントのいずれかから決めたものであり、アカウントがない場合は、処理の失敗とする。
func findAccount(ctx context.Context, accounts outport.AccountStore, user domain.UserID) (domain.Account, error) {
	account, found, err := accounts.Find(ctx, user)
	if err != nil {
		return domain.Account{}, fmt.Errorf("アカウントを引けなかった: %w", err)
	}
	if !found {
		return domain.Account{}, errors.New("利用者の、アカウントがない")
	}
	return account, nil
}

// newSecretInvalid は、新しい秘密が、条件を満たさない場合の拒否を返す(再設定、変更)。以前の秘密と同じ場合を含む(SR-D3)。
func newSecretInvalid() error {
	return &inport.RejectedError{Reason: inport.ReasonInputInvalid, Fields: []inport.Field{inport.FieldSecret}}
}

// guidanceLanguage は、案内の言語を決める。添えられた表示言語とし、対応する言語でない場合と、ない場合は、英語とする(ML-D3)。拒否しない。
func guidanceLanguage(requested string) domain.Language {
	language, ok := domain.ParseLanguage(requested)
	if !ok {
		return domain.LanguageEnglish
	}
	return language
}

// rateLimited は、上限の超過を記録して、拒否を返す。
func rateLimited(ctx context.Context, events outport.EventRecorder, source string, user domain.UserID, exceeded domain.RateKey) error {
	events.Record(ctx, outport.Event{Kind: outport.EventRateLimited, Source: source, User: user, Limit: exceeded.Limit.Name})
	return rejected(inport.ReasonRateLimited)
}

func toProfileOutput(user domain.User) inport.ProfileOutput {
	return inport.ProfileOutput{ID: string(user.ID), Handle: user.Handle.String(), DisplayName: user.DisplayName.String()}
}

// toNumberedProfileOutput は、番号を添える。渡してよいのは、本人と、会話が成立している相手だけである(PF-15)。
func toNumberedProfileOutput(user domain.User) inport.NumberedProfileOutput {
	return inport.NumberedProfileOutput{Profile: toProfileOutput(user), Seq: user.ProfileSeq}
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
