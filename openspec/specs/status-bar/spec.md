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
