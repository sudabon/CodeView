package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/editor/tabs"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/layout"
	"github.com/sudabon/codeview/internal/selection"
	"github.com/sudabon/codeview/internal/sidebar/activitybar"
	"github.com/sudabon/codeview/internal/theme"
)

// selectArea is the part of the screen a mouse selection belongs to.
type selectArea int

const (
	areaNone selectArea = iota
	areaSidebar
	areaEditor
)

// textSelection tracks a left button press and the text selected by dragging.
// The zero value means that nothing is pressed or selected.
type textSelection struct {
	area selectArea
	key  string // identifies the content on display; see selectSurface

	pressed        bool // the left button is down
	dragging       bool // the pointer has left the pressed cell
	pressX, pressY int
	canSelect      bool // the press landed on selectable text

	active bool // sel is shown on screen
	sel    selection.Selection
	text   string // what was copied when the button was released
}

// selectSurface returns the selectable content of area, its place on screen, and
// a key that changes when other content takes its place. The key is "" when the
// area shows nothing selectable.
func (m Model) selectSurface(area selectArea) (selection.Surface, layout.Rect, string) {
	r := m.CurrentRects()
	switch {
	case area == areaSidebar && !r.Sidebar.Empty():
		rect := r.Sidebar
		switch m.ActivityBar.Active {
		case activitybar.ViewExplorer:
			rect.H = min(rect.H, 2+m.treeViewportHeight(r)) // leaves out the filter input
			return m.Explorer.Selectable(m.Icons), rect, "explorer"
		case activitybar.ViewSCM:
			return m.SCM.Selectable(m.Icons), rect, "scm"
		}

	case area == areaEditor && !r.Content.Empty():
		rect := r.Content
		rect.H = m.editorContentHeight(r)
		if tab, ok := m.Tabs.ActiveTab(); ok {
			key := fmt.Sprintf("tab:%d:%s", tab.ID, tab.Path)
			if tab.Kind == tabs.TabDiff {
				return tab.Diff, rect, key
			}
			return tab.Viewer, rect, key
		}
	}
	return nil, layout.Rect{}, ""
}

// beginPress records a left button press at screen cell (x, y).
func (m *Model) beginPress(area selectArea, x, y int) {
	m.sel = textSelection{area: area, pressed: true, pressX: x, pressY: y}
	surf, rect, key := m.selectSurface(area)
	m.sel.key = key
	if key == "" {
		return
	}
	var pane int
	pane, m.sel.canSelect = surf.PaneAt(x-rect.X, y-rect.Y, rect.W, rect.H)
	at := surf.PointAt(pane, x-rect.X, y-rect.Y, rect.W, rect.H)
	m.sel.sel = selection.Selection{Pane: pane, Anchor: at, Head: at}
}

// dragTo extends the selection to screen cell (x, y) while the button is down.
func (m *Model) dragTo(x, y int) {
	s := &m.sel
	if !s.pressed || (!s.dragging && x == s.pressX && y == s.pressY) {
		return
	}
	s.dragging = true
	surf, rect, key := m.selectSurface(s.area)
	if !s.canSelect || key != s.key {
		return
	}
	s.active = true
	s.sel.Head = surf.PointAt(s.sel.Pane, x-rect.X, y-rect.Y, rect.W, rect.H)
}

// endPress handles the release of the left button at screen cell (x, y). It
// reports whether the press was a drag, and copies the selected text if so.
func (m *Model) endPress(x, y int) (wasDrag bool, cmd tea.Cmd) {
	m.dragTo(x, y)
	return m.finishPress()
}

func (m *Model) finishPress() (wasDrag bool, cmd tea.Cmd) {
	wasDrag = m.sel.dragging
	m.sel.pressed, m.sel.dragging = false, false
	if m.sel.active {
		m.sel.text = m.selectedText()
	}
	if m.sel.text == "" {
		m.sel = textSelection{}
		return wasDrag, nil
	}
	return wasDrag, m.copySelection()
}

// selectedText returns the text under the selection as displayed now, or "" when
// its content is no longer on screen.
func (m Model) selectedText() string {
	surf, rect, key := m.selectSurface(m.sel.area)
	if key == "" || key != m.sel.key {
		return ""
	}
	return surf.SelectedText(m.sel.sel, rect.W)
}

// copySelection puts the selected text on the clipboard.
func (m *Model) copySelection() tea.Cmd {
	text := m.sel.text
	if lines := strings.Count(text, "\n") + 1; lines > 1 {
		return m.copyTextWithNotice(text, m.Cat.Tf(i18n.KeyToastCopiedLines, lines))
	}
	return m.copyText(text)
}

// reconcileSelection drops the selection, or cancels a press in progress, once
// the text it refers to has been replaced or has moved.
func (m *Model) reconcileSelection() {
	s := m.sel
	if !s.pressed && !s.active {
		return
	}
	if _, _, key := m.selectSurface(s.area); key != s.key || (!s.pressed && m.selectedText() != s.text) {
		m.sel = textSelection{}
	}
}

// selectionSGR is the style laid over selected text. It falls back to reverse
// video when background colors are switched off or unavailable.
func (m Model) selectionSGR() string {
	bg := m.Theme.TextSelectionBg
	if theme.IsNoColor(bg) || (m.Caps.HasColorProfile && m.Caps.ColorProfile <= colorprofile.ASCII) {
		return "\x1b[7m"
	}
	return ansi.NewStyle().BackgroundColor(bg).String()
}

// paintSelection highlights the selected cells of area in its rendered lines.
func (m Model) paintSelection(area selectArea, lines []string) {
	if !m.sel.active || m.sel.area != area {
		return
	}
	surf, rect, key := m.selectSurface(area)
	if key != m.sel.key {
		return
	}
	sgr := m.selectionSGR()
	for _, sp := range surf.Spans(m.sel.sel, rect.W, rect.H) {
		if sp.Y < len(lines) {
			lines[sp.Y] = selection.Paint(lines[sp.Y], sp.X0, sp.X1, sgr)
		}
	}
}
