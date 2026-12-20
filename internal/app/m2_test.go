package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/opener"
	"github.com/sudabon/codeview/internal/overlay"
)

func makeM2SampleDir(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "project")
	for _, d := range []string{"cmd/codeview", "internal/app", "internal/git"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var longBody strings.Builder
	for i := 1; i <= 250; i++ {
		fmt.Fprintf(&longBody, "// Line %03d: func ModelHelper%03d() {}\n", i, i)
	}
	files := map[string]string{
		"cmd/codeview/main.go":  "package main\n\nfunc main() {\n\tprintln(\"hello\")\n}\n",
		"internal/app/model.go": longBody.String(),
		"internal/git/diff.go":  "package git\n\ntype Diff struct{}\n",
		"alpha.go":              "package alpha\n// alpha model\n// Alpha Model\n",
		"beta.ts":               "export const beta = 1;\n",
		"gamma.py":              "def gamma():\n    return 1\n",
		"plainfile":             "just plain words without language\n",
	}
	for rel, body := range files {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestM2ExplorerToTabsOperationsAndStatePreservation(t *testing.T) {
	root := makeM2SampleDir(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.Explorer.AutoPreview = false

	h := newHarness(t, Options{
		Config:     cfg,
		RootDir:    root,
		PlainTheme: true,
		Now:        func() time.Time { return now },
	}, 120, 30)

	// Root entries: [cmd, internal, alpha.go, beta.ts, gamma.py, plainfile]
	// Move to alpha.go (index 2) and press Space -> opens preview tab, keeps sidebar focus.
	h.press("j") // internal
	h.press("j") // alpha.go
	h.execImmediate(h.press("space"))
	if h.m.Tabs.Len() != 1 || !h.m.Tabs.Active().Preview || h.m.Tabs.Active().Path != filepath.Join(root, "alpha.go") {
		t.Fatalf("Space should open preview tab for alpha.go: tabs=%+v", h.m.Tabs.Tabs)
	}
	if h.m.Focus != FocusSidebar {
		t.Fatalf("Space preview should keep focus in sidebar, got %v", h.m.Focus)
	}

	// Move to beta.ts (index 3) and click -> replaces preview tab in place!
	r := h.m.CurrentRects()
	h.execImmediate(h.send(tea.MouseClickMsg{X: r.Sidebar.X + 4, Y: 5, Button: tea.MouseLeft}))
	if h.m.Tabs.Len() != 1 || !h.m.Tabs.Active().Preview || h.m.Tabs.Active().Path != filepath.Join(root, "beta.ts") {
		t.Fatalf("Single click should replace preview tab with beta.ts: len=%d path=%q", h.m.Tabs.Len(), h.m.Tabs.Active().Path)
	}

	// Press Enter on beta.ts -> promotes preview tab to pinned & focuses editor!
	h.execImmediate(h.press("enter"))
	if h.m.Tabs.Len() != 1 || h.m.Tabs.Active().Preview || h.m.Focus != FocusEditor {
		t.Fatalf("Enter should promote beta.ts to pinned and focus editor: preview=%v focus=%v", h.m.Tabs.Active().Preview, h.m.Focus)
	}

	// Switch back to sidebar, open internal/app/model.go as pinned, and gamma.py as preview.
	h.execImmediate(h.m.openPinnedFile(filepath.Join(root, "internal/app/model.go")))
	h.execImmediate(h.m.openPreviewFile(filepath.Join(root, "gamma.py")))
	// Tabs: [beta.ts (pinned), model.go (pinned), gamma.py (preview)], active = gamma.py (index 2).
	if h.m.Tabs.Len() != 3 || !h.m.Tabs.Tabs[2].Preview {
		t.Fatalf("expected 3 tabs with gamma.py preview, got len=%d", h.m.Tabs.Len())
	}

	// Focus editor and pin gamma.py with 'p'.
	h.m.Focus = FocusEditor
	h.press("p")
	if h.m.Tabs.Tabs[2].Preview {
		t.Fatal("'p' should pin active preview tab")
	}

	// Switch tabs with '{' and '}'.
	h.press("{") // index 1: model.go
	if h.m.Tabs.Active().Path != filepath.Join(root, "internal/app/model.go") {
		t.Fatalf("after {: active = %q, want model.go", h.m.Tabs.Active().Path)
	}

	// Set distinct per-tab state on model.go: line 200, wrap ON, search "ModelHelper".
	h.press(":")
	for _, ch := range "200" {
		h.press(string(ch))
	}
	h.press("enter")
	h.press("w")
	h.press("/")
	for _, ch := range "ModelHelper" {
		h.press(string(ch))
	}
	h.press("enter")

	// Move back to line 200 explicitly to verify exact cursor & scroll preservation.
	h.press(":")
	for _, ch := range "200" {
		h.press(string(ch))
	}
	h.press("enter")
	savedCursor := h.m.ActiveViewer().CursorLine
	savedScroll := h.m.ActiveViewer().ScrollY
	if savedCursor != 199 || !h.m.ActiveViewer().Wrap || h.m.ActiveViewer().SearchQuery != "ModelHelper" {
		t.Fatalf("model.go state unexpected: cursor=%d wrap=%v query=%q",
			savedCursor, h.m.ActiveViewer().Wrap, h.m.ActiveViewer().SearchQuery)
	}

	// Switch to next tab gamma.py via '}' -> verify gamma.py has independent state.
	h.press("}")
	if h.m.Tabs.Active().Path != filepath.Join(root, "gamma.py") {
		t.Fatalf("after }: active = %q, want gamma.py", h.m.Tabs.Active().Path)
	}
	if h.m.ActiveViewer().CursorLine != 0 || h.m.ActiveViewer().Wrap || h.m.ActiveViewer().SearchQuery != "" {
		t.Fatalf("gamma.py should have clean independent state")
	}

	// Return to model.go via '{' -> state restored!
	h.press("{")
	if h.m.ActiveViewer().CursorLine != savedCursor || h.m.ActiveViewer().ScrollY != savedScroll ||
		!h.m.ActiveViewer().Wrap || h.m.ActiveViewer().SearchQuery != "ModelHelper" {
		t.Fatalf("model.go state not restored: cursor=%d/%d scroll=%d/%d wrap=%v query=%q",
			h.m.ActiveViewer().CursorLine, savedCursor, h.m.ActiveViewer().ScrollY, savedScroll,
			h.m.ActiveViewer().Wrap, h.m.ActiveViewer().SearchQuery)
	}

	// Middle-click inactive tab 0 (beta.ts) closes it without changing active tab (model.go).
	r = h.m.CurrentRects()
	h.send(tea.MouseClickMsg{X: r.TabBar.X + 2, Y: r.TabBar.Y, Button: tea.MouseMiddle})
	if h.m.Tabs.Len() != 2 || h.m.Tabs.Active().Path != filepath.Join(root, "internal/app/model.go") {
		t.Fatalf("middle click inactive tab failed: len=%d active=%q", h.m.Tabs.Len(), h.m.Tabs.Active().Path)
	}

	// Click tab 1 (gamma.py) to activate it, then click '×' on tab 0 (model.go) to close it.
	// Tab 0 is " model.go × " (width 12, '×' at x=10), sep at 12, tab 1 starts at 13.
	h.send(tea.MouseClickMsg{X: r.TabBar.X + 15, Y: r.TabBar.Y, Button: tea.MouseLeft})
	if h.m.Tabs.Active().Path != filepath.Join(root, "gamma.py") {
		t.Fatalf("clicking tab 1 should activate gamma.py, got %q", h.m.Tabs.Active().Path)
	}
	h.send(tea.MouseClickMsg{X: r.TabBar.X + 10, Y: r.TabBar.Y, Button: tea.MouseLeft})
	if h.m.Tabs.Len() != 1 || h.m.Tabs.Active().Path != filepath.Join(root, "gamma.py") {
		t.Fatalf("clicking × on tab 0 should close model.go: len=%d active=%q", h.m.Tabs.Len(), h.m.Tabs.Active().Path)
	}

	// Press 'x' to close last tab -> empty editor state.
	h.press("x")
	if h.m.Tabs.Len() != 0 || h.m.ActiveViewer() != nil {
		t.Fatalf("closing last tab should leave empty editor")
	}
}

func TestM2SearchStatusBarLineJumpAndIMECursor(t *testing.T) {
	root := makeM2SampleDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: filepath.Join(root, "alpha.go"),
		PlainTheme:  true,
	}, 120, 24)

	h.press("tab") // focus editor

	// Start search with '/'.
	h.press("/")
	if h.m.Focus != FocusOverlay || !h.m.EditorInput.Active() {
		t.Fatalf("expected EditorInput active on '/'")
	}
	// Verify real terminal cursor is placed at editor input position (IME support).
	if v := h.m.View(); v.Cursor == nil || v.Cursor.Y != h.m.CurrentRects().Content.Y+h.m.CurrentRects().Content.H-1 {
		t.Fatalf("View.Cursor not positioned at editor search bar: %+v", v.Cursor)
	}

	// Type "model" (lowercase -> smart-case case-insensitive, matches both "model" and "Model").
	for _, ch := range "model" {
		h.press(string(ch))
	}
	if !strings.Contains(h.m.RenderString(), "1/2") {
		t.Errorf("status bar should show 1/2 during incremental search")
	}

	// Enter closes search bar while preserving highlights.
	h.press("enter")
	if h.m.Focus != FocusEditor || h.m.EditorInput.Active() {
		t.Fatalf("Enter should close search bar and return to FocusEditor")
	}
	if !strings.Contains(h.m.RenderString(), "1/2") {
		t.Errorf("status bar should keep 1/2 after Enter")
	}

	// 'n' moves to 2/2; 'N' moves back to 1/2.
	h.press("n")
	if !strings.Contains(h.m.RenderString(), "2/2") {
		t.Errorf("after n, status bar should show 2/2")
	}
	h.press("N")
	if !strings.Contains(h.m.RenderString(), "1/2") {
		t.Errorf("after N, status bar should show 1/2")
	}

	// No match -> 0/0 in status bar.
	h.press("/")
	// Clear existing query by opening fresh via Esc then '/'.
	h.press("esc")
	if strings.Contains(h.m.RenderString(), "1/2") {
		t.Errorf("Esc should clear search highlights")
	}
	h.press("/")
	for _, ch := range "zzzzz" {
		h.press(string(ch))
	}
	if !strings.Contains(h.m.RenderString(), "0/0") {
		t.Errorf("status bar should show 0/0 when no match")
	}
	h.press("esc")

	// Line jump via Ctrl+G: non-numeric does not move cursor; > total lines clamps to last line.
	h.m.ActiveViewer().CursorLine = 1
	h.press("ctrl+g")
	if v := h.m.View(); v.Cursor == nil {
		t.Errorf("View.Cursor should be non-nil during line jump input")
	}
	for _, ch := range "abc" {
		h.press(string(ch))
	}
	h.press("enter")
	if h.m.ActiveViewer().CursorLine != 1 {
		t.Errorf("non-numeric line jump moved cursor to %d, want 1", h.m.ActiveViewer().CursorLine)
	}

	h.press(":")
	for _, ch := range "999" {
		h.press(string(ch))
	}
	h.press("enter")
	if h.m.ActiveViewer().CursorLine != len(h.m.ActiveViewer().Lines)-1 {
		t.Errorf("oversized line jump cursor = %d, want last line %d",
			h.m.ActiveViewer().CursorLine, len(h.m.ActiveViewer().Lines)-1)
	}
}

func TestM2AutoReveal(t *testing.T) {
	root := makeM2SampleDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.Explorer.AutoReveal = true

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: filepath.Join(root, "alpha.go"),
		PlainTheme:  true,
	}, 120, 30)

	// Open nested file internal/git/diff.go (unexpanded folders internal & git) in a second tab.
	diffPath := filepath.Join(root, "internal/git/diff.go")
	h.execImmediate(h.m.openPinnedFile(diffPath))
	// Switch back to alpha.go, then switch to diff.go with '}' while focused in editor.
	h.m.Focus = FocusEditor
	h.execImmediate(h.press("{")) // alpha.go
	h.execImmediate(h.press("}")) // diff.go -> triggers auto-reveal

	row, ok := h.m.Explorer.SelectedRow()
	if !ok || row.Node == nil || row.Node.Path != diffPath {
		t.Fatalf("auto-reveal should expand internal/git and select diff.go, got %+v", row)
	}

	// With auto_reveal = false, switching tabs must NOT change explorer selection.
	h.m.Cfg.Explorer.AutoReveal = false
	h.execImmediate(h.press("{")) // back to alpha.go
	row2, ok := h.m.Explorer.SelectedRow()
	if !ok || row2.Node == nil || row2.Node.Path != diffPath {
		t.Fatalf("with auto_reveal=false, selection changed to %+v, want %q", row2, diffPath)
	}
}

