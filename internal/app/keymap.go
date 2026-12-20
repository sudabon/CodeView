package app

import (
	"charm.land/bubbles/v2/key"

	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/sidebar/activitybar"
)

// KeyMap holds all key.Binding definitions organized by focus scope (Design D9).
// Both runtime input dispatch and the '?' / F1 help overlay read from this struct.
type KeyMap struct {
	Global   GlobalKeys
	Sidebar  SidebarKeys
	Explorer ExplorerKeys
	SCM      SCMKeys
	Viewer   ViewerKeys
	Diff     DiffKeys
}

// GlobalKeys are active whenever no modal overlay / input bar is open.
type GlobalKeys struct {
	FocusExplorer   key.Binding
	FocusSCM        key.Binding
	SwitchFocus     key.Binding
	ToggleSidebar   key.Binding
	SidebarNarrower key.Binding
	SidebarWider    key.Binding
	Reload          key.Binding
	Help            key.Binding
	Quit            key.Binding
	ForceQuit       key.Binding
}

// SidebarKeys are shared across sidebar views (Explorer, SCM).
type SidebarKeys struct {
	Down          key.Binding
	Up            key.Binding
	Top           key.Binding
	Bottom        key.Binding
	HalfPageDown  key.Binding
	HalfPageUp    key.Binding
	PageDown      key.Binding
	PageUp        key.Binding
	CopyRelPath   key.Binding
	CopyAbsPath   key.Binding
	OpenDefault   key.Binding
	OpenAlternate key.Binding
}

// ExplorerKeys are specific to the Explorer sidebar view.
type ExplorerKeys struct {
	Expand        key.Binding
	Collapse      key.Binding
	Open          key.Binding
	Preview       key.Binding
	Filter        key.Binding
	ToggleHidden  key.Binding
	ToggleIgnored key.Binding
	CollapseAll   key.Binding
}

// SCMKeys are specific to the Source Control sidebar view.
type SCMKeys struct {
	OpenDiff      key.Binding
	PreviewDiff   key.Binding
	OpenFile      key.Binding
	Stage         key.Binding
	Unstage       key.Binding
	StageAll      key.Binding
	UnstageAll    key.Binding
	Discard       key.Binding
	DiscardAll    key.Binding
	ToggleView    key.Binding
	ToggleSection key.Binding
}

// ViewerKeys are active when the file viewer in the editor area has focus.
type ViewerKeys struct {
	Down          key.Binding
	Up            key.Binding
	HalfPageDown  key.Binding
	HalfPageUp    key.Binding
	PageDown      key.Binding
	PageUp        key.Binding
	Top           key.Binding
	Bottom        key.Binding
	ScrollRight   key.Binding
	ScrollLeft    key.Binding
	Search        key.Binding
	NextMatch     key.Binding
	PrevMatch     key.Binding
	GotoLine      key.Binding
	ToggleWrap    key.Binding
	NextTab       key.Binding
	PrevTab       key.Binding
	CloseTab      key.Binding
	PinTab        key.Binding
	OpenDefault   key.Binding
	OpenAlternate key.Binding
	CopyRelPath   key.Binding
}

// DiffKeys are specific to the diff viewer (SPEC §10.2).
type DiffKeys struct {
	NextHunk         key.Binding
	PrevHunk         key.Binding
	ToggleLayout     key.Binding
	ToggleFullFile   key.Binding
	ToggleWhitespace key.Binding
	Stage            key.Binding
	Unstage          key.Binding
}

