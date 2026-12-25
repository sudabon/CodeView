// Package selection models text selected with the mouse: which characters of a
// document are covered, what source text they stand for, and how to paint them.
package selection

import (
	"regexp"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"github.com/sudabon/codeview/internal/textenc"
)

// EndOfRow is a Point.Col that lies past the end of any row.
const EndOfRow = 1 << 30

const defaultTabSize = 4

// Point is a cell of a document: Row indexes a selectable row and Col is a
// display column counted from the start of that row's text.
type Point struct {
	Row, Col int
}

// Selection covers every character from Anchor (where the drag started) to Head
// (where the pointer is), including the cells at both ends.
type Selection struct {
	Pane         int // sub-area of the Surface; fixed for the whole drag
	Anchor, Head Point
}

func (s Selection) ordered() (from, to Point) {
	a, h := s.Anchor, s.Head
	if h.Row < a.Row || (h.Row == a.Row && h.Col < a.Col) {
		return h, a
	}
	return a, h
}

// Rows returns the first and last selected rows.
func (s Selection) Rows() (first, last int) {
	from, to := s.ordered()
	return from.Row, to.Row
}

// Columns returns the selected display columns [start, end) of row. Rows before
// the last one are selected through EndOfRow. ok is false outside the selection.
func (s Selection) Columns(row int) (start, end int, ok bool) {
	from, to := s.ordered()
	if row < from.Row || row > to.Row {
		return 0, 0, false
	}
	end = EndOfRow
	if row == from.Row {
		start = from.Col
	}
	if row == to.Row && to.Col < EndOfRow {
		end = to.Col + 1
	}
	return start, end, true
}

// Span is a run of screen cells [X0, X1) on line Y of a surface.
type Span struct {
	Y, X0, X1 int
}

// Surface is an area of the screen whose text can be selected. Coordinates are
// relative to the area's top-left corner and w x h is its size in cells.
type Surface interface {
	// PaneAt reports which pane (x, y) belongs to, and whether a drag may start there.
	PaneAt(x, y, w, h int) (pane int, ok bool)
	// PointAt maps a cell to the text of pane, clamping positions outside it.
	PointAt(pane, x, y, w, h int) Point
	// Spans returns the visible cells covered by s.
	Spans(s Selection, w, h int) []Span
	// SelectedText returns the source text covered by s, or "" when the pane is not on display.
	SelectedText(s Selection, w int) string
}

// covered locates the characters of raw that overlap display columns [start, end).
// Columns are counted the way the viewers draw them: control characters in their
// visible form, tabs up to the next tab stop, zero-width characters with the
// character before them. b0 == b1 when nothing overlaps.
func covered(raw string, tabSize, start, end int) (b0, b1, c0, c1 int) {
	if tabSize <= 0 {
		tabSize = defaultTabSize
	}
	col, found := 0, false
	gr := uniseg.NewGraphemes(raw)
	for gr.Next() {
		from, to := gr.Positions()
		var w int
		if g := gr.Str(); g == "\t" {
			w = tabSize - col%tabSize
		} else {
			w = textenc.Width(textenc.Sanitize(g))
		}
		if w == 0 {
			if found && c1 == col {
				b1 = to
			}
			continue
		}
		if col >= end {
			break
		}
		if col+w > start {
			if !found {
				b0, c0, found = from, col, true
			}
			b1, c1 = to, col+w
		}
		col += w
	}
	if !found {
		at := min(max(start, 0), col)
		return 0, 0, at, at
	}
	return b0, b1, c0, c1
}

// Slice returns the source text of raw that overlaps display columns [start, end).
func Slice(raw string, tabSize, start, end int) string {
	if start <= 0 && end >= EndOfRow {
		return raw // the common case in long selections
	}
	b0, b1, _, _ := covered(raw, tabSize, start, end)
	return raw[b0:b1]
}

// Snap widens display columns [start, end) to whole characters and limits them to
// the width of raw. It returns two equal columns when no character is covered.
func Snap(raw string, tabSize, start, end int) (int, int) {
	_, _, c0, c1 := covered(raw, tabSize, start, end)
	return c0, c1
}

var sgrSequence = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// Paint applies the SGR sequence sgr on top of cells [x0, x1) of a rendered line,
// leaving its text, width and other styling as they are.
func Paint(line string, x0, x1 int, sgr string) string {
	if x1 <= x0 {
		return line
	}
	w := ansi.StringWidth(line)
	mid := sgrSequence.ReplaceAllStringFunc(ansi.Cut(line, x0, x1), func(seq string) string {
		return seq + sgr
	})
	return ansi.Cut(line, 0, x0) + sgr + mid + "\x1b[m" + ansi.Cut(line, x1, w)
}
