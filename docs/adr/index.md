# ADRの一覧

ADR(`docs/adr/`)の一覧です。関わるADRを、全体を読まずに探すためと、過去のADRの、その後の扱いを示すために、置きます。列の決まりと、直すタイミングは、[.claude/rules/adr.md](../../.claude/rules/adr.md)「一覧」が定めます。

## 列の読み方

- **ADR、題、スライス、状態**: 各ADRの冒頭の写しである。食い違う場合は、ADRが正である。
- **状態**: active(作成から、実装の完了まで。直してよい)か、frozen(実装の完了後。編集しない)である。
- **効力**: 後のADRによる扱いである。frozen のADRは、編集しないため、本書にだけ書く。値は、次の4つである。有効でない場合は、後のADRを、括弧の中に添える。

| 効力 | 意味 | 読み方 |
|---|---|---|
| 有効 | 判断が、そのまま生きている | そのADRを読む |
| amended | 後のADRが、判断の一部を、改めた、または、補った。残りは、生きている | 元のADRと、後のADRの、両方を読む |
| superseded | 後のADRが、判断の全体を、置き換えた | 後のADRを読む。元のADRは、経緯として読む |
| deprecated | 後のADRが、替わりの判断を伴わずに、判断を取り下げた | 元のADRの判断には、従わない。取り下げた理由は、後のADRにある |

- **探すための語**: 題にない、技術要素、置き場所、仕組み、関わるIDの名前である。そのADRの本文にある語を挙げる。

## 一覧

