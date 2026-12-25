package explorer

import (
	"errors"
	"image/color"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/fstree"
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

const doubleClickThreshold = 400 * time.Millisecond

// ActionKind describes an outbound intent from the explorer to the parent app.
type ActionKind int

const (
	ActionNone ActionKind = iota
	ActionPreviewDebounce // schedule debounced auto-preview for Path
	ActionPreviewNow      // immediately preview Path, keeping focus in sidebar
	ActionOpenFile        // open Path and move focus to editor
	ActionStartFilter     // open the bottom filter input bar
	ActionReload          // trigger reload of expanded folders + current file
)

// Action communicates a requested workbench action from the explorer.
type Action struct {
	Kind ActionKind
	Path string
}

// Model holds UI state for the Explorer sidebar view.
type Model struct {
	Tree        *fstree.Tree
	Cursor      int
	Scroll      int
	HoverRow    int // -1 when none
	AutoPreview bool
	DimIgnored  bool
	HideIgnored bool
	Cat         i18n.Catalog
	Now         func() time.Time

	// Git decoration state (disabled when GitEnabled == false).
	GitEnabled       bool
	RootPrefixInRepo string // slash-separated path of Tree.Root relative to RepoRoot ("" if same)
	FileStatuses     map[string]git.FileStatus
	DirStatuses      map[string]git.FileStatus
	IgnoredByFolder  map[string]map[string]bool // folder absPath -> set of repo-relative NFC paths

	pendingSelectPath string
	lastClickRow      int
	lastClickAt       time.Time
}

// New creates an Explorer UI model wrapping an fstree.Tree.
func New(tree *fstree.Tree, autoPreview bool, initialFile string, cat i18n.Catalog) Model {
	m := Model{
		Tree:              tree,
		HoverRow:          -1,
		AutoPreview:       autoPreview,
		DimIgnored:        true,
		HideIgnored:       tree.Opts.HideIgnored,
		IgnoredByFolder:   make(map[string]map[string]bool),
		Cat:               cat,
		Now:               time.Now,
		pendingSelectPath: initialFile,
		lastClickRow:      -1,
	}
	return m
}

// SetGitEnabled configures whether git decorations and gitignore state are active.
func (m *Model) SetGitEnabled(enabled bool, rootPrefixInRepo string) {
	m.GitEnabled = enabled
	m.RootPrefixInRepo = strings.Trim(filepath.ToSlash(rootPrefixInRepo), "/")
	if !enabled {
		m.FileStatuses = nil
		m.DirStatuses = nil
		m.IgnoredByFolder = make(map[string]map[string]bool)
		if m.Tree != nil {
			m.Tree.IsIgnored = nil
			m.Tree.RebuildVisible()
		}
		return
	}
	m.syncTreeIgnorePredicate()
}

// SetGitStatus updates the precomputed git status maps for O(1) row lookups.
func (m *Model) SetGitStatus(derived git.DerivedStatus) {
	if !m.GitEnabled {
		return
	}
	m.FileStatuses = derived.FileStatuses
	m.DirStatuses = derived.DirStatuses
}

// SetFolderIgnored records the gitignore check result for folderAbs and refreshes visible rows.
func (m *Model) SetFolderIgnored(folderAbs string, ignoredSet map[string]bool, viewportH int) {
	if !m.GitEnabled {
		return
	}
	if m.IgnoredByFolder == nil {
		m.IgnoredByFolder = make(map[string]map[string]bool)
	}
	m.IgnoredByFolder[folderAbs] = ignoredSet
	m.syncTreeIgnorePredicate()
	if m.Tree != nil && m.HideIgnored {
		m.Tree.RebuildVisible()
		m.clamp(viewportH)
	}
}

// ClearIgnoredCache drops all cached folder ignore sets (e.g., when .gitignore changes).
func (m *Model) ClearIgnoredCache(viewportH int) {
	m.IgnoredByFolder = make(map[string]map[string]bool)
	m.syncTreeIgnorePredicate()
	if m.Tree != nil && m.HideIgnored {
		m.Tree.RebuildVisible()
		m.clamp(viewportH)
	}
}

// ToggleHideIgnored toggles between dimming and hiding gitignored entries ('I' key, SPEC §6.3).
func (m *Model) ToggleHideIgnored(viewportH int) {
	if !m.GitEnabled {
		return
	}
	m.HideIgnored = !m.HideIgnored
	if !m.HideIgnored {
		m.DimIgnored = true
	}
	m.syncTreeIgnorePredicate()
	if m.Tree != nil {
		m.Tree.SetHideIgnored(m.HideIgnored)
		m.clamp(viewportH)
	}
}

func (m *Model) syncTreeIgnorePredicate() {
	if m.Tree == nil {
		return
	}
	if !m.GitEnabled {
		m.Tree.IsIgnored = nil
		return
	}
	ignoredByFolder := m.IgnoredByFolder
	rootPath := m.Tree.Root.Path
	rootPrefix := m.RootPrefixInRepo
	m.Tree.IsIgnored = func(absPath string) bool {
		return isIgnoredPath(absPath, rootPath, rootPrefix, ignoredByFolder)
	}
}

func isIgnoredPath(absPath, rootPath, rootPrefix string, ignoredByFolder map[string]map[string]bool) bool {
	if len(ignoredByFolder) == 0 {
		return false
	}
	cur := absPath
	for {
		parent := filepath.Dir(cur)
		if set, ok := ignoredByFolder[parent]; ok && len(set) > 0 {
			relNFC := absToRepoNFC(cur, rootPath, rootPrefix)
			if set[relNFC] {
				return true
			}
		}
		if parent == rootPath || parent == cur {
			break
		}
		cur = parent
	}
	return false
}

// AbsToRepoNFC converts an absolute path under Tree.Root to a repo-relative NFC slash path.
func (m Model) AbsToRepoNFC(absPath string) string {
	if m.Tree == nil || m.Tree.Root == nil {
		return ""
	}
	return absToRepoNFC(absPath, m.Tree.Root.Path, m.RootPrefixInRepo)
}

func absToRepoNFC(absPath, rootPath, rootPrefix string) string {
	rel, err := filepath.Rel(rootPath, absPath)
	if err != nil {
		return ""
	}
	relSlash := filepath.ToSlash(rel)
	if relSlash == "." {
		return textenc.NormalizeNFC(rootPrefix)
	}
	if rootPrefix != "" {
		relSlash = path.Join(rootPrefix, relSlash)
	}
	return textenc.NormalizeNFC(relSlash)
}

func (m Model) clock() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// SelectedRow returns the currently highlighted visible row, if any.
func (m Model) SelectedRow() (fstree.Row, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Tree.Visible) {
		return fstree.Row{}, false
	}
	return m.Tree.Visible[m.Cursor], true
}

