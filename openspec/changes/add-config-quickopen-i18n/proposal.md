# Proposal

## Why

ここまでの change で表示と git 操作はそろうが、利用者は設定を組み込みの既定値と CLI フラグでしか変えられず、端末側のショートカットと衝突したキーを逃がす手段もない。全ファイルから目的のファイルへ飛ぶ手段（Quick Open）がなく、Shift_JIS / EUC-JP のファイルは文字化けし、Light 配色・テーマの自動切替・英語表示もない。SPEC.md §23 の M4 のうち「Quick Open、エンコーディング判定、設定ファイルとキーマップ上書き、テーマの自動切替、日英切替」と、SPEC §22 の配布を仕上げて v1 を完成させる。

## What Changes

- 設定ファイル（SPEC §17）：`-c` / `$XDG_CONFIG_HOME/codeview/config.toml` / `~/.config/codeview/config.toml` の読み込み、優先順位（フラグ > 設定ファイル > 既定値）、不正な値は項目単位で既定値に戻して警告
- キーマップの上書き（SPEC §10.4）：`[keymap]` の `アクション名 = ["キー", ...]`、同じフォーカス範囲内のキー重複の警告、ヘルプへの反映
- Quick Open（SPEC §8.5）：`Ctrl+P`、git の追跡＋未追跡（除外適用）またはルートの走査（上限5万件）、あいまい一致、固定タブで開く
- エンコーディング判定（SPEC §15.4）：BOM、UTF-8、Shift_JIS / EUC-JP、Latin-1 の順で判定し、ステータスバーに表示。UTF-16（BOM 付き）をバイナリ扱いしないよう、ファイルビューアのバイナリ判定を変更する
- `.editorconfig` の `indent_size` / `tab_width` の反映（SPEC §8.3）
- Light 配色とテーマの自動切替（SPEC §16）：`ui.theme = auto` で端末の背景色を問い合わせ、応答がなければ Dark
- 英語カタログと表示言語の切替（SPEC §17 `ui.lang`、`--lang`）
- 配布（SPEC §22）：GoReleaser による darwin/arm64・darwin/amd64・linux/amd64・linux/arm64 のリリース、README の更新

## Capabilities

### New Capabilities

- `quick-open`: ファイル名のあいまい検索による素早いファイルの切替
- `text-encoding`: ファイル内容のエンコーディング判定、復号、表示

### Modified Capabilities

いずれも先行 change で新設される capability が対象。

- `configuration`: 設定ファイルの読み込み、優先順位、不正値の扱い、キーマップの上書きと重複検出を追加
- `appearance`: Light 配色とテーマの選択（自動判定を含む）を追加
- `i18n`: 英語カタログと表示言語の選択を追加
- `file-viewer`: `.editorconfig` の反映を追加し、「バイナリファイル」の要件を UTF-16（BOM 付き）を除外する形に変更（**MODIFIED**。`add-core-explorer-viewer` のアーカイブ後でなければアーカイブできない）

## Impact

- 新規コード：`internal/overlay/` の Quick Open、`internal/textenc/` のエンコーディング判定、`internal/config/` の TOML 読み込みとキーマップ、`internal/theme/` の Light 配色、`internal/i18n/` の英語カタログ、`.goreleaser.yaml`、`.github/workflows/release.yml`
- 新規依存：`github.com/pelletier/go-toml/v2`、`github.com/sahilm/fuzzy`、`github.com/editorconfig/editorconfig-core-go/v2`（`golang.org/x/text` は既存）
- ファイルシステム：設定ファイルを読み込む（書き込みはしない）
- 外部コマンド：git リポジトリでは Quick Open の候補取得に `git ls-files` を実行する
- 前提：先行4件（`add-core-explorer-viewer`、`add-viewer-tabs-highlighting`、`add-git-status-diff-watch`、`add-git-write-operations`）がアーカイブ済みであること
