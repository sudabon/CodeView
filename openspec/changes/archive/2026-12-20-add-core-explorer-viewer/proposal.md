# Proposal

## Why

`codeview`（SPEC.md）はまだコードが1行もなく、すべての機能が載る土台（CLI、画面レイアウト、フォーカスと入力の振り分け、端末機能の判定）が存在しない。SPEC.md §23 の M1「任意のディレクトリで起動し、ツリーを開閉してファイルを表示できる」を最初に実現し、以降の change（タブ・ハイライト、git、設定）を積み上げられる状態にする。

## What Changes

- Go モジュール（`github.com/sudabon/codeview`、Go 1.25 以上、Bubble Tea v2 / lipgloss v2）と `cmd/codeview` を新設する
- CLI（SPEC §4）：`codeview [flags] [path]`、§4.1 の全フラグの解析と検証、終了コード 0/1/2、TTY でない場合の終了、ファイル指定時のルート決定、`--version`
- 設定の既定値（SPEC §17 の値を組み込み既定値として保持。設定ファイルの読み込みは `add-config-quickopen-i18n` で行う）
- ワークベンチ（SPEC §3, §5, §10.1, §10.3）：アクティビティバー、サイドバー、エディタ領域、ステータスバーの配置、サイズ規則、レスポンシブ動作、最小サイズ表示、フォーカス切替、全体キー、マウスのヒットテスト、境界線ドラッグ
- エクスプローラー（SPEC §6 のうち git 以外）：遅延読み込み、並び順、コンパクトフォルダー、シンボリックリンク、権限エラー表示、仮想化、除外と隠しファイル、絞り込み、自動プレビュー、キー・マウス操作
- ファイルビューア（SPEC §8.3 の表示・特別扱い）：プレーンテキスト、行番号、カーソル行強調、縦横スクロール、タブ展開、CRLF、バイナリ・巨大ファイル・画像の扱い
- ステータスバー（SPEC §9 の右側と中央）：カーソル行/総行数、タブ幅、エンコーディング、改行コード、トースト
- 文字表示（SPEC §15.1, §15.2, §8.3 の無害化）：表示幅計算、全角を割らない切り詰め、NFC 正規化、制御文字の無害化
- 外観（SPEC §15.3, §16 の Dark）：意味名による配色、Dark Modern 近似、背景塗りの切替、アイコン3種
- 表示文字列のカタログ化（日本語）
- 端末機能の判定（SPEC §14）：Bubble Tea v2 の問い合わせによる判定、500ms 打ち切り、3端末での実機確認と SPEC.md への記入
- エラー処理とログ（SPEC §20）：トースト通知、パニック時の端末復元、`--debug` 時のログ
- テスト基盤（ゴールデンテスト、操作テスト）と CI（macOS / Ubuntu で `go test`、`go vet`、`staticcheck`）

## Capabilities

### New Capabilities

- `cli`: コマンド形式、フラグの解析と検証、終了コード、TTY 判定、ルートの決定、バージョン表示
- `configuration`: 全設定項目の組み込み既定値と、CLI フラグによる上書き
- `workbench`: 画面の領域構成、サイズ規則、レスポンシブ動作、アクティビティバー、フォーカス、全体キー、マウス入力の振り分け
- `status-bar`: 最下行の表示（カーソル位置、タブ幅、エンコーディング、改行コード）とトースト通知
- `explorer`: ディレクトリツリーの表示、読み込み、並び替え、除外、絞り込み、プレビュー、操作
- `file-viewer`: 読み取り専用のファイル表示、スクロール、特別扱い（バイナリ・巨大・画像）
- `text-display`: 文字幅、切り詰め、Unicode 正規化、制御文字の無害化
- `appearance`: 配色（意味名と Dark 配色）、背景の塗り、アイコン種別
- `i18n`: 表示文字列のカタログと日本語の提供
- `terminal-capabilities`: 端末機能の問い合わせによる判定と、非対応時の代替動作
- `diagnostics`: 非致命的エラーの通知、パニック時の復旧、デバッグログ

### Modified Capabilities

（なし。既存の spec は存在しない）

## Impact

- 新規コード：`cmd/codeview/`、`internal/{app,layout,sidebar/activitybar,sidebar/explorer,editor/viewer,statusbar,overlay,fstree,textenc,config,theme,i18n,termcap}/`、`testdata/golden/`
- 新規依存：`charm.land/bubbletea/v2`、`charm.land/lipgloss/v2`、`charm.land/bubbles/v2`、`github.com/spf13/pflag`、`golang.org/x/text`
- CI：`.github/workflows/ci.yml` を新設
- ドキュメント：SPEC.md §14.2 の確認表に3端末の実機確認結果を記入する
- 後続 change（`add-viewer-tabs-highlighting`、`add-git-status-diff-watch`、`add-git-write-operations`、`add-config-quickopen-i18n`）はこの change で新設する capability に要件を追加するため、この change を最初にアーカイブする
