package scm

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/selection"
	"github.com/sudabon/codeview/internal/theme"
)

func selectSCM(mode string) Model {
	m := New(i18n.New("ja"))
	m.SetRepoState(git.RepoReady)
	m.SetStatus(sampleDerived(), 30)
	m.SetViewMode(mode, 30)
	return m
}

// dragLine drags over the whole of screen lines y0..y1 and returns the copied
// text and what View draws in the highlighted cells.
func dragLine(m Model, icons theme.IconSet, y0, y1, w, h int) (text, cells string) {
	s := m.Selectable(icons)
	pane, _ := s.PaneAt(0, y0, w, h)
	sel := selection.Selection{Pane: pane, Anchor: s.PointAt(pane, 0, y0, w, h), Head: s.PointAt(pane, w-1, y1, w, h)}
	lines := strings.Split(ansi.Strip(m.View(w, h, true, false, theme.Plain(), icons)), "\n")
	var out []string
	for _, sp := range s.Spans(sel, w, h) {
		out = append(out, ansi.Cut(lines[sp.Y], sp.X0, sp.X1))
	}
	return s.SelectedText(sel, w), strings.Join(out, "|")
}

func lineOf(t *testing.T, m Model, icons theme.IconSet, w, h int, sub string) int {
	t.Helper()
	for y, l := range strings.Split(ansi.Strip(m.View(w, h, true, false, theme.Plain(), icons)), "\n") {
		if strings.Contains(l, sub) {
			return y
		}
	}
	t.Fatalf("%q is not on screen", sub)
	return -1
}

func TestSelectableRowTextExcludesDecorations(t *testing.T) {
	const h = 24
	for _, tc := range []struct {
		mode string
		w    int
		find string
		want string
	}{
		{ViewModeList, 60, "main  ", "main  +1 -0"},
		{ViewModeList, 60, "マージの変更", "マージの変更"},
		{ViewModeList, 60, "ステージされている変更", "ステージされている変更"},
		{ViewModeList, 60, "service.go", "service.go  internal/api"},
		{ViewModeList, 60, "new.go", "new.go ← old.go  internal/git"},
		{ViewModeList, 60, "notes.md", "notes.md"},
		{ViewModeList, 18, "service.go", "service.go"}, // no room for the folder
		{ViewModeTree, 60, "internal/api", "internal/api"},
		{ViewModeTree, 60, "service.go", "service.go"},
	} {
		m, icons := selectSCM(tc.mode), theme.Icons("ascii")
		y := lineOf(t, m, icons, tc.w, h, tc.find)
		if text, cells := dragLine(m, icons, y, y, tc.w, h); text != tc.want || cells != tc.want {
			t.Errorf("%s w=%d %q: text = %q, cells = %q, want %q", tc.mode, tc.w, tc.find, text, cells, tc.want)
		}
	}
}

func TestSelectableMultipleRows(t *testing.T) {
	const w, h = 60, 24
	m, icons := selectSCM(ViewModeList), theme.Icons("ascii")
	y := lineOf(t, m, icons, w, h, "マージの変更")
	if text, _ := dragLine(m, icons, y, y+1, w, h); text != "マージの変更\nservice.go  internal/api" {
		t.Errorf("text = %q", text)
	}
	if text, _ := dragLine(m, icons, 1, y+1, w, h); text != "main  +1 -0" {
		t.Errorf("starting on the branch row: text = %q", text)
	}
}

func TestSelectableTruncatedNameCopiesWhole(t *testing.T) {
	const w, h = 24, 24
	const name = "a_very_long_file_name_that_does_not_fit.go"
	m, icons := selectSCM(ViewModeList), theme.Icons("ascii")
	y := lineOf(t, m, icons, w, h, "notes.md")
	m.Rows[y-2].Item.NFCPath = "docs/" + name
	if text, _ := dragLine(m, icons, y, y, w, h); text != name {
		t.Errorf("text = %q, want the whole name", text)
	}
}

func TestSelectableNothingWithoutRepository(t *testing.T) {
	m := selectSCM(ViewModeList)
	m.RepoState = git.RepoDisabledFlag
	s := m.Selectable(theme.Icons("ascii"))
	for y := 0; y < 5; y++ {
		if _, ok := s.PaneAt(3, y, 40, 20); ok {
			t.Errorf("line %d should not be selectable", y)
		}
	}
}
