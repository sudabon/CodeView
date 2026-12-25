package viewer

import (
	"reflect"
	"testing"

	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/selection"
)

var _ selection.Surface = Model{}

func textModel(wrap bool, lines ...string) Model {
	m := New(4, true, wrap, i18n.New("ja"))
	m.Kind = KindText
	m.IndentGuides = true
	m.Lines = lines
	return m
}

func sel(r0, c0, r1, c1 int) selection.Selection {
	return selection.Selection{Anchor: selection.Point{Row: r0, Col: c0}, Head: selection.Point{Row: r1, Col: c1}}
}

func TestSelectUnwrapped(t *testing.T) {
	const w, h = 40, 10
	m := textModel(false, "\tfoo()", "日本語 text", "end") // line number column is 4 cells wide

	points := []struct {
		name string
		x, y int
		want selection.Point
	}{
		{"after a tab", 8, 0, selection.Point{Row: 0, Col: 4}},
		{"line number", 1, 2, selection.Point{Row: 2, Col: 0}},
		{"blank rows below the text", 10, 9, selection.Point{Row: 2, Col: selection.EndOfRow}},
		{"above and left of the area", -5, -3, selection.Point{Row: 0, Col: 0}},
		{"right of the area", 99, 1, selection.Point{Row: 1, Col: 35}},
	}
	for _, p := range points {
		if got := m.PointAt(0, p.x, p.y, w, h); got != p.want {
			t.Errorf("%s: PointAt(%d, %d) = %+v, want %+v", p.name, p.x, p.y, got, p.want)
		}
	}

	s := sel(0, 4, 1, 1)
	if got := m.SelectedText(s, w); got != "foo()\n日" {
		t.Errorf("SelectedText = %q", got)
	}
	if got, want := m.Spans(s, w, h), []selection.Span{{Y: 0, X0: 8, X1: 13}, {Y: 1, X0: 4, X1: 6}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Spans = %v, want %v", got, want)
	}
	if got := m.SelectedText(sel(0, 0, 0, 4), w); got != "\tf" {
		t.Errorf("tab and indent guide: SelectedText = %q, want %q", got, "\tf")
	}
}

func TestSelectScrolledSideways(t *testing.T) {
	const w, h = 40, 10
	m := textModel(false, "0123456789", "abc")
	m.ScrollX = 2
	if got, want := m.PointAt(0, 4, 0, w, h), (selection.Point{Row: 0, Col: 2}); got != want {
		t.Errorf("PointAt = %+v, want %+v", got, want)
	}
	s := sel(0, 4, 1, selection.EndOfRow)
	if got := m.SelectedText(s, w); got != "456789\nabc" {
		t.Errorf("SelectedText = %q, want the hidden start of the second line too", got)
	}
	if got, want := m.Spans(s, w, h), []selection.Span{{Y: 0, X0: 6, X1: 12}, {Y: 1, X0: 4, X1: 5}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Spans = %v, want %v", got, want)
	}
}

func TestSelectScrolledDownSkipsHiddenSpans(t *testing.T) {
	m := textModel(false, "a", "b", "c", "d", "e")
	m.ScrollY = 2
	s := sel(0, 0, 3, 0)
	if got := m.SelectedText(s, 40); got != "a\nb\nc\nd" {
		t.Errorf("SelectedText = %q", got)
	}
	if got, want := m.Spans(s, 40, 2), []selection.Span{{Y: 0, X0: 4, X1: 5}, {Y: 1, X0: 4, X1: 5}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Spans = %v, want %v", got, want)
	}
}

func TestSelectWrappedHasNoExtraNewline(t *testing.T) {
	const w, h = 8, 6 // 4 cells of text per row
	m := textModel(true, "abcdefghij", "z")
	if got, want := m.PointAt(0, 5, 1, w, h), (selection.Point{Row: 0, Col: 5}); got != want {
		t.Errorf("PointAt = %+v, want %+v", got, want)
	}
	if got, want := m.PointAt(0, 4, 3, w, h), (selection.Point{Row: 1, Col: 0}); got != want {
		t.Errorf("PointAt after wrapped line = %+v, want %+v", got, want)
	}
	s := sel(0, 2, 0, 8)
	if got := m.SelectedText(s, w); got != "cdefghi" {
		t.Errorf("SelectedText = %q", got)
	}
	if got, want := m.Spans(s, w, h), []selection.Span{{Y: 0, X0: 6, X1: 8}, {Y: 1, X0: 4, X1: 8}, {Y: 2, X0: 4, X1: 5}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Spans = %v, want %v", got, want)
	}
}

func TestSelectStartsOnlyOnText(t *testing.T) {
	const w, h = 40, 10
	m := textModel(false, "a", "b")
	if _, ok := m.PaneAt(6, 1, w, h); !ok {
		t.Error("a drag should be able to start on text")
	}
	m.Truncated = true
	if _, ok := m.PaneAt(6, 0, w, h); ok {
		t.Error("the truncation notice is not selectable")
	}
	if got, want := m.PointAt(0, 4, 1, w, h), (selection.Point{Row: 0, Col: 0}); got != want {
		t.Errorf("PointAt below the notice = %+v, want %+v", got, want)
	}
	for _, kind := range []FileKind{KindEmpty, KindBinary, KindImage, KindError} {
		m := textModel(false)
		m.Kind = kind
		if _, ok := m.PaneAt(6, 0, w, h); ok {
			t.Errorf("kind %v should not be selectable", kind)
		}
		if got := m.SelectedText(sel(0, 0, 3, 0), w); got != "" {
			t.Errorf("kind %v: SelectedText = %q", kind, got)
		}
		if got := m.Spans(sel(0, 0, 3, 0), w, h); len(got) != 0 {
			t.Errorf("kind %v: Spans = %v", kind, got)
		}
	}
	if _, ok := textModel(false).PaneAt(6, 0, w, h); ok {
		t.Error("an empty file has nothing to select")
	}
}
