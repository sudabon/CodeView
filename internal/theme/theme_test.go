package theme

import (
	"testing"

	"charm.land/lipgloss/v2"
)

func TestDarkPaletteAndPaintBackground(t *testing.T) {
	dark := Dark(true)
	if dark.EditorBg != lipgloss.Color("#1F1F1F") {
		t.Errorf("EditorBg = %v, want #1F1F1F", dark.EditorBg)
	}
	if dark.SidebarBg != lipgloss.Color("#181818") {
		t.Errorf("SidebarBg = %v, want #181818", dark.SidebarBg)
	}
	if dark.ActivityBarBg != lipgloss.Color("#181818") {
		t.Errorf("ActivityBarBg = %v, want #181818", dark.ActivityBarBg)
	}
	if dark.StatusBarBg != lipgloss.Color("#181818") {
		t.Errorf("StatusBarBg = %v, want #181818", dark.StatusBarBg)
	}
	if dark.Fg != lipgloss.Color("#CCCCCC") {
		t.Errorf("Fg = %v, want #CCCCCC", dark.Fg)
	}
	if dark.LineNumberFg != lipgloss.Color("#6E7681") {
		t.Errorf("LineNumberFg = %v, want #6E7681", dark.LineNumberFg)
	}
	if dark.AccentFg != lipgloss.Color("#0078D4") {
		t.Errorf("AccentFg = %v, want #0078D4", dark.AccentFg)
	}

	transparent := Dark(false)
	bgFields := map[string]any{
		"EditorBg":                transparent.EditorBg,
		"SidebarBg":               transparent.SidebarBg,
		"ActivityBarBg":           transparent.ActivityBarBg,
		"StatusBarBg":             transparent.StatusBarBg,
		"TabBarBg":                transparent.TabBarBg,
		"TabActiveBg":             transparent.TabActiveBg,
		"InputBg":                 transparent.InputBg,
		"ListActiveSelectionBg":   transparent.ListActiveSelectionBg,
		"ListInactiveSelectionBg": transparent.ListInactiveSelectionBg,
		"ListHoverBg":             transparent.ListHoverBg,
		"CursorLineBg":            transparent.CursorLineBg,
		"TextSelectionBg":         transparent.TextSelectionBg,
	}
	for name, val := range bgFields {
		if _, ok := val.(lipgloss.NoColor); !ok {
			t.Errorf("Dark(false).%s = %T(%v), want lipgloss.NoColor", name, val, val)
		}
	}
	// Foreground colors must remain set when paint_background = false.
	if IsNoColor(transparent.Fg) || IsNoColor(transparent.AccentFg) {
		t.Errorf("Dark(false) should keep foreground colors")
	}
}

func TestLightPaletteAndPaintBackground(t *testing.T) {
	light := Light(true)
	if !light.IsLight {
		t.Errorf("Light(true).IsLight = false, want true")
	}
	checks := []struct {
		name string
		got  any
		want string
	}{
		{"EditorBg", light.EditorBg, "#FFFFFF"},
		{"SidebarBg", light.SidebarBg, "#F8F8F8"},
		{"ActivityBarBg", light.ActivityBarBg, "#F8F8F8"},
		{"StatusBarBg", light.StatusBarBg, "#F8F8F8"},
		{"Fg", light.Fg, "#3B3B3B"},
		{"LineNumberFg", light.LineNumberFg, "#6E7681"},
		{"AccentFg", light.AccentFg, "#005FB8"},
		{"GitModifiedFg", light.GitModifiedFg, "#895503"},
		{"GitAddedFg", light.GitAddedFg, "#587C0C"},
		{"GitUntrackedFg", light.GitUntrackedFg, "#007100"},
		{"GitDeletedFg", light.GitDeletedFg, "#AD0707"},
		{"GitConflictFg", light.GitConflictFg, "#AD0707"},
		{"GitIgnoredFg", light.GitIgnoredFg, "#8E8E90"},
		{"DiffAddBg", light.DiffAddBg, "#EBF1DD"},
		{"DiffDeleteBg", light.DiffDeleteBg, "#FFCCCC"},
	}
	for _, c := range checks {
		if c.got != lipgloss.Color(c.want) {
			t.Errorf("Light(true).%s = %v, want %s", c.name, c.got, c.want)
		}
	}
	if IsNoColor(light.MergeCurrentBg) || IsNoColor(light.MergeIncomingBg) || IsNoColor(light.MergeMarkerBg) {
		t.Errorf("Light(true) must define merge conflict colors")
	}

	transparent := Light(false)
	if !IsNoColor(transparent.EditorBg) || !IsNoColor(transparent.SidebarBg) || !IsNoColor(transparent.StatusBarBg) {
		t.Errorf("Light(false) should clear background colors")
	}
	if IsNoColor(transparent.Fg) || IsNoColor(transparent.AccentFg) {
		t.Errorf("Light(false) should preserve foreground colors")
	}
}

