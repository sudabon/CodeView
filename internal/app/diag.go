package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

// ResolveLogPath resolves the diagnostics log file path according to SPEC §20:
// $XDG_STATE_HOME/codeview/codeview.log, or ~/.local/state/codeview/codeview.log
// when XDG_STATE_HOME is unset.
func ResolveLogPath(xdgStateHome, homeDir string) string {
	if xdgStateHome != "" {
		return filepath.Join(xdgStateHome, "codeview", "codeview.log")
	}
	return filepath.Join(homeDir, ".local", "state", "codeview", "codeview.log")
}

// DefaultLogPath resolves the log path using the current process environment.
func DefaultLogPath() (string, error) {
	xdg := os.Getenv("XDG_STATE_HOME")
	if xdg != "" {
		return ResolveLogPath(xdg, ""), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return ResolveLogPath("", home), nil
}

// Logger writes timestamped lines to the debug log when enabled.
// When disabled, it performs no filesystem operations and never creates a log file.
type Logger struct {
	mu      sync.Mutex
	enabled bool
	path    string
	file    *os.File
}

// NewLogger creates a Logger. When enabled is true, it immediately opens (or creates)
// the log file in append mode; when enabled is false, no file is created.
func NewLogger(enabled bool, path string) (*Logger, error) {
	l := &Logger{enabled: enabled, path: path}
	if !enabled {
		return l, nil
	}
	f, err := openLogFile(path)
	if err != nil {
		return nil, err
	}
	l.file = f
	return l, nil
}

func openLogFile(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

// Logf appends a formatted log line when debug logging is enabled.
func (l *Logger) Logf(format string, args ...any) {
	if l == nil || !l.enabled {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return
	}
	ts := time.Now().Format(time.RFC3339)
	fmt.Fprintf(l.file, "%s %s\n", ts, fmt.Sprintf(format, args...))
}

// LogPanic writes a panic value and stack trace to the configured log path,
// even when --debug was not enabled.
func (l *Logger) LogPanic(recovered any, stack []byte) error {
	if l == nil || l.path == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	var w io.Writer
	var opened *os.File
	if l.file != nil {
		w = l.file
	} else {
		f, err := openLogFile(l.path)
		if err != nil {
			return err
		}
		opened = f
		w = f
	}
	if opened != nil {
		defer opened.Close()
	}

	ts := time.Now().Format(time.RFC3339)
	_, err := fmt.Fprintf(w, "%s PANIC: %v\n%s\n", ts, recovered, string(stack))
	return err
}

// Close closes the underlying log file if open.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

// CapturePanic recovers a panic in the calling goroutine, records the stack trace
// via logger, and re-panics so Bubble Tea's runtime restores the terminal state.
func CapturePanic(logger *Logger) {
	if r := recover(); r != nil {
		if logger != nil {
			_ = logger.LogPanic(r, debug.Stack())
		}
		panic(r)
	}
}
