# ウォーキングスケルトンの詳細設計

本書は、ウォーキングスケルトンを、これから、どう実装するかを定めます。使い捨ての文書であり、実装の完了後に、削除します。削除の前に、実装と一致する内容を、アーキテクチャ概要(`docs/architecture.md`)に移します。

本書の前提は次の通りです。

- 振る舞いと受け入れ基準は、[仕様](../specs/walking-skeleton.md)に、構造と技術要素の判断は、ADR([一覧](../adr/index.md))に従う。本書では、繰り返さず、IDと、節の名前で参照する。
- 本書が定めるのは、仕様とADRが、詳細設計に送った事項と、個々の形(配置、名前、データの項目、経路、設定、手順)である。送られた事項と、定めた節の対応は、次の「詳細設計に送られた事項」に挙げる。
- コードの断片は、形を示すためのものである。名前と、細部は、実装で改めてよい。改めた場合は、アーキテクチャ概要に、実装の通りに書く。
- 外部の事実(道具とライブラリの振る舞い)のうち、確かめていないものは、「実装の工程で確かめること」に挙げる。

## 詳細設計に送られた事項

| 事項 | 送った文書 | 定めた節 |
|---|---|---|
| 仮の身元を、端末からサーバーへ伝える手段 | 仕様「決定が要る事項」 | 「ハンドラー」の「仮の身元」 |
| 送信の識別子の形式 | 仕様 WS-D2 | 「ドメイン」 |
| 送信の日時を保管する形 | 仕様 WS-D3 | 「保管のアダプター」 |
| 画面の構成、操作の手段 | 仕様「決定が要る事項」 | 「クライアント」の「画面」 |
| パッケージの名前と、アダプターの分け方 | [ADR-0003](../adr/0003-layer-composition.md) | 「配置」「サーバーのパッケージ」 |
| クライアントの責務の、名前と、ファイルの分け方 | [ADR-0004](../adr/0004-client.md) | 「クライアント」 |
| 操作の、経路、データの項目、応答の種類 | [ADR-0005](../adr/0005-communication.md) | 「ハンドラー」 |
| 受け付ける名前(Host)の指定の仕方 | [ADR-0005](../adr/0005-communication.md) | 「組み立てと、起動時の指定」 |
| 保管した順の位置の表し方。完了の応答と、配信の、突き合わせの方法 | [ADR-0005](../adr/0005-communication.md)「帰結」 | 「ドメイン」「保管のアダプター」、「クライアント」の「状態と手順」 |
| 「接続が切れていると、端末が分かっている」の判定 | [ADR-0005](../adr/0005-communication.md)「帰結」 | 「クライアント」の「状態と手順」 |
| 表の構成、書き込みを待つ時間、インメモリでの接続の扱い、出力ポートの操作の形 | [ADR-0006](../adr/0006-message-store.md) | 「出力ポート」「保管のアダプター」 |
| 配信の出力ポートの形、待ち行列の大きさと、あふれたときの扱い、利用者を選び直すときの、端末の側の手順 | [ADR-0007](../adr/0007-delivery-registry.md) | 「出力ポート」「ハンドラー」の「配信の接続」、「クライアント」の「状態と手順」 |
| 道具の設定と、ターゲットとスクリプトの名前 | [ADR-0008](../adr/0008-check-and-test-tools.md) | 「検査とテスト」 |
| Compose のファイルの内容、ポートの番号、命令 | [ADR-0009](../adr/0009-dev-environment.md) | 「開発環境」 |

## 配置

リポジトリの配置は、次の通りとします。

```
compose.yaml                 アプリと、検査のための、コンテナの定義
Dockerfile                   クライアントのビルド、サーバーのビルド、実行用、E2Eテスト用の、各段
Makefile                     1つの手順(WS-36)と、確認の手段ごとのターゲット
scripts/
  check-external-refs.sh     配布物が、外部のオリジンを指していないことの確認(WS-28)
server/                      サーバー(Go のモジュールの根)
  go.mod、go.sum
  .go-arch-lint.yml          構造の検査の設定
  .golangci.yml              静的な検査の設定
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
e2e/                         E2Eテスト(Playwright)
```

- サーバーを、`server/` の下に置くのは、Go の道具が、クライアントの依存物の置き場所(`client/node_modules`)を、走査しないようにするためである。`server/` から見た、パッケージの配置は、[ADR-0003](../adr/0003-layer-composition.md) の案の通りである。
- モジュールの名前は、実装の時点で、リポジトリの場所に合わせて定める。
- 出力側のアダプターは、出力ポートごとに、パッケージを分ける。固定ユーザーのアダプターを、保管のアダプターと分けるのは、仮実装の箇所を、パッケージの単位で示し(WS-22)、フェーズ1で、パッケージごと置き換えるためである。

実行時の構成は、1つのプロセスです([ADR-0009](../adr/0009-dev-environment.md))。サーバーが、クライアントの配布物、操作の要求、配信の接続を、1つのポートで受け付けます。

## サーバーのパッケージ

