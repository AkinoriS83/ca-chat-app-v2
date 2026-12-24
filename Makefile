# 検査とテストの、1つの手順(WS-36、ADR-0008)。
#
#   make check          すべてを、下の順に実行する。1つでも失敗すれば、そこで、失敗で終わる
#   make <ターゲット>    1つだけを実行する
#   make guidance       最新の案内(登録、秘密の再設定、連絡先の変更の、連絡先への案内)を示す。検査では、ない
#
# make は、端末で動き、それぞれの道具を、docker compose で、コンテナの中で実行する。
# 起動と停止は、docker compose の命令を、そのまま使う(README「手順」)。

COMPOSE := docker compose
ONCE    := $(COMPOSE) --profile check run --rm
BUILD   := $(COMPOSE) --profile check build

# ターゲットは、すべて、ファイルを作らない。ビルドの省略は、Docker のキャッシュに任せる。
.PHONY: check secrets lockfiles server-lint server-test client-check build external-refs e2e guidance
# 並行の実行(-j)を指定されても、順を変えない。
.NOTPARALLEL:

check: secrets lockfiles server-lint server-test client-check build external-refs e2e

# 秘密を含めないことの確認(WS-29)。リポジトリの履歴と、作業中のファイルを検査する。
secrets:
	$(ONCE) gitleaks git --no-banner --redact .
	$(ONCE) gitleaks dir --no-banner --redact .

# 依存物の版を固定する、ロックファイルがあることの確認(WS-28)。
lockfiles:
	test -s server/go.sum
	test -s client/package-lock.json
	test -s e2e/package-lock.json

# サーバー: 書式、静的な検査、構造の検査(WS-34)。
server-lint:
	$(ONCE) gofmt sh -c 'out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "書式が揃っていないファイル:"; echo "$$out"; exit 1; fi'
	$(ONCE) golangci-lint golangci-lint run ./...
	$(ONCE) go-arch-lint check --project-path /app

# サーバー: 自動テスト。保管のアダプターのテストは、同じテストを、SQLite と、PostgreSQL の、両方に対して行う(ADR-0011、ADR-0016)。
# テストのための PostgreSQL(postgres-test)は、go のサービスが、起動を待つ。終わった後に、成否に依らず、止めて、消す。
server-test:
	$(ONCE) go go test -race ./...; status=$$?; \
	$(COMPOSE) --profile check rm --stop --force --volumes postgres-test; \
	exit $$status

# クライアント: 型の検査、ESLint、自動テスト。
client-check:
	$(BUILD) client-check
	$(ONCE) client-check npm run check
	$(ONCE) client-check npm run lint
	$(ONCE) client-check npm run test

# イメージのビルド(クライアントの配布物と、サーバーの実行ファイル)。
build:
	$(BUILD) app external-refs e2e

# 配布物が、外部のオリジンを指していないことの確認(WS-28)。
external-refs: build
	$(ONCE) external-refs

# E2Eテスト。
e2e: build
	$(ONCE) e2e

# 最新の案内を示す。ローカルの開発環境では、案内を、アプリのコンテナのボリュームに、ファイルとして書き出す(ADR-0014)。
guidance:
	@$(COMPOSE) --profile tools run --rm guidance
