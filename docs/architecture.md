# アーキテクチャ概要

本書は、今、コードが、どうなっているかを示します。1枚だけ持ち、実装と一致させ続けます([CLAUDE.md](../CLAUDE.md)「開発の流れ」)。

- 本書が示すのは、切断からの復帰の完了の後に、クライアントの状態と手順を、関心ごとのファイルに分けた時点(2026-12-21)の姿である。機能スライスの完了の処理で、実装に合わせて直す。
- 振る舞いと受け入れ基準は、仕様([ウォーキングスケルトン](specs/walking-skeleton.md)の WS、[登録とログイン](specs/registration-login.md)の RL、[多言語対応](specs/multilingual.md)の ML、[会話の一覧と履歴](specs/conversation-list-history.md)の CL、[切断からの復帰](specs/reconnection.md)の RC)に、構造と技術要素の判断と、その理由は、ADR([一覧](adr/index.md))にある。本書では、繰り返さず、IDと、節の名前で参照する。
- 起動、検査とテストの手順は、[README](../README.md)「手順」に、取得する個人データの一覧は、[docs/personal-data.md](personal-data.md) にある。
- 本書と、コードが食い違う場合は、コードが、今の姿である。食い違いを見つけた場合は、本書を直す。

## 実行時の構成

- サーバーは、1つのプロセスである。クライアントの配布物、操作の要求(HTTP)、配信の接続(WebSocket)を、1つのポートで受け付ける([ADR-0005](adr/0005-communication.md)、[ADR-0009](adr/0009-dev-environment.md))。
- 利用者、申し込み、ログイン状態、会話、メッセージは、保管先に置く。通常の起動と、動作検証の保管先は、PostgreSQL であり、自動テストと、E2Eテストの保管先は、SQLite である([ADR-0011](adr/0011-runtime-store.md))。
- 接続中のタブ(配信の宛先)と、頻度の上限を数える値は、プロセスのメモリに保持し、再起動で消える([ADR-0007](adr/0007-delivery-registry.md)、[ADR-0015](adr/0015-rate-limit.md))。
- 認証は、連絡先と秘密の照合と、Cookie の資格による([ADR-0012](adr/0012-secret-hashing.md)、[ADR-0013](adr/0013-login-state.md))。連絡先への案内は、メールとしては送らず、ファイルに書き出す([ADR-0014](adr/0014-guidance-delivery.md))。
- 定期的な処理(期限を過ぎたものを消す)を、サーバーのプロセスの中で、1分ごとに行う。
- 通信経路の暗号化は、ない。ローカルの開発環境の中だけで動かす(WS-D9、SEC-2)。

## 配置

```
compose.yaml                 アプリ、PostgreSQL、検査と道具のための、コンテナの定義
Dockerfile                   クライアントの依存物、クライアントのビルド、サーバーのビルド、実行用、E2Eテスト用の、各段
Makefile                     検査とテストの、1つの手順(make check)と、確認の手段ごとのターゲット。最新の案内を示すターゲット
.env.sample                  環境ファイルの見本(PostgreSQL のパスワードのファイルの場所)
scripts/
  check-external-refs.sh     配布物が、外部のオリジンを指していないことの確認(WS-28)
  new-pg-password.sh         PostgreSQL のパスワードのファイルを作る
.github/workflows/
  check.yml                  プルリクエストに対して、make check を実行する定義(GitHub Actions)
server/                      サーバー(Go のモジュールの根)
  go.mod、go.sum
  .go-arch-lint.yml          構造の検査の設定
  .golangci.yml              静的な検査の設定(import の制限を含む)
  cmd/server/                組み立て
  internal/domain/           ドメイン
  internal/usecase/          ユースケース
  internal/usecase/inport/   入力ポート
  internal/usecase/outport/  出力ポート
  internal/adapter/httpapi/        アダプター(入力側): ハンドラー
  internal/adapter/interval/       アダプター(入力側): 定期的な処理の入口
  internal/adapter/sqlstore/       アダプター(出力側): 保管(PostgreSQL、SQLite)
    sqldb/                         問い合わせを発行する口
  internal/adapter/argon2hasher/   アダプター(出力側): 秘密の変換と照合
  internal/adapter/fileguidance/   アダプター(出力側): 案内を、ファイルに書き出す
    texts/<言語>/<種類>.txt        案内の雛形のファイル(ja、en。registration、already_registered)
  internal/adapter/memratelimit/   アダプター(出力側): 上限を数える値の保持
  internal/adapter/slogevents/     アダプター(出力側): 記録
  internal/adapter/memdelivery/    アダプター(出力側): 配信の宛先の保持
client/                      クライアント(Svelte、TypeScript、Vite)
  src/main.ts                起動。3つの責務を、つなぐ
  src/ui/                    表示(App、LoginForm、RegistrationRequest、RegistrationForm、PartnerFinder、ConversationList、MessageList、Composer)
    texts/                   画面の文言の型と、表示言語ごとの対応表(types.ts、ja.ts、en.ts、index.ts)
    datetime.ts              日時の表記
  src/chat/                  状態と手順(窓口の chat.ts、置き場の store.ts、4つの部分の operations.ts、connection.ts、list.ts、conversation.ts、
                             共通の request.ts、attempt.ts。language.ts、types.ts)
  src/api/                   通信(transport.ts)
e2e/                         E2Eテスト(Playwright)
```

モジュールの名前は、`github.com/AkinoriS83/ca-chat-app-v2/server` です。

## サーバーの層と、パッケージ

層と責務、依存規則と飛ばし禁止、型を見せる範囲は、[ADR-0003](adr/0003-layer-composition.md) が定めています。パッケージへの割り当ては、次の通りです。

| パッケージ | 層 | `import` している、サーバーの中のパッケージ | 使っている外部の依存物 |
|---|---|---|---|
| `internal/domain` | ドメイン | なし | なし |
| `internal/usecase/inport` | 入力ポート | なし | なし |
| `internal/usecase/outport` | 出力ポート | `domain` | なし |
| `internal/usecase` | ユースケース | `domain`、`inport`、`outport` | なし |
| `internal/adapter/httpapi` | アダプター(入力側) | `inport` | `github.com/coder/websocket` |
| `internal/adapter/interval` | アダプター(入力側) | `inport` | なし |
| `internal/adapter/sqlstore` | アダプター(出力側) | `outport`、`domain`、自分の口(`sqldb`) | なし |
| `sqlstore/sqldb` | アダプター(出力側)の一部 | なし | `github.com/jackc/pgx/v5`、`modernc.org/sqlite` |
| `internal/adapter/argon2hasher` | アダプター(出力側) | `outport`、`domain` | `golang.org/x/crypto` |
| `internal/adapter/fileguidance`、`memratelimit`、`slogevents`、`memdelivery` | アダプター(出力側) | `outport`、`domain` | なし |
| `cmd/server` | 組み立て | `usecase`、`inport`、`outport`、8つのアダプター | なし。テストのファイルだけが、`github.com/coder/websocket` を使う |

- 表は、テストのファイルを含む。テストのファイルも、同じ規則に従う([ADR-0008](adr/0008-check-and-test-tools.md)「テストの割り当て」)。
- パッケージを加えるときは、`server/.go-arch-lint.yml` で、層を割り当てる。
- 定期的な処理の入口(`interval`)は、端末からの要求ではなく、時間の経過で、入力ポートの口を呼ぶ。サーバーから見て、ブラウザも、定期的な処理を呼ぶスレッドも、要求を出してくる側であり、入力側のアダプターとして置く。[ADR-0003](adr/0003-layer-composition.md) の判断は、変えていない(開発者の判断、2026-12-14。[観察記録](observations.md) O-9)。

## 境界要素

層の境界のインターフェイスと、境界を越えるためのデータ構造は、次の通りです。数は、[スライスの完了時の記録](completion-records.md)にあります。操作の引数と戻り値の形、約束の全体は、コード(`inport.go`、`outport.go`)のコメントにあります。

### 入力ポート(`internal/usecase/inport`)

ハンドラー、定期的な処理の入口と、ユースケースの間の境界です。呼ぶ口は、どれも、メソッド `Execute` を1つ持ちます。

| 呼ぶ口 | 入力 | 結果 | 内容 |
|---|---|---|---|
| `RequestRegistration` | `RequestRegistrationInput`(`Source`、`Contact`、`Language`) | なし | 登録を申し込む(UC-01)。`Language` は、端末が添えた表示言語の文字列であり、対応する言語でなくてよい。ない場合と、文字列でない場合は、空である |
| `CheckRegistration` | `CheckRegistrationInput`(`Credential`) | なし | 確認のための資格が、有効かを確かめる |
| `CompleteRegistration` | `CompleteRegistrationInput`(`Source`、`Credential`、`Handle`、`DisplayName`、`Secret`) | なし | 登録を完了する(UC-01) |
| `Login` | `LoginInput`(`Source`、`Contact`、`Secret`、`PriorCredential`) | `LoginOutput`(`Credential`、`ExpiresAt`、`Session`) | ログインする(UC-02)。`PriorCredential` は、要求に付いていた資格である |
| `Logout` | `LogoutInput`(`Caller`) | なし | ログアウトする(UC-03) |
| `CurrentSession` | `CurrentSessionInput`(`Credential`) | `SessionOutput`、`loggedIn` | 現在のログイン状態を返す。ない、または、無効な場合は、拒否とせず、`loggedIn` を false にする |
| `FindPartner` | `FindPartnerInput`(`Caller`、`Handle`) | `ProfileOutput` | 相手を特定する(UC-08) |
| `SendMessage` | `SendMessageInput`(`Caller`、`PartnerID`、`SendID`、`Body`) | `MessageOutput` | メッセージを送る(UC-09) |
| `ReadHistory` | `ReadHistoryInput`(`Caller`、`PartnerID`、`Before`) | `HistoryOutput`(`Messages`、`Next`) | 会話を開いて、履歴を読む。`Before` に起点を添えると、より古いメッセージへ遡る(UC-11) |
| `ListConversations` | `ListConversationsInput`(`Caller`、`After`) | `ConversationListOutput`(`Conversations`、`Next`) | 会話の一覧を、並びの順に返す。`After` に起点を添えると、続きを返す(UC-10) |
| `Subscribe` | `SubscribeInput`(`Caller`)、`DeliverySink` | 登録を解除する関数 | 口を、操作している利用者と、ログイン状態の、配信の宛先として登録する。解除の関数は、何度呼んでもよい |
| `Sweep` | `SweepInput`(項目を持たない) | なし | 定期的な処理。期限を過ぎたものを消す |

| 種類 | 名前 | 内容 |
|---|---|---|
| 呼び出した側 | `Caller` | `Source`(送信元)、`Credential`(Cookie の資格)、`SessionMark`(タブが示した、見分ける値)。ハンドラーが、要求から取り出して、そのまま入れる。判定は、ユースケースが行う |
| 結果 | `ProfileOutput` | `ID`、`Handle`、`DisplayName`。`ID` は、相手を指定する値でもある(RL-D6)。連絡先を、含まない(RL-28) |
| 結果 | `SessionOutput` | `SessionMark`、`Me`(`ProfileOutput`) |
| 結果 | `MessageOutput` | `PartnerID`、`Position`、`SenderID`、`Body`、`SentAt`、`SendID`。受け取る利用者から見た形である |
| 結果 | `ConversationOutput` | `Partner`(`ProfileOutput`)、`LastPosition`、`LastSentAt`(最後のメッセージの位置と、送信の日時)。操作した利用者から見た形である。本文を、含まない(CL-21) |
| 端末へ届ける口 | `DeliverySink` | `Deliver(MessageOutput)`、`Notify(Notice)`。ハンドラーが、配信の接続ごとに実装する。どちらも、呼び出した側を、待たせない |
| 知らせ | `Notice` | 値は、`NoticeSessionInvalidated`(ログイン状態が、無効になった)だけである |
| 拒否 | `RejectedError`、`Reason`、`Field` | 拒否を表すエラーの型、理由の値、正しくない項目(`FieldHandle`、`FieldDisplayName`、`FieldSecret`) |

