# アーキテクチャ概要

本書は、今、コードが、どうなっているかを示します。1枚だけ持ち、実装と一致させ続けます([CLAUDE.md](../CLAUDE.md)「開発の流れ」)。

- 本書が示すのは、ウォーキングスケルトンの完了時点(2026-12-12)の姿である。機能スライスの完了の処理で、実装に合わせて直す。
- 振る舞いと受け入れ基準は、[仕様](specs/walking-skeleton.md)に、構造と技術要素の判断と、その理由は、ADR([一覧](adr/index.md))にある。本書では、繰り返さず、IDと、節の名前で参照する。
- 起動、検査とテストの手順は、[README](../README.md)「手順」にある。
- 本書と、コードが食い違う場合は、コードが、今の姿である。食い違いを見つけた場合は、本書を直す。

## 実行時の構成

- サーバーは、1つのプロセスである。クライアントの配布物、操作の要求(HTTP)、配信の接続(WebSocket)を、1つのポートで受け付ける([ADR-0005](adr/0005-communication.md)、[ADR-0009](adr/0009-dev-environment.md))。
- メッセージと会話は、SQLite のファイルに保管する([ADR-0006](adr/0006-message-store.md))。接続中の端末(配信の宛先)は、プロセスのメモリに保持し、再起動で消える([ADR-0007](adr/0007-delivery-registry.md))。
- 認証と、通信経路の暗号化は、ない。ローカルの開発環境の中だけで動かす(仕様 WS-D9)。

## 配置

