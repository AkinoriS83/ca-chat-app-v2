package domain

import "errors"

// ErrSelfPair は、自分自身を、1on1会話の相手にしようとした(WS-07)。
var ErrSelfPair = errors.New("domain: 自分自身は、会話の相手にできない")

// Pair は、1on1会話の2人。順序を持たない。
//
// 同じ2人からは、どちらを先に渡しても、同じ値になる(WS-06、WS-D8)。
// 値を比べられる(==)ため、同じ2人の間の会話を、1つに決める手掛かりになる。
type Pair struct {
	low, high UserID
}

// NewPair は、2人を、決まった順に並べ直して保持する。
func NewPair(a, b UserID) (Pair, error) {
	if a == b {
		return Pair{}, ErrSelfPair
	}
	if a > b {
		a, b = b, a
	}
	return Pair{low: a, high: b}, nil
}

// RestorePair は、保管した値から、2人を再現する。判定と、並べ直しを、やり直さない。
// low と high には、Low と High が返した値を、その順で渡す。保管からの再現に限って使う。
func RestorePair(low, high UserID) Pair { return Pair{low: low, high: high} }

// Low は、並べ直した順で、先の利用者を返す。
func (p Pair) Low() UserID { return p.low }

// High は、並べ直した順で、後の利用者を返す。
func (p Pair) High() UserID { return p.high }

// Other は、u でない方の利用者を返す。u が、2人のどちらでもない場合は、ok が false になる。
func (p Pair) Other(u UserID) (other UserID, ok bool) {
	switch u {
	case p.low:
		return p.high, true
	case p.high:
		return p.low, true
	default:
		return "", false
	}
}
