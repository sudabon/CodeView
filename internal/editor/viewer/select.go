package viewer

import (
	"strings"

	"github.com/sudabon/codeview/internal/selection"
)

// lineViews lists the document lines drawn by ViewContent, top to bottom.
// Selection rows are indexes into Lines.
func (m Model) lineViews(w, h int) []selection.LineView {
	_, gutterW, bodyW := m.gutterAndBodyWidth(w)
	if m.Kind != KindText || bodyW <= 0 {
		return nil
	}
	y := 0
	if m.Truncated {
		y = 1
	}
	var views []selection.LineView
	add := func(row, startCol, endCol int) {
		views = append(views, selection.LineView{Y: y, X: gutterW, Row: row, StartCol: startCol, EndCol: endCol})
		y++
	}
	for row := max(m.ScrollY, 0); row < len(m.Lines) && y < h; row++ {
		if !m.Wrap {
			add(row, m.ScrollX, m.ScrollX+bodyW)
			continue
		}
		chunks := m.getWrapTable(bodyW).chunks[row]
		for i, ch := range chunks {
			if y >= h {
				break
			}
			endCol := ch.EndCol
			if i == len(chunks)-1 {
				endCol = ch.StartCol + bodyW // the rest of the line is blank
			}
			add(row, ch.StartCol, endCol)
		}
	}
	return views
}

// PaneAt implements selection.Surface. A file has a single pane.
func (m Model) PaneAt(_, y, w, h int) (int, bool) {
	views := m.lineViews(w, h)
	return 0, len(views) > 0 && y >= views[0].Y && y < h
}

// PointAt implements selection.Surface.
func (m Model) PointAt(_, x, y, w, h int) selection.Point {
	return selection.PointIn(m.lineViews(w, h), x, y, h)
}

// Spans implements selection.Surface.
func (m Model) Spans(s selection.Selection, w, h int) []selection.Span {
	return selection.SpansIn(m.lineViews(w, h), s, m.TabSize, func(row int) string { return m.Lines[row] })
}

// SelectedText implements selection.Surface.
func (m Model) SelectedText(s selection.Selection, _ int) string {
	if m.Kind != KindText {
		return ""
	}
	first, last := s.Rows()
	var out []string
	for row := max(first, 0); row <= last && row < len(m.Lines); row++ {
		start, end, _ := s.Columns(row)
		out = append(out, selection.Slice(m.Lines[row], m.TabSize, start, end))
	}
	return strings.Join(out, "\n")
}
