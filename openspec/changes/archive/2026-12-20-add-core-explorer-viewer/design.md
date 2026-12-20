# Design

## Context

- リポジトリには SPEC.md、README.md、LICENSE しかなく、Go のコードは存在しない（greenfield）。動機は proposal.md の Why を参照。
- 実装言語は Go（SPEC §4.4 は Go 1.25 以上。`charm.land/bubbletea/v2 v2.4.1` / `golang.org/x/text v0.45.0` の `go get` により `go.mod` は `go 1.26.0` に引き上げられた。開発機は go1.27 系）、UI 基盤は Bubble Tea v2 系（`charm.land/bubbletea/v2 v2.4.1`）と lipgloss v2（`v2.1.1`）。
- モジュールパスは SPEC §24 の仮決定どおり `github.com/sudabon/codeview` とし、このリポジトリ（ローカルのディレクトリ名は `CodeView`）のルートに置く。
- この change は後続4件の土台になる。後続が追加するもの（タブ、ハイライト、git、監視、設定ファイル）を差し込める構造にしておく必要がある。

## Goals / Non-Goals

**Goals:**
- SPEC §18 のパッケージ構成とメッセージ駆動の骨格を最初から採用し、後続 change がパッケージを足すだけで済むようにする
- 起動150ms、キー入力から16ms（SPEC §19）を構造で満たす（遅延読み込み＋仮想化）
- ゴールデンテストと操作テストの仕組みをこの change で用意し、後続 change はテストケースを足すだけにする

**Non-Goals:**
- 複数タブ、パンくずの区切り表示、シンタックスハイライト、検索（`add-viewer-tabs-highlighting`）
- git 連携、ソース管理ビューの中身、ファイル監視（`add-git-status-diff-watch`）
- 設定ファイルの読み込み、Light 配色、英語カタログ（`add-config-quickopen-i18n`）

## Decisions

### D1. ルート Model だけが `tea.Model` を実装する
`app.Model` だけが `tea.Model` を実装し、子コンポーネント（activitybar、explorer、viewer、statusbar、overlay）は `Update(msg) (Self, tea.Cmd)` と `View(w, h int) string` を持つ値型の構造体にする（SPEC §18.2）。キーはオーバーレイ → 全体キー → フォーカス中の子の順に配る。
- 代替案：子もそれぞれ `tea.Model` にする → 型アサーションが増え、サイズを親から渡しにくい。不採用。

### D2. `tea.View` で端末モードを宣言する
`View()` が返す `tea.View` に `AltScreen = true`、`MouseMode = tea.MouseModeAllMotion`（マウス無効時は未設定）、`ReportFocus = true`、`KeyboardEnhancements` を設定する。入力欄表示中だけ `Cursor` を設定する（M2 の IME 対応の前提）。同期出力と書記素幅モードは Bubble Tea v2 に任せる。
- 代替案：Bubble Tea v1 → 宣言的な View、`Cursor`、mode 2026/2027 の自動利用がない。不採用。
- Bubble Tea v2.4.1 での実確認結果：`tea.View` は `tea.NewView(content)` で生成し、`AltScreen = true`、`MouseMode = tea.MouseModeAllMotion`（無効時は `tea.MouseModeNone`）、`ReportFocus = true`、`Cursor = tea.NewCursor(x, y)` を持つ。キーボード拡張はデフォルトで基本のキー区別（disambiguation）が要求され、`tea.KeyboardEnhancementsMsg.SupportsKeyDisambiguation()` で判定できる。色プロファイル問い合わせは起動時自動通知に加えて `tea.RequestCapability("RGB")` / `tea.RequestCapability("Tc")` を送る。端末バージョンは `tea.RequestTerminalVersion`、背景色は `tea.RequestBackgroundColor`。

### D3. レイアウトは純粋関数で矩形を計算する
`layout.Compute(width, height, state) Rects` が各領域の矩形（アクティビティバー、サイドバー、境界線、タブバー、パンくず、本文、ステータスバー）を返す純粋関数にする。レスポンシブ規則（100/70/50列、10行）とサイドバー幅の丸め（25%、24〜48列）はここに集約し、表形式の単体テストで検証する。マウスはこの矩形でヒットテストし、領域内の相対座標に変換して子へ渡す。
- 代替案：各コンポーネントが自分の位置を覚える → リサイズ時に不整合が起きやすい。不採用。

### D4. ツリーは「ノード木＋可視行リスト」の2層にする
`fstree` はディレクトリごとに子を遅延読み込みするノード木を持ち、展開・折りたたみ・再読み込み・絞り込みのときだけ、展開済みノードを平坦化した可視行リストを作り直す。描画は可視行リストのうち画面内の範囲だけを対象にする。コンパクトフォルダーは平坦化の段階で「子がフォルダ1つだけ」の連鎖をまとめて1行にする（ノード木は変えない）。並び替えは読み込み時に1回だけ行う。
- 代替案：毎フレーム木を走査して描画 → 展開ノードが数万あると16ms を超える。不採用。
- 自然順比較は小さな自前の比較関数（数字の連続を数値として比較、大文字小文字を無視）にする。依存を増やさないため。

### D5. 重い処理は `tea.Cmd` で行い、結果は世代番号で照合する
ディレクトリ読み込み（`fstree.DirLoadedMsg`）、ファイル読み込み（`editor.FileLoadedMsg`）は `tea.Cmd` で別ゴルーチンに出す。自動プレビューは `app.PreviewTickMsg{Seq}` を100ms 後に発行し、受信時の `Seq` が最新でなければ捨てる。ファイル読み込み結果も要求時の世代番号を持たせ、古い結果は捨てる。
- 代替案：`Update` 内で同期読み込み → 大きなファイルや遅いディスクで固まる。不採用。

