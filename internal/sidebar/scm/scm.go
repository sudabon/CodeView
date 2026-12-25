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
	ActionStage           // stage Items (section is SectionChanges or SectionMerge)
	ActionUnstage         // unstage Items (section is SectionStaged)
	ActionDiscard         // discard Items (from SectionChanges, All=true when discarding entire section)
	ActionDiscardBlocked  // user pressed 'd' on SectionStaged or SectionMerge
)

// Action communicates a requested workbench action from the SCM view.
type Action struct {
	Kind    ActionKind
	Item    git.SCMItem
	Items   []git.SCMItem
	Section git.SCMSection
	All     bool
}

// RowKind distinguishes section headers, tree folders, and file change entries.
type RowKind int

const (
	RowSectionHeader RowKind = iota
	RowFolder
	RowItem
)

// Row is a single flattened row in the Source Control list or tree (Design D11/D12).
type Row struct {
	Kind        RowKind
	Section     git.SCMSection
	Title       string
	Count       int
	Depth       int
	FolderPath  string
	FolderLabel string
	Items       []git.SCMItem // descendant items for RowFolder
	Item        git.SCMItem
}

// CursorKey returns a stable identity key for cursor restoration across status refreshes.
func (r Row) CursorKey() string {
	switch r.Kind {
	case RowSectionHeader:
		return fmt.Sprintf("hdr:%d", r.Section)
	case RowFolder:
		return fmt.Sprintf("dir:%d\x00%s", r.Section, r.FolderPath)
	default:
		return r.Item.CursorKey()
	}
}

// RowBuilder generates the flattened row slice from DerivedStatus and collapse states.
// Pluggable so list/tree modes share navigation and rendering (Design D11/D12).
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
	RepoState        git.RepoState
	Status           git.DerivedStatus
	Rows             []Row
	Collapsed        map[git.SCMSection]bool
	CollapsedFolders map[string]bool
	ViewMode         string // "list" | "tree"
	RowBuilder       RowBuilder
	Cursor           int
	Scroll           int
	HoverRow         int // -1 when none
	AutoPreview      bool
	Cat              i18n.Catalog
	Now              func() time.Time

	lastClickRow int
	lastClickAt  time.Time
}

// New creates a Source Control sidebar model.
func New(cat i18n.Catalog) Model {
	return Model{
		RepoState:        git.RepoUnknown,
		Collapsed:        make(map[git.SCMSection]bool),
		CollapsedFolders: make(map[string]bool),
		ViewMode:         ViewModeList,
		HoverRow:         -1,
		AutoPreview:      true,
		Cat:              cat,
		Now:              time.Now,
		lastClickRow:     -1,
	}
}

func (m Model) clock() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// SetViewMode switches between "list" and "tree" modes and rebuilds rows while preserving cursor.
func (m *Model) SetViewMode(mode string, viewportH int) {
	if mode != ViewModeTree {
		mode = ViewModeList
	}
	if m.ViewMode == mode && len(m.Rows) > 0 {
		return
	}
	var prevKey string
	prevCursor := m.Cursor
	if prevCursor >= 0 && prevCursor < len(m.Rows) {
		prevKey = m.Rows[prevCursor].CursorKey()
	}
	m.ViewMode = mode
	m.rebuildRows()
	m.restoreCursor(prevKey, prevCursor, viewportH)
}

