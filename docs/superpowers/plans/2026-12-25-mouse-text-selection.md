# マウスによる文字の選択とコピー Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 左右のエリアの文字をドラッグで選択状態にし、離した時点でクリップボードへコピーする。

**Architecture:** 選択は「文章の行と表示桁」で持ち、アプリ（`internal/app`）だけが状態を持つ。各エリアは `selection.Surface` を実装し、座標→文字位置、選択→塗るセル、選択→元のテキストを答える。強調は、描画済みの行に `selection.Paint` で重ねるので、既存の描画コードは変えない。

**Tech Stack:** Go 1.26、Bubble Tea v2、`charmbracelet/x/ansi`、`rivo/uniseg`（いずれも導入済み。依存は増やさない）

**Spec:** `docs/superpowers/specs/2026-12-25-mouse-text-selection-design.md`

## Global Constraints

- 選択の両端のセルを含む。全角文字は一部のセルにかかれば1文字として含める。
- 行番号、差分の `+` / `-`、見出し行、省略行、アイコン、字下げ、git の状態記号、件数、操作ボタンは、選択にもコピーにも含めない。
- タブ文字は保つ。インデントガイドの `│` は入れない。折り返しでは改行を入れない。行は `\n` でつなぐ。
- 選択は次の左クリックか `Esc`、または選択している文章が変わったときに消える。スクロールでは消えない。
- `ui.paint_background = false` では背景色を出力しない。強調は反転表示（SGR 7）にする。
- `ui.mouse = false` / `--no-mouse` の動作は変えない。
- 選択の背景色は Dark `#264F78`、Light `#ADD6FF`。
- コミットメッセージの末尾に `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>` を付ける。

## Review Focus

1. ボタンを離した通知が届かない（端末の外で離したなど）→ 次にボタンなしの移動が来た時点で選択を確定し、マウスに付いて伸び続けない（Task 4）
2. ドラッグ中にホイールで動かす → 始点は文字に付いたまま残り、見えていない途中の行もコピーされる（Task 4）
3. 選択中にファイルやツリーが外から書き換わる → ずれた場所を強調し続けず、選択を消す（Task 4、5）
4. 押してから離すまで同じセルの中で動いた → 選択にせず、クリックとして扱う（Task 5）
5. ダイアログを閉じるためのクリックなど、左エリアで押していないのに離した通知だけが来る → 何も実行しない（Task 5）

## File Structure

| ファイル | 役割 |
|---|---|
| `internal/selection/selection.go`（新規） | 選択範囲の型、`Surface`、元テキストの切り出し、強調の重ね描き |
| `internal/editor/viewer/select.go`（新規） | ファイル表示の `Surface` |
| `internal/editor/diffview/select.go`（新規） | 差分表示の `Surface`（統合・左右分割） |
| `internal/sidebar/explorer/select.go`、`internal/sidebar/scm/select.go`（新規） | 左エリアの `Surface` |
| `internal/app/select.go`（新規） | ドラッグの状態、コピー、消去、重ね描き |
| `internal/app/model.go`、`internal/theme/theme.go`、`internal/i18n/i18n.go` | 呼び出し、配色、文言 |

---

### Task 1: 選択範囲の共通部品

**Files:** Create `internal/selection/selection.go`, `internal/selection/selection_test.go`

**Interfaces — Produces:**

