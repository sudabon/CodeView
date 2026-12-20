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
