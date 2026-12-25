// Package httpapi は、アダプター(入力側)として、端末からの要求を受けるハンドラーを置く。
//
// ユースケースを、入力ポートの口を通して呼ぶ。サーバーの中のパッケージは、inport だけを import する(ADR-0003)。
// このパッケージには、呼ぶ口としてのインターフェイスを、定義しない。
package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// Config は、ハンドラーが、組み立てから受け取るもの。
type Config struct {
	RequestRegistration   inport.RequestRegistration
	CheckRegistration     inport.CheckRegistration
	CompleteRegistration  inport.CompleteRegistration
	RequestSecretReset    inport.RequestSecretReset
	CheckSecretReset      inport.CheckSecretReset
	CompleteSecretReset   inport.CompleteSecretReset
	ChangeSecret          inport.ChangeSecret
	RequestContactChange  inport.RequestContactChange
	CompleteContactChange inport.CompleteContactChange
	Login                 inport.Login
	Logout                inport.Logout
	UpdateProfile         inport.UpdateProfile
	CurrentSession        inport.CurrentSession
	FindPartner           inport.FindPartner
	SendMessage           inport.SendMessage
	ReadHistory           inport.ReadHistory
	ListConversations     inport.ListConversations
	Subscribe             inport.Subscribe

	// StaticDir は、クライアントの配布物の置き場所。
	StaticDir string
	// AllowedHosts は、受け付ける名前(Host)。ポートの番号を含めない。
	AllowedHosts []string
	// Logger は、ログの書き込み先。
	Logger *slog.Logger
}

// Handler は、端末からの、すべての要求(配布物、操作、配信の接続)を受ける。
type Handler struct {
	cfg          Config
	allowedHosts map[string]struct{}
	handler      http.Handler

	// closing は、サーバーを停止するときに閉じる。開いている配信の接続を、閉じるためである。
	closing chan struct{}
	mu      sync.Mutex // closed と、streams への追加を守る
	closed  bool
	streams sync.WaitGroup

	// aliveInterval は、配信の接続へ、合図を送る間隔。streamAliveInterval を写す。テストだけが、短い値に替える。
	aliveInterval time.Duration
	// pingInterval と pingTimeout は、ping を送る間隔と、応答を待つ時間。streamPingInterval と streamPingTimeout を写す。
	// テストだけが、短い値に替える。
	pingInterval time.Duration
	pingTimeout  time.Duration
}

// New は、Handler を作る。
func New(cfg Config) *Handler {
	h := &Handler{
		cfg:          cfg,
		allowedHosts: make(map[string]struct{}, len(cfg.AllowedHosts)),
		closing:      make(chan struct{}),

		aliveInterval: streamAliveInterval,
		pingInterval:  streamPingInterval,
		pingTimeout:   streamPingTimeout,
	}
	for _, host := range cfg.AllowedHosts {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			h.allowedHosts[host] = struct{}{}
		}
	}

	mux := http.NewServeMux()
	// 状態を変える操作は、POST でだけ受け付ける(ADR-0005「送信元の確認」)。相手の特定も、上限を数えるため、これに含める。
	// 資格を含む要求は、すべて、POST の本体で受ける。資格が、要求の場所に現れないようにするためである(RL-26)。
	// 複数の利用者を返す経路は、会話の一覧だけであり、返すのは、操作した利用者と会話を共有する相手に限る(RL-24、D-2)。
	// 識別名の完全一致のほかで、利用者を探せる経路は、ない(RL-24)。
	mux.HandleFunc("POST /api/registrations", h.handleRequestRegistration)
	mux.HandleFunc("POST /api/registrations/check", h.handleCheckRegistration)
	mux.HandleFunc("POST /api/registrations/complete", h.handleCompleteRegistration)
	mux.HandleFunc("POST /api/secret-resets", h.handleRequestSecretReset)
	mux.HandleFunc("POST /api/secret-resets/check", h.handleCheckSecretReset)
	mux.HandleFunc("POST /api/secret-resets/complete", h.handleCompleteSecretReset)
	mux.HandleFunc("POST /api/account/secret", h.handleChangeSecret)
	mux.HandleFunc("POST /api/account/contact-changes", h.handleRequestContactChange)
	mux.HandleFunc("POST /api/account/contact-changes/complete", h.handleCompleteContactChange)
	mux.HandleFunc("POST /api/account/profile", h.handleUpdateProfile)
	mux.HandleFunc("GET /api/session", h.handleCurrentSession)
	mux.HandleFunc("POST /api/session/login", h.handleLogin)
	mux.HandleFunc("POST /api/session/logout", h.handleLogout)
	mux.HandleFunc("POST /api/partner-lookup", h.handleFindPartner)
	mux.HandleFunc("GET /api/conversations", h.handleListConversations)
	mux.HandleFunc("GET /api/partners/{partner}/messages", h.handleReadHistory)
	mux.HandleFunc("POST /api/partners/{partner}/messages", h.handleSendMessage)
	mux.HandleFunc("GET /api/stream", h.handleStream)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, codeNotFound)
	})
	// 配布物の、ディレクトリの中の、ファイルの一覧は、返さない(noListing)。
	mux.Handle("/", http.FileServer(noListing{files: http.Dir(cfg.StaticDir)}))

	// 送信元の確認(WS-25、RL-30)。すべての要求を、Host、別のオリジンの順で確かめる。
	// 別のオリジンからの利用を許可する応答(CORS の許可)は、どの応答にも、付けない。
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, codeForbidden)
	}))
	h.handler = h.recoverPanic(h.checkHost(cop.Handler(mux)))
	return h
}

// ServeHTTP は、要求を受ける。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.handler.ServeHTTP(w, r)
}

// Close は、開いている配信の接続を閉じ、閉じ終わるのを、ctx が終わるまで待つ。サーバーを停止するときに呼ぶ。
func (h *Handler) Close(ctx context.Context) {
	h.mu.Lock()
	if !h.closed {
		h.closed = true
		close(h.closing)
	}
	h.mu.Unlock()

	done := make(chan struct{})
	go func() {
		h.streams.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// checkHost は、要求が宛てた名前(Host)が、受け付ける名前の、どれとも一致しない要求を、拒否する。
//
// 第三者のドメインの名前解決の結果を、サーバーのアドレスへ向け直す攻撃(DNS rebinding)を、拒むためである(ADR-0005)。
func (h *Handler) checkHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.allowedHosts[hostName(r.Host)]; !ok {
			writeError(w, http.StatusForbidden, codeForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// hostName は、Host から、ポートの番号を除き、小文字に揃える。
func hostName(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return strings.ToLower(host)
}

// recoverPanic は、処理の途中の異常(パニック)を、要求ごとに受け止め、処理の失敗の応答を返す。サーバーは、止めない(WS-27)。
func (h *Handler) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				// 標準ライブラリが、応答を打ち切る合図として使う値である。そのまま、渡す。
				panic(v)
			}
			// 異常の値は、ログに書かない。入力の内容を含みうるためである(WS-33)。型だけを書く。
			h.cfg.Logger.Error("処理の途中で、異常が起きた", "method", r.Method, "path", r.URL.Path, "panic_type", fmt.Sprintf("%T", v))
			// 応答を、書き始めた後であれば、この書き込みは、効かない。
			writeError(w, http.StatusInternalServerError, codeInternal)
		}()
		next.ServeHTTP(w, r)
	})
}
