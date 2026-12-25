package selection

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/theme"
)

func TestColumnsIncludesBothEndsInEitherDirection(t *testing.T) {
	type want struct {
		start, end int
		ok         bool
	}
	multi := []want{{0, 0, false}, {3, EndOfRow, true}, {0, EndOfRow, true}, {0, 3, true}, {0, 0, false}}
	cases := []struct {
		name string
		sel  Selection
		rows []want
	}{
		{"forward", Selection{Anchor: Point{1, 3}, Head: Point{3, 2}}, multi},
		{"backward", Selection{Anchor: Point{3, 2}, Head: Point{1, 3}}, multi},
		{"single row backward", Selection{Anchor: Point{0, 5}, Head: Point{0, 2}}, []want{{2, 6, true}, {0, 0, false}}},
		{"to end of row", Selection{Anchor: Point{0, 2}, Head: Point{0, EndOfRow}}, []want{{2, EndOfRow, true}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for row, w := range tc.rows {
				start, end, ok := tc.sel.Columns(row)
				if start != w.start || end != w.end || ok != w.ok {
					t.Errorf("Columns(%d) = %d, %d, %v; want %d, %d, %v", row, start, end, ok, w.start, w.end, w.ok)
				}
			}
		})
	}
	if first, last := cases[1].sel.Rows(); first != 1 || last != 3 {
		t.Errorf("Rows() = %d, %d; want 1, 3", first, last)
	}
}

func TestSliceAndSnap(t *testing.T) {
	cases := []struct {
		name             string
		raw              string
		start, end       int
		text             string
		snapFrom, snapTo int
	}{
		{"tab kept", "\tfoo()", 0, 5, "\tf", 0, 5},
		{"inside tab", "\tfoo()", 2, 3, "\t", 0, 4},
		{"tab stop after text", "ab\tc", 3, 5, "\tc", 2, 5},
		{"right half of wide char", "日本語 text", 1, 2, "日", 0, 2},
		{"across wide chars", "日本語 text", 1, 3, "日本", 0, 4},
		{"combining mark", "e\u0301x", 0, 1, "e\u0301", 0, 1},
		{"control char copied raw", "a\x1bb", 1, 2, "\x1b", 1, 2},
		{"to end of row", "abc", 1, EndOfRow, "bc", 1, 3},
		{"past the text", "abc", 5, 9, "", 3, 3},
		{"empty row", "", 0, EndOfRow, "", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Slice(tc.raw, 4, tc.start, tc.end); got != tc.text {
				t.Errorf("Slice = %q, want %q", got, tc.text)
			}
			if from, to := Snap(tc.raw, 4, tc.start, tc.end); from != tc.snapFrom || to != tc.snapTo {
				t.Errorf("Snap = %d, %d; want %d, %d", from, to, tc.snapFrom, tc.snapTo)
			}
		})
	}
}

func TestPaintKeepsTextWidthAndForeground(t *testing.T) {
	red, black, green := lipgloss.Color("#ff0000"), lipgloss.Color("#111111"), lipgloss.Color("#00ff00")
	line := theme.RenderStyled("ab日本", red, black, false, false) + theme.RenderStyled("cd", green, nil, true, false)
	const sgr = "\x1b[7m"

	got := Paint(line, 1, 7, sgr)
	if ansi.Strip(got) != "ab日本cd" {
		t.Fatalf("text changed: %q", ansi.Strip(got))
	}
	// Every visible run inside [1, 7) carries sgr after its own colors; nothing outside does.
	if !strings.HasPrefix(got, "\x1b[38;2;255;0;0;48;2;17;17;17ma\x1b[") {
		t.Errorf("text before the span should keep its own style only: %q", got)
	}
	for _, run := range []string{"\x1b[38;2;255;0;0;48;2;17;17;17m" + sgr + "b日本", "\x1b[1;38;2;0;255;0m" + sgr + "c"} {
		if !strings.Contains(got, run) {
			t.Errorf("painted line %q lacks run %q", got, run)
		}
	}
	if !strings.Contains(got, "\x1b[1;38;2;0;255;0md") {
		t.Errorf("text after the span should keep its own style only: %q", got)
	}
	if Paint(line, 3, 3, sgr) != line {
		t.Error("an empty span must leave the line untouched")
	}
	if plain := Paint("abcd", 1, 3, sgr); plain != "a"+sgr+"bc\x1b[md" {
		t.Errorf("unstyled line = %q", plain)
	}
}
