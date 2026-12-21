# ca-chat-app-v2

Clean Architecture を実践して開発する、チャットアプリの雛形です。目的、機能スコープ、完了条件は、[企画書](docs/project-plan.md)にあります。

現在は、ウォーキングスケルトン(テキスト1on1チャットを、薄く貫通させたもの。2026-12-12)と、フェーズ1の機能スライスのうち、登録とログイン(2026-12-15)と、多言語対応(画面と案内を、日本語と英語で示す。2026-12-17)と、会話の一覧と履歴(会話の一覧と、履歴を過去へ遡ること。2026-12-18)と、切断からの復帰(通信が切れた後に、操作なしに復帰すること。送信の頻度の上限。サーバーが異常終了しても、完了した送信を失わないこと。2026-12-21)が、開発者の動作検証と、完了の処理まで、済んでいます。続いて、クライアントの状態と手順(`client/src/chat/`)を、関心ごとのファイルに分けました(スライスに属さない変更。振る舞いは、変えていない。2026-12-21)。今の構造は、[アーキテクチャ概要](docs/architecture.md)にあります。通信経路の暗号化は、ありません。ローカルの開発環境の中だけで、動かします(「手順」の「注意」)。

## 文書

| 文書 | 内容 |
|---|---|
| [docs/hypothesis.md](docs/hypothesis.md) | 仮説(構造を先に採用する理由、適用範囲、観察方法) |
| [docs/project-plan.md](docs/project-plan.md) | 企画書(目的、開発体制、機能スコープ、非機能要件の目標水準、完了条件、リスク) |
| [docs/use-cases.md](docs/use-cases.md) | ユースケース記述 |
| [docs/specs/walking-skeleton.md](docs/specs/walking-skeleton.md) | ウォーキングスケルトンの仕様(機能仕様、受け入れ基準、技術要素の決定の条件、後続に送る事項)。確定している |
| [docs/specs/registration-login.md](docs/specs/registration-login.md) | 登録とログインの仕様(フェーズ1の最初の機能スライス。UC-01〜UC-03、UC-08)。確定している |
| [docs/specs/multilingual.md](docs/specs/multilingual.md) | 多言語対応の仕様(フェーズ1の機能スライス。UC-36、R-7)。確定している |
| [docs/specs/conversation-list-history.md](docs/specs/conversation-list-history.md) | 会話の一覧と履歴の仕様(フェーズ1の機能スライス。UC-10、UC-11 基本フロー 3)。確定している |
| [docs/specs/reconnection.md](docs/specs/reconnection.md) | 切断からの復帰の仕様(フェーズ1の機能スライス。UC-13、UC-09 E2、OPS-2)。確定している |
| [docs/adr/index.md](docs/adr/index.md) | ADRの一覧(番号、題、スライス、状態、効力、探すための語) |
| [docs/architecture.md](docs/architecture.md) | アーキテクチャ概要(今、コードが、どうなっているか)。配置、層とパッケージ、境界要素、経路、保管の定義、仮実装の箇所、レビューで確かめる事項 |
| [docs/personal-data.md](docs/personal-data.md) | 取得する個人データの一覧(項目、用途、保管先)。雛形の利用者が、プライバシーポリシーを作る材料とする |
| [docs/observations.md](docs/observations.md) | 観察記録(構造の先行実装が、妨げになった箇所と、助けになった箇所)。発生の都度、追記する |
| [docs/completion-records.md](docs/completion-records.md) | スライスの完了時の記録(境界要素、パススルーなユースケースメソッド、構造の検査が検出した違反の数)。スライスの完了の処理で、追記する |
| [CLAUDE.md](CLAUDE.md) | AIへの常設の指示(開発の流れ、文書の役割、判断の基準) |
| [.claude/rules/specs.md](.claude/rules/specs.md) | 仕様を、書く・直す・レビューするときの、AIへの指示 |
| [.claude/rules/adr.md](.claude/rules/adr.md) | ADRを、書く・直す・レビューするときの、AIへの指示 |
| [.claude/rules/design.md](.claude/rules/design.md) | 詳細設計を、書く・直す・レビューするときの、AIへの指示 |
| [.claude/skills/slice/SKILL.md](.claude/skills/slice/SKILL.md) | 機能スライスの開発の流れを、セクション(仕様、ADR、詳細設計、実装、レビュー、完了の処理、PRなど)ごとに行う、AIへの指示。開発者が、Claude Code で、`/slice <セクション>` と入力して呼ぶ |

