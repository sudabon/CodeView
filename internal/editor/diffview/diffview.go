package diffview

import (
	"fmt"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rivo/uniseg"

	"github.com/sudabon/codeview/internal/editor/viewer"
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

const hScrollStep = 4

// Model holds the per-tab state of a unified diff viewer.
type Model struct {
	Spec        git.DiffSpec
	AbsPath     string
	RelPath     string // repo-relative (or root-relative) slash path
	TabName     string // e.g. "model.go (Working Tree)" or "model.go (Index)"
	Parsed      ParsedDiff
	Rows        []DiffLine
	Language    string
	Err         error

	// Last observed status fields for auto-reload change detection (Design D6).
	LastXY        string
	LastHeadHash  string
	LastIndexHash string

	// Navigation & display state
	CursorRow int // 0-based index into Rows
	ScrollY   int // 0-based top index into Rows
	ScrollX   int // horizontal column offset (ignored when Wrap is true)
	TabSize   int
	Wrap      bool

	// Search state (reuses viewer.FindMatches semantics)
	SearchQuery   string
	SearchActive  bool
	SearchMatches []viewer.SearchMatch
	SearchCurrent int

	Gen       uint64
	StatusSeq uint64
	Cat       i18n.Catalog
}

// New constructs a new diffview.Model for spec.
func New(spec git.DiffSpec, absPath, relPath string, tabSize int, wrap bool, cat i18n.Catalog) Model {
	if tabSize <= 0 {
		tabSize = 4
	}
	return Model{
		Spec:          spec,
		AbsPath:       absPath,
		RelPath:       relPath,
		TabName:       FormatTabTitle(spec),
		TabSize:       tabSize,
		Wrap:          wrap,
		SearchCurrent: -1,
		Cat:           cat,
	}
}

// FormatTabTitle returns "<filename> (Working Tree)" or "<filename> (Index)" (SPEC §8.1 / editor-tabs spec).
func FormatTabTitle(spec git.DiffSpec) string {
	base := textenc.SanitizeSingleLine(textenc.NormalizeNFC(filepath.Base(spec.Path)))
	if spec.Cached {
		return base + " (Index)"
	}
	return base + " (Working Tree)"
}

// ApplyDiff parses raw git diff output, applies foreground-only syntax highlighting,
// and restores scroll position to the nearest hunk if this is a reload (Design D6 & D7).
func (m Model) ApplyDiff(raw []byte, err error, styleName string, isLight bool) Model {
	// Capture previous hunk position for scroll restoration.
	hadHunks := m.Parsed.Kind == DiffHunks && len(m.Parsed.Hunks) > 0
	prevHunkNewStart := -1
	prevOffsetInHunk := 0
	if hadHunks && m.ScrollY >= 0 && m.ScrollY < len(m.Rows) {
		r := m.Rows[m.ScrollY]
		hi := r.HunkIdx
		if hi < 0 {
			// If top row was an omitted separator, look at next row.
			if m.ScrollY+1 < len(m.Rows) {
				hi = m.Rows[m.ScrollY+1].HunkIdx
			}
		}
		if hi >= 0 && hi < len(m.Parsed.Hunks) {
			prevHunkNewStart = m.Parsed.Hunks[hi].NewStart
			// Compute offset within this hunk.
			for j := m.ScrollY - 1; j >= 0 && m.Rows[j].HunkIdx == hi; j-- {
				prevOffsetInHunk++
			}
		}
	}

	if err != nil {
		m.Err = err
		m.Parsed = ParsedDiff{Kind: DiffError, Err: err}
		m.Rows = nil
		m.CursorRow = 0
		m.ScrollY = 0
		return m
	}

	m.Err = nil
	pd := Parse(raw)
	m.Parsed = pd
	rows := FlattenRows(pd)
	if len(rows) > 0 {
		rows, m.Language = HighlightRows(m.Spec.Path, rows, styleName, isLight)
	} else {
		m.Language = highlight.DetectLanguage(m.Spec.Path, "")
	}
	m.Rows = rows

	if len(m.Rows) == 0 {
		m.CursorRow = 0
		m.ScrollY = 0
		return m
	}

	if hadHunks && prevHunkNewStart >= 0 && len(pd.Hunks) > 0 {
		// Restore scroll to the hunk whose NewStart is closest to prevHunkNewStart.
		bestHunk := 0
		bestDist := absInt(pd.Hunks[0].NewStart - prevHunkNewStart)
		for i := 1; i < len(pd.Hunks); i++ {
			d := absInt(pd.Hunks[i].NewStart - prevHunkNewStart)
			if d < bestDist {
				bestDist = d
				bestHunk = i
			}
		}
		hunkStartRow := 0
		for i, r := range m.Rows {
			if r.HunkIdx == bestHunk {
				hunkStartRow = i
				break
			}
		}
		target := min(hunkStartRow+prevOffsetInHunk, len(m.Rows)-1)
		m.ScrollY = target
		m.CursorRow = min(max(m.CursorRow, 0), len(m.Rows)-1)
		if m.CursorRow < m.ScrollY {
			m.CursorRow = m.ScrollY
		}
	} else {
		m.CursorRow = 0
		m.ScrollY = 0
		m.ScrollX = 0
	}

	if m.SearchActive && m.SearchQuery != "" {
		m.recomputeSearch(false)
	}
	return m
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// ExternalEditorLine returns the 1-based line number in the new version of the file
// corresponding to CursorRow. For deleted lines, returns the immediately following
// new-file line (SPEC diff-viewer).
func (m Model) ExternalEditorLine() int {
	if len(m.Rows) == 0 {
		return 1
	}
	idx := min(max(m.CursorRow, 0), len(m.Rows)-1)
	if m.Rows[idx].NewLine > 0 {
		return m.Rows[idx].NewLine
	}
	// Scan forward for the next line that exists in the new version.
	for i := idx + 1; i < len(m.Rows); i++ {
		if m.Rows[i].NewLine > 0 {
			return m.Rows[i].NewLine
		}
	}
	// Fallback: scan backward if deletion is at EOF.
	for i := idx - 1; i >= 0; i-- {
		if m.Rows[i].NewLine > 0 {
			return m.Rows[i].NewLine
		}
	}
	return 1
}

// CurrentNewLine returns the 1-based new line number at cursor (or ExternalEditorLine fallback).
func (m Model) CurrentNewLine() int {
	return m.ExternalEditorLine()
}

// BreadcrumbPath returns the normalized slash-separated path for breadcrumbs.
func (m Model) BreadcrumbPath() string {
	p := m.RelPath
	if p == "" {
		p = m.Spec.Path
	}
	return textenc.SanitizeSingleLine(textenc.NormalizeNFC(filepath.ToSlash(p)))
}

// LanguageName returns the detected syntax language or "Plain Text".
func (m Model) LanguageName() string {
	if m.Language == "" {
		return highlight.PlainTextLanguage
	}
	return m.Language
}

// SetSearch updates the search query across diff line text and jumps to the first match.
func (m Model) SetSearch(query string, viewportH int) Model {
	m.SearchQuery = query
	if query == "" {
		m.SearchActive = false
		m.SearchMatches = nil
		m.SearchCurrent = -1
		return m
	}
	m.SearchActive = true
	m.recomputeSearch(true)
	if m.SearchCurrent >= 0 && m.SearchCurrent < len(m.SearchMatches) {
		m.CursorRow = m.SearchMatches[m.SearchCurrent].Line
		m.ensureVisible(m.bodyRows(viewportH))
	}
	return m
}

func (m *Model) recomputeSearch(jumpToFirst bool) {
	if len(m.Rows) == 0 || m.SearchQuery == "" {
		m.SearchMatches = nil
		m.SearchCurrent = -1
		return
	}
	texts := make([]string, len(m.Rows))
	for i, r := range m.Rows {
		if r.Kind != LineOmitted {
			texts[i] = r.Text
		}
	}
	m.SearchMatches = viewer.FindMatches(texts, m.SearchQuery, m.TabSize)
	if len(m.SearchMatches) == 0 {
		m.SearchCurrent = -1
		return
	}
	if jumpToFirst {
		idx := 0
		for i, sm := range m.SearchMatches {
			if sm.Line >= m.CursorRow {
				idx = i
				break
			}
		}
		m.SearchCurrent = idx
		return
	}
	if m.SearchCurrent < 0 || m.SearchCurrent >= len(m.SearchMatches) {
		m.SearchCurrent = 0
	}
}

// ClearSearch clears active search highlights.
func (m Model) ClearSearch() Model {
	m.SearchQuery = ""
	m.SearchActive = false
	m.SearchMatches = nil
	m.SearchCurrent = -1
	return m
}

// NextMatch moves to the next search match.
func (m Model) NextMatch(viewportH int) Model {
	if !m.SearchActive || len(m.SearchMatches) == 0 {
		return m
	}
	m.SearchCurrent = (m.SearchCurrent + 1) % len(m.SearchMatches)
	m.CursorRow = m.SearchMatches[m.SearchCurrent].Line
	m.ensureVisible(m.bodyRows(viewportH))
	return m
}

// PrevMatch moves to the previous search match.
func (m Model) PrevMatch(viewportH int) Model {
	if !m.SearchActive || len(m.SearchMatches) == 0 {
		return m
	}
	m.SearchCurrent--
	if m.SearchCurrent < 0 {
		m.SearchCurrent = len(m.SearchMatches) - 1
	}
	m.CursorRow = m.SearchMatches[m.SearchCurrent].Line
	m.ensureVisible(m.bodyRows(viewportH))
	return m
}

// SearchStatus returns search status for the status bar.
func (m Model) SearchStatus() (active bool, current, total int) {
	if !m.SearchActive || m.SearchQuery == "" {
		return false, 0, 0
	}
	total = len(m.SearchMatches)
	if total == 0 || m.SearchCurrent < 0 {
		return true, 0, 0
	}
	return true, m.SearchCurrent + 1, total
}

// GotoNewLine jumps to the row whose NewLine matches target (or nearest NewLine >= target).
func (m Model) GotoNewLine(target int, viewportH int) Model {
	if len(m.Rows) == 0 || target <= 0 {
		return m
	}
	bestIdx := -1
	bestDist := 1<<30 - 1
	for i, r := range m.Rows {
		if r.NewLine <= 0 {
			continue
		}
		if r.NewLine == target {
			bestIdx = i
			break
		}
		d := absInt(r.NewLine - target)
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		m.CursorRow = bestIdx
		m.ensureVisible(m.bodyRows(viewportH))
	}
	return m
}

// ToggleWrap flips line wrapping.
func (m Model) ToggleWrap() Model {
	m.Wrap = !m.Wrap
	if m.Wrap {
		m.ScrollX = 0
	}
	return m
}

// HandleKey processes editor navigation keys on the diff viewer.
func (m Model) HandleKey(k string, viewportH int) Model {
	if len(m.Rows) == 0 {
		if k == "w" {
			return m.ToggleWrap()
		}
		return m
	}
	effH := m.bodyRows(viewportH)
	n := len(m.Rows)

	switch k {
	case "j", "down":
		if m.CursorRow < n-1 {
			m.CursorRow++
		}
		m.ensureVisible(effH)
	case "k", "up":
		if m.CursorRow > 0 {
			m.CursorRow--
		}
		m.ensureVisible(effH)
	case "ctrl+d":
		m.CursorRow = min(m.CursorRow+max(effH/2, 1), n-1)
		m.ensureVisible(effH)
	case "ctrl+u":
		m.CursorRow = max(m.CursorRow-max(effH/2, 1), 0)
		m.ensureVisible(effH)
	case "pgdown", "space", " ":
		m.CursorRow = min(m.CursorRow+max(effH, 1), n-1)
		m.ensureVisible(effH)
	case "pgup":
		m.CursorRow = max(m.CursorRow-max(effH, 1), 0)
		m.ensureVisible(effH)
	case "g", "home":
		m.CursorRow = 0
		m.ensureVisible(effH)
	case "G", "end":
		m.CursorRow = n - 1
		m.ensureVisible(effH)
	case "l", "right":
		if !m.Wrap {
			m.ScrollX += hScrollStep
		}
	case "h", "left":
		if !m.Wrap {
			m.ScrollX = max(m.ScrollX-hScrollStep, 0)
		}
	case "n":
		m = m.NextMatch(viewportH)
	case "N":
		m = m.PrevMatch(viewportH)
	case "w":
		m = m.ToggleWrap()
	}
	return m
}

// ScrollWheel scrolls vertically without changing focus.
func (m Model) ScrollWheel(delta, viewportH int) Model {
	if len(m.Rows) == 0 {
		return m
	}
	m.ScrollY += delta
	m.clampScroll(m.bodyRows(viewportH))
	return m
}

// ClickRow selects the diff row at localY inside the content area.
func (m Model) ClickRow(localY, viewportH int) Model {
	if len(m.Rows) == 0 {
		return m
	}
	headerRows := m.headerRowCount()
	rel := localY - headerRows
	if rel < 0 {
		return m
	}
	idx := m.ScrollY + rel
	if idx >= 0 && idx < len(m.Rows) {
		m.CursorRow = idx
		m.ensureVisible(m.bodyRows(viewportH))
	}
	return m
}

func (m Model) headerRowCount() int {
	n := 1 // diff title + stats header
	if m.Parsed.Truncated {
		n++
	}
	return n
}

func (m Model) bodyRows(viewportH int) int {
	h := viewportH - m.headerRowCount()
	if h < 1 {
		return 1
	}
	return h
}

func (m *Model) ensureVisible(effH int) {
	if effH <= 0 {
		return
	}
	if m.CursorRow < m.ScrollY {
		m.ScrollY = m.CursorRow
	}
	if m.CursorRow >= m.ScrollY+effH {
		m.ScrollY = m.CursorRow - effH + 1
	}
	m.clampScroll(effH)
}

func (m *Model) clampScroll(effH int) {
	maxScroll := len(m.Rows) - effH
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.ScrollY > maxScroll {
		m.ScrollY = maxScroll
	}
	if m.ScrollY < 0 {
		m.ScrollY = 0
	}
}

// ViewContent renders the unified diff viewer into width x height cells.
func (m Model) ViewContent(width, height int, th theme.Theme) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := make([]string, height)
	blank := th.Render(strings.Repeat(" ", width), th.Fg, th.EditorBg, false)
	for i := range lines {
		lines[i] = blank
	}

	// Row 0: Header line with tab name and +added -deleted counts.
	lines[0] = m.renderHeader(width, th)
	if height == 1 {
		return strings.Join(lines, "\n")
	}

	switch m.Parsed.Kind {
	case DiffEmpty:
		return strings.Join(lines, "\n")
	case DiffNoChanges:
		lines[1] = m.renderNotice(m.Cat.T(i18n.KeyDiffNoChanges), th.MutedFg, width, th)
		return strings.Join(lines, "\n")
	case DiffBinary:
		lines[1] = m.renderNotice(m.Cat.T(i18n.KeyDiffBinary), th.MutedFg, width, th)
		return strings.Join(lines, "\n")
	case DiffRenameOnly:
		oldN := m.Parsed.OldName
		if oldN == "" {
			oldN = m.Spec.OldPath
		}
		newN := m.Parsed.NewName
		if newN == "" {
			newN = m.Spec.Path
		}
		msg := m.Cat.Tf(i18n.KeyDiffRenameOnly, textenc.SanitizeSingleLine(oldN), textenc.SanitizeSingleLine(newN))
		lines[1] = m.renderNotice(msg, th.MutedFg, width, th)
		return strings.Join(lines, "\n")
	case DiffError:
		errStr := ""
		if m.Err != nil {
			errStr = textenc.SanitizeSingleLine(m.Err.Error())
		}
		lines[1] = m.renderNotice(errStr, th.ErrorFg, width, th)
		return strings.Join(lines, "\n")
	}

	rowY := 1
	if m.Parsed.Truncated && rowY < height {
		lines[rowY] = m.renderNotice(m.Cat.T(i18n.KeyDiffTruncated), th.WarningFg, width, th)
		rowY++
	}

	// Compute old/new line number column widths.
	maxOld, maxNew := 1, 1
	for _, r := range m.Rows {
		if r.OldLine > maxOld {
			maxOld = r.OldLine
		}
		if r.NewLine > maxNew {
			maxNew = r.NewLine
		}
	}
	oldDigits := max(len(strconv.Itoa(maxOld)), 3)
	newDigits := max(len(strconv.Itoa(maxNew)), 3)
	// Gutter layout: " " + oldDigits + " " + newDigits + " " + sign(1) + " "
	gutterW := 1 + oldDigits + 1 + newDigits + 1 + 1 + 1
	bodyW := max(width-gutterW, 0)

	// Index search matches by row for fast lookup.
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

	for i := m.ScrollY; i < len(m.Rows) && rowY < height; i++ {
		r := m.Rows[i]
		isCur := i == m.CursorRow

		if r.Kind == LineOmitted {
			sepText := " " + m.Cat.Tf(i18n.KeyDiffHunkOmitted, r.OmittedCount)
			bg := th.DiffHunkBg
			if isCur && !theme.IsNoColor(th.CursorLineBg) {
				bg = th.CursorLineBg
			}
			lines[rowY] = th.Render(textenc.FitWidth(sepText, width), th.DiffHunkFg, bg, false)
			rowY++
			continue
		}

		rowBg := th.EditorBg
		sign := " "
		signFg := th.LineNumberFg
		switch r.Kind {
		case LineAdded:
			rowBg = th.DiffAddBg
			sign = "+"
			signFg = th.DiffAddFg
		case LineDeleted:
			rowBg = th.DiffDeleteBg
			sign = "-"
			signFg = th.DiffDeleteFg
		case LineContext:
			if isCur {
				rowBg = th.CursorLineBg
			}
		}

		numFg := th.LineNumberFg
		if isCur {
			numFg = th.LineNumberActiveFg
		}

		oldStr := strings.Repeat(" ", oldDigits)
		if r.OldLine > 0 {
			oldStr = fmt.Sprintf("%*d", oldDigits, r.OldLine)
		}
		newStr := strings.Repeat(" ", newDigits)
		if r.NewLine > 0 {
			newStr = fmt.Sprintf("%*d", newDigits, r.NewLine)
		}

		gutter := th.Render(" "+oldStr+" "+newStr+" ", numFg, rowBg, isCur) +
			th.Render(sign+" ", signFg, rowBg, r.Kind != LineContext)

		clusters := buildDiffClusters(r.Text, r.Segments, m.TabSize)
		rowMatches := matchesByRow[i]

		if m.Wrap && bodyW > 0 {
			// Render wrapped visual rows for this diff line.
			totalCols := 0
			if len(clusters) > 0 {
				last := clusters[len(clusters)-1]
				totalCols = last.col + last.width
			}
			if totalCols <= bodyW {
				lines[rowY] = gutter + renderDiffSlice(clusters, 0, -1, bodyW, rowBg, rowMatches, th)
				rowY++
			} else {
				contGutter := th.Render(strings.Repeat(" ", gutterW), numFg, rowBg, false)
				for startCol := 0; startCol < totalCols && rowY < height; startCol += bodyW {
					g := gutter
					if startCol > 0 {
						g = contGutter
					}
					lines[rowY] = g + renderDiffSlice(clusters, startCol, startCol+bodyW, bodyW, rowBg, rowMatches, th)
					rowY++
				}
			}
			continue
		}

		lines[rowY] = gutter + renderDiffSlice(clusters, m.ScrollX, -1, bodyW, rowBg, rowMatches, th)
		rowY++
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderHeader(width int, th theme.Theme) string {
	title := " " + textenc.SanitizeSingleLine(m.TabName)
	addStr := fmt.Sprintf("+%d", m.Parsed.AddedCount)
	delStr := fmt.Sprintf("-%d", m.Parsed.DeletedCount)
	statsPlain := "  " + addStr + " " + delStr + " "
	statsW := textenc.Width(statsPlain)

	if statsW >= width {
		return th.Render(textenc.FitWidth(title, width), th.Fg, th.DiffHunkBg, true)
	}
	left := textenc.FitWidth(title, width-statsW)
	return th.Render(left+"  ", th.Fg, th.DiffHunkBg, true) +
		th.Render(addStr, th.DiffAddFg, th.DiffHunkBg, true) +
		th.Render(" ", th.Fg, th.DiffHunkBg, false) +
		th.Render(delStr+" ", th.DiffDeleteFg, th.DiffHunkBg, true)
}

func (m Model) renderNotice(msg string, fg color.Color, width int, th theme.Theme) string {
	return th.Render(textenc.FitWidth("  "+textenc.SanitizeSingleLine(msg), width), fg, th.EditorBg, false)
}

type diffCluster struct {
	text   string
	width  int
	col    int
	fg     color.Color
	bold   bool
	italic bool
}

type matchSpan struct {
	startCol  int
	endCol    int
	isCurrent bool
}

func buildDiffClusters(rawLine string, segs []highlight.Segment, tabSize int) []diffCluster {
	if tabSize <= 0 {
		tabSize = 4
	}
	if len(segs) == 0 {
		segs = []highlight.Segment{{Text: rawLine}}
	}
	clusters := make([]diffCluster, 0, len(rawLine))
	col := 0
	for _, seg := range segs {
		san := textenc.Sanitize(seg.Text)
		gr := uniseg.NewGraphemes(san)
		for gr.Next() {
			c := gr.Str()
			if c == "\t" {
				spaces := tabSize - (col % tabSize)
				for k := 0; k < spaces; k++ {
					clusters = append(clusters, diffCluster{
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
			clusters = append(clusters, diffCluster{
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
	return clusters
}

func renderDiffSlice(
	clusters []diffCluster,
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
			pad := min(nextCol-startCol, viewW-written)
			emit(strings.Repeat(" ", pad), th.Fg, bgForCol(startCol, pad), false, false)
			written += pad
			if written >= viewW {
				break
			}
			continue
		}
		if written+cl.width > viewW {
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
