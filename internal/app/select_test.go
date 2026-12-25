package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/opener"
	"github.com/sudabon/codeview/internal/overlay"
)

// selectHarness opens a.go of the sample directory and records clipboard writes.
type selectHarness struct {
	*harness
	root   string
	copied string
	copies int
}

func newSelectHarness(t *testing.T, w, h int, tweak func(*Options)) *selectHarness {
	t.Helper()
	root := makeSampleDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	sh := &selectHarness{root: root}
	opts := Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: filepath.Join(root, "a.go"),
		PlainTheme:  true,
		ClipboardDeps: opener.ClipboardDeps{
			GOOS:     "darwin",
			LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
			WriteStdin: func(_ string, _ []string, data string) error {
				sh.copied = data
				sh.copies++
				return nil
			},
		},
	}
	if tweak != nil {
		tweak(&opts)
	}
	sh.harness = newHarness(t, opts, w, h)
	return sh
}

func (h *selectHarness) mouseDown(x, y int) tea.Cmd {
	return h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *selectHarness) mouseDrag(x, y int) tea.Cmd {
	return h.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *selectHarness) mouseUp(x, y int) tea.Cmd {
	return h.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *selectHarness) drag(x0, y0, x1, y1 int) {
	h.mouseDown(x0, y0)
	h.mouseDrag(x1, y1)
	h.mouseUp(x1, y1)
}

var reversed = regexp.MustCompile(`\x1b\[7m([^\x1b]*)\x1b\[m`)

// highlighted returns the text drawn in reverse video, one entry per screen line.
func (h *selectHarness) highlighted() string {
	var out []string
	for _, line := range strings.Split(h.m.RenderString(), "\n") {
		if m := reversed.FindStringSubmatch(line); m != nil {
			out = append(out, m[1])
		}
	}
	return strings.Join(out, "|")
}

// body returns the screen without styling and without the status bar.
func (h *selectHarness) body() string {
	lines := strings.Split(ansi.Strip(h.m.RenderString()), "\n")
	return strings.Join(lines[:len(lines)-1], "\n")
}

// In a.go the line numbers take 5 cells, so text starts at Content.X+5.
const gutter = 5

func TestEditorDragCopiesOnRelease(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	c := h.m.CurrentRects().Content
	before := h.body()

	h.mouseDown(c.X+gutter, c.Y)
	h.mouseDrag(c.X+gutter+2, c.Y+1)
	if h.copies != 0 {
		t.Fatalf("copied %q before the button was released", h.copied)
	}
	if got := h.highlighted(); got != "package root|// " {
		t.Errorf("highlight while dragging = %q", got)
	}
	h.mouseUp(c.X+gutter+2, c.Y+1)

	if h.copied != "package root\n// " || h.copies != 1 {
		t.Errorf("copied = %q (%d times)", h.copied, h.copies)
	}
	if h.m.Toast.Message != "2行コピーしました" || h.m.Toast.Kind != overlay.ToastSuccess {
		t.Errorf("toast = %+v", h.m.Toast)
	}
	if got := h.highlighted(); got != "package root|// " {
		t.Errorf("highlight after release = %q", got)
	}
	if got := h.body(); got != before {
		t.Errorf("selecting changed the text on screen:\n%s\nwant:\n%s", got, before)
	}

	h.drag(c.X+gutter+8, c.Y, c.X+gutter, c.Y) // backwards on one line
	if h.copied != "package r" || !strings.Contains(h.m.Toast.Message, "package r") {
		t.Errorf("single line: copied = %q, toast = %q", h.copied, h.m.Toast.Message)
	}
}

func TestEditorDragIsClampedToEditor(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	r := h.m.CurrentRects()
	h.drag(r.Content.X+gutter+3, r.Content.Y+2, r.Sidebar.X+3, r.Content.Y+1)
	if h.copied != "// line 2\n// l" {
		t.Errorf("copied = %q", h.copied)
	}
	h.drag(r.Content.X+gutter, r.Content.Y+8, r.Content.X+gutter+1, r.StatusBar.Y)
	if h.copied != "// line 9\n// line 10" {
		t.Errorf("dragging below the text: copied = %q", h.copied)
	}
}