仕様(`docs/specs/`)と、詳細設計(`docs/design/`。使い捨てであり、スライスの完了の処理で、削除する)は、作った時点で、この表に加えます。ADR(`docs/adr/`)は、この表に列挙せず、ADRの一覧に加えます。ウォーキングスケルトン、登録とログイン、多言語対応、会話の一覧と履歴、切断からの復帰と、クライアントの状態と手順の分割(スライスに属さない変更)の詳細設計は、削除しました。リポジトリの履歴(`git log -- docs/design/`)で参照できます。

## 配置

| 場所 | 内容 |
|---|---|
| `server/` | サーバー(Go)。層と、`import` してよいものは、[ADR-0003](docs/adr/0003-layer-composition.md) に、パッケージへの割り当ては、[アーキテクチャ概要](docs/architecture.md)にある |
| `client/` | クライアント(Svelte、TypeScript、Vite) |
| `e2e/` | E2Eテスト(Playwright) |
| `Dockerfile`、`compose.yaml` | アプリと、検査のための、コンテナの定義 |
| `Makefile`、`scripts/` | 検査とテストの、1つの手順。最新の案内を示すターゲット。パスワードのファイルを作るスクリプト |
| `.env.sample` | 環境ファイル(`.env`)の見本。パスワードのファイルの場所だけを書く |
| `.github/workflows/` | プルリクエストに対して、検査とテストを実行する定義(`check.yml`)と、開発の流れのセクションをつなぐ定義(`relay.yml`、`relay-section.yml`)。GitHub Actions |
| `.github/relay/` | セクションをつなぐ仕組み(リレー)の、手順と設定 |

## 手順

ビルド、起動、検査、テストは、すべて、コンテナの中で行います([ADR-0009](docs/adr/0009-dev-environment.md)、[ADR-0011](docs/adr/0011-runtime-store.md))。下の手順は、2026-12-14 に、開発者の端末(WSL2 の Ubuntu)で、AIが実行して確かめたものです。確かめていない点は、「確かめていないこと」に挙げます。

### 端末に要るもの

| 道具 | 確かめた版 |
|---|---|
| Docker(Docker Compose を含む) | Docker 29.9.3、Docker Compose v5.7.0 |
| GNU Make | 4.4.1 |
| Git、bash | — |

Go、Node.js、PostgreSQL を、端末に導入する必要は、ありません。

### 端末を用意する

起動にも、検査とテストにも、PostgreSQL のパスワードのファイルと、その場所を書いた環境ファイルが要ります。最初に、1度だけ、作ります。用意していない端末では、`docker compose` と `make check` が、理由を示して、失敗します。

```sh
sh scripts/new-pg-password.sh "$HOME/.config/ca-chat-app-v2/pg-password"   # パスワードを、乱数から作る
cp .env.sample .env                                                        # 場所を書いた、環境ファイル
```

- パスワードのファイルは、リポジトリの外に置きます。場所を変える場合は、`.env` の `CHAT_PG_PASSWORD_FILE` を、合わせて直します。`.env` が持つのは、場所だけであり、リポジトリには、含めません(`.gitignore`)。
- スクリプトは、置くディレクトリを、利用者だけが入れる許可(700)で作り、ファイルを、ほかの利用者も読める許可(644)にします。コンテナの中の利用者が、読むためです。端末の、ほかの利用者からは、ディレクトリの許可で守ります。
- パスワードは、ローカルの開発環境に限る値です。ほかの環境では、使いません。
- **パスワードを替える**: PostgreSQL が、パスワードを設定するのは、保管データを、初めて作るときだけです。ファイルの値だけを替えると、既にある保管データに、接続できなくなります。替えるときは、保管データを消します(登録した利用者と、メッセージは、消えます)。

  ```sh
  docker compose down
  docker volume rm ca-chat-app-v2_chat-pgdata
  rm "$HOME/.config/ca-chat-app-v2/pg-password"
  sh scripts/new-pg-password.sh "$HOME/.config/ca-chat-app-v2/pg-password"
  ```


### 起動と停止

```sh
docker compose up --build -d    # ビルドして、起動する
docker compose logs -f app      # ログを見る
docker compose down             # 停止する。保管データは、残る
```

