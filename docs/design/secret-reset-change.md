# 秘密の再設定と変更の詳細設計

本書は、[秘密の再設定と変更の仕様](../specs/secret-reset-change.md)と、[ADR-0027](../adr/0027-secret-replacement.md) を、実装できる形に具体化します。使い捨てであり、スライスの完了の処理で、削除します。示すのは、形であり、名前と、細部は、実装で改めてよいものとします。振る舞いと受け入れ基準は、仕様に、採用の理由は、ADRに従い、繰り返しません。今の姿は、[アーキテクチャ概要](../architecture.md)にあり、本書は、それとの差を書きます。

## 本書で判断した事項

「出所」の「仕様 1〜4」は、仕様「技術要素の決定が要る事項と、選定の条件」の表の、行の番号です。

| 番号 | 事項 | 決めたこと | 理由(採らなかった案、不利な帰結を含む) | 出所 |
|---|---|---|---|---|
| DD-1 | 再設定の資格の、形式と長さ、保管する形 | 確認のための資格と、同じ型(`domain.Credential`。256ビットの乱数、43文字)とし、保管先には、変換した値だけを置く。表は、利用者のIDを、主キーとする(「保管」) | 新たな判断がない(仕様 1)。主キーが、同じ利用者の、有効な資格を、1つに保つ(SR-04)。連絡先を、主キーにする案は、採らない。連絡先の変更と、退会で、利用者から、行を引けなくなる | 仕様 1、4。ADR-0027「背景」 |
| DD-2 | 再設定の資格の保管の、出力ポート | `ResetStore`(置き換える、引く、期限を過ぎたものを消す)を加える。形は、`ApplicationStore` と同じである。期限を過ぎたものは、`Sweep` が消す | `ApplicationStore` に、種類を持たせて、共用する案は、採らない。行を見分ける値(連絡先と、利用者のID)が、異なる | ADR-0027「決定」「理由」の表、「帰結」 |
| DD-3 | 置き換えの操作の、形と、置き場所 | `AccountStore` に、`ResetSecret` と `ChangeSecret` の、2つを置く。保管のアダプターの中では、1つの手続きを使う | 省ける引数(資格、除くログイン状態)を持つ、1つの操作にする案は、採らない。資格を、空で渡した呼び出しが、資格を確かめずに、置き換える形になる。利用者の表を書き換えるため、`Register` と同じ出力ポートに置く。不利な帰結として、`AccountStore` が、ログイン状態と、資格の行も消す | ADR-0027「決定」 |
| DD-4 | 利用者の、変換した秘密を引く操作 | `AccountStore.Find`(利用者のIDで引く)を加え、再設定の完了、変更、ログインの引き直しで使う | 再設定と変更は、連絡先を持たない。ログインだけ、`FindByContact` で引き直す案は、操作が増えないが、確かめる相手が、「その利用者」でなく、「その連絡先」になる | ADR-0027「決定」 |
| DD-5 | 排他の出力ポートの形 | `UserLock.Acquire` が、返すための関数を返す(「出力ポート」) | 返す相手を、取り違えない。`HashSlot` のように、インターフェイスを返す案は、操作が、返すことの1つだけであり、型が、1つ増える | ADR-0027「決定」 |
| DD-6 | 排他を待つ時間の上限、取り消しに従わせる手段、使われていない項目を消す手段 | 上限は、置かない。待ちは、要求の ctx が終わるまでとする。アダプターは、利用者ごとに、容量1の待ち行列と、使っている要求の数を持ち、数が0になった時点で、項目を消す。定期的な処理は、加えない | 計算の枠(`SecretHasher.Acquire`)と、同じ扱いである。端末は、10秒で、要求を取り消す。5秒の上限(保管先のロックと同じ)を置く案は、端末が示すもの(操作できなかったこと)が変わらず、定数と、テストのための差し替えが、加わる。不利な帰結として、取り消されない要求は、待ち続ける。ctx が終わることは、確かめていない(「実装の工程で確かめること」) | ADR-0027「決定」 |
| DD-7 | 排他と、計算の枠を得る順 | 再設定の完了と、変更は、排他、枠の順に得る。ログインは、今の通り、枠を返した後に、排他を得る | 枠を先に得ると、同じ利用者の排他を待つ要求が、4つの枠の1つを塞ぎ、ほかの利用者のログインを、待たせる。排他を先に得れば、待たせるのは、同じ利用者の操作だけである。枠を持ったまま、排他を待つ要求がないため、互いに待ち合って、止まらない | ADR-0027「決定」「帰結」 |
| DD-8 | 知らせを行う時点 | 置き換えの操作が完了し、排他を返した後に、知らせ、数を消すこと、記録の順に行う(「ユースケース」) | プレゼンスの手順は、保管先を引く。排他の中で行う理由が、ない(`Subscribe` は、登録の後に、ログイン状態を引き直す)。数を、置き換えの前に消す案は、置き換えに失敗した場合に、上限が緩む | ADR-0027「決定」 |
| DD-9 | 変更の、判定の順序と、失敗の数え方 | ログイン状態を決めた後に、排他を得て、その中で、上限(`Check`)、新しい秘密の検証、現在の秘密の照合の順に判定し、照合に失敗した後に、数に加える(`Add`) | 排他が、同じ利用者の変更を、順に行わせるため、同時の要求でも、11回目を、必ず拒否できる(SR-13)。上限と検証を、排他の前に行う案は、同時に届いた要求の数だけ、上限を超えて、照合される。不利な帰結として、検証で拒否される要求も、排他を得る | ADR-0027「決定」 |
| DD-10 | 再設定の完了の、判定の順序 | 資格の判定と、新しい秘密の、形の検証を、排他の前に行う。排他の中で、資格を引き直し、以前の秘密と比べる | 形の検証は、以前の秘密に依らず、排他の前に行っても、候補を確かめる手段にならない。正しくない入力が、排他と、計算の枠を使わない | ADR-0027「決定」。仕様「秘密を再設定する」3 |
| DD-11 | ログインで、引き直した値が、照合に使った値と異なる場合の扱い | 照合の失敗と、同じ経路を通す(数に加え、記録し、拒否する)。引き直しは、連絡先ごとの数を消す前、前のログイン状態を消す前に行い、排他は、新しいログイン状態を保管するまで保つ | 拒否するログインが、数を消し、同じブラウザの、前のログイン状態を消すことを、避ける。前のログイン状態の知らせの位置は、変えない(排他の中になる)。保管に失敗した場合の扱いを、今のまま保つためである | ADR-0027「決定」の「ログイン」。数え方は、本書 |
| DD-12 | 新しい秘密が、条件を満たさない場合の、拒否の理由 | 既にある `ReasonInputInvalid` と `FieldSecret` を使う。以前の秘密(変更では、入力された現在の秘密)と同じ場合も、同じ理由とし、画面は、同じものを使えないことを含む、条件の文言を示す | 仕様は、条件を示すと定めている。同じ場合の理由を分ける案は、境界要素と文言が、1つずつ増える。形の条件は、端末で確かめられるため、分けなくても、同じであることは、分かる | 仕様 4(文言) |
| DD-13 | 変更で、現在の秘密が違う場合の、拒否の理由 | `ReasonSecretMismatch` を加える。応答は、422 とする | `ReasonLoginFailed` は、ログインの文言に結び付いている。401 は、ログイン状態がない場合の応答であり、分ける | 本書 |
| DD-14 | 記録の形 | 出来事の種類を、4つ加える(「出力ポート」)。項目は、今の `Event` のままである。無効な資格の拒否には、資格の行を引けた場合に、利用者のIDを添える | ログインの照合の失敗(アカウントがある場合に、添える)と、同じ扱いである | 仕様 4 |
| DD-15 | 案内の行き先と、文面 | 行き先は、`<アプリの場所>/#reset=<資格>` とする。文面は、「案内」にある | 登録の案内と、同じ形である(資格を、場所の断片に置く) | 仕様 3、4 |
| DD-16 | 画面の構成 | 再設定の申し込みと、再設定の入力は、登録の2つの画面と同じ形の、別の画面とする。秘密の変更は、チャットの画面の、「ログインした利用者」の中に置く、開いて使う欄とする | 変更を、別の画面にする案は、採らない。一覧と会話の手順は、画面が、チャットであることを見ており(`screen !== 'chat'`)、変更の間、止まる。変更の間も、メッセージは、届き続ける(SR-16) | 仕様 4 |
| DD-17 | 競合に依る基準を、テストで確かめる手段 | 3つを使う。(1) ユースケースのテストでは、偽の排他が、得た時点で、テストが渡した関数を呼び、順を決めて確かめる。(2) 保管のアダプターのテストでは、同時に呼ぶ。(3) 通しのテストでは、実物の排他と、一時的なファイルの SQLite で、同時に要求し、どの順になっても成り立つ条件を確かめる。時間の経過は、今の `now` で進める | 排他を、偽の実装に替えたテストでは、同時の扱いは、確かめられない(ADR-0027「帰結」)。同時の要求は、順を決められないため、順に依る条件(一方が置き換えた後の、もう一方への応答)は、(1) で確かめる | 仕様 4。ADR-0027「帰結」 |
| DD-18 | 秘密の変換と照合が、想定規模で支障ないことの確認(SR-27) | 再設定の完了と、変更は、1回につき、照合と変換を、1回ずつ、1つの枠の中で行う。利用者が求めたときにだけ行い、同時に行う計算の数(4)は、変えない。支障ないと判断する | 計算の時間は、計測していない(「実装の工程で確かめること」)。AIの見立てである | 仕様 3 |
| DD-19 | 排他が持つ、利用者のIDと、取得する個人データの一覧 | 一覧に、加えない | 持つのは、要求の間だけであり、返した時点で消す。要求の処理が持つ値(ログイン状態から決めた利用者)と、変わらない | ADR-0027「帰結」 |
| DD-20 | 変更で、ログイン状態を判定する時点 | 操作の初めの、1度とする(`resolveSession`)。排他の中で、引き直さない | ほかの操作と、同じである。引き直す案では、同時の変更の、後の要求が、照合ではなく、ログイン状態で拒否され、ADR-0027 の記述と合わなくなる。帰結は、「開発者の確認が要る点」3 にある | 本書 |

