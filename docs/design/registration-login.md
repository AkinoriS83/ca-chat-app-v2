# 登録とログインの詳細設計

本書は、登録とログイン(UC-01〜UC-03、UC-08)を、これから、どう実装するかを定めます。使い捨ての文書であり、実装の完了後に、削除します。

- 振る舞いと受け入れ基準は、[仕様](../specs/registration-login.md)に、構造と技術要素の判断は、ADR([一覧](../adr/index.md)。本スライスのものは、[ADR-0011](../adr/0011-runtime-store.md)〜[ADR-0015](../adr/0015-rate-limit.md))に従う。本書では、繰り返さない。
- 本書が示すのは、[アーキテクチャ概要](../architecture.md)の、今の姿との差である。挙げていないものは、変えない。
- コードの断片と、名前は、形を示すためのものである。名前と、細部は、実装で改めてよい。
- 確かめていない外部の事実に拠る箇所は、「実装の工程で確かめること」に挙げる。

## 本書で判断した事項

| 番号 | 事項 | 決めたこと | 理由 | 出所 |
|---|---|---|---|---|
| DD-1 | 利用者を見分ける値と、相手を指定する値の形式 | 利用者のID(`UserID`)を、登録の完了で作る、128ビットの乱数(16進の小文字、32文字)とし、識別名と分ける。相手を指定する値は、このIDそのものとする | 識別名を変えても(UC-05)、会話とメッセージを書き換えずに済む。推測も列挙もできない(RL-24)。IDとは別の値を持つ案は、対応の列と変換が増える。会話の相手には、IDが、既に見えている(メッセージの送信者)。不利な帰結: 記録に残る利用者の識別子が、相手を指定する値でもある | 仕様「技術要素の決定が要る事項」、RL-D6 |
| DD-2 | 資格の形式と長さ | ログイン状態を示す資格と、確認のための資格を、同じ形にする。256ビットの乱数を、URL に使える Base64(詰め物なし、43文字)で表す | [ADR-0013](../adr/0013-login-state.md)「確かめたこと」の、128ビット以上を満たす。Cookie と、行き先に、そのまま置ける文字である | 仕様「技術要素の決定が要る事項」、[ADR-0013](../adr/0013-login-state.md)「資格」 |
| DD-3 | 資格の変換と、乱数の取得を置く場所 | 変換(SHA-256、16進の64文字)は、ドメインの型(`Credential.Digest`)に置く。保管の出力ポートは、変換した値(`CredentialDigest`)だけを受け取る。乱数の取得(標準ライブラリの `crypto/rand`)は、ユースケースの、公開しない関数に置く | 変換を、2つの保管のアダプターに、重ねて書かずに済む。資格そのものが、保管に渡らないことが、型で決まる。乱数の取得を、ドメインに置かないのは、時刻の取得と同じ扱いにするためである。出力ポートにしないのは、差し替える実装が、テストを含めて、ないためである(テストは、案内と、ログインの結果から、値を得る) | 本書([ADR-0013](../adr/0013-login-state.md)「保管する形」の具体化) |
| DD-4 | ログイン状態を見分ける値の形式と、要求への付け方 | 128ビットの乱数(16進の小文字、32文字。`SessionMark`)とし、配信の登録で、ログイン状態を指す値にも使う。操作の要求は、ヘッダー `X-Session-Mark` に、配信の接続の要求は、問い合わせの引数 `mark` に入れる | 配信の登録のために、別の値を持たずに済む。配信の接続で、引数を使うのは、今の仮の身元と同じ理由である(ブラウザは、WebSocket の接続の要求に、ヘッダーを加えられないとされる)。資格ではないため、要求の場所に含めてよい | [ADR-0013](../adr/0013-login-state.md)「ログイン状態を見分ける値」 |
| DD-5 | 無効にしたログイン状態の扱いと、消す時点 | ログアウトと、後のログインでは、ログイン状態の行を、その場で消す。「無効にしたかどうか」は、行の有無で表す。有効期限を過ぎた行は、定期的な処理(DD-7)が消す | 無効の印の列と、印の付いた行を消す処理が、要らない。消した行は、起動し直しても、戻らない(RL-D4)。不利な帰結: 無効にされた資格と、もとからない資格を、記録の上で、見分けられない | [ADR-0013](../adr/0013-login-state.md)「帰結」 |
| DD-6 | 有効期限の到来を検出する仕方 | 3つを併せる。操作のたびに、ユースケースが、時刻と比べる。届ける口の変換(`sessionSink`)が、届ける時点で比べ、過ぎていれば、メッセージを渡さず、知らせを渡す。定期的な処理が、期限を過ぎた行を消し、消したログイン状態に結び付いた口へ、知らせる | 配信は、期限の時点で止まる(RL-18)。接続ごとに、期限の時刻で動く仕掛けを持つ案は、進められる時刻(DD-8)とは別の時計が、ハンドラーに要る。不利な帰結: メッセージが届かないタブへの知らせは、最大で、1分遅れる(「開発者の確認が要る点」1) | [ADR-0013](../adr/0013-login-state.md)「接続中のタブへの知らせ」 |
| DD-7 | 定期的な処理の入口と、間隔 | 入力ポートに、定期的な処理の口(`Sweep`)を置き、入力側のアダプター(`internal/adapter/interval`)が、1分ごとに呼ぶ。ユースケースが、期限を過ぎたログイン状態と、申し込みを消し、上限を数える値を消させる | 「期限、期間から1時間のうちに消す」(RL-10)は、ビジネスルールであり、アダプターの手順にだけは、書かない。組み立てには、処理を書けない([ADR-0003](../adr/0003-layer-composition.md)「組み立て」)。保管のアダプターが、自分で消す案は、規則を、2つのアダプターに書くことになる。1分は、DD-6 の知らせの遅れを抑え、1時間の基準に、十分足りる値である。問い合わせは、1分に2つであり、想定規模では、負荷にならない(AIの見立て。計測は、していない)(「開発者の確認が要る点」2) | 本書。[ADR-0015](../adr/0015-rate-limit.md)「消す」、[ADR-0013](../adr/0013-login-state.md)「帰結」 |
| DD-8 | 時間の経過に依る基準を、テストで確かめる手段 | ユースケースは、現在の時刻を返す関数(`now func() time.Time`)を、組み立てから受け取る。出力ポートの操作には、時刻を、引数で渡す。アダプターは、時刻を取得しない(メッセージの送信の日時を除く。WS-D3)。通しのテストは、組み立ての関数に、進められる関数を渡す | アダプターのテストも、時刻を渡すだけで、境界を確かめられる。時刻の出力ポートと、アダプターを置く案は、境界要素と、パッケージが、1つずつ増え、差し替える先は、テストだけである。標準ライブラリの、テストの中で時刻を進める仕組み(`testing/synctest`)は、実際の通信と保管を通すテストで使えるかを、確かめていない | 仕様「技術要素の決定が要る事項」、[ADR-0015](../adr/0015-rate-limit.md)「時刻」 |
| DD-9 | 上限の値を置く場所と、数える出力ポートの形 | 上限の型(名前、N、T)と、仕様「値」の6つの値を、ドメインに置く。どの操作に、どの順で当てるかは、ユースケースが決める。出力ポート(`RateLimiter`)は、判定して加える、判定だけ、加えるだけ、消す、期間を過ぎたものを消す、の5つとする | 出力ポートは、ドメインの型を、そのまま使う([ADR-0003](../adr/0003-layer-composition.md))。ユースケースに置くと、出力ポートが、その型を使えない。ログインは、判定と、加えることを、分けて行う([ADR-0015](../adr/0015-rate-limit.md)「ログインでの順」)ため、操作が分かれる | [ADR-0015](../adr/0015-rate-limit.md)「置く層」 |
| DD-10 | 秘密の変換の出力ポートの形と、計算の枠 | 出力ポート(`SecretHasher`)は、枠を得る操作だけを持ち、変換と照合は、得た枠(`HashSlot`)の操作とする。同時に行う計算の数は、4とする | 枠を得ずに、計算する記述を、書けない。ログインで、枠を得た後に、上限を判定する順を、ユースケースが書ける。4は、計算に使うメモリを、約 76 MiB に限る値である。想定規模のログインの頻度では、待ちは、生じにくいと見ている(AIの見立て。計測は、していない) | [ADR-0012](../adr/0012-secret-hashing.md)「同時に行う計算の数」「置く層」、[ADR-0015](../adr/0015-rate-limit.md)「ログインでの順」 |
| DD-11 | 計算の量と、保管する文字列の形 | メモリ 19 MiB(19,456 KiB)、繰り返し 2回、並列 1。ソルトは、16バイト、変換した値は、32バイトとする。保管する形は、`$argon2id$v=19$m=19456,t=2,p=1$<ソルト>$<値>`(ソルトと値は、詰め物なしの Base64)とする。テストのために、計算の量を小さくする指定は、設けない | [ADR-0012](../adr/0012-secret-hashing.md) が挙げる、最初の構成である。形は、計算の量を、文字列から読める。ほかの実装との互換は、求めておらず、確かめていない。テストの実行の時間は、実装の工程で測る(「実装の工程で確かめること」) | [ADR-0012](../adr/0012-secret-hashing.md)「計算の量」「保管する形」「帰結」 |
| DD-12 | 案内の出力ポートの形、文面、置き場所、送る時点 | 出力ポート(`GuidanceSender`)は、案内の種類ごとに、操作を1つ持ち、宛先、資格、有効期限を受け取る。行き先は、アダプターが、起動時の指定(アプリの場所)と、資格から作る。行き先は、`<アプリの場所>/#register=<資格>` とする。案内は、申し込みの保管の後、応答の前に送る。置き場所は、Docker が管理するボリュームとし、開発者は、`make guidance` で、最新の1通を読む | 行き先の形は、クライアントの画面の場所であり、ユースケースは、知らない。資格を、場所の断片(「#」より後)に置くと、ブラウザは、サーバーへの要求に含めないとされ、ログに現れない(RL-26)。応答の前に送るのは、ファイルへの書き込みが、短く、応答の後に送る仕組み(待ち行列など)が、要らないためである。実際に届ける手段を加えるときに、見直す([ADR-0014](../adr/0014-guidance-delivery.md)「帰結」)。ボリュームは、リポジトリの外にあり、管理者でない利用者として動くアプリが、書き込める | 仕様「技術要素の決定が要る事項」、[ADR-0014](../adr/0014-guidance-delivery.md)「出力ポート」「読む手段」「送信の失敗」 |
| DD-13 | 記録の手段と、形 | 出力ポート(`EventRecorder`)を置き、ユースケースが、出来事(種類、送信元、利用者のID、上限の名前)を渡す。アダプターが、標準ライブラリ(`log/slog`)で、今のログと同じ出力に、1行に1つ、書く。処理の失敗は、今の通り、ハンドラーが書き、送信元を加える | ログインの失敗の記録は、アカウントがある場合の、利用者のIDを含む(RL-D7)。ハンドラーが書く案は、アカウントの有無を、ハンドラーに渡すことになり、応答に表さないこと(RL-15)が、ハンドラーの記述に依る。出来事の項目に、入力の内容を入れる場所がないため、連絡先と、改行(RL-27)は、記録に入らない。不利な帰結: すべての操作の入力に、送信元が加わる(「開発者の確認が要る点」3) | 仕様「技術要素の決定が要る事項」、[ADR-0014](../adr/0014-guidance-delivery.md)「送信の失敗」 |
| DD-14 | 保管先の指定の形と、接続の指定 | 引数 `-db`(SQLite)と、`-pg-url`(PostgreSQL)の、どちらか一方だけを指定させる。PostgreSQL のパスワードは、`-pg-password-file` が指すファイルから、アプリが読み、接続の設定に入れる。ロックを待つ時間は、SQLite と同じ、5秒とする | 保管先を選ぶ引数を、別に持たずに済む。パスワードを除いた接続の指定は、秘密でなく、Compose のファイルに書ける(SEC-6)。5秒は、端末の待つ時間(10秒)より先に、処理の失敗を返すための値である | [ADR-0011](../adr/0011-runtime-store.md)「保管のアダプター」「開発環境」 |
| DD-15 | 問い合わせを発行する口 | パッケージは、`sqlitestore/sqlitedb`、`pgstore/pgdb` とする。見せる操作は、開く、閉じる、実行、1行の取得、複数行の取得、トランザクションである。文を定数にできない操作は、加えない | DD-17 の通り、テストのためにも、要らない。検査の設定は、「配置と、パッケージ」に示す | [ADR-0011](../adr/0011-runtime-store.md)「問い合わせを発行する口」「帰結」 |
| DD-16 | PostgreSQL での同時の書き込みと、制約に当たったことの見分け方 | 会話ごとの位置は、会話の行を、ロックしてから決める。登録の完了は、申し込みの行を消すことを、最初の書き込みとし、同じ資格の完了を、順に行わせる。重複は、どちらの保管先でも、「制約に当たれば、何もしない」書き方と、入った行の数で見分け、エラーの中身は、見ない | アプリの側の排他に、依らない。エラーの中身を見ないため、保管のアダプターは、ドライバを `import` せずに済み、`pgx` の `import` を、口に限れる。PostgreSQL での待ち方は、AIの理解であり、確かめていない(「実装の工程で確かめること」) | [ADR-0011](../adr/0011-runtime-store.md)「同時の書き込み」「確かめていないこと」 |
| DD-17 | PostgreSQL に対するテストで、独立した保管データを用意する手段 | テストのための PostgreSQL のコンテナ(保管データを、メモリの上に置く)を、1つ使い、テストごとに、最初に、すべての表を空にする。このパッケージのテストは、並行させない | 表を空にする文は、定数で書ける。テストごとに、スキーマやデータベースを作る案は、名前を連結した文と、口の、そのための操作が要る。PostgreSQL を使うテストは、1つのパッケージだけであり、パッケージの間では、重ならない。不利な帰結: このパッケージのテストを、並行して実行できない | [ADR-0011](../adr/0011-runtime-store.md)「保管のアダプターのテスト」 |
| DD-18 | 開発環境の、変数、パスワードのファイル、待ち方 | 環境ファイルの変数は、`CHAT_PG_PASSWORD_FILE` とする。パスワードのファイルは、スクリプト(`scripts/new-pg-password.sh`)で作り、開発者だけが入れるディレクトリに、ほかの利用者も読める許可で置く。アプリと、テストは、PostgreSQL のコンテナの、状態の確認(healthcheck)が通ってから、起動する | Compose の `secrets` は、端末のファイルの許可を、そのまま見せる([ADR-0011](../adr/0011-runtime-store.md)「確かめたこと」)。コンテナの中の利用者は、端末の利用者と異なるため、ファイルは、ほかの利用者にも読める必要がある。端末のほかの利用者は、ディレクトリの許可で、防ぐ。スクリプトにするのは、端末と、プルリクエストに対する検査で、同じ手順を使うためである。待つ処理を、アプリに書かずに済む | [ADR-0011](../adr/0011-runtime-store.md)「開発環境」「帰結」 |
| DD-19 | 経路と、ログイン状態を求めない操作 | 経路は、「ハンドラー」の表の通りとする。資格を含む要求は、すべて、POST の本体で受ける。現在のログイン状態を返す操作は、ログイン状態がない場合も、拒否とせず、ないことを返す | 資格が、要求の場所に現れない(RL-26)。アプリを開くたびに呼ぶ操作であり、拒否とすると、訪問者が開くたびに、認可の拒否が、記録に残る | [ADR-0013](../adr/0013-login-state.md)「第三者のサイトからの操作」、本書 |
| DD-20 | 端末が、送信者の表示名を得る手段 | 端末は、本人のプロフィール(ログインの結果)と、相手のプロフィール(相手の特定の結果)から引く。`MessageOutput` は、変えない | 1on1会話の送信者は、本人か、相手の、どちらかである。会話は、相手を特定してから開く(UC-10 がない間) | アーキテクチャ概要「仮実装の箇所」(観察記録 O-2) |
| DD-21 | 画面の構成 | 1つのページの中で、状態に応じて、ログイン、登録の申し込み、登録の入力、チャットの、4つの画面を切り替える。登録の入力は、場所の断片(DD-12)から開く。道筋を扱うライブラリは、加えない | 画面の数に対して、依存物が、過大である([ADR-0004](../adr/0004-client.md)) | 仕様「技術要素の決定が要る事項」 |
| DD-22 | 個人データの一覧の置き場所 | `docs/personal-data.md` を、新しく置く。実装の工程で書き、README と、CLAUDE.md の文書の表に加える | 読み手は、雛形の利用者である(PRV-1)。アーキテクチャ概要は、フェーズ1の完了時に、粒度を見直す予定であり、一覧の置き場所には、向かない。機能スライスごとに、項目を追記する | 仕様「技術要素の決定が要る事項」(RL-35) |

## 開発者の確認が要る点

仕様とADRから、そのままでは決まらない点です。それぞれ、勧める案で、本書を書いています。1〜7 には、開発者の回答を、書き添えました。8 は、回答を待っています。

1. **有効期限の到来の知らせが、最大で、1分遅れること**(DD-6): RL-D4 は、「無効になった時点で」配信を止め、接続中のタブに知らせる、としています。本書の形では、配信は、期限の時点で止まり、期限の後の操作は、拒否されますが、メッセージが届かないタブへの知らせは、定期的な処理を待ちます。
   - 選択肢: (a) 本書の形。(b) 接続ごとに、期限の時刻で動く仕掛けを持ち、その時点で知らせる。
   - 勧める案: (a)。(b) は、DD-6 の通り、時計が2つになり、通しのテストで、確かめにくくなります。ログアウトと、後のログインによる知らせは、遅れません。
   - 開発者の判断(2026-12-14): (a)。本書の形のままとする。
2. **定期的な処理の入口を、入力側のアダプターとして加えること**(DD-7): [ADR-0003](../adr/0003-layer-composition.md) は、入力側のアダプターを、「端末からの要求を受けるハンドラー」としています。時間で動く入口は、これに当たりません。`import` の規則(入力ポートだけを `import` する)は、変えません。
   - 選択肢: (a) 詳細設計の判断として、加える。(b) ADRに記録してから、加える。(c) 組み立てが、間隔を置いて、ユースケースを呼ぶ(組み立てに、処理を書かない規則の、例外になる)。
   - 勧める案: (a)。規則を変えず、アダプターの分け方は、詳細設計に委ねられている、と読みました。(b) とする場合は、[ADR-0013](../adr/0013-login-state.md) か、[ADR-0015](../adr/0015-rate-limit.md) に書き足す形を勧めます。
   - 開発者の判断(2026-12-14): (a)。詳細設計の判断として、加える。入力側のアダプターを持つサーバーから見て、ブラウザも、定期的な処理を呼ぶサーバーのスレッドも、要求を出してくる側であり、[ADR-0003](../adr/0003-layer-composition.md) の判断を、変えるものではない。
3. **出力ポートに、ドメインの型でないものを置くこと**(DD-13、「出力ポート」): 今の出力ポートは、データ構造を持ちません。本書は、記録の出来事(`Event`)と、登録の完了の結果を表すエラーの値(`ErrApplicationNotFound`、`ErrHandleTaken`)を、出力ポートに置きます。[ADR-0003](../adr/0003-layer-composition.md) が、置かないとしたのは、「保管のためのデータ構造」(ドメインの写し)であり、これらは、写しではない、と読みました。
   - 選択肢: (a) 出力ポートに置く。(b) ドメインに置く。(c) 出来事ごとに、操作を分け、データ構造を置かない(操作が、7つになる)。
   - 勧める案: (a)。記録の出来事は、利用者、会話、メッセージの規則ではなく、ドメインに置く理由が、ありません。
   - 開発者の判断(2026-12-14): (a)。出力ポートに置く。
4. **配信の接続の拒否では、タブが、ログインの画面に替わらないこと**: RL-38 は、先の利用者のタブによる、配信の接続を含む操作の拒否で、「タブは、ログインの画面に替わる」としています。ブラウザのプログラムは、WebSocket の接続の拒否を、通信の失敗と、見分けられないとされます(確かめていません)。本書の形では、サーバーは、接続を拒否し、タブは、次の操作の拒否で、ログインの画面に替わります。本スライスのタブが、配信の接続を開くのは、ログイン状態を得た直後だけです(WS-D6)。
   - 選択肢: (a) 本書の形。(b) 接続を受け付けてから、知らせを届けて、閉じる(拒否を、接続の前に返す、今の形を変える)。
   - 勧める案: (a)。再接続を扱うスライス(UC-13)で、見直します。
   - 開発者の判断(2026-12-14): (a)。本書の形とする。
5. **登録の完了で、連絡先が、既に登録されていた場合**: 申し込みの後、完了の前に、同じ連絡先の登録が、別の資格で完了する場合が、申し込みの判定と保管の間の、同時の要求で、起こりえます。仕様に、この場合の定めは、ありません。本書は、資格が無効な場合と、同じ応答にします(連絡先の制約が、重複を防ぎます)。端末の文言(「登録を済ませている場合は、ログインできる」)と、合います。
   - 開発者の判断(2026-12-14): 資格が無効な場合と、同じ応答でよい。同時の要求に対する、機械的な扱いであり、仕様には、追記しない。
6. **同時のログイン**: RL-D4 は、「順に」ログインした場合を定めています。ログイン状態がないブラウザの、2つのタブが、同時にログインした場合、本書の形では、2つのログイン状態が、どちらも保管先に残り、ブラウザが持つ資格は、後に届いた応答のものになります。もう一方のタブは、見分ける値が合わず、次の操作で、ログインの画面に替わります。使われないログイン状態は、有効期限で消えます。受ける形を勧めます。
   - 開発者の判断(2026-12-14): 上の通りに動くのであれば、そのままでよい。
7. **文言**(「クライアント」の「文言」): 画面では、連絡先を「メールアドレス」、秘密を「パスワード」と示します。仕様の用語とは、別の言葉です。
   - 開発者の判断(2026-12-14): 詳細設計の文言であり、そのままでよい。
8. **ADRの文言と、合わない読み方をした点**: 次の3つは、ADRが、詳細設計に送った範囲の中で決めましたが、ADRの文言とは、言い回しが合いませんでした。
   - [ADR-0014](../adr/0014-guidance-delivery.md)「出力ポート」は、ユースケースが、「行き先」を渡す、としていました。本書では、ユースケースは、資格を渡し、行き先は、アダプターが作ります(DD-12)。
   - [ADR-0013](../adr/0013-login-state.md)「保持する場所」「帰結」は、「無効にしたかどうか」を引く、無効にしたログイン状態は、保管先に残る、としています。本書では、無効にした時点で、行を消します(DD-5)。
   - [ADR-0015](../adr/0015-rate-limit.md)「消す」は、覚える部品が、定期的に消す、としています。本書では、消すのは、覚える部品ですが、きっかけは、定期的な処理(DD-7)が与えます。
   - 開発者の判断(2026-12-14): 3つとも、本書の形を採る。ADR-0014 は、本書の形に合わせて直した。ADR-0013 は、直さない(無効にしたログイン状態を、印を付けて残すか、行を消すかは、詳細設計の判断に委ねる)。ADR-0015 は、直さない(きっかけの与え方は、詳細の範囲である)。

## 配置と、パッケージ

```
.env.sample                        環境ファイルの見本(パスワードのファイルの場所)。加える
scripts/new-pg-password.sh         パスワードのファイルを作る。加える
docs/personal-data.md              取得する個人データの一覧。加える
server/internal/adapter/
  sqlitestore/                     保管(SQLite)。口を通す形に、書き換える
    sqlitedb/                      問い合わせを発行する口。加える
  pgstore/                         保管(PostgreSQL)。加える
    pgdb/                          問い合わせを発行する口。加える
  argon2hasher/                    秘密の変換と照合。加える
  fileguidance/                    案内を、ファイルに書き出す。加える
  memratelimit/                    上限を数える値の保持。加える
  slogevents/                      記録。加える
  interval/                        アダプター(入力側): 定期的な処理の入口。加える
  fixeduser/                       取り除く
client/src/ui/                     LoginForm、RegistrationRequest、RegistrationForm、PartnerFinder を加える
```

| パッケージ | 層 | `import` してよい、サーバーの中のパッケージ | 使ってよい外部の依存物 |
|---|---|---|---|
| `internal/adapter/httpapi`、`internal/adapter/interval` | アダプター(入力側) | `inport` | `httpapi` だけが、`github.com/coder/websocket` |
| `internal/adapter/sqlitestore`、`internal/adapter/pgstore` | アダプター(出力側) | `outport`、`domain`、自分の口 | なし |
| `sqlitestore/sqlitedb` | アダプター(出力側)の一部 | なし | `modernc.org/sqlite` |
| `pgstore/pgdb` | アダプター(出力側)の一部 | なし | `github.com/jackc/pgx/v5` |
| `internal/adapter/argon2hasher` | アダプター(出力側) | `outport`、`domain` | `golang.org/x/crypto` |
| `internal/adapter/fileguidance`、`memratelimit`、`slogevents`、`memdelivery` | アダプター(出力側) | `outport`、`domain` | なし |

- ドメイン、入力ポート、出力ポート、ユースケース、組み立ての行は、変えない。表は、テストのファイルを含む。
- 構造の検査の設定(`.go-arch-lint.yml`)では、口を、アダプターとは別の部品として割り当て、アダプターの範囲を、下位のパッケージを含まない形に改める([ADR-0011](../adr/0011-runtime-store.md)「確かめたこと」の設定)。
- `import` を制限する検査(depguard)に、次の規則を加える。今の規則(ドメインと、ユースケースの層の制限)は、残す。

| 禁じる `import` | 許すファイル |
|---|---|
| `database/sql`(下位のパッケージを含む) | `sqlitedb`、`pgdb` |
| `golang.org/x/crypto`(下位のパッケージを含む) | `argon2hasher` |

- 組み立ては、構造の検査の上では、口を `import` できる(すべてを `import` できる部品であるため)。書かないこととし、「完了時に行うこと」で、レビューで確かめる事項に加える。

## ドメイン(`internal/domain`)

| 種類 | 名前 | 内容 |
|---|---|---|
| 変える | `UserID` | DD-1 の形。識別名とは、別の値になる |
| 変える | `User` | プロフィール。`ID`、`Handle`、`DisplayName`。連絡先と、秘密を、持たない |
| 加える | `Contact`、`Handle`、`DisplayName`、`Secret` | 検証を通った値。`NewContact` などが、RL-D3 の通りに、揃えて、検証する。エラーは、項目ごとに1つとする(`ErrContactInvalid` など)。表示名の、使えない文字の判定は、本文の検証(`body.go`)と、同じ関数を使う |
| 加える | `RestoreContact`、`RestoreHandle`、`RestoreDisplayName` | 検証を、やり直さずに、保管した値から、型を作る。使うのは、保管のアダプターの、保管からの再現に限る(レビューで確かめる) |
| 加える | `SecretHash` | 変換した秘密(DD-11 の文字列)。中身は、秘密のアダプターだけが、読む |
| 加える | `Account` | `User`、`Contact`、`SecretHash`。登録の完了と、ログインの照合だけが、扱う |
| 加える | `Credential`、`CredentialDigest` | 資格と、変換した値(DD-2、DD-3)。`Credential.Digest()` が、変換する |
| 加える | `Application` | 申し込み。`Contact`、`Digest`、`ExpiresAt`。`ValidAt(t)` は、`t` が、`ExpiresAt` より前の場合に、真を返す |
| 加える | `SessionMark`、`Session` | 見分ける値(DD-4)と、ログイン状態(`Mark`、`User`、`ExpiresAt`)。`ValidAt(t)` は、申し込みと同じである |
| 加える | `ApplicationTTL`、`SessionTTL` | 24時間、14日(仕様「値」) |
| 加える | `RateLimit`、`RateKey` | 上限(`Name`、`Max`、`Window`)と、数える単位(`Limit`、`Unit`)。値は、仕様「値」の6つである(DD-9) |

- **有効期限の境界**: 期限の時刻ちょうどは、無効とする(「24時間が経った時点で、無効になる」。RL-08、RL-17)。
- **ログインの入力**: ログインの秘密は、`Secret` にせず、文字列のまま扱う。確かめるのは、129文字以上でないことだけである(仕様「ログインとログアウト」2)。9文字以下の秘密は、照合し、照合の失敗になる。

## 出力ポート(`internal/usecase/outport`)

加えるものと、変えるものを、分けて示します。`MessageStore` は、変えません。

```go
// --- 変える

// 利用者(プロフィール)を引く。連絡先と、秘密を、扱わない。List は、取り除く。
type UserDirectory interface {
	Find(ctx context.Context, id domain.UserID) (user domain.User, found bool, err error) // 変えない
	// 識別名が、完全に一致する利用者を引く。
	FindByHandle(ctx context.Context, handle domain.Handle) (user domain.User, found bool, err error)
}

type MessageSink interface {
	Deliver(msg domain.Message) // 変えない
	// ログイン状態が無効になったことを届ける。呼び出した側を、待たせない。
	SessionInvalidated()
}

type DeliveryRegistry interface {
	// 口を、利用者と、ログイン状態に結び付けて、登録する。
	Register(user domain.UserID, session domain.SessionMark, sink MessageSink) (unregister func())
	Deliver(recipients []domain.UserID, msg domain.Message) // 変えない
	// sessions に結び付いた、すべての口へ、無効になったことを届け、登録を解除する。失敗を返さない。
	Invalidate(sessions []domain.SessionMark)
}

// --- 加える

var (
	ErrApplicationNotFound = errors.New("…") // 申し込みがない。または、その連絡先が、登録済みである
	ErrHandleTaken         = errors.New("…") // 識別名が、使われている
)

type AccountStore interface {
	FindByContact(ctx context.Context, contact domain.Contact) (account domain.Account, found bool, err error)
	// 1つのトランザクションで、申し込みを消し(使用済み)、利用者を作る。
	// - 申し込みがない場合と、連絡先が登録済みの場合は、作らず、ErrApplicationNotFound を返す。
	// - 識別名が使われている場合は、作らず、申し込みを残して、ErrHandleTaken を返す。
	// - 同じ申し込み、または、同じ識別名で、同時に呼ばれた場合、成功するのは、1つだけである。
	// - 途中で失敗した場合は、利用者を作らず、申し込みを残す。
	Register(ctx context.Context, application domain.CredentialDigest, account domain.Account) error
}

type ApplicationStore interface {
	// 申し込みを保管する。同じ連絡先の申し込みがあれば、置き換える(以前の資格では、引けなくなる)。1つの操作として行う。
	Replace(ctx context.Context, app domain.Application) error
	Find(ctx context.Context, digest domain.CredentialDigest) (app domain.Application, found bool, err error)
	// 有効期限が、at 以前の申し込みを消す。
	DeleteExpired(ctx context.Context, at time.Time) error
}

type SessionStore interface {
	Create(ctx context.Context, digest domain.CredentialDigest, session domain.Session) error
	Find(ctx context.Context, digest domain.CredentialDigest) (session domain.Session, found bool, err error)
	// ログイン状態を消し、消したものを返す。
	Delete(ctx context.Context, digest domain.CredentialDigest) (session domain.Session, found bool, err error)
	// 有効期限が、at 以前のログイン状態を消し、消したものの、見分ける値を返す。
	DeleteExpired(ctx context.Context, at time.Time) ([]domain.SessionMark, error)
}

type SecretHasher interface {
	// 計算の枠を、1つ得る。空きがなければ、空くか、ctx が終わるまで待つ。
	Acquire(ctx context.Context) (HashSlot, error)
}

type HashSlot interface {
	// 秘密を変換する。呼ぶたびに、新しいソルトを作る。
	Hash(secret domain.Secret) (domain.SecretHash, error)
	// 保管した値の、計算の量と、ソルトで変換し、かかる時間が、一致する位置に依らない比べ方で、比べる。
	Verify(secret string, hash domain.SecretHash) (matched bool, err error)
	// アカウントがない場合のために、今の計算の量で、1回の計算を行い、結果を捨てる。
	Spend(secret string)
	// 枠を返す。何度呼んでもよい。
	Release()
}

type GuidanceSender interface {
	// 登録を続けるための案内を送る。credential は、行き先に含める資格である。
	SendRegistration(ctx context.Context, to domain.Contact, credential domain.Credential, expiresAt time.Time) error
	// 登録済みであることを伝える案内を送る。
	SendAlreadyRegistered(ctx context.Context, to domain.Contact) error
}

// 数えるのは、at から遡って、Window の間(at-Window より後)に加えた時刻である。
type RateLimiter interface {
	// keys のすべてが、上限に達していない場合にだけ、すべてに、at を加える。
	// 達しているものがあれば、何も加えず、keys の順で、最初のものを返す(ok は false)。1つの操作として行う。
	Take(ctx context.Context, at time.Time, keys ...domain.RateKey) (ok bool, exceeded domain.RateKey, err error)
	// Take と同じ判定だけを行い、加えない。
	Check(ctx context.Context, at time.Time, keys ...domain.RateKey) (ok bool, exceeded domain.RateKey, err error)
	// 判定せずに、keys のすべてに、at を加える。
	Add(ctx context.Context, at time.Time, keys ...domain.RateKey) error
	// key の数を消す。
	Reset(ctx context.Context, key domain.RateKey) error
	// Window を過ぎた時刻と、空になった単位を、すべて消す。
	Purge(ctx context.Context, at time.Time) error
}

type Event struct {
	Kind   EventKind
	Source string        // 送信元
	User   domain.UserID // 分かる場合。分からない場合は、空
	Limit  string        // 上限の超過の場合の、上限の名前
	Err    error         // 案内の送信の失敗の場合の、エラー
}

type EventRecorder interface {
	// 出来事を、発生時刻とともに記録する。失敗を返さない。
	Record(ctx context.Context, event Event)
}
```

- 出来事の種類(`EventKind`)は、ログインの成功、照合の失敗、ログアウト、登録の完了、ログイン状態がない・無効な操作の拒否、上限の超過、案内の送信の失敗の、7つである(仕様「記録」)。
- `UserDirectory` と `AccountStore` を分けるのは、連絡先と、変換した秘密を扱う操作を、登録の完了と、ログインに限るためである。
- `Register` の約束が、RL-07、RL-08、RL-31 の規則の置き場所である。保管のアダプターのテストで確かめる。
- `SessionStore` と `ApplicationStore` の `Find` は、有効期限を判定しない。判定は、ユースケースが、ドメインの `ValidAt` で行う。
- `RateLimiter` の `Take` の約束が、[ADR-0015](../adr/0015-rate-limit.md)「同時の要求」の規則の置き場所である。操作は、失敗を返せる(RL-31)。

## 入力ポート(`internal/usecase/inport`)

```go
// --- 加える

// ログイン状態が要る操作を、呼び出した側。ハンドラーが、要求から取り出して、そのまま入れる。
type Caller struct {
	Source      string // 送信元(接続の相手のアドレス。ポートの番号を除く)
	Credential  string // Cookie の資格。なければ、空
	SessionMark string // タブが示した、見分ける値。なければ、空
}

type RequestRegistration interface {
	Execute(ctx context.Context, in RequestRegistrationInput) error
}
type CheckRegistration interface {
	Execute(ctx context.Context, in CheckRegistrationInput) error
}
type CompleteRegistration interface {
	Execute(ctx context.Context, in CompleteRegistrationInput) error
}
type Login interface {
	Execute(ctx context.Context, in LoginInput) (LoginOutput, error)
}
type Logout interface {
	Execute(ctx context.Context, in LogoutInput) error
}
type CurrentSession interface {
	// ログイン状態がない、または、無効な場合は、拒否とせず、loggedIn を false にする(DD-19)。
	Execute(ctx context.Context, in CurrentSessionInput) (out SessionOutput, loggedIn bool, err error)
}
type FindPartner interface {
	Execute(ctx context.Context, in FindPartnerInput) (ProfileOutput, error)
}
type Sweep interface {
	Execute(ctx context.Context, in SweepInput) error
}

type RequestRegistrationInput struct{ Source, Contact string }
type CheckRegistrationInput struct{ Credential string }
type CompleteRegistrationInput struct{ Source, Credential, Handle, DisplayName, Secret string }
type LoginInput struct{ Source, Contact, Secret, PriorCredential string } // PriorCredential は、要求に付いていた資格
type LogoutInput struct{ Caller Caller }
type CurrentSessionInput struct{ Credential string }
type FindPartnerInput struct {
	Caller Caller
	Handle string
}
type SweepInput struct{} // 項目を持たない。口のメソッドに、入力ポートの型を含めるために置く(ADR-0003)

type ProfileOutput struct{ ID, Handle, DisplayName string } // ID は、相手を指定する値でもある(DD-1)
type SessionOutput struct {
	SessionMark string
	Me          ProfileOutput
}
type LoginOutput struct {
	Credential string // ハンドラーは、Cookie にだけ入れる
	ExpiresAt  time.Time
	Session    SessionOutput
}

type Notice int // 端末へ届ける知らせ。値は、NoticeSessionInvalidated だけである
type Field int  // 正しくない項目。FieldHandle、FieldDisplayName、FieldSecret

// --- 変える

type DeliverySink interface {
	Deliver(out MessageOutput) // 変えない
	Notify(n Notice)           // 加える。呼び出した側を、待たせない
}

type RejectedError struct {
	Reason Reason
	Fields []Field // ReasonInputInvalid の場合の、正しくない項目のすべて
}
```

- `SendMessageInput`、`ReadHistoryInput`、`SubscribeInput` は、`Identity` を、`Caller` に替える。`ListUsers` と `UserOutput` は、取り除く。
- 連絡先を持つ結果は、置かない。本人のプロフィールにも、連絡先を含めない(仕様「ログインとログアウト」3 は、識別名と表示名を示す)。RL-28 は、結果のデータ構造に、項目がないことで、満たす。
- 拒否の理由は、次の通り、改める。

| 理由(`Reason`) | 当たる場合 | 基準 |
|---|---|---|
| `ReasonSessionInvalid`(`ReasonIdentity` を替える) | ログイン状態がない、無効である、見分ける値が合わない | RL-25、RL-38 |
| `ReasonContactInvalid` | 申し込みの連絡先が、正しくない | RL-05 |
| `ReasonRegistrationInvalid` | 確認のための資格が、無効である(理由を、区別しない) | RL-08 |
| `ReasonInputInvalid` | 識別名、表示名、秘密が、正しくない(`Fields` に、すべて挙げる) | RL-05 |
| `ReasonHandleTaken` | 識別名が、使われている | RL-07 |
| `ReasonLoginFailed` | 照合の失敗(理由を、区別しない) | RL-15 |
| `ReasonRateLimited` | 上限を超えた。ログインの、連続した失敗を含む | RL-09、RL-16、RL-23 |

- `ReasonPartnerNotFound` は、相手の特定で、一致する利用者が居ない場合と、識別名の形式が正しくない場合にも、使う(RL-22)。`ReasonPartnerIsSelf` は、自分の識別名を指定した場合にも、使う。

## ユースケース(`internal/usecase`)

| 型 | 実装する口 | 使う出力ポート |
|---|---|---|
| `RequestRegistration`(加える) | `inport.RequestRegistration` | `AccountStore`、`ApplicationStore`、`RateLimiter`、`GuidanceSender`、`EventRecorder` |
| `CheckRegistration`(加える) | `inport.CheckRegistration` | `ApplicationStore` |
| `CompleteRegistration`(加える) | `inport.CompleteRegistration` | `ApplicationStore`、`AccountStore`、`RateLimiter`、`SecretHasher`、`EventRecorder` |
| `Login`(加える) | `inport.Login` | `AccountStore`、`SessionStore`、`RateLimiter`、`SecretHasher`、`DeliveryRegistry`、`EventRecorder` |
| `Logout`(加える) | `inport.Logout` | `SessionStore`、`DeliveryRegistry`、`EventRecorder` |
| `CurrentSession`(加える) | `inport.CurrentSession` | `SessionStore`、`UserDirectory` |
| `FindPartner`(加える) | `inport.FindPartner` | `SessionStore`、`UserDirectory`、`RateLimiter`、`EventRecorder` |
| `Sweep`(加える) | `inport.Sweep` | `SessionStore`、`ApplicationStore`、`RateLimiter`、`DeliveryRegistry` |
| `SendMessage`、`ReadHistory`、`Subscribe`(変える) | 今の通り | `SessionStore`、`EventRecorder` が加わる。`Subscribe` は、`UserDirectory` を使わなくなる |
| `ListUsers` | 取り除く | — |

時刻を使う型は、`now`(DD-8)を受け取ります。どの操作も、出力ポートが失敗を返した場合は、処理の失敗として返し、その先を行いません(RL-31)。仕様とADRから、そのままでは決まらない順と分岐は、次の通りです。

**操作している利用者の決定**(`resolveSession`。`resolveActor` を替える。WS-D7): 資格が空の場合、変換した値で引けない場合、有効期限を過ぎている場合、見分ける値が合わない場合は、拒否の出来事を記録して、`ReasonSessionInvalid` で拒否する。4つの場合を、区別しない。見分ける値が合わない場合に、ログイン状態を消さない(RL-38。後の利用者のものであるため)。`resolveConversation` は、変えない。相手を指定する値でない値は、利用者を引けず、`ReasonPartnerNotFound` になる(RL-24)。

**`RequestRegistration`**

1. 連絡先を検証する。正しくない場合は、拒否する(数えない)。
2. `Take`(送信元ごと、宛先ごとの順)。超えた場合は、記録して、拒否する。
3. `FindByContact` で、登録済みかを確かめる。登録済みの場合は、申し込みを保管せず、`SendAlreadyRegistered` を呼ぶ。そうでない場合は、資格を作り、`Replace` で保管してから、`SendRegistration` を呼ぶ。
4. 案内の送信が失敗した場合は、記録して、成功として返す(RL-11)。保管した申し込みは、取り消さない。

**`CheckRegistration`**: 資格を変換して、申し込みを引き、ない場合と、有効期限を過ぎている場合に、`ReasonRegistrationInvalid` で拒否する。数えず、記録しない。

**`CompleteRegistration`**

1. `CheckRegistration` と同じ判定を行う。
2. `Take`(送信元ごと)。超えた場合は、記録して、拒否する。
3. 識別名、表示名、秘密を、すべて検証し、正しくない項目を、まとめて拒否する。
4. 枠を得て、秘密を変換し、枠を返す。
5. 利用者のIDを作り、`Register` を呼ぶ。`ErrApplicationNotFound` は、`ReasonRegistrationInvalid` に、`ErrHandleTaken` は、`ReasonHandleTaken` に変換する。成功した場合は、記録する。

**`Login`**

1. 連絡先の形式が正しくない場合と、秘密が129文字以上の場合は、`Check`(送信元ごと)を行い、超えていれば、上限の拒否とする。超えていなければ、`Add`(送信元ごと)を行い、記録して、`ReasonLoginFailed` で拒否する。枠を得ず、計算を行わない。
2. 枠を得る。以後、どの経路でも、枠を返す。
3. `Check`(連絡先ごと、送信元ごとの順)。超えていれば、記録して、拒否する。アカウントを、引かない。
4. `FindByContact`。あれば `Verify`、なければ `Spend` を呼ぶ。
5. 照合に失敗した場合は、`Add`(連絡先ごと、送信元ごと)を行い、記録して(アカウントがある場合は、利用者のIDを含める)、`ReasonLoginFailed` で拒否する。
6. 成功した場合は、`Reset`(連絡先ごと)を行う。`PriorCredential` があれば、`Delete` し、消したものがあれば、`Invalidate` を呼ぶ。新しい資格と、見分ける値を作り、`Create` で保管して、記録する。前のログイン状態を、先に消すのは、途中で失敗した場合に、ログイン状態が、増える側ではなく、減る側に倒すためである。

**`Logout`**: 操作している利用者を決め、`Delete`、`Invalidate`、記録の順に行う。

**`FindPartner`**: 操作している利用者を決め、`Take`(利用者ごと)を行う。形式が正しくない識別名と、自分の識別名も、数える。識別名を検証し(正しくない場合は、`ReasonPartnerNotFound`)、`FindByHandle` で引き、引いた利用者が、本人の場合は、`ReasonPartnerIsSelf` で拒否する。

**`Subscribe`**: 操作している利用者を決め、口を、`sessionSink`(`viewerSink` を替える)に包んで、`Register` する。登録の後に、もう一度、ログイン状態を引き、なくなっていれば、登録を解除して、拒否する。決定と、登録の間に、無効にされた場合に、口が残らないようにするためである。

**`sessionSink`**: 登録した利用者、有効期限、`now` を持つ。`Deliver` は、有効期限を過ぎていれば、メッセージを渡さず、`Notify` を、1度だけ呼ぶ(DD-6)。`SessionInvalidated` は、`Notify` を呼ぶ。メッセージの変換は、今の通りである。

**`Sweep`**: `SessionStore.DeleteExpired`、`Invalidate`、`ApplicationStore.DeleteExpired`、`RateLimiter.Purge` の順に呼ぶ。1つが失敗しても、残りを行い、最初の失敗を返す。

## アダプター

### ハンドラー(`internal/adapter/httpapi`)

**経路**

| 要求 | 内容 | ログイン状態 | 呼ぶ入力ポート |
|---|---|---|---|
| `POST /api/registrations` | 登録の申し込み | 求めない | `RequestRegistration` |
| `POST /api/registrations/check` | 確認のための資格が、有効かを確かめる | 求めない | `CheckRegistration` |
| `POST /api/registrations/complete` | 登録の完了 | 求めない | `CompleteRegistration` |
| `GET /api/session` | 現在のログイン状態を返す | 求めない(見分ける値も、求めない) | `CurrentSession` |
| `POST /api/session/login` | ログイン | 求めない | `Login` |
| `POST /api/session/logout` | ログアウト | 求める | `Logout` |
| `POST /api/partner-lookup` | 相手の特定 | 求める | `FindPartner` |
| `GET`、`POST /api/partners/{partner}/messages` | 今の通り。`{partner}` は、相手を指定する値である | 求める | 今の通り |
| `GET /api/stream?mark=…` | 配信の接続 | 求める | `Subscribe` |
| `GET /api/users` | 取り除く | — | — |

- 複数の利用者を返す経路と、識別名の完全一致のほかで、利用者を探せる経路は、ない(RL-24 の、詳細設計の確認)。
- 送信元の確認は、今の通りである。加える POST の経路は、すべて、状態を変える要求として、確認の対象になる(RL-30)。
- 加える操作の、要求の本体は、8,192 バイトまで読む。最も大きい、登録の完了の入力が、JSON の、どの表記でも収まる値である。

**呼び出した側の取り出し**: 送信元は、接続の相手のアドレスから、ポートの番号を除いたものとする([ADR-0015](../adr/0015-rate-limit.md)「送信元」)。資格は、Cookie から、見分ける値は、DD-4 の場所から取り出し、そのまま、`Caller` に入れる。判定は、行わない。

**Cookie**([ADR-0013](../adr/0013-login-state.md)「Cookie の属性」): 名前は、`chat_session`、`Path` は、`/` とする。ログインの成功の応答で、`LoginOutput` の資格と期限を入れる。ログアウトの成功の応答で、破棄させる。ログイン状態が無効な操作の拒否では、破棄させない(RL-38。ブラウザの資格は、後の利用者のものでありうる)。

**データの形**(JSON)

| 対象 | 形 |
|---|---|
| プロフィール | `{"id": "…", "handle": "alice_01", "displayName": "アリス"}` |
| ログイン状態 | `{"mark": "…", "me": プロフィール}` |
| 申し込みの要求 | `{"contact": "…"}` |
| 資格の確認の要求 | `{"credential": "…"}` |
| 登録の完了の要求 | `{"credential": "…", "handle": "…", "displayName": "…", "secret": "…"}` |
| ログインの要求 | `{"contact": "…", "secret": "…"}` |
| 相手の特定の要求 | `{"handle": "…"}` |
| 申し込み、資格の確認、登録の完了、ログアウトの、成功の応答 | `{}` |
| ログインの応答 | `{"session": ログイン状態}` |
| 現在のログイン状態の応答 | `{"session": ログイン状態}`。ない場合は、`{"session": null}` |
| 相手の特定の応答 | `{"partner": プロフィール}` |
| 入力の検証の拒否 | `{"error": "input_invalid", "fields": ["handle", "displayName", "secret"]}`。正しくない項目の名前だけを含む |
| 配信の知らせ | `{"type": "session_invalidated"}` |

- 資格は、応答の本体に、含めない。メッセージの形は、変えない(`senderId`、`partnerId` は、利用者のIDである)。

**応答の種類**(加える・変えるもの)

| 場合 | 状態コード | 符号 |
|---|---|---|
| `ReasonSessionInvalid`(`ReasonIdentity` の行を替える) | 401 | `session_invalid` |
| `ReasonLoginFailed` | 401 | `login_failed` |
| `ReasonHandleTaken` | 409 | `handle_taken` |
| `ReasonContactInvalid` | 422 | `contact_invalid` |
| `ReasonRegistrationInvalid` | 422 | `registration_invalid` |
| `ReasonInputInvalid` | 422 | `input_invalid` |
| `ReasonRateLimited` | 429 | `rate_limited` |

**配信の接続**: 口(`streamSink`)に、`Notify` を加える。知らせを受けると、待ち行列に残るメッセージを書かずに、知らせを書き込み、接続を閉じて、登録を解除する。`Subscribe` が拒否した場合に、接続を受け付けないことは、変えない(「開発者の確認が要る点」4)。

### 保管(`sqlitestore`、`pgstore`)

どちらも、`UserDirectory`、`AccountStore`、`ApplicationStore`、`SessionStore`、`MessageStore` を実装します。表は、次の通りです。`conversations` と `messages` は、変えません(利用者の列には、DD-1 のIDが入ります)。

```sql
CREATE TABLE IF NOT EXISTS users (
  id           TEXT PRIMARY KEY,
  contact      TEXT NOT NULL UNIQUE,
  handle       TEXT NOT NULL UNIQUE,
  display_name TEXT NOT NULL,
  secret_hash  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS applications (
  contact           TEXT PRIMARY KEY,
  credential_digest TEXT NOT NULL UNIQUE,
  expires_at_ms     BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
  credential_digest TEXT PRIMARY KEY,
  mark              TEXT NOT NULL UNIQUE,
  user_id           TEXT NOT NULL REFERENCES users (id),
  expires_at_ms     BIGINT NOT NULL
);
```

- `users` の、連絡先と、識別名の制約が、重複を防ぐ(RL-07、RL-08)。値は、揃えた形で入る(RL-06)。
- `applications` の主キー(連絡先)が、同じ連絡先の、有効な申し込みを、1つにする(RL-04)。完了した申し込みは、行を消す(RL-10)。
- 資格の列には、変換した値だけが入る(RL-26)。時刻は、`sent_at_ms` と同じ形である。
- PostgreSQL では、今の表の整数の列を、64ビットの型にし、`conversations.id` を、自動で採番する列にする。そのほかの定義は、2つの保管先で、同じにする。
- あらかじめ入れる行は、ない(RL-32)。

**口**(`sqlitedb`、`pgdb`。DD-15)

| 操作 | 内容 |
|---|---|
| `Open`、`Close` | 接続の指定を受け取って開き、閉じる。ドライバの登録と、接続の指定の組み立ては、口の中にある |
| `Exec` | 文を実行し、変わった行の数を返す |
| `QueryRow` | 1行を読む。行がない場合は、エラーとせず、`found` を false にする |
| `Query` | 複数の行を、行ごとの関数に渡し、読み終えて、閉じる |
| `InTx` | 関数を、1つのトランザクションの中で呼ぶ。関数が、エラーを返した場合は、取り消す。中では、上の3つを使える |

- 文を受け取る引数は、口の、公開しない、文字列の型である。値は、文とは別の引数で渡す。表の定義も、アダプターの定数として、口に渡す。
- PostgreSQL の接続の指定は、`-pg-url` の内容(パスワードを含まない)、パスワード、ロックを待つ時間である(DD-14)。経路の暗号化は、指定しない(設置環境を扱うスライスで定める)。

**同時の書き込み**(DD-16)

| 操作 | SQLite | PostgreSQL |
|---|---|---|
| `Save` の位置 | 今の通り(書き込みを、1つずつ行う) | 会話を入れた後に、会話の行を、ロックして引き、その後で、次の位置を決める |
| `Register` | 申し込みを消し(消えた行がなければ、`ErrApplicationNotFound`)、利用者を、制約に当たれば、何もしない書き方で入れる。入らなかった場合は、取り消して、連絡先が登録済みなら `ErrApplicationNotFound`、そうでなければ `ErrHandleTaken` を返す | 同じ手順。同じ資格の完了は、申し込みの行を消す時点で、先のトランザクションの終わりを待つ |
| `Replace` | 連絡先の制約に当たれば、資格と期限を書き換える、1つの文 | 同じ |
| `Delete`(ログイン状態) | 消した行を返す、1つの文 | 同じ |

### そのほかの、出力側のアダプター

| パッケージ | 実装する出力ポート | 内容 |
|---|---|---|
| `argon2hasher` | `SecretHasher`、`HashSlot` | DD-10、DD-11。枠は、数を限った待ち行列で表す。`Verify` は、保管した文字列から、計算の量と、ソルトを読む。読めない文字列は、エラーとする。`Spend` は、決まったソルトで計算する |
| `fileguidance` | `GuidanceSender` | 起動時に、置き場所と、アプリの場所を受け取る。1通を、1つのファイルに書く。ファイルの名前は、書いた時刻と、乱数から作り、宛先を含めない。外部へ、何も送らない。ログに、書かない |
| `memratelimit` | `RateLimiter` | 単位ごとに、加えた時刻を、メモリに持ち、1つのロックで守る。時刻は、引数で受け取る |
| `slogevents` | `EventRecorder` | DD-13。項目は、`event`(出来事の種類)、`source`、`user_id`、`limit`、`error` とし、ない項目は、書かない |
| `memdelivery` | `DeliveryRegistry` | 口を、ログイン状態でも引けるようにし、`Invalidate` を加える。ロックを持ったまま、口を呼ばないことは、今の通りである |

案内の文面は、次の通りです(日本語だけ。RL-D2)。有効期限は、協定世界時で示します(宛先の、時刻の基準が、分からないため)。

```
宛先: <連絡先>
件名: 登録の手続きのご案内

次の行き先を開いて、登録を続けてください。
<アプリの場所>/#register=<資格>

有効期限: 2026-12-15 04:05(協定世界時)
この案内に、心当たりがない場合は、何もしなくて構いません。
```

```
宛先: <連絡先>
件名: 登録についてのお知らせ

この連絡先は、既に登録されています。ログインの画面から、ログインできます。
```

### 定期的な処理の入口(`internal/adapter/interval`)

`inport.Sweep` を、1分ごとに呼びます(DD-7)。失敗は、処理の失敗として、ログに書き、次の回も呼びます。停止の合図で、終わります。判定を、持ちません。

## 組み立てと、起動時の指定(`cmd/server`)

- `build` は、ハンドラー、定期的な処理の口、後始末の関数を返す。`main` が、定期的な処理の入口を起動する。通しのテストは、口を、直接呼ぶ。
- 保管のアダプターは、指定に応じて、どちらか一方だけを生成し、5つの出力ポートの型の変数で受ける。
- 起動時の指定(`options`)に、`now` を加える。引数では、受け取らず、`main` が、標準ライブラリの関数を入れる(DD-8)。

| 引数 | 内容 | 既定 |
|---|---|---|
| `-db` | SQLite の保管の場所(今の通り)。`-pg-url` と、どちらか一方だけを指定する | なし |
| `-pg-url` | PostgreSQL の接続の指定(`postgres://<利用者>@<名前>:<ポート>/<データベース>`)。パスワードを、含めない | なし |
| `-pg-password-file` | PostgreSQL のパスワードを置いたファイルの場所。`-pg-url` とともに、必ず指定する | なし |
| `-guidance-dir` | 案内を書き出す場所 | なし(必ず指定する) |
| `-public-url` | 行き先に含める、アプリの場所([ADR-0014](../adr/0014-guidance-delivery.md)) | なし(必ず指定する) |

指定の誤り(両方、または、どちらもない。パスワードのファイルを読めない)は、理由を示して、起動を失敗させます。

## 開発環境

`compose.yaml` を、次の通り、改めます([ADR-0011](../adr/0011-runtime-store.md)「開発環境」)。

| サービス | 内容 |
|---|---|
| `db`(加える) | PostgreSQL の公式のイメージ(版を固定する)。パスワードは、`secrets` のファイルから読ませる。保管データは、ボリュームに置く。ポートを、公開しない。状態の確認を持つ |
| `app`(変える) | `-pg-url`、`-pg-password-file`、`-guidance-dir /guidance`、`-public-url http://localhost:8080` で起動する。`db` の状態の確認が通ってから、起動する。案内の置き場所を、ボリュームにする。SQLite のボリュームは、取り除く |
| `postgres-test`(加える。検査のためのサービス) | `db` と同じイメージ。保管データを、メモリの上に置く。動作検証の保管データを、使わない |
| `go`(変える) | `postgres-test` の状態の確認が通ってから、動く。接続の指定と、パスワードのファイルの場所を、環境変数(`CHAT_TEST_PG_URL`、`CHAT_TEST_PG_PASSWORD_FILE`)で受け取る |
| `guidance`(加える。道具のためのサービス) | 案内のボリュームを、読むだけの形で見せ、最新の1通を示す。既にあるイメージを使う |

- `secrets` のファイルの場所は、`${CHAT_PG_PASSWORD_FILE:?…}` と書き、指定がない場合に、理由を示して、失敗させる。Compose は、どのサービスを動かす場合も、ファイルの全体を読むため、起動と、`make check` の両方が、失敗する。
- `scripts/new-pg-password.sh <場所>` は、乱数から、パスワードを作り、DD-18 の許可で、ファイルに書く。既にある場合は、書き換えずに、失敗する。
- `Makefile` に、`guidance`(最新の案内を示す)を加える。`server-test` は、終わった後に、成否に依らず、`postgres-test` を止めて、消す。PostgreSQL の接続の指定がない場合、`pgstore` のテストは、飛ばさずに、失敗する。
- `.gitignore` と `.dockerignore` に、`.env` を加える。実行用のイメージに、案内の置き場所(`/guidance`)を、保管データの置き場所と同じ形で、加える。
- プルリクエストに対する検査の定義に、`make check` の前の手順として、パスワードのファイルと、環境ファイルを作る手順を加える。置き場所は、実行ごとの、一時的な場所とする。

## クライアント

責務の分け方と、依存の向きは、変えません。

| 責務 | 加える・変えるもの |
|---|---|
| 状態と手順(`src/chat/`) | 状態に、画面(起動中、ログイン、登録の申し込み、登録の入力、チャット)と、本人のプロフィールを持つ。手順に、起動、ログイン、ログアウト、登録の申し込み、資格の確認、登録の完了、相手の特定、ログイン状態を失ったときの扱いを加える。`users`、`selectUser`、`selectPartner` は、取り除く |
| 通信(`src/api/`) | `Transport` から、`listUsers` を取り除き、上の操作を加える。`openStream` は、知らせを受ける関数も受け取る。仮の身元を入れる箇所を、取り除く |
| 表示(`src/ui/`) | 画面ごとの部品を加える(「配置と、パッケージ」)。利用者の選択と、相手の候補の部分を、取り除く |
| 起動(`src/main.ts`) | 場所の断片を読んで、`Chat` に渡す |

- **見分ける値**: 通信が、ログインと、現在のログイン状態の応答から受け取って、自分で持ち、以後の要求と、配信の接続に付ける。付ける箇所は、要求を送る関数の、1箇所である。状態と手順は、この値を扱わない。ページの外(ブラウザの保管の機能)には、置かない。
- **起動**: 場所の断片が、`#register=` で始まる場合は、資格の確認を呼び、有効なら、登録の入力を、無効なら、無効であることを示す。ログイン状態は、確かめない。そのほかの場合は、現在のログイン状態を取得し、あればチャットを、なければログインの画面を示す。
- **登録の完了の後**: 完了を示し、ログインの画面への移動(断片のない場所の、読み込み直し)を示す。ログイン状態は、与えられない(仕様「登録する」4)。
- **ログインの成功**: 状態を、チャットに替え、配信の接続を開く。会話は、開いていない。
- **相手の特定の成功**: 結果のプロフィールを、相手として、会話を開く。今の `selectPartner` の、会話を開く手順(履歴の取得、10秒の待ち、替える前の結果を捨てること)を、そのまま使う。
- **ログイン状態を失ったとき**(RL-18、RL-38): 操作が、`session_invalid` で拒否された場合と、配信の知らせを受けた場合に、配信の接続を閉じ、見分ける値と、会話についての状態を、すべて消して、ログインの画面に替える。この後に届いた、前の要求の結果は、捨てる(今の、利用者の選び直しと、同じ仕組みを使う)。
- **待つ時間**: 加える操作は、10秒を待ち、応答がない場合、処理の失敗、応答を得られなかった場合に、操作できなかったことを示す(仕様「拒否と失敗」)。
- **端末の検証**: 加える入力には、検証の写しを、持たない。正しくない項目は、サーバーの拒否で示す。
- 秘密の入力欄は、入力した文字を、隠す。

**文言**

| 示す場合 | 文言 |
|---|---|
| 入力欄の名前 | 「メールアドレス」「パスワード」「識別名」「表示名」「相手の識別名」 |
| 操作の名前 | 「ログイン」「ログアウト」「登録を申し込む」「登録する」「会話を開く」 |
| 申し込みを受け付けた | 「案内を送りました。案内の行き先を開いて、登録を続けてください。届かない場合は、もう一度、申し込んでください」 |
| `contact_invalid` | 「メールアドレスの形式が、正しくありません」 |
| `rate_limited`(すべての操作) | 「回数の上限を超えました。時間を置いて、もう一度お試しください」 |
| `registration_invalid` | 「この案内は、使えません。もう一度、登録を申し込んでください。登録を済ませている場合は、ログインできます」 |
| `input_invalid` の、識別名 | 「識別名は、3〜20文字の、英字の小文字、数字、「_」で入力してください」 |
| `input_invalid` の、表示名 | 「表示名は、1〜30文字で入力してください。改行などの、使えない文字は、含められません」 |
| `input_invalid` の、秘密 | 「パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください」 |
| `handle_taken` | 「この識別名は、使われています。別の識別名を入力してください」 |
| 登録が完了した | 「登録が完了しました。ログインしてください」 |
| `login_failed` | 「メールアドレスか、パスワードが違います」 |
| `partner_not_found` | 「利用者が、見つかりません」 |
| `partner_is_self` | 「自分自身は、相手にできません」 |
| 操作できなかった | 「操作できませんでした。もう一度お試しください」 |
| ログインした利用者 | 本人の表示名と、識別名を示す |

## 仮実装の箇所

本スライスは、仮実装を置きません。今の仮実装を、次の通り、置き換えます(RL-33)。

| 仮実装 | 置き換え |
|---|---|
| WS-T1 `fixeduser`。`UserID` に、識別名を使うこと | パッケージを取り除く。保管のアダプターが、`UserDirectory` を実装する。DD-1 |
| WS-T2 `provisionalIdentity`、`streamIdentity`、`resolveActor`、入力の `Identity` | `Caller` と、`resolveSession` に替える |
| WS-T2 クライアントの、利用者の選択と、仮の身元を入れる箇所 | ログインと、見分ける値に替える |
| WS-T2、WS-T3 `UserDirectory.List`、`inport.ListUsers`、`UserOutput`、`usecase.ListUsers`、`GET /api/users`、クライアントの `listUsers`、`users`、相手の候補 | 取り除く。相手の特定に替える |

組み立ての、仮実装の印も、取り除きます。

## テストの割り当て

置き場所ごとの、対象と、外側の部品の替え方は、次の通りです。今の置き場所のうち、挙げていないものは、変えません。

| 置き場所 | 対象 | 外側の部品の替え方、保管先 |
|---|---|---|
| `internal/domain` | 4つの入力の、揃え方と、検証の境界。資格の変換。有効期限の境界 | — |
| `internal/usecase` | 判定の順序、拒否、記録する出来事、失敗のときに行わないこと | 出力ポートを、偽の実装に替える。`now` に、進められる関数を渡す |
| `sqlitestore` | 出力ポートの約束(重複、置き換え、消すこと、同時の書き込み、保管と再現)。問い合わせとして解釈されうる文字列 | インメモリ。同時の書き込みと、再起動は、一時的なファイル |
| `pgstore` | `sqlitestore` と同じ約束を、同じ内容で確かめる(共通にしない。[ADR-0011](../adr/0011-runtime-store.md)) | `postgres-test`。DD-17。再起動は、閉じて、開き直す |
| `sqlitedb`、`pgdb` | 橋渡しだけで決まる振る舞い(行がない場合、取り消し) | 同上 |
| `argon2hasher` | 変換と照合、保管する形の読み取り、同じ秘密から、異なる値になること、枠の数 | — |
| `fileguidance` | 書き出す内容(宛先は1つ、行き先、有効期限。登録済みの案内は、資格を含まない)。書けない場合に、失敗を返すこと | テストごとの、一時的な場所 |
| `memratelimit` | N 回目と、N+1 回目、T の経過、複数の上限、同時の `Take`、`Purge` | 時刻を、引数で渡す |
| `slogevents` | 項目と、1行に1つであること | — |
| `interval` | 間隔を置いて呼ぶこと、失敗の後も続けること、停止 | 入力ポートを、偽の実装に替える。間隔は、短い値を渡す |
| `httpapi` | 経路、要求の読み取り、Cookie の属性と破棄、呼び出した側の取り出し、理由から応答への対応、知らせの書き込み | 入力ポートを、偽の実装に替える |
| `cmd/server` | ハンドラーから保管までを通す。案内を読んで、登録からログインまでを行う補助を持つ | `build`。SQLite のインメモリ。実際の秘密のアダプター。案内は、一時的な場所。`now` は、進められる関数。送信元は、要求ごとに、接続の相手のアドレスを替える |
| `client/src/chat` | 画面の切り替え、拒否と文言の対応、ログイン状態を失ったときの扱い、10秒の待ち | `Transport` を、偽の実装に替える |
| `e2e/tests` | 登録から、やり取りまで。同じブラウザの、2つのタブ | テストごとに、サーバーを、`-db :memory:` と、一時的な案内の場所で起動する。案内のファイルから、場所の断片を読み、サーバーの場所と合わせて開く |

受け入れ基準ごとの割り当ては、次の通りです。確認の手段は、仕様「受け入れ基準」の通りです。

| 基準 | テスト |
|---|---|
| RL-01 | `usecase`: 申し込みは、利用者を作らない。`cmd/server`: 案内が書き出される。完了の前は、ログインできず、識別名は、特定されない |
| RL-02 | `cmd/server`: 完了の後に、ログインできる。完了の応答に、Cookie がない。`sqlitestore`(ファイル)、`pgstore`: 開き直した後に、利用者が残る。E2E: 申し込んだものとは別のブラウザコンテキストで、完了する |
| RL-03 | `usecase`: 登録済みの場合に、申し込みを保管せず、登録済みの案内を呼び、同じ結果を返す。`fileguidance`: 資格を含まない。`cmd/server`: 2つの応答が、同じである |
| RL-04 | `sqlitestore`、`pgstore`: 置き換えた後に、以前の変換した値で、引けない。`cmd/server` |
| RL-05 | `domain`: 基準が挙げる境界。`usecase`: 正しくない項目を、すべて返す。`httpapi`: `fields` の応答。E2E: 9文字の秘密と、「-」を含む識別名が拒否され、入力し直せる |
| RL-06 | `domain`: 揃え方。`cmd/server`: 大文字だけが違う連絡先は、登録済みの案内になり、識別名は、使われているとして拒否される |
| RL-07 | `usecase`: `ErrHandleTaken` の変換。`sqlitestore`(ファイル)、`pgstore`: 同じ識別名の、同時の `Register` は、1つだけ成功し、もう一方の申し込みが残る |
| RL-08 | `domain`: 24時間の直前と、ちょうど。`usecase`: 無効の4つの場合が、同じ理由になり、検証と、重複の判定に進まない。`sqlitestore`(ファイル)、`pgstore`: 同じ申し込みの、同時の `Register`。`cmd/server`: 時刻を進める |
| RL-09 | `memratelimit`: 境界。`usecase`: 上限の順。拒否した場合に、保管と案内を呼ばない。`cmd/server`: 宛先ごとの5回目と6回目、24時間の経過、登録済みの連絡先。送信元ごとの20回目と21回目、30回目と31回目 |
| RL-10 | `sqlitestore`、`pgstore`: `DeleteExpired`。`Register` の後に、申し込みがない。`memratelimit`: `Purge`。`usecase`: `Sweep` が、3つを呼ぶ。`cmd/server`: 時刻を進めて、定期的な処理の口を呼ぶ |
| RL-11 | `usecase`: 案内の失敗で、成功を返し、記録する。`cmd/server`: 書けない置き場所で、応答が同じであり、ログに、失敗が現れる |
| RL-12 | `usecase`。`cmd/server`: プロフィールが返り、特定、会話を開く操作、送信ができる。大文字の連絡先。E2E |
| RL-13 | `httpapi`: Cookie の期限。`sqlitestore`(ファイル)、`pgstore`: 開き直した後に、ログイン状態を引ける。E2E: 新しいタブ、読み込み直し、Cookie を引き継いだ、新しいブラウザコンテキスト。サーバーの起動し直しは、動作検証 |
| RL-14 | `cmd/server`: 2つの資格。一方のログアウトの後に、もう一方が使える |
| RL-15 | `usecase`: 4つの場合が、同じ理由になる。`cmd/server`: 応答が同じである |
| RL-16 | `usecase`: 枠、判定、照合、加える順。成功で、連絡先ごとの数を消す。形式が正しくない入力は、送信元ごとにだけ数える。`cmd/server`: 10回と11回目、15分の経過、9回の後の成功、アカウントのない連絡先、送信元ごとの30回 |
| RL-17 | `domain`: 14日の直前と、ちょうど。`usecase`: 示された資格を採らず、新しく作る。前のログイン状態を消す。`cmd/server`: 時刻を進める。操作で延びない。B としてのログインで、前の資格が無効になる |
| RL-18 | `usecase`: ログアウト、後のログイン、定期的な処理が、`Invalidate` を呼ぶ。`sessionSink` が、期限の後に渡さない。登録の後の確かめ直し。`memdelivery`: `Invalidate` の後は、渡さない。`httpapi`: 知らせを書いて閉じ、残りを書かない。`cmd/server`: 配信の接続に、知らせが届き、後のメッセージが届かない。E2E: 2つのタブの一方でのログアウト。順にログイン |
| RL-19 | `cmd/server`: ログアウトの後、写し取った資格で、拒否される。Cookie を破棄させる応答。E2E |
| RL-38 | `usecase`: 見分ける値が合わない場合に拒否し、ログイン状態を消さない。`cmd/server`: 5つの操作が拒否され、B のログイン状態が残る。`client/src/chat`: 拒否で、ログインの画面に替わり、内容が消える |
| RL-20 | `sqlitestore`、`pgstore`: 完全一致。`cmd/server`: 大文字の入力。識別名の一部。E2E |
| RL-21 | `usecase`: 特定は、保管と配信を呼ばない。E2E |
| RL-22 | `usecase`: 理由。`httpapi`: 居ない場合と、形式が正しくない場合の応答が、同じである |
| RL-23 | `usecase`: 形式が正しくない入力も数える。`cmd/server`: 60回目と61回目 |
| RL-24 | `cmd/server`: 識別名そのもの、連番、どの利用者のものでもない値が、存在しない相手と同じ応答になる。2人が特定した値が、同じである。経路は、「ハンドラー」の表で確かめる |
| RL-25 | `usecase`: `resolveSession`。`httpapi`: 取り出し。`cmd/server`: 5つの操作が、資格なし、無効な資格で、相手の有無に依らず、同じ応答になる |
| RL-26 | `argon2hasher`。`sqlitestore`、`pgstore`: 資格の列が、変換した値である。`cmd/server`: ログと、拒否と失敗の応答に、秘密と資格が現れない |
| RL-27 | `usecase`: 出来事ごとの記録と、項目。`slogevents`。`cmd/server`: 「記録」の出来事が、ログに現れ、連絡先が現れない。改行を含む入力で、行が増えない |
| RL-28 | `cmd/server`: 特定の結果、メッセージ、配信に、連絡先が現れない |
| RL-29 | `sqlitestore`、`pgstore`: 問い合わせとして解釈されうる文字列。`fileguidance`: 宛先。E2E: 画面の記述として解釈されうる表示名が、文字として示される |
| RL-30 | `httpapi`: 加える POST の経路が、別のオリジンからの要求を拒否する。Cookie の `SameSite` |
| RL-31 | `usecase`: 出力ポートごとの失敗で、ログイン状態を与えず、拒否と同じ側に倒す。`sqlitestore`、`pgstore`: `Register` の途中の失敗で、利用者がなく、申し込みが残る。`client/src/chat`: 操作できなかったことの表示 |
| RL-32 | `sqlitestore`、`pgstore`: 新しい保管先に、利用者がない。`cmd/server`: 登録の前は、どの連絡先でも、ログインできない |
| RL-34 | `fileguidance`: 書き出すだけである(通信に関わるものを、`import` しない)。そのほかは、ADRの確認 |
| RL-37 | WS-34〜WS-37 と同じ。手順1で、検出の確認を行う |

- RL-33、RL-35、RL-36 は、自動テストの対象ではない。確認の手段は、仕様の通りである。
- 引き継ぐ基準(WS-01〜WS-18、WS-23〜WS-38)のテストは、利用者を、登録とログインで用意する形に、書き換える。確かめる内容は、変えない。
- 取り除くテスト: `fixeduser` のテスト。`ListUsers` のテスト(`usecase`、`httpapi`、`cmd/server`)。WS-19、WS-20、WS-21 のテスト(RL-12、RL-20、RL-25 のテストが、替わる)。
- 秘密の変換を通るテストは、実際の計算を行う。実行の時間は、「実装の工程で確かめること」の通り、測る。

## 実装の順序

1. 検査の設定と、骨組み。加えるパッケージを、空で置き、構造の検査と、depguard の設定を改める。依存物(`pgx`、`golang.org/x/crypto`)を加える。口の `import` の制限について、検出の確認を行う(`pgx` を含む)。
2. 口(`sqlitedb`)を書き、SQLite のアダプターを、口を通す形に書き換える。今のテストが、通る。
3. 開発環境(`compose.yaml`、環境ファイルの見本、スクリプト、`Makefile`、プルリクエストに対する検査の定義)。口(`pgdb`)と、PostgreSQL のアダプターの、今の操作(`MessageStore`)と、そのテスト。README の、端末を用意する手順。
4. ドメイン。
5. 出力ポート、入力ポート、ユースケース。加えるものを、今のものと並べて置く(仮実装は、まだ、取り除かない)。
6. 出力側のアダプター(保管の、加える操作。秘密、案内、上限、記録、配信)。
7. ハンドラー、定期的な処理の入口、組み立て。この手順で、仮実装(サーバー)を取り除き、今の操作を、`Caller` に替える。サーバーの検査と、自動テストが、通る。E2Eテストは、手順9まで、通らない。
8. クライアント(状態と手順、通信、表示の順)。仮実装(クライアント)を取り除く。
9. E2Eテスト。今のテストの書き換えを含む。
10. README(起動、案内を読む手順、パスワードを替える手順、使わなくなるボリュームを消す手順、動作検証)と、`docs/personal-data.md`。実際に行って、確かめたものを書く。

## 実装の工程で確かめること

ADRが、実装の工程で確かめるとした事項は、それぞれのADRの「確かめたこと、確かめていないこと」に従います。本書で加わるのは、次です。いずれも、AIの理解であり、本書の時点(2026-12-14)では、確かめていません。

| 事項 | 確かめる手段 | 満たせなかった場合 |
|---|---|---|
| PostgreSQL で、行のロックと、「制約に当たれば、何もしない」書き方が、先のトランザクションの終わりを待つこと(DD-16) | `pgstore` の、同時の書き込みのテスト(手順3、手順6) | 手段を改め、本書を直す。保管先の側の排他で、書けない場合は、開発者に相談する |
| SQLite のドライバの版で、消した行を返す文と、制約に当たれば書き換える文が、使えること | `sqlitestore` のテスト(手順6) | 同じトランザクションの中の、複数の文に分ける |
| `pgx` に、パスワードと、ロックを待つ時間を、接続の設定として渡せること(DD-14) | `pgdb` のテスト(手順3) | ロックを待つ時間は、トランザクションごとの指定に替える。渡せない場合は、開発者に相談する |
| Compose で、状態の確認が通るまで、依存するサービスの起動を待たせられること。1回だけの実行(`run`)でも、同じであること(DD-18) | 手順3で、実行する | アプリと、テストの側で、接続できるまで、決まった時間、繰り返す |
| 管理者でない利用者として動くコンテナが、DD-18 の許可のファイルを、読めること。PostgreSQL のイメージが、同じファイルを、読めること | 手順3で、実行する | [ADR-0011](../adr/0011-runtime-store.md)「確かめていないこと」の通り、開発者に相談する |
| PostgreSQL のイメージの、保管データの置き場所と、状態の確認に使う命令 | 手順3で、公開のページを確かめて、実行する | — |
| 場所の断片が、サーバーへの要求に、含まれないこと(DD-12) | E2Eテスト(手順9)で、サーバーのログと、要求を確かめる | 資格を、行き先から読んだ後の扱いを、開発者に相談する |
| 秘密の変換を通るテストの、実行の時間(`-race` を含む。[ADR-0012](../adr/0012-secret-hashing.md)「帰結」) | 手順7で、`make server-test` の時間を測り、作業の報告に書く | 妨げになる場合は、開発者に相談する(DD-11) |
| 1つの手順の、実行の時間の増え方([ADR-0011](../adr/0011-runtime-store.md)「確かめていないこと」) | 手順3、手順9で測り、作業の報告に書く | — |

## 完了時に行うこと

- **アーキテクチャ概要に、実装の通りに書くもの**: 本書の、「配置と、パッケージ」から「テストの割り当て」の置き場所の表までの内容と、実行時の構成(保管先、認証)。「仮実装の箇所」は、なくなる。
- **レビューで確かめる事項に、加えるもの**: 保管からの再現に限る関数(`RestoreContact` など)。口の中で、文を組み立てないこと。定数の文の中に、値を書かないこと。2つの保管のアダプターのテストが、同じ約束を確かめていること。組み立てが、口を `import` しないこと。ハンドラーが、資格を、Cookie のほかに入れないこと。エラーの文面と、記録に、連絡先、秘密、資格を含めないこと。`compose.yaml` で、PostgreSQL のポートを、公開しないこと。
- **スライスの完了時の記録**: 境界要素は、本書の「出力ポート」「入力ポート」が、加えるものと、変えるものの、起点である。
- **後続に送る事項**: 仕様「後続に送る事項」のほかに、本書から送るものは、次である。置き場所は、開発者に確かめる。
  - 有効期限の到来の知らせの遅れと、配信の接続の拒否の扱い(「開発者の確認が要る点」1、4)。再接続を扱うスライス(UC-13)で見直す。
  - 案内を、応答の前に送ること(DD-12)。実際に届ける手段を加えるスライスで見直す。
- **詳細設計にだけある理由**: DD-1、DD-3、DD-7、DD-8、DD-13 の理由を、残すかどうかを、開発者に確かめる。
