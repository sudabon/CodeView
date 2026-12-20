package overlay

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sahilm/fuzzy"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/layout"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

// QuickOpenMaxCandidates is the hard cap on Quick Open candidate files (SPEC §8.5).
const QuickOpenMaxCandidates = 50000

const quickOpenMaxVisibleRows = 12

var errQuickOpenLimit = errors.New("quick open candidate limit reached")

// QuickOpenCandidate represents a single file selectable in Quick Open.
type QuickOpenCandidate struct {
	AbsPath string // Raw OS path for opening files reliably (including macOS NFD)
	RelPath string // NFC-normalized slash-separated path for display and fuzzy matching
}

// QuickOpenLoadOptions configures asynchronous Quick Open candidate collection.
type QuickOpenLoadOptions struct {
	Gen        uint64
	RootDir    string
	RepoRoot   string
	GitEnabled bool
	Runner     *git.Runner
	Exclude    []string
	Limit      int // defaults to QuickOpenMaxCandidates when <= 0
}

// QuickOpenLoadedMsg carries the asynchronously fetched candidate list back to app.Model.
type QuickOpenLoadedMsg struct {
	Gen        uint64
	Candidates []QuickOpenCandidate
	Truncated  bool
	Err        error
}

// CollectQuickOpenCandidates gathers candidate files either via `git ls-files`
// (for git repositories) or via a non-symlink-following directory walk applying
// explorer.exclude patterns, capped at opts.Limit (default 50,000).
func CollectQuickOpenCandidates(ctx context.Context, opts QuickOpenLoadOptions) ([]QuickOpenCandidate, bool, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = QuickOpenMaxCandidates
	}

	if opts.GitEnabled && opts.RepoRoot != "" && opts.Runner != nil {
		res, err := opts.Runner.Run(ctx, git.RunOptions{
			Dir:  opts.RepoRoot,
			Args: git.LsFilesArgs(),
		})
		if err != nil {
			return nil, false, err
		}
		parts := bytes.Split(res.Stdout, []byte{0})
		out := make([]QuickOpenCandidate, 0, min(len(parts), limit))
		truncated := false
		for _, p := range parts {
			if len(p) == 0 {
				continue
			}
			if len(out) >= limit {
				truncated = true
				break
			}
			rawRel := string(p)
			out = append(out, QuickOpenCandidate{
				AbsPath: filepath.Join(opts.RepoRoot, filepath.FromSlash(rawRel)),
				RelPath: textenc.NormalizeNFC(rawRel),
			})
		}
		return out, truncated, nil
	}

	out := make([]QuickOpenCandidate, 0, 256)
	truncated := false
	err := filepath.WalkDir(opts.RootDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if p == opts.RootDir {
				return walkErr
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if p == opts.RootDir {
			return nil
		}

		name := d.Name()
		if matchesExcludePatterns(name, opts.Exclude) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Never follow symlinked directories (cycle prevention per Design D4).
		if d.Type()&os.ModeSymlink != 0 {
			info, statErr := os.Stat(p)
			if statErr != nil || info.IsDir() {
				return nil
			}
		} else if d.IsDir() {
			return nil
		}

		if len(out) >= limit {
			truncated = true
			return errQuickOpenLimit
		}

		rel, relErr := filepath.Rel(opts.RootDir, p)
		if relErr != nil {
			return nil
		}
		out = append(out, QuickOpenCandidate{
			AbsPath: p,
			RelPath: textenc.NormalizeNFC(filepath.ToSlash(rel)),
		})
		return nil
	})
	if err != nil && !errors.Is(err, errQuickOpenLimit) {
		return nil, false, err
	}
	return out, truncated, nil
}

func matchesExcludePatterns(rawName string, patterns []string) bool {
	nfcName := textenc.NormalizeNFC(rawName)
	for _, pat := range patterns {
		if pat == "" {
			continue
		}
		if ok, _ := filepath.Match(pat, rawName); ok {
			return true
		}
		if nfcName != rawName {
			if ok, _ := filepath.Match(pat, nfcName); ok {
				return true
			}
		}
	}
	return false
}

