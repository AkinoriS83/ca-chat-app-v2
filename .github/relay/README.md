# セクションをつなぐ仕組み(リレー)

開発の流れのセクション([.claude/skills/slice/SKILL.md](../../.claude/skills/slice/SKILL.md))のうち、仕様作成から、Draft のプルリクエストの作成までを、GitHub Actions の上で、順につなぎます(開発者の判断、2026-12-18。仕様作成と、ADR作成を加えたのは、開発者の判断、2026-12-21)。定義は、`.github/workflows/relay.yml` と `relay-section.yml`、手順と設定は、このディレクトリ(`.github/relay/`)です。使わない場合は、準備も、何も要りません。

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

詳細設計作成(design)から後のセクションは、GitHub Actions の上で、実行して確かめています(開発者が確かめた。2026-12-21 に、開発者が示した)。2026-12-21 に加えた、仕様作成と、ADR作成の分(spec から revise-adr まで)は、GitHub Actions の上では、実行していません。この分で確かめたのは、手順(`relay.sh` の `plan` と `run`)を、Claude Code と `gh` の代わりに、決まった結果を返すスクリプトを置いて、開発者の端末で実行することと、ワークフローが、YAML として読めることです。ワークフローの文法の検査(actionlint)は、この分を加えた後は、行っていません。

## 準備(GitHub の側の設定)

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

## 起こす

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

## レビューの指摘に、判断を示す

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

## 進み方と、止まったとき

- セッションの報告と、セッションごとの消費の量(費用の目安、ターン、時間、トークン、モデルごとの内訳、ツールの呼び出しの数、使用率)は、実行の記録(ジョブの要約)に載ります。リポジトリは、公開しているため、実行の記録は、誰でも読めます。
- 止めるモードでは、セクションの前で、承認を待ちます。プッシュされたコミットと、報告を確かめて、承認します。直す場合は、承認の前に、ブランチに、コミットを加えます。
- 次の場合は、ジョブが失敗し、後のセクションに進みません。セッションが、進めないと報告した(「行う前に、止める」に当たる点がある、など)。セッションが、エラーで終わった。コミットしていない変更が残った。セッションの後の `make check` が失敗した。
- 止まった場合にも、作られたコミットは、プッシュされています。ブランチと報告を確かめ、手元で直してから、続きのセクションを `from` に指定して、起こし直します。失敗したジョブの再実行(Re-run failed jobs)は、プッシュされたコミットの上で、同じセクションを、もう一度行うことになるため、使いません。
- implement のジョブは、セッションを、手順の数だけ起こします。ジョブを取り消した場合にも、済んだ手順のコミットは、プッシュします。`from` に `implement` を指定して起こし直すと、コミットがない手順から、続きます。
- セッションには、背景の実行を、使わせません(環境変数 `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS`)。終了の通知で、報告の後に会話が続き、最後の結果が、報告でなくなるためです。
- `artifact` を指定した場合は、セッションの流れ(セッションが読んだファイルと、コマンドの出力を含む)と報告を、ジョブごとに、7日間保存します。artifact は、GitHub のアカウントがあれば、誰でも取得でき、ログと異なり、秘密が伏せられません。保存したときは、取得して中身を確かめ、Claude の資格が含まれていれば、artifact を削除し、資格を無効にして、作り直します。
- pr まで終わった後は、手元で、ブランチを取得し、動作検証、`/slice finish`、プッシュ、`/slice pr` の順に進めます。

## モデル

セクションごとのモデルと effort は、[config.json](config.json) の `sections` にあります(開発者の判断、2026-12-18。`spec`、`adr` と、`default` のモデルは、開発者の判断、2026-12-21)。`sections` にないセクションは、`default` を使います。

- 起こすときに、`models` で上書きできます。`<名前>=<モデル>:<effort>` を、空白で区切って並べます(例: `implement=claude-fable-5-2:high default=:medium`)。モデルか、effort の一方は、省けます。`default=` は、すべてのセクションに当たります。
- spec、adr、design、review では、サブエージェントを起こすツール(`Agent`、`Task`、`Workflow`)を、使わせません(`disallowed_tools`。消費の量を、数倍にしうるため。起こすときには、上書きできません)。
- 導入する Claude Code の版(`claude_code_version`)は、開発者の手元の版(2.1.348。2026-12-18)に合わせてあります。手で改めます。
- セッションの、許可の方式(`permission_mode`)は、`auto` です(操作ごとに、別のモデルが、行ってよいかを判定する)。対応するモデルは、Claude Code Docs「Permission modes」に、Opus 4.6 以降、Sonnet 4.6 以降、Haiku 5.5、Fable とあります(2026-12-18 に、AIが、ページの要約を通して読んだ)。対応しないモデルを指定すると、承認が要る操作が退けられ、セクションが止まります。
- `timezone` は、開発者の判断に添える日付を求めるための、時間帯です。

## 留意点

- リレーのワークフローは、秘密(Claude の資格)を使い、スライスのブランチへ書き込みます。起こせるのは、リポジトリに書き込める者だけです。プルリクエストでの検査(`check.yml`)には、秘密も、書き込む権限も、加えていません。
- セッションには、リポジトリへ書き込む資格を、渡しません。プッシュは、セッションの後に、別のステップが、`feature/<名前>` のブランチにだけ、強制せずに行います。pr のセクションにだけ、プルリクエストを書き込める資格を渡します。
- セッションの環境には、Claude の資格があります。セッションが実行するテストと、依存物のコードも、この資格を読めます。漏れた疑いがある場合は、資格を無効にして、作り直し、秘密を登録し直します。
- ランナーの上でも、検査とテストのために、サーバーと保管先が、コンテナの中で起動します。プルリクエストでの検査と同じく、ポートを公開せず、ランナーは、ジョブの終わりに破棄されます。
