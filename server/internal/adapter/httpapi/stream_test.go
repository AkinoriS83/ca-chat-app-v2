package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// startServer は、ハンドラーを、実際の接続で受け付ける。Host は、127.0.0.1 になる。
func startServer(t *testing.T, fx *fixture) (wsURL string) {
	t.Helper()
	srv := httptest.NewServer(fx.handler)
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func dial(t *testing.T, ctx context.Context, url string) *websocket.Conn {
	t.Helper()
	conn, resp, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("配信の接続を、開けなかった: %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	conn.SetReadLimit(-1)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

// 配信の接続は、仮の身元を、問い合わせの引数から取り出して、入力に入れる(WS-21)。
// 口に渡したメッセージは、通信の形に直して、接続へ書き込む。
func TestStream_DeliversFrames(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)
	conn := dial(t, ctx, startServer(t, fx)+"/api/stream?mark=mark-bob")

	sink := fx.subscribe.waitSink(t, 0)
	if got := fx.subscribe.calls[0]; got != (inport.SubscribeInput{Caller: inport.Caller{Source: "127.0.0.1", SessionMark: "mark-bob"}}) {
		t.Errorf("入力が違う: %+v", got)
	}

	sink.Deliver(inport.MessageOutput{
		PartnerID: "alice", Position: 3, SenderID: "alice", Body: "やあ\nボブ",
		SentAt: time.Date(2026, 12, 10, 4, 5, 6, 123_000_000, time.UTC),
	})
	typ, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if typ != websocket.MessageText {
		t.Errorf("文字のメッセージでない: %v", typ)
	}
	want := `{"type":"message","message":{"partnerId":"alice","position":3,"senderId":"alice","body":"やあ\nボブ","sentAt":"2026-12-10T04:05:06.123Z"}}`
	if string(data) != want {
		t.Errorf("配信の形が違う:\n got %s\nwant %s", data, want)
	}

	// 口に渡した順に、書き込む。
	for i := int64(4); i <= 6; i++ {
		sink.Deliver(inport.MessageOutput{PartnerID: "alice", Position: i})
	}
	for i := int64(4); i <= 6; i++ {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var frame struct {
			Message struct {
				Position int64 `json:"position"`
			} `json:"message"`
		}
		if err := json.Unmarshal(data, &frame); err != nil || frame.Message.Position != i {
			t.Errorf("順が違う: %s", data)
		}
	}
}

// 端末が、接続を閉じると、登録を解除する(利用者の選び直しで、前の利用者に宛てたメッセージが、届かなくなる。WS-31)。
func TestStream_ClientCloseCancelsSubscription(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)
	conn := dial(t, ctx, startServer(t, fx)+"/api/stream?mark=mark-alice")
	fx.subscribe.waitSink(t, 0)

	_ = conn.Close(websocket.StatusNormalClosure, "")
	fx.subscribe.waitCancelled(t)
}

// RL-25: 拒否された場合は、配信の接続を、受け付けない。
func TestStream_RejectedSessionIsNotAccepted(t *testing.T) {
	fx := newFixture(t)
	fx.subscribe.err = &inport.RejectedError{Reason: inport.ReasonSessionInvalid}
	ctx := testContext(t)

	conn, resp, err := websocket.Dial(ctx, startServer(t, fx)+"/api/stream", nil)
	if err == nil {
		_ = conn.CloseNow()
		t.Fatal("拒否されたのに、接続が受け付けられた")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("応答が違う: %v", resp)
	}
	_ = resp.Body.Close()
	if len(fx.subscribe.calls) != 1 || fx.subscribe.calls[0].Caller != (inport.Caller{Source: "127.0.0.1"}) {
		t.Errorf("入力の、呼び出した側が違う: %+v", fx.subscribe.calls)
	}
}

// WS-25: 別のオリジンからの、配信の接続の要求を、受け付けない。登録は、残らない。
func TestStream_CrossOriginIsNotAccepted(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)

	conn, resp, err := websocket.Dial(ctx, startServer(t, fx)+"/api/stream?mark=mark-alice", &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"http://evil.example"}},
	})
	if err == nil {
		_ = conn.CloseNow()
		t.Fatal("別のオリジンからの接続が、受け付けられた")
	}
	if resp != nil {
		t.Logf("別のオリジンからの接続の要求への、状態コード: %d", resp.StatusCode)
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("状態コードが違う: %d", resp.StatusCode)
		}
		_ = resp.Body.Close()
	}
	// 接続を受け付ける前に行った登録は、解除されている。
	fx.subscribe.waitCancelled(t)
}

