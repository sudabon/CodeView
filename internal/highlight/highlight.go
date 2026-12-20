package highlight

import (
	"image/color"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

const (
	// DefaultDarkStyle is the default chroma style for dark themes.
	DefaultDarkStyle = "github-dark"
	// DefaultLightStyle is the default chroma style for light themes.
	DefaultLightStyle = "github"
	// PlainTextLanguage is returned when no lexer can be determined.
	PlainTextLanguage = "Plain Text"
	// DefaultMaxSizeMB is the default file size threshold above which highlighting is skipped.
	DefaultMaxSizeMB = 2
)

// Segment is a styled text run within a single logical line.
// Only foreground color and text attributes are stored so the viewer can
// layer background colors (cursor line, search matches, diff lines) independently.
type Segment struct {
	Text   string
	Fg     color.Color
	Bold   bool
	Italic bool
}

// Key uniquely identifies a document version for highlight caching and async matching.
type Key struct {
	Path        string
	Size        int64
	ModTimeNano int64
	Style       string
}

// NewKey constructs a cache/matching key from file metadata and resolved style name.
func NewKey(path string, size int64, modTime time.Time, style string) Key {
	return Key{
		Path:        path,
		Size:        size,
		ModTimeNano: modTime.UnixNano(),
		Style:       style,
	}
}

// Result holds the highlighted per-line segments and detected language name.
type Result struct {
	Language string
	Lines    [][]Segment
}

// DoneMsg is delivered when an asynchronous highlight command completes.
type DoneMsg struct {
	Key            Key
	Language       string
	Lines          [][]Segment
	StyleFallback  bool
	RequestedStyle string
}

// DefaultStyleName returns the default chroma style name for the given theme polarity.
func DefaultStyleName(isLight bool) string {
	if isLight {
		return DefaultLightStyle
	}
	return DefaultDarkStyle
}

// ResolveStyle resolves a configured chroma style name.
// If requested is empty, it returns the theme default (github-dark or github) with fallback=false.
// If requested does not exist in chroma's registry, it returns the theme default with fallback=true.
func ResolveStyle(requested string, isLight bool) (style *chroma.Style, resolvedName string, fallback bool) {
	defName := DefaultStyleName(isLight)
	name := strings.TrimSpace(requested)
	if name == "" {
		return styleOrFallback(defName), defName, false
	}
	if s, ok := styles.Registry[name]; ok && s != nil {
		return s, name, false
	}
	return styleOrFallback(defName), defName, true
}

func styleOrFallback(name string) *chroma.Style {
	if s, ok := styles.Registry[name]; ok && s != nil {
		return s
	}
	return styles.Fallback
}

// ExceedsMaxSize reports whether a file of sizeBytes exceeds maxSizeMB.
func ExceedsMaxSize(sizeBytes int64, maxSizeMB int) bool {
	if maxSizeMB <= 0 {
		maxSizeMB = DefaultMaxSizeMB
	}
	return sizeBytes > int64(maxSizeMB)*1024*1024
}

// MatchLexer selects a chroma lexer by filename first, falling back to content analysis
// (including shebang inspection). Returns nil if no lexer matches.
func MatchLexer(filename, content string) chroma.Lexer {
	var l chroma.Lexer
	if filename != "" {
		l = lexers.Match(filepath.Base(filename))
		if l == nil {
			l = lexers.Match(filename)
		}
	}
	if l == nil && content != "" {
		l = matchShebang(content)
	}
	if l == nil && content != "" {
		sample := content
		if len(sample) > 8192 {
			sample = sample[:8192]
		}
		l = lexers.Analyse(sample)
	}
	if l == nil {
		return nil
	}
	if cfg := l.Config(); cfg != nil && cfg.Name == "Go" {
		return newGoFastLexer(l)
	}
	return chroma.Coalesce(l)
}

func matchShebang(content string) chroma.Lexer {
	if !strings.HasPrefix(content, "#!") {
		return nil
	}
	firstLine := content[2:]
	if nl := strings.IndexByte(firstLine, '\n'); nl >= 0 {
		firstLine = firstLine[:nl]
	}
	firstLine = strings.TrimSpace(strings.TrimSuffix(firstLine, "\r"))
	if firstLine == "" {
		return nil
	}
	fields := strings.Fields(firstLine)
	if len(fields) == 0 {
		return nil
	}
	interp := filepath.Base(fields[0])
	if interp == "env" {
		// Skip env flags like -S.
		interp = ""
		for _, f := range fields[1:] {
			if strings.HasPrefix(f, "-") || strings.Contains(f, "=") {
				continue
			}
			interp = filepath.Base(f)
			break
		}
	}
	if interp == "" {
		return nil
	}
	// Strip version suffix for common interpreters (e.g. python3.12 -> python3 -> python).
	candidates := []string{interp}
	if trimmed := strings.TrimRight(interp, "0123456789."); trimmed != "" && trimmed != interp {
		candidates = append(candidates, trimmed)
	}
	aliasMap := map[string]string{
		"sh":      "bash",
		"ash":     "bash",
		"dash":    "bash",
		"ksh":     "bash",
		"zsh":     "bash",
		"node":    "javascript",
		"nodejs":  "javascript",
		"deno":    "typescript",
		"bun":     "typescript",
		"python":  "python",
		"python3": "python",
		"ruby":    "ruby",
		"perl":    "perl",
		"php":     "php",
		"lua":     "lua",
		"awk":     "awk",
		"pwsh":    "powershell",
	}
	for _, cand := range candidates {
		lower := strings.ToLower(cand)
		if mapped, ok := aliasMap[lower]; ok {
			if l := lexers.Get(mapped); l != nil {
				return l
			}
		}
		if l := lexers.Get(lower); l != nil {
			return l
		}
	}
	return nil
}

// LanguageName returns the human-readable language name for lexer, or PlainTextLanguage if nil.
func LanguageName(l chroma.Lexer) string {
	if l == nil {
		return PlainTextLanguage
	}
	cfg := l.Config()
	if cfg == nil || cfg.Name == "" {
		return PlainTextLanguage
	}
	return cfg.Name
}

// DetectLanguage returns the detected language name for filename and content,
// or PlainTextLanguage when unrecognized.
func DetectLanguage(filename, content string) string {
	return LanguageName(MatchLexer(filename, content))
}

// Highlight tokenizes content using the resolved lexer and style, returning
// per-line foreground-only segments and the detected language name.
// If no lexer matches, Result.Lines is nil and Result.Language is PlainTextLanguage.
func Highlight(filename, content, styleName string, isLight bool) (Result, bool) {
	style, _, fallback := ResolveStyle(styleName, isLight)
	l := MatchLexer(filename, content)
	if l == nil {
		return Result{Language: PlainTextLanguage}, fallback
	}
	lang := LanguageName(l)
	it, err := l.Tokenise(nil, content)
	if err != nil {
		return Result{Language: lang}, fallback
	}
	lineCount := strings.Count(content, "\n") + 1
	lines := tokensToLines(it, style, lineCount)
	return Result{
		Language: lang,
		Lines:    lines,
	}, fallback
}

// HighlightLines highlights pre-split lines joined with "\n", matching the line count of lines.
func HighlightLines(filename string, lines []string, styleName string, isLight bool) (Result, bool) {
	if len(lines) == 0 {
		l := MatchLexer(filename, "")
		_, _, fallback := ResolveStyle(styleName, isLight)
		return Result{Language: LanguageName(l)}, fallback
	}
	content := strings.Join(lines, "\n")
	res, fallback := Highlight(filename, content, styleName, isLight)
	if res.Lines != nil {
		if len(res.Lines) < len(lines) {
			padded := make([][]Segment, len(lines))
			copy(padded, res.Lines)
			res.Lines = padded
		} else if len(res.Lines) > len(lines) {
			res.Lines = res.Lines[:len(lines)]
		}
	}
	return res, fallback
}

// Cmd returns a tea.Cmd that asynchronously highlights lines and emits DoneMsg.
func Cmd(key Key, filename string, lines []string, requestedStyle string, isLight bool) tea.Cmd {
	linesCopy := make([]string, len(lines))
	copy(linesCopy, lines)
	return func() tea.Msg {
		res, fallback := HighlightLines(filename, linesCopy, requestedStyle, isLight)
		return DoneMsg{
			Key:            key,
			Language:       res.Language,
			Lines:          res.Lines,
			StyleFallback:  fallback,
			RequestedStyle: requestedStyle,
		}
	}
}

type styleKey struct {
	colour chroma.Colour
	bold   bool
	italic bool
}

type cachedEntryStyle struct {
	key    styleKey
	fg     color.Color
	bold   bool
	italic bool
}

func tokensToLines(it chroma.Iterator, style *chroma.Style, estLines int) [][]Segment {
	if estLines < 1 {
		estLines = 1
	}
	lines := make([][]Segment, 1, estLines)
	entryCache := make(map[chroma.TokenType]cachedEntryStyle, 32)
	var lastKey styleKey
	hasLast := false

	resolveEntry := func(tt chroma.TokenType) cachedEntryStyle {
		if c, ok := entryCache[tt]; ok {
			return c
		}
		e := style.Get(tt)
		var fg color.Color
		if e.Colour.IsSet() {
			fg = lipgloss.Color(e.Colour.String())
		}
		sk := styleKey{
			colour: e.Colour,
			bold:   e.Bold == chroma.Yes,
			italic: e.Italic == chroma.Yes,
		}
		c := cachedEntryStyle{
			key:    sk,
			fg:     fg,
			bold:   sk.bold,
			italic: sk.italic,
		}
		entryCache[tt] = c
		return c
	}

	appendSeg := func(line *[]Segment, part string, st cachedEntryStyle) {
		if part == "" {
			return
		}
		if hasLast && lastKey == st.key && len(*line) > 0 {
			(*line)[len(*line)-1].Text += part
			return
		}
		*line = append(*line, Segment{
			Text:   part,
			Fg:     st.fg,
			Bold:   st.bold,
			Italic: st.italic,
		})
		lastKey = st.key
		hasLast = true
	}

	for tok := it(); tok != chroma.EOF; tok = it() {
		val := tok.Value
		if val == "" {
			continue
		}
		st := resolveEntry(tok.Type)

		for {
			idx := strings.IndexByte(val, '\n')
			if idx < 0 {
				part := strings.TrimSuffix(val, "\r")
				appendSeg(&lines[len(lines)-1], part, st)
				break
			}
			part := strings.TrimSuffix(val[:idx], "\r")
			appendSeg(&lines[len(lines)-1], part, st)
			lines = append(lines, nil)
			hasLast = false
			val = val[idx+1:]
		}
	}

	return lines
}

func sameColor(a, b color.Color) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}
