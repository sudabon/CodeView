package scm

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

const doubleClickThreshold = 400 * time.Millisecond

// ActionKind describes an outbound intent from the SCM sidebar to app.Model.
type ActionKind int

const (
	ActionNone ActionKind = iota
	ActionPreviewDebounce // schedule 100ms debounced preview for Item
	ActionPreviewNow      // immediately preview Item (diff or conflict file), keep sidebar focus
	ActionOpenPinned      // open Item (diff or conflict file) as pinned tab and focus editor
	ActionOpenFile        // open worktree file body ('o')
	ActionReload          // trigger reload
)

// Action communicates a requested workbench action from the SCM view.
type Action struct {
	Kind ActionKind
	Item git.SCMItem
}

// RowKind distinguishes section headers from file change entries.
type RowKind int

const (
	RowSectionHeader RowKind = iota
	RowItem
)

// Row is a single flattened row in the Source Control list (Design D12).
type Row struct {
	Kind    RowKind
	Section git.SCMSection
	Title   string
	Count   int
	Item    git.SCMItem
}

// CursorKey returns a stable identity key for cursor restoration across status refreshes.
func (r Row) CursorKey() string {
	if r.Kind == RowSectionHeader {
		return fmt.Sprintf("hdr:%d", r.Section)
	}
	return r.Item.CursorKey()
}

// RowBuilder generates the flattened row slice from DerivedStatus and collapse states.
// Pluggable so M4 can swap in tree mode without changing navigation or rendering (Design D12).
type RowBuilder func(status git.DerivedStatus, collapsed map[git.SCMSection]bool, cat i18n.Catalog) []Row

// BuildListRows builds the flat list-mode rows: Merge Changes, Staged Changes, Changes.
func BuildListRows(status git.DerivedStatus, collapsed map[git.SCMSection]bool, cat i18n.Catalog) []Row {
	var rows []Row
	addSection := func(sec git.SCMSection, title string, items []git.SCMItem) {
		if len(items) == 0 {
			return
		}
		rows = append(rows, Row{
			Kind:    RowSectionHeader,
			Section: sec,
			Title:   title,
			Count:   len(items),
		})
		if collapsed[sec] {
			return
		}
		for _, it := range items {
			rows = append(rows, Row{
				Kind:    RowItem,
				Section: sec,
				Item:    it,
			})
		}
	}

	addSection(git.SectionMerge, cat.T(i18n.KeySCMMergeChanges), status.MergeChanges)
	addSection(git.SectionStaged, cat.T(i18n.KeySCMStagedChanges), status.StagedChanges)
	addSection(git.SectionChanges, cat.T(i18n.KeySCMChanges), status.Changes)
	return rows
}

// Model holds UI state for the Source Control sidebar view.
type Model struct {
	RepoState   git.RepoState
	Status      git.DerivedStatus
	Rows        []Row
	Collapsed   map[git.SCMSection]bool
	RowBuilder  RowBuilder
	Cursor      int
	Scroll      int
	HoverRow    int // -1 when none
	AutoPreview bool
	Cat         i18n.Catalog
	Now         func() time.Time

	lastClickRow int
	lastClickAt  time.Time
}

// New creates a Source Control sidebar model.
func New(cat i18n.Catalog) Model {
	return Model{
		RepoState:    git.RepoUnknown,
		Collapsed:    make(map[git.SCMSection]bool),
		RowBuilder:   BuildListRows,
		HoverRow:     -1,
		AutoPreview:  true,
		Cat:          cat,
		Now:          time.Now,
		lastClickRow: -1,
	}
}

func (m Model) clock() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// SetRepoState updates the repository detection state.
func (m *Model) SetRepoState(state git.RepoState) {
	m.RepoState = state
	if state != git.RepoReady {
		m.Status = git.DerivedStatus{}
		m.Rows = nil
		m.Cursor = 0
		m.Scroll = 0
	}
}

