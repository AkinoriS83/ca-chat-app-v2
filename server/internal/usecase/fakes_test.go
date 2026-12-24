package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// 出力ポートの、偽の実装。
//
// メッセージの保管と、配信は、呼ばれた順を、events に残す(今までのテストが、順を確かめる)。
// 本スライスで加えた出力ポートは、呼ばれた順を、calls に残す。

// テストの利用者。IDは、テストの中の名前である。
var testUsers = []domain.User{
	{ID: "alice", Handle: domain.RestoreHandle("alice_01"), DisplayName: domain.RestoreDisplayName("アリス")},
	{ID: "bob", Handle: domain.RestoreHandle("bob_02"), DisplayName: domain.RestoreDisplayName("ボブ")},
	{ID: "carol", Handle: domain.RestoreHandle("carol_03"), DisplayName: domain.RestoreDisplayName("キャロル")},
}

func userByID(id domain.UserID) domain.User {
	for _, u := range testUsers {
		if u.ID == id {
			return u
		}
	}
	return domain.User{}
}

const testSource = "192.0.2.1"

// t0 は、テストの、最初の時刻。
var t0 = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

// clock は、進められる時刻。
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

// callerOf は、テストの利用者 name の、有効なログイン状態を示す、呼び出した側を返す。
// 空の場合は、資格がない。テストの利用者でない場合は、引けない資格になる。
func callerOf(name string) inport.Caller {
	if name == "" {
		return inport.Caller{Source: testSource}
	}
	return inport.Caller{Source: testSource, Credential: "cred-" + name, SessionMark: "mark-" + name}
}

func digestOf(credential string) domain.CredentialDigest {
	return domain.PresentedCredential(credential).Digest()
}

type fakeUsers struct {
	calls      *[]string
	findErr    error
	profileSeq int64 // Find が返す利用者の、プロフィールの番号
}

func (f *fakeUsers) Find(_ context.Context, id domain.UserID) (domain.User, bool, error) {
	if f.findErr != nil {
		return domain.User{}, false, f.findErr
	}
	u := userByID(id)
	u.ProfileSeq = f.profileSeq
	return u, u.ID != "", nil
}

func (f *fakeUsers) FindByHandle(_ context.Context, handle domain.Handle) (domain.User, bool, error) {
	*f.calls = append(*f.calls, "users.findByHandle:"+handle.String())
	if f.findErr != nil {
		return domain.User{}, false, f.findErr
	}
	for _, u := range testUsers {
		if u.Handle == handle {
			return u, true, nil
		}
	}
	return domain.User{}, false, nil
}

type fakeSessions struct {
	calls *[]string
	rows  map[domain.CredentialDigest]domain.Session

	findErr, createErr, deleteErr, expireErr error
	// afterFind は、Find のたびに、戻る前に呼ぶ。決定と、登録の間に、無効にされた場合を、作るためである。
	afterFind func()
	expired   []domain.SessionMark
	expiredAt []time.Time
}

func newFakeSessions(calls *[]string) *fakeSessions {
	f := &fakeSessions{calls: calls, rows: map[domain.CredentialDigest]domain.Session{}}
	for _, u := range testUsers {
		f.rows[digestOf("cred-"+string(u.ID))] = domain.Session{
			Mark: domain.SessionMark("mark-" + string(u.ID)), User: u, ExpiresAt: t0.Add(domain.SessionTTL),
		}
	}
	return f
}

func (f *fakeSessions) Create(_ context.Context, digest domain.CredentialDigest, session domain.Session) error {
	*f.calls = append(*f.calls, "sessions.create")
	if f.createErr != nil {
		return f.createErr
	}
	f.rows[digest] = session
	return nil
}

func (f *fakeSessions) Find(_ context.Context, digest domain.CredentialDigest) (domain.Session, bool, error) {
	if f.findErr != nil {
		return domain.Session{}, false, f.findErr
	}
	session, ok := f.rows[digest]
	if f.afterFind != nil {
		f.afterFind()
	}
	return session, ok, nil
}

func (f *fakeSessions) Delete(_ context.Context, digest domain.CredentialDigest) (domain.Session, bool, error) {
	*f.calls = append(*f.calls, "sessions.delete")
	if f.deleteErr != nil {
		return domain.Session{}, false, f.deleteErr
	}
	session, ok := f.rows[digest]
	delete(f.rows, digest)
	return session, ok, nil
}

func (f *fakeSessions) DeleteExpired(_ context.Context, at time.Time) ([]domain.SessionMark, error) {
	*f.calls = append(*f.calls, "sessions.deleteExpired")
	f.expiredAt = append(f.expiredAt, at)
	if f.expireErr != nil {
		return nil, f.expireErr
	}
	return f.expired, nil
}