- アプリのコンテナ(`app`)と、PostgreSQL のコンテナ(`db`)が、動きます。アプリは、PostgreSQL が、接続を受け付けてから、起動します。
- 起動した後、ブラウザで、<http://localhost:8080> を開くと、ログインの画面が示されます。あらかじめ用意した利用者は、ありません。「登録の申し込みへ」から、登録します(「案内を読む」)。
- 保管データ(利用者、ログイン状態、メッセージ)は、Docker が管理するボリューム(`ca-chat-app-v2_chat-pgdata`)にあり、停止して、起動し直しても、残ります。保管データと、案内だけを消すには、停止した後に、`docker volume rm ca-chat-app-v2_chat-pgdata ca-chat-app-v2_chat-guidance` を実行します。`docker compose down -v` は、検査のための、依存物のキャッシュも、消します。
- コードを変えた後は、`docker compose up --build -d` を、もう一度実行します。変更を即時に反映する仕組みは、ありません。

### 案内を読む

登録の申し込みを受け付けると、アプリは、連絡先への案内を、メールとしては送らず、アプリのコンテナのボリューム(`ca-chat-app-v2_chat-guidance`)に、ファイルとして書き出します([ADR-0014](docs/adr/0014-guidance-delivery.md))。開発者は、最新の1通を、次の命令で読みます。

```sh
make guidance
```

- 案内は、宛先(`To: `)、件名(`Subject: `)、本文の順です。件名と本文は、申し込んだ画面の表示言語(日本語か英語)で書かれます。
- 示された行き先(`http://localhost:8080/#register=…`)を、ブラウザで開くと、登録の入力の画面になります。申し込んだブラウザと、別のブラウザで開いても、構いません。
- 登録済みの連絡先で申し込んだ場合は、行き先のない、登録済みであることを伝える案内が、書き出されます。
- 案内は、確認のための資格と、連絡先を含み、システムは、消しません。消すには、停止した後に、`docker volume rm ca-chat-app-v2_chat-guidance` を実行します。

### 注意

- `compose.yaml` の、ポートの指定(`127.0.0.1:8080:8080`)を、変えないでください。アドレスを省くと、端末の、すべてのネットワークに公開されます。このアプリには、通信経路の暗号化がなく、秘密と、ログイン状態を示す資格が、そのまま通ります(仕様 WS-D9、SEC-2)。
- `compose.yaml` の、PostgreSQL(`db`、`postgres-test`)に、ポートの公開(`ports`)を、加えないでください。保管データは、コンテナの中の道具(`docker compose exec db psql -U chat -d chat`)で、確かめられます。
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
| `server-test` | サーバー: 自動テスト(`go test -race ./...`)。保管のアダプターのテストは、同じテストを、SQLite と、テストのための PostgreSQL(保管データは、メモリの上)の、両方に対して行う([ADR-0016](docs/adr/0016-store-adapter-composition.md))。終わった後に、テストのための PostgreSQL を、止めて、消す |
| `client-check` | クライアント: 型の検査(svelte-check)、ESLint、自動テスト(Vitest) |
| `build` | イメージのビルド(クライアントの配布物と、サーバーの実行ファイル) |
| `external-refs` | 配布物が、外部のオリジンを指していないことの確認(`scripts/check-external-refs.sh`) |
| `e2e` | E2Eテスト(Playwright、Chromium)。すべてのテストを、2つの表示言語(ブラウザの言語の設定が `ja-JP` の組と、`en-US` の組)で実行する。テストごとに、サーバーを、インメモリデータベース(SQLite)と、一時的な案内の場所で起動する。並行して動かす数は、4までである |

- 初回は、イメージの取得と、依存物の導入のために、時間がかかります。
- 構造の検査の設定は、`server/.go-arch-lint.yml` に、`import` の制限(`net/http`、`database/sql`、`golang.org/x/crypto`)は、`server/.golangci.yml` にあります。パッケージを加えるときは、前者で、層を割り当てます。
- 検査とテストは、アプリを起動していなくても、実行できます。ポートを、端末に公開しません。動作検証の保管データは、使いません。
- 所要時間は、2026-12-18 に、開発者の端末(メモリ 4 GB)で、キャッシュのある状態で、`make check` の全体が、約1分30秒(87秒。サーバーの自動テストは、前の結果のキャッシュを使った)、うち `make e2e` のテストの実行(60件)が、約23秒でした。切断からの復帰で、E2Eテストを延ばした後は、2026-12-21 に、リレーのランナー(GitHub Actions。処理装置 4、メモリ 16 GB)で、キャッシュのある状態で、全体が76秒、うち `make e2e` のテストの実行(60件)が、約30秒でした(開発者の端末と、キャッシュのない状態では、測っていません)。

### プルリクエストでの検査とテスト

プルリクエストを作る、または、そのブランチにコミットを加えると、GitHub Actions が、`make check` を実行します(`.github/workflows/check.yml`)。実行する内容は、端末と同じで、`Makefile` と `compose.yaml` が定めます。