```
compose.yaml                 アプリと、検査のための、コンテナの定義
Dockerfile                   クライアントの依存物、クライアントのビルド、サーバーのビルド、実行用、E2Eテスト用の、各段
Makefile                     検査とテストの、1つの手順(make check)と、確認の手段ごとのターゲット
scripts/
  check-external-refs.sh     配布物が、外部のオリジンを指していないことの確認(WS-28)
.github/workflows/
  check.yml                  プルリクエストに対して、make check を実行する定義(GitHub Actions)
server/                      サーバー(Go のモジュールの根)
  go.mod、go.sum
  .go-arch-lint.yml          構造の検査の設定
  .golangci.yml              静的な検査の設定(標準ライブラリの制限を含む)
  cmd/server/                組み立て
  internal/domain/           ドメイン
  internal/usecase/          ユースケース
  internal/usecase/inport/   入力ポート
  internal/usecase/outport/  出力ポート
  internal/adapter/httpapi/      アダプター(入力側): ハンドラー
  internal/adapter/sqlitestore/  アダプター(出力側): 保管
  internal/adapter/memdelivery/  アダプター(出力側): 配信の宛先の保持
  internal/adapter/fixeduser/    アダプター(出力側): 固定ユーザー(仮実装、WS-T1)
client/                      クライアント(Svelte、TypeScript、Vite)
  src/main.ts                起動。3つの責務を、つなぐ
  src/ui/                    表示(App.svelte、MessageList.svelte、Composer.svelte)
  src/chat/                  状態と手順(chat.ts、types.ts)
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
| `internal/adapter/sqlitestore` | アダプター(出力側) | `outport`、`domain` | `modernc.org/sqlite` |
| `internal/adapter/memdelivery` | アダプター(出力側) | `outport`、`domain` | なし |
| `internal/adapter/fixeduser` | アダプター(出力側) | `outport`、`domain` | なし |
| `cmd/server` | 組み立て | `usecase`、`outport`、4つのアダプター | なし。テストのファイルだけが、`github.com/coder/websocket` を使う |

- 表は、テストのファイルを含む。テストのファイルも、同じ規則に従う([ADR-0008](adr/0008-check-and-test-tools.md)「テストの割り当て」)。
- パッケージを加えるときは、`server/.go-arch-lint.yml` で、層を割り当てる。

## 境界要素

層の境界のインターフェイスと、境界を越えるためのデータ構造は、次の通りです。数は、[スライスの完了時の記録](completion-records.md)にあります。

### 入力ポート(`internal/usecase/inport`)

ハンドラーと、ユースケースの間の境界です。

| 種類 | 名前 | 内容 |
|---|---|---|
| 呼ぶ口 | `ListUsers` | `Execute(ctx) ([]UserOutput, error)`。固定ユーザーの一覧を返す(仮実装) |
| 呼ぶ口 | `SendMessage` | `Execute(ctx, SendMessageInput) (MessageOutput, error)`。メッセージを送る(UC-09) |
| 呼ぶ口 | `ReadHistory` | `Execute(ctx, ReadHistoryInput) ([]MessageOutput, error)`。会話を開いて、履歴を読む(UC-11) |
| 呼ぶ口 | `Subscribe` | `Execute(ctx, SubscribeInput, DeliverySink) (cancel func(), err error)`。口を、操作している利用者の、配信の宛先として登録する。戻り値の関数は、登録を解除する。何度呼んでもよい |
| 端末へ届ける口 | `DeliverySink` | `Deliver(MessageOutput)`。ハンドラーが、配信の接続ごとに実装する。呼び出した側を、待たせない |
| 入力 | `SendMessageInput` | `Identity`、`PartnerID`、`SendID`、`Body`(すべて、文字列) |
| 入力 | `ReadHistoryInput` | `Identity`、`PartnerID` |
| 入力 | `SubscribeInput` | `Identity` |
| 結果 | `UserOutput` | `ID`、`DisplayName`(仮実装) |
| 結果 | `MessageOutput` | `PartnerID`、`Position`、`SenderID`、`Body`、`SentAt`、`SendID`。受け取る利用者から見た形である |
| 拒否 | `RejectedError`、`Reason` | 拒否を表すエラーの型と、理由の値 |

- `Identity` は、端末が示した、仮の身元である(WS-D7)。
- `MessageOutput` は、送信の完了の応答、履歴、配信の、3つで使う。`PartnerID` は、受け取る利用者から見た、会話の相手である。`SendID` は、受け取る利用者が、送信者である場合にだけ入り、そのほかは、空である。送信者の表示名は、含まない。
- ユースケースが返すエラーのうち、`RejectedError` でないものは、すべて、処理の失敗である。`RejectedError` の文面は、入力の内容を含まない(WS-33)。
- 理由の値は、次の7つである。

| 理由(`Reason`) | 当たる場合 | 基準 |
|---|---|---|
| `ReasonIdentity` | 仮の身元がない。固定ユーザーでない | WS-21 |
| `ReasonSendID` | 送信の識別子の形式が、正しくない | WS-D2 |
| `ReasonPartnerIsSelf` | 自分自身を、相手に指定した | WS-07、WS-17 |
| `ReasonPartnerNotFound` | 相手が、存在しない | WS-09、WS-17 |
| `ReasonBodyInvalidChar` | 本文が、使えない文字を含む | WS-08 |
| `ReasonBodyEmpty` | 本文が、空である | WS-08 |
| `ReasonBodyTooLong` | 本文が、長さの上限を超える | WS-08 |

### 出力ポート(`internal/usecase/outport`)

ユースケースと、出力側のアダプターの間の境界です。ドメインの型を、そのまま使い、データ構造は、置いていません。

| インターフェイス | 操作 | 約束 |
|---|---|---|
| `UserDirectory` | `Find(ctx, UserID) (User, found, err)` | 見つからない場合は、`found` が false になる |
| | `List(ctx) ([]User, error)` | すべての利用者を返す(仮実装) |
| `MessageStore` | `FindBySend(ctx, sender, SendID) (Message, found, err)` | 送信者と、送信の識別子が同じメッセージを、既に保管していれば、返す(WS-D2) |
| | `Save(ctx, Draft) (Message, created, err)` | 会話がなければ成立させ、メッセージを保管する。1つのトランザクションで行う。`Position` は、会話ごとの、1から始まる連番とし、保管した順に、1ずつ増え、同時の保管でも、重複しない。同じ送信を、既に保管していた場合は、新たに保管せず、最初に保管したメッセージを返し、`created` は false になる |
| | `Latest(ctx, Pair, limit) ([]Message, error)` | 最新のメッセージから遡って、`limit` 件までを、会話の順序(古いものが先)で返す。会話が成立していない場合は、空を返す |
| `MessageSink` | `Deliver(Message)` | 出力ポートが定義する、端末へ届ける口。ユースケースが実装する。呼び出した側を、待たせない |
| `DeliveryRegistry` | `Register(UserID, MessageSink) (unregister func())` | 口を、利用者に結び付けて、登録する。戻り値の関数は、登録を解除する。何度呼んでもよい |
| | `Deliver(recipients []UserID, Message)` | 宛先の利用者に結び付いた、すべての口へ、メッセージを渡す。失敗を返さない |

- 保管した順の位置の規則は、`Save` の約束として、出力ポートが定める。約束は、コメントであり、コードとしては、強制されない。保管のアダプターのテストが、確かめる。
- 端末へ届ける口は、2つの境界に、1つずつある(`inport.DeliverySink`、`outport.MessageSink`)。2つをつなぐ変換は、ユースケースの `viewerSink`(公開しない型)である([ADR-0007](adr/0007-delivery-registry.md))。

## ドメイン(`internal/domain`)

| 型 | 内容 |
|---|---|
| `UserID` | 利用者のID。文字列。固定ユーザーの識別名を、そのまま使っている(仮実装) |
| `User` | 利用者。`ID` と `DisplayName` を持つ |
| `Pair` | 1on1会話の2人。順序を持たない。`NewPair(a, b)` は、2つのIDを、決まった順に並べ直すため、同じ2人からは、同じ値になる(WS-06、WS-D8)。同じIDの場合は、`ErrSelfPair` を返す(WS-07)。`Low()`、`High()`、`Other(u)` を持つ |
| `SendID` | 送信の識別子。`NewSendID(raw)` が、形式を検証し、正しくない場合は、`ErrSendIDInvalid` を返す |
| `Body` | 検証を通った本文。`NewBody(raw)` が、改行を揃えて、検証する(WS-D4)。`MaxBodyLength` は、4,000 である |
| `Draft` | 保管する前のメッセージ。`Pair`、`Sender`、`Body`、`SendID` |
| `Message` | 保管したメッセージ。`Draft` の項目と、保管した順の位置(`Position`)、送信の日時(`SentAt`) |

- **送信の識別子の形式**: UUID の文字列の形(16進の小文字と、ハイフンからなる、36文字)である。版と、変種の桁は、確かめない。大文字は、受け付けない。
- **本文の検証の順序**: 改行を揃える、使えない文字(`ErrBodyInvalidChar`)、空(`ErrBodyEmpty`)、長さ(`ErrBodyTooLong`)の順である。複数の理由に当たる本文は、最初に当たった理由で拒否する。
- **メッセージの見分け方**: 会話の2人と、位置の組で見分ける。メッセージに、これとは別のIDは、ない。
- **保管からの再現**: `RestoreBody` と `RestoreSendID` は、検証を、やり直さずに、保管した値から、型を作る。規則を改めた後も、保管済みのメッセージを、読めるようにするためである。使うのは、保管のアダプターの、保管からの再現に限る(「レビューで確かめる事項」)。
- 送信の日時と、位置は、ドメインでは決めない。保管のアダプターが、保管の時点で決める(WS-D3)。

## ユースケース(`internal/usecase`)

操作ごとに、型が1つあり、それぞれが、入力ポートの口を1つ実装し、使う出力ポートだけを受け取ります。

| 型 | 実装する口 | 使う出力ポート | フロー |
|---|---|---|---|
| `ListUsers` | `inport.ListUsers` | `UserDirectory` | WS-T2、WS-T3(仮実装) |
| `SendMessage` | `inport.SendMessage` | `UserDirectory`、`MessageStore`、`DeliveryRegistry` | UC-09 |
| `ReadHistory` | `inport.ReadHistory` | `UserDirectory`、`MessageStore` | UC-11 |
| `Subscribe` | `inport.Subscribe` | `UserDirectory`、`DeliveryRegistry` | UC-09 基本フロー 3、UC-11 A1 |

操作に共通の手順は、公開しない関数(`common.go`)にあります。

- **`resolveActor`**(操作している利用者の決定、WS-D7): `Identity` を、利用者のIDとして、`UserDirectory.Find` で引く。空の場合と、見つからない場合は、`ReasonIdentity` で拒否する。引けなかった場合は、処理の失敗とする(WS-27)。仮実装である。
- **`resolveConversation`**(会話の決定、WS-D8): 操作している利用者と、`PartnerID` から、`domain.NewPair` で、2人を決める。自分自身の場合は、`ReasonPartnerIsSelf` で拒否する。続けて、相手を引き、見つからない場合は、`ReasonPartnerNotFound` で拒否する。送信と、履歴の取得は、この同じ関数を通る(WS-17)。
- **`toMessageOutput`**: メッセージを、ある利用者から見た `MessageOutput` に変換する。その利用者が、会話の2人のどちらでもない場合は、変換しない(AC-6)。

**`SendMessage`** は、次の順で行います(WS-D2)。

1. 操作している利用者を決める。
2. 送信の識別子の形式を検証する。
3. 同じ送信を、既に保管していれば(`FindBySend`)、そのメッセージを返して、終わる。相手と本文は、検証しない。配信も、行わない。
4. 会話を決める。
5. 本文を検証する。
6. 保管する(`Save`)。失敗した場合は、処理の失敗として返し、配信を行わない(WS-27)。
7. `created` が true の場合に、会話の2人を宛先として、配信する(`DeliveryRegistry.Deliver`)。送信者を含む(WS-D5)。ほかの利用者を、含めない(WS-31)。
8. 送信者から見た `MessageOutput` を返す。

**`ReadHistory`** は、操作している利用者と、会話を決め、`Latest` を、件数50(定数 `historyLimit`)で呼び、操作している利用者から見た形で返します。会話は、成立させません(WS-05)。

**`ListUsers`** は、`UserDirectory.List` の結果を、`UserOutput` に詰め替えて返します。仮の身元を、求めません。相手の候補から、自分を除くのは、クライアントです。

**`Subscribe`** は、操作している利用者を決め、ハンドラーの口を、`viewerSink` に包んで、`DeliveryRegistry.Register` で登録し、解除の関数を返します。`viewerSink` は、登録した利用者を覚えておき、届いたメッセージを、その利用者から見た形に変換して、ハンドラーの口へ渡します。会話の2人に、その利用者が含まれない場合は、渡しません(R-4)。

## アダプター

### ハンドラー(`internal/adapter/httpapi`)

入力ポートの4つの口を、組み立てから受け取り(`Config`)、口を通して、ユースケースを呼びます。このパッケージには、呼ぶ口としてのインターフェイスを、定義していません。

**経路**

| 要求 | 内容 | 仮の身元 | 呼ぶ入力ポート |
|---|---|---|---|
| `GET /api/users` | 固定ユーザーの一覧(仮実装) | 要らない | `ListUsers` |
| `GET /api/partners/{partner}/messages` | 会話を開いて、履歴を取得する | 要る | `ReadHistory` |
| `POST /api/partners/{partner}/messages` | メッセージを送る | 要る | `SendMessage` |
| `GET /api/stream` | 配信の接続(WebSocket)を開く | 要る | `Subscribe` |
| `/api/` で始まる、上のどれにも当たらない要求 | 404(`not_found`)で拒否する | — | — |
| そのほか | クライアントの配布物を返す。`index.html` のないディレクトリを指す要求には、ファイルの一覧を返さず、404 を返す | 要らない | なし |

- 会話は、経路の中の、相手のID(`{partner}`)で指定する(WS-D8)。

**仮の身元**(仮実装、WS-T2)

- 操作の要求は、ヘッダー `X-Provisional-User` に、配信の接続の要求は、問い合わせの引数 `user` に、選んだ固定ユーザーのIDを入れる。配信の接続で、引数を使うのは、ブラウザが、WebSocket の接続の要求に、ヘッダーを加えられないためである。
- ハンドラーは、値を取り出して(`provisionalIdentity`、`streamIdentity`)、そのまま、入力の `Identity` に入れる。値が、固定ユーザーのものであるかは、ユースケースが確かめる。
- Cookie は、使っていない。同じブラウザの、別の端末で、別の固定ユーザーを選べるようにするためである(WS-T2)。

**データの形**(JSON)

| 対象 | 形 |
|---|---|
| 送信の要求の本体 | `{"sendId": "…", "body": "…"}`。65,536 バイトまで、読む |
| 利用者 | `{"id": "alice", "displayName": "アリス"}` |
| メッセージ | `{"partnerId": "bob", "position": 12, "senderId": "alice", "body": "…", "sentAt": "2026-12-10T04:05:06.123Z", "sendId": "…"}`。`sendId` は、空の場合に、項目ごと省く |
| 一覧の応答 | `{"users": [利用者, …]}` |
| 履歴の応答 | `{"messages": [メッセージ, …]}`。会話の順序(古いものが先) |
| 送信の完了の応答 | `{"message": メッセージ}` |
| 配信(WebSocket の、文字のメッセージ1つ) | `{"type": "message", "message": メッセージ}`。種類は、`message` だけである |
| 拒否と、処理の失敗の応答 | `{"error": "符号"}` |

- `sentAt` は、協定世界時の、RFC 3339 の形(ミリ秒まで)である。
- 文字列として正しくない並びを、ハンドラーでは、調べない。標準ライブラリの JSON の変換が、U+FFFD に置き換え、ドメインの検証が、使えない文字を含むものとして、拒否する(WS-D4)。
- 応答には、`Cache-Control: no-store` を付ける。

**応答の種類**

| 場合 | 状態コード | 符号 |
|---|---|---|
| 成功 | 200 | — |
| 要求の形が正しくない(JSON として読めない、`sendId` か `body` が、文字列でない、`ReasonSendID`) | 400 | `invalid_request` |
| `ReasonIdentity` | 401 | `identity_invalid` |
| 送信元の確認で拒否した(Host、別のオリジン) | 403 | `forbidden` |
| `ReasonPartnerNotFound` | 404 | `partner_not_found` |
| `/api/` の下の、経路に当たらない要求 | 404 | `not_found` |
| 要求の本体が、大きすぎる | 413 | `request_too_large` |
| `ReasonPartnerIsSelf` | 422 | `partner_is_self` |
| `ReasonBodyInvalidChar`、`ReasonBodyEmpty`、`ReasonBodyTooLong` | 422 | `body_invalid_char`、`body_empty`、`body_too_long` |
| 処理の失敗(拒否でないエラー、処理の途中の異常、知らない理由) | 500 | `internal` |
| サーバーを停止している間の、配信の接続の要求 | 503 | `internal` |

- 応答の本体は、符号だけである(WS-26)。理由から、状態コードと符号への対応は、1つの関数(`rejection`)にある。
- 別のオリジンからの利用を許可する応答(CORS の許可)は、どの応答にも、付けない。
- 処理の途中の異常(パニック)は、要求ごとに受け止め、500 を返す。サーバーは、止めない(WS-27)。

**送信元の確認**(WS-25、[ADR-0005](adr/0005-communication.md))

すべての要求を、次の順で確かめます。

1. Host: 要求が宛てた名前(ポートの番号を除き、小文字に揃えたもの)が、受け付ける名前の、どれとも一致しない場合は、拒否する。
2. 別のオリジン: 標準ライブラリの `CrossOriginProtection` を、すべての経路に掛ける。
3. 配信の接続: WebSocket のライブラリが、既定の動作で、別のオリジンからの要求を拒否する。オリジンを許す指定は、加えていない。

**配信の接続**(`stream.go`)

1. 端末へ届ける口(`streamSink`。`inport.DeliverySink` の実装)を作る。口は、大きさ64の待ち行列を持つ。
2. `Subscribe` を呼ぶ。拒否された場合は、接続を受け付けずに、応答する(WS-21)。
3. 接続を受け付ける。
4. 接続が閉じたことを知るために、読み取りを、ライブラリに任せる。端末からサーバーへの向きに、データは、送らない。
5. 待ち行列から取り出して、接続へ書き込む。1件の書き込みは、10秒までとする。
6. 終わるときに、解除の関数を呼び、接続を閉じる。

- 口の `Deliver` は、待ち行列に入れ、待たない。待ち行列が、いっぱいの場合は、その端末への配信を、やめて、接続を閉じる。届かなかったメッセージは、会話を開き直すと、履歴として読める(WS-D6)。
- サーバーを停止するときは、開いている配信の接続を閉じる(`Handler.Close`)。

**ログ**

標準ライブラリ(`log/slog`)で、標準出力に書きます。書くのは、ハンドラーと、組み立てです。書く出来事は、起動と停止、処理の失敗(エラーの文面と、経路の名前)、処理の途中の異常(異常の値の型だけ)です。メッセージの本文は、書きません(WS-33)。

### 保管(`internal/adapter/sqlitestore`)

`outport.MessageStore` を実装します。SQL と、SQLite に固有の記述は、このパッケージの中だけにあります。値は、すべて、プレースホルダーで渡します(WS-24)。

```sql
CREATE TABLE IF NOT EXISTS conversations (
  id        INTEGER PRIMARY KEY,
  user_low  TEXT NOT NULL,
  user_high TEXT NOT NULL,
  UNIQUE (user_low, user_high)
);

