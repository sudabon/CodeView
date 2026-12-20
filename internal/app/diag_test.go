package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveLogPath(t *testing.T) {
	t.Run("uses XDG_STATE_HOME when set", func(t *testing.T) {
		got := ResolveLogPath("/custom/state", "/home/alice")
		want := filepath.Join("/custom/state", "codeview", "codeview.log")
		if got != want {
			t.Errorf("ResolveLogPath = %q, want %q", got, want)
		}
	})

	t.Run("falls back to ~/.local/state when XDG_STATE_HOME empty", func(t *testing.T) {
		got := ResolveLogPath("", "/home/alice")
		want := filepath.Join("/home/alice", ".local", "state", "codeview", "codeview.log")
		if got != want {
			t.Errorf("ResolveLogPath = %q, want %q", got, want)
		}
	})
}

func TestLoggerBehavior(t *testing.T) {
	t.Run("disabled logger does not create log file", func(t *testing.T) {
		tmp := t.TempDir()
		logPath := filepath.Join(tmp, "codeview", "codeview.log")
		logger, err := NewLogger(false, logPath)
		if err != nil {
			t.Fatalf("NewLogger(false) err: %v", err)
		}
		logger.Logf("should not be written")
		_ = logger.Close()

		if _, err := os.Stat(logPath); !os.IsNotExist(err) {
			t.Fatalf("log file should not exist when debug is disabled, stat err=%v", err)
		}
	})

	t.Run("enabled logger creates and appends to log file", func(t *testing.T) {
		tmp := t.TempDir()
		logPath := filepath.Join(tmp, "codeview", "codeview.log")
		logger, err := NewLogger(true, logPath)
		if err != nil {
			t.Fatalf("NewLogger(true) err: %v", err)
		}
		logger.Logf("hello %d", 42)
		_ = logger.Close()

		data, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("ReadFile err: %v", err)
		}
		if !strings.Contains(string(data), "hello 42") {
			t.Errorf("log content = %q, want to contain 'hello 42'", string(data))
		}
	})

	t.Run("LogPanic writes stack trace even when debug disabled", func(t *testing.T) {
		tmp := t.TempDir()
		logPath := filepath.Join(tmp, "codeview", "codeview.log")
		logger, err := NewLogger(false, logPath)
		if err != nil {
			t.Fatalf("NewLogger err: %v", err)
		}
		if err := logger.LogPanic("boom", []byte("goroutine 1 [running]:\nstack")); err != nil {
			t.Fatalf("LogPanic err: %v", err)
		}
		data, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("ReadFile err: %v", err)
		}
		if !strings.Contains(string(data), "PANIC: boom") || !strings.Contains(string(data), "goroutine 1") {
			t.Errorf("panic log content = %q", string(data))
		}
	})
}
