package overlay

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

// HelpSection groups related key bindings under a localized heading.
type HelpSection struct {
	Title    string
	Bindings []key.Binding
}

type helpRow struct {
	isHeader bool
	title    string
	keyLabel string
	desc     string
}

// HelpModal renders a centered, scrollable keybinding help overlay generated
// directly from bubbles/v2 key.Binding definitions.
type HelpModal struct {
	active    bool
	title     string
	closeHint string
	rows      []helpRow
	scroll    int
}

// NewHelpModal constructs a closed HelpModal.
func NewHelpModal() HelpModal {
	return HelpModal{}
}

// Open activates the help overlay with the given sections.
func (h HelpModal) Open(title, closeHint string, sections []HelpSection) HelpModal {
	h.active = true
	h.title = title
	h.closeHint = closeHint
	h.scroll = 0
	h.rows = h.rows[:0]

	for si, sec := range sections {
		if len(sec.Bindings) == 0 {
			continue
		}
		if si > 0 && len(h.rows) > 0 {
			h.rows = append(h.rows, helpRow{}) // blank spacer
		}
		h.rows = append(h.rows, helpRow{isHeader: true, title: sec.Title})
		for _, b := range sec.Bindings {
			if !b.Enabled() {
				continue
			}
			help := b.Help()
			if help.Key == "" && help.Desc == "" {
				continue
			}
			h.rows = append(h.rows, helpRow{
				keyLabel: help.Key,
				desc:     help.Desc,
			})
		}
	}
	return h
}

// Close hides the help overlay.
func (h HelpModal) Close() HelpModal {
	h.active = false
	h.scroll = 0
	return h
}

// Active reports whether the help overlay is visible.
func (h HelpModal) Active() bool {
	return h.active
}

// HandleKey processes keyboard input while the help overlay is open.
// Returns updated HelpModal and closed=true if the user dismissed it.
func (h HelpModal) HandleKey(msg tea.KeyPressMsg, screenH int) (HelpModal, bool) {
	if !h.active {
		return h, false
	}
	k := msg.String()
	switch k {
	case "esc", "?", "q":
		return h.Close(), true
	}

	vis := h.visibleBodyRows(screenH)
	maxScroll := max(len(h.rows)-vis, 0)

	switch k {
	case "j", "down":
		h.scroll = min(h.scroll+1, maxScroll)
	case "k", "up":
		h.scroll = max(h.scroll-1, 0)
	case "ctrl+d":
		h.scroll = min(h.scroll+max(vis/2, 1), maxScroll)
	case "ctrl+u":
		h.scroll = max(h.scroll-max(vis/2, 1), 0)
	case "pgdown", "space", " ":
		h.scroll = min(h.scroll+max(vis, 1), maxScroll)
	case "pgup":
		h.scroll = max(h.scroll-max(vis, 1), 0)
	case "g", "home":
		h.scroll = 0
	case "G", "end":
		h.scroll = maxScroll
	}
	return h, false
}

func (h HelpModal) boxDimensions(screenW, screenH int) (boxW, boxH int) {
	boxW = min(screenW-4, 68)
	if boxW < 36 {
		boxW = min(screenW, 36)
	}
	// Border top (1) + header/spacer? (0, title in top border) + body + footer (1) + border bottom (1) = body + 3
	desiredH := len(h.rows) + 4
	maxH := max(screenH-3, 6)
	boxH = min(desiredH, maxH)
	if boxH < 6 {
		boxH = min(screenH, 6)
	}
	return boxW, boxH
}

func (h HelpModal) visibleBodyRows(screenH int) int {
	_, boxH := h.boxDimensions(80, screenH)
	// top border (1) + bottom hint (1) + bottom border (1) + divider (1) = 4
	v := boxH - 4
	if v < 1 {
		return 1
	}
	return v
}

