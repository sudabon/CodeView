package selection

import (
	"strings"

	"github.com/sudabon/codeview/internal/textenc"
)

// Panes of a List.
const (
	PaneFixed = iota // the line between the title and the list
	PaneRows         // the scrolling list
)

// listTop is the screen line of the first row: a title and a fixed line precede it.
const listTop = 2

// ListRow is a line whose selectable text sits between decorations.
type ListRow struct {
	Lead  string // drawn before Text: indentation, icons
	Text  string // "" when the line has nothing to select
	TailW int    // cells reserved at the right edge: badges, counters, buttons
}

// List is the Surface of a sidebar: a title line, a fixed line and Len rows
// starting at row Scroll. Rows without text are skipped when copying.
type List struct {
	Fixed  ListRow
	Len    int
	Scroll int
	Row    func(i, w int) ListRow // w is the width of the sidebar
}

func (l List) row(pane, i, w int) ListRow {
	if pane == PaneFixed {
		return l.Fixed
	}
	return l.Row(i, w)
}

func (l List) lineViews(pane, w, h int) []LineView {
	var views []LineView
	add := func(y, i int) {
		r := l.row(pane, i, w)
		x := textenc.Width(r.Lead)
		views = append(views, LineView{Y: y, X: x, Row: i, EndCol: max(w-x-r.TailW, 0)})
	}
	if pane == PaneFixed {
		if l.Fixed.Text != "" && h > 1 {
			add(1, 0)
		}
		return views
	}
	for y, i := listTop, max(l.Scroll, 0); y < h && i < l.Len; y, i = y+1, i+1 {
		add(y, i)
	}
	return views
}

// PaneAt implements Surface.
func (l List) PaneAt(_, y, w, h int) (int, bool) {
	pane := PaneRows
	if y < listTop {
		pane = PaneFixed
	}
	return pane, y > 0 && y < h && len(l.lineViews(pane, w, h)) > 0
}

// PointAt implements Surface. The right edge of a name that does not fit stands
// for its end, so that selecting all that is visible selects the whole name.
func (l List) PointAt(pane, x, y, w, h int) Point {
	views := l.lineViews(pane, w, h)
	p := PointIn(views, x, y, h)
	for _, v := range views {
		if v.Row == p.Row && p.Col >= v.EndCol-1 && textenc.Width(l.row(pane, p.Row, w).Text) > v.EndCol {
			p.Col = EndOfRow
		}
	}
	return p
}

// Spans implements Surface.
func (l List) Spans(s Selection, w, h int) []Span {
	return SpansIn(l.lineViews(s.Pane, w, h), s, 0, func(i int) string { return l.row(s.Pane, i, w).Text })
}

// SelectedText implements Surface.
func (l List) SelectedText(s Selection, w int) string {
	n := l.Len
	if s.Pane == PaneFixed {
		n = 1
	}
	first, last := s.Rows()
	var out []string
	for i := max(first, 0); i <= last && i < n; i++ {
		start, end, _ := s.Columns(i)
		if text := Slice(l.row(s.Pane, i, w).Text, 0, start, end); text != "" {
			out = append(out, text)
		}
	}
	return strings.Join(out, "\n")
}
