package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestResolvePath(t *testing.T) {
	tests := []struct {
		name         string
		explicit     string
		xdg          string
		home         string
		wantPath     string
		wantExplicit bool
	}{
		{
			name:         "explicit overrides XDG and HOME",
			explicit:     "/custom/codeview.toml",
			xdg:          "/xdg",
			home:         "/home/u",
			wantPath:     "/custom/codeview.toml",
			wantExplicit: true,
		},
		{
			name:         "XDG_CONFIG_HOME used when explicit empty",
			explicit:     "",
			xdg:          "/home/u/.cfg",
			home:         "/home/u",
			wantPath:     filepath.Join("/home/u/.cfg", "codeview", "config.toml"),
			wantExplicit: false,
		},
		{
			name:         "HOME fallback when XDG_CONFIG_HOME unset",
			explicit:     "",
			xdg:          "",
			home:         "/home/u",
			wantPath:     filepath.Join("/home/u", ".config", "codeview", "config.toml"),
			wantExplicit: false,
		},
		{
			name:         "all empty returns empty",
			explicit:     "",
			xdg:          "",
			home:         "",
			wantPath:     "",
			wantExplicit: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPath, gotExplicit := ResolvePath(tt.explicit, tt.xdg, tt.home)
			if gotPath != tt.wantPath || gotExplicit != tt.wantExplicit {
				t.Errorf("ResolvePath(%q, %q, %q) = (%q, %v), want (%q, %v)",
					tt.explicit, tt.xdg, tt.home, gotPath, gotExplicit, tt.wantPath, tt.wantExplicit)
			}
		})
	}
}