- 成功をマージの条件とするには、GitHub の、リポジトリの設定で、`main` に対する規則(Rulesets、または、Branch protection rules)を作り、必須の確認(Require status checks to pass)に、`check` を指定します。`check` は、1度実行された後に、選べるようになります。この設定は、リポジトリの中のファイルでは、行えません。
- 変更が、文書(`.md`)だけのプルリクエストでは、`make check` に替えて、秘密を含めないことの確認(`make secrets`)だけを実行します(開発者の判断、2026-12-15)。この場合も、`check` は、成功で終わるため、必須の確認を満たします。`.md` でないファイルを、1つでも変えたプルリクエストでは、`make check` の全体を実行します。
- 検査の定義は、`make check` の前に、その実行に限るパスワードのファイルと、環境ファイルを作ります([ADR-0011](docs/adr/0011-runtime-store.md)「開発環境」)。
- GitHub の上で、`make check` の一通りが通ることを、2026-12-12 に、最初のプルリクエストで確かめました(ランナーは `ubuntu-26.04`。所要時間は、約4分)。PostgreSQL を加えた後の定義は、まだ、GitHub の上では、確かめていません。必須の確認の設定は、AIは、確かめていません。

### セクションをつなぐ仕組み(リレー)

開発の流れのセクション([.claude/skills/slice/SKILL.md](.claude/skills/slice/SKILL.md))のうち、仕様作成から、Draft のプルリクエストの作成までを、GitHub Actions の上で、順につなぎます(開発者の判断、2026-12-18。仕様作成と、ADR作成を加えたのは、開発者の判断、2026-12-21)。定義は、`.github/workflows/relay.yml` と `relay-section.yml`、手順と設定は、`.github/relay/` です。使わない場合は、準備も、何も要りません。

動作検証、完了の処理(`/slice finish`)、マージは、含みません。開発者が、手元で行います。

| ジョブ | 行うこと |
|---|---|
| spec | `main` から、`/slice spec <対象>` を行う。セッションが作ったブランチ(`feature/<名前>`)を、プッシュする。後のジョブは、このブランチで行う |
| adr、design | `/slice adr`、`/slice design` を、それぞれ、1つのセッションで行い、コミットを、スライスのブランチへプッシュする。起こすADRがない場合、adr は、コミットせず、review-adr と revise-adr は、行わない |
| review-spec、review-adr、review-design、review-implement | `/slice review <工程>` を行う。報告は、実行の記録(ジョブの要約)に載る。コミットしない |
| revise-spec、revise-adr、revise-design、revise-implement | レビューに続けて、**開発者の承認を待つ**。承認のコメントを、開発者の判断として、レビューの報告とともに、`/slice revise` に渡し、プッシュする(下の「レビューの指摘に、判断を示す」) |
| implement | 詳細設計の「実装の順序」の手順ごとに、新しいセッションで、`/slice implement next` を行う。残っている手順がなくなったら、コミットを、まとめてプッシュする |
| pr | Draft のプルリクエストを作る(`/slice pr`) |

- 順は、spec → review-spec → revise-spec → adr → review-adr → revise-adr → design → review-design → revise-design → implement → review-implement → revise-implement → pr です。
- 仕様を確定とするのは、revise-spec の前の承認のコメントです(`1、3 を反映。確定とする`、指摘を反映しない場合は、`確定` など)。確定としないまま進むと、adr のセッションが、仕様が案であることを報告して、止まります(`/slice adr` の定め)。
- implement と、コミットを作った revise-implement のジョブは、セッションの後に、`make check` を実行します。ジョブの資格(`GITHUB_TOKEN`)によるプッシュは、ほかのワークフロー(プルリクエストでの検査)を起こさない、という前提に立つためです。この前提は、2026-12-18 の時点で、文書でも、このリポジトリの実行でも、確かめていません。
- セッションに添える指示(`.github/relay/system-prompt.md`)は、リレーが起こしたことと、報告の最後の行に、進めるかどうか(`RELAY: continue`、`RELAY: next`、`RELAY: stop`)を書くことだけです。セクションの指示と、規則は、手元のセッションと同じものを読みます。