// LoadQuickOpenCmd runs CollectQuickOpenCandidates asynchronously as a tea.Cmd.
func LoadQuickOpenCmd(opts QuickOpenLoadOptions) tea.Cmd {
	return func() tea.Msg {
		cands, trunc, err := CollectQuickOpenCandidates(context.Background(), opts)
		return QuickOpenLoadedMsg{
			Gen:        opts.Gen,
			Candidates: cands,
			Truncated:  trunc,
			Err:        err,
		}
	}
}

type candidateSource []QuickOpenCandidate

func (s candidateSource) String(i int) string { return s[i].RelPath }
func (s candidateSource) Len() int            { return len(s) }

type quickOpenMatch struct {
	CandidateIndex int
	MatchedBytes   map[int]bool
}

// QuickOpen implements the Ctrl+P fuzzy file finder overlay (SPEC §8.5).
type QuickOpen struct {
	active     bool
	loading    bool
	truncated  bool
	limit      int
	gen        uint64
	input      textinput.Model
	candidates []QuickOpenCandidate
	matches    []quickOpenMatch
	cursor     int
	scroll     int
	cat        i18n.Catalog
}

// NewQuickOpen creates a closed QuickOpen overlay configured for real terminal cursor positioning.
func NewQuickOpen(cat i18n.Catalog) QuickOpen {
	ti := textinput.New()
	ti.SetVirtualCursor(false)
	ti.Prompt = "> "
	ti.Placeholder = cat.T(i18n.KeyQuickOpenPlaceholder)
	return QuickOpen{
		limit: QuickOpenMaxCandidates,
		input: ti,
		cat:   cat,
	}
}

// SetCatalog updates the localization catalog (e.g. on language change).
func (q *QuickOpen) SetCatalog(cat i18n.Catalog) {
	q.cat = cat
	q.input.Placeholder = cat.T(i18n.KeyQuickOpenPlaceholder)
}

// Open activates Quick Open, clears stale candidates, focuses input, and returns a new generation ID.
func (q QuickOpen) Open() (QuickOpen, uint64, tea.Cmd) {
	q.gen++
	q.active = true
	q.loading = true
	q.truncated = false
	q.candidates = nil
	q.matches = nil
	q.cursor = 0
	q.scroll = 0
	q.input.SetValue("")
	q.input.CursorEnd()
	cmd := q.input.Focus()
	return q, q.gen, cmd
}

// Close deactivates Quick Open and blurs the input.
func (q QuickOpen) Close() QuickOpen {
	q.active = false
	q.loading = false
	q.input.Blur()
	q.input.SetValue("")
	return q
}

func (q QuickOpen) Active() bool    { return q.active }
func (q QuickOpen) Loading() bool   { return q.loading }
func (q QuickOpen) Truncated() bool { return q.truncated }
func (q QuickOpen) Query() string   { return q.input.Value() }
func (q QuickOpen) Cursor() int     { return q.cursor }

// MatchedCandidates returns the currently filtered candidates in display order.
func (q QuickOpen) MatchedCandidates() []QuickOpenCandidate {
	out := make([]QuickOpenCandidate, len(q.matches))
	for i, m := range q.matches {
		out[i] = q.candidates[m.CandidateIndex]
	}
	return out
}

// Selected returns the currently highlighted candidate, if any.
func (q QuickOpen) Selected() (QuickOpenCandidate, bool) {
	if q.cursor < 0 || q.cursor >= len(q.matches) {
		return QuickOpenCandidate{}, false
	}
	return q.candidates[q.matches[q.cursor].CandidateIndex], true
}

// ApplyLoaded populates candidates if msg.Gen matches the active Quick Open session,
// immediately applying any query the user typed while loading.
func (q QuickOpen) ApplyLoaded(msg QuickOpenLoadedMsg) QuickOpen {
	if !q.active || msg.Gen != q.gen {
		return q
	}
	q.loading = false
	if msg.Err != nil {
		q.candidates = nil
		q.matches = nil
		q.truncated = false
		return q
	}
	q.candidates = msg.Candidates
	q.truncated = msg.Truncated
	q.refilter()
	return q
}

// UpdateInput forwards a text editing key message to the input field and re-filters matches.
func (q QuickOpen) UpdateInput(msg tea.Msg) (QuickOpen, tea.Cmd) {
	if !q.active {
		return q, nil
	}
	prev := q.input.Value()
	var cmd tea.Cmd
	q.input, cmd = q.input.Update(msg)
	if q.input.Value() != prev {
		q.refilter()
	}
	return q, cmd
}