- `SweepInput` は、口のメソッドに、入力ポートの型を含める規則([ADR-0003](adr/0003-layer-composition.md))を満たすために置いている。
- `LoginOutput` の `Credential` は、ハンドラーが、Cookie にだけ入れる(「レビューで確かめる事項」)。
- `MessageOutput` は、送信の完了の応答、履歴、配信の、3つで使う。`SendID` は、受け取る利用者が、送信者である場合にだけ入る。送信者の表示名は、含まない。端末は、本人と、相手のプロフィールから引く。
- **起点**(`Before`、`After`、`Next`): 前の結果の `Next` を、端末が、中身を解釈せずに、次の要求に添える文字列である。入力では、`nil`(起点なし)と、空の文字列(形式が正しくない起点)を、区別する。結果の `Next` は、続きがなければ、空である。形を知るのは、ユースケースだけである(「ユースケース」の「操作ごとの順」)。
- ユースケースが返すエラーのうち、`RejectedError` でないものは、すべて、処理の失敗である。`RejectedError` の文面は、入力の内容を含まない(WS-33、RL-26)。
- 理由の値は、次の14である。

| 理由(`Reason`) | 当たる場合 | 基準 |
|---|---|---|
| `ReasonSessionInvalid` | ログイン状態がない、無効である、見分ける値が合わない | RL-25、RL-38 |
| `ReasonSendID` | 送信の識別子の形式が、正しくない | WS-D2 |
| `ReasonPartnerIsSelf` | 自分自身を、相手に指定した。自分の識別名を指定した | WS-07、WS-17、RL-22 |
| `ReasonPartnerNotFound` | 相手が、存在しない。一致する利用者が居ない。識別名の形式が、正しくない | WS-09、WS-17、RL-22、RL-24 |
| `ReasonBodyInvalidChar`、`ReasonBodyEmpty`、`ReasonBodyTooLong` | 本文が、使えない文字を含む、空である、長さの上限を超える | WS-08 |
| `ReasonContactInvalid` | 申し込みの連絡先が、正しくない | RL-05 |
| `ReasonRegistrationInvalid` | 確認のための資格が、無効である(理由を、区別しない) | RL-08 |
| `ReasonInputInvalid` | 識別名、表示名、秘密が、正しくない(`Fields` に、すべて挙げる) | RL-05 |
| `ReasonHandleTaken` | 識別名が、使われている | RL-07 |
| `ReasonLoginFailed` | 照合の失敗(理由を、区別しない) | RL-15 |
| `ReasonRateLimited` | 上限を超えた。ログインの、連続した失敗と、メッセージの送信を含む | RL-09、RL-16、RL-23、RC-10 |
| `ReasonCursorInvalid` | 起点の形式が、正しくない | CL-19 |

### 出力ポート(`internal/usecase/outport`)

ユースケースと、出力側のアダプターの間の境界です。ドメインの型を、そのまま使います。

| インターフェイス | 操作 | 約束 |
|---|---|---|
| `UserDirectory` | `Find`、`FindByHandle` | 利用者(プロフィール)を、IDと、識別名の完全一致で引く。連絡先と、秘密を、扱わない |
| `AccountStore` | `FindByContact` | 連絡先が一致するアカウントを引く |
| | `Register(application, account)` | 1つのトランザクションで、申し込みを消し(使用済み)、利用者を作る。申し込みがない場合と、連絡先が登録済みの場合は、`ErrApplicationNotFound` を、識別名が使われている場合は、申し込みを残して、`ErrHandleTaken` を返す。同じ申し込み、または、同じ識別名での、同時の呼び出しは、1つだけが成功する。途中で失敗した場合は、利用者を作らず、申し込みを残す(RL-07、RL-08、RL-31) |
| `ApplicationStore` | `Replace`、`Find`、`DeleteExpired(at)` | `Replace` は、同じ連絡先の申し込みがあれば、置き換える(RL-04)。`Find` は、有効期限を、判定しない |
| `SessionStore` | `Create`、`Find`、`Delete`、`DeleteExpired(at)` | `Find` は、有効期限を、判定しない。`Delete` は、消したものを返す。`DeleteExpired` は、消したものの、見分ける値を返す |
| `MessageStore` | `FindBySend`、`Save`、`Latest(pair, before, limit)` | `Save` は、会話がなければ成立させ、1つのトランザクションで保管する。`Position` は、会話ごとの、1から始まる連番とし、同時の保管でも、重複しない。同じ送信を、既に保管していた場合は、最初のメッセージを返し、`created` は false になる。`Latest` は、最新のものから遡って、`limit` 件までを、会話の順序で返す。`before` を指定した場合は、位置が `before` より小さいものだけを対象とする(その位置のメッセージは、なくてもよい) |
| `ConversationDirectory` | `List(user, after, limit)` | `user` が含まれる、成立している会話だけを、`user` から見た形(`domain.Conversation`)で返す。並びは、最後のメッセージ(位置が最も大きいもの)の送信の日時、相手のIDの順に比べ、どちらも、大きい方を先とする。`after` を指定した場合は、並びの値が `after` より後ろのものだけを返し、同じ値の会話は、含めない(`after` が指す会話は、なくてもよい)。`limit` 件までを返す |
| `SecretHasher` | `Acquire(ctx)` | 計算の枠(`HashSlot`)を、1つ得る。空きがなければ、空くか、`ctx` が終わるまで待つ |
| `HashSlot` | `Hash`、`Verify`、`Spend`、`Release` | 変換と照合は、得た枠の操作である。`Spend` は、アカウントがない場合のために、1回の計算を行い、結果を捨てる。`Release` は、何度呼んでもよい |
| `GuidanceSender` | `SendRegistration(to, language, credential, expiresAt)`、`SendAlreadyRegistered(to, language)` | 案内の種類ごとに、操作を1つ持つ。行き先は、アダプターが、資格から作る。件名と本文は、`language` の言語で書く。失敗を返す場合は、エラーの文面に、言語を、`language=ja`、`language=en` の形で含め、宛先と資格は、含めない([ADR-0018](adr/0018-guidance-language.md)、ML-16) |
| `RateLimiter` | `Take`、`Check`、`Add`、`Reset`、`Purge` | 数えるのは、`at` から遡って、`Window` の間に加えた時刻である。`Take` は、すべての単位が、上限に達していない場合にだけ、すべてに加える。1つの操作として行う([ADR-0015](adr/0015-rate-limit.md)「同時の要求」) |
| `EventRecorder` | `Record(ctx, Event)` | 出来事を、発生時刻とともに記録する。失敗を返さない |
| `MessageSink` | `Deliver(Message)`、`SessionInvalidated()` | 出力ポートが定義する、端末へ届ける口。ユースケースが実装する。呼び出した側を、待たせない |
| `DeliveryRegistry` | `Register(UserID, SessionMark, MessageSink)`、`Deliver(recipients, Message)`、`Invalidate(sessions)` | 口を、利用者と、ログイン状態に結び付けて、登録する。`Invalidate` は、結び付いた、すべての口へ、無効になったことを届け、登録を解除する。失敗を返さない |

- 出力ポートが持つ、ドメインの型でないものは、記録の出来事(`Event`、`EventKind`)と、登録の完了の結果を表すエラーの値(`ErrApplicationNotFound`、`ErrHandleTaken`)である(開発者の判断、2026-12-14。[観察記録](observations.md) O-10)。
- `Event` は、種類、送信元、利用者のID、上限の名前、エラーを持つ。入力の内容(連絡先、秘密、資格)を入れる項目を、持たない(RL-27、RL-D7)。種類は、ログインの成功、照合の失敗、ログアウト、登録の完了、ログイン状態がない・無効な操作の拒否、上限の超過、案内の送信の失敗の、7つである。
- 約束は、コメントであり、コードとしては、強制されない。保管、上限のアダプターのテストが、確かめる。
- 端末へ届ける口は、2つの境界に、1つずつある(`inport.DeliverySink`、`outport.MessageSink`)。2つをつなぐ変換は、ユースケースの `sessionSink`(公開しない型)である([ADR-0007](adr/0007-delivery-registry.md)、[ADR-0013](adr/0013-login-state.md))。

## ドメイン(`internal/domain`)

| 型 | 内容 |
|---|---|
| `UserID` | 利用者のID。登録の完了で作る、128ビットの乱数(16進の小文字、32文字)。識別名とは、別の値である。相手を指定する値(RL-D6)としても使う。`ParseUserID` は、この形である場合にだけ、値を返す。呼ぶのは、起点の読み取りだけであり、要求が指定する相手は、形を調べずに引く(RL-24) |
| `User` | プロフィール。`ID`、`Handle`、`DisplayName`。連絡先と、秘密を、持たない |
| `Account` | `User`、`Contact`、`SecretHash`。登録の完了と、ログインの照合だけが、扱う |
| `Contact`、`Handle`、`DisplayName`、`Secret` | 検証を通った値。`NewContact` などが、RL-D3 の通りに、揃えて、検証する。エラーは、項目ごとに1つである。`Secret` は、中身を取り出す操作を、`Reveal` とし、`Format`(`fmt.Formatter`)は、決まった文字列を書く(ログと、書式の指定に、誤って渡した場合に、中身が現れないようにするため) |
| `SecretHash` | 変換した秘密。中身を読むのは、秘密のアダプターだけである |
| `Credential`、`CredentialDigest` | 資格(256ビットの乱数を、URL に使える Base64 で表した、43文字)と、変換した値(SHA-256、16進の64文字)。ログイン状態を示す資格と、確認のための資格は、同じ形である。`Credential` は、`Secret` と同じ `Reveal` と `Format` を持つ。保管の出力ポートは、変換した値だけを受け取る |
| `Application` | 申し込み。`Contact`、`Digest`、`ExpiresAt` |
| `SessionMark`、`Session` | ログイン状態を見分ける値(128ビットの乱数、16進の32文字)と、ログイン状態(`Mark`、`User`、`ExpiresAt`) |
| `RateLimit`、`RateKey` | 上限(`Name`、`Max`、`Window`)と、数える単位(`Limit`、`Unit`)。値は、登録とログインの仕様「値」の6つと、メッセージの送信の1つ(`LimitSendPerUser`。利用者ごとに、1分に60回。RC-D5)の、7つである |
| `Language` | 対応する言語(`LanguageJapanese`、`LanguageEnglish`)。中身を公開しない構造体であり、文字列から作るのは、`ParseLanguage` だけである。`ja`、`en` と、完全に一致する場合にだけ、値を返す(ML-D3、ML-14)。値を入れていない `Language` は、どちらの言語でもなく、案内のアダプターは、失敗として返す |
| `Pair`、`SendID`、`Body`、`Draft`、`Message` | ウォーキングスケルトンから、変えていない。`Pair` は、1on1会話の2人であり、`NewPair` が、2つのIDを、決まった順に並べ直す(WS-06、WS-D8) |
| `Conversation`、`ConversationRank` | ある利用者から見た、成立している1on1会話(`Partner`、`LastPosition`、`LastSentAt`)と、一覧の並びの値(`LastSentAt`、`PartnerID`。`Conversation.Rank()` で得る)。並びの規則は、保管の問い合わせと、端末にも書いている([ADR-0019](adr/0019-conversation-list.md)「帰結」。「レビューで確かめる事項」) |

- **有効期限**: `ApplicationTTL` は24時間、`SessionTTL` は14日である。`ValidAt(t)` は、`t` が、期限より前の場合に、真を返す。期限の時刻ちょうどは、無効である(RL-08、RL-17)。
- **表示名の検証**: 使えない文字の判定は、本文の検証と、同じ関数を使う。表示名では、改行とタブも、使えない。
- **送信の識別子の形式**、**本文の検証の順序**、**メッセージの見分け方**は、ウォーキングスケルトンから、変えていない(`sendid.go`、`body.go` のコメント)。
- **保管からの再現**: `RestoreContact`、`RestoreHandle`、`RestoreDisplayName`、`RestoreCredentialDigest`、`NewSecretHash`、`RestoreBody`、`RestoreSendID` は、検証を、やり直さずに、保管した値から、型を作る。使うのは、保管のアダプターの、保管からの再現に限る(「レビューで確かめる事項」)。
- 送信の日時と、位置は、ドメインでは決めない。保管のアダプターが、保管の時点で決める(WS-D3)。

## ユースケース(`internal/usecase`)

操作ごとに、型が1つあり、それぞれが、入力ポートの口を1つ実装し、使う出力ポートだけを受け取ります。