// SelectPath moves the cursor to the visible row matching path, if found.
func (m *Model) SelectPath(path string, viewportH int) bool {
	if path == "" {
		return false
	}
	for i, r := range m.Tree.Visible {
		if r.Kind == fstree.RowNode && r.Node != nil && r.Node.Path == path {
			m.Cursor = i
			m.ensureVisible(viewportH)
			return true
		}
	}
	return false
}

// StepReveal expands ancestor folders from the tree root down to targetPath,
// loading one unloaded directory per call, and selects targetPath once visible.
// Returns (done=true, nil) when targetPath is selected, outside the root, or missing.
// Returns (done=false, cmd) when waiting for an async directory load.
func (m *Model) StepReveal(targetPath string, viewportH int) (bool, tea.Cmd) {
	if targetPath == "" || m.Tree == nil || m.Tree.Root == nil {
		return true, nil
	}
	rel, err := filepath.Rel(m.Tree.Root.Path, targetPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return true, nil
	}

	m.Tree.Root.Expanded = true
	if !m.Tree.Root.Loaded {
		if !m.Tree.Root.Loading {
			return false, m.Tree.LoadRootCmd()
		}
		return false, nil
	}

	dirRel := filepath.Dir(rel)
	if dirRel != "." {
		parts := strings.Split(filepath.ToSlash(dirRel), "/")
		cur := m.Tree.Root
		curPath := m.Tree.Root.Path
		for _, seg := range parts {
			curPath = filepath.Join(curPath, seg)
			var next *fstree.Node
			for _, c := range cur.Children {
				if c.Path == curPath || c.RawName == seg {
					next = c
					break
				}
			}
			if next == nil || !next.IsDir {
				return true, nil
			}
			next.Expanded = true
			if !next.Loaded {
				if !next.Loading {
					next.Loading = true
					m.Tree.RebuildVisible()
					return false, fstree.LoadDirCmd(next.Path, m.Tree.Gen)
				}
				return false, nil
			}
			cur = next
		}
	}

	m.Tree.RebuildVisible()
	m.SelectPath(targetPath, viewportH)
	return true, nil
}

