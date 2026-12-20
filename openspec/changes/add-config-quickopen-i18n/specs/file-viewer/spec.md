# Spec Delta

## ADDED Requirements

### Requirement: .editorconfig の反映
表示するファイルに適用される `.editorconfig` の設定に `tab_width` または数値の `indent_size` がある場合は、`editor.tab_size` の代わりにその値でタブを展開しなければならない（SHALL）。両方ある場合は `tab_width` を優先しなければならない（SHALL）。ステータスバーの `Tab:<幅>` には実際に使っている幅を表示しなければならない（SHALL）。

#### Scenario: Makefile だけタブ幅8
- **WHEN** `.editorconfig` に `[Makefile]` の `tab_width = 8` があり、`editor.tab_size = 4` で `Makefile` を開く
- **THEN** タブは8列で展開され、ステータスバーに `Tab:8` と表示される

#### Scenario: .editorconfig がない
- **WHEN** `.editorconfig` が存在しないディレクトリのファイルを開く
- **THEN** `editor.tab_size` の値でタブが展開される

## MODIFIED Requirements

### Requirement: バイナリファイル
先頭8KB に NUL バイトを含むファイルは、UTF-16 の BOM を持つ場合を除き、内容の代わりに `バイナリファイルのため表示できません(<サイズ>)` を表示しなければならない（SHALL）。UTF-16 の BOM を持つファイルはテキストとして復号して表示しなければならない（SHALL）。

#### Scenario: 実行ファイルを選ぶ
- **WHEN** NUL バイトを含む実行ファイルを選ぶ
- **THEN** 内容は表示されず、サイズ付きのバイナリの案内が表示される

#### Scenario: BOM 付き UTF-16 のファイルを選ぶ
- **WHEN** BOM 付きの UTF-16LE のテキストファイル（先頭8KB に NUL バイトを含む）を選ぶ
- **THEN** バイナリの案内は出ず、テキストとして内容が表示される
