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

// streamMarkParam は、配信の接続の要求で、ログイン状態を見分ける値を入れる、問い合わせの引数。
// ブラウザは、WebSocket の接続の要求に、ヘッダーを加えられないとされるためである。
// 見分ける値は、資格ではないため、要求の場所に含めてよい。資格は、Cookie で届く。
const streamMarkParam = "mark"

// streamCaller は、配信の接続の要求から、呼び出した側を取り出す。
func streamCaller(r *http.Request) inport.Caller {
	return inport.Caller{Source: source(r), Credential: credential(r), SessionMark: r.URL.Query().Get(streamMarkParam)}
}

// streamQueueSize は、端末へ届ける口が持つ、待ち行列の大きさ。
//
// 想定規模の、通常のやり取りでは、いっぱいにならず、書き込みが進まない接続が、メモリに持つ量に、
// 上限(メッセージ、プレゼンスの変化、プロフィールの変更を合わせて、64件)を置ける値として、置く(計測は、していない)。
const streamQueueSize = 64

// streamSink は、配信の接続ごとの、端末へ届ける口(inport.DeliverySink の実装)。
type streamSink struct {
	queue           chan any      // 書き込むもの(streamFrame、presenceFrame、profileFrame のいずれか)。届いた順に入れる
	overflow        chan struct{} // 待ち行列が、あふれたときに閉じる
	once            sync.Once
	invalidated     chan struct{} // ログイン状態が無効になった知らせを、受けたときに閉じる
	invalidatedOnce sync.Once
}

var _ inport.DeliverySink = (*streamSink)(nil)

func newStreamSink() *streamSink {
	return &streamSink{
		queue:       make(chan any, streamQueueSize),
		overflow:    make(chan struct{}),
		invalidated: make(chan struct{}),
	}
}

// Deliver は、メッセージを、待ち行列に入れる。待たない。
//
// 待ち行列が、いっぱいの場合は、その端末への配信を、やめる。入らなかったメッセージと、待ち行列に残ったメッセージは、
// その端末に、届かない。接続を閉じるため、端末は、切断として扱い、再接続して、取得で合わせる(RC-D1〜RC-D3)。
// 1つの端末の待ちが、送信の応答と、ほかの端末への配信を、止めないようにするためである(ADR-0007「配信の失敗」)。
func (s *streamSink) Deliver(out inport.MessageOutput) {
	s.enqueue(streamFrame{Type: "message", Message: toMessageJSON(out)})
}

// DeliverPresence は、プレゼンスの変化を、メッセージと同じ待ち行列に入れる。待たない。いっぱいの場合の扱いも、同じである。
func (s *streamSink) DeliverPresence(out inport.PresenceOutput) {
	s.enqueue(presenceFrame{Type: "presence", Presence: toPresenceJSON(out)})
}

// DeliverProfile は、プロフィールの変更を、メッセージと同じ待ち行列に入れる。待たない。いっぱいの場合の扱いも、同じである。
func (s *streamSink) DeliverProfile(out inport.NumberedProfileOutput) {
	s.enqueue(profileFrame{Type: "profile", Profile: toNumberedProfileJSON(out)})
}

func (s *streamSink) enqueue(frame any) {
	select {
	case <-s.overflow:
		return
	case <-s.invalidated:
		// 知らせの後に届いたものは、渡さない(RL-18、PS-14、PF-15)。
		return
	default:
	}
	select {
	case s.queue <- frame:
	default:
		s.once.Do(func() { close(s.overflow) })
	}
}

// Notify は、知らせを受ける。待たない。知らせは、ログイン状態が無効になったことだけである。
//
// 接続への書き込みは、handleStream が行う。待ち行列に残るメッセージは、書かない。
func (s *streamSink) Notify(n inport.Notice) {
	if n != inport.NoticeSessionInvalidated {
		return
	}
	s.invalidatedOnce.Do(func() { close(s.invalidated) })
}

// writeTimeout は、配信の、1件の書き込みを待つ時間。超えた場合は、失敗として扱う。
const writeTimeout = 10 * time.Second

// streamAliveInterval は、配信の接続へ、届いていることを示す合図を送る間隔(ADR-0021)。
//
// タブが、何も受け取らずに待つ時間(client/src/chat の、25秒)の、半分以下にする。合図が1つ失われても、
// 次の合図が、タブの待ちのうちに届くためである。2つの値の関係は、機械的に検査されない(レビューで確かめる)。
const streamAliveInterval = 10 * time.Second

