#!/usr/bin/env bash
# 開発の流れのセクションを、GitHub Actions のランナーの上でつなぐ手順(.github/relay/README.md)。
# .github/workflows/relay.yml と relay-section.yml が呼ぶ。開発者の端末では、使わない。
#
#   relay.sh plan      入力を確かめ、行うセクションの一覧を求める
#   relay.sh comment   指摘の反映の前の承認に、開発者が書いたコメント(開発者の判断)を取得する
#   relay.sh install   Claude Code を、設定(config.json)の版で導入する
#   relay.sh run       1つのセクションを行う(Claude Code のセッションを起こす。実装では、手順ごとに起こす。
#                      モードが auto の指摘の反映では、先に、判断のセッションを起こす。モードが auto の実装では、
#                      セッションに添える指示に、implement-auto.md を加える)
#   relay.sh push      セクションのコミットを、スライスのブランチへプッシュする
#
# 入力は、環境変数で受け取る(ワークフローの式を、シェルの文に埋め込まない)。
# セクションの指示は、.claude/skills/slice/ にある。本書は、セクションの内容を持たない。
set -euo pipefail

tools="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
config="$tools/config.json"

# 起こすときに、始めるセクションとして選べるもの。順は、.claude/skills/slice/SKILL.md の通りである。
# 完了の処理(finish)は、動作検証の後に、開発者が呼ぶ。
# 指摘の反映(revise)は、レビューに続けて行う(レビューの報告が要るため、始めるセクションには、選べない)。
order=(spec review-spec adr review-adr design review-design implement review-implement pr)

# レビューと、指摘の反映を行う工程。
stages='spec|adr|design|implement'

# モデルの設定を引く名前(スキルのセクションの名前)。
model_keys='default|spec|adr|design|implement|review|judge|revise|pr'

# 報告の、進めるかどうかの行(system-prompt.md が求める)。
relay_line='^[[:space:]`*]*RELAY:[[:space:]]*(continue|next|stop)[[:space:]`*]*$'

# 実装のセクションで、続けて起こすセッションの数の上限(詳細設計の手順ごとに、1つ)。報告が、いつまでも
# 「手順が残っている」と書く場合に、止めるためである。
max_steps=20

die() {
  echo "::error::relay: $*" >&2
  exit 1
}

# 実行の記録(ジョブの要約)に書く。
note() {
  printf '%s\n' "$*" >> "${GITHUB_STEP_SUMMARY:-/dev/stderr}"
}

# 報告を、ジョブのログにも出す。要約は、API では取得できず、ログは、`gh run view --log` で読めるためである。
# 報告の中の、ワークフローのコマンドの形の行(`::error::` など)が、実行されないように、出す間は止める。
log_report() {
  local token
  token="$(openssl rand -hex 16)"
  echo "::group::報告($1)"
  echo "::stop-commands::$token"
  cat "$2"
  echo
  echo "::$token::"
  echo "::endgroup::"
}

output() {
  printf '%s=%s\n' "$1" "$2" >> "${GITHUB_OUTPUT:-/dev/stdout}"
}

valid_branch() {
  [[ "$1" =~ ^feature/[a-z0-9][a-z0-9-]*$ ]]
}

# 仕様作成の対象(対象のユースケースと、スライスの名前)。`/slice spec` の引数として、そのまま渡す。
# 英数字と、空白、`_`、`-` に限る。
valid_target() {
  [[ "$1" =~ ^[A-Za-z0-9][A-Za-z0-9\ _-]*$ ]]
}

# モデルの上書き(「<名前>=<モデル>:<effort>」を、空白で区切ったもの)の形を確かめる。
check_models() {
  local item
  for item in ${RELAY_MODELS:-}; do
    [[ "$item" =~ ^($model_keys)=[A-Za-z0-9._-]*(:(low|medium|high|xhigh|max))?$ ]] \
      || die "models の形が、正しくありません: $item(例: implement=claude-fable-5-2:high default=:medium)"
    [[ "$item" != *= ]] || die "models に、モデルも effort もない項目があります: $item"
  done
}

# セクションのモデルと effort を求め、model と effort に置く。
# 優先の順は、起動のときの上書き(セクション、default)、設定のセクション、設定の default。
# 使わせないツール(disallowed、カンマ区切り)と、サブエージェントのモデル(subagent_model。ない場合は、空)は、
# 設定のセクション、設定の default の順に求める。上書きはできない。
resolve() {
  local section="$1" key item value
  model="$(jq -r --arg s "$section" '.sections[$s].model // .default.model' "$config")"
  effort="$(jq -r --arg s "$section" '.sections[$s].effort // .default.effort' "$config")"
  disallowed="$(jq -r --arg s "$section" '.sections[$s].disallowed_tools // .default.disallowed_tools // [] | join(",")' "$config")"
  subagent_model="$(jq -r --arg s "$section" '.sections[$s].subagent_model // .default.subagent_model // ""' "$config")"
  for key in default "$section"; do
    for item in ${RELAY_MODELS:-}; do
      [[ "$item" == "$key="* ]] || continue
      value="${item#*=}"
      [[ -z "${value%%:*}" ]] || model="${value%%:*}"
      [[ "$value" != *:* ]] || effort="${value#*:}"
    done
  done
}

