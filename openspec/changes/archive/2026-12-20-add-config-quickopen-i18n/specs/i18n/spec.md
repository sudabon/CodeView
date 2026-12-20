# Spec Delta

## ADDED Requirements

### Requirement: 英語カタログ
日本語カタログと同じすべての文言キーについて英語の文言を提供しなければならない（SHALL）。見出しは VS Code の英語表記（`EXPLORER`、`SOURCE CONTROL`、`Merge Changes`、`Staged Changes`、`Changes`）に合わせなければならない（SHALL）。

#### Scenario: 英語で表示する
- **WHEN** `--lang en` で起動する
- **THEN** エクスプローラーの見出しは `EXPLORER`、ソース管理のセクション見出しは `Staged Changes` や `Changes` と英語で表示される

#### Scenario: カタログの抜け
- **WHEN** 日本語カタログにあって英語カタログにない文言キーが存在する
- **THEN** テストが失敗して抜けが検出される

### Requirement: 表示言語の選択
表示言語は `ui.lang` または `--lang` で `ja`（既定）と `en` から選べなければならない（SHALL）。

#### Scenario: 設定ファイルで英語にする
- **WHEN** 設定ファイルに `[ui] lang = "en"` がある
- **THEN** 画面の固定文字列が英語で表示される
