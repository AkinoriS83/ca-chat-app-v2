// 命令 server は、部品を生成してつなぎ、サーバーを起動する(組み立て)。
//
// すべての層を import できる、ただ1つの箇所である。部品を生成してつなぐほかに、処理を持たない。
// 要求の処理、判定、問い合わせを、ここに書かない(ADR-0003「組み立て」)。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/fixeduser"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/httpapi"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/memdelivery"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlitestore"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// options は、起動時の指定。命令の引数で受け取る。環境ごとの値を置くファイルは、要らない(SEC-6)。
type options struct {
	addr         string   // 待ち受けるアドレスと、ポートの番号
	db           string   // 保管の場所。ファイルの場所、または、:memory:
	static       string   // クライアントの配布物の置き場所
	allowedHosts []string // 受け付ける名前(Host)
}

// shutdownTimeout は、停止のときに、処理中の要求と、配信の接続が終わるのを待つ時間。
const shutdownTimeout = 10 * time.Second

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}

	// ログは、標準出力に書く。
	logger := slog.New(slog.NewTextHandler(stdout, nil))

	// 終了の合図(SIGINT、SIGTERM)を受けたら、止める。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	handler, cleanup, err := build(ctx, opts, logger)
	if err != nil {
		logger.Error("起動できなかった", "error", err.Error())
		return 1
	}

	listener, err := net.Listen("tcp", opts.addr)
	if err != nil {
		logger.Error("待ち受けを始められなかった", "addr", opts.addr, "error", err.Error())
		_ = cleanup(context.Background())
		return 1
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(listener) }()
	logger.Info("起動した", "addr", listener.Addr().String(), "allowed_hosts", strings.Join(opts.allowedHosts, ","))

	code := 0
	select {
	case <-ctx.Done():
	case err := <-serveErr:
		logger.Error("待ち受けが、止まった", "error", err.Error())
		code = 1
	}

	// 新しい要求の受け付けをやめ、配信の接続を閉じ、保管先を閉じて、終わる。
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("受け付けを、止められなかった", "error", err.Error())
		code = 1
	}
	if err := cleanup(shutdownCtx); err != nil {
		logger.Error("後始末に失敗した", "error", err.Error())
		code = 1
	}
	logger.Info("停止した")
	return code
}

// parseOptions は、命令の引数を読む。
func parseOptions(args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts options
	var hosts string
	// 既定を、自分自身を指すアドレスにするのは、引数なしに起動した場合にも、端末の外から到達できる形にしないためである(WS-D9)。
	fs.StringVar(&opts.addr, "addr", "127.0.0.1:8080", "待ち受けるアドレスと、ポートの番号")
	fs.StringVar(&opts.db, "db", "", "保管の場所。ファイルの場所、または、:memory:(必ず指定する)")
	fs.StringVar(&opts.static, "static", "", "クライアントの配布物の置き場所(必ず指定する)")
	fs.StringVar(&hosts, "allowed-hosts", "localhost,127.0.0.1", "受け付ける名前(Host)。コンマで区切る。ポートの番号は、含めない")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("余分な引数がある: %s", strings.Join(fs.Args(), " "))
	}
	if opts.db == "" {
		return options{}, errors.New("-db を、指定していない")
	}
	if opts.static == "" {
		return options{}, errors.New("-static を、指定していない")
	}
	for _, host := range strings.Split(hosts, ",") {
		if host = strings.TrimSpace(host); host != "" {
			opts.allowedHosts = append(opts.allowedHosts, host)
		}
	}
	if len(opts.allowedHosts) == 0 {
		return options{}, errors.New("-allowed-hosts に、受け付ける名前がない")
	}
	return opts, nil
}

// build は、部品を生成してつなぎ、要求を受け付ける口と、後始末の関数を返す。
//
// 生成の順は、固定ユーザーのアダプター、保管のアダプター、配信のアダプター、ユースケース、ハンドラーである。
// ハンドラーには、ユースケースを、入力ポートの口として渡す。入力ポートの口を実装する型を、ここには、書かない。
// 後始末の関数は、配信の接続を閉じ、保管先を閉じる。
func build(ctx context.Context, opts options, logger *slog.Logger) (http.Handler, func(context.Context) error, error) {
	// アダプターは、出力ポートの型として、ユースケースに渡す。
	var users outport.UserDirectory = fixeduser.New() // 仮実装(WS-T1)
	store, err := sqlitestore.Open(ctx, opts.db)
	if err != nil {
		return nil, nil, err
	}
	var messages outport.MessageStore = store
	var delivery outport.DeliveryRegistry = memdelivery.New()

	handler := httpapi.New(httpapi.Config{
		ListUsers:    usecase.NewListUsers(users), // 仮実装(WS-T2、WS-T3)
		SendMessage:  usecase.NewSendMessage(users, messages, delivery),
		ReadHistory:  usecase.NewReadHistory(users, messages),
		Subscribe:    usecase.NewSubscribe(users, delivery),
		StaticDir:    opts.static,
		AllowedHosts: opts.allowedHosts,
		Logger:       logger,
	})

	cleanup := func(ctx context.Context) error {
		handler.Close(ctx)
		return store.Close()
	}
	return handler, cleanup, nil
}
