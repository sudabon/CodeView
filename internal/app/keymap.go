package app

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"

	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/sidebar/activitybar"
)

// KeyScope identifies the focus scope of a keybinding action (Design D3).
type KeyScope string

const (
	ScopeGlobal    KeyScope = "global"
	ScopeExplorer  KeyScope = "explorer"
	ScopeSCM       KeyScope = "scm"
	ScopeEditor    KeyScope = "editor"
	ScopeDiff      KeyScope = "diff"
	ScopeDialog    KeyScope = "dialog"
	ScopeQuickOpen KeyScope = "quickopen"
)

// ActionEntry binds a canonical <scope>.<action> ID to its key.Binding slot.
type ActionEntry struct {
	ID          string
	Scope       KeyScope
	DefaultKeys []string
	DefaultHelp string
	DescKey     i18n.Key
	Fixed       bool // cannot be overridden (Ctrl+C force quit)
	Binding     *key.Binding
}

// KeyMap holds all key.Binding definitions organized by focus scope (Design D3).
// Both runtime input dispatch and the '?' / F1 help overlay read from this struct.
type KeyMap struct {
	Global      GlobalKeys
	Explorer    ExplorerKeys
	ExplorerNav SidebarKeys
	SCM         SCMKeys
	SCMNav      SidebarKeys
	Viewer      ViewerKeys
	Diff        DiffKeys
	Dialog      DialogKeys
	QuickOpen   QuickOpenKeys
}

// GlobalKeys are active whenever no modal overlay / input bar is open.
type GlobalKeys struct {
	FocusExplorer   key.Binding
	FocusSCM        key.Binding
	SwitchFocus     key.Binding
	ToggleSidebar   key.Binding
	SidebarNarrower key.Binding
	SidebarWider    key.Binding
	QuickOpen       key.Binding
	Reload          key.Binding
	Help            key.Binding
	Quit            key.Binding
	ForceQuit       key.Binding
}

// SidebarKeys are navigation/path/open actions shared by Explorer and SCM.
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
	OpenDiff    key.Binding
	PreviewDiff key.Binding
	OpenFile    key.Binding
	Stage       key.Binding
	Unstage     key.Binding
	StageAll    key.Binding
	UnstageAll  key.Binding
	Discard     key.Binding
	DiscardAll  key.Binding
	ToggleView  key.Binding
	Collapse    key.Binding
	Expand      key.Binding
}

// ViewerKeys are active when the editor area has focus.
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

// DialogKeys are active in confirmation dialogs.
type DialogKeys struct {
	Confirm       key.Binding
	Cancel        key.Binding
	SelectConfirm key.Binding
	SelectCancel  key.Binding
	ToggleButton  key.Binding
	Submit        key.Binding
}

// QuickOpenKeys are active in the Quick Open overlay.
type QuickOpenKeys struct {
	Up    key.Binding
	Down  key.Binding
	Open  key.Binding
	Close key.Binding
}