func TestLoadFileBehavior(t *testing.T) {
	tmp := t.TempDir()

	t.Run("missing default path returns defaults silently", func(t *testing.T) {
		p := filepath.Join(tmp, "nonexistent", "config.toml")
		cfg, warns, err := LoadFile(p, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(warns) != 0 {
			t.Errorf("warnings = %v, want none", warns)
		}
		if cfg.Editor.TabSize != 4 {
			t.Errorf("TabSize = %d, want 4", cfg.Editor.TabSize)
		}
	})

	t.Run("missing explicit path returns ErrConfigNotFound", func(t *testing.T) {
		p := filepath.Join(tmp, "no-such.toml")
		_, _, err := LoadFile(p, true)
		if !errors.Is(err, ErrConfigNotFound) {
			t.Fatalf("err = %v, want ErrConfigNotFound", err)
		}
	})

	t.Run("valid XDG file is loaded", func(t *testing.T) {
		p := filepath.Join(tmp, "codeview", "config.toml")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("[editor]\ntab_size = 2\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, warns, err := LoadFile(p, false)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(warns) != 0 {
			t.Errorf("warnings = %v, want none", warns)
		}
		if cfg.Editor.TabSize != 2 {
			t.Errorf("TabSize = %d, want 2", cfg.Editor.TabSize)
		}
	})
}

func TestParseAllSpec17Fields(t *testing.T) {
	type fieldCase struct {
		name      string
		key       string
		validTOML string
		checkOK   func(t *testing.T, c Config)
		badType   string
		badRange  string // optional; some bool/unbounded string fields have no range error
		checkDef  func(t *testing.T, c Config)
	}

	def := Default()

	cases := []fieldCase{
		// [ui]
		{
			name:      "ui.lang",
			key:       "ui.lang",
			validTOML: "[ui]\nlang = \"en\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "UI.Lang", c.UI.Lang, "en") },
			badType:   "[ui]\nlang = 123\n",
			badRange:  "[ui]\nlang = \"fr\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "UI.Lang", c.UI.Lang, def.UI.Lang) },
		},
		{
			name:      "ui.theme",
			key:       "ui.theme",
			validTOML: "[ui]\ntheme = \"light\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "UI.Theme", c.UI.Theme, "light") },
			badType:   "[ui]\ntheme = true\n",
			badRange:  "[ui]\ntheme = \"solarized\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "UI.Theme", c.UI.Theme, def.UI.Theme) },
		},
		{
			name:      "ui.icons",
			key:       "ui.icons",
			validTOML: "[ui]\nicons = \"ascii\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "UI.Icons", c.UI.Icons, "ascii") },
			badType:   "[ui]\nicons = 1\n",
			badRange:  "[ui]\nicons = \"emoji\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "UI.Icons", c.UI.Icons, def.UI.Icons) },
		},
		{
			name:      "ui.activity_bar",
			key:       "ui.activity_bar",
			validTOML: "[ui]\nactivity_bar = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "UI.ActivityBar", c.UI.ActivityBar, false) },
			badType:   "[ui]\nactivity_bar = \"no\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "UI.ActivityBar", c.UI.ActivityBar, def.UI.ActivityBar) },
		},
		{
			name:      "ui.breadcrumbs",
			key:       "ui.breadcrumbs",
			validTOML: "[ui]\nbreadcrumbs = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "UI.Breadcrumbs", c.UI.Breadcrumbs, false) },
			badType:   "[ui]\nbreadcrumbs = 0\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "UI.Breadcrumbs", c.UI.Breadcrumbs, def.UI.Breadcrumbs) },
		},
		{
			name:      "ui.mouse",
			key:       "ui.mouse",
			validTOML: "[ui]\nmouse = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "UI.Mouse", c.UI.Mouse, false) },
			badType:   "[ui]\nmouse = \"false\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "UI.Mouse", c.UI.Mouse, def.UI.Mouse) },
		},
		{
			name:      "ui.paint_background",
			key:       "ui.paint_background",
			validTOML: "[ui]\npaint_background = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "UI.PaintBackground", c.UI.PaintBackground, false) },
			badType:   "[ui]\npaint_background = 1\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "UI.PaintBackground", c.UI.PaintBackground, def.UI.PaintBackground) },
		},
		{
			name:      "ui.sidebar_width",
			key:       "ui.sidebar_width",
			validTOML: "[ui]\nsidebar_width = 32\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "UI.SidebarWidth", c.UI.SidebarWidth, 32) },
			badType:   "[ui]\nsidebar_width = \"wide\"\n",
			badRange:  "[ui]\nsidebar_width = 10\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "UI.SidebarWidth", c.UI.SidebarWidth, def.UI.SidebarWidth) },
		},

		// [explorer]
		{
			name:      "explorer.show_hidden",
			key:       "explorer.show_hidden",
			validTOML: "[explorer]\nshow_hidden = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "ShowHidden", c.Explorer.ShowHidden, false) },
			badType:   "[explorer]\nshow_hidden = 1\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "ShowHidden", c.Explorer.ShowHidden, def.Explorer.ShowHidden) },
		},
		{
			name:      "explorer.dim_ignored",
			key:       "explorer.dim_ignored",
			validTOML: "[explorer]\ndim_ignored = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "DimIgnored", c.Explorer.DimIgnored, false) },
			badType:   "[explorer]\ndim_ignored = \"yes\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "DimIgnored", c.Explorer.DimIgnored, def.Explorer.DimIgnored) },
		},
		{
			name:      "explorer.hide_ignored",
			key:       "explorer.hide_ignored",
			validTOML: "[explorer]\nhide_ignored = true\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "HideIgnored", c.Explorer.HideIgnored, true) },
			badType:   "[explorer]\nhide_ignored = \"true\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "HideIgnored", c.Explorer.HideIgnored, def.Explorer.HideIgnored) },
		},
		{
			name:      "explorer.exclude",
			key:       "explorer.exclude",
			validTOML: "[explorer]\nexclude = [\"node_modules\", \"dist\"]\n",
			checkOK: func(t *testing.T, c Config) {
				if !slices.Equal(c.Explorer.Exclude, []string{"node_modules", "dist"}) {
					t.Errorf("Exclude = %v, want [node_modules dist]", c.Explorer.Exclude)
				}
			},
			badType: "[explorer]\nexclude = [1, 2]\n",
			checkDef: func(t *testing.T, c Config) {
				if !slices.Equal(c.Explorer.Exclude, def.Explorer.Exclude) {
					t.Errorf("Exclude = %v, want %v", c.Explorer.Exclude, def.Explorer.Exclude)
				}
			},
		},
		{
			name:      "explorer.compact_folders",
			key:       "explorer.compact_folders",
			validTOML: "[explorer]\ncompact_folders = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "CompactFolders", c.Explorer.CompactFolders, false) },
			badType:   "[explorer]\ncompact_folders = 0\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "CompactFolders", c.Explorer.CompactFolders, def.Explorer.CompactFolders) },
		},
		{
			name:      "explorer.auto_preview",
			key:       "explorer.auto_preview",
			validTOML: "[explorer]\nauto_preview = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "AutoPreview", c.Explorer.AutoPreview, false) },
			badType:   "[explorer]\nauto_preview = \"no\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "AutoPreview", c.Explorer.AutoPreview, def.Explorer.AutoPreview) },
		},
		{
			name:      "explorer.auto_reveal",
			key:       "explorer.auto_reveal",
			validTOML: "[explorer]\nauto_reveal = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "AutoReveal", c.Explorer.AutoReveal, false) },
			badType:   "[explorer]\nauto_reveal = 42\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "AutoReveal", c.Explorer.AutoReveal, def.Explorer.AutoReveal) },
		},
		{
			name:      "explorer.sort",
			key:       "explorer.sort",
			validTOML: "[explorer]\nsort = \"mixed\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Sort", c.Explorer.Sort, "mixed") },
			badType:   "[explorer]\nsort = false\n",
			badRange:  "[explorer]\nsort = \"size\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Sort", c.Explorer.Sort, def.Explorer.Sort) },
		},

		// [editor]
		{
			name:      "editor.syntax_theme",
			key:       "editor.syntax_theme",
			validTOML: "[editor]\nsyntax_theme = \"monokai\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "SyntaxTheme", c.Editor.SyntaxTheme, "monokai") },
			badType:   "[editor]\nsyntax_theme = 99\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "SyntaxTheme", c.Editor.SyntaxTheme, def.Editor.SyntaxTheme) },
		},
		{
			name:      "editor.tab_size",
			key:       "editor.tab_size",
			validTOML: "[editor]\ntab_size = 2\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "TabSize", c.Editor.TabSize, 2) },
			badType:   "[editor]\ntab_size = \"two\"\n",
			badRange:  "[editor]\ntab_size = -1\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "TabSize", c.Editor.TabSize, def.Editor.TabSize) },
		},
		{
			name:      "editor.wrap",
			key:       "editor.wrap",
			validTOML: "[editor]\nwrap = true\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Wrap", c.Editor.Wrap, true) },
			badType:   "[editor]\nwrap = \"yes\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Wrap", c.Editor.Wrap, def.Editor.Wrap) },
		},
		{
			name:      "editor.line_numbers",
			key:       "editor.line_numbers",
			validTOML: "[editor]\nline_numbers = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "LineNumbers", c.Editor.LineNumbers, false) },
			badType:   "[editor]\nline_numbers = 0\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "LineNumbers", c.Editor.LineNumbers, def.Editor.LineNumbers) },
		},
		{
			name:      "editor.indent_guides",
			key:       "editor.indent_guides",
			validTOML: "[editor]\nindent_guides = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "IndentGuides", c.Editor.IndentGuides, false) },
			badType:   "[editor]\nindent_guides = \"off\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "IndentGuides", c.Editor.IndentGuides, def.Editor.IndentGuides) },
		},
		{
			name:      "editor.highlight_max_size_mb",
			key:       "editor.highlight_max_size_mb",
			validTOML: "[editor]\nhighlight_max_size_mb = 5\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "HighlightMaxSizeMB", c.Editor.HighlightMaxSizeMB, 5) },
			badType:   "[editor]\nhighlight_max_size_mb = 2.5\n",
			badRange:  "[editor]\nhighlight_max_size_mb = 0\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "HighlightMaxSizeMB", c.Editor.HighlightMaxSizeMB, def.Editor.HighlightMaxSizeMB) },
		},
		{
			name:      "editor.max_file_size_mb",
			key:       "editor.max_file_size_mb",
			validTOML: "[editor]\nmax_file_size_mb = 20\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "MaxFileSizeMB", c.Editor.MaxFileSizeMB, 20) },
			badType:   "[editor]\nmax_file_size_mb = \"10mb\"\n",
			badRange:  "[editor]\nmax_file_size_mb = -5\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "MaxFileSizeMB", c.Editor.MaxFileSizeMB, def.Editor.MaxFileSizeMB) },
		},
		{
			name:      "editor.max_tabs",
			key:       "editor.max_tabs",
			validTOML: "[editor]\nmax_tabs = 20\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "MaxTabs", c.Editor.MaxTabs, 20) },
			badType:   "[editor]\nmax_tabs = true\n",
			badRange:  "[editor]\nmax_tabs = 0\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "MaxTabs", c.Editor.MaxTabs, def.Editor.MaxTabs) },
		},

		// [diff]
		{
			name:      "diff.layout",
			key:       "diff.layout",
			validTOML: "[diff]\nlayout = \"split\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Diff.Layout", c.Diff.Layout, "split") },
			badType:   "[diff]\nlayout = 1\n",
			badRange:  "[diff]\nlayout = \"side\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Diff.Layout", c.Diff.Layout, def.Diff.Layout) },
		},
		{
			name:      "diff.split_min_width",
			key:       "diff.split_min_width",
			validTOML: "[diff]\nsplit_min_width = 120\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Diff.SplitMinWidth", c.Diff.SplitMinWidth, 120) },
			badType:   "[diff]\nsplit_min_width = \"120\"\n",
			badRange:  "[diff]\nsplit_min_width = 0\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Diff.SplitMinWidth", c.Diff.SplitMinWidth, def.Diff.SplitMinWidth) },
		},
		{
			name:      "diff.context_lines",
			key:       "diff.context_lines",
			validTOML: "[diff]\ncontext_lines = 5\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Diff.ContextLines", c.Diff.ContextLines, 5) },
			badType:   "[diff]\ncontext_lines = \"3\"\n",
			badRange:  "[diff]\ncontext_lines = -1\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Diff.ContextLines", c.Diff.ContextLines, def.Diff.ContextLines) },
		},
		{
			name:      "diff.ignore_whitespace",
			key:       "diff.ignore_whitespace",
			validTOML: "[diff]\nignore_whitespace = true\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Diff.IgnoreWhitespace", c.Diff.IgnoreWhitespace, true) },
			badType:   "[diff]\nignore_whitespace = 1\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Diff.IgnoreWhitespace", c.Diff.IgnoreWhitespace, def.Diff.IgnoreWhitespace) },
		},
		{
			name:      "diff.full_file",
			key:       "diff.full_file",
			validTOML: "[diff]\nfull_file = true\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Diff.FullFile", c.Diff.FullFile, true) },
			badType:   "[diff]\nfull_file = \"true\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Diff.FullFile", c.Diff.FullFile, def.Diff.FullFile) },
		},

		// [scm]
		{
			name:      "scm.view_mode",
			key:       "scm.view_mode",
			validTOML: "[scm]\nview_mode = \"tree\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "SCM.ViewMode", c.SCM.ViewMode, "tree") },
			badType:   "[scm]\nview_mode = 2\n",
			badRange:  "[scm]\nview_mode = \"flat\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "SCM.ViewMode", c.SCM.ViewMode, def.SCM.ViewMode) },
		},
		{
			name:      "scm.auto_preview",
			key:       "scm.auto_preview",
			validTOML: "[scm]\nauto_preview = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "SCM.AutoPreview", c.SCM.AutoPreview, false) },
			badType:   "[scm]\nauto_preview = \"off\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "SCM.AutoPreview", c.SCM.AutoPreview, def.SCM.AutoPreview) },
		},
		{
			name:      "scm.untracked",
			key:       "scm.untracked",
			validTOML: "[scm]\nuntracked = \"normal\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "SCM.Untracked", c.SCM.Untracked, "normal") },
			badType:   "[scm]\nuntracked = true\n",
			badRange:  "[scm]\nuntracked = \"some\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "SCM.Untracked", c.SCM.Untracked, def.SCM.Untracked) },
		},
		{
			name:      "scm.untracked_limit",
			key:       "scm.untracked_limit",
			validTOML: "[scm]\nuntracked_limit = 1000\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "SCM.UntrackedLimit", c.SCM.UntrackedLimit, 1000) },
			badType:   "[scm]\nuntracked_limit = \"1000\"\n",
			badRange:  "[scm]\nuntracked_limit = 0\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "SCM.UntrackedLimit", c.SCM.UntrackedLimit, def.SCM.UntrackedLimit) },
		},
		{
			name:      "scm.backup_on_discard",
			key:       "scm.backup_on_discard",
			validTOML: "[scm]\nbackup_on_discard = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "SCM.BackupOnDiscard", c.SCM.BackupOnDiscard, false) },
			badType:   "[scm]\nbackup_on_discard = 0\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "SCM.BackupOnDiscard", c.SCM.BackupOnDiscard, def.SCM.BackupOnDiscard) },
		},

		// [open]
		{
			name:      "open.default",
			key:       "open.default",
			validTOML: "[open]\ndefault = \"terminal\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Open.Default", c.Open.Default, "terminal") },
			badType:   "[open]\ndefault = 1\n",
			badRange:  "[open]\ndefault = \"browser\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Open.Default", c.Open.Default, def.Open.Default) },
		},
		{
			name:      "open.gui",
			key:       "open.gui",
			validTOML: "[open]\ngui = \"zed {path}:{line}\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Open.GUI", c.Open.GUI, "zed {path}:{line}") },
			badType:   "[open]\ngui = 42\n",
			badRange:  "[open]\ngui = \"   \"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Open.GUI", c.Open.GUI, def.Open.GUI) },
		},
		{
			name:      "open.terminal",
			key:       "open.terminal",
			validTOML: "[open]\nterminal = \"nvim +{line} {path}\"\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Open.Terminal", c.Open.Terminal, "nvim +{line} {path}") },
			badType:   "[open]\nterminal = false\n",
			badRange:  "[open]\nterminal = \"\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Open.Terminal", c.Open.Terminal, def.Open.Terminal) },
		},

		// [watch]
		{
			name:      "watch.enabled",
			key:       "watch.enabled",
			validTOML: "[watch]\nenabled = false\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Watch.Enabled", c.Watch.Enabled, false) },
			badType:   "[watch]\nenabled = \"no\"\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Watch.Enabled", c.Watch.Enabled, def.Watch.Enabled) },
		},
		{
			name:      "watch.debounce_ms",
			key:       "watch.debounce_ms",
			validTOML: "[watch]\ndebounce_ms = 500\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Watch.DebounceMS", c.Watch.DebounceMS, 500) },
			badType:   "[watch]\ndebounce_ms = \"fast\"\n",
			badRange:  "[watch]\ndebounce_ms = -10\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Watch.DebounceMS", c.Watch.DebounceMS, def.Watch.DebounceMS) },
		},
		{
			name:      "watch.poll_interval_sec",
			key:       "watch.poll_interval_sec",
			validTOML: "[watch]\npoll_interval_sec = 5\n",
			checkOK:   func(t *testing.T, c Config) { assertEq(t, "Watch.PollIntervalSec", c.Watch.PollIntervalSec, 5) },
			badType:   "[watch]\npoll_interval_sec = 1.5\n",
			badRange:  "[watch]\npoll_interval_sec = -1\n",
			checkDef:  func(t *testing.T, c Config) { assertEq(t, "Watch.PollIntervalSec", c.Watch.PollIntervalSec, def.Watch.PollIntervalSec) },
		},

		// [keymap]
		{
			name:      "keymap",
			key:       "keymap.explorer.collapse_all",
			validTOML: "[keymap]\n\"explorer.collapse_all\" = [\"z\", \"C\"]\n",
			checkOK: func(t *testing.T, c Config) {
				if !slices.Equal(c.Keymap["explorer.collapse_all"], []string{"z", "C"}) {
					t.Errorf("Keymap = %v, want [z C]", c.Keymap["explorer.collapse_all"])
				}
			},
			badType: "[keymap]\n\"explorer.collapse_all\" = \"z\"\n",
			checkDef: func(t *testing.T, c Config) {
				if len(c.Keymap) != 0 {
					t.Errorf("Keymap = %v, want empty", c.Keymap)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/valid", func(t *testing.T) {
			cfg, warns := Parse([]byte(tc.validTOML))
			if len(warns) != 0 {
				t.Fatalf("unexpected warnings: %v", warns)
			}
			tc.checkOK(t, cfg)
		})

		t.Run(tc.name+"/bad_type", func(t *testing.T) {
			cfg, warns := Parse([]byte(tc.badType))
			if len(warns) != 1 || warns[0].Key != tc.key {
				t.Fatalf("warnings = %v, want 1 warning with key %q", warns, tc.key)
			}
			tc.checkDef(t, cfg)
		})

		if tc.badRange != "" {
			t.Run(tc.name+"/bad_range", func(t *testing.T) {
				cfg, warns := Parse([]byte(tc.badRange))
				if len(warns) != 1 || warns[0].Key != tc.key {
					t.Fatalf("warnings = %v, want 1 warning with key %q", warns, tc.key)
				}
				tc.checkDef(t, cfg)
			})
		}
	}
}

