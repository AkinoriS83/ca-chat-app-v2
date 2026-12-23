package domain

import (
	"reflect"
	"testing"
	"time"
)

var (
	presenceStart = time.Date(2026, 12, 22, 4, 5, 6, 0, time.UTC)
	// farExpiry は、テストの間に、届かない有効期限。
	farExpiry = presenceStart.Add(SessionTTL)
)

// presenceSteps は、状態に、変わり方を続けて当て、そのたびに、結果を確かめる。
type presenceSteps struct {
	t     *testing.T
	state Presence
}

// want は、変わり方の結果を、次の状態とし、変化の有無、オンラインかどうか、番号を確かめる。
func (s *presenceSteps) want(what string, next Presence, changed, wantChanged, wantOnline bool, wantSeq uint64) {
	s.t.Helper()
	s.state = next
	if changed != wantChanged || next.Online() != wantOnline || next.Seq() != wantSeq {
		s.t.Errorf("%s: 変化 %v、オンライン %v、番号 %d(期待: %v、%v、%d)",
			what, changed, next.Online(), next.Seq(), wantChanged, wantOnline, wantSeq)
	}
}

func (s *presenceSteps) joined(session SessionMark, expiresAt, at time.Time, changed, online bool, seq uint64) {
	s.t.Helper()
	next, got := s.state.Joined(session, expiresAt, at)
	s.want("登録", next, got, changed, online, seq)
}

func (s *presenceSteps) left(session SessionMark, at time.Time, changed, online bool, seq uint64) {
	s.t.Helper()
	next, got := s.state.Left(session, at)
	s.want("解除", next, got, changed, online, seq)
}

func (s *presenceSteps) ended(session SessionMark, at time.Time, changed, online bool, seq uint64) {
	s.t.Helper()
	next, got := s.state.SessionEnded(session, at)
	s.want("ログイン状態の無効", next, got, changed, online, seq)
}

func (s *presenceSteps) elapsed(at time.Time, changed, online bool, seq uint64) {
	s.t.Helper()
	next, got := s.state.Elapsed(at)
	s.want("時間の経過", next, got, changed, online, seq)
}

// after は、始まりの時点から、d が経った時点を返す。
func after(d time.Duration) time.Time { return presenceStart.Add(d) }

// PS-01、PS-06: 何もない値は、オフラインである。登録で、オンラインになる。
func TestPresence_JoinedTurnsOnline(t *testing.T) {
	s := &presenceSteps{t: t}
	if s.state.Online() || s.state.Seq() != 0 {
		t.Errorf("何もない値が、オフラインの、番号 0 でない: %+v", s.state)
	}
	s.elapsed(presenceStart, false, false, 0)
	s.joined("a", farExpiry, presenceStart, true, true, 1)
	s.elapsed(after(time.Hour), false, true, 1)
}

// PS-02: 最後の登録を失うと、30秒の直前までは、オンラインのままであり、30秒ちょうどで、オフラインになる。
func TestPresence_GraceBoundary(t *testing.T) {
	s := &presenceSteps{t: t}
	s.joined("a", farExpiry, presenceStart, true, true, 1)
	s.left("a", after(time.Minute), false, true, 1)
	s.elapsed(after(time.Minute+30*time.Second-time.Nanosecond), false, true, 1)
	s.elapsed(after(time.Minute+30*time.Second), true, false, 2)
	s.elapsed(after(time.Hour), false, false, 2)
	// オフラインになった後の登録は、番号を進める。
	s.joined("a", farExpiry, after(time.Hour), true, true, 3)
}

// PS-02: 猶予の間の登録は、猶予をやめ、変化としない。次に失ったときは、猶予を、始めから数える。
func TestPresence_JoinedDuringGrace(t *testing.T) {
	s := &presenceSteps{t: t}
	s.joined("a", farExpiry, presenceStart, true, true, 1)
	s.left("a", after(0), false, true, 1)
	s.joined("a", farExpiry, after(29*time.Second), false, true, 1)
	s.elapsed(after(time.Minute), false, true, 1)
	s.left("a", after(time.Minute), false, true, 1)
	s.elapsed(after(89*time.Second), false, true, 1)
	s.elapsed(after(90*time.Second), true, false, 2)
}

