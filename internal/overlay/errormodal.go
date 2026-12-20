package overlay

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

// ErrorModal displays the full text of the most recent error in a centered,
// scrollable overlay when the user clicks the status bar error count (SPEC §9).
type ErrorModal struct {
	active    bool
	title     string
	closeHint string
	lines     []string
	scroll    int
}

// NewErrorModal constructs a closed ErrorModal.
func NewErrorModal() ErrorModal {
	return ErrorModal{}
}

// Open activates the error overlay with title, closeHint, and full multi-line body.
func (e ErrorModal) Open(title, closeHint, body string) ErrorModal {
	e.active = true
	e.title = title
	e.closeHint = closeHint
	e.scroll = 0
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	raw := strings.Split(normalized, "\n")
	e.lines = make([]string, 0, len(raw))
	for _, l := range raw {
		e.lines = append(e.lines, textenc.SanitizeSingleLine(l))
	}
	if len(e.lines) == 0 {
		e.lines = []string{""}
	}
	return e
}

// Close hides the error overlay.
func (e ErrorModal) Close() ErrorModal {
	e.active = false
	e.scroll = 0
	return e
}

// Active reports whether the error overlay is currently visible.
func (e ErrorModal) Active() bool {
	return e.active
}

// HandleKey processes keyboard input while the error modal is focused.
// Returns updated modal and closed=true if dismissed.
func (e ErrorModal) HandleKey(msg tea.KeyPressMsg, screenH int) (ErrorModal, bool) {
	if !e.active {
		return e, false
	}
	k := msg.String()
	switch k {
	case "esc", "q", "enter":
		return e.Close(), true
	}

	vis := e.visibleBodyRows(screenH)
	maxScroll := max(len(e.lines)-vis, 0)

	switch k {
	case "j", "down":
		e.scroll = min(e.scroll+1, maxScroll)
	case "k", "up":
		e.scroll = max(e.scroll-1, 0)
	case "ctrl+d":
		e.scroll = min(e.scroll+max(vis/2, 1), maxScroll)
	case "ctrl+u":
		e.scroll = max(e.scroll-max(vis/2, 1), 0)
	case "pgdown", "space", " ":
		e.scroll = min(e.scroll+max(vis, 1), maxScroll)
	case "pgup":
		e.scroll = max(e.scroll-max(vis, 1), 0)
	case "g", "home":
		e.scroll = 0
	case "G", "end":
		e.scroll = maxScroll
	}
	return e, false
}

func (e ErrorModal) boxDimensions(screenW, screenH int) (boxW, boxH int) {
	boxW = min(screenW-4, 76)
	if boxW < 36 {
		boxW = min(screenW, 36)
	}
	desiredH := len(e.lines) + 4
	maxH := max(screenH-3, 6)
	boxH = min(desiredH, maxH)
	if boxH < 6 {
		boxH = min(screenH, 6)
	}
	return boxW, boxH
}

func (e ErrorModal) visibleBodyRows(screenH int) int {
	_, boxH := e.boxDimensions(80, screenH)
	v := boxH - 4
	if v < 1 {
		return 1
	}
	return v
}

// Overlay composites the error modal centered over baseFrame.
func (e ErrorModal) Overlay(baseFrame string, width, height int, th theme.Theme) string {
	if !e.active || width <= 0 || height <= 0 {
		return baseFrame
	}
	boxW, boxH := e.boxDimensions(width, height)
	innerW := boxW - 2
	if innerW < 4 || boxH < 4 {
		return baseFrame
	}

	boxLines := make([]string, boxH)
	borderFg := th.OverlayBorderFg
	bg := th.OverlayBg

	titleText := " " + textenc.SanitizeSingleLine(e.title) + " "
	titleW := textenc.Width(titleText)
	if titleW > innerW-2 {
		titleText = textenc.Truncate(titleText, max(innerW-2, 0))
		titleW = textenc.Width(titleText)
	}
	rightFill := max(innerW-1-titleW, 0)
	boxLines[0] = th.Render("┌─", borderFg, bg, false) +
		th.Render(titleText, th.ErrorFg, bg, true) +
		th.Render(strings.Repeat("─", rightFill)+"┐", borderFg, bg, false)

	bodyH := boxH - 4
	maxScroll := max(len(e.lines)-bodyH, 0)
	scroll := min(max(e.scroll, 0), maxScroll)

	for i := 0; i < bodyH; i++ {
		idx := scroll + i
		var line string
		if idx < len(e.lines) {
			line = " " + e.lines[idx]
		}
		inner := th.Render(textenc.FitWidth(line, innerW), th.Fg, bg, false)
		boxLines[1+i] = th.Render("│", borderFg, bg, false) + inner + th.Render("│", borderFg, bg, false)
	}

	boxLines[boxH-3] = th.Render("├"+strings.Repeat("─", innerW)+"┤", borderFg, bg, false)
	hint := " " + textenc.SanitizeSingleLine(e.closeHint)
	hintInner := th.Render(textenc.FitWidth(hint, innerW), th.MutedFg, bg, false)
	boxLines[boxH-2] = th.Render("│", borderFg, bg, false) + hintInner + th.Render("│", borderFg, bg, false)
	boxLines[boxH-1] = th.Render("└"+strings.Repeat("─", innerW)+"┘", borderFg, bg, false)

	frameLines := strings.Split(baseFrame, "\n")
	if len(frameLines) < height {
		return baseFrame
	}
	startX := max((width-boxW)/2, 0)
	startY := max((height-boxH)/2, 0)

	for dy := 0; dy < boxH && startY+dy < len(frameLines); dy++ {
		y := startY + dy
		orig := frameLines[y]
		var left, right string
		if th.PlainMode {
			left = textenc.SliceColumns(orig, 0, startX)
			right = textenc.SliceColumns(orig, startX+boxW, width-(startX+boxW))
		} else {
			left = ansi.Cut(orig, 0, startX)
			right = ansi.Cut(orig, startX+boxW, width)
		}
		frameLines[y] = left + boxLines[dy] + right
	}
	return strings.Join(frameLines, "\n")
}