// SetStatus replaces the derived status, rebuilds rows, and restores the cursor
// by matching the previous "section+path" key (Design D12).
func (m *Model) SetStatus(status git.DerivedStatus, viewportH int) {
	var prevKey string
	prevCursor := m.Cursor
	if prevCursor >= 0 && prevCursor < len(m.Rows) {
		prevKey = m.Rows[prevCursor].CursorKey()
	}

	m.Status = status
	m.rebuildRows()

	if len(m.Rows) == 0 {
		m.Cursor = 0
		m.Scroll = 0
		return
	}

	// Restore cursor to the same section+path key if still present.
	if prevKey != "" {
		for i, r := range m.Rows {
			if r.CursorKey() == prevKey {
				m.Cursor = i
				m.ensureVisible(viewportH)
				return
			}
		}
	}

	// Otherwise stay near the previous row index.
	m.Cursor = min(max(prevCursor, 0), len(m.Rows)-1)
	m.ensureVisible(viewportH)
}

func (m *Model) rebuildRows() {
	builder := m.RowBuilder
	if builder == nil {
		builder = BuildListRows
	}
	if m.Collapsed == nil {
		m.Collapsed = make(map[git.SCMSection]bool)
	}
	m.Rows = builder(m.Status, m.Collapsed, m.Cat)
}

// SelectedRow returns the currently selected row, if any.
func (m Model) SelectedRow() (Row, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Rows) {
		return Row{}, false
	}
	return m.Rows[m.Cursor], true
}

// SelectedItem returns the currently selected change item, if the cursor is on a RowItem.
func (m Model) SelectedItem() (git.SCMItem, bool) {
	row, ok := m.SelectedRow()
	if !ok || row.Kind != RowItem {
		return git.SCMItem{}, false
	}
	return row.Item, true
}

// SetHover updates the hovered row from a local sidebar Y coordinate.
func (m Model) SetHover(localY int) Model {
	idx := localY - 2 + m.Scroll
	if localY < 2 || idx < 0 || idx >= len(m.Rows) {
		m.HoverRow = -1
		return m
	}
	m.HoverRow = idx
	return m
}

// ClearHover clears hover highlighting.
func (m Model) ClearHover() Model {
	m.HoverRow = -1
	return m
}

// ScrollWheel scrolls the SCM list without changing focus.
func (m Model) ScrollWheel(delta, viewportH int) Model {
	m.Scroll += delta
	m.clampScroll(viewportH)
	return m
}

// ViewportHeight returns the number of list rows available in a sidebar of height h
// (subtracting header row and branch row).
func ViewportHeight(sidebarH int) int {
	h := sidebarH - 2
	if h < 0 {
		return 0
	}
	return h
}

