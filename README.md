# ca-chat-app-v2

Clean Architecture を実践して開発する、チャットアプリの雛形です。目的、機能スコープ、完了条件は、[企画書](docs/project-plan.md)にあります。

現在は、ウォーキングスケルトン(テキスト1on1チャットを、薄く貫通させたもの)が、動作検証と、完了の処理まで、済んでいます(2026-12-12)。今の構造は、[アーキテクチャ概要](docs/architecture.md)にあります。認証と、通信経路の暗号化は、ありません。ローカルの開発環境の中だけで、動かします(「手順」の「注意」)。

## 文書

| 文書 | 内容 |
|---|---|
| [docs/hypothesis.md](docs/hypothesis.md) | 仮説(構造を先に採用する理由、適用範囲、観察方法) |
| [docs/project-plan.md](docs/project-plan.md) | 企画書(目的、開発体制、機能スコープ、非機能要件の目標水準、完了条件、リスク) |
| [docs/use-cases.md](docs/use-cases.md) | ユースケース記述 |
| [docs/specs/walking-skeleton.md](docs/specs/walking-skeleton.md) | ウォーキングスケルトンの仕様(機能仕様、受け入れ基準、技術要素の決定の条件、後続に送る事項)。確定している |
| [docs/specs/registration-login.md](docs/specs/registration-login.md) | 登録とログインの仕様(フェーズ1の最初の機能スライス。UC-01〜UC-03、UC-08)。確定している |
| [docs/design/registration-login.md](docs/design/registration-login.md) | 登録とログインの詳細設計(これから、どう実装するか)。使い捨てであり、スライスの完了の処理で、削除する |
| [docs/adr/index.md](docs/adr/index.md) | ADRの一覧(番号、題、スライス、状態、効力、探すための語) |
| [docs/architecture.md](docs/architecture.md) | アーキテクチャ概要(今、コードが、どうなっているか)。配置、層とパッケージ、境界要素、経路、保管の定義、仮実装の箇所、レビューで確かめる事項 |
| [docs/observations.md](docs/observations.md) | 観察記録(構造の先行実装が、妨げになった箇所と、助けになった箇所)。発生の都度、追記する |
| [docs/completion-records.md](docs/completion-records.md) | スライスの完了時の記録(境界要素、パススルーなユースケースメソッド、構造の検査が検出した違反の数)。スライスの完了の処理で、追記する |
| [CLAUDE.md](CLAUDE.md) | AIへの常設の指示(開発の流れ、文書の役割、判断の基準) |
| [.claude/rules/specs.md](.claude/rules/specs.md) | 仕様を、書く・直す・レビューするときの、AIへの指示 |
| [.claude/rules/adr.md](.claude/rules/adr.md) | ADRを、書く・直す・レビューするときの、AIへの指示 |
| [.claude/rules/design.md](.claude/rules/design.md) | 詳細設計を、書く・直す・レビューするときの、AIへの指示 |

仕様(`docs/specs/`)と、詳細設計(`docs/design/`。使い捨てであり、スライスの完了の処理で、削除する)は、作った時点で、この表に加えます。ADR(`docs/adr/`)は、この表に列挙せず、ADRの一覧に加えます。ウォーキングスケルトンの詳細設計は、削除しました。リポジトリの履歴(`git log -- docs/design/walking-skeleton.md`)で参照できます。

## 配置

| 場所 | 内容 |
|---|---|
| `server/` | サーバー(Go)。層と、`import` してよいものは、[ADR-0003](docs/adr/0003-layer-composition.md) に、パッケージへの割り当ては、[アーキテクチャ概要](docs/architecture.md)にある |
| `client/` | クライアント(Svelte、TypeScript、Vite) |
| `e2e/` | E2Eテスト(Playwright) |
| `Dockerfile`、`compose.yaml` | アプリと、検査のための、コンテナの定義 |
| `Makefile`、`scripts/` | 検査とテストの、1つの手順 |
| `.github/workflows/` | プルリクエストに対して、検査とテストを実行する定義(GitHub Actions) |

## 手順

ビルド、起動、検査、テストは、すべて、コンテナの中で行います([ADR-0009](docs/adr/0009-dev-environment.md))。下の手順は、2026-12-11 に、開発者の端末(WSL2 の Ubuntu)で、AIが実行して確かめたものです。確かめていない点は、「確かめていないこと」に挙げます。

### 端末に要るもの

| 道具 | 確かめた版 |
|---|---|
| Docker(Docker Compose を含む) | Docker 29.9.3、Docker Compose v5.7.0 |
| GNU Make | 4.4.1 |
| Git、bash | — |

Go と、Node.js を、端末に導入する必要は、ありません。秘密(接続情報、鍵など)と、環境ごとの値を置くファイルも、要りません。