// ApplyDirLoaded updates the underlying tree and resolves any pending initial file selection.
func (m Model) ApplyDirLoaded(msg fstree.DirLoadedMsg, viewportH int) (Model, bool) {
	applied := m.Tree.ApplyDirLoaded(msg)
	if !applied {
		return m, false
	}
	if m.pendingSelectPath != "" && m.SelectPath(m.pendingSelectPath, viewportH) {
		m.pendingSelectPath = ""
	}
	m.clamp(viewportH)
	return m, true
}

// SetFilter updates the tree filter and clamps selection.
func (m Model) SetFilter(query string, viewportH int) Model {
	m.Tree.SetFilter(query)
	m.Cursor = 0
	m.Scroll = 0
	m.clamp(viewportH)
	return m
}

// SetHover updates the hovered tree row from a local sidebar Y coordinate.
func (m Model) SetHover(localY int) Model {
	idx := localY - 2 + m.Scroll
	if localY < 2 || idx < 0 || idx >= len(m.Tree.Visible) {
		m.HoverRow = -1
		return m
	}
	m.HoverRow = idx
	return m
}

// ClearHover clears any active hover state.
func (m Model) ClearHover() Model {
	m.HoverRow = -1
	return m
}

// ScrollWheel scrolls the tree list by delta rows without moving focus.
func (m Model) ScrollWheel(delta, viewportH int) Model {
	m.Scroll += delta
	m.clampScroll(viewportH)
	return m
}

// HandleKey processes a key press when the explorer has focus.
func (m Model) HandleKey(key string, viewportH int) (Model, tea.Cmd, Action) {
	prevCursor := m.Cursor
	n := len(m.Tree.Visible)

	switch key {
	case "j", "down":
		if m.Cursor < n-1 {
			m.Cursor++
		}
		m.ensureVisible(viewportH)
		return m, nil, m.autoPreviewAction(prevCursor)

	case "k", "up":
		if m.Cursor > 0 {
			m.Cursor--
		}
		m.ensureVisible(viewportH)
		return m, nil, m.autoPreviewAction(prevCursor)

	case "g", "home":
		m.Cursor = 0
		m.ensureVisible(viewportH)
		return m, nil, m.autoPreviewAction(prevCursor)

	case "G", "end":
		if n > 0 {
			m.Cursor = n - 1
		}
		m.ensureVisible(viewportH)
		return m, nil, m.autoPreviewAction(prevCursor)

	case "ctrl+d":
		step := max(viewportH/2, 1)
		m.Cursor = min(m.Cursor+step, max(n-1, 0))
		m.ensureVisible(viewportH)
		return m, nil, m.autoPreviewAction(prevCursor)

	case "ctrl+u":
		step := max(viewportH/2, 1)
		m.Cursor = max(m.Cursor-step, 0)
		m.ensureVisible(viewportH)
		return m, nil, m.autoPreviewAction(prevCursor)

	case "pgdown":
		step := max(viewportH, 1)
		m.Cursor = min(m.Cursor+step, max(n-1, 0))
		m.ensureVisible(viewportH)
		return m, nil, m.autoPreviewAction(prevCursor)

	case "pgup":
		step := max(viewportH, 1)
		m.Cursor = max(m.Cursor-step, 0)
		m.ensureVisible(viewportH)
		return m, nil, m.autoPreviewAction(prevCursor)

	case "l", "right":
		row, ok := m.SelectedRow()
		if !ok || row.Kind != fstree.RowNode || row.Node == nil {
			return m, nil, Action{}
		}
		if row.Node.IsDir {
			if !row.Node.Expanded {
				cmd := m.Tree.ExpandRow(row)
				m.clamp(viewportH)
				return m, cmd, Action{}
			}
			// Already expanded: move to first child if present.
			if m.Cursor+1 < len(m.Tree.Visible) && m.Tree.Visible[m.Cursor+1].Depth > row.Depth {
				m.Cursor++
				m.ensureVisible(viewportH)
				return m, nil, m.autoPreviewAction(prevCursor)
			}
			return m, nil, Action{}
		}
		return m, nil, Action{Kind: ActionPreviewNow, Path: row.Node.Path}

	case "h", "left":
		row, ok := m.SelectedRow()
		if !ok {
			return m, nil, Action{}
		}
		if row.Kind == fstree.RowNode && row.Node != nil && row.Node.IsDir && row.Node.Expanded {
			m.Tree.CollapseRow(row)
			m.clamp(viewportH)
			return m, nil, Action{}
		}
		// Move to parent folder row.
		if parentIdx := m.findParentRow(m.Cursor); parentIdx >= 0 {
			m.Cursor = parentIdx
			m.ensureVisible(viewportH)
		}
		return m, nil, Action{}

	case "enter":
		row, ok := m.SelectedRow()
		if !ok || row.Kind != fstree.RowNode || row.Node == nil {
			return m, nil, Action{}
		}
		if row.Node.IsDir {
			cmd := m.Tree.ToggleRow(row)
			m.clamp(viewportH)
			return m, cmd, Action{}
		}
		return m, nil, Action{Kind: ActionOpenFile, Path: row.Node.Path}

	case "space", " ":
		row, ok := m.SelectedRow()
		if !ok || row.Kind != fstree.RowNode || row.Node == nil {
			return m, nil, Action{}
		}
		if row.Node.IsDir {
			cmd := m.Tree.ToggleRow(row)
			m.clamp(viewportH)
			return m, cmd, Action{}
		}
		return m, nil, Action{Kind: ActionPreviewNow, Path: row.Node.Path}

	case ".":
		m.Tree.ToggleHidden()
		m.clamp(viewportH)
		return m, nil, Action{}

	case "I":
		m.ToggleHideIgnored(viewportH)
		return m, nil, Action{}

	case "C":
		m.Tree.CollapseAll()
		m.clamp(viewportH)
		return m, nil, Action{}

	case "/":
		return m, nil, Action{Kind: ActionStartFilter}
	}

	return m, nil, Action{}
}

