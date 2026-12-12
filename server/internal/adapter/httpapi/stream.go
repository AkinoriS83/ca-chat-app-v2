package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// streamIdentityParam は、配信の接続の要求で、仮の身元を入れる、問い合わせの引数。
// ブラウザは、WebSocket の接続の要求に、ヘッダーを加えられないためである。仮実装(WS-T2)である。
const streamIdentityParam = "user"

func streamIdentity(r *http.Request) string {
	return r.URL.Query().Get(streamIdentityParam)
}

// streamQueueSize は、端末へ届ける口が持つ、待ち行列の大きさ。
//
// 想定規模の、通常のやり取りでは、いっぱいにならず、書き込みが進まない接続が、メモリに持つ量に、
// 上限(メッセージ64件)を置ける値として、置く(計測は、していない)。
const streamQueueSize = 64

// streamSink は、配信の接続ごとの、端末へ届ける口(inport.DeliverySink の実装)。
type streamSink struct {
	queue    chan inport.MessageOutput
	overflow chan struct{} // 待ち行列が、あふれたときに閉じる
	once     sync.Once
}

var _ inport.DeliverySink = (*streamSink)(nil)

func newStreamSink() *streamSink {
	return &streamSink{
		queue:    make(chan inport.MessageOutput, streamQueueSize),
		overflow: make(chan struct{}),
	}
}

// Deliver は、メッセージを、待ち行列に入れる。待たない。
//
// 待ち行列が、いっぱいの場合は、その端末への配信を、やめる。入らなかったメッセージと、待ち行列に残ったメッセージは、
// その端末に、届かない。端末は、会話を開き直すと、履歴として読める(WS-D6)。
// 1つの端末の待ちが、送信の応答と、ほかの端末への配信を、止めないようにするためである(ADR-0007「配信の失敗」)。
func (s *streamSink) Deliver(out inport.MessageOutput) {
	select {
	case <-s.overflow:
		return
	default:
	}
	select {
	case s.queue <- out:
	default:
		s.once.Do(func() { close(s.overflow) })
	}
}

// writeTimeout は、配信の、1件の書き込みを待つ時間。超えた場合は、失敗として扱う。
const writeTimeout = 10 * time.Second

// handleStream は、配信の接続(WebSocket)を開き、接続が閉じるまで、メッセージを書き込む。
func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request) {
	// 1. 端末へ届ける口を作る。
	sink := newStreamSink()

	// 2. 配信の宛先として登録する。拒否された場合は、接続を受け付けない(WS-21)。
	cancel, err := h.cfg.Subscribe.Execute(r.Context(), inport.SubscribeInput{Identity: streamIdentity(r)}, sink)
	if err != nil {
		h.writeUseCaseError(w, "stream", err)
		return
	}
	// 6. 終わるときに、登録を解除する。解除は、ユースケースが返した関数を通して行う(ADR-0007「登録の経路」)。
	defer cancel()

	// サーバーを停止している間は、新しい接続を、受け付けない。
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		writeError(w, http.StatusServiceUnavailable, codeInternal)
		return
	}
	h.streams.Add(1)
	h.mu.Unlock()
	defer h.streams.Done()

	// 3. 接続を受け付ける。別のオリジンからの要求は、ライブラリが、既定の動作で拒否する。オリジンを許す指定は、加えない。
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()

	// 4. 接続が閉じたことを知るために、読み取りを、ライブラリに任せる。端末からサーバーへの向きに、データは、送らない。
	ctx, stop := context.WithCancel(conn.CloseRead(r.Context()))
	defer stop()
	// 待ち行列が、あふれたときと、サーバーを停止するときに、書き込みの途中であっても、手順5を終わらせる。
	go func() {
		select {
		case <-sink.overflow:
		case <-h.closing:
		case <-ctx.Done():
		}
		stop()
	}()

	// 5. 待ち行列から取り出して、接続へ書き込む。接続が閉じるか、書き込みに失敗するか、待ち行列があふれるまで、繰り返す。
	for {
		select {
		case <-ctx.Done():
			// 接続は、終わるときに、相手の応答を待たずに閉じる(上の defer)。
			// 閉じる合図への応答を待つと、応答しない端末が、サーバーの停止を、遅らせるためである。
			return
		case out := <-sink.queue:
			if err := writeFrame(ctx, conn, out); err != nil {
				return
			}
		}
	}
}

// writeFrame は、メッセージを、通信の形に直して、接続へ書き込む。
func writeFrame(ctx context.Context, conn *websocket.Conn, out inport.MessageOutput) error {
	data, err := json.Marshal(streamFrame{Type: "message", Message: toMessageJSON(out)})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, data)
}
