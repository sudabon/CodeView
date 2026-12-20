package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/editor/viewer"
	"github.com/sudabon/codeview/internal/fstree"
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/sidebar/activitybar"
)

// harness drives app.Model directly with Bubble Tea messages for deterministic operational tests.
type harness struct {
	t *testing.T
	m Model
}

func newHarness(t *testing.T, opts Options, w, h int) *harness {
	t.Helper()
	m := New(opts)
	hm := &harness{t: t, m: m}
	hm.send(tea.WindowSizeMsg{Width: w, Height: h})
	// Load root directory synchronously.
	msg := hm.m.Explorer.Tree.LoadRootCmd()()
	hm.send(msg)
	if opts.InitialFile != "" {
		fmsg := hm.m.loadFileCmdWithGen(opts.InitialFile, hm.m.initialLoadGen)()
		nextCmd := hm.send(fmsg)
		hm.execImmediate(nextCmd)
	}
	return hm
}

func (h *harness) send(msg tea.Msg) tea.Cmd {
	next, cmd := h.m.Update(msg)
	h.m = next.(Model)
	return cmd
}

func (h *harness) press(k string) tea.Cmd {
	return h.send(keyMsg(k))
}

// execImmediate runs non-tick commands (DirLoadedMsg, FileLoadedMsg, highlight.DoneMsg, ToastMsg)
// immediately without blocking on multi-second tea.Tick timers.
func (h *harness) execImmediate(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	ch := make(chan tea.Msg, 1)
	go func() {
		ch <- cmd()
	}()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(200 * time.Millisecond):
		return
	}
	if msg == nil {
		return
	}
	switch v := msg.(type) {
	case tea.BatchMsg:
		for _, sub := range v {
			h.execImmediate(sub)
		}
	case fstree.DirLoadedMsg, viewer.FileLoadedMsg, highlight.DoneMsg, ToastMsg,
		RepoDetectedMsg, git.StatusMsg, git.IgnoredMsg, git.DiffMsg, FileStatMsg,
		overlay.QuickOpenLoadedMsg:
		nextCmd := h.send(v)
		h.execImmediate(nextCmd)
	}
}

func keyMsg(k string) tea.KeyPressMsg {
	switch k {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "f1":
		return tea.KeyPressMsg{Code: tea.KeyF1}
	case "f5":
		return tea.KeyPressMsg{Code: tea.KeyF5}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+b":
		return tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl}
	case "ctrl+d":
		return tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	case "ctrl+g":
		return tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	case "ctrl+shift+e":
		return tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl | tea.ModShift}
	case "ctrl+shift+g":
		return tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl | tea.ModShift}
	default:
		r := []rune(k)
		return tea.KeyPressMsg{Code: r[0], Text: k}
	}
}

func makeSampleDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"cmd/codeview", "internal/app"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"cmd/codeview/main.go":  "package main\nfunc main() {}\n",
		"internal/app/model.go": "package app\ntype Model struct{}\n",
		"a.go":                  "package root\n// line 2\n// line 3\n// line 4\n// line 5\n// line 6\n// line 7\n// line 8\n// line 9\n// line 10\n",
		"b.go":                  "package b\n",
		"c.go":                  "package c\n",
	}
	for rel, body := range files {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestViewDeclaresTerminalModes(t *testing.T) {
	root := makeSampleDir(t)

	cfg := config.Default()
	cfg.UI.Mouse = true
	h := newHarness(t, Options{Config: cfg, RootDir: root, PlainTheme: true}, 120, 40)
	v := h.m.View()
	if !v.AltScreen {
		t.Error("AltScreen = false, want true")
	}
	if !v.ReportFocus {
		t.Error("ReportFocus = false, want true")
	}
	if v.MouseMode != tea.MouseModeAllMotion {
		t.Errorf("MouseMode = %v, want MouseModeAllMotion", v.MouseMode)
	}

	// Mouse disabled -> MouseModeNone.
	cfg.UI.Mouse = false
	h2 := newHarness(t, Options{Config: cfg, RootDir: root, PlainTheme: true}, 120, 40)
	if v2 := h2.m.View(); v2.MouseMode != tea.MouseModeNone {
		t.Errorf("with Mouse=false, MouseMode = %v, want MouseModeNone", v2.MouseMode)
	}

	// q emits QuitMsg.
	cmd := h.press("q")
	if cmd == nil {
		t.Fatal("q should return tea.Quit cmd")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Errorf("q cmd returned %T, want tea.QuitMsg", cmd())
	}
}

func TestFocusGlobalKeysAndFilterOverlay(t *testing.T) {
	root := makeSampleDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	h := newHarness(t, Options{Config: cfg, RootDir: root, PlainTheme: true}, 120, 40)

	// Tab / Shift+Tab switches between sidebar and editor.
	if h.m.Focus != FocusSidebar {
		t.Fatalf("initial focus = %v, want FocusSidebar", h.m.Focus)
	}
	h.press("tab")
	if h.m.Focus != FocusEditor {
		t.Fatalf("after Tab: focus = %v, want FocusEditor", h.m.Focus)
	}
	h.press("shift+tab")
	if h.m.Focus != FocusSidebar {
		t.Fatalf("after Shift+Tab: focus = %v, want FocusSidebar", h.m.Focus)
	}

	// 2 and Ctrl+Shift+G switch to SCM view and focus sidebar.
	h.press("tab") // move to editor
	h.press("2")
	if h.m.ActivityBar.Active != activitybar.ViewSCM || h.m.Focus != FocusSidebar {
		t.Fatalf("after 2: view=%v focus=%v", h.m.ActivityBar.Active, h.m.Focus)
	}
	if !strings.Contains(h.m.RenderString(), "ソース管理") {
		t.Errorf("SCM view should render ソース管理")
	}

	// 1 / Ctrl+Shift+E switches back to Explorer.
	h.press("ctrl+shift+e")
	if h.m.ActivityBar.Active != activitybar.ViewExplorer || h.m.Focus != FocusSidebar {
		t.Fatalf("after Ctrl+Shift+E: view=%v focus=%v", h.m.ActivityBar.Active, h.m.Focus)
	}

	// < / > adjusts sidebar width and preserves across resize.
	startW := h.m.CurrentRects().Sidebar.W // 120/4 = 30
	h.press(">")
	if got := h.m.CurrentRects().Sidebar.W; got != startW+1 {
		t.Errorf("after >: sidebar width = %d, want %d", got, startW+1)
	}
	h.press("<")
	h.press("<")
	if got := h.m.CurrentRects().Sidebar.W; got != startW-1 {
		t.Errorf("after << : sidebar width = %d, want %d", got, startW-1)
	}
	h.send(tea.WindowSizeMsg{Width: 160, Height: 40})
	if got := h.m.CurrentRects().Sidebar.W; got != startW-1 {
		t.Errorf("after resize: sidebar width = %d, want preserved %d", got, startW-1)
	}

	// Ctrl+B toggles sidebar visibility.
	h.press("ctrl+b")
	if h.m.LayoutState.SidebarVisible || h.m.Focus != FocusEditor {
		t.Fatalf("after Ctrl+B close: visible=%v focus=%v", h.m.LayoutState.SidebarVisible, h.m.Focus)
	}
	h.press("ctrl+b")
	if !h.m.LayoutState.SidebarVisible {
		t.Fatal("after second Ctrl+B: sidebar should be visible")
	}

	// Filter overlay captures 'q' (does NOT quit!) while Ctrl+C DOES quit.
	h.press("1") // focus explorer
	h.press("/")
	if h.m.Focus != FocusOverlay || !h.m.FilterInput.Active() {
		t.Fatalf("after /: focus=%v filterActive=%v", h.m.Focus, h.m.FilterInput.Active())
	}
	// Cursor should be set when input is active.
	if v := h.m.View(); v.Cursor == nil {
		t.Errorf("View.Cursor should be non-nil while filter input is active")
	}
	cmd := h.press("q")
	if cmd != nil {
		if _, isQuit := cmd().(tea.QuitMsg); isQuit {
			t.Fatal("pressing 'q' inside filter input MUST NOT quit")
		}
	}
	if h.m.FilterInput.Value() != "q" {
		t.Errorf("FilterInput.Value = %q, want %q", h.m.FilterInput.Value(), "q")
	}
	// Ctrl+C quits even inside filter input.
	quitCmd := h.press("ctrl+c")
	if quitCmd == nil {
		t.Fatal("Ctrl+C inside filter input must quit")
	}
	if _, isQuit := quitCmd().(tea.QuitMsg); !isQuit {
		t.Fatalf("Ctrl+C returned %T, want tea.QuitMsg", quitCmd())
	}
	// Esc cancels filter and returns to sidebar.
	h.press("esc")
	if h.m.Focus != FocusSidebar || h.m.FilterInput.Active() || h.m.Explorer.Tree.Filter != "" {
		t.Fatalf("after Esc: focus=%v active=%v filter=%q", h.m.Focus, h.m.FilterInput.Active(), h.m.Explorer.Tree.Filter)
	}
}

func TestAutoPreviewDebounceAndDisable(t *testing.T) {
	root := makeSampleDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.Explorer.AutoPreview = true
	h := newHarness(t, Options{Config: cfg, RootDir: root, PlainTheme: true}, 120, 40)

	// Root entries: [cmd, internal, a.go, b.go, c.go]
	// Move down rapidly onto a.go (index 2), b.go (index 3), c.go (index 4).
	h.press("j") // internal
	h.press("j") // a.go -> seq 1
	seqA := h.m.previewSeq
	h.press("j") // b.go -> seq 2
	seqB := h.m.previewSeq
	h.press("j") // c.go -> seq 3
	seqC := h.m.previewSeq

	if !(seqA < seqB && seqB < seqC) {
		t.Fatalf("expected strictly increasing preview seqs, got %d, %d, %d", seqA, seqB, seqC)
	}

	// Stale ticks for a.go and b.go must be ignored.
	if cmd := h.send(PreviewTickMsg{Seq: seqA, Path: filepath.Join(root, "a.go")}); cmd != nil {
		t.Fatal("stale PreviewTickMsg for a.go should be discarded")
	}
	if cmd := h.send(PreviewTickMsg{Seq: seqB, Path: filepath.Join(root, "b.go")}); cmd != nil {
		t.Fatal("stale PreviewTickMsg for b.go should be discarded")
	}

	// Latest tick for c.go loads c.go while keeping focus in sidebar.
	cmd := h.send(PreviewTickMsg{Seq: seqC, Path: filepath.Join(root, "c.go")})
	h.execImmediate(cmd)
	if av := h.m.ActiveViewer(); av == nil || av.Path != filepath.Join(root, "c.go") {
		t.Errorf("ActiveViewer.Path = %v, want c.go", av)
	}
	if h.m.Focus != FocusSidebar {
		t.Errorf("auto-preview should keep focus in sidebar, got %v", h.m.Focus)
	}

	// With AutoPreview = false, cursor movement does not schedule preview.
	cfg.Explorer.AutoPreview = false
	h2 := newHarness(t, Options{Config: cfg, RootDir: root, PlainTheme: true}, 120, 40)
	h2.press("j")
	h2.press("j") // a.go
	if h2.m.previewSeq != 0 {
		t.Errorf("with AutoPreview=false, previewSeq = %d, want 0", h2.m.previewSeq)
	}
}

func TestMouseHitTestingWheelBorderDragAndHover(t *testing.T) {
	root := makeSampleDir(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: filepath.Join(root, "a.go"),
		PlainTheme:  true,
		Now:         func() time.Time { return now },
	}, 120, 20)

	r := h.m.CurrentRects()

	// 1. Wheel over editor scrolls editor WITHOUT moving focus away from sidebar.
	if h.m.Focus != FocusSidebar {
		t.Fatalf("focus = %v, want FocusSidebar", h.m.Focus)
	}
	h.send(tea.MouseWheelMsg{X: r.Content.X + 5, Y: r.Content.Y + 2, Button: tea.MouseWheelDown})
	if h.m.Focus != FocusSidebar {
		t.Errorf("wheel over editor moved focus to %v", h.m.Focus)
	}
	// Make a.go scrollable with smaller height to verify ScrollY moved.
	h.send(tea.WindowSizeMsg{Width: 120, Height: 10})
	rSmall := h.m.CurrentRects()
	h.send(tea.MouseWheelMsg{X: rSmall.Content.X + 5, Y: rSmall.Content.Y + 1, Button: tea.MouseWheelDown})
	if h.m.ActiveViewer().ScrollY == 0 {
		t.Errorf("wheel down over editor did not scroll viewer")
	}
	if h.m.Focus != FocusSidebar {
		t.Errorf("wheel down moved focus away from sidebar")
	}

	// Restore 120x20.
	h.send(tea.WindowSizeMsg{Width: 120, Height: 20})
	r = h.m.CurrentRects()

	// 2. Border drag resizes sidebar by +5 and persists across resize.
	startW := r.Sidebar.W
	h.send(tea.MouseClickMsg{X: r.Border.X, Y: 5, Button: tea.MouseLeft})
	h.send(tea.MouseMotionMsg{X: r.Border.X + 5, Y: 5})
	h.send(tea.MouseReleaseMsg{X: r.Border.X + 5, Y: 5, Button: tea.MouseLeft})
	if got := h.m.CurrentRects().Sidebar.W; got != startW+5 {
		t.Errorf("after border drag +5: width = %d, want %d", got, startW+5)
	}
	h.send(tea.WindowSizeMsg{Width: 150, Height: 25})
	if got := h.m.CurrentRects().Sidebar.W; got != startW+5 {
		t.Errorf("after resize: dragged width = %d, want %d", got, startW+5)
	}

	// 3. Hover highlight only activates when AllMotionMouse is supported.
	r = h.m.CurrentRects()
	h.send(tea.MouseMotionMsg{X: r.Sidebar.X + 2, Y: 2})
	if h.m.Explorer.HoverRow != -1 {
		t.Errorf("HoverRow = %d when AllMotionMouse=false, want -1", h.m.Explorer.HoverRow)
	}
	h.send(tea.ModeReportMsg{Mode: ansi.ModeMouseAnyEvent, Value: ansi.ModeSet})
	h.send(tea.MouseMotionMsg{X: r.Sidebar.X + 2, Y: 2})
	if h.m.Explorer.HoverRow != 0 {
		t.Errorf("HoverRow = %d when AllMotionMouse=true, want 0", h.m.Explorer.HoverRow)
	}

	// 4. Activity bar click switches to SCM, re-click closes sidebar.
	h.send(tea.MouseClickMsg{X: r.ActivityBar.X + 1, Y: activitybar.RowSCM, Button: tea.MouseLeft})
	if h.m.ActivityBar.Active != activitybar.ViewSCM || !h.m.LayoutState.SidebarVisible {
		t.Fatalf("click SCM icon failed: active=%v vis=%v", h.m.ActivityBar.Active, h.m.LayoutState.SidebarVisible)
	}
	h.send(tea.MouseClickMsg{X: r.ActivityBar.X + 1, Y: activitybar.RowSCM, Button: tea.MouseLeft})
	if h.m.LayoutState.SidebarVisible {
		t.Fatal("re-clicking active SCM icon should close sidebar")
	}

	// 5. Re-open Explorer and double-click a file row -> opens & focuses editor.
	h.send(tea.MouseClickMsg{X: r.ActivityBar.X + 1, Y: activitybar.RowExplorer, Button: tea.MouseLeft})
	r = h.m.CurrentRects()
	// Row index 3 (localY = 5) is b.go ([cmd, internal, a.go, b.go, c.go])
	cmd1 := h.send(tea.MouseClickMsg{X: r.Sidebar.X + 4, Y: 5, Button: tea.MouseLeft})
	h.execImmediate(cmd1)
	if h.m.ActiveViewer().Path != filepath.Join(root, "b.go") || h.m.Focus != FocusSidebar {
		t.Fatalf("single click b.go: path=%q focus=%v", h.m.ActiveViewer().Path, h.m.Focus)
	}
	now = now.Add(100 * time.Millisecond)
	cmd2 := h.send(tea.MouseClickMsg{X: r.Sidebar.X + 4, Y: 5, Button: tea.MouseLeft})
	h.execImmediate(cmd2)
	if h.m.ActiveViewer().Path != filepath.Join(root, "b.go") || h.m.Focus != FocusEditor {
		t.Fatalf("double click b.go: path=%q focus=%v, want FocusEditor", h.m.ActiveViewer().Path, h.m.Focus)
	}
}

