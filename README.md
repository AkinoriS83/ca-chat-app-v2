# ca-chat-app-v2

Clean Architecture を実践して開発する、チャットアプリの雛形です。目的、機能スコープ、完了条件は、[企画書](docs/project-plan.md)にあります。

現在は、ウォーキングスケルトン(テキスト1on1チャットを、薄く貫通させたもの。2026-12-12)と、フェーズ1の機能スライスのうち、登録とログイン(2026-12-15)と、多言語対応(画面と案内を、日本語と英語で示す。2026-12-17)が、開発者の動作検証と、完了の処理まで、済んでいます。フェーズ1の次の機能スライス、会話の一覧と履歴(会話の一覧と、履歴を過去へ遡ること)は、実装とテストまで済み、開発者の動作検証を待っています(2026-12-18)。今の構造は、[アーキテクチャ概要](docs/architecture.md)にあります。通信経路の暗号化は、ありません。ローカルの開発環境の中だけで、動かします(「手順」の「注意」)。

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
| [docs/design/conversation-list-history.md](docs/design/conversation-list-history.md) | 会話の一覧と履歴の詳細設計(これから、どう実装するか)。使い捨てであり、スライスの完了の処理で、削除する |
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

仕様(`docs/specs/`)と、詳細設計(`docs/design/`。使い捨てであり、スライスの完了の処理で、削除する)は、作った時点で、この表に加えます。ADR(`docs/adr/`)は、この表に列挙せず、ADRの一覧に加えます。ウォーキングスケルトン、登録とログイン、多言語対応の詳細設計は、削除しました。リポジトリの履歴(`git log -- docs/design/`)で参照できます。

## 配置

| 場所 | 内容 |
|---|---|
| `server/` | サーバー(Go)。層と、`import` してよいものは、[ADR-0003](docs/adr/0003-layer-composition.md) に、パッケージへの割り当ては、[アーキテクチャ概要](docs/architecture.md)にある |
| `client/` | クライアント(Svelte、TypeScript、Vite) |
| `e2e/` | E2Eテスト(Playwright) |
| `Dockerfile`、`compose.yaml` | アプリと、検査のための、コンテナの定義 |
| `Makefile`、`scripts/` | 検査とテストの、1つの手順。最新の案内を示すターゲット。パスワードのファイルを作るスクリプト |
| `.env.sample` | 環境ファイル(`.env`)の見本。パスワードのファイルの場所だけを書く |
| `.github/workflows/` | プルリクエストに対して、検査とテストを実行する定義(GitHub Actions) |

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
- 所要時間は、2026-12-18 に、開発者の端末(メモリ 4 GB)で、キャッシュのある状態で、`make check` の全体が、約1分30秒(87秒。サーバーの自動テストは、前の結果のキャッシュを使った)、うち `make e2e` のテストの実行(60件)が、約23秒でした(キャッシュのない状態では、測っていません)。

### プルリクエストでの検査とテスト

プルリクエストを作る、または、そのブランチにコミットを加えると、GitHub Actions が、`make check` を実行します(`.github/workflows/check.yml`)。実行する内容は、端末と同じで、`Makefile` と `compose.yaml` が定めます。

- 成功をマージの条件とするには、GitHub の、リポジトリの設定で、`main` に対する規則(Rulesets、または、Branch protection rules)を作り、必須の確認(Require status checks to pass)に、`check` を指定します。`check` は、1度実行された後に、選べるようになります。この設定は、リポジトリの中のファイルでは、行えません。
- 変更が、文書(`.md`)だけのプルリクエストでは、`make check` に替えて、秘密を含めないことの確認(`make secrets`)だけを実行します(開発者の判断、2026-12-15)。この場合も、`check` は、成功で終わるため、必須の確認を満たします。`.md` でないファイルを、1つでも変えたプルリクエストでは、`make check` の全体を実行します。
- 検査の定義は、`make check` の前に、その実行に限るパスワードのファイルと、環境ファイルを作ります([ADR-0011](docs/adr/0011-runtime-store.md)「開発環境」)。
- GitHub の上で、`make check` の一通りが通ることを、2026-12-12 に、最初のプルリクエストで確かめました(ランナーは `ubuntu-26.04`。所要時間は、約4分)。PostgreSQL を加えた後の定義は、まだ、GitHub の上では、確かめていません。必須の確認の設定は、AIは、確かめていません。

### 動作検証

開発者が、ブラウザで行います。確かめることは、[会話の一覧と履歴の仕様](docs/specs/conversation-list-history.md)「動作検証」にあります。

