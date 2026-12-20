# text-encoding Specification

## Purpose

UTF-8 以外（UTF-16、Shift_JIS、EUC-JP など）で書かれたファイルもエンコーディングを判定して正しく表示し、判定結果を利用者に示す。

## Requirements

### Requirement: エンコーディングの判定
ファイル内容のエンコーディングは、(1) BOM があればそれに従う（UTF-8 / UTF-16LE / UTF-16BE）、(2) 正しい UTF-8 なら UTF-8、(3) Shift_JIS と EUC-JP で復号を試し、不正なバイト列が少ない方（同数なら Shift_JIS）、(4) いずれにも当てはまらなければ Latin-1、の順で判定しなければならない（SHALL）。

#### Scenario: BOM 付き UTF-16LE
- **WHEN** BOM 付きの UTF-16LE のテキストファイルを開く
- **THEN** UTF-16LE として復号され、内容が正しく表示される

#### Scenario: Shift_JIS のファイル
- **WHEN** Shift_JIS で `こんにちは` と書かれたファイルを開く
- **THEN** `こんにちは` と表示される

#### Scenario: EUC-JP のファイル
- **WHEN** EUC-JP で日本語が書かれたファイルを開く
- **THEN** EUC-JP として復号され、日本語が正しく表示される

### Requirement: 判定結果の表示
ステータスバーのエンコーディング欄に判定結果（`UTF-8`、`UTF-8 with BOM`、`UTF-16 LE`、`UTF-16 BE`、`Shift JIS`、`EUC-JP`、`Latin-1`）を表示しなければならない（SHALL）。Latin-1 と判定した場合は、確からしくないことを示すため `?` を付けなければならない（SHALL）。

#### Scenario: 判定できないバイト列
- **WHEN** UTF-8 でも Shift_JIS でも EUC-JP でも不正なバイト列を多く含むテキストファイルを開く
- **THEN** Latin-1 として表示され、ステータスバーに `Latin-1 ?` と表示される

### Requirement: 復号後のテキストでの処理
検索、行ジャンプ、シンタックスハイライト、表示幅の計算は、復号後のテキストに対して行わなければならない（SHALL）。

#### Scenario: Shift_JIS のファイルを検索する
- **WHEN** Shift_JIS のファイルで `/` から `日本語` を検索する
- **THEN** 復号後のテキスト中の `日本語` に一致する
