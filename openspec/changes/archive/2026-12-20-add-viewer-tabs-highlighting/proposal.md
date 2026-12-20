# Proposal

## Why

`add-core-explorer-viewer` の時点では、ファイルを1つずつ色なしで見られるだけで、コードリーディングに必要なシンタックスハイライト、複数ファイルの行き来、ファイル内検索、行ジャンプがなく、編集が必要になっても VS Code へ引き渡せない。SPEC.md §23 の M2「主要言語が色付きで表示され、`e` で VS Code の該当行が開く」を満たし、ビューアとして日常的に使える状態にする。

## What Changes

- シンタックスハイライト（SPEC §8.3）：ファイル名 → 内容推定の順で言語を判定し、非同期で着色、LRU キャッシュ、サイズ上限、`editor.syntax_theme`
- タブ（SPEC §8.1）：プレビュータブ（斜体）と固定タブ、閉じる操作、上限と追い出し、はみ出し時の横スクロール、タブごとの状態保持、`}` `{` `x` `p`
- パンくず（SPEC §8.2）：`internal › app › model.go` 形式、非表示設定、OSC 8 ハイパーリンク
- ファイルビューアの強化（SPEC §8.3）：ファイル内検索（逐次検索、スマートケース、`n`/`N`、件数表示、IME 対応のカーソル位置）、行ジャンプ、折り返し、インデントガイド
- エクスプローラーの自動リビール（SPEC §6.5）
- 外部エディタ連携（SPEC §11）：GUI エディタ（既定 `code -g {path}:{line}`）とターミナルエディタ、`e` / `E`
- パスのコピー（SPEC §10.2 の `y` / `Y`）：OSC 52、使えない場合は OS のコマンド
- ヘルプ画面（`?` / `F1`）：フォーカス中の領域のキー一覧
- ステータスバーに言語名と `?:ヘルプ` を追加

## Capabilities

### New Capabilities

- `syntax-highlighting`: 言語判定、非同期の着色、キャッシュ、サイズ上限、配色テーマ
- `editor-tabs`: タブバー、プレビュー/固定タブ、開閉、上限、タブ切替、タブごとの状態
- `breadcrumbs`: パンくずの表示、非表示設定、ハイパーリンク
- `external-editor`: GUI / ターミナルエディタの起動、プレースホルダ、引数分割、コマンド不在時の案内
- `clipboard`: パスのコピーと、OSC 52 が使えない場合の代替
- `help-overlay`: フォーカス中の領域に応じたキー一覧の表示

### Modified Capabilities

いずれも `add-core-explorer-viewer` で新設される capability に要件を追加する（既存要件の変更はない）。

- `file-viewer`: ファイル内検索、行ジャンプ、折り返し、インデントガイドを追加
- `explorer`: 自動リビールを追加
- `status-bar`: 言語名とヘルプの案内を追加

## Impact

- 新規コード：`internal/editor/tabs/`、`internal/highlight/`、`internal/opener/`、`internal/overlay/` のヘルプ、`internal/editor/viewer/` の検索・折り返し
- 新規依存：`github.com/alecthomas/chroma/v2`、`github.com/mattn/go-shellwords`
- 外部コマンド：`code`、`$EDITOR`、`pbcopy` / `wl-copy` / `xclip` を必要に応じて起動する
- 前提：`add-core-explorer-viewer` がアーカイブ済みであること