func TestIcons(t *testing.T) {
	t.Run("nerd icons match extensions and filenames", func(t *testing.T) {
		ic := Icons("nerd")
		if ic.FileIcon("main.go") != "\ue627" {
			t.Errorf("main.go icon = %q, want Go nerd icon", ic.FileIcon("main.go"))
		}
		if ic.FileIcon("Dockerfile") != "\uf308" {
			t.Errorf("Dockerfile icon = %q, want Docker nerd icon", ic.FileIcon("Dockerfile"))
		}
		if ic.FileIcon("Makefile") != "\ue673" {
			t.Errorf("Makefile icon = %q, want Make nerd icon", ic.FileIcon("Makefile"))
		}
		if ic.FileIcon("app.ts") != "\ue628" {
			t.Errorf("app.ts icon = %q, want TS nerd icon", ic.FileIcon("app.ts"))
		}
		if ic.FileIcon("unknown.xyz") != ic.DefaultFile {
			t.Errorf("unknown.xyz icon = %q, want default %q", ic.FileIcon("unknown.xyz"), ic.DefaultFile)
		}
		if len(ic.fileByExt) < 30 {
			t.Errorf("nerd fileByExt count = %d, want >= 30", len(ic.fileByExt))
		}
	})

	t.Run("unicode icons contain standard unicode symbols", func(t *testing.T) {
		ic := Icons("unicode")
		if ic.ChevronOpen != "▾" || ic.ChevronShut != "▸" {
			t.Errorf("unicode chevrons = (%q, %q), want (▾, ▸)", ic.ChevronOpen, ic.ChevronShut)
		}
		if ic.Dot != "●" || ic.Ahead != "↑" || ic.Behind != "↓" {
			t.Errorf("unicode symbols unexpected: dot=%q ahead=%q behind=%q", ic.Dot, ic.Ahead, ic.Behind)
		}
	})

	t.Run("ascii icons consist strictly of ASCII bytes", func(t *testing.T) {
		ic := Icons("ascii")
		fields := []string{
			ic.Explorer, ic.SCM, ic.ActiveBar, ic.BorderV,
			ic.ChevronOpen, ic.ChevronShut, ic.FolderOpen, ic.FolderShut,
			ic.DefaultFile, ic.CollapseAll, ic.Refresh, ic.Branch,
			ic.Symlink, ic.Loading, ic.Dot, ic.Ahead, ic.Behind,
			ic.FileIcon("main.go"), ic.FileIcon("Dockerfile"),
		}
		for _, s := range fields {
			for i := 0; i < len(s); i++ {
				if s[i] >= 0x80 {
					t.Errorf("ascii icon %q contains non-ASCII byte 0x%02x", s, s[i])
				}
			}
		}
		if ic.ChevronOpen != "v" || ic.ChevronShut != ">" {
			t.Errorf("ascii chevrons = (%q, %q), want (v, >)", ic.ChevronOpen, ic.ChevronShut)
		}
	})
}
