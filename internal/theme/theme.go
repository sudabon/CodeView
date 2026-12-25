package theme

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Theme defines semantic colors for all UI regions and elements.
type Theme struct {
	PaintBackground bool
	PlainMode       bool
	IsLight         bool

	// Surfaces
	EditorBg      color.Color
	SidebarBg     color.Color
	ActivityBarBg color.Color
	StatusBarBg   color.Color
	TabBarBg      color.Color
	TabActiveBg   color.Color
	InputBg       color.Color
	OverlayBg     color.Color

	// Borders and chrome
	BorderFg        color.Color
	InputBorderFg   color.Color
	OverlayBorderFg color.Color

	// Text
	Fg                 color.Color
	MutedFg            color.Color
	LineNumberFg       color.Color
	LineNumberActiveFg color.Color
	AccentFg           color.Color
	ActivityActiveFg   color.Color
	ActivityInactiveFg color.Color
	TabActiveFg        color.Color
	TabInactiveFg      color.Color
	IndentGuideFg      color.Color

	// Selection, hover, search
	ListActiveSelectionBg   color.Color
	ListActiveSelectionFg   color.Color
	ListInactiveSelectionBg color.Color
	ListHoverBg             color.Color
	CursorLineBg            color.Color
	SearchMatchBg           color.Color
	SearchCurrentBg         color.Color
	TextSelectionBg         color.Color // text selected with the mouse

	// Status / feedback
	ErrorFg   color.Color
	SuccessFg color.Color
	WarningFg color.Color

	// Git status foregrounds (SPEC §6.4)
	GitModifiedFg  color.Color
	GitAddedFg     color.Color
	GitUntrackedFg color.Color
	GitDeletedFg   color.Color
	GitRenamedFg   color.Color
	GitConflictFg  color.Color
	GitIgnoredFg   color.Color

	// Diff viewer colors (SPEC §8.4)
	DiffAddBg    color.Color
	DiffDeleteBg color.Color
	DiffAddFg    color.Color
	DiffDeleteFg color.Color
	DiffHunkBg   color.Color
	DiffHunkFg   color.Color

	// Merge conflict viewer colors (SPEC §7.4, Design D8)
	MergeCurrentBg  color.Color
	MergeCommonBg   color.Color
	MergeIncomingBg color.Color
	MergeMarkerBg   color.Color
}

// IsNoColor reports whether c represents the absence of color.
func IsNoColor(c color.Color) bool {
	if c == nil {
		return true
	}
	_, ok := c.(lipgloss.NoColor)
	return ok
}