func TestParsePartialInvalidUnknownAndSyntaxError(t *testing.T) {
	t.Run("partial invalid keeps valid fields and reverts invalid only", func(t *testing.T) {
		tomlSrc := `
[editor]
tab_size = -1

[ui]
mouse = false
unknown_opt = 1
`
		cfg, warns := Parse([]byte(tomlSrc))
		if cfg.Editor.TabSize != 4 {
			t.Errorf("TabSize = %d, want default 4", cfg.Editor.TabSize)
		}
		if cfg.UI.Mouse {
			t.Errorf("Mouse = true, want false")
		}
		if len(warns) != 2 {
			t.Fatalf("warnings = %v, want 2 warnings", warns)
		}
		joined := warns[0].String() + " | " + warns[1].String()
		if !strings.Contains(joined, "editor.tab_size") {
			t.Errorf("warnings %q missing editor.tab_size", joined)
		}
		if !strings.Contains(joined, "ui.unknown_opt") {
			t.Errorf("warnings %q missing ui.unknown_opt", joined)
		}
	})

	t.Run("unknown top-level section warns", func(t *testing.T) {
		cfg, warns := Parse([]byte("[mystery]\nfoo = 1\n"))
		if len(warns) != 1 || warns[0].Key != "mystery" {
			t.Fatalf("warnings = %v, want key mystery", warns)
		}
		if cfg.Editor.TabSize != 4 {
			t.Errorf("TabSize = %d, want 4", cfg.Editor.TabSize)
		}
	})

	t.Run("syntax error falls back to all defaults with line number", func(t *testing.T) {
		tomlSrc := "[ui]\nmouse = false\nbroken = [1, 2\n"
		cfg, warns := Parse([]byte(tomlSrc))
		if !cfg.UI.Mouse {
			t.Errorf("Mouse = false, want default true on syntax error")
		}
		if len(warns) != 1 {
			t.Fatalf("warnings = %v, want 1 warning", warns)
		}
		if warns[0].Line != 3 {
			t.Errorf("Line = %d, want 3 (warning=%q)", warns[0].Line, warns[0].String())
		}
		if !strings.Contains(warns[0].String(), "line 3") {
			t.Errorf("warning string = %q, want line 3", warns[0].String())
		}
	})
}

func assertEq[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}
