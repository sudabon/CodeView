package textenc

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
	"golang.org/x/text/unicode/norm"
)

// Width returns the terminal display width of s using grapheme-aware width calculation.
func Width(s string) int {
	return ansi.StringWidth(s)
}

// NormalizeNFC normalizes s into Unicode NFC form for display and comparison.
func NormalizeNFC(s string) string {
	return norm.NFC.String(s)
}

// Sanitize replaces C0/C1 control characters (except \t and \n) and DEL with
// visible representations so untrusted file content cannot inject terminal
// escape sequences.
func Sanitize(s string) string {
	return sanitize(s, false)
}

// SanitizeSingleLine replaces all C0/C1 control characters (including \t, \n, \r)
// and DEL with visible representations for single-line UI display such as filenames.
func SanitizeSingleLine(s string) string {
	return sanitize(s, true)
}

func sanitize(s string, singleLine bool) string {
	// Fast path: check if any control rune exists.
	hasCtrl := false
	for _, r := range s {
		if isControlToEscape(r, singleLine) {
			hasCtrl = true
			break
		}
	}
	if !hasCtrl {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !isControlToEscape(r, singleLine) {
			b.WriteRune(r)
			continue
		}
		switch {
		case r == 0x1B:
			b.WriteRune('␛')
		case r < 0x20:
			b.WriteByte('^')
			b.WriteByte(byte(r + 0x40))
		case r == 0x7F:
			b.WriteString("^?")
		default:
			// C1 control characters (0x80..0x9F)
			fmt.Fprintf(&b, "\\u%04X", r)
		}
	}
	return b.String()
}

func isControlToEscape(r rune, singleLine bool) bool {
	if r == 0x7F || (r >= 0x80 && r <= 0x9F) {
		return true
	}
	if r < 0x20 {
		if !singleLine && (r == '\t' || r == '\n') {
			return false
		}
		return true
	}
	return false
}

// Truncate truncates s to at most maxWidth display columns without splitting
// grapheme clusters or wide characters. If truncation stops with 1 remaining
// column because the next grapheme is wide, a single space is appended so the
// boundary does not shift.
func Truncate(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if Width(s) <= maxWidth {
		return s
	}
	var b strings.Builder
	cur := 0
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		cluster := gr.Str()
		w := Width(cluster)
		if cur+w > maxWidth {
			if cur < maxWidth {
				b.WriteString(strings.Repeat(" ", maxWidth-cur))
			}
			break
		}
		b.WriteString(cluster)
		cur += w
	}
	return b.String()
}

// FitWidth returns a string of exact display width w, truncating (without
// splitting wide characters) or right-padding with spaces as needed.
func FitWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	t := Truncate(s, width)
	tw := Width(t)
	if tw < width {
		return t + strings.Repeat(" ", width-tw)
	}
	return t
}

// SliceColumns extracts a horizontal viewport of display columns [offset, offset+width)
// from a single line without splitting wide characters. If a wide character straddles
// the left or right boundary, the partial cell is replaced with a space.
func SliceColumns(s string, offset, width int) string {
	if width <= 0 {
		return ""
	}
	if offset < 0 {
		offset = 0
	}
	var b strings.Builder
	col := 0
	written := 0
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		cluster := gr.Str()
		w := Width(cluster)
		if w == 0 {
			if col >= offset && written > 0 {
				b.WriteString(cluster)
			}
			continue
		}
		nextCol := col + w
		if nextCol <= offset {
			col = nextCol
			continue
		}
		if col < offset && nextCol > offset {
			// Wide character straddles the left edge.
			pad := nextCol - offset
			if pad > width-written {
				pad = width - written
			}
			b.WriteString(strings.Repeat(" ", pad))
			written += pad
			col = nextCol
			if written >= width {
				break
			}
			continue
		}
		if written+w > width {
			// Wide character straddles the right edge.
			if written < width {
				b.WriteString(strings.Repeat(" ", width-written))
				written = width
			}
			break
		}
		b.WriteString(cluster)
		written += w
		col = nextCol
		if written >= width {
			break
		}
	}
	return b.String()
}

// ExpandTabs expands tab characters in a single line into spaces aligned to tabSize columns.
func ExpandTabs(line string, tabSize int) string {
	if tabSize <= 0 {
		tabSize = 4
	}
	if !strings.ContainsRune(line, '\t') {
		return line
	}
	var b strings.Builder
	col := 0
	gr := uniseg.NewGraphemes(line)
	for gr.Next() {
		cluster := gr.Str()
		if cluster == "\t" {
			spaces := tabSize - (col % tabSize)
			b.WriteString(strings.Repeat(" ", spaces))
			col += spaces
			continue
		}
		b.WriteString(cluster)
		col += Width(cluster)
	}
	return b.String()
}
