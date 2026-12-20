# clipboard Specification

## Purpose
選択中・表示中のファイルのパスをクリップボードへコピーできるようにし、端末が OSC 52 に対応していなくても OS のコマンドで確実にコピーできるようにする。

## Requirements

### Requirement: パスのコピー
サイドバーでは `y` でカーソル位置のエントリのエクスプローラーのルートからの相対パスを、`Y` で絶対パスをコピーしなければならない（SHALL）。エディタ領域では `y` で表示中のファイルの相対パスをコピーしなければならない（SHALL）。コピーに成功したらコピーした内容を成功のトーストで知らせなければならない（SHALL）。

#### Scenario: 相対パスのコピー
- **WHEN** エクスプローラーで `internal/app/model.go` にカーソルを合わせて `y` を押す
- **THEN** クリップボードに `internal/app/model.go` が入り、成功のトーストが出る

#### Scenario: 絶対パスのコピー
- **WHEN** 同じ行で `Y` を押す
- **THEN** クリップボードにそのファイルの絶対パスが入る

### Requirement: コピー手段の選択
端末が OSC 52 に対応している場合は OSC 52 でコピーしなければならない（SHALL）。対応していない場合は macOS では `pbcopy`、Linux では `wl-copy`、次に `xclip` を使わなければならない（SHALL）。どの手段も使えない場合はエラーのトーストを表示しなければならない（SHALL）。

#### Scenario: OSC 52 非対応の macOS 端末
- **WHEN** OSC 52 に対応しない端末の macOS で `y` を押す
- **THEN** `pbcopy` 経由でクリップボードにパスが入る

#### Scenario: 手段がない Linux
- **WHEN** OSC 52 非対応で `wl-copy` も `xclip` もない Linux で `y` を押す
- **THEN** コピーできない旨のエラーのトーストが表示される
