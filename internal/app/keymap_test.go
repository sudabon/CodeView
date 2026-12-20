package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/i18n"
)

func TestBuildKeyMapDefaultsHaveNoConflicts(t *testing.T) {
	cat := i18n.New("ja")
	km, warns := BuildKeyMap(cat, nil)
	if len(warns) != 0 {
		t.Fatalf("default keymap produced warnings: %v", warns)
	}
	entries := km.Table()
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.ID == "" {
			t.Errorf("empty action ID in table")
		}
		if seen[e.ID] {
			t.Errorf("duplicate action ID: %s", e.ID)
		}
		seen[e.ID] = true
		if e.Binding == nil {
			t.Errorf("nil binding for %s", e.ID)
		}
	}
}

func TestNormalizeKeySpec(t *testing.T) {
	tests := []struct {
		raw    string
		want   string
		wantOK bool
	}{
		{"z", "z", true},
		{"C", "C", true},
		{" ", "space", true},
		{"space", "space", true},
		{"ctrl+p", "ctrl+p", true},
		{"Ctrl+P", "ctrl+p", true},
		{"shift+tab", "shift+tab", true},
		{"Shift+Tab", "shift+tab", true},
		{"ctrl+shift+e", "ctrl+shift+e", true},
		{"shift+ctrl+E", "ctrl+shift+e", true},
		{"f5", "f5", true},
		{"F12", "f12", true},
		{"esc", "esc", true},
		{"escape", "esc", true},
		{"pgdn", "pgdown", true},
		{"ctrl++", "ctrl++", true},
		{"", "", false},
		{"   ", "", false},
		{"foobar", "", false},
		{"ctrl+", "", false},
		{"ctrl+ctrl+a", "", false},
		{"ctrl+foobar", "", false},
		{"f99", "", false},
		{"ab", "", false},
	}

	for _, tt := range tests {
		got, ok := NormalizeKeySpec(tt.raw)
		if ok != tt.wantOK || got != tt.want {
			t.Errorf("NormalizeKeySpec(%q) = (%q, %v), want (%q, %v)", tt.raw, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestKeymapOverrideValidationAndCtrlCProtection(t *testing.T) {
	cat := i18n.New("ja")

	t.Run("unknown action ID warns and is ignored", func(t *testing.T) {
		_, warns := BuildKeyMap(cat, map[string][]string{
			"explorer.no_such_action": {"z"},
		})
		if len(warns) != 1 || !strings.Contains(warns[0], "explorer.no_such_action") {
			t.Fatalf("warnings = %v, want unknown action warning", warns)
		}
	})

	t.Run("invalid key notation warns and preserves default", func(t *testing.T) {
		km, warns := BuildKeyMap(cat, map[string][]string{
			"explorer.collapse_all": {"not_a_key"},
		})
		if len(warns) != 1 || !strings.Contains(warns[0], "not_a_key") {
			t.Fatalf("warnings = %v, want invalid key warning", warns)
		}
		if !key.Matches(keyMsg("C"), km.Explorer.CollapseAll) {
			t.Errorf("expected default key C to be preserved when all override keys are invalid")
		}
	})

	t.Run("global.force_quit cannot be overridden", func(t *testing.T) {
		km, warns := BuildKeyMap(cat, map[string][]string{
			"global.force_quit": {"ctrl+q"},
		})
		if len(warns) != 1 || !strings.Contains(warns[0], "global.force_quit") {
			t.Fatalf("warnings = %v, want force_quit warning", warns)
		}
		if !key.Matches(keyMsg("ctrl+c"), km.Global.ForceQuit) {
			t.Errorf("Ctrl+C must remain bound to global.force_quit")
		}
		if key.Matches(keyMsg("ctrl+q"), km.Global.ForceQuit) {
			t.Errorf("ctrl+q must not override global.force_quit")
		}
	})

	t.Run("ctrl+c cannot be assigned to another action", func(t *testing.T) {
		km, warns := BuildKeyMap(cat, map[string][]string{
			"explorer.collapse_all": {"ctrl+c"},
		})
		if len(warns) != 1 || !strings.Contains(warns[0], "Ctrl+C") {
			t.Fatalf("warnings = %v, want Ctrl+C reservation warning", warns)
		}
		if key.Matches(keyMsg("ctrl+c"), km.Explorer.CollapseAll) {
			t.Errorf("ctrl+c must not be bound to explorer.collapse_all")
		}
	})
}

func TestKeymapConflictDetectionAndPrecedence(t *testing.T) {
	cat := i18n.New("ja")

	tests := []struct {
		name      string
		overrides map[string][]string
		wantWarn  string
		check     func(t *testing.T, km KeyMap)
	}{
		{
			name: "same scope user beats default (explorer.collapse_all = h)",
			overrides: map[string][]string{
				"explorer.collapse_all": {"h"},
			},
			wantWarn: `keymap conflict on "h": explorer.collapse_all overrides explorer.collapse`,
			check: func(t *testing.T, km KeyMap) {
				if !key.Matches(keyMsg("h"), km.Explorer.CollapseAll) {
					t.Errorf("h should match explorer.collapse_all")
				}
				if key.Matches(keyMsg("h"), km.Explorer.Collapse) {
					t.Errorf("h should no longer match explorer.collapse")
				}
				if !key.Matches(keyMsg("left"), km.Explorer.Collapse) {
					t.Errorf("left should still match explorer.collapse")
				}
			},
		},
		{
			name: "same scope user vs user uses lexicographical order",
			overrides: map[string][]string{
				"explorer.filter":       {"z"},
				"explorer.collapse_all": {"z"},
			},
			wantWarn: `keymap conflict on "z": explorer.collapse_all overrides explorer.filter`,
			check: func(t *testing.T, km KeyMap) {
				if !key.Matches(keyMsg("z"), km.Explorer.CollapseAll) {
					t.Errorf("z should match explorer.collapse_all (alphabetically first)")
				}
				if key.Matches(keyMsg("z"), km.Explorer.Filter) {
					t.Errorf("z should not match explorer.filter")
				}
			},
		},
		{
			name: "global user override beats scope default",
			overrides: map[string][]string{
				"global.reload": {"C"},
			},
			wantWarn: `keymap conflict on "C": global.reload overrides explorer.collapse_all`,
			check: func(t *testing.T, km KeyMap) {
				if !key.Matches(keyMsg("C"), km.Global.Reload) {
					t.Errorf("C should match global.reload")
				}
				if key.Matches(keyMsg("C"), km.Explorer.CollapseAll) {
					t.Errorf("C should be stripped from explorer.collapse_all")
				}
			},
		},
		{
			name: "scope user override beats global default",
			overrides: map[string][]string{
				"explorer.collapse_all": {"r"},
			},
			wantWarn: `keymap conflict on "r": explorer.collapse_all overrides global.reload`,
			check: func(t *testing.T, km KeyMap) {
				if !key.Matches(keyMsg("r"), km.Explorer.CollapseAll) {
					t.Errorf("r should match explorer.collapse_all")
				}
				if key.Matches(keyMsg("r"), km.Global.Reload) {
					t.Errorf("r should be stripped from global.reload")
				}
				if !key.Matches(keyMsg("f5"), km.Global.Reload) {
					t.Errorf("f5 should remain on global.reload")
				}
			},
		},
		{
			name: "global user vs scope user uses lexicographical order",
			overrides: map[string][]string{
				"global.reload":         {"z"},
				"explorer.collapse_all": {"z"},
			},
			wantWarn: `keymap conflict on "z": explorer.collapse_all overrides global.reload`,
			check: func(t *testing.T, km KeyMap) {
				if !key.Matches(keyMsg("z"), km.Explorer.CollapseAll) {
					t.Errorf("z should match explorer.collapse_all")
				}
				if key.Matches(keyMsg("z"), km.Global.Reload) {
					t.Errorf("z should be stripped from global.reload")
				}
			},
		},
		{
			name: "diff user override beats editor default",
			overrides: map[string][]string{
				"diff.toggle_layout": {"w"},
			},
			wantWarn: `keymap conflict on "w": diff.toggle_layout overrides editor.toggle_wrap`,
			check: func(t *testing.T, km KeyMap) {
				if !key.Matches(keyMsg("w"), km.Diff.ToggleLayout) {
					t.Errorf("w should match diff.toggle_layout")
				}
				if key.Matches(keyMsg("w"), km.Viewer.ToggleWrap) {
					t.Errorf("w should be stripped from editor.toggle_wrap")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			km, warns := BuildKeyMap(cat, tt.overrides)
			found := false
			for _, w := range warns {
				if w == tt.wantWarn {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("warnings = %v, want %q", warns, tt.wantWarn)
			}
			tt.check(t, km)
		})
	}
}

func TestKeymapOverrideOperationalExplorerCollapseAll(t *testing.T) {
	root := makeDeterministicFixtureDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.NoGit = true
	cfg.Keymap = map[string][]string{
		"explorer.collapse_all": {"z"},
	}

	h := newHarness(t, Options{
		Config:     cfg,
		RootDir:    root,
		PlainTheme: true,
	}, 100, 30)

	initialCount := len(h.m.Explorer.Tree.Visible)
	// Expand "cmd" -> loads "codeview" -> expand "cmd/codeview" -> shows "main.go".
	h.press("j") // move from root to cmd
	for range 2 {
		cmd := h.press("l")
		h.execImmediate(cmd)
	}

	expandedCount := len(h.m.Explorer.Tree.Visible)
	if expandedCount <= initialCount {
		t.Fatalf("expected expanded tree to have >%d rows, got %d", initialCount, expandedCount)
	}

	// Pressing default 'C' MUST NOT collapse all anymore.
	h.press("C")
	if len(h.m.Explorer.Tree.Visible) != expandedCount {
		t.Fatalf("pressing C collapsed tree despite override: got %d rows, want %d", len(h.m.Explorer.Tree.Visible), expandedCount)
	}

	// Pressing overridden 'z' MUST collapse all.
	h.press("z")
	if len(h.m.Explorer.Tree.Visible) >= expandedCount {
		t.Fatalf("pressing z did not collapse tree: got %d rows (was %d)", len(h.m.Explorer.Tree.Visible), expandedCount)
	}

	// Help overlay MUST display 'z' for すべて折りたたむ instead of 'C'.
	h.press("?")
	helpView := h.m.View().Content
	if !strings.Contains(helpView, "z") || !strings.Contains(helpView, "すべて折りたたむ") {
		t.Errorf("help view did not reflect overridden key z:\n%s", helpView)
	}
	for _, line := range strings.Split(helpView, "\n") {
		if strings.Contains(line, "すべて折りたたむ") {
			if !strings.Contains(line, "  z ") {
				t.Errorf("collapse_all help line = %q, want overridden key 'z'", line)
			}
		}
	}
}

func TestKeymapDocsGolden(t *testing.T) {
	cat := i18n.New("ja")
	km := DefaultKeyMap(cat)
	got := km.RenderDocsMarkdown(cat)

	docsPath := filepath.Join("..", "..", "docs", "keymap.md")
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(docsPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(docsPath, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	wantBytes, err := os.ReadFile(docsPath)
	if err != nil {
		t.Fatalf("missing %s (run with -update to generate): %v", docsPath, err)
	}
	if got != string(wantBytes) {
		t.Errorf("docs/keymap.md is out of date with KeyMap.Table() (run `go test ./internal/app -run TestKeymapDocsGolden -update`)")
	}
}