type registerCall struct {
	application domain.CredentialDigest
	account     domain.Account
}

// replaceCall は、秘密の置き換えの呼び出し。reset は、再設定、keep は、変更の場合にだけ入る。
type replaceCall struct {
	user        domain.UserID
	from, to    domain.SecretHash
	reset, keep domain.CredentialDigest
}

type contactReplaceCall struct {
	change domain.CredentialDigest
	user   domain.UserID
}

type profileReplaceCall struct {
	user        domain.UserID
	handle      domain.Handle
	displayName domain.DisplayName
}

type fakeAccounts struct {
	calls           *[]string
	byContact       map[domain.Contact]domain.Account
	registers       []registerCall
	replaces        []replaceCall
	ended           []domain.SessionMark // 秘密の置き換えが、消したものとして返す値
	contactReplaces []contactReplaceCall
	profileReplaces []profileReplaceCall
	profileSeq      int64 // プロフィールの保存が返す番号

	findErr, registerErr, replaceErr, contactErr, profileErr error
	// findByContactErr は、FindByContact だけを失敗させる。findErr は、Find と FindByContact の、両方を失敗させる。
	findByContactErr error
}

func (f *fakeAccounts) Find(_ context.Context, id domain.UserID) (domain.Account, bool, error) {
	*f.calls = append(*f.calls, "accounts.find")
	if f.findErr != nil {
		return domain.Account{}, false, f.findErr
	}
	for _, account := range f.byContact {
		if account.User.ID == id {
			return account, true, nil
		}
	}
	return domain.Account{}, false, nil
}

func (f *fakeAccounts) ResetSecret(_ context.Context, reset domain.CredentialDigest, user domain.UserID, from, to domain.SecretHash) ([]domain.SessionMark, error) {
	*f.calls = append(*f.calls, "accounts.resetSecret")
	return f.replace(replaceCall{user: user, from: from, to: to, reset: reset})
}

func (f *fakeAccounts) ChangeSecret(_ context.Context, user domain.UserID, from, to domain.SecretHash, keep domain.CredentialDigest) ([]domain.SessionMark, error) {
	*f.calls = append(*f.calls, "accounts.changeSecret")
	return f.replace(replaceCall{user: user, from: from, to: to, keep: keep})
}

func (f *fakeAccounts) replace(call replaceCall) ([]domain.SessionMark, error) {
	f.replaces = append(f.replaces, call)
	if f.replaceErr != nil {
		return nil, f.replaceErr
	}
	return f.ended, nil
}

func (f *fakeAccounts) FindByContact(_ context.Context, contact domain.Contact) (domain.Account, bool, error) {
	*f.calls = append(*f.calls, "accounts.findByContact")
	if f.findErr != nil {
		return domain.Account{}, false, f.findErr
	}
	if f.findByContactErr != nil {
		return domain.Account{}, false, f.findByContactErr
	}
	account, ok := f.byContact[contact]
	return account, ok, nil
}

func (f *fakeAccounts) Register(_ context.Context, application domain.CredentialDigest, account domain.Account) error {
	*f.calls = append(*f.calls, "accounts.register")
	f.registers = append(f.registers, registerCall{application: application, account: account})
	return f.registerErr
}

// ReplaceContact は、呼ばれたことだけを残す。保管した値は、変えない。
func (f *fakeAccounts) ReplaceContact(_ context.Context, change domain.CredentialDigest, user domain.UserID) error {
	*f.calls = append(*f.calls, "accounts.replaceContact")
	f.contactReplaces = append(f.contactReplaces, contactReplaceCall{change: change, user: user})
	return f.contactErr
}

// ReplaceProfile は、呼ばれたことだけを残し、profileSeq を返す。保管した値は、変えない。
func (f *fakeAccounts) ReplaceProfile(_ context.Context, user domain.UserID, handle domain.Handle, displayName domain.DisplayName) (int64, error) {
	*f.calls = append(*f.calls, "accounts.replaceProfile")
	f.profileReplaces = append(f.profileReplaces, profileReplaceCall{user: user, handle: handle, displayName: displayName})
	if f.profileErr != nil {
		return 0, f.profileErr
	}
	return f.profileSeq, nil
}

type fakeApplications struct {
	calls    *[]string
	rows     map[domain.CredentialDigest]domain.Application
	replaced []domain.Application
	purgedAt []time.Time

	findErr, replaceErr, expireErr error
}

func (f *fakeApplications) Replace(_ context.Context, app domain.Application) error {
	*f.calls = append(*f.calls, "applications.replace")
	if f.replaceErr != nil {
		return f.replaceErr
	}
	f.replaced = append(f.replaced, app)
	f.rows[app.Digest] = app
	return nil
}

