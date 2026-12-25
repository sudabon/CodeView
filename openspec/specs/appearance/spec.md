# appearance Specification

## Purpose
VS Code の Dark Modern に近い配色と、端末のフォント事情に合わせて選べるアイコン種別を提供し、透過背景や256色端末でも読みやすい見た目を保つ。

## Requirements

### Requirement: Dark 配色
Dark 配色は VS Code の Dark Modern を近似し、エディタ背景 `#1F1F1F`、サイドバー・アクティビティバー・ステータスバー背景 `#181818`、文字 `#CCCCCC`、行番号 `#6E7681`、アクセント `#0078D4` を使わなければならない（SHALL）。すべての領域の色は配色定義の意味名（例：サイドバー背景、選択行背景）から決めなければならない（SHALL）。

#### Scenario: truecolor 端末での表示
- **WHEN** truecolor に対応した端末で Dark 配色で起動する
- **THEN** エディタ領域の背景は `#1F1F1F`、サイドバーの背景は `#181818` で描画される

### Requirement: 背景の塗り
`ui.paint_background = true`（既定）の場合は各領域の背景色を塗らなければならない（SHALL）。`false` の場合は背景色を塗らず、端末の背景色をそのまま見せなければならない（SHALL）。マウスで選択した文字列の強調は、背景色を塗る場合は専用の背景色（Dark `#264F78`、Light `#ADD6FF`）で、塗らない場合と色を使えない端末では反転表示で描かなければならない（SHALL）。

#### Scenario: 透過背景の端末
- **WHEN** `ui.paint_background = false` で起動する
- **THEN** どの領域にも背景色が出力されず、端末の背景がそのまま見える

#### Scenario: 透過背景での文字の選択
- **WHEN** `ui.paint_background = false` で起動し、本文をドラッグして選択する
- **THEN** 選択した文字列が反転表示になり、背景色は出力されない

### Requirement: 色数の劣化
端末が truecolor に対応していない場合は、配色を端末の色数（256色など）に自動で近似しなければならない（SHALL）。

#### Scenario: 256色端末
- **WHEN** 256色にしか対応しない端末で起動する
- **THEN** すべての色が256色パレットの近似色で描画される

### Requirement: アイコン種別
`ui.icons` または `--icons` で `nerd`（既定）、`unicode`、`ascii` を選べなければならない（SHALL）。`nerd` は Nerd Font の記号でフォルダ開閉、言語別アイコン（Go、TS/JS、JSON、Markdown、YAML、TOML、Dockerfile、Makefile など約30種）、ブランチ記号を表示し、`unicode` は `▾` `▸` `●` `↑` `↓` など一般的な記号だけを、`ascii` は `v` `>` `*` `+` `-` だけを使わなければならない（SHALL）。

#### Scenario: Nerd Font の言語別アイコン
- **WHEN** `ui.icons = "nerd"` で `.go` ファイルを表示する
- **THEN** ファイル名の前に Go のアイコンが表示される

#### Scenario: ASCII アイコン
- **WHEN** `--icons ascii` で起動する
- **THEN** 画面上のアイコンはすべて ASCII 文字だけで描画される

### Requirement: Light 配色
Light 配色は VS Code の Light Modern を近似し、エディタ背景 `#FFFFFF`、サイドバー・アクティビティバー・ステータスバー背景 `#F8F8F8`、文字 `#3B3B3B`、行番号 `#6E7681`、アクセント `#005FB8` を使わなければならない（SHALL）。git 状態の色、差分の追加・削除の背景色、競合の色も Light Modern 相当の値を持たなければならない（SHALL）。

#### Scenario: Light 配色で起動する
- **WHEN** `--theme light` で起動する
- **THEN** エディタ領域の背景は `#FFFFFF`、サイドバーの背景は `#F8F8F8` で描画される

### Requirement: テーマの選択
`ui.theme` または `--theme` で `auto`（既定）、`dark`、`light` を選べなければならない（SHALL）。`auto` の場合は起動時に端末の背景色を問い合わせ、明るい背景なら Light、暗い背景なら Dark にしなければならない（SHALL）。応答が500ms 以内にない場合は Dark にしなければならない（SHALL）。

#### Scenario: 明るい背景の端末
- **WHEN** 背景色が `#FAFAFA` の端末で `ui.theme = "auto"` のまま起動する
- **THEN** Light 配色で表示される

#### Scenario: 背景色に応答しない端末
- **WHEN** 背景色の問い合わせに応答しない端末で `ui.theme = "auto"` のまま起動する
- **THEN** Dark 配色で表示される