| 型 | 使う出力ポート | フロー |
|---|---|---|
| `RequestRegistration` | `AccountStore`、`ApplicationStore`、`RateLimiter`、`GuidanceSender`、`EventRecorder` | UC-01 |
| `CheckRegistration` | `ApplicationStore` | UC-01 |
| `CompleteRegistration` | `ApplicationStore`、`AccountStore`、`RateLimiter`、`SecretHasher`、`EventRecorder` | UC-01 |
| `Login` | `AccountStore`、`SessionStore`、`RateLimiter`、`SecretHasher`、`DeliveryRegistry`、`EventRecorder` | UC-02 |
| `Logout` | `SessionStore`、`DeliveryRegistry`、`EventRecorder` | UC-03 |
| `CurrentSession` | `SessionStore` | UC-02 |
| `FindPartner` | `SessionStore`、`UserDirectory`、`RateLimiter`、`EventRecorder` | UC-08 |
| `SendMessage` | `SessionStore`、`EventRecorder`、`UserDirectory`、`MessageStore`、`DeliveryRegistry`、`RateLimiter` | UC-09 |
| `ReadHistory` | `SessionStore`、`EventRecorder`、`UserDirectory`、`MessageStore` | UC-11 |
| `ListConversations` | `SessionStore`、`EventRecorder`、`ConversationDirectory` | UC-10 |
| `Subscribe` | `SessionStore`、`EventRecorder`、`DeliveryRegistry` | UC-09 基本フロー 3、UC-11 A1 |
| `Sweep` | `SessionStore`、`ApplicationStore`、`RateLimiter`、`DeliveryRegistry` | UC-01 E5、RL-10、RL-18 |

どの操作も、出力ポートが失敗を返した場合は、処理の失敗として返し、その先を行いません(RL-31)。

### 時刻の扱い

- 時刻を使うユースケースは、現在の時刻を返す関数(`now func() time.Time`)を、組み立てから受け取る。操作の初めに、1度、時刻を取り、その操作の判定に使う。
- 出力ポートの操作には、時刻を、引数で渡す(`DeleteExpired(at)`、`RateLimiter` の操作)。
- アダプターは、判定に使う時刻を、取得しない。例外は、メッセージの送信の日時(保管のアダプターが、保管の時点で決める。WS-D3)と、案内のファイルの名前(並びのためのものであり、判定に使わない)である。
- ハンドラーから保管までを通すテストは、組み立ての関数に、進められる関数を渡して、時間の経過に依る基準を確かめる。

### 記録

- 出来事(仕様「記録」)は、ユースケースが、`EventRecorder` へ渡す。ハンドラーが書く形にしないのは、照合の失敗の記録が、アカウントがある場合の、利用者のIDを含むためである(RL-D7)。ハンドラーが書くには、アカウントの有無を、ハンドラーに渡すことになり、応答に表さないこと(RL-15)が、ハンドラーの記述に依る。
- このため、ログイン状態が要る操作と、上限を数える操作の入力は、送信元(`Source`)を含む。
- 処理の失敗は、ハンドラーが、送信元とともに、ログに書く。

### 定期的な処理

- 「期限、期間から1時間のうちに消す」(RL-10)と、有効期限の到来の知らせ(RL-18)は、ビジネスルールであり、ユースケース(`Sweep`)に置く。組み立てには、処理を書けず([ADR-0003](adr/0003-layer-composition.md)「組み立て」)、保管のアダプターが、自分で消す形は、規則を、アダプターに書くことになるためである。
- 入口は、入力側のアダプター(`interval`)であり、1分ごとに、`Sweep` を呼ぶ。
- `Sweep` は、`SessionStore.DeleteExpired`、`DeliveryRegistry.Invalidate`、`ApplicationStore.DeleteExpired`、`RateLimiter.Purge` の順に呼ぶ。1つが失敗しても、残りを行い、最初の失敗を返す。

### 操作に共通の手順(`common.go`)

- **`resolveSession`**(操作している利用者の決定。WS-D7、RL-25): 資格を変換して、ログイン状態を引く。資格が空の場合、引けない場合、有効期限を過ぎている場合、見分ける値が合わない場合は、拒否の出来事を記録して、`ReasonSessionInvalid` で拒否する。4つの場合を、区別しない。見分ける値が合わない場合に、ログイン状態を消さない(RL-38)。
- **`resolveConversation`**(会話の決定。WS-D8): 操作している利用者と、`PartnerID` から、2人を決める。自分自身の場合は、`ReasonPartnerIsSelf` で、相手を引けない場合は、`ReasonPartnerNotFound` で拒否する。相手を指定する値でない値は、利用者を引けず、同じ理由になる(RL-24)。送信と、履歴の取得は、この同じ関数を通る(WS-17)。
- **`findValidApplication`**: 確認のための資格から、有効な申し込みを引く。ない場合と、期限を過ぎている場合を、`ReasonRegistrationInvalid` で拒否する(RL-08)。
- **`toMessageOutput`**: メッセージを、ある利用者から見た `MessageOutput` に変換する。その利用者が、会話の2人のどちらでもない場合は、変換しない(AC-6)。
- **乱数の取得**: 資格、見分ける値、利用者のIDは、公開しない関数が、標準ライブラリの `crypto/rand` から作る。

### 操作ごとの順

判定の順序は、仕様「機能仕様」と、[ADR-0015](adr/0015-rate-limit.md) が定めています。手順の全体は、コード(`registration.go`、`session.go`、`find_partner.go`、`send_message.go`)の、番号を付けたコメントにあります。仕様とADRから、そのままでは読めない点は、次の通りです。

- **`RequestRegistration`**: 初めに、`ParseLanguage` で、案内の言語を決める。得られない場合は、英語とし、拒否しない(ML-D3)。その後は、連絡先の検証、`Take`(送信元ごと、宛先ごと)、登録済みかの確認の順である。登録済みの場合は、申し込みを保管せず、登録済みの案内を送る。案内は、申し込みの保管の後、結果を返す前に送る。送信の失敗は、記録して、結果には、表さない(RL-11)。
- **`CompleteRegistration`**: 資格、`Take`、入力の検証、秘密の変換、`AccountStore.Register` の順である。登録の後に、連絡先が、既に登録されていた場合(同時の要求)は、資格が無効な場合と、同じ結果にする(開発者の判断、2026-12-14)。
- **`Login`**: 形式が正しくない連絡先と、129文字以上の秘密は、枠を得ず、送信元ごとにだけ数える。そのほかは、枠を得る、`Check`(連絡先ごと、送信元ごと)、照合、の順である。失敗した場合は、`Add` の後に、枠を返す。成功した場合は、枠を返し、`Reset`(連絡先ごと)、前のログイン状態の `Delete` と `Invalidate`、新しいログイン状態の `Create` の順に行う。前のログイン状態を、先に消すのは、途中で失敗した場合に、ログイン状態が、減る側に倒すためである。
- **`FindPartner`**: 操作している利用者の決定、`Take`、識別名の検証、の順である。形式が正しくない識別名と、自分の識別名も、数える。
- **`SendMessage`**: 操作している利用者の決定の後は、送信の識別子、同じ送信の判定、`Take`(利用者ごと)、会話、本文、保管、配信の順である(WS-D2、RC-D5)。既に保管している送信の送り直しは、数えず、上限に達していても、完了を返す。`Take` を通った要求は、後で拒否されても、処理に失敗しても、数える。会話と本文より先に判定するのは、上限に達している利用者への応答を、相手の有無と、本文の正否に依らないものにするためである(RC-11)。
- **`ReadHistory`**: 操作している利用者の決定、起点の形式、会話の決定(`resolveConversation`)、`Latest` の順である(仕様「判定の順序」)。会話を開く操作と、遡る操作は、同じ口であり、同じ判定を通る(CL-18)。
- **`ListConversations`**: 操作している利用者の決定、起点の形式、`List` の順である。返す会話は、操作している利用者で決める。保管が返した会話の相手が、操作している利用者か、空である場合は、渡さずに、処理の失敗とする。
- **続きの有無**(`ReadHistory`、`ListConversations`): 上限(50件)より1件多く、出力ポートに求め、51件が返った場合に、1件(履歴では、最も古いもの)を除いて、`Next` を入れる。`Next` は、返すものの末尾(一覧では、並びの最後の会話、履歴では、最も古いメッセージ)から作る。
- **起点**(`cursor.go`): 起点の文字列と、出力ポートに渡す値(位置、`ConversationRank`)の間の変換を、公開しない関数として持つ。形は、履歴が `<位置>`、一覧が `<日時>_<相手のID>`(日時は、1970-01-01 00:00:00 からのミリ秒)である。数は、余分な0と符号のない、10進とし、読み取った値を書き直して、元の文字列と一致し、位置は1以上、日時は0以上、相手のIDは `ParseUserID` を通る場合だけ、正しい形式とする。端末が既に持つ値だけからなる。起点は、並びの中の位置としてだけ使い、どの会話とメッセージを返してよいかの判定には、使わない([ADR-0019](adr/0019-conversation-list.md)「決定」。「レビューで確かめる事項」)。形式が正しければ、指す会話やメッセージがない起点も、拒否しない。
- **`Subscribe`**: 口を、`sessionSink` に包んで登録した後に、もう一度、ログイン状態を引き、なくなっていれば、登録を解除して、拒否する。決定と、登録の間に、無効にされた場合に、口が残らないようにするためである。
- **`sessionSink`**: 登録した利用者と、有効期限を覚える。`Deliver` は、有効期限を過ぎていれば、メッセージを渡さず、知らせを渡す。会話の2人に、その利用者が含まれない場合は、渡さない(R-4)。知らせは、1度だけ渡す。

有効期限の到来は、3つで検出します。操作のたびの判定(`resolveSession`)、届ける時点の判定(`sessionSink`)、定期的な処理(`Sweep`)です。メッセージが届かないタブへの知らせは、定期的な処理を待つため、最大で、1分遅れます(RL の仕様「後続に送る事項」)。

## アダプター

### ハンドラー(`internal/adapter/httpapi`)

入力ポートの11の口を、組み立てから受け取り(`Config`)、口を通して、ユースケースを呼びます。このパッケージには、呼ぶ口としてのインターフェイスを、定義していません。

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
| `GET /api/conversations[?after=<起点>]` | 会話の一覧を取得する。`after` がある場合は、続きを取得する | 求める | `ListConversations` |
| `GET /api/partners/{partner}/messages[?before=<起点>]` | 会話を開いて、履歴を取得する。`before` がある場合は、より古いメッセージへ遡る | 求める | `ReadHistory` |
| `POST /api/partners/{partner}/messages` | メッセージを送る | 求める | `SendMessage` |
| `GET /api/stream?mark=…` | 配信の接続(WebSocket)を開く | 求める | `Subscribe` |
| `/api/` で始まる、上のどれにも当たらない要求 | 404(`not_found`)で拒否する | — | — |
| そのほか | クライアントの配布物を返す。ファイルの一覧は、返さない | 求めない | なし |

- `{partner}` は、相手を指定する値(利用者のID)である(WS-D8、RL-D6)。
- 資格を含む要求は、すべて、POST の本体で受ける。資格が、要求の場所に現れない(RL-26)。
- 複数の利用者を返す経路は、会話の一覧だけであり、返すのは、操作した利用者と会話を共有する相手に限る(RL-24、D-2。仕様「前の仕様を改める事項」)。識別名の完全一致のほかで、利用者を探せる経路は、ない(RL-24)。
- 起点は、1つの関数(`cursorParam`)が、問い合わせの引数から取り出す。引数がない場合は、起点なし、同じ名前が重なる場合は、最初の値とする。問い合わせの全体を読めない場合は、空の起点として渡し、ユースケースに拒否させる。形式は、判定しない。

**呼び出した側の取り出し**

- 送信元は、接続の相手のアドレスから、ポートの番号を除いたものである。中継の前のアドレスを伝えるヘッダーは、使わない([ADR-0015](adr/0015-rate-limit.md)「送信元」)。
- 資格は、Cookie `chat_session` から取り出す。
- 見分ける値は、操作の要求では、ヘッダー `X-Session-Mark` から、配信の接続の要求では、問い合わせの引数 `mark` から取り出す。配信の接続で、引数を使うのは、ブラウザが、WebSocket の接続の要求に、ヘッダーを加えられないためである。見分ける値は、資格ではない。
- ハンドラーは、値を取り出して、そのまま、`Caller` に入れる。判定は、行わない。

**Cookie**([ADR-0013](adr/0013-login-state.md)「Cookie の属性」)