// 猶予が終わった後、時間の経過が当たる前の登録は、オフライン、オンラインの順に変わり、番号が、2つ進む。
func TestPresence_JoinedAfterGraceEnded(t *testing.T) {
	s := &presenceSteps{t: t}
	s.joined("a", farExpiry, presenceStart, true, true, 1)
	s.left("a", presenceStart, false, true, 1)
	s.joined("a", farExpiry, after(30*time.Second), true, true, 3)
	s.elapsed(after(time.Hour), false, true, 3)
}

// PS-04: 登録が2つあるとき、一方を失っても、変わらず、猶予も始まらない。
func TestPresence_OneOfTwoIsLost(t *testing.T) {
	for name, second := range map[string]SessionMark{"同じログイン状態": "a", "別のログイン状態": "b"} {
		t.Run(name, func(t *testing.T) {
			s := &presenceSteps{t: t}
			s.joined("a", farExpiry, presenceStart, true, true, 1)
			s.joined(second, farExpiry, presenceStart, false, true, 1)
			s.left("a", presenceStart, false, true, 1)
			s.elapsed(after(time.Hour), false, true, 1)
			// 残りの1つを失うと、猶予が始まる。
			s.left(second, after(time.Hour), false, true, 1)
			s.elapsed(after(time.Hour+30*time.Second), true, false, 2)
		})
	}

	t.Run("一方のログイン状態が、無効になる", func(t *testing.T) {
		s := &presenceSteps{t: t}
		s.joined("a", farExpiry, presenceStart, true, true, 1)
		s.joined("b", farExpiry, presenceStart, false, true, 1)
		s.ended("a", presenceStart, false, true, 1)
		s.elapsed(after(time.Hour), false, true, 1)
	})
}

// PS-05: ログイン状態が無効になると、猶予を置かない。
func TestPresence_SessionEnded(t *testing.T) {
	t.Run("同じログイン状態の、2つの登録を、すべて除く", func(t *testing.T) {
		s := &presenceSteps{t: t}
		s.joined("a", farExpiry, presenceStart, true, true, 1)
		s.joined("a", farExpiry, presenceStart, false, true, 1)
		s.ended("a", presenceStart, true, false, 2)
		// 後から届く、除いた登録の解除は、何も変えない。
		s.left("a", presenceStart, false, false, 2)
		s.elapsed(after(time.Hour), false, false, 2)
	})
	t.Run("猶予の間は、猶予をやめる", func(t *testing.T) {
		s := &presenceSteps{t: t}
		s.joined("a", farExpiry, presenceStart, true, true, 1)
		s.left("a", presenceStart, false, true, 1)
		s.ended("a", after(time.Second), true, false, 2)
		s.elapsed(after(time.Hour), false, false, 2)
	})
	t.Run("別の端末の猶予も、やめる", func(t *testing.T) {
		// b は、登録を持たないログイン状態である。
		s := &presenceSteps{t: t}
		s.joined("a", farExpiry, presenceStart, true, true, 1)
		s.left("a", presenceStart, false, true, 1)
		s.ended("b", after(time.Second), true, false, 2)
	})
	t.Run("オフラインの利用者は、変わらない", func(t *testing.T) {
		s := &presenceSteps{t: t}
		s.ended("a", presenceStart, false, false, 0)
	})
}