// DefaultKeyMap constructs the default SPEC §10.2 keybindings with localized descriptions.
func DefaultKeyMap(cat i18n.Catalog) KeyMap {
	return KeyMap{
		Global: GlobalKeys{
			FocusExplorer: key.NewBinding(
				key.WithKeys("1", "ctrl+shift+e", "ctrl+E"),
				key.WithHelp("1 / Ctrl+Shift+E", cat.T(i18n.KeyDescFocusExplorer)),
			),
			FocusSCM: key.NewBinding(
				key.WithKeys("2", "ctrl+shift+g", "ctrl+G"),
				key.WithHelp("2 / Ctrl+Shift+G", cat.T(i18n.KeyDescFocusSCM)),
			),
			SwitchFocus: key.NewBinding(
				key.WithKeys("tab", "shift+tab"),
				key.WithHelp("Tab / Shift+Tab", cat.T(i18n.KeyDescSwitchFocus)),
			),
			ToggleSidebar: key.NewBinding(
				key.WithKeys("ctrl+b"),
				key.WithHelp("Ctrl+B", cat.T(i18n.KeyDescToggleSidebar)),
			),
			SidebarNarrower: key.NewBinding(
				key.WithKeys("<"),
				key.WithHelp("<", cat.T(i18n.KeyDescSidebarNarrower)),
			),
			SidebarWider: key.NewBinding(
				key.WithKeys(">"),
				key.WithHelp(">", cat.T(i18n.KeyDescSidebarWider)),
			),
			Reload: key.NewBinding(
				key.WithKeys("r", "f5"),
				key.WithHelp("r / F5", cat.T(i18n.KeyDescReload)),
			),
			Help: key.NewBinding(
				key.WithKeys("?", "f1"),
				key.WithHelp("? / F1", cat.T(i18n.KeyDescHelp)),
			),
			Quit: key.NewBinding(
				key.WithKeys("q"),
				key.WithHelp("q", cat.T(i18n.KeyDescQuit)),
			),
			ForceQuit: key.NewBinding(
				key.WithKeys("ctrl+c"),
				key.WithHelp("Ctrl+C", cat.T(i18n.KeyDescForceQuit)),
			),
		},
		Sidebar: SidebarKeys{
			Down: key.NewBinding(
				key.WithKeys("j", "down"),
				key.WithHelp("j / ↓", cat.T(i18n.KeyDescMoveDown)),
			),
			Up: key.NewBinding(
				key.WithKeys("k", "up"),
				key.WithHelp("k / ↑", cat.T(i18n.KeyDescMoveUp)),
			),
			Top: key.NewBinding(
				key.WithKeys("g", "home"),
				key.WithHelp("g / Home", cat.T(i18n.KeyDescMoveTop)),
			),
			Bottom: key.NewBinding(
				key.WithKeys("G", "end"),
				key.WithHelp("G / End", cat.T(i18n.KeyDescMoveBottom)),
			),
			HalfPageDown: key.NewBinding(
				key.WithKeys("ctrl+d"),
				key.WithHelp("Ctrl+D", cat.T(i18n.KeyDescHalfPageDown)),
			),
			HalfPageUp: key.NewBinding(
				key.WithKeys("ctrl+u"),
				key.WithHelp("Ctrl+U", cat.T(i18n.KeyDescHalfPageUp)),
			),
			PageDown: key.NewBinding(
				key.WithKeys("pgdown"),
				key.WithHelp("PgDn", cat.T(i18n.KeyDescPageDown)),
			),
			PageUp: key.NewBinding(
				key.WithKeys("pgup"),
				key.WithHelp("PgUp", cat.T(i18n.KeyDescPageUp)),
			),
			CopyRelPath: key.NewBinding(
				key.WithKeys("y"),
				key.WithHelp("y", cat.T(i18n.KeyDescCopyRelPath)),
			),
			CopyAbsPath: key.NewBinding(
				key.WithKeys("Y"),
				key.WithHelp("Y", cat.T(i18n.KeyDescCopyAbsPath)),
			),
			OpenDefault: key.NewBinding(
				key.WithKeys("e"),
				key.WithHelp("e", cat.T(i18n.KeyDescOpenDefault)),
			),
			OpenAlternate: key.NewBinding(
				key.WithKeys("E"),
				key.WithHelp("E", cat.T(i18n.KeyDescOpenAlternate)),
			),
		},
		Explorer: ExplorerKeys{
			Expand: key.NewBinding(
				key.WithKeys("l", "right"),
				key.WithHelp("l / →", cat.T(i18n.KeyDescExplorerExpand)),
			),
			Collapse: key.NewBinding(
				key.WithKeys("h", "left"),
				key.WithHelp("h / ←", cat.T(i18n.KeyDescExplorerCollapse)),
			),
			Open: key.NewBinding(
				key.WithKeys("enter"),
				key.WithHelp("Enter", cat.T(i18n.KeyDescExplorerOpen)),
			),
			Preview: key.NewBinding(
				key.WithKeys("space", " "),
				key.WithHelp("Space", cat.T(i18n.KeyDescExplorerPreview)),
			),
			Filter: key.NewBinding(
				key.WithKeys("/"),
				key.WithHelp("/", cat.T(i18n.KeyDescExplorerFilter)),
			),
			ToggleHidden: key.NewBinding(
				key.WithKeys("."),
				key.WithHelp(".", cat.T(i18n.KeyDescExplorerHidden)),
			),
			ToggleIgnored: key.NewBinding(
				key.WithKeys("I"),
				key.WithHelp("I", cat.T(i18n.KeyDescExplorerIgnored)),
			),
			CollapseAll: key.NewBinding(
				key.WithKeys("C"),
				key.WithHelp("C", cat.T(i18n.KeyDescExplorerCollapseAll)),
			),
		},
		SCM: SCMKeys{
			OpenDiff: key.NewBinding(
				key.WithKeys("enter"),
				key.WithHelp("Enter", cat.T(i18n.KeyDescSCMOpenDiff)),
			),
			PreviewDiff: key.NewBinding(
				key.WithKeys("space", " "),
				key.WithHelp("Space", cat.T(i18n.KeyDescSCMPreviewDiff)),
			),
			OpenFile: key.NewBinding(
				key.WithKeys("o"),
				key.WithHelp("o", cat.T(i18n.KeyDescSCMOpenFile)),
			),
			Stage: key.NewBinding(
				key.WithKeys("s", "+"),
				key.WithHelp("s / +", cat.T(i18n.KeyDescSCMStage)),
			),
			Unstage: key.NewBinding(
				key.WithKeys("u", "-"),
				key.WithHelp("u / -", cat.T(i18n.KeyDescSCMUnstage)),
			),
			StageAll: key.NewBinding(
				key.WithKeys("S"),
				key.WithHelp("S", cat.T(i18n.KeyDescSCMStageAll)),
			),
			UnstageAll: key.NewBinding(
				key.WithKeys("U"),
				key.WithHelp("U", cat.T(i18n.KeyDescSCMUnstageAll)),
			),
			Discard: key.NewBinding(
				key.WithKeys("d"),
				key.WithHelp("d", cat.T(i18n.KeyDescSCMDiscard)),
			),
			DiscardAll: key.NewBinding(
				key.WithKeys("D"),
				key.WithHelp("D", cat.T(i18n.KeyDescSCMDiscardAll)),
			),
			ToggleView: key.NewBinding(
				key.WithKeys("t"),
				key.WithHelp("t", cat.T(i18n.KeyDescSCMToggleView)),
			),
			ToggleSection: key.NewBinding(
				key.WithKeys("h", "l", "left", "right"),
				key.WithHelp("h / l", cat.T(i18n.KeyDescSCMToggleSection)),
			),
		},
		Diff: DiffKeys{
			NextHunk: key.NewBinding(
				key.WithKeys("]"),
				key.WithHelp("]", cat.T(i18n.KeyDescDiffNextHunk)),
			),
			PrevHunk: key.NewBinding(
				key.WithKeys("["),
				key.WithHelp("[", cat.T(i18n.KeyDescDiffPrevHunk)),
			),
			ToggleLayout: key.NewBinding(
				key.WithKeys("v"),
				key.WithHelp("v", cat.T(i18n.KeyDescDiffToggleLayout)),
			),
			ToggleFullFile: key.NewBinding(
				key.WithKeys("f"),
				key.WithHelp("f", cat.T(i18n.KeyDescDiffToggleFullFile)),
			),
			ToggleWhitespace: key.NewBinding(
				key.WithKeys("i"),
				key.WithHelp("i", cat.T(i18n.KeyDescDiffToggleWhitespace)),
			),
			Stage: key.NewBinding(
				key.WithKeys("s"),
				key.WithHelp("s", cat.T(i18n.KeyDescDiffStage)),
			),
			Unstage: key.NewBinding(
				key.WithKeys("u"),
				key.WithHelp("u", cat.T(i18n.KeyDescDiffUnstage)),
			),
		},
		Viewer: ViewerKeys{
			Down: key.NewBinding(
				key.WithKeys("j", "down"),
				key.WithHelp("j / ↓", cat.T(i18n.KeyDescMoveDown)),
			),
			Up: key.NewBinding(
				key.WithKeys("k", "up"),
				key.WithHelp("k / ↑", cat.T(i18n.KeyDescMoveUp)),
			),
			HalfPageDown: key.NewBinding(
				key.WithKeys("ctrl+d"),
				key.WithHelp("Ctrl+D", cat.T(i18n.KeyDescHalfPageDown)),
			),
			HalfPageUp: key.NewBinding(
				key.WithKeys("ctrl+u"),
				key.WithHelp("Ctrl+U", cat.T(i18n.KeyDescHalfPageUp)),
			),
			PageDown: key.NewBinding(
				key.WithKeys("pgdown", "space", " "),
				key.WithHelp("PgDn / Space", cat.T(i18n.KeyDescPageDown)),
			),
			PageUp: key.NewBinding(
				key.WithKeys("pgup"),
				key.WithHelp("PgUp", cat.T(i18n.KeyDescPageUp)),
			),
			Top: key.NewBinding(
				key.WithKeys("g", "home"),
				key.WithHelp("g / Home", cat.T(i18n.KeyDescMoveTop)),
			),
			Bottom: key.NewBinding(
				key.WithKeys("G", "end"),
				key.WithHelp("G / End", cat.T(i18n.KeyDescMoveBottom)),
			),
			ScrollRight: key.NewBinding(
				key.WithKeys("l", "right"),
				key.WithHelp("l / →", cat.T(i18n.KeyDescScrollRight)),
			),
			ScrollLeft: key.NewBinding(
				key.WithKeys("h", "left"),
				key.WithHelp("h / ←", cat.T(i18n.KeyDescScrollLeft)),
			),
			Search: key.NewBinding(
				key.WithKeys("/"),
				key.WithHelp("/", cat.T(i18n.KeyDescViewerSearch)),
			),
			NextMatch: key.NewBinding(
				key.WithKeys("n"),
				key.WithHelp("n", cat.T(i18n.KeyDescViewerNextMatch)),
			),
			PrevMatch: key.NewBinding(
				key.WithKeys("N"),
				key.WithHelp("N", cat.T(i18n.KeyDescViewerPrevMatch)),
			),
			GotoLine: key.NewBinding(
				key.WithKeys(":", "ctrl+g"),
				key.WithHelp(": / Ctrl+G", cat.T(i18n.KeyDescViewerGotoLine)),
			),
			ToggleWrap: key.NewBinding(
				key.WithKeys("w"),
				key.WithHelp("w", cat.T(i18n.KeyDescViewerWrap)),
			),
			NextTab: key.NewBinding(
				key.WithKeys("}"),
				key.WithHelp("}", cat.T(i18n.KeyDescTabNext)),
			),
			PrevTab: key.NewBinding(
				key.WithKeys("{"),
				key.WithHelp("{", cat.T(i18n.KeyDescTabPrev)),
			),
			CloseTab: key.NewBinding(
				key.WithKeys("x"),
				key.WithHelp("x", cat.T(i18n.KeyDescTabClose)),
			),
			PinTab: key.NewBinding(
				key.WithKeys("p"),
				key.WithHelp("p", cat.T(i18n.KeyDescTabPin)),
			),
			OpenDefault: key.NewBinding(
				key.WithKeys("e"),
				key.WithHelp("e", cat.T(i18n.KeyDescOpenDefault)),
			),
			OpenAlternate: key.NewBinding(
				key.WithKeys("E"),
				key.WithHelp("E", cat.T(i18n.KeyDescOpenAlternate)),
			),
			CopyRelPath: key.NewBinding(
				key.WithKeys("y"),
				key.WithHelp("y", cat.T(i18n.KeyDescCopyRelPath)),
			),
		},
	}
}