- ログインの成功の応答で、資格と期限を入れる。`Path` は `/`、`HttpOnly`、`SameSite=Strict` を付け、`Domain` を付けない。`Secure` と、名前の接頭辞は、設置環境を扱うスライスで加える(SEC-2)。
- ログアウトの成功の応答で、破棄させる。ログイン状態が無効な操作の拒否では、破棄させない。ブラウザの資格は、後の利用者のものでありうるためである(RL-38)。

**データの形**(JSON)

| 対象 | 形 |
|---|---|
| プロフィール | `{"id": "…", "handle": "alice_01", "displayName": "アリス"}` |
| ログイン状態 | `{"mark": "…", "me": プロフィール}` |
| メッセージ | `{"partnerId": "…", "position": 12, "senderId": "…", "body": "…", "sentAt": "2026-12-10T04:05:06.123Z", "sendId": "…"}`。`sendId` は、空の場合に、項目ごと省く |
| 申し込みの要求 | `{"contact": "…", "language": "ja"}` |
| 資格の確認の要求 | `{"credential": "…"}` |
| 登録の完了の要求 | `{"credential": "…", "handle": "…", "displayName": "…", "secret": "…"}` |
| ログインの要求 | `{"contact": "…", "secret": "…"}` |
| 相手の特定の要求 | `{"handle": "…"}` |
| 送信の要求 | `{"sendId": "…", "body": "…"}` |
| 申し込み、資格の確認、登録の完了、ログアウトの、成功の応答 | `{}` |
| ログインと、現在のログイン状態の応答 | `{"session": ログイン状態}`。ない場合は、`{"session": null}` |
| 相手の特定の応答 | `{"partner": プロフィール}` |
| 履歴の応答 | `{"messages": [メッセージ, …], "next": "…"}`。会話の順序(古いものが先)。`next` は、より古いメッセージを求める起点 |
| 一覧の応答 | `{"conversations": [{"partner": プロフィール, "lastPosition": 12, "lastSentAt": "2026-12-10T04:05:06.123Z"}, …], "next": "…"}`。並びの順。`next` は、続きを求める起点 |
| 送信の完了の応答 | `{"message": メッセージ}` |
| 配信(WebSocket の、文字のメッセージ1つ) | `{"type": "message", "message": メッセージ}`、`{"type": "session_invalidated"}`、または、届いていることを示す合図の `{"type": "alive"}`([ADR-0021](adr/0021-connection-liveness.md)) |
| 拒否と、処理の失敗の応答 | `{"error": "符号"}`。入力の検証の拒否では、`"fields": ["handle", "displayName", "secret"]` のうち、正しくない項目の名前を加える |

- 要求の本体は、送信では、65,536 バイトまで、そのほかでは、8,192 バイトまで読む。項目がない場合と、文字列でない場合は、要求の形が正しくない。
- 例外は、申し込みの `language` である。型を定めずに受け取り、文字列であれば、そのまま、ない場合と、文字列でない場合は、空の文字列を、入力に入れる。値は、判定せず、どの値でも拒否しない([ADR-0018](adr/0018-guidance-language.md)、ML-14)。
- 資格は、応答の本体に、含めない。
- `sentAt` と `lastSentAt` は、協定世界時の、RFC 3339 の形(ミリ秒まで)である。
- `next` は、続きがなければ、`null` とする。項目ごと省くことは、しない。
- 文字列として正しくない並びを、ハンドラーでは、調べない。JSON の変換が、U+FFFD に置き換え、ドメインの検証が、拒否する(WS-D4)。
- 応答には、`Cache-Control: no-store` を付ける。

**応答の種類**

| 場合 | 状態コード | 符号 |
|---|---|---|
| 成功 | 200 | — |
| 要求の形が正しくない、`ReasonSendID`、`ReasonCursorInvalid` | 400 | `invalid_request` |
| `ReasonSessionInvalid` | 401 | `session_invalid` |
| `ReasonLoginFailed` | 401 | `login_failed` |
| 送信元の確認で拒否した(Host、別のオリジン) | 403 | `forbidden` |
| `ReasonPartnerNotFound` | 404 | `partner_not_found` |
| `/api/` の下の、経路に当たらない要求 | 404 | `not_found` |
| `ReasonHandleTaken` | 409 | `handle_taken` |
| 要求の本体が、大きすぎる | 413 | `request_too_large` |
| `ReasonPartnerIsSelf` | 422 | `partner_is_self` |
| `ReasonBodyInvalidChar`、`ReasonBodyEmpty`、`ReasonBodyTooLong` | 422 | `body_invalid_char`、`body_empty`、`body_too_long` |
| `ReasonContactInvalid`、`ReasonRegistrationInvalid`、`ReasonInputInvalid` | 422 | `contact_invalid`、`registration_invalid`、`input_invalid` |
| `ReasonRateLimited` | 429 | `rate_limited` |
| 処理の失敗(拒否でないエラー、処理の途中の異常、知らない理由) | 500 | `internal` |
| サーバーを停止している間の、配信の接続の要求 | 503 | `internal` |

- 理由から、状態コードと符号への対応は、1つの関数(`rejection`)にある。応答の本体は、符号(と、正しくない項目の名前)だけである(WS-26)。
- 別のオリジンからの利用を許可する応答(CORS の許可)は、どの応答にも、付けない。
- 処理の途中の異常(パニック)は、要求ごとに受け止め、500 を返す。サーバーは、止めない(WS-27)。

**送信元の確認**(WS-25、RL-30、[ADR-0005](adr/0005-communication.md))

すべての要求を、次の順で確かめます。状態を変える操作は、POST でだけ受け付けます。

1. Host: 要求が宛てた名前が、受け付ける名前の、どれとも一致しない場合は、拒否する。
2. 別のオリジン: 標準ライブラリの `CrossOriginProtection` を、すべての経路に掛ける。
3. 配信の接続: WebSocket のライブラリが、既定の動作で、別のオリジンからの要求を拒否する。

**配信の接続**(`stream.go`)

1. 端末へ届ける口(`streamSink`。`inport.DeliverySink` の実装)を作る。口は、大きさ64の待ち行列を持つ。
2. `Subscribe` を呼ぶ。拒否された場合は、接続を受け付けずに、応答する(RL-25)。タブは、拒否を、接続が成り立たないことと見分けられず、続けて求める、一覧の取得の拒否で、ログインの画面に替わる(「クライアント」の「切断の検知と、復帰」)。
3. 接続を受け付け、読み取りを、ライブラリに任せる。端末からサーバーへの向きに、データは、送らない。
4. 待ち行列から取り出して、接続へ書き込む。同じ繰り返しの中で、10秒(`streamAliveInterval`)ごとに、合図を書き込む。メッセージを書き込んでいる間も、同じ間隔で送る。1件の書き込みは、10秒までとし、失敗した場合は、接続を閉じる。端末からの応答は、求めず、届かなくなったタブを、サーバーの側では、見分けない。
5. 知らせを受けると、待ち行列に残るメッセージを書かずに、知らせを書き込み、接続を閉じる(RL-18)。
6. 終わるときに、解除の関数を呼び、接続を閉じる。

- 登録(2)の後に、接続を受け付ける(3)。タブは、接続が成り立った後に求めた取得と、配信とで、欠けなく合わせるため、この順に依っている([ADR-0022](adr/0022-recovery-sync.md)。「レビューで確かめる事項」)。
- 口の `Deliver` は、待ち行列に入れ、待たない。待ち行列が、いっぱいの場合は、そのタブへの配信を、やめて、接続を閉じる。タブは、切断として扱い、復帰で合わせる(RC-D1〜RC-D3)。知らせの後に届いたメッセージは、渡さない。
- サーバーを停止するときは、開いている配信の接続を閉じる(`Handler.Close`)。

**ログ**

標準ライブラリ(`log/slog`)で、標準出力に書きます。ハンドラーと、組み立て、定期的な処理の入口が、起動と停止、処理の失敗(エラーの文面、操作の名前、送信元)、処理の途中の異常(異常の値の型だけ)を書きます。出来事の記録は、記録のアダプターが、同じ出力に書きます。項目は、[docs/personal-data.md](personal-data.md)「ログに記録する項目」にあります。

### 定期的な処理の入口(`internal/adapter/interval`)

`inport.Sweep` を、1分ごと(`Period`)に呼びます。失敗は、処理の失敗として、ログに書き、次の回も呼びます。停止の合図で、終わります。判定を、持ちません。

### 保管(`internal/adapter/sqlstore`)

1つのアダプターが、6つの出力ポートを実装し、2つの保管先(PostgreSQL、SQLite)を、同じコードで扱います([ADR-0016](adr/0016-store-adapter-composition.md))。

- 出力ポートごとに、実装する型を、1つ置く(`Users`、`Accounts`、`Applications`、`Sessions`、`Messages`、`Conversations`)。保管先ごとには、持たない。`Store` は、開いた保管先を表し、出力ポートを、実装しない。組み立ては、`store.Users()` などで、型を受け取る(「レビューで確かめる事項」)。
- 開く操作を、保管先ごとに持つ(`OpenPostgres`、`OpenSQLite`)。どちらも、同じ型(`*Store`)を返す。組み立ては、起動時の指定から、どちらを呼ぶかを決める。
- SQL と、保管先に固有の記述は、このパッケージの中だけにある。文は、定数として書き、値は、すべて、プレースホルダーで渡す(WS-24、RL-29)。
- 文は、両方の保管先が受け付ける SQL で、1度だけ書く。プレースホルダーは、番号を付けた形(`$1`)に揃える。
- 保管先によって、文を変える必要がある箇所は、その操作だけを持つ、公開しないインターフェイス(`dialect`)と、保管先ごとの実装(`postgresDialect`、`sqliteDialect`)に置く(`dialect.go`)。実装は、自分の保管先の文を、定数として、口に渡す。どの実装を使うかは、開く操作が決め、`Store` が持つ。保管先の種類を見て、条件文で、文を選ばない。今、当たるのは、表を作る操作(`createTables`)と、`Save` の、会話の行を引く操作(`conversationForSave`。PostgreSQL だけ、`FOR UPDATE` を付ける)の、2つである。
- 表の定義(`schemaPostgres`、`schemaSQLite`)は、専用のファイル(`schema.go`)に、2つを並べて置く。

表の定義は、次の通りです(PostgreSQL のもの)。SQLite では、`BIGINT` が `INTEGER` に、`conversations.id` が `INTEGER PRIMARY KEY` になります。表と列を、加える・変えるときは、2つの定義の両方を直します。表は、起動時に、なければ作ります。あらかじめ入れる行は、ありません(RL-32)。移行の道具は、ありません。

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

CREATE TABLE IF NOT EXISTS conversations (
  id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_low  TEXT NOT NULL,
  user_high TEXT NOT NULL,
  UNIQUE (user_low, user_high)
);

