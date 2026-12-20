# Keymap Actions

`config.toml` の `[keymap]` セクションで指定できるアクション ID の一覧です。

```toml
[keymap]
"explorer.collapse_all" = ["z"]
```

- キー表記は Bubble Tea v2 の正規形（例: `ctrl+p`, `shift+tab`, `f5`, `space`, `enter`, `z`, `C`）を使用します。
- `global.force_quit` (`Ctrl+C`) は上書きできません。

## global

| Action ID | Default Keys | Description |
|---|---|---|
| `global.focus_explorer` | `1`, `ctrl+shift+e` | エクスプローラーを表示してフォーカス |
| `global.focus_scm` | `2`, `ctrl+shift+g` | ソース管理を表示してフォーカス |
| `global.switch_focus` | `tab`, `shift+tab` | サイドバー / エディタ領域のフォーカス切替 |
| `global.toggle_sidebar` | `ctrl+b` | サイドバーの表示 / 非表示 |
| `global.sidebar_narrower` | `<` | サイドバー幅を狭める |
| `global.sidebar_wider` | `>` | サイドバー幅を広げる |
| `global.quick_open` | `ctrl+p` | Quick Open を開く |
| `global.reload` | `r`, `f5` | 再読み込み |
| `global.help` | `?`, `f1` | ヘルプを表示 |
| `global.quit` | `q` | 終了 |
| `global.force_quit` | `ctrl+c` | 強制終了 (上書き不可) |

## explorer

| Action ID | Default Keys | Description |
|---|---|---|
| `explorer.expand` | `l`, `right` | フォルダを展開 / ファイルをプレビュー |
| `explorer.collapse` | `h`, `left` | フォルダを折りたたむ / 親へ移動 |
| `explorer.open` | `enter` | 固定タブで開く / フォルダを開閉 |
| `explorer.preview` | `space` | プレビュー / フォルダを開閉 |
| `explorer.filter` | `/` | ツリーを絞り込み |
| `explorer.toggle_hidden` | `.` | 隠しファイルの表示切替 |
| `explorer.toggle_ignored` | `I` | gitignore 対象の表示切替 |
| `explorer.collapse_all` | `C` | すべて折りたたむ |
| `explorer.move_down` | `j`, `down` | 下へ移動 |
| `explorer.move_up` | `k`, `up` | 上へ移動 |
| `explorer.move_top` | `g`, `home` | 先頭へ移動 |
| `explorer.move_bottom` | `G`, `end` | 末尾へ移動 |
| `explorer.half_page_down` | `ctrl+d` | 半画面下へ移動 |
| `explorer.half_page_up` | `ctrl+u` | 半画面上へ移動 |
| `explorer.page_down` | `pgdown` | 1画面下へ移動 |
| `explorer.page_up` | `pgup` | 1画面上へ移動 |
| `explorer.copy_rel_path` | `y` | 相対パスをコピー |
| `explorer.copy_abs_path` | `Y` | 絶対パスをコピー |
| `explorer.open_default` | `e` | 外部エディタで開く |
| `explorer.open_alternate` | `E` | もう一方の外部エディタで開く |

## scm

| Action ID | Default Keys | Description |
|---|---|---|
| `scm.open_diff` | `enter` | 差分を固定タブで開く |
| `scm.preview_diff` | `space` | 差分をプレビュー |
| `scm.open_file` | `o` | ファイル本体を開く |
| `scm.stage` | `s`, `+` | ステージ |
| `scm.unstage` | `u`, `-` | アンステージ |
| `scm.stage_all` | `S` | 変更をすべてステージ |
| `scm.unstage_all` | `U` | ステージ済みをすべてアンステージ |
| `scm.discard` | `d` | 変更を破棄 |
| `scm.discard_all` | `D` | 変更をすべて破棄 |
| `scm.toggle_view` | `t` | リスト / ツリー表示切替 |
| `scm.collapse` | `h`, `left` | セクション / フォルダを折りたたむ |
| `scm.expand` | `l`, `right` | セクション / フォルダを展開 |
| `scm.move_down` | `j`, `down` | 下へ移動 |
| `scm.move_up` | `k`, `up` | 上へ移動 |
| `scm.move_top` | `g`, `home` | 先頭へ移動 |
| `scm.move_bottom` | `G`, `end` | 末尾へ移動 |
| `scm.half_page_down` | `ctrl+d` | 半画面下へ移動 |
| `scm.half_page_up` | `ctrl+u` | 半画面上へ移動 |
| `scm.page_down` | `pgdown` | 1画面下へ移動 |
| `scm.page_up` | `pgup` | 1画面上へ移動 |
| `scm.copy_rel_path` | `y` | 相対パスをコピー |
| `scm.copy_abs_path` | `Y` | 絶対パスをコピー |
| `scm.open_default` | `e` | 外部エディタで開く |
| `scm.open_alternate` | `E` | もう一方の外部エディタで開く |