// headerActionLayout computes the 0-based start X column and width of the two
// header action icons ("collapse all" and "refresh") for a sidebar of width w.
func headerActionLayout(w int, icons theme.IconSet) (collapseX, collapseW, refreshX, refreshW int) {
	cw := textenc.Width(icons.CollapseAll)
	rw := textenc.Width(icons.Refresh)
	// Format at right end: " " + collapse + " " + refresh + " "
	rx := w - 1 - rw
	cx := rx - 1 - cw
	return cx, cw, rx, rw
}

// HandleClick processes a left mouse click at local coordinates (localX, localY)
// inside the Explorer sidebar.
func (m Model) HandleClick(localX, localY, width, viewportH int, icons theme.IconSet) (Model, tea.Cmd, Action) {
	// Row 0: Header action icons.
	if localY == 0 {
		cx, cw, rx, rw := headerActionLayout(width, icons)
		if localX >= cx && localX < cx+cw {
			m.Tree.CollapseAll()
			m.clamp(viewportH)
			return m, nil, Action{}
		}
		if localX >= rx && localX < rx+rw {
			return m, nil, Action{Kind: ActionReload}
		}
		return m, nil, Action{}
	}

	// Row 1: Root folder fold toggle.
	if localY == 1 {
		m.Tree.Root.Expanded = !m.Tree.Root.Expanded
		m.Tree.RebuildVisible()
		m.clamp(viewportH)
		return m, nil, Action{}
	}

	// Row 2+: Tree rows.
	idx := localY - 2 + m.Scroll
	if idx < 0 || idx >= len(m.Tree.Visible) {
		return m, nil, Action{}
	}
	m.Cursor = idx
	m.ensureVisible(viewportH)
	row := m.Tree.Visible[idx]
	if row.Kind != fstree.RowNode || row.Node == nil {
		return m, nil, Action{}
	}

	now := m.clock()
	isDouble := m.lastClickRow == idx && !m.lastClickAt.IsZero() && now.Sub(m.lastClickAt) <= doubleClickThreshold
	m.lastClickRow = idx
	m.lastClickAt = now

	if row.Node.IsDir {
		cmd := m.Tree.ToggleRow(row)
		m.clamp(viewportH)
		return m, cmd, Action{}
	}

	if isDouble {
		m.lastClickRow = -1
		return m, nil, Action{Kind: ActionOpenFile, Path: row.Node.Path}
	}
	return m, nil, Action{Kind: ActionPreviewNow, Path: row.Node.Path}
}

func (m Model) autoPreviewAction(prevCursor int) Action {
	if !m.AutoPreview || m.Cursor == prevCursor {
		return Action{}
	}
	row, ok := m.SelectedRow()
	if !ok || row.Kind != fstree.RowNode || row.Node == nil || row.Node.IsDir {
		return Action{}
	}
	return Action{Kind: ActionPreviewDebounce, Path: row.Node.Path}
}

