package diffview

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/selection"
	"github.com/sudabon/codeview/internal/theme"
)

var _ selection.Surface = Model{}

// Rows: 0 " a", 1 "-old", 2 "+new", 3 "+new2", 4 omitted lines, 5 " z", 6 "+w"
const selectDiff = `diff --git a/s.txt b/s.txt
index 1111111..2222222 100644
--- a/s.txt
+++ b/s.txt
@@ -1,2 +1,3 @@
 a
-old
+new
+new2
@@ -20,1 +21,2 @@
 z
+w
`

func selectModel(t *testing.T, layout string) Model {
	t.Helper()
	m := New(git.DiffSpec{Path: "s.txt"}, "/repo/s.txt", "s.txt", 4, false, i18n.New("ja"))
	m.LayoutOverride = layout
	m = m.ApplyDiff([]byte(selectDiff), nil, "", false)
	if len(m.Rows) != 7 || m.Rows[4].Kind != LineOmitted || len(m.SplitRows) != 6 {
		t.Fatalf("unexpected fixture: rows=%+v split=%d", m.Rows, len(m.SplitRows))
	}
	return m
}

func paneSel(pane, r0, c0, r1, c1 int) selection.Selection {
	return selection.Selection{Pane: pane, Anchor: selection.Point{Row: r0, Col: c0}, Head: selection.Point{Row: r1, Col: c1}}
}

// spanTexts returns what is drawn under each span of s.
func spanTexts(m Model, s selection.Selection, w, h int) []string {
	lines := strings.Split(m.ViewContent(w, h, theme.Plain()), "\n")
	var out []string
	for _, sp := range m.Spans(s, w, h) {
		out = append(out, ansi.Cut(lines[sp.Y], sp.X0, sp.X1))
	}
	return out
}

func TestSelectUnified(t *testing.T) {
	const w, h = 60, 12 // line numbers and sign take 11 cells; line 0 is the header
	m := selectModel(t, LayoutUnified)
	if _, ok := m.PaneAt(20, 0, w, h); ok {
		t.Error("the header is not selectable")
	}
	if pane, ok := m.PaneAt(20, 1, w, h); !ok || pane != PaneUnified {
		t.Errorf("PaneAt = %d, %v", pane, ok)
	}
	if got, want := m.PointAt(PaneUnified, 13, 2, w, h), (selection.Point{Row: 1, Col: 2}); got != want {
		t.Errorf("PointAt = %+v, want %+v", got, want)
	}
	all := paneSel(PaneUnified, 0, 0, 5, selection.EndOfRow)
	if got := m.SelectedText(all, w); got != "a\nold\nnew\nnew2\nz" {
		t.Errorf("SelectedText = %q", got)
	}
	if got := strings.Join(spanTexts(m, all, w, h), "|"); got != "a|old|new|new2|z" {
		t.Errorf("highlighted cells = %q", got)
	}
}

func TestSelectSplitStaysOnStartingSide(t *testing.T) {
	const w, h = 41, 12 // left 0..19, divider 20, right 21..40; gutters are 7 cells
	m := selectModel(t, LayoutSplit)
	if pane, ok := m.PaneAt(3, 1, w, h); !ok || pane != PaneLeft {
		t.Errorf("left PaneAt = %d, %v", pane, ok)
	}
	if pane, ok := m.PaneAt(30, 1, w, h); !ok || pane != PaneRight {
		t.Errorf("right PaneAt = %d, %v", pane, ok)
	}
	if got, want := m.PointAt(PaneLeft, 35, 1, w, h), (selection.Point{Row: 0, Col: 12}); got != want {
		t.Errorf("left pane, pointer on the right side: PointAt = %+v, want %+v", got, want)
	}
	if got, want := m.PointAt(PaneRight, 29, 2, w, h), (selection.Point{Row: 1, Col: 1}); got != want {
		t.Errorf("right PointAt = %+v, want %+v", got, want)
	}
	for _, tc := range []struct {
		pane        int
		text, cells string
	}{
		{PaneLeft, "a\nold\nz", "a|old|z"},
		{PaneRight, "a\nnew\nnew2\nz", "a|new|new2|z"},
	} {
		s := paneSel(tc.pane, 0, 0, 4, selection.EndOfRow)
		if got := m.SelectedText(s, w); got != tc.text {
			t.Errorf("pane %d: SelectedText = %q, want %q", tc.pane, got, tc.text)
		}
		if got := strings.Join(spanTexts(m, s, w, h), "|"); got != tc.cells {
			t.Errorf("pane %d: highlighted cells = %q, want %q", tc.pane, got, tc.cells)
		}
		for _, sp := range m.Spans(s, w, h) {
			if onLeft := sp.X1 <= 20; onLeft != (tc.pane == PaneLeft) {
				t.Errorf("pane %d: span %+v is on the other side", tc.pane, sp)
			}
		}
	}
}

func TestSelectDroppedWhenLayoutChanges(t *testing.T) {
	const w, h = 60, 12
	split, unified := selectModel(t, LayoutSplit), selectModel(t, LayoutUnified)
	for _, tc := range []struct {
		m    Model
		pane int
	}{{unified, PaneLeft}, {unified, PaneRight}, {split, PaneUnified}} {
		s := paneSel(tc.pane, 0, 0, 1, selection.EndOfRow)
		if text, spans := tc.m.SelectedText(s, w), tc.m.Spans(s, w, h); text != "" || len(spans) != 0 {
			t.Errorf("pane %d is not on display, got %q %v", tc.pane, text, spans)
		}
	}
}

func TestSelectWrappedDiff(t *testing.T) {
	const h = 12
	for _, tc := range []struct {
		layout string
		w      int // leaves 4 cells of text per line
		pane   int
	}{{LayoutUnified, 15, PaneUnified}, {LayoutSplit, 23, PaneRight}} {
		m := selectModel(t, tc.layout)
		m.Wrap = true
		m.Rows[0].Text, m.Rows[0].Segments = "abcdefghij", nil
		m.SplitRows = BuildSplitRows(m.Rows, false)
		s := paneSel(tc.pane, 0, 2, 0, 8)
		if got := m.SelectedText(s, tc.w); got != "cdefghi" {
			t.Errorf("%s: SelectedText = %q", tc.layout, got)
		}
		if got := strings.Join(spanTexts(m, s, tc.w, h), "|"); got != "cd|efgh|i" {
			t.Errorf("%s: highlighted cells = %q", tc.layout, got)
		}
		// Header, then three lines for row 0: line 4 is row 1.
		if got := m.PointAt(tc.pane, tc.w-4, 4, tc.w, h); got != (selection.Point{Row: 1, Col: 0}) {
			t.Errorf("%s: PointAt after wrapped row = %+v", tc.layout, got)
		}
		if got := m.ClickRowWithWidth(3, tc.w, h).CursorRow; got != 0 {
			t.Errorf("%s: click on the wrapped row's last line: CursorRow = %d, want 0", tc.layout, got)
		}
		if got := m.ClickRowWithWidth(4, tc.w, h).CursorRow; got != 1 {
			t.Errorf("%s: click below the wrapped row: CursorRow = %d, want 1", tc.layout, got)
		}
	}
}