2026-12-18 の時点で、このリポジトリのリレーは、GitHub Actions の上では、実行して確かめていません(ワークフローは、`main` にある場合にだけ、起こせます)。確かめたのは、ワークフローの文法の検査(actionlint 1.7.12。ランナーの名前 `ubuntu-26.04` を知らないという指摘だけが出る)と、手順(`.github/relay/relay.sh`)を、Claude Code と `gh` の代わりに、決まった結果を返すスクリプトを置いて、開発者の端末で実行することです。本節の手順は、最初の実行で確かめて、直します。2026-12-21 に加えた、仕様作成と、ADR作成の分(spec から revise-adr まで)も、GitHub Actions の上では、実行して確かめていません。確かめたのは、手順(`relay.sh` の `plan` と `run`)を、同じく、決まった結果を返すスクリプトを置いて実行することと、ワークフローが、YAML として読めることです。ワークフローの文法の検査(actionlint)は、行っていません。

#### 準備(GitHub の側の設定)

設定は、GitHub の側にあり、リポジトリを複製しても、引き継がれません。

1. **Claude の資格を、秘密に登録する。** 開発者の端末で、`claude setup-token` を実行し、表示された値を、リポジトリの秘密 `CLAUDE_CODE_OAUTH_TOKEN` に登録する(Settings → Secrets and variables → Actions → New repository secret。または、`gh secret set CLAUDE_CODE_OAUTH_TOKEN` を実行し、求められたところに、値を貼り付ける)。値を、コマンドの引数、ファイル、チャットに、書かない。資格は、契約している利用の枠で認証し、1年で切れる(Claude Code Docs「Authentication」。2026-12-18 に、AIが、ページの要約を通して読んだ)。
2. **環境を5つ作り、承認する者を設定する。** Settings → Environments → New environment で、次の5つを作り、それぞれの Required reviewers に、自分を加える。Prevent self-review は、有効にしない(起こした本人が、承認するため)。設定がない場合、その環境を使うリレーは、始まりません。

   | 環境 | 使うところ |
   |---|---|
   | `relay-step` | 止めるモード(`step`)で、2つめからのセクションの前 |
   | `relay-revise-spec` | 仕様のレビューの指摘の反映の前(モードに依らない)。仕様の確定も、ここで示す |
   | `relay-revise-adr` | ADRのレビューの指摘の反映の前(モードに依らない) |
   | `relay-revise-design` | 詳細設計のレビューの指摘の反映の前(モードに依らない) |
   | `relay-revise-implement` | 実装のレビューの指摘の反映の前(モードに依らない) |

3. **ワークフローに、プルリクエストの作成を許す**(pr のセクションで使う)。Settings → Actions → General → Workflow permissions で、Allow GitHub Actions to create and approve pull requests を有効にする。有効にしない場合は、pr のジョブが失敗します。そのときは、手元で、`/slice pr` を呼びます。

#### 起こす

GitHub の画面(Actions → Relay → Run workflow)か、次のコマンドで起こします。`main` から起こします。仕様作成から起こす場合は、対象(`target`)を指定します。ブランチは、仕様作成のセクションが、その時点の `main` から作ります。途中のセクションから起こす場合は、スライスのブランチ(`feature/<名前>`)を、その前のセクションまで済ませて、プッシュしてから、ブランチ(`branch`)を指定します。

```sh
# 仕様作成から、止めるモードで
gh workflow run relay.yml --ref main -f target="UC-05 profile"

# 詳細設計作成から、止めるモードで
gh workflow run relay.yml --ref main -f branch=feature/profile -f from=design

# 実装から、止めないモードで
gh workflow run relay.yml --ref main -f branch=feature/profile -f from=implement -f mode=nonstop
```

| 入力 | 内容 |
|---|---|
| `target` | `from` が `spec` の場合に指定する。`/slice spec` に渡す、対象のユースケースと、スライスの名前(英数字と、空白、`_`、`-`。例: `UC-05 profile`) |
| `branch` | `from` が `spec` でない場合に指定する。スライスのブランチ(`feature/<名前>`) |
| `from` | 始めるセクション(`spec`、`review-spec`、`adr`、`review-adr`、`design`、`review-design`、`implement`、`review-implement`、`pr`)。既定は、`spec` |
| `mode` | `step`(既定。2つめからのセクションの前に、承認を待つ)か、`nonstop`(指摘の反映の前だけで、承認を待つ) |
| `models` | モデルと effort の上書き(下の「モデル」) |
| `artifact` | セッションの流れを、artifact として保存する(既定は、保存しない) |

リレーは、同時に、1つだけ進みます。承認を待っている実行がある間、次の実行は、始まりません。

#### レビューの指摘に、判断を示す

レビューのジョブが終わると、指摘の反映のジョブが、承認を待ちます(実行の画面の Review deployments)。

