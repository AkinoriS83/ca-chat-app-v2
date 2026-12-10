# ca-chat-app-v2

Clean Architecture を実践して開発する、チャットアプリの雛形です。目的、機能スコープ、完了条件は、[企画書](docs/project-plan.md)にあります。

現在は、企画書、ユースケース記述、仮説と、ウォーキングスケルトン(テキスト1on1チャット)の仕様、ADRがあります。仕様は、確定しています。コードは、まだありません(2026-12-10)。

## 文書

| 文書 | 内容 |
|---|---|
| [docs/hypothesis.md](docs/hypothesis.md) | 仮説(構造を先に採用する理由、適用範囲、観察方法) |
| [docs/project-plan.md](docs/project-plan.md) | 企画書(目的、開発体制、機能スコープ、非機能要件の目標水準、完了条件、リスク) |
| [docs/use-cases.md](docs/use-cases.md) | ユースケース記述 |
| [docs/specs/walking-skeleton.md](docs/specs/walking-skeleton.md) | ウォーキングスケルトンの仕様(機能仕様、受け入れ基準、技術要素の決定の条件、後続に送る事項)。確定している |
| [docs/adr/index.md](docs/adr/index.md) | ADRの一覧(番号、題、スライス、状態、効力、探すための語)。ウォーキングスケルトンの設計で、技術要素と構造を決めたADR(ADR-0001〜ADR-0010)がある |
| [docs/design/walking-skeleton.md](docs/design/walking-skeleton.md) | ウォーキングスケルトンの詳細設計(これから、どう実装するか)。使い捨てであり、実装の完了後に、削除する |
| [docs/observations.md](docs/observations.md) | 観察記録(構造の先行実装が、妨げになった箇所と、助けになった箇所)。発生の都度、追記する |
| [CLAUDE.md](CLAUDE.md) | AIへの常設の指示(開発の流れ、文書の役割、判断の基準) |
| [.claude/rules/specs.md](.claude/rules/specs.md) | 仕様を、書く・直す・レビューするときの、AIへの指示 |
| [.claude/rules/adr.md](.claude/rules/adr.md) | ADRを、書く・直す・レビューするときの、AIへの指示 |

仕様(`docs/specs/`)、アーキテクチャ概要(`docs/architecture.md`)は、作った時点で、この表に加えます。ADR(`docs/adr/`)は、この表に列挙せず、ADRの一覧に加えます。

## 手順

端末に要るもの、準備、起動、検査とテスト、動作検証の手順は、まだありません。技術要素を決めて、実装した時点で、実際に行って確かめた手順を、本書に書きます。

## ライセンス

ソースコードは、MITライセンスでの公開を想定しています(企画書「目的」)。ライセンスの文面(`LICENSE`)は、まだ置いていません。
