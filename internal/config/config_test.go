package config

import (
	"slices"
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()

	// [ui]
	if cfg.UI.Lang != "ja" {
		t.Errorf("UI.Lang = %q, want %q", cfg.UI.Lang, "ja")
	}
	if cfg.UI.Theme != "auto" {
		t.Errorf("UI.Theme = %q, want %q", cfg.UI.Theme, "auto")
	}
	if cfg.UI.Icons != "nerd" {
		t.Errorf("UI.Icons = %q, want %q", cfg.UI.Icons, "nerd")
	}
	if !cfg.UI.ActivityBar {
		t.Errorf("UI.ActivityBar = false, want true")
	}
	if !cfg.UI.Breadcrumbs {
		t.Errorf("UI.Breadcrumbs = false, want true")
	}
	if !cfg.UI.Mouse {
		t.Errorf("UI.Mouse = false, want true")
	}
	if !cfg.UI.PaintBackground {
		t.Errorf("UI.PaintBackground = false, want true")
	}
	if cfg.UI.SidebarWidth != 0 {
		t.Errorf("UI.SidebarWidth = %d, want 0", cfg.UI.SidebarWidth)
	}

	// [explorer]
	if !cfg.Explorer.ShowHidden {
		t.Errorf("Explorer.ShowHidden = false, want true")
	}
	if !cfg.Explorer.DimIgnored {
		t.Errorf("Explorer.DimIgnored = false, want true")
	}
	if cfg.Explorer.HideIgnored {
		t.Errorf("Explorer.HideIgnored = true, want false")
	}
	wantExclude := []string{".git", ".DS_Store"}
	if !slices.Equal(cfg.Explorer.Exclude, wantExclude) {
		t.Errorf("Explorer.Exclude = %v, want %v", cfg.Explorer.Exclude, wantExclude)
	}
	if !cfg.Explorer.CompactFolders {
		t.Errorf("Explorer.CompactFolders = false, want true")
	}
	if !cfg.Explorer.AutoPreview {
		t.Errorf("Explorer.AutoPreview = false, want true")
	}
	if !cfg.Explorer.AutoReveal {
		t.Errorf("Explorer.AutoReveal = false, want true")
	}
	if cfg.Explorer.Sort != "default" {
		t.Errorf("Explorer.Sort = %q, want %q", cfg.Explorer.Sort, "default")
	}

	// [editor]
	if cfg.Editor.SyntaxTheme != "" {
		t.Errorf("Editor.SyntaxTheme = %q, want empty", cfg.Editor.SyntaxTheme)
	}
	if cfg.Editor.TabSize != 4 {
		t.Errorf("Editor.TabSize = %d, want 4", cfg.Editor.TabSize)
	}
	if cfg.Editor.Wrap {
		t.Errorf("Editor.Wrap = true, want false")
	}
	if !cfg.Editor.LineNumbers {
		t.Errorf("Editor.LineNumbers = false, want true")
	}
	if !cfg.Editor.IndentGuides {
		t.Errorf("Editor.IndentGuides = false, want true")
	}
	if cfg.Editor.HighlightMaxSizeMB != 2 {
		t.Errorf("Editor.HighlightMaxSizeMB = %d, want 2", cfg.Editor.HighlightMaxSizeMB)
	}
	if cfg.Editor.MaxFileSizeMB != 10 {
		t.Errorf("Editor.MaxFileSizeMB = %d, want 10", cfg.Editor.MaxFileSizeMB)
	}
	if cfg.Editor.MaxTabs != 12 {
		t.Errorf("Editor.MaxTabs = %d, want 12", cfg.Editor.MaxTabs)
	}

	// [diff]
	if cfg.Diff.Layout != "auto" {
		t.Errorf("Diff.Layout = %q, want %q", cfg.Diff.Layout, "auto")
	}
	if cfg.Diff.SplitMinWidth != 140 {
		t.Errorf("Diff.SplitMinWidth = %d, want 140", cfg.Diff.SplitMinWidth)
	}
	if cfg.Diff.ContextLines != 3 {
		t.Errorf("Diff.ContextLines = %d, want 3", cfg.Diff.ContextLines)
	}
	if cfg.Diff.IgnoreWhitespace {
		t.Errorf("Diff.IgnoreWhitespace = true, want false")
	}
	if cfg.Diff.FullFile {
		t.Errorf("Diff.FullFile = true, want false")
	}

	// [scm]
	if cfg.SCM.ViewMode != "list" {
		t.Errorf("SCM.ViewMode = %q, want %q", cfg.SCM.ViewMode, "list")
	}
	if !cfg.SCM.AutoPreview {
		t.Errorf("SCM.AutoPreview = false, want true")
	}
	if cfg.SCM.Untracked != "all" {
		t.Errorf("SCM.Untracked = %q, want %q", cfg.SCM.Untracked, "all")
	}
	if cfg.SCM.UntrackedLimit != 5000 {
		t.Errorf("SCM.UntrackedLimit = %d, want 5000", cfg.SCM.UntrackedLimit)
	}
	if !cfg.SCM.BackupOnDiscard {
		t.Errorf("SCM.BackupOnDiscard = false, want true")
	}

	// [open]
	if cfg.Open.Default != "gui" {
		t.Errorf("Open.Default = %q, want %q", cfg.Open.Default, "gui")
	}
	if cfg.Open.GUI != "code -g {path}:{line}" {
		t.Errorf("Open.GUI = %q, want %q", cfg.Open.GUI, "code -g {path}:{line}")
	}
	if cfg.Open.Terminal != "${EDITOR} +{line} {path}" {
		t.Errorf("Open.Terminal = %q, want %q", cfg.Open.Terminal, "${EDITOR} +{line} {path}")
	}

	// [watch]
	if !cfg.Watch.Enabled {
		t.Errorf("Watch.Enabled = false, want true")
	}
	if cfg.Watch.DebounceMS != 300 {
		t.Errorf("Watch.DebounceMS = %d, want 300", cfg.Watch.DebounceMS)
	}
	if cfg.Watch.PollIntervalSec != 0 {
		t.Errorf("Watch.PollIntervalSec = %d, want 0", cfg.Watch.PollIntervalSec)
	}

	// [keymap]
	if cfg.Keymap == nil || len(cfg.Keymap) != 0 {
		t.Errorf("Keymap = %v, want empty non-nil map", cfg.Keymap)
	}
}