1. レビューの報告(レビューのジョブの要約)を読む。
2. Review deployments で、環境(`relay-revise-<工程>`。工程は、`spec`、`adr`、`design`、`implement`)を選び、**コメントの欄に、`/slice revise` に渡す判断を書いて**、承認する(Approve and deploy)。書き方は、手元の `/slice revise` の引数と同じである(例: `1、3 を反映。5 は案B`。`すべて、勧める案の通り` のように、まとめて選んでもよい)。

| 操作 | 進み方 |
|---|---|
| コメントを書いて、承認する | コメントを、開発者の判断として、指摘を反映し、プッシュして、次のセクションに進む |
| コメントを書かずに、承認する | 指摘の反映を行わずに、次のセクションに進む(仕様は、案のまま残るため、adr で止まる) |
| 退ける(Reject) | そこで止まる。手元で、ブランチを取得して直し(`/slice revise` に、レビューの報告を渡す、など)、プッシュしてから、続きのセクションを `from` に指定して、起こし直す |

- 指摘の反映は、レビューとは、別のセッションです(間に、承認を待つためです)。反映のセッションは、レビューの報告と、指摘が挙げる箇所を、読み直します。
- 承認のコメントは、実行ごとの承認の記録(`GET /repos/{owner}/{repo}/actions/runs/{run_id}/approvals`)から読みます。記録が、状態、コメント、環境、承認した者を持つことは、GitHub Docs「REST API endpoints for workflow runs」で確かめました(2026-12-18 に、AIが、ページを取得して読んだ)。記録は、時刻を持たず、並びの順も、定めがないため、工程ごとに、環境を分けています。同じ環境に、異なるコメントの記録が複数ある場合(実行をやり直した場合など)は、見分けられないため、止まります。`from` に、その工程のレビューを指定して、起こし直します。
- コメントの長さの上限は、文書では、確かめられませんでした。長い判断を示す場合は、退けて、手元で `/slice revise` を呼びます。
- 承認のコメントは、実行の記録(ジョブの要約)に、そのまま載ります。

#### 進み方と、止まったとき

- セッションの報告と、セッションごとの消費の量(費用の目安、ターン、時間、トークン、モデルごとの内訳、ツールの呼び出しの数、使用率)は、実行の記録(ジョブの要約)に載ります。リポジトリは、公開しているため、実行の記録は、誰でも読めます。
- 止めるモードでは、セクションの前で、承認を待ちます。プッシュされたコミットと、報告を確かめて、承認します。直す場合は、承認の前に、ブランチに、コミットを加えます。
- 次の場合は、ジョブが失敗し、後のセクションに進みません。セッションが、進めないと報告した(「行う前に、止める」に当たる点がある、など)。セッションが、エラーで終わった。コミットしていない変更が残った。セッションの後の `make check` が失敗した。
- 止まった場合にも、作られたコミットは、プッシュされています。ブランチと報告を確かめ、手元で直してから、続きのセクションを `from` に指定して、起こし直します。失敗したジョブの再実行(Re-run failed jobs)は、プッシュされたコミットの上で、同じセクションを、もう一度行うことになるため、使いません。
- implement のジョブは、セッションを、手順の数だけ起こします。ジョブを取り消した場合にも、済んだ手順のコミットは、プッシュします。`from` に `implement` を指定して起こし直すと、コミットがない手順から、続きます。
- セッションには、背景の実行を、使わせません(環境変数 `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS`)。終了の通知で、報告の後に会話が続き、最後の結果が、報告でなくなるためです。
- `artifact` を指定した場合は、セッションの流れ(セッションが読んだファイルと、コマンドの出力を含む)と報告を、ジョブごとに、7日間保存します。artifact は、GitHub のアカウントがあれば、誰でも取得でき、ログと異なり、秘密が伏せられません。保存したときは、取得して中身を確かめ、Claude の資格が含まれていれば、artifact を削除し、資格を無効にして、作り直します。
- pr まで終わった後は、手元で、ブランチを取得し、動作検証、`/slice finish`、プッシュ、`/slice pr` の順に進めます。

#### モデル

セクションごとのモデルと effort は、`.github/relay/config.json` にあります(開発者の判断、2026-12-18。`spec`、`adr` と、`default` のモデルは、開発者の判断、2026-12-21)。`sections` にないセクションは、`default`(Opus 5.5、high)を使います。

| セクション | モデル | effort |
|---|---|---|
| `spec` | Fable 5.2 | high |
| `adr` | Fable 5.2 | high |
| `design` | Fable 5.2 | high |
| `implement` | Opus 5.5 | medium |
| `review` | Fable 5.2 | high |
| `revise` | Fable 5.2 | high |
| `pr` | Sonnet 5.5 | medium |

