# Proposal

## Why

`codeview` の中心的な用途は、Claude Code などのエージェントが別タブで書き換えているファイルを VS Code を開かずに追いかけることだが（SPEC.md §1.2）、`add-viewer-tabs-highlighting` の時点では git の状態も差分も見えず、外部での変更も自動では反映されない。SPEC.md §23 の M3「別タブでファイルを編集すると1秒以内にツリーの装飾とソース管理の一覧が更新され、差分が VS Code と同じ内容で表示される」を実現する。

## What Changes

- git 連携の読み取り側（SPEC §4.3, §12.1〜§12.4）：git CLI の子プロセス実行（環境変数・オプション・タイムアウト・`--`）、リポジトリの検出、git 不在・管理外・`--no-git` 時の無効化、porcelain v2 の解析、未追跡ファイル過多時の取り直し、ステータス取得の単一実行＋ダーティフラグと連番、エラーのトーストとログ
- エクスプローラーの git 装飾（SPEC §6.3, §6.4）：状態文字と色、親フォルダへの伝播、gitignore 対象の淡色表示/非表示と `I` キー、無視判定のキャッシュ
- ソース管理ビュー（SPEC §7.1 のリスト表示、§7.2）：ブランチと ahead/behind、マージの変更/ステージされている変更/変更の各セクション、差分を開く操作、自動プレビュー、アクティビティバーの件数バッジ
- 差分ビューア（SPEC §8.4 の unified 表示）：旧・新の行番号、追加・削除の背景色、見出し行、ハンク区切り、特別扱い（バイナリ、名前変更のみ、削除、サブモジュール、2万行超）、状態変化時の自動再取得、`e` で新版の行を開く
- ファイル監視（SPEC §13）：macOS は FSEvents、Linux は inotify、使えない場合はポーリング、デバウンス、イベントの振り分け、フォーカス復帰時の再確認、表示中ファイルの自動再読み込みと削除表示
- タブに git 状態の文字と色、差分タブ（`(Working Tree)` / `(Index)`）
- ステータスバーの左側にブランチ、ahead/behind、git 処理中スピナー、エラー件数
- パンくずの基準をリポジトリのルートにする（`add-viewer-tabs-highlighting` の breadcrumbs 要件どおり）

## Capabilities

### New Capabilities

- `git-integration`: git CLI の実行方針、リポジトリの検出と無効化、ステータスの解析、並行制御、エラー表示
- `source-control`: ソース管理ビューの表示（リスト）、差分を開く操作、件数バッジ
- `diff-viewer`: 差分の unified 表示、特別扱い、自動再取得、外部エディタへの引き渡し
- `file-watching`: ファイルシステム監視、ポーリングへの代替、イベントの振り分け、フォーカス復帰時の再確認、開いているタブへの反映

### Modified Capabilities

いずれも先行 change で新設される capability に要件を追加する（既存要件の変更はない）。

- `explorer`: git 状態の装飾、親フォルダへの伝播、gitignore 対象の扱いを追加
- `editor-tabs`: タブの git 状態表示と差分タブを追加
- `status-bar`: 左側の git 情報（ブランチ、ahead/behind、スピナー、エラー件数）を追加

## Impact

- 新規コード：`internal/git/`、`internal/watch/`、`internal/sidebar/scm/`、`internal/editor/diffview/`
- 新規依存：`github.com/bluekeyes/go-gitdiff`、`github.com/fsnotify/fsevents`（macOS、cgo）、`github.com/fsnotify/fsnotify`（Linux）
- 外部コマンド：`git`（2.23 以上、推奨 2.30 以上）を読み取り専用で実行する。この change では index やワークツリーを変更するコマンドは実行しない
- ビルド：macOS 版は cgo が必要になる（cgo 無効時はポーリングで動作）
- 前提：`add-core-explorer-viewer`、`add-viewer-tabs-highlighting` がアーカイブ済みであること