### D6. エディタ領域は M1 では1文書だけを持つ
タブ管理は `add-viewer-tabs-highlighting` で入れるため、M1 のエディタ領域は「現在の1文書」だけを持つ。タブバーの行には現在のファイル名を1つだけ表示し、パンくずの行にはルートからの相対パスをそのまま表示する。文書の状態（スクロール位置、カーソル行）は後でタブごとに持たせられるよう、`viewer.Model` の中に閉じ込めておく。
- ソース管理ビューは M1 では空の仮ビュー（見出しのみ）とし、`add-git-status-diff-watch` で中身を実装する。`--view scm` とアクティビティバーの切替はこの仮ビューで成立させる。

### D7. 文字の扱いは `textenc` に集約する
表示幅と切り詰めは `charmbracelet/x/ansi`（lipgloss v2 の依存）に任せる。NFC 正規化は `golang.org/x/text/unicode/norm`。制御文字の無害化（C0 は `^X` 形式、ESC は `␛`、C1 は `\u0080` 形式などの可視表記）は表示直前の1か所で行い、ファイル内容とファイル名の両方に適用する。ノードは「OS から得た元のバイト列の名前」と「表示用 NFC 名」の両方を持つ。絞り込みの比較は NFC 化して大文字小文字を無視した部分一致にする。

### D8. 配色は意味名の構造体、アイコンは種別ごとの対応表
`theme.Theme` に意味名のフィールド（`SidebarBg`、`EditorBg`、`ListActiveSelectionBg`、`ListInactiveSelectionBg`、`LineNumberFg`、`AccentFg` など）を持たせ、M1 では Dark の値だけを定義する。`paint_background = false` のときは背景系フィールドを「色なし」にする。256色への劣化は lipgloss v2 の色プロファイルに任せる。アイコンは `nerd` / `unicode` / `ascii` の3つの対応表を持ち、拡張子・ファイル名から引く。

### D9. 端末機能は起動時の問い合わせ＋500ms タイマーで確定する
`Init` で色プロファイル、キーボード拡張、端末バージョン、背景色を問い合わせ、同時に500ms のタイマーを出す。タイマー到着時点で未応答の項目は非対応として `termcap.Caps` に確定する。描画は確定を待たずに既定値で始め、確定後に再描画する。

### D10. 表示文字列はキー付きカタログ
`i18n.T(key)` が現在言語のカタログから文字列を返し、未定義キーはキー名を返す。全キーの一覧をテストで走査し、日本語カタログの抜けを検出する。英語カタログは後続 change で追加する。

### D11. CLI と設定の優先順位
フラグ解析は `spf13/pflag`。TTY 判定は `charmbracelet/x/term` の `IsTerminal`。`config.Default()` が SPEC §17 の既定値を返し、フラグは `pflag` の `Changed` を見て指定されたものだけ上書きする（後続 change で既定値と フラグの間に設定ファイルを挟む）。`--version` の値は `-ldflags -X` で埋め込む（未指定時は `dev`）。

### D12. テスト基盤
- ゴールデンテスト：`app.Model` を固定サイズ（80×24、120×40、200×50）、ASCII アイコン、色なしで描画し、`testdata/golden/*.txt` と比較する。`-update` フラグで更新する。
- 操作テスト：Bubble Tea v2 対応の teatest（`charmbracelet/x/exp/teatest/v2` など）があれば使い、なければ `Update` にメッセージ列を直接流す小さなハーネスを `internal/app/apptest` に置く。
- CI：GitHub Actions で macOS と Ubuntu の `go test ./...`、`go vet ./...`、`staticcheck ./...`。

### D13. 画像の寸法取得
標準ライブラリの `image.DecodeConfig`（png / jpeg / gif）と `golang.org/x/image/webp` でヘッダだけを読む。本体はデコードしない。

## Risks / Trade-offs

- [Bubble Tea v2 / lipgloss v2 の API が SPEC 執筆時から変わっている] → 着手直後に最小の `tea.View` サンプルで代替画面・マウス・フォーカス報告・キーボード拡張を確認してから本体に入る。差異は design に追記する
- [起動150ms を満たせない（端末問い合わせや初回ディレクトリ読み込みが遅い）] → 問い合わせの応答を待たずに描画を始める（D9）。ルート直下の読み込みだけを同期的な初回描画の対象にし、ベンチマークで計測する
- [Tabghostty / Rex が §14.2 の機能の一部に非対応] → 非対応時の代替動作を spec で必須にしている。実機確認の結果を SPEC.md に記入し、既定値の見直しが必要なら別 change にする
- [Nerd Font の記号が Tabghostty / Rex で崩れる] → `--icons unicode` / `ascii` で回避できる。既定値の変更は SPEC §24-5 に従い実機確認後に判断する
- [ゴールデンテストが lipgloss の版上げで大量に壊れる] → 色なし・ASCII で比較し、`-update` で一括更新できるようにする
- [GitHub のリポジトリ名は `sudabon/CodeView`（大文字）で、モジュールパス `github.com/sudabon/codeview`（小文字）と表記が異なる] → GitHub はリポジトリ名の大文字小文字を区別しないため `go install github.com/sudabon/codeview/cmd/codeview@latest` は動く見込み。最初のタグを打った時点で実際に `go install` できることを確認し、問題があればリポジトリ名を `codeview` に変更する（SPEC §24-1）

## Open Questions

- SPEC §14.2 の確認表（Tabghostty と Rex の各機能の対応状況）は実機確認で埋める。結果によって spec や実装の分岐は変わらない（非対応時の代替動作はすでに定めている）。
