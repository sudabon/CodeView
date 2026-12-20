package overlay

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

func keyMsg(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	default:
		r := []rune(s)
		return tea.KeyPressMsg{Code: r[0], Text: s}
	}
}

func makeBlankFrame(w, h int) string {
	lines := make([]string, h)
	row := strings.Repeat(".", w)
	for i := range lines {
		lines[i] = row
	}
	return strings.Join(lines, "\n")
}

func TestConfirmDialogKeyInteractions(t *testing.T) {
	// 1. Default button is Cancel; immediate Enter cancels.
	c := NewConfirm().Open("discard-1", "変更を破棄しますか?", []string{"main.go", "この操作は元に戻せません"}, "実行", "キャンセル")
	if !c.Active() || c.SelectedOK() {
		t.Fatalf("expected active dialog with Cancel selected by default, active=%v selectedOK=%v", c.Active(), c.SelectedOK())
	}
	c2, res := c.HandleKey(keyMsg("enter"))
	if res == nil || res.ID != "discard-1" || res.OK {
		t.Fatalf("immediate Enter should cancel: got %+v", res)
	}
	if c2.Active() {
		t.Fatal("dialog should be closed after Enter")
	}

	// 2. 'y' confirms immediately.
	c2, res = c.HandleKey(keyMsg("y"))
	if res == nil || res.ID != "discard-1" || !res.OK || c2.Active() {
		t.Fatalf("'y' should confirm and close: active=%v res=%+v", c2.Active(), res)
	}

	// 3. 'n' and 'esc' cancel immediately.
	for _, k := range []string{"n", "esc"} {
		c2, res = c.HandleKey(keyMsg(k))
		if res == nil || res.OK || c2.Active() {
			t.Fatalf("%q should cancel and close: active=%v res=%+v", k, c2.Active(), res)
		}
	}

	// 4. Left arrow selects Confirm, Enter confirms; Right arrow returns to Cancel.
	cNav, res := c.HandleKey(keyMsg("left"))
	if res != nil || !cNav.SelectedOK() {
		t.Fatalf("left arrow should select Confirm: selectedOK=%v res=%+v", cNav.SelectedOK(), res)
	}
	cDone, res := cNav.HandleKey(keyMsg("enter"))
	if res == nil || !res.OK || cDone.Active() {
		t.Fatalf("Enter after Left should confirm: active=%v res=%+v", cDone.Active(), res)
	}
	cNavBack, res := cNav.HandleKey(keyMsg("right"))
	if res != nil || cNavBack.SelectedOK() {
		t.Fatalf("right arrow should select Cancel: selectedOK=%v res=%+v", cNavBack.SelectedOK(), res)
	}
}

func TestConfirmDialogMouseClickAndRendering(t *testing.T) {
	c := NewConfirm().Open("discard-2", "変更を破棄しますか?", []string{"main.go", "", "この操作は元に戻せません"}, "実行", "キャンセル")
	const w, h = 80, 24
	base := makeBlankFrame(w, h)
	rendered := c.Overlay(base, w, h, theme.Plain())

	lines := strings.Split(rendered, "\n")
	if len(lines) != h {
		t.Fatalf("rendered height = %d, want %d", len(lines), h)
	}
	for i, line := range lines {
		if gw := textenc.Width(line); gw != w {
			t.Fatalf("line %d width = %d, want %d: %q", i, gw, w, line)
		}
	}
	if !strings.Contains(rendered, "[ キャンセル ]") {
		t.Errorf("expected default selected Cancel button in render:\n%s", rendered)
	}

	// Verify mouse hit-testing on Confirm and Cancel buttons.
	geom, ok := c.layout(w, h)
	if !ok {
		t.Fatal("expected valid layout")
	}

	// Click outside buttons -> stays open.
	cStay, res := c.HandleClick(0, 0, w, h)
	if !cStay.Active() || res != nil {
		t.Fatalf("click outside should keep dialog open, active=%v res=%+v", cStay.Active(), res)
	}

	// Click Confirm button -> OK: true.
	cOK, res := c.HandleClick(geom.okStartX+1, geom.buttonY, w, h)
	if cOK.Active() || res == nil || !res.OK || res.ID != "discard-2" {
		t.Fatalf("click on Confirm failed: active=%v res=%+v", cOK.Active(), res)
	}

	// Click Cancel button -> OK: false.
	cCancel, res := c.HandleClick(geom.cancelStartX+1, geom.buttonY, w, h)
	if cCancel.Active() || res == nil || res.OK || res.ID != "discard-2" {
		t.Fatalf("click on Cancel failed: active=%v res=%+v", cCancel.Active(), res)
	}
}