func (f *fakeApplications) Find(_ context.Context, digest domain.CredentialDigest) (domain.Application, bool, error) {
	if f.findErr != nil {
		return domain.Application{}, false, f.findErr
	}
	app, ok := f.rows[digest]
	return app, ok, nil
}

func (f *fakeApplications) DeleteExpired(_ context.Context, at time.Time) error {
	*f.calls = append(*f.calls, "applications.deleteExpired")
	f.purgedAt = append(f.purgedAt, at)
	return f.expireErr
}

type fakeResets struct {
	calls    *[]string
	rows     map[domain.CredentialDigest]domain.SecretReset
	replaced []domain.SecretReset
	purgedAt []time.Time

	findErr, replaceErr, expireErr error
}

func (f *fakeResets) Replace(_ context.Context, reset domain.SecretReset) error {
	*f.calls = append(*f.calls, "resets.replace")
	if f.replaceErr != nil {
		return f.replaceErr
	}
	f.replaced = append(f.replaced, reset)
	f.rows[reset.Digest] = reset
	return nil
}

func (f *fakeResets) Find(_ context.Context, digest domain.CredentialDigest) (domain.SecretReset, bool, error) {
	*f.calls = append(*f.calls, "resets.find")
	if f.findErr != nil {
		return domain.SecretReset{}, false, f.findErr
	}
	reset, ok := f.rows[digest]
	return reset, ok, nil
}

func (f *fakeResets) DeleteExpired(_ context.Context, at time.Time) error {
	*f.calls = append(*f.calls, "resets.deleteExpired")
	f.purgedAt = append(f.purgedAt, at)
	return f.expireErr
}

type fakeContactChanges struct {
	calls    *[]string
	rows     map[domain.CredentialDigest]domain.ContactChange
	replaced []domain.ContactChange
	deleted  []domain.UserID
	purgedAt []time.Time

	findErr, replaceErr, deleteErr, expireErr error
}

var _ outport.ContactChangeStore = (*fakeContactChanges)(nil)

func (f *fakeContactChanges) Replace(_ context.Context, change domain.ContactChange) error {
	*f.calls = append(*f.calls, "contactChanges.replace")
	if f.replaceErr != nil {
		return f.replaceErr
	}
	f.replaced = append(f.replaced, change)
	f.rows[change.Digest] = change
	return nil
}

func (f *fakeContactChanges) Find(_ context.Context, digest domain.CredentialDigest) (domain.ContactChange, bool, error) {
	*f.calls = append(*f.calls, "contactChanges.find")
	if f.findErr != nil {
		return domain.ContactChange{}, false, f.findErr
	}
	change, ok := f.rows[digest]
	return change, ok, nil
}

func (f *fakeContactChanges) Delete(_ context.Context, user domain.UserID) error {
	*f.calls = append(*f.calls, "contactChanges.delete")
	f.deleted = append(f.deleted, user)
	return f.deleteErr
}

func (f *fakeContactChanges) DeleteExpired(_ context.Context, at time.Time) error {
	*f.calls = append(*f.calls, "contactChanges.deleteExpired")
	f.purgedAt = append(f.purgedAt, at)
	return f.expireErr
}

// fakeLock は、待たせない。onAcquire は、排他を得た時点で呼ぶ。
// 排他を待つ間に、ほかの要求が、先に終えた場合を、順を決めて作るためである。
type fakeLock struct {
	calls      *[]string
	acquireErr error
	onAcquire  func()
	users      []domain.UserID // 排他を得た利用者
	held       int             // 得たまま、返していない排他の数
}

func (f *fakeLock) Acquire(_ context.Context, user domain.UserID) (func(), error) {
	*f.calls = append(*f.calls, "lock.acquire")
	if f.acquireErr != nil {
		return nil, f.acquireErr
	}
	f.users = append(f.users, user)
	f.held++
	if f.onAcquire != nil {
		f.onAcquire()
	}
	released := false
	return func() {
		if !released {
			released = true
			f.held--
			*f.calls = append(*f.calls, "lock.release")
		}
	}, nil
}

// fakeLimiter は、判定の結果を、テストが決める。exceeded に入れた単位は、上限に達している。
type fakeLimiter struct {
	calls    *[]string
	exceeded map[domain.RateKey]bool
	taken    [][]domain.RateKey
	checked  [][]domain.RateKey
	added    [][]domain.RateKey
	resets   []domain.RateKey
	times    []time.Time

	takeErr, checkErr, addErr, resetErr, purgeErr error
}

func (f *fakeLimiter) first(keys []domain.RateKey) (domain.RateKey, bool) {
	for _, key := range keys {
		if f.exceeded[key] {
			return key, true
		}
	}
	return domain.RateKey{}, false
}

