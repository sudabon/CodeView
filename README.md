# CodeView

VS Code の「エクスプローラー」と「ソース管理」をターミナル上で再現する TUI ビューアです。

## 主な機能

- **エクスプローラー**: 遅延読み込みツリー、コンパクトフォルダー、git 状態の装飾、gitignore の淡色/非表示切替、絞り込み
- **ソース管理**: 変更一覧（リスト / ツリー表示）、unified / split 差分ビューア、ステージ / アンステージ / 安全な破棄
- **ファイルビューア**: シンタックスハイライト、タブ、パンくず、ファイル内検索、行ジャンプ、折り返し、`.editorconfig` によるタブ幅反映、エンコーディング自動判定（UTF-8 / UTF-16 / Shift_JIS / EUC-JP / Latin-1）
- **文字の選択とコピー**: 左右どちらのエリアでも、マウスでドラッグした文字列をコピー（ボタンを離した時点でクリップボードに入るため、選択しただけで内容が置き換わります）
- **Quick Open (`Ctrl+P`)**: あいまい一致によるファイル検索と固定タブでの表示
- **ファイル監視**: FSEvents (macOS) / inotify (Linux) / ポーリングによる自動反映
- **テーマと表示言語**: Dark / Light / Auto（端末背景色の自動判定）、日本語 / 英語

## 動作要件

- **Go**: 1.26 以上（ソースからビルド・インストールする場合）
- **macOS**: FSEvents 監視で cgo を使用するため Xcode Command Line Tools（`clang`）が必要
- **Linux**: `CGO_ENABLED=0` でビルド可能
- **git**: 2.23 以上（2.30 以上推奨）

## インストール

### `go install`

リモートからインストールする場合:

```bash
go install github.com/sudabon/codeview/cmd/codeview@latest
```

クローンしたリポジトリからローカルインストールする場合:

```bash
go install ./cmd/codeview
```

バイナリは `$(go env GOPATH)/bin/codeview`（通常 `~/go/bin/codeview`）へ配置されます。`PATH` に含まれていない場合はシェル設定（例: `~/.zshrc`）に以下を追加してください。

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
```

### リリースバイナリ

[GitHub Releases](https://github.com/sudabon/codeview/releases) から、お使いの環境向けのアーカイブ（`darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`）をダウンロードして展開し、PATH の通った場所へ配置してください。

```bash
tar -xzf codeview_<version>_<os>_<arch>.tar.gz
mv codeview /usr/local/bin/
```

## ビルド方法

リポジトリのルートで以下を実行します。

```bash
go build -o codeview ./cmd/codeview
```

`--version` にバージョン・コミット SHA・ビルド日時を埋め込んでビルドする場合:

```bash
go build \
  -ldflags "-s -w -X main.version=v1.0.0 -X main.commit=$(git rev-parse --short HEAD) -X main.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -o codeview \
  ./cmd/codeview
```

Linux 向けにクロスビルドする場合:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o codeview-linux-amd64 ./cmd/codeview
```

GoReleaser で全 4 ターゲット（`darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`）を一括スナップショットビルドする場合（成果物は `dist/` に出力されます）:

```bash
goreleaser release --snapshot --clean
# goreleaser が未インストールの場合:
go run github.com/goreleaser/goreleaser/v2@latest release --snapshot --clean
```

## 使い方

```bash
codeview [flags] [path]
```

主なフラグ:

| フラグ | 説明 |
|---|---|
| `-v, --view explorer\|scm` | 起動時に表示するビュー（既定 `explorer`） |
| `-c, --config PATH` | 設定ファイルのパスを指定 |
| `--no-git` | git 連携を無効化 |
| `--no-mouse` | マウス操作を無効化 |
| `--icons nerd\|unicode\|ascii` | アイコン種別を上書き |
| `--theme auto\|dark\|light` | テーマを上書き |
| `--lang ja\|en` | 表示言語を上書き |
| `--debug` | デバッグログを出力 |
| `--version` | バージョン情報を表示 |

## 設定ファイル

設定ファイルは次の順で探索されます（ファイルが存在しない場合は既定値で起動します。`-c` で指定したファイルが存在しない場合は終了コード 2 で終了します）。

1. `-c` / `--config` で指定したパス
2. `$XDG_CONFIG_HOME/codeview/config.toml`
3. `~/.config/codeview/config.toml`

優先順位は **CLI フラグ > 設定ファイル > 組み込み既定値** です。不正な設定値や構文エラーがあっても起動は継続し、該当項目を既定値に戻して警告を表示します。

### 設定例

```toml
[ui]
lang = "ja"                 # ja | en
theme = "auto"              # auto | dark | light
icons = "nerd"              # nerd | unicode | ascii
activity_bar = true
breadcrumbs = true
mouse = true
paint_background = true
sidebar_width = 0           # 0 = 自動 (画面幅の 25%、24〜48 列)

[explorer]
show_hidden = true
dim_ignored = true
hide_ignored = false
exclude = [".git", ".DS_Store"]
compact_folders = true
auto_preview = true
auto_reveal = true
sort = "default"            # default | mixed | files_first

[editor]
syntax_theme = ""           # 空 = テーマに応じて github-dark / github
tab_size = 4
wrap = false
line_numbers = true
indent_guides = true
highlight_max_size_mb = 2
max_file_size_mb = 10
max_tabs = 12

[diff]
layout = "auto"             # auto | unified | split
split_min_width = 140
context_lines = 3
ignore_whitespace = false
full_file = false

[scm]
view_mode = "list"          # list | tree
auto_preview = true
untracked = "all"           # all | normal | no
untracked_limit = 5000
backup_on_discard = true

[open]
default = "gui"             # gui | terminal
gui = "code -g {path}:{line}"
terminal = "${EDITOR} +{line} {path}"

[watch]
enabled = true
debounce_ms = 300
poll_interval_sec = 0       # 0 = 監視が使えないときのみ 3 秒でポーリング

[keymap]
"explorer.collapse_all" = ["z"]
```

## キーマップの上書き

`config.toml` の `[keymap]` セクションで、任意のアクションのキーを上書きできます。端末側のショートカットと衝突するキーを逃がす用途にも使えます。

```toml
[keymap]
"explorer.collapse_all" = ["z"]
"global.quick_open" = ["ctrl+f"]
```

- 指定できる全アクション ID と既定のキーは [docs/keymap.md](docs/keymap.md) を参照してください。
- 上書き後のキーはアプリ内のヘルプ画面（`?` / `F1`）にも自動で反映されます。
- 同じフォーカス範囲内や `global` とのキー重複がある場合は警告を表示します（利用者指定が既定より優先され、利用者指定同士はアクション ID の辞書順で決まります）。
- `global.force_quit`（`Ctrl+C`）は上書きできません。

## 破棄したファイルのバックアップ場所

ソース管理ビューで変更を破棄（`d` / `D`）する際、安全策として以下を行います。

- **追跡ファイル（`scm.backup_on_discard = true`、既定 ON）**: `git restore` を実行する直前に、ワークツリー上のファイルを次へコピーします。コピーに失敗した場合は破棄を中止します。
  - `$XDG_STATE_HOME/codeview/discarded/<リポジトリ名>/<YYYYmmdd-HHMMSS>/<相対パス>`
  - `XDG_STATE_HOME` が未設定の場合: `~/.local/state/codeview/discarded/<リポジトリ名>/<YYYYmmdd-HHMMSS>/<相対パス>`
- **未追跡ファイル**: 完全削除せず、OS のゴミ箱へ移動します（macOS: Finder 経由のゴミ箱、Linux: `~/.local/share/Trash`）。