// streamPingInterval は、配信の接続へ、ping を送る間隔。streamPingTimeout は、その応答を待つ時間(ADR-0025)。
//
// 2つの和を、30秒より短くする。届かなくなった接続を、30秒のうちに判定して閉じるためである(PS-D2、PS-03)。
// 待つ時間を縮めると、一時的な遅れで、届いている接続を、閉じやすくなる。
// 値の関係は、機械的に検査されない(レビューで確かめる)。
const (
	streamPingInterval = 10 * time.Second
	streamPingTimeout  = 15 * time.Second
)

// handleStream は、配信の接続(WebSocket)を開き、接続が閉じるまで、メッセージ、プレゼンスの変化、プロフィールの変更を書き込む。
func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request) {
	// 1. 端末へ届ける口を作る。
	sink := newStreamSink()

	// 2. 配信の宛先として登録する。拒否された場合は、接続を受け付けない(RL-25)。
	cancel, err := h.cfg.Subscribe.Execute(r.Context(), inport.SubscribeInput{Caller: streamCaller(r)}, sink)
	if err != nil {
		h.writeUseCaseError(w, r, "stream", err)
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
	// 応答がないときも、同じく、手順5を終わらせて、接続を閉じ、登録を解除する。
	// 手順5と、別に動かすのは、応答を待つ間も、メッセージと、合図の書き込みを、止めないためである。
	go func() {
		h.pingUntilUnreachable(ctx, conn)
		stop()
	}()

	// 5. 待ち行列から取り出して、接続へ書き込む。接続が閉じるか、書き込みに失敗するか、待ち行列があふれるか、
	//    ping への応答がないか、知らせを受けるまで、繰り返す。同じ繰り返しの中で、間隔ごとに、合図を書き込む。
	//    合図は、メッセージを書き込んでいる間も、同じ間隔で送る(届いている間は、タブが、切断としないためである)。
	alive := time.NewTicker(h.aliveInterval)
	defer alive.Stop()
	for {
		// 知らせを、待ち行列より先に確かめる。知らせを受けた後は、待ち行列に残るメッセージを、書かない(RL-18)。
		select {
		case <-sink.invalidated:
			writeNotice(ctx, conn)
			return
		default:
		}
		select {
		case <-ctx.Done():
			// 接続は、終わるときに、相手の応答を待たずに閉じる(上の defer)。
			// 閉じる合図への応答を待つと、応答しない端末が、サーバーの停止を、遅らせるためである。
			return
		case <-sink.invalidated:
			writeNotice(ctx, conn)
			return
		case frame := <-sink.queue:
			if err := writeFrame(ctx, conn, frame); err != nil {
				return
			}
		case <-alive.C:
			if err := writeAlive(ctx, conn); err != nil {
				return
			}
		}
	}
}

// pingUntilUnreachable は、間隔ごとに ping を送り、応答を受け取れなくなるか、ctx が終わると、戻る(ADR-0025)。
//
// 応答するのは、ブラウザの、通信の処理であり、ページのプログラムの動きに依らない。応答は、CloseRead の読み取りが受け取る。
// Ping は、待つ時間のほかに、ほかの書き込みの順番待ちと、ping の書き込みが、ライブラリの定める時間(5秒)を超えた場合も、
// 失敗する。端末が、データを受け取らず、書き込みが進まない場合であり、同じく、届かなくなったものとして扱う。
func (h *Handler) pingUntilUnreachable(ctx context.Context, conn *websocket.Conn) {
	ticker := time.NewTicker(h.pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		pingCtx, cancel := context.WithTimeout(ctx, h.pingTimeout)
		err := conn.Ping(pingCtx)
		cancel()
		if err != nil {
			return
		}
	}
}

// writeFrame は、待ち行列から取り出したものを、接続へ書き込む。
func writeFrame(ctx context.Context, conn *websocket.Conn, frame any) error {
	data, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, data)
}

// writeAlive は、届いていることを示す合図を、接続へ書き込む。合図は、種類だけを持ち、内容を持たない(ADR-0021)。
func writeAlive(ctx context.Context, conn *websocket.Conn) error {
	data, err := json.Marshal(noticeFrame{Type: "alive"})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, data)
}

// writeNotice は、ログイン状態が無効になった知らせを、接続へ書き込む。呼び出した側は、続けて、接続を閉じ、登録を解除する。
func writeNotice(ctx context.Context, conn *websocket.Conn) {
	data, err := json.Marshal(noticeFrame{Type: "session_invalidated"})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	// 書き込みの失敗(端末が、接続を切った)は、端末に知らせる手段がないため、扱わない。
	_ = conn.Write(ctx, websocket.MessageText, data)
}