- 「別のブラウザ」は、別のブラウザ、または、通常のウィンドウと、シークレットウィンドウで表せます。ログイン状態は、ブラウザごとに1つであり、同じブラウザのタブは、同じログイン状態を使います。
- 案内は、`make guidance` で読みます(「案内を読む」)。
- サーバーの停止と、起動し直しは、`docker compose stop app` と、`docker compose start app` で行います。ログイン状態は、起動し直した後も、残ります。
- 頻度の上限を数える値は、アプリのメモリの中にあり、アプリを起動し直すと、消えます([ADR-0015](docs/adr/0015-rate-limit.md))。
- アプリから見える送信元は、ブラウザに依らず、Docker の中継のアドレス(確かめた時点では、`172.20.0.1`)になります。複数のブラウザは、1つの送信元として、数えられます。
- ログは、`docker compose logs -f app` で読みます。出来事の記録は、`event=` を含む行です。
- 101件以上のメッセージがある会話は、下の「101件のメッセージを用意する」の手順で用意します。
- 表示言語を選んでいないブラウザでは、ブラウザの言語の設定(優先の順)から、表示言語が決まります。言語の設定は、ブラウザの設定で変えます(設定の場所は、ブラウザごとに異なり、AIは、確かめていません)。選んだ表示言語は、ブラウザの `localStorage` の `chat_display_language` に残ります。選んでいない状態に戻すには、ブラウザの開発者用の道具で、この値か、サイトのデータを消し、アプリを開き直します。

### 101件のメッセージを用意する

履歴を遡ることを確かめるために、1つの会話に、101件以上のメッセージを用意します。アプリの通常の送信の要求を、ブラウザから、繰り返し送ります。そのための機能は、アプリにありません。

1. 送る側の利用者で、ログインし、相手を特定して、メッセージを1件送る。その会話が、会話の一覧の先頭に来る。
2. 同じタブで、ブラウザの開発者用の道具を開き、コンソールに、次を貼り付けて、実行する。一覧の先頭の会話の相手へ、`count` 件を送る。貼り付けを、ブラウザが止める場合は、コンソールの案内に従って、許可する。

   ```js
   const count = 101;
   const { session } = await (await fetch('/api/session')).json();
   const headers = { 'Content-Type': 'application/json', 'X-Session-Mark': session.mark };
   const { conversations } = await (await fetch('/api/conversations', { headers })).json();
   const partner = conversations[0].partner;
   for (let i = 1; i <= count; i++) {
     const response = await fetch(`/api/partners/${partner.id}/messages`, {
       method: 'POST',
       headers,
       body: JSON.stringify({ sendId: crypto.randomUUID(), body: `メッセージ ${i}` }),
     });
     if (!response.ok) throw new Error(`${i}件目: ${response.status}`);
   }
   console.log(`${partner.displayName} へ、${count}件を送った`);
   ```

3. 送ったメッセージは、通常の送信と同じく、相手にも届く。相手のタブで、アプリを開き直すか、一覧から会話を開くと、最新の50件が示される。

- ログイン状態を見分ける値(`session.mark`)は、`GET /api/session` の応答から、相手のIDは、会話の一覧の応答から得ます。
- 同じ要求を、E2Eテスト(`e2e/tests/conversations.spec.ts`)が、ページの中から送って、通ることを確かめています。コンソールでの操作そのものは、AIは、確かめていません。
- 送信の頻度の上限を加えるスライス(UC-13)で、この手順を見直します。

### 確かめていないこと

- Windows の側のブラウザから、`http://localhost:8080` で、アプリを開けること。WSL2 の側から、`curl` で応答を得られることまでを、確かめた([ADR-0009](docs/adr/0009-dev-environment.md)「確かめたこと、確かめていないこと」)。開けない場合も、ポートの指定は、緩めないでください。
- GNU Make の、ほかの版と、GNU Make でない `make` での動作。
- 変えた後の、プルリクエストに対する検査の定義が、GitHub の上で動くこと。文書だけの場合の分岐を含む。
- Chromium 系でないブラウザ(Firefox、Safari など)での、画面の日時の表記。表記は、ブラウザが持つ言語のデータに依る。開発者の動作検証(2026-12-17)と、E2Eテストで確かめたのは、Chromium 系のブラウザだけである。

## ライセンス

ソースコードは、MITライセンスでの公開を想定しています(企画書「目的」)。ライセンスの文面(`LICENSE`)は、まだ置いていません。