```go
type Point struct{ Row, Col int } // Col は行の文字列の先頭からの表示桁
const EndOfRow = 1 << 30          // 行末より右を表す Col
type Selection struct {
	Pane         int // Surface の中の区画。ドラッグ中は変わらない
	Anchor, Head Point
}
func (s Selection) Rows() (first, last int)
// Columns は row で選択されている桁 [start, end)。最終行より前の行の end は EndOfRow。範囲外の行は ok=false。
func (s Selection) Columns(row int) (start, end int, ok bool)
// Slice は raw のうち表示桁 [start, end) にかかる文字を、元のまま（タブはタブのまま）返す。
func Slice(raw string, tabSize, start, end int) string
// Snap は [start, end) を文字の境界へ広げ、文字列の幅に収める。かかる文字がなければ start == end。
func Snap(raw string, tabSize, start, end int) (int, int)
type Span struct{ Y, X0, X1 int } // エリア内のセル [X0, X1)
// Paint は描画済みの1行の [x0, x1) に sgr を重ねる。前景色と行の幅は変えない。
func Paint(line string, x0, x1 int, sgr string) string
type Surface interface {
	PaneAt(x, y, w, h int) (pane int, ok bool)  // ドラッグを始められる位置か
	PointAt(pane, x, y, w, h int) Point         // エリア外の座標は端に丸める
	Spans(s Selection, w, h int) []Span
	SelectedText(s Selection, w int) string     // 区画が今の表示に存在しなければ ""
}
```

- [ ] **Step 1: 失敗するテストを書く**

```go
func TestColumnsIncludesBothEndsInEitherDirection(t *testing.T) {
	fwd := Selection{Anchor: Point{1, 3}, Head: Point{3, 2}}
	rev := Selection{Anchor: Point{3, 2}, Head: Point{1, 3}}
	// 両方で: 行0 → ok=false / 行1 → 3, EndOfRow / 行2 → 0, EndOfRow / 行3 → 0, 3 / 行4 → ok=false
	// 1行だけ: Anchor{0,5} Head{0,2} → 2, 6
	// 行末: Anchor{0,2} Head{0,EndOfRow} → 2, EndOfRow
}

func TestSliceAndSnap(t *testing.T) {
	cases := []struct {
		raw              string
		start, end       int
		text             string
		snapFrom, snapTo int
	}{
		{"\tfoo()", 0, 5, "\tf", 0, 5},
		{"\tfoo()", 2, 3, "\t", 0, 4},           // タブの途中
		{"日本語 text", 1, 2, "日", 0, 2},         // 全角の右半分
		{"日本語 text", 1, 3, "日本", 0, 4},
		{"e\u0301x", 0, 1, "e\u0301", 0, 1},     // 結合文字
		{"a\x1bb", 1, 2, "\x1b", 1, 2},          // 画面では ␛、コピーは元の文字
		{"abc", 1, EndOfRow, "bc", 1, 3},
		{"abc", 5, 9, "", 3, 3},
		{"", 0, EndOfRow, "", 0, 0},
	} // tabSize = 4
}

func TestPaintKeepsTextWidthAndForeground(t *testing.T) {
	line := theme.RenderStyled("ab日本", red, black, false, false) + theme.RenderStyled("cd", green, nil, true, false)
	got := Paint(line, 1, 7, "\x1b[7m")
	// ansi.Strip(got) == ansi.Strip(line)、幅も同じ
	// ansi.Cut(got, 1, 7) は "\x1b[7m" を含む。ansi.Cut(got, 0, 1) と ansi.Cut(got, 7, 8) の Strip 後は "a" と "d"
	// Paint(line, 3, 3, …) == line
}
```

- [ ] **Step 2:** `go test ./internal/selection` → ビルドエラーで FAIL
- [ ] **Step 3: 実装する。** 桁の数え方は `viewer.buildDisplayClusters` に合わせる（書記素ごとに `textenc.Width(textenc.Sanitize(g))`、タブは次のタブ位置まで、幅0の文字は直前の文字に付ける）。`Paint` は `ansi.Cut` で3つに分け、中央の先頭と、中央にあるすべての SGR の直後に `sgr` を差し込み、最後に `\x1b[m` で閉じる。
- [ ] **Step 4:** `go test ./internal/selection` → PASS
- [ ] **Step 5:** コミット `feat(selection): 文字選択の共通部品を追加`

---

### Task 2: ファイル表示の Surface

**Files:** Create `internal/editor/viewer/select.go`, `internal/editor/viewer/select_test.go`

**Interfaces — Consumes:** Task 1。**Produces:** `viewer.Model` が `selection.Surface` を満たす（区画は 0 だけ。`Row` は `Lines` の添字）。