// HandleKey processes keyboard input when the SCM sidebar has focus.
func (m Model) HandleKey(k string, viewportH int) (Model, Action) {
	prevCursor := m.Cursor
	n := len(m.Rows)

	switch k {
	case "j", "down":
		if m.Cursor < n-1 {
			m.Cursor++
		}
		m.ensureVisible(viewportH)
		return m, m.autoPreviewAction(prevCursor)

	case "k", "up":
		if m.Cursor > 0 {
			m.Cursor--
		}
		m.ensureVisible(viewportH)
		return m, m.autoPreviewAction(prevCursor)

	case "g", "home":
		m.Cursor = 0
		m.ensureVisible(viewportH)
		return m, m.autoPreviewAction(prevCursor)

	case "G", "end":
		if n > 0 {
			m.Cursor = n - 1
		}
		m.ensureVisible(viewportH)
		return m, m.autoPreviewAction(prevCursor)

	case "ctrl+d":
		step := max(viewportH/2, 1)
		m.Cursor = min(m.Cursor+step, max(n-1, 0))
		m.ensureVisible(viewportH)
		return m, m.autoPreviewAction(prevCursor)

	case "ctrl+u":
		step := max(viewportH/2, 1)
		m.Cursor = max(m.Cursor-step, 0)
		m.ensureVisible(viewportH)
		return m, m.autoPreviewAction(prevCursor)

	case "pgdown":
		step := max(viewportH, 1)
		m.Cursor = min(m.Cursor+step, max(n-1, 0))
		m.ensureVisible(viewportH)
		return m, m.autoPreviewAction(prevCursor)

	case "pgup":
		step := max(viewportH, 1)
		m.Cursor = max(m.Cursor-step, 0)
		m.ensureVisible(viewportH)
		return m, m.autoPreviewAction(prevCursor)

	case "h", "left":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		if row.Kind == RowSectionHeader {
			if !m.Collapsed[row.Section] {
				m.Collapsed[row.Section] = true
				m.rebuildRows()
				m.clamp(viewportH)
			}
			return m, Action{}
		}
		// Move cursor to parent section header.
		for i := m.Cursor - 1; i >= 0; i-- {
			if m.Rows[i].Kind == RowSectionHeader {
				m.Cursor = i
				m.ensureVisible(viewportH)
				break
			}
		}
		return m, Action{}

	case "l", "right":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		if row.Kind == RowSectionHeader {
			if m.Collapsed[row.Section] {
				m.Collapsed[row.Section] = false
				m.rebuildRows()
				m.clamp(viewportH)
			} else if m.Cursor+1 < len(m.Rows) && m.Rows[m.Cursor+1].Kind == RowItem {
				m.Cursor++
				m.ensureVisible(viewportH)
				return m, m.autoPreviewAction(prevCursor)
			}
			return m, Action{}
		}
		return m, Action{Kind: ActionPreviewNow, Item: row.Item}

	case "enter":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		if row.Kind == RowSectionHeader {
			m.Collapsed[row.Section] = !m.Collapsed[row.Section]
			m.rebuildRows()
			m.clamp(viewportH)
			return m, Action{}
		}
		return m, Action{Kind: ActionOpenPinned, Item: row.Item}

	case "space", " ":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		if row.Kind == RowSectionHeader {
			m.Collapsed[row.Section] = !m.Collapsed[row.Section]
			m.rebuildRows()
			m.clamp(viewportH)
			return m, Action{}
		}
		return m, Action{Kind: ActionPreviewNow, Item: row.Item}

	case "o":
		if it, ok := m.SelectedItem(); ok {
			return m, Action{Kind: ActionOpenFile, Item: it}
		}
		return m, Action{}
	}

	return m, Action{}
}

func headerRefreshLayout(w int, icons theme.IconSet) (refreshX, refreshW int) {
	rw := textenc.Width(icons.Refresh)
	rx := w - 1 - rw
	return rx, rw
}

// HandleClick processes a left mouse click at local coordinates inside the SCM sidebar.
func (m Model) HandleClick(localX, localY, width, viewportH int, icons theme.IconSet) (Model, Action) {
	// Row 0: Header ("ソース管理" + refresh icon at right)
	if localY == 0 {
		rx, rw := headerRefreshLayout(width, icons)
		if localX >= rx && localX < rx+rw {
			return m, Action{Kind: ActionReload}
		}
		return m, Action{}
	}

	// Row 1: Branch row (not interactive in M3)
	if localY == 1 {
		return m, Action{}
	}

	// Row 2+: List rows
	idx := localY - 2 + m.Scroll
	if idx < 0 || idx >= len(m.Rows) {
		return m, Action{}
	}
	m.Cursor = idx
	m.ensureVisible(viewportH)
	row := m.Rows[idx]

	now := m.clock()
	isDouble := m.lastClickRow == idx && !m.lastClickAt.IsZero() && now.Sub(m.lastClickAt) <= doubleClickThreshold
	m.lastClickRow = idx
	m.lastClickAt = now

	if row.Kind == RowSectionHeader {
		m.Collapsed[row.Section] = !m.Collapsed[row.Section]
		m.rebuildRows()
		m.clamp(viewportH)
		return m, Action{}
	}

	if isDouble {
		m.lastClickRow = -1
		return m, Action{Kind: ActionOpenPinned, Item: row.Item}
	}
	return m, Action{Kind: ActionPreviewNow, Item: row.Item}
}

