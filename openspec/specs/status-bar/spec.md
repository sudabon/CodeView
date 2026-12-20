# status-bar Specification

## Purpose
TBD - created by archiving change add-viewer-tabs-highlighting. Update Purpose after archive.

## Requirements

### Requirement: 言語名とヘルプの案内
ステータスバーの右側に、表示中ファイルのハイライト言語名（判定できない場合は `Plain Text`）を表示しなければならない（SHALL）。右端には常に `?:ヘルプ` を表示しなければならない（SHALL）。

#### Scenario: Go ファイルを表示中
- **WHEN** `main.go` を表示している
- **THEN** ステータスバーの右側に `Go` と `?:ヘルプ` が表示される

#### Scenario: 言語を判定できないファイル
- **WHEN** 言語を判定できないテキストファイルを表示している
- **THEN** ステータスバーに `Plain Text` が表示される

### Requirement: git 情報の表示
git 連携が有効な場合、ステータスバーの左側にブランチ名（デタッチ時は短縮 SHA）と上流との差（ahead/behind）を表示しなければならない（SHALL）。git コマンドの実行中はスピナーを表示しなければならない（SHALL）。

#### Scenario: ブランチと差の表示
- **WHEN** ブランチ `main` が上流より1コミット進んでいる
- **THEN** ステータスバーの左側に `main +1 -0` が表示される

#### Scenario: git 実行中
- **WHEN** 時間のかかる `git status` を実行中である
- **THEN** ステータスバーの左側にスピナーが表示され、完了すると消える

### Requirement: エラー件数の表示
起動後に発生したエラーの件数をステータスバーの左側に表示しなければならない（SHALL）。件数をクリックしたときは、直近のエラーの全文をオーバーレイで表示しなければならない（SHALL）。エラーがない場合は件数を表示してはならない（MUST NOT）。

#### Scenario: エラー件数をクリックする
- **WHEN** git のエラーが2件発生した後に、ステータスバーのエラー件数をクリックする
- **THEN** 直近のエラーの全文がオーバーレイで表示される
