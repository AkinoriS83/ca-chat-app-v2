# スライスの完了時の記録

機能スライスの完了の処理で、[ADR-0010](adr/0010-observation-record.md)「スライスの完了時に数えるもの」を数えて、記録します。MVP完了時のチェックポイントで、「一度も変更・参照されなかった」「パススルーである」を数えるための、起点です。

- スライスごとに、節を1つ、追記する。記録した節は、書き換えず、補う場合は、日付を付けて、追記する。
- 発生の都度の出来事の記録(O-1〜)は、[観察記録](observations.md)にある。本書は、その時点で数えたものだけを持つ。

## ウォーキングスケルトン(2026-12-12)

数えたのは、AIです。対象は、完了の処理の時点の、サーバーのコード(`server/`)です。形と約束は、[アーキテクチャ概要](architecture.md)「境界要素」にあります。

### 境界要素

最初のスライスであり、すべて、このスライスで加えたものです。変えたものは、ありません。

| 境界 | 種類 | 名前 | 数 |
|---|---|---|---|
| 入力ポート(`inport`) | 呼ぶ口のインターフェイス | `ListUsers`、`SendMessage`、`ReadHistory`、`Subscribe` | 4(メソッドは、4) |
| 入力ポート | 端末へ届ける口のインターフェイス | `DeliverySink` | 1(メソッドは、1) |
| 入力ポート | 入力のデータ構造 | `SendMessageInput`、`ReadHistoryInput`、`SubscribeInput` | 3 |
| 入力ポート | 結果のデータ構造 | `UserOutput`、`MessageOutput` | 2 |
| 入力ポート | 拒否の型 | `RejectedError`、`Reason`(値は、7つ) | 2 |
| 出力ポート(`outport`) | インターフェイス | `UserDirectory`(`Find`、`List`)、`MessageStore`(`FindBySend`、`Save`、`Latest`)、`DeliveryRegistry`(`Register`、`Deliver`) | 3(メソッドは、7) |
| 出力ポート | 端末へ届ける口のインターフェイス | `MessageSink` | 1(メソッドは、1) |
| 出力ポート | データ構造 | なし(ドメインの型を、そのまま使う) | 0 |

- インターフェイスは、9つ(入力ポートに5つ、出力ポートに4つ)、メソッドは、13、境界を越えるためのデータ構造は、5つ、拒否の型は、2つである。
- このうち、仮実装のためのものは、`inport.ListUsers`、`inport.UserOutput`、`outport.UserDirectory` の `List` であり、フェーズ1で取り除く(アーキテクチャ概要「仮実装の箇所」)。
- **端末へ届ける口の、2つをつなぐ変換**([ADR-0007](adr/0007-delivery-registry.md)): 1つ。`usecase` の `viewerSink`(`subscribe.go`)。`inport.DeliverySink` を、`outport.MessageSink` に包む。登録した利用者が、会話の2人に含まれるかの確認と、その利用者から見た形への変換を行う。
- 境界を越えるための変換の関数は、`usecase` の `toMessageOutput`(`common.go`)の1つと、`ListUsers.Execute` の中の詰め替えである。

### パススルーなユースケースメソッド

| メソッド | 判定 | 理由 |
|---|---|---|
| `ListUsers.Execute` | パススルーである | 判定を持たない。`UserDirectory.List` の1つの呼び出しへ委譲し、行うのは、`domain.User` から `inport.UserOutput` への詰め替えだけである。項目は、すべて、結果に含めている。仮実装であり、フェーズ1で取り除く |
| `Subscribe.Execute` | 数えない。迷うものである | 操作している利用者の決定(`UserDirectory.Find` を呼び、空と、見つからない場合を拒否する)という判定を持ち、出力ポートの呼び出しは、2つ(`Find`、`Register`)である。数え方の「判定を持たず、出力ポートの1つの呼び出しへ委譲」には、当たらない。迷ったのは、利用者の決定が、どの操作にも共通の手順であり、それを除くと、`DeliveryRegistry.Register` への委譲だけになるためである([ADR-0007](adr/0007-delivery-registry.md)「帰結」が、数える対象になるかを、完了時に確かめるとしていた) |
| `SendMessage.Execute`、`ReadHistory.Execute` | 数えない | 判定(利用者と会話の決定、同じ送信の判定、本文の検証、件数の指定、配信するかどうか)を持つ |

