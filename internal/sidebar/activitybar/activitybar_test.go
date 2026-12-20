package activitybar

import (
	"strings"
	"testing"

	"github.com/sudabon/codeview/internal/theme"
)

func TestActivityBarClickBehavior(t *testing.T) {
	m := New(ViewExplorer)
	if !m.SidebarVisible || m.Active != ViewExplorer {
		t.Fatalf("unexpected initial state: %+v", m)
	}

	// Clicking SCM switches view.
	m, changed := m.Click(RowSCM)
	if !changed || m.Active != ViewSCM || !m.SidebarVisible {
		t.Fatalf("click SCM: %+v changed=%v", m, changed)
	}

	// Re-clicking active SCM closes sidebar.
	m, changed = m.Click(RowSCM)
	if !changed || m.SidebarVisible {
		t.Fatalf("re-click active SCM should close sidebar: %+v changed=%v", m, changed)
	}

	// Clicking Explorer re-opens sidebar on Explorer.
	m, changed = m.Click(RowExplorer)
	if !changed || !m.SidebarVisible || m.Active != ViewExplorer {
		t.Fatalf("click Explorer should re-open sidebar: %+v changed=%v", m, changed)
	}

	// Clicking empty row does nothing.
	m, changed = m.Click(1)
	if changed {
		t.Fatalf("click empty row should not change state")
	}
}

func TestActivityBarRenderASCII(t *testing.T) {
	m := New(ViewExplorer)
	out := m.View(3, 4, theme.Plain(), theme.Icons("ascii"))
	lines := strings.Split(out, "\n")
	if len(lines) != 4 {
		t.Fatalf("lines = %d, want 4", len(lines))
	}
	if lines[0] != "|E " {
		t.Errorf("line 0 = %q, want %q", lines[0], "|E ")
	}
	if lines[2] != " G " {
		t.Errorf("line 2 = %q, want %q", lines[2], " G ")
	}
	if lines[3] != "   " {
		t.Errorf("line 3 (badge=0) = %q, want blank", lines[3])
	}

	m.BadgeCount = 3
	out = m.View(3, 4, theme.Plain(), theme.Icons("ascii"))
	if got := strings.Split(out, "\n")[3]; got != " 3 " {
		t.Errorf("badge=3 line 3 = %q, want %q", got, " 3 ")
	}

	m.BadgeCount = 42
	out = m.View(3, 4, theme.Plain(), theme.Icons("ascii"))
	if got := strings.Split(out, "\n")[3]; got != " 42" {
		t.Errorf("badge=42 line 3 = %q, want %q", got, " 42")
	}

	m.BadgeCount = 150
	out = m.View(3, 4, theme.Plain(), theme.Icons("ascii"))
	if got := strings.Split(out, "\n")[3]; got != "99+" {
		t.Errorf("badge=150 line 3 = %q, want %q", got, "99+")
	}
}
