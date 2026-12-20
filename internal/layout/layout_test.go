package layout

import "testing"

func TestComputeResponsiveAndSizing(t *testing.T) {
	base := State{
		ActivityBarEnabled: true,
		BreadcrumbsEnabled: true,
		SidebarVisible:     true,
		DrawerOpen:         false,
		SidebarWidth:       0,
	}

	tests := []struct {
		name  string
		w, h  int
		state State
		check func(t *testing.T, r Rects)
	}{
		{
			name:  "too small width (49x20)",
			w:     49,
			h:     20,
			state: base,
			check: func(t *testing.T, r Rects) {
				if !r.TooSmall {
					t.Fatalf("TooSmall = false, want true")
				}
			},
		},
		{
			name:  "too small height (100x9)",
			w:     100,
			h:     9,
			state: base,
			check: func(t *testing.T, r Rects) {
				if !r.TooSmall {
					t.Fatalf("TooSmall = false, want true")
				}
			},
		},
		{
			name:  "minimum exact size (50x10) is drawer mode closed",
			w:     50,
			h:     10,
			state: base,
			check: func(t *testing.T, r Rects) {
				if r.TooSmall || !r.DrawerMode {
					t.Fatalf("got TooSmall=%v DrawerMode=%v, want false/true", r.TooSmall, r.DrawerMode)
				}
				if !r.ActivityBar.Empty() || !r.Sidebar.Empty() {
					t.Errorf("expected empty activitybar and sidebar when drawer closed")
				}
				if r.Editor != (Rect{0, 0, 50, 9}) {
					t.Errorf("Editor = %+v, want {0 0 50 9}", r.Editor)
				}
				if r.StatusBar != (Rect{0, 9, 50, 1}) {
					t.Errorf("StatusBar = %+v, want {0 9 50 1}", r.StatusBar)
				}
			},
		},
		{
			name: "drawer mode open (69x24)",
			w:    69,
			h:    24,
			state: State{
				ActivityBarEnabled: true,
				BreadcrumbsEnabled: true,
				SidebarVisible:     true,
				DrawerOpen:         true,
			},
			check: func(t *testing.T, r Rects) {
				if !r.DrawerMode {
					t.Fatalf("DrawerMode = false, want true")
				}
				if r.Sidebar != (Rect{0, 0, 69, 23}) {
					t.Errorf("Sidebar = %+v, want {0 0 69 23}", r.Sidebar)
				}
				if !r.Editor.Empty() || !r.Border.Empty() {
					t.Errorf("Editor and Border should be empty in open drawer mode")
				}
			},
		},
		{
			name:  "medium width boundary (70x24) hides activity bar, sidebar min 24",
			w:     70,
			h:     24,
			state: base,
			check: func(t *testing.T, r Rects) {
				if r.TooSmall || r.DrawerMode {
					t.Fatalf("unexpected TooSmall=%v DrawerMode=%v", r.TooSmall, r.DrawerMode)
				}
				if !r.ActivityBar.Empty() {
					t.Errorf("ActivityBar should be hidden at width 70: %+v", r.ActivityBar)
				}
				if r.Sidebar != (Rect{0, 0, 24, 23}) {
					t.Errorf("Sidebar = %+v, want {0 0 24 23}", r.Sidebar)
				}
				if r.Border != (Rect{24, 0, 1, 23}) {
					t.Errorf("Border = %+v, want {24 0 1 23}", r.Border)
				}
				if r.Editor != (Rect{25, 0, 45, 23}) {
					t.Errorf("Editor = %+v, want {25 0 45 23}", r.Editor)
				}
			},
		},
		{
			name:  "medium width upper boundary (99x24) still hides activity bar",
			w:     99,
			h:     24,
			state: base,
			check: func(t *testing.T, r Rects) {
				if !r.ActivityBar.Empty() {
					t.Errorf("ActivityBar should be hidden at width 99")
				}
				if r.Sidebar.W != 24 {
					t.Errorf("Sidebar.W = %d, want 24", r.Sidebar.W)
				}
			},
		},
		{
			name:  "full width boundary (100x30) shows activity bar",
			w:     100,
			h:     30,
			state: base,
			check: func(t *testing.T, r Rects) {
				if r.ActivityBar != (Rect{0, 0, 3, 29}) {
					t.Errorf("ActivityBar = %+v, want {0 0 3 29}", r.ActivityBar)
				}
				if r.Sidebar != (Rect{3, 0, 25, 29}) {
					t.Errorf("Sidebar = %+v, want {3 0 25 29}", r.Sidebar)
				}
				if r.Border != (Rect{28, 0, 1, 29}) {
					t.Errorf("Border = %+v, want {28 0 1 29}", r.Border)
				}
				if r.Editor != (Rect{29, 0, 71, 29}) {
					t.Errorf("Editor = %+v, want {29 0 71 29}", r.Editor)
				}
				if r.TabBar != (Rect{29, 0, 71, 1}) {
					t.Errorf("TabBar = %+v, want {29 0 71 1}", r.TabBar)
				}
				if r.Breadcrumbs != (Rect{29, 1, 71, 1}) {
					t.Errorf("Breadcrumbs = %+v, want {29 1 71 1}", r.Breadcrumbs)
				}
				if r.Content != (Rect{29, 2, 71, 27}) {
					t.Errorf("Content = %+v, want {29 2 71 27}", r.Content)
				}
			},
		},
		{
			name:  "wide terminal (200x50) clamps sidebar to max 48",
			w:     200,
			h:     50,
			state: base,
			check: func(t *testing.T, r Rects) {
				if r.Sidebar.W != 48 {
					t.Errorf("Sidebar.W = %d, want 48", r.Sidebar.W)
				}
			},
		},
		{
			name: "explicit sidebar_width clamped to [24, 48]",
			w:    120,
			h:    40,
			state: State{
				ActivityBarEnabled: false,
				BreadcrumbsEnabled: false,
				SidebarVisible:     true,
				SidebarWidth:       40,
			},
			check: func(t *testing.T, r Rects) {
				if !r.ActivityBar.Empty() {
					t.Errorf("ActivityBar should be hidden when disabled")
				}
				if r.Sidebar != (Rect{0, 0, 40, 39}) {
					t.Errorf("Sidebar = %+v, want {0 0 40 39}", r.Sidebar)
				}
				if !r.Breadcrumbs.Empty() {
					t.Errorf("Breadcrumbs should be empty when disabled")
				}
				if r.Content != (Rect{41, 1, 79, 38}) {
					t.Errorf("Content = %+v, want {41 1 79 38}", r.Content)
				}
			},
		},
		{
			name: "sidebar hidden expands editor",
			w:    120,
			h:    40,
			state: State{
				ActivityBarEnabled: true,
				BreadcrumbsEnabled: true,
				SidebarVisible:     false,
			},
			check: func(t *testing.T, r Rects) {
				if !r.Sidebar.Empty() || !r.Border.Empty() {
					t.Errorf("Sidebar and Border should be empty when hidden")
				}
				if r.Editor != (Rect{3, 0, 117, 39}) {
					t.Errorf("Editor = %+v, want {3 0 117 39}", r.Editor)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Compute(tt.w, tt.h, tt.state)
			tt.check(t, r)
		})
	}
}

func TestHitTest(t *testing.T) {
	r := Compute(120, 40, State{
		ActivityBarEnabled: true,
		BreadcrumbsEnabled: true,
		SidebarVisible:     true,
	})

	cases := []struct {
		x, y     int
		wantReg  Region
		wantRelX int
		wantRelY int
	}{
		{0, 0, RegionActivityBar, 0, 0},
		{3, 5, RegionSidebar, 0, 5},
		{33, 10, RegionBorder, 0, 10},
		{34, 0, RegionTabBar, 0, 0},
		{34, 1, RegionBreadcrumbs, 0, 0},
		{40, 10, RegionEditor, 6, 8},
		{10, 39, RegionStatusBar, 10, 0},
	}
	for _, tc := range cases {
		reg, rx, ry := r.HitTest(tc.x, tc.y)
		if reg != tc.wantReg || rx != tc.wantRelX || ry != tc.wantRelY {
			t.Errorf("HitTest(%d,%d) = (%v, %d, %d), want (%v, %d, %d)",
				tc.x, tc.y, reg, rx, ry, tc.wantReg, tc.wantRelX, tc.wantRelY)
		}
	}
}
