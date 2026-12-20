package activitybar

import (
	"strconv"
	"strings"

	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

// ViewKind identifies a sidebar view selectable in the activity bar.
type ViewKind int

const (
	ViewExplorer ViewKind = iota
	ViewSCM
)

// Row indices for the two activity bar icons and SCM count badge.
const (
	RowExplorer = 0
	RowSCM      = 2
	RowSCMBadge = 3
)

// Model renders and handles hits for the 3-column activity bar.
type Model struct {
	Active         ViewKind
	SidebarVisible bool
	BadgeCount     int
}

// FormatBadge formats the SCM change count badge for a 3-column activity bar.
// Returns "" when count <= 0, and "99+" when count >= 100 (SPEC §5).
func FormatBadge(count int) string {
	if count <= 0 {
		return ""
	}
	if count >= 100 {
		return "99+"
	}
	s := strconv.Itoa(count)
	if len(s) == 1 {
		return " " + s + " "
	}
	return " " + s
}

// New constructs an activity bar model.
func New(initial ViewKind) Model {
	return Model{
		Active:         initial,
		SidebarVisible: true,
	}
}

// HitAt returns the ViewKind corresponding to local row y, or ok=false if none.
func (m Model) HitAt(localY int) (ViewKind, bool) {
	switch localY {
	case RowExplorer:
		return ViewExplorer, true
	case RowSCM:
		return ViewSCM, true
	default:
		return ViewExplorer, false
	}
}

// Click handles a click at local row y. Clicking the currently active icon while
// the sidebar is visible closes the sidebar; otherwise it activates that view
// and opens the sidebar. Returns the updated model and whether anything changed.
func (m Model) Click(localY int) (Model, bool) {
	v, ok := m.HitAt(localY)
	if !ok {
		return m, false
	}
	if m.Active == v && m.SidebarVisible {
		m.SidebarVisible = false
		return m, true
	}
	m.Active = v
	m.SidebarVisible = true
	return m, true
}

// View renders the activity bar into width x height cells.
func (m Model) View(width, height int, th theme.Theme, icons theme.IconSet) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := make([]string, height)
	blank := th.Render(strings.Repeat(" ", width), th.ActivityInactiveFg, th.ActivityBarBg, false)
	for i := range lines {
		lines[i] = blank
	}

	renderItem := func(icon string, active bool) string {
		bar := " "
		barFg := th.ActivityInactiveFg
		iconFg := th.ActivityInactiveFg
		if active {
			bar = icons.ActiveBar
			barFg = th.AccentFg
			iconFg = th.ActivityActiveFg
		}
		barW := textenc.Width(bar)
		restW := width - barW
		if restW < 0 {
			restW = 0
		}
		iconPart := textenc.FitWidth(icon, restW)
		return th.Render(bar, barFg, th.ActivityBarBg, false) +
			th.Render(iconPart, iconFg, th.ActivityBarBg, active)
	}

	if RowExplorer < height {
		lines[RowExplorer] = renderItem(icons.Explorer, m.SidebarVisible && m.Active == ViewExplorer)
	}
	if RowSCM < height {
		lines[RowSCM] = renderItem(icons.SCM, m.SidebarVisible && m.Active == ViewSCM)
	}
	if m.BadgeCount > 0 && RowSCMBadge < height {
		badge := textenc.FitWidth(FormatBadge(m.BadgeCount), width)
		lines[RowSCMBadge] = th.Render(badge, th.AccentFg, th.ActivityBarBg, true)
	}

	return strings.Join(lines, "\n")
}
