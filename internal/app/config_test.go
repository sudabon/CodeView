package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/overlay"
)

func TestStartupConfigWarningsToastAndLog(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "codeview.log")
	logger, err := NewLogger(true, logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	cfg, warns := config.Parse([]byte("[editor]\ntab_size = -1\n[ui]\nmouse = false\nunknown_key = 1\n"))
	if len(warns) != 2 {
		t.Fatalf("warns = %v, want 2", warns)
	}
	cfg.UI.Icons = "ascii"
	cfg.NoGit = true

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	h := newHarness(t, Options{
		Config:         cfg,
		ConfigWarnings: warns,
		RootDir:        tmp,
		Logger:         logger,
		PlainTheme:     true,
		Now:            func() time.Time { return now },
	}, 120, 24)

	// Drain Init commands (including startup warning ToastMsg).
	cmd := h.m.Init()
	h.execImmediate(cmd)

	if !h.m.Toast.Active() {
		t.Fatalf("expected active warning toast on startup")
	}
	if h.m.Toast.Kind != overlay.ToastWarning {
		t.Errorf("toast kind = %v, want ToastWarning", h.m.Toast.Kind)
	}
	if !strings.Contains(h.m.Toast.Message, "editor.tab_size") {
		t.Errorf("toast message = %q, want editor.tab_size", h.m.Toast.Message)
	}

	view := h.m.View().Content
	if !strings.Contains(view, "editor.tab_size") {
		t.Errorf("rendered view should show warning toast:\n%s", view)
	}

	_ = logger.Close()
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	logStr := string(logData)
	if !strings.Contains(logStr, "editor.tab_size") || !strings.Contains(logStr, "ui.unknown_key") {
		t.Errorf("log file missing warnings:\n%s", logStr)
	}
}