## 開発者の確認が要る点

1. **無効な資格の拒否を、記録する操作**: 仕様「記録」は、「無効な資格を示した要求の拒否」を挙げ、行き先を開いたときの確かめを含むかを、定めていない。案は、確かめと、完了の、両方で記録する。資格を試す要求は、どちらの操作でも送れるためである。このため、確かめの入力は、送信元を持つ(登録の `CheckRegistration` は、記録せず、送信元を持たない)。別の案は、完了だけで記録する。期限を過ぎた案内を開いた人の記録が、減る。
2. **秘密の変更の欄を、開く・閉じる操作**(DD-16): 仕様にない操作である。案は、「パスワードを変更する」で開き、「閉じる」で閉じる。閉じると、入力と、表示を消す。別の案は、常に示す。
3. **変更の間に、ログイン状態が無効になった場合**(DD-20): 初めに、有効と判定した後は、変更を続ける。同時に、再設定か、別の端末での変更が、秘密を置き換え、変更の要求が、置き換えた後の秘密を、現在の秘密として示していた場合は、無効になったログイン状態による変更が、成立する。示せるのは、新しい秘密を知る人だけである。SR-19(無効なログイン状態を示した要求による変更は、拒否される)を、判定の時点のものと読む案である。別の案は、排他の中で、引き直す(ADR-0027 の、SR-17 の確認の記述を、直す)。
4. **ログインの、引き直しでの拒否を、失敗として数える**(DD-11): ADR-0027 は、照合の失敗と同じ理由で拒否すると定め、数えるかは、定めていない。前のスライスの振る舞いに、数える場合を、1つ加える。別の案は、数えず、記録もしない。経路が、1つ増える。
5. **排他の項目を、取得する個人データの一覧に加えない**(DD-19)。別の案は、「頻度の上限を数えるために持つ項目」と同じく、加える。

