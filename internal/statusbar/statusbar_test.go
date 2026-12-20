package statusbar

import (
	"strings"
	"testing"
	"time"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

func TestStatusBarRendering(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	sb := Model{}

	t.Run("no file hides file info but keeps help hint", func(t *testing.T) {
		toast := overlay.NewToast(func() time.Time { return now })
		out := sb.View(80, "", toast, FileInfo{HasFile: false}, theme.Plain())
		if strings.Contains(out, "Ln ") || strings.Contains(out, "Tab:") {
			t.Errorf("status bar should hide file info when no file is open: %q", out)
		}
		if !strings.HasSuffix(out, "?:ヘルプ ") {
			t.Errorf("status bar should always show ?:ヘルプ on right: %q", out)
		}
		if w := textenc.Width(out); w != 80 {
			t.Errorf("width = %d, want 80", w)
		}
	})

	t.Run("with file shows Ln, Tab, Encoding, EOL, Language, HelpHint", func(t *testing.T) {
		toast := overlay.NewToast(func() time.Time { return now })
		out := sb.View(100, "", toast, FileInfo{
			HasFile:    true,
			CursorLine: 12,
			TotalLines: 340,
			TabSize:    4,
			Encoding:   "UTF-8",
			LineEnding: "CRLF",
			Language:   "Go",
		}, theme.Plain())
		if !strings.Contains(out, "Ln 12/340  Tab:4  UTF-8  CRLF  Go  ?:ヘルプ") {
			t.Errorf("status bar missing file info: %q", out)
		}
		if w := textenc.Width(out); w != 100 {
			t.Errorf("width = %d, want 100", w)
		}
	})

	t.Run("empty language defaults to Plain Text and search match count appears", func(t *testing.T) {
		toast := overlay.NewToast(func() time.Time { return now })
		out := sb.View(100, "", toast, FileInfo{
			HasFile:       true,
			CursorLine:    3,
			TotalLines:    20,
			TabSize:       4,
			Encoding:      "UTF-8",
			LineEnding:    "LF",
			SearchActive:  true,
			SearchCurrent: 4,
			SearchTotal:   12,
		}, theme.Plain())
		if !strings.Contains(out, "4/12  Ln 3/20  Tab:4  UTF-8  LF  Plain Text  ?:ヘルプ") {
			t.Errorf("status bar missing search/Plain Text: %q", out)
		}
	})

	t.Run("zero search matches displays 0/0", func(t *testing.T) {
		toast := overlay.NewToast(func() time.Time { return now })
		out := sb.View(100, "", toast, FileInfo{
			HasFile:       true,
			CursorLine:    1,
			TotalLines:    10,
			TabSize:       4,
			SearchActive:  true,
			SearchCurrent: 0,
			SearchTotal:   0,
		}, theme.Plain())
		if !strings.Contains(out, "0/0  Ln 1/10") {
			t.Errorf("status bar missing 0/0: %q", out)
		}
	})

	t.Run("active toast appears in center", func(t *testing.T) {
		toast := overlay.NewToast(func() time.Time { return now })
		toast, _ = toast.Show("読み込み失敗", overlay.ToastError)
		out := sb.View(100, "", toast, FileInfo{
			HasFile:    true,
			CursorLine: 1,
			TotalLines: 10,
			TabSize:    4,
			Encoding:   "UTF-8",
			LineEnding: "LF",
			Language:   "Go",
		}, theme.Plain())
		if !strings.Contains(out, "読み込み失敗") {
			t.Errorf("status bar missing toast: %q", out)
		}
		if w := textenc.Width(out); w != 100 {
			t.Errorf("width = %d, want 100", w)
		}
	})

	t.Run("git left info branch ahead/behind spinner and clickable error count", func(t *testing.T) {
		toast := overlay.NewToast(func() time.Time { return now })
		icons := theme.Icons("ascii")
		info := GitInfo{
			Enabled: true,
			Branch: git.BranchInfo{
				OID:         "0123456789abcdef",
				Head:        "main",
				Upstream:    "origin/main",
				HasUpstream: true,
				Ahead:       1,
				Behind:      0,
			},
			Busy:         true,
			SpinnerFrame: 0,
			ErrorCount:   2,
		}
		out := sb.ViewWithGit(100, info, icons, toast, FileInfo{HasFile: false}, theme.Plain())
		if !strings.HasPrefix(out, " main +1 -0 | !2") {
			t.Errorf("unexpected left status bar: %q", out)
		}
		_, errStart, errEnd := FormatLeft(info, icons)
		if !sb.HitErrorCount(errStart, info, icons) || !sb.HitErrorCount(errEnd-1, info, icons) {
			t.Errorf("expected HitErrorCount true inside [%d, %d)", errStart, errEnd)
		}
		if sb.HitErrorCount(errStart-1, info, icons) || sb.HitErrorCount(errEnd, info, icons) {
			t.Errorf("expected HitErrorCount false outside [%d, %d)", errStart, errEnd)
		}

		// Detached HEAD, no errors, not busy
		det := GitInfo{
			Enabled: true,
			Branch:  git.BranchInfo{OID: "deadbeef1234", Head: "(detached)"},
		}
		outDet := sb.ViewWithGit(80, det, icons, toast, FileInfo{HasFile: false}, theme.Plain())
		if !strings.HasPrefix(outDet, " deadbee ") {
			t.Errorf("unexpected detached status bar: %q", outDet)
		}
		if sb.HitErrorCount(1, det, icons) {
			t.Errorf("HitErrorCount must be false when ErrorCount==0")
		}
	})
}
