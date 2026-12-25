package explorer

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/fstree"
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/selection"
	"github.com/sudabon/codeview/internal/theme"
)

func dragIn(s selection.Surface, x0, y0, x1, y1, w, h int) (selection.Selection, bool) {
	pane, ok := s.PaneAt(x0, y0, w, h)
	return selection.Selection{Pane: pane, Anchor: s.PointAt(pane, x0, y0, w, h), Head: s.PointAt(pane, x1, y1, w, h)}, ok
}

// drawnUnder returns what View draws in the cells highlighted for sel.
func drawnUnder(m Model, icons theme.IconSet, sel selection.Selection, w, h int) string {
	lines := strings.Split(ansi.Strip(m.View(w, h, true, false, "", theme.Plain(), icons)), "\n")
	var out []string
	for _, sp := range m.Selectable(icons).Spans(sel, w, h) {
		out = append(out, ansi.Cut(lines[sp.Y], sp.X0, sp.X1))
	}
	return strings.Join(out, "|")
}

func TestSelectableRowTextExcludesDecorations(t *testing.T) {
	const w, h = 40, 12
	m, _ := setupTestExplorer(t) // rows: dirA, .hidden, a.go, b.go on lines 2..5
	m.GitEnabled = true
	m.FileStatuses = map[string]git.FileStatus{"a.go": git.StatusModified}
	for _, mode := range []string{"ascii", "unicode", "nerd"} {
		icons := theme.Icons(mode)
		s := m.Selectable(icons)
		for line, want := range map[int]string{2: "dirA", 4: "a.go"} {
			sel, ok := dragIn(s, 0, line, w-1, line, w, h)
			if got := s.SelectedText(sel, w); !ok || got != want {
				t.Errorf("%s line %d: SelectedText = %q (ok=%v), want %q", mode, line, got, ok, want)
			}
			if got := drawnUnder(m, icons, sel, w, h); got != want {
				t.Errorf("%s line %d: highlighted cells = %q, want %q", mode, line, got, want)
			}
		}
	}
}

func TestSelectableMultipleRows(t *testing.T) {
	const w, h = 40, 12
	m, _ := setupTestExplorer(t)
	icons := theme.Icons("ascii")
	s := m.Selectable(icons)
	sel, _ := dragIn(s, 0, 3, w-1, 5, w, h)
	if got := s.SelectedText(sel, w); got != ".hidden\na.go\nb.go" {
		t.Errorf("SelectedText = %q", got)
	}
	if got := drawnUnder(m, icons, sel, w, h); got != ".hidden|a.go|b.go" {
		t.Errorf("highlighted cells = %q", got)
	}
	// Starting right of a name adds no empty line for it.
	sel, _ = dragIn(s, 30, 3, w-1, 4, w, h)
	if got := s.SelectedText(sel, w); got != "a.go" {
		t.Errorf("SelectedText = %q, want %q", got, "a.go")
	}
}

func TestSelectableFollowsScroll(t *testing.T) {
	const w, h = 40, 4 // two list rows are visible
	m, _ := setupTestExplorer(t)
	m.Scroll = 2
	s := m.Selectable(theme.Icons("ascii"))
	sel, _ := dragIn(s, 0, 2, w-1, 3, w, h)
	if got := s.SelectedText(sel, w); got != "a.go\nb.go" {
		t.Errorf("SelectedText = %q", got)
	}
}

func TestSelectableTruncatedNameCopiesWhole(t *testing.T) {
	const w, h = 24, 12
	const name = "a_very_long_file_name_that_does_not_fit.go"
	m, _ := setupTestExplorer(t)
	m.Tree.Visible[2].Label = name
	icons := theme.Icons("ascii")
	s := m.Selectable(icons)

	line := strings.Split(ansi.Strip(m.View(w, h, true, false, "", theme.Plain(), icons)), "\n")[4]
	x := strings.Index(line, "a_very")
	sel, _ := dragIn(s, x, 4, w-1, 4, w, h)
	if got := s.SelectedText(sel, w); got != name {
		t.Errorf("to the right edge: SelectedText = %q, want the whole name", got)
	}
	sel, _ = dragIn(s, x, 4, x+5, 4, w, h)
	if got := s.SelectedText(sel, w); got != "a_very" {
		t.Errorf("part of the name: SelectedText = %q", got)
	}
}

func TestSelectableFixedRowDoesNotReachList(t *testing.T) {
	const w, h = 40, 12
	m, _ := setupTestExplorer(t)
	m.Tree.Root.Name = "project"
	s := m.Selectable(theme.Icons("ascii"))
	sel, ok := dragIn(s, 0, 1, w-1, 5, w, h)
	if got := s.SelectedText(sel, w); !ok || got != "PROJECT" {
		t.Errorf("from the root row: SelectedText = %q (ok=%v)", got, ok)
	}
	sel, _ = dragIn(s, w-1, 3, 0, 0, w, h)
	if got := s.SelectedText(sel, w); got != "dirA\n.hidden" {
		t.Errorf("from the list upwards: SelectedText = %q", got)
	}
	if _, ok := s.PaneAt(3, 0, w, h); ok {
		t.Error("the title row is not selectable")
	}
}

func TestSelectableSpecialRows(t *testing.T) {
	const w, h = 40, 12
	m, _ := setupTestExplorer(t)
	m.Tree.Visible[1] = fstree.Row{Kind: fstree.RowLoading, Node: m.Tree.Root}
	m.Tree.Visible[2].Label = "bad\nname.go"
	s := m.Selectable(theme.Icons("ascii"))
	sel, _ := dragIn(s, 0, 2, w-1, 4, w, h)
	if got := s.SelectedText(sel, w); got != "dirA\nbad^Jname.go" {
		t.Errorf("SelectedText = %q, want one line per name and nothing for the spinner", got)
	}
	m.Tree.Visible = nil
	if _, ok := m.Selectable(theme.Icons("ascii")).PaneAt(3, 3, w, h); ok {
		t.Error("an empty list has nothing to select")
	}
}