// Table returns the complete, ordered action binding table pointing into km.
func (km *KeyMap) Table() []ActionEntry {
	return []ActionEntry{
		// global
		{ID: "global.focus_explorer", Scope: ScopeGlobal, DefaultKeys: []string{"1", "ctrl+shift+e"}, DefaultHelp: "1 / Ctrl+Shift+E", DescKey: i18n.KeyDescFocusExplorer, Binding: &km.Global.FocusExplorer},
		{ID: "global.focus_scm", Scope: ScopeGlobal, DefaultKeys: []string{"2", "ctrl+shift+g"}, DefaultHelp: "2 / Ctrl+Shift+G", DescKey: i18n.KeyDescFocusSCM, Binding: &km.Global.FocusSCM},
		{ID: "global.switch_focus", Scope: ScopeGlobal, DefaultKeys: []string{"tab", "shift+tab"}, DefaultHelp: "Tab / Shift+Tab", DescKey: i18n.KeyDescSwitchFocus, Binding: &km.Global.SwitchFocus},
		{ID: "global.toggle_sidebar", Scope: ScopeGlobal, DefaultKeys: []string{"ctrl+b"}, DefaultHelp: "Ctrl+B", DescKey: i18n.KeyDescToggleSidebar, Binding: &km.Global.ToggleSidebar},
		{ID: "global.sidebar_narrower", Scope: ScopeGlobal, DefaultKeys: []string{"<"}, DefaultHelp: "<", DescKey: i18n.KeyDescSidebarNarrower, Binding: &km.Global.SidebarNarrower},
		{ID: "global.sidebar_wider", Scope: ScopeGlobal, DefaultKeys: []string{">"}, DefaultHelp: ">", DescKey: i18n.KeyDescSidebarWider, Binding: &km.Global.SidebarWider},
		{ID: "global.quick_open", Scope: ScopeGlobal, DefaultKeys: []string{"ctrl+p"}, DefaultHelp: "Ctrl+P", DescKey: i18n.KeyDescQuickOpen, Binding: &km.Global.QuickOpen},
		{ID: "global.reload", Scope: ScopeGlobal, DefaultKeys: []string{"r", "f5"}, DefaultHelp: "r / F5", DescKey: i18n.KeyDescReload, Binding: &km.Global.Reload},
		{ID: "global.help", Scope: ScopeGlobal, DefaultKeys: []string{"?", "f1"}, DefaultHelp: "? / F1", DescKey: i18n.KeyDescHelp, Binding: &km.Global.Help},
		{ID: "global.quit", Scope: ScopeGlobal, DefaultKeys: []string{"q"}, DefaultHelp: "q", DescKey: i18n.KeyDescQuit, Binding: &km.Global.Quit},
		{ID: "global.force_quit", Scope: ScopeGlobal, DefaultKeys: []string{"ctrl+c"}, DefaultHelp: "Ctrl+C", DescKey: i18n.KeyDescForceQuit, Fixed: true, Binding: &km.Global.ForceQuit},

		// explorer
		{ID: "explorer.expand", Scope: ScopeExplorer, DefaultKeys: []string{"l", "right"}, DefaultHelp: "l / →", DescKey: i18n.KeyDescExplorerExpand, Binding: &km.Explorer.Expand},
		{ID: "explorer.collapse", Scope: ScopeExplorer, DefaultKeys: []string{"h", "left"}, DefaultHelp: "h / ←", DescKey: i18n.KeyDescExplorerCollapse, Binding: &km.Explorer.Collapse},
		{ID: "explorer.open", Scope: ScopeExplorer, DefaultKeys: []string{"enter"}, DefaultHelp: "Enter", DescKey: i18n.KeyDescExplorerOpen, Binding: &km.Explorer.Open},
		{ID: "explorer.preview", Scope: ScopeExplorer, DefaultKeys: []string{"space"}, DefaultHelp: "Space", DescKey: i18n.KeyDescExplorerPreview, Binding: &km.Explorer.Preview},
		{ID: "explorer.filter", Scope: ScopeExplorer, DefaultKeys: []string{"/"}, DefaultHelp: "/", DescKey: i18n.KeyDescExplorerFilter, Binding: &km.Explorer.Filter},
		{ID: "explorer.toggle_hidden", Scope: ScopeExplorer, DefaultKeys: []string{"."}, DefaultHelp: ".", DescKey: i18n.KeyDescExplorerHidden, Binding: &km.Explorer.ToggleHidden},
		{ID: "explorer.toggle_ignored", Scope: ScopeExplorer, DefaultKeys: []string{"I"}, DefaultHelp: "I", DescKey: i18n.KeyDescExplorerIgnored, Binding: &km.Explorer.ToggleIgnored},
		{ID: "explorer.collapse_all", Scope: ScopeExplorer, DefaultKeys: []string{"C"}, DefaultHelp: "C", DescKey: i18n.KeyDescExplorerCollapseAll, Binding: &km.Explorer.CollapseAll},
		{ID: "explorer.move_down", Scope: ScopeExplorer, DefaultKeys: []string{"j", "down"}, DefaultHelp: "j / ↓", DescKey: i18n.KeyDescMoveDown, Binding: &km.ExplorerNav.Down},
		{ID: "explorer.move_up", Scope: ScopeExplorer, DefaultKeys: []string{"k", "up"}, DefaultHelp: "k / ↑", DescKey: i18n.KeyDescMoveUp, Binding: &km.ExplorerNav.Up},
		{ID: "explorer.move_top", Scope: ScopeExplorer, DefaultKeys: []string{"g", "home"}, DefaultHelp: "g / Home", DescKey: i18n.KeyDescMoveTop, Binding: &km.ExplorerNav.Top},
		{ID: "explorer.move_bottom", Scope: ScopeExplorer, DefaultKeys: []string{"G", "end"}, DefaultHelp: "G / End", DescKey: i18n.KeyDescMoveBottom, Binding: &km.ExplorerNav.Bottom},
		{ID: "explorer.half_page_down", Scope: ScopeExplorer, DefaultKeys: []string{"ctrl+d"}, DefaultHelp: "Ctrl+D", DescKey: i18n.KeyDescHalfPageDown, Binding: &km.ExplorerNav.HalfPageDown},
		{ID: "explorer.half_page_up", Scope: ScopeExplorer, DefaultKeys: []string{"ctrl+u"}, DefaultHelp: "Ctrl+U", DescKey: i18n.KeyDescHalfPageUp, Binding: &km.ExplorerNav.HalfPageUp},
		{ID: "explorer.page_down", Scope: ScopeExplorer, DefaultKeys: []string{"pgdown"}, DefaultHelp: "PgDn", DescKey: i18n.KeyDescPageDown, Binding: &km.ExplorerNav.PageDown},
		{ID: "explorer.page_up", Scope: ScopeExplorer, DefaultKeys: []string{"pgup"}, DefaultHelp: "PgUp", DescKey: i18n.KeyDescPageUp, Binding: &km.ExplorerNav.PageUp},
		{ID: "explorer.copy_rel_path", Scope: ScopeExplorer, DefaultKeys: []string{"y"}, DefaultHelp: "y", DescKey: i18n.KeyDescCopyRelPath, Binding: &km.ExplorerNav.CopyRelPath},
		{ID: "explorer.copy_abs_path", Scope: ScopeExplorer, DefaultKeys: []string{"Y"}, DefaultHelp: "Y", DescKey: i18n.KeyDescCopyAbsPath, Binding: &km.ExplorerNav.CopyAbsPath},
		{ID: "explorer.open_default", Scope: ScopeExplorer, DefaultKeys: []string{"e"}, DefaultHelp: "e", DescKey: i18n.KeyDescOpenDefault, Binding: &km.ExplorerNav.OpenDefault},
		{ID: "explorer.open_alternate", Scope: ScopeExplorer, DefaultKeys: []string{"E"}, DefaultHelp: "E", DescKey: i18n.KeyDescOpenAlternate, Binding: &km.ExplorerNav.OpenAlternate},

		// scm
		{ID: "scm.open_diff", Scope: ScopeSCM, DefaultKeys: []string{"enter"}, DefaultHelp: "Enter", DescKey: i18n.KeyDescSCMOpenDiff, Binding: &km.SCM.OpenDiff},
		{ID: "scm.preview_diff", Scope: ScopeSCM, DefaultKeys: []string{"space"}, DefaultHelp: "Space", DescKey: i18n.KeyDescSCMPreviewDiff, Binding: &km.SCM.PreviewDiff},
		{ID: "scm.open_file", Scope: ScopeSCM, DefaultKeys: []string{"o"}, DefaultHelp: "o", DescKey: i18n.KeyDescSCMOpenFile, Binding: &km.SCM.OpenFile},
		{ID: "scm.stage", Scope: ScopeSCM, DefaultKeys: []string{"s", "+"}, DefaultHelp: "s / +", DescKey: i18n.KeyDescSCMStage, Binding: &km.SCM.Stage},
		{ID: "scm.unstage", Scope: ScopeSCM, DefaultKeys: []string{"u", "-"}, DefaultHelp: "u / -", DescKey: i18n.KeyDescSCMUnstage, Binding: &km.SCM.Unstage},
		{ID: "scm.stage_all", Scope: ScopeSCM, DefaultKeys: []string{"S"}, DefaultHelp: "S", DescKey: i18n.KeyDescSCMStageAll, Binding: &km.SCM.StageAll},
		{ID: "scm.unstage_all", Scope: ScopeSCM, DefaultKeys: []string{"U"}, DefaultHelp: "U", DescKey: i18n.KeyDescSCMUnstageAll, Binding: &km.SCM.UnstageAll},
		{ID: "scm.discard", Scope: ScopeSCM, DefaultKeys: []string{"d"}, DefaultHelp: "d", DescKey: i18n.KeyDescSCMDiscard, Binding: &km.SCM.Discard},
		{ID: "scm.discard_all", Scope: ScopeSCM, DefaultKeys: []string{"D"}, DefaultHelp: "D", DescKey: i18n.KeyDescSCMDiscardAll, Binding: &km.SCM.DiscardAll},
		{ID: "scm.toggle_view", Scope: ScopeSCM, DefaultKeys: []string{"t"}, DefaultHelp: "t", DescKey: i18n.KeyDescSCMToggleView, Binding: &km.SCM.ToggleView},
		{ID: "scm.collapse", Scope: ScopeSCM, DefaultKeys: []string{"h", "left"}, DefaultHelp: "h / ←", DescKey: i18n.KeyDescSCMCollapse, Binding: &km.SCM.Collapse},
		{ID: "scm.expand", Scope: ScopeSCM, DefaultKeys: []string{"l", "right"}, DefaultHelp: "l / →", DescKey: i18n.KeyDescSCMExpand, Binding: &km.SCM.Expand},
		{ID: "scm.move_down", Scope: ScopeSCM, DefaultKeys: []string{"j", "down"}, DefaultHelp: "j / ↓", DescKey: i18n.KeyDescMoveDown, Binding: &km.SCMNav.Down},
		{ID: "scm.move_up", Scope: ScopeSCM, DefaultKeys: []string{"k", "up"}, DefaultHelp: "k / ↑", DescKey: i18n.KeyDescMoveUp, Binding: &km.SCMNav.Up},
		{ID: "scm.move_top", Scope: ScopeSCM, DefaultKeys: []string{"g", "home"}, DefaultHelp: "g / Home", DescKey: i18n.KeyDescMoveTop, Binding: &km.SCMNav.Top},
		{ID: "scm.move_bottom", Scope: ScopeSCM, DefaultKeys: []string{"G", "end"}, DefaultHelp: "G / End", DescKey: i18n.KeyDescMoveBottom, Binding: &km.SCMNav.Bottom},
		{ID: "scm.half_page_down", Scope: ScopeSCM, DefaultKeys: []string{"ctrl+d"}, DefaultHelp: "Ctrl+D", DescKey: i18n.KeyDescHalfPageDown, Binding: &km.SCMNav.HalfPageDown},
		{ID: "scm.half_page_up", Scope: ScopeSCM, DefaultKeys: []string{"ctrl+u"}, DefaultHelp: "Ctrl+U", DescKey: i18n.KeyDescHalfPageUp, Binding: &km.SCMNav.HalfPageUp},
		{ID: "scm.page_down", Scope: ScopeSCM, DefaultKeys: []string{"pgdown"}, DefaultHelp: "PgDn", DescKey: i18n.KeyDescPageDown, Binding: &km.SCMNav.PageDown},
		{ID: "scm.page_up", Scope: ScopeSCM, DefaultKeys: []string{"pgup"}, DefaultHelp: "PgUp", DescKey: i18n.KeyDescPageUp, Binding: &km.SCMNav.PageUp},
		{ID: "scm.copy_rel_path", Scope: ScopeSCM, DefaultKeys: []string{"y"}, DefaultHelp: "y", DescKey: i18n.KeyDescCopyRelPath, Binding: &km.SCMNav.CopyRelPath},
		{ID: "scm.copy_abs_path", Scope: ScopeSCM, DefaultKeys: []string{"Y"}, DefaultHelp: "Y", DescKey: i18n.KeyDescCopyAbsPath, Binding: &km.SCMNav.CopyAbsPath},
		{ID: "scm.open_default", Scope: ScopeSCM, DefaultKeys: []string{"e"}, DefaultHelp: "e", DescKey: i18n.KeyDescOpenDefault, Binding: &km.SCMNav.OpenDefault},
		{ID: "scm.open_alternate", Scope: ScopeSCM, DefaultKeys: []string{"E"}, DefaultHelp: "E", DescKey: i18n.KeyDescOpenAlternate, Binding: &km.SCMNav.OpenAlternate},

		// editor
		{ID: "editor.move_down", Scope: ScopeEditor, DefaultKeys: []string{"j", "down"}, DefaultHelp: "j / ↓", DescKey: i18n.KeyDescMoveDown, Binding: &km.Viewer.Down},
		{ID: "editor.move_up", Scope: ScopeEditor, DefaultKeys: []string{"k", "up"}, DefaultHelp: "k / ↑", DescKey: i18n.KeyDescMoveUp, Binding: &km.Viewer.Up},
		{ID: "editor.half_page_down", Scope: ScopeEditor, DefaultKeys: []string{"ctrl+d"}, DefaultHelp: "Ctrl+D", DescKey: i18n.KeyDescHalfPageDown, Binding: &km.Viewer.HalfPageDown},
		{ID: "editor.half_page_up", Scope: ScopeEditor, DefaultKeys: []string{"ctrl+u"}, DefaultHelp: "Ctrl+U", DescKey: i18n.KeyDescHalfPageUp, Binding: &km.Viewer.HalfPageUp},
		{ID: "editor.page_down", Scope: ScopeEditor, DefaultKeys: []string{"pgdown", "space"}, DefaultHelp: "PgDn / Space", DescKey: i18n.KeyDescPageDown, Binding: &km.Viewer.PageDown},
		{ID: "editor.page_up", Scope: ScopeEditor, DefaultKeys: []string{"pgup"}, DefaultHelp: "PgUp", DescKey: i18n.KeyDescPageUp, Binding: &km.Viewer.PageUp},
		{ID: "editor.move_top", Scope: ScopeEditor, DefaultKeys: []string{"g", "home"}, DefaultHelp: "g / Home", DescKey: i18n.KeyDescMoveTop, Binding: &km.Viewer.Top},
		{ID: "editor.move_bottom", Scope: ScopeEditor, DefaultKeys: []string{"G", "end"}, DefaultHelp: "G / End", DescKey: i18n.KeyDescMoveBottom, Binding: &km.Viewer.Bottom},
		{ID: "editor.scroll_right", Scope: ScopeEditor, DefaultKeys: []string{"l", "right"}, DefaultHelp: "l / →", DescKey: i18n.KeyDescScrollRight, Binding: &km.Viewer.ScrollRight},
		{ID: "editor.scroll_left", Scope: ScopeEditor, DefaultKeys: []string{"h", "left"}, DefaultHelp: "h / ←", DescKey: i18n.KeyDescScrollLeft, Binding: &km.Viewer.ScrollLeft},
		{ID: "editor.search", Scope: ScopeEditor, DefaultKeys: []string{"/"}, DefaultHelp: "/", DescKey: i18n.KeyDescViewerSearch, Binding: &km.Viewer.Search},
		{ID: "editor.next_match", Scope: ScopeEditor, DefaultKeys: []string{"n"}, DefaultHelp: "n", DescKey: i18n.KeyDescViewerNextMatch, Binding: &km.Viewer.NextMatch},
		{ID: "editor.prev_match", Scope: ScopeEditor, DefaultKeys: []string{"N"}, DefaultHelp: "N", DescKey: i18n.KeyDescViewerPrevMatch, Binding: &km.Viewer.PrevMatch},
		{ID: "editor.goto_line", Scope: ScopeEditor, DefaultKeys: []string{":", "ctrl+g"}, DefaultHelp: ": / Ctrl+G", DescKey: i18n.KeyDescViewerGotoLine, Binding: &km.Viewer.GotoLine},
		{ID: "editor.toggle_wrap", Scope: ScopeEditor, DefaultKeys: []string{"w"}, DefaultHelp: "w", DescKey: i18n.KeyDescViewerWrap, Binding: &km.Viewer.ToggleWrap},
		{ID: "editor.next_tab", Scope: ScopeEditor, DefaultKeys: []string{"}"}, DefaultHelp: "}", DescKey: i18n.KeyDescTabNext, Binding: &km.Viewer.NextTab},
		{ID: "editor.prev_tab", Scope: ScopeEditor, DefaultKeys: []string{"{"}, DefaultHelp: "{", DescKey: i18n.KeyDescTabPrev, Binding: &km.Viewer.PrevTab},
		{ID: "editor.close_tab", Scope: ScopeEditor, DefaultKeys: []string{"x"}, DefaultHelp: "x", DescKey: i18n.KeyDescTabClose, Binding: &km.Viewer.CloseTab},
		{ID: "editor.pin_tab", Scope: ScopeEditor, DefaultKeys: []string{"p"}, DefaultHelp: "p", DescKey: i18n.KeyDescTabPin, Binding: &km.Viewer.PinTab},
		{ID: "editor.open_default", Scope: ScopeEditor, DefaultKeys: []string{"e"}, DefaultHelp: "e", DescKey: i18n.KeyDescOpenDefault, Binding: &km.Viewer.OpenDefault},
		{ID: "editor.open_alternate", Scope: ScopeEditor, DefaultKeys: []string{"E"}, DefaultHelp: "E", DescKey: i18n.KeyDescOpenAlternate, Binding: &km.Viewer.OpenAlternate},
		{ID: "editor.copy_rel_path", Scope: ScopeEditor, DefaultKeys: []string{"y"}, DefaultHelp: "y", DescKey: i18n.KeyDescCopyRelPath, Binding: &km.Viewer.CopyRelPath},

		// diff
		{ID: "diff.next_hunk", Scope: ScopeDiff, DefaultKeys: []string{"]"}, DefaultHelp: "]", DescKey: i18n.KeyDescDiffNextHunk, Binding: &km.Diff.NextHunk},
		{ID: "diff.prev_hunk", Scope: ScopeDiff, DefaultKeys: []string{"["}, DefaultHelp: "[", DescKey: i18n.KeyDescDiffPrevHunk, Binding: &km.Diff.PrevHunk},
		{ID: "diff.toggle_layout", Scope: ScopeDiff, DefaultKeys: []string{"v"}, DefaultHelp: "v", DescKey: i18n.KeyDescDiffToggleLayout, Binding: &km.Diff.ToggleLayout},
		{ID: "diff.toggle_full_file", Scope: ScopeDiff, DefaultKeys: []string{"f"}, DefaultHelp: "f", DescKey: i18n.KeyDescDiffToggleFullFile, Binding: &km.Diff.ToggleFullFile},
		{ID: "diff.toggle_whitespace", Scope: ScopeDiff, DefaultKeys: []string{"i"}, DefaultHelp: "i", DescKey: i18n.KeyDescDiffToggleWhitespace, Binding: &km.Diff.ToggleWhitespace},
		{ID: "diff.stage", Scope: ScopeDiff, DefaultKeys: []string{"s"}, DefaultHelp: "s", DescKey: i18n.KeyDescDiffStage, Binding: &km.Diff.Stage},
		{ID: "diff.unstage", Scope: ScopeDiff, DefaultKeys: []string{"u"}, DefaultHelp: "u", DescKey: i18n.KeyDescDiffUnstage, Binding: &km.Diff.Unstage},

		// dialog
		{ID: "dialog.confirm", Scope: ScopeDialog, DefaultKeys: []string{"y", "Y"}, DefaultHelp: "y", DescKey: i18n.KeyDescDialogConfirm, Binding: &km.Dialog.Confirm},
		{ID: "dialog.cancel", Scope: ScopeDialog, DefaultKeys: []string{"n", "N", "esc"}, DefaultHelp: "n / Esc", DescKey: i18n.KeyDescDialogCancel, Binding: &km.Dialog.Cancel},
		{ID: "dialog.select_confirm", Scope: ScopeDialog, DefaultKeys: []string{"left", "h"}, DefaultHelp: "← / h", DescKey: i18n.KeyDescDialogSelectConfirm, Binding: &km.Dialog.SelectConfirm},
		{ID: "dialog.select_cancel", Scope: ScopeDialog, DefaultKeys: []string{"right", "l"}, DefaultHelp: "→ / l", DescKey: i18n.KeyDescDialogSelectCancel, Binding: &km.Dialog.SelectCancel},
		{ID: "dialog.toggle_button", Scope: ScopeDialog, DefaultKeys: []string{"tab", "shift+tab"}, DefaultHelp: "Tab / Shift+Tab", DescKey: i18n.KeyDescDialogToggleButton, Binding: &km.Dialog.ToggleButton},
		{ID: "dialog.submit", Scope: ScopeDialog, DefaultKeys: []string{"enter"}, DefaultHelp: "Enter", DescKey: i18n.KeyDescDialogSubmit, Binding: &km.Dialog.Submit},

		// quickopen
		{ID: "quickopen.up", Scope: ScopeQuickOpen, DefaultKeys: []string{"up"}, DefaultHelp: "↑", DescKey: i18n.KeyDescQuickOpenUp, Binding: &km.QuickOpen.Up},
		{ID: "quickopen.down", Scope: ScopeQuickOpen, DefaultKeys: []string{"down"}, DefaultHelp: "↓", DescKey: i18n.KeyDescQuickOpenDown, Binding: &km.QuickOpen.Down},
		{ID: "quickopen.open", Scope: ScopeQuickOpen, DefaultKeys: []string{"enter"}, DefaultHelp: "Enter", DescKey: i18n.KeyDescQuickOpenOpen, Binding: &km.QuickOpen.Open},
		{ID: "quickopen.close", Scope: ScopeQuickOpen, DefaultKeys: []string{"esc"}, DefaultHelp: "Esc", DescKey: i18n.KeyDescQuickOpenClose, Binding: &km.QuickOpen.Close},
	}
}