CREATE TABLE IF NOT EXISTS messages (
  conversation_id BIGINT NOT NULL REFERENCES conversations (id),
  position        BIGINT NOT NULL,
  sender_id       TEXT NOT NULL,
  send_id         TEXT NOT NULL,
  body            TEXT NOT NULL,
  sent_at_ms      BIGINT NOT NULL,
  PRIMARY KEY (conversation_id, position),
  UNIQUE (sender_id, send_id)
);
```

- `users` の、連絡先と、識別名の制約が、重複を防ぐ(RL-07、RL-08)。値は、揃えた形で入る(RL-06)。
- `applications` の主キー(連絡先)が、同じ連絡先の、有効な申し込みを、1つにする(RL-04)。完了した申し込みは、行を消す(RL-10)。
- 資格の列には、変換した値だけが入る(RL-26)。
- 無効にしたログイン状態(ログアウト、後のログイン)は、その場で、行を消す。「無効にしたかどうか」は、行の有無で表す。有効期限を過ぎた行は、定期的な処理が消す。
- `user_low`、`user_high` は、`Pair` が並べ直した順の、2人のIDである。2人の組の制約が、同じ2人の間の会話を、1つにする(WS-06)。
- `messages` の主キーが、会話の順序を定める(WS-15)。送信者と、送信の識別子の組の制約が、同じ送信を、1つにする(WS-11)。
- 時刻(`sent_at_ms`、`expires_at_ms`)は、協定世界時の、1970-01-01 00:00:00 からの経過を、ミリ秒の整数で持つ(WS-D3、R-7)。
- 会話の一覧(`Conversations.List`。[ADR-0019](adr/0019-conversation-list.md))のために、表と索引は、加えていない。並びの値は、取得のたびに、保管しているメッセージから求め、写しを持たない。会話ごとの最後のメッセージは、主キーの索引で、位置の最大の1件を引く(相関する副問い合わせ)。全体を、会話ごとに集計しない。並びの値は、起点の組と、行の値の比較(`(sent_at_ms, partner_id) < ($2, $3)`)で比べ、日時、相手のIDの降順に並べる。
- `List` と `Latest` の文は、起点の有無で、分けない。起点がない場合は、どの値よりも先に並ぶ値(64ビットの整数の最大値)を渡す。

**問い合わせを発行する口**(`sqlstore/sqldb`。[ADR-0011](adr/0011-runtime-store.md)、[ADR-0016](adr/0016-store-adapter-composition.md))

- 保管に関わる標準ライブラリ(`database/sql`)と、2つのドライバを `import` できるのは、口だけである。
- 口が見せる操作は、開く(`OpenPostgres`、`OpenSQLite`)、閉じる、実行(`Exec`)、1行の取得(`QueryRow`)、複数行の取得(`Query`)、トランザクション(`InTx`)である。`database/sql` への橋渡しは、1つである。
- 文を受け取る引数は、口の、公開しない、文字列の型である。口の外から渡せる文は、文字列の定数に限られる。保管先ごとの文も、定数として、口に渡る。口は、文を、保管先に合わせて、書き換えない。開いた保管先が、どちらであるかを、示す操作は、持たない。

**同時の書き込み**

| 操作 | SQLite | PostgreSQL |
|---|---|---|
| `Save` の位置 | トランザクションを、書き込みとして始め、書き込みを、1つずつ行う | 会話を入れた後に、会話の行を、ロックして引き(保管先ごとの実装)、その後で、次の位置を決める |
| `Register` | 申し込みを消し(消えた行がなければ、`ErrApplicationNotFound`)、利用者を、制約に当たれば、何もしない書き方で入れる。入らなかった場合は、取り消して、連絡先が登録済みなら `ErrApplicationNotFound`、そうでなければ `ErrHandleTaken` を返す | 同じ文。同じ申し込みの完了は、申し込みの行を消す時点で、先のトランザクションの終わりを待つ |
| `Replace` | 連絡先の制約に当たれば、資格と期限を書き換える、1つの文 | 同じ |
| ログイン状態の `Delete` | 消した行を返す、1つの文 | 同じ |

- 文は、`Save` の、会話の行を引く文のほかは、2つの保管先で、同じである。表が示すのは、同じ文が、保管先ごとに、どう働くかである。
- 重複は、どちらの保管先でも、入った行の数で見分け、エラーの中身は、見ない。保管のアダプターは、ドライバを `import` しない。

**接続の指定**

| 保管先 | 指定 |
|---|---|
| SQLite のファイル | `_busy_timeout=5000&_foreign_keys=1&_txlock=immediate`。接続の数は、制限しない。場所に、「?」を含めることは、できない |
| SQLite の `:memory:` | 上と同じ指定に加えて、接続を、1つにし、閉じさせない。自動テストと、E2Eテストだけが使う |
| PostgreSQL | 接続の指定(パスワードを含まない)、ファイルから読んだパスワード、ロックを待つ時間(5秒)を、接続の設定に入れる。経路の暗号化は、指定しない(設置環境を扱うスライスで定める)。開く接続の数は、20(`postgresMaxOpenConns`)までとする。上限に達している間の要求は、失敗とせず、接続が空くか、要求の `ctx` が終わるまで、待つ([ADR-0022](adr/0022-recovery-sync.md)) |

- 書き込みを保つことに関わる PostgreSQL の設定(`fsync`、`synchronous_commit`、`full_page_writes`)は、既定の値のまま使い、`compose.yaml` にも、接続の設定にも、文にも、指定を書かない([ADR-0023](adr/0023-store-durability.md))。
- 待つ時間(5秒)は、端末が、操作の完了を待つ時間(10秒)より短い。待ちが尽きた場合に、処理の失敗の応答が、端末の待ちより先に届く。

### そのほかの、出力側のアダプター

| パッケージ | 実装する出力ポート | 内容 |
|---|---|---|
| `argon2hasher` | `SecretHasher`、`HashSlot` | Argon2id。メモリ 19 MiB、繰り返し 2回、並列 1、ソルト 16バイト、変換した値 32バイト。保管する形は、`$argon2id$v=19$m=19456,t=2,p=1$<ソルト>$<値>` である。同時に行う計算の数は、4である([ADR-0012](adr/0012-secret-hashing.md))。`Verify` は、保管した文字列から、計算の量と、ソルトを読む |
| `fileguidance` | `GuidanceSender` | 下の「案内のアダプター」。1通を、1つのファイルに書く。行き先は、`<アプリの場所>/#register=<資格>` である。資格を、場所の断片に置くため、ブラウザは、サーバーへの要求に、資格を含めない。ファイルの名前は、書いた時刻と、乱数から作り、宛先を含めない。外部へ、何も送らない(RL-34) |
| `memratelimit` | `RateLimiter` | 単位ごとに、加えた時刻を、メモリに持ち、1つのロックで守る。時刻は、引数で受け取る |
| `slogevents` | `EventRecorder` | 処理の失敗のログと同じ出力に、1行に1つ、書く。項目は、`event`、`source`、`user_id`、`limit`、`error` であり、ない項目は、書かない |
| `memdelivery` | `DeliveryRegistry` | 登録された口を、利用者と、ログイン状態の、両方で引けるように持つ。ロックを持ったまま、口を呼ばない。`Invalidate` は、解除を、先に行う。通信方式を知らない |

- `memratelimit` と `memdelivery` の状態は、1つのサーバーの中だけにある。複数サーバー構成では、これらのパッケージを差し替える(WS-32、RL-36)。

**案内のアダプター**(`fileguidance`。[ADR-0017](adr/0017-texts-by-language.md)、[ADR-0018](adr/0018-guidance-language.md))

- 中で、組み立て(`compose.go`)と、書き出し(`fileguidance.go` の `write`)を分けている。操作は、雛形を選び、組み立て、書き出す。
- 雛形のファイルは、`texts/<言語>/<種類>.txt` の4つであり、実行ファイルに、1つずつ名前で指定して埋め込む(`embed`)。1つのファイルが、名前を付けた2つの部分(`subject`、`body`)を、`define` で持つ。値は、標準ライブラリの `text/template` で差し込み、構造体で渡す(名前を誤った場合に、失敗させるため)。値は、変換せずに、そのまま書く。
- 差し込む値は、登録の案内の、行き先(`Link`)と、有効期限(`ExpiresAt`)である。有効期限は、協定世界時で、日本語は `2006/01/02 15:04`、英語は `Jan 2, 2006, 3:04 PM` の形で書く(ML-D4、ML-15)。行き先は、1行に、行き先だけを書く。
- 書き出しは、宛先、件名、本文だけを受け取り、言語と、案内の種類を知らない。ファイルは、`To: <宛先>`、`Subject: <件名>`、空行、本文の順であり、見出しは、どちらの言語でも同じである。
- 組み立ての失敗の文面には、`language=…` と、`kind=…`(案内の種類)を、書き出しの失敗の文面には、`language=…` を含める(ML-16)。テストが、壊れた雛形を渡せるよう、雛形を返す関数を、`Sender` が持つ。

## 組み立てと、起動時の指定(`cmd/server`)

- 部品を生成してつなぐ処理は、1つの関数(`build`)にある。起動時の指定を受け取り、要求を受け付ける口、定期的な処理の口、後始末の関数を返す。`main` が、定期的な処理の入口を起動する。ハンドラーから保管までを通す自動テストは、`build` を呼び、定期的な処理の口を、直接呼ぶ。
- 保管のアダプターは、指定に応じて、どちらか一方だけを生成し、6つの出力ポートの型で受ける。
- 出力側のアダプターは、出力ポートのインターフェイスの型の変数で受けてから、ユースケースに渡す。ユースケースは、入力ポートの口として、入力側のアダプターに渡す([ADR-0003](adr/0003-layer-composition.md)「組み立て」)。
- 現在の時刻を返す関数は、引数では、受け取らない。`main` が、標準ライブラリの関数を入れる(「時刻の扱い」)。
- 終了の合図(SIGINT、SIGTERM)を受けると、新しい要求の受け付けと、定期的な処理をやめ、配信の接続を閉じ、保管先を閉じて、終わる。待つ時間は、10秒までである。

| 引数 | 内容 | 既定 |
|---|---|---|
| `-addr` | 待ち受けるアドレスと、ポートの番号 | `127.0.0.1:8080` |
| `-db` | SQLite の保管の場所。ファイルの場所、または、`:memory:`。`-pg-url` と、どちらか一方だけを指定する | なし |
| `-pg-url` | PostgreSQL の接続の指定。パスワードを、含めない | なし |
| `-pg-password-file` | PostgreSQL のパスワードを置いたファイルの場所。`-pg-url` とともに、必ず指定する | なし |
| `-guidance-dir` | 案内を書き出す場所 | なし(必ず指定する) |
| `-public-url` | 案内の行き先に含める、アプリの場所 | なし(必ず指定する) |
| `-static` | クライアントの配布物の置き場所 | なし(必ず指定する) |
| `-allowed-hosts` | 受け付ける名前(Host)。コンマで区切る | `localhost,127.0.0.1` |

指定の誤りは、理由を示して、起動を失敗させます。コンテナの構成(サービス、ボリューム、パスワードのファイル、公開する範囲)は、`compose.yaml` のコメントと、README「手順」にあります。

## クライアント(`client/`)

1つのページからなるアプリです。層構造は、重ねず、責務を、3つに分けています([ADR-0001](adr/0001-layering-scope.md)、[ADR-0004](adr/0004-client.md))。

| 責務 | 置き場所 | 内容 |
|---|---|---|
| 表示 | `src/ui/` | 画面の部品(Svelte)、文言の対応表(`texts/`)、日時の表記(`datetime.ts`)。本文と表示名は、文字として示す機能だけで示す(WS-23、RL-29) |
| 状態と手順 | `src/chat/` | 1つのタブの状態(`ChatState`)と、操作ごとの手順。手順は、窓口(`Chat`)と、4つの部分に分けている(下の「状態と手順の中の分け方」)。表示言語を、決める・保つ・反映する手順(`DisplayLanguage`)。Svelte と、ブラウザの通信の機能に依らない TypeScript である。通信に求める操作を、インターフェイス(`Transport`)として定義する |
| 通信 | `src/api/` | `Transport` の実装。操作の要求(`fetch`)と、配信の受信(`WebSocket`)。同じオリジンの、相対の経路へ送る。配信の接続の出来事(成り立った、合図、メッセージ、無効の知らせ、閉じられた)を、状態と手順に伝え、待ちは、持たない |
| 起動 | `src/main.ts` | 3つをつなぐ。場所の断片を読んで、`Chat` に渡す。`DisplayLanguage` に、ブラウザの機能(言語の設定、`localStorage`、`storage` の出来事)を、関数で渡す |

- 依存の向きは、`ui` → `chat`、`api` → `chat`(型だけ)、`main.ts` → すべて、である。この向きは、機械的に検査されない(「レビューで確かめる事項」)。

**状態と手順の中の分け方**(`src/chat/`)

| ファイル | 内容 | 書ける状態の項目 |
|---|---|---|
| `chat.ts` | 窓口(`Chat`)。表示と、起動から見える、ただ1つの口である。公開のメソッドを、部分へ取り次ぎ、部分をまたがる出来事を配る | `me` と、画面を替えるとき(チャットの画面に替える、ログイン状態を失った)の、すべての項目 |
| `store.ts` | 状態の置き場(`Store`)。今の値、更新、知らせ、初めの値。部分に渡す、書ける項目を絞った型(`StoreFor`) | — |
| `operations.ts` | 画面の操作(起動、登録の申し込みと完了、ログイン、ログアウト、相手の特定) | `screen`、`startFailed`、`pending`、`formError`、`invalidFields`、`requestAccepted`、`registration`、`loggingOut` |
| `connection.ts` | 接続(再接続の試み、3つの待ち、切断の表示、ログイン状態を知るための取得) | `connection` |
| `list.ts` | 一覧(最初の取得、続き、取得し直し、復帰で合わせる、届いたメッセージの反映) | `conversations`、`conversationList`、`moreConversations` |
| `conversation.ts` | 開いている会話(開く、遡る、復帰で合わせる、メッセージを合わせる、送信) | `partner`、`history`、`older`、`messages`、`outgoing`、`inputError` |
| `request.ts` | 部分が共に使う、状態を持たない補助(`WAIT_MS`、`fetchWithin`、`session_invalid` の判定) | — |
| `attempt.ts` | 再接続の試みと、合わせるための取得の間の、取り決め(型 `Attempt`、`Sync` と、7つの約束のコメント)。実行されるコードは、ない | — |