func TestM2ExternalEditorAndClipboard(t *testing.T) {
	root := makeM2SampleDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.Open.Default = "gui"

	var guiCmd *exec.Cmd
	var termCmd *exec.Cmd
	var termCb tea.ExecCallback
	var copiedText string

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: filepath.Join(root, "alpha.go"),
		PlainTheme:  true,
		OpenerDeps: opener.Deps{
			Getenv: func(k string) string {
				if k == "EDITOR" {
					return "nvim"
				}
				return ""
			},
			LookPath: func(name string) (string, error) {
				return "/usr/local/bin/" + name, nil
			},
			StartAndReap: func(cmd *exec.Cmd) error {
				guiCmd = cmd
				return nil
			},
		},
		ClipboardDeps: opener.ClipboardDeps{
			GOOS: "darwin",
			LookPath: func(name string) (string, error) {
				return "/usr/bin/" + name, nil
			},
			WriteStdin: func(_ string, _ []string, data string) error {
				copiedText = data
				return nil
			},
		},
		ExecProcess: func(cmd *exec.Cmd, cb tea.ExecCallback) tea.Cmd {
			termCmd = cmd
			termCb = cb
			return func() tea.Msg {
				if cb != nil {
					return cb(nil)
				}
				return nil
			}
		},
	}, 120, 24)

	// 1. In sidebar on alpha.go: 'e' launches GUI editor at line 1.
	h.press("e")
	wantGUI := []string{"/usr/local/bin/code", "-g", filepath.Join(root, "alpha.go") + ":1"}
	if guiCmd == nil || !reflect.DeepEqual(guiCmd.Args, wantGUI) {
		t.Fatalf("sidebar 'e' cmd = %v, want %v", guiCmd, wantGUI)
	}

	// 2. In editor on line 3: 'e' launches GUI at line 3, 'E' launches terminal editor at line 3 and reloads on exit!
	h.press("tab")
	h.press("j")
	h.press("j") // line 3 (0-based 2)
	guiCmd = nil
	h.press("e")
	wantGUI3 := []string{"/usr/local/bin/code", "-g", filepath.Join(root, "alpha.go") + ":3"}
	if guiCmd == nil || !reflect.DeepEqual(guiCmd.Args, wantGUI3) {
		t.Fatalf("editor 'e' cmd = %v, want %v", guiCmd, wantGUI3)
	}

	// Simulate editing alpha.go while terminal editor runs.
	cmd := h.press("E")
	wantTerm := []string{"/usr/local/bin/nvim", "+3", filepath.Join(root, "alpha.go")}
	if termCmd == nil || !reflect.DeepEqual(termCmd.Args, wantTerm) || termCb == nil {
		t.Fatalf("editor 'E' terminal cmd = %v, want %v", termCmd, wantTerm)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha.go"), []byte("package alpha\n// edited in vi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Run ExecProcess callback -> TerminalEditorDoneMsg -> reloads alpha.go!
	doneMsg := cmd()
	reloadCmd := h.send(doneMsg)
	h.execImmediate(reloadCmd)
	if len(h.m.ActiveViewer().Lines) != 2 || h.m.ActiveViewer().Lines[1] != "// edited in vi" {
		t.Errorf("after terminal editor exit, viewer did not reload edited content: %q", h.m.ActiveViewer().Lines)
	}

	// 3. Clipboard copy: editor 'y' copies relative path, sidebar 'y' relative, 'Y' absolute.
	h.press("y")
	if copiedText != "alpha.go" || !h.m.Toast.Active() || h.m.Toast.Kind != overlay.ToastSuccess {
		t.Errorf("editor y copy: text=%q toast=%+v", copiedText, h.m.Toast)
	}
	h.press("shift+tab") // sidebar
	h.press("Y")
	if copiedText != filepath.Join(root, "alpha.go") {
		t.Errorf("sidebar Y copy: text=%q, want abs path", copiedText)
	}

	// 4. Missing `code` binary shows dedicated VS Code guidance toast.
	h.m.OpenerDeps.LookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	h.press("e")
	if !h.m.Toast.Active() || !strings.Contains(h.m.Toast.Message, "Install 'code' command in PATH") {
		t.Errorf("missing code toast = %q, want VS Code guidance", h.m.Toast.Message)
	}
}