// 同じオリジンからの接続は、受け付ける。
func TestStream_SameOriginIsAccepted(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)
	url := startServer(t, fx)
	conn, resp, err := websocket.Dial(ctx, url+"/api/stream?mark=mark-alice", &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"http" + strings.TrimPrefix(url, "ws")}},
	})
	if err != nil {
		t.Fatalf("同じオリジンからの接続が、受け付けられなかった: %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	_ = conn.CloseNow()
}

// 端末へ届ける口は、待ち行列に入れるだけで、待たない。いっぱいの場合は、あふれたことを記録して、以後を捨てる。
func TestStreamSink_QueueAndOverflow(t *testing.T) {
	sink := newStreamSink()
	for i := 0; i < streamQueueSize; i++ {
		sink.Deliver(inport.MessageOutput{Position: int64(i)})
	}
	select {
	case <-sink.overflow:
		t.Fatal("待ち行列の大きさまでで、あふれた")
	default:
	}
	if len(sink.queue) != streamQueueSize {
		t.Fatalf("待ち行列の件数が違う: %d", len(sink.queue))
	}

	done := make(chan struct{})
	go func() {
		// 呼び出した側を、待たせない。
		sink.Deliver(inport.MessageOutput{Position: 999})
		sink.Deliver(inport.MessageOutput{Position: 1000})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("いっぱいの待ち行列への Deliver が、待たされた")
	}
	select {
	case <-sink.overflow:
	default:
		t.Fatal("あふれたことが、記録されていない")
	}
	if len(sink.queue) != streamQueueSize {
		t.Errorf("あふれた後に、待ち行列が変わった: %d", len(sink.queue))
	}
}

// 書き込みが進まない接続で、待ち行列があふれた場合は、その端末への配信をやめ、登録を解除して、接続を閉じる。
// 口の Deliver は、その間も、待たされない(送信の応答と、ほかの端末への配信を、止めない)。
func TestStream_OverflowEndsDelivery(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)
	// 端末は、接続を開いたまま、読み取らない。
	conn := dial(t, ctx, startServer(t, fx)+"/api/stream?mark=mark-bob")
	sink := fx.subscribe.waitSink(t, 0)

	big := strings.Repeat("あ", 1<<20/3)
	deadline := time.After(20 * time.Second)
	for i := 0; ; i++ {
		start := time.Now()
		sink.Deliver(inport.MessageOutput{PartnerID: "alice", Position: int64(i), Body: big})
		if d := time.Since(start); d > time.Second {
			t.Fatalf("Deliver が、待たされた: %v", d)
		}
		select {
		case <-fx.subscribe.cancelled:
			// 接続は、サーバーの側から、閉じられている。
			for {
				if _, _, err := conn.Read(ctx); err != nil {
					return
				}
			}
		case <-deadline:
			t.Fatal("待ち行列があふれても、登録が、解除されなかった")
		default:
		}
		if i > 2000 {
			time.Sleep(time.Millisecond)
		}
	}
}

// サーバーを停止するときは、開いている配信の接続を閉じる。
func TestClose_ClosesOpenStreams(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)
	wsURL := startServer(t, fx)
	conn := dial(t, ctx, wsURL+"/api/stream?mark=mark-alice")
	fx.subscribe.waitSink(t, 0)

	closed := make(chan struct{})
	go func() {
		fx.handler.Close(ctx)
		close(closed)
	}()

	if _, _, err := conn.Read(ctx); err == nil {
		t.Error("接続が、閉じられていない")
	}
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("Close が、戻らなかった")
	}
	fx.subscribe.waitCancelled(t)

	// 停止の後は、新しい接続を、受け付けない。
	if c, resp, err := websocket.Dial(ctx, wsURL+"/api/stream?mark=mark-alice", nil); err == nil {
		_ = c.CloseNow()
		t.Error("停止の後に、接続が受け付けられた")
	} else if resp != nil {
		_ = resp.Body.Close()
	}
}