// ToggleViewMode toggles between list and tree view modes.
func (m *Model) ToggleViewMode(viewportH int) {
	if m.ViewMode == ViewModeTree {
		m.SetViewMode(ViewModeList, viewportH)
	} else {
		m.SetViewMode(ViewModeTree, viewportH)
	}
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
// by matching the previous CursorKey (Design D11/D12).
func (m *Model) SetStatus(status git.DerivedStatus, viewportH int) {
	var prevKey string
	prevCursor := m.Cursor
	if prevCursor >= 0 && prevCursor < len(m.Rows) {
		prevKey = m.Rows[prevCursor].CursorKey()
	}

	m.Status = status
	m.rebuildRows()
	m.restoreCursor(prevKey, prevCursor, viewportH)
}

func (m *Model) restoreCursor(prevKey string, prevCursor, viewportH int) {
	if len(m.Rows) == 0 {
		m.Cursor = 0
		m.Scroll = 0
		return
	}
	if prevKey != "" {
		for i, r := range m.Rows {
			if r.CursorKey() == prevKey {
				m.Cursor = i
				m.ensureVisible(viewportH)
				return
			}
		}
	}
	m.Cursor = min(max(prevCursor, 0), len(m.Rows)-1)
	m.ensureVisible(viewportH)
}

func (m *Model) rebuildRows() {
	if m.Collapsed == nil {
		m.Collapsed = make(map[git.SCMSection]bool)
	}
	if m.CollapsedFolders == nil {
		m.CollapsedFolders = make(map[string]bool)
	}
	if m.RowBuilder != nil {
		m.Rows = m.RowBuilder(m.Status, m.Collapsed, m.Cat)
		return
	}
	if m.ViewMode == ViewModeTree {
		m.Rows = BuildTreeRows(m.Status, m.Collapsed, m.CollapsedFolders, m.Cat)
		return
	}
	m.Rows = BuildListRows(m.Status, m.Collapsed, m.Cat)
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

func (m Model) sectionItems(sec git.SCMSection) []git.SCMItem {
	switch sec {
	case git.SectionMerge:
		return m.Status.MergeChanges
	case git.SectionStaged:
		return m.Status.StagedChanges
	case git.SectionChanges:
		return m.Status.Changes
	default:
		return nil
	}
}

func (m Model) itemsForRow(row Row) []git.SCMItem {
	switch row.Kind {
	case RowSectionHeader:
		return m.sectionItems(row.Section)
	case RowFolder:
		return row.Items
	case RowItem:
		return []git.SCMItem{row.Item}
	default:
		return nil
	}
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

	case "t":
		m.ToggleViewMode(viewportH)
		return m, Action{}

	case "s", "+":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		if row.Section != git.SectionChanges && row.Section != git.SectionMerge {
			return m, Action{}
		}
		items := m.itemsForRow(row)
		if len(items) == 0 {
			return m, Action{}
		}
		return m, Action{Kind: ActionStage, Items: items, Section: row.Section}

	case "S":
		if len(m.Status.Changes) == 0 {
			return m, Action{}
		}
		return m, Action{Kind: ActionStage, Items: m.Status.Changes, Section: git.SectionChanges, All: true}

	case "u", "-":
		row, ok := m.SelectedRow()
		if !ok || row.Section != git.SectionStaged {
			return m, Action{}
		}
		items := m.itemsForRow(row)
		if len(items) == 0 {
			return m, Action{}
		}
		return m, Action{Kind: ActionUnstage, Items: items, Section: git.SectionStaged}

	case "U":
		if len(m.Status.StagedChanges) == 0 {
			return m, Action{}
		}
		return m, Action{Kind: ActionUnstage, Items: m.Status.StagedChanges, Section: git.SectionStaged, All: true}

	case "d":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		if row.Section != git.SectionChanges {
			return m, Action{Kind: ActionDiscardBlocked, Section: row.Section}
		}
		items := m.itemsForRow(row)
		if len(items) == 0 {
			return m, Action{}
		}
		return m, Action{
			Kind:    ActionDiscard,
			Items:   items,
			Section: git.SectionChanges,
			All:     row.Kind == RowSectionHeader,
		}

	case "D":
		if len(m.Status.Changes) == 0 {
			return m, Action{}
		}
		return m, Action{
			Kind:    ActionDiscard,
			Items:   m.Status.Changes,
			Section: git.SectionChanges,
			All:     true,
		}

	case "h", "left":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		switch row.Kind {
		case RowSectionHeader:
			if !m.Collapsed[row.Section] {
				m.Collapsed[row.Section] = true
				m.rebuildRows()
				m.clamp(viewportH)
			}
			return m, Action{}
		case RowFolder:
			fk := FolderCollapseKey(row.Section, row.FolderPath)
			if !m.CollapsedFolders[fk] {
				m.CollapsedFolders[fk] = true
				m.rebuildRows()
				m.clamp(viewportH)
				return m, Action{}
			}
			m.jumpToParent(row, viewportH)
			return m, Action{}
		default:
			m.jumpToParent(row, viewportH)
			return m, Action{}
		}

	case "l", "right":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		switch row.Kind {
		case RowSectionHeader:
			if m.Collapsed[row.Section] {
				m.Collapsed[row.Section] = false
				m.rebuildRows()
				m.clamp(viewportH)
			} else if m.Cursor+1 < len(m.Rows) && m.Rows[m.Cursor+1].Section == row.Section {
				m.Cursor++
				m.ensureVisible(viewportH)
				return m, m.autoPreviewAction(prevCursor)
			}
			return m, Action{}
		case RowFolder:
			fk := FolderCollapseKey(row.Section, row.FolderPath)
			if m.CollapsedFolders[fk] {
				m.CollapsedFolders[fk] = false
				m.rebuildRows()
				m.clamp(viewportH)
			} else if m.Cursor+1 < len(m.Rows) && m.Rows[m.Cursor+1].Section == row.Section && m.Rows[m.Cursor+1].Depth > row.Depth {
				m.Cursor++
				m.ensureVisible(viewportH)
				return m, m.autoPreviewAction(prevCursor)
			}
			return m, Action{}
		default:
			return m, Action{Kind: ActionPreviewNow, Item: row.Item}
		}

	case "enter":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		switch row.Kind {
		case RowSectionHeader:
			m.Collapsed[row.Section] = !m.Collapsed[row.Section]
			m.rebuildRows()
			m.clamp(viewportH)
			return m, Action{}
		case RowFolder:
			fk := FolderCollapseKey(row.Section, row.FolderPath)
			m.CollapsedFolders[fk] = !m.CollapsedFolders[fk]
			m.rebuildRows()
			m.clamp(viewportH)
			return m, Action{}
		default:
			return m, Action{Kind: ActionOpenPinned, Item: row.Item}
		}

	case "space", " ":
		row, ok := m.SelectedRow()
		if !ok {
			return m, Action{}
		}
		switch row.Kind {
		case RowSectionHeader:
			m.Collapsed[row.Section] = !m.Collapsed[row.Section]
			m.rebuildRows()
			m.clamp(viewportH)
			return m, Action{}
		case RowFolder:
			fk := FolderCollapseKey(row.Section, row.FolderPath)
			m.CollapsedFolders[fk] = !m.CollapsedFolders[fk]
			m.rebuildRows()
			m.clamp(viewportH)
			return m, Action{}
		default:
			return m, Action{Kind: ActionPreviewNow, Item: row.Item}
		}

	case "o":
		if it, ok := m.SelectedItem(); ok {
			return m, Action{Kind: ActionOpenFile, Item: it}
		}
		return m, Action{}
	}

	return m, Action{}
}

func (m *Model) jumpToParent(row Row, viewportH int) {
	for i := m.Cursor - 1; i >= 0; i-- {
		r := m.Rows[i]
		if r.Section != row.Section {
			break
		}
		if row.Kind == RowItem && row.Depth > 0 && r.Kind == RowFolder && r.Depth == row.Depth-1 {
			m.Cursor = i
			m.ensureVisible(viewportH)
			return
		}
		if row.Kind == RowFolder && row.Depth > 0 && r.Kind == RowFolder && r.Depth == row.Depth-1 {
			m.Cursor = i
			m.ensureVisible(viewportH)
			return
		}
		if r.Kind == RowSectionHeader {
			m.Cursor = i
			m.ensureVisible(viewportH)
			return
		}
	}
}

type headerLayout struct {
	toggleX, toggleW   int
	refreshX, refreshW int
	totalW             int
}

func (m Model) headerViewIcon(icons theme.IconSet) string {
	if m.ViewMode == ViewModeTree {
		return icons.ViewList
	}
	return icons.ViewTree
}

func (m Model) headerButtonsLayout(width int, icons theme.IconSet) headerLayout {
	toggleIcon := m.headerViewIcon(icons)
	refreshIcon := icons.Refresh
	tw := textenc.Width(toggleIcon)
	rw := textenc.Width(refreshIcon)
	// Rendered right suffix: " " + toggleIcon + " " + refreshIcon + " "
	totalW := 1 + tw + 1 + rw + 1
	rx := width - 1 - rw
	tx := rx - 1 - tw
	return headerLayout{
		toggleX:  tx,
		toggleW:  tw,
		refreshX: rx,
		refreshW: rw,
		totalW:   totalW,
	}
}

type sectionActionHit struct {
	label  string
	startX int
	endX   int
	kind   ActionKind
}

func sectionHeaderActionHits(sec git.SCMSection, width int) (rightText string, hits []sectionActionHit) {
	switch sec {
	case git.SectionStaged:
		const btn = "(-)"
		rightText = " " + btn + " "
		bw := textenc.Width(btn)
		startX := width - 1 - bw
		if startX >= 0 {
			hits = []sectionActionHit{{label: btn, startX: startX, endX: startX + bw, kind: ActionUnstage}}
		}
	case git.SectionChanges:
		const stageBtn = "(+)"
		const discardBtn = "(discard)"
		rightText = " " + stageBtn + " " + discardBtn + " "
		dw := textenc.Width(discardBtn)
		sw := textenc.Width(stageBtn)
		dStart := width - 1 - dw
		sStart := dStart - 1 - sw
		if sStart >= 0 {
			hits = []sectionActionHit{
				{label: stageBtn, startX: sStart, endX: sStart + sw, kind: ActionStage},
				{label: discardBtn, startX: dStart, endX: dStart + dw, kind: ActionDiscard},
			}
		}
	default:
		// SectionMerge has no (-) or (discard) button (SPEC §7.1, Task 3.5).
	}
	return rightText, hits
}

// HandleClick processes a left mouse click at local coordinates inside the SCM sidebar.
func (m Model) HandleClick(localX, localY, width, viewportH int, icons theme.IconSet) (Model, Action) {
	// Row 0: Header ("ソース管理" + view-toggle + refresh icon at right)
	if localY == 0 {
		hl := m.headerButtonsLayout(width, icons)
		if localX >= hl.refreshX && localX < hl.refreshX+hl.refreshW {
			return m, Action{Kind: ActionReload}
		}
		if localX >= hl.toggleX && localX < hl.toggleX+hl.toggleW {
			m.ToggleViewMode(viewportH)
			return m, Action{}
		}
		return m, Action{}
	}

	// Row 1: Branch row
	if localY == 1 {
		return m, Action{}
	}

	// Row 2+: List/tree rows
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
		_, hits := sectionHeaderActionHits(row.Section, width)
		for _, hit := range hits {
			if localX >= hit.startX && localX < hit.endX {
				items := m.sectionItems(row.Section)
				if len(items) == 0 {
					return m, Action{}
				}
				return m, Action{Kind: hit.kind, Items: items, Section: row.Section, All: true}
			}
		}
		m.Collapsed[row.Section] = !m.Collapsed[row.Section]
		m.rebuildRows()
		m.clamp(viewportH)
		return m, Action{}
	}

	if row.Kind == RowFolder {
		fk := FolderCollapseKey(row.Section, row.FolderPath)
		m.CollapsedFolders[fk] = !m.CollapsedFolders[fk]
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
	lead, text := branchParts(b, icons)
	return lead + text
}

// branchParts splits the branch line into its icon and its text.
func branchParts(b git.BranchInfo, icons theme.IconSet) (lead, text string) {
	name := b.DisplayName()
	if name == "" {
		return "", ""
	}
	if icons.Branch != "" {
		lead = icons.Branch + " "
	}
	var out strings.Builder
	out.WriteString(name)
	if b.HasUpstream {
		aheadSym, behindSym := "+", "-"
		if icons.Mode == "nerd" {
			aheadSym, behindSym = icons.Ahead, icons.Behind
		}
		fmt.Fprintf(&out, "  %s%d %s%d", aheadSym, b.Ahead, behindSym, b.Behind)
	}
	return lead, out.String()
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

	// Row 0: Header ("ソース管理" + view toggle + refresh icon)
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
	actions := " " + m.headerViewIcon(icons) + " " + icons.Refresh + " "
	actW := textenc.Width(actions)
	if actW >= width {
		return th.Render(textenc.FitWidth(title, width), th.Fg, th.SidebarBg, true)
	}
	left := textenc.FitWidth(title, width-actW)
	return th.Render(left+actions, th.Fg, th.SidebarBg, true)
}

// sectionParts splits a section header into its fold marker and its title.
func (m Model) sectionParts(row Row, icons theme.IconSet) (lead, title string) {
	chev := icons.ChevronOpen
	if m.Collapsed[row.Section] {
		chev = icons.ChevronShut
	}
	return " " + chev + " ", row.Title
}

// sectionTail returns the item count and the buttons at the right edge of a
// section header, or two empty strings when they do not fit.
func sectionTail(row Row, width int) (count, actions string) {
	count = " " + strconv.Itoa(row.Count)
	actions, _ = sectionHeaderActionHits(row.Section, width)
	if actions == "" {
		count += " "
	}
	if textenc.Width(count)+textenc.Width(actions) >= width {
		return "", ""
	}
	return count, actions
}

// folderParts splits a folder row into its decoration and its name.
func (m Model) folderParts(row Row, icons theme.IconSet) (lead, label string) {
	chev, folderIcon := icons.ChevronOpen, icons.FolderOpen
	if m.CollapsedFolders[FolderCollapseKey(row.Section, row.FolderPath)] {
		chev, folderIcon = icons.ChevronShut, icons.FolderShut
	}
	lead = strings.Repeat("  ", row.Depth+1) + chev + " "
	if folderIcon != "" {
		lead += folderIcon + " "
	}
	return lead, textenc.SanitizeSingleLine(row.FolderLabel)
}

// itemParts holds the pieces of a file row, left to right.
type itemParts struct {
	prefix string
	name   string
	dir    string // with its leading gap; "" when hidden for lack of room
	badge  string // "" when the row is too narrow for it
}

func (m Model) itemParts(row Row, width int) itemParts {
	it := row.Item
	p := itemParts{
		prefix: "    ",
		name:   textenc.SanitizeSingleLine(path.Base(it.NFCPath)),
		badge:  " " + it.Status.Letter() + " ",
	}
	if m.ViewMode == ViewModeTree {
		p.prefix = strings.Repeat("  ", row.Depth+2)
	}
	if it.Status == git.StatusRenamed && it.NFCOldPath != "" {
		p.name += " ← " + textenc.SanitizeSingleLine(path.Base(it.NFCOldPath))
	}
	if it.IsDirEntry {
		p.name += "/"
	}
	avail := width - textenc.Width(p.badge)
	if avail <= 0 {
		p.badge = ""
		return p
	}
	if d := path.Dir(it.NFCPath); m.ViewMode != ViewModeTree && d != "." && d != "/" &&
		textenc.Width(p.prefix)+textenc.Width(p.name)+2 < avail {
		p.dir = "  " + textenc.SanitizeSingleLine(d)
	}
	return p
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
		fg := th.Fg
		if selected && focused {
			fg = th.ListActiveSelectionFg
		}
		lead, title := m.sectionParts(row, icons)
		count, actions := sectionTail(row, width)
		left := textenc.FitWidth(lead+title, width-textenc.Width(count)-textenc.Width(actions))
		if actions == "" {
			return th.Render(left+count, fg, bg, true)
		}
		return th.Render(left+count, fg, bg, true) + th.Render(actions, th.MutedFg, bg, false)
	}

	if row.Kind == RowFolder {
		fg := th.Fg
		if selected && focused {
			fg = th.ListActiveSelectionFg
		}
		lead, label := m.folderParts(row, icons)
		return th.Render(textenc.FitWidth(lead+label, width), fg, bg, false)
	}

	// RowItem
	p := m.itemParts(row, width)
	if p.badge == "" {
		return th.Render(textenc.FitWidth(p.prefix+p.name, width), th.Fg, bg, false)
	}
	avail := width - textenc.Width(p.badge)
	badgeFg := th.GitColor(row.Item.Status.Letter())

	nameFg := th.Fg
	if selected && focused {
		nameFg = th.ListActiveSelectionFg
	}
	dirFg := th.MutedFg

	left := p.prefix + p.name
	var leftRendered string
	if p.dir == "" {
		leftRendered = th.Render(textenc.FitWidth(left, avail), nameFg, bg, false)
	} else {
		leftRendered = th.Render(left, nameFg, bg, false) +
			th.Render(textenc.FitWidth(p.dir, avail-textenc.Width(left)), dirFg, bg, false)
	}

	return leftRendered + th.Render(p.badge, badgeFg, bg, false)
}