## 配置と、パッケージ

加えるパッケージは、1つです。ほかは、今のパッケージに、ファイルを加えます。

| パッケージ | 層 | `import` してよいもの | 外部の依存物 |
|---|---|---|---|
| `internal/adapter/memlock` | アダプター(出力側) | `outport`、`domain` | なし(テストを含む) |

## ドメイン(`internal/domain`)

- `credential.go`: `SecretReset`(再設定の資格。`User`(利用者のID)、`Digest`、`ExpiresAt`)と、`ValidAt`(期限の時刻ちょうどは、無効)。`ResetTTL`(1時間)。
- `ratelimit.go`: `LimitSecretResetRequestPerContact`(24時間に5回)、`LimitSecretResetRequestPerSource`(1時間に20回)、`LimitSecretChangeFailurePerUser`(15分に10回)。
- 新しい秘密の検証は、今の `NewSecret` である。

## 出力ポート(`internal/usecase/outport`)

加えるインターフェイスは、`ResetStore` と `UserLock` の、2つです。既にあるインターフェイスには、操作を加え、今の操作の形は、変えません。

```go
// 置き換えの操作(ResetSecret、ChangeSecret)の結果を表すエラー。
var (
	ErrResetNotFound = errors.New("…") // 再設定の資格の行がない
	ErrSecretChanged = errors.New("…") // 保管されている、変換した秘密が、from と異なる
)

type AccountStore interface {
	// (今の FindByContact、Register)
	Find(ctx context.Context, id domain.UserID) (account domain.Account, found bool, err error)
	ResetSecret(ctx context.Context, reset domain.CredentialDigest, user domain.UserID, from, to domain.SecretHash) (ended []domain.SessionMark, err error)
	ChangeSecret(ctx context.Context, user domain.UserID, from, to domain.SecretHash, keep domain.CredentialDigest) (ended []domain.SessionMark, err error)
}

type ResetStore interface {
	Replace(ctx context.Context, reset domain.SecretReset) error
	Find(ctx context.Context, digest domain.CredentialDigest) (reset domain.SecretReset, found bool, err error)
	DeleteExpired(ctx context.Context, at time.Time) error
}

type UserLock interface {
	Acquire(ctx context.Context, user domain.UserID) (release func(), err error)
}

// GuidanceSender に加える。
SendSecretReset(ctx context.Context, to domain.Contact, language domain.Language, credential domain.Credential, expiresAt time.Time) error
```