- パススルーは、1つである。迷うものは、1つであり、数えていない。
- `viewerSink.Deliver` は、数え方の通り、パススルーに数えず、境界要素の側に書いた。

### 構造の検査が検出した違反

| 数えるもの | 数 |
|---|---|
| 構造の検査が検出した違反 | 0件 |
| 開発者のレビューで見つけた違反 | 0件(記録した出来事に、ない) |
| 検査の道具と設定を、初めて整える間の調整(違反に数えない) | 2件(削除した O-5 と O-6) |

- 数は、[観察記録](observations.md)に記録した出来事から数えた。検出の確認(仕様 WS-34)のために、一時的に書いた違反は、含めない。
- 完了の処理の時点(2026-12-12)で、`make check` は、すべて通った。構造の検査の違反は、0件である。

### このスライスの間に記録した出来事

| 種別 | 数 | 項目 |
|---|---|---|
| 妨げ | 1 | O-3 |
| 助け | 1 | O-7 |
| どちらとも言えない | 3 | O-1、O-2、O-4 |

完了の処理の工程では、当たる出来事は、なかった。

## 登録とログイン(2026-12-15)

数えたのは、AIです。対象は、完了の処理の時点の、サーバーのコード(`server/`)です。形と約束は、[アーキテクチャ概要](architecture.md)「境界要素」にあります。

### 境界要素

| 境界 | 種類 | 加えたもの | 変えたもの | 取り除いたもの |
|---|---|---|---|---|
| 入力ポート(`inport`) | 呼ぶ口のインターフェイス | `RequestRegistration`、`CheckRegistration`、`CompleteRegistration`、`Login`、`Logout`、`CurrentSession`、`FindPartner`、`Sweep`(8) | なし(`SendMessage`、`ReadHistory`、`Subscribe` は、入力のデータ構造だけが変わった) | `ListUsers` |
| 入力ポート | 端末へ届ける口のインターフェイス | なし | `DeliverySink`(`Notify` を加えた) | なし |
| 入力ポート | 入力のデータ構造 | `Caller`、`RequestRegistrationInput`、`CheckRegistrationInput`、`CompleteRegistrationInput`、`LoginInput`、`LogoutInput`、`CurrentSessionInput`、`FindPartnerInput`、`SweepInput`(9) | `SendMessageInput`、`ReadHistoryInput`、`SubscribeInput`(`Identity` を、`Caller` に替えた) | なし |
| 入力ポート | 結果のデータ構造 | `ProfileOutput`、`SessionOutput`、`LoginOutput`(3) | なし | `UserOutput` |
| 入力ポート | 知らせ、正しくない項目 | `Notice`(値は、1つ)、`Field`(値は、3つ) | — | — |
| 入力ポート | 拒否の型 | なし | `RejectedError`(`Fields` を加えた)、`Reason`(`ReasonIdentity` を、`ReasonSessionInvalid` に替え、6つを加えた。値は、13) | なし |
| 出力ポート(`outport`) | インターフェイス | `AccountStore`(2)、`ApplicationStore`(3)、`SessionStore`(4)、`SecretHasher`(1)、`HashSlot`(4)、`GuidanceSender`(2)、`RateLimiter`(5)、`EventRecorder`(1)。括弧は、メソッドの数 | `UserDirectory`(`List` を取り除き、`FindByHandle` を加えた)、`DeliveryRegistry`(`Register` に、ログイン状態を加え、`Invalidate` を加えた) | なし |
| 出力ポート | 端末へ届ける口のインターフェイス | なし | `MessageSink`(`SessionInvalidated` を加えた) | なし |
| 出力ポート | データ構造 | `Event`、`EventKind`(値は、7つ)。エラーの値 `ErrApplicationNotFound`、`ErrHandleTaken` | — | — |