func (g GlobalKeys) All() []key.Binding {
	return []key.Binding{
		g.FocusExplorer, g.FocusSCM, g.SwitchFocus, g.ToggleSidebar,
		g.SidebarNarrower, g.SidebarWider, g.Reload, g.Help, g.Quit, g.ForceQuit,
	}
}

func (s SidebarKeys) All() []key.Binding {
	return []key.Binding{
		s.Down, s.Up, s.Top, s.Bottom, s.HalfPageDown, s.HalfPageUp,
		s.PageDown, s.PageUp, s.CopyRelPath, s.CopyAbsPath, s.OpenDefault, s.OpenAlternate,
	}
}

func (e ExplorerKeys) All() []key.Binding {
	return []key.Binding{
		e.Expand, e.Collapse, e.Open, e.Preview, e.Filter, e.ToggleHidden, e.ToggleIgnored, e.CollapseAll,
	}
}

func (s SCMKeys) All() []key.Binding {
	return []key.Binding{
		s.OpenDiff, s.PreviewDiff, s.OpenFile,
		s.Stage, s.Unstage, s.StageAll, s.UnstageAll,
		s.Discard, s.DiscardAll, s.ToggleView, s.ToggleSection,
	}
}

func (d DiffKeys) All() []key.Binding {
	return []key.Binding{
		d.NextHunk, d.PrevHunk, d.ToggleLayout, d.ToggleFullFile,
		d.ToggleWhitespace, d.Stage, d.Unstage,
	}
}