func (f *fakeLimiter) Take(_ context.Context, at time.Time, keys ...domain.RateKey) (bool, domain.RateKey, error) {
	*f.calls = append(*f.calls, "limiter.take")
	f.times = append(f.times, at)
	if f.takeErr != nil {
		return false, domain.RateKey{}, f.takeErr
	}
	if key, ok := f.first(keys); ok {
		return false, key, nil
	}
	f.taken = append(f.taken, keys)
	return true, domain.RateKey{}, nil
}

func (f *fakeLimiter) Check(_ context.Context, at time.Time, keys ...domain.RateKey) (bool, domain.RateKey, error) {
	*f.calls = append(*f.calls, "limiter.check")
	f.times = append(f.times, at)
	f.checked = append(f.checked, keys)
	if f.checkErr != nil {
		return false, domain.RateKey{}, f.checkErr
	}
	if key, ok := f.first(keys); ok {
		return false, key, nil
	}
	return true, domain.RateKey{}, nil
}

func (f *fakeLimiter) Add(_ context.Context, at time.Time, keys ...domain.RateKey) error {
	*f.calls = append(*f.calls, "limiter.add")
	f.times = append(f.times, at)
	if f.addErr != nil {
		return f.addErr
	}
	f.added = append(f.added, keys)
	return nil
}

func (f *fakeLimiter) Reset(_ context.Context, key domain.RateKey) error {
	*f.calls = append(*f.calls, "limiter.reset")
	if f.resetErr != nil {
		return f.resetErr
	}
	f.resets = append(f.resets, key)
	return nil
}

func (f *fakeLimiter) Purge(_ context.Context, at time.Time) error {
	*f.calls = append(*f.calls, "limiter.purge")
	f.times = append(f.times, at)
	return f.purgeErr
}

// fakeHasher の変換は、秘密の前に「hash:」を付けるだけである。
type fakeHasher struct {
	calls                          *[]string
	acquireErr, hashErr, verifyErr error
	held                           int // 得たまま、返していない枠の数
}

func (f *fakeHasher) Acquire(context.Context) (outport.HashSlot, error) {
	*f.calls = append(*f.calls, "hasher.acquire")
	if f.acquireErr != nil {
		return nil, f.acquireErr
	}
	f.held++
	return &fakeSlot{hasher: f}, nil
}

type fakeSlot struct {
	hasher   *fakeHasher
	released bool
}

func (s *fakeSlot) Hash(secret domain.Secret) (domain.SecretHash, error) {
	*s.hasher.calls = append(*s.hasher.calls, "slot.hash")
	if s.hasher.hashErr != nil {
		return domain.SecretHash{}, s.hasher.hashErr
	}
	return domain.NewSecretHash("hash:" + secret.Reveal()), nil
}

func (s *fakeSlot) Verify(secret string, hash domain.SecretHash) (bool, error) {
	*s.hasher.calls = append(*s.hasher.calls, "slot.verify")
	if s.hasher.verifyErr != nil {
		return false, s.hasher.verifyErr
	}
	return hash.String() == "hash:"+secret, nil
}

func (s *fakeSlot) Spend(string) { *s.hasher.calls = append(*s.hasher.calls, "slot.spend") }

func (s *fakeSlot) Release() {
	if !s.released {
		s.released = true
		s.hasher.held--
		*s.hasher.calls = append(*s.hasher.calls, "slot.release")
	}
}

type sentGuidance struct {
	kind       string // "registration"、"already_registered"、"secret_reset"、"contact_change" のいずれか
	to         domain.Contact
	language   domain.Language
	credential domain.Credential
	expiresAt  time.Time
}

type fakeGuidance struct {
	calls *[]string
	sent  []sentGuidance
	err   error
}

func (f *fakeGuidance) SendRegistration(_ context.Context, to domain.Contact, language domain.Language, credential domain.Credential, expiresAt time.Time) error {
	*f.calls = append(*f.calls, "guidance.registration")
	f.sent = append(f.sent, sentGuidance{kind: "registration", to: to, language: language, credential: credential, expiresAt: expiresAt})
	return f.err
}

func (f *fakeGuidance) SendAlreadyRegistered(_ context.Context, to domain.Contact, language domain.Language) error {
	*f.calls = append(*f.calls, "guidance.already_registered")
	f.sent = append(f.sent, sentGuidance{kind: "already_registered", to: to, language: language})
	return f.err
}

func (f *fakeGuidance) SendSecretReset(_ context.Context, to domain.Contact, language domain.Language, credential domain.Credential, expiresAt time.Time) error {
	*f.calls = append(*f.calls, "guidance.secret_reset")
	f.sent = append(f.sent, sentGuidance{kind: "secret_reset", to: to, language: language, credential: credential, expiresAt: expiresAt})
	return f.err
}

