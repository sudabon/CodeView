package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// ErrConfigNotFound is returned by LoadFile when an explicitly requested (-c)
// configuration file does not exist.
var ErrConfigNotFound = errors.New("config file not found")

// Warning describes a non-fatal configuration issue (invalid type, out-of-range
// value, unknown key, or TOML syntax error).
type Warning struct {
	Key     string
	Line    int
	Col     int
	Message string
}

// String formats the warning for display in toasts and logs.
func (w Warning) String() string {
	if w.Line > 0 {
		if w.Col > 0 {
			return fmt.Sprintf("config (line %d, col %d): %s", w.Line, w.Col, w.Message)
		}
		return fmt.Sprintf("config (line %d): %s", w.Line, w.Message)
	}
	if w.Key != "" {
		return fmt.Sprintf("%s: %s", w.Key, w.Message)
	}
	return w.Message
}

// ResolvePath resolves the configuration file path according to SPEC §17:
//  1. Explicit path from -c/--config (returns isExplicit=true)
//  2. $XDG_CONFIG_HOME/codeview/config.toml
//  3. <homeDir>/.config/codeview/config.toml
func ResolvePath(explicit, xdgConfigHome, homeDir string) (path string, isExplicit bool) {
	if explicit != "" {
		return explicit, true
	}
	if xdgConfigHome != "" {
		return filepath.Join(xdgConfigHome, "codeview", "config.toml"), false
	}
	if homeDir != "" {
		return filepath.Join(homeDir, ".config", "codeview", "config.toml"), false
	}
	return "", false
}

// LoadFile reads and parses the TOML configuration file at path.
// When explicit is true (from -c/--config) and the file does not exist or cannot
// be read, an error is returned (wrapping ErrConfigNotFound if missing).
// When explicit is false and the default file does not exist, Default() is
// returned silently with no warnings or errors.
func LoadFile(path string, explicit bool) (Config, []Warning, error) {
	if explicit && path == "" {
		return Default(), nil, fmt.Errorf("%w: empty path", ErrConfigNotFound)
	}
	if path == "" {
		return Default(), nil, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if explicit {
			if errors.Is(err, os.ErrNotExist) {
				return Default(), nil, fmt.Errorf("%w: %s", ErrConfigNotFound, path)
			}
			return Default(), nil, fmt.Errorf("cannot read config file %s: %w", path, err)
		}
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil, nil
		}
		return Default(), []Warning{{
			Key:     "config",
			Message: fmt.Sprintf("cannot read %s: %v", path, err),
		}}, nil
	}

	cfg, warnings := Parse(data)
	return cfg, warnings, nil
}

// Parse decodes raw TOML bytes into a generic tree, validates each known field's
// type and range, and applies valid values onto Default(). Invalid items remain at
// their defaults and produce warnings; unknown items produce warnings and are ignored;
// syntax errors fall back to all defaults with a warning including the line number.
func Parse(data []byte) (Config, []Warning) {
	cfg := Default()
	if len(strings.TrimSpace(string(data))) == 0 {
		return cfg, nil
	}

	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		var line, col int
		var decErr *toml.DecodeError
		if errors.As(err, &decErr) {
			line, col = decErr.Position()
		}
		return cfg, []Warning{{
			Key:     "config",
			Line:    line,
			Col:     col,
			Message: fmt.Sprintf("TOML syntax error: %v", err),
		}}
	}

	var warnings []Warning
	addWarn := func(key, msg string) {
		warnings = append(warnings, Warning{Key: key, Message: msg})
	}

	for _, section := range slices.Sorted(maps.Keys(raw)) {
		val := raw[section]
		tbl, ok := val.(map[string]any)
		switch section {
		case "ui":
			if !ok {
				addWarn("ui", "expected table")
				continue
			}
			parseUI(tbl, &cfg.UI, addWarn)
		case "explorer":
			if !ok {
				addWarn("explorer", "expected table")
				continue
			}
			parseExplorer(tbl, &cfg.Explorer, addWarn)
		case "editor":
			if !ok {
				addWarn("editor", "expected table")
				continue
			}
			parseEditor(tbl, &cfg.Editor, addWarn)
		case "diff":
			if !ok {
				addWarn("diff", "expected table")
				continue
			}
			parseDiff(tbl, &cfg.Diff, addWarn)
		case "scm":
			if !ok {
				addWarn("scm", "expected table")
				continue
			}
			parseSCM(tbl, &cfg.SCM, addWarn)
		case "open":
			if !ok {
				addWarn("open", "expected table")
				continue
			}
			parseOpen(tbl, &cfg.Open, addWarn)
		case "watch":
			if !ok {
				addWarn("watch", "expected table")
				continue
			}
			parseWatch(tbl, &cfg.Watch, addWarn)
		case "keymap":
			if !ok {
				addWarn("keymap", "expected table")
				continue
			}
			parseKeymap(tbl, cfg.Keymap, addWarn)
		default:
			addWarn(section, "unknown setting")
		}
	}

	return cfg, warnings
}