// Dark returns the VS Code Dark Modern approximation defined in SPEC §16.
// When paintBackground is false, all background colors are set to lipgloss.NoColor{}
// so the terminal's native background shows through.
func Dark(paintBackground bool) Theme {
	t := Theme{
		PaintBackground: paintBackground,
		IsLight:         false,

		EditorBg:      lipgloss.Color("#1F1F1F"),
		SidebarBg:     lipgloss.Color("#181818"),
		ActivityBarBg: lipgloss.Color("#181818"),
		StatusBarBg:   lipgloss.Color("#181818"),
		TabBarBg:      lipgloss.Color("#181818"),
		TabActiveBg:   lipgloss.Color("#1F1F1F"),
		InputBg:       lipgloss.Color("#313131"),
		OverlayBg:     lipgloss.Color("#252526"),

		BorderFg:        lipgloss.Color("#2B2B2B"),
		InputBorderFg:   lipgloss.Color("#0078D4"),
		OverlayBorderFg: lipgloss.Color("#454545"),

		Fg:                 lipgloss.Color("#CCCCCC"),
		MutedFg:            lipgloss.Color("#8C8C8C"),
		LineNumberFg:       lipgloss.Color("#6E7681"),
		LineNumberActiveFg: lipgloss.Color("#CCCCCC"),
		AccentFg:           lipgloss.Color("#0078D4"),
		ActivityActiveFg:   lipgloss.Color("#FFFFFF"),
		ActivityInactiveFg: lipgloss.Color("#858585"),
		TabActiveFg:        lipgloss.Color("#FFFFFF"),
		TabInactiveFg:      lipgloss.Color("#9D9D9D"),
		IndentGuideFg:      lipgloss.Color("#404040"),

		ListActiveSelectionBg:   lipgloss.Color("#04395E"),
		ListActiveSelectionFg:   lipgloss.Color("#FFFFFF"),
		ListInactiveSelectionBg: lipgloss.Color("#37373D"),
		ListHoverBg:             lipgloss.Color("#2A2D2E"),
		CursorLineBg:            lipgloss.Color("#2A2D2E"),
		SearchMatchBg:           lipgloss.Color("#515C6A"),
		SearchCurrentBg:         lipgloss.Color("#9E6A03"),
		TextSelectionBg:         lipgloss.Color("#264F78"),

		ErrorFg:   lipgloss.Color("#F14C4C"),
		SuccessFg: lipgloss.Color("#89D185"),
		WarningFg: lipgloss.Color("#CCA700"),

		GitModifiedFg:  lipgloss.Color("#E2C08D"),
		GitAddedFg:     lipgloss.Color("#81B88B"),
		GitUntrackedFg: lipgloss.Color("#73C991"),
		GitDeletedFg:   lipgloss.Color("#C74E39"),
		GitRenamedFg:   lipgloss.Color("#73C991"),
		GitConflictFg:  lipgloss.Color("#E4676B"),
		GitIgnoredFg:   lipgloss.Color("#8C8C8C"),

		// Alpha-composited #2EA04333 and #F8514933 over #1F1F1F editor background.
		DiffAddBg:    lipgloss.Color("#223926"),
		DiffDeleteBg: lipgloss.Color("#4A2927"),
		DiffAddFg:    lipgloss.Color("#81B88B"),
		DiffDeleteFg: lipgloss.Color("#E4676B"),
		DiffHunkBg:   lipgloss.Color("#252D38"),
		DiffHunkFg:   lipgloss.Color("#79C0FF"),

		// Merge conflict background colors (VS Code Dark Modern approximation).
		MergeCurrentBg:  lipgloss.Color("#203A36"),
		MergeCommonBg:   lipgloss.Color("#333333"),
		MergeIncomingBg: lipgloss.Color("#21344A"),
		MergeMarkerBg:   lipgloss.Color("#3B3B45"),
	}

	if !paintBackground {
		clearBackgrounds(&t)
	}

	return t
}