// RC-02: 配信の接続へ、間隔ごとに、合図を書き込む。合図は、種類だけを持つ。
// メッセージを書き込んでいる間も、同じ間隔で送る(届いている間は、タブが、切断としない)。
func TestStream_SendsAliveAtInterval(t *testing.T) {
	fx := newFixture(t)
	const interval = 100 * time.Millisecond
	fx.handler.aliveInterval = interval
	ctx := testContext(t)
	dialed := time.Now()
	conn := dial(t, ctx, startServer(t, fx)+"/api/stream?mark=mark-bob")
	sink := fx.subscribe.waitSink(t, 0)

	// メッセージがない間。最初の合図は、間隔の後に届く。
	typ, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if typ != websocket.MessageText || string(data) != `{"type":"alive"}` {
		t.Errorf("合図の形が違う: %v %s", typ, data)
	}
	if d := time.Since(dialed); d < interval {
		t.Errorf("合図が、間隔より早く届いた: %v", d)
	}

	// メッセージを、間隔より短い間隔で、続けて書き込ませる間も、合図が届く。
	const span = 10 * interval
	stopDelivering := make(chan struct{})
	delivered := make(chan struct{})
	go func() {
		defer close(delivered)
		for i := int64(1); ; i++ {
			select {
			case <-stopDelivering:
				return
			case <-time.After(5 * time.Millisecond):
				sink.Deliver(inport.MessageOutput{PartnerID: "alice", Position: i})
			}
		}
	}()
	start := time.Now()
	alive, messages := 0, 0
	for time.Since(start) < span {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case string(data) == `{"type":"alive"}`:
			alive++
		case strings.HasPrefix(string(data), `{"type":"message"`):
			messages++
		default:
			t.Fatalf("知らないものが届いた: %s", data)
		}
	}
	close(stopDelivering)
	<-delivered
	// 時間の揺れを見込み、下限を、期待する回数(10回)の半分にする。上限は、間隔より短く送らないことを確かめる。
	if alive < 5 || alive > 12 {
		t.Errorf("メッセージを書き込んでいる間の、合図の回数が違う: %d(メッセージ %d 件)", alive, messages)
	}
	if messages < 20 {
		t.Errorf("メッセージが、書き込まれていない: %d 件", messages)
	}
}

// PS-08: プレゼンスの変化を、メッセージと、届いた順に書き込む。オフラインでも、項目を省かない。
func TestStream_DeliversPresenceInOrder(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)
	conn := dial(t, ctx, startServer(t, fx)+"/api/stream?mark=mark-bob")
	sink := fx.subscribe.waitSink(t, 0)

	sink.DeliverPresence(inport.PresenceOutput{UserID: "alice", Online: true, Seq: 3})
	sink.Deliver(inport.MessageOutput{PartnerID: "alice", Position: 1})
	sink.DeliverPresence(inport.PresenceOutput{UserID: "alice", Online: false, Seq: 4})
	for i, want := range []string{
		`{"type":"presence","presence":{"userId":"alice","online":true,"seq":3}}`,
		`{"type":"message",`,
		`{"type":"presence","presence":{"userId":"alice","online":false,"seq":4}}`,
	} {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(data), want) {
			t.Errorf("%d件目が違う:\n got %s\nwant %s", i+1, data, want)
		}
	}
}

// PS-15: 変化で、待ち行列があふれた場合も、メッセージと同じく、配信をやめる。
func TestStreamSink_PresenceOverflow(t *testing.T) {
	sink := newStreamSink()
	for i := range streamQueueSize {
		sink.DeliverPresence(inport.PresenceOutput{UserID: "alice", Seq: uint64(i)})
	}
	select {
	case <-sink.overflow:
		t.Fatal("待ち行列の大きさまでで、あふれた")
	default:
	}
	sink.DeliverPresence(inport.PresenceOutput{UserID: "alice"})
	select {
	case <-sink.overflow:
	default:
		t.Fatal("あふれたことが、記録されていない")
	}
}