// MoveUp moves selection up one row.
func (q QuickOpen) MoveUp(visibleRows int) QuickOpen {
	if q.cursor > 0 {
		q.cursor--
	}
	q.ensureVisible(visibleRows)
	return q
}

// MoveDown moves selection down one row.
func (q QuickOpen) MoveDown(visibleRows int) QuickOpen {
	if q.cursor < len(q.matches)-1 {
		q.cursor++
	}
	q.ensureVisible(visibleRows)
	return q
}

// ScrollWheel scrolls the candidate viewport without losing selection bounds.
func (q QuickOpen) ScrollWheel(delta, visibleRows int) QuickOpen {
	if visibleRows < 1 {
		visibleRows = 1
	}
	maxScroll := max(len(q.matches)-visibleRows, 0)
	q.scroll = min(max(q.scroll+delta, 0), maxScroll)
	return q
}

func (q *QuickOpen) refilter() {
	query := strings.TrimSpace(textenc.NormalizeNFC(q.input.Value()))
	if query == "" {
		q.matches = make([]quickOpenMatch, len(q.candidates))
		for i := range q.candidates {
			q.matches[i] = quickOpenMatch{CandidateIndex: i}
		}
		q.cursor = 0
		q.scroll = 0
		return
	}

	found := fuzzy.FindFrom(query, candidateSource(q.candidates))
	q.matches = make([]quickOpenMatch, len(found))
	for i, fm := range found {
		idxMap := make(map[int]bool, len(fm.MatchedIndexes))
		for _, bi := range fm.MatchedIndexes {
			idxMap[bi] = true
		}
		q.matches[i] = quickOpenMatch{
			CandidateIndex: fm.Index,
			MatchedBytes:   idxMap,
		}
	}
	q.cursor = 0
	q.scroll = 0
}

func (q *QuickOpen) ensureVisible(visibleRows int) {
	if visibleRows < 1 {
		visibleRows = 1
	}
	if q.cursor < q.scroll {
		q.scroll = q.cursor
	}
	if q.cursor >= q.scroll+visibleRows {
		q.scroll = q.cursor - visibleRows + 1
	}
	maxScroll := max(len(q.matches)-visibleRows, 0)
	q.scroll = min(max(q.scroll, 0), maxScroll)
}

// QuickOpenGeometry describes the rendered box position and list region.
type QuickOpenGeometry struct {
	X, Y, W, H int
	InputY     int
	ListStartY int
	ListRows   int
}

// Geometry computes the overlay rectangle positioned at the top-center of editorRect.
func (q QuickOpen) Geometry(editorRect layout.Rect, screenW, screenH int) QuickOpenGeometry {
	area := editorRect
	if area.Empty() {
		area = layout.Rect{X: 0, Y: 0, W: screenW, H: max(screenH-1, 1)}
	}

	boxW := min(area.W-4, 68)
	if boxW < 30 {
		boxW = min(area.W, 30)
	}
	if boxW < 10 {
		boxW = area.W
	}

	// Rows: top border(1) + input(1) + divider(1) + [trunc banner(0|1)] + list(listRows) + bottom border(1)
	extra := 4
	if q.truncated {
		extra++
	}
	availH := max(area.H-1, extra+1)
	desiredList := len(q.matches)
	if desiredList < 1 {
		desiredList = 1
	}
	if desiredList > quickOpenMaxVisibleRows {
		desiredList = quickOpenMaxVisibleRows
	}
	listRows := min(desiredList, max(availH-extra, 1))
	boxH := extra + listRows
	if boxH > area.H {
		boxH = area.H
		listRows = max(boxH-extra, 1)
	}

	startX := area.X + (area.W-boxW)/2
	if startX < 0 {
		startX = 0
	}
	startY := area.Y + 1
	if startY+boxH > screenH-1 {
		startY = max(area.Y, 0)
	}

	listStartY := startY + 3
	if q.truncated {
		listStartY++
	}

	return QuickOpenGeometry{
		X:          startX,
		Y:          startY,
		W:          boxW,
		H:          boxH,
		InputY:     startY + 1,
		ListStartY: listStartY,
		ListRows:   listRows,
	}
}

