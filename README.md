# ca-chat-app-v2

Clean Architecture を実践して開発する、チャットアプリの雛形です。目的、機能スコープ、完了条件は、[企画書](docs/project-plan.md)にあります。

現在は、企画書、ユースケース記述、仮説と、ウォーキングスケルトン(テキスト1on1チャット)の仕様の案、ADRの案があります。仕様は、開発者のレビューの指摘を反映した案で、確定の前です。ADRは、開発者のレビューの前の案です。コードは、まだありません(2026-12-08)。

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

### ADR

ウォーキングスケルトンの設計で、技術要素と構造を決めるADRです。すべて、開発者のレビューの前の案です(2026-12-08)。

| ADR | 決めること |
|---|---|
| [ADR-0001](docs/adr/0001-layering-scope.md) | 層構造を適用する範囲 |
| [ADR-0002](docs/adr/0002-server-language.md) | サーバーの実装言語と、主な依存物 |
| [ADR-0003](docs/adr/0003-layer-composition.md) | 層の構成 |
| [ADR-0004](docs/adr/0004-client.md) | クライアントの実装の手段 |
| [ADR-0005](docs/adr/0005-communication.md) | 端末とサーバーの間の通信方式 |
| [ADR-0006](docs/adr/0006-message-store.md) | メッセージの保管先 |
| [ADR-0007](docs/adr/0007-delivery-registry.md) | 接続中の端末と、配信の宛先を保持する手段 |
| [ADR-0008](docs/adr/0008-check-and-test-tools.md) | 検査とテストの道具 |
| [ADR-0009](docs/adr/0009-dev-environment.md) | 開発環境を構築し、起動する手段 |
| [ADR-0010](docs/adr/0010-observation-record.md) | 観察記録の項目と、記録するタイミング |

## 手順

端末に要るもの、準備、起動、検査とテスト、動作検証の手順は、まだありません。技術要素を決めて、実装した時点で、実際に行って確かめた手順を、本書に書きます。

## ライセンス

ソースコードは、MITライセンスでの公開を想定しています(企画書「目的」)。ライセンスの文面(`LICENSE`)は、まだ置いていません。