- 完了の時点の数は、次の通りである。インターフェイスは、24(入力ポートに、呼ぶ口が11と、端末へ届ける口が1。出力ポートに、11と、端末へ届ける口が1)、メソッドは、45(入力ポートに13、出力ポートに32)である。入力ポートのデータ構造は、16(呼び出した側が1、入力が11、結果が4)、拒否の型は、2つである。出力ポートは、データ構造を、初めて持った(開発者の判断、2026-12-14。[観察記録](observations.md) O-10)。
- ウォーキングスケルトンの完了の時点から、変えていない境界要素は、`outport.MessageStore`(3つのメソッド)と、`inport.MessageOutput` である。
- 仮実装のためのもの(`inport.ListUsers`、`inport.UserOutput`、`outport.UserDirectory` の `List`)は、すべて、取り除いた。
- `inport.SweepInput` は、項目を持たない。口のメソッドに、入力ポートの型を含める規則を満たすためだけに置いている([観察記録](observations.md) O-9)。
- **端末へ届ける口の、2つをつなぐ変換**: 1つ。`usecase` の `sessionSink`(`subscribe.go`。`viewerSink` を替えた)。登録した利用者が、会話の2人に含まれるかの確認、有効期限の確認、その利用者から見た形への変換、知らせの受け渡しを行う。
- 境界を越えるための変換の関数は、`usecase` の `toMessageOutput` と `toProfileOutput`(`common.go`)の2つである。

### パススルーなユースケースメソッド

| メソッド | 判定 | 理由 |
|---|---|---|
| `CheckRegistration.Execute` | 数えない。迷うものである | 出力ポートの呼び出しは、1つ(`ApplicationStore.Find`)であり、結果のデータ構造への詰め替えも、ない。数えないのは、申し込みがない場合と、有効期限を過ぎている場合を、拒否する判定(ドメインの `ValidAt`)を持つためである。迷ったのは、判定が、この1つだけであるためである |
| `CurrentSession.Execute` | 数えない。迷うものである | 出力ポートの呼び出しは、1つ(`SessionStore.Find`)である。数えないのは、資格が空の場合と、有効期限を過ぎている場合を、ログイン状態がないものとする判定を持つためである。迷った理由は、上と同じである |
| `Sweep.Execute` | 数えない | 出力ポートの4つの呼び出しを、順に行い、失敗しても、残りを行う |
| そのほかの8つ(`RequestRegistration`、`CompleteRegistration`、`Login`、`Logout`、`FindPartner`、`SendMessage`、`ReadHistory`、`Subscribe`) | 数えない | 判定(操作している利用者の決定、上限、検証、照合など)を持ち、複数の出力ポートを呼ぶ |

- パススルーは、0である。ウォーキングスケルトンで数えた1つ(`ListUsers.Execute`)は、仮実装とともに、取り除いた。迷うものは、2つであり、数えていない。
- ウォーキングスケルトンで、迷うものとした `Subscribe.Execute` は、登録の後の、ログイン状態の確かめ直しを持つようになり、迷うものでは、なくなった。
- `sessionSink` の操作は、数え方の通り、パススルーに数えず、境界要素の側に書いた。

### 構造の検査が検出した違反

| 数えるもの | 数 |
|---|---|
| 構造の検査が検出した違反 | 0件(記録した出来事に、ない) |
| 開発者のレビューで見つけた違反 | 0件(記録した出来事に、ない) |
| 検査の道具と設定を、初めて整える間の調整(違反に数えない) | 記録が、ない。このスライスでは、検査の設定に、部品と規則を加えた(口、`import` の制限)。その間の調整の件数は、記録しておらず、数えられない |

- 数は、[観察記録](observations.md)に記録した出来事から数えた。検出の確認のために、一時的に書いた違反は、含めない。
- 完了の処理の時点(2026-12-15)で、`make check` は、すべて通った。構造の検査の違反は、0件である。

### このスライスの間に記録した出来事

| 種別 | 数 | 項目 |
|---|---|---|
| 妨げ | 1 | O-8 |
| 助け | 0 | — |
| どちらとも言えない | 3 | O-9、O-10、O-11 |

実装のレビューと、完了の処理の工程では、当たる出来事は、なかった。