// CursorPosition returns the real terminal cursor coordinates inside the Quick Open input row.
func (q QuickOpen) CursorPosition(editorRect layout.Rect, screenW, screenH int) (x, y int, ok bool) {
	if !q.active || screenW <= 0 || screenH <= 0 {
		return 0, 0, false
	}
	g := q.Geometry(editorRect, screenW, screenH)
	innerW := max(g.W-2, 1)
	cx := textenc.Width(q.input.Prompt) + textenc.Width(q.input.Value())
	if cur := q.input.Cursor(); cur != nil {
		cx = cur.X
	}
	// +1 for left border, +1 for leading space before prompt.
	relX := 1 + min(cx, max(innerW-1, 0))
	return g.X + 1 + relX, g.InputY, true
}

// HandleClick processes a left mouse click at screen coordinates (screenX, screenY).
// Returns (updated, clickedCandidate, dismissedOutside).
func (q QuickOpen) HandleClick(screenX, screenY int, editorRect layout.Rect, screenW, screenH int) (QuickOpen, *QuickOpenCandidate, bool) {
	if !q.active {
		return q, nil, false
	}
	g := q.Geometry(editorRect, screenW, screenH)
	boxRect := layout.Rect{X: g.X, Y: g.Y, W: g.W, H: g.H}
	if !boxRect.Contains(screenX, screenY) {
		return q.Close(), nil, true
	}
	if screenY >= g.ListStartY && screenY < g.ListStartY+g.ListRows {
		rowIdx := q.scroll + (screenY - g.ListStartY)
		if rowIdx >= 0 && rowIdx < len(q.matches) {
			q.cursor = rowIdx
			cand := q.candidates[q.matches[rowIdx].CandidateIndex]
			return q.Close(), &cand, false
		}
	}
	return q, nil, false
}

// Overlay composites the Quick Open popup onto baseFrame at the top-center of editorRect.
func (q QuickOpen) Overlay(baseFrame string, editorRect layout.Rect, screenW, screenH int, th theme.Theme) string {
	if !q.active || screenW <= 0 || screenH <= 0 {
		return baseFrame
	}
	g := q.Geometry(editorRect, screenW, screenH)
	innerW := g.W - 2
	if innerW < 4 || g.H < 4 {
		return baseFrame
	}

	borderFg := th.OverlayBorderFg
	bg := th.OverlayBg
	boxLines := make([]string, 0, g.H)

	// Top border with title
	titleText := " " + textenc.SanitizeSingleLine(q.cat.T(i18n.KeyQuickOpenTitle)) + " "
	titleW := textenc.Width(titleText)
	if titleW > innerW-2 {
		titleText = textenc.Truncate(titleText, max(innerW-2, 0))
		titleW = textenc.Width(titleText)
	}
	rightFill := max(innerW-1-titleW, 0)
	boxLines = append(boxLines,
		th.Render("┌─", borderFg, bg, false)+
			th.Render(titleText, th.Fg, bg, true)+
			th.Render(strings.Repeat("─", rightFill)+"┐", borderFg, bg, false),
	)

	// Input row
	inputVal := q.input.Value()
	var inputLine string
	if inputVal == "" {
		raw := " " + textenc.SanitizeSingleLine(q.input.Prompt+q.input.Placeholder)
		inputLine = th.Render(textenc.FitWidth(raw, innerW), th.MutedFg, th.InputBg, false)
	} else {
		raw := " " + textenc.SanitizeSingleLine(q.input.Prompt+inputVal)
		inputLine = th.Render(textenc.FitWidth(raw, innerW), th.Fg, th.InputBg, false)
	}
	boxLines = append(boxLines, th.Render("│", borderFg, bg, false)+inputLine+th.Render("│", borderFg, bg, false))

	// Divider
	boxLines = append(boxLines, th.Render("├"+strings.Repeat("─", innerW)+"┤", borderFg, bg, false))

	// Optional truncation banner
	if q.truncated {
		banner := " " + textenc.SanitizeSingleLine(q.cat.Tf(i18n.KeyQuickOpenTruncated, q.limit))
		inner := th.Render(textenc.FitWidth(banner, innerW), th.WarningFg, bg, false)
		boxLines = append(boxLines, th.Render("│", borderFg, bg, false)+inner+th.Render("│", borderFg, bg, false))
	}

	// Candidate rows (or loading / empty message)
	q.ensureVisible(g.ListRows)
	for i := 0; i < g.ListRows; i++ {
		var inner string
		if len(q.matches) == 0 {
			if i == 0 {
				msg := q.cat.T(i18n.KeyQuickOpenEmpty)
				if q.loading {
					msg = q.cat.T(i18n.KeyQuickOpenLoading)
				}
				inner = th.Render(textenc.FitWidth(" "+msg, innerW), th.MutedFg, bg, false)
			} else {
				inner = th.Render(strings.Repeat(" ", innerW), th.Fg, bg, false)
			}
		} else {
			idx := q.scroll + i
			if idx < len(q.matches) {
				m := q.matches[idx]
				cand := q.candidates[m.CandidateIndex]
				selected := idx == q.cursor
				inner = renderQuickOpenRow(cand.RelPath, m.MatchedBytes, innerW, selected, th)
			} else {
				inner = th.Render(strings.Repeat(" ", innerW), th.Fg, bg, false)
			}
		}
		boxLines = append(boxLines, th.Render("│", borderFg, bg, false)+inner+th.Render("│", borderFg, bg, false))
	}

	// Bottom border
	boxLines = append(boxLines, th.Render("└"+strings.Repeat("─", innerW)+"┘", borderFg, bg, false))

	// Composite onto baseFrame
	frameLines := strings.Split(baseFrame, "\n")
	if len(frameLines) < screenH {
		return baseFrame
	}
	for dy := 0; dy < len(boxLines) && g.Y+dy < len(frameLines); dy++ {
		y := g.Y + dy
		orig := frameLines[y]
		var left, right string
		if th.PlainMode {
			left = textenc.SliceColumns(orig, 0, g.X)
			right = textenc.SliceColumns(orig, g.X+g.W, screenW-(g.X+g.W))
		} else {
			left = ansi.Cut(orig, 0, g.X)
			right = ansi.Cut(orig, g.X+g.W, screenW)
		}
		frameLines[y] = left + boxLines[dy] + right
	}
	return strings.Join(frameLines, "\n")
}