## editor

| Action ID | Default Keys | Description |
|---|---|---|
| `editor.move_down` | `j`, `down` | 下へ移動 |
| `editor.move_up` | `k`, `up` | 上へ移動 |
| `editor.half_page_down` | `ctrl+d` | 半画面下へ移動 |
| `editor.half_page_up` | `ctrl+u` | 半画面上へ移動 |
| `editor.page_down` | `pgdown`, `space` | 1画面下へ移動 |
| `editor.page_up` | `pgup` | 1画面上へ移動 |
| `editor.move_top` | `g`, `home` | 先頭へ移動 |
| `editor.move_bottom` | `G`, `end` | 末尾へ移動 |
| `editor.scroll_right` | `l`, `right` | 右へ横スクロール |
| `editor.scroll_left` | `h`, `left` | 左へ横スクロール |
| `editor.search` | `/` | ファイル内検索 |
| `editor.next_match` | `n` | 次の一致へ移動 |
| `editor.prev_match` | `N` | 前の一致へ移動 |
| `editor.goto_line` | `:`, `ctrl+g` | 指定行へジャンプ |
| `editor.toggle_wrap` | `w` | 折り返しの切替 |
| `editor.next_tab` | `}` | 次のタブへ切替 |
| `editor.prev_tab` | `{` | 前のタブへ切替 |
| `editor.close_tab` | `x` | タブを閉じる |
| `editor.pin_tab` | `p` | プレビュータブを固定タブにする |
| `editor.open_default` | `e` | 外部エディタで開く |
| `editor.open_alternate` | `E` | もう一方の外部エディタで開く |
| `editor.copy_rel_path` | `y` | 相対パスをコピー |

## diff

| Action ID | Default Keys | Description |
|---|---|---|
| `diff.next_hunk` | `]` | 次のハンクへ移動 |
| `diff.prev_hunk` | `[` | 前のハンクへ移動 |
| `diff.toggle_layout` | `v` | unified / split 切替 |
| `diff.toggle_full_file` | `f` | ハンク / ファイル全体表示切替 |
| `diff.toggle_whitespace` | `i` | 空白無視の切替 |
| `diff.stage` | `s` | このファイルをステージ |
| `diff.unstage` | `u` | このファイルをアンステージ |

## dialog

| Action ID | Default Keys | Description |
|---|---|---|
| `dialog.confirm` | `y`, `Y` | 実行 |
| `dialog.cancel` | `n`, `N`, `esc` | キャンセル |
| `dialog.select_confirm` | `left`, `h` | 実行ボタンを選択 |
| `dialog.select_cancel` | `right`, `l` | キャンセルボタンを選択 |
| `dialog.toggle_button` | `tab`, `shift+tab` | ボタンを切替 |
| `dialog.submit` | `enter` | 選択中のボタンを決定 |

## quickopen

| Action ID | Default Keys | Description |
|---|---|---|
| `quickopen.up` | `up` | 上の候補へ移動 |
| `quickopen.down` | `down` | 下の候補へ移動 |
| `quickopen.open` | `enter` | 選択中のファイルを固定タブで開く |
| `quickopen.close` | `esc` | Quick Open を閉じる |
