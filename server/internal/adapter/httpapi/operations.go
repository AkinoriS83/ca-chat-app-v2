package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// 呼び出した側の取り出し。ハンドラーは、値を取り出して、そのまま、入力に入れる。判定は、行わない(ADR-0013「判定を置く層」)。
const (
	// sessionCookieName は、ログイン状態を示す資格を入れる、Cookie の名前。
	sessionCookieName = "chat_session"
	// sessionMarkHeader は、操作の要求で、ログイン状態を見分ける値を入れるヘッダー。
	sessionMarkHeader = "X-Session-Mark"
)

// source は、送信元を返す。接続の相手のアドレスから、ポートの番号を除いたものである。
// 要求のヘッダーが伝える、中継の前のアドレス(X-Forwarded-For など)は、使わない(ADR-0015「送信元」)。
func source(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// credential は、Cookie の資格を返す。なければ、空を返す。
func credential(r *http.Request) string {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// caller は、操作の要求から、呼び出した側を取り出す。
func caller(r *http.Request) inport.Caller {
	return inport.Caller{Source: source(r), Credential: credential(r), SessionMark: r.Header.Get(sessionMarkHeader)}
}

// 要求の本体として読む、大きさの上限。
const (
	// maxSendBodyBytes は、送信の要求の上限。4,000 文字の本文は、JSON の、どの表記でも、これに収まる。
	maxSendBodyBytes = 65536
	// maxFormBodyBytes は、登録、秘密の再設定と変更、連絡先の変更、プロフィールの編集、ログイン、相手の特定の要求の上限。
	// 最も大きい、登録の完了の入力が、JSON の、どの表記でも収まる値である。
	maxFormBodyBytes = 8192
)

// readJSON は、要求の本体を、limit バイトまで読んで、v に入れる。読めなかった場合は、応答を書いて、false を返す。
//
// 文字列として正しくない並びは、ここでは調べない。JSON の変換が、U+FFFD に置き換え、
// ドメインの検証が、使えない文字を含むものとして、拒否する(WS-D4)。
func readJSON(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, codeRequestTooLarge)
			return false
		}
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return false
	}
	if err := json.Unmarshal(raw, v); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return false
	}
	return true
}