// DefaultKeyMap constructs the default SPEC §10.2 keybindings with localized descriptions.
func DefaultKeyMap(cat i18n.Catalog) KeyMap {
	km, _ := BuildKeyMap(cat, nil)
	return km
}

// BuildKeyMap constructs a KeyMap from defaults, applies [keymap] overrides, and
// detects/resolves key conflicts within the same scope and between global and each scope.
func BuildKeyMap(cat i18n.Catalog, overrides map[string][]string) (KeyMap, []string) {
	var km KeyMap
	entries := km.Table()

	byID := make(map[string]int, len(entries))
	effective := make([][]string, len(entries))
	userSpec := make([]bool, len(entries))
	modified := make([]bool, len(entries))

	for i, e := range entries {
		byID[e.ID] = i
		effective[i] = slices.Clone(e.DefaultKeys)
	}

	var warnings []string

	// Apply [keymap] overrides in deterministic order.
	for _, id := range slices.Sorted(maps.Keys(overrides)) {
		idx, ok := byID[id]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("keymap.%s: unknown action", id))
			continue
		}
		if entries[idx].Fixed {
			warnings = append(warnings, fmt.Sprintf("keymap.%s: Ctrl+C cannot be overridden", id))
			continue
		}
		rawList := overrides[id]
		if len(rawList) == 0 {
			effective[idx] = nil
			userSpec[idx] = true
			modified[idx] = true
			continue
		}
		var valid []string
		for _, raw := range rawList {
			norm, ok := NormalizeKeySpec(raw)
			if !ok {
				warnings = append(warnings, fmt.Sprintf("keymap.%s: invalid key %q", id, raw))
				continue
			}
			if norm == "ctrl+c" {
				warnings = append(warnings, fmt.Sprintf("keymap.%s: Ctrl+C cannot be assigned", id))
				continue
			}
			if !slices.Contains(valid, norm) {
				valid = append(valid, norm)
			}
		}
		if len(valid) == 0 {
			// All keys in override were invalid; preserve default binding.
			continue
		}
		effective[idx] = valid
		userSpec[idx] = true
		modified[idx] = true
	}

	// Conflict detection across simultaneously active scope groups.
	// Modal overlays (dialog, quickopen) block global keys per SPEC §10.1.
	scopeGroups := [][]KeyScope{
		{ScopeGlobal, ScopeExplorer},
		{ScopeGlobal, ScopeSCM},
		{ScopeGlobal, ScopeEditor},
		{ScopeGlobal, ScopeEditor, ScopeDiff},
		{ScopeDialog},
		{ScopeQuickOpen},
	}

	type conflictPair struct {
		key    string
		winner string
		loser  string
	}
	seenConflict := make(map[conflictPair]bool)

	for _, group := range scopeGroups {
		byKey := make(map[string][]int)
		for i, e := range entries {
			if !slices.Contains(group, e.Scope) {
				continue
			}
			for _, k := range effective[i] {
				byKey[k] = append(byKey[k], i)
			}
		}

		for _, k := range slices.Sorted(maps.Keys(byKey)) {
			idxs := byKey[k]
			if len(idxs) <= 1 {
				continue
			}
			// Precedence: Fixed > user-specified > default; ties broken by action ID ascending.
			slices.SortFunc(idxs, func(a, b int) int {
				if entries[a].Fixed != entries[b].Fixed {
					if entries[a].Fixed {
						return -1
					}
					return 1
				}
				if userSpec[a] != userSpec[b] {
					if userSpec[a] {
						return -1
					}
					return 1
				}
				return strings.Compare(entries[a].ID, entries[b].ID)
			})

			winner := idxs[0]
			for _, loser := range idxs[1:] {
				cp := conflictPair{key: k, winner: entries[winner].ID, loser: entries[loser].ID}
				if !seenConflict[cp] {
					seenConflict[cp] = true
					warnings = append(warnings, fmt.Sprintf("keymap conflict on %q: %s overrides %s", k, entries[winner].ID, entries[loser].ID))
				}
				// Strip colliding key from loser so winner unambiguously dispatches.
				effective[loser] = removeString(effective[loser], k)
				modified[loser] = true
			}
		}
	}

	// Materialize key.Binding instances onto km.
	for i, e := range entries {
		keys := effective[i]
		matchKeys := expandMatchKeys(keys)
		helpKey := e.DefaultHelp
		if modified[i] {
			helpKey = FormatKeyLabel(keys)
		}
		b := key.NewBinding(
			key.WithKeys(matchKeys...),
			key.WithHelp(helpKey, cat.T(e.DescKey)),
		)
		if len(keys) == 0 {
			b.SetEnabled(false)
		}
		*e.Binding = b
	}

	return km, warnings
}

