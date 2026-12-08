# ca-chat-app-v2

Clean Architecture を実践して開発する、チャットアプリの雛形です。目的、機能スコープ、完了条件は、[企画書](docs/project-plan.md)にあります。

現在は、企画書、ユースケース記述、仮説と、ウォーキングスケルトン(テキスト1on1チャット)の仕様の案があります。仕様は、開発者のレビューの指摘を反映した案で、確定の前です。コードは、まだありません(2026-12-08)。

## 文書

| 文書 | 内容 |
|---|---|
| [docs/hypothesis.md](docs/hypothesis.md) | 仮説(構造を先に採用する理由、適用範囲、観察方法) |
| [docs/project-plan.md](docs/project-plan.md) | 企画書(目的、開発体制、機能スコープ、非機能要件の目標水準、完了条件、リスク) |
| [docs/use-cases.md](docs/use-cases.md) | ユースケース記述 |
| [docs/specs/walking-skeleton.md](docs/specs/walking-skeleton.md) | ウォーキングスケルトンの仕様(機能仕様、受け入れ基準、技術要素の決定の条件、後続に送る事項)。開発者のレビューの指摘を反映した案で、確定の前である(2026-12-08) |
| [CLAUDE.md](CLAUDE.md) | AIへの常設の指示(開発の流れ、文書の役割、判断の基準) |
| [.claude/rules/specs.md](.claude/rules/specs.md) | 仕様を、書く・直す・レビューするときの、AIへの指示 |

仕様(`docs/specs/`)、ADR(`docs/adr/`)、アーキテクチャ概要(`docs/architecture.md`)は、作った時点で、この表に加えます。

## 手順

端末に要るもの、準備、起動、検査とテスト、動作検証の手順は、まだありません。技術要素を決めて、実装した時点で、実際に行って確かめた手順を、本書に書きます。

## ライセンス

ソースコードは、MITライセンスでの公開を想定しています(企画書「目的」)。ライセンスの文面(`LICENSE`)は、まだ置いていません。
