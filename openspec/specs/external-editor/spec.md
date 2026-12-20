# external-editor Specification

## Purpose
編集が必要になったときに、表示中のファイルと行を VS Code などの GUI エディタや `$EDITOR` のターミナルエディタへ引き渡し、閲覧から編集へすぐ移れるようにする。

## Requirements

### Requirement: エディタの選択とキー
`e` は `open.default`（既定 `gui`）で指定した種別のエディタを、`E` はもう一方の種別のエディタを起動しなければならない（SHALL）。サイドバーではカーソル位置のファイルを1行目で、エディタ領域では表示中のファイルをカーソル行で開かなければならない（SHALL）。

#### Scenario: エディタ領域で e を押す
- **WHEN** `main.go` の42行目にカーソルがある状態で `e` を押す
- **THEN** `code -g /abs/path/main.go:42` が起動される

#### Scenario: E でもう一方を使う
- **WHEN** `open.default = "gui"` の状態で `E` を押す
- **THEN** ターミナルエディタが起動される

### Requirement: GUI エディタの起動
GUI エディタは `open.gui`（既定 `code -g {path}:{line}`）のコマンドを子プロセスとして起動し、終了を待たずに TUI の操作を続けなければならない（SHALL）。子プロセスの出力が画面に混ざってはならない（MUST NOT）。

#### Scenario: VS Code で開く
- **WHEN** GUI エディタでファイルを開く
- **THEN** VS Code が該当行で開き、`codeview` はそのまま操作できる

### Requirement: ターミナルエディタの起動
ターミナルエディタは `open.terminal`（既定 `${EDITOR} +{line} {path}`、`$EDITOR` 未設定なら `vi`）のコマンドを、TUI を一時停止して同じ端末で起動しなければならない（SHALL）。エディタの終了後は TUI に復帰し、そのファイルを読み直さなければならない（SHALL）。

#### Scenario: $EDITOR で編集して戻る
- **WHEN** `EDITOR=nvim` の状態でターミナルエディタを起動し、編集して終了する
- **THEN** `codeview` の画面に戻り、編集後の内容が表示される

### Requirement: プレースホルダと引数分割
コマンド文字列はシェルを通さずに単語へ分割してからプレースホルダを置換しなければならない（SHALL）。プレースホルダは `{path}`（絶対パス）、`{line}`（カーソル行、不明なら1）、`{col}`（列）、`{root}`（ルート）とする（SHALL）。パスに空白や記号を含む場合も1つの引数として渡さなければならない（SHALL）。

#### Scenario: 空白を含むパス
- **WHEN** `my notes/a b.md` をターミナルエディタで開く
- **THEN** エディタにはパスが分割されずに1つの引数として渡される

#### Scenario: シェルのメタ文字を含むパス
- **WHEN** 名前に `;` や `$(...)` を含むファイルを開く
- **THEN** その文字列はコマンドとして解釈されず、ファイル名としてそのまま渡される

### Requirement: コマンドが見つからない場合
`code` が PATH にない場合は、`code` コマンドが見つからない旨と、VS Code のコマンドパレットで “Shell Command: Install 'code' command in PATH” を実行するよう案内するトーストを表示しなければならない（SHALL）。その他のコマンドが見つからない場合も、そのコマンド名を含むエラーをトーストで知らせなければならない（SHALL）。

#### Scenario: code が未インストール
- **WHEN** PATH に `code` がない状態で `e` を押す
- **THEN** インストール方法を案内するトーストが表示され、アプリは動き続ける