// Light returns the VS Code Light Modern approximation.
func Light(paintBackground bool) Theme {
	t := Theme{
		PaintBackground: paintBackground,
		IsLight:         true,

		EditorBg:      lipgloss.Color("#FFFFFF"),
		SidebarBg:     lipgloss.Color("#F8F8F8"),
		ActivityBarBg: lipgloss.Color("#F8F8F8"),
		StatusBarBg:   lipgloss.Color("#F8F8F8"),
		TabBarBg:      lipgloss.Color("#F8F8F8"),
		TabActiveBg:   lipgloss.Color("#FFFFFF"),
		InputBg:       lipgloss.Color("#FFFFFF"),
		OverlayBg:     lipgloss.Color("#F3F3F3"),

		BorderFg:        lipgloss.Color("#E5E5E5"),
		InputBorderFg:   lipgloss.Color("#005FB8"),
		OverlayBorderFg: lipgloss.Color("#C8C8C8"),

		Fg:                 lipgloss.Color("#3B3B3B"),
		MutedFg:            lipgloss.Color("#717171"),
		LineNumberFg:       lipgloss.Color("#6E7681"),
		LineNumberActiveFg: lipgloss.Color("#171184"),
		AccentFg:           lipgloss.Color("#005FB8"),
		ActivityActiveFg:   lipgloss.Color("#1F1F1F"),
		ActivityInactiveFg: lipgloss.Color("#616161"),
		TabActiveFg:        lipgloss.Color("#1F1F1F"),
		TabInactiveFg:      lipgloss.Color("#616161"),
		IndentGuideFg:      lipgloss.Color("#D3D3D3"),

		ListActiveSelectionBg:   lipgloss.Color("#E8E8E8"),
		ListActiveSelectionFg:   lipgloss.Color("#000000"),
		ListInactiveSelectionBg: lipgloss.Color("#E4E6F1"),
		ListHoverBg:             lipgloss.Color("#F2F2F2"),
		CursorLineBg:            lipgloss.Color("#F5F5F5"),
		SearchMatchBg:           lipgloss.Color("#F5C6A5"),
		SearchCurrentBg:         lipgloss.Color("#E2B714"),
		TextSelectionBg:         lipgloss.Color("#ADD6FF"),

		ErrorFg:   lipgloss.Color("#E51400"),
		SuccessFg: lipgloss.Color("#388A34"),
		WarningFg: lipgloss.Color("#BF8803"),

		GitModifiedFg:  lipgloss.Color("#895503"),
		GitAddedFg:     lipgloss.Color("#587C0C"),
		GitUntrackedFg: lipgloss.Color("#007100"),
		GitDeletedFg:   lipgloss.Color("#AD0707"),
		GitRenamedFg:   lipgloss.Color("#007100"),
		GitConflictFg:  lipgloss.Color("#AD0707"),
		GitIgnoredFg:   lipgloss.Color("#8E8E90"),

		// Alpha-composited #9BB95533 and #FF000033 over #FFFFFF editor background (Design D7).
		DiffAddBg:    lipgloss.Color("#EBF1DD"),
		DiffDeleteBg: lipgloss.Color("#FFCCCC"),
		DiffAddFg:    lipgloss.Color("#1A7F37"),
		DiffDeleteFg: lipgloss.Color("#CF222E"),
		DiffHunkBg:   lipgloss.Color("#DDF4FF"),
		DiffHunkFg:   lipgloss.Color("#0969DA"),

		MergeCurrentBg:  lipgloss.Color("#DDF3EE"),
		MergeCommonBg:   lipgloss.Color("#EAEAEA"),
		MergeIncomingBg: lipgloss.Color("#DDEBFB"),
		MergeMarkerBg:   lipgloss.Color("#D6DCE5"),
	}

	if !paintBackground {
		clearBackgrounds(&t)
	}

	return t
}

func clearBackgrounds(t *Theme) {
	no := lipgloss.NoColor{}
	t.EditorBg = no
	t.SidebarBg = no
	t.ActivityBarBg = no
	t.StatusBarBg = no
	t.TabBarBg = no
	t.TabActiveBg = no
	t.InputBg = no
	t.OverlayBg = no
	t.ListActiveSelectionBg = no
	t.ListInactiveSelectionBg = no
	t.ListHoverBg = no
	t.CursorLineBg = no
	t.SearchMatchBg = no
	t.SearchCurrentBg = no
	t.TextSelectionBg = no
}

