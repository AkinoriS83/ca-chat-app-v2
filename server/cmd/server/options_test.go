package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// クライアントの配布物を、同じオリジンで返す。
func TestStatic(t *testing.T) {
	a := startApp(t)
	if resp := a.browser().do(http.MethodGet, "/", "", nil); resp.status != 200 || resp.body != indexHTML {
		t.Errorf("配布物が返らない: %d %q", resp.status, resp.body)
	}
}

// 必ず指定する引数を、すべて指定した、最小の引数。
func baseArgs(extra ...string) []string {
	return append([]string{"-static", "/dist", "-guidance-dir", "/guidance", "-public-url", "http://localhost:8080"}, extra...)
}

func TestParseOptions(t *testing.T) {
	opts, err := parseOptions(baseArgs("-db", ":memory:"), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	// 既定では、自分自身を指すアドレスで待ち受ける(WS-D9)。
	if opts.addr != "127.0.0.1:8080" {
		t.Errorf("待ち受けるアドレスの既定が違う: %q", opts.addr)
	}
	if len(opts.allowedHosts) != 2 || opts.allowedHosts[0] != "localhost" || opts.allowedHosts[1] != "127.0.0.1" {
		t.Errorf("受け付ける名前の既定が違う: %v", opts.allowedHosts)
	}
	if opts.guidanceDir != "/guidance" || opts.publicURL != "http://localhost:8080" || opts.db != ":memory:" {
		t.Errorf("引数の読み取りが違う: %+v", opts)
	}

	opts, err = parseOptions(baseArgs("-addr", "0.0.0.0:8080", "-pg-url", "postgres://chat@db:5432/chat",
		"-pg-password-file", "/run/secrets/pg_password", "-allowed-hosts", "chat.test, localhost"), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.addr != "0.0.0.0:8080" || opts.db != "" || opts.pgURL != "postgres://chat@db:5432/chat" ||
		opts.pgPasswordFile != "/run/secrets/pg_password" || len(opts.allowedHosts) != 2 || opts.allowedHosts[0] != "chat.test" {
		t.Errorf("引数の読み取りが違う: %+v", opts)
	}

	for _, args := range [][]string{
		{},
		// 保管先は、どちらか一方だけを、指定する。
		baseArgs(),
		baseArgs("-db", ":memory:", "-pg-url", "postgres://chat@db:5432/chat", "-pg-password-file", "/f"),
		baseArgs("-pg-url", "postgres://chat@db:5432/chat"),
		baseArgs("-db", ":memory:", "-pg-password-file", "/f"),
		// 必ず指定する引数。
		{"-db", ":memory:", "-guidance-dir", "/guidance", "-public-url", "http://localhost:8080"},
		{"-db", ":memory:", "-static", "/dist", "-public-url", "http://localhost:8080"},
		{"-db", ":memory:", "-static", "/dist", "-guidance-dir", "/guidance"},
		baseArgs("-db", ":memory:", "-allowed-hosts", " , "),
		baseArgs("-db", ":memory:", "extra"),
		{"-unknown"},
	} {
		if _, err := parseOptions(args, io.Discard); err == nil {
			t.Errorf("引数 %v が、受け付けられた", args)
		}
	}
}

// パスワードのファイルを読めない場合は、理由を示して、起動を失敗させる。エラーの文面に、パスワードを含めない。
func TestOpenStores_PasswordFile(t *testing.T) {
	_, err := openStores(t.Context(), options{pgURL: "postgres://chat@db.invalid:5432/chat", pgPasswordFile: filepath.Join(t.TempDir(), "missing")})
	if err == nil || !strings.Contains(err.Error(), "-pg-password-file") {
		t.Errorf("読めないファイルの理由が、示されていない: %v", err)
	}

	// 読めた場合は、接続に進む。接続の指定を読めないため、失敗する。パスワードは、文面に現れない。
	file := filepath.Join(t.TempDir(), "pg-password")
	if err := os.WriteFile(file, []byte("password-in-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = openStores(t.Context(), options{pgURL: "postgres://chat@db:notaport/chat", pgPasswordFile: file})
	if err == nil {
		t.Fatal("読めない接続の指定が、受け付けられた")
	}
	if strings.Contains(err.Error(), "password-in-file") {
		t.Errorf("エラーの文面に、パスワードが含まれている: %v", err)
	}
}
