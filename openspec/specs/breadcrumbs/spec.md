# breadcrumbs Specification

## Purpose
エディタ領域の2行目に表示中ファイルの位置をパンくずで示し、端末が対応していればそこから既定アプリでファイルを開けるようにする。

## Requirements

### Requirement: パンくずの表示
エディタ領域の2行目に、表示中ファイルのパスを `internal › app › model.go` の形式で表示しなければならない（SHALL）。パスの基準はリポジトリのルートとし、git 連携が無効または git 管理外の場合はエクスプローラーのルートとしなければならない（SHALL）。幅に収まらない場合は先頭側を省略してファイル名を残さなければならない（SHALL）。

#### Scenario: 階層の表示
- **WHEN** ルート直下の `internal/app/model.go` を表示する
- **THEN** 2行目に `internal › app › model.go` と表示される

#### Scenario: 幅が足りない
- **WHEN** エディタ領域の幅がパンくず全体より狭い
- **THEN** 先頭側の階層が省略され、ファイル名は表示される

### Requirement: パンくずの非表示
`ui.breadcrumbs = false` の場合はパンくずの行を表示せず、その行を本文に使わなければならない（SHALL）。

#### Scenario: 非表示設定
- **WHEN** `ui.breadcrumbs = false` でファイルを表示する
- **THEN** タブバーの直下から本文が始まる

### Requirement: ファイル名のハイパーリンク
端末が OSC 8 に対応している場合は、パンくずのファイル名部分をそのファイルの `file://` URL へのハイパーリンクにしなければならない（SHALL）。対応していない場合はリンクなしで表示しなければならない（SHALL）。

#### Scenario: OSC 8 対応端末
- **WHEN** OSC 8 に対応した端末でファイルを表示する
- **THEN** ファイル名部分がそのファイルの絶対パスを指す `file://` リンクとして出力される
