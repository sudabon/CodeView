# configuration Specification

## Purpose
すべての設定項目に組み込みの既定値を持たせ、設定ファイルがなくても SPEC.md §17 どおりに動作させるとともに、CLI フラグによる一時的な上書きの優先順位を定める。

## Requirements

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

### Requirement: 設定ファイルの場所
設定ファイルは `-c/--config` で指定されたパス、指定がなければ `$XDG_CONFIG_HOME/codeview/config.toml`、`XDG_CONFIG_HOME` が未設定なら `~/.config/codeview/config.toml` から読み込まなければならない（SHALL）。既定の場所にファイルがない場合は、何も表示せずに既定値で動作しなければならない（SHALL）。`-c` で指定したファイルが存在しない場合は、その旨を標準エラー出力に出して終了コード2で終了しなければならない（SHALL）。

#### Scenario: XDG_CONFIG_HOME の設定ファイル
- **WHEN** `XDG_CONFIG_HOME=/home/u/.cfg` で、`/home/u/.cfg/codeview/config.toml` に `[editor] tab_size = 2` がある
- **THEN** タブ幅2で表示される

#### Scenario: 指定したファイルがない
- **WHEN** `codeview -c /no/such.toml` を実行する
- **THEN** 設定ファイルが見つからない旨を表示し、終了コード2で終了する

### Requirement: 設定の優先順位
設定値は CLI フラグ、設定ファイル、組み込み既定値の順に優先しなければならない（SHALL）。

#### Scenario: フラグと設定ファイルの両方
- **WHEN** 設定ファイルに `[ui] icons = "nerd"` があり、`--icons ascii` で起動する
- **THEN** ASCII アイコンで表示される

### Requirement: 不正な設定値の扱い
設定ファイルの値の型や範囲が不正な場合は、その項目だけを既定値に戻し、項目名と理由を警告のトーストとログに出さなければならない（SHALL）。TOML の構文エラーの場合は、すべての項目を既定値にし、行番号を含む警告を出さなければならない（SHALL）。未知の項目は無視し、警告を出さなければならない（SHALL）。いずれの場合もアプリは起動を続けなければならない（SHALL）。

#### Scenario: 範囲外の値
- **WHEN** 設定ファイルに `[editor] tab_size = -1` と `[ui] mouse = false` がある
- **THEN** タブ幅は既定の4になり、マウスは無効になり、`editor.tab_size` が不正である旨の警告が出る

#### Scenario: 構文エラー
- **WHEN** 設定ファイルの3行目に TOML の構文エラーがある
- **THEN** すべて既定値で起動し、3行目に誤りがある旨の警告が出る

### Requirement: キーマップの上書き
設定ファイルの `[keymap]` で `"<ビュー名>.<アクション名>" = ["キー", ...]` と指定したアクションは、既定のキーの代わりに指定したキーで実行されなければならない（SHALL）。未知のアクション名や解釈できないキー表記は無視し、警告を出さなければならない（SHALL）。どこでも有効な `Ctrl+C` の終了は上書きの対象にしてはならない（MUST NOT）。ヘルプには上書き後のキーを表示しなければならない（SHALL）。

#### Scenario: すべて折りたたむのキーを変える
- **WHEN** `[keymap]` に `"explorer.collapse_all" = ["z"]` がある
- **THEN** エクスプローラーで `z` を押すとすべて折りたたまれ、`C` では折りたたまれず、ヘルプには `z` と表示される

#### Scenario: 未知のアクション名
- **WHEN** `[keymap]` に `"explorer.no_such_action" = ["z"]` がある
- **THEN** その指定は無視され、未知のアクションである旨の警告が出る

### Requirement: キーの重複の検出
起動時に、同じフォーカス範囲内で同じキーが複数のアクションに割り当てられていたら、キーと該当するアクション名を警告のトーストとログに出さなければならない（SHALL）。重複したキーは、利用者が指定したアクションを既定のアクションより優先し、利用者が指定したアクション同士ではアクション名の辞書順で先のものを有効にしなければならない（SHALL）。

#### Scenario: 既定のキーと重複する上書き
- **WHEN** `[keymap]` に `"explorer.collapse_all" = ["h"]` がある
- **THEN** 警告が出て、エクスプローラーの `h` はすべて折りたたむとして動作する