func removeString(list []string, target string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s != target {
			out = append(out, s)
		}
	}
	return out
}

// expandMatchKeys adds Bubble Tea v2 compatibility aliases for runtime matching.
func expandMatchKeys(canonical []string) []string {
	out := make([]string, 0, len(canonical)+2)
	for _, k := range canonical {
		out = append(out, k)
		if k == "space" {
			out = append(out, " ")
		}
		if strings.HasPrefix(k, "ctrl+shift+") && len(k) == len("ctrl+shift+")+1 {
			ch := k[len(k)-1]
			if ch >= 'a' && ch <= 'z' {
				out = append(out, "ctrl+"+strings.ToUpper(string(ch)))
			}
		}
	}
	return out
}

var namedKeys = map[string]string{
	"enter":     "enter",
	"tab":       "tab",
	"esc":       "esc",
	"escape":    "esc",
	"backspace": "backspace",
	"delete":    "delete",
	"del":       "delete",
	"space":     "space",
	"up":        "up",
	"down":      "down",
	"left":      "left",
	"right":     "right",
	"home":      "home",
	"end":       "end",
	"pgup":      "pgup",
	"pgdown":    "pgdown",
	"pgdn":      "pgdown",
	"insert":    "insert",
}

// NormalizeKeySpec validates and normalizes a Bubble Tea v2 key specification string.
func NormalizeKeySpec(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	if raw == " " {
		return "space", true
	}
	if strings.TrimSpace(raw) == "" {
		return "", false
	}

	// Parse leading modifiers (ctrl+, alt+, shift+, super+, meta+).
	var hasCtrl, hasAlt, hasShift, hasSuper bool
	rem := raw
	for {
		lower := strings.ToLower(rem)
		switch {
		case strings.HasPrefix(lower, "ctrl+"):
			if hasCtrl {
				return "", false
			}
			hasCtrl = true
			rem = rem[5:]
		case strings.HasPrefix(lower, "alt+"):
			if hasAlt {
				return "", false
			}
			hasAlt = true
			rem = rem[4:]
		case strings.HasPrefix(lower, "shift+"):
			if hasShift {
				return "", false
			}
			hasShift = true
			rem = rem[6:]
		case strings.HasPrefix(lower, "super+") || strings.HasPrefix(lower, "meta+"):
			if hasSuper {
				return "", false
			}
			hasSuper = true
			if strings.HasPrefix(lower, "super+") {
				rem = rem[6:]
			} else {
				rem = rem[5:]
			}
		default:
			goto doneMods
		}
	}
doneMods:
	if rem == "" {
		return "", false
	}

	hasMods := hasCtrl || hasAlt || hasShift || hasSuper
	base, ok := normalizeKeyBase(rem, hasMods)
	if !ok {
		return "", false
	}

	if !hasMods {
		return base, true
	}

	var parts []string
	if hasCtrl {
		parts = append(parts, "ctrl")
	}
	if hasAlt {
		parts = append(parts, "alt")
	}
	if hasSuper {
		parts = append(parts, "super")
	}
	if hasShift {
		parts = append(parts, "shift")
	}
	parts = append(parts, base)
	return strings.Join(parts, "+"), true
}

