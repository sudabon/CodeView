package diffview

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

const (
	LayoutAuto    = "auto"
	LayoutUnified = "unified"
	LayoutSplit   = "split"

	DefaultSplitMinWidth = 140
)

// SplitRow pairs an old-version line (Left) and a new-version line (Right)
// for side-by-side rendering (SPEC §8.4, Design D9).
// A nil Left or Right side is rendered as diagonal filler ('╱').
type SplitRow struct {
	IsOmitted    bool
	OmittedCount int
	HunkIdx      int
	Left         *DiffLine
	Right        *DiffLine
}

// BuildSplitRows converts flattened unified rows into side-by-side SplitRows,
// pairing contiguous deleted and added lines 1-to-1 within each hunk and inserting
// nil filler slots on the shorter side (Design D9).
func BuildSplitRows(rows []DiffLine, fullFile bool) []SplitRow {
	if len(rows) == 0 {
		return nil
	}
	var out []SplitRow
	for i := 0; i < len(rows); {
		r := rows[i]
		if r.Kind == LineOmitted {
			if !fullFile {
				out = append(out, SplitRow{
					IsOmitted:    true,
					OmittedCount: r.OmittedCount,
					HunkIdx:      -1,
				})
			}
			i++
			continue
		}
		if r.Kind == LineContext {
			lineCopy := r
			out = append(out, SplitRow{
				HunkIdx: r.HunkIdx,
				Left:    &lineCopy,
				Right:   &lineCopy,
			})
			i++
			continue
		}

		// Collect contiguous changed block (deleted + added) within the same hunk.
		hunkIdx := r.HunkIdx
		var dels []*DiffLine
		var adds []*DiffLine
		for i < len(rows) && rows[i].HunkIdx == hunkIdx && (rows[i].Kind == LineDeleted || rows[i].Kind == LineAdded) {
			lc := rows[i]
			if lc.Kind == LineDeleted {
				dels = append(dels, &lc)
			} else {
				adds = append(adds, &lc)
			}
			i++
		}

		n := max(len(dels), len(adds))
		for k := 0; k < n; k++ {
			var left, right *DiffLine
			if k < len(dels) {
				left = dels[k]
			}
			if k < len(adds) {
				right = adds[k]
			}
			out = append(out, SplitRow{
				HunkIdx: hunkIdx,
				Left:    left,
				Right:   right,
			})
		}
	}
	return out
}

// splitGeometry holds the column widths of the side-by-side layout. One divider
// cell separates the two sides.
type splitGeometry struct {
	leftW, rightW             int
	oldDigits, newDigits      int
	leftGutterW, rightGutterW int
	leftBodyW, rightBodyW     int
}

func (m Model) splitGeometry(width int) splitGeometry {
	var g splitGeometry
	g.leftW = (width - 1) / 2
	g.rightW = width - 1 - g.leftW

	maxOld, maxNew := 1, 1
	for _, sr := range m.SplitRows {
		if sr.Left != nil && sr.Left.OldLine > maxOld {
			maxOld = sr.Left.OldLine
		}
		if sr.Right != nil && sr.Right.NewLine > maxNew {
			maxNew = sr.Right.NewLine
		}
	}
	g.oldDigits = max(len(strconv.Itoa(maxOld)), 3)
	g.newDigits = max(len(strconv.Itoa(maxNew)), 3)
	// Side gutter: " " + digits + " " + sign(1) + " "
	g.leftGutterW = 1 + g.oldDigits + 1 + 1 + 1
	g.rightGutterW = 1 + g.newDigits + 1 + 1 + 1
	g.leftBodyW = max(g.leftW-g.leftGutterW, 0)
	g.rightBodyW = max(g.rightW-g.rightGutterW, 0)
	return g
}

