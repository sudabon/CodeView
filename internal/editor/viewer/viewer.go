package viewer

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	_ "golang.org/x/image/webp"

	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

const (
	binaryProbeBytes  = 8 * 1024
	truncatedReadSize = 1 * 1024 * 1024
	hScrollStep       = 4
)

// FileKind classifies what the file viewer is displaying.
type FileKind int

const (
	KindEmpty FileKind = iota
	KindText
	KindBinary
	KindImage
	KindError
)

// FileLoadedMsg carries the result of an asynchronous file load.
type FileLoadedMsg struct {
	Path        string
	RelPath     string
	Gen         uint64
	Kind        FileKind
	Lines       []string
	LineEnding  string // "LF" or "CRLF"
	Encoding    string // "UTF-8", "UTF-8 with BOM", "UTF-16 LE", "UTF-16 BE", "Shift JIS", "EUC-JP", "Latin-1 ?"
	TabSize     int    // resolved effective tab width (0 = keep current)
	Size        int64
	ModTime     time.Time
	Truncated   bool
	ImageWidth  int
	ImageHeight int
	Err         error
}

// LoadFileCmd asynchronously reads and classifies absPath.
func LoadFileCmd(absPath, relPath string, maxFileSizeMB int, gen uint64) tea.Cmd {
	return LoadFileWithTabSizeCmd(absPath, relPath, maxFileSizeMB, gen, nil)
}

// LoadFileWithTabSizeCmd asynchronously reads, decodes, and resolves optional
// per-file tab width (e.g. from .editorconfig) for absPath.
func LoadFileWithTabSizeCmd(absPath, relPath string, maxFileSizeMB int, gen uint64, resolveTabSize func(string) int) tea.Cmd {
	return func() tea.Msg {
		msg := LoadFile(absPath, relPath, maxFileSizeMB, gen)
		if resolveTabSize != nil && msg.Kind == KindText {
			if ts := resolveTabSize(absPath); ts > 0 {
				msg.TabSize = ts
			}
		}
		return msg
	}
}

// LoadFile synchronously reads and classifies absPath (invoked by LoadFileCmd).
func LoadFile(absPath, relPath string, maxFileSizeMB int, gen uint64) FileLoadedMsg {
	msg := FileLoadedMsg{
		Path:     absPath,
		RelPath:  relPath,
		Gen:      gen,
		Encoding: "UTF-8",
	}
	info, err := os.Stat(absPath)
	if err != nil {
		msg.Kind = KindError
		msg.Err = err
		return msg
	}
	msg.Size = info.Size()
	msg.ModTime = info.ModTime()

	if isImageExt(absPath) {
		f, err := os.Open(absPath)
		if err != nil {
			msg.Kind = KindError
			msg.Err = err
			return msg
		}
		cfg, _, decErr := image.DecodeConfig(f)
		_ = f.Close()
		if decErr == nil {
			msg.Kind = KindImage
			msg.ImageWidth = cfg.Width
			msg.ImageHeight = cfg.Height
			return msg
		}
		// Fall through if file has an image extension but invalid header.
	}

	f, err := os.Open(absPath)
	if err != nil {
		msg.Kind = KindError
		msg.Err = err
		return msg
	}
	defer f.Close()

	if maxFileSizeMB <= 0 {
		maxFileSizeMB = 10
	}
	maxBytes := int64(maxFileSizeMB) * 1024 * 1024

	var data []byte
	if msg.Size > maxBytes {
		msg.Truncated = true
		data, err = io.ReadAll(io.LimitReader(f, truncatedReadSize))
	} else {
		data, err = io.ReadAll(f)
	}
	if err != nil {
		msg.Kind = KindError
		msg.Err = err
		return msg
	}

	probeLen := min(len(data), binaryProbeBytes)
	if !textenc.HasUTF16BOM(data) && bytes.IndexByte(data[:probeLen], 0) >= 0 {
		msg.Kind = KindBinary
		return msg
	}

	decoded, encName := textenc.Decode(data, msg.Truncated)
	msg.Kind = KindText
	msg.Encoding = encName
	if strings.Contains(decoded, "\r\n") {
		msg.LineEnding = "CRLF"
	} else {
		msg.LineEnding = "LF"
	}

	msg.Lines = splitLines(decoded)
	return msg
}

func isImageExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func splitLines(content string) []string {
	if content == "" {
		return nil
	}
	content = strings.TrimSuffix(content, "\n")
	raw := strings.Split(content, "\n")
	for i, line := range raw {
		raw[i] = strings.TrimSuffix(line, "\r")
	}
	return raw
}

// FormatSize formats a byte count into a human-readable string.
func FormatSize(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// Model holds the state of a file viewer document (owned per tab).
type Model struct {
	Path        string
	RelPath     string
	Kind        FileKind
	Lines       []string
	LineEnding  string
	Encoding    string
	Size        int64
	ModTime     time.Time
	Truncated   bool
	ImageWidth  int
	ImageHeight int
	Err         error

	// Syntax highlighting state
	Language     string
	HighlightKey highlight.Key
	Highlighted  [][]highlight.Segment

	// Merge conflict state (SPEC §7.4, Design D8)
	IsConflict bool
	Conflicts  ConflictAnalysis

	// Navigation & display state (preserved per tab)
	CursorLine int // 0-based logical line
	ScrollY    int // 0-based top logical line
	ScrollX    int // 0-based display column offset (ignored when Wrap is true)

	// In-file search state (preserved per tab)
	SearchQuery   string
	SearchActive  bool
	SearchMatches []SearchMatch
	SearchCurrent int // 0-based index into SearchMatches, -1 if none

	TabSize      int
	LineNumbers  bool
	Wrap         bool
	IndentGuides bool
	Cat          i18n.Catalog

	Gen      uint64
	docSeq   uint64
	wrapCache *wrapTable
}

// New creates an empty file viewer Model.
func New(tabSize int, lineNumbers, wrap bool, cat i18n.Catalog) Model {
	if tabSize <= 0 {
		tabSize = 4
	}
	return Model{
		Kind:          KindEmpty,
		TabSize:       tabSize,
		LineNumbers:   lineNumbers,
		Wrap:          wrap,
		IndentGuides:  true,
		Cat:           cat,
		SearchCurrent: -1,
	}
}

// NextGen increments and returns the generation counter for a new load request.
func (m *Model) NextGen() uint64 {
	m.Gen++
	return m.Gen
}

// ApplyLoaded applies msg if its generation matches m.Gen. Returns true if applied.
func (m Model) ApplyLoaded(msg FileLoadedMsg) (Model, bool) {
	if msg.Gen != m.Gen {
		return m, false
	}
	sameFile := m.Path == msg.Path && m.Kind == KindText && msg.Kind == KindText
	m.Path = msg.Path
	m.RelPath = msg.RelPath
	m.Kind = msg.Kind
	m.Lines = msg.Lines
	m.LineEnding = msg.LineEnding
	m.Encoding = msg.Encoding
	if msg.TabSize > 0 {
		m.TabSize = msg.TabSize
	}
	m.Size = msg.Size
	m.ModTime = msg.ModTime
	m.Truncated = msg.Truncated
	m.ImageWidth = msg.ImageWidth
	m.ImageHeight = msg.ImageHeight
	m.Err = msg.Err
	m.docSeq++
	m.wrapCache = nil

	// Clear stale syntax highlight; caller will check cache / trigger async highlight.
	m.Highlighted = nil
	m.HighlightKey = highlight.Key{}
	m.Language = highlight.PlainTextLanguage
	if m.IsConflict && m.Kind == KindText {
		m.Conflicts = DetectConflicts(m.Lines)
	} else {
		m.Conflicts = ConflictAnalysis{}
	}

	if !sameFile {
		m.CursorLine = 0
		m.ScrollY = 0
		m.ScrollX = 0
		m.SearchQuery = ""
		m.SearchActive = false
		m.SearchMatches = nil
		m.SearchCurrent = -1
	} else {
		m.clampCursor()
		if m.SearchActive && m.SearchQuery != "" {
			m.recomputeSearchMatches(false)
		}
	}
	return m, true
}

// SetHighlightKey records the expected key for an in-flight highlight request.
func (m *Model) SetHighlightKey(key highlight.Key) {
	m.HighlightKey = key
}

// ApplyHighlight applies an asynchronous highlight result if its key matches
// the currently loaded document. Scroll and cursor positions are preserved.
func (m Model) ApplyHighlight(msg highlight.DoneMsg) (Model, bool) {
	if m.Kind != KindText || msg.Key != m.HighlightKey {
		return m, false
	}
	m.Language = msg.Language
	if m.Language == "" {
		m.Language = highlight.PlainTextLanguage
	}
	m.Highlighted = msg.Lines
	return m, true
}

// SetHighlight immediately applies a cached highlight result.
func (m *Model) SetHighlight(key highlight.Key, res highlight.Result) {
	m.HighlightKey = key
	m.Language = res.Language
	if m.Language == "" {
		m.Language = highlight.PlainTextLanguage
	}
	m.Highlighted = res.Lines
}

// SetConflict updates whether this document is in a git merge conflict state
// and recomputes conflict regions when true (SPEC §7.4).
func (m *Model) SetConflict(isConflict bool) {
	m.IsConflict = isConflict
	if isConflict && m.Kind == KindText {
		m.Conflicts = DetectConflicts(m.Lines)
	} else {
		m.Conflicts = ConflictAnalysis{}
	}
}

// NextConflict jumps to the start line ("<<<<<<<") of the next conflict block (SPEC §7.4).
func (m Model) NextConflict(viewportW, viewportH int) Model {
	if !m.IsConflict || len(m.Conflicts.Blocks) == 0 {
		return m
	}
	for _, b := range m.Conflicts.Blocks {
		if b.StartLine > m.CursorLine {
			m.CursorLine = b.StartLine
			m.ensureVisibleIn(viewportW, viewportH)
			return m
		}
	}
	return m
}

// PrevConflict jumps to the start line ("<<<<<<<") of the previous conflict block (SPEC §7.4).
func (m Model) PrevConflict(viewportW, viewportH int) Model {
	if !m.IsConflict || len(m.Conflicts.Blocks) == 0 {
		return m
	}
	for i := len(m.Conflicts.Blocks) - 1; i >= 0; i-- {
		if m.Conflicts.Blocks[i].StartLine < m.CursorLine {
			m.CursorLine = m.Conflicts.Blocks[i].StartLine
			m.ensureVisibleIn(viewportW, viewportH)
			return m
		}
	}
	return m
}

// LanguageName returns the detected syntax language or "Plain Text".
func (m Model) LanguageName() string {
	if m.Language == "" {
		return highlight.PlainTextLanguage
	}
	return m.Language
}

// HasDocument reports whether any file is currently loaded in the viewer.
func (m Model) HasDocument() bool {
	return m.Kind != KindEmpty && m.Path != ""
}

// TabTitle returns the filename for tab rendering.
func (m Model) TabTitle() string {
	if !m.HasDocument() {
		return ""
	}
	base := filepath.Base(m.Path)
	return textenc.SanitizeSingleLine(textenc.NormalizeNFC(base))
}

// BreadcrumbPath returns the root-relative slash-separated display path.
func (m Model) BreadcrumbPath() string {
	if !m.HasDocument() {
		return ""
	}
	p := m.RelPath
	if p == "" {
		p = filepath.Base(m.Path)
	}
	return textenc.SanitizeSingleLine(textenc.NormalizeNFC(filepath.ToSlash(p)))
}

// SetSearch updates the search query, recomputes all matches, and moves the cursor
// to the first match (if any) without moving the cursor when there are no matches.
func (m Model) SetSearch(query string, viewportW, viewportH int) Model {
	m.SearchQuery = query
	if query == "" {
		m.SearchActive = false
		m.SearchMatches = nil
		m.SearchCurrent = -1
		return m
	}
	m.SearchActive = true
	m.recomputeSearchMatches(true)
	if m.SearchCurrent >= 0 && m.SearchCurrent < len(m.SearchMatches) {
		m.CursorLine = m.SearchMatches[m.SearchCurrent].Line
		m.ensureVisibleIn(viewportW, viewportH)
	}
	return m
}

func (m *Model) recomputeSearchMatches(jumpToFirst bool) {
	if m.Kind != KindText || m.SearchQuery == "" {
		m.SearchMatches = nil
		m.SearchCurrent = -1
		return
	}
	m.SearchMatches = FindMatches(m.Lines, m.SearchQuery, m.TabSize)
	if len(m.SearchMatches) == 0 {
		m.SearchCurrent = -1
		return
	}
	if jumpToFirst {
		// Pick the first match at or after CursorLine, wrapping to 0 if none.
		idx := 0
		for i, sm := range m.SearchMatches {
			if sm.Line >= m.CursorLine {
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

// ClearSearch removes the active search query and match highlights.
func (m Model) ClearSearch() Model {
	m.SearchQuery = ""
	m.SearchActive = false
	m.SearchMatches = nil
	m.SearchCurrent = -1
	return m
}

// NextMatch moves to the next search match (wrapping around).
func (m Model) NextMatch(viewportW, viewportH int) Model {
	if !m.SearchActive || len(m.SearchMatches) == 0 {
		return m
	}
	m.SearchCurrent = (m.SearchCurrent + 1) % len(m.SearchMatches)
	m.CursorLine = m.SearchMatches[m.SearchCurrent].Line
	m.ensureVisibleIn(viewportW, viewportH)
	return m
}

// PrevMatch moves to the previous search match (wrapping around).
func (m Model) PrevMatch(viewportW, viewportH int) Model {
	if !m.SearchActive || len(m.SearchMatches) == 0 {
		return m
	}
	m.SearchCurrent--
	if m.SearchCurrent < 0 {
		m.SearchCurrent = len(m.SearchMatches) - 1
	}
	m.CursorLine = m.SearchMatches[m.SearchCurrent].Line
	m.ensureVisibleIn(viewportW, viewportH)
	return m
}

// SearchStatus returns whether search is active along with 1-based current match
// number (0 if no matches) and total match count.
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

// GotoLine moves the cursor to a 1-based line number (clamped to [1, len(Lines)]).
func (m Model) GotoLine(line1Based int, viewportW, viewportH int) Model {
	if m.Kind != KindText || len(m.Lines) == 0 {
		return m
	}
	if line1Based < 1 {
		line1Based = 1
	}
	if line1Based > len(m.Lines) {
		line1Based = len(m.Lines)
	}
	m.CursorLine = line1Based - 1
	m.ensureVisibleIn(viewportW, viewportH)
	return m
}

// ToggleWrap flips soft line wrapping for this viewer tab.
func (m Model) ToggleWrap(viewportW, viewportH int) Model {
	m.Wrap = !m.Wrap
	if m.Wrap {
		m.ScrollX = 0
	}
	m.wrapCache = nil
	m.ensureVisibleIn(viewportW, viewportH)
	return m
}

// HandleKey processes keyboard navigation when the editor area is focused.
func (m Model) HandleKey(key string, viewportH int) Model {
	return m.HandleKeyWithWidth(key, 0, viewportH)
}

// HandleKeyWithWidth processes keyboard navigation with awareness of viewport width (for wrap).
func (m Model) HandleKeyWithWidth(key string, viewportW, viewportH int) Model {
	if m.Kind != KindText || len(m.Lines) == 0 {
		return m
	}
	effH := m.bodyRows(viewportH)
	n := len(m.Lines)

	switch key {
	case "j", "down":
		if m.CursorLine < n-1 {
			m.CursorLine++
		}
		m.ensureVisibleIn(viewportW, viewportH)

	case "k", "up":
		if m.CursorLine > 0 {
			m.CursorLine--
		}
		m.ensureVisibleIn(viewportW, viewportH)

	case "ctrl+d":
		step := max(effH/2, 1)
		m.CursorLine = min(m.CursorLine+step, n-1)
		m.ensureVisibleIn(viewportW, viewportH)

	case "ctrl+u":
		step := max(effH/2, 1)
		m.CursorLine = max(m.CursorLine-step, 0)
		m.ensureVisibleIn(viewportW, viewportH)

	case "pgdown", "space", " ":
		step := max(effH, 1)
		m.CursorLine = min(m.CursorLine+step, n-1)
		m.ensureVisibleIn(viewportW, viewportH)

	case "pgup":
		step := max(effH, 1)
		m.CursorLine = max(m.CursorLine-step, 0)
		m.ensureVisibleIn(viewportW, viewportH)

	case "g", "home":
		m.CursorLine = 0
		m.ensureVisibleIn(viewportW, viewportH)

	case "G", "end":
		m.CursorLine = n - 1
		m.ensureVisibleIn(viewportW, viewportH)

	case "l", "right":
		if !m.Wrap {
			m.ScrollX += hScrollStep
		}

	case "h", "left":
		if !m.Wrap {
			m.ScrollX -= hScrollStep
			if m.ScrollX < 0 {
				m.ScrollX = 0
			}
		}

	case "n":
		m = m.NextMatch(viewportW, viewportH)

	case "N":
		m = m.PrevMatch(viewportW, viewportH)

	case "w":
		m = m.ToggleWrap(viewportW, viewportH)

	case "]":
		if m.IsConflict {
			m = m.NextConflict(viewportW, viewportH)
		}

	case "[":
		if m.IsConflict {
			m = m.PrevConflict(viewportW, viewportH)
		}
	}

	return m
}

// ScrollWheel scrolls vertically by delta lines without changing focus.
func (m Model) ScrollWheel(delta, viewportH int) Model {
	if m.Kind != KindText || len(m.Lines) == 0 {
		return m
	}
	effH := m.bodyRows(viewportH)
	m.ScrollY += delta
	m.clampScroll(effH)
	return m
}

// ClickRow selects the line at localY inside the content area.
func (m Model) ClickRow(localY, viewportH int) Model {
	return m.ClickRowWithWidth(localY, 0, viewportH)
}

// ClickRowWithWidth selects the logical line rendered at localY, accounting for wrap.
func (m Model) ClickRowWithWidth(localY, viewportW, viewportH int) Model {
	if m.Kind != KindText || len(m.Lines) == 0 {
		return m
	}
	offset := 0
	if m.Truncated {
		offset = 1
	}
	relRow := localY - offset
	if relRow < 0 {
		return m
	}

	if m.Wrap && viewportW > 0 {
		_, _, bodyW := m.gutterAndBodyWidth(viewportW)
		wt := m.getWrapTable(bodyW)
		screenRow := 0
		for lineIdx := m.ScrollY; lineIdx < len(m.Lines); lineIdx++ {
			rowSpan := len(wt.chunks[lineIdx])
			if relRow >= screenRow && relRow < screenRow+rowSpan {
				m.CursorLine = lineIdx
				m.ensureVisibleIn(viewportW, viewportH)
				return m
			}
			screenRow += rowSpan
			if screenRow >= m.bodyRows(viewportH) {
				break
			}
		}
		return m
	}

	lineIdx := m.ScrollY + relRow
	if lineIdx >= 0 && lineIdx < len(m.Lines) {
		m.CursorLine = lineIdx
		m.ensureVisibleIn(viewportW, viewportH)
	}
	return m
}

func (m Model) bodyRows(viewportH int) int {
	h := viewportH
	if m.Truncated {
		h--
	}
	if h < 1 {
		return 1
	}
	return h
}

func (m Model) gutterAndBodyWidth(width int) (digits, gutterW, bodyW int) {
	digits = 1
	if len(m.Lines) > 0 {
		digits = len(strconv.Itoa(len(m.Lines)))
	}
	if m.LineNumbers {
		gutterW = digits + 3
	}
	bodyW = width - gutterW
	if bodyW < 0 {
		bodyW = 0
	}
	return digits, gutterW, bodyW
}

func (m *Model) getWrapTable(bodyW int) *wrapTable {
	if m.wrapCache.validFor(bodyW, m.TabSize, m.docSeq, len(m.Lines)) {
		return m.wrapCache
	}
	m.wrapCache = buildWrapTable(m.Lines, bodyW, m.TabSize, m.docSeq)
	return m.wrapCache
}

func (m *Model) clampCursor() {
	if len(m.Lines) == 0 {
		m.CursorLine = 0
		m.ScrollY = 0
		return
	}
	if m.CursorLine >= len(m.Lines) {
		m.CursorLine = len(m.Lines) - 1
	}
	if m.CursorLine < 0 {
		m.CursorLine = 0
	}
	if m.ScrollY >= len(m.Lines) {
		m.ScrollY = len(m.Lines) - 1
	}
	if m.ScrollY < 0 {
		m.ScrollY = 0
	}
}

func (m *Model) ensureVisibleIn(viewportW, viewportH int) {
	effH := m.bodyRows(viewportH)
	if effH <= 0 {
		return
	}
	if m.Wrap && viewportW > 0 && len(m.Lines) > 0 {
		_, _, bodyW := m.gutterAndBodyWidth(viewportW)
		wt := m.getWrapTable(bodyW)
		if m.CursorLine < m.ScrollY {
			m.ScrollY = m.CursorLine
		}
		// Advance ScrollY until CursorLine's visual rows fit inside effH (or ScrollY == CursorLine).
		for m.ScrollY < m.CursorLine {
			visNeeded := (wt.lineStartVisual[m.CursorLine] + len(wt.chunks[m.CursorLine])) - wt.lineStartVisual[m.ScrollY]
			if visNeeded <= effH {
				break
			}
			m.ScrollY++
		}
		if m.ScrollY < 0 {
			m.ScrollY = 0
		}
		if m.ScrollY >= len(m.Lines) {
			m.ScrollY = len(m.Lines) - 1
		}
		return
	}
	m.ensureVisible(effH)
}

func (m *Model) ensureVisible(effH int) {
	if effH <= 0 {
		return
	}
	if m.CursorLine < m.ScrollY {
		m.ScrollY = m.CursorLine
	}
	if m.CursorLine >= m.ScrollY+effH {
		m.ScrollY = m.CursorLine - effH + 1
	}
	m.clampScroll(effH)
}

func (m *Model) clampScroll(effH int) {
	maxScroll := len(m.Lines) - effH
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

// ViewTabBar renders a fallback 1-line tab bar for a single document.
func (m Model) ViewTabBar(width int, th theme.Theme) string {
	if width <= 0 {
		return ""
	}
	title := m.TabTitle()
	if title == "" {
		return th.Render(strings.Repeat(" ", width), th.MutedFg, th.TabBarBg, false)
	}
	tabLabel := " " + title + " "
	tabW := textenc.Width(tabLabel)
	if tabW >= width {
		return th.Render(textenc.FitWidth(tabLabel, width), th.Fg, th.TabActiveBg, false)
	}
	rest := strings.Repeat(" ", width-tabW)
	return th.Render(tabLabel, th.Fg, th.TabActiveBg, false) +
		th.Render(rest, th.MutedFg, th.TabBarBg, false)
}

// ViewBreadcrumbs renders a fallback 1-line breadcrumb path row.
func (m Model) ViewBreadcrumbs(width int, th theme.Theme) string {
	return RenderBreadcrumbs(m.BreadcrumbPath(), m.Path, width, false, th)
}

// RenderBreadcrumbs formats and renders the 1-line breadcrumb row:
// "internal › app › model.go", eliding leading segments on narrow widths while
// preserving the filename, and optionally wrapping the filename in an OSC 8
// file:// hyperlink when osc8Supported is true.
func RenderBreadcrumbs(relSlashPath, absPath string, width int, osc8Supported bool, th theme.Theme) string {
	if width <= 0 {
		return ""
	}
	if relSlashPath == "" {
		return th.Render(strings.Repeat(" ", width), th.MutedFg, th.EditorBg, false)
	}

	parts := strings.Split(relSlashPath, "/")
	const sep = " › "
	sepW := textenc.Width(sep) // 3

	// Available width after leading 1-column space.
	avail := width - 1
	if avail <= 0 {
		return th.Render(strings.Repeat(" ", width), th.MutedFg, th.EditorBg, false)
	}

	// Build from right to left so filename is always preserved.
	fileName := parts[len(parts)-1]
	fileW := textenc.Width(fileName)

	// If even the filename exceeds avail, truncate the filename cleanly.
	if fileW >= avail {
		truncName := textenc.Truncate(fileName, avail)
		padR := width - 1 - textenc.Width(truncName)
		if padR < 0 {
			padR = 0
		}
		renderedName := renderBreadcrumbFile(truncName, absPath, osc8Supported, th)
		return th.Render(" ", th.MutedFg, th.EditorBg, false) +
			renderedName +
			th.Render(strings.Repeat(" ", padR), th.MutedFg, th.EditorBg, false)
	}

	// Check if full path fits.
	fullPrefix := ""
	if len(parts) > 1 {
		fullPrefix = strings.Join(parts[:len(parts)-1], sep) + sep
	}
	var prefix string
	if textenc.Width(fullPrefix)+fileW <= avail {
		prefix = fullPrefix
	} else {
		// Elide leading segments: "… › <trailing dirs> › <filename>"
		ellipsis := "…" + sep
		ellW := textenc.Width(ellipsis)
		// Keep as many trailing parent directories as fit with ellipsis.
		kept := []string{}
		usedW := ellW + fileW
		for i := len(parts) - 2; i >= 0; i-- {
			pw := textenc.Width(parts[i]) + sepW
			if usedW+pw <= avail {
				kept = append([]string{parts[i]}, kept...)
				usedW += pw
			} else {
				break
			}
		}
		if len(kept) > 0 {
			prefix = ellipsis + strings.Join(kept, sep) + sep
		} else if ellW+fileW <= avail {
			prefix = ellipsis
		} else {
			prefix = ""
		}
	}

	used := 1 + textenc.Width(prefix) + fileW
	padR := width - used
	if padR < 0 {
		padR = 0
	}

	renderedName := renderBreadcrumbFile(fileName, absPath, osc8Supported, th)
	return th.Render(" "+prefix, th.MutedFg, th.EditorBg, false) +
		renderedName +
		th.Render(strings.Repeat(" ", padR), th.MutedFg, th.EditorBg, false)
}

func renderBreadcrumbFile(displayName, absPath string, osc8Supported bool, th theme.Theme) string {
	styled := th.Render(displayName, th.MutedFg, th.EditorBg, false)
	if !osc8Supported || absPath == "" {
		return styled
	}
	url := fileURL(absPath)
	// OSC 8 ; params ; URI ST text OSC 8 ; ; ST (using BEL/ST: ESC ] 8 ; ; url ESC \ ... ESC ] 8 ; ; ESC \)
	return "\x1b]8;;" + url + "\x1b\\" + styled + "\x1b]8;;\x1b\\"
}

func fileURL(absPath string) string {
	slash := filepath.ToSlash(absPath)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	var b strings.Builder
	b.WriteString("file://")
	for i := 0; i < len(slash); i++ {
		c := slash[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '/' || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// ViewContent renders the document body (or special notice) into width x height cells.
func (m Model) ViewContent(width, height int, th theme.Theme) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := make([]string, height)
	blank := th.Render(strings.Repeat(" ", width), th.Fg, th.EditorBg, false)
	for i := range lines {
		lines[i] = blank
	}

	switch m.Kind {
	case KindEmpty:
		lines[0] = th.Render(textenc.FitWidth(" "+m.Cat.T(i18n.KeyViewerEmpty), width), th.MutedFg, th.EditorBg, false)
		return strings.Join(lines, "\n")

	case KindBinary:
		msg := m.Cat.Tf(i18n.KeyViewerBinary, FormatSize(m.Size))
		lines[0] = th.Render(textenc.FitWidth(" "+msg, width), th.MutedFg, th.EditorBg, false)
		return strings.Join(lines, "\n")

	case KindImage:
		msg := m.Cat.Tf(i18n.KeyViewerImage, m.ImageWidth, m.ImageHeight, FormatSize(m.Size))
		lines[0] = th.Render(textenc.FitWidth(" "+msg, width), th.MutedFg, th.EditorBg, false)
		return strings.Join(lines, "\n")

	case KindError:
		errStr := ""
		if m.Err != nil {
			errStr = textenc.SanitizeSingleLine(m.Err.Error())
		}
		msg := m.Cat.Tf(i18n.KeyViewerLoadError, errStr)
		lines[0] = th.Render(textenc.FitWidth(" "+msg, width), th.ErrorFg, th.EditorBg, false)
		return strings.Join(lines, "\n")
	}

	// KindText
	rowOffset := 0
	if m.Truncated {
		banner := textenc.FitWidth(" "+m.Cat.T(i18n.KeyViewerTruncated), width)
		lines[0] = th.Render(banner, th.WarningFg, th.EditorBg, true)
		rowOffset = 1
	}

	digits, gutterW, bodyW := m.gutterAndBodyWidth(width)

	// Index visible search matches by logical line for O(1) lookup.
	var matchesByLine map[int][]matchSpan
	if m.SearchActive && len(m.SearchMatches) > 0 {
		matchesByLine = make(map[int][]matchSpan)
		for idx, sm := range m.SearchMatches {
			matchesByLine[sm.Line] = append(matchesByLine[sm.Line], matchSpan{
				startCol:  sm.StartCol,
				endCol:    sm.EndCol,
				isCurrent: idx == m.SearchCurrent,
			})
		}
	}

	renderGutter := func(lineIdx int, showNum bool, isCursor bool, rowBg color.Color) string {
		if !m.LineNumbers {
			return ""
		}
		numFg := th.LineNumberFg
		if isCursor {
			numFg = th.LineNumberActiveFg
		}
		var rawGutter string
		if showNum {
			rawGutter = fmt.Sprintf(" %*d  ", digits, lineIdx+1)
		} else {
			rawGutter = strings.Repeat(" ", gutterW)
		}
		return th.Render(textenc.FitWidth(rawGutter, min(gutterW, width)), numFg, rowBg, false)
	}

	rowBgForLine := func(lineIdx int, isCursor bool) color.Color {
		if m.IsConflict && lineIdx >= 0 && lineIdx < len(m.Conflicts.LineKinds) {
			switch m.Conflicts.LineKinds[lineIdx] {
			case ConflictMarker:
				return th.MergeMarkerBg
			case ConflictCurrent:
				return th.MergeCurrentBg
			case ConflictCommon:
				return th.MergeCommonBg
			case ConflictIncoming:
				return th.MergeIncomingBg
			}
		}
		if isCursor {
			return th.CursorLineBg
		}
		return th.EditorBg
	}

	if m.Wrap && bodyW > 0 {
		wt := m.getWrapTable(bodyW)
		screenY := rowOffset
		for lineIdx := m.ScrollY; lineIdx < len(m.Lines) && screenY < height; lineIdx++ {
			isCursor := lineIdx == m.CursorLine
			rowBg := rowBgForLine(lineIdx, isCursor)
			var segs []highlight.Segment
			if lineIdx < len(m.Highlighted) {
				segs = m.Highlighted[lineIdx]
			}
			clusters := buildDisplayClusters(m.Lines[lineIdx], segs, m.TabSize, m.IndentGuides, th)
			lineMatches := matchesByLine[lineIdx]
			chunks := wt.chunks[lineIdx]
			for ci, ch := range chunks {
				if screenY >= height {
					break
				}
				gutterStr := renderGutter(lineIdx, ci == 0, isCursor, rowBg)
				bodyStr := renderDisplaySlice(clusters, ch.StartCol, ch.EndCol, bodyW, rowBg, lineMatches, th)
				lines[screenY] = gutterStr + bodyStr
				screenY++
			}
		}
		return strings.Join(lines, "\n")
	}

	// Non-wrapped rendering.
	for screenY := rowOffset; screenY < height; screenY++ {
		lineIdx := m.ScrollY + (screenY - rowOffset)
		if lineIdx < 0 || lineIdx >= len(m.Lines) {
			break
		}
		isCursor := lineIdx == m.CursorLine
		rowBg := rowBgForLine(lineIdx, isCursor)
		gutterStr := renderGutter(lineIdx, true, isCursor, rowBg)
		var segs []highlight.Segment
		if lineIdx < len(m.Highlighted) {
			segs = m.Highlighted[lineIdx]
		}
		clusters := buildDisplayClusters(m.Lines[lineIdx], segs, m.TabSize, m.IndentGuides, th)
		bodyStr := renderDisplaySlice(clusters, m.ScrollX, -1, bodyW, rowBg, matchesByLine[lineIdx], th)
		lines[screenY] = gutterStr + bodyStr
	}

	return strings.Join(lines, "\n")
}