// PF-08、PF-15: 変更を、メッセージと、届いた順に書き込む。項目は、ID、識別名、表示名、番号だけである。
func TestStream_DeliversProfileInOrder(t *testing.T) {
	fx := newFixture(t)
	ctx := testContext(t)
	conn := dial(t, ctx, startServer(t, fx)+"/api/stream?mark=mark-bob")
	sink := fx.subscribe.waitSink(t, 0)

	sink.Deliver(inport.MessageOutput{PartnerID: "alice", Position: 1})
	sink.DeliverProfile(inport.NumberedProfileOutput{
		Profile: inport.ProfileOutput{ID: "alice", Handle: "new_alice", DisplayName: "新しいアリス"}, Seq: 2,
	})
	if _, data, err := conn.Read(ctx); err != nil || !strings.HasPrefix(string(data), `{"type":"message",`) {
		t.Fatalf("1件目が違う: %s %v", data, err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"profile","profile":{"id":"alice","handle":"new_alice","displayName":"新しいアリス","seq":2}}`
	if string(data) != want {
		t.Errorf("変更の形が違う:\n got %s\nwant %s", data, want)
	}
}

// PF-19: 変更で、待ち行列があふれた場合も、メッセージと同じく、配信をやめる。
func TestStreamSink_ProfileOverflow(t *testing.T) {
	sink := newStreamSink()
	for i := range streamQueueSize {
		sink.DeliverProfile(inport.NumberedProfileOutput{Seq: int64(i)})
	}
	select {
	case <-sink.overflow:
		t.Fatal("待ち行列の大きさまでで、あふれた")
	default:
	}
	sink.DeliverProfile(inport.NumberedProfileOutput{})
	select {
	case <-sink.overflow:
	default:
		t.Fatal("あふれたことが、記録されていない")
	}
}

// PS-03: ping に応えない接続を、間隔と、待つ時間の和のうちに閉じ、登録を解除する。
// 応答を待つ間も、メッセージと、合図の書き込みを、止めない。
func TestStream_ClosesUnresponsiveConnection(t *testing.T) {
	fx := newFixture(t)
	const interval, timeout = 200 * time.Millisecond, time.Second
	fx.handler.pingInterval, fx.handler.pingTimeout = interval, timeout
	fx.handler.aliveInterval = 50 * time.Millisecond
	ctx := testContext(t)

	pinged := make(chan struct{}, 100)
	dialed := time.Now()
	conn, resp, err := websocket.Dial(ctx, startServer(t, fx)+"/api/stream?mark=mark-bob", &websocket.DialOptions{
		// 読み取りは続けるが、ping に、応えない。
		OnPingReceived: func(context.Context, []byte) bool {
			pinged <- struct{}{}
			return false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	sink := fx.subscribe.waitSink(t, 0)

	delivered := make(chan struct{})
	go func() {
		defer close(delivered)
		select {
		case <-pinged:
			sink.Deliver(inport.MessageOutput{PartnerID: "alice", Position: 1})
		case <-ctx.Done():
		}
	}()
	// ping を受け取った後に渡したメッセージと、その後の合図が、閉じるまでの間に届く。
	message, aliveAfter := false, 0
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			break
		}
		switch {
		case strings.HasPrefix(string(data), `{"type":"message"`):
			message = true
		case message:
			aliveAfter++
		}
	}
	elapsed := time.Since(dialed)
	<-delivered
	if ctx.Err() != nil {
		t.Fatal("応えない接続が、閉じられなかった")
	}
	fx.subscribe.waitCancelled(t)
	if !message || aliveAfter == 0 {
		t.Errorf("応答を待つ間の書き込みが、止まった: メッセージ %v、合図 %d 回", message, aliveAfter)
	}
	if elapsed < interval+timeout {
		t.Errorf("待つ時間より、早く閉じた: %v", elapsed)
	}
	// 時間の揺れを見込む。
	if limit := interval + timeout + 2*time.Second; elapsed > limit {
		t.Errorf("閉じるのが、遅い: %v(上限 %v)", elapsed, limit)
	}
}

// PS-03: 端末が、何も読み取らない(接続は、閉じられていない)場合も、閉じて、登録を解除する。
func TestStream_ClosesConnectionThatStopsReading(t *testing.T) {
	fx := newFixture(t)
	fx.handler.pingInterval, fx.handler.pingTimeout = 50*time.Millisecond, 200*time.Millisecond
	ctx := testContext(t)
	dial(t, ctx, startServer(t, fx)+"/api/stream?mark=mark-bob")
	fx.subscribe.waitSink(t, 0)
	fx.subscribe.waitCancelled(t)
}

// PS-03: ping に応え続ける接続は、メッセージがないまま、5分に当たる回数の ping の間、閉じない。
func TestStream_KeepsResponsiveConnection(t *testing.T) {
	fx := newFixture(t)
	const pings = int(5 * time.Minute / streamPingInterval)
	fx.handler.pingInterval, fx.handler.pingTimeout = 20*time.Millisecond, 5*time.Second
	ctx := testContext(t)

	enough := make(chan struct{})
	count := 0 // 読み取りの中だけで、呼ばれる
	conn, resp, err := websocket.Dial(ctx, startServer(t, fx)+"/api/stream?mark=mark-bob", &websocket.DialOptions{
		OnPingReceived: func(context.Context, []byte) bool {
			// 最後の回の後に、もう1度届くことで、最後の回の応答が、受け取られたことを確かめる。
			if count++; count == pings+1 {
				close(enough)
			}
			return true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	sink := fx.subscribe.waitSink(t, 0)

	read := make(chan error, 1)
	go func() {
		_, data, err := conn.Read(ctx)
		if err == nil && !strings.HasPrefix(string(data), `{"type":"message"`) {
			t.Errorf("知らないものが届いた: %s", data)
		}
		read <- err
	}()
	select {
	case <-enough:
	case err := <-read:
		t.Fatalf("応え続ける接続が、閉じられた: %v", err)
	}
	select {
	case <-fx.subscribe.cancelled:
		t.Fatal("応え続ける接続の登録が、解除された")
	default:
	}
	// 接続は、使える。
	sink.Deliver(inport.MessageOutput{PartnerID: "alice", Position: 1})
	if err := <-read; err != nil {
		t.Fatalf("ping の後のメッセージが、届かない: %v", err)
	}
}