操作の約束は、次の通りです。

- **`ResetSecret`、`ChangeSecret`**: 1つのトランザクションで、変換した秘密を、`to` に書き換え、`user` のログイン状態を消して、消したものの、見分ける値を返す。`ResetSecret` は、初めに、資格の行を消し、すべてのログイン状態を消す。`ChangeSecret` は、`keep` の行を除いて消し、`keep` の行を、書き換えない。
  - 資格の行(変換した資格と、`user` が、ともに一致するもの)がなければ、何も変えず、`ErrResetNotFound` を返す。
  - 保管されている、変換した秘密が、`from` と同じでなければ、何も変えず(資格の行も、残す)、`ErrSecretChanged` を返す。
  - 途中で失敗した場合は、何も変えない。同じ資格、または、同じ `from` で、同時に呼ばれた場合、成功するのは、1つだけである。
  - 有効期限と、秘密の照合を、判定しない。呼ぶ側は、`user` の排他の中で、呼ぶ。
- **`ResetStore`**: `Replace` は、同じ利用者の資格があれば、置き換える(以前の資格では、引けなくなる)。1つの操作として行う。`Find` は、有効期限を、判定しない。`DeleteExpired` は、有効期限が、`at` 以前のものを消す。
- **`UserLock.Acquire`**: `user` の排他を得る。ほかの要求が得ている間は、返されるか、ctx が終わるまで待ち、ctx が終わった場合は、得ずに、失敗を返す。ほかの利用者の排他を、待たない。戻り値の関数は、排他を返し、何度呼んでもよい。1つの要求が、同時に得るのは、1人の利用者の排他だけとする(得たまま、同じ利用者の排他を得ようとすると、止まる)。
- **`SendSecretReset`**: 今の `SendRegistration` と、同じ約束である(言語、失敗の文面)。
- 記録の出来事の種類に、`EventSecretResetCompleted`、`EventSecretResetRejected`(無効な資格を示した要求の拒否)、`EventSecretChanged`、`EventSecretChangeFailed`(現在の秘密の照合の失敗)を加える。

## 入力ポート(`internal/usecase/inport`)

口を、4つ加えます。どれも、`Execute(ctx, 入力) error` です。今の口と、データ構造は、変えません(`FieldSecret` は、再設定と変更の、新しい秘密にも使います)。

```go
type RequestSecretResetInput struct{ Source, Contact, Language string } // Language は、RequestRegistrationInput と同じ扱い
type CheckSecretResetInput struct{ Source, Credential string }
type CompleteSecretResetInput struct{ Source, Credential, Secret string }
type ChangeSecretInput struct {
	Caller       Caller
	Current, New string
}

ReasonResetInvalid   // 再設定の資格が、無効である。理由を、区別しない(SR-05)
ReasonSecretMismatch // 変更で、現在の秘密が違う(SR-13)
```

| 口 | 拒否の理由 |
|---|---|
| `RequestSecretReset` | `ReasonContactInvalid`、`ReasonRateLimited` |
| `CheckSecretReset` | `ReasonResetInvalid` |
| `CompleteSecretReset` | `ReasonResetInvalid`、`ReasonInputInvalid`(`FieldSecret`) |
| `ChangeSecret` | `ReasonSessionInvalid`、`ReasonRateLimited`、`ReasonInputInvalid`(`FieldSecret`)、`ReasonSecretMismatch` |

## ユースケース(`internal/usecase`)

| ファイル | 加える・変えるもの |
|---|---|
| `secret_reset.go`(加える) | `RequestSecretReset`、`CheckSecretReset`、`CompleteSecretReset` |
| `secret_change.go`(加える) | `ChangeSecret` |
| `common.go` | 消したログイン状態ごとに、`Invalidate` と、プレゼンスの手順を通す、共通の手順 |
| `session.go` | `Login` が、`UserLock` を受け取り、引き直す(DD-11) |
| `sweep.go` | `Sweep` が、`ResetStore` を受け取り、期限を過ぎた資格を消す |

仕様とADRから、そのままでは決まらない、順と分岐は、次の通りです。

