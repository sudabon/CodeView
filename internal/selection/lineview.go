package selection

// LineView describes one screen line of a surface: line Y shows display columns
// [StartCol, EndCol) of row Row, starting at cell X. EndCol may exceed the text.
type LineView struct {
	Y, X             int
	Row              int
	StartCol, EndCol int
}

// PointIn maps cell (x, y) of an area h cells high to the text shown by views,
// which must be ordered by Y. Positions outside the text are clamped to its
// nearest edge, and lines below the last row count as past its end.
func PointIn(views []LineView, x, y, h int) Point {
	if len(views) == 0 {
		return Point{}
	}
	y = min(y, h-1)
	last := views[len(views)-1]
	if y > last.Y {
		return Point{Row: last.Row, Col: EndOfRow}
	}
	v := views[0]
	for _, cand := range views {
		if cand.Y > y {
			break
		}
		v = cand
	}
	col := v.StartCol + x - v.X
	return Point{Row: v.Row, Col: max(min(col, v.EndCol-1), v.StartCol)}
}

// SpansIn returns the cells of views covered by s. text returns a row's source text.
func SpansIn(views []LineView, s Selection, tabSize int, text func(row int) string) []Span {
	var spans []Span
	for _, v := range views {
		start, end, ok := s.Columns(v.Row)
		if !ok {
			continue
		}
		from, to := Snap(text(v.Row), tabSize, start, end)
		from, to = max(from, v.StartCol), min(to, v.EndCol)
		if from < to {
			spans = append(spans, Span{Y: v.Y, X0: v.X + from - v.StartCol, X1: v.X + to - v.StartCol})
		}
	}
	return spans
}
