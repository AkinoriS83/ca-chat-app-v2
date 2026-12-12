package domain

import "errors"

// ErrSendIDInvalid は、送信の識別子の形式が、正しくない(WS-D2)。
var ErrSendIDInvalid = errors.New("domain: 送信の識別子の形式が、正しくない")

// SendID は、送信の識別子。端末が、送信の操作ごとに決める(WS-D2)。
type SendID struct {
	value string
}

// sendIDLength は、送信の識別子の長さ(UUID の文字列の形)。
const sendIDLength = 36

// NewSendID は、形式を検証する。
//
// 形式は、UUID の文字列の形(16進の小文字と、ハイフンからなる、36文字)である。
// 版と、変種の桁は、確かめない。大文字は、受け付けない。同じ送信が、表記の違いで、別の送信にならないようにするためである。
func NewSendID(raw string) (SendID, error) {
	if len(raw) != sendIDLength {
		return SendID{}, ErrSendIDInvalid
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return SendID{}, ErrSendIDInvalid
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return SendID{}, ErrSendIDInvalid
			}
		}
	}
	return SendID{value: raw}, nil
}

// RestoreSendID は、保管した値から、送信の識別子を再現する。検証を、やり直さない。
//
// 保管からの再現に限って使う。規則を改めた後も、保管済みのメッセージを、読めるようにするためである。
func RestoreSendID(stored string) SendID { return SendID{value: stored} }

// String は、送信の識別子を、文字列で返す。
func (s SendID) String() string { return s.value }