// PS-05、R-1: 有効期限の時刻ちょうどから、登録を数えない。猶予は、置かない。
func TestPresence_Expiry(t *testing.T) {
	expiry := after(time.Hour)

	t.Run("ただ1つの登録", func(t *testing.T) {
		s := &presenceSteps{t: t}
		s.joined("a", expiry, presenceStart, true, true, 1)
		s.elapsed(expiry.Add(-time.Nanosecond), false, true, 1)
		s.elapsed(expiry, true, false, 2)
		// 後から届く、除いた登録の解除は、何も変えない。
		s.left("a", expiry.Add(time.Second), false, false, 2)
	})
	t.Run("有効な登録が、ほかにある", func(t *testing.T) {
		s := &presenceSteps{t: t}
		s.joined("a", expiry, presenceStart, true, true, 1)
		s.joined("b", farExpiry, presenceStart, false, true, 1)
		s.elapsed(expiry, false, true, 1)
		// 期限を過ぎた登録は、もう数えていない。残りの1つを失うと、猶予が始まる。
		s.left("b", expiry, false, true, 1)
		s.elapsed(expiry.Add(30*time.Second), true, false, 2)
	})
	t.Run("解除より先に、有効期限に達していた", func(t *testing.T) {
		s := &presenceSteps{t: t}
		s.joined("a", expiry, presenceStart, true, true, 1)
		s.left("a", expiry, true, false, 2)
	})
	t.Run("猶予の間に、登録のないログイン状態が、有効期限に達する", func(t *testing.T) {
		// PS-D3: 猶予の終わりまで、変わらない。
		s := &presenceSteps{t: t}
		s.joined("a", expiry, presenceStart, true, true, 1)
		s.left("a", expiry.Add(-10*time.Second), false, true, 1)
		s.elapsed(expiry, false, true, 1)
		s.elapsed(expiry.Add(20*time.Second-time.Nanosecond), false, true, 1)
		s.elapsed(expiry.Add(20*time.Second), true, false, 2)
	})
	t.Run("有効期限を過ぎた登録は、加えない", func(t *testing.T) {
		s := &presenceSteps{t: t}
		s.joined("a", expiry, expiry, false, false, 0)
	})
}

// 状態にない登録の解除は、進んでいる猶予を、延ばさない。
func TestPresence_LeftUnknownKeepsGrace(t *testing.T) {
	s := &presenceSteps{t: t}
	s.joined("a", farExpiry, presenceStart, true, true, 1)
	s.left("a", presenceStart, false, true, 1)
	s.left("a", after(20*time.Second), false, true, 1)
	s.elapsed(after(30*time.Second), true, false, 2)
}

// 変わり方は、受け取った状態を書き換えず、同じ状態に、同じ結果を返す(ADR-0024「渡す関数の約束」)。
func TestPresence_StepsDoNotModifyReceiver(t *testing.T) {
	build := func() Presence {
		p, _ := Presence{}.Joined("a", after(time.Hour), presenceStart)
		p, _ = p.Joined("a", after(time.Hour), presenceStart)
		p, _ = p.Joined("b", farExpiry, presenceStart)
		return p
	}
	steps := map[string]func(Presence) (Presence, bool){
		"登録":         func(p Presence) (Presence, bool) { return p.Joined("a", after(time.Hour), presenceStart) },
		"解除(数を減らす)":  func(p Presence) (Presence, bool) { return p.Left("a", presenceStart) },
		"解除(なくなる)":   func(p Presence) (Presence, bool) { return p.Left("b", presenceStart) },
		"ログイン状態の無効":  func(p Presence) (Presence, bool) { return p.SessionEnded("a", presenceStart) },
		"有効期限の到来":    func(p Presence) (Presence, bool) { return p.Elapsed(after(time.Hour)) },
		"すべての有効期限の後": func(p Presence) (Presence, bool) { return p.Elapsed(farExpiry) },
	}
	for name, step := range steps {
		t.Run(name, func(t *testing.T) {
			p := build()
			first, firstChanged := step(p)
			if !reflect.DeepEqual(p, build()) {
				t.Errorf("受け取った状態が、書き換わった: %+v", p)
			}
			second, secondChanged := step(p)
			if !reflect.DeepEqual(first, second) || firstChanged != secondChanged {
				t.Errorf("同じ状態に、違う結果を返した: %+v、%+v", first, second)
			}
		})
	}
}