func TestPlainClickDoesNotCopy(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	c := h.m.CurrentRects().Content
	h.mouseDown(c.X+gutter, c.Y+3)
	h.mouseDrag(c.X+gutter, c.Y+3) // jitter within the cell
	h.mouseUp(c.X+gutter, c.Y+3)
	if h.copies != 0 || h.highlighted() != "" || h.m.Toast.Active() {
		t.Errorf("click selected text: copied=%q highlight=%q toast=%q", h.copied, h.highlighted(), h.m.Toast.Message)
	}
	if got := h.m.ActiveViewer().CursorLine; got != 3 || h.m.Focus != FocusEditor {
		t.Errorf("CursorLine = %d, focus = %v", got, h.m.Focus)
	}
	// Nothing but blank cells: no copy, no notification.
	h.drag(c.X+60, c.Y, c.X+70, c.Y)
	if h.copies != 0 || h.m.Toast.Active() || h.m.sel.active {
		t.Errorf("blank selection: copies=%d toast=%q active=%v", h.copies, h.m.Toast.Message, h.m.sel.active)
	}
}

func TestEscAndNextClickClearSelection(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	c := h.m.CurrentRects().Content
	h.drag(c.X+gutter, c.Y, c.X+gutter+3, c.Y)
	if h.highlighted() != "pack" {
		t.Fatalf("highlight = %q", h.highlighted())
	}
	h.press("esc")
	if h.highlighted() != "" {
		t.Error("Esc should clear the selection")
	}
	h.drag(c.X+gutter, c.Y, c.X+gutter+3, c.Y)
	h.mouseDown(c.X+gutter, c.Y+2)
	if h.highlighted() != "" {
		t.Error("the next click should clear the selection")
	}
}

func TestSuperCCopiesAgainAndKeepsSelection(t *testing.T) {
	superC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModSuper}
	h := newSelectHarness(t, 120, 20, nil)
	c := h.m.CurrentRects().Content
	h.send(superC)
	if h.copies != 0 {
		t.Error("nothing is selected, nothing to copy")
	}
	h.drag(c.X+gutter, c.Y, c.X+gutter+3, c.Y)
	h.copied = "something else"
	h.send(superC)
	if h.copied != "pack" || h.copies != 2 || h.highlighted() != "pack" {
		t.Errorf("copied = %q (%d times), highlight = %q", h.copied, h.copies, h.highlighted())
	}
}

func TestWheelDuringDragKeepsAnchor(t *testing.T) {
	h := newSelectHarness(t, 120, 10, nil) // 7 of the 10 lines are visible
	c := h.m.CurrentRects().Content
	h.mouseDown(c.X+gutter, c.Y)
	h.mouseDrag(c.X+gutter+2, c.Y+1)
	h.send(tea.MouseWheelMsg{X: c.X + gutter, Y: c.Y + 1, Button: tea.MouseWheelDown})
	if h.m.ActiveViewer().ScrollY != 3 {
		t.Fatalf("ScrollY = %d, want 3", h.m.ActiveViewer().ScrollY)
	}
	h.mouseDrag(c.X+c.W-1, c.Y+6)
	h.mouseUp(c.X+c.W-1, c.Y+6)
	want := "package root\n// line 2\n// line 3\n// line 4\n// line 5\n// line 6\n// line 7\n// line 8\n// line 9\n// line 10"
	if h.copied != want {
		t.Errorf("copied = %q", h.copied)
	}
	h.send(tea.MouseWheelMsg{X: c.X + gutter, Y: c.Y + 1, Button: tea.MouseWheelUp})
	if got := h.highlighted(); !strings.HasPrefix(got, "package root|// line 2|") {
		t.Errorf("scrolling should keep the selection on its text, highlight = %q", got)
	}
}

func TestLostReleaseFinishesOnButtonlessMotion(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	c := h.m.CurrentRects().Content
	h.mouseDown(c.X+gutter, c.Y)
	h.mouseDrag(c.X+gutter+2, c.Y+1)
	h.send(tea.MouseMotionMsg{X: c.X + gutter + 4, Y: c.Y + 5, Button: tea.MouseNone})
	if h.copied != "package root\n// " {
		t.Errorf("copied = %q", h.copied)
	}
	h.send(tea.MouseMotionMsg{X: c.X + gutter + 4, Y: c.Y + 7, Button: tea.MouseNone})
	if got := h.highlighted(); got != "package root|// " || h.copies != 1 {
		t.Errorf("selection kept following the pointer: highlight = %q, copies = %d", got, h.copies)
	}
}

