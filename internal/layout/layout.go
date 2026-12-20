package layout

const (
	MinWidth         = 50
	MinHeight        = 10
	MediumMinWidth   = 70
	FullMinWidth     = 100
	ActivityBarWidth = 3
	BorderWidth      = 1
	SidebarMinWidth  = 24
	SidebarMaxWidth  = 48
	StatusBarHeight  = 1
)

// Rect represents a screen rectangle in 0-based terminal cell coordinates.
type Rect struct {
	X, Y, W, H int
}

// Empty reports whether the rectangle has zero area.
func (r Rect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

// Contains reports whether (x, y) lies inside the rectangle.
func (r Rect) Contains(x, y int) bool {
	return !r.Empty() && x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// State holds the inputs that affect layout geometry.
type State struct {
	ActivityBarEnabled bool
	BreadcrumbsEnabled bool
	SidebarVisible     bool
	DrawerOpen         bool
	SidebarWidth       int // 0 = auto (25% of width, clamped 24..48)
}

// Region identifies a clickable/scrollable UI region.
type Region int

const (
	RegionNone Region = iota
	RegionActivityBar
	RegionSidebar
	RegionBorder
	RegionTabBar
	RegionBreadcrumbs
	RegionEditor
	RegionStatusBar
)

// Rects holds all computed rectangles for a terminal frame.
type Rects struct {
	Width      int
	Height     int
	TooSmall   bool
	DrawerMode bool

	ActivityBar Rect
	Sidebar     Rect
	Border      Rect
	Editor      Rect
	TabBar      Rect
	Breadcrumbs Rect
	Content     Rect
	StatusBar   Rect
}

// ClampSidebarWidth computes the effective sidebar width given terminal width and
// requested width (0 means auto: 25% of terminal width), clamped to [24, 48].
func ClampSidebarWidth(totalWidth, requested int) int {
	w := requested
	if w <= 0 {
		w = totalWidth / 4
	}
	if w < SidebarMinWidth {
		w = SidebarMinWidth
	}
	if w > SidebarMaxWidth {
		w = SidebarMaxWidth
	}
	return w
}

// Compute calculates all workbench rectangles as a pure function of terminal size and state.
func Compute(width, height int, state State) Rects {
	r := Rects{
		Width:  width,
		Height: height,
	}

	if width < MinWidth || height < MinHeight {
		r.TooSmall = true
		return r
	}

	bodyH := height - StatusBarHeight
	r.StatusBar = Rect{X: 0, Y: bodyH, W: width, H: StatusBarHeight}

	if width < MediumMinWidth {
		r.DrawerMode = true
		if state.DrawerOpen {
			r.Sidebar = Rect{X: 0, Y: 0, W: width, H: bodyH}
			return r
		}
		r.Editor = Rect{X: 0, Y: 0, W: width, H: bodyH}
		splitEditor(&r, state.BreadcrumbsEnabled)
		return r
	}

	x := 0
	if width >= FullMinWidth && state.ActivityBarEnabled {
		r.ActivityBar = Rect{X: x, Y: 0, W: ActivityBarWidth, H: bodyH}
		x += ActivityBarWidth
	}

	if state.SidebarVisible {
		sbW := ClampSidebarWidth(width, state.SidebarWidth)
		// Ensure editor always gets at least 1 column.
		maxAllowed := width - x - BorderWidth - 1
		if sbW > maxAllowed && maxAllowed >= 0 {
			sbW = maxAllowed
		}
		if sbW > 0 {
			r.Sidebar = Rect{X: x, Y: 0, W: sbW, H: bodyH}
			x += sbW
			r.Border = Rect{X: x, Y: 0, W: BorderWidth, H: bodyH}
			x += BorderWidth
		}
	}

	edW := width - x
	if edW > 0 {
		r.Editor = Rect{X: x, Y: 0, W: edW, H: bodyH}
		splitEditor(&r, state.BreadcrumbsEnabled)
	}

	return r
}

func splitEditor(r *Rects, breadcrumbs bool) {
	ed := r.Editor
	if ed.Empty() {
		return
	}
	y := ed.Y
	rem := ed.H
	if rem >= 1 {
		r.TabBar = Rect{X: ed.X, Y: y, W: ed.W, H: 1}
		y++
		rem--
	}
	if breadcrumbs && rem >= 1 {
		r.Breadcrumbs = Rect{X: ed.X, Y: y, W: ed.W, H: 1}
		y++
		rem--
	}
	if rem > 0 {
		r.Content = Rect{X: ed.X, Y: y, W: ed.W, H: rem}
	}
}

// HitTest finds which region contains screen coordinates (x, y) and returns
// the region along with local coordinates relative to that region's top-left.
func (r Rects) HitTest(x, y int) (Region, int, int) {
	if r.TooSmall {
		return RegionNone, 0, 0
	}
	checks := []struct {
		reg  Region
		rect Rect
	}{
		{RegionStatusBar, r.StatusBar},
		{RegionActivityBar, r.ActivityBar},
		{RegionSidebar, r.Sidebar},
		{RegionBorder, r.Border},
		{RegionTabBar, r.TabBar},
		{RegionBreadcrumbs, r.Breadcrumbs},
		{RegionEditor, r.Content},
	}
	for _, c := range checks {
		if c.rect.Contains(x, y) {
			return c.reg, x - c.rect.X, y - c.rect.Y
		}
	}
	return RegionNone, 0, 0
}
