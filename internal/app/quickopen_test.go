package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/overlay"
)

func TestQuickOpenOperationalFlowAndGolden(t *testing.T) {
	root := makeDeterministicFixtureDir(t)
	// Add extra files so fuzzy ranking of "mdlgo" -> internal/app/model.go is non-trivial.
	extra := map[string]string{
		"internal/app/keymap.go":       "package app\n",
		"internal/config/config.go":    "package config\n",
		"internal/overlay/quickopen.go": "package overlay\n",
	}
	for rel, body := range extra {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.NoGit = true

	h := newHarness(t, Options{
		Config:     cfg,
		RootDir:    root,
		PlainTheme: true,
	}, 100, 24)

	// Start focused on Sidebar.
	if h.m.Focus != FocusSidebar {
		t.Fatalf("initial focus = %v, want FocusSidebar", h.m.Focus)
	}

	// Open Quick Open with Ctrl+P, but do NOT deliver QuickOpenLoadedMsg yet so we can test typing while loading.
	openCmd := h.press("ctrl+p")
	if !h.m.QuickOpen.Active() || h.m.Focus != FocusOverlay {
		t.Fatalf("expected QuickOpen active with FocusOverlay")
	}

	// Real terminal cursor must be placed inside Quick Open input row.
	v := h.m.View()
	if v.Cursor == nil {
		t.Fatalf("expected non-nil real terminal cursor while Quick Open is active")
	}
	r := h.m.CurrentRects()
	g := h.m.QuickOpen.Geometry(r.Editor, 100, 24)
	if v.Cursor.Y != g.InputY {
		t.Errorf("cursor Y = %d, want input row Y=%d", v.Cursor.Y, g.InputY)
	}

	// Type "mdlgo" while still loading.
	for _, ch := range "mdlgo" {
		h.send(tea.KeyPressMsg{Code: ch, Text: string(ch)})
	}
	if h.m.QuickOpen.Query() != "mdlgo" {
		t.Fatalf("Query() = %q, want mdlgo", h.m.QuickOpen.Query())
	}

	// Now execute the async candidate load command.
	h.execImmediate(openCmd)
	if h.m.QuickOpen.Loading() {
		t.Fatalf("expected QuickOpen loading=false after execImmediate")
	}

	matches := h.m.QuickOpen.MatchedCandidates()
	if len(matches) == 0 {
		t.Fatalf("expected fuzzy matches for mdlgo, got none")
	}
	if matches[0].RelPath != "internal/app/model.go" {
		t.Fatalf("top match for mdlgo = %q, want internal/app/model.go (all: %v)", matches[0].RelPath, matches)
	}

	// Verify golden rendering of Quick Open overlay at top-center of editor area.
	assertGolden(t, "quickopen_100x24", h.m.RenderString(), 100, 24)

	// Esc must close Quick Open and restore FocusSidebar.
	h.press("esc")
	if h.m.QuickOpen.Active() {
		t.Fatalf("expected QuickOpen closed after Esc")
	}
	if h.m.Focus != FocusSidebar {
		t.Fatalf("focus after Esc = %v, want FocusSidebar", h.m.Focus)
	}

	// Re-open Quick Open, type "mdlgo", press Enter -> opens internal/app/model.go as pinned tab & focuses Editor.
	openCmd2 := h.press("ctrl+p")
	h.execImmediate(openCmd2)
	for _, ch := range "mdlgo" {
		h.send(tea.KeyPressMsg{Code: ch, Text: string(ch)})
	}
	enterCmd := h.press("enter")
	h.execImmediate(enterCmd)

	if h.m.QuickOpen.Active() {
		t.Fatalf("expected QuickOpen closed after Enter")
	}
	if h.m.Focus != FocusEditor {
		t.Fatalf("focus after Enter = %v, want FocusEditor", h.m.Focus)
	}
	tab, ok := h.m.Tabs.ActiveTab()
	if !ok {
		t.Fatalf("expected an active tab after opening from Quick Open")
	}
	if tab.Preview {
		t.Errorf("opened tab is preview; want pinned tab")
	}
	if !strings.HasSuffix(tab.Path, filepath.Join("internal", "app", "model.go")) {
		t.Errorf("opened tab path = %q, want internal/app/model.go", tab.Path)
	}
}

func TestQuickOpenArrowNavClickAndTruncationBanner(t *testing.T) {
	root := makeDeterministicFixtureDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.NoGit = true

	h := newHarness(t, Options{
		Config:     cfg,
		RootDir:    root,
		PlainTheme: true,
	}, 100, 24)

	// Open Quick Open and inject a truncated candidate list.
	_ = h.press("ctrl+p")
	h.send(overlay.QuickOpenLoadedMsg{
		Gen:       1,
		Truncated: true,
		Candidates: []overlay.QuickOpenCandidate{
			{AbsPath: filepath.Join(root, "README.md"), RelPath: "README.md"},
			{AbsPath: filepath.Join(root, "cmd", "codeview", "main.go"), RelPath: "cmd/codeview/main.go"},
			{AbsPath: filepath.Join(root, "internal", "app", "model.go"), RelPath: "internal/app/model.go"},
		},
	})

	rendered := h.m.RenderString()
	if !strings.Contains(rendered, "50000") {
		t.Errorf("expected truncation banner in Quick Open render:\n%s", rendered)
	}

	// Navigate down then up.
	h.press("down")
	if h.m.QuickOpen.Cursor() != 1 {
		t.Fatalf("cursor after down = %d, want 1", h.m.QuickOpen.Cursor())
	}
	h.press("up")
	if h.m.QuickOpen.Cursor() != 0 {
		t.Fatalf("cursor after up = %d, want 0", h.m.QuickOpen.Cursor())
	}

	// Click on the 2nd candidate row (cmd/codeview/main.go) -> opens pinned tab and focuses editor.
	r := h.m.CurrentRects()
	g := h.m.QuickOpen.Geometry(r.Editor, 100, 24)
	clickCmd := h.send(tea.MouseClickMsg{
		X:      g.X + 4,
		Y:      g.ListStartY + 1,
		Button: tea.MouseLeft,
	})
	h.execImmediate(clickCmd)

	if h.m.QuickOpen.Active() {
		t.Fatalf("expected QuickOpen closed after clicking candidate")
	}
	if h.m.Focus != FocusEditor {
		t.Fatalf("focus after click = %v, want FocusEditor", h.m.Focus)
	}
	tab, ok := h.m.Tabs.ActiveTab()
	if !ok || tab.Preview || !strings.HasSuffix(tab.Path, "main.go") {
		t.Fatalf("unexpected active tab after click: ok=%v tab=%+v", ok, tab)
	}
}
