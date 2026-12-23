package domain

import (
	"maps"
	"time"
)

// PresenceGrace は、最後の接続を失ってから、オフラインとするまでの時間(PS-D2)。
const PresenceGrace = 30 * time.Second

// Presence は、ある利用者が、オンラインかどうかの状態(ADR-0024「保持するもの」)。
//
// 何もない値は、オフラインで、番号が 0 の状態である。値として扱い、変わり方は、受け取った値を、書き換えない。
// 同じ状態に、同じ変わり方を当てれば、同じ結果になる。
// 最後にオンラインであった時点は、持たない(PS-16)。
type Presence struct {
	online bool
	// graceUntil は、猶予の終わる時点。猶予の間でなければ、何もない値である。
	graceUntil time.Time
	// seq は、オンラインとオフラインが入れ替わるたびに、1つ増える番号。1つの番号は、1つの状態だけを指す。
	seq uint64
	// joined は、数えている登録。無効にする出来事が、ログイン状態を単位とするため、見分ける値ごとに持つ。
	// 状態の値の間で、共有することがあるため、書き換えずに、写しを作って替える。
	joined map[SessionMark]joinedSession
}

// joinedSession は、1つのログイン状態の、登録の数と、有効期限。
type joinedSession struct {
	count     int
	expiresAt time.Time
}

// Online は、オンラインかどうかを返す。時刻で、判定しない。
func (p Presence) Online() bool { return p.online }

// Seq は、番号を返す。
func (p Presence) Seq() uint64 { return p.seq }

// 変わり方(ADR-0024「出来事と、状態」)。
//
// どれも、先に、at までの時間の経過(Elapsed)を当て、次の状態と、番号が進んだかを返す。
// 猶予が終わった直後の登録では、1度に、オフライン、オンラインの順に変わり、番号が、2つ進む。
// 途中の状態は、返さない。見る側が示す状態は、最後の状態と一致すれば足りるためである(PS-D4)。

// Joined は、登録を1つ加える。オフラインであれば、オンラインにし、猶予の間であれば、猶予をやめる。
// at の時点で、有効期限を過ぎている登録は、数えない(R-1)。
func (p Presence) Joined(session SessionMark, expiresAt, at time.Time) (Presence, bool) {
	next, _ := p.Elapsed(at)
	if at.Before(expiresAt) {
		next.joined = cloneJoined(next.joined)
		next.joined[session] = joinedSession{count: next.joined[session].count + 1, expiresAt: expiresAt}
		next.graceUntil = time.Time{}
		next = next.turned(true)
	}
	return next, next.seq != p.seq
}

// Left は、そのログイン状態の登録を、1つ除く。オンラインの利用者に、登録が、ほかになければ、猶予を始める。
// 状態にない登録(有効期限の到来で、既に除いたものなど)では、時間の経過のほかに、何も変えない。
func (p Presence) Left(session SessionMark, at time.Time) (Presence, bool) {
	next, _ := p.Elapsed(at)
	if entry, ok := next.joined[session]; ok {
		next.joined = cloneJoined(next.joined)
		if entry.count > 1 {
			entry.count--
			next.joined[session] = entry
		} else {
			delete(next.joined, session)
		}
		if len(next.joined) == 0 {
			next.graceUntil = at.Add(PresenceGrace)
		}
	}
	return next, next.seq != p.seq
}

// SessionEnded は、そのログイン状態の登録を、すべて除く。登録が、ほかになければ、猶予を置かずに、オフラインにする。
// 進んでいた猶予も、やめる。そのログイン状態の登録が、なかった場合も、同じである(PS-D3)。
func (p Presence) SessionEnded(session SessionMark, at time.Time) (Presence, bool) {
	next, _ := p.Elapsed(at)
	if _, ok := next.joined[session]; ok {
		next.joined = cloneJoined(next.joined)
		delete(next.joined, session)
	}
	if len(next.joined) == 0 {
		next = next.turned(false)
	}
	return next, next.seq != p.seq
}

// Elapsed は、at までの時間の経過を当てる。猶予が終わった利用者と、登録が、有効期限の到来で、なくなった利用者を、
// オフラインにする。猶予は、終わる時点ちょうどで、有効期限は、その時刻ちょうどで、過ぎたものとする。
//
// 有効期限を過ぎた登録は、ここで除く。有効期限は、時刻だけで決まるためである。
// 配信の宛先としての登録を、定期的な処理が解除するのは、最大で1分遅れる。その間は、宛先の登録と、状態の中の登録が、合わない。
// サーバーの時計が戻った場合に、宛先の登録だけが解除されると、状態の中の登録は、時計が、有効期限を過ぎ直すまで残る。
func (p Presence) Elapsed(at time.Time) (Presence, bool) {
	next := p
	for session, entry := range p.joined {
		if at.Before(entry.expiresAt) {
			continue
		}
		if len(next.joined) == len(p.joined) { // まだ、写しを作っていない
			next.joined = cloneJoined(p.joined)
		}
		delete(next.joined, session)
	}
	// 猶予の間の利用者は、登録を持たない。猶予の終わりまで、オンラインのままとする。
	inGrace := !next.graceUntil.IsZero() && at.Before(next.graceUntil)
	if len(next.joined) == 0 && !inGrace {
		next = next.turned(false)
	}
	return next, next.seq != p.seq
}

// turned は、オンラインかどうかを、online にした状態を返す。入れ替わる場合だけ、番号を増やす。
// オフラインにする場合は、猶予も消す。
func (p Presence) turned(online bool) Presence {
	if p.online != online {
		p.online = online
		p.seq++
	}
	if !online {
		p.graceUntil = time.Time{}
	}
	return p
}

// cloneJoined は、登録の写しを返す。登録がない場合も、書き込める値を返す。
func cloneJoined(joined map[SessionMark]joinedSession) map[SessionMark]joinedSession {
	if joined == nil {
		return map[SessionMark]joinedSession{}
	}
	return maps.Clone(joined)
}

// UserPresence は、見る側へ届ける、ある利用者のプレゼンス。登録と、有効期限を、含まない。
type UserPresence struct {
	User   UserID
	Online bool
	Seq    uint64
}