- **申し込み**: 判定の順は、登録の申し込みと同じである。アカウントがある場合にだけ、資格を保管してから、案内を送る。ない場合は、出力ポートを、これより先に呼ばない(SR-03)。
- **完了**(DD-10):
  1. 資格を引き、期限を判定する。新しい秘密を、`NewSecret` で検証する。
  2. 資格の利用者の排他を得る。資格を引き直して、期限を判定し、アカウントを引く。
  3. 枠を得て、新しい秘密を、保管されている値と照合する。一致すれば、拒否する(`FieldSecret`)。一致しなければ、変換する。
  4. `ResetSecret` を呼ぶ。`ErrResetNotFound`(排他を通さない申し込みが、間に、行を置き換えた)は、無効な資格として、拒否する。`ErrSecretChanged` は、処理の失敗とする。
  5. 排他を返した後に、知らせ、その連絡先の、ログインの失敗の数(連絡先ごと)を消すこと、記録の順に行う。数を消せなかった場合は、処理の失敗を返す。知らせは、済ませている。
- **変更**(DD-9): 排他の中の順は、上限、`NewSecret` と、入力された現在の秘密との比較、129文字以上の現在の秘密(枠を得ずに、数に加えて、拒否する)、枠を得ての照合(失敗は、数に加えて、拒否する)、変換、`ChangeSecret`(`keep` は、要求が示した資格)である。排他を返した後は、完了の 5 と同じである(消すのは、変更の失敗の数)。
- **ログイン**(DD-11): 今の手順 5(照合)と 6(成功)の間で、排他を得て、`AccountStore.Find` で引き直す。アカウントがない場合と、変換した秘密が、照合に使った値と異なる場合は、手順 5 の、失敗の経路を通す。
- 排他を得られなかった場合と、アカウントを引けなかった場合は、処理の失敗とし、何も変えない(SR-24)。

レビューで確かめる事項は、次の通りです。機械的に検査されません。

- 変換した秘密を書き換える操作と、`SessionStore.Create` を、利用者の排他の中で呼んでいる(ADR-0027「帰結」)。
- 排他を得たまま、別の利用者の排他を得ていない。枠を持ったまま、排他を待っていない(DD-7)。

## アダプター

### 保管(`internal/adapter/sqlstore`)

表を、1つ加えます。今の表は、変えません。PostgreSQL では、`expires_at_ms` を `BIGINT` とします。

```sql
CREATE TABLE IF NOT EXISTS secret_resets (
  user_id           TEXT PRIMARY KEY REFERENCES users (id),
  credential_digest TEXT NOT NULL UNIQUE,
  expires_at_ms     INTEGER NOT NULL
);
```

- `Resets`(`ResetStore` の実装)を加える。`Accounts` に、3つの操作を加える。
- 置き換えの操作の、文の順は、資格の行を消す、変換した秘密を、条件を付けて書き換える、ログイン状態を、消した行を返す文で消す、である(ADR-0027「決定」)。結果は、変わった行の数で見分ける。
- 文は、両方の保管先が受け付ける、共通の文とする見込みである。保管先ごとの実装(`dialect`)には、加えない。分ける必要が分かった場合は、「実装の工程で確かめること」の通りに扱う。

### そのほか

- **`memlock`**(加える): `UserLock` の実装(DD-6)。状態は、1つのサーバーの中だけにある(SR-27)。
- **`fileguidance`**: `SendSecretReset` と、雛形のファイル(`texts/<言語>/secret_reset.txt`)を加える。案内の種類の名前は、`secret_reset` である。
- **`slogevents`**: 加えた種類の名前(`secret_reset_completed`、`secret_reset_rejected`、`secret_changed`、`secret_change_failed`)。上限の名前は、`secret_reset_request_per_contact`、`secret_reset_request_per_source`、`secret_change_failure_per_user` である。

### 案内(DD-15)

| | 日本語 | 英語 |
|---|---|---|
| 件名 | パスワードの再設定のご案内 | Instructions for resetting your password |
| 本文 1 | 次の行き先を開いて、新しいパスワードを設定してください。 | Open the following link to set a new password. |
| 本文 2 | (行き先) | (行き先) |
| 本文 3 | 有効期限: (期限)(協定世界時) | Valid until: (期限) (Coordinated Universal Time, UTC) |
| 本文 4 | この案内に、心当たりがない場合は、何もしなくて構いません。パスワードは、変わりません。 | If you did not request this, you do not need to do anything. Your password will not change. |

### ハンドラー(`internal/adapter/httpapi`)