func TestInitialFileSelectionAndReloadExpanded(t *testing.T) {
	root := makeSampleDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	target := filepath.Join(root, "b.go")

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: target,
		PlainTheme:  true,
	}, 120, 40)

	// Selected row in explorer must be b.go and viewer must show b.go.
	row, ok := h.m.Explorer.SelectedRow()
	if !ok || row.Node == nil || row.Node.Path != target {
		t.Fatalf("initial selected row = %+v, want %q", row, target)
	}
	if h.m.ActiveViewer().Path != target {
		t.Fatalf("ActiveViewer.Path = %q, want %q", h.m.ActiveViewer().Path, target)
	}

	// Expand cmd/codeview and add a new file on disk, then press 'r' to reload.
	h.press("g") // cmd
	h.execImmediate(h.press("l"))
	h.execImmediate(h.press("l")) // expand compacted cmd/codeview

	newFile := filepath.Join(root, "cmd", "codeview", "added.go")
	if err := os.WriteFile(newFile, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("package b\n// updated\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.execImmediate(h.press("r"))

	if h.m.Explorer.Tree.FindByPath(newFile) == nil {
		t.Fatal("reload ('r') did not discover new file in expanded folder")
	}
	if len(h.m.ActiveViewer().Lines) != 2 || h.m.ActiveViewer().Lines[1] != "// updated" {
		t.Errorf("reload ('r') did not refresh viewer content: %q", h.m.ActiveViewer().Lines)
	}
}

func TestStartupSCMViewAndActivityBarHiddenConfig(t *testing.T) {
	root := makeSampleDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.UI.ActivityBar = false

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialView: "scm",
		PlainTheme:  true,
	}, 120, 40)

	if h.m.ActivityBar.Active != activitybar.ViewSCM {
		t.Fatalf("InitialView=scm did not activate SCM")
	}
	if !h.m.CurrentRects().ActivityBar.Empty() {
		t.Fatalf("ui.activity_bar=false should hide activity bar")
	}
	if !strings.Contains(h.m.RenderString(), "ソース管理") {
		t.Errorf("expected ソース管理 in output")
	}
}

