# アプリと、検査のための、イメージの定義(ADR-0009)。
# イメージの版は、指定して固定する。「最新」を指す指定は、使わない(WS-28)。

# --- クライアントの依存物。ロックファイルの通りに導入する。クライアントの検査も、この段で実行する。
FROM node:26.15.0-bookworm-slim AS client-deps
WORKDIR /app
COPY client/package.json client/package-lock.json client/.npmrc ./
RUN npm ci --no-audit --no-fund
COPY client/ ./

# --- クライアントのビルド。配布物を、/app/dist に作る。
FROM client-deps AS client-build
RUN npm run build

# --- サーバーのビルド。C言語の実行環境に依らない実行ファイルを作る(ADR-0006)。
FROM golang:1.27.5-bookworm AS server-build
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./cmd/server \
 && mkdir /out/guidance

# --- 実行用。実行ファイルと、配布物だけを置く。追加の実行環境は、要らない。
FROM scratch AS runtime
COPY --from=server-build /out/server /server
COPY --from=client-build /app/dist /dist
# 案内の置き場所。管理者でない利用者が、書き込めるようにする(ADR-0014)。
COPY --from=server-build --chown=65532:65532 /out/guidance /guidance
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/server"]

# --- E2Eテスト用。Playwright の公式のイメージに、実行ファイル、配布物、e2e/ を置く。
FROM mcr.microsoft.com/playwright:v1.65.2-noble AS e2e
WORKDIR /e2e
COPY e2e/package.json e2e/package-lock.json e2e/.npmrc ./
RUN npm ci --no-audit --no-fund
COPY e2e/ ./
COPY --from=server-build /out/server /app/server
COPY --from=client-build /app/dist /app/dist
ENV CI=1
CMD ["npx", "playwright", "test"]
