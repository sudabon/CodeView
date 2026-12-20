package tabs

import (
	"path/filepath"
	"strings"

	"github.com/sudabon/codeview/internal/editor/diffview"
	"github.com/sudabon/codeview/internal/editor/viewer"
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

// DefaultMaxTabs is the default maximum number of open tabs (SPEC §8.1).
const DefaultMaxTabs = 12

// TabKind distinguishes file tabs from future diff tabs.
type TabKind int

const (
	TabFile TabKind = iota
	TabDiff
)

// Tab represents a single open editor tab and its per-tab document/view state.
type Tab struct {
	ID        uint64
	Kind      TabKind
	Preview   bool
	Path      string
	GitStatus git.FileStatus
	Deleted   bool
	Viewer    viewer.Model
	Diff      diffview.Model
}

// Title returns the sanitized, NFC-normalized display title for the tab.
func (t Tab) Title() string {
	var base string
	if t.Kind == TabDiff {
		base = t.Diff.TabName
		if base == "" {
			base = diffview.FormatTabTitle(t.Diff.Spec)
		}
	} else if t.Viewer.HasDocument() {
		base = t.Viewer.TabTitle()
	} else if t.Path != "" {
		base = textenc.SanitizeSingleLine(textenc.NormalizeNFC(filepath.Base(t.Path)))
	}
	if t.Kind == TabFile && t.Deleted && base != "" {
		base += " " + i18n.T(i18n.KeyTabDeletedSuffix)
	}
	return base
}

// DisplayLabel returns Title plus any git status letter (e.g. "model.go M").
func (t Tab) DisplayLabel() string {
	title := t.Title()
	if letter := t.GitStatus.Letter(); letter != "" && title != "" {
		return title + " " + letter
	}
	return title
}

// HitKind describes what element of the tab bar was clicked.
type HitKind int

const (
	HitNone HitKind = iota
	HitTab
	HitClose
	HitScrollLeft
	HitScrollRight
)

// HitResult identifies the element under an X column in the tab bar.
type HitResult struct {
	Kind     HitKind
	TabIndex int // valid when Kind is HitTab or HitClose
}

// Model owns the ordered list of tabs, active index, MRU order, and horizontal scroll state.
type Model struct {
	Tabs         []Tab
	ActiveIdx    int
	MaxTabs      int
	ScrollOffset int // first visible tab index when overflowing

	mru     []uint64 // tab IDs ordered from most-recently-used (index 0) to least
	nextID  uint64
	nextGen uint64
}

// New constructs an empty tab strip with the given maximum tab limit.
func New(maxTabs int) Model {
	if maxTabs <= 0 {
		maxTabs = DefaultMaxTabs
	}
	return Model{
		ActiveIdx: -1,
		MaxTabs:   maxTabs,
	}
}

// Len returns the number of open tabs.
func (m Model) Len() int {
	return len(m.Tabs)
}

// Active returns a pointer to the active tab, or nil if no tabs are open.
func (m *Model) Active() *Tab {
	if m.ActiveIdx < 0 || m.ActiveIdx >= len(m.Tabs) {
		return nil
	}
	return &m.Tabs[m.ActiveIdx]
}

// ActiveTab returns a value copy of the active tab and true, or zero value and false.
func (m Model) ActiveTab() (Tab, bool) {
	if m.ActiveIdx < 0 || m.ActiveIdx >= len(m.Tabs) {
		return Tab{}, false
	}
	return m.Tabs[m.ActiveIdx], true
}

// NextGen allocates a globally unique load generation across all tabs.
func (m *Model) NextGen() uint64 {
	m.nextGen++
	return m.nextGen
}

// FindFile returns the index of an existing file tab for absPath, or -1.
func (m Model) FindFile(absPath string) int {
	for i, t := range m.Tabs {
		if t.Kind == TabFile && t.Path == absPath {
			return i
		}
	}
	return -1
}

// FindDiff returns the index of an existing diff tab matching spec.Key(), or -1.
func (m Model) FindDiff(spec git.DiffSpec) int {
	key := spec.Key()
	for i, t := range m.Tabs {
		if t.Kind == TabDiff && t.Diff.Spec.Key() == key {
			return i
		}
	}
	return -1
}

// OpenDiffPreview opens a diff tab in preview mode, replacing any existing preview tab
// (whether file or diff) or activating an already-open matching diff tab.
func (m *Model) OpenDiffPreview(spec git.DiffSpec, absPath, relPath string, newDiff func() diffview.Model) (int, bool, uint64) {
	if idx := m.FindDiff(spec); idx >= 0 {
		m.ActiveIdx = idx
		m.touchMRU(m.Tabs[idx].ID)
		if m.Tabs[idx].Diff.Parsed.Kind == diffview.DiffEmpty {
			gen := m.NextGen()
			m.Tabs[idx].Diff.Gen = gen
			return idx, true, gen
		}
		return idx, false, 0
	}

	if pidx := m.FindPreview(); pidx >= 0 {
		dv := newDiff()
		gen := m.NextGen()
		dv.Gen = gen
		m.Tabs[pidx].Kind = TabDiff
		m.Tabs[pidx].Path = absPath
		m.Tabs[pidx].Deleted = false
		m.Tabs[pidx].GitStatus = git.StatusNone
		m.Tabs[pidx].Viewer = viewer.Model{}
		m.Tabs[pidx].Diff = dv
		m.ActiveIdx = pidx
		m.touchMRU(m.Tabs[pidx].ID)
		return pidx, true, gen
	}

	m.nextID++
	dv := newDiff()
	gen := m.NextGen()
	dv.Gen = gen
	tab := Tab{
		ID:      m.nextID,
		Kind:    TabDiff,
		Preview: true,
		Path:    absPath,
		Diff:    dv,
	}
	m.Tabs = append(m.Tabs, tab)
	m.ActiveIdx = len(m.Tabs) - 1
	m.touchMRU(tab.ID)
	m.enforceLimit()
	return m.ActiveIdx, true, gen
}

// OpenDiffPinned opens a diff tab as pinned (promoting an existing preview diff tab if found).
func (m *Model) OpenDiffPinned(spec git.DiffSpec, absPath, relPath string, newDiff func() diffview.Model) (int, bool, uint64) {
	if idx := m.FindDiff(spec); idx >= 0 {
		m.Tabs[idx].Preview = false
		m.ActiveIdx = idx
		m.touchMRU(m.Tabs[idx].ID)
		if m.Tabs[idx].Diff.Parsed.Kind == diffview.DiffEmpty {
			gen := m.NextGen()
			m.Tabs[idx].Diff.Gen = gen
			return idx, true, gen
		}
		return idx, false, 0
	}

	m.nextID++
	dv := newDiff()
	gen := m.NextGen()
	dv.Gen = gen
	tab := Tab{
		ID:      m.nextID,
		Kind:    TabDiff,
		Preview: false,
		Path:    absPath,
		Diff:    dv,
	}
	m.Tabs = append(m.Tabs, tab)
	m.ActiveIdx = len(m.Tabs) - 1
	m.touchMRU(tab.ID)
	m.enforceLimit()
	return m.ActiveIdx, true, gen
}

// UpdateGitStatuses refreshes the GitStatus field on every open tab using lookup(absPath).
func (m *Model) UpdateGitStatuses(lookup func(absPath string) git.FileStatus) {
	for i := range m.Tabs {
		if lookup == nil {
			m.Tabs[i].GitStatus = git.StatusNone
			continue
		}
		m.Tabs[i].GitStatus = lookup(m.Tabs[i].Path)
	}
}

// FindPreview returns the index of the existing preview tab, or -1.
func (m Model) FindPreview() int {
	for i, t := range m.Tabs {
		if t.Preview {
			return i
		}
	}
	return -1
}

// OpenPreview opens absPath as a preview tab:
// - If already open in any tab, activates that tab without duplicating.
// - Else if a preview tab exists, replaces its contents in place.
// - Else appends a new preview tab and enforces MaxTabs.
// Returns (tabIndex, needLoad, loadGen).
func (m *Model) OpenPreview(absPath, relPath string, newViewer func() viewer.Model) (int, bool, uint64) {
	if idx := m.FindFile(absPath); idx >= 0 {
		m.ActiveIdx = idx
		m.touchMRU(m.Tabs[idx].ID)
		if !m.Tabs[idx].Viewer.HasDocument() {
			gen := m.NextGen()
			m.Tabs[idx].Viewer.Gen = gen
			return idx, true, gen
		}
		return idx, false, 0
	}

	if pidx := m.FindPreview(); pidx >= 0 {
		v := newViewer()
		v.Path = absPath
		v.RelPath = relPath
		gen := m.NextGen()
		v.Gen = gen
		m.Tabs[pidx].Kind = TabFile
		m.Tabs[pidx].Path = absPath
		m.Tabs[pidx].Deleted = false
		m.Tabs[pidx].GitStatus = git.StatusNone
		m.Tabs[pidx].Diff = diffview.Model{}
		m.Tabs[pidx].Viewer = v
		m.ActiveIdx = pidx
		m.touchMRU(m.Tabs[pidx].ID)
		return pidx, true, gen
	}

	m.nextID++
	v := newViewer()
	v.Path = absPath
	v.RelPath = relPath
	gen := m.NextGen()
	v.Gen = gen
	tab := Tab{
		ID:      m.nextID,
		Kind:    TabFile,
		Preview: true,
		Path:    absPath,
		Viewer:  v,
	}
	m.Tabs = append(m.Tabs, tab)
	m.ActiveIdx = len(m.Tabs) - 1
	m.touchMRU(tab.ID)
	m.enforceLimit()
	return m.ActiveIdx, true, gen
}

// OpenPinned opens absPath as a pinned (fixed) tab:
// - If already open as a preview tab, promotes it to pinned and activates it.
// - If already open as a pinned tab, activates it.
// - Else appends a new pinned tab and enforces MaxTabs (evicting LRU inactive pinned tab).
// Returns (tabIndex, needLoad, loadGen).
func (m *Model) OpenPinned(absPath, relPath string, newViewer func() viewer.Model) (int, bool, uint64) {
	if idx := m.FindFile(absPath); idx >= 0 {
		m.Tabs[idx].Preview = false
		m.ActiveIdx = idx
		m.touchMRU(m.Tabs[idx].ID)
		if !m.Tabs[idx].Viewer.HasDocument() {
			gen := m.NextGen()
			m.Tabs[idx].Viewer.Gen = gen
			return idx, true, gen
		}
		return idx, false, 0
	}

	m.nextID++
	v := newViewer()
	v.Path = absPath
	v.RelPath = relPath
	gen := m.NextGen()
	v.Gen = gen
	tab := Tab{
		ID:      m.nextID,
		Kind:    TabFile,
		Preview: false,
		Path:    absPath,
		Viewer:  v,
	}
	m.Tabs = append(m.Tabs, tab)
	m.ActiveIdx = len(m.Tabs) - 1
	m.touchMRU(tab.ID)
	m.enforceLimit()
	return m.ActiveIdx, true, gen
}

// PinActive converts the active preview tab into a pinned tab.
func (m *Model) PinActive() bool {
	if m.ActiveIdx < 0 || m.ActiveIdx >= len(m.Tabs) {
		return false
	}
	if !m.Tabs[m.ActiveIdx].Preview {
		return false
	}
	m.Tabs[m.ActiveIdx].Preview = false
	return true
}

// Select activates the tab at idx.
func (m *Model) Select(idx int) bool {
	if idx < 0 || idx >= len(m.Tabs) {
		return false
	}
	m.ActiveIdx = idx
	m.touchMRU(m.Tabs[idx].ID)
	return true
}

// Next switches to the next tab (wrapping around).
func (m *Model) Next() bool {
	if len(m.Tabs) <= 1 {
		return false
	}
	m.ActiveIdx = (m.ActiveIdx + 1) % len(m.Tabs)
	m.touchMRU(m.Tabs[m.ActiveIdx].ID)
	return true
}

// Prev switches to the previous tab (wrapping around).
func (m *Model) Prev() bool {
	if len(m.Tabs) <= 1 {
		return false
	}
	m.ActiveIdx--
	if m.ActiveIdx < 0 {
		m.ActiveIdx = len(m.Tabs) - 1
	}
	m.touchMRU(m.Tabs[m.ActiveIdx].ID)
	return true
}

// CloseActive closes the currently active tab and activates the most recently used remaining tab.
func (m *Model) CloseActive() bool {
	return m.CloseIndex(m.ActiveIdx)
}

// CloseIndex closes the tab at idx. If it was active, the most recently used remaining
// tab becomes active; if it was inactive, the active tab remains unchanged.
func (m *Model) CloseIndex(idx int) bool {
	if idx < 0 || idx >= len(m.Tabs) {
		return false
	}
	closedID := m.Tabs[idx].ID
	wasActive := idx == m.ActiveIdx
	var prevActiveID uint64
	if !wasActive && m.ActiveIdx >= 0 && m.ActiveIdx < len(m.Tabs) {
		prevActiveID = m.Tabs[m.ActiveIdx].ID
	}

	m.Tabs = append(m.Tabs[:idx], m.Tabs[idx+1:]...)
	m.removeMRU(closedID)

	if len(m.Tabs) == 0 {
		m.ActiveIdx = -1
		m.ScrollOffset = 0
		return true
	}

	if wasActive {
		// Pick the most recently used remaining tab.
		nextIdx := -1
		for _, id := range m.mru {
			if i := m.indexByID(id); i >= 0 {
				nextIdx = i
				break
			}
		}
		if nextIdx < 0 {
			nextIdx = min(idx, len(m.Tabs)-1)
		}
		m.ActiveIdx = nextIdx
		m.touchMRU(m.Tabs[m.ActiveIdx].ID)
	} else {
		m.ActiveIdx = m.indexByID(prevActiveID)
	}

	if m.ScrollOffset >= len(m.Tabs) {
		m.ScrollOffset = max(len(m.Tabs)-1, 0)
	}
	return true
}

// ApplyFileLoaded delivers msg to whichever file tab owns the matching load generation.
// Returns (tabIndex, applied).
func (m *Model) ApplyFileLoaded(msg viewer.FileLoadedMsg) (int, bool) {
	for i := range m.Tabs {
		if m.Tabs[i].Kind == TabFile && m.Tabs[i].Viewer.Gen == msg.Gen {
			nextV, ok := m.Tabs[i].Viewer.ApplyLoaded(msg)
			if ok {
				m.Tabs[i].Viewer = nextV
				m.Tabs[i].Path = msg.Path
				return i, true
			}
		}
	}
	return -1, false
}

// ApplyHighlight delivers an asynchronous highlight result to every file tab whose
// HighlightKey matches msg.Key.
func (m *Model) ApplyHighlight(msg highlight.DoneMsg) bool {
	appliedAny := false
	for i := range m.Tabs {
		if m.Tabs[i].Kind != TabFile {
			continue
		}
		if nextV, ok := m.Tabs[i].Viewer.ApplyHighlight(msg); ok {
			m.Tabs[i].Viewer = nextV
			appliedAny = true
		}
	}
	return appliedAny
}

func (m *Model) enforceLimit() {
	limit := m.MaxTabs
	if limit <= 0 {
		limit = DefaultMaxTabs
	}
	for len(m.Tabs) > limit {
		evictIdx := m.findLRUEvictionCandidate()
		if evictIdx < 0 {
			break
		}
		m.CloseIndex(evictIdx)
	}
}

// findLRUEvictionCandidate finds the least-recently-used inactive pinned tab,
// falling back to the least-recently-used inactive tab if no pinned candidate exists.
func (m Model) findLRUEvictionCandidate() int {
	var activeID uint64
	if m.ActiveIdx >= 0 && m.ActiveIdx < len(m.Tabs) {
		activeID = m.Tabs[m.ActiveIdx].ID
	}
	// First pass: inactive pinned tabs from LRU end of MRU list.
	for i := len(m.mru) - 1; i >= 0; i-- {
		id := m.mru[i]
		if id == activeID {
			continue
		}
		if idx := m.indexByID(id); idx >= 0 && !m.Tabs[idx].Preview {
			return idx
		}
	}
	// Fallback: any inactive tab from LRU end.
	for i := len(m.mru) - 1; i >= 0; i-- {
		id := m.mru[i]
		if id == activeID {
			continue
		}
		if idx := m.indexByID(id); idx >= 0 {
			return idx
		}
	}
	return -1
}

func (m Model) indexByID(id uint64) int {
	for i, t := range m.Tabs {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func (m *Model) touchMRU(id uint64) {
	m.removeMRU(id)
	m.mru = append([]uint64{id}, m.mru...)
}

func (m *Model) removeMRU(id uint64) {
	for i, v := range m.mru {
		if v == id {
			m.mru = append(m.mru[:i], m.mru[i+1:]...)
			return
		}
	}
}

type renderedTabSlot struct {
	tabIdx    int
	startX    int
	endX      int // exclusive
	closeX    int // column of '×' (-1 if truncated away)
	titleText string
	showClose bool
}

type tabBarLayout struct {
	scrollOffset int
	hasLeft      bool
	hasRight     bool
	leftEndX     int // exclusive end of left indicator
	rightStartX  int // inclusive start of right indicator
	slots        []renderedTabSlot
}

const (
	leftIndicator  = "‹ "
	rightIndicator = " ›"
	tabSep         = "│"
)

func tabNaturalWidth(t Tab) int {
	// " " + displayLabel + " × "
	return 1 + textenc.Width(t.DisplayLabel()) + 3
}

// EnsureActiveVisible updates ScrollOffset so the active tab fits inside width.
func (m *Model) EnsureActiveVisible(width int) {
	lay := m.computeLayout(width)
	m.ScrollOffset = lay.scrollOffset
}

func (m Model) computeLayout(width int) tabBarLayout {
	lay := tabBarLayout{}
	if width <= 0 || len(m.Tabs) == 0 {
		return lay
	}

	// Check if all tabs fit without any overflow indicators.
	totalW := 0
	for i, t := range m.Tabs {
		if i > 0 {
			totalW += 1 // separator
		}
		totalW += tabNaturalWidth(t)
	}
	if totalW <= width {
		x := 0
		for i, t := range m.Tabs {
			if i > 0 {
				x++
			}
			w := tabNaturalWidth(t)
			lay.slots = append(lay.slots, renderedTabSlot{
				tabIdx:    i,
				startX:    x,
				endX:      x + w,
				closeX:    x + w - 2,
				titleText: t.DisplayLabel(),
				showClose: true,
			})
			x += w
		}
		return lay
	}

	// Overflow mode: ensure ActiveIdx is visible by adjusting start index.
	start := m.ScrollOffset
	if start < 0 {
		start = 0
	}
	if start >= len(m.Tabs) {
		start = len(m.Tabs) - 1
	}
	if m.ActiveIdx >= 0 && m.ActiveIdx < start {
		start = m.ActiveIdx
	}

	const indW = 2

	buildFrom := func(s int) (tabBarLayout, bool) {
		out := tabBarLayout{scrollOffset: s}
		avail := width
		x := 0
		if s > 0 {
			out.hasLeft = true
			out.leftEndX = indW
			x += indW
			avail -= indW
		}

		// Reserve space for right indicator optimistically if there might be tabs after.
		rightReserved := false
		remW := 0
		for i := s; i < len(m.Tabs); i++ {
			if i > s {
				remW++
			}
			remW += tabNaturalWidth(m.Tabs[i])
		}
		if remW > avail && avail > indW {
			rightReserved = true
			out.hasRight = true
			avail -= indW
			out.rightStartX = width - indW
		}

		activeSeen := false
		for i := s; i < len(m.Tabs); i++ {
			sepW := 0
			if len(out.slots) > 0 {
				sepW = 1
			}
			natW := tabNaturalWidth(m.Tabs[i])
			if sepW+natW <= avail {
				x += sepW
				avail -= sepW + natW
				out.slots = append(out.slots, renderedTabSlot{
					tabIdx:    i,
					startX:    x,
					endX:      x + natW,
					closeX:    x + natW - 2,
					titleText: m.Tabs[i].DisplayLabel(),
					showClose: true,
				})
				x += natW
				if i == m.ActiveIdx {
					activeSeen = true
				}
				continue
			}

			// First visible tab doesn't fit completely -> truncate it to fit avail.
			if len(out.slots) == 0 && avail > 0 {
				title := m.Tabs[i].DisplayLabel()
				showClose := avail >= 5
				var truncTitle string
				closeX := -1
				if showClose {
					truncTitle = textenc.Truncate(title, avail-4)
					closeX = x + 1 + textenc.Width(truncTitle) + 1
				} else {
					truncTitle = textenc.Truncate(title, max(avail-1, 0))
				}
				slotW := avail
				out.slots = append(out.slots, renderedTabSlot{
					tabIdx:    i,
					startX:    x,
					endX:      x + slotW,
					closeX:    closeX,
					titleText: truncTitle,
					showClose: showClose,
				})
				if i == m.ActiveIdx {
					activeSeen = true
				}
			}
			break
		}

		// If every tab from s to end actually fit, drop the right indicator.
		if rightReserved && len(out.slots) > 0 && out.slots[len(out.slots)-1].tabIdx == len(m.Tabs)-1 && remW <= width-x+avail {
			// Recheck exact end: only drop if the last tab was not truncated.
			last := out.slots[len(out.slots)-1]
			if last.endX-last.startX == tabNaturalWidth(m.Tabs[last.tabIdx]) {
				out.hasRight = false
				out.rightStartX = 0
			}
		}

		return out, activeSeen
	}

	res, activeSeen := buildFrom(start)
	for m.ActiveIdx >= 0 && !activeSeen && start < m.ActiveIdx {
		start++
		res, activeSeen = buildFrom(start)
	}
	return res
}

// HitTest returns what element lies at local column x within a tab bar of width columns.
func (m Model) HitTest(localX, width int) HitResult {
	lay := m.computeLayout(width)
	if lay.hasLeft && localX >= 0 && localX < lay.leftEndX {
		return HitResult{Kind: HitScrollLeft}
	}
	if lay.hasRight && localX >= lay.rightStartX && localX < width {
		return HitResult{Kind: HitScrollRight}
	}
	for _, sl := range lay.slots {
		if localX >= sl.startX && localX < sl.endX {
			if sl.showClose && localX == sl.closeX {
				return HitResult{Kind: HitClose, TabIndex: sl.tabIdx}
			}
			return HitResult{Kind: HitTab, TabIndex: sl.tabIdx}
		}
	}
	return HitResult{Kind: HitNone}
}

// ScrollLeft shifts the tab bar viewport one tab to the left.
func (m *Model) ScrollLeft() {
	if m.ScrollOffset > 0 {
		m.ScrollOffset--
	}
}

// ScrollRight shifts the tab bar viewport one tab to the right.
func (m *Model) ScrollRight() {
	if m.ScrollOffset < len(m.Tabs)-1 {
		m.ScrollOffset++
	}
}

// View renders the 1-line tab bar into width columns.
func (m Model) View(width int, th theme.Theme) string {
	if width <= 0 {
		return ""
	}
	if len(m.Tabs) == 0 {
		return th.Render(strings.Repeat(" ", width), th.MutedFg, th.TabBarBg, false)
	}

	lay := m.computeLayout(width)
	var out strings.Builder
	curX := 0

	if lay.hasLeft {
		out.WriteString(th.Render(leftIndicator, th.MutedFg, th.TabBarBg, false))
		curX += textenc.Width(leftIndicator)
	}

	for i, sl := range lay.slots {
		if i > 0 {
			out.WriteString(th.Render(tabSep, th.BorderFg, th.TabBarBg, false))
			curX++
		}
		tab := m.Tabs[sl.tabIdx]
		isActive := sl.tabIdx == m.ActiveIdx

		fg := th.TabInactiveFg
		bg := th.TabBarBg
		bold := false
		if isActive {
			fg = th.TabActiveFg
			bg = th.TabActiveBg
			bold = true
		}
		if letter := tab.GitStatus.Letter(); letter != "" {
			fg = th.GitColor(letter)
		}
		strike := tab.Kind == TabFile && tab.Deleted

		slotW := sl.endX - sl.startX
		if sl.showClose {
			// Render " " + title (italic if preview, strikethrough if deleted) + " × "
			titlePart := " " + sl.titleText + " "
			closePart := "× "
			used := textenc.Width(titlePart) + textenc.Width(closePart)
			if used < slotW {
				titlePart += strings.Repeat(" ", slotW-used)
			}
			out.WriteString(th.RenderStyledEx(titlePart, fg, bg, bold, tab.Preview, strike))
			closeFg := th.MutedFg
			if isActive {
				closeFg = th.TabActiveFg
			}
			out.WriteString(th.RenderStyled(closePart, closeFg, bg, false, false))
		} else {
			raw := textenc.FitWidth(" "+sl.titleText, slotW)
			out.WriteString(th.RenderStyledEx(raw, fg, bg, bold, tab.Preview, strike))
		}
		curX += slotW
	}

	rightReserved := 0
	if lay.hasRight {
		rightReserved = textenc.Width(rightIndicator)
	}
	pad := width - curX - rightReserved
	if pad > 0 {
		out.WriteString(th.Render(strings.Repeat(" ", pad), th.MutedFg, th.TabBarBg, false))
	}
	if lay.hasRight {
		out.WriteString(th.Render(rightIndicator, th.MutedFg, th.TabBarBg, false))
	}

	return out.String()
}