- 起こすときに、`models` で上書きできます。`<名前>=<モデル>:<effort>` を、空白で区切って並べます(例: `implement=claude-fable-5-2:high default=:medium`)。モデルか、effort の一方は、省けます。`default=` は、すべてのセクションに当たります。
- spec、adr、design、review では、サブエージェントを起こすツール(`Agent`、`Task`、`Workflow`)を、使わせません(`disallowed_tools`。消費の量を、数倍にしうるため。起こすときには、上書きできません)。
- 導入する Claude Code の版(`claude_code_version`)は、開発者の手元の版(2.1.348。2026-12-18)に合わせてあります。手で改めます。
- セッションの、許可の方式(`permission_mode`)は、`auto` です(操作ごとに、別のモデルが、行ってよいかを判定する)。対応するモデルは、Claude Code Docs「Permission modes」に、Opus 4.6 以降、Sonnet 4.6 以降、Haiku 5.5、Fable とあります(2026-12-18 に、AIが、ページの要約を通して読んだ)。対応しないモデルを指定すると、承認が要る操作が退けられ、セクションが止まります。
- `timezone` は、開発者の判断に添える日付を求めるための、時間帯です。

#### 留意点

- リレーのワークフローは、秘密(Claude の資格)を使い、スライスのブランチへ書き込みます。起こせるのは、リポジトリに書き込める者だけです。プルリクエストでの検査(`check.yml`)には、秘密も、書き込む権限も、加えていません。
- セッションには、リポジトリへ書き込む資格を、渡しません。プッシュは、セッションの後に、別のステップが、`feature/<名前>` のブランチにだけ、強制せずに行います。pr のセクションにだけ、プルリクエストを書き込める資格を渡します。
- セッションの環境には、Claude の資格があります。セッションが実行するテストと、依存物のコードも、この資格を読めます。漏れた疑いがある場合は、資格を無効にして、作り直し、秘密を登録し直します。
- ランナーの上でも、検査とテストのために、サーバーと保管先が、コンテナの中で起動します。プルリクエストでの検査と同じく、ポートを公開せず、ランナーは、ジョブの終わりに破棄されます。

### 動作検証

開発者が、ブラウザで行います。確かめることは、[切断からの復帰の仕様](docs/specs/reconnection.md)「動作検証」にあります。

- 「別のブラウザ」は、別のブラウザ、または、通常のウィンドウと、シークレットウィンドウで表せます。ログイン状態は、ブラウザごとに1つであり、同じブラウザのタブは、同じログイン状態を使います。
- 案内は、`make guidance` で読みます(「案内を読む」)。
- サーバーの停止と、起動し直しは、`docker compose stop app` と、`docker compose start app` で行います。ログイン状態は、起動し直した後も、残ります。
- サーバーのプロセスを、終了させずに止めるには、`docker compose pause app` を、動かし直すには、`docker compose unpause app` を実行します。止めている間、配信の接続は、閉じられないまま、届かなくなります。
- プロセスを、後始末をさせずに止めるには、`docker compose kill app` を、起動し直すには、`docker compose start app` を実行します。保管先のプロセスは、`app` を `db` に替えて、同じく行います。保管データは、残ります。完了が示された直後に止めることは、手動の操作では、難しいため、スクリプトで確かめました([ADR-0023](docs/adr/0023-store-durability.md)「確かめたこと、確かめていないこと」)。
- 1つのタブの通信だけを断つには、そのタブで、ブラウザの開発者用の道具を開き、通信を断つ機能(Chromium 系のブラウザでは、Network のパネルの、通信の状態を選ぶ欄)を使います。そのタブだけに効き、開いている配信の接続も切れて、切断の表示が現れることを、2026-12-21 に、開発者が、動作検証で確かめました。
- 続けて61件を送るには、下の「101件のメッセージを用意する」の手順 1、2 で、`count` を `59` に替えて実行し(手順 1 の1件と合わせて、60件)、続けて、1分のうちに、画面から1件を送ります。上限は、直前の1分に送ったものを、すべて数えます。手順 1 の送信から、1分を過ぎていた場合は、画面からの1件は、受け付けられ、続く1件が、拒否されます。1分を置くと、送り直せます。
- 頻度の上限を数える値は、アプリのメモリの中にあり、アプリを起動し直すと、消えます([ADR-0015](docs/adr/0015-rate-limit.md))。
- アプリから見える送信元は、ブラウザに依らず、Docker の中継のアドレス(確かめた時点では、`172.20.0.1`)になります。複数のブラウザは、1つの送信元として、数えられます。
- ログは、`docker compose logs -f app` で読みます。出来事の記録は、`event=` を含む行です。
- 101件以上のメッセージがある会話は、下の「101件のメッセージを用意する」の手順で用意します。
- 表示言語を選んでいないブラウザでは、ブラウザの言語の設定(優先の順)から、表示言語が決まります。言語の設定は、ブラウザの設定で変えます(設定の場所は、ブラウザごとに異なり、AIは、確かめていません)。選んだ表示言語は、ブラウザの `localStorage` の `chat_display_language` に残ります。選んでいない状態に戻すには、ブラウザの開発者用の道具で、この値か、サイトのデータを消し、アプリを開き直します。

