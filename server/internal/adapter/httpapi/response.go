package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// 拒否と、処理の失敗の応答の、符号。応答の本体は、この符号だけである(WS-26)。
const (
	codeInvalidRequest  = "invalid_request"
	codeIdentityInvalid = "identity_invalid"
	codeForbidden       = "forbidden"
	codePartnerNotFound = "partner_not_found"
	codeNotFound        = "not_found"
	codeRequestTooLarge = "request_too_large"
	codePartnerIsSelf   = "partner_is_self"
	codeBodyInvalidChar = "body_invalid_char"
	codeBodyEmpty       = "body_empty"
	codeBodyTooLong     = "body_too_long"
	codeInternal        = "internal"
)

// rejection は、拒否の理由を、状態コードと、符号に対応させる。対応は、この関数だけに置く。
// 送信と、履歴の取得は、同じ理由を、同じ応答で返す(WS-17)。
func rejection(reason inport.Reason) (status int, code string) {
	switch reason {
	case inport.ReasonIdentity:
		return http.StatusUnauthorized, codeIdentityInvalid
	case inport.ReasonSendID:
		return http.StatusBadRequest, codeInvalidRequest
	case inport.ReasonPartnerIsSelf:
		return http.StatusUnprocessableEntity, codePartnerIsSelf
	case inport.ReasonPartnerNotFound:
		return http.StatusNotFound, codePartnerNotFound
	case inport.ReasonBodyInvalidChar:
		return http.StatusUnprocessableEntity, codeBodyInvalidChar
	case inport.ReasonBodyEmpty:
		return http.StatusUnprocessableEntity, codeBodyEmpty
	case inport.ReasonBodyTooLong:
		return http.StatusUnprocessableEntity, codeBodyTooLong
	default:
		// 知らない理由は、内容を示さずに、処理の失敗として返す。
		return http.StatusInternalServerError, codeInternal
	}
}

// 端末へ渡す、データの形。

type userJSON struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

type messageJSON struct {
	PartnerID string `json:"partnerId"`
	Position  int64  `json:"position"`
	SenderID  string `json:"senderId"`
	Body      string `json:"body"`
	SentAt    string `json:"sentAt"`
	SendID    string `json:"sendId,omitempty"`
}

type usersResponse struct {
	Users []userJSON `json:"users"`
}

type historyResponse struct {
	Messages []messageJSON `json:"messages"`
}

type sentResponse struct {
	Message messageJSON `json:"message"`
}

type streamFrame struct {
	Type    string      `json:"type"`
	Message messageJSON `json:"message"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// sentAtLayout は、協定世界時の、RFC 3339 の形(ミリ秒まで)。
const sentAtLayout = "2006-01-02T15:04:05.000Z"

// toMessageJSON は、メッセージを、通信の形に直す。履歴、送信の完了、配信で、同じ形を使う。
func toMessageJSON(out inport.MessageOutput) messageJSON {
	return messageJSON{
		PartnerID: out.PartnerID,
		Position:  out.Position,
		SenderID:  out.SenderID,
		Body:      out.Body,
		SentAt:    out.SentAt.UTC().Format(sentAtLayout),
		SendID:    out.SendID,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// 書き込みの失敗(端末が、接続を切った)は、端末に知らせる手段がないため、扱わない。
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorResponse{Error: code})
}

// writeUseCaseError は、ユースケースが返したエラーを、応答に直す。
//
// 拒否は、理由に応じた応答にする。そのほかは、すべて、処理の失敗であり、エラーの文面を、ログにだけ書く。
// 応答の本体には、符号のほかを、含めない(WS-26)。
func (h *Handler) writeUseCaseError(w http.ResponseWriter, route string, err error) {
	var rej *inport.RejectedError
	if errors.As(err, &rej) {
		status, code := rejection(rej.Reason)
		writeError(w, status, code)
		return
	}
	h.cfg.Logger.Error("処理に失敗した", "route", route, "error", err.Error())
	writeError(w, http.StatusInternalServerError, codeInternal)
}
