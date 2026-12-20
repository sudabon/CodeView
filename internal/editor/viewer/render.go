package viewer

import (
	"image/color"
	"strings"

	"github.com/rivo/uniseg"

	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

type displayCluster struct {
	text   string
	width  int
	col    int
	fg     color.Color
	bold   bool
	italic bool
}

// buildDisplayClusters sanitizes and expands tabs across syntax-highlighted segments
// (or a raw line if segs is empty), optionally overlaying indent guides.
func buildDisplayClusters(rawLine string, segs []highlight.Segment, tabSize int, indentGuides bool, th theme.Theme) []displayCluster {
	if tabSize <= 0 {
		tabSize = 4
	}
	if len(segs) == 0 {
		segs = []highlight.Segment{{Text: rawLine}}
	}

	clusters := make([]displayCluster, 0, len(rawLine))
	col := 0
	for _, seg := range segs {
		san := textenc.Sanitize(seg.Text)
		gr := uniseg.NewGraphemes(san)
		for gr.Next() {
			c := gr.Str()
			if c == "\t" {
				spaces := tabSize - (col % tabSize)
				for k := 0; k < spaces; k++ {
					clusters = append(clusters, displayCluster{
						text:   " ",
						width:  1,
						col:    col,
						fg:     seg.Fg,
						bold:   seg.Bold,
						italic: seg.Italic,
					})
					col++
				}
				continue
			}
			w := textenc.Width(c)
			if w == 0 {
				if len(clusters) > 0 {
					clusters[len(clusters)-1].text += c
				}
				continue
			}
			clusters = append(clusters, displayCluster{
				text:   c,
				width:  w,
				col:    col,
				fg:     seg.Fg,
				bold:   seg.Bold,
				italic: seg.Italic,
			})
			col += w
		}
	}

	if indentGuides && len(clusters) > 0 {
		leading := 0
		for _, cl := range clusters {
			if cl.text == " " && cl.width == 1 {
				leading++
			} else {
				break
			}
		}
		// Only draw indent guides on lines that have non-whitespace content.
		if leading < len(clusters) {
			guideCols := (leading / tabSize) * tabSize
			for i := 0; i < guideCols; i += tabSize {
				clusters[i].text = "│"
				clusters[i].fg = th.IndentGuideFg
				clusters[i].bold = false
				clusters[i].italic = false
			}
		}
	}

	return clusters
}

type matchSpan struct {
	startCol  int
	endCol    int
	isCurrent bool
}

// renderDisplaySlice renders columns [startCol, startCol+viewW) from clusters
// (clamped to endColLimit if endColLimit >= 0), layering rowBg and search match
// backgrounds under syntax foreground colors.
func renderDisplaySlice(
	clusters []displayCluster,
	startCol int,
	endColLimit int,
	viewW int,
	rowBg color.Color,
	matches []matchSpan,
	th theme.Theme,
) string {
	if viewW <= 0 {
		return ""
	}
	if startCol < 0 {
		startCol = 0
	}

	bgForCol := func(col, width int) color.Color {
		if len(matches) > 0 {
			end := col + width
			for _, ms := range matches {
				if col < ms.endCol && end > ms.startCol {
					if ms.isCurrent && !theme.IsNoColor(th.SearchCurrentBg) {
						return th.SearchCurrentBg
					}
					if !theme.IsNoColor(th.SearchMatchBg) {
						return th.SearchMatchBg
					}
				}
			}
		}
		return rowBg
	}

	var out strings.Builder
	var runBuf strings.Builder
	var runFg, runBg color.Color
	var runBold, runItalic bool
	hasRun := false

	flush := func() {
		if !hasRun || runBuf.Len() == 0 {
			return
		}
		out.WriteString(th.RenderStyled(runBuf.String(), runFg, runBg, runBold, runItalic))
		runBuf.Reset()
		hasRun = false
	}

	emit := func(text string, fg, bg color.Color, bold, italic bool) {
		if text == "" {
			return
		}
		if theme.IsNoColor(fg) {
			fg = th.Fg
		}
		if hasRun && runBold == bold && runItalic == italic && colorsEqual(runFg, fg) && colorsEqual(runBg, bg) {
			runBuf.WriteString(text)
			return
		}
		flush()
		runFg = fg
		runBg = bg
		runBold = bold
		runItalic = italic
		runBuf.WriteString(text)
		hasRun = true
	}

	written := 0
	for _, cl := range clusters {
		if endColLimit >= 0 && cl.col >= endColLimit {
			break
		}
		nextCol := cl.col + cl.width
		if nextCol <= startCol {
			continue
		}
		if cl.col < startCol && nextCol > startCol {
			// Wide character straddles left boundary.
			pad := nextCol - startCol
			if pad > viewW-written {
				pad = viewW - written
			}
			emit(strings.Repeat(" ", pad), th.Fg, bgForCol(startCol, pad), false, false)
			written += pad
			if written >= viewW {
				break
			}
			continue
		}
		if written+cl.width > viewW {
			// Wide character straddles right boundary.
			pad := viewW - written
			if pad > 0 {
				emit(strings.Repeat(" ", pad), th.Fg, rowBg, false, false)
				written += pad
			}
			break
		}
		bg := bgForCol(cl.col, cl.width)
		emit(cl.text, cl.fg, bg, cl.bold, cl.italic)
		written += cl.width
		if written >= viewW {
			break
		}
	}

	if written < viewW {
		emit(strings.Repeat(" ", viewW-written), th.Fg, rowBg, false, false)
	}
	flush()
	return out.String()
}

func colorsEqual(a, b color.Color) bool {
	if theme.IsNoColor(a) && theme.IsNoColor(b) {
		return true
	}
	if theme.IsNoColor(a) || theme.IsNoColor(b) {
		return false
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}