- **層構造は、重ねていない**: クライアントは、サーバーに依らずに、規則を判定しておらず、[ADR-0001](adr/0001-layering-scope.md) の前提は、変わっていない。`Chat` が、1つのクラスのまま膨らんだ原因は、関心(画面の操作、接続、一覧、開いている会話)の同居であり、層は、水平に切るため、これを解かない。このため、状態と手順の中を、関心ごとに分けるにとどめ、ADRは、起こしていない(層構造に近づけないことと、ADRを起こさないことは、開発者の判断、2026-12-21)。
- **状態は、1つである**: `ChatState` は、分けていない。部分は、全体を読めるが、書けるのは、表の項目だけである。型の検査(svelte-check)が止めるのは、項目を、直に書いた更新に限られる(2026-12-21 に、一時的な違反を書いて確かめた)。変数に入れた変更と、展開した変更は、変数の型を、持ち分に絞って書く。画面を替えるときは、窓口が、すべての項目を、1回の更新で替え、部分は、状態に含めない値だけを消す(`reset`)。
- **部分どうしは、互いを呼ばない**: 部分のファイルは、互いを `import` せず、互いの操作を呼ばず、互いの値を読まない。部分が受け取るのは、置き場、`Transport`、窓口が渡す関数である。部分をまたがる出来事(チャットの画面に替える、ログイン状態を失った、相手を特定した、接続が成り立った、試みが失敗した、メッセージが届いた、送信が完了した)は、窓口が配る。配り方と順は、`Chat` のコンストラクターと、`enterChat`、`sessionLost`、`openFromList` にある。
- **試みの取り決め**(`attempt.ts`)は、この決まりの、ただ1つの例外である。接続は、成り立った試みごとに、`Attempt` を作って渡し、一覧と、開いている会話は、取得の結果を、`Sync`(`done`、`fail`)で、窓口を通さずに返す。`fail` を呼ぶと、その呼び出しが戻る前に、接続、窓口を経て、呼んだ側の、やめる操作(`abandonSync`)が呼ばれる。約束と、その理由は、`attempt.ts` のコメントにある。
- 公開している定数(`WAIT_MS`、`ALIVE_WAIT_MS`、`RETRY_DELAYS_MS`、`MAX_BODY_LENGTH`)は、使う部分と、共通の補助に置き、`chat.ts` から公開している。
- これらの決まりは、持ち分の型のほかは、機械的に検査されない(「レビューで確かめる事項」)。

**画面と、操作**
- **画面**: 1つのページの中で、状態に応じて、起動中、ログイン、登録の申し込み、登録の入力、チャットを切り替える。道筋を扱うライブラリは、ない。
- **チャットの画面の構成**(`App`): 幅が足りる画面(48rem 以上)では、左の列に、相手の特定と、会話の一覧(`ConversationList`)を、右に、会話を置く。左の列は、ページを送っても、見える位置に留め(`position: sticky`)、長い場合は、列の中で送る。幅が足りない画面では、縦に並べ、一覧の高さに上限(16rem)を置いて、一覧の中で送る。
- **起動**: 場所の断片が、`#register=` で始まる場合は、資格を確かめ、有効なら、登録の入力を、無効なら、無効であることを示す。そのほかの場合は、現在のログイン状態を取得し、あればチャットを、なければログインの画面を示す。断片を読むのは、起動のときだけである。アプリを開いているタブで、行き先を開いても、画面は、替わらない(開発者の判断、2026-12-15。動作検証で、支障はなかった)。
- **見分ける値**: 通信が、ログインと、現在のログイン状態の応答から受け取って、ページの中にだけ持ち、以後の要求と、配信の接続に付ける。付ける箇所は、要求を送る関数の、1箇所である。状態と手順は、この値を扱わない。資格(Cookie)は、ブラウザが付け、プログラムは、読めない。
- **応答の読み方**(`api`): 状態コードが 200 の場合は `ok`、400 番台の場合は `rejected`(符号を、理由とする)、500 番台の場合と、応答の本体を読めなかった場合は `failed`、応答を得られなかった場合は `unreachable` とする。
- **画面の操作**(ログイン、ログアウト、登録の申し込みと完了、相手の特定): 10秒(`WAIT_MS`)を待ち、応答がない場合は、要求を取り消す。完了しなかった理由は、状態の1つの項目(`formError`)に持つ。後の操作を始めた後と、画面を替えた後に届いた結果は、捨てる。
- **相手の特定の成功**: 結果のプロフィールを、相手として、会話を開く。送信者の表示名は、本人と、相手のプロフィールから引く。
- **一覧から会話を開く**(`openFromList`): 一覧が持つプロフィールを相手として、相手の特定の成功と、同じ手順で開く。相手の特定を、呼ばない(CL-05)。相手の特定を待つ間も開け、待ちを終えて、後から届いた特定の結果と、特定の失敗の表示を、捨てる。ログアウトの完了を待つ間(`loggingOut`)は、開けない。
- **ログイン状態を失ったとき**(RL-18、RL-38): 操作が、`session_invalid` で拒否された場合(一覧と、遡る取得、復帰で合わせるための取得、接続が成り立たなかった試みの後の取得を含む)と、配信の知らせを受けた場合に、配信の接続を閉じ、再接続の試みと、その待ちを、すべてやめ(RC-08)、見分ける値と、会話の一覧と、会話についての状態を、すべて消して、ログインの画面に替える。この後に届いた、前の要求の結果は、捨てる。
- **メッセージを合わせる**、**完了を待っている送信**、**送信と、会話を開く取得の待つ時間**は、ウォーキングスケルトンのものを使う(`conversation.ts` のコメント。WS-D3、WS-11、WS-12)。ただし、取得した範囲より古い位置のメッセージは、開いている会話に加えない(下の「切断の検知と、復帰」)。開いている会話のものでないメッセージは、開いている会話には加えず、一覧に反映する(CL-D2。WS-D5 を改めた)。
- **送り直し**: 送り直せるのは、送信できなかった送信と、上限を超えて拒否された送信(`rate_limited`)である。ほかの拒否は、同じ内容を送り直しても通らないため、送り直す操作を示さない。自動では、送り直さない(RC-D4)。
- **端末の検証**: 端末が持つ、検証の写しは、本文の長さの上限だけである。そのほかは、サーバーの拒否で示す。

**会話の一覧と、履歴を遡ること**(UC-10、UC-11 基本フロー 3、[ADR-0019](adr/0019-conversation-list.md)、[ADR-0020](adr/0020-partner-profile-delivery.md))

- **状態**: 会話の一覧(`conversations`。並びの順)、一覧の最初の取得(`conversationList`)、一覧の続き(`moreConversations`。ない、求められる、待っている、取得できなかった)、より古いメッセージ(`older`)を持つ。`older` の `unknown` は、会話を開く取得が、まだ成功していないこと(続きの有無が分からない)を表し、配信で届いたメッセージを示していても、変えない。次の起点(`moreAfter`、`olderBefore`)は、状態に含めず、一覧と、開いている会話の中だけに持つ。画面に示さないためである。
- **取得する時点**: チャットの画面に替えたとき(ログインの直後と、ログイン状態が有効な端末で開いたとき)に、配信の接続を開く操作に続けて、一覧を先頭から取得する。接続が受け付けられるのを、待たない。接続が成り立たない場合にも、一覧を示すためである。接続が成り立つと、この取得の結果を捨てて、合わせるための取得を求める(下の「切断の検知と、復帰」)。続きと、より古いメッセージは、利用者がボタンを押したときに、「求められる」か「取得できなかった」の場合にだけ、取得する。重ねては、取得しない。
- **待つ時間**: 一覧の、先頭からの取得と、続きの取得、遡る取得は、1つの補助(`request.ts` の `fetchWithin`)を通す。10秒で、取得できなかったものとし、要求を取り消す。待ちが尽きた後の結果は、捨てる。
- **捨てる結果**: 一覧の取得の結果は、ログイン状態が替わった後と、合わせるための取得を求めた後、その結果で置き換えた後に、遡った結果は、会話を開き直した後(同じ会話を含む。CL-15)と、復帰で置き換えた後に、捨てる。会話を替えても、一覧の取得の結果は、捨てない。
- **一覧に合わせる**: 取得の結果も、届いたメッセージも、相手ごとに、位置の大きい方を採り、並べ直す。結果の届く順には、依らない。並び(`compareConversations`)は、`lastSentAt`、相手のIDの順に、文字列のまま比べる。`lastSentAt` は、どの値も同じ桁の形であり、文字列の順が、日時の順と一致する。サーバーと同じ規則である(「レビューで確かめる事項」)。
- **反映するきっかけ**: 配信で届いたメッセージ(開いている会話のものに限らない)と、送信の完了の応答である。どちらも、開いている会話に合わせた後に、一覧に合わせる。取得した履歴では、反映しない。
- **一覧にない相手から届いた場合**(一覧の `merge`。[ADR-0020](adr/0020-partner-profile-delivery.md)): その相手の、最も大きい位置のメッセージを覚え、一覧を、先頭から取得し直す。開いている会話の相手でも、同じである。覚えた値は、その相手が、どの取得の結果で一覧に加わっても、当てる。取得し直しでは、続きの有無と、起点を変えず、失敗を示さない。最初の取得が、取得できなかった間は、取得し直さない。取得の間に、一覧にない相手から届き、その相手が、結果にもない場合に限り、終わった後に、もう一度取得し直す(`list.ts` のコメント)。
- **画面**: 一覧は、会話ごとに、表示名と識別名を示す、1つのボタンである。開いている会話を、`aria-current` で示す。取得を待つ間、会話がない場合、取得できなかった場合(やり直すボタンを添える)を、文言で区別し、末尾に、続きのボタンと、その失敗の表示を置く。メッセージの先頭に、遡るボタンと、その失敗の表示、または、それ以上ないことの表示を置く。`older` が `unknown` の場合と、メッセージがない会話では、どちらも示さない。どのボタンも、待つ間は、取り除かずに、押せなくする。
- **見ていたメッセージを、見えている位置に留める**(`MessageList`): 古いメッセージを加える直前(`$effect.pre`)に、それまで先頭にあったメッセージの、画面の中での位置を測り、加えた直後(`$effect`)に、ずれた分だけ、ページを送る(`MessageList.svelte` のコメント)。確かめたのは、Chromium だけである。
- 画面では、連絡先を「メールアドレス」(Email address)、秘密を「パスワード」(Password)、識別名を「識別名」(Username)と示す。

**切断の検知と、復帰**(UC-13、[ADR-0021](adr/0021-connection-liveness.md)、[ADR-0022](adr/0022-recovery-sync.md))

手順と、その理由は、`connection.ts`、`list.ts`、`conversation.ts`、`attempt.ts` のコメントにあります。