- [ ] **Step 1: 失敗するテストを書く**（`Kind=KindText`、行番号あり、`TabSize=4`、`w=40, h=10`）

```go
// Lines = {"\tfoo()", "日本語 text", "end"} … 行番号の幅は 4
// PointAt(0, 8, 0)={0,4}  PointAt(0, 1, 2)={2,0}  PointAt(0, 10, 9)={2,EndOfRow}
// PointAt(0, -5, -3)={0,0}（端に丸める）
// {0,4}-{1,1}: SelectedText="foo()\n日"  Spans={{0,8,13},{1,4,6}}
// {0,0}-{0,4}: SelectedText="\tf"（IndentGuides=true でも │ は入らない）
// ScrollX=2 → PointAt(0, 4, 0)={0,2}。{0,0}-{1,EndOfRow} の SelectedText は隠れた左側も含む
func TestSelectUnwrapped(t *testing.T)

// Lines={"abcdefghij"}, Wrap=true, w=8（本文の幅 4）
// PointAt(0, 5, 1)={0,5}  {0,2}-{0,8}: SelectedText="cdefghi"  Spans={{0,6,8},{1,4,8},{2,4,5}}
func TestSelectWrappedHasNoExtraNewline(t *testing.T)

// Truncated=true の 1 行目、KindEmpty / KindBinary / KindImage / KindError → PaneAt の ok=false
func TestSelectStartsOnlyOnText(t *testing.T)
```

- [ ] **Step 2:** `go test ./internal/editor/viewer -run TestSelect` → FAIL
- [ ] **Step 3: 実装する。** 表示中の各画面行について `{Y, 行の添字, 開始桁, 終了桁}` を返す非公開の関数を1つ作り、`PointAt` と `Spans` の両方で使う。文章より下の空白行は最終行の `EndOfRow` とする。
- [ ] **Step 4:** `go test ./internal/editor/viewer` → PASS
- [ ] **Step 5:** コミット `feat(viewer): ファイル表示の文字選択に対応`

---

### Task 3: 差分表示の Surface

**Files:** Create `internal/editor/diffview/select.go`, `internal/editor/diffview/select_test.go`。Modify `internal/editor/diffview/diffview.go`（`ClickRowWithWidth`）

**Interfaces — Consumes:** Task 1。**Produces:** `diffview.Model` が `selection.Surface` を満たす。`const (PaneUnified = 0; PaneLeft = 1; PaneRight = 2)`。`Row` は `Rows` または `SplitRows` の添字。

- [ ] **Step 1: 失敗するテストを書く**

```go
// Rows = context "a" / deleted "old" / added "new" / added "new2" / omitted / context "z"
// 統合（w=60、行番号の幅 11、1 行目は見出し）:
//   PaneAt(20, 0) → ok=false   PaneAt(20, 1) → PaneUnified
//   PointAt(PaneUnified, 13, 2)={1,2}
//   {0,0}-{5,EndOfRow} → "a\nold\nnew\nnew2\nz"（+/- と省略行は入らない）
func TestSelectUnified(t *testing.T)

// 分割（LayoutOverride=LayoutSplit、w=41 → 左 0..19、区切り 20、右 21..40、行番号の幅 7）:
//   PaneAt(3, 1)=PaneLeft   PaneAt(30, 1)=PaneRight
//   左で始めて x=35 へ → PointAt(PaneLeft, 35, 1) は左側の右端の桁 {0,12}
//   {0,0}-{4,EndOfRow}: PaneLeft → "a\nold\nz"   PaneRight → "a\nnew\nnew2\nz"
//   Spans の X は PaneLeft なら 20 未満、PaneRight なら 21 以上
func TestSelectSplitStaysOnStartingSide(t *testing.T)

// 分割で選んだ PaneLeft は、統合表示に切り替えると SelectedText=="" かつ Spans が空
func TestSelectDroppedWhenLayoutChanges(t *testing.T)

// Wrap=true で 1 行目が 2 画面行に折り返すとき、ClickRowWithWidth(3, …) の CursorRow は 1
func TestClickRowAccountsForWrap(t *testing.T)
```