func TestSelectionDroppedWhenContentChanges(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	c := h.m.CurrentRects().Content
	path := filepath.Join(h.root, "a.go")

	h.drag(c.X+gutter, c.Y+1, c.X+gutter+8, c.Y+2)
	h.execImmediate(h.m.reloadFileIfOpen(path))
	if h.highlighted() != "// line 2|// line 3" {
		t.Errorf("reloading the same content dropped the selection: %q", h.highlighted())
	}
	if err := os.WriteFile(path, []byte("package root\n// inserted\n// line 2\n// line 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.execImmediate(h.m.reloadFileIfOpen(path))
	if h.highlighted() != "" {
		t.Errorf("text under the selection changed, highlight = %q", h.highlighted())
	}
	if h.copied != "// line 2\n// line 3" || h.copies != 1 {
		t.Errorf("clipboard should be left alone: %q (%d)", h.copied, h.copies)
	}

	h.drag(c.X+gutter, c.Y, c.X+gutter+3, c.Y)
	h.execImmediate(h.m.openPinnedFile(filepath.Join(h.root, "b.go")))
	if h.highlighted() != "" {
		t.Errorf("another tab is shown, highlight = %q", h.highlighted())
	}
}

func TestSelectionBackgroundFollowsTheme(t *testing.T) {
	background := regexp.MustCompile(`[\[;]48;[25];`)
	for _, tc := range []struct {
		name    string
		theme   string
		paint   bool
		profile colorprofile.Profile
		want    string
	}{
		{"dark", "dark", true, colorprofile.TrueColor, "48;2;38;79;120m"},
		{"light", "light", true, colorprofile.TrueColor, "48;2;173;214;255m"},
		{"transparent", "dark", false, colorprofile.TrueColor, "\x1b[7m"},
		{"NO_COLOR", "dark", true, colorprofile.ASCII, "\x1b[7m"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newSelectHarness(t, 120, 20, func(o *Options) {
				o.PlainTheme = false
				o.Config.UI.Theme = tc.theme
				o.Config.UI.PaintBackground = tc.paint
			})
			h.send(tea.ColorProfileMsg{Profile: tc.profile})
			c := h.m.CurrentRects().Content
			if strings.Contains(h.m.RenderString(), tc.want) {
				t.Fatal("selection style is on screen before anything is selected")
			}
			h.drag(c.X+gutter, c.Y, c.X+gutter+3, c.Y)
			out := h.m.RenderString()
			if !strings.Contains(out, tc.want) {
				t.Errorf("selection style %q not found", tc.want)
			}
			if !tc.paint && background.MatchString(out) {
				t.Error("paint_background = false must not emit background colors")
			}
		})
	}
}

func (h *harness) click(x, y int) tea.Cmd {
	h.t.Helper()
	if cmd := h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}); cmd != nil {
		h.t.Errorf("pressing the button at (%d, %d) already did something", x, y)
	}
	return h.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func TestSidebarDragCopiesWithoutOpening(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	sb := h.m.CurrentRects().Sidebar
	rows := h.m.Explorer.Tree.Visible
	want := rows[0].Label + "\n" + rows[1].Label
	n, tab, before := len(rows), h.m.Tabs.Active().Path, h.body()

	h.drag(sb.X, sb.Y+2, sb.X+sb.W-1, sb.Y+3)
	if h.copied != want {
		t.Errorf("copied = %q, want %q", h.copied, want)
	}
	if got := h.highlighted(); got != strings.ReplaceAll(want, "\n", "|") {
		t.Errorf("highlight = %q", got)
	}
	if h.body() != before || len(h.m.Explorer.Tree.Visible) != n || h.m.Tabs.Active().Path != tab || rows[0].Node.Expanded {
		t.Error("dragging over the tree must not open or fold anything")
	}
	h.drag(sb.X, sb.Y+4, h.m.CurrentRects().Content.X+20, sb.Y+4)
	if h.copied != rows[2].Label {
		t.Errorf("dragging into the editor: copied = %q, want %q", h.copied, rows[2].Label)
	}
}

