package statusbar

import (
	"fmt"
	"strings"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

// GitInfo holds the left-section git status and error count metadata (SPEC §9).
type GitInfo struct {
	Enabled      bool
	Branch       git.BranchInfo
	Busy         bool
	SpinnerFrame int
	ErrorCount   int
}

var (
	asciiSpinner   = []string{"|", "/", "-", "\\"}
	unicodeSpinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
)

// SpinnerGlyph returns the spinner frame glyph for the active icon mode.
func SpinnerGlyph(frame int, icons theme.IconSet) string {
	frames := unicodeSpinner
	if icons.Mode == "ascii" {
		frames = asciiSpinner
	}
	if frame < 0 {
		frame = 0
	}
	return frames[frame%len(frames)]
}

// FormatLeft formats the left status bar text and returns the 0-based column
// range [errStartX, errEndX) of the clickable error badge (or -1, -1 when ErrorCount == 0).
func FormatLeft(info GitInfo, icons theme.IconSet) (plain string, errStartX, errEndX int) {
	errStartX, errEndX = -1, -1
	var parts []string

	if info.Enabled {
		if name := info.Branch.DisplayName(); name != "" {
			b := name
			if info.Branch.HasUpstream {
				aheadSym, behindSym := "+", "-"
				if icons.Mode == "nerd" {
					aheadSym, behindSym = icons.Ahead, icons.Behind
				}
				b += fmt.Sprintf(" %s%d %s%d", aheadSym, info.Branch.Ahead, behindSym, info.Branch.Behind)
			}
			parts = append(parts, b)
		}
		if info.Busy {
			parts = append(parts, SpinnerGlyph(info.SpinnerFrame, icons))
		}
	}

	if info.ErrorCount > 0 {
		prefix := ""
		if len(parts) > 0 {
			prefix = strings.Join(parts, " ") + " "
		}
		errBadge := fmt.Sprintf("!%d", info.ErrorCount)
		if icons.Mode != "ascii" {
			errBadge = fmt.Sprintf("✕%d", info.ErrorCount)
		}
		// Account for leading 1-column space added by View().
		errStartX = 1 + textenc.Width(prefix)
		errEndX = errStartX + textenc.Width(errBadge)
		parts = append(parts, errBadge)
	}

	if len(parts) == 0 {
		return "", -1, -1
	}
	return strings.Join(parts, " "), errStartX, errEndX
}

// HitErrorCount reports whether localX on the status bar hits the error count badge.
func (Model) HitErrorCount(localX int, info GitInfo, icons theme.IconSet) bool {
	if info.ErrorCount <= 0 {
		return false
	}
	_, startX, endX := FormatLeft(info, icons)
	return startX >= 0 && localX >= startX && localX < endX
}

// FileInfo holds the right-section status metadata for an active text document.
type FileInfo struct {
	HasFile       bool
	CursorLine    int // 1-based
	TotalLines    int
	TabSize       int
	Encoding      string
	LineEnding    string
	Language      string
	SearchActive  bool
	SearchCurrent int // 1-based (0 when no matches)
	SearchTotal   int
	HelpHint      string // defaults to i18n.KeyStatusHelpHint ("?:ヘルプ")
}

// Model renders the 1-line bottom status bar with Left / Center (Toast) / Right sections.
type Model struct{}

// ViewWithGit renders the status bar using structured GitInfo (branch, ahead/behind,
// spinner, and error count) on the left side.
func (m Model) ViewWithGit(width int, gitInfo GitInfo, icons theme.IconSet, toast overlay.Toast, file FileInfo, th theme.Theme) string {
	leftText, _, _ := FormatLeft(gitInfo, icons)
	return m.View(width, leftText, toast, file, th)
}

// View renders the status bar across width columns.
func (Model) View(width int, leftText string, toast overlay.Toast, file FileInfo, th theme.Theme) string {
	if width <= 0 {
		return ""
	}

	left := ""
	if leftText != "" {
		left = " " + textenc.SanitizeSingleLine(leftText)
	}

	helpHint := file.HelpHint
	if helpHint == "" {
		helpHint = i18n.T(i18n.KeyStatusHelpHint)
	}

	var rightParts []string
	if file.HasFile {
		if file.SearchActive {
			rightParts = append(rightParts, fmt.Sprintf("%d/%d", file.SearchCurrent, file.SearchTotal))
		}
		enc := file.Encoding
		if enc == "" {
			enc = "UTF-8"
		}
		eol := file.LineEnding
		if eol == "" {
			eol = "LF"
		}
		lang := file.Language
		if lang == "" {
			lang = highlight.PlainTextLanguage
		}
		rightParts = append(rightParts,
			fmt.Sprintf("Ln %d/%d", file.CursorLine, file.TotalLines),
			fmt.Sprintf("Tab:%d", file.TabSize),
			enc,
			eol,
			textenc.SanitizeSingleLine(lang),
		)
	}
	rightParts = append(rightParts, textenc.SanitizeSingleLine(helpHint))
	right := strings.Join(rightParts, "  ") + " "

	center := ""
	centerFg := th.Fg
	if toast.Active() {
		center = textenc.SanitizeSingleLine(toast.Message)
		switch toast.Kind {
		case overlay.ToastError:
			centerFg = th.ErrorFg
		case overlay.ToastSuccess:
			centerFg = th.SuccessFg
		case overlay.ToastWarning:
			centerFg = th.WarningFg
		}
	}

	rightW := textenc.Width(right)
	if rightW > width {
		return th.Render(textenc.FitWidth(right, width), th.Fg, th.StatusBarBg, false)
	}

	leftMax := width - rightW
	leftFit := textenc.Truncate(left, leftMax)
	leftW := textenc.Width(leftFit)

	availCenter := width - leftW - rightW
	if availCenter <= 0 {
		return th.Render(leftFit, th.Fg, th.StatusBarBg, false) +
			th.Render(right, th.Fg, th.StatusBarBg, false)
	}

	if center == "" {
		return th.Render(leftFit+strings.Repeat(" ", availCenter)+right, th.Fg, th.StatusBarBg, false)
	}

	// Center the toast within availCenter (with 1 space padding if possible).
	maxToastW := availCenter
	if maxToastW > 2 {
		maxToastW -= 2
	}
	toastTrunc := textenc.Truncate(center, maxToastW)
	toastW := textenc.Width(toastTrunc)
	padTotal := availCenter - toastW
	padL := padTotal / 2
	padR := padTotal - padL

	return th.Render(leftFit+strings.Repeat(" ", padL), th.Fg, th.StatusBarBg, false) +
		th.Render(toastTrunc, centerFg, th.StatusBarBg, false) +
		th.Render(strings.Repeat(" ", padR)+right, th.Fg, th.StatusBarBg, false)
}