func (m Model) renderSplitContent(lines []string, startRowY, width, height int, th theme.Theme) string {
	if !m.showsSplit(width) {
		// Too narrow for split even if forced; fall back cleanly to unified.
		return m.renderUnifiedBody(lines, startRowY, width, height, th)
	}
	g := m.splitGeometry(width)

	divider := th.Render("│", th.BorderFg, th.EditorBg, false)

	// Index search matches by split row if active.
	var matchesByRow map[int][]matchSpan
	if m.SearchActive && len(m.SearchMatches) > 0 {
		matchesByRow = make(map[int][]matchSpan)
		for i, sm := range m.SearchMatches {
			matchesByRow[sm.Line] = append(matchesByRow[sm.Line], matchSpan{
				startCol:  sm.StartCol,
				endCol:    sm.EndCol,
				isCurrent: i == m.SearchCurrent,
			})
		}
	}

	rowY := startRowY
	for i := m.ScrollY; i < len(m.SplitRows) && rowY < height; i++ {
		sr := m.SplitRows[i]
		isCur := i == m.CursorRow

		if sr.IsOmitted {
			sepText := " " + m.Cat.Tf(m.omittedKey(), sr.OmittedCount)
			bg := th.DiffHunkBg
			if isCur && !theme.IsNoColor(th.CursorLineBg) {
				bg = th.CursorLineBg
			}
			lines[rowY] = th.Render(textenc.FitWidth(sepText, width), th.DiffHunkFg, bg, false)
			rowY++
			continue
		}

		rowMatches := matchesByRow[i]
		leftVisual := renderSplitSide(sr.Left, true, g.oldDigits, g.leftGutterW, g.leftBodyW, g.leftW, isCur, m.Wrap, m.ScrollX, m.TabSize, rowMatches, th)
		rightVisual := renderSplitSide(sr.Right, false, g.newDigits, g.rightGutterW, g.rightBodyW, g.rightW, isCur, m.Wrap, m.ScrollX, m.TabSize, rowMatches, th)

		visCount := max(len(leftVisual), len(rightVisual))
		if visCount < 1 {
			visCount = 1
		}
		for v := 0; v < visCount && rowY < height; v++ {
			var lStr, rStr string
			if v < len(leftVisual) {
				lStr = leftVisual[v]
			} else {
				lStr = renderSplitPadLine(sr.Left, g.leftGutterW, g.leftBodyW, g.leftW, isCur, th)
			}
			if v < len(rightVisual) {
				rStr = rightVisual[v]
			} else {
				rStr = renderSplitPadLine(sr.Right, g.rightGutterW, g.rightBodyW, g.rightW, isCur, th)
			}
			lines[rowY] = lStr + divider + rStr
			rowY++
		}
	}

	return strings.Join(lines, "\n")
}

func renderSplitPadLine(dl *DiffLine, gutterW, bodyW, paneW int, isCur bool, th theme.Theme) string {
	if dl == nil {
		return renderSplitFiller(gutterW, bodyW, paneW, th)
	}
	bg := splitLineBg(dl.Kind, isCur, th)
	return th.Render(strings.Repeat(" ", paneW), th.Fg, bg, false)
}

func renderSplitFiller(gutterW, bodyW, paneW int, th theme.Theme) string {
	if bodyW <= 0 {
		return th.Render(strings.Repeat(" ", paneW), th.MutedFg, th.EditorBg, false)
	}
	gutter := th.Render(strings.Repeat(" ", gutterW), th.LineNumberFg, th.EditorBg, false)
	fill := th.Render(strings.Repeat("╱", bodyW), th.MutedFg, th.EditorBg, false)
	return gutter + fill
}

func splitLineBg(kind LineKind, isCur bool, th theme.Theme) color.Color {
	switch kind {
	case LineAdded:
		return th.DiffAddBg
	case LineDeleted:
		return th.DiffDeleteBg
	default:
		if isCur {
			return th.CursorLineBg
		}
		return th.EditorBg
	}
}

func renderSplitSide(
	dl *DiffLine,
	isLeft bool,
	digits, gutterW, bodyW, paneW int,
	isCur, wrap bool,
	scrollX, tabSize int,
	matches []matchSpan,
	th theme.Theme,
) []string {
	if dl == nil {
		return []string{renderSplitFiller(gutterW, bodyW, paneW, th)}
	}

	rowBg := splitLineBg(dl.Kind, isCur, th)
	sign := " "
	signFg := th.LineNumberFg
	lineNum := 0
	if isLeft {
		lineNum = dl.OldLine
		if dl.Kind == LineDeleted {
			sign = "-"
			signFg = th.DiffDeleteFg
		}
	} else {
		lineNum = dl.NewLine
		if dl.Kind == LineAdded {
			sign = "+"
			signFg = th.DiffAddFg
		}
	}

	numFg := th.LineNumberFg
	if isCur {
		numFg = th.LineNumberActiveFg
	}
	numStr := strings.Repeat(" ", digits)
	if lineNum > 0 {
		numStr = fmt.Sprintf("%*d", digits, lineNum)
	}
	gutter := th.Render(" "+numStr+" ", numFg, rowBg, isCur) +
		th.Render(sign+" ", signFg, rowBg, dl.Kind != LineContext)

	clusters := buildDiffClusters(dl.Text, dl.Segments, tabSize)

	if wrap && bodyW > 0 {
		totalCols := 0
		if len(clusters) > 0 {
			last := clusters[len(clusters)-1]
			totalCols = last.col + last.width
		}
		if totalCols <= bodyW {
			return []string{gutter + renderDiffSlice(clusters, 0, -1, bodyW, rowBg, matches, th)}
		}
		contGutter := th.Render(strings.Repeat(" ", gutterW), numFg, rowBg, false)
		var out []string
		for startCol := 0; startCol < totalCols; startCol += bodyW {
			g := gutter
			if startCol > 0 {
				g = contGutter
			}
			out = append(out, g+renderDiffSlice(clusters, startCol, startCol+bodyW, bodyW, rowBg, matches, th))
		}
		return out
	}

	return []string{gutter + renderDiffSlice(clusters, scrollX, -1, bodyW, rowBg, matches, th)}
}
