package overlay

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

const (
	defaultConfirmLabel = "実行"
	defaultCancelLabel  = "キャンセル"
)

// ConfirmResultMsg is emitted when the user resolves a Confirm dialog (SPEC §18.3, Design D7).
type ConfirmResultMsg struct {
	ID string
	OK bool
}

// Confirm renders a centered modal confirmation dialog with a default Cancel selection
// to protect against accidental irreversible operations (SPEC §10.2, confirm-dialog spec).
type Confirm struct {
	active       bool
	id           string
	title        string
	body         []string
	confirmLabel string
	cancelLabel  string
	selectedOK   bool // false = Cancel (default), true = Confirm
}

// NewConfirm returns a closed Confirm dialog.
func NewConfirm() Confirm {
	return Confirm{
		confirmLabel: defaultConfirmLabel,
		cancelLabel:  defaultCancelLabel,
	}
}

// Open activates the dialog with id, title, and body lines.
// The initially selected button is always Cancel (selectedOK = false).
func (c Confirm) Open(id, title string, body []string, confirmLabel, cancelLabel string) Confirm {
	c.active = true
	c.id = id
	c.title = textenc.SanitizeSingleLine(title)
	c.body = make([]string, 0, len(body))
	for _, line := range body {
		c.body = append(c.body, textenc.SanitizeSingleLine(line))
	}
	if len(c.body) == 0 {
		c.body = []string{""}
	}
	if confirmLabel == "" {
		confirmLabel = defaultConfirmLabel
	}
	if cancelLabel == "" {
		cancelLabel = defaultCancelLabel
	}
	c.confirmLabel = textenc.SanitizeSingleLine(confirmLabel)
	c.cancelLabel = textenc.SanitizeSingleLine(cancelLabel)
	c.selectedOK = false // Default button MUST always be Cancel.
	return c
}

// Close hides the dialog.
func (c Confirm) Close() Confirm {
	c.active = false
	c.selectedOK = false
	return c
}

// Active reports whether the dialog is currently displayed.
func (c Confirm) Active() bool {
	return c.active
}

// ID returns the active dialog identifier.
func (c Confirm) ID() string {
	return c.id
}

// SelectedOK reports whether the "Confirm" button is currently selected (false means Cancel).
func (c Confirm) SelectedOK() bool {
	return c.selectedOK
}

// HandleKey processes keyboard input while the dialog is focused.
// Returns the updated dialog and a non-nil ConfirmResultMsg when the user chooses an action.
func (c Confirm) HandleKey(msg tea.KeyPressMsg) (Confirm, *ConfirmResultMsg) {
	return c.HandleKeyString(msg.String())
}

// HandleKeyString processes a canonical dialog key string ("y", "n", "left", "right", "tab", "enter").
func (c Confirm) HandleKeyString(k string) (Confirm, *ConfirmResultMsg) {
	if !c.active {
		return c, nil
	}
	switch k {
	case "y", "Y":
		id := c.id
		return c.Close(), &ConfirmResultMsg{ID: id, OK: true}
	case "n", "N", "esc":
		id := c.id
		return c.Close(), &ConfirmResultMsg{ID: id, OK: false}
	case "left", "h":
		c.selectedOK = true
		return c, nil
	case "right", "l":
		c.selectedOK = false
		return c, nil
	case "tab", "shift+tab":
		c.selectedOK = !c.selectedOK
		return c, nil
	case "enter":
		id := c.id
		ok := c.selectedOK
		return c.Close(), &ConfirmResultMsg{ID: id, OK: ok}
	}
	return c, nil
}

// HandleClick processes a left mouse click at screen coordinates (screenX, screenY).
// Clicking either button closes the dialog and returns ConfirmResultMsg.
func (c Confirm) HandleClick(screenX, screenY, screenW, screenH int) (Confirm, *ConfirmResultMsg) {
	if !c.active || screenW <= 0 || screenH <= 0 {
		return c, nil
	}
	geom, ok := c.layout(screenW, screenH)
	if !ok || screenY != geom.buttonY {
		return c, nil
	}
	if screenX >= geom.okStartX && screenX < geom.okEndX {
		id := c.id
		return c.Close(), &ConfirmResultMsg{ID: id, OK: true}
	}
	if screenX >= geom.cancelStartX && screenX < geom.cancelEndX {
		id := c.id
		return c.Close(), &ConfirmResultMsg{ID: id, OK: false}
	}
	return c, nil
}

type confirmLayout struct {
	startX       int
	startY       int
	boxW         int
	boxH         int
	innerW       int
	bodyH        int
	buttonY      int
	okStartX     int
	okEndX       int
	cancelStartX int
	cancelEndX   int
	okText       string
	cancelText   string
	padLeft      int
	gap          int
}

func (c Confirm) buttonTexts() (okText, cancelText string) {
	if c.selectedOK {
		return "[ " + c.confirmLabel + " ]", "  " + c.cancelLabel + "  "
	}
	return "  " + c.confirmLabel + "  ", "[ " + c.cancelLabel + " ]"
}

