# Spec Delta

## ADDED Requirements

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
