package overlay

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

// InputAction describes the semantic outcome of an InputBar update.
type InputAction int

const (
	InputNone InputAction = iota
	InputChanged
	InputSubmitted
	InputCancelled
)

// InputBar wraps bubbles/v2 textinput as a reusable bottom input overlay
// (used for explorer filtering in M1 and search/line-jump in M2).
type InputBar struct {
	active bool
	input  textinput.Model
}

// NewInputBar initializes a closed InputBar configured for real terminal cursor
// positioning (IME-compatible via tea.View.Cursor).
func NewInputBar() InputBar {
	ti := textinput.New()
	ti.SetVirtualCursor(false)
	ti.Prompt = "/"
	return InputBar{input: ti}
}

// Open activates and focuses the input bar with the given prompt, placeholder, and initial value.
func (b InputBar) Open(prompt, placeholder, initial string) (InputBar, tea.Cmd) {
	b.active = true
	b.input.Prompt = prompt
	b.input.Placeholder = placeholder
	b.input.SetValue(initial)
	b.input.CursorEnd()
	cmd := b.input.Focus()
	return b, cmd
}

// Close deactivates and blurs the input bar.
func (b InputBar) Close() InputBar {
	b.active = false
	b.input.Blur()
	b.input.SetValue("")
	return b
}

// Active reports whether the input bar is open.
func (b InputBar) Active() bool {
	return b.active
}

// Value returns the current input text.
func (b InputBar) Value() string {
	return b.input.Value()
}

// CursorX returns the horizontal cell offset of the cursor within the input bar.
func (b InputBar) CursorX() int {
	if cur := b.input.Cursor(); cur != nil {
		return cur.X
	}
	return textenc.Width(b.input.Prompt) + textenc.Width(b.input.Value())
}

// Update processes a Bubble Tea message when the input bar is active.
func (b InputBar) Update(msg tea.Msg) (InputBar, tea.Cmd, InputAction) {
	if !b.active {
		return b, nil, InputNone
	}
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc":
			b = b.Close()
			return b, nil, InputCancelled
		case "enter":
			return b, nil, InputSubmitted
		}
	}
	prev := b.input.Value()
	var cmd tea.Cmd
	b.input, cmd = b.input.Update(msg)
	if b.input.Value() != prev {
		return b, cmd, InputChanged
	}
	return b, cmd, InputNone
}

// View renders the input bar clipped/padded to width columns.
func (b InputBar) View(width int, th theme.Theme) string {
	if width <= 0 {
		return ""
	}
	promptW := textenc.Width(b.input.Prompt)
	inner := width - promptW
	if inner < 1 {
		inner = 1
	}
	b.input.SetWidth(inner)
	raw := textenc.SanitizeSingleLine(b.input.Prompt + b.input.Value())
	if b.input.Value() == "" && b.input.Placeholder != "" {
		raw = textenc.SanitizeSingleLine(b.input.Prompt + b.input.Placeholder)
		return th.Render(textenc.FitWidth(raw, width), th.MutedFg, th.InputBg, false)
	}
	return th.Render(textenc.FitWidth(raw, width), th.Fg, th.InputBg, false)
}
