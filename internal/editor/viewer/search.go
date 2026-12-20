package viewer

import (
	"strings"
	"unicode"

	"github.com/rivo/uniseg"

	"github.com/sudabon/codeview/internal/textenc"
)

// SearchMatch locates a single literal search match in display-column coordinates
// on a sanitized, tab-expanded logical line.
type SearchMatch struct {
	Line     int // 0-based logical line index
	StartCol int // inclusive 0-based display column
	EndCol   int // exclusive 0-based display column
}

// isCaseSensitive implements smart-case: case-sensitive iff query contains an uppercase rune.
func isCaseSensitive(query string) bool {
	for _, r := range query {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// FindMatches scans all lines for literal occurrences of query using smart-case.
// Match column ranges are computed on sanitized, tab-expanded display text.
func FindMatches(lines []string, query string, tabSize int) []SearchMatch {
	if query == "" || len(lines) == 0 {
		return nil
	}
	if tabSize <= 0 {
		tabSize = 4
	}
	caseSens := isCaseSensitive(query)
	lowerQuery := ""
	if !caseSens {
		lowerQuery = strings.ToLower(query)
	}
	qGr := splitGraphemes(query)
	if len(qGr) == 0 {
		return nil
	}

	var matches []SearchMatch
	for lineIdx, raw := range lines {
		expanded := textenc.ExpandTabs(textenc.Sanitize(raw), tabSize)
		if expanded == "" {
			continue
		}
		if caseSens {
			if !strings.Contains(expanded, query) {
				continue
			}
		} else {
			if !strings.Contains(strings.ToLower(expanded), lowerQuery) {
				continue
			}
		}

		lGr := splitGraphemeCols(expanded)
		if len(lGr) < len(qGr) {
			continue
		}
		for i := 0; i <= len(lGr)-len(qGr); {
			matched := true
			for k := 0; k < len(qGr); k++ {
				if caseSens {
					if lGr[i+k].text != qGr[k] {
						matched = false
						break
					}
				} else {
					if !strings.EqualFold(lGr[i+k].text, qGr[k]) {
						matched = false
						break
					}
				}
			}
			if matched {
				startCol := lGr[i].col
				last := lGr[i+len(qGr)-1]
				endCol := last.col + last.width
				matches = append(matches, SearchMatch{
					Line:     lineIdx,
					StartCol: startCol,
					EndCol:   endCol,
				})
				i += len(qGr)
			} else {
				i++
			}
		}
	}
	return matches
}

type graphemeCol struct {
	text  string
	col   int
	width int
}

func splitGraphemes(s string) []string {
	var out []string
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		out = append(out, gr.Str())
	}
	return out
}

func splitGraphemeCols(s string) []graphemeCol {
	var out []graphemeCol
	col := 0
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		c := gr.Str()
		w := textenc.Width(c)
		out = append(out, graphemeCol{text: c, col: col, width: w})
		col += w
	}
	return out
}