type warnFunc func(key, msg string)

func asBool(v any) (bool, bool) {
	b, ok := v.(bool)
	return b, ok
}

func asString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int64:
		return int(n), true
	case int:
		return n, true
	default:
		return 0, false
	}
}

func asStringSlice(v any) ([]string, bool) {
	arr, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(arr))
	for _, elem := range arr {
		s, ok := elem.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func applyEnum(fullKey string, v any, allowed []string, dst *string, warn warnFunc) {
	s, ok := asString(v)
	if !ok {
		warn(fullKey, "expected string")
		return
	}
	if !slices.Contains(allowed, s) {
		warn(fullKey, fmt.Sprintf("invalid value %q (must be one of %s)", s, strings.Join(allowed, ", ")))
		return
	}
	*dst = s
}

func applyBool(fullKey string, v any, dst *bool, warn warnFunc) {
	b, ok := asBool(v)
	if !ok {
		warn(fullKey, "expected boolean")
		return
	}
	*dst = b
}

func applyIntRange(fullKey string, v any, minVal int, hasMax bool, maxVal int, dst *int, warn warnFunc) {
	n, ok := asInt(v)
	if !ok {
		warn(fullKey, "expected integer")
		return
	}
	if n < minVal || (hasMax && n > maxVal) {
		if hasMax {
			warn(fullKey, fmt.Sprintf("out of range: %d (must be %d..%d)", n, minVal, maxVal))
		} else {
			warn(fullKey, fmt.Sprintf("out of range: %d (must be >= %d)", n, minVal))
		}
		return
	}
	*dst = n
}

func parseUI(tbl map[string]any, ui *UIConfig, warn warnFunc) {
	for _, k := range slices.Sorted(maps.Keys(tbl)) {
		v := tbl[k]
		fk := "ui." + k
		switch k {
		case "lang":
			applyEnum(fk, v, []string{"ja", "en"}, &ui.Lang, warn)
		case "theme":
			applyEnum(fk, v, []string{"auto", "dark", "light"}, &ui.Theme, warn)
		case "icons":
			applyEnum(fk, v, []string{"nerd", "unicode", "ascii"}, &ui.Icons, warn)
		case "activity_bar":
			applyBool(fk, v, &ui.ActivityBar, warn)
		case "breadcrumbs":
			applyBool(fk, v, &ui.Breadcrumbs, warn)
		case "mouse":
			applyBool(fk, v, &ui.Mouse, warn)
		case "paint_background":
			applyBool(fk, v, &ui.PaintBackground, warn)
		case "sidebar_width":
			n, ok := asInt(v)
			if !ok {
				warn(fk, "expected integer")
				continue
			}
			if n != 0 && (n < 24 || n > 48) {
				warn(fk, fmt.Sprintf("out of range: %d (must be 0 or 24..48)", n))
				continue
			}
			ui.SidebarWidth = n
		default:
			warn(fk, "unknown setting")
		}
	}
}

func parseExplorer(tbl map[string]any, exp *ExplorerConfig, warn warnFunc) {
	for _, k := range slices.Sorted(maps.Keys(tbl)) {
		v := tbl[k]
		fk := "explorer." + k
		switch k {
		case "show_hidden":
			applyBool(fk, v, &exp.ShowHidden, warn)
		case "dim_ignored":
			applyBool(fk, v, &exp.DimIgnored, warn)
		case "hide_ignored":
			applyBool(fk, v, &exp.HideIgnored, warn)
		case "exclude":
			list, ok := asStringSlice(v)
			if !ok {
				warn(fk, "expected array of strings")
				continue
			}
			exp.Exclude = list
		case "compact_folders":
			applyBool(fk, v, &exp.CompactFolders, warn)
		case "auto_preview":
			applyBool(fk, v, &exp.AutoPreview, warn)
		case "auto_reveal":
			applyBool(fk, v, &exp.AutoReveal, warn)
		case "sort":
			applyEnum(fk, v, []string{"default", "mixed", "files_first"}, &exp.Sort, warn)
		default:
			warn(fk, "unknown setting")
		}
	}
}

func parseEditor(tbl map[string]any, ed *EditorConfig, warn warnFunc) {
	for _, k := range slices.Sorted(maps.Keys(tbl)) {
		v := tbl[k]
		fk := "editor." + k
		switch k {
		case "syntax_theme":
			s, ok := asString(v)
			if !ok {
				warn(fk, "expected string")
				continue
			}
			ed.SyntaxTheme = s
		case "tab_size":
			applyIntRange(fk, v, 1, true, 16, &ed.TabSize, warn)
		case "wrap":
			applyBool(fk, v, &ed.Wrap, warn)
		case "line_numbers":
			applyBool(fk, v, &ed.LineNumbers, warn)
		case "indent_guides":
			applyBool(fk, v, &ed.IndentGuides, warn)
		case "highlight_max_size_mb":
			applyIntRange(fk, v, 1, false, 0, &ed.HighlightMaxSizeMB, warn)
		case "max_file_size_mb":
			applyIntRange(fk, v, 1, false, 0, &ed.MaxFileSizeMB, warn)
		case "max_tabs":
			applyIntRange(fk, v, 1, false, 0, &ed.MaxTabs, warn)
		default:
			warn(fk, "unknown setting")
		}
	}
}

func parseDiff(tbl map[string]any, d *DiffConfig, warn warnFunc) {
	for _, k := range slices.Sorted(maps.Keys(tbl)) {
		v := tbl[k]
		fk := "diff." + k
		switch k {
		case "layout":
			applyEnum(fk, v, []string{"auto", "unified", "split"}, &d.Layout, warn)
		case "split_min_width":
			applyIntRange(fk, v, 1, false, 0, &d.SplitMinWidth, warn)
		case "context_lines":
			applyIntRange(fk, v, 0, false, 0, &d.ContextLines, warn)
		case "ignore_whitespace":
			applyBool(fk, v, &d.IgnoreWhitespace, warn)
		case "full_file":
			applyBool(fk, v, &d.FullFile, warn)
		default:
			warn(fk, "unknown setting")
		}
	}
}

func parseSCM(tbl map[string]any, s *SCMConfig, warn warnFunc) {
	for _, k := range slices.Sorted(maps.Keys(tbl)) {
		v := tbl[k]
		fk := "scm." + k
		switch k {
		case "view_mode":
			applyEnum(fk, v, []string{"list", "tree"}, &s.ViewMode, warn)
		case "auto_preview":
			applyBool(fk, v, &s.AutoPreview, warn)
		case "untracked":
			applyEnum(fk, v, []string{"all", "normal", "no"}, &s.Untracked, warn)
		case "untracked_limit":
			applyIntRange(fk, v, 1, false, 0, &s.UntrackedLimit, warn)
		case "backup_on_discard":
			applyBool(fk, v, &s.BackupOnDiscard, warn)
		default:
			warn(fk, "unknown setting")
		}
	}
}

func parseOpen(tbl map[string]any, o *OpenConfig, warn warnFunc) {
	for _, k := range slices.Sorted(maps.Keys(tbl)) {
		v := tbl[k]
		fk := "open." + k
		switch k {
		case "default":
			applyEnum(fk, v, []string{"gui", "terminal"}, &o.Default, warn)
		case "gui":
			s, ok := asString(v)
			if !ok {
				warn(fk, "expected string")
				continue
			}
			if strings.TrimSpace(s) == "" {
				warn(fk, "must not be empty")
				continue
			}
			o.GUI = s
		case "terminal":
			s, ok := asString(v)
			if !ok {
				warn(fk, "expected string")
				continue
			}
			if strings.TrimSpace(s) == "" {
				warn(fk, "must not be empty")
				continue
			}
			o.Terminal = s
		default:
			warn(fk, "unknown setting")
		}
	}
}

func parseWatch(tbl map[string]any, w *WatchConfig, warn warnFunc) {
	for _, k := range slices.Sorted(maps.Keys(tbl)) {
		v := tbl[k]
		fk := "watch." + k
		switch k {
		case "enabled":
			applyBool(fk, v, &w.Enabled, warn)
		case "debounce_ms":
			applyIntRange(fk, v, 0, false, 0, &w.DebounceMS, warn)
		case "poll_interval_sec":
			applyIntRange(fk, v, 0, false, 0, &w.PollIntervalSec, warn)
		default:
			warn(fk, "unknown setting")
		}
	}
}

func parseKeymap(tbl map[string]any, dst map[string][]string, warn warnFunc) {
	for _, k := range slices.Sorted(maps.Keys(tbl)) {
		v := tbl[k]
		// Support both quoted `"explorer.collapse_all" = ["z"]` and unquoted
		// dotted keys `explorer.collapse_all = ["z"]` (decoded as nested table).
		if sub, ok := v.(map[string]any); ok {
			for _, sk := range slices.Sorted(maps.Keys(sub)) {
				id := k + "." + sk
				list, ok := asStringSlice(sub[sk])
				if !ok {
					warn("keymap."+id, "expected array of strings")
					continue
				}
				dst[id] = list
			}
			continue
		}
		list, ok := asStringSlice(v)
		if !ok {
			warn("keymap."+k, "expected array of strings")
			continue
		}
		dst[k] = list
	}
}