| 経路 | 本体の項目 | 口 | 拒否の応答 |
|---|---|---|---|
| `POST /api/secret-resets` | `contact`、`language` | `RequestSecretReset` | 422 `contact_invalid`、429 `rate_limited` |
| `POST /api/secret-resets/check` | `credential` | `CheckSecretReset` | 422 `reset_invalid` |
| `POST /api/secret-resets/complete` | `credential`、`secret` | `CompleteSecretReset` | 422 `reset_invalid`、422 `input_invalid`(`fields` は `["secret"]`) |
| `POST /api/account/secret` | `currentSecret`、`newSecret` | `ChangeSecret` | 401 `session_invalid`、429 `rate_limited`、422 `input_invalid`(同上)、422 `secret_mismatch` |

- 成功の応答は、どれも、200 と、空のオブジェクトである。項目を欠く要求(400)、大きすぎる本体(413)、処理の失敗(500)は、今の経路と同じである。`language` の扱いは、登録の申し込みと同じである。
- 再設定の3つの経路は、Cookie と、見分ける値を、読まない(SR-D1、SR-15)。4つとも、Cookie を、書かない(SR-02、SR-16)。
- 本体の、挙げた項目のほかは、読まない(SR-19)。

## 組み立て(`cmd/server`)

`memlock` と、`Resets` を、出力ポートの型で受け、4つのユースケース、`Login`、`Sweep` に渡します。起動時の指定は、加えません。

## クライアント

| 責務 | 加える・変えるもの |
|---|---|
| 通信(`src/api/`) | `Transport` の実装に、4つの操作(再設定の申し込み、資格の確かめ、完了、変更)を加える |
| 状態と手順(`src/chat/`) | `Transport` に、同じ4つを加える。画面に、再設定の申し込みと、再設定の入力を加える。手順は、画面の操作(`operations.ts`)に置き、窓口に、取り次ぐメソッドを加える。部分は、加えない |
| 表示(`src/ui/`) | 画面の部品を、3つ加える(再設定の申し込み、再設定の入力、秘密の変更の欄)。ログインの画面に、再設定の申し込みへ進む操作を加える。文言を、対応表に加える |

- **起動**: 場所の断片が、`#reset=` で始まる場合は、資格を確かめて、再設定の入力の画面を示す。登録の案内の行き先と同じく、ログイン状態は、確かめない(SR-02)。
- **再設定の入力**: 示すものは、登録の入力と同じ、3つ(入力、無効、完了)である。完了で、資格が無効と拒否された場合は、入力を、求め直さない。「ログインの画面へ」は、今の、断片のない場所の、読み込み直しである。
- **秘密の変更の欄**: 状態(閉じている、入力、変更した)と、完了しなかった理由を、`formError` とは別の項目に持つ。チャットの画面では、`formError` を、相手の特定の欄が示しているためである。待ちは、今の `pending` を使う(ログアウトと、相手の特定は、待ちの間、行えない)。ログイン状態がない拒否は、今の、ログイン状態を失ったときの手順を通す。
- 新しい秘密の拒否(`input_invalid`)は、画面ごとの、条件の文言で示す(DD-12)。上限の超過と、操作できなかった場合は、今の文言である。

文言は、次の通りです。「パスワード」は、今の画面の、秘密の呼び方です。

| 示す場合 | 日本語 | 英語 |
|---|---|---|
| ログインの画面。再設定へ進む案内と、操作 | パスワードを忘れた場合は、再設定を申し込んでください。/パスワードの再設定へ | If you forgot your password, request a password reset. / Go to password reset |
| 再設定の申し込み。見出し、送る操作 | パスワードの再設定の申し込み/再設定を申し込む | Password reset request / Request a password reset |
| 申し込みを受け付けた(登録されていない連絡先でも、同じ) | 案内を送りました。案内の行き先を開いて、新しいパスワードを設定してください。届かない場合は、もう一度、申し込んでください | We have sent you instructions. Open the link in them to set a new password. If they do not arrive, request a password reset again |
| 再設定の入力。見出し、入力の名前、送る操作 | パスワードの再設定/新しいパスワード/再設定する | Password reset / New password / Reset password |
| 再設定を終えた | パスワードを再設定しました。新しいパスワードで、ログインしてください | Your password has been reset. Please log in with your new password |
| 再設定の資格が、無効である | この案内は、使えません。もう一度、再設定を申し込んでください。再設定を済ませている場合は、新しいパスワードで、ログインできます | This link cannot be used. Request a password reset again. If you have already reset your password, you can log in with your new password |
| 再設定で、新しい秘密が、条件を満たさない | パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください。これまでのパスワードと同じものは、使えません | Enter a password of 10 to 128 characters, using English letters, digits, and symbols. You cannot reuse your previous password |
| 変更の欄。開く操作、見出し、入力の名前(2つ)、送る操作、閉じる操作 | パスワードを変更する/パスワードの変更/現在のパスワード/新しいパスワード/変更する/閉じる | Change password / Change password / Current password / New password / Change / Close |
| 変更した | パスワードを変更しました。ほかの端末は、ログアウトされました | Your password has been changed. Your other devices have been logged out |
| 変更で、新しい秘密が、条件を満たさない | パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください。現在のパスワードと同じものは、使えません | Enter a password of 10 to 128 characters, using English letters, digits, and symbols. It must be different from your current password |
| 変更で、現在の秘密が違う | 現在のパスワードが違います | The current password is incorrect |

