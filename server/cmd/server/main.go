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
	"sync"
	"syscall"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/argon2hasher"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/fileguidance"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/httpapi"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/interval"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/memdelivery"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/memlock"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/memratelimit"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/slogevents"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/adapter/sqlstore"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// options は、起動時の指定。now のほかは、命令の引数で受け取る。秘密は、引数に書かず、ファイルの場所で受け取る(SEC-6)。
type options struct {
	addr           string   // 待ち受けるアドレスと、ポートの番号
	db             string   // SQLite の保管の場所。ファイルの場所、または、:memory:。pgURL と、どちらか一方だけを指定する
	pgURL          string   // PostgreSQL の接続の指定。パスワードを、含めない
	pgPasswordFile string   // PostgreSQL のパスワードを置いたファイルの場所
	guidanceDir    string   // 案内を書き出す場所
	publicURL      string   // 案内の行き先に含める、アプリの場所
	static         string   // クライアントの配布物の置き場所
	allowedHosts   []string // 受け付ける名前(Host)

	// now は、現在の時刻を返す関数。引数では、受け取らない。main が、標準ライブラリの関数を入れ、
	// ハンドラーから保管までを通すテストが、進められる関数を入れる。
	now func() time.Time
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
	opts.now = time.Now

	// ログは、標準出力に書く。
	logger := slog.New(slog.NewTextHandler(stdout, nil))

	// 終了の合図(SIGINT、SIGTERM)を受けたら、止める。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	handler, sweep, advancePresence, cleanup, err := build(ctx, opts, logger)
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
	// 定期的な処理の入口を起動する。終了の合図で、終わる。
	var periodic sync.WaitGroup
	periodic.Go(func() { interval.Run(ctx, sweep, interval.Period, logger) })
	periodic.Go(func() { interval.RunPresence(ctx, advancePresence, interval.PresencePeriod) })
	periodicDone := make(chan struct{})
	go func() {
		defer close(periodicDone)
		periodic.Wait()
	}()
	logger.Info("起動した", "addr", listener.Addr().String(), "allowed_hosts", strings.Join(opts.allowedHosts, ","))

	code := 0
	select {
	case <-ctx.Done():
	case err := <-serveErr:
		logger.Error("待ち受けが、止まった", "error", err.Error())
		code = 1
	}

	// 新しい要求の受け付けと、定期的な処理をやめ、配信の接続を閉じ、保管先を閉じて、終わる。
	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	select {
	case <-periodicDone:
	case <-shutdownCtx.Done():
	}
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
	fs.StringVar(&opts.db, "db", "", "SQLite の保管の場所。ファイルの場所、または、:memory:。-pg-url と、どちらか一方だけを指定する")
	fs.StringVar(&opts.pgURL, "pg-url", "", "PostgreSQL の接続の指定(postgres://<利用者>@<名前>:<ポート>/<データベース>)。パスワードを、含めない")
	fs.StringVar(&opts.pgPasswordFile, "pg-password-file", "", "PostgreSQL のパスワードを置いたファイルの場所。-pg-url とともに、必ず指定する")
	fs.StringVar(&opts.guidanceDir, "guidance-dir", "", "案内を書き出す場所(必ず指定する)")
	fs.StringVar(&opts.publicURL, "public-url", "", "案内の行き先に含める、アプリの場所(必ず指定する)")
	fs.StringVar(&opts.static, "static", "", "クライアントの配布物の置き場所(必ず指定する)")
	fs.StringVar(&hosts, "allowed-hosts", "localhost,127.0.0.1", "受け付ける名前(Host)。コンマで区切る。ポートの番号は、含めない")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("余分な引数がある: %s", strings.Join(fs.Args(), " "))
	}
	switch {
	case opts.db == "" && opts.pgURL == "":
		return options{}, errors.New("-db と、-pg-url の、どちらも、指定していない")
	case opts.db != "" && opts.pgURL != "":
		return options{}, errors.New("-db と、-pg-url の、両方を、指定している。どちらか一方だけを、指定する")
	case opts.pgURL != "" && opts.pgPasswordFile == "":
		return options{}, errors.New("-pg-url とともに、-pg-password-file を、指定していない")
	case opts.pgURL == "" && opts.pgPasswordFile != "":
		return options{}, errors.New("-pg-password-file は、-pg-url とともに、指定する")
	}
	if opts.guidanceDir == "" {
		return options{}, errors.New("-guidance-dir を、指定していない")
	}
	if opts.publicURL == "" {
		return options{}, errors.New("-public-url を、指定していない")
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

// stores は、保管のアダプターを、出力ポートの型で受けたもの。
type stores struct {
	users         outport.UserDirectory
	accounts      outport.AccountStore
	applications  outport.ApplicationStore
	resets        outport.ResetStore
	changes       outport.ContactChangeStore
	sessions      outport.SessionStore
	messages      outport.MessageStore
	conversations outport.ConversationDirectory
	close         func() error
}

// openStores は、起動時の指定に応じて、2つの保管先の、どちらか一方だけを開く(ADR-0011)。
// 受け取る、保管のアダプターの型は、保管先に依らず、同じである(ADR-0016)。
func openStores(ctx context.Context, opts options) (stores, error) {
	var store *sqlstore.Store
	if opts.pgURL != "" {
		// パスワードは、ファイルから読み、接続の設定に入れる。末尾の改行は、除く。エラーの文面に、内容を含めない。
		raw, err := os.ReadFile(opts.pgPasswordFile)
		if err != nil {
			return stores{}, fmt.Errorf("-pg-password-file のファイルを、読めなかった: %w", err)
		}
		store, err = sqlstore.OpenPostgres(ctx, opts.pgURL, strings.TrimRight(string(raw), "\r\n"))
		if err != nil {
			return stores{}, err
		}
	} else {
		var err error
		store, err = sqlstore.OpenSQLite(ctx, opts.db)
		if err != nil {
			return stores{}, err
		}
	}
	return stores{users: store.Users(), accounts: store.Accounts(), applications: store.Applications(), resets: store.Resets(), changes: store.ContactChanges(), sessions: store.Sessions(), messages: store.Messages(), conversations: store.Conversations(), close: store.Close}, nil
}

// build は、部品を生成してつなぎ、要求を受け付ける口、定期的な処理の口(2つ)、後始末の関数を返す。
//
// 生成の順は、出力側のアダプター(保管、配信、排他、上限、秘密、案内、記録)、ユースケース、ハンドラーである。
// 入力側のアダプターには、ユースケースを、入力ポートの口として渡す。入力ポートの口を実装する型を、ここには、書かない。
// 定期的な処理の入口は、main が、戻り値の口を渡して、起動する。
// 後始末の関数は、配信の接続を閉じ、保管先を閉じる。
func build(ctx context.Context, opts options, logger *slog.Logger) (http.Handler, inport.Sweep, inport.AdvancePresence, func(context.Context) error, error) {
	// アダプターは、出力ポートの型として、ユースケースに渡す。
	st, err := openStores(ctx, opts)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var delivery outport.DeliveryRegistry = memdelivery.New()
	var locks outport.UserLock = memlock.New()
	var limiter outport.RateLimiter = memratelimit.New()
	var hasher outport.SecretHasher = argon2hasher.New()
	var guidance outport.GuidanceSender = fileguidance.New(opts.guidanceDir, opts.publicURL)
	var events outport.EventRecorder = slogevents.New(logger)
	now := opts.now

	handler := httpapi.New(httpapi.Config{
		RequestRegistration:   usecase.NewRequestRegistration(st.accounts, st.applications, limiter, guidance, events, now),
		CheckRegistration:     usecase.NewCheckRegistration(st.applications, now),
		CompleteRegistration:  usecase.NewCompleteRegistration(st.applications, st.accounts, limiter, hasher, events, now),
		RequestSecretReset:    usecase.NewRequestSecretReset(st.accounts, st.resets, locks, limiter, guidance, events, now),
		CheckSecretReset:      usecase.NewCheckSecretReset(st.resets, events, now),
		CompleteSecretReset:   usecase.NewCompleteSecretReset(st.resets, st.accounts, locks, limiter, hasher, delivery, st.conversations, events, now),
		ChangeSecret:          usecase.NewChangeSecret(st.sessions, st.accounts, locks, limiter, hasher, delivery, st.conversations, events, now),
		RequestContactChange:  usecase.NewRequestContactChange(st.sessions, st.accounts, st.changes, locks, limiter, hasher, guidance, events, now),
		CompleteContactChange: usecase.NewCompleteContactChange(st.sessions, st.accounts, st.changes, locks, events, now),
		EditProfile:           usecase.NewEditProfile(st.sessions, st.accounts, limiter, st.conversations, delivery, events, now),
		Login:                 usecase.NewLogin(st.accounts, st.sessions, locks, limiter, hasher, delivery, st.conversations, events, now),
		Logout:                usecase.NewLogout(st.sessions, delivery, st.conversations, events, now),
		CurrentSession:        usecase.NewCurrentSession(st.sessions, now),
		FindPartner:           usecase.NewFindPartner(st.sessions, st.users, limiter, events, now),
		SendMessage:           usecase.NewSendMessage(st.sessions, events, st.users, st.messages, delivery, limiter, now),
		ReadHistory:           usecase.NewReadHistory(st.sessions, events, st.users, st.messages, delivery, now),
		ListConversations:     usecase.NewListConversations(st.sessions, events, st.conversations, delivery, now),
		Subscribe:             usecase.NewSubscribe(st.sessions, events, delivery, st.conversations, now),
		StaticDir:             opts.static,
		AllowedHosts:          opts.allowedHosts,
		Logger:                logger,
	})
	var sweep inport.Sweep = usecase.NewSweep(st.sessions, st.applications, st.resets, st.changes, limiter, delivery, now)
	var advancePresence inport.AdvancePresence = usecase.NewAdvancePresence(delivery, st.conversations, events, now)

	cleanup := func(ctx context.Context) error {
		handler.Close(ctx)
		return st.close()
	}
	return handler, sweep, advancePresence, cleanup, nil
}
