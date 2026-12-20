package overlay

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

func TestHelpModalOpenScrollCloseAndOverlay(t *testing.T) {
	var bindings []key.Binding
	for i := 0; i < 20; i++ {
		bindings = append(bindings, key.NewBinding(
			key.WithKeys(fmt.Sprintf("k%d", i)),
			key.WithHelp(fmt.Sprintf("key-%02d", i), fmt.Sprintf("アクション %02d", i)),
		))
	}

	h := NewHelpModal()
	if h.Active() {
		t.Fatal("initial HelpModal should be inactive")
	}

	h = h.Open("キー操作ヘルプ", "Esc / ? / q で閉じる", []HelpSection{
		{Title: "ファイルビューア", Bindings: bindings},
	})
	if !h.Active() {
		t.Fatal("opened HelpModal should be active")
	}

	// Render over an 80x20 blank frame.
	base := strings.Repeat(strings.Repeat(" ", 80)+"\n", 19) + strings.Repeat(" ", 80)
	frame := h.Overlay(base, 80, 20, theme.Plain())
	lines := strings.Split(frame, "\n")
	if len(lines) != 20 {
		t.Fatalf("overlay line count = %d, want 20", len(lines))
	}
	for i, l := range lines {
		if w := textenc.Width(l); w != 80 {
			t.Fatalf("line %d width = %d, want 80 (line=%q)", i, w, l)
		}
	}
	if !strings.Contains(frame, "キー操作ヘルプ") || !strings.Contains(frame, "key-00") {
		t.Errorf("overlay missing title or first binding:\n%s", frame)
	}

	// Scroll down to bottom via G and verify key-19 appears.
	var closed bool
	h, closed = h.HandleKey(tea.KeyPressMsg{Code: 'G', Text: "G"}, 20)
	if closed {
		t.Fatal("G must not close help modal")
	}
	scrolledFrame := h.Overlay(base, 80, 20, theme.Plain())
	if !strings.Contains(scrolledFrame, "key-19") {
		t.Errorf("after G, expected key-19 to be visible:\n%s", scrolledFrame)
	}

	// Esc, ?, q each close the modal.
	for _, msg := range []tea.KeyPressMsg{
		{Code: tea.KeyEscape},
		{Code: '?', Text: "?"},
		{Code: 'q', Text: "q"},
	} {
		h2 := NewHelpModal().Open("help", "hint", []HelpSection{{Title: "S", Bindings: bindings[:2]}})
		h2, closed = h2.HandleKey(msg, 20)
		if !closed || h2.Active() {
			t.Errorf("key %q should close help modal", msg.String())
		}
	}
}