// Overlay composites the help modal centered over baseFrame (width x height cells).
func (h HelpModal) Overlay(baseFrame string, width, height int, th theme.Theme) string {
	if !h.active || width <= 0 || height <= 0 {
		return baseFrame
	}
	boxW, boxH := h.boxDimensions(width, height)
	innerW := boxW - 2
	if innerW < 4 || boxH < 4 {
		return baseFrame
	}

	boxLines := make([]string, boxH)
	borderFg := th.OverlayBorderFg
	bg := th.OverlayBg

	// Top border with centered/left title: "┌─ <title> ───...─┐"
	titleText := " " + textenc.SanitizeSingleLine(h.title) + " "
	titleW := textenc.Width(titleText)
	if titleW > innerW-2 {
		titleText = textenc.Truncate(titleText, max(innerW-2, 0))
		titleW = textenc.Width(titleText)
	}
	rightFill := max(innerW-1-titleW, 0)
	boxLines[0] = th.Render("┌─", borderFg, bg, false) +
		th.Render(titleText, th.Fg, bg, true) +
		th.Render(strings.Repeat("─", rightFill)+"┐", borderFg, bg, false)

	// Body rows
	bodyH := boxH - 4
	maxScroll := max(len(h.rows)-bodyH, 0)
	scroll := min(max(h.scroll, 0), maxScroll)

	keyColW := 18
	if keyColW > innerW/2 {
		keyColW = max(innerW/3, 8)
	}

	for i := 0; i < bodyH; i++ {
		idx := scroll + i
		var inner string
		if idx < len(h.rows) {
			r := h.rows[idx]
			if r.isHeader {
				lbl := textenc.FitWidth(" "+r.title, innerW)
				inner = th.Render(lbl, th.AccentFg, bg, true)
			} else if r.keyLabel == "" && r.desc == "" {
				inner = th.Render(strings.Repeat(" ", innerW), th.Fg, bg, false)
			} else {
				kPart := textenc.FitWidth("  "+r.keyLabel, keyColW)
				dPart := textenc.FitWidth(" "+r.desc, max(innerW-keyColW, 0))
				inner = th.Render(kPart, th.Fg, bg, true) + th.Render(dPart, th.MutedFg, bg, false)
			}
		} else {
			inner = th.Render(strings.Repeat(" ", innerW), th.Fg, bg, false)
		}
		boxLines[1+i] = th.Render("│", borderFg, bg, false) + inner + th.Render("│", borderFg, bg, false)
	}

	// Divider line before hint
	boxLines[boxH-3] = th.Render("├"+strings.Repeat("─", innerW)+"┤", borderFg, bg, false)

	// Footer hint line
	hintText := " " + textenc.SanitizeSingleLine(h.closeHint)
	if len(h.rows) > bodyH {
		// Show scroll indicator at right edge of footer.
		pct := 0
		if maxScroll > 0 {
			pct = (scroll * 100) / maxScroll
		}
		ind := " " + scrollIndicator(scroll, maxScroll, pct) + " "
		indW := textenc.Width(ind)
		if innerW > indW {
			hintText = textenc.FitWidth(hintText, innerW-indW) + ind
		}
	}
	hintInner := th.Render(textenc.FitWidth(hintText, innerW), th.MutedFg, bg, false)
	boxLines[boxH-2] = th.Render("│", borderFg, bg, false) + hintInner + th.Render("│", borderFg, bg, false)

	// Bottom border
	boxLines[boxH-1] = th.Render("└"+strings.Repeat("─", innerW)+"┘", borderFg, bg, false)

	// Composite boxLines onto baseFrame.
	frameLines := strings.Split(baseFrame, "\n")
	if len(frameLines) < height {
		return baseFrame
	}
	startX := (width - boxW) / 2
	startY := (height - boxH) / 2
	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}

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

func scrollIndicator(scroll, maxScroll, _ int) string {
	switch {
	case scroll <= 0:
		return "▼"
	case scroll >= maxScroll:
		return "▲"
	default:
		return "▲▼"
	}
}
