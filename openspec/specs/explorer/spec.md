# explorer Specification

## Purpose
TBD - created by archiving change add-viewer-tabs-highlighting. Update Purpose after archive.

## Requirements

### Requirement: 自動リビール
`explorer.auto_reveal = true`（既定）の場合、エディタ領域でアクティブなタブが変わったら、そのファイルをツリー上で選択状態にし、画面内に表示しなければならない（SHALL）。ファイルの祖先フォルダが未展開なら展開しなければならない（SHALL）。ファイルがエクスプローラーのルートの外にある場合は何もしてはならない（MUST NOT）。`false` の場合はツリーの選択を変えてはならない（MUST NOT）。

#### Scenario: 未展開フォルダのファイルへ切り替える
- **WHEN** `internal/git/diff.go` のタブに切り替え、ツリー上の `internal/git` が未展開である
- **THEN** `internal` と `git` が展開され、`diff.go` が選択状態で画面内に表示される

#### Scenario: 自動リビールを無効にする
- **WHEN** `explorer.auto_reveal = false` でタブを切り替える
- **THEN** ツリーの選択位置は変わらない

### Requirement: git 状態の装飾
git 連携が有効な場合、ツリーの各ファイル行の右端に git 状態の文字を表示し、ファイル名の文字色も状態色にしなければならない（SHALL）。文字と色（Dark の近似値）は、変更 `M` `#E2C08D`、追加 `A` `#81B88B`、未追跡 `U` `#73C991`、削除 `D` `#C74E39`、名前変更 `R` `#73C991`、競合 `!` `#E4676B` とする（SHALL）。ワークツリー側とインデックス側の両方に状態がある場合はワークツリー側を優先しなければならない（SHALL）。削除済みのファイルはツリーに表示してはならない（MUST NOT）。

#### Scenario: 変更されたファイル
- **WHEN** `main.go` がワークツリーで変更されている
- **THEN** ツリーの `main.go` の右端に `M` が表示され、ファイル名が `#E2C08D` 系の色になる

#### Scenario: ステージ済みの新規ファイルをさらに変更
- **WHEN** `diff.go` が新規追加としてステージされ、さらにワークツリーで変更されている
- **THEN** ツリーの `diff.go` には `M` が表示される

### Requirement: 親フォルダへの伝播
変更を含むフォルダは、配下で最も優先度の高い状態の色でフォルダ名を塗り、右端に `●` を表示しなければならない（SHALL）。優先度は 競合 > 削除・変更 > 追加・未追跡・名前変更 > 無視 とする（SHALL）。折りたたまれたフォルダにも伝播しなければならない（SHALL）。

#### Scenario: 競合と変更を含むフォルダ
- **WHEN** 折りたたまれた `internal` の配下に、競合ファイルと変更ファイルがある
- **THEN** `internal` は競合の色で表示され、右端に `●` が付く

### Requirement: gitignore 対象の扱い
gitignore の対象かどうかは、フォルダを展開したときにその子をまとめて git に問い合わせて判定し、結果をフォルダ単位で保持しなければならない（SHALL）。`explorer.dim_ignored = true`（既定）の場合は対象を淡色（`#8C8C8C`）で表示し、`explorer.hide_ignored = true` の場合は表示してはならない（MUST NOT）。`I` キーで淡色表示と非表示を切り替えなければならない（SHALL）。

#### Scenario: ビルド成果物のフォルダ
- **WHEN** `.gitignore` に `dist/` があるリポジトリでルートを表示する
- **THEN** `dist` は淡色で表示される

#### Scenario: I で非表示にする
- **WHEN** エクスプローラーで `I` を押す
- **THEN** gitignore 対象のエントリが非表示になり、もう一度押すと淡色表示に戻る

### Requirement: git 連携がない場合の表示
git 連携が無効な場合（git 管理外、`git` 不在、`--no-git`）は、git 状態の装飾と gitignore 対象の判定を行ってはならない（MUST NOT）。

#### Scenario: git 管理外のディレクトリ
- **WHEN** git 管理外のディレクトリで起動する
- **THEN** ツリーに状態文字や `●` は表示されず、すべてのエントリが通常の色で表示される
