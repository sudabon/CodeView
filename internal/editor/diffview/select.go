package diffview

import (
	"strings"

	"github.com/sudabon/codeview/internal/selection"
)

// Panes of a diff. Selection rows index Rows in the unified pane and SplitRows
// in the left (old) and right (new) panes.
const (
	PaneUnified = iota
	PaneLeft
	PaneRight
)

// minSplitWidth is the narrowest area that is still drawn side by side.
const minSplitWidth = 10

func (m Model) showsSplit(w int) bool {
	return m.EffectiveSplit(w) && w >= minSplitWidth
}

// paneBody returns the first text cell and the text width of pane, or a zero
// width when pane is not on display.
func (m Model) paneBody(pane, w int) (x, bodyW int) {
	if m.showsSplit(w) != (pane != PaneUnified) {
		return 0, 0
	}
	switch pane {
	case PaneLeft, PaneRight:
		g := m.splitGeometry(w)
		if pane == PaneLeft {
			return g.leftGutterW, g.leftBodyW
		}
		return g.leftW + 1 + g.rightGutterW, g.rightBodyW
	default:
		_, _, gutterW := m.unifiedGutter()
		return gutterW, max(w-gutterW, 0)
	}
}

// rowLines returns a function that tells how many screen lines a row takes at
// width w.
func (m Model) rowLines(w int) func(row int) int {
	if !m.Wrap {
		return func(int) int { return 1 }
	}
	bodyW := make(map[int]int)
	for _, pane := range []int{PaneUnified, PaneLeft, PaneRight} {
		if _, bw := m.paneBody(pane, w); bw > 0 {
			bodyW[pane] = bw
		}
	}
	return func(row int) int {
		lines := 1
		for pane, bw := range bodyW {
			_, textW := selection.Snap(m.rowText(pane, row), m.TabSize, 0, selection.EndOfRow)
			lines = max(lines, (textW+bw-1)/bw)
		}
		return lines
	}
}

// line returns the diff line that pane shows on row, or nil for separators and
// rows that exist only on the other side.
func (m Model) line(pane, row int) *DiffLine {
	var dl *DiffLine
	switch pane {
	case PaneLeft:
		dl = m.SplitRows[row].Left
	case PaneRight:
		dl = m.SplitRows[row].Right
	default:
		dl = &m.Rows[row]
	}
	if dl == nil || dl.Kind == LineOmitted {
		return nil
	}
	return dl
}

func (m Model) rowText(pane, row int) string {
	if dl := m.line(pane, row); dl != nil {
		return dl.Text
	}
	return ""
}

func (m Model) paneRowCount(pane int) int {
	if pane == PaneUnified {
		return len(m.Rows)
	}
	return len(m.SplitRows)
}

// lineViews lists the lines of pane drawn by ViewContent, top to bottom.
func (m Model) lineViews(pane, w, h int) []selection.LineView {
	x, bodyW := m.paneBody(pane, w)
	if m.Parsed.Kind != DiffHunks || bodyW <= 0 {
		return nil
	}
	var views []selection.LineView
	rowLines := m.rowLines(w)
	y := m.headerRowCount()
	for row := max(m.ScrollY, 0); row < m.paneRowCount(pane) && y < h; row++ {
		startCol := m.ScrollX
		if m.Wrap {
			startCol = 0
		}
		for n := rowLines(row); n > 0 && y < h; n-- {
			views = append(views, selection.LineView{Y: y, X: x, Row: row, StartCol: startCol, EndCol: startCol + bodyW})
			startCol += bodyW
			y++
		}
	}
	return views
}

// PaneAt implements selection.Surface.
func (m Model) PaneAt(x, y, w, h int) (int, bool) {
	pane := PaneUnified
	if m.showsSplit(w) {
		pane = PaneLeft
		if x > m.splitGeometry(w).leftW {
			pane = PaneRight
		}
	}
	return pane, y >= m.headerRowCount() && y < h && len(m.lineViews(pane, w, h)) > 0
}

// PointAt implements selection.Surface.
func (m Model) PointAt(pane, x, y, w, h int) selection.Point {
	return selection.PointIn(m.lineViews(pane, w, h), x, y, h)
}

// Spans implements selection.Surface.
func (m Model) Spans(s selection.Selection, w, h int) []selection.Span {
	return selection.SpansIn(m.lineViews(s.Pane, w, h), s, m.TabSize, func(row int) string { return m.rowText(s.Pane, row) })
}

// SelectedText implements selection.Surface. Separators and rows missing from
// the selected side contribute nothing.
func (m Model) SelectedText(s selection.Selection, w int) string {
	if m.showsSplit(w) != (s.Pane != PaneUnified) {
		return ""
	}
	first, last := s.Rows()
	var out []string
	for row := max(first, 0); row <= last && row < m.paneRowCount(s.Pane); row++ {
		if dl := m.line(s.Pane, row); dl != nil {
			start, end, _ := s.Columns(row)
			out = append(out, selection.Slice(dl.Text, m.TabSize, start, end))
		}
	}
	return strings.Join(out, "\n")
}