func TestSidebarClickActsOnRelease(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	sb := h.m.CurrentRects().Sidebar
	x, y := sb.X+6, sb.Y+5 // b.go
	if cmd := h.mouseDown(x, y); cmd != nil {
		t.Error("pressing the button should not open the file yet")
	}
	h.mouseDrag(x, y) // jitter within the cell
	h.execImmediate(h.mouseUp(x, y))
	if got := h.m.ActiveViewer().Path; got != filepath.Join(h.root, "b.go") {
		t.Errorf("active file = %q, want b.go", got)
	}
	if h.copies != 0 {
		t.Errorf("a click copied %q", h.copied)
	}
}

func TestSidebarButtonIgnoresDrag(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	sb := h.m.CurrentRects().Sidebar
	// The last cells of the title row are the reload button.
	h.mouseDown(sb.X+sb.W-2, sb.Y)
	h.mouseDrag(sb.X+2, sb.Y+4)
	if cmd := h.mouseUp(sb.X+2, sb.Y+4); cmd != nil || h.copies != 0 || h.highlighted() != "" {
		t.Errorf("moving off a button should cancel it: cmd=%v copies=%d highlight=%q", cmd != nil, h.copies, h.highlighted())
	}
	if cmd := h.click(sb.X+sb.W-2, sb.Y); cmd == nil {
		t.Error("clicking the reload button should still reload")
	}
}

func TestReleaseWithoutPressDoesNothing(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	sb := h.m.CurrentRects().Sidebar
	h.press("?")
	h.mouseDown(sb.X+6, sb.Y+5)
	h.press("esc")
	if cmd := h.mouseUp(sb.X+6, sb.Y+5); cmd != nil {
		t.Error("the press went to the help screen, so its release must not open a file")
	}
}

func TestSidebarSelectionDroppedWhenRowsShift(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	sb := h.m.CurrentRects().Sidebar
	h.drag(sb.X, sb.Y+4, sb.X+sb.W-1, sb.Y+5)
	if h.copied != "a.go\nb.go" {
		t.Fatalf("copied = %q", h.copied)
	}
	h.send(h.m.Explorer.Tree.LoadRootCmd()())
	if h.highlighted() != "a.go|b.go" {
		t.Errorf("an unchanged tree should keep the selection, highlight = %q", h.highlighted())
	}
	if err := os.WriteFile(filepath.Join(h.root, "Aaa.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.send(h.m.Explorer.Tree.LoadRootCmd()())
	if h.highlighted() != "" {
		t.Errorf("rows moved, highlight = %q", h.highlighted())
	}
}

func TestSidebarSelectionDroppedWhenViewChanges(t *testing.T) {
	h := newSelectHarness(t, 120, 20, nil)
	sb := h.m.CurrentRects().Sidebar
	h.drag(sb.X, sb.Y+4, sb.X+sb.W-1, sb.Y+4)
	h.press("2")
	if h.highlighted() != "" || h.m.sel.active {
		t.Errorf("another view is shown, highlight = %q", h.highlighted())
	}
}

func TestLargeSelectionKeepsKeysResponsive(t *testing.T) {
	const lines, limit = 100_000, 100 * time.Millisecond
	h := newSelectHarness(t, 120, 40, nil)
	big := filepath.Join(h.root, "big.go")
	content := strings.Repeat("\tx := compute(1, 2) // 日本語\n", lines)
	if err := os.WriteFile(big, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	h.execImmediate(h.m.openPinnedFile(big))
	c := h.m.CurrentRects().Content
	h.mouseDown(c.X+gutter, c.Y)
	h.press("G")
	h.mouseUp(c.X+c.W-1, c.Y+c.H-1)
	if got := strings.TrimSuffix(h.copied, "\n"); got != strings.TrimSuffix(content, "\n") {
		t.Fatalf("copied %d bytes, want the whole file (%d bytes)", len(h.copied), len(content))
	}
	best := time.Hour
	for range 3 {
		start := time.Now()
		h.press("k")
		best = min(best, time.Since(start))
	}
	if best > limit {
		t.Errorf("a key press took %v with %d lines selected, want at most %v", best, lines, limit)
	}
}
