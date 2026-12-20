# Spec Delta

## Purpose

`codeview` コマンドの起動形式、フラグ、終了コード、表示対象ルートの決め方を定め、利用者とスクリプトが起動時の挙動を予測できるようにする。

## ADDED Requirements

### Requirement: コマンド形式とパス引数
`codeview` は `codeview [flags] [path]` の形式で起動できなければならない（SHALL）。`path` を省略した場合はカレントディレクトリを、ディレクトリを渡した場合はそのディレクトリを、ファイルを渡した場合はその親ディレクトリを、エクスプローラーのルートにしなければならない（SHALL）。ファイルを渡した場合は、そのファイルをエディタ領域で開き、ツリー上で選択状態にしなければならない（SHALL）。

#### Scenario: パスを省略して起動する
- **WHEN** 利用者がディレクトリ `/work/proj` で `codeview` を実行する
- **THEN** エクスプローラーのルートは `/work/proj` になる

#### Scenario: ファイルを指定して起動する
- **WHEN** 利用者が `codeview internal/app/model.go` を実行する
- **THEN** エクスプローラーのルートは `internal/app` になる
- **AND** `model.go` がエディタ領域に表示され、ツリー上で選択状態になる

#### Scenario: 存在しないパスを指定する
- **WHEN** 利用者が存在しないパスを引数に渡す
- **THEN** エラーメッセージを標準エラー出力に出し、終了コード2で終了する

### Requirement: フラグの受け付けと検証
`codeview` は `-v/--view explorer|scm`、`-c/--config PATH`、`--no-git`、`--no-mouse`、`--icons nerd|unicode|ascii`、`--theme dark|light|auto`、`--lang ja|en`、`--debug`、`--version`、`-h/--help` を受け付けなければならない（SHALL）。未知のフラグや列挙値以外の値を受け取った場合は、誤りの内容と使い方を標準エラー出力に出し、終了コード2で終了しなければならない（SHALL）。

#### Scenario: 不正な列挙値
- **WHEN** 利用者が `codeview --icons emoji` を実行する
- **THEN** `--icons` の値が不正である旨と使い方を表示し、終了コード2で終了する

#### Scenario: 未知のフラグ
- **WHEN** 利用者が `codeview --foo` を実行する
- **THEN** 終了コード2で終了する

### Requirement: 起動時のビュー指定
`-v/--view` で `scm` を指定した場合、`codeview` は起動直後にソース管理ビューをサイドバーに表示しなければならない（SHALL）。省略時はエクスプローラーを表示しなければならない（SHALL）。

#### Scenario: ソース管理ビューで起動する
- **WHEN** 利用者が `codeview --view scm` を実行する
- **THEN** 起動直後のサイドバーにソース管理ビューが表示され、アクティビティバーではソース管理が選択状態になる

### Requirement: 対話端末でない場合の終了
標準入力または標準出力が TTY でない場合、`codeview` は画面を描画せずに `codeview は対話端末で実行してください` を標準エラー出力に出し、終了コード2で終了しなければならない（SHALL）。

#### Scenario: 標準出力をパイプに流す
- **WHEN** 利用者が `codeview | cat` を実行する
- **THEN** 案内文を標準エラー出力に出し、終了コード2で終了する

### Requirement: 終了コード
`codeview` は正常終了で0、初期化失敗などの実行時エラーで1、使い方の誤り（不正なフラグ、存在しないパス、対話端末でない）で2を返さなければならない（SHALL）。

#### Scenario: 正常に終了する
- **WHEN** 利用者が起動後に `q` を押して終了する
- **THEN** 終了コードは0になる

#### Scenario: 初期化に失敗する
- **WHEN** 端末の初期化に失敗する
- **THEN** 終了コードは1になる

### Requirement: バージョンとヘルプの表示
`--version` を指定した場合、`codeview` はバージョン、コミット SHA、ビルド日時を標準出力に出して終了コード0で終了しなければならない（SHALL）。`-h/--help` を指定した場合は使い方を表示して終了コード0で終了しなければならない（SHALL）。どちらも対話端末でなくても動作しなければならない（SHALL）。

#### Scenario: バージョンを表示する
- **WHEN** 利用者が `codeview --version` を実行する
- **THEN** バージョン、コミット SHA、ビルド日時が1回の出力で表示され、終了コード0で終了する

#### Scenario: パイプ先でもヘルプを表示する
- **WHEN** 利用者が `codeview --help | less` を実行する
- **THEN** 使い方が出力され、終了コード0で終了する