func (c Confirm) layout(screenW, screenH int) (confirmLayout, bool) {
	if screenW < 20 || screenH < 6 {
		return confirmLayout{}, false
	}

	okText, cancelText := c.buttonTexts()
	okW := textenc.Width(okText)
	cancelW := textenc.Width(cancelText)
	const gap = 3

	contentW := max(textenc.Width(c.title)+4, okW+gap+cancelW+2)
	for _, line := range c.body {
		if w := textenc.Width(line) + 2; w > contentW {
			contentW = w
		}
	}

	maxBoxW := min(screenW-4, 72)
	if maxBoxW < 28 {
		maxBoxW = min(screenW, 28)
	}
	boxW := min(max(contentW+2, 36), maxBoxW)
	innerW := boxW - 2
	if innerW < 10 {
		return confirmLayout{}, false
	}

	maxBodyH := max(screenH-6, 1)
	bodyH := min(len(c.body), maxBodyH)
	boxH := bodyH + 4 // top border + bodyH + separator + button row + bottom border
	if boxH > screenH {
		boxH = screenH
		bodyH = max(boxH-4, 1)
	}

	startX := max((screenW-boxW)/2, 0)
	startY := max((screenH-boxH)/2, 0)

	totalBtnW := okW + gap + cancelW
	padLeft := max((innerW-totalBtnW)/2, 0)
	buttonY := startY + boxH - 2
	okStartX := startX + 1 + padLeft
	okEndX := okStartX + okW
	cancelStartX := okEndX + gap
	cancelEndX := cancelStartX + cancelW

	return confirmLayout{
		startX:       startX,
		startY:       startY,
		boxW:         boxW,
		boxH:         boxH,
		innerW:       innerW,
		bodyH:        bodyH,
		buttonY:      buttonY,
		okStartX:     okStartX,
		okEndX:       okEndX,
		cancelStartX: cancelStartX,
		cancelEndX:   cancelEndX,
		okText:       okText,
		cancelText:   cancelText,
		padLeft:      padLeft,
		gap:          gap,
	}, true
}

// Overlay composites the confirmation dialog centered over baseFrame.
func (c Confirm) Overlay(baseFrame string, width, height int, th theme.Theme) string {
	if !c.active || width <= 0 || height <= 0 {
		return baseFrame
	}
	geom, ok := c.layout(width, height)
	if !ok {
		return baseFrame
	}

	borderFg := th.OverlayBorderFg
	bg := th.OverlayBg
	boxLines := make([]string, geom.boxH)

	// Top border with title
	titleText := " " + c.title + " "
	titleW := textenc.Width(titleText)
	if titleW > geom.innerW-2 {
		titleText = textenc.Truncate(titleText, max(geom.innerW-2, 0))
		titleW = textenc.Width(titleText)
	}
	rightFill := max(geom.innerW-1-titleW, 0)
	boxLines[0] = th.Render("┌─", borderFg, bg, false) +
		th.Render(titleText, th.WarningFg, bg, true) +
		th.Render(strings.Repeat("─", rightFill)+"┐", borderFg, bg, false)

	// Body lines
	for i := 0; i < geom.bodyH; i++ {
		var line string
		if i < len(c.body) {
			line = " " + c.body[i]
		}
		inner := th.Render(textenc.FitWidth(line, geom.innerW), th.Fg, bg, false)
		boxLines[1+i] = th.Render("│", borderFg, bg, false) + inner + th.Render("│", borderFg, bg, false)
	}

	// Separator
	boxLines[geom.boxH-3] = th.Render("├"+strings.Repeat("─", geom.innerW)+"┤", borderFg, bg, false)

	// Button row
	btnRow := c.renderButtonRow(geom, th)
	boxLines[geom.boxH-2] = th.Render("│", borderFg, bg, false) + btnRow + th.Render("│", borderFg, bg, false)

	// Bottom border
	boxLines[geom.boxH-1] = th.Render("└"+strings.Repeat("─", geom.innerW)+"┘", borderFg, bg, false)

	frameLines := strings.Split(baseFrame, "\n")
	if len(frameLines) < height {
		return baseFrame
	}

	for dy := 0; dy < geom.boxH && geom.startY+dy < len(frameLines); dy++ {
		y := geom.startY + dy
		orig := frameLines[y]
		var left, right string
		if th.PlainMode {
			left = textenc.SliceColumns(orig, 0, geom.startX)
			right = textenc.SliceColumns(orig, geom.startX+geom.boxW, width-(geom.startX+geom.boxW))
		} else {
			left = ansi.Cut(orig, 0, geom.startX)
			right = ansi.Cut(orig, geom.startX+geom.boxW, width)
		}
		frameLines[y] = left + boxLines[dy] + right
	}
	return strings.Join(frameLines, "\n")
}

func (c Confirm) renderButtonRow(geom confirmLayout, th theme.Theme) string {
	bg := th.OverlayBg
	okFg, okBg, okBold := th.Fg, bg, false
	cancelFg, cancelBg, cancelBold := th.Fg, bg, false
	if c.selectedOK {
		okFg, okBg, okBold = th.ListActiveSelectionFg, th.ListActiveSelectionBg, true
	} else {
		cancelFg, cancelBg, cancelBold = th.ListActiveSelectionFg, th.ListActiveSelectionBg, true
	}

	used := geom.padLeft + textenc.Width(geom.okText) + geom.gap + textenc.Width(geom.cancelText)
	padRight := max(geom.innerW-used, 0)
	if used > geom.innerW {
		// Fallback for very narrow dialogs.
		plain := strings.TrimSpace(geom.okText + " " + geom.cancelText)
		return th.Render(textenc.FitWidth(plain, geom.innerW), th.Fg, bg, true)
	}

	return th.Render(strings.Repeat(" ", geom.padLeft), th.Fg, bg, false) +
		th.Render(geom.okText, okFg, okBg, okBold) +
		th.Render(strings.Repeat(" ", geom.gap), th.Fg, bg, false) +
		th.Render(geom.cancelText, cancelFg, cancelBg, cancelBold) +
		th.Render(strings.Repeat(" ", padRight), th.Fg, bg, false)
}