| ADR | 題 | スライス | 状態 | 効力 | 探すための語 |
|---|---|---|---|---|---|
| [ADR-0001](0001-layering-scope.md) | 層構造を適用する範囲 | ウォーキングスケルトン | frozen | 有効 | サーバー、クライアント、UI、責務の分離、ビジネスルール、機械的な検査、観察記録、クライアントの配布物 |
| [ADR-0002](0002-server-language.md) | サーバーの実装言語と、主な依存物 | ウォーキングスケルトン | frozen | 有効 | Go、標準ライブラリ、`net/http`、`log/slog`、`database/sql`、`go.mod`、Web フレームワーク、DI の道具、ORM、WebRTC |
| [ADR-0003](0003-layer-composition.md) | 層の構成 | ウォーキングスケルトン | frozen | amended([ADR-0011](0011-runtime-store.md)) | ドメイン、ユースケース、入力ポート、出力ポート、アダプター(入力側、出力側)、ハンドラー、組み立て、`internal/domain`、`internal/usecase/inport`、`internal/usecase/outport`、`internal/adapter/`、`cmd/server`、`import` してよいもの、飛ばし禁止、推移的な依存、型を見せる範囲、開発者のレビュー |
| [ADR-0004](0004-client.md) | クライアントの実装の手段 | ウォーキングスケルトン | frozen | 有効 | Svelte、TypeScript、Vite、SvelteKit、表示、状態と手順、通信、`{@html}`(WS-23)、React、Solid、Vue、コミュニティの評価 |
| [ADR-0005](0005-communication.md) | 端末とサーバーの間の通信方式 | ウォーキングスケルトン | frozen | amended([ADR-0021](0021-connection-liveness.md)、[ADR-0025](0025-server-liveness.md)) | HTTP、WebSocket、JSON、`github.com/coder/websocket`、同じオリジン、CORS、送信元の確認(WS-25)、Host、DNS rebinding、`CrossOriginProtection`、Server-Sent Events、保管した順の位置、SEC-2、SEC-3、PERF-3 |
| [ADR-0006](0006-message-store.md) | メッセージの保管先 | ウォーキングスケルトン | frozen | amended([ADR-0011](0011-runtime-store.md)) | SQLite、`modernc.org/sqlite`、インメモリデータベース、ファイル、重複を許さない制約(WS-D2、WS-06)、同時の書き込み、トランザクション、書き込みを待つ時間、表の作成、移行の道具、PostgreSQL、ORM、PERF-2、PERF-3 |
| [ADR-0007](0007-delivery-registry.md) | 接続中の端末と、配信の宛先を保持する手段 | ウォーキングスケルトン | frozen | amended([ADR-0013](0013-login-state.md)、[ADR-0024](0024-presence-state.md)、[ADR-0026](0026-presence-delivery.md)、[ADR-0030](0030-profile-delivery.md)) | プロセスのメモリ、配信の出力ポート、端末へ届ける口、宛先の指定、登録の経路、配信の経路、配信の失敗、待ち行列、プレゼンス、WS-31、WS-32、PERF-3 |
| [ADR-0008](0008-check-and-test-tools.md) | 検査とテストの道具 | ウォーキングスケルトン | frozen | amended([ADR-0011](0011-runtime-store.md)、[ADR-0016](0016-store-adapter-composition.md)) | go-arch-lint、golangci-lint、depguard、`gofmt`、svelte-check、ESLint、`go test`、`-race`、Vitest、Playwright、Chromium、ブラウザコンテキスト、gitleaks、`make`、`Makefile`(WS-36)、シェルスクリプト、検出の確認(WS-34)、テストの割り当て |
| [ADR-0009](0009-dev-environment.md) | 開発環境を構築し、起動する手段 | ウォーキングスケルトン | frozen | amended([ADR-0011](0011-runtime-store.md)) | Docker、Docker Compose、コンテナ、イメージの版、`127.0.0.1`(WS-D9)、ボリューム、WSL2、`make`、開発用のサーバー、Dev Containers |
| [ADR-0010](0010-observation-record.md) | 観察記録の項目と、記録するタイミング | ウォーキングスケルトン | frozen | 有効 | `docs/observations.md`、妨げ、助け、項目(O-1〜)、作業の報告、スライスの完了時に数えるもの、境界要素、パススルー、検査が検出した違反、チェックポイント |
| [ADR-0011](0011-runtime-store.md) | 通常の起動の保管先 | 登録とログイン | frozen | amended([ADR-0016](0016-store-adapter-composition.md)、[ADR-0023](0023-store-durability.md)、[ADR-0029](0029-profile-replacement.md)) | PostgreSQL、`github.com/jackc/pgx/v5`、`database/sql`、SQLite、利用者と、申し込みの保管先、保管のアダプター、保管のアダプターのテスト、テストを共通にしない、問い合わせを発行する口、定数の文、下位のパッケージ、depguard、gosec、プレースホルダー(WS-24、RL-29)、同時の書き込み(RL-07、RL-08)、行のロック、PostgreSQL のコンテナ、パスワードのファイル、`secrets`、環境ファイル(`.env`、`.env.sample`)、`POSTGRES_HOST_AUTH_METHOD=trust`、ポートを公開しない、移行の道具、SEC-6、PERF-3 |
| [ADR-0012](0012-secret-hashing.md) | 秘密を、復元できない形にする手段 | 登録とログイン | frozen | 有効 | Argon2id、`golang.org/x/crypto/argon2`、計算の量、ソルト、保管する形、`crypto/subtle`、アカウントがない場合の計算、同時に行う計算の数、bcrypt、PBKDF2、scrypt、ペッパー、SEC-1、RL-26、PERF-1 |
| [ADR-0013](0013-login-state.md) | ログイン状態を示す資格を伝える手段と、ログイン状態を保持する場所 | 登録とログイン | frozen | amended([ADR-0027](0027-secret-replacement.md)) | Cookie、`HttpOnly`、`SameSite=Strict`、`Secure`、`__Host-`、SHA-256、確認のための資格、ログイン状態を見分ける値(RL-38)、接続中のタブへの知らせ、配信の出力ポート、署名、セッションを扱うライブラリ、RL-13、RL-18、RL-19、RL-30、SEC-2、SEC-3 |
| [ADR-0014](0014-guidance-delivery.md) | 連絡先へ、案内を送る手段 | 登録とログイン | frozen | amended([ADR-0018](0018-guidance-language.md)) | 出力ポート、ファイルに書き出すアダプター、メール、Mailpit、アプリの場所、Host、送信の失敗(RL-11)、受信箱の代わり、送信を管理するデータ、RL-29、RL-34、PRV-3 |
| [ADR-0015](0015-rate-limit.md) | 頻度の上限を数える手段と、送信元を見分ける手段 | 登録とログイン | frozen | 有効 | プロセスのメモリ、出力ポート、数えた要求の時刻、同時の要求、複数の上限、ログインでの順、計算の枠、接続の相手のアドレス、`X-Forwarded-For`、`golang.org/x/time/rate`、Redis、IPv6、RL-D5、RL-09、RL-10、RL-16、RL-23、SEC-5、PERF-3 |
| [ADR-0016](0016-store-adapter-composition.md) | 保管のアダプターの構成 | プロジェクト全体 | frozen | 有効 | 保管のアダプターを、1つにまとめる、PostgreSQL、SQLite、問い合わせを発行する口、`database/sql`、プレースホルダー(`$1`)、保管先ごとの文、表の定義、行のロック(`FOR UPDATE`)、テストを、両方の保管先に対して実行する、保管先の振る舞いで決まる、受け入れ基準、区別を求める値、保管先ごとの実装、公開しないインターフェイス、条件文で選ぶ形、共有するパッケージ、`modernc.org/sqlite`、SQLite をやめる案、UC-25 |
| [ADR-0017](0017-texts-by-language.md) | 文言を、表示言語ごとに用意する手段と、欠けを検出する手段 | 多言語対応 | frozen | 有効 | 対応表、型の検査、svelte-check、雛形のファイル、`embed`、`text/template`、ファイルの組、Go のコンパイル、公開しないインターフェイス、差し込む値、表示名、WS-23、Svelte の状態、Paraglide JS、typesafe-i18n、svelte-i18n、i18next、FormatJS、Lingui、JSON、件数によって形の変わる文言、ML-06、ML-08、ML-09、ML-10 |
| [ADR-0018](0018-guidance-language.md) | 案内の文面を組み立てる場所と、表示言語の渡し方 | 多言語対応 | frozen | 有効 | 件名と本文、雛形のファイル、アダプター、ハンドラー、入力ポート、出力ポート、対応する言語の型、英語と決める場所、文字列でない値、`encoding/json`、`Accept-Language`、Cookie、書き出し、案内の送信の失敗、エラーの文面、実際に届ける手段、UC-04、UC-06、R-7、ML-D3、ML-14、ML-16 |
| [ADR-0019](0019-conversation-list.md) | 会話の一覧を、並びの順に、分割して取得する手段と、保管の形 | 会話の一覧と履歴 | frozen | 有効 | 並びの値、起点、最後のメッセージ、位置、相手のID、保管の形を変えない、索引(`user_high`)、件数を飛ばす指定、照合順序、PostgreSQL、SQLite、1回の取得量、UC-10、UC-13、CL-04、CL-08、CL-09、CL-20、PERF-2 |
| [ADR-0020](0020-partner-profile-delivery.md) | 一覧への即時の反映に要る、相手のプロフィールを、タブが得る手段 | 会話の一覧と履歴 | frozen | 有効 | 一覧の取得し直し、識別名、表示名、起点、取得の間に届いたメッセージ、プロフィールを取得する操作、配信に添える案、配信の出力ポート、端末へ届ける口、UC-10、UC-12、CL-05、CL-06、CL-09、CL-17、CL-18、CL-21、CL-D2 |
| [ADR-0021](0021-connection-liveness.md) | 届かなくなった接続を、タブが検知する手段 | 切断からの復帰 | frozen | amended([ADR-0025](0025-server-liveness.md)) | 届いていることを示す合図、送る間隔、タブが待つ時間、ハンドラー、WebSocket の制御用のフレーム(ping、pong)、`Ping`、`CloseRead`、サーバーの側での検知、UC-12 A2、RC-02、RC-D1、PERF-3 |
| [ADR-0022](0022-recovery-sync.md) | 復帰で、会話の一覧と、開いている会話を合わせる手段と、ログイン状態が無効であることを、タブが知る手段 | 切断からの復帰 | frozen | amended([ADR-0026](0026-presence-delivery.md)、[ADR-0030](0030-profile-delivery.md)) | 接続と取得の順、登録した後に、接続を受け付ける、一覧の、先頭からの取得、会話を開く取得、基準、欠番のない連番、位置、`MessageStore.Save`、`open`、1006、401、メッセージの削除、保管先への接続の数、`max_connections`、口(`sqldb`)、UC-13、RC-04〜RC-08、RC-16、RC-18、RL-25、RL-38、CL-20、PERF-1、PERF-3 |
| [ADR-0023](0023-store-durability.md) | 保管先が、完了を返した書き込みを、異常終了の後も保つための設定 | 切断からの復帰 | frozen | 有効 | PostgreSQL、既定の値、`fsync`、`synchronous_commit`、`full_page_writes`、unlogged、`compose.yaml`、口(`sqldb`)、機器の電源、記憶域、`max_connections`、OPS-2、RC-13 |
| [ADR-0024](0024-presence-state.md) | 利用者がオンラインかどうかと、猶予を、保持する手段 | プレゼンス | frozen | 有効 | 配信のアダプター、配信の出力ポート、登録、解除、ログイン状態の有効期限、猶予の終わる時点、番号、プロセスのメモリ、ドメインの型、状態の変わり方、関数を引数に取る操作、渡す関数の約束、定期的な呼び出し、入力ポートの口、タイマー、接続のないログイン状態、`memdelivery`、`sessionSink`、`Sweep`、`interval`、PS-D1、PS-D2、PS-D3、PS-02、PS-05、PS-06、PS-19、R-1、RC-D6、PERF-1、PERF-3 |
| [ADR-0025](0025-server-liveness.md) | 届かなくなった接続を、システムが判定する手段 | プレゼンス | frozen | 有効 | WebSocket の制御用のフレーム(ping、pong)、`Conn.Ping`、`CloseRead`、`github.com/coder/websocket`、ハンドラー、送る間隔、応答を待つ時間、合図、見えていないタブ、タイマー、中継、`docker pause`、Google Chrome、動作検証 6、PS-03、PS-D2、RC-D1、PERF-1、PERF-3 |
| [ADR-0026](0026-presence-delivery.md) | プレゼンスの変化を、見る側のタブへ届ける手段と、タブが、今の状態を得る手段 | プレゼンス | frozen | 有効 | 配信の出力ポート、端末へ届ける口、宛先、会話の相手を引く操作、会話の一覧の取得、会話を開く取得、一覧の取得し直し、番号、示していない相手の変化、接続が成り立ったとき、待ち行列、相手を指定して、プレゼンスを求める操作、グループ、ブロック、UC-26、D-2、AC-6、PS-07〜PS-14、PS-17、PERF-1、PERF-3 |
| [ADR-0027](0027-secret-replacement.md) | 秘密の置き換えと、ログイン状態の無効化を、ともに行う手段と、同時の操作の扱い | 秘密の再設定と変更 | frozen | amended([ADR-0028](0028-contact-replacement.md)) | 保管先のトランザクション、利用者ごとの排他、アプリの側の排他、排他の出力ポート、プロセスのメモリ、排他を通す操作、置き換えの操作、利用者の行の排他、関数を引数に取る操作、計算の枠、再設定の資格の保管先、ログイン状態の保管、同時の完了、同時のログイン、同時の変更、タブへの知らせ、プレゼンス、`AccountStore.Register`、`SessionStore.Create`、`DeliveryRegistry.Invalidate`、`InTx`、`memratelimit`、`SELECT … FOR UPDATE`、`read committed`、PostgreSQL、SQLite、Redis、秘密の世代の番号、UC-04、UC-06、UC-07、UC-28、SR-D2、SR-D3、SR-D4、SR-04、SR-05、SR-16、SR-17、SR-24、SEC-3、PERF-1、PERF-3 |
| [ADR-0028](0028-contact-replacement.md) | 連絡先の置き換えと、再設定の資格の無効化を、ともに行う手段と、同時の操作の扱い | 連絡先の変更 | frozen | 有効 | 1つのトランザクション、利用者ごとの排他、排他を通す操作、確認を待つ変更の保管先、変更の資格、再設定の申し込み、書き込みの順、重複を許さない制約、変わった行の数、処理の失敗として応える、失敗の後に、アカウントを引く、エラーの中身、口(`sqldb`)、保管先のサーバーのログ、`log_error_verbosity=terse`、`DETAIL`、ログイン状態を引き直す、変更の求め、利用者の行の排他、連絡先ごとの排他、advisory lock、PL/pgSQL、`AccountStore.Register`、`RequestSecretReset`、`ResetStore.Replace`、`NOT EXISTS`、`SELECT … FOR UPDATE`、`read committed`、23505、40P01、PostgreSQL、SQLite、UC-06、UC-28、CC-D1、CC-D2、CC-D4、CC-05、CC-06、CC-08、CC-10、CC-11、CC-14、CC-15、CC-18、CC-21、SR-13、PERF-1、PERF-3 |
| [ADR-0029](0029-profile-replacement.md) | 表示名と識別名を、ともに保存する手段と、更新の日時を決める手段 | プロフィールの編集 | active | 有効 | 1つの文、利用者の行、重複を許さない制約、変わった行の数、処理の失敗として応える、前の値より、必ず大きい値、1ミリ秒、一度も変更していない利用者、何も変えない求め、変えた項目、同じ利用者の、同時の求め、利用者ごとの排他、既にある保管データ、列を加える、`ALTER TABLE … ADD COLUMN IF NOT EXISTS`、移行の道具、保管先のサーバーのログ、`AccountStore.Register`、`MessageStore.Save`、`read committed`、23505、PostgreSQL、SQLite、UC-05、PF-D1、PF-D4、PF-04、PF-06、PF-07、PF-12、PF-16、PF-19、PF-20、RL-07、D-1、PERF-3 |
| [ADR-0030](0030-profile-delivery.md) | プロフィールの変更を、タブへ届ける手段と、タブが、今のプロフィールを得る手段 | プロフィールの編集 | active | 有効 | 配信の出力ポート、端末へ届ける口、宛先、会話の相手を引く操作、本人、更新の日時、制御の値、会話の一覧の取得、会話を開く取得、現在のログイン状態を返す操作、相手の特定、一覧の取得し直し、示していない相手の変更、接続が成り立ったとき、送信者の表示名、待ち行列、プロフィールを取得する操作、グループ、ブロック、UC-26、D-2、D-8、AC-6、PF-D2、PF-08〜PF-13、PF-15、PF-19、PF-22、CL-17、CL-18、CL-20、RL-18、RL-38、PERF-1、PERF-3 |