func (f *fakeGuidance) SendContactChange(_ context.Context, to domain.Contact, language domain.Language, credential domain.Credential, expiresAt time.Time) error {
	*f.calls = append(*f.calls, "guidance.contact_change")
	f.sent = append(f.sent, sentGuidance{kind: "contact_change", to: to, language: language, credential: credential, expiresAt: expiresAt})
	return f.err
}

type fakeRecorder struct {
	calls  *[]string
	events []outport.Event
}

func (f *fakeRecorder) Record(_ context.Context, event outport.Event) {
	*f.calls = append(*f.calls, "record")
	f.events = append(f.events, event)
}

type sendKey struct {
	sender domain.UserID
	sendID domain.SendID
}

type fakeStore struct {
	events *[]string

	saved        map[sendKey]domain.Message
	byPair       map[domain.Pair][]domain.Message
	savedDrafts  []domain.Draft
	latestPairs  []domain.Pair
	latestBefore *int64
	latestLimit  int

	findErr   error
	saveErr   error
	latestErr error
	// raceMsg を入れると、Save は、同じ送信を、既に保管していたものとして、これを返す(created は false)。
	raceMsg *domain.Message
}

func newFakeStore(events *[]string) *fakeStore {
	return &fakeStore{events: events, saved: map[sendKey]domain.Message{}, byPair: map[domain.Pair][]domain.Message{}}
}

func (f *fakeStore) FindBySend(_ context.Context, sender domain.UserID, sendID domain.SendID) (domain.Message, bool, error) {
	*f.events = append(*f.events, "find")
	if f.findErr != nil {
		return domain.Message{}, false, f.findErr
	}
	msg, ok := f.saved[sendKey{sender, sendID}]
	return msg, ok, nil
}

func (f *fakeStore) Save(_ context.Context, d domain.Draft) (domain.Message, bool, error) {
	*f.events = append(*f.events, "save")
	f.savedDrafts = append(f.savedDrafts, d)
	if f.saveErr != nil {
		return domain.Message{}, false, f.saveErr
	}
	if f.raceMsg != nil {
		return *f.raceMsg, false, nil
	}
	msg := domain.Message{
		Pair: d.Pair, Sender: d.Sender, Body: d.Body, SendID: d.SendID,
		Position: int64(len(f.byPair[d.Pair]) + 1),
		SentAt:   time.Date(2026, 12, 10, 4, 5, 6, 0, time.UTC),
	}
	f.saved[sendKey{d.Sender, d.SendID}] = msg
	f.byPair[d.Pair] = append(f.byPair[d.Pair], msg)
	return msg, true, nil
}

// Latest は、出力ポートの約束の通りに、起点より前の、最新の limit 件までを返す。
func (f *fakeStore) Latest(_ context.Context, pair domain.Pair, before *int64, limit int) ([]domain.Message, error) {
	*f.events = append(*f.events, "latest")
	f.latestPairs = append(f.latestPairs, pair)
	f.latestBefore = before
	f.latestLimit = limit
	if f.latestErr != nil {
		return nil, f.latestErr
	}
	msgs := []domain.Message{}
	for _, msg := range f.byPair[pair] {
		if before == nil || msg.Position < *before {
			msgs = append(msgs, msg)
		}
	}
	if len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	return msgs, nil
}

// fakeConversations は、出力ポートの約束の通りに、convs(並びの順に置く)から、起点の後ろを、limit 件まで返す。
type fakeConversations struct {
	calls *[]string

	convs     map[domain.UserID][]domain.Conversation
	lastAfter *domain.ConversationRank
	lastLimit int
	err       error
}

// behind は、a が、並びで、b より後ろにあるかを返す。
func behind(a, b domain.ConversationRank) bool {
	if !a.LastSentAt.Equal(b.LastSentAt) {
		return a.LastSentAt.Before(b.LastSentAt)
	}
	return a.PartnerID < b.PartnerID
}

func (f *fakeConversations) List(_ context.Context, user domain.UserID, after *domain.ConversationRank, limit int) ([]domain.Conversation, error) {
	*f.calls = append(*f.calls, "conversations.list:"+string(user))
	f.lastAfter, f.lastLimit = after, limit
	if f.err != nil {
		return nil, f.err
	}
	out := []domain.Conversation{}
	for _, c := range f.convs[user] {
		if after != nil && !behind(c.Rank(), *after) {
			continue
		}
		if len(out) == limit {
			break
		}
		out = append(out, c)
	}
	return out, nil
}

// Partners は、出力ポートの約束の通りに、convs の相手を、すべて返す。
func (f *fakeConversations) Partners(_ context.Context, user domain.UserID) ([]domain.UserID, error) {
	*f.calls = append(*f.calls, "conversations.partners:"+string(user))
	if f.err != nil {
		return nil, f.err
	}
	out := []domain.UserID{}
	for _, c := range f.convs[user] {
		out = append(out, c.Partner.ID)
	}
	return out, nil
}

