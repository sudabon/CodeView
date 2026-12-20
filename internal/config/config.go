package config

// Config holds all configuration options from SPEC §17, plus runtime CLI overrides.
type Config struct {
	UI       UIConfig            `toml:"ui"`
	Explorer ExplorerConfig      `toml:"explorer"`
	Editor   EditorConfig        `toml:"editor"`
	Diff     DiffConfig          `toml:"diff"`
	SCM      SCMConfig           `toml:"scm"`
	Open     OpenConfig          `toml:"open"`
	Watch    WatchConfig         `toml:"watch"`
	Keymap   map[string][]string `toml:"keymap"`

	// Runtime overrides from CLI flags (not persisted in TOML).
	NoGit bool `toml:"-"`
	Debug bool `toml:"-"`
}

// UIConfig configures general UI appearance and input.
type UIConfig struct {
	Lang            string `toml:"lang"`             // ja | en
	Theme           string `toml:"theme"`            // auto | dark | light
	Icons           string `toml:"icons"`            // nerd | unicode | ascii
	ActivityBar     bool   `toml:"activity_bar"`
	Breadcrumbs     bool   `toml:"breadcrumbs"`
	Mouse           bool   `toml:"mouse"`
	PaintBackground bool   `toml:"paint_background"`
	SidebarWidth    int    `toml:"sidebar_width"` // 0 = auto (25%, clamped 24..48)
}

// ExplorerConfig configures the file explorer sidebar.
type ExplorerConfig struct {
	ShowHidden     bool     `toml:"show_hidden"`
	DimIgnored     bool     `toml:"dim_ignored"`
	HideIgnored    bool     `toml:"hide_ignored"`
	Exclude        []string `toml:"exclude"`
	CompactFolders bool     `toml:"compact_folders"`
	AutoPreview    bool     `toml:"auto_preview"`
	AutoReveal     bool     `toml:"auto_reveal"`
	Sort           string   `toml:"sort"` // default | mixed | files_first
}

// EditorConfig configures the file viewer and editor area.
type EditorConfig struct {
	SyntaxTheme        string `toml:"syntax_theme"`
	TabSize            int    `toml:"tab_size"`
	Wrap               bool   `toml:"wrap"`
	LineNumbers        bool   `toml:"line_numbers"`
	IndentGuides       bool   `toml:"indent_guides"`
	HighlightMaxSizeMB int    `toml:"highlight_max_size_mb"`
	MaxFileSizeMB      int    `toml:"max_file_size_mb"`
	MaxTabs            int    `toml:"max_tabs"`
}

// DiffConfig configures the diff viewer.
type DiffConfig struct {
	Layout           string `toml:"layout"` // auto | unified | split
	SplitMinWidth    int    `toml:"split_min_width"`
	ContextLines     int    `toml:"context_lines"`
	IgnoreWhitespace bool   `toml:"ignore_whitespace"`
	FullFile         bool   `toml:"full_file"`
}

// SCMConfig configures the source control sidebar.
type SCMConfig struct {
	ViewMode        string `toml:"view_mode"` // list | tree
	AutoPreview     bool   `toml:"auto_preview"`
	Untracked       string `toml:"untracked"` // all | normal | no
	UntrackedLimit  int    `toml:"untracked_limit"`
	BackupOnDiscard bool   `toml:"backup_on_discard"`
}

// OpenConfig configures external editor integration.
type OpenConfig struct {
	Default  string `toml:"default"` // gui | terminal
	GUI      string `toml:"gui"`
	Terminal string `toml:"terminal"`
}

// WatchConfig configures filesystem watching.
type WatchConfig struct {
	Enabled         bool `toml:"enabled"`
	DebounceMS      int  `toml:"debounce_ms"`
	PollIntervalSec int  `toml:"poll_interval_sec"`
}

// Default returns a Config populated with all built-in defaults from SPEC §17.
func Default() Config {
	return Config{
		UI: UIConfig{
			Lang:            "ja",
			Theme:           "auto",
			Icons:           "nerd",
			ActivityBar:     true,
			Breadcrumbs:     true,
			Mouse:           true,
			PaintBackground: true,
			SidebarWidth:    0,
		},
		Explorer: ExplorerConfig{
			ShowHidden:     true,
			DimIgnored:     true,
			HideIgnored:    false,
			Exclude:        []string{".git", ".DS_Store"},
			CompactFolders: true,
			AutoPreview:    true,
			AutoReveal:     true,
			Sort:           "default",
		},
		Editor: EditorConfig{
			SyntaxTheme:        "",
			TabSize:            4,
			Wrap:               false,
			LineNumbers:        true,
			IndentGuides:       true,
			HighlightMaxSizeMB: 2,
			MaxFileSizeMB:      10,
			MaxTabs:            12,
		},
		Diff: DiffConfig{
			Layout:           "auto",
			SplitMinWidth:    140,
			ContextLines:     3,
			IgnoreWhitespace: false,
			FullFile:         false,
		},
		SCM: SCMConfig{
			ViewMode:        "list",
			AutoPreview:     true,
			Untracked:       "all",
			UntrackedLimit:  5000,
			BackupOnDiscard: true,
		},
		Open: OpenConfig{
			Default:  "gui",
			GUI:      "code -g {path}:{line}",
			Terminal: "${EDITOR} +{line} {path}",
		},
		Watch: WatchConfig{
			Enabled:         true,
			DebounceMS:      300,
			PollIntervalSec: 0,
		},
		Keymap: map[string][]string{},
	}
}