// handleRequestRegistration は、登録の申し込みを受け付ける。
// 成功の応答は、連絡先が登録済みかどうかと、案内の送信の成否に依らず、同じである(RL-03、RL-11)。
//
// 表示言語(language)は、型を定めずに受け取り、どの値でも拒否しない(ADR-0018)。文字列であれば、そのまま渡し、
// ない場合と、文字列でない場合は、空の文字列を渡す。対応する言語かどうかは、判定しない。
func (h *Handler) handleRequestRegistration(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Contact  *string `json:"contact"`
		Language any     `json:"language"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.Contact == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	language, _ := req.Language.(string)
	in := inport.RequestRegistrationInput{Source: source(r), Contact: *req.Contact, Language: language}
	if err := h.cfg.RequestRegistration.Execute(r.Context(), in); err != nil {
		h.writeUseCaseError(w, r, "request_registration", err)
		return
	}
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleCheckRegistration は、確認のための資格が、有効かを確かめる。資格は、本体で受ける。
func (h *Handler) handleCheckRegistration(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Credential *string `json:"credential"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.Credential == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	if err := h.cfg.CheckRegistration.Execute(r.Context(), inport.CheckRegistrationInput{Credential: *req.Credential}); err != nil {
		h.writeUseCaseError(w, r, "check_registration", err)
		return
	}
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleCompleteRegistration は、登録を完了する。ログイン状態は、与えない。Cookie を、置かない(RL-02)。
func (h *Handler) handleCompleteRegistration(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Credential  *string `json:"credential"`
		Handle      *string `json:"handle"`
		DisplayName *string `json:"displayName"`
		Secret      *string `json:"secret"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.Credential == nil || req.Handle == nil || req.DisplayName == nil || req.Secret == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	err := h.cfg.CompleteRegistration.Execute(r.Context(), inport.CompleteRegistrationInput{
		Source:      source(r),
		Credential:  *req.Credential,
		Handle:      *req.Handle,
		DisplayName: *req.DisplayName,
		Secret:      *req.Secret,
	})
	if err != nil {
		h.writeUseCaseError(w, r, "complete_registration", err)
		return
	}
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleRequestSecretReset は、秘密の再設定の申し込みを受け付ける。
// 成功の応答は、連絡先が登録されているかどうかと、案内の送信の成否に依らず、同じである(SR-03、SR-09)。
// 表示言語(language)の扱いは、登録の申し込みと同じである。
func (h *Handler) handleRequestSecretReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Contact  *string `json:"contact"`
		Language any     `json:"language"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.Contact == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	language, _ := req.Language.(string)
	in := inport.RequestSecretResetInput{Source: source(r), Contact: *req.Contact, Language: language}
	if err := h.cfg.RequestSecretReset.Execute(r.Context(), in); err != nil {
		h.writeUseCaseError(w, r, "request_secret_reset", err)
		return
	}
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleCheckSecretReset は、再設定の資格が、有効かを確かめる。資格は、本体で受ける。
func (h *Handler) handleCheckSecretReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Credential *string `json:"credential"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.Credential == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	in := inport.CheckSecretResetInput{Source: source(r), Credential: *req.Credential}
	if err := h.cfg.CheckSecretReset.Execute(r.Context(), in); err != nil {
		h.writeUseCaseError(w, r, "check_secret_reset", err)
		return
	}
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleCompleteSecretReset は、秘密の再設定を完了する。
// 開いたブラウザのログイン状態に依らないため、Cookie を、読まず、書かない(SR-02、SR-15)。
func (h *Handler) handleCompleteSecretReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Credential *string `json:"credential"`
		Secret     *string `json:"secret"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.Credential == nil || req.Secret == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	in := inport.CompleteSecretResetInput{Source: source(r), Credential: *req.Credential, Secret: *req.Secret}
	if err := h.cfg.CompleteSecretReset.Execute(r.Context(), in); err != nil {
		h.writeUseCaseError(w, r, "complete_secret_reset", err)
		return
	}
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleChangeSecret は、秘密を変更する。対象は、呼び出した側の利用者であり、本体では、指定できない(SR-19)。
// 操作したブラウザのログイン状態は、変わらないため、Cookie を、書かない(SR-16)。
func (h *Handler) handleChangeSecret(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentSecret *string `json:"currentSecret"`
		NewSecret     *string `json:"newSecret"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.CurrentSecret == nil || req.NewSecret == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	in := inport.ChangeSecretInput{Caller: caller(r), Current: *req.CurrentSecret, New: *req.NewSecret}
	if err := h.cfg.ChangeSecret.Execute(r.Context(), in); err != nil {
		h.writeUseCaseError(w, r, "change_secret", err)
		return
	}
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleRequestContactChange は、連絡先の変更の求めを受け付ける。対象は、呼び出した側の利用者であり、本体では、指定できない(CC-15)。
// 成功の応答は、新しい連絡先が、ほかの利用者の連絡先かどうかと、案内の送信の成否に依らず、同じである(CC-04、CC-13)。
// 表示言語(language)の扱いは、登録の申し込みと同じである。
func (h *Handler) handleRequestContactChange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentSecret *string `json:"currentSecret"`
		NewContact    *string `json:"newContact"`
		Language      any     `json:"language"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.CurrentSecret == nil || req.NewContact == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	language, _ := req.Language.(string)
	in := inport.RequestContactChangeInput{Caller: caller(r), CurrentSecret: *req.CurrentSecret, NewContact: *req.NewContact, Language: language}
	if err := h.cfg.RequestContactChange.Execute(r.Context(), in); err != nil {
		h.writeUseCaseError(w, r, "request_contact_change", err)
		return
	}
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleCompleteContactChange は、連絡先の変更の、確認を完了する。資格は、本体で受ける。
// 置き換わる先は、保管した変更から決まり、本体に連絡先を添えても、読まない(CC-15)。
// ログイン状態は、変わらないため、Cookie を、書かない(CC-02)。
func (h *Handler) handleCompleteContactChange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Credential *string `json:"credential"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.Credential == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	in := inport.CompleteContactChangeInput{Caller: caller(r), Credential: *req.Credential}
	if err := h.cfg.CompleteContactChange.Execute(r.Context(), in); err != nil {
		h.writeUseCaseError(w, r, "complete_contact_change", err)
		return
	}
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleUpdateProfile は、プロフィールを編集する。対象は、呼び出した側の利用者であり、本体では、指定できない(PF-14)。
//
// 2つの項目は、型を定めずに受け取り、ない場合と、文字列でない場合は、空の文字列を渡す。正しくない項目としての拒否は、ユースケースが行う(PF-D1)。
// 本体が、JSON のオブジェクトでない場合(null を含む)は、ユースケースを呼ばずに、拒否する。
func (h *Handler) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	var req *struct {
		Handle      any `json:"handle"`
		DisplayName any `json:"displayName"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	handle, _ := req.Handle.(string)
	displayName, _ := req.DisplayName.(string)
	out, err := h.cfg.UpdateProfile.Execute(r.Context(), inport.UpdateProfileInput{Caller: caller(r), Handle: handle, DisplayName: displayName})
	if err != nil {
		h.writeUseCaseError(w, r, "update_profile", err)
		return
	}
	writeJSON(w, http.StatusOK, profileResponse{Profile: toProfileJSON(out)})
}

// handleLogin は、ログインする。新しい資格は、Cookie にだけ入れ、応答の本体には、含めない(RL-26)。
func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Contact *string `json:"contact"`
		Secret  *string `json:"secret"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.Contact == nil || req.Secret == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	out, err := h.cfg.Login.Execute(r.Context(), inport.LoginInput{
		Source:  source(r),
		Contact: *req.Contact,
		Secret:  *req.Secret,
		// 要求に付いていた資格。同じブラウザの、前のログイン状態を、無効にするために渡す。
		PriorCredential: credential(r),
	})
	if err != nil {
		h.writeUseCaseError(w, r, "login", err)
		return
	}
	// Cookie の属性(ADR-0013「Cookie の属性」)。HttpOnly と SameSite=Strict を付け、Domain を付けない。
	// 期限を、ログイン状態の有効期限に合わせる。Secure と、名前の接頭辞は、設置環境を扱うスライスで加える(SEC-2)。
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    out.Credential,
		Path:     "/",
		Expires:  out.ExpiresAt.UTC(),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, sessionResponse{Session: toSessionJSON(out.Session)})
}

// handleLogout は、ログアウトする。成功の応答で、Cookie を破棄させる(RL-19)。
func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := h.cfg.Logout.Execute(r.Context(), inport.LogoutInput{Caller: caller(r)}); err != nil {
		h.writeUseCaseError(w, r, "logout", err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, emptyResponse{})
}

// handleCurrentSession は、現在のログイン状態を返す。ログイン状態がない場合も、拒否とせず、ないことを返す。
// 見分ける値を、求めない。タブは、この応答で、見分ける値を得る。
func (h *Handler) handleCurrentSession(w http.ResponseWriter, r *http.Request) {
	out, loggedIn, err := h.cfg.CurrentSession.Execute(r.Context(), inport.CurrentSessionInput{Credential: credential(r)})
	if err != nil {
		h.writeUseCaseError(w, r, "current_session", err)
		return
	}
	if !loggedIn {
		writeJSON(w, http.StatusOK, sessionResponse{})
		return
	}
	writeJSON(w, http.StatusOK, sessionResponse{Session: toSessionJSON(out)})
}

// handleFindPartner は、識別名から、相手を特定する。
func (h *Handler) handleFindPartner(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle *string `json:"handle"`
	}
	if !readJSON(w, r, maxFormBodyBytes, &req) {
		return
	}
	if req.Handle == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}
	out, err := h.cfg.FindPartner.Execute(r.Context(), inport.FindPartnerInput{Caller: caller(r), Handle: *req.Handle})
	if err != nil {
		h.writeUseCaseError(w, r, "find_partner", err)
		return
	}
	writeJSON(w, http.StatusOK, partnerResponse{Partner: toProfileJSON(out)})
}

// cursorParam は、問い合わせの引数 name から、起点を取り出す。形式は、判定しない(ユースケースが、ログイン状態の後に判定する)。
//
//   - 引数がない場合は、nil(起点なし)を返す。同じ名前が重なる場合は、最初の値を使う。
//   - 問い合わせの全体を読めない場合(読めない百分率の符号、区切りの「;」など)は、空の起点を返し、拒否させる。
//     読めない引数を除いて読むと、起点がないものとして扱われるためである(仕様「拒否と失敗」)。
func cursorParam(r *http.Request, name string) *string {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		empty := ""
		return &empty
	}
	v, ok := values[name]
	if !ok {
		return nil
	}
	return &v[0]
}

// nextJSON は、続きの起点を、応答の形に直す。続きがない場合(空)は、null とする。
func nextJSON(next string) *string {
	if next == "" {
		return nil
	}
	return &next
}

// handleReadHistory は、会話を開いて、履歴を返す。会話は、経路の中の、相手を指定する値で指定する(WS-D8、RL-D6)。
// 問い合わせの引数 before に、起点を添えると、より古いメッセージへ遡る。
func (h *Handler) handleReadHistory(w http.ResponseWriter, r *http.Request) {
	out, err := h.cfg.ReadHistory.Execute(r.Context(), inport.ReadHistoryInput{
		Caller:    caller(r),
		PartnerID: r.PathValue("partner"),
		Before:    cursorParam(r, "before"),
	})
	if err != nil {
		h.writeUseCaseError(w, r, "read_history", err)
		return
	}
	messages := make([]messageJSON, 0, len(out.Messages))
	for _, msg := range out.Messages {
		messages = append(messages, toMessageJSON(msg))
	}
	resp := historyResponse{Messages: messages, Next: nextJSON(out.Next)}
	if out.Presence != nil {
		presence := toPresenceJSON(*out.Presence)
		resp.Presence = &presence
	}
	if out.Partner != nil {
		partner := toProfileJSON(*out.Partner)
		resp.Partner = &partner
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleListConversations は、会話の一覧を、並びの順に返す。問い合わせの引数 after に、起点を添えると、続きを返す。
func (h *Handler) handleListConversations(w http.ResponseWriter, r *http.Request) {
	out, err := h.cfg.ListConversations.Execute(r.Context(), inport.ListConversationsInput{
		Caller: caller(r),
		After:  cursorParam(r, "after"),
	})
	if err != nil {
		h.writeUseCaseError(w, r, "list_conversations", err)
		return
	}
	convs := make([]conversationJSON, 0, len(out.Conversations))
	for _, c := range out.Conversations {
		convs = append(convs, toConversationJSON(c))
	}
	writeJSON(w, http.StatusOK, conversationListResponse{Conversations: convs, Next: nextJSON(out.Next), Me: toProfileJSON(out.Me)})
}

// handleSendMessage は、メッセージを送る。成功の応答は、保管を終えた後の、送信の完了を表す(WS-01)。
func (h *Handler) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	// sendId と body が、文字列であることを確かめる。項目がない場合と、文字列でない場合は、要求の形が正しくない。
	var req struct {
		SendID *string `json:"sendId"`
		Body   *string `json:"body"`
	}
	if !readJSON(w, r, maxSendBodyBytes, &req) {
		return
	}
	if req.SendID == nil || req.Body == nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return
	}

	out, err := h.cfg.SendMessage.Execute(r.Context(), inport.SendMessageInput{
		Caller:    caller(r),
		PartnerID: r.PathValue("partner"),
		SendID:    *req.SendID,
		Body:      *req.Body,
	})
	if err != nil {
		h.writeUseCaseError(w, r, "send_message", err)
		return
	}
	writeJSON(w, http.StatusOK, sentResponse{Message: toMessageJSON(out)})
}