# 環境に、承認する者(Required reviewers)の設定があることを、確かめる。環境は、ない場合に、保護のないものが
# 作られるため、設定がないまま、止まらずに進むことがないように、先に確かめる。
require_reviewers() {
  local name="$1" reviewers
  reviewers="$(gh api "repos/${GITHUB_REPOSITORY:?}/environments/$name" \
    --jq '[.protection_rules[]? | select(.type == "required_reviewers")] | length' 2>/dev/null || echo 0)"
  [[ "$reviewers" =~ ^[1-9] ]] \
    || die "環境 $name に、承認する者(Required reviewers)の設定を、確かめられません。.github/relay/README.md「準備(GitHub の側の設定)」の通りに、設定します"
}

cmd_plan() {
  local from="${RELAY_FROM:?}" target="${RELAY_TARGET:-}" branch="${RELAY_BRANCH:-}" mode="${RELAY_MODE:?}"
  local run="," found=false section count=0 stage

  for section in "${order[@]}"; do
    [[ "$section" != "$from" ]] || found=true
    ! $found || { run+="$section,"; count=$((count + 1)); }
  done
  $found || die "from の値が、正しくありません: $from"

  if [[ "$from" == spec ]]; then
    valid_target "$target" \
      || die "from が spec の場合は、target に、対象のユースケースと、スライスの名前を、英数字で指定します(例: UC-05 profile)"
    [[ -z "$branch" ]] || die "from が spec の場合は、branch を指定しません(ブランチは、仕様作成のセクションが作る)"
  else
    valid_branch "$branch" || die "from が spec でない場合は、branch に、スライスのブランチを指定します(例: feature/profile)"
    [[ -z "$target" ]] || die "target を指定するのは、from が spec の場合だけです"
  fi
  [[ "$mode" =~ ^(step|nonstop|auto)$ ]] || die "mode の値が、正しくありません: $mode"
  check_models
  [[ "${RELAY_HAS_TOKEN:-}" == true ]] \
    || die "秘密 CLAUDE_CODE_OAUTH_TOKEN が、登録されていません。.github/relay/README.md「準備(GitHub の側の設定)」の通りに、設定します"

  # 止めるモードでは、2つめからのセクションの前で、環境 relay-step の承認を待つ。
  [[ "$mode" != step || "$count" -le 1 ]] || require_reviewers relay-step
  # 指摘の反映の前では、環境 relay-revise-<工程> の承認を待つ(開発者の判断を、コメントで受け取る)。
  # モードが auto の場合は、待たない(判断は、AIが行う)。環境は、使わない。
  for stage in ${stages//|/ }; do
    [[ "$mode" == auto || "$run" != *",review-$stage,"* ]] || require_reviewers "relay-revise-$stage"
  done

  output run "$run"
  note "## リレー"
  if [[ "$from" == spec ]]; then
    note "- 仕様作成の対象: \`$target\`"
  else
    note "- ブランチ: \`$branch\`"
  fi
  note "- 行うセクション: \`${run//,/ }\`(レビューの後に、指摘の反映を行う)"
  if [[ "$mode" == auto ]]; then
    note "- モード: \`$mode\`(承認を待たない。レビューの指摘への判断は、AIが行う。仕様は、開発者が読む前に、確定とする。実装は、開発者の回答のない点を、詳細設計の案のまま行う)"
  else
    note "- モード: \`$mode\`"
  fi
  note "- モデルの上書き: \`${RELAY_MODELS:-(なし)}\`"
  note "- セッションの流れの保存(artifact): \`${RELAY_ARTIFACT:-false}\`"
}

# 指摘の反映の前の承認に、開発者が書いたコメントを取得する。コメントが、`/slice revise` に渡す、開発者の判断になる。
# 承認の記録は、実行ごとに取得でき、環境の名前と、コメントと、承認した者を持つ(時刻は、持たない)。工程ごとに
# 環境を分けているのは、記録を、環境の名前で見分けるためである。
# 結果: revise(コメント。ない場合は、空)、approver(承認した者)。
cmd_comment() {
  local stage="${RELAY_STAGE:-}" name json picked n=0 comment approver delimiter
  [[ "$stage" =~ ^($stages)$ ]] || die "指摘の反映の工程が、正しくありません: $stage"
  name="relay-revise-$stage"

  for _ in 1 2 3; do
    json="$(gh api "repos/${GITHUB_REPOSITORY:?}/actions/runs/${GITHUB_RUN_ID:?}/approvals")" \
      || die "承認の記録を、取得できません"
    picked="$(jq -c --arg e "$name" \
      '[.[] | select(.state == "approved" and any(.environments[]?; .name == $e))] | unique_by(.comment)' <<< "$json")"
    n="$(jq 'length' <<< "$picked")"
    [[ "$n" == 0 ]] || break
    sleep 5
  done
  [[ "$n" != 0 ]] || die "環境 $name の承認の記録が、ありません"
  # 実行をやり直した場合などに、同じ環境の記録が、複数になりうる。記録は、時刻を持たず、並びの順も、定めがない。
  [[ "$n" == 1 ]] \
    || die "環境 $name の承認の記録に、異なるコメントが、${n}件あります。どれが、今回の判断かを、見分けられません。from に review-$stage を指定して、起こし直します"

  comment="$(jq -r '.[0].comment // ""' <<< "$picked")"
  approver="$(jq -r '.[0].user.login // ""' <<< "$picked")"
  [[ "$approver" =~ ^[A-Za-z0-9-]+$ ]] || approver=""
  # 空白だけのコメントは、ないものとする。
  [[ -n "${comment//[[:space:]]/}" ]] || comment=""

  note "## 指摘の反映(\`$stage\`)の前の承認"
  note ""
  if [[ -z "$comment" ]]; then
    if [[ "$stage" == spec ]]; then
      note "承認に、コメントが、ありません。指摘の反映を行わずに、仕様を確定とします。"
    else
      note "承認に、コメントが、ありません。指摘の反映を行わずに、次のセクションに進みます。"
    fi
  else
    note "承認した者: \`${approver:-(不明)}\`。コメント(開発者の判断)は、次の通りです。"
    note ""
    note "$(sed 's/^/> /' <<< "$comment")"
  fi

  output approver "$approver"
  if [[ -z "$comment" ]]; then
    output revise ""
    return 0
  fi
  delimiter="RELAY_$(openssl rand -hex 16)"
  {
    echo "revise<<$delimiter"
    printf '%s\n' "$comment"
    echo "$delimiter"
  } >> "${GITHUB_OUTPUT:-/dev/stdout}"
}

cmd_install() {
  local version
  version="$(jq -r '.claude_code_version' "$config")"
  npm install --global --no-fund --no-audit "@anthropic-ai/claude-code@$version"
  claude --version
}

# Claude Code を、1回呼ぶ。セッションは、呼ぶたびに、新しく始まる。失敗と、進めないという報告は、status を
# stop にして戻る(スクリプトは、止めない)。報告の最後の行が `RELAY: next` の場合は、status を next にする。
#   $1: 記録の名前  $2: モデルの設定を引く名前  $3: 指示
#   $4: セッションに添える指示(system-prompt.md)に続けて加える、定めのファイル(省いてよい)
# 結果: $out/<名前>.md(報告)。
# セッションの流れ(stream-json)を、$out/<名前>.jsonl に残す。起こすときに求めた場合は、ジョブが、$out を、
# artifact として保存する(途中で取り消した場合にも、そこまでの流れが残る)。
run_claude() {
  local name="$1" key="$2" prompt="$3" extra="${4:-}"
  local stream="$out/$name.jsonl" json="$out/$name.json" report="$out/$name.md" rc=0 last denials
  local results="$out/$name.results.jsonl" count system="$tools/system-prompt.md"
  resolve "$key"

  # 加える定めがある場合は、1つのファイルにつないで渡す(添える指示の引数を、2つ並べられるかは、確かめていない)。
  if [[ -n "$extra" ]]; then
    system="$out/$name.system-prompt.md"
    cat "$tools/system-prompt.md" "$extra" > "$system"
  fi

  local args=(--print "$prompt" --model "$model" --effort "$effort" --permission-mode "$permission_mode"
    --output-format stream-json --verbose --append-system-prompt-file "$system")
  # 設定が挙げるツールを、使わせない。値を複数取る引数のため、後ろに置く。
  [[ -z "$disallowed" ]] || args+=(--disallowedTools "$disallowed")
  # 報告のファイル(作業のディレクトリの外)を、読めるようにする。値を複数取る引数のため、最後に置く。
  args+=(--add-dir "$out")
  # サブエージェントを、本体と別のモデルで動かす。会話を引き継ぐサブエージェント(fork)は、本体のモデルで
  # 動き、この指定が効かないため、起こせなくする。指定がないセクションでは、何も渡さない(本体のモデルで動く)。
  local vars=()
  [[ -z "$subagent_model" ]] || vars+=(CLAUDE_CODE_SUBAGENT_MODEL="$subagent_model" CLAUDE_CODE_FORK_SUBAGENT=0)

  echo "relay: $name を始めます(モデル $model、effort $effort、サブエージェントのモデル ${subagent_model:-本体と同じ}、使わせないツール ${disallowed:-なし})。"
  (cd "$repo" && env "${vars[@]}" claude "${args[@]}" < /dev/null > "$stream" 2> "$out/$name.err") || rc=$?
  # 流れの result の行を、取り出す。途中で終わった場合の、壊れた行は、読み飛ばす。
  # result は、会話が区切れるたびに出る(背景の実行の通知で、会話が続いた場合など)。最後のものを、結果とする
  # (--output-format json の出力と、同じ形)。
  jq -c -R 'fromjson? | select(type == "object" and .type == "result")' "$stream" > "$results" 2> /dev/null || true
  count="$(wc -l < "$results")"
  tail -n 1 "$results" > "$json"

  note ""
  note "## $name"
  note ""
  note "モデル \`$model\`、effort \`$effort\`、サブエージェントのモデル \`${subagent_model:-本体と同じ}\`、使わせないツール \`${disallowed:-なし}\`"
  note ""
  # 使わせないツールが、セッションの使えるツールの一覧(init)から、外れたか。
  if [[ -n "$disallowed" ]]; then
    note "$(jq -R -s -r --arg d "$disallowed" '
      ($d | split(",")) as $deny
      | [split("\n")[] | fromjson? | select(type == "object" and .type == "system" and .subtype == "init") | .tools // []][0] as $tools
      | if $tools == null then "使えるツールの一覧を、流れから読めませんでした。"
        else ([$tools[] | select(. as $t | $deny | index($t))]) as $left
        | if ($left | length) == 0 then "使わせないツールは、使えるツールの一覧から、外れています。"
          else "**使わせないツールのうち、\($left | join("、")) が、使えるツールの一覧に、残っています。**" end
        end
    ' "$stream" 2> /dev/null || echo "使えるツールの一覧を、流れから読めませんでした。")"
    note ""
  fi
  # 5時間の枠などの使用率(流れの rate_limit_event)の、最初の記録と、最後の記録。
  note "$(jq -R -s -r '
    [split("\n")[] | fromjson? | select(type == "object" and .type == "rate_limit_event") | .rate_limit_info.unifiedWindows // empty] as $w
    | def pct($x): if $x == null then "?" else "\($x * 100 | round)%" end;
    if ($w | length) == 0 then "使用率: 流れに、記録がありません。"
    else "使用率(最初の記録 → 最後の記録): " + ([$w[-1] | keys_unsorted[] as $k
      | "\($k) \(pct([$w[][$k].utilization // empty][0])) → \(pct([$w[][$k].utilization // empty][-1]))"] | join("、"))
    end
  ' "$stream" 2> /dev/null || echo "使用率: 流れを、読めませんでした。")"
  note ""
  # ツールの呼び出しの数(本体の会話)と、サブエージェントの応答の数。
  note "$(jq -R -s -r '
    [split("\n")[] | fromjson? | select(type == "object" and .type == "assistant")] as $a
    | ($a | map(select(.parent_tool_use_id == null) | .message.content[]? | select(.type == "tool_use") | .name)
        | group_by(.) | map("\(.[0]) \(length)") | join("、")) as $main
    | ($a | map(select(.parent_tool_use_id != null) | .message.id) | unique | length) as $sub
    | "ツールの呼び出し(本体の会話): \(if $main == "" then "なし" else $main end)。サブエージェントの応答: \($sub)件"
  ' "$stream" 2> /dev/null || echo "ツールの呼び出し: 流れを、読めませんでした。")"
  note ""

  if ! jq -e 'type == "object" and has("result")' "$json" > /dev/null 2>&1; then
    status=stop
    note "**セッションが、結果を返しませんでした(終了コード $rc)。**"
    tail -n 20 "$out/$name.err" >&2 || true
    return 0
  fi

  # 報告は、すべての result をつなぐ(最後の行は、最後の result のもの)。最後の result だけでは、
  # 先の result にある報告が、落ちるためである。
  jq -r -s 'map(.result // "") | join("\n\n---\n\n")' "$results" > "$report"
  [[ "$count" -le 1 ]] \
    || note "> 結果が、${count}件ありました(背景の実行の通知などで、会話が続いたため)。報告は、すべてをつないで載せます。"
  # 消費の量。費用は、API の料金に換算した目安である(サブスクリプションの資格では、請求されない)。
  # ターン、時間、トークンは、result ごとの値の和である。費用は、セッションの累計である(最後の result の値)。
  # トークンは、本体の会話の分である。
  note "$(jq -r -s '
    .[-1] as $last
    | def total(f): map(f // 0) | add;
    "消費: 費用の目安 $\($last.total_cost_usd // 0 | . * 100 | round / 100)、ターン \(total(.num_turns))、時間 \(total(.duration_ms) | . / 60000 | . * 10 | round / 10) 分、トークン(入力 \(total(.usage.input_tokens))、キャッシュの作成 \(total(.usage.cache_creation_input_tokens))、キャッシュの読み出し \(total(.usage.cache_read_input_tokens))、出力 \(total(.usage.output_tokens)))"
  ' "$results")"
  note ""
  # モデルごとの消費(サブエージェントと、本体の会話の外の呼び出しを、含む)。セッションの累計である。
  note "モデルごとの消費:"
  note ""
  note "$(jq -r '
    (.modelUsage // {}) | to_entries[] | .key as $k | .value as $v
    | "- `\($k)`: 費用の目安 $\($v.costUSD // 0 | . * 100 | round / 100)、トークン(入力 \($v.inputTokens // 0)、キャッシュの作成 \($v.cacheCreationInputTokens // 0)、キャッシュの読み出し \($v.cacheReadInputTokens // 0)、出力 \($v.outputTokens // 0))"
  ' "$json")"
  note ""
  denials="$(jq -r -s '[.[].permission_denials[]?] | unique_by(.tool_use_id) | length' "$results")"
  cat "$report" >> "${GITHUB_STEP_SUMMARY:-/dev/stderr}"
  log_report "$name" "$report"
  note ""
  [[ "$denials" == 0 ]] || note "> 許可されなかった操作が、${denials}件ありました。"

  if [[ "$rc" != 0 || "$(jq -r '.is_error' "$json")" != false ]]; then
    status=stop
    note "**セッションが、エラーで終わりました(終了コード $rc、$(jq -r '.subtype // "不明"' "$json"))。**"
    return 0
  fi

  # 報告の最後の行(system-prompt.md が求める)。ない場合は、進めない。
  last="$(grep -v '^[[:space:]]*$' "$report" | tail -n 1 | tr -d '`*[:space:]' || true)"
  if [[ "$last" == "RELAY:next" ]]; then
    status=next
  elif [[ "$last" != "RELAY:continue" ]]; then
    status=stop
    [[ "$last" == "RELAY:stop" ]] || note "**報告の最後の行に、\`RELAY: continue\` も \`RELAY: next\` も \`RELAY: stop\` も、ありません。進めません。**"
  fi
}

# 実装を、詳細設計の手順ごとに、新しいセッションで行う(`/slice implement next`)。セッションは、手順を1つ行って
# コミットし、手順が残っている場合は、`RELAY: next` で終える。1つのセッションで通すと、文脈が積み上がり、
# ターンごとに、その全体を読み直すためである。済んだ手順は、コミットとして残り、途中で止まった場合は、
# 同じセクションを起こし直すと、続きの手順から始まる。
# モードが auto の場合は、セッションに、開発者の回答のない点で止めず、詳細設計の案のまま実装する定め
# (implement-auto.md)を添える。実装の指示は、回答のない点が、行う手順に関わる場合に、手順の前で止めると定めて
# おり、添えない場合は、判断のセッションが開発者に残した点で、止まるためである(README.md「レビューの指摘への
# 判断を、AIに任せる」)。
# 結果: $out/implement-<回>.md(セッションごとの報告)、$out/implement.md(すべてをつないだもの)。
run_implement() {
  local n=1 head extra=""
  [[ "${RELAY_AUTO:-false}" != true ]] || extra="$tools/implement-auto.md"
  while :; do
    head="$(git -C "$repo" rev-parse HEAD)"
    # run_claude は、status を、進める向きには、変えない。前の回の next を、残さない。
    status=continue
    run_claude "implement-$n" implement "/slice implement next" "$extra"
    [[ "$status" == next ]] || break
    if [[ "$(git -C "$repo" rev-parse HEAD)" == "$head" ]]; then
      status=stop
      note "**手順が残っていると報告しましたが、手順のコミットが、ありません。進めません。**"
      break
    fi
    if [[ -n "$(git -C "$repo" status --porcelain --untracked-files=no)" ]]; then
      status=stop
      note "**手順のコミットの後に、コミットしていない変更が、残っています。次の手順に、進めません。**"
      break
    fi
    if ((n >= max_steps)); then
      status=stop
      note "**実装のセッションが、上限(${max_steps}回)に達しました。進めません。**"
      break
    fi
    n=$((n + 1))
  done

  local i
  : > "$out/implement.md"
  for ((i = 1; i <= n; i++)); do
    [[ -s "$out/implement-$i.md" ]] || continue
    {
      echo "<!-- 実装のセッション $i -->"
      echo
      # 進めるかどうかの行は、セッションごとのものである。つないだ報告には、残さない。
      grep -v -E "$relay_line" "$out/implement-$i.md" || true
      echo
    } >> "$out/implement.md"
  done
}

# レビューの指摘の反映を行う。レビューとは、別のジョブの、新しいセッションである(間に、開発者の承認を待つため、
# レビューのセッションを、続けられない)。レビューの報告と、開発者の判断(承認のコメント)を、ファイルで渡す。
# 仕様(spec)では、承認が、仕様を確定とする判断を兼ねる(README.md「レビューの指摘に、判断を示す」)。
# コメントがない承認でも、確定とするために、行う。確定としない場合の見分けは、セッションに任せる。
run_revise() {
  local stage="$1" today who
  [[ "$stage" =~ ^($stages)$ ]] || die "指摘の反映の工程が、正しくありません: $stage"
  today="$(TZ="$(jq -r '.timezone' "$config")" date +%F)"
  if [[ "${RELAY_AUTO:-false}" == true ]]; then
    run_judged_revise "$stage" "$today"
    return 0
  fi
  who="開発者(GitHub の利用者 \`${RELAY_APPROVER:-不明}\`)"

  if [[ -z "${RELAY_REVISE//[[:space:]]/}" ]]; then
    [[ "$stage" == spec ]] || die "開発者の判断(承認のコメント)が、渡されていません"
    {
      echo "\`/slice revise\` に渡す、開発者の判断です(工程は、\`spec\`)。"
      echo
      echo "# 開発者の判断"
      echo
      echo "${who}は、$today に、リレーの承認を、コメントを書かずに行いました。リレーでは、この承認が、レビューの指摘を反映せずに、仕様を確定とする、開発者の判断です(\`.github/relay/README.md\`「レビューの指摘に、判断を示す」)。仕様を確定とするだけの呼び出し(\`/slice revise 確定\`)として、行ってください。"
    } > "$out/revise-input-$stage.md"
    run_claude "revise-$stage" revise "/slice revise $out/revise-input-$stage.md"
    return 0
  fi

  [[ -n "${RELAY_REVIEW_REPORT:-}" ]] || die "レビューの報告が、渡されていません"
  {
    echo "\`/slice revise\` に渡す、レビューの報告(工程は、\`$stage\`)と、開発者の判断です。"
    echo
    echo "# レビューの報告"
    echo
    # 進めるかどうかの行は、レビューのセッションのものである。渡す報告には、残さない。
    grep -v -E "$relay_line" <<< "$RELAY_REVIEW_REPORT" || true
    echo
    echo "# 開発者の判断"
    echo
    echo "次は、${who}が、$today に、リレーの承認のコメントとして示した判断です。反映するのは、ここで選ばれた指摘に限ります。"
    echo
    printf '%s\n' "$RELAY_REVISE"
    if [[ "$stage" == spec ]]; then
      echo
      echo "# 仕様の確定(リレーの定め)"
      echo
      echo "リレーでは、指摘の反映の前の承認が、仕様を確定とする、開発者の判断($today)を兼ねます(\`.github/relay/README.md\`「レビューの指摘に、判断を示す」)。選ばれた指摘を反映した上で、仕様を確定としてください。"
      echo
      echo "ただし、次のいずれかに当たる場合は、確定とせず、案のままとします。反映できた指摘は、コミットし、当たった理由を報告に書いて、最後の行を \`RELAY: stop\` としてください。"
      echo
      echo "- 上の判断が、確定としないと示している。"
      echo "- 対応が分からないために、反映しなかった判断がある。"
      echo "- 指摘の箇所が、現在の内容と合わないために、反映しなかった指摘がある。"
    fi
  } > "$out/revise-input-$stage.md"

  run_claude "revise-$stage" revise "/slice revise $out/revise-input-$stage.md"
}

# モードが auto の場合の、指摘の反映。承認を待たず、レビューの指摘への判断を、AIが行ってから(`/slice judge`)、
# その判断を、開発者の判断の代わりに、`/slice revise` に渡す。リレーを auto で起こしたことが、判断をAIに任せ、
# 仕様では、反映した後の仕様を確定とする、開発者の判断である(README.md「レビューの指摘への判断を、AIに任せる」)。
# 判断と、指摘の反映は、別のセッションにする(判断は、成果物を直すセッションとは、別に行う。コミットしない)。
# 判断が、開発者に残した点は、反映せず、止めずに進む。
# 結果: $out/judge-<工程>.md(判断の報告)、$out/revise-<工程>.md(指摘の反映の報告)。
run_judged_revise() {
  local stage="$1" today="$2" review head who actor="${GITHUB_TRIGGERING_ACTOR:-}"
  [[ -n "${RELAY_REVIEW_REPORT:-}" ]] || die "レビューの報告が、渡されていません"
  [[ "$actor" =~ ^[A-Za-z0-9-]+$ ]] || actor="不明"
  who="開発者(GitHub の利用者 \`$actor\`)は、このリレーを起こすときに、レビューの指摘への判断を、AIに任せるモード(\`auto\`)を選びました(\`.github/relay/README.md\`「レビューの指摘への判断を、AIに任せる」)。"
  # 進めるかどうかの行は、レビューのセッションのものである。渡す報告には、残さない。
  review="$(grep -v -E "$relay_line" <<< "$RELAY_REVIEW_REPORT" || true)"

  {
    echo "\`/slice judge\` に渡す、判断が要る点の一覧です(工程は、\`$stage\`)。下の「レビューの報告」の、すべての番号が、対象です。"
    echo
    echo "# リレーの定め"
    echo
    echo "${who}この判断の結果は、開発者を経ずに、続くセッションの \`/slice revise\` に、そのまま渡ります。"
    echo
    echo "- 「直した方が良い点」も、点ごとに決めてください。選択肢は、勧める直し方の通りに反映する、別の直し方で反映する(直し方を書く)、反映しない、です。書き足しを勧める指摘は、\`CLAUDE.md\`「文書を、無駄に膨らませない」に照らして、確かめてください。"
    echo "- 決める点と、「開発者に残す点」の分け方は、\`/slice judge\` の指示の通りです。「直した方が良い点」にも、同じ分け方を当てます。"
    echo "- 「開発者に残す点」は、反映されません。成果物は、その点について、今の内容のまま、次のセクションに進みます。開発者は、Draft のプルリクエストで確かめます。残す点があるだけの場合は、報告の最後の行を \`RELAY: continue\` としてください。"
    echo "- 報告には、選んだ点(番号、選んだ案、理由、確かさ)と、開発者に残す点(番号、問い、残す理由)を、分けて書いてください。続くセッションは、この報告だけから、反映するものを求めます。"
    echo
    echo "# レビューの報告"
    echo
    printf '%s\n' "$review"
  } > "$out/judge-input-$stage.md"

  head="$(git -C "$repo" rev-parse HEAD)"
  run_claude "judge-$stage" judge "/slice judge $out/judge-input-$stage.md"
  [[ "$status" == continue ]] || return 0
  # 判断は、ファイルを編集せず、コミットしない。変更がある場合は、指摘の反映に、進めない。
  if [[ "$(git -C "$repo" rev-parse HEAD)" != "$head" ]]; then
    status=stop
    blocked="判断のセッション(コミットしない)が、コミットを作りました。指摘の反映を、行いません。"
    return 0
  fi
  if [[ -n "$(git -C "$repo" status --porcelain --untracked-files=no)" ]]; then
    status=stop
    note "**判断のセッションの後に、コミットしていない変更が、残っています。指摘の反映に、進めません。**"
    return 0
  fi

  {
    echo "\`/slice revise\` に渡す、レビューの報告(工程は、\`$stage\`)と、レビューの指摘への判断です。"
    echo
    echo "# レビューの報告"
    echo
    printf '%s\n' "$review"
    echo
    echo "# 判断(AIによる。リレーの定め)"
    echo
    echo "${who}下の「判断の報告」は、別のセッションの \`/slice judge\` が、$today に示したものです。開発者の判断の代わりに、これに従って、反映してください。"
    echo
    echo "- 反映するのは、判断の報告が、反映すると選んだ指摘と、選んだ案に限ります。「開発者に残す点」は、反映しません。"
    echo "- 出どころは、AIの判断(\`/slice judge\`、$today)として書きます。成果物に、「開発者の判断」とは、書きません。"
    echo "- コミットの本文に、AIの判断で反映したことと、「開発者に残す点」の番号と問いを、書いてください(開発者が、プルリクエストで確かめるためです)。"
    if [[ "$stage" == spec ]]; then
      echo "- 反映するものが、1つもない場合は、仕様を確定とするだけを行ってください(下の「仕様の確定」)。"
    else
      echo "- 反映するものが、1つもない場合は、成果物を読み直さず、コミットを作らずに、その旨を報告して、終えてください(最後の行は、\`RELAY: continue\`)。"
    fi
    echo
    echo "## 判断の報告"
    echo
    grep -v -E "$relay_line" "$out/judge-$stage.md" || true
    if [[ "$stage" == spec ]]; then
      echo
      echo "# 仕様の確定(リレーの定め)"
      echo
      echo "リレーを \`auto\` で起こしたことが、反映した後の仕様を確定とする、開発者の判断を兼ねます(\`.github/relay/README.md\`「レビューの指摘への判断を、AIに任せる」)。選ばれたものを反映した上で、仕様を確定としてください。「開発者に残す点」があることは、確定を妨げません。"
      echo
      echo "ただし、次のいずれかに当たる場合は、確定とせず、案のままとします。反映できたものは、コミットし、当たった理由を報告に書いて、最後の行を \`RELAY: stop\` としてください。"
      echo
      echo "- 判断の報告から、対応が分からないために、反映しなかった判断がある。"
      echo "- 指摘の箇所が、現在の内容と合わないために、反映しなかった指摘がある。"
    fi
  } > "$out/revise-input-$stage.md"

  run_claude "revise-$stage" revise "/slice revise $out/revise-input-$stage.md"
}

cmd_run() {
  local section="${RELAY_SECTION:?}" stage="${RELAY_STAGE:-}" expected="${RELAY_BRANCH:-}"
  repo="${RELAY_REPO:?}"
  # セッションの報告を置く先(ランナーの、一時のディレクトリ。リポジトリの外)。
  out="${RELAY_OUT:-${RUNNER_TEMP:?}/relay}"
  mkdir -p "$out"
  permission_mode="$(jq -r '.permission_mode' "$config")"
  status=continue

  git -C "$repo" config user.name "github-actions[bot]"
  git -C "$repo" config user.email "41898282+github-actions[bot]@users.noreply.github.com"
  # セクションは、対象を、git log main..HEAD から求める。
  git -C "$repo" show-ref --verify --quiet refs/heads/main || git -C "$repo" branch --quiet main origin/main

  local before after branch committed=false push=false report=""
  # セクションの途中で見つけた、プッシュしない理由(run_judged_revise が置く)。
  blocked=""
  before="$(git -C "$repo" rev-parse HEAD)"

  case "$section" in
    spec)
      valid_target "${RELAY_ARGS:-}" || die "仕様作成の対象が、正しくありません"
      [[ "$(git -C "$repo" branch --show-current)" == main ]] || die "仕様作成は、main から始めます"
      run_claude spec spec "/slice spec $RELAY_ARGS"
      ;;
    adr | design)
      run_claude "$section" "$section" "/slice $section"
      ;;
    implement)
      run_implement
      ;;
    review)
      [[ "$stage" =~ ^($stages)$ ]] || die "レビューの工程が、正しくありません: $stage"
      run_claude "review-$stage" review "/slice review $stage"
      report="$out/review-$stage.md"
      ;;
    revise)
      run_revise "$stage"
      ;;
    pr)
      run_claude pr pr "/slice pr"
      ;;
    *)
      die "セクションが、正しくありません: $section"
      ;;
  esac

  # `RELAY: next` は、実装のセクションだけが使い、run_implement が、受け取る。
  if [[ "$status" == next ]]; then
    status=stop
    note "**実装のほかのセクションが、\`RELAY: next\` と報告しました。進めません。**"
  fi

  branch="$(git -C "$repo" branch --show-current)"
  after="$(git -C "$repo" rev-parse HEAD)"
  [[ "$after" == "$before" ]] || committed=true

  note ""
  note "## 結果"
  note ""
  local problem=""
  if ! valid_branch "$branch"; then
    problem="ブランチが、\`feature/<名前>\` の形では、ありません(\`${branch:-(なし)}\`)。"
  elif [[ "$section" != spec && "$branch" != "$expected" ]]; then
    problem="ブランチが、指定されたもの(\`$expected\`)から、変わっています(\`$branch\`)。"
  elif ! git -C "$repo" merge-base --is-ancestor "$before" "$after"; then
    problem="セクションの前のコミットが、履歴から、除かれています。"
  elif [[ "$section" =~ ^(review|pr)$ ]] && $committed; then
    problem="コミットしないセクション(\`$section\`)が、コミットを作りました。"
  elif [[ -n "$blocked" ]]; then
    problem="$blocked"
  fi

  if [[ -n "$problem" ]]; then
    status=stop
    note "- **$problem プッシュしません。**"
  else
    if $committed; then
      push=true
      note "- コミット: $(git -C "$repo" rev-list --count "$before..$after")件(\`${after:0:7}\` まで)"
    else
      note "- コミット: なし"
    fi
    if [[ -n "$(git -C "$repo" status --porcelain --untracked-files=no)" ]]; then
      status=stop
      note "- **追跡しているファイルに、コミットしていない変更が、残っています。**"
    fi
    # ADR作成は、起こすADRがない場合に、コミットしない(続く、ADRのレビューと、指摘の反映は、行わない)。
    if [[ "$status" == continue && "$section" =~ ^(spec|design|implement)$ ]] && ! $committed; then
      status=stop
      note "- **成果物のコミットが、ありません。**"
    fi
  fi
  note "- ブランチ: \`${branch:-(なし)}\`"
  note "- 次のセクションに進めるか: \`$status\`"

  output branch "$branch"
  output committed "$committed"
  output push "$push"
  output status "$status"
  # レビューの報告は、続く、指摘の反映のジョブに渡す。
  if [[ -n "$report" && -s "$report" && -n "${GITHUB_OUTPUT:-}" ]]; then
    local delimiter
    delimiter="RELAY_$(openssl rand -hex 16)"
    {
      echo "report<<$delimiter"
      cat "$report"
      echo
      echo "$delimiter"
    } >> "$GITHUB_OUTPUT"
  fi
}

cmd_push() {
  local repo="${RELAY_REPO:?}" branch="${RELAY_PUSH_BRANCH:?}"
  valid_branch "$branch" || die "プッシュする先が、スライスのブランチでは、ありません: $branch"
  [[ "$(git -C "$repo" branch --show-current)" == "$branch" ]] || die "現在のブランチが、プッシュする先と、異なります"
  # 強制しない。リモートが先に進んでいる場合(開発者が、コミットを加えた場合)は、失敗する。
  git -C "$repo" push \
    "https://x-access-token:${GITHUB_TOKEN:?}@github.com/${GITHUB_REPOSITORY:?}.git" \
    "HEAD:refs/heads/$branch"
}

case "${1:-}" in
  plan) cmd_plan ;;
  comment) cmd_comment ;;
  install) cmd_install ;;
  run) cmd_run ;;
  push) cmd_push ;;
  *) die "使い方: relay.sh <plan|comment|install|run|push>" ;;
esac