- **状態**: 画面に示すのは、接続の表示(`connection`)だけである。`none`(示していない)、`lost`(切れていて、再接続を試みている)、`restored`(切れた後に、復帰した)の、3つの値を持つ。続けて失敗した試みの数、待ち、取得の結果を捨てるための目印は、接続、一覧、開いている会話の中だけに持つ。
- **試み**(接続の `startAttempt`): 配信の接続を開き、成り立つのを、10秒まで待つ。成り立つと、窓口が、一覧、開いている会話の順に、試みを渡し、それぞれが、合わせるための取得(一覧の先頭からの取得と、会話を開いていれば、会話を開く取得)を求める。すべて成功した時点で、復帰とする。チャットの画面に替えたときの、最初の接続も、試みとして扱う。
- **検知と、試みの失敗**(接続の `attemptFailed`): 閉じられた、10秒のうちに成り立たない、合図もメッセージも25秒(`ALIVE_WAIT_MS`)受け取らない、合わせるための取得が失敗した、のどれも、同じに扱う。接続を閉じ、`lost` を示し、1、2、4、8、16、30秒(以後は、30秒)の間隔で、次の試みを始める。最初の接続が成り立たない場合も、1秒後からである(開発者の判断、2026-12-21)。示していた内容は、変えない。
- **ログイン状態が無効であることを知る**(接続の `probeSession`): 接続が成り立たなかった試みの後に、一覧の先頭からの取得を1度求め、`session_invalid` の拒否だけを使う。そのほかの結果は、成功を含めて、捨てる。
- **一覧に合わせる**(一覧の `sync`、`replaceList`): 一覧、続きの有無、起点を、結果で置き換える。取得の間に届いたメッセージは、置き換えた後に、当て直す。
- **開いている会話に合わせる**(開いている会話の `sync`、`applyHead`): 会話を開いたときと、共通の手順である。取得した範囲の、最も古い位置(`oldestFetched`)から、位置が欠けなく続いている範囲の末尾を、基準とする。結果が、基準に続いていれば、加え、間が空いていれば(51件以上)、置き換えて、遡る起点を、結果のものにする。取得した範囲より古い位置の、配信と、送信の完了は、加えない。間が欠けて見えるためである。
- **RC-09 の文言の通りにならない場合**: 切断中に51件以上が保管され、送信できなかったと示した送信が、最新の50件より古い位置に保管されていた場合は、復帰の取得に含まれず、送信できなかった表示が残る。送り直すと、サーバーは完了を返し、表示だけが消える。メッセージは、遡ると、会話の順序の位置に示される。間のメッセージが欠けて見えることを、避けるためである。RC-09 の文言は、改めない(開発者の判断、2026-12-21)。
- **画面**: 切断の表示は、チャットの画面の、見出しの下に置き、ページを送っても、見える位置に留める。知らせの領域(`role="status"`)は、常に置き、中身だけを替える。`restored` の間は、画面には見えない文言を置き、読み上げる道具にだけ伝える(開発者の判断、2026-12-21)。

**表示言語**(UC-36、R-7、[ADR-0017](adr/0017-texts-by-language.md))

- **決める・保つ**(`DisplayLanguage`): 保っている値があれば、それとし、なければ、ブラウザの言語の設定から決める(ML-D1)。決めたものは、保たない。選んだ値は、`localStorage` の `chat_display_language` に、`ja` か `en` で保つ。今と同じ言語を選んでも、保ち、保つことに失敗しても、替える。ブラウザの機能の失敗(例外)は、`DisplayLanguage` が受け止め、画面に示さない。
- **ほかのタブへの反映**: `storage` の出来事のうち、`chat_display_language` の変化だけを受けて、`localStorage` を読み直す。出来事に付いている値は、使わない(`language.ts` のコメント)。読み直した値が、ない、対応する言語でない、読めない場合は、今の表示言語のままとする。
- **選ぶ操作**: `App` の見出しと並ぶ位置に、「日本語」「English」の2つのボタンを、1つだけ置く。画面を切り替える部分の外にあり、すべての画面に現れる。今の表示言語の側を、押された状態(`aria-pressed`)で示す。選択欄やラジオボタンにしないのは、今と同じ選択肢を選んでも、変わったことが伝わらず、同じ言語を選んだ場合も保つこと(ML-D2)を満たせないためである。ボタンの名前は、それぞれの言語で示し、`lang` を付ける。
- **文言**: 型(`Texts`)と、日本語、英語の対応表を、`src/ui/texts/` に置く。一方の言語で欠けると、型の検査(svelte-check)が失敗する(ML-10)。理由の値ごとの文言は、理由の種類の型を名前とする対応表(`Record<FormError, string>` など)である。送信の拒否は、本文の3つの理由と、上限の超過と、`other` の5つを名前とし、残りの理由は、`other` の文言を引く(`rejectText`)。`App` が、今の対応表を、部品に、属性 `t` で渡す。表示言語が替わると、文言だけを描き直し、部品は、作り直さない。
- **日時の表記**(`datetime.ts`): `Intl.DateTimeFormat` で、日本語は、`ja-JP` の24時間制、英語は、`en-US` の、月の短い名前と、12時間制とする(ML-D4)。時刻の基準は、ブラウザのものであり、表示言語では替えない。表記は、ブラウザが持つ言語のデータに依る。確かめたのは、Chromium 系のブラウザだけである。
- **題と、言語の値**: タブの題と、`html` 要素の `lang` を、表示言語に合わせる。`index.html` の値(`Chat`、`en`)は、プログラムが動く前にだけ現れる。
- **申し込みに添える値**: `App` が、操作した時点の表示言語を、`Chat.requestRegistration` に渡し、通信が、要求の `language` に入れる。`Chat` は、表示言語を、状態に持たない。
- `DisplayLanguage` は、`Chat` と `Transport` を受け取らない。選ぶ操作が、会話の状態、完了を待っている送信、サーバーへの要求に、及ばないようにするためである(ML-06、ML-07。「レビューで確かめる事項」)。

## 仮実装の箇所

仮実装は、ありません。ウォーキングスケルトンの仮実装(WS-T1〜WS-T3)は、登録とログインで、正式実装に置き換えました(RL-33)。

## 検査とテスト

道具と、テストの割り当ての決まりは、[ADR-0008](adr/0008-check-and-test-tools.md)、[ADR-0011](adr/0011-runtime-store.md)、[ADR-0016](adr/0016-store-adapter-composition.md) が、手順とターゲットは、README「検査とテスト」が定めています。

### 構造の検査が、止めるものと、止めないもの

| 検査 | 設定 | 止めるもの |
|---|---|---|
| go-arch-lint | `server/.go-arch-lint.yml` | 「サーバーの層と、パッケージ」の表にない、サーバーの中のパッケージの `import`。部品ごとに許していない、外部の依存物の `import`。層を割り当てていないパッケージ。組み立てが、アダプターの値を、そのまま、ユースケースに渡す記述(注入の検査) |
| golangci-lint の depguard | `server/.golangci.yml` | ドメインと、ユースケースの層が、`net/http` を `import` すること。口(`sqldb`)のほかが、`database/sql` を `import` すること。`argon2hasher` のほかが、`golang.org/x/crypto` を `import` すること |