func TestM2HighlightCacheAndInvalidSyntaxThemeWarning(t *testing.T) {
	root := makeM2SampleDir(t)
	fixedNow := func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.Editor.SyntaxTheme = "no-such-theme-xyz"

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: filepath.Join(root, "alpha.go"),
		PlainTheme:  true,
		Now:         fixedNow,
	}, 120, 24)

	if !h.m.Toast.Active() || h.m.Toast.Kind != overlay.ToastWarning {
		t.Errorf("invalid syntax_theme should trigger warning toast, got %+v", h.m.Toast)
	}
	if h.m.ActiveViewer().LanguageName() != "Go" {
		t.Errorf("LanguageName = %q, want Go", h.m.ActiveViewer().LanguageName())
	}
	if h.m.HighlightCache.Len() != 1 {
		t.Errorf("HighlightCache.Len() = %d, want 1", h.m.HighlightCache.Len())
	}

	// Plain text file reports "Plain Text" in status bar.
	h.execImmediate(h.m.openPinnedFile(filepath.Join(root, "plainfile")))
	if h.m.ActiveViewer().LanguageName() != "Plain Text" {
		t.Errorf("plainfile LanguageName = %q, want Plain Text", h.m.ActiveViewer().LanguageName())
	}
	if !strings.Contains(h.m.RenderString(), "Plain Text  ?:ヘルプ") {
		t.Errorf("status bar missing 'Plain Text  ?:ヘルプ'")
	}
}