type delivered struct {
	recipients []domain.UserID
	msg        domain.Message
}

type deliveredPresence struct {
	recipients []domain.UserID
	presence   domain.UserPresence
}

type deliveredProfile struct {
	recipients []domain.UserID
	user       domain.User
}

type endedCall struct {
	user    domain.UserID
	session domain.SessionMark
}

// fakeDelivery は、出力ポートの約束の通りに、利用者ごとの状態を持ち、渡された関数を当てる。
// 変化は、口へ渡さず、宛先とともに残す。
type fakeDelivery struct {
	events *[]string
	calls  *[]string

	delivered    []delivered
	presences    []deliveredPresence
	profiles     []deliveredProfile
	states       map[domain.UserID]domain.Presence
	registered   map[domain.UserID][]outport.MessageSink
	sessions     []domain.SessionMark // 登録に結び付けた、ログイン状態
	ended        []endedCall          // Invalidate に渡された、利用者と、ログイン状態
	expired      [][]domain.SessionMark
	unregistered int
}

func newFakeDelivery(events, calls *[]string) *fakeDelivery {
	return &fakeDelivery{
		events: events, calls: calls,
		states: map[domain.UserID]domain.Presence{}, registered: map[domain.UserID][]outport.MessageSink{},
	}
}

func (f *fakeDelivery) apply(user domain.UserID, step outport.PresenceStep) (domain.Presence, bool) {
	next, changed := step(f.states[user])
	f.states[user] = next
	return next, changed
}

func (f *fakeDelivery) Register(user domain.UserID, session domain.SessionMark, sink outport.MessageSink, step outport.PresenceStep) (
	func(outport.PresenceStep) (domain.Presence, bool), domain.Presence, bool) {
	*f.events = append(*f.events, "register")
	f.registered[user] = append(f.registered[user], sink)
	f.sessions = append(f.sessions, session)
	removed := false
	after, changed := f.apply(user, step)
	return func(step outport.PresenceStep) (domain.Presence, bool) {
		if removed {
			return f.states[user], false
		}
		removed = true
		f.unregistered++
		return f.apply(user, step)
	}, after, changed
}

func (f *fakeDelivery) Deliver(recipients []domain.UserID, msg domain.Message) {
	*f.events = append(*f.events, "deliver")
	f.delivered = append(f.delivered, delivered{recipients: recipients, msg: msg})
}

func (f *fakeDelivery) DeliverPresence(recipients []domain.UserID, p domain.UserPresence) {
	*f.calls = append(*f.calls, "delivery.presence")
	f.presences = append(f.presences, deliveredPresence{recipients: recipients, presence: p})
}

func (f *fakeDelivery) DeliverProfile(recipients []domain.UserID, user domain.User) {
	*f.calls = append(*f.calls, "delivery.profile")
	f.profiles = append(f.profiles, deliveredProfile{recipients: recipients, user: user})
}

func (f *fakeDelivery) Invalidate(user domain.UserID, session domain.SessionMark, step outport.PresenceStep) (domain.Presence, bool) {
	*f.calls = append(*f.calls, "delivery.invalidate")
	f.ended = append(f.ended, endedCall{user: user, session: session})
	return f.apply(user, step)
}

func (f *fakeDelivery) InvalidateExpired(sessions []domain.SessionMark) {
	*f.calls = append(*f.calls, "delivery.invalidateExpired")
	f.expired = append(f.expired, sessions)
}

func (f *fakeDelivery) AdvancePresence(step outport.PresenceStep) map[domain.UserID]domain.Presence {
	turned := map[domain.UserID]domain.Presence{}
	for user := range f.states {
		if after, changed := f.apply(user, step); changed {
			turned[user] = after
		}
	}
	return turned
}

func (f *fakeDelivery) Presences(users []domain.UserID) map[domain.UserID]domain.Presence {
	out := map[domain.UserID]domain.Presence{}
	for _, user := range users {
		out[user] = f.states[user]
	}
	return out
}

// 入力ポートの、端末へ届ける口の、偽の実装。
type fakeSink struct {
	got       []inport.MessageOutput
	presences []inport.PresenceOutput
	profiles  []inport.NumberedProfileOutput
	notices   []inport.Notice
}

func (f *fakeSink) Deliver(out inport.MessageOutput) { f.got = append(f.got, out) }
func (f *fakeSink) Notify(n inport.Notice)           { f.notices = append(f.notices, n) }
func (f *fakeSink) DeliverPresence(out inport.PresenceOutput) {
	f.presences = append(f.presences, out)
}
func (f *fakeSink) DeliverProfile(out inport.NumberedProfileOutput) {
	f.profiles = append(f.profiles, out)
}