func TestPanicRecoveryLogsStackAndReturnsErrProgramPanic(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "codeview.log")
	logger, err := NewLogger(false, logPath)
	if err != nil {
		t.Fatal(err)
	}

	type triggerPanicMsg struct{}
	pm := panicTestModel{logger: logger}
	var out bytes.Buffer
	p := tea.NewProgram(
		pm,
		tea.WithInput(bytes.NewReader(nil)),
		tea.WithOutput(&out),
		tea.WithoutRenderer(),
		tea.WithoutSignals(),
	)

	go func() {
		time.Sleep(10 * time.Millisecond)
		p.Send(triggerPanicMsg{})
	}()

	_, runErr := p.Run()
	if !errors.Is(runErr, tea.ErrProgramPanic) {
		t.Fatalf("Run() err = %v, want tea.ErrProgramPanic", runErr)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("expected panic log to be written: %v", err)
	}
	if !strings.Contains(string(data), "PANIC: deliberate test panic") {
		t.Errorf("panic log missing message: %q", string(data))
	}
}

type panicTestModel struct {
	logger *Logger
}

func (p panicTestModel) Init() tea.Cmd { return nil }

func (p panicTestModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer CapturePanic(p.logger)
	if _, ok := msg.(tea.WindowSizeMsg); !ok {
		panic("deliberate test panic")
	}
	return p, nil
}

func (p panicTestModel) View() tea.View {
	return tea.NewView("")
}