func TestM2GoldensTabBarBreadcrumbsAndHelp(t *testing.T) {
	root := makeDeterministicFixtureDir(t)
	fixedNow := func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }
	baseCfg := func() config.Config {
		c := config.Default()
		c.UI.Icons = "ascii"
		return c
	}

	// 1. Tab bar overflow golden at 80x24 and multi-tab at 200x50.
	t.Run("tabs_overflow_80x24", func(t *testing.T) {
		ovRoot := makeDeterministicFixtureDir(t)
		h := newHarness(t, Options{Config: baseCfg(), RootDir: ovRoot, PlainTheme: true, Now: fixedNow}, 80, 24)
		for _, rel := range []string{"README.md", "cmd/codeview/main.go", "internal/app/model.go", "app.bin", "logo.png"} {
			h.execImmediate(h.m.openPinnedFile(filepath.Join(ovRoot, rel)))
		}
		// Add one more file to guarantee overflow at 80 cols (editor width = 55).
		extra := filepath.Join(ovRoot, "extra_settings_file.go")
		if err := os.WriteFile(extra, []byte("package extra\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		h.execImmediate(h.m.openPreviewFile(extra))
		h.m.Focus = FocusEditor
		got := h.m.RenderString()
		if !strings.Contains(strings.Split(got, "\n")[0], "‹ ") {
			t.Errorf("expected tab bar overflow indicator ‹ on line 0: %q", strings.Split(got, "\n")[0])
		}
		assertGolden(t, "tabs_overflow_80x24", got, 80, 24)
	})

	t.Run("tabs_wide_200x50", func(t *testing.T) {
		h := newHarness(t, Options{Config: baseCfg(), RootDir: root, PlainTheme: true, Now: fixedNow}, 200, 50)
		for _, rel := range []string{"README.md", "cmd/codeview/main.go", "internal/app/model.go"} {
			h.execImmediate(h.m.openPinnedFile(filepath.Join(root, rel)))
		}
		h.m.Focus = FocusEditor
		assertGolden(t, "tabs_wide_200x50", h.m.RenderString(), 200, 50)
	})

	// 2. Breadcrumbs with › separator and hidden when ui.breadcrumbs = false.
	t.Run("breadcrumbs_nested_80x24", func(t *testing.T) {
		h := newHarness(t, Options{
			Config:      baseCfg(),
			RootDir:     root,
			InitialFile: filepath.Join(root, "internal/app/model.go"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 80, 24)
		got := h.m.RenderString()
		if !strings.Contains(strings.Split(got, "\n")[1], "internal › app › model.go") {
			t.Errorf("expected breadcrumb 'internal › app › model.go' on line 1: %q", strings.Split(got, "\n")[1])
		}
		assertGolden(t, "breadcrumbs_nested_80x24", got, 80, 24)
	})

	t.Run("breadcrumbs_hidden_80x24", func(t *testing.T) {
		cfg := baseCfg()
		cfg.UI.Breadcrumbs = false
		h := newHarness(t, Options{
			Config:      cfg,
			RootDir:     root,
			InitialFile: filepath.Join(root, "internal/app/model.go"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 80, 24)
		if !h.m.CurrentRects().Breadcrumbs.Empty() {
			t.Fatal("Breadcrumbs rect should be empty when ui.breadcrumbs = false")
		}
		assertGolden(t, "breadcrumbs_hidden_80x24", h.m.RenderString(), 80, 24)
	})

	// 3. Help overlay goldens for Explorer and FileViewer, plus q/Esc/F1 behavior.
	t.Run("help_explorer_and_viewer_100x30", func(t *testing.T) {
		h := newHarness(t, Options{
			Config:      baseCfg(),
			RootDir:     root,
			InitialFile: filepath.Join(root, "internal/app/model.go"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 100, 30)

		// Open help while Explorer is focused.
		h.press("?")
		if h.m.Focus != FocusOverlay || !h.m.Help.Active() {
			t.Fatal("'?' should open help overlay")
		}
		assertGolden(t, "help_explorer_100x30", h.m.RenderString(), 100, 30)

		// Pressing 'q' while help is open closes help WITHOUT quitting!
		cmd := h.press("q")
		if cmd != nil {
			if _, isQuit := cmd().(tea.QuitMsg); isQuit {
				t.Fatal("'q' inside help must NOT quit app")
			}
		}
		if h.m.Help.Active() || h.m.Focus != FocusSidebar {
			t.Fatalf("after q in help: active=%v focus=%v, want false FocusSidebar", h.m.Help.Active(), h.m.Focus)
		}

		// Focus editor and open help with F1.
		h.press("tab")
		h.press("f1")
		if h.m.Focus != FocusOverlay || !h.m.Help.Active() {
			t.Fatal("F1 should open help overlay")
		}
		assertGolden(t, "help_viewer_100x30", h.m.RenderString(), 100, 30)

		// Esc closes help and restores FocusEditor.
		h.press("esc")
		if h.m.Help.Active() || h.m.Focus != FocusEditor {
			t.Fatalf("after Esc in help: active=%v focus=%v, want false FocusEditor", h.m.Help.Active(), h.m.Focus)
		}
	})
}