type fixture struct {
	events []string // メッセージの保管と、配信の、呼ばれた順
	calls  []string // 本スライスで加えた出力ポートの、呼ばれた順
	clock  *clock

	users         *fakeUsers
	store         *fakeStore
	conversations *fakeConversations
	delivery      *fakeDelivery
	sessions      *fakeSessions
	accounts      *fakeAccounts
	applications  *fakeApplications
	resets        *fakeResets
	changes       *fakeContactChanges
	locks         *fakeLock
	limiter       *fakeLimiter
	hasher        *fakeHasher
	guidance      *fakeGuidance
	recorder      *fakeRecorder
}

func newFixture() *fixture {
	fx := &fixture{clock: &clock{at: t0}}
	fx.users = &fakeUsers{calls: &fx.calls}
	fx.store = newFakeStore(&fx.events)
	fx.conversations = &fakeConversations{calls: &fx.calls, convs: map[domain.UserID][]domain.Conversation{}}
	fx.delivery = newFakeDelivery(&fx.events, &fx.calls)
	fx.sessions = newFakeSessions(&fx.calls)
	fx.accounts = &fakeAccounts{calls: &fx.calls, byContact: map[domain.Contact]domain.Account{}}
	fx.applications = &fakeApplications{calls: &fx.calls, rows: map[domain.CredentialDigest]domain.Application{}}
	fx.resets = &fakeResets{calls: &fx.calls, rows: map[domain.CredentialDigest]domain.SecretReset{}}
	fx.changes = &fakeContactChanges{calls: &fx.calls, rows: map[domain.CredentialDigest]domain.ContactChange{}}
	fx.locks = &fakeLock{calls: &fx.calls}
	fx.limiter = &fakeLimiter{calls: &fx.calls, exceeded: map[domain.RateKey]bool{}}
	fx.hasher = &fakeHasher{calls: &fx.calls}
	fx.guidance = &fakeGuidance{calls: &fx.calls}
	fx.recorder = &fakeRecorder{calls: &fx.calls}
	return fx
}

func (fx *fixture) sendMessage() *SendMessage {
	return NewSendMessage(fx.sessions, fx.recorder, fx.users, fx.store, fx.delivery, fx.limiter, fx.clock.now)
}

func (fx *fixture) readHistory() *ReadHistory {
	return NewReadHistory(fx.sessions, fx.recorder, fx.users, fx.store, fx.delivery, fx.clock.now)
}

func (fx *fixture) listConversations() *ListConversations {
	return NewListConversations(fx.sessions, fx.recorder, fx.conversations, fx.delivery, fx.clock.now)
}

func (fx *fixture) subscribe() *Subscribe {
	return NewSubscribe(fx.sessions, fx.recorder, fx.delivery, fx.conversations, fx.clock.now)
}

func (fx *fixture) requestRegistration() *RequestRegistration {
	return NewRequestRegistration(fx.accounts, fx.applications, fx.limiter, fx.guidance, fx.recorder, fx.clock.now)
}

func (fx *fixture) checkRegistration() *CheckRegistration {
	return NewCheckRegistration(fx.applications, fx.clock.now)
}

func (fx *fixture) completeRegistration() *CompleteRegistration {
	return NewCompleteRegistration(fx.applications, fx.accounts, fx.limiter, fx.hasher, fx.recorder, fx.clock.now)
}

func (fx *fixture) login() *Login {
	return NewLogin(fx.accounts, fx.sessions, fx.locks, fx.limiter, fx.hasher, fx.delivery, fx.conversations, fx.recorder, fx.clock.now)
}

func (fx *fixture) logout() *Logout {
	return NewLogout(fx.sessions, fx.delivery, fx.conversations, fx.recorder, fx.clock.now)
}

func (fx *fixture) currentSession() *CurrentSession {
	return NewCurrentSession(fx.sessions, fx.clock.now)
}

func (fx *fixture) findPartner() *FindPartner {
	return NewFindPartner(fx.sessions, fx.users, fx.limiter, fx.recorder, fx.clock.now)
}

func (fx *fixture) sweep() *Sweep {
	return NewSweep(fx.sessions, fx.applications, fx.resets, fx.changes, fx.limiter, fx.delivery, fx.clock.now)
}

func (fx *fixture) requestSecretReset() *RequestSecretReset {
	return NewRequestSecretReset(fx.accounts, fx.resets, fx.locks, fx.limiter, fx.guidance, fx.recorder, fx.clock.now)
}

func (fx *fixture) checkSecretReset() *CheckSecretReset {
	return NewCheckSecretReset(fx.resets, fx.recorder, fx.clock.now)
}

func (fx *fixture) completeSecretReset() *CompleteSecretReset {
	return NewCompleteSecretReset(fx.resets, fx.accounts, fx.locks, fx.limiter, fx.hasher, fx.delivery, fx.conversations, fx.recorder, fx.clock.now)
}

