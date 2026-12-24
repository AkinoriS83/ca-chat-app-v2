package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// 拒否と、処理の失敗の応答の、符号。応答の本体は、この符号だけである(WS-26)。
const (
	codeInvalidRequest       = "invalid_request"
	codeSessionInvalid       = "session_invalid"
	codeLoginFailed          = "login_failed"
	codeForbidden            = "forbidden"
	codePartnerNotFound      = "partner_not_found"
	codeNotFound             = "not_found"
	codeHandleTaken          = "handle_taken"
	codeRequestTooLarge      = "request_too_large"
	codePartnerIsSelf        = "partner_is_self"
	codeBodyInvalidChar      = "body_invalid_char"
	codeBodyEmpty            = "body_empty"
	codeBodyTooLong          = "body_too_long"
	codeContactInvalid       = "contact_invalid"
	codeRegistrationInvalid  = "registration_invalid"
	codeInputInvalid         = "input_invalid"
	codeResetInvalid         = "reset_invalid"
	codeSecretMismatch       = "secret_mismatch"
	codeContactUnchanged     = "contact_unchanged"
	codeContactChangeInvalid = "contact_change_invalid"
	codeRateLimited          = "rate_limited"
	codeInternal             = "internal"
)

// rejection は、拒否の理由を、状態コードと、符号に対応させる。対応は、この関数だけに置く。
// 送信と、履歴の取得は、同じ理由を、同じ応答で返す(WS-17)。
func rejection(reason inport.Reason) (status int, code string) {
	switch reason {
	case inport.ReasonSessionInvalid:
		return http.StatusUnauthorized, codeSessionInvalid
	case inport.ReasonLoginFailed:
		return http.StatusUnauthorized, codeLoginFailed
	case inport.ReasonHandleTaken:
		return http.StatusConflict, codeHandleTaken
	case inport.ReasonContactInvalid:
		return http.StatusUnprocessableEntity, codeContactInvalid
	case inport.ReasonRegistrationInvalid:
		return http.StatusUnprocessableEntity, codeRegistrationInvalid
	case inport.ReasonInputInvalid:
		return http.StatusUnprocessableEntity, codeInputInvalid
	case inport.ReasonResetInvalid:
		return http.StatusUnprocessableEntity, codeResetInvalid
	case inport.ReasonSecretMismatch:
		// 401 は、ログイン状態がない場合の応答であり、分ける。
		return http.StatusUnprocessableEntity, codeSecretMismatch
	case inport.ReasonContactUnchanged:
		return http.StatusUnprocessableEntity, codeContactUnchanged
	case inport.ReasonContactChangeInvalid:
		return http.StatusUnprocessableEntity, codeContactChangeInvalid
	case inport.ReasonRateLimited:
		return http.StatusTooManyRequests, codeRateLimited
	case inport.ReasonSendID, inport.ReasonCursorInvalid:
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

// profileJSON は、プロフィール。連絡先を、含めない(RL-28)。id は、相手を指定する値でもある。
type profileJSON struct {
	ID          string `json:"id"`
	Handle      string `json:"handle"`
	DisplayName string `json:"displayName"`
}

// numberedProfileJSON は、番号を添えたプロフィール。seq は、プロフィールが保存されるたびに増える番号である。
// 本人と、会話が成立している相手にだけ、渡す(PF-15)。相手の特定の応答には、使わない。
type numberedProfileJSON struct {
	profileJSON
	Seq int64 `json:"seq"`
}

// sessionJSON は、ログイン状態。資格を、含めない。資格は、Cookie としてだけ、受け渡す。
type sessionJSON struct {
	Mark string              `json:"mark"`
	Me   numberedProfileJSON `json:"me"`
}

// sessionResponse は、ログインと、現在のログイン状態の応答。ログイン状態がない場合は、session が null になる。
type sessionResponse struct {
	Session *sessionJSON `json:"session"`
}

// profileResponse は、プロフィールの編集の応答。その時点の、本人のプロフィールである。
type profileResponse struct {
	Profile numberedProfileJSON `json:"profile"`
}

type partnerResponse struct {
	Partner profileJSON `json:"partner"`
}

// emptyResponse は、登録と再設定の、申し込み、資格の確認、完了と、秘密の変更、連絡先の変更の求めと完了、ログアウトの、成功の応答({})。
type emptyResponse struct{}

type messageJSON struct {
	PartnerID string `json:"partnerId"`
	Position  int64  `json:"position"`
	SenderID  string `json:"senderId"`
	Body      string `json:"body"`
	SentAt    string `json:"sentAt"`
	SendID    string `json:"sendId,omitempty"`
}

// historyResponse は、履歴の応答。next は、より古いメッセージを求める起点であり、なければ、null とする(項目を省かない)。
// presence は、相手のプレゼンス、partner は、相手のプロフィールであり、添えない場合は、どちらも、null とする(項目を省かない)。
type historyResponse struct {
	Messages []messageJSON        `json:"messages"`
	Next     *string              `json:"next"`
	Presence *presenceJSON        `json:"presence"`
	Partner  *numberedProfileJSON `json:"partner"`
}

// conversationJSON は、一覧の1つの会話。本文を、含めない(CL-21)。lastSentAt は、sentAt と同じ形である。
type conversationJSON struct {
	Partner      numberedProfileJSON `json:"partner"`
	LastPosition int64               `json:"lastPosition"`
	LastSentAt   string              `json:"lastSentAt"`
	Presence     presenceJSON        `json:"presence"`
}

// conversationListResponse は、一覧の応答。next は、続きを求める起点であり、なければ、null とする(項目を省かない)。
// me は、操作している利用者のプロフィールである。
type conversationListResponse struct {
	Conversations []conversationJSON  `json:"conversations"`
	Next          *string             `json:"next"`
	Me            numberedProfileJSON `json:"me"`
}

type sentResponse struct {
	Message messageJSON `json:"message"`
}

type streamFrame struct {
	Type    string      `json:"type"`
	Message messageJSON `json:"message"`
}

// presenceJSON は、ある利用者のプレゼンス。seq は、状態が変わるたびに増える番号である。
type presenceJSON struct {
	UserID string `json:"userId"`
	Online bool   `json:"online"`
	Seq    uint64 `json:"seq"`
}

type presenceFrame struct {
	Type     string       `json:"type"`
	Presence presenceJSON `json:"presence"`
}

type profileFrame struct {
	Type    string              `json:"type"`
	Profile numberedProfileJSON `json:"profile"`
}

// noticeFrame は、配信の、種類だけを持つもの(知らせと、合図)。
type noticeFrame struct {
	Type string `json:"type"`
}

// errorResponse は、拒否と、処理の失敗の応答。fields は、入力の検証の拒否の場合にだけ入り、正しくない項目の名前だけを含む。
type errorResponse struct {
	Error  string   `json:"error"`
	Fields []string `json:"fields,omitempty"`
}

func toProfileJSON(out inport.ProfileOutput) profileJSON {
	return profileJSON{ID: out.ID, Handle: out.Handle, DisplayName: out.DisplayName}
}

func toNumberedProfileJSON(out inport.NumberedProfileOutput) numberedProfileJSON {
	return numberedProfileJSON{profileJSON: toProfileJSON(out.Profile), Seq: out.Seq}
}

func toSessionJSON(out inport.SessionOutput) *sessionJSON {
	return &sessionJSON{Mark: out.SessionMark, Me: toNumberedProfileJSON(out.Me)}
}

// fieldName は、正しくない項目を、応答に書く名前に直す。知らない項目は、空を返す。
func fieldName(f inport.Field) string {
	switch f {
	case inport.FieldHandle:
		return "handle"
	case inport.FieldDisplayName:
		return "displayName"
	case inport.FieldSecret:
		return "secret"
	default:
		return ""
	}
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

func toPresenceJSON(out inport.PresenceOutput) presenceJSON {
	return presenceJSON{UserID: out.UserID, Online: out.Online, Seq: out.Seq}
}

func toConversationJSON(out inport.ConversationOutput) conversationJSON {
	return conversationJSON{
		Partner:      toNumberedProfileJSON(out.Partner),
		LastPosition: out.LastPosition,
		LastSentAt:   out.LastSentAt.UTC().Format(sentAtLayout),
		Presence:     toPresenceJSON(out.Presence),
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
// 拒否は、理由に応じた応答にする。そのほかは、すべて、処理の失敗であり、エラーの文面を、送信元とともに、ログにだけ書く。
// 応答の本体には、符号(と、正しくない項目の名前)のほかを、含めない(WS-26)。
// ログイン状態が無効な操作の拒否では、Cookie を破棄させない。ブラウザの資格は、後の利用者のものでありうるためである(RL-38)。
func (h *Handler) writeUseCaseError(w http.ResponseWriter, r *http.Request, route string, err error) {
	var rej *inport.RejectedError
	if errors.As(err, &rej) {
		status, code := rejection(rej.Reason)
		resp := errorResponse{Error: code}
		if rej.Reason == inport.ReasonInputInvalid {
			for _, f := range rej.Fields {
				if name := fieldName(f); name != "" {
					resp.Fields = append(resp.Fields, name)
				}
			}
		}
		writeJSON(w, status, resp)
		return
	}
	h.cfg.Logger.Error("処理に失敗した", "route", route, "source", source(r), "error", err.Error())
	writeError(w, http.StatusInternalServerError, codeInternal)
}