### 101件のメッセージを用意する

履歴を遡ることを確かめるために、1つの会話に、101件のメッセージを用意します。アプリの通常の送信の要求を、ブラウザから、繰り返し送ります。そのための機能は、アプリにありません。送信の頻度の上限(利用者ごとに、1分に60回まで。[切断からの復帰の仕様](docs/specs/reconnection.md) RC-D5)に当たらないように、会話の2人が、50件ずつ送ります。

1. 送る側の利用者(A)で、ログインし、相手(B)を特定して、メッセージを1件送る。その会話が、会話の一覧の先頭に来る。
2. 同じタブで、ブラウザの開発者用の道具を開き、コンソールに、次を貼り付けて、実行する。一覧の先頭の会話の相手へ、「メッセージ `first`」から、`count` 件を送る。貼り付けを、ブラウザが止める場合は、コンソールの案内に従って、許可する。

   ```js
   const first = 1;
   const count = 50;
   const { session } = await (await fetch('/api/session')).json();
   const headers = { 'Content-Type': 'application/json', 'X-Session-Mark': session.mark };
   const { conversations } = await (await fetch('/api/conversations', { headers })).json();
   const partner = conversations[0].partner;
   for (let i = first; i < first + count; i++) {
     const response = await fetch(`/api/partners/${partner.id}/messages`, {
       method: 'POST',
       headers,
       body: JSON.stringify({ sendId: crypto.randomUUID(), body: `メッセージ ${i}` }),
     });
     if (!response.ok) throw new Error(`メッセージ ${i}: ${response.status}`);
   }
   console.log(`${partner.displayName} へ、${count}件を送った`);
   ```

3. 別のブラウザで、B でログインする。A との会話が、会話の一覧の先頭に来ている。2 と同じく、コンソールで、`first` を `51` に替えて、実行する。
4. 送ったメッセージは、通常の送信と同じく、相手にも届く。タブで、アプリを開き直すか、一覧から会話を開くと、最新の50件が示される。

- 同じ要求を、E2Eテスト(`e2e/tests/conversations.spec.ts`)が、ページの中から送って、通ることを確かめています。コンソールでの操作そのものは、AIは、確かめていません。
- 1人が、続けて61件以上を送ると、61件目から、`429` で止まります。1分を置くと、続きを送れます。

### 確かめていないこと

- Windows の側のブラウザから、`http://localhost:8080` で、アプリを開けること。WSL2 の側から、`curl` で応答を得られることまでを、確かめた([ADR-0009](docs/adr/0009-dev-environment.md)「確かめたこと、確かめていないこと」)。開けない場合も、ポートの指定は、緩めないでください。
- GNU Make の、ほかの版と、GNU Make でない `make` での動作。
- 変えた後の、プルリクエストに対する検査の定義が、GitHub の上で動くこと。文書だけの場合の分岐を含む。
- セクションをつなぐ仕組み(リレー)が、GitHub の上で動くこと(「セクションをつなぐ仕組み(リレー)」)。
- Chromium 系でないブラウザ(Firefox、Safari など)での、画面の日時の表記。表記は、ブラウザが持つ言語のデータに依る。開発者の動作検証(2026-12-17)と、E2Eテストで確かめたのは、Chromium 系のブラウザだけである。
- Chromium でないブラウザでの、履歴を遡ったときに、見ていたメッセージを、見えている位置に留めること(CL-14)。E2Eテストで確かめたのは、Chromium だけである。
- 接続が戻ったことを、画面に示さずに、読み上げる道具にだけ伝える文言が、実際の読み上げる道具で読み上げられること。

## ライセンス

ソースコードは、MITライセンスでの公開を想定しています(企画書「目的」)。ライセンスの文面(`LICENSE`)は、まだ置いていません。