- [ ] **Step 2:** `go test ./internal/editor/diffview -run 'TestSelect|TestClickRow'` → FAIL
- [ ] **Step 3: 実装する。** Task 2 と同じく、画面行の一覧を返す非公開の関数を `PointAt`、`Spans`、`ClickRowWithWidth` で共用する。折り返しの行数は描画側と同じ「全桁数を本文の幅で割って切り上げ、分割時は左右の多い方」。`ClickRowWithWidth` の修正は、折り返し表示では今のクリックが違う行を選んで画面を動かし、ドラッグの始点がずれるため必要になる。
- [ ] **Step 4:** `go test ./internal/editor/diffview` → PASS
- [ ] **Step 5:** コミット `feat(diffview): 差分表示の文字選択に対応`

---

### Task 4: 右エリアのドラッグ、強調、コピー

**Files:** Create `internal/app/select.go`, `internal/app/select_test.go`。Modify `internal/app/model.go`, `internal/theme/theme.go`, `internal/theme/theme_test.go`, `internal/i18n/i18n.go`

**Interfaces**
- Consumes: Task 1〜3
- Produces:

```go
type selectArea int // areaNone, areaSidebar, areaEditor
type textSelection struct {
	area     selectArea
	key      string // 表示内容の識別子。変わったら選択を捨てる
	pressed, dragging bool
	pressX, pressY    int
	canSelect bool   // 押した位置から選択を始められるか
	active    bool   // sel が有効か
	sel       selection.Selection
	text      string // 確定時にコピーした文字列
}
// Model に sel textSelection を追加する。
func (m Model) selectSurface(area selectArea) (s selection.Surface, rect layout.Rect, key string) // 表示されていなければ key==""
func (m *Model) beginPress(area selectArea, x, y int)
func (m *Model) dragTo(x, y int)
func (m *Model) endPress(x, y int) (wasDrag bool, cmd tea.Cmd)
func (m *Model) reconcileSelection()
```

`theme.Theme.TextSelectionBg color.Color`（`clearBackgrounds` と `Plain` では NoColor）。i18n は `KeyToastCopiedLines`: 日本語 `%d行コピーしました`、英語 `Copied %d lines`。

動作の決まり:
- 左クリックを受けたら、どの領域でも今の選択を消してから処理する。
- 押したセルと違うセルへの移動で `dragging` にする。離した座標でも `dragTo` を通す。`Button == tea.MouseNone` の移動が `pressed` 中に来たら、離したものとして確定する。
- 確定時の `text` が `""` なら、コピーも通知もせず選択を消す。1行なら既存の `KeyToastCopied`、複数行なら `KeyToastCopiedLines`。
- `super+c` は選択があるときだけ、ダイアログの判定より先に処理してもう一度コピーする。
- `Esc` は、ダイアログや入力欄が開いていなければ、選択があるときはその消去だけを行う。
- `reconcileSelection` は `Update` の最後に、マウスの移動とホイール以外のメッセージで呼ぶ。`key` が変わったか、確定後の `SelectedText` が `text` と違えば消す。
- 強調の SGR は `TextSelectionBg`。NoColor のとき、または端末の色数が ASCII 以下（`NO_COLOR` など）のときは `\x1b[7m`。

- [ ] **Step 1: 失敗するテストを書く**（`makeSampleDir`、`a.go` を表示、`ClipboardDeps` で `copied` に記録。`drag(h, x0, y0, x1, y1)` は押す→`Button: tea.MouseLeft` の移動→離すを送る補助関数。`c` は `CurrentRects().Content`、行番号の幅は 5）