## テストの割り当て

置き場所と、替え方は、アーキテクチャ概要「テストの置き場所」の通りです。加える点は、次の通りです。前のスライスのテストは、取り除きません。

| 置き場所 | 加える対象 | 替え方 |
|---|---|---|
| `domain` | 資格の期限の境界 | — |
| `usecase` | 4つのユースケース、`Login` の引き直し、`Sweep` | 偽の実装に、`ResetStore`、`UserLock`(DD-17 の (1))を加える。今の `Login` と `Sweep` のテストは、作り方(引数)だけを直す |
| `sqlstore` | `Resets`、置き換えの操作の約束、同時の呼び出し | 両方の保管先。同時の呼び出しは、通常の起動と同じ接続の指定。途中の失敗のために、失敗させる補助を、行を消す文にも広げる。PostgreSQL の表を空にする文に、表を加える |
| `memlock` | 待つこと、ほかの利用者を待たないこと、取り消し、項目を消すこと | `-race` を有効にする(今の `make server-test` の通り) |
| `fileguidance`、`slogevents`、`httpapi` | 案内の文面と言語、種類の名前、4つの経路と、送信元の確認 | 今の通り |
| `cmd/server` | 通し。同時の要求(DD-17 の (3))は、一時的なファイル | 今の通り |
| `client/src/chat`、`client/src/ui` | 画面の操作、文言の対応表 | 今の通り |
| `e2e/tests` | 仕様が、E2Eテストを割り当てた基準 | 今の通り。案内から、行き先を取り出す補助を加える |

| 基準 | 置き場所と、確かめる境界 |
|---|---|
| SR-01 | 通し(案内、大文字、申し込みだけでは変わらない)。`usecase`(判定の順)。E2E |
| SR-02 | 通し(完了、別のブラウザ、ログイン状態を与えない、起動し直し)。`sqlstore`(開き直しの後も残る)。E2E |
| SR-03 | 通し(応答が同じ、案内がない、登録の申し込みが残る)。`usecase`(出力ポートを呼ばない) |
| SR-04 | `sqlstore`(置き換えた後、以前の資格で引けない)。通し |
| SR-05 | `domain`(1時間の直前と、ちょうど)。`usecase`(理由に依らず同じ、検証の結果を示さない、排他の中の引き直し、一方が置き換えた後の応答)。`sqlstore`(同じ資格での、同時の呼び出し)。通し(行き先を開いた時点、同時の2つの完了) |
| SR-06 | `usecase`(以前の秘密と同じ、資格を使用済みにしない)。通し(長さと文字の境界、入力し直せる)。E2E |
| SR-07 | 通し(5回目と6回目、24時間、20回目と21回目、登録の申し込みと別、完了を数えない)。`usecase`(上限の順) |
| SR-08 | `fileguidance`(文面、宛先、言語、期限の形)。通し(言語、対応する言語でない値、ログ)。E2E |
| SR-09 | 通し(書き出せない場所)。`usecase`(記録) |
| SR-10 | 通し(上限に達した後の完了と、ログイン。送信元ごとの数) |
| SR-11 | `sqlstore`(期限を過ぎたものを消す、使用済みと、置き換えた資格が残らない)。通し(時刻を進めて、定期的な処理を呼ぶ) |
| SR-12 | 通し。`sqlstore`(開き直し)。E2E |
| SR-13 | `usecase`(順、数え方、129文字、成功で消す)。通し(10回目と11回目、15分、ログインの数と別) |
| SR-14 | `usecase`(検証が、照合の前。数えない)。通し(応答が、現在の秘密の正否に依らない)。E2E |
| SR-15 | 通し(2つのブラウザ、配信の接続への知らせ、写し取った資格、別の利用者のログイン状態)。`sqlstore`(すべて消して、返す)。E2E |
| SR-16 | 通し(もう一方の無効、操作したブラウザのタブ)。`sqlstore`(除いた行を、書き換えない)。E2E |
| SR-17 | `usecase`(ログインの引き直しの、2つの順)。`sqlstore`(同じ `from` での、同時の呼び出し)。`memlock`。通し(同時の変更、同時のログイン) |
| SR-18 | 通し(配信に届く、プレゼンスの変化) |
| SR-19 | 通し(ログイン状態がない、無効、見分ける値が合わない、余分な項目、ログイン状態のない再設定) |
| SR-20 | `sqlstore`(以前の値が残らない、資格の列は、変換した値だけ)。通し(ログと応答) |
| SR-21 | `usecase`(出来事)。`slogevents`(名前)。通し(ログに、連絡先がない) |
| SR-22 | 通し(応答、ログ)。`sqlstore`(値が、文として解釈されない) |
| SR-23 | `httpapi`(4つの経路の、別のオリジン) |
| SR-24 | `usecase`(出力ポートの失敗、排他を得られない)。`sqlstore`(途中の失敗)。`client/src/chat`(操作できなかった表示) |
| SR-25 | 文書の確認(実装の順序 5) |
| SR-26 | `client/src/ui`(対応表)。E2E(2つの表示言語で実行する) |
| SR-27 | 本書(DD-18、「そのほか」の `memlock`)。`make check` |