func (m Model) autoPreviewAction(prevCursor int) Action {
	if !m.AutoPreview || m.Cursor == prevCursor {
		return Action{}
	}
	it, ok := m.SelectedItem()
	if !ok {
		return Action{}
	}
	return Action{Kind: ActionPreviewDebounce, Item: it}
}

func (m *Model) clamp(viewportH int) {
	n := len(m.Rows)
	if n == 0 {
		m.Cursor = 0
		m.Scroll = 0
		return
	}
	if m.Cursor >= n {
		m.Cursor = n - 1
	}
	if m.Cursor < 0 {
		m.Cursor = 0
	}
	m.ensureVisible(viewportH)
}

func (m *Model) ensureVisible(viewportH int) {
	if viewportH <= 0 {
		return
	}
	if m.Cursor < m.Scroll {
		m.Scroll = m.Cursor
	}
	if m.Cursor >= m.Scroll+viewportH {
		m.Scroll = m.Cursor - viewportH + 1
	}
	m.clampScroll(viewportH)
}

func (m *Model) clampScroll(viewportH int) {
	if viewportH <= 0 {
		m.Scroll = 0
		return
	}
	maxScroll := len(m.Rows) - viewportH
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.Scroll > maxScroll {
		m.Scroll = maxScroll
	}
	if m.Scroll < 0 {
		m.Scroll = 0
	}
}

// FormatBranchLine formats the branch name and optional ahead/behind indicator (SPEC §7.1).
func FormatBranchLine(b git.BranchInfo, icons theme.IconSet) string {
	name := b.DisplayName()
	if name == "" {
		return ""
	}
	var out strings.Builder
	if icons.Branch != "" {
		out.WriteString(icons.Branch)
		out.WriteByte(' ')
	}
	out.WriteString(name)
	if b.HasUpstream {
		aheadSym, behindSym := "+", "-"
		if icons.Mode == "nerd" {
			aheadSym, behindSym = icons.Ahead, icons.Behind
		}
		fmt.Fprintf(&out, "  %s%d %s%d", aheadSym, b.Ahead, behindSym, b.Behind)
	}
	return out.String()
}