// renderQuickOpenRow formats "<base> <dir>" with fuzzy match highlights and muted parent dir.
func renderQuickOpenRow(relPath string, matched map[int]bool, innerW int, selected bool, th theme.Theme) string {
	rowBg := th.OverlayBg
	baseFg := th.Fg
	dirFg := th.MutedFg
	matchFg := th.AccentFg
	if selected {
		rowBg = th.ListActiveSelectionBg
		baseFg = th.ListActiveSelectionFg
	}

	clean := textenc.SanitizeSingleLine(relPath)
	slashIdx := strings.LastIndexByte(clean, '/')
	var base, dir string
	baseByteOff := 0
	if slashIdx >= 0 {
		dir = clean[:slashIdx]
		base = clean[slashIdx+1:]
		baseByteOff = slashIdx + 1
	} else {
		base = clean
	}

	var b strings.Builder
	col := 0

	writeSeg := func(text string, byteStart int, fg color.Color, boldDefault bool) {
		for off := 0; off < len(text) && col < innerW; {
			_, sz := utf8.DecodeRuneInString(text[off:])
			ch := text[off : off+sz]
			w := textenc.Width(ch)
			if col+w > innerW {
				break
			}
			if matched != nil && matched[byteStart+off] {
				b.WriteString(th.Render(ch, matchFg, rowBg, true))
			} else {
				b.WriteString(th.Render(ch, fg, rowBg, boldDefault))
			}
			col += w
			off += sz
		}
	}

	// Leading selection marker/padding
	prefix := "  "
	if selected {
		prefix = "> "
	}
	if innerW >= 2 {
		b.WriteString(th.Render(prefix, baseFg, rowBg, selected))
		col += 2
	}

	writeSeg(base, baseByteOff, baseFg, false)

	if dir != "" && col+1 < innerW {
		b.WriteString(th.Render(" ", dirFg, rowBg, false))
		col++
		writeSeg(dir, 0, dirFg, false)
	}

	if col < innerW {
		b.WriteString(th.Render(strings.Repeat(" ", innerW-col), baseFg, rowBg, false))
	}
	return b.String()
}