func normalizeKeyBase(s string, hasMods bool) (string, bool) {
	if s == " " {
		return "space", true
	}
	lower := strings.ToLower(s)
	if canon, ok := namedKeys[lower]; ok {
		return canon, true
	}
	// Function keys f1..f20
	if len(lower) >= 2 && lower[0] == 'f' {
		if n, err := strconv.Atoi(lower[1:]); err == nil && n >= 1 && n <= 20 {
			return fmt.Sprintf("f%d", n), true
		}
	}
	// Single printable rune
	r, size := utf8.DecodeRuneInString(s)
	if size == len(s) && r != utf8.RuneError && unicode.IsPrint(r) {
		if hasMods && r >= 'A' && r <= 'Z' {
			return string(unicode.ToLower(r)), true
		}
		return s, true
	}
	return "", false
}

// FormatKeyLabel formats canonical key strings for display in the help overlay and docs.
func FormatKeyLabel(keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, formatSingleKey(k))
	}
	return strings.Join(parts, " / ")
}

func formatSingleKey(k string) string {
	switch k {
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "left":
		return "←"
	case "right":
		return "→"
	case "enter":
		return "Enter"
	case "esc":
		return "Esc"
	case "tab":
		return "Tab"
	case "space":
		return "Space"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "pgup":
		return "PgUp"
	case "pgdown":
		return "PgDn"
	case "backspace":
		return "Backspace"
	case "delete":
		return "Delete"
	case "insert":
		return "Insert"
	}
	if len(k) >= 2 && k[0] == 'f' {
		if _, err := strconv.Atoi(k[1:]); err == nil {
			return strings.ToUpper(k)
		}
	}
	if strings.Contains(k, "+") && len(k) > 1 {
		segs := strings.Split(k, "+")
		for i, seg := range segs {
			switch seg {
			case "ctrl":
				segs[i] = "Ctrl"
			case "alt":
				segs[i] = "Alt"
			case "shift":
				segs[i] = "Shift"
			case "super":
				segs[i] = "Super"
			default:
				if len(seg) == 1 && seg[0] >= 'a' && seg[0] <= 'z' {
					segs[i] = strings.ToUpper(seg)
				} else {
					segs[i] = formatSingleKey(seg)
				}
			}
		}
		return strings.Join(segs, "+")
	}
	return k
}

