package trash

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Trasher moves a file or directory at absPath to the OS trash.
type Trasher interface {
	MoveToTrash(absPath string) error
}

// Func adapts a function to the Trasher interface (useful for tests/mocks).
type Func func(absPath string) error

// MoveToTrash invokes f(absPath).
func (f Func) MoveToTrash(absPath string) error {
	return f(absPath)
}

// Default returns the platform-native Trasher implementation.
func Default() Trasher {
	return newPlatformTrasher()
}

// DarwinTrasher moves files to the macOS Finder Trash via osascript argv passing (Design D6).
type DarwinTrasher struct {
	// RunCmd overrides exec.Command(name, args...).CombinedOutput() in tests.
	RunCmd func(name string, args ...string) ([]byte, error)
}

// BuildDarwinOSAScriptArgs constructs osascript arguments that pass absPath via argv
// rather than interpolating it into the AppleScript source code (preventing injection
// when paths contain quotes, spaces, or backslashes).
func BuildDarwinOSAScriptArgs(absPath string) []string {
	return []string{
		"-e", "on run argv",
		"-e", `tell application "Finder" to delete (POSIX file (item 1 of argv))`,
		"-e", "end run",
		absPath,
	}
}

// MoveToTrash moves absPath into the macOS Finder Trash.
// If Finder automation is denied or osascript fails, it returns an error without deleting absPath.
func (d *DarwinTrasher) MoveToTrash(absPath string) error {
	if absPath == "" {
		return fmt.Errorf("trash: empty path")
	}
	abs, err := filepath.Abs(absPath)
	if err != nil {
		return fmt.Errorf("trash: resolve path: %w", err)
	}
	if _, err := os.Lstat(abs); err != nil {
		return fmt.Errorf("trash: stat %s: %w", abs, err)
	}

	run := d.RunCmd
	if run == nil {
		run = func(name string, args ...string) ([]byte, error) {
			return exec.Command(name, args...).CombinedOutput()
		}
	}

	args := BuildDarwinOSAScriptArgs(abs)
	out, err := run("osascript", args...)
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if isDarwinAutomationDenied(detail) {
			return fmt.Errorf("ゴミ箱への移動に失敗しました: Finder の操作が許可されていません。システム設定 > プライバシーとセキュリティ > オートメーション で許可してください (%s)", detail)
		}
		if detail != "" {
			return fmt.Errorf("ゴミ箱への移動に失敗しました: %s", detail)
		}
		return fmt.Errorf("ゴミ箱への移動に失敗しました: %w", err)
	}
	return nil
}

func isDarwinAutomationDenied(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(stderr, "-1743") ||
		strings.Contains(lower, "not authorized to send apple events") ||
		strings.Contains(lower, "not permitted")
}
