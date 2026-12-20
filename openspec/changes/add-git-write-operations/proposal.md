# Proposal

## Why

`add-git-status-diff-watch` で変更の一覧と差分は見られるようになったが、コミット前の確認で必要な「ファイル単位のステージ/アンステージ/変更の破棄」ができず、差分も unified のハンク表示だけで、横並び表示・ファイル全体表示・空白無視・ハンク移動、競合の解決支援、ソース管理のツリー表示がない。SPEC.md §23 の M4 のうち git 操作と差分表示の仕上げを行い、「§21 の結合テストがすべて通り、破棄したファイルがバックアップまたはゴミ箱から復元できる」状態にする。

## What Changes

- ステージ/アンステージ/破棄（SPEC §7.3）：行・フォルダ行・セクション見出しを対象に、`s` `+` `u` `-` `S` `U` `d` `D` とセクション見出しのアクション `(+)` `(-)` `(discard)`
- 破棄の安全策（SPEC §7.3）：確認ダイアログ（最大10件の列挙、既定ボタンはキャンセル）、追跡ファイルの破棄前バックアップ（失敗したら中止）、未追跡ファイルは OS のゴミ箱へ移動（失敗しても削除にフォールバックしない）、ステージ済みの変更には破棄を出さない
- 確認ダイアログ（SPEC §10.2）：`y` / `n` / `Esc` / `←` `→` / `Enter`
- git の書き込み制御（SPEC §12.3）：1本のワーカーでの直列実行、30秒タイムアウト、`index.lock` 存在時の再試行、HEAD がない場合のアンステージ、書き込み後のステータス再取得
- 競合の扱い（SPEC §7.4）：競合マーカーの色分け、`]` / `[` で競合ブロック移動、`s` で解決済みとしてステージ（マーカーが残っていれば確認）
- ソース管理のツリー表示（SPEC §7.1）：`t` で切替、コンパクトフォルダー、フォルダ行での一括操作
- 差分ビューアの拡張（SPEC §8.4）：split 表示と `auto` 判定、`v`、ファイル全体表示 `f`、空白無視 `i`、ハンク移動 `]` / `[`、`s` / `u` でのファイル単位のステージ

## Capabilities

### New Capabilities

- `confirm-dialog`: 取り消せない操作の前に出す確認ダイアログの表示と操作

### Modified Capabilities

いずれも先行 change で新設される capability に要件を追加する（既存要件の変更はない）。

- `source-control`: ステージ/アンステージ/破棄、破棄の安全策、ツリー表示を追加
- `git-integration`: 書き込みの直列実行、`index.lock` の再試行、HEAD がない場合のアンステージ、書き込み後の再取得を追加
- `diff-viewer`: split 表示、ファイル全体表示、空白無視、ハンク移動、差分ビューからのステージを追加
- `file-viewer`: 競合マーカーの色分け、競合ブロックの移動、解決後のステージを追加

## Impact

- 新規コード：`internal/trash/`（darwin / linux）、`internal/overlay/` の確認ダイアログ、`internal/git/` の書き込みキュー、`internal/editor/diffview/` の split 表示
- 外部コマンド：`git add`、`git restore --staged`、`git restore --worktree`、`git rm --cached` を実行する（**この change から `codeview` がインデックスとワークツリーを変更する**）。macOS では `osascript` で Finder を操作する（初回は自動化の許可ダイアログが出る）
- ファイルシステム：`$XDG_STATE_HOME/codeview/discarded/`（未設定なら `~/.local/state/codeview/discarded/`）にバックアップを書き込む。Linux では freedesktop.org Trash 仕様のディレクトリに書き込む
- 前提：`add-core-explorer-viewer`、`add-viewer-tabs-highlighting`、`add-git-status-diff-watch` がアーカイブ済みであること