// Plain returns a colorless theme suitable for deterministic golden tests.
func Plain() Theme {
	no := lipgloss.NoColor{}
	return Theme{
		PaintBackground:         false,
		PlainMode:               true,
		EditorBg:                no,
		SidebarBg:               no,
		ActivityBarBg:           no,
		StatusBarBg:             no,
		TabBarBg:                no,
		TabActiveBg:             no,
		InputBg:                 no,
		OverlayBg:               no,
		BorderFg:                no,
		InputBorderFg:           no,
		OverlayBorderFg:         no,
		Fg:                      no,
		MutedFg:                 no,
		LineNumberFg:            no,
		LineNumberActiveFg:      no,
		AccentFg:                no,
		ActivityActiveFg:        no,
		ActivityInactiveFg:      no,
		TabActiveFg:             no,
		TabInactiveFg:           no,
		IndentGuideFg:           no,
		ListActiveSelectionBg:   no,
		ListActiveSelectionFg:   no,
		ListInactiveSelectionBg: no,
		ListHoverBg:             no,
		CursorLineBg:            no,
		SearchMatchBg:           no,
		SearchCurrentBg:         no,
		TextSelectionBg:         no,
		ErrorFg:                 no,
		SuccessFg:               no,
		WarningFg:               no,
		GitModifiedFg:           no,
		GitAddedFg:              no,
		GitUntrackedFg:          no,
		GitDeletedFg:            no,
		GitRenamedFg:            no,
		GitConflictFg:           no,
		GitIgnoredFg:            no,
		DiffAddBg:               no,
		DiffDeleteBg:            no,
		DiffAddFg:               no,
		DiffDeleteFg:            no,
		DiffHunkBg:              no,
		DiffHunkFg:              no,
		MergeCurrentBg:          no,
		MergeCommonBg:           no,
		MergeIncomingBg:         no,
		MergeMarkerBg:           no,
	}
}

// GitColor returns the semantic foreground color for a git status letter
// ("M", "A", "U", "D", "R", "!", "I"). Returns t.Fg for unrecognized letters.
func (t Theme) GitColor(code string) color.Color {
	switch code {
	case "M":
		return t.GitModifiedFg
	case "A":
		return t.GitAddedFg
	case "U":
		return t.GitUntrackedFg
	case "D":
		return t.GitDeletedFg
	case "R":
		return t.GitRenamedFg
	case "!":
		return t.GitConflictFg
	case "I":
		return t.GitIgnoredFg
	default:
		return t.Fg
	}
}

// Render applies fg/bg/bold styling to s. In PlainMode, it returns s untouched
// without any ANSI escape sequences.
func (t Theme) Render(s string, fg, bg color.Color, bold bool) string {
	return t.RenderStyled(s, fg, bg, bold, false)
}

// RenderStyled applies fg/bg/bold/italic styling to s. In PlainMode, it returns s untouched.
func (t Theme) RenderStyled(s string, fg, bg color.Color, bold, italic bool) string {
	return t.RenderStyledEx(s, fg, bg, bold, italic, false)
}

// RenderStyledEx applies fg/bg/bold/italic/strikethrough styling to s. In PlainMode, it returns s untouched.
func (t Theme) RenderStyledEx(s string, fg, bg color.Color, bold, italic, strike bool) string {
	if t.PlainMode {
		return s
	}
	return RenderStyledEx(s, fg, bg, bold, italic, strike)
}

// Render applies fg/bg/bold styling to s only when colors or attributes are set,
// returning s untouched in colorless mode.
func Render(s string, fg, bg color.Color, bold bool) string {
	return RenderStyledEx(s, fg, bg, bold, false, false)
}

// RenderStyled applies fg/bg/bold/italic styling to s only when styles are set.
func RenderStyled(s string, fg, bg color.Color, bold, italic bool) string {
	return RenderStyledEx(s, fg, bg, bold, italic, false)
}

// RenderStyledEx applies fg/bg/bold/italic/strikethrough styling to s only when styles are set.
func RenderStyledEx(s string, fg, bg color.Color, bold, italic, strike bool) string {
	if IsNoColor(fg) && IsNoColor(bg) && !bold && !italic && !strike {
		return s
	}
	st := lipgloss.NewStyle()
	if !IsNoColor(fg) {
		st = st.Foreground(fg)
	}
	if !IsNoColor(bg) {
		st = st.Background(bg)
	}
	if bold {
		st = st.Bold(true)
	}
	if italic {
		st = st.Italic(true)
	}
	if strike {
		st = st.Strikethrough(true)
	}
	return st.Render(s)
}