// View renders the Source Control sidebar into width x height cells.
func (m Model) View(width, height int, focused, hoverEnabled bool, th theme.Theme, icons theme.IconSet) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := make([]string, height)
	blank := th.Render(strings.Repeat(" ", width), th.Fg, th.SidebarBg, false)
	for i := range lines {
		lines[i] = blank
	}

	// Row 0: Header ("ソース管理" + refresh icon)
	lines[0] = m.renderHeader(width, th, icons)

	// Disabled / non-repo reason display
	if m.RepoState != git.RepoReady && m.RepoState != git.RepoUnknown {
		if height >= 3 {
			var msg string
			switch m.RepoState {
			case git.RepoDisabledFlag:
				msg = m.Cat.T(i18n.KeySCMDisabledFlag)
			case git.RepoGitNotFound:
				msg = m.Cat.T(i18n.KeySCMGitNotFound)
			default:
				msg = m.Cat.T(i18n.KeySCMNotARepo)
			}
			lines[2] = th.Render(textenc.FitWidth(" "+msg, width), th.MutedFg, th.SidebarBg, false)
		}
		return strings.Join(lines, "\n")
	}

	// Row 1: Branch line
	if height >= 2 {
		branchText := FormatBranchLine(m.Status.Branch, icons)
		if branchText != "" {
			lines[1] = th.Render(textenc.FitWidth(" "+branchText, width), th.Fg, th.SidebarBg, false)
		}
	}

	vpH := ViewportHeight(height)
	if vpH <= 0 {
		return strings.Join(lines, "\n")
	}

	if m.RepoState == git.RepoReady && len(m.Rows) == 0 {
		lines[2] = th.Render(textenc.FitWidth("  "+m.Cat.T(i18n.KeySCMEmpty), width), th.MutedFg, th.SidebarBg, false)
		return strings.Join(lines, "\n")
	}

	start := m.Scroll
	if start < 0 {
		start = 0
	}
	end := min(start+vpH, len(m.Rows))
	for i := start; i < end; i++ {
		lines[2+(i-start)] = m.renderRow(i, m.Rows[i], width, focused, hoverEnabled, th, icons)
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderHeader(width int, th theme.Theme, icons theme.IconSet) string {
	title := " " + m.Cat.T(i18n.KeySCMTitle)
	actions := " " + icons.Refresh + " "
	actW := textenc.Width(actions)
	if actW >= width {
		return th.Render(textenc.FitWidth(title, width), th.Fg, th.SidebarBg, true)
	}
	left := textenc.FitWidth(title, width-actW)
	return th.Render(left+actions, th.Fg, th.SidebarBg, true)
}

func (m Model) renderRow(idx int, row Row, width int, focused, hoverEnabled bool, th theme.Theme, icons theme.IconSet) string {
	bg := th.SidebarBg
	selected := idx == m.Cursor
	if selected {
		if focused {
			bg = th.ListActiveSelectionBg
		} else {
			bg = th.ListInactiveSelectionBg
		}
	} else if hoverEnabled && idx == m.HoverRow {
		bg = th.ListHoverBg
	}

	if row.Kind == RowSectionHeader {
		chev := icons.ChevronOpen
		if m.Collapsed[row.Section] {
			chev = icons.ChevronShut
		}
		fg := th.Fg
		if selected && focused {
			fg = th.ListActiveSelectionFg
		}
		countPart := " " + strconv.Itoa(row.Count) + " "
		countW := textenc.Width(countPart)
		titleText := " " + chev + " " + row.Title
		if countW >= width {
			return th.Render(textenc.FitWidth(titleText, width), fg, bg, true)
		}
		left := textenc.FitWidth(titleText, width-countW)
		return th.Render(left+countPart, fg, bg, true)
	}

	// RowItem: "    <name>  <dim dir> ... <statusLetter> "
	it := row.Item
	base := path.Base(it.NFCPath)
	dir := path.Dir(it.NFCPath)
	if dir == "." || dir == "/" {
		dir = ""
	}
	nameLabel := textenc.SanitizeSingleLine(base)
	if it.Status == git.StatusRenamed && it.NFCOldPath != "" {
		oldBase := textenc.SanitizeSingleLine(path.Base(it.NFCOldPath))
		nameLabel = nameLabel + " ← " + oldBase
	}
	if it.IsDirEntry {
		nameLabel += "/"
	}

	letter := it.Status.Letter()
	badge := " " + letter + " "
	badgeW := textenc.Width(badge)
	badgeFg := th.GitColor(letter)

	avail := width - badgeW
	if avail <= 0 {
		return th.Render(textenc.FitWidth("    "+nameLabel, width), th.Fg, bg, false)
	}

	nameFg := th.Fg
	if selected && focused {
		nameFg = th.ListActiveSelectionFg
	}
	dirFg := th.MutedFg

	prefix := "    "
	prefixW := textenc.Width(prefix)
	nameW := textenc.Width(nameLabel)

	var leftRendered string
	if dir == "" || prefixW+nameW+2 >= avail {
		leftText := textenc.FitWidth(prefix+nameLabel, avail)
		leftRendered = th.Render(leftText, nameFg, bg, false)
	} else {
		dirText := "  " + textenc.SanitizeSingleLine(dir)
		remW := avail - prefixW - nameW
		dirFit := textenc.FitWidth(dirText, remW)
		leftRendered = th.Render(prefix+nameLabel, nameFg, bg, false) +
			th.Render(dirFit, dirFg, bg, false)
	}

	return leftRendered + th.Render(badge, badgeFg, bg, false)
}