func (m Model) findParentRow(idx int) int {
	if idx <= 0 || idx >= len(m.Tree.Visible) {
		return -1
	}
	curDepth := m.Tree.Visible[idx].Depth
	if curDepth == 0 {
		return -1
	}
	for i := idx - 1; i >= 0; i-- {
		if m.Tree.Visible[i].Depth < curDepth {
			return i
		}
	}
	return -1
}

func (m *Model) clamp(viewportH int) {
	n := len(m.Tree.Visible)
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
	maxScroll := len(m.Tree.Visible) - viewportH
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

// TreeViewportHeight returns how many rows are available for tree items inside
// a sidebar of total height h (subtracting header, root row, and optional filter row).
func TreeViewportHeight(sidebarH int, filterActive bool) int {
	h := sidebarH - 2
	if filterActive {
		h--
	}
	if h < 0 {
		return 0
	}
	return h
}

// View renders the Explorer sidebar into width x height cells.
// If filterRow is non-empty, it is rendered on the bottom row of the sidebar.
func (m Model) View(width, height int, focused bool, hoverEnabled bool, filterRow string, th theme.Theme, icons theme.IconSet) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := make([]string, height)
	blank := th.Render(strings.Repeat(" ", width), th.Fg, th.SidebarBg, false)
	for i := range lines {
		lines[i] = blank
	}

	// Row 0: Header ("エクスプローラー" + right-aligned action icons)
	lines[0] = m.renderHeader(width, th, icons)

	// Row 1: Uppercase root folder row
	if height >= 2 {
		lead, rootName := m.rootParts(icons)
		rootText := textenc.FitWidth(lead+rootName, width)
		lines[1] = th.Render(rootText, th.Fg, th.SidebarBg, true)
	}

	filterActive := filterRow != ""
	treeH := TreeViewportHeight(height, filterActive)

	if treeH > 0 {
		if m.Tree.Root.Expanded && m.Tree.IsEmpty() && m.Tree.Filter == "" {
			emptyMsg := textenc.FitWidth("  "+m.Cat.T(i18n.KeyExplorerEmpty), width)
			lines[2] = th.Render(emptyMsg, th.MutedFg, th.SidebarBg, false)
		} else {
			start := m.Scroll
			if start < 0 {
				start = 0
			}
			end := start + treeH
			if end > len(m.Tree.Visible) {
				end = len(m.Tree.Visible)
			}
			for i := start; i < end; i++ {
				rowIdx := 2 + (i - start)
				lines[rowIdx] = m.renderRow(i, m.Tree.Visible[i], width, focused, hoverEnabled, th, icons)
			}
		}
	}

	if filterActive && height >= 3 {
		lines[height-1] = filterRow
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderHeader(width int, th theme.Theme, icons theme.IconSet) string {
	title := " " + m.Cat.T(i18n.KeyExplorerTitle)
	actions := " " + icons.CollapseAll + " " + icons.Refresh + " "
	actW := textenc.Width(actions)
	if actW >= width {
		return th.Render(textenc.FitWidth(title, width), th.Fg, th.SidebarBg, true)
	}
	leftW := width - actW
	left := textenc.FitWidth(title, leftW)
	return th.Render(left+actions, th.Fg, th.SidebarBg, true)
}

func (m Model) rowGitStatus(row fstree.Row) (status git.FileStatus, ignored bool) {
	if !m.GitEnabled || row.Kind != fstree.RowNode || row.Node == nil {
		return git.StatusNone, false
	}
	if row.Node.IsDir {
		best := git.StatusNone
		for _, n := range row.Chain {
			nfc := m.AbsToRepoNFC(n.Path)
			if st, ok := m.DirStatuses[nfc]; ok {
				best = git.HigherPriority(best, st)
			}
			if st, ok := m.FileStatuses[nfc]; ok {
				best = git.HigherPriority(best, st)
			}
		}
		if best == git.StatusNone || best == git.StatusIgnored {
			if isIgnoredPath(row.Node.Path, m.Tree.Root.Path, m.RootPrefixInRepo, m.IgnoredByFolder) {
				return git.StatusNone, true
			}
		}
		if best == git.StatusIgnored {
			return git.StatusNone, true
		}
		return best, false
	}

	nfc := m.AbsToRepoNFC(row.Node.Path)
	if st, ok := m.FileStatuses[nfc]; ok && st != git.StatusNone && st != git.StatusIgnored {
		return st, false
	}
	if isIgnoredPath(row.Node.Path, m.Tree.Root.Path, m.RootPrefixInRepo, m.IgnoredByFolder) {
		return git.StatusNone, true
	}
	return git.StatusNone, false
}

func gitStatusColor(th theme.Theme, st git.FileStatus) color.Color {
	if letter := st.Letter(); letter != "" {
		return th.GitColor(letter)
	}
	if st == git.StatusIgnored {
		return th.GitIgnoredFg
	}
	return th.Fg
}

// rootParts splits the root folder row into its decoration and its name.
func (m Model) rootParts(icons theme.IconSet) (lead, name string) {
	chev := icons.ChevronShut
	if m.Tree.Root.Expanded {
		chev = icons.ChevronOpen
	}
	return " " + chev + " ", strings.ToUpper(textenc.SanitizeSingleLine(m.Tree.Root.Name))
}

// rowParts splits a row into the decoration before its text, the text itself, and
// the decoration after it.
func (m Model) rowParts(row fstree.Row, icons theme.IconSet) (lead, label, tail string) {
	indent := " " + strings.Repeat(" ", row.Depth*2)
	switch row.Kind {
	case fstree.RowLoading:
		return indent + "  " + icons.Loading, "", ""
	case fstree.RowError:
		return indent + "  ", m.Cat.Tf(i18n.KeyExplorerUnreadable, formatReadErr(row.Err)), ""
	default:
		var prefix string
		if row.Node.IsDir {
			chev := icons.ChevronShut
			if row.Node.Expanded {
				chev = icons.ChevronOpen
			}
			prefix = chev + " "
			folderIcon := icons.FolderShut
			if row.Node.Expanded {
				folderIcon = icons.FolderOpen
			}
			if folderIcon != "" {
				prefix += folderIcon + " "
			}
		} else {
			prefix = "  "
			if fi := icons.FileIcon(row.Node.Name); fi != "" {
				prefix += fi + " "
			}
		}
		if row.Node.IsSymlink {
			tail = " " + icons.Symlink
		}
		return indent + prefix, textenc.SanitizeSingleLine(row.Label), tail
	}
}

// rowBadge returns the git status marker drawn at the right edge of a row, with
// its padding, or "".
func (m Model) rowBadge(row fstree.Row, icons theme.IconSet) string {
	badge := ""
	if st, _ := m.rowGitStatus(row); st != git.StatusNone {
		badge = st.Letter()
		if row.Node.IsDir {
			badge = icons.Dot
		}
	}
	if badge == "" {
		return ""
	}
	return " " + badge + " "
}

func (m Model) renderRow(idx int, row fstree.Row, width int, focused, hoverEnabled bool, th theme.Theme, icons theme.IconSet) string {
	lead, label, tail := m.rowParts(row, icons)
	text := lead + label + tail
	fg := th.Fg
	bg := th.SidebarBg
	var badgeFg color.Color
	hasGitColor := false

	switch row.Kind {
	case fstree.RowLoading, fstree.RowError:
		fg = th.MutedFg
	default:
		if m.GitEnabled {
			st, ignored := m.rowGitStatus(row)
			if st != git.StatusNone {
				fg = gitStatusColor(th, st)
				badgeFg = fg
				hasGitColor = true
			} else if ignored && m.DimIgnored {
				fg = th.GitIgnoredFg
				hasGitColor = true
			}
		}
	}

	if idx == m.Cursor {
		if focused {
			bg = th.ListActiveSelectionBg
			if !hasGitColor {
				fg = th.ListActiveSelectionFg
			}
		} else {
			bg = th.ListInactiveSelectionBg
		}
	} else if hoverEnabled && idx == m.HoverRow {
		bg = th.ListHoverBg
	}

	badgeSuffix := m.rowBadge(row, icons)
	badgeW := textenc.Width(badgeSuffix)
	if badgeW == 0 || badgeW >= width {
		return th.Render(textenc.FitWidth(text, width), fg, bg, false)
	}
	leftW := width - badgeW
	leftPart := textenc.FitWidth(text, leftW)
	return th.Render(leftPart, fg, bg, false) + th.Render(badgeSuffix, badgeFg, bg, false)
}

func formatReadErr(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, os.ErrPermission) {
		return "permission denied"
	}
	return textenc.SanitizeSingleLine(err.Error())
}