func (fx *fixture) changeSecret() *ChangeSecret {
	return NewChangeSecret(fx.sessions, fx.accounts, fx.locks, fx.limiter, fx.hasher, fx.delivery, fx.conversations, fx.recorder, fx.clock.now)
}

func (fx *fixture) requestContactChange() *RequestContactChange {
	return NewRequestContactChange(fx.sessions, fx.accounts, fx.changes, fx.locks, fx.limiter, fx.hasher, fx.guidance, fx.recorder, fx.clock.now)
}

func (fx *fixture) completeContactChange() *CompleteContactChange {
	return NewCompleteContactChange(fx.sessions, fx.accounts, fx.changes, fx.locks, fx.recorder, fx.clock.now)
}

func (fx *fixture) editProfile() *EditProfile {
	return NewEditProfile(fx.sessions, fx.accounts, fx.limiter, fx.conversations, fx.delivery, fx.recorder, fx.clock.now)
}

func (fx *fixture) advancePresence() *AdvancePresence {
	return NewAdvancePresence(fx.delivery, fx.conversations, fx.recorder, fx.clock.now)
}

// addAccount は、登録を完了したアカウントを、偽の保管に加える。秘密は、secret である。
func (fx *fixture) addAccount(t *testing.T, user domain.User, contact, secret string) domain.Account {
	t.Helper()
	c, err := domain.NewContact(contact)
	if err != nil {
		t.Fatal(err)
	}
	account := domain.Account{User: user, Contact: c, SecretHash: domain.NewSecretHash("hash:" + secret)}
	fx.accounts.byContact[c] = account
	return account
}

// addApplication は、有効な申し込みを、偽の保管に加え、確認のための資格を返す。
func (fx *fixture) addApplication(t *testing.T, contact string) string {
	t.Helper()
	c, err := domain.NewContact(contact)
	if err != nil {
		t.Fatal(err)
	}
	const credential = "application-credential"
	fx.applications.rows[digestOf(credential)] = domain.Application{
		Contact: c, Digest: digestOf(credential), ExpiresAt: fx.clock.at.Add(domain.ApplicationTTL),
	}
	return credential
}

// addReset は、user の、有効な、再設定の資格を、偽の保管に加え、資格を返す。
func (fx *fixture) addReset(user domain.UserID) string {
	const credential = "reset-credential"
	fx.resets.rows[digestOf(credential)] = domain.SecretReset{
		User: user, Digest: digestOf(credential), ExpiresAt: fx.clock.at.Add(domain.ResetTTL),
	}
	return credential
}

// wantReleased は、計算の枠と、利用者の排他を、すべて返していることを確かめる。
func (fx *fixture) wantReleased(t *testing.T, name string) {
	t.Helper()
	if fx.hasher.held != 0 || fx.locks.held != 0 {
		t.Errorf("%s: 計算の枠、または、排他を、返していない: %d, %d", name, fx.hasher.held, fx.locks.held)
	}
}

// wantRecorded は、記録した出来事が、want と、同じであることを確かめる。
func (fx *fixture) wantRecorded(t *testing.T, want ...outport.Event) {
	t.Helper()
	if len(fx.recorder.events) != len(want) {
		t.Fatalf("記録した出来事の数が違う: got %+v, want %+v", fx.recorder.events, want)
	}
	for i := range want {
		got := fx.recorder.events[i]
		if got.Kind != want[i].Kind || got.Source != want[i].Source || got.User != want[i].User || got.Limit != want[i].Limit ||
			!errors.Is(got.Err, want[i].Err) {
			t.Errorf("%d件目の出来事が違う: got %+v, want %+v", i+1, got, want[i])
		}
	}
}

// wantRejected は、err が、理由 want の拒否であることを確かめる。
func wantRejected(t *testing.T, err error, want inport.Reason) {
	t.Helper()
	var rej *inport.RejectedError
	if !errors.As(err, &rej) {
		t.Fatalf("拒否ではない: %v", err)
	}
	if rej.Reason != want {
		t.Fatalf("拒否の理由が違う: got %d, want %d", rej.Reason, want)
	}
}

// wantFailure は、err が、拒否ではないエラー(処理の失敗)であることを確かめる。
func wantFailure(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("エラーが返らなかった")
	}
	var rej *inport.RejectedError
	if errors.As(err, &rej) {
		t.Fatalf("処理の失敗ではなく、拒否が返った: %v", err)
	}
}

func mustPair(t *testing.T, a, b domain.UserID) domain.Pair {
	t.Helper()
	p, err := domain.NewPair(a, b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const (
	sendID1 = "11111111-1111-4111-8111-111111111111"
	sendID2 = "22222222-2222-4222-8222-222222222222"
)