## 実装の順序

1. **構造の検査の設定と、加えるだけの境界**: `server/.go-arch-lint.yml` に、`memlock` を割り当てる。ドメイン、出力ポートの、新しいインターフェイス、出来事の種類、エラーの値、入力ポート、`memlock`、`slogevents` の名前と、それぞれのテスト。
2. **保管**: 表、`Resets`、`AccountStore` の3つの操作(出力ポート、保管のアダプター、ユースケースのテストの偽の実装)と、保管のアダプターのテスト。
3. **案内**: `SendSecretReset`(出力ポート、案内のアダプター、ユースケースのテストの偽の実装)、雛形のファイル、テスト。
4. **ユースケース**: 4つのユースケース、`Login`、`Sweep` と、テスト。`Login` と `Sweep` の作り方が変わるため、組み立てのうち、この2つに渡す部分を、ここで直す。
5. **ハンドラー、組み立て、通しのテスト**: 4つの経路、理由から応答への対応、組み立て。[取得する個人データの一覧](../personal-data.md)を直す(SR-25)。秘密の計算の時間を、計測する。
6. **クライアント**: 通信、状態と手順、表示、文言と、テスト。
7. **E2Eテストと、README**: README の、「案内を読む」と、「動作検証」の、仕様への参照を直す。

## 実装の工程で確かめること

| 確かめていないこと | 手段 | 満たせなかった場合 |
|---|---|---|
| 排他を通さない申し込み(`Resets.Replace`)と、`ResetSecret` が、保管先の上で、同時になる場合の結果(ADR-0027) | 手順 2 の、保管のアダプターのテスト(両方の保管先) | 申し込みが先、置き換えが先の、どちらにもならない場合は、開発者に相談する |
| SQLite での、同時の `ResetSecret` と、条件を付けた書き換え(ADR-0027 の (b)〜(d)) | 同上 | 保管先ごとの文に分けて足りるかを確かめ、足りなければ、開発者に相談する |
| トランザクションの中で、消した行を返す文を、複数行、読めること(今は、トランザクションの外でだけ、使っている) | 同上 | 見分ける値を、消す前に引く形に替える |
| 排他のアダプターの、同時の要求での振る舞い(ADR-0027) | 手順 1 の、`memlock` のテスト | 実装を直す |
| 端末が、要求を取り消した(接続を閉じた)ときに、サーバーの、要求の ctx が終わること(DD-6。AIの理解であり、確かめていない) | 手順 5 で、通しのテストか、手元の実行 | 排他のアダプターに、待つ時間の上限(5秒)を置く(DD-6 を直す) |
| 照合と変換の、1回の時間。排他を保つ時間。`-race` を有効にしたテストの時間(ADR-0027、DD-18) | 手順 5 で、計測する | 端末の待つ時間(10秒)に対して、長すぎる場合と、テストの時間が、妨げになる場合は、開発者に相談する |

## 完了時に行うこと

- **アーキテクチャ概要に書くもの**: 配置と、パッケージの表(`memlock`)。境界要素の名前(入力ポートの4つの口、`ResetStore`、`UserLock`)。「実行時の構成」の、プロセスのメモリに保持するもの(排他)。「操作にまたがる決まり」(置き換えの後の、知らせ、数、記録の順。排他と、枠を得る順)。「レビューで確かめる事項」(本書「ユースケース」の2つ。複数サーバー構成では、`memlock` を差し替えること)。
- **後続のスライスに送る事項**: 仕様「後続に送る事項」と、ADR-0027「帰結」(連絡先の変更と、退会で、資格の行を消す操作を加える。秘密の書き換えと、ログイン状態の保管を加える場合は、排他を通す)にあるもののほかは、ない。
- **本書にだけある理由**: DD-6(上限を置かない)、DD-7(得る順)、DD-9(変更の判定を、排他の中に置く)、DD-11(ログインの引き直しの位置)のうち、残すものを、開発者に確かめる。
