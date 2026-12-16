package usecase

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

const newcomer = "Newcomer@Example.com"

func requestKeys(source, contact string) []domain.RateKey {
	return []domain.RateKey{
		{Limit: domain.LimitRegistrationRequestPerSource, Unit: source},
		{Limit: domain.LimitRegistrationRequestPerContact, Unit: contact},
	}
}

// RL-01、RL-06: 申し込みは、上限、登録済みの確認、保管、案内の順に行い、利用者を作らない。連絡先は、揃えた形で扱う。
func TestRequestRegistration_StoresApplicationThenSendsGuidance(t *testing.T) {
	fx := newFixture()
	if err := fx.requestRegistration().Execute(ctx, inport.RequestRegistrationInput{Source: testSource, Contact: newcomer}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"limiter.take", "accounts.findByContact", "applications.replace", "guidance.registration"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	// 上限は、送信元ごと、宛先ごとの順である。
	if len(fx.limiter.taken) != 1 || !slices.Equal(fx.limiter.taken[0], requestKeys(testSource, "newcomer@example.com")) {
		t.Errorf("数えた単位が違う: %+v", fx.limiter.taken)
	}
	if len(fx.applications.replaced) != 1 || len(fx.guidance.sent) != 1 {
		t.Fatalf("保管、または、案内の回数が違う: %d, %d", len(fx.applications.replaced), len(fx.guidance.sent))
	}
	app, sent := fx.applications.replaced[0], fx.guidance.sent[0]
	if app.Contact.String() != "newcomer@example.com" || sent.to != app.Contact {
		t.Errorf("連絡先が、揃えた形でない: %q, %q", app.Contact, sent.to)
	}
	// 保管するのは、資格を変換した値であり、案内に渡すのは、資格そのものである。有効期限は、24時間である。
	if app.Digest != sent.credential.Digest() || app.Digest.String() == sent.credential.Reveal() {
		t.Error("保管した値が、案内の資格を変換した値でない")
	}
	if len(sent.credential.Reveal()) != 43 {
		t.Errorf("資格の長さが違う: %d", len(sent.credential.Reveal()))
	}
	if want := t0.Add(24 * time.Hour); !app.ExpiresAt.Equal(want) || !sent.expiresAt.Equal(want) {
		t.Errorf("有効期限が違う: %v, %v", app.ExpiresAt, sent.expiresAt)
	}
	if len(fx.accounts.registers) != 0 {
		t.Error("申し込みで、利用者を作った")
	}
	fx.wantRecorded(t)
}

// RL-03: 登録済みの連絡先では、申し込みを保管せず、登録済みの案内を送り、同じ結果を返す。
func TestRequestRegistration_AlreadyRegistered(t *testing.T) {
	fx := newFixture()
	fx.addAccount(t, testUsers[0], "alice@example.com", "correct-secret")
	if err := fx.requestRegistration().Execute(ctx, inport.RequestRegistrationInput{Source: testSource, Contact: "ALICE@example.com"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"limiter.take", "accounts.findByContact", "guidance.already_registered"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	if got := fx.guidance.sent[0]; got.kind != "already_registered" || got.to.String() != "alice@example.com" || got.credential.Reveal() != "" {
		t.Errorf("案内が違う: %+v", got)
	}
}

// ML-13、ML-14: 案内は、添えられた表示言語で送る。対応する言語でない場合と、ない場合は、英語とし、拒否しない。
// 登録済みの案内も、同じである。
func TestRequestRegistration_GuidanceLanguage(t *testing.T) {
	tests := []struct {
		language string
		want     domain.Language
	}{
		{language: "ja", want: domain.LanguageJapanese},
		{language: "en", want: domain.LanguageEnglish},
		{language: "", want: domain.LanguageEnglish},
		{language: "fr", want: domain.LanguageEnglish},
		{language: "JA", want: domain.LanguageEnglish},
		{language: "ja-JP", want: domain.LanguageEnglish},
	}
	for _, tt := range tests {
		for _, registered := range []bool{false, true} {
			fx := newFixture()
			if registered {
				fx.addAccount(t, testUsers[0], "alice@example.com", "correct-secret")
			}
			err := fx.requestRegistration().Execute(ctx, inport.RequestRegistrationInput{Source: testSource, Contact: "alice@example.com", Language: tt.language})
			if err != nil {
				t.Fatalf("%q, 登録済み=%v: %v", tt.language, registered, err)
			}
			if len(fx.guidance.sent) != 1 || fx.guidance.sent[0].language != tt.want {
				t.Errorf("%q, 登録済み=%v: 案内の言語が違う: %+v", tt.language, registered, fx.guidance.sent)
			}
		}
	}
}

// RL-05: 正しくない連絡先は、数えずに、拒否する。
func TestRequestRegistration_InvalidContact(t *testing.T) {
	fx := newFixture()
	err := fx.requestRegistration().Execute(ctx, inport.RequestRegistrationInput{Source: testSource, Contact: "a@@example.com"})
	wantRejected(t, err, inport.ReasonContactInvalid)
	if len(fx.calls) != 0 {
		t.Errorf("拒否したのに、出力ポートを呼んだ: %v", fx.calls)
	}
}

// RL-09: 上限を超えた申し込みは、記録して、拒否する。保管と、案内を、呼ばない。
func TestRequestRegistration_RateLimited(t *testing.T) {
	for i, limit := range []domain.RateLimit{domain.LimitRegistrationRequestPerSource, domain.LimitRegistrationRequestPerContact} {
		fx := newFixture()
		fx.limiter.exceeded[requestKeys(testSource, "newcomer@example.com")[i]] = true
		err := fx.requestRegistration().Execute(ctx, inport.RequestRegistrationInput{Source: testSource, Contact: newcomer})
		wantRejected(t, err, inport.ReasonRateLimited)
		if want := []string{"limiter.take", "record"}; !slices.Equal(fx.calls, want) {
			t.Errorf("%s: 呼び出しが違う: %v", limit.Name, fx.calls)
		}
		fx.wantRecorded(t, outport.Event{Kind: outport.EventRateLimited, Source: testSource, Limit: limit.Name})
	}
}

// RL-11: 案内の送信に失敗しても、成功を返し、記録する。保管した申し込みは、残す。
func TestRequestRegistration_GuidanceFailure(t *testing.T) {
	sendErr := errors.New("書き出せない")
	for _, registered := range []bool{false, true} {
		fx := newFixture()
		if registered {
			fx.addAccount(t, testUsers[0], newcomer, "correct-secret")
		}
		fx.guidance.err = sendErr
		if err := fx.requestRegistration().Execute(ctx, inport.RequestRegistrationInput{Source: testSource, Contact: newcomer}); err != nil {
			t.Fatalf("案内の失敗が、結果に表れた: %v", err)
		}
		fx.wantRecorded(t, outport.Event{Kind: outport.EventGuidanceFailed, Source: testSource, Err: sendErr})
		if !registered && len(fx.applications.replaced) != 1 {
			t.Error("申し込みが、残っていない")
		}
	}
}

// RL-31: 出力ポートの失敗は、処理の失敗として返し、その先を行わない。
func TestRequestRegistration_Failures(t *testing.T) {
	boom := errors.New("障害")
	tests := []struct {
		name      string
		inject    func(*fixture)
		wantCalls []string
	}{
		{"上限を判定できない", func(fx *fixture) { fx.limiter.takeErr = boom }, []string{"limiter.take"}},
		{"登録済みかを確かめられない", func(fx *fixture) { fx.accounts.findErr = boom }, []string{"limiter.take", "accounts.findByContact"}},
		{"申し込みを保管できない", func(fx *fixture) { fx.applications.replaceErr = boom }, []string{"limiter.take", "accounts.findByContact", "applications.replace"}},
	}
	for _, tt := range tests {
		fx := newFixture()
		tt.inject(fx)
		err := fx.requestRegistration().Execute(ctx, inport.RequestRegistrationInput{Source: testSource, Contact: newcomer})
		wantFailure(t, err)
		if !slices.Equal(fx.calls, tt.wantCalls) {
			t.Errorf("%s: 失敗の後に、先へ進んだ: %v", tt.name, fx.calls)
		}
	}
}

func TestCheckRegistration(t *testing.T) {
	fx := newFixture()
	credential := fx.addApplication(t, newcomer)
	if err := fx.checkRegistration().Execute(ctx, inport.CheckRegistrationInput{Credential: credential}); err != nil {
		t.Fatalf("有効な資格が、拒否された: %v", err)
	}
	wantRejected(t, fx.checkRegistration().Execute(ctx, inport.CheckRegistrationInput{Credential: "wrong"}), inport.ReasonRegistrationInvalid)
	wantRejected(t, fx.checkRegistration().Execute(ctx, inport.CheckRegistrationInput{Credential: ""}), inport.ReasonRegistrationInvalid)

	// 24時間の直前は、有効であり、ちょうどで、無効になる(RL-08)。
	fx.clock.at = t0.Add(24*time.Hour - time.Nanosecond)
	if err := fx.checkRegistration().Execute(ctx, inport.CheckRegistrationInput{Credential: credential}); err != nil {
		t.Errorf("24時間の直前に、拒否された: %v", err)
	}
	fx.clock.at = t0.Add(24 * time.Hour)
	wantRejected(t, fx.checkRegistration().Execute(ctx, inport.CheckRegistrationInput{Credential: credential}), inport.ReasonRegistrationInvalid)

	// 数えず、記録しない。
	if len(fx.calls) != 0 {
		t.Errorf("資格の確認で、出力ポートを呼んだ: %v", fx.calls)
	}
	fx.applications.findErr = errors.New("障害")
	wantFailure(t, fx.checkRegistration().Execute(ctx, inport.CheckRegistrationInput{Credential: credential}))
}

func validCompletion(credential string) inport.CompleteRegistrationInput {
	return inport.CompleteRegistrationInput{
		Source: testSource, Credential: credential, Handle: "New_User", DisplayName: " 新しい人 ", Secret: "correct-secret",
	}
}

// RL-02、RL-06: 資格、上限、検証、変換、登録の順に行い、揃えた値で、利用者を作る。
func TestCompleteRegistration_Registers(t *testing.T) {
	fx := newFixture()
	credential := fx.addApplication(t, newcomer)
	if err := fx.completeRegistration().Execute(ctx, validCompletion(credential)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"limiter.take", "hasher.acquire", "slot.hash", "slot.release", "accounts.register", "record"}; !slices.Equal(fx.calls, want) {
		t.Errorf("呼び出しの順が違う: got %v, want %v", fx.calls, want)
	}
	if want := []domain.RateKey{{Limit: domain.LimitRegistrationCompletePerSource, Unit: testSource}}; !slices.Equal(fx.limiter.taken[0], want) {
		t.Errorf("数えた単位が違う: %+v", fx.limiter.taken)
	}
	got := fx.accounts.registers[0]
	if got.application != digestOf(credential) {
		t.Error("使用済みにする申し込みが違う")
	}
	a := got.account
	if a.Contact.String() != "newcomer@example.com" || a.User.Handle.String() != "new_user" || a.User.DisplayName.String() != "新しい人" {
		t.Errorf("揃えた値で、作っていない: %+v", a)
	}
	if a.SecretHash.String() != "hash:correct-secret" {
		t.Errorf("変換した秘密が違う: %q", a.SecretHash)
	}
	if len(a.User.ID) != 32 {
		t.Errorf("利用者のIDの形が違う: %q", a.User.ID)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventRegistrationCompleted, Source: testSource, User: a.User.ID})
	if fx.hasher.held != 0 {
		t.Error("計算の枠を、返していない")
	}
}

// RL-08: 資格が無効な場合(正しくない、期限切れ)は、同じ理由で拒否し、上限、検証、重複の判定に進まない。
// 使用済みと、後の申し込みで使えなくなった資格は、保管先で、引けなくなる(保管のアダプターのテストが確かめる)。
func TestCompleteRegistration_InvalidCredential(t *testing.T) {
	fx := newFixture()
	credential := fx.addApplication(t, newcomer)

	in := validCompletion("wrong")
	in.Handle, in.Secret = "x", "short" // 入力も、正しくない
	wantRejected(t, fx.completeRegistration().Execute(ctx, in), inport.ReasonRegistrationInvalid)

	fx.clock.at = t0.Add(24*time.Hour - time.Nanosecond)
	in = validCompletion(credential)
	in.Handle = "x"
	wantRejected(t, fx.completeRegistration().Execute(ctx, in), inport.ReasonInputInvalid) // 直前は、有効である

	fx.calls = nil
	fx.clock.at = t0.Add(24 * time.Hour)
	wantRejected(t, fx.completeRegistration().Execute(ctx, in), inport.ReasonRegistrationInvalid)
	if len(fx.calls) != 0 {
		t.Errorf("資格が無効なのに、先へ進んだ: %v", fx.calls)
	}

	// 保管先が、申し込みがない(同時の完了で、先に使われた)と答えた場合も、同じ理由である。
	fx.clock.at = t0
	fx.accounts.registerErr = outport.ErrApplicationNotFound
	wantRejected(t, fx.completeRegistration().Execute(ctx, validCompletion(credential)), inport.ReasonRegistrationInvalid)
}

// RL-05: 正しくない項目を、すべて返す。計算と、登録を、行わない。上限は、数える(資格が有効な要求であるため)。
func TestCompleteRegistration_InvalidInput(t *testing.T) {
	tests := []struct {
		name                        string
		handle, displayName, secret string
		want                        []inport.Field
	}{
		{"識別名", "a-b", "名前", "correct-secret", []inport.Field{inport.FieldHandle}},
		{"表示名", "new_user", "\u3000", "correct-secret", []inport.Field{inport.FieldDisplayName}},
		{"秘密", "new_user", "名前", "123456789", []inport.Field{inport.FieldSecret}},
		{"すべて", "ab", "a\nb", strings.Repeat("a", 129), []inport.Field{inport.FieldHandle, inport.FieldDisplayName, inport.FieldSecret}},
	}
	for _, tt := range tests {
		fx := newFixture()
		credential := fx.addApplication(t, newcomer)
		err := fx.completeRegistration().Execute(ctx, inport.CompleteRegistrationInput{
			Source: testSource, Credential: credential, Handle: tt.handle, DisplayName: tt.displayName, Secret: tt.secret,
		})
		wantRejected(t, err, inport.ReasonInputInvalid)
		var rej *inport.RejectedError
		errors.As(err, &rej)
		if !slices.Equal(rej.Fields, tt.want) {
			t.Errorf("%s: 正しくない項目が違う: got %v, want %v", tt.name, rej.Fields, tt.want)
		}
		if want := []string{"limiter.take"}; !slices.Equal(fx.calls, want) {
			t.Errorf("%s: 呼び出しが違う: %v", tt.name, fx.calls)
		}
	}
}

// RL-07、RL-09: 識別名の重複と、上限の超過。
func TestCompleteRegistration_HandleTakenAndRateLimited(t *testing.T) {
	fx := newFixture()
	credential := fx.addApplication(t, newcomer)
	fx.accounts.registerErr = outport.ErrHandleTaken
	wantRejected(t, fx.completeRegistration().Execute(ctx, validCompletion(credential)), inport.ReasonHandleTaken)
	fx.wantRecorded(t) // 完了していないため、記録しない

	fx = newFixture()
	credential = fx.addApplication(t, newcomer)
	fx.limiter.exceeded[domain.RateKey{Limit: domain.LimitRegistrationCompletePerSource, Unit: testSource}] = true
	wantRejected(t, fx.completeRegistration().Execute(ctx, validCompletion(credential)), inport.ReasonRateLimited)
	if want := []string{"limiter.take", "record"}; !slices.Equal(fx.calls, want) {
		t.Errorf("上限の拒否の後に、先へ進んだ: %v", fx.calls)
	}
	fx.wantRecorded(t, outport.Event{Kind: outport.EventRateLimited, Source: testSource, Limit: domain.LimitRegistrationCompletePerSource.Name})
}

// RL-31: 出力ポートの失敗で、利用者を作らない。枠は、返す。エラーの文面に、秘密を含めない。
func TestCompleteRegistration_Failures(t *testing.T) {
	boom := errors.New("障害")
	tests := []struct {
		name         string
		inject       func(*fixture)
		wantRegister bool
	}{
		{"申し込みを引けない", func(fx *fixture) { fx.applications.findErr = boom }, false},
		{"上限を判定できない", func(fx *fixture) { fx.limiter.takeErr = boom }, false},
		{"枠を得られない", func(fx *fixture) { fx.hasher.acquireErr = boom }, false},
		{"変換できない", func(fx *fixture) { fx.hasher.hashErr = boom }, false},
		{"登録できない", func(fx *fixture) { fx.accounts.registerErr = boom }, true},
	}
	for _, tt := range tests {
		fx := newFixture()
		credential := fx.addApplication(t, newcomer)
		tt.inject(fx)
		err := fx.completeRegistration().Execute(ctx, validCompletion(credential))
		wantFailure(t, err)
		if strings.Contains(err.Error(), "correct-secret") || strings.Contains(err.Error(), credential) {
			t.Errorf("%s: エラーの文面に、秘密、または、資格が含まれている: %v", tt.name, err)
		}
		if (len(fx.accounts.registers) > 0) != tt.wantRegister {
			t.Errorf("%s: 登録の呼び出しが違う: %v", tt.name, fx.calls)
		}
		if fx.hasher.held != 0 {
			t.Errorf("%s: 計算の枠を、返していない", tt.name)
		}
		fx.wantRecorded(t)
	}
}