CREATE TABLE IF NOT EXISTS messages (
  conversation_id INTEGER NOT NULL REFERENCES conversations (id),
  position        INTEGER NOT NULL,
  sender_id       TEXT NOT NULL,
  send_id         TEXT NOT NULL,
  body            TEXT NOT NULL,
  sent_at_ms      INTEGER NOT NULL,
  PRIMARY KEY (conversation_id, position),
  UNIQUE (sender_id, send_id)
);
```

- `user_low`、`user_high` は、`Pair` が並べ直した順の、2人のIDである。2人の組の制約が、同じ2人の間の会話を、1つにする(WS-06)。`id` は、このパッケージの外に出さない。
- `messages` の主キー(会話と、位置)が、会話の順序を定め、最新から、件数を限って取得するための索引になる(WS-15)。
- 送信者と、送信の識別子の組の制約が、同じ送信を、1つにする(WS-11)。
- `sent_at_ms` は、協定世界時の、1970-01-01 00:00:00 からの経過を、ミリ秒の整数で持つ(WS-D3、R-7)。
- 利用者の表は、ない。表は、起動時に、なければ作る。移行の道具は、ない([ADR-0006](adr/0006-message-store.md))。

接続の指定は、次の通りです。

| 保管の場所 | 接続の指定 |
|---|---|
| ファイルの場所 | `_busy_timeout=5000&_foreign_keys=1&_txlock=immediate`(書き込みを待つ時間は、5秒。外部キーを強制する。トランザクションは、書き込みとして始める)。接続の数は、制限しない |
| `:memory:` | 上と同じ指定に加えて、接続を、1つにし、閉じさせない。自動テストと、E2Eテストだけが使う |

- 書き込みを待つ時間(5秒)は、端末が、送信の完了を待つ時間(10秒)より短い。待ちが尽きた場合に、処理の失敗の応答が、端末の待ちより先に届く。
- 保管の場所に、「?」を含めることは、できない。
- 読み取りは、行を読み終えて、閉じてから、次の問い合わせを行う(接続が1つのときに、止まるため)。

`Save` は、1つのトランザクションで、会話を入れ(あれば、何もしない)、その会話の、最も大きい位置に1を足して、次の位置を決め、現在の時刻を、ミリ秒に丸めて、送信の日時とし、メッセージを入れます。同じ送信の制約に当たって、入らなかった場合は、トランザクションを取り消し、最初に保管したメッセージを引いて、`created` を false として返します。途中で失敗した場合は、取り消し、会話だけが残ることは、ありません(WS-27)。

### 配信の宛先の保持(`internal/adapter/memdelivery`)

`outport.DeliveryRegistry` を実装します。利用者のIDごとに、登録された口の集まりを、プロセスのメモリに持ち、読み取りと書き込みを分けるロックで守ります。`Deliver` は、ロックの中で、宛先の口を集め、ロックを放してから、口を呼びます。通信方式を知らず、メッセージを、通信の形に直しません。状態は、1つのサーバーの中だけにあり、複数サーバー構成では、このパッケージを差し替えます(WS-32)。

### 固定ユーザー(`internal/adapter/fixeduser`)

`outport.UserDirectory` を実装します。パッケージの全体が、仮実装です(WS-T1)。3人の固定ユーザー(仕様「仮実装」)を、コードの中に持ち、保管先には、置きません。`List` は、alice、bob、carol の順で返します。

## 組み立てと、起動時の指定(`cmd/server`)

- 部品を生成してつなぐ処理は、1つの関数(`build`)にある。起動時の指定を受け取り、要求を受け付ける口と、後始末の関数を返す。ハンドラーから保管までを通す自動テストが、この関数を呼ぶ。
- 生成の順は、固定ユーザーのアダプター、保管のアダプター、配信のアダプター、ユースケース(4つ)、ハンドラーである。
- 出力側のアダプターは、出力ポートのインターフェイスの型の変数で受けてから、ユースケースに渡す。ユースケースは、入力ポートの口として、ハンドラーに渡す([ADR-0003](adr/0003-layer-composition.md)「組み立て」)。入力ポートの口を実装する型は、組み立てに、ない。
- 終了の合図(SIGINT、SIGTERM)を受けると、新しい要求の受け付けをやめ、配信の接続を閉じ、保管先を閉じて、終わる。待つ時間は、10秒までである。

起動時の指定は、命令の引数で受け取ります。環境ごとの値を置くファイルは、ありません(SEC-6)。

| 引数 | 内容 | 既定 |
|---|---|---|
| `-addr` | 待ち受けるアドレスと、ポートの番号 | `127.0.0.1:8080` |
| `-db` | 保管の場所。ファイルの場所、または、`:memory:` | なし(必ず指定する) |
| `-static` | クライアントの配布物の置き場所 | なし(必ず指定する) |
| `-allowed-hosts` | 受け付ける名前(Host)。コンマで区切る。ポートの番号は、含めない | `localhost,127.0.0.1` |

コンテナの中では、`-addr 0.0.0.0:8080 -db /data/chat.db -static /dist` で起動し、公開する範囲は、`compose.yaml` のポートの指定(`127.0.0.1:8080:8080`)で絞ります(WS-D9)。`/data` は、Docker が管理するボリュームです(WS-13)。

## クライアント(`client/`)

1つのページからなるアプリです。層構造は、重ねず、責務を、3つに分けています([ADR-0001](adr/0001-layering-scope.md)、[ADR-0004](adr/0004-client.md))。

| 責務 | 置き場所 | 内容 |
|---|---|---|
| 表示 | `src/ui/` | 画面の部品(Svelte)。本文と表示名は、文字として示す機能だけで示す(WS-23) |
| 状態と手順 | `src/chat/` | 1つの端末の状態(`ChatState`)と、操作ごとの手順(`Chat`)。Svelte と、ブラウザの通信の機能に依らない TypeScript である。通信に求める操作を、インターフェイス(`Transport`)として定義する |
| 通信 | `src/api/` | `Transport` の実装。操作の要求(`fetch`)と、配信の受信(`WebSocket`)。同じオリジンの、相対の経路へ送る |
| 起動 | `src/main.ts` | 3つをつなぐ。送信の識別子を作る関数(`crypto.randomUUID`)を、`Chat` に渡す |

- 依存の向きは、`ui` → `chat`、`api` → `chat`(型だけ)、`main.ts` → すべて、である。`chat` は、`ui` と `api` を `import` しない。この向きは、機械的に検査されない(「レビューで確かめる事項」)。
- **応答の読み方**(`api`): 状態コードが 200 の場合は `ok`、400 番台の場合は `rejected`(符号を、理由とする)、500 番台の場合と、応答の本体を読めなかった場合は `failed`、応答を得られなかった場合(通信の失敗、取り消し)は `unreachable` とする。
- **完了を待っている送信**: `ChatState.outgoing` に持ち、会話の順序(`messages`)には、含めない(WS-D3)。画面は、`messages` の後に、`outgoing` を示す。
- **メッセージを合わせる**(完了の応答、履歴、配信に、共通の手順): 開いている会話の相手と違う `partnerId` のメッセージは、捨てる(WS-D5)。同じ `position` のメッセージが、既にあれば、加えない。なければ、`position` の昇順の位置に加える。同じ `sendId` の `outgoing` があれば、取り除く。完了の応答と、同じメッセージの配信は、どちらが先に届いても、1つのメッセージになる(WS-11、WS-12)。
- **待つ時間**: 送信と、履歴の取得は、10秒(`WAIT_MS`)を待つ。送信は、10秒で、送信できなかったことを示し、要求は、取り消さない。後から届いた完了は、完了として扱う。履歴の取得は、10秒で、要求を取り消す。
- **「接続が切れていると、端末が分かっている」の判定**: 操作の要求ごとに、応答を得られずに終わった場合(`unreachable`)を、これに当てる。配信の接続の状態は、使わない。配信の接続が切れた場合は、何もしない(WS-D6)。
- **端末の検証**: 端末が持つ、検証の写しは、長さの上限(`MAX_BODY_LENGTH`)だけである。空と、使えない文字は、サーバーの拒否で示す。
- **利用者の選び直し**: 開いている配信の接続を閉じ、会話についての状態を、すべて消してから、新しい利用者で、接続を開く。利用者、または、相手を替えた後に届いた、替える前の要求の結果は、捨てる(WS-31)。
- 送信できなかったメッセージと、拒否されたメッセージの表示は、送信者が消せる。仕様には、ない操作である(開発者の判断、2026-12-10)。
- 文言は、日本語だけであり、差し替える仕組みは、ない。

## 仮実装の箇所

仮実装(WS-T1〜WS-T3)は、次の箇所にあります(WS-22)。フェーズ1で、正式実装に置き換えます。

| 仮実装 | 箇所 | フェーズ1での置き換え |
|---|---|---|
| WS-T1 固定ユーザー | `server/internal/adapter/fixeduser`(パッケージの全体)。`domain.UserID` に、識別名を、そのまま使っていること | 登録した利用者を保管するアダプターに、替える。識別名を変えられるようにする(UC-05)ときに、IDと、識別名を分ける |
| WS-T2 利用者の選択(サーバー) | `httpapi` の `provisionalIdentity`(`operations.go`)と `streamIdentity`(`stream.go`)。`usecase` の `resolveActor`(`common.go`)。入力のデータ構造の `Identity` | 認証に替える(AC-1)。認可の判定(`resolveConversation`、`SendMessage` の宛先、`viewerSink`)は、操作している利用者だけに依るため、変えない |
| WS-T2 利用者の選択(クライアント) | `client/src/ui/App.svelte` の、利用者の選択の部分。`client/src/chat/chat.ts` の `selectUser`。`client/src/api/transport.ts` の、仮の身元を、要求に入れる箇所(`IDENTITY_HEADER`、`STREAM_IDENTITY_PARAM`) | 認証に替える |
| WS-T2、WS-T3 利用者の一覧 | `outport.UserDirectory` の `List`。`inport.ListUsers` と `inport.UserOutput`。`usecase.ListUsers`。`httpapi` の `handleListUsers`(`GET /api/users`)。クライアントの `Transport.listUsers`、`ChatState.users`、`App.svelte` の、相手の候補の部分 | UC-08 に替えて、取り除く(AC-7) |

- 端末は、送信者の表示名を、利用者の一覧から引いている(`MessageOutput` は、表示名を含まない)。利用者の一覧を取り除くときに、端末が、表示名を得る手段を、定めることになる([観察記録](observations.md) O-2)。
- 組み立て(`cmd/server/main.go` の `build`)の、仮実装を生成する行には、コメントで、印を付けている。

## 検査とテスト

道具と、テストの割り当ての決まりは、[ADR-0008](adr/0008-check-and-test-tools.md) が、手順とターゲットは、README「検査とテスト」が定めています。

### 構造の検査が、止めるものと、止めないもの

| 検査 | 設定 | 止めるもの |
|---|---|---|
| go-arch-lint | `server/.go-arch-lint.yml` | 「サーバーの層と、パッケージ」の表にない、サーバーの中のパッケージの `import`。部品ごとに許していない、外部の依存物の `import`。層を割り当てていないパッケージ。組み立てが、アダプターの値を、そのまま、ユースケースに渡す記述(注入の検査。既定のまま、有効である) |
| golangci-lint の depguard | `server/.golangci.yml` | ドメインと、ユースケースの層(`internal/domain`、`internal/usecase` の下)が、`net/http` と `database/sql` を `import` すること。go-arch-lint では、標準ライブラリの制限を書けないため、ここに置いている |

- どちらも、テストのファイルを、対象に含む。
- 組み立てには、`github.com/coder/websocket` を許している。ハンドラーから保管までを通すテスト(`cmd/server/main_test.go`)が、配信の接続を開くために使う。テストのファイルだけに許す書き方が、道具にないため、組み立ての本体(`main.go`)が、このライブラリを `import` しても、検査は、止めない(「レビューで確かめる事項」)。
- 注入の検査は、関数に渡す値の型が属する部品に、受け取る側の部品が、依存してよいことを求める。このため、組み立てでは、アダプターを、出力ポートの型の変数で受けてから渡す。検査が止めるのは、型を明示しない注入に限られる。インターフェイスの型の変数を経由すれば、検査を通るため、飛ばしの経路([ADR-0003](adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」)は、引き続き、レビューで確かめる。
- go-arch-lint の設定では、外部の依存物の指定の「`/**`」が、根のパッケージに当たらないため、根と、その下を、並べて書いている。

### テストの置き場所

| 置き場所 | 対象 | 外側の部品の替え方、保管先 |
|---|---|---|
| `server/internal/domain` | 本文の検証、2人の組、送信の識別子 | — |
| `server/internal/usecase` | 手順、判定の順序、拒否、失敗のときの扱い | 出力ポートを、テストの中に書いた、偽の実装に替える(`fakes_test.go`) |
| `server/internal/adapter/sqlitestore` | 保管と取得、位置の約束、同時の書き込み、再起動の後も残ること | インメモリ。同時の書き込みと、再起動は、一時的なファイル |
| `server/internal/adapter/memdelivery` | 登録、解除、宛先への配信 | — |
| `server/internal/adapter/fixeduser` | 固定ユーザー | — |
| `server/internal/adapter/httpapi` | ハンドラーだけで決まる振る舞い(要求の読み取り、理由から応答への対応、送信元の確認、配信の接続の待ち行列と解除) | 入力ポートを、テストの中に書いた、偽の実装に替える(`fakes_test.go`)。`import` する、サーバーの中のパッケージは、`inport` だけである |
| `server/cmd/server` | ハンドラーから保管までを通す。保管、または、配信を要する基準と、部品のつなぎ方 | `build` で、実際の部品を組み立てる。インメモリ。テストごとに、新しく作る(WS-37) |
| `client/src/chat` | 状態と手順。10秒の待ちは、時計を進めて確かめる | `Transport` を、偽の実装に替える |
| `e2e/tests` | ブラウザを通した、アプリ全体(Chromium) | テストごとに、サーバーのプロセスを、`-db :memory:` で起動する(`fixtures.ts`) |

- E2Eテストの名前は、受け入れ基準のIDで始めている。
- 配布物の検査(`scripts/check-external-refs.sh`)は、読み込みに使われない文字列を、スクリプトの中の、許す一覧に持つ。依存物の版を上げて、一覧にない文字列が現れた場合は、配布物を確かめて、理由を添えて、加える。

## レビューで確かめる事項

機械的に検査されず、開発者のレビューに依る事項です。規則と理由は、引いた文書にあります。

| 事項 | 今の姿 | 定めた文書 |
|---|---|---|
| `import` の検査が止めない、飛ばしの3つの経路を、書かない | 出力側のアダプターは、自分の実装する出力ポートだけを扱う。ハンドラーのパッケージに、呼ぶ口としてのインターフェイスは、ない。入力ポートの口を実装するのは、ユースケースと、`streamSink`(`DeliverySink`)だけである | [ADR-0003](adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」 |
| 入力ポートの口のメソッドが、入力ポートが定義する型を、引数か戻り値に含む | 5つの口の、すべてが含む | [ADR-0003](adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」 |
| ユースケースが、ドメインと出力ポートの型の値を、型に現れない形で、ハンドラーに渡さない | ドメインのエラーは、理由に変換している。入力ポートに、型を定めない項目は、ない | [ADR-0003](adr/0003-layer-composition.md)「内側の型を、外側に見せる範囲」 |
| 出力側のアダプターが、ドメインの規則による判定を行わない | 保管のアダプターは、`NewPair` を、保管した2人の再現にだけ使う | [ADR-0003](adr/0003-layer-composition.md)「内側の型を、外側に見せる範囲」 |
| 検証を通らない値から、`Body` と `SendID` を作る経路を、保管からの再現に限る | `RestoreBody`、`RestoreSendID` を呼ぶのは、`sqlitestore` の `messageRow.restore` と、テストだけである | 本書「ドメイン」 |
| 組み立てに、処理を書かない。組み立ての本体が、外部の依存物を `import` しない | `main.go` は、外部の依存物を `import` していない | [ADR-0003](adr/0003-layer-composition.md)「組み立て」、本書「検査とテスト」 |
| 出力ポートの操作の約束(コメント)を、アダプターが満たす | 位置の約束は、`sqlitestore` のテストが確かめる | 本書「境界要素」 |
| 出力側のアダプターは、出力ポートごとに、実装する型を、1つ置く。1つの型が、複数の出力ポートを実装しない(出力ポートが、同じ名前の操作を持つと、実装できなくなるため。開発者の判断、2026-12-15) | 保管のアダプターは、5つの出力ポートを、5つの型(`Users`、`Accounts`、`Applications`、`Sessions`、`Messages`)が、1つずつ実装する。`Store` は、開いた保管先を表し、出力ポートを、実装しない | [観察記録](observations.md) O-11 |
| エラーの文面と、ログに、メッセージの本文を含めない | ドメイン、ユースケース、アダプターのエラーの文面は、入力の内容を含まない。通しのテストが、ログを確かめる | 仕様 WS-33 |
| クライアントの依存の向き(`chat` が、`ui` と `api` を `import` しない) | 守られている | [ADR-0001](adr/0001-layering-scope.md)「帰結」、[ADR-0004](adr/0004-client.md) |
| `compose.yaml` のポートの指定(`127.0.0.1:8080:8080`)を、変えない | 指定の通りである | [ADR-0009](adr/0009-dev-environment.md)「帰結」、仕様 WS-D9 |