// RenderDocsMarkdown generates the canonical docs/keymap.md content from the binding table.
func (km *KeyMap) RenderDocsMarkdown(cat i18n.Catalog) string {
	entries := km.Table()

	var sb strings.Builder
	sb.WriteString("# Keymap Actions\n\n")
	sb.WriteString("`config.toml` の `[keymap]` セクションで指定できるアクション ID の一覧です。\n\n")
	sb.WriteString("```toml\n[keymap]\n\"explorer.collapse_all\" = [\"z\"]\n```\n\n")
	sb.WriteString("- キー表記は Bubble Tea v2 の正規形（例: `ctrl+p`, `shift+tab`, `f5`, `space`, `enter`, `z`, `C`）を使用します。\n")
	sb.WriteString("- `global.force_quit` (`Ctrl+C`) は上書きできません。\n")

	scopeOrder := []KeyScope{
		ScopeGlobal,
		ScopeExplorer,
		ScopeSCM,
		ScopeEditor,
		ScopeDiff,
		ScopeDialog,
		ScopeQuickOpen,
	}

	for _, sc := range scopeOrder {
		sb.WriteString("\n## " + string(sc) + "\n\n")
		sb.WriteString("| Action ID | Default Keys | Description |\n")
		sb.WriteString("|---|---|---|\n")
		for _, e := range entries {
			if e.Scope != sc {
				continue
			}
			keysJSON := make([]string, len(e.DefaultKeys))
			for i, k := range e.DefaultKeys {
				keysJSON[i] = "`" + k + "`"
			}
			desc := strings.ReplaceAll(cat.T(e.DescKey), "|", "\\|")
			if e.Fixed {
				desc += " (上書き不可)"
			}
			sb.WriteString(fmt.Sprintf("| `%s` | %s | %s |\n", e.ID, strings.Join(keysJSON, ", "), desc))
		}
	}

	return sb.String()
}

func (g GlobalKeys) All() []key.Binding {
	return []key.Binding{
		g.FocusExplorer, g.FocusSCM, g.SwitchFocus, g.ToggleSidebar,
		g.SidebarNarrower, g.SidebarWider, g.QuickOpen, g.Reload, g.Help, g.Quit, g.ForceQuit,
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
		s.Discard, s.DiscardAll, s.ToggleView, s.Collapse, s.Expand,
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
				overlay.HelpSection{Title: cat.T(i18n.KeyHelpScopeSidebar), Bindings: km.SCMNav.All()},
			)
		} else {
			sections = append(sections,
				overlay.HelpSection{Title: cat.T(i18n.KeyHelpScopeExplorer), Bindings: km.Explorer.All()},
				overlay.HelpSection{Title: cat.T(i18n.KeyHelpScopeSidebar), Bindings: km.ExplorerNav.All()},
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