```go
func TestEditorDragCopiesOnRelease(t *testing.T)
// (c.X+5, c.Y) → (c.X+7, c.Y+1): copied=="package root\n// "、通知 "2行コピーしました"、選択は残る
// 画面の該当行に "\x1b[7m" がある。ansi.Strip した画面は選択前と同じ（ステータスバーを除く）
// 離す前は copied==""
func TestEditorDragIsClampedToEditor(t *testing.T)      // 左エリアまで動かしても、左の名前は copied に入らない
func TestPlainClickDoesNotCopy(t *testing.T)            // 同じセルで離す → copied==""、CursorLine は移る
func TestEscAndNextClickClearSelection(t *testing.T)
func TestSuperCCopiesAgainAndKeepsSelection(t *testing.T) // KeyPressMsg{Code:'c', Mod: tea.ModSuper}
func TestWheelDuringDragKeepsAnchor(t *testing.T)       // 高さ 10 で 1 行目から始め、ホイールの後に動かして離す → 1 行目から全行
func TestLostReleaseFinishesOnButtonlessMotion(t *testing.T) // 確定後に動かしても sel は変わらない
func TestSelectionDroppedWhenContentChanges(t *testing.T)    // ファイルを書き換えて再読み込み / タブ切替 → 消える。スクロールでは残る
func TestSelectionBackgroundFollowsTheme(t *testing.T)
// Dark(true): #264F78 の背景が出る。Dark(false): 背景色の SGR は出ず "\x1b[7m" が出る
```

- [ ] **Step 2:** `go test ./internal/app -run 'Editor|PlainClick|EscAnd|SuperC|Wheel|LostRelease|Selection'` → FAIL
- [ ] **Step 3: 実装する。** `RenderString` で組み立てる前の `edLines` の本文部分に `Paint` を重ねる。`copyText` はコピーと通知文を分け、既存の `y` / `Y` の通知は変えない。
- [ ] **Step 4:** `go test ./internal/app ./internal/theme ./internal/i18n` → PASS
- [ ] **Step 5:** コミット `feat(app): 右エリアの文字をドラッグで選択してコピーできるようにする`

---

### Task 5: 左エリアの選択と、クリックを離した時点へ移す変更

**Files:** Create `internal/sidebar/explorer/select.go`, `internal/sidebar/explorer/select_test.go`, `internal/sidebar/scm/select.go`, `internal/sidebar/scm/select_test.go`。Modify `internal/sidebar/explorer/explorer.go`, `internal/sidebar/scm/scm.go`, `internal/app/select.go`, `internal/app/model.go`, `internal/app/select_test.go`, `internal/app/app_test.go`, `internal/app/m2_test.go`, `internal/app/m4_test.go`

**Interfaces**
- Consumes: Task 1、Task 4 の `beginPress` / `endPress` / `selectSurface`
- Produces: `func (m explorer.Model) Selectable(icons theme.IconSet) selection.Surface`、`func (m scm.Model) Selectable(icons theme.IconSet) selection.Surface`。引数 `h` は一覧の表示行数（`treeViewportHeight` / `scm.ViewportHeight`）。区画は `0` が2行目の固定行（ルート名 / ブランチ名）、`1` が一覧。区画 1 の `Row` は `Tree.Visible` / `Rows` の添字。

選択できる文字列（いずれも画面に出す無害化後の文字列）:

| 行 | 文字列 |
|---|---|
| ルート名、ブランチ | 表示中の名前（開閉記号とアイコンを除く。ブランチの `↑↓` は含む） |
| ツリーのファイル・フォルダ | `row.Label`（リンク記号は除く） |
| 読み取りエラーの行 | エラー文 |
| 読み込み中の行、空の一覧の案内 | なし |
| ソース管理の見出し | `row.Title` |
| ソース管理のフォルダ | `row.FolderLabel` |
| ソース管理のファイル | 名前。一覧表示でフォルダ名が出ていれば `名前 + 2つの空白 + フォルダ名` |

- [ ] **Step 1: 失敗するテストを書く**

