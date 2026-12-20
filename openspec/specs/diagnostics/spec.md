# diagnostics Specification

## Purpose
致命的でないエラーでアプリを止めずに利用者へ知らせ、パニック時も端末を壊さずに終了し、問題調査に必要なログを `--debug` 指定時だけ残す。

## Requirements

### Requirement: 非致命的エラーの通知
致命的でないエラー（フォルダやファイルの読み込み失敗など）はトーストで知らせ、アプリは動作を続けなければならない（SHALL）。

#### Scenario: フォルダの読み込み失敗
- **WHEN** 展開したフォルダの読み込みに失敗する
- **THEN** トーストでエラーが通知され、他のフォルダの操作は続けられる

### Requirement: パニック時の復旧
パニックが発生した場合は回復処理で端末状態を起動前に戻し、スタックトレースをログに書いてから終了コード1で終了しなければならない（SHALL）。

#### Scenario: 描画中のパニック
- **WHEN** 描画処理の中でパニックが発生する
- **THEN** 代替画面とマウス報告が解除された状態でシェルに戻り、終了コードは1になる

### Requirement: デバッグログ
`--debug` を指定した場合だけ、`$XDG_STATE_HOME/codeview/codeview.log`（`XDG_STATE_HOME` 未設定なら `~/.local/state/codeview/codeview.log`）にログを追記しなければならない（SHALL）。`--debug` を指定しない場合はログファイルを作成してはならない（MUST NOT）。画面描画以外の目的で標準出力に書き込んではならない（MUST NOT）。

#### Scenario: デバッグ指定時
- **WHEN** `XDG_STATE_HOME` 未設定で `codeview --debug` を実行する
- **THEN** `~/.local/state/codeview/codeview.log` が作成され、ログが追記される

#### Scenario: デバッグ未指定時
- **WHEN** `codeview` を `--debug` なしで実行する
- **THEN** ログファイルは作成されない