func (v ViewerKeys) All() []key.Binding {
	return []key.Binding{
		v.Down, v.Up, v.HalfPageDown, v.HalfPageUp, v.PageDown, v.PageUp,
		v.Top, v.Bottom, v.ScrollRight, v.ScrollLeft,
		v.Search, v.NextMatch, v.PrevMatch, v.GotoLine, v.ToggleWrap,
		v.NextTab, v.PrevTab, v.CloseTab, v.PinTab,
		v.OpenDefault, v.OpenAlternate, v.CopyRelPath,
	}
}

// HelpSections builds the sections shown in the '?' / F1 help overlay for the current focus.
func (km KeyMap) HelpSections(focus Focus, activeView activitybar.ViewKind, cat i18n.Catalog) []overlay.HelpSection {
	var sections []overlay.HelpSection
	switch focus {
	case FocusSidebar:
		if activeView == activitybar.ViewSCM {
			sections = append(sections,
				overlay.HelpSection{Title: cat.T(i18n.KeyHelpScopeSCM), Bindings: km.SCM.All()},
				overlay.HelpSection{Title: cat.T(i18n.KeyHelpScopeSidebar), Bindings: km.Sidebar.All()},
			)
		} else {
			sections = append(sections,
				overlay.HelpSection{Title: cat.T(i18n.KeyHelpScopeExplorer), Bindings: km.Explorer.All()},
				overlay.HelpSection{Title: cat.T(i18n.KeyHelpScopeSidebar), Bindings: km.Sidebar.All()},
			)
		}
	default:
		sections = append(sections,
			overlay.HelpSection{Title: cat.T(i18n.KeyHelpScopeViewer), Bindings: km.Viewer.All()},
		)
	}
	sections = append(sections, overlay.HelpSection{
		Title:    cat.T(i18n.KeyHelpScopeGlobal),
		Bindings: km.Global.All(),
	})
	return sections
}
