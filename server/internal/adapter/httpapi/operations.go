package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// identityHeader は、操作の要求で、仮の身元(選んだ固定ユーザーのID)を入れるヘッダー。
//
// 仮実装(WS-T2)である。フェーズ1で、認証に置き換えるときに、変えるのは、要求から、身元を示す値を取り出す箇所
// (provisionalIdentity と、配信の接続の streamIdentity)である。
// 値が、固定ユーザーのものであるかは、ユースケースが確かめる(WS-D7)。
const identityHeader = "X-Provisional-User"

func provisionalIdentity(r *http.Request) string {
	return r.Header.Get(identityHeader)
}

// maxSendBodyBytes は、送信の要求の本体として読む、大きさの上限。
// 4,000 文字の本文は、JSON の、どの表記でも、これに収まる。
const maxSendBodyBytes = 65536

// handleListUsers は、固定ユーザーの一覧を返す。仮実装(WS-T2、WS-T3)であり、仮の身元を、求めない。
func (h *Handler) handleListUsers(w http.ResponseWriter, r *http.Request) {
	outs, err := h.cfg.ListUsers.Execute(r.Context())
	if err != nil {
		h.writeUseCaseError(w, "list_users", err)
		return
	}
	users := make([]userJSON, 0, len(outs))
	for _, out := range outs {
		users = append(users, userJSON{ID: out.ID, DisplayName: out.DisplayName})
	}
	writeJSON(w, http.StatusOK, usersResponse{Users: users})
}

// handleReadHistory は、会話を開いて、履歴を返す。会話は、経路の中の、相手のIDで指定する(WS-D8)。
func (h *Handler) handleReadHistory(w http.ResponseWriter, r *http.Request) {
	outs, err := h.cfg.ReadHistory.Execute(r.Context(), inport.ReadHistoryInput{
		Identity:  provisionalIdentity(r),
		PartnerID: r.PathValue("partner"),
	})
	if err != nil {
		h.writeUseCaseError(w, "read_history", err)
		return
	}
	messages := make([]messageJSON, 0, len(outs))
	for _, out := range outs {
		messages = append(messages, toMessageJSON(out))
	}
	writeJSON(w, http.StatusOK, historyResponse{Messages: messages})
}

// handleSendMessage は、メッセージを送る。成功の応答は、保管を終えた後の、送信の完了を表す(WS-01)。
func (h *Handler) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSendBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, codeRequestTooLarge)
			return
		}
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	// sendId と body が、文字列であることを確かめる。項目がない場合と、文字列でない場合は、要求の形が正しくない。
	// 文字列として正しくない並びは、ここでは調べない。JSON の変換が、U+FFFD に置き換え、
	// ドメインの検証が、使えない文字を含むものとして、拒否する(WS-D4)。
	var req struct {
		SendID *string `json:"sendId"`
		Body   *string `json:"body"`
	}
	if err := json.Unmarshal(raw, &req); err != nil || req.SendID == nil || req.Body == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}

	out, err := h.cfg.SendMessage.Execute(r.Context(), inport.SendMessageInput{
		Identity:  provisionalIdentity(r),
		PartnerID: r.PathValue("partner"),
		SendID:    *req.SendID,
		Body:      *req.Body,
	})
	if err != nil {
		h.writeUseCaseError(w, "send_message", err)
		return
	}
	writeJSON(w, http.StatusOK, sentResponse{Message: toMessageJSON(out)})
}