層と、`import` してよいものは、[ADR-0003](../adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」の表の通りです。パッケージへの割り当ては、次の通りです。

| パッケージ | 層 | `import` してよい、サーバーの中のパッケージ | 使ってよい外部の依存物 |
|---|---|---|---|
| `internal/domain` | ドメイン | なし | なし |
| `internal/usecase/inport` | 入力ポート | なし | なし |
| `internal/usecase/outport` | 出力ポート | `domain` | なし |
| `internal/usecase` | ユースケース | `domain`、`inport`、`outport` | なし |
| `internal/adapter/httpapi` | アダプター(入力側) | `inport` | `github.com/coder/websocket` |
| `internal/adapter/sqlitestore` | アダプター(出力側) | `outport`、`domain` | `modernc.org/sqlite` |
| `internal/adapter/memdelivery` | アダプター(出力側) | `outport`、`domain` | なし |
| `internal/adapter/fixeduser` | アダプター(出力側) | `outport`、`domain` | なし |
| `cmd/server` | 組み立て | すべて | なし(ドライバは、保管のアダプターが、読み込む) |

本スライスのフローが通過する境界と、境界に置くものは、次の通りです。これ以外の、境界のインターフェイスとデータ構造は、置きません(WS-35)。

| 境界 | インターフェイス | データ構造 |
|---|---|---|
| ハンドラーと、ユースケースの間(入力ポート) | 操作ごとの口(`inport.ListUsers`、`inport.SendMessage`、`inport.ReadHistory`、`inport.Subscribe`)。`inport.DeliverySink`(入力ポートが定義する、端末へ届ける口) | 操作ごとの入力(`SendMessageInput`、`ReadHistoryInput`、`SubscribeInput`)、結果(`MessageOutput`、`UserOutput`)、拒否(`RejectedError`) |
| ユースケースと、出力側のアダプターの間(出力ポート) | `outport.UserDirectory`、`outport.MessageStore`、`outport.DeliveryRegistry`、`outport.MessageSink`(出力ポートが定義する、端末へ届ける口) | なし(ドメインの型を、そのまま使う) |

ハンドラーが呼ぶ口は、入力ポートに、操作ごとのインターフェイスとして定義します。ハンドラーは、ユースケースの型ではなく、このインターフェイスを、組み立てから受け取り、サーバーの中のパッケージは、`inport` だけを `import` します([ADR-0003](../adr/0003-layer-composition.md)「理由」の「入力側の依存を、入力ポートに限る理由」)。

- ハンドラーのパッケージには、呼ぶ口としてのインターフェイスを、定義しない。組み立てが、そこへ、出力側のアダプターを渡す経路([ADR-0003](../adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」)を、書かないためである。
- ハンドラーのテストでは、入力ポートを、テストの中に書いた、偽の実装に替える(「テストの割り当て」)。

## ドメイン

`internal/domain` に、次を置きます。標準ライブラリのうち、文字と時刻の型のためのもの(`unicode`、`unicode/utf8`、`strings`、`time`、`errors`、`regexp` など)だけを使います。

| 型 | 内容 |
|---|---|
| `UserID` | 利用者のID。文字列 |
| `User` | 利用者。`ID` と、表示名(`DisplayName`)を持つ |
| `Pair` | 1on1会話の2人。順序を持たない。`NewPair(a, b)` は、2つのIDを、決まった順に並べ直して保持するため、同じ2人からは、どちらを先に渡しても、同じ値になる(WS-06、WS-D8)。`a` と `b` が同じ場合は、`ErrSelfPair` を返す(WS-07)。`Has(u)`、`Other(u)` を持つ |
| `SendID` | 送信の識別子。`NewSendID(raw)` が、形式を検証し、正しくない場合は、`ErrSendIDInvalid` を返す |
| `Body` | 検証を通った本文。`NewBody(raw)` が、改行を揃えて、検証する(WS-D4) |
| `Draft` | 保管する前のメッセージ。`Pair`、送信者(`Sender`)、`Body`、`SendID` を持つ |
| `Message` | 保管したメッセージ。`Draft` の項目に加えて、保管した順の位置(`Position`)と、送信の日時(`SentAt`)を持つ |

- **利用者のID**: 固定ユーザーのIDには、識別名(`alice`、`bob`、`carol`)を、そのまま使う。`User` に、識別名の項目は、置かない。本スライスに、識別名を、IDとは別に使うフローが、ないためである。フェーズ1で、識別名を変えられるようにする(UC-05)ときに、IDと、識別名を分ける。
- **送信の識別子の形式**: UUID の文字列の形(16進の小文字と、ハイフンからなる、36文字。`xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`)とする。版と、変種の桁は、確かめない。
  - この形にするのは、ブラウザの標準の機能で、端末ごとに、重複しない値を作れるためである。長さが決まっているため、保管と、ログに、上限のない値が入らない。
  - 大文字を受け付けないのは、同じ送信が、表記の違いで、別の送信にならないようにするためである。
- **保管した順の位置**: 会話ごとの、1から始まる連番とする。保管のアダプターが、保管の時点で、決める。
  - 会話ごとの連番にするのは、端末に見せる位置から、ほかの会話の送信の量を、推し量れない形にするためである([ADR-0005](../adr/0005-communication.md)「帰結」)。
  - 端末は、相手と、位置の組で、メッセージを見分ける。メッセージに、これとは別のIDを、持たせない。
- **送信の日時**: 保管のアダプターが、保管の時点で、決める(WS-D3)。ドメインでは、Go の時刻の型(`time.Time`)で持つ。
- **本文の検証**: `NewBody` は、次の順で行う。規則の内容は、WS-D4 の通りである。
  1. 改行を揃える(CRLF と、単独の CR を、LF に置き換える)。
  2. 使えない文字を含む場合(文字列として正しくない並びを含む)は、`ErrBodyInvalidChar` を返す。
  3. 空白、改行、幅のない文字だけからなる場合(長さが0の場合を含む)は、`ErrBodyEmpty` を返す。
  4. 符号位置の数が、4,000 を超える場合は、`ErrBodyTooLong` を返す。
  - 複数の理由に当たる本文は、この順で、最初に当たった理由で拒否する。空を、長さより先に確かめるのは、4,000 を超える数の空白だけからなる本文を、「空である」と示すためである。使えない文字を、最初に確かめるのは、正しくない並びを含む文字列は、符号位置を数えられないためである。
  - 順序は、仕様に定めがなく、本書で定める(「開発者の確認が要る点」)。
- **保管からの再現**: 保管のアダプターは、保管した値から、`Message` を組み立て直す。このとき、本文と、送信の識別子の検証を、やり直さない。規則を改めた後も、保管済みのメッセージを、読めるようにするためである。検証を通らない値から、`Body` を作る経路は、保管からの再現に限る。この点は、機械的に検査されないため、レビューで確かめる。

## 出力ポート

`internal/usecase/outport` に、次の4つのインターフェイスを置きます。

```go
// 利用者を引く。本スライスでは、固定ユーザー(WS-T1)が、背後にある。
type UserDirectory interface {
	// 見つからない場合は、found が false になる。
	Find(ctx context.Context, id domain.UserID) (user domain.User, found bool, err error)
	// すべての利用者を返す。仮実装(WS-T2、WS-T3)のための操作であり、フェーズ1で取り除く。
	List(ctx context.Context) ([]domain.User, error)
}

// メッセージと、会話を保管する。
type MessageStore interface {
	// 送信者と、送信の識別子が同じメッセージを、既に保管していれば、返す(WS-D2)。
	FindBySend(ctx context.Context, sender domain.UserID, sendID domain.SendID) (msg domain.Message, found bool, err error)
	// 会話がなければ成立させ、メッセージを保管する。1つのトランザクションで行う。
	// 同じ送信を、既に保管していた場合は、新たに保管せず、最初に保管したメッセージを返し、created は false になる。
	Save(ctx context.Context, draft domain.Draft) (msg domain.Message, created bool, err error)
	// 会話の、最新のメッセージから遡って、limit 件までを、会話の順序(古いものが先)で返す。
	// 会話が成立していない場合は、空を返す。
	Latest(ctx context.Context, pair domain.Pair, limit int) ([]domain.Message, error)
}

// 出力ポートが定義する、端末へ届ける口。ユースケースが実装する。呼び出した側を、待たせない。
type MessageSink interface {
	Deliver(msg domain.Message)
}

// 配信の宛先を保持し、届ける。
type DeliveryRegistry interface {
	// 口を、利用者に結び付けて、登録する。戻り値の関数は、登録を解除する。何度呼んでもよい。
	Register(user domain.UserID, sink MessageSink) (unregister func())
	// 宛先の利用者に結び付いた、すべての口へ、メッセージを渡す。
	Deliver(recipients []domain.UserID, msg domain.Message)
}
```

- `FindBySend` と `Save` の両方が要るのは、同じ送信かどうかを、相手と本文を検証する前に、判定するためである(WS-D2)。`Save` が、同じ送信を見分けるのは、2つの要求が、ほぼ同時に届き、どちらも、`FindBySend` で見つからなかった場合のためである([ADR-0006](../adr/0006-message-store.md)「同時の書き込み」)。
- `Save` の `created` は、配信するかどうかを、ユースケースが決めるために返す。
- `DeliveryRegistry` の操作は、失敗を返さない。届けられなかった場合の扱いは、口と、接続を持つハンドラーが行うためである([ADR-0007](../adr/0007-delivery-registry.md)「配信の失敗」)。

## 入力ポート

`internal/usecase/inport` に、ハンドラーが呼ぶ口、配信でハンドラーが実装する口と、受け渡すデータ構造を置きます。サーバーの中のパッケージを、`import` しません。手順を、置きません。

### 呼ぶ口

操作ごとに、インターフェイスを1つ置きます。ユースケースが、実装します(「ユースケース」)。

```go
type ListUsers interface {
	Execute(ctx context.Context) ([]UserOutput, error)
}
type SendMessage interface {
	Execute(ctx context.Context, in SendMessageInput) (MessageOutput, error)
}
type ReadHistory interface {
	Execute(ctx context.Context, in ReadHistoryInput) ([]MessageOutput, error)
}
type Subscribe interface {
	// sink を、操作している利用者の、配信の宛先として登録する。戻り値の関数は、登録を解除する。何度呼んでもよい。
	Execute(ctx context.Context, in SubscribeInput, sink DeliverySink) (cancel func(), err error)
}
```

- 操作ごとに分けるのは、ユースケースの型と、1対1に対応させ、仮実装の操作(`ListUsers`)を、フェーズ1で、口ごと取り除くためである。
- どのメソッドも、引数か戻り値に、入力ポートが定義する型を含む。入力ポートを `import` できないパッケージが、口を実装できないようにするためである([ADR-0003](../adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」)。
- 登録の解除は、関数で返す。`outport.DeliveryRegistry.Register` の戻り値と、同じ形であり、解除のための型を、入力ポートに置かずに済む。

### データ構造

```go
// 入力。Identity は、端末が示した、仮の身元である(WS-D7)。
type SendMessageInput struct {
	Identity  string
	PartnerID string
	SendID    string
	Body      string
}
type ReadHistoryInput struct {
	Identity  string
	PartnerID string
}
type SubscribeInput struct {
	Identity string
}

// 結果。
type UserOutput struct {
	ID          string
	DisplayName string
}
type MessageOutput struct {
	PartnerID string    // この結果を受け取る利用者から見た、会話の相手
	Position  int64     // 保管した順の位置
	SenderID  string
	Body      string
	SentAt    time.Time
	SendID    string    // 受け取る利用者が、送信者である場合にだけ、入れる。そのほかは、空
}

// 入力ポートが定義する、端末へ届ける口。ハンドラーが、配信の接続ごとに実装する。呼び出した側を、待たせない。
type DeliverySink interface {
	Deliver(out MessageOutput)
}
```

- `MessageOutput` は、送信の完了の応答、履歴、配信の、3つで使う。3つとも、同じメッセージを、端末へ渡すためである。
- `MessageOutput` は、受け取る利用者から見た形に、ユースケースが変換する。会話を、相手で指定すること(WS-D8)に合わせ、端末が、届いたメッセージの会話を、相手のIDだけで見分けられるようにする。
- `SendID` を、送信者に渡す場合に限るのは、完了の応答と、配信を、突き合わせるのに使うのが、送信者の端末だけであるためである([ADR-0005](../adr/0005-communication.md)「帰結」)。
- `MessageOutput` に、送信者の表示名は、含めない。端末は、送信者のIDから、利用者の一覧(`ListUsers` の結果)を引いて、表示名を示す。含めない理由は、「開発者の確認が要る点」に書く。
- 入力ポートは、ドメインと出力ポートを `import` できないため、項目に、それらの型を使えない([ADR-0003](../adr/0003-layer-composition.md)「内側の型を、外側に見せる範囲」)。IDは、文字列で受け渡す。型を定めない項目(`any` など)は、置かない。

### 拒否と、処理の失敗

ユースケースは、拒否を、`inport.RejectedError`(理由を持つ、エラーの型)で返します。型と、理由の値は、入力ポートが定義します。ドメインのエラーは、ユースケースが、理由に変換します。そのほかのエラーは、すべて、処理の失敗です。

| 理由(`Reason`) | 当たる場合 | 基準 |
|---|---|---|
| `ReasonIdentity` | 仮の身元がない。固定ユーザーでない | WS-21 |
| `ReasonSendID` | 送信の識別子の形式が、正しくない | WS-D2 |
| `ReasonPartnerIsSelf` | 自分自身を、相手に指定した | WS-07、WS-17 |
| `ReasonPartnerNotFound` | 相手が、存在しない | WS-09、WS-17 |
| `ReasonBodyInvalidChar` | 本文が、使えない文字を含む | WS-08 |
| `ReasonBodyEmpty` | 本文が、空である | WS-08 |
| `ReasonBodyTooLong` | 本文が、長さの上限を超える | WS-08 |

## ユースケース

`internal/usecase` に、操作ごとに、型を1つ置きます。それぞれが、入力ポートの口を1つ実装し、使う出力ポートだけを受け取ります。

| 型 | 実装する口 | 操作 | 使う出力ポート | フロー |
|---|---|---|---|---|
| `ListUsers` | `inport.ListUsers` | 固定ユーザーの一覧を返す | `UserDirectory` | WS-T2、WS-T3(仮実装) |
| `SendMessage` | `inport.SendMessage` | メッセージを送る | `UserDirectory`、`MessageStore`、`DeliveryRegistry` | UC-09 |
| `ReadHistory` | `inport.ReadHistory` | 会話を開いて、履歴を読む | `UserDirectory`、`MessageStore` | UC-11 |
| `Subscribe` | `inport.Subscribe` | 配信を受け始める | `UserDirectory`、`DeliveryRegistry` | UC-09 基本フロー 3、UC-11 A1 |

- 操作ごとの型にするのは、操作が使う出力ポートを、型の定義から読めるようにするためと、仮実装の操作(`ListUsers`)を、フェーズ1で、型ごと取り除くためである。
- 型が、口を実装していることは、ユースケースのパッケージの中で、コンパイルの時点で確かめる(`var _ inport.SendMessage = (*SendMessage)(nil)` の形)。

### 手順

操作している利用者の決定と、会話の決定は、操作に共通の手順とし、ユースケースのパッケージの中の、公開しない関数にします。

- **操作している利用者の決定**(WS-D7): `Identity` を、利用者のIDとして、`UserDirectory.Find` で引く。空である場合と、見つからない場合は、`ReasonIdentity` で拒否する。引けなかった場合(出力ポートが、エラーを返した)は、処理の失敗とし、操作を行わない(WS-27)。
- **会話の決定**(WS-D8): 操作している利用者と、`PartnerID` から、`domain.NewPair` で、2人を決める。自分自身である場合は、`ReasonPartnerIsSelf` で拒否する。続けて、相手を、`UserDirectory.Find` で引き、見つからない場合は、`ReasonPartnerNotFound` で拒否する。送信と、履歴の取得は、この同じ関数を通るため、同じ理由で拒否する(WS-17)。

**`SendMessage`** は、次の順で行います。順序は、WS-D2 が定めるものです。相手と本文の間の順序は、本書で定めます(「開発者の確認が要る点」)。

1. 操作している利用者を決める。
2. 送信の識別子の形式を検証する(`domain.NewSendID`)。
3. 同じ送信を、既に保管しているかを確かめる(`MessageStore.FindBySend`)。保管している場合は、そのメッセージを、結果として返して、終わる。相手と本文は、検証しない。配信も、行わない。
4. 会話を決める。
5. 本文を検証する(`domain.NewBody`)。
6. 保管する(`MessageStore.Save`)。失敗した場合は、処理の失敗として返し、配信を行わない(WS-27)。
7. `created` が true の場合に、会話の2人を宛先として、配信する(`DeliveryRegistry.Deliver`)。宛先は、`Pair` の2人であり、ほかの利用者を含めない(WS-31)。送信者を含めるのは、送信者の、ほかの端末に届けるためである(WS-D5)。
8. メッセージを、送信者から見た `MessageOutput` に変換して、返す。

- 手順3と、手順7の `created` によって、送り直しでは、配信を行わない。最初の送信で、配信しているためである。最初の送信の配信が、端末に届かなかった場合は、会話を開いたときに、履歴として読める(WS-D6)。
- 配信は、保管を終えた後、応答を返す前に行う。口は、呼び出した側を待たせないため、配信が、応答を遅らせることは、ない。

**`ReadHistory`** は、操作している利用者を決め、会話を決め、`MessageStore.Latest` を、件数50で呼び、結果を、操作している利用者から見た `MessageOutput` に変換して返します。件数の50は、ユースケースの定数とします(仕様「値」)。会話が成立していない場合は、空の結果を返します。会話は、成立させません(WS-05)。

**`ListUsers`** は、`UserDirectory.List` の結果を、`UserOutput` に詰め替えて返します。仮の身元を、求めません(仕様「拒否と、送信の失敗」の、利用者を選ぶための操作)。相手の候補(WS-T3)は、クライアントが、この結果から、自分を除いて示します。相手の候補のための操作を、別に置かないのは、どちらも、固定ユーザーの一覧であり、フェーズ1で、ともに取り除くためです。自分自身を相手とする操作は、サーバーが拒否します(WS-07、WS-17)。

**`Subscribe`** は、操作している利用者を決め、ハンドラーの口(`inport.DeliverySink`)を、出力ポートの口(`outport.MessageSink`)に包んで、`DeliveryRegistry.Register` で登録し、解除の関数を返します。

- 包む口は、ユースケースの中の、公開しない型とする。登録した利用者を、覚えておく。`Deliver` は、メッセージの会話の2人に、その利用者が含まれない場合は、何もしない(AC-6)。含まれる場合は、その利用者から見た `MessageOutput` に変換して、ハンドラーの口へ渡す。
- 宛先の絞り込みは、`SendMessage` の手順7が行う。包む口での確認は、届ける時点の、最後の確認である(R-4)。
- ハンドラーは、接続が切れた、または、届けられなくなったときに、解除の関数を呼ぶ。登録の解除は、ユースケースが返した関数を通して行われ、ハンドラーは、配信のアダプターを、直接は呼ばない([ADR-0007](../adr/0007-delivery-registry.md)「登録の経路」)。

パススルーに当たるかどうか(`ListUsers`、`Subscribe`)と、境界要素の数は、スライスの完了時に数えます([ADR-0010](../adr/0010-observation-record.md)「スライスの完了時に数えるもの」)。

## 保管のアダプター

`internal/adapter/sqlitestore` が、`outport.MessageStore` を実装します。SQL と、SQLite に固有の記述は、このパッケージの外に出しません。

### 表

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

- `conversations` の `user_low`、`user_high` は、`Pair` が並べ直した順の、2人のIDである。2人の組の、重複を許さない制約が、同じ2人の間の会話を、1つにする(WS-06)。`id` は、このアダプターの中だけで使い、外に出さない。
- `messages` の主キー(会話と、位置)が、会話の順序を定め、最新から、件数を限って取得するための索引になる(WS-15、PERF-2)。
- 送信者と、送信の識別子の組の、重複を許さない制約が、同じ送信を、1つにする(WS-11)。
- **送信の日時を保管する形**: `sent_at_ms` に、協定世界時の、1970-01-01 00:00:00 からの経過を、ミリ秒の整数で保管する。時刻の基準に依らない時点である(WS-D3、R-7)。整数にするのは、文字列の書式と、その解釈の違いを、持ち込まないためである。
- 利用者の表は、置かない。固定ユーザーは、保管しない(「固定ユーザーのアダプター」)。
- 表は、起動時に、なければ作る([ADR-0006](../adr/0006-message-store.md)「表の作成」)。

### 接続の指定

保管の場所は、組み立てから、文字列で受け取ります(「組み立てと、起動時の指定」)。

| 保管の場所 | 接続の指定 |
|---|---|
| ファイルの場所 | 接続の数を、制限しない。接続ごとに、書き込みを待つ時間(5秒)と、外部キーの強制を指定する。トランザクションは、書き込みとして始める指定にする |
| `:memory:` | インメモリデータベース。接続を、1つにする。その接続を、閉じさせない(閉じると、保管データが消えるため)。そのほかの指定は、ファイルと同じにする |

- 書き込みを待つ時間を、5秒とするのは、端末が、送信の完了を待つ時間(10秒)より短くし、待ちが尽きた場合に、処理の失敗の応答が、端末の待ちより先に、届くようにするためである。この値を、設定で変えられるようには、しない。
- 記録の方式(ジャーナル)と、書き込みの同期の指定は、SQLite の既定のままとする。
- 指定は、接続の指定(DSN)に含め、接続のたびに効くようにする。ドライバでの書き方は、実装の工程で確かめる(「実装の工程で確かめること」)。
- 読み取りは、行を読み終えて、閉じてから、次の問い合わせを行う。行を読んでいる途中で、別の問い合わせを行う記述は、接続が1つのときに、止まるためである([ADR-0006](../adr/0006-message-store.md)「帰結」)。

### 手順

値は、すべて、プレースホルダーで渡します(WS-24)。

**`Save`** は、1つのトランザクションで、次を行います。

1. 会話を入れる。2人の組の制約に当たった場合は、何もしない(`ON CONFLICT DO NOTHING`)。続けて、2人の組で、会話の `id` を引く。
2. その会話の、最も大きい位置に、1を足して、次の位置を決める。メッセージがない場合は、1とする。
3. 現在の時刻を取り、ミリ秒に丸めて、送信の日時とする。
4. メッセージを入れる。送信者と、送信の識別子の組の制約に当たった場合は、何もしない。
5. 入った行が、1行の場合は、コミットし、`created` を true として、メッセージを返す。0行の場合は、トランザクションを取り消し(手順1で入れた会話を、残さないため)、`FindBySend` と同じ問い合わせで、最初に保管したメッセージを引いて、`created` を false として返す。

- 手順2が、位置を、重複なく決められるのは、トランザクションを、書き込みとして始めるため、書き込みが、1つずつ順に行われるためである。主キーの制約が、手順の誤りに対する保証になる。
- 途中で失敗した場合は、トランザクションを取り消して、エラーを返す。会話だけが残ることは、ない(WS-27)。
- 送信の日時を、トランザクションの中で取るのは、位置の順と、日時の順が、食い違わないようにするためである。

**`FindBySend`** は、送信者と、送信の識別子で、メッセージを引き、会話の2人を、あわせて引きます。

**`Latest`** は、2人の組で、会話を引き、位置の大きい順に、`limit` 件までを取得し、並びを逆にして返します。

## 配信のアダプター

`internal/adapter/memdelivery` が、`outport.DeliveryRegistry` を実装します。

- 利用者のIDごとに、登録された口の集まりを、プロセスのメモリに持つ。排他の仕組み(読み取りと書き込みを分けるロック)で守る。
- `Register` は、口を加え、解除の関数を返す。解除の関数は、その口だけを取り除く。同じ利用者の、ほかの端末の口は、残る。
- `Deliver` は、ロックの中で、宛先の利用者の口を集め、ロックを放してから、それぞれの口へ、メッセージを渡す。ロックを持ったまま、口を呼ばないのは、口の中から、解除が呼ばれても、止まらないようにするためである。
- 通信方式を知らず、メッセージを、通信の形に直さない([ADR-0007](../adr/0007-delivery-registry.md)「配信の経路」)。

## 固定ユーザーのアダプター

`internal/adapter/fixeduser` が、`outport.UserDirectory` を実装します。仮実装です(WS-T1)。

- 3人の固定ユーザー(仕様「仮実装」の表)を、コードの中の定数として持つ。保管先には、置かない。
- `Find` は、IDが一致する固定ユーザーを返す。`List` は、3人を、決まった順(alice、bob、carol)で返す。

## ハンドラー

`internal/adapter/httpapi` が、端末からの要求を受けます。経路の振り分けは、標準ライブラリ(`net/http`)で行います。入力ポートの、4つの口を、組み立てから受け取り、ユースケースを、口を通して呼びます。

### 経路

| 要求 | 内容 | 仮の身元 | 呼ぶ入力ポート |
|---|---|---|---|
| `GET /api/users` | 固定ユーザーの一覧 | 要らない | `ListUsers` |
| `GET /api/partners/{partner}/messages` | 会話を開いて、履歴を取得する | 要る | `ReadHistory` |
| `POST /api/partners/{partner}/messages` | メッセージを送る | 要る | `SendMessage` |
| `GET /api/stream` | 配信の接続(WebSocket)を開く | 要る | `Subscribe` |
| `/api/` で始まる、上のどれにも当たらない要求 | 拒否する | — | — |
| そのほか | クライアントの配布物を返す | 要らない | なし([ADR-0001](../adr/0001-layering-scope.md)) |

- 会話は、経路の中の、相手のID(`{partner}`)で指定する(WS-D8)。
- 状態を変える操作(送信)は、`POST` でだけ受け付ける([ADR-0005](../adr/0005-communication.md)「送信元の確認」)。
- 配布物は、組み立てから受け取った、ファイルの置き場所から返す。

### 仮の身元

- **操作の要求**: 要求のヘッダー `X-Provisional-User` に、選んだ固定ユーザーのIDを入れる。
- **配信の接続の要求**: 問い合わせの引数 `user` に入れる。ブラウザは、WebSocket の接続の要求に、ヘッダーを加えられないためである。
- ハンドラーは、値を取り出して、そのまま、入力の `Identity` に入れる。値が、固定ユーザーのものであるかは、ユースケースが確かめる(WS-D7)。
- 選定の条件(仕様「決定が要る事項」)は、次の通り満たす。
  - 秘密を要しない。値は、固定ユーザーのIDである。
  - フェーズ1で、認証に置き換えるときに、変えるのは、ハンドラーが、要求から、身元を示す値を取り出す箇所と、ユースケースの、操作している利用者の決定である。認可の判定(会話の決定、宛先の絞り込み)は、操作している利用者だけに依るため、変えない。
- Cookie を使わないのは、同じブラウザの、別の端末で、別の固定ユーザーを選べるようにするためである(WS-T2)。Cookie は、同じブラウザの端末の間で、共有される。

### データの形

データは、JSON で受け渡します。

| 対象 | 形 |
|---|---|
| 送信の要求の本体 | `{"sendId": "…", "body": "…"}` |
| 利用者 | `{"id": "alice", "displayName": "アリス"}` |
| メッセージ | `{"partnerId": "bob", "position": 12, "senderId": "alice", "body": "…", "sentAt": "2026-12-10T04:05:06.123Z", "sendId": "…"}`。`sendId` は、空の場合に、項目ごと省く |
| 一覧の応答 | `{"users": [利用者, …]}` |
| 履歴の応答 | `{"messages": [メッセージ, …]}`。会話の順序(古いものが先) |
| 送信の完了の応答 | `{"message": メッセージ}` |
| 配信(WebSocket の、文字のメッセージ1つ) | `{"type": "message", "message": メッセージ}` |
| 拒否と、処理の失敗の応答 | `{"error": "符号"}` |

- `sentAt` は、協定世界時の、RFC 3339 の形(ミリ秒まで)とする。端末が、ブラウザの時刻の基準に直して示す(WS-D3)。
- 配信に、`type` を置くのは、端末が、知らない種類のメッセージを、読み飛ばせるようにするためである。本スライスの種類は、`message` だけである。
- 送信の要求は、本体の大きさを、65,536 バイトまで、読む。4,000 文字の本文は、JSON の、どの表記でも、これに収まる(1つの符号位置が、最も長い表記で、12バイトである)。
- 送信の要求の本体は、次を確かめてから、ユースケースに渡す。
  - 本体が、UTF-8 として正しい。JSON の変換の前に、確かめる。標準ライブラリの JSON の変換は、正しくない並びを、エラーにせず、別の文字(U+FFFD)に置き換えるためである。置き換わると、文字列として正しくない並びを含む本文(WS-D4)が、検証を通って、保管される。
  - JSON の文字列の表記(`\uXXXX`)に、対にならないサロゲートがない。同じ理由による。確かめ方は、「開発者の確認が要る点」に書く。
  - `sendId` と `body` が、文字列である。

### 応答の種類

| 場合 | 状態コード | 符号 |
|---|---|---|
| 成功 | 200 | — |
| 要求の形が正しくない(JSON として読めない、項目がない、UTF-8 として正しくない、`ReasonSendID`) | 400 | `invalid_request` |
| `ReasonIdentity` | 401 | `identity_invalid` |
| 送信元の確認で拒否した(Host、別のオリジン) | 403 | `forbidden` |
| `ReasonPartnerNotFound` | 404 | `partner_not_found` |
| `/api/` の下の、経路に当たらない要求 | 404 | `not_found` |
| 要求の本体が、大きすぎる | 413 | `request_too_large` |
| `ReasonPartnerIsSelf` | 422 | `partner_is_self` |
| `ReasonBodyInvalidChar`、`ReasonBodyEmpty`、`ReasonBodyTooLong` | 422 | `body_invalid_char`、`body_empty`、`body_too_long` |
| 処理の失敗(ユースケースが、拒否でないエラーを返した。処理の途中で、異常が起きた) | 500 | `internal` |

- 拒否と、処理の失敗の応答の本体は、上の符号だけである。エラーの文面、コード上の位置、保管先の構造、依存物の名前と版を、含めない(WS-26)。理由から、状態コードと符号への対応は、ハンドラーの、1つの関数に置く。
- 送信と、履歴の取得は、相手についての拒否を、同じ状態コードと、同じ本体で返す(WS-17)。
- 別のオリジンからの利用を許可する応答(CORS の許可)は、どの応答にも、付けない([ADR-0005](../adr/0005-communication.md)「同じオリジン」)。
- 処理の途中の異常(パニック)は、要求ごとに受け止め、500 の応答を返す。サーバーは、止めない(WS-27)。

### 送信元の確認

すべての要求(配布物、操作、配信の接続)を、次の順で確かめます([ADR-0005](../adr/0005-communication.md)「送信元の確認」)。

1. **Host**: 要求が宛てた名前(Host から、ポートの番号を除き、小文字に揃えたもの)が、受け付ける名前の、どれとも一致しない場合は、拒否する。
2. **別のオリジン**: 標準ライブラリの `CrossOriginProtection` を、すべての経路に掛ける。状態を変えない要求は、この確認を通る。拒否のときの応答は、上の表の形に替える。
3. **配信の接続**: WebSocket のライブラリの、接続を受け付ける処理が、既定の動作で、別のオリジンからの要求を拒否する。オリジンを許す指定は、加えない。

### 配信の接続

`GET /api/stream` は、次の順で行います。

1. 端末へ届ける口(`inport.DeliverySink` の実装)を作る。口は、大きさ64の待ち行列を持つ。
2. `Subscribe` を呼ぶ。拒否された場合は、接続を受け付けずに、「応答の種類」の通りに応答する(WS-21)。
3. 接続を受け付ける。受け付けられなかった場合は、解除の関数を呼んで、終わる。
4. 接続が閉じたことを知るために、読み取りを、ライブラリに任せる(本スライスでは、端末からサーバーへの向きに、データを送らない)。
5. 待ち行列から、メッセージを取り出し、「データの形」の通りに直して、接続へ書き込む。接続が閉じるか、書き込みに失敗するか、待ち行列があふれるまで、繰り返す。
6. 終わるときに、解除の関数を呼び、接続を閉じる。

- **口の `Deliver`**: 待ち行列に入れる。待たない。待ち行列が、いっぱいの場合は、その端末への配信を、やめる(手順5を終わらせ、手順6へ進む)。入らなかったメッセージと、待ち行列に残ったメッセージは、その端末に、届かない。端末は、会話を開き直すと、履歴として読める(WS-D6)。
- **大きさを64とする理由**: 想定規模の、通常のやり取りでは、いっぱいにならず、書き込みが進まない接続が、メモリに持つ量に、上限(メッセージ64件)を置ける値として、置く(AIの見立て。計測は、していない)。
- **書き込みを待つ時間**: 1件の書き込みは、10秒までとする。超えた場合は、失敗として扱う。
- 1つの端末の待ちが、送信の応答と、ほかの端末への配信を、止めることは、ない([ADR-0007](../adr/0007-delivery-registry.md)「配信の失敗」)。
- サーバーを停止するときは、開いている配信の接続を閉じる。

### ログ

ログは、標準ライブラリ(`log/slog`)で、標準出力に書きます。書くのは、ハンドラーと、組み立てです。

- 書く出来事は、起動と停止、処理の失敗(500 の応答。エラーの文面と、経路の名前を添える)とする。出来事の記録(OPS-3)は、フェーズ1から適用する(WS-D9)。
- メッセージの本文を、ログに書かない(WS-33)。要求の本体と、入力のデータ構造を、そのまま、ログに渡さない。エラーの文面に、本文を含めない(ドメイン、ユースケース、アダプターの、すべてのエラーについて)。
- ログの書き込み先は、組み立てが渡す。自動テストでは、書き込み先を、メモリに替えて、内容を確かめる。

## 組み立てと、起動時の指定

`cmd/server` が、部品を生成してつなぎ、サーバーを起動します。生成の順は、固定ユーザーのアダプター、保管のアダプター、配信のアダプター、ユースケース(4つ)、ハンドラーです。ハンドラーには、ユースケースを、入力ポートの口として渡します。入力ポートの口を実装する型を、組み立てには、書きません([ADR-0003](../adr/0003-layer-composition.md)「依存規則と、飛ばし禁止」)。

- 部品を生成してつなぐ処理は、1つの関数(起動時の指定を受け取り、要求を受け付ける口と、後始末の関数を返す)にまとめる。この関数を、ハンドラーから保管までを通す自動テストが、呼ぶ(「テストの割り当て」)。
- 終了の合図(SIGINT、SIGTERM)を受けたら、新しい要求の受け付けをやめ、配信の接続を閉じ、保管先を閉じて、終わる。

起動時の指定は、命令の引数で受け取ります。環境ごとの値を置くファイルは、要りません(SEC-6)。

| 引数 | 内容 | 既定 |
|---|---|---|
| `-addr` | 待ち受けるアドレスと、ポートの番号 | `127.0.0.1:8080` |
| `-db` | 保管の場所。ファイルの場所、または、`:memory:` | なし(必ず指定する) |
| `-static` | クライアントの配布物の置き場所 | なし(必ず指定する) |
| `-allowed-hosts` | 受け付ける名前。コンマで区切る | `localhost,127.0.0.1` |

- `-addr` の既定を、自分自身を指すアドレスにするのは、コンテナの外で、引数なしに起動した場合にも、端末の外から到達できる形にしないためである(WS-D9)。コンテナの中では、`0.0.0.0:8080` を指定し、公開する範囲は、Compose の指定で絞る(「開発環境」)。
- 受け付ける名前は、ポートの番号を含めずに、比べる。E2Eテストでは、ブラウザが、`127.0.0.1` で、サーバーを指すため、既定のままで足りる([ADR-0005](../adr/0005-communication.md)「帰結」)。

## クライアント

`client/` に、1つのページからなるアプリを置きます。責務の分け方は、[ADR-0004](../adr/0004-client.md) の3つです。

```
client/
  index.html
  package.json、package-lock.json、設定のファイル(Vite、TypeScript、Svelte、ESLint、Vitest)
  src/
    main.ts              起動。3つの責務を、つなぐ
    ui/                  表示: 画面の部品(Svelte)
    chat/                状態と手順: Svelte と、ブラウザの通信の機能に依らない TypeScript
    api/                 通信: 操作の要求(fetch)と、配信の受信(WebSocket)
```

- 依存の向きは、`ui` → `chat`、`api` → `chat`(型だけ)、`main.ts` → すべて、とする。`chat` は、`ui` と `api` を `import` しない。`chat` は、通信に求める操作を、TypeScript のインターフェイス(`Transport`)として定義し、`api` が、それを実装する。この向きは、機械的に検査されない([ADR-0001](../adr/0001-layering-scope.md)「帰結」)。
- 経路の切り替え、状態の管理、画面の部品、見た目の、ライブラリは、導入しない([ADR-0004](../adr/0004-client.md))。

### 状態と手順

`chat/` は、1つの端末の状態を持ち、利用者の操作と、通信の結果に応じて、状態を進めます。

```ts
type User = { id: string; displayName: string };
type Message = { partnerId: string; position: number; senderId: string; body: string; sentAt: string; sendId?: string };

// 完了を待っている、または、完了しなかった送信。会話の順序には、含めない(WS-D3)。
type Outgoing = {
  sendId: string;
  body: string;
  status: 'sending' | 'failed' | 'rejected';
  reason?: 'body_empty' | 'body_too_long' | 'body_invalid_char' | 'partner_is_self' | 'partner_not_found' | 'other';
};

type ChatState = {
  users: User[] | 'loading' | 'failed';
  me: User | null;                       // 選んだ利用者(WS-T2)
  partner: User | null;                  // 開いている会話の相手(WS-T3)
  history: 'none' | 'loading' | 'loaded' | 'failed';
  messages: Message[];                   // 開いている会話の、完了したメッセージ。position の昇順
  outgoing: Outgoing[];                  // 送信を求めた順
  inputError: 'body_too_long' | null;    // 送る前に、端末が示す理由
};

// 通信に求める操作。api/ が実装する。
type Result<T> =
  | { kind: 'ok'; value: T }
  | { kind: 'rejected'; reason: string }   // 拒否の応答
  | { kind: 'failed' }                     // 処理の失敗の応答
  | { kind: 'unreachable' };               // 応答を得られなかった
interface Transport {
  listUsers(): Promise<Result<User[]>>;
  readHistory(me: string, partner: string, signal: AbortSignal): Promise<Result<Message[]>>;
  sendMessage(me: string, partner: string, sendId: string, body: string): Promise<Result<Message>>;
  openStream(me: string, onMessage: (m: Message) => void): () => void;   // 戻り値は、接続を閉じる関数
}
```

- 状態は、変わるたびに、新しい値として、表示に知らせる。知らせ方(Svelte の、どの機能で受け取るか)は、実装の時点で、Svelte の現行の版の書き方を確かめて、決める([ADR-0004](../adr/0004-client.md)「確かめたこと、確かめていないこと」)。`chat/` が、Svelte を `import` しない形を、保つ。
- 送信の識別子を作る関数は、外から渡す(起動のときに、ブラウザの標準の機能 `crypto.randomUUID` を渡す)。自動テストで、決まった値に替えるためである。10秒の待ちは、タイマーで行い、自動テストでは、時計を進める([ADR-0008](../adr/0008-check-and-test-tools.md)「テストの割り当て」)。

操作ごとの手順は、次の通りです。

| 操作 | 手順 |
|---|---|
| 起動 | `listUsers` を呼ぶ。得られなかった場合は、`users` を `failed` にする |
| 利用者を選ぶ、選び直す | 開いている配信の接続を閉じる。会話についての状態(`partner`、`history`、`messages`、`outgoing`)を、すべて消す。`me` を替え、新しい利用者で、`openStream` を呼ぶ |
| 相手を選ぶ(同じ相手を、選び直す場合を含む) | 会話についての状態を、すべて消す。`partner` を替え、`history` を `loading` にして、`readHistory` を呼ぶ。10秒のタイマーを始める |
| 送信する | 下の「送信」の通り |
| 送り直す | 下の「送信」の通り |
| 表示を消す | `status` が `failed`、または、`rejected` の `Outgoing` を、取り除く |

- **利用者の選び直し**: 接続を閉じると、サーバーは、前の利用者としての登録を解除する(「配信の接続」の手順6)。端末は、閉じた接続から届いたメッセージを、捨てる。これによって、前の利用者に宛てたメッセージは、選び直した時点から、示されない(WS-31)。
- **古い結果を捨てる**: 利用者、または、相手を替えた後に届いた、替える前の要求の結果は、捨てる。要求を出した時点の、利用者と相手を覚えておき、結果が届いた時点のものと、比べる。
- **履歴**: `ok` の場合は、結果を、`messages` に合わせ(下の「メッセージを合わせる」)、`history` を `loaded` にする。`rejected`、`failed`、`unreachable` の場合と、10秒のうちに、結果が届かない場合は、`history` を `failed` にする(WS-38)。10秒が過ぎたら、要求を取り消す。やり直すための操作は、設けない。
- **配信の接続が切れた場合**: 何もしない。表示も、再接続も、行わない(WS-D6)。

**送信**は、次の通りです。

1. 本文の、符号位置の数が、4,000 を超える場合は、送らずに、`inputError` を `body_too_long` にする。入力欄の内容は、残す。端末が持つ、検証の写しは、これだけである。空と、使えない文字は、サーバーの拒否で示す。正は、サーバーである([ADR-0001](../adr/0001-layering-scope.md)「帰結」)。
2. 送信の識別子を作り、`Outgoing` を、`sending` で加える。`sendMessage` を呼び、10秒のタイマーを始める。
3. 結果に応じて、次の通りとする。

| 結果 | 状態 |
|---|---|
| `ok` | メッセージを、`messages` に合わせ、その `Outgoing` を取り除く(完了) |
| `rejected` | `Outgoing` を、`rejected` にし、理由を入れる。知らない符号は、`other` とする |
| `failed`、`unreachable` | `Outgoing` を、`failed` にする。10秒を待たない(WS-10) |
| 10秒のうちに、結果が届かない | `Outgoing` を、`failed` にする。要求は、取り消さない |

- **送り直す**: `failed` の `Outgoing` を、同じ送信の識別子、同じ本文のまま、`sending` に戻し、`sendMessage` を呼び直す(WS-D2)。
- **遅れて届いた結果**: `failed` にした後に、元の要求の `ok` が届いた場合は、完了として扱う(仕様「拒否と、送信の失敗」)。`rejected` が届いた場合は、`rejected` にする。
- **「接続が切れていると、端末が分かっている」の判定**: 操作の要求ごとに、判定する。要求が、応答を得られずに終わった場合(`unreachable`)を、これに当てる。配信の接続の状態は、判定に使わない。配信の接続が切れていても、操作の要求は、届くことがあるためである([ADR-0005](../adr/0005-communication.md)「帰結」)。

**メッセージを合わせる**(完了の応答、履歴、配信に、共通の手順)は、次の通りです。

- 届いたメッセージの `partnerId` が、開いている会話の相手と違う場合は、捨てる(WS-D5)。相手を選んでいない場合も、捨てる。
- 同じ `position` のメッセージが、既に `messages` にある場合は、加えない。ない場合は、`position` の昇順の位置に加える。届いた順には、依らない(WS-12)。
- 届いたメッセージの `sendId` と同じ `Outgoing` がある場合は、その `Outgoing` を取り除く(完了)。
- これによって、送信の完了の応答と、同じメッセージの配信は、どちらが先に届いても、1つのメッセージとして示される(WS-11、[ADR-0005](../adr/0005-communication.md)「帰結」)。履歴の取得の途中に届いた配信も、同じ手順で合わせる。

### 通信

`api/` が、`Transport` を実装します。

- 操作の要求は、ブラウザの `fetch` で、同じオリジンの、相対の経路へ送る。仮の身元を、ヘッダーに入れる(「仮の身元」)。
- 応答を、`Result` に直す。状態コードが 200 の場合は `ok`、400 番台の場合は `rejected`(符号を、理由とする)、500 番台の場合は `failed`、応答を得られなかった場合(通信の失敗、取り消し)は `unreachable` とする。応答の本体を、読めなかった場合は、`failed` とする。
- 配信の接続は、ブラウザの `WebSocket` で、同じオリジンへ開く。届いたメッセージのうち、`type` が `message` のものを、`onMessage` へ渡す。そのほかは、読み飛ばす。

### 画面

画面は、1つです。上から、次の部分を置きます。

| 部分 | 示すもの | 操作 |
|---|---|---|
| 利用者の選択 | 固定ユーザーの3人。選んでいる利用者 | 1人を選ぶ。選んだ後も、選び直せる(WS-19) |
| 相手の候補 | 自分を除く、固定ユーザー。開いている相手。利用者を選ぶまでは、示さない | 1人を選んで、会話を開く。開いている相手を、もう一度選ぶと、会話を開き直す(WS-20) |
| 会話 | 相手の表示名。メッセージの一覧。相手を選ぶまでは、示さない | — |
| 入力 | 本文の入力欄(複数行)。送信のボタン。相手を選ぶまでは、示さない | 送信する。改行は、Enter キーで入れ、送信は、ボタンで行う |

- **メッセージの一覧**: `messages` を、順に示し、その後に、`outgoing` を、順に示す。
  - メッセージには、送信者の表示名、送信の日時、本文を示す(WS-14)。表示名は、送信者のIDから、`users` を引く。日時は、年月日と、時、分を、ブラウザの時刻の基準で示す(WS-D3)。本文は、改行を、改行として示す(WS-18)。
  - 自分が送ったメッセージは、右に寄せ、相手のメッセージは、左に寄せる。寄せ方のほかに、送信者の表示名でも、見分けられる。
  - `sending` の `Outgoing` は、薄く示し、「送信中」と添える。`failed` は、「送信できませんでした」と、送り直すボタン、消すボタンを添える。`rejected` は、「送信できませんでした」と、理由、消すボタンを添える。
- **状態の表示**:

| 状態 | 表示 |
|---|---|
| `history` が `loaded` で、`messages` と `outgoing` が、ともに空 | 「メッセージは、まだありません」(WS-16) |
| `history` が `failed` | 「履歴を取得できませんでした。会話を開き直してください」(WS-38) |
| `inputError` が `body_too_long`。理由が `body_too_long` | 「本文が、長さの上限(4,000文字)を超えています」 |
| 理由が `body_empty` | 「本文が、空です」 |
| 理由が `body_invalid_char` | 「本文に、使えない文字が含まれています」 |
| 理由が、そのほか | 「送信が、拒否されました」 |
| `users` が `failed` | 「利用者の一覧を取得できませんでした。ページを読み込み直してください」 |

- 文言は、日本語だけで示す(仕様「対象としないもの」)。文言を差し替える仕組みは、作らない。
- 本文と、表示名は、文字として示す機能だけで示す(WS-23、[ADR-0004](../adr/0004-client.md))。
- E2Eテストが、部品を、役割と、表示の名前で探せるように、ボタンと、入力欄に、名前を付ける。

## 仮実装の箇所

仮実装(WS-T1〜WS-T3)は、次の箇所に置きます。実装の完了時に、実装の通りに改めて、アーキテクチャ概要に移します(WS-22)。

| 仮実装 | 箇所 | フェーズ1での置き換え |
|---|---|---|
| WS-T1 固定ユーザー | `internal/adapter/fixeduser`(パッケージの全体)。利用者のIDに、識別名を使うこと(「ドメイン」) | 登録した利用者を保管するアダプターに、替える |
| WS-T2 利用者の選択 | ハンドラーが、要求から、仮の身元を取り出す箇所(「仮の身元」)。ユースケースの、操作している利用者の決定。クライアントの、利用者の選択の部分と、仮の身元を、要求に入れる箇所 | 認証に替える(AC-1)。認可の判定は、変えない |
| WS-T2、WS-T3 利用者の一覧 | `outport.UserDirectory` の `List`。入力ポートの `ListUsers` と、結果の `UserOutput`。ユースケースの `ListUsers`。`GET /api/users`。クライアントの、相手の候補の部分 | UC-08 に替えて、取り除く(AC-7) |

## 開発環境

[ADR-0009](../adr/0009-dev-environment.md) の通り、ビルド、起動、検査、テストを、すべて、コンテナの中で行います。イメージの版は、実装の時点の、最新の安定版を確かめて、固定します。

### イメージ

`Dockerfile` に、次の段を置きます。

| 段 | 内容 |
|---|---|
| クライアントのビルド | Node.js のイメージで、依存物を、ロックファイルの通りに導入し、配布物をビルドする |
| サーバーのビルド | Go のイメージで、C言語の実行環境に依らない実行ファイルをビルドする |
| 実行用 | 実行ファイルと、配布物だけを置く。追加の実行環境は、要らない |
| E2Eテスト用 | Playwright の公式のイメージに、実行ファイル、配布物、`e2e/` を置く |

### Compose

`compose.yaml` に、アプリのサービスと、検査のためのサービスを置きます。検査のためのサービスは、通常の起動(`docker compose up`)では、動かない指定にします。

- **アプリ**: 実行用の段を使う。`-addr 0.0.0.0:8080 -db /data/chat.db -static <配布物の置き場所>` で起動する。
  - ポートは、`127.0.0.1:8080:8080` と指定し、開発者の端末の、自分自身を指すアドレスにだけ、公開する。アドレスを省いた指定は、使わない(WS-D9)。
  - `/data` に、Docker が管理するボリュームを割り当てる(WS-13)。
- **検査のためのサービス**: 道具ごとに、公式のイメージを使う(gitleaks、Go、golangci-lint、go-arch-lint、Node.js、E2Eテスト用の段)。ポートを、端末に公開しない。
- 開発者は、ブラウザで、`http://localhost:8080` を開く。

## 検査とテスト

道具は、[ADR-0008](../adr/0008-check-and-test-tools.md) の通りです。

### 1つの手順

リポジトリの直下の `Makefile` に、次のターゲットを置きます。`make check` が、次を、順に実行します。1つでも失敗すれば、そこで、失敗で終わります(WS-36)。それぞれのターゲットは、`make <ターゲット>` で、単独でも実行できます。

| 順 | ターゲット | 内容 | 基準 |
|---|---|---|---|
| 1 | `secrets` | gitleaks で、作業中のファイルと、リポジトリの履歴を検査する | WS-29 |
| 2 | `lockfiles` | ロックファイル(`server/go.sum`、`client/package-lock.json`、`e2e/package-lock.json`)があることを確かめる | WS-28 |
| 3 | `server-lint` | サーバー: 書式(`gofmt`)、golangci-lint、go-arch-lint | WS-34 |
| 4 | `server-test` | サーバー: 自動テスト(`go test -race ./...`) | — |
| 5 | `client-check` | クライアント: svelte-check、ESLint、自動テスト(Vitest) | — |
| 6 | `build` | イメージをビルドする(クライアントの配布物と、サーバーの実行ファイル) | — |
| 7 | `external-refs` | `scripts/check-external-refs.sh` で、配布物を検査する | WS-28 |
| 8 | `e2e` | E2Eテスト(Playwright) | — |

- **`Makefile`**: `make` は、開発者の端末で動き、それぞれのターゲットが、`docker compose` で、検査のためのサービスを実行する([ADR-0008](../adr/0008-check-and-test-tools.md)、[ADR-0009](../adr/0009-dev-environment.md))。
  - ターゲットは、すべて、ファイルを作らないもの(`.PHONY`)として宣言する。ファイルの更新の時刻による、実行の省略は、使わない。ビルドの省略は、Docker のキャッシュに任せる。
  - `check` は、上の8つを、表の順に、前提として並べる。並行の実行(`-j`)を指定されても、順が変わらないように、`.NOTPARALLEL` を指定する。
  - `external-refs` と `e2e` は、`build` を前提とし、単独で実行しても、ビルドした配布物を対象とする。
  - 起動と停止は、`docker compose` の命令を、そのまま使い、ターゲットを置かない。
- **`check-external-refs.sh`**: 配布物の中の、外部のオリジンを指す参照を探す。HTML と CSS は、読み込みに当たる参照(`src`、`href`、`url()`、`@import`)が、外部を指していないことを確かめる。JavaScript は、`http://`、`https://`、`//` で始まる文字列を、すべて挙げ、スクリプトの中の、許す一覧と比べる。一覧にないものがあれば、失敗とする。許す一覧には、読み込みに使われない文字列(名前空間を表す文字列など)を、実装の時点で、配布物を確かめて、挙げる。
- **`-race`**: 並行の誤りを検出する機能は、cgo と、C言語のコンパイラを要する(2026-12-10 に、<https://go.dev/doc/articles/race_detector> で確かめた)。自動テストは、C言語のコンパイラを含む、Go のイメージで実行する。実行ファイルのビルドは、cgo を無効にして行う([ADR-0006](../adr/0006-message-store.md))。Go の公式のイメージが、コンパイラを含むことは、確かめていない(「実装の工程で確かめること」)。

### 構造の検査の設定

`server/.go-arch-lint.yml` に、「サーバーのパッケージ」の表を、そのまま書きます。形は、次の通りです(2026-12-10 に、公開の設定の説明で、項目の名前を確かめた。動作は、確かめていない)。

```yaml
version: 3
allow:
  depOnAnyVendor: false
components:
  domain:      { in: internal/domain/** }
  inport:      { in: internal/usecase/inport/** }
  outport:     { in: internal/usecase/outport/** }
  usecase:     { in: internal/usecase }
  httpapi:     { in: internal/adapter/httpapi/** }
  sqlitestore: { in: internal/adapter/sqlitestore/** }
  memdelivery: { in: internal/adapter/memdelivery/** }
  fixeduser:   { in: internal/adapter/fixeduser/** }
  main:        { in: cmd/server/** }
vendors:
  websocket: { in: github.com/coder/websocket/** }
  sqlite:    { in: modernc.org/sqlite/** }
deps:
  outport:     { mayDependOn: [domain] }
  usecase:     { mayDependOn: [domain, inport, outport] }
  httpapi:     { mayDependOn: [inport], canUse: [websocket] }
  sqlitestore: { mayDependOn: [outport, domain], canUse: [sqlite] }
  memdelivery: { mayDependOn: [outport, domain] }
  fixeduser:   { mayDependOn: [outport, domain] }
  main:        { anyProjectDeps: true }
```

- `domain` と `inport` は、何も `import` できない部品であり、`deps` に挙げない。挙げない部品が、そう扱われるかは、検出の確認で確かめる(ドメインが、ユースケースを `import` する違反と、入力ポートが、ドメインを `import` する違反)。
- どの部品にも当たらないパッケージを、無視する指定(`ignoreNotFoundComponents`)は、使わない。
- テストのファイルを、検査から除く指定(`excludeFiles`)は、使わない。テストも、同じ規則に従わせる(「テストの割り当て」)。
- 通信と保管に関わる標準ライブラリ(`net/http`、`database/sql`)の制限は、go-arch-lint で書けるかを、検出の確認で確かめる。書けない場合の扱いは、[ADR-0008](../adr/0008-check-and-test-tools.md)「構造の検査」の通りである。
- 検出の確認(WS-34)は、[ADR-0008](../adr/0008-check-and-test-tools.md)「構造の検査」が挙げる違反を、1つずつ書いて行う。

### テストの割り当て

テストの置き場所は、次の通りです。外部の、テストのための依存物は、サーバーには、加えません。

| 置き場所 | 対象 | 保管先 |
|---|---|---|
| `internal/domain` | 本文の検証、2人の組、送信の識別子 | — |
| `internal/usecase` | 手順、判定の順序、拒否、失敗のときの扱い。出力ポートを、テストの中に書いた、偽の実装に替える | — |
| `internal/adapter/sqlitestore` | 保管と取得。同時の書き込み。再起動の後も残ること | インメモリ。同時の書き込みと、再起動は、一時的なファイル([ADR-0006](../adr/0006-message-store.md)) |
| `internal/adapter/memdelivery` | 登録、解除、宛先への配信 | — |
| `internal/adapter/httpapi` | ハンドラーだけで決まる振る舞い。要求の読み取りと検証、仮の身元の取り出し、理由から応答への対応、送信元の確認、処理の失敗のときの応答、配信の接続の、待ち行列と解除。入力ポートを、テストの中に書いた、偽の実装に替える | — |
| `cmd/server` | ハンドラーから保管までを通す。保管、または、配信を要する基準と、部品のつなぎ方を確かめる。組み立ての関数で、サーバーを組み立て、HTTP と WebSocket の要求を送る | インメモリ。テストごとに、新しく作る(WS-37) |
| `client/src/chat` | 状態と手順。`Transport` を、偽の実装に替える | — |
| `e2e/` | ブラウザを通した、アプリ全体。テストごとに、サーバーのプロセスを、`-db :memory:` で起動する | インメモリ |

- ハンドラーのテストは、2つに分ける。ハンドラーだけで決まる振る舞いは、ハンドラーのパッケージに置き、入力ポートを、偽の実装に替えて確かめる。テストのファイルが `import` する、サーバーの中のパッケージは、`inport` だけである([ADR-0003](../adr/0003-layer-composition.md))。保管、または、配信を要する基準と、部品のつなぎ方は、組み立てのパッケージに置き、実際の部品を組み立てて通す([ADR-0008](../adr/0008-check-and-test-tools.md)「テストの割り当て」)。
- E2Eテストは、テストごとに、実行ファイルを、空いているポートの番号で起動し、`GET /api/users` が応答するまで待ってから、始める。終わったら、プロセスを止める。「別々のブラウザ」と、「同じブラウザの2つの端末」の表し方は、[ADR-0008](../adr/0008-check-and-test-tools.md)「テストの割り当て」の通りである。
- 仮実装そのものに対する、異常系のテストは、仕様の基準(WS-19〜WS-21)が求めるものに限る。

受け入れ基準ごとの割り当ては、次の通りです。確認の手段は、仕様「受け入れ基準」の通りです。

| 基準 | テスト |
|---|---|
| WS-01 | `usecase`: 保管の後に配信し、保管に失敗した場合は、完了を返さない。`cmd/server`: 送信の応答の後、履歴に含まれる。E2E: 送信すると、完了したメッセージとして示される |
| WS-02、WS-03 | E2E: 2つのブラウザコンテキスト。1つのコンテキストの、2つのページ。`cmd/server`: 配信の接続に、メッセージが届く |
| WS-04 | E2E: 相手が、アプリを開いていない間と、別の会話を開いている間に、送信する |
| WS-05 | `usecase`: 履歴の取得は、保管を呼ばない。`sqlitestore`: 最初の保管で、会話ができる |
| WS-06 | `domain`: 2人の組は、渡す順に依らない。`sqlitestore`(ファイル): 2人が、同時に、最初のメッセージを保管する |
| WS-07、WS-09、WS-17 | `usecase`: 拒否の理由。保管と配信を、呼ばない。`httpapi`: 送信と、履歴の取得で、応答が同じ |
| WS-08 | `domain`: 境界の値(1文字、4,000文字、4,001文字、CRLF を揃えて 4,000文字、全角の空白だけ、幅のない文字だけ、制御文字、向きを変える書式文字、本文の途中の U+200D)。`httpapi`: 拒否の応答。UTF-8 として正しくない本体。E2E: 空の本文と、上限を超える本文で、理由が示される |
| WS-10 | `client/src/chat`: 10秒。処理の失敗。応答を得られない場合。送り直しが、同じ識別子と本文を使う。遅れて届いた完了 |
| WS-11 | `usecase`: 同じ送信は、相手と本文を検証せずに、完了を返す。拒否した後の、同じ識別子は、検証し直す。`sqlitestore`(ファイル): 同じ送信を、同時に保管する。`client/src/chat`: 完了の応答と、配信が、1つになる |
| WS-12 | `sqlitestore`(ファイル): 同時の保管で、位置が重複しない。`client/src/chat`: 届いた順に依らず、位置で並ぶ。E2E: 2つの端末と、開き直した後で、順序が同じ |
| WS-13 | `sqlitestore`(ファイル): 閉じて、開き直した後に、取得できる。動作検証 |
| WS-14、WS-15 | `sqlitestore`: 51件を保管して、最新の50件が、順序の通りに返る。`httpapi`: 応答の項目。E2E: 表示名、日時、本文が示される |
| WS-16、WS-18、WS-19、WS-20 | E2E |
| WS-21 | `usecase`: 仮の身元がない、固定ユーザーでない。`httpapi`: 仮の身元を、要求から取り出して、入力に入れる。拒否された場合は、配信の接続を、受け付けない。`cmd/server`: 送信、履歴の取得、配信の接続が、拒否される。一覧は、拒否されない |
| WS-23 | E2E: 画面の記述として解釈されうる本文が、文字として示され、実行されない |
| WS-24 | `sqlitestore`: 問い合わせとして解釈されうる文字列(本文、相手、送信の識別子)。`cmd/server`: 同じ文字列の本文が、そのまま返る |
| WS-25 | `httpapi`: 別の名前の Host(配布物、操作、配信の接続)。別のオリジンからの、送信と、配信の接続。応答に、CORS の許可がない。送信を、`GET` で受け付けない |
| WS-26 | `httpapi`: 拒否と、処理の失敗(偽の入力ポートが、エラーを返す)の応答の本体が、符号だけである |
| WS-27 | `usecase`: 保管の失敗、利用者を引くことの失敗。`sqlitestore`: 途中で失敗した場合に、会話が残らない。`httpapi`: 処理の失敗と、処理の途中の異常の後も、次の要求に応える |
| WS-30 | `usecase`: 保管と取得に渡す2人の組が、常に、操作している利用者を含む。`cmd/server`: キャロルの操作の結果 |
| WS-31 | `usecase`: 宛先が、会話の2人だけである。包む口が、参加者でない利用者に、渡さない。`memdelivery`: 宛先でない利用者の口に、渡さない。解除の後は、渡さない。`cmd/server`: キャロルの接続に、届かない。E2E: キャロルの端末に、届かない。利用者を選び直した後に、届かない |
| WS-33 | `cmd/server`: 成功、拒否、処理の失敗の、それぞれで、ログに、本文が現れない |
| WS-37 | テストごとに、保管先を、新しく作る。テストの間で、状態を共有しない |
| WS-38 | `client/src/chat`: 応答を得られない場合、処理の失敗、10秒 |

- 「届かない」ことのテストは、時間を待たずに行う。届かないはずのメッセージの後に、届くはずのメッセージを送り、最初に届くものが、後者であることを確かめる。
- WS-22、WS-28、WS-29、WS-32、WS-34、WS-35、WS-36 は、自動テストの対象ではない。確認の手段は、仕様「受け入れ基準」と、上の「1つの手順」の通りである。

## 実装の順序

次の順で、実装します。構造の検査を、最初に通すのは、以後のコードを、検査の下で書くためです。

1. 開発環境と、1つの手順の骨組み(`Dockerfile`、`compose.yaml`、`Makefile`)。空のパッケージと、go-arch-lint の設定。検出の確認(WS-34)。
2. ドメイン。
3. 入力ポート、出力ポートと、ユースケース。
4. 出力側のアダプター(固定ユーザー、保管、配信)。
5. ハンドラーと、組み立て。ハンドラーのテストと、ハンドラーから保管までを通すテスト。
6. クライアント(状態と手順、通信、表示の順)。
7. E2Eテスト。
8. README の手順。実際に行って、確かめたものを書く。

## 実装の工程で確かめること

ADRが、実装の工程で確かめるとした事項は、それぞれのADRの「確かめたこと、確かめていないこと」に従います([ADR-0004](../adr/0004-client.md)、[ADR-0005](../adr/0005-communication.md)、[ADR-0006](../adr/0006-message-store.md)、[ADR-0008](../adr/0008-check-and-test-tools.md)、[ADR-0009](../adr/0009-dev-environment.md))。本書で加わるのは、次です。

2026-12-10 に、公開のページを、AIが読んで確かめたことは、次の通りです。ページの一部は、要約を通して読んでいます。

| 事項 | 確かめたこと | 確かめていないこと |
|---|---|---|
| 標準ライブラリの JSON の変換(<https://pkg.go.dev/encoding/json>) | 正しくない UTF-8 と、正しくないサロゲートの組を、エラーにせず、U+FFFD に置き換える(原文) | 新しい版のパッケージ(`encoding/json/v2`)が、実験の指定なしで使えるか。対にならないサロゲートの表記を、エラーにするか |
| `CrossOriginProtection`(<https://pkg.go.dev/net/http>) | 生成の関数と、メソッド(`Handler`、`Check`、`SetDenyHandler` など)の名前(原文)。拒否の既定の応答が 403 であること(要約) | — |
| `-race`(<https://go.dev/doc/articles/race_detector>) | cgo と、C言語のコンパイラを要する。linux/amd64、linux/arm64 に対応する(原文) | Go の公式のイメージが、C言語のコンパイラを含むか |
| `modernc.org/sqlite`(<https://pkg.go.dev/modernc.org/sqlite>) | ドライバの名前が `sqlite` であること(原文)。接続の指定に、`_pragma`、`_txlock`(`immediate` を含む)があること(要約) | 書き込みを待つ時間の、指定の書き方。`_txlock=immediate` で、トランザクションが、書き込みとして始まること。インメモリデータベースの、指定の書き方 |
| `github.com/coder/websocket`(<https://pkg.go.dev/github.com/coder/websocket>) | 既定で、別のオリジンからの要求を許さないこと。読み取りを行わない接続のための機能(`CloseRead`)があること。読み取りのほかは、並行して呼べること(原文) | 別のオリジンからの要求を拒否するときの、状態コード |
| go-arch-lint(<https://github.com/fe3dback/go-arch-lint>) | 設定の項目の名前と、版(3)。最新の版が v1.19.3 であること | どの部品にも当たらないパッケージの扱い。標準ライブラリの制限。テストのファイルが、既定で、検査の対象になるか。組み立てでの注入の検出 |

確かめていないことは、次の通り、確かめます。

| 事項 | 確かめる手段 | 満たせなかった場合 |
|---|---|---|
| 接続の指定の書き方(書き込みを待つ時間、書き込みとして始める指定、インメモリ) | 同時の書き込みに関わる基準の、自動テスト(ファイル)。インメモリで、複数の要求を通すテスト | [ADR-0006](../adr/0006-message-store.md)「検討した代替案」の、切り替え先を、開発者に相談する |
| 対にならないサロゲートの表記の扱い | `httpapi` の自動テスト(`\ud800` を含む本体が、拒否される) | 「開発者の確認が要る点」の通り |
| Go のイメージが、C言語のコンパイラを含むか | 手順4を、実行する | コンパイラを含むイメージを、検査のために用意することを、開発者に相談する。`-race` を、外さない |
| テストのファイルが、構造の検査の対象になるか | 検出の確認で、テストのファイルに、違反を書く | 対象にならない場合は、テストの `import` を、レビューで確かめる事項とする |
| WebSocket の接続の、別のオリジンからの要求への応答 | `httpapi` の自動テスト | 接続が、受け付けられないことだけを、確かめる |
| 空白の判定(標準ライブラリの `unicode.IsSpace` が、Unicode の White_Space と一致するか) | `domain` の自動テスト(U+3000、U+2028、U+00A0 など) | 範囲を、表として持つ |

## 開発者の確認が要る点

仕様とADRに、定めのない点を、本書で補ったものです。

1. **本文の検証の順序**(「ドメイン」): 複数の理由に当たる本文を、使えない文字、空、長さの順で確かめる。仕様は、理由を3つ挙げるが、順序を定めていない。
2. **相手と、本文の検証の順序**(「手順」): 相手を、本文より先に確かめる。仕様は、「相手と本文を検証する」とし、2つの間の順序を定めていない。相手を先にするのは、会話の決定を、送信と、履歴の取得で、同じ手順にするためである。
3. **対にならないサロゲートの表記**(「データの形」): WS-D4 は、文字列として正しくない並びを含む本文を、拒否するとしている。標準ライブラリの JSON の変換は、これを、エラーにせず、U+FFFD に置き換える。本書は、ハンドラーが、変換の前に、本体を調べて、拒否する形を採る。調べる処理(JSON の文字列の表記を読み、サロゲートの組を確かめる)を、自分で書くことになる。別の案は、次の2つである。
   - 置き換わった U+FFFD を、そのまま保管する。処理は、要らない。WS-D4 のうち、この経路だけ、拒否にならない。
   - 新しい版の JSON のパッケージを使う。実験の指定なしで使えるか、対にならないサロゲートを、エラーにするかを、確かめていない。
4. **利用者のIDに、識別名を使うこと**(「ドメイン」): 仮実装の範囲である。
5. **固定ユーザーの一覧を、1つの操作にすること**(「手順」の `ListUsers`): 相手の候補から、自分を除くのは、クライアントである。WS-T3 の「自分を除く固定ユーザーの一覧」を、サーバーの操作としては、設けない。
6. **届けるデータ構造に、送信者の表示名を含めないこと**(「データ構造」): 端末が、送信者のIDから、利用者の一覧を引いて、表示名を示す。含める場合は、出力ポートの口を包む変換(「手順」の `Subscribe`)の中で、端末ごとに、利用者を引くことになる。ドメインのメッセージは、表示名を持たないためである。フェーズ1で、利用者の一覧を取り除いた後は、端末が、表示名を得る手段(相手のプロフィール。UC-08、UC-10)を、定めることになる。
7. **表示を消す操作**(「状態と手順」): 送信できなかったメッセージと、拒否されたメッセージの表示を、送信者が消せる。仕様には、ない操作である。消しても、保管済みのメッセージには、影響しない。