```go
// explorer / scm 共通: 行の X は View の出力を ansi.Strip して名前の位置を探して求める
func TestSelectableRowTextExcludesDecorations(t *testing.T) // アイコンの上から行末まで → 名前だけ。3 種類のアイコン設定で確認
func TestSelectableMultipleRows(t *testing.T)               // 1 行に 1 件、"\n" 区切り
func TestSelectableTruncatedNameCopiesWhole(t *testing.T)   // 幅 24 で長い名前。見えている右端まで → 全体、途中まで → そこまで
func TestSelectableFixedRowDoesNotReachList(t *testing.T)   // 区画 0 で始めて下へ動かしても固定行だけ

// app
func TestSidebarDragCopiesWithoutOpening(t *testing.T)
// 1 行目のフォルダから 2 行目の右端へドラッグ → copied == Visible[0].Label + "\n" + Visible[1].Label。
// フォルダは閉じたまま、開いているタブも変わらない
func TestSidebarClickActsOnRelease(t *testing.T)            // 押した時点では開かず、離すと開く。同じセルの移動を挟んでも開く
func TestStageButtonIgnoresDrag(t *testing.T)               // (+) から動かして離す → ステージされない
func TestReleaseWithoutPressDoesNothing(t *testing.T)       // ヘルプ表示中に押して、閉じた後に離した通知だけが来る
func TestSidebarSelectionDroppedWhenRowsShift(t *testing.T) // 選択中にファイルが増えて行がずれる → 消える。git の状態だけの更新では残る
```

- [ ] **Step 2:** `go test ./internal/sidebar/... ./internal/app -run 'Selectable|Sidebar|StageButton|ReleaseWithout'` → FAIL
- [ ] **Step 3: 左エリアの `Surface` を実装する。** 各 `renderRow` から「前置き・選択できる文字列・後ろ」を返す関数を切り出し、描画と `Selectable` の両方で使う。描画結果は変えない（既存のゴールデンテストで確認する）。
- [ ] **Step 4: クリックの処理を移す。** `handleMouseClick` の `RegionSidebar` はフォーカス移動と `beginPress` だけにし、`HandleClick` の呼び出しは、`endPress` が `wasDrag=false` を返したときに押した座標で行う。既存テストの左エリアのクリック5か所（`app_test.go` 2、`m2_test.go` 1、`m4_test.go` 2）は、押す→離すを送る `h.click(x, y) tea.Cmd` に置き換える。期待値は変えない。
- [ ] **Step 5:** `go test ./internal/sidebar/... ./internal/app` → PASS
- [ ] **Step 6:** コミット `feat(app): 左エリアの文字も選択してコピーできるようにする`

---

### Task 6: 仕様書と README、全体の確認

**Files:** Modify `SPEC.md`（§10.3）, `README.md`, `openspec/specs/workbench/spec.md`（「マウス入力」）, `openspec/specs/clipboard/spec.md`, `openspec/specs/appearance/spec.md`（「背景の塗り」）

- [ ] **Step 1: 文書を更新する。** `SPEC.md` の表に「左右のエリアでのドラッグ」を足し、左クリックは離した時点で実行すると書く。`clipboard` に「選択した文字列のコピー」の要件と、複数行・タブ文字・折り返し・`⌘C` のシナリオを足す。`appearance` に、背景を塗らない場合の選択は反転表示とする一文を足す。README の主な機能に1行足し、選択しただけでクリップボードが書き換わることを書く。
- [ ] **Step 2:** `openspec validate --specs` → エラーなし
- [ ] **Step 3:** CI と同じ `go test -race ./...`、`go vet ./...`、`staticcheck ./...` → すべて成功。`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./cmd/codeview` → 成功
- [ ] **Step 4:** 疑似端末で実際のバイナリを起動し、SGR マウスのバイト列でドラッグを送る。左右それぞれで、強調の SGR と、OSC 52 または `pbcopy` に渡った内容を確かめる（利用者のクリップボードを書き換えないよう、`PATH` の先頭に記録用の `pbcopy` を置く）。
- [ ] **Step 5:** コミット `docs: 文字の選択とコピーを仕様書と README に反映`
- [ ] **Step 6:** Tabghostty での実機確認を利用者に依頼する（ドラッグ → `⌘C` → 貼り付け）。