### 起動と停止

```sh
docker compose up --build -d    # ビルドして、起動する
docker compose logs -f app      # ログを見る
docker compose down             # 停止する。保管データは、残る
```

- 起動した後、ブラウザで、<http://localhost:8080> を開きます。
- 保管データ(メッセージ)は、Docker が管理するボリューム(`ca-chat-app-v2_chat-data`)にあり、停止して、起動し直しても、残ります。保管データを消すには、`docker compose down -v` を実行します。
- コードを変えた後は、`docker compose up --build -d` を、もう一度実行します。変更を即時に反映する仕組みは、ありません。

### 注意

- `compose.yaml` の、ポートの指定(`127.0.0.1:8080:8080`)を、変えないでください。アドレスを省くと、端末の、すべてのネットワークに公開されます。このアプリには、認証も、通信経路の暗号化もなく、利用者は、誰でも選べます(仕様 WS-D9、WS-T2)。
- サーバーは、要求が宛てた名前(Host)が、`localhost`、`127.0.0.1` でない要求を、拒否します([ADR-0005](docs/adr/0005-communication.md))。ほかの名前で開く場合は、サーバーの引数 `-allowed-hosts` に、その名前を加えます。

### 検査とテスト

```sh
make check
```

次を、この順に実行します。1つでも失敗すれば、そこで、失敗で終わります。それぞれは、`make <ターゲット>` で、単独でも実行できます。

| ターゲット | 内容 |
|---|---|
| `secrets` | 秘密を含めていないことの確認(gitleaks)。リポジトリの履歴と、作業中のファイル |
| `lockfiles` | 依存物の版を固定する、ロックファイルがあることの確認 |
| `server-lint` | サーバー: 書式(`gofmt`)、静的な検査(golangci-lint)、構造の検査(go-arch-lint) |
| `server-test` | サーバー: 自動テスト(`go test -race ./...`) |
| `client-check` | クライアント: 型の検査(svelte-check)、ESLint、自動テスト(Vitest) |
| `build` | イメージのビルド(クライアントの配布物と、サーバーの実行ファイル) |
| `external-refs` | 配布物が、外部のオリジンを指していないことの確認(`scripts/check-external-refs.sh`) |
| `e2e` | E2Eテスト(Playwright、Chromium)。テストごとに、サーバーを、インメモリデータベースで起動する |

- 初回は、イメージの取得と、依存物の導入のために、時間がかかります。
- 構造の検査の設定は、`server/.go-arch-lint.yml` に、標準ライブラリ(`net/http`、`database/sql`)の制限は、`server/.golangci.yml` にあります。パッケージを加えるときは、前者で、層を割り当てます。
- 検査とテストは、アプリを起動していなくても、実行できます。ポートを、端末に公開しません。

### プルリクエストでの検査とテスト

プルリクエストを作る、または、そのブランチにコミットを加えると、GitHub Actions が、`make check` を実行します(`.github/workflows/check.yml`)。実行する内容は、端末と同じで、`Makefile` と `compose.yaml` が定めます。

- 成功をマージの条件とするには、GitHub の、リポジトリの設定で、`main` に対する規則(Rulesets、または、Branch protection rules)を作り、必須の確認(Require status checks to pass)に、`check` を指定します。`check` は、1度実行された後に、選べるようになります。この設定は、リポジトリの中のファイルでは、行えません。
- GitHub の上で、`make check` の一通りが通ることを、2026-12-12 に、最初のプルリクエストで確かめました(ランナーは `ubuntu-26.04`。所要時間は、約4分)。必須の確認の設定は、AIは、確かめていません。

### 動作検証

開発者が、ブラウザで行います。確かめることは、[仕様](docs/specs/walking-skeleton.md)「動作検証」にあります。

- 「別々のブラウザ」は、別のブラウザ、または、通常のウィンドウと、シークレットウィンドウで表せます。利用者の選択は、端末(タブ)ごとに持つため、同じブラウザの、2つのタブで、別の利用者を選ぶこともできます。
- サーバーの停止と、起動し直しは、`docker compose stop app` と、`docker compose start app` で行います。

### 確かめていないこと

- Windows の側のブラウザから、`http://localhost:8080` で、アプリを開けること。WSL2 の側から、`curl` で応答を得られることまでを、確かめた([ADR-0009](docs/adr/0009-dev-environment.md)「確かめたこと、確かめていないこと」)。開けない場合も、ポートの指定は、緩めないでください。
- GNU Make の、ほかの版と、GNU Make でない `make` での動作。

## ライセンス

ソースコードは、MITライセンスでの公開を想定しています(企画書「目的」)。ライセンスの文面(`LICENSE`)は、まだ置いていません。
