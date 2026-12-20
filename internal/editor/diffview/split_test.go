package diffview

import (
	"strings"
	"testing"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

const multiHunkDiff = `diff --git a/sample.go b/sample.go
index 1111111..2222222 100644
--- a/sample.go
+++ b/sample.go
@@ -1,2 +1,5 @@
 package sample
+// added 1
+// added 2
+// added 3
 func A() {}
@@ -20,6 +23,3 @@ func B() {}
 func C() {
-	del1()
-	del2()
-	del3()
 	keep()
 }
@@ -50,3 +50,4 @@ func D() {}
 func E() {
-	oldOne()
+	newOne()
+	newTwo()
 }
`

func TestSplitBuildPairingAndRendering(t *testing.T) {
	cat := i18n.New("ja")
	spec := git.DiffSpec{Path: "sample.go"}
	m := New(spec, "/repo/sample.go", "sample.go", 4, false, cat)
	m.LayoutMode = LayoutAuto
	m.SplitMinWidth = 140
	m = m.ApplyDiff([]byte(multiHunkDiff), nil, "", false)

	// auto threshold check: <140 unified, >=140 split.
	if m.EffectiveSplit(139) {
		t.Error("width 139 should be unified under auto/140")
	}
	if !m.EffectiveSplit(140) {
		t.Error("width 140 should be split under auto/140")
	}

	// Render at 160x24 -> split view.
	out := m.ViewContent(160, 24, theme.Plain())
	lines := strings.Split(out, "\n")
	if len(lines) != 24 {
		t.Fatalf("line count = %d, want 24", len(lines))
	}
	for i, l := range lines {
		if w := textenc.Width(l); w != 160 {
			t.Fatalf("line %d display width = %d, want 160: %q", i, w, l)
		}
	}

	// Add-only hunk should produce diagonal filler '╱' on the left side.
	if !strings.Contains(out, "╱╱╱") {
		t.Errorf("expected diagonal filler '╱' in split rendering:\n%s", out)
	}
	// Verify pairing counts:
	// Hunk 0: 1 ctx + 3 adds (Left==nil) + 1 ctx = 5 rows
	// Omitted separator = 1 row
	// Hunk 1: 1 ctx + 3 dels (Right==nil) + 2 ctx = 6 rows
	// Omitted separator = 1 row
	// Hunk 2: 1 ctx + max(1 del, 2 add)=2 rows (row0 paired, row1 Left==nil) + 1 ctx = 4 rows
	var leftFillers, rightFillers, pairedBoth int
	for _, sr := range m.SplitRows {
		if sr.IsOmitted {
			continue
		}
		switch {
		case sr.Left == nil && sr.Right != nil:
			leftFillers++
		case sr.Left != nil && sr.Right == nil:
			rightFillers++
		case sr.Left != nil && sr.Right != nil && sr.Left.Kind == LineDeleted && sr.Right.Kind == LineAdded:
			pairedBoth++
		}
	}
	if leftFillers != 4 { // 3 from add-only + 1 extra add in mixed hunk
		t.Errorf("leftFillers = %d, want 4", leftFillers)
	}
	if rightFillers != 3 { // 3 from delete-only hunk
		t.Errorf("rightFillers = %d, want 3", rightFillers)
	}
	if pairedBoth != 1 { // oldOne() <-> newOne()
		t.Errorf("pairedBoth = %d, want 1", pairedBoth)
	}

	// ToggleLayout ('v') locks the tab out of auto width switching.
	m = m.ToggleLayout(160, 24)
	if m.EffectiveSplit(160) {
		t.Error("after ToggleLayout from split at width 160, should be unified")
	}
	if m.EffectiveSplit(200) {
		t.Error("overridden tab should stay unified even when width grows to 200")
	}
}

func TestSplitWrapAlignsLeftAndRightHeights(t *testing.T) {
	cat := i18n.New("ja")
	longDiff := `diff --git a/w.txt b/w.txt
--- a/w.txt
+++ b/w.txt
@@ -1,2 +1,2 @@
-short old
+this is a very long replacement line that must wrap across multiple visual rows in split view
 context line
`
	m := New(git.DiffSpec{Path: "w.txt"}, "/repo/w.txt", "w.txt", 4, true, cat)
	m.LayoutMode = LayoutSplit
	m = m.ApplyDiff([]byte(longDiff), nil, "", false)

	out := m.ViewContent(60, 10, theme.Plain())
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if w := textenc.Width(l); w != 60 {
			t.Fatalf("wrapped split line %d width = %d, want 60: %q", i, w, l)
		}
	}
	// Context line should appear below all wrapped rows of the long added line.
	ctxRow := -1
	for i, l := range lines {
		if strings.Contains(l, "context line") {
			ctxRow = i
			break
		}
	}
	if ctxRow < 3 {
		t.Errorf("expected long right line to wrap across >=2 rows before context line (ctxRow=%d):\n%s", ctxRow, out)
	}
}

func TestHunkNavigationAndFullFileAndIgnoreWhitespaceHeader(t *testing.T) {
	cat := i18n.New("ja")
	m := New(git.DiffSpec{Path: "sample.go"}, "/repo/sample.go", "sample.go", 4, false, cat)
	m.LayoutMode = LayoutUnified
	m = m.ApplyDiff([]byte(multiHunkDiff), nil, "", false)

	starts := m.hunkStarts(100)
	if len(starts) != 3 {
		t.Fatalf("hunkStarts = %v, want 3 hunks", starts)
	}
	if m.CursorRow != starts[0] {
		t.Fatalf("initial cursor = %d, want %d", m.CursorRow, starts[0])
	}

	// '[' at first hunk must NOT move.
	m = m.HandleKeyWithWidth("[", 100, 20)
	if m.CursorRow != starts[0] {
		t.Fatalf("'[' at first hunk moved cursor to %d", m.CursorRow)
	}
	// ']' moves to hunk 2, then hunk 3.
	m = m.HandleKeyWithWidth("]", 100, 20)
	if m.CursorRow != starts[1] {
		t.Fatalf("first ']' cursor = %d, want %d", m.CursorRow, starts[1])
	}
	m = m.HandleKeyWithWidth("]", 100, 20)
	if m.CursorRow != starts[2] {
		t.Fatalf("second ']' cursor = %d, want %d", m.CursorRow, starts[2])
	}
	// ']' at last hunk must NOT move.
	m = m.HandleKeyWithWidth("]", 100, 20)
	if m.CursorRow != starts[2] {
		t.Fatalf("']' at last hunk moved cursor to %d", m.CursorRow)
	}
	// '[' moves back to hunk 2.
	m = m.HandleKeyWithWidth("[", 100, 20)
	if m.CursorRow != starts[1] {
		t.Fatalf("'[' from hunk 3 cursor = %d, want %d", m.CursorRow, starts[1])
	}

	// FullFile omits all LineOmitted separators.
	mFull := New(git.DiffSpec{Path: "sample.go", FullFile: true, IgnoreWhitespace: true}, "/repo/sample.go", "sample.go", 4, false, cat)
	mFull.LayoutMode = LayoutUnified
	mFull = mFull.ApplyDiff([]byte(multiHunkDiff), nil, "", false)
	for _, r := range mFull.Rows {
		if r.Kind == LineOmitted {
			t.Fatal("FullFile mode must NOT emit LineOmitted separator rows")
		}
	}
	header := mFull.renderHeader(100, theme.Plain())
	if !strings.Contains(header, "[空白無視]") {
		t.Errorf("expected [空白無視] in header when IgnoreWhitespace=true, got %q", header)
	}
}
