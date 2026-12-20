# Spec Delta

## Purpose

すべての設定項目に組み込みの既定値を持たせ、設定ファイルがなくても SPEC.md §17 どおりに動作させるとともに、CLI フラグによる一時的な上書きの優先順位を定める。

## ADDED Requirements

### Requirement: 組み込み既定値
`codeview` は SPEC.md §17 に列挙したすべての設定項目について組み込みの既定値を持ち、設定ファイルが存在しない場合はその既定値で動作しなければならない（SHALL）。

#### Scenario: 設定ファイルなしで起動する
- **WHEN** 設定ファイルが存在しない状態で起動する
- **THEN** `ui.lang = "ja"`、`ui.icons = "nerd"`、`explorer.show_hidden = true`、`explorer.exclude = [".git", ".DS_Store"]`、`editor.tab_size = 4`、`editor.max_file_size_mb = 10` などの既定値で動作する

#### Scenario: サイドバー幅の自動指定
- **WHEN** `ui.sidebar_width` が既定値の0である
- **THEN** サイドバー幅は自動決定（画面幅の25%、24〜48列）になる

### Requirement: CLI フラグによる上書き
CLI フラグで指定した値は、設定ファイルや既定値よりも優先しなければならない（SHALL）。対応は `--no-mouse` → `ui.mouse = false`、`--icons` → `ui.icons`、`--theme` → `ui.theme`、`--lang` → `ui.lang`、`--no-git` → git 連携の無効化とする（SHALL）。

#### Scenario: マウスを無効にして起動する
- **WHEN** 利用者が `codeview --no-mouse` を実行する
- **THEN** マウス報告を要求せずに起動する

#### Scenario: アイコン種別を上書きする
- **WHEN** 利用者が `codeview --icons ascii` を実行する
- **THEN** ツリーの折りたたみ記号は `v` と `>` で表示される