- どちらも、テストのファイルを、対象に含む。
- 保管のアダプターと、口は、別の部品として割り当てている。アダプターの範囲は、下位のパッケージを含まない。口には、2つのドライバを許している。アダプターの本体が、ドライバか `database/sql` を `import` すること、ほかのアダプターが、口を `import` することを、検査が止めることは、2026-12-15 に、一時的な違反を書いて確かめた。
- 組み立てには、`github.com/coder/websocket` を許している。ハンドラーから保管までを通すテストが、配信の接続を開くために使う。テストのファイルだけに許す書き方が、道具にないため、組み立ての本体(`main.go`)が、このライブラリを `import` しても、検査は、止めない。組み立ては、検査の上では、口も `import` できる(「レビューで確かめる事項」)。
- 注入の検査は、関数に渡す値の型が属する部品に、受け取る側の部品が、依存してよいことを求める。このため、組み立てでは、アダプターを、出力ポートの型の変数で受けてから渡す。飛ばしの経路([ADR-0003](adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」)を、すべては止めないため、引き続き、レビューで確かめる。
- 確かめた範囲で、注入の検査が止めたのは、パッケージの関数に、アダプターの型の値を渡す記述だけである。次の3つの渡し方は、検査を通った。メソッドに渡す。構造体の項目に入れる。インターフェイスの型の変数を経由する。ハンドラーは、部品を、構造体(`httpapi.Config`)の項目で受け取るため、`Config` に、ハンドラーが定義したインターフェイスの項目を加えて、アダプターを入れても、検査は、止めない。2026-12-17 に、サーバーのコードの写しに、一時的な記述を書き、`go-arch-lint check` を実行して、確かめた(go-arch-lint v1.19.3)。
- go-arch-lint の設定では、外部の依存物の指定の「`/**`」が、根のパッケージに当たらないため、根と、その下を、並べて書いている。

### テストの置き場所

| 置き場所 | 対象 | 外側の部品の替え方、保管先 |
|---|---|---|
| `server/internal/domain` | 入力の、揃え方と、検証の境界。資格の変換。有効期限の境界。本文、2人の組、送信の識別子。言語の一致。利用者のIDの形 | — |
| `server/internal/usecase` | 判定の順序、拒否、記録する出来事、失敗のときに行わないこと。起点の読み取りと作り方、続きの有無 | 出力ポートを、偽の実装に替える(`fakes_test.go`)。`now` に、進められる関数を渡す |
| `server/internal/adapter/sqlstore` | 出力ポートの約束(重複、置き換え、消すこと、位置、同時の書き込み、保管と再現)。結果が、保管先の振る舞いで決まる受け入れ基準 | 同じテストを、両方の保管先に対して実行する(下の「保管のアダプターのテストの書き方」)。PostgreSQL は、テストのための PostgreSQL(`postgres-test`。保管データは、メモリの上)。SQLite は、インメモリ。同時の書き込みと、開き直しは、一時的なファイル |
| `sqlstore/sqldb` | 橋渡しだけで決まる振る舞い(行がない場合、取り消し)。保管先ごとの、接続の指定。PostgreSQL で、接続の数の上限に達した要求が、待つこと | 同じ形(`onEachDB`)。口だけが使う表(`sqldb_test_items`)を使う |
| `argon2hasher`、`fileguidance`、`memratelimit`、`slogevents`、`memdelivery`、`interval` | それぞれの、アダプターだけで決まる振る舞い。`fileguidance` は、言語と種類ごとの件名と本文、日時の形、失敗の文面に加えて、雛形の欠けを確かめる(言語の間で、置き場所にあるファイルの組が一致すること、差し込む値を使うこと、件名と本文が空でないこと) | `fileguidance` は、一時的な場所。`memratelimit` は、時刻を、引数で渡す。`interval` は、入力ポートを、偽の実装に替える |
| `server/internal/adapter/httpapi` | 経路、要求の読み取り、Cookie、呼び出した側の取り出し、理由から応答への対応、送信元の確認、配信の接続、合図の形と間隔 | 入力ポートを、偽の実装に替える(`fakes_test.go`)。合図の間隔は、公開しない項目(`aliveInterval`)を、短い値に替える |
| `server/cmd/server` | ハンドラーから保管までを通す。案内を読んで、登録からログインまでを行う補助と、一覧と履歴を、起点をつないで取得する補助を持つ(`helpers_test.go`)。51件以上の会話は、用意しない(50人を超える利用者の登録が要るため。一覧の件数は、`sqlstore` と `usecase` で確かめる)。多くのメッセージを送る補助(`sendMany`)は、送信の上限に当てないように、60件ごとに、時刻を1分進める | `build` で、実際の部品を組み立てる。SQLite のインメモリ。起動し直しをまたぐテストは、一時的なファイルを使い、同じ場所で、組み立て直す(`restart`)。実際の秘密のアダプター。案内は、一時的な場所。`now` は、進められる関数。送信元は、ブラウザに当たるものごとに、替える |
| `client/src/chat` | 状態と手順。すべて、窓口(`Chat`)の公開のメソッドから確かめ、部分ごとのテストは、置いていない。待ち(10秒、25秒、試みの間隔)は、時計を進めて確かめる。切断の検知、再接続の間隔、合わせる手順は、偽の `Transport` から、接続の出来事を起こして確かめる。表示言語の決定、保つこと、ほかのタブへの反映。一覧の取得と、届いたメッセージの、重なり方と届く順 | `Transport` を、偽の実装に替える。`DisplayLanguage` には、ブラウザの機能に替えて、偽の関数を渡す |
| `client/src/ui` | 文言の対応表と、日時の表記。画面の部品は、対象にしない。[ADR-0008](adr/0008-check-and-test-tools.md)「テストの割り当て」は、クライアントの自動テストの対象を、状態と手順としており、その具体化として加えた(開発者の判断、2026-12-16) | 時刻の基準は、環境変数 `TZ` を替えて確かめる |
| `e2e/tests` | ブラウザを通した、アプリ全体(Chromium)。すべてのテストを、2つの表示言語で実行する(設定の組 `ja`、`en`。ブラウザの言語の設定を `ja-JP`、`en-US` とする) | テストごとに、サーバーのプロセスを、`-db :memory:` と、一時的な案内の場所で起動する(`fixtures.ts`)。案内のファイルから、場所の断片を読む。テストが開いたブラウザコンテキストは、テストごとに閉じる。並行して動かす数は、4までである。切断の表示は、サーバーのプロセスを止めて(`stop`)、確かめる。障害の注入が要る基準に、E2Eテストを割り当てない方針([ADR-0008](adr/0008-check-and-test-tools.md)「テストの割り当て」)の、例外である。画面の部品で決まり、ほかの自動テストでは、確かめられないためである。安定しない場合は、このテストをやめ、動作検証で確かめる(開発者の判断、2026-12-21)。探す文言は、クライアントの対応表を `import` せずに、`texts.ts` に、2つの言語で持つ。多くのメッセージは、動作検証の手順(README「101件のメッセージを用意する」)と同じ要求を、ページの中から送って用意する(`sendFromPage`。会話の2人が、50件ずつ送る) |

- テストの名前と、コメントは、受け入れ基準のIDを引いている。

**保管のアダプターのテストの書き方**([ADR-0016](adr/0016-store-adapter-composition.md)。保管先の用意は、`targets_test.go` にある)

- テストは、本体を、`onEachStore` に渡す。本体は、保管先ごとの、サブテスト(`postgres`、`sqlite`)として、順に呼ばれる。保管先は、本体が受け取る `target` から開く(`open`。同時の書き込みと、開き直しは、`openDurable`)。保管先ごとに異なる、テストの手続き(行の追加を、失敗させる)も、`target` が持つ。保管先の種類で、本体を分けない。
- 片方の保管先だけに関わるテスト(接続の指定、開く操作の失敗)は、名前を `TestPostgres_`、`TestSQLite_` で始め、`onEachStore` を使わない。
- PostgreSQL では、開くたびに、すべての表を空にする。このため、このパッケージのテストは、並行させない(`t.Parallel` を、呼ばない)。2つの保管先に対するテストも、順に実行する。接続の指定がない場合は、飛ばさずに、失敗する。
- 片方の保管先でしか通らない文は、そのテストが、もう片方のサブテストで、失敗する。
- 配布物の検査(`scripts/check-external-refs.sh`)は、読み込みに使われない文字列を、スクリプトの中の、許す一覧に持つ。依存物の版を上げて、一覧にない文字列が現れた場合は、配布物を確かめて、理由を添えて、加える。

## レビューで確かめる事項

機械的に検査されず、開発者のレビューに依る事項です。規則と理由は、引いた文書にあります。

| 事項 | 今の姿 | 定めた文書 |
|---|---|---|
| `import` の検査が止めない、飛ばしの3つの経路を、書かない | 出力側のアダプターは、自分の実装する出力ポートだけを扱う。入力側のアダプターのパッケージに、呼ぶ口としてのインターフェイスは、ない。`httpapi.Config` の項目のうち、呼ぶ口は、すべて、入力ポートの型である(注入の検査は、構造体の項目に入れる値を、見ない)。入力ポートの口を実装するのは、ユースケースと、`streamSink`(`DeliverySink`)だけである | [ADR-0003](adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」 |
| 入力ポートの口のメソッドが、入力ポートが定義する型を、引数か戻り値に含む | 13の口の、すべてが含む | [ADR-0003](adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」 |
| ユースケースが、ドメインと出力ポートの型の値を、型に現れない形で、ハンドラーに渡さない | ドメインと、出力ポートのエラーは、理由に変換している。入力ポートに、型を定めない項目は、ない | [ADR-0003](adr/0003-layer-composition.md)「内側の型を、外側に見せる範囲」 |
| 出力側のアダプターが、ドメインの規則による判定(検証、認可、有効期限)を行わない | 保管のアダプターの `Find` は、有効期限を、判定しない。`NewPair` は、保管した2人の再現にだけ使う | [ADR-0003](adr/0003-layer-composition.md)「内側の型を、外側に見せる範囲」 |
| 検証を通らない値から、ドメインの型を作る経路を、保管からの再現に限る | 「ドメイン」の「保管からの再現」に挙げた関数を呼ぶのは、保管のアダプター、秘密のアダプター(`NewSecretHash`)、テストだけである | 本書「ドメイン」 |
| 組み立てに、処理を書かない。組み立ての本体が、外部の依存物と、口(`sqldb`)を `import` しない | `main.go` は、どちらも `import` していない | [ADR-0003](adr/0003-layer-composition.md)「組み立て」、[ADR-0011](adr/0011-runtime-store.md)、本書「検査とテスト」 |
| 出力ポートの操作の約束(コメント)を、アダプターが満たす | 保管のアダプターのテストは、1組であり、同じテストを、両方の保管先に対して実行している | 本書「境界要素」、[ADR-0016](adr/0016-store-adapter-composition.md) |
| 結果が、保管先の振る舞いで決まる受け入れ基準(一致の仕方、並び順、取得の範囲、重複を許さないこと、同時の書き込み)に、保管のアダプターのテストがある。テストが、基準が、区別を求める値(大文字と小文字、並びの境目など)を入れ、基準のIDを、コメントに書いている。通しのテストと、E2Eテスト(SQLite だけで実行する)だけで、確かめたことにしない。どの基準が、これに当たるかも、レビューで判断する | 今の文が使うのは、等値での検索、整数の列での比較と並べ替え、`MAX`、結合、副問い合わせ、`CASE`、`ON CONFLICT`、`RETURNING` と、会話の一覧の、行の値の比較と、文字列の列(相手のID)での比較と並べ替えである。後の2つは、日時が同じ会話が、取得の境目にまたがり、相手のIDの数字と英字が、並びの境目に混ざるテストで、両方の保管先で確かめている(CL-04)。PostgreSQL での文字列の大小は、照合順序に依る([ADR-0019](adr/0019-conversation-list.md)「帰結」)。文字列の部分一致、`NULL` を含む並べ替えは、ない(当たる操作を、初めて書くスライスで、2つの保管先の振る舞いの違いを確かめる) | [ADR-0016](adr/0016-store-adapter-composition.md)「決定」「帰結」 |
| 保管の文を、共通の文で足りるか、保管先ごとに分けるべきか(同時の書き込みの待ち方など)。保管先ごとの文は、保管先ごとの実装(`dialect`)に置き、条件文で、選ばない。共通の文で足りる操作を、保管先ごとの実装に置かない。文を、生成しない。組み立てない。書き換えない | `dialect` の操作は、表を作る操作と、会話の行を引く操作の、2つである | [ADR-0016](adr/0016-store-adapter-composition.md)「決定」「帰結」 |
| 出力側のアダプターは、出力ポートごとに、実装する型を、1つ置く。1つの型が、複数の出力ポートを実装しない(出力ポートが、同じ名前の操作を持つと、実装できなくなるため。開発者の判断、2026-12-15) | 保管のアダプターは、6つの出力ポートを、6つの型(`Users`、`Accounts`、`Applications`、`Sessions`、`Messages`、`Conversations`)が、1つずつ実装する。`Store` は、開いた保管先を表し、出力ポートを、実装しない | [観察記録](observations.md) O-11 |
| 口の中で、文を組み立てない。保管先に合わせて、書き換えない。定数の文の中に、値を書かない | 口は、受け取った文を、そのまま渡す。保管のアダプターの文は、値を、プレースホルダーで渡している | [ADR-0011](adr/0011-runtime-store.md)「問い合わせを発行する口」 |
| ログインでは、上限の判定を、計算の枠を得た後に行い、失敗を数に加えた後に、枠を返す | `Login` は、この順である。ユースケースのテストが、呼び出しの順を確かめる | [ADR-0015](adr/0015-rate-limit.md)「ログインでの順」 |
| ハンドラーが、資格を、Cookie のほかに入れない | 資格を扱うのは、Cookie の読み書きと、入力への受け渡しだけである。通しのテストが、応答とログを確かめる | [ADR-0013](adr/0013-login-state.md)、RL-26 |
| エラーの文面と、ログ、記録に、メッセージの本文、連絡先、秘密、資格を含めない | エラーの文面は、入力の内容を含まない。記録の出来事に、入力の内容を入れる項目は、ない。通しのテストが、ログを確かめる | WS-33、RL-26、RL-D7 |
| ハンドラーが、申し込みの `language` の値を判定しない。対応する言語でない場合に英語と決めるのは、ユースケースである | ハンドラーは、文字列かどうかだけを見て、入力に入れる | [ADR-0018](adr/0018-guidance-language.md)「決定」 |
| 案内の書き出しが、言語と、案内の種類を知らない | `write` は、宛先、件名、本文だけを受け取る | [ADR-0018](adr/0018-guidance-language.md)「帰結」 |
| 会話の一覧の並びの規則(日時、相手のIDの順に、どちらも大きい方を先)を、保管の問い合わせ(`Conversations.List`)と、端末(`compareConversations`)の2箇所に書いており、一致させる | 一致している。どちらのテストも、日時が同じ会話の並びを、相手のIDの大きい順と確かめている | [ADR-0019](adr/0019-conversation-list.md)「帰結」 |
| 起点を、認可に使わない。返す会話とメッセージは、操作している利用者と、指定した相手で決める | 起点は、`List` と `Latest` の、並びの中の位置としてだけ渡る。`ListConversations` は、操作している利用者の会話を、`ReadHistory` は、`resolveConversation` で決めた会話を引く | [ADR-0019](adr/0019-conversation-list.md)「決定」 |
| 配信の接続で、登録(`Subscribe`)の後に、接続を受け付ける順を、変えない。変えると、復帰で、メッセージが欠ける | この順である(`stream.go` の手順 2、3) | [ADR-0022](adr/0022-recovery-sync.md)「帰結」 |
| 合図を送る間隔(サーバー)を、タブが待つ時間(クライアント)の半分以下とし、タブが待つ時間を、30秒より短くする | 間隔は、10秒(`streamAliveInterval`)、待つ時間は、25秒(`ALIVE_WAIT_MS`)である | [ADR-0021](adr/0021-connection-liveness.md)「決定」「帰結」 |
| 保管先へ開く接続の数の上限(サーバーごと)の合計を、保管先の上限(`max_connections`)より小さくする。サーバーを増やすとき、保管先の上限を変えるときに、見直す | 上限は、20(`postgresMaxOpenConns`)、保管先の上限は、100(既定)である | [ADR-0022](adr/0022-recovery-sync.md)「帰結」 |
| PostgreSQL の、書き込みを保つことに関わる設定を、緩めない(`compose.yaml`、接続の設定、保管のアダプターの文)。ログを書かない表を、使わない。保管先の版を上げるときに、3つの設定の既定の値を、確かめ直す | どこにも、指定を書いていない | [ADR-0023](adr/0023-store-durability.md)「決定」「帰結」 |
| クライアントの依存の向き(`chat` が、`ui` と `api` を `import` しない) | 守られている | [ADR-0001](adr/0001-layering-scope.md)「帰結」、[ADR-0004](adr/0004-client.md) |
| 状態と手順の部分(`operations.ts`、`connection.ts`、`list.ts`、`conversation.ts`)が、互いを `import` せず、試みへ結果を返す呼び出し(`done`、`fail`)のほかに、互いの操作を呼ばない。持ち分のほかの、状態の項目を、書かない(型を外さない。変数に入れた変更の型を、持ち分に絞る)。画面を替えるときの更新は、窓口の、1回である | 守られている。部分が `import` するのは、`store.ts`、`request.ts`、`attempt.ts`、`types.ts` だけである | 本書「クライアント」の「状態と手順の中の分け方」 |
| 合わせるための取得が、試みに加わる(`join`)のは、接続が成り立ったことの知らせの、呼び出しの中だけである。`fail` を呼ぶ前に、自分で片付けない。`done` か `fail` の、どちらかを、1度だけ呼ぶ | 接続のほかに、加わるのは、一覧と、開いている会話の `sync` だけである(接続は、知らせの間だけ、自分も加わる) | `attempt.ts` のコメント |
| 画面の部品に、文言を直接書かない。文言は、対応表(`t`)から引く | 部品の文言は、すべて `t` から引いている。表示言語の選択肢の名前(「日本語」「English」)は、表示言語に依らない値として、`App` に置いている | [ADR-0017](adr/0017-texts-by-language.md)「帰結」 |
| `DisplayLanguage` が、`Chat` と `Transport` を受け取らない | 受け取るのは、ブラウザの機能を渡す関数だけである | ML-06、ML-07、本書「クライアント」 |
| `compose.yaml` のポートの指定(`127.0.0.1:8080:8080`)を、変えない。PostgreSQL のポートを、公開しない | 指定の通りである | [ADR-0009](adr/0009-dev-environment.md)「帰結」、[ADR-0011](adr/0011-runtime-store.md)、WS-D9 |
