package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/text/encoding/japanese"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/watch"
)

func TestShiftJISDisplaySearchAndGolden(t *testing.T) {
	root := filepath.Join(t.TempDir(), "encproj")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".editorconfig"), []byte("root = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sjisBody, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte("こんにちは世界\nここは日本語の行です\n最終行\n"))
	if err != nil {
		t.Fatal(err)
	}
	sjisPath := filepath.Join(root, "memo.txt")
	if err := os.WriteFile(sjisPath, sjisBody, 0o644); err != nil {
		t.Fatal(err)
	}

	latinPath := filepath.Join(root, "latin.txt")
	if err := os.WriteFile(latinPath, []byte("caf\xe9 na\xefve r\xe9sum\xe9\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.NoGit = true

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: sjisPath,
		PlainTheme:  true,
	}, 100, 24)

	// Switch focus to editor and search for "日本語" in Shift_JIS decoded text.
	h.press("tab")
	h.press("/")
	for _, r := range "日本語" {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	h.press("enter")

	av := h.m.ActiveViewer()
	if av == nil {
		t.Fatalf("expected active viewer")
	}
	if av.Encoding != "Shift JIS" {
		t.Errorf("Encoding = %q, want Shift JIS", av.Encoding)
	}
	active, cur, total := av.SearchStatus()
	if !active || cur != 1 || total != 1 {
		t.Fatalf("SearchStatus = (active=%v, cur=%d, total=%d), want (true, 1, 1)", active, cur, total)
	}

	rendered := h.m.RenderString()
	if !strings.Contains(rendered, "Shift JIS") {
		t.Errorf("status bar missing Shift JIS:\n%s", rendered)
	}
	if !strings.Contains(rendered, "こんにちは世界") {
		t.Errorf("viewer missing decoded Shift_JIS text:\n%s", rendered)
	}

	assertGolden(t, "viewer_shiftjis_100x24", rendered, 100, 24)

	// Open Latin-1 file and verify status bar shows "Latin-1 ?".
	cmd := h.m.openPinnedFile(latinPath)
	h.execImmediate(cmd)
	latinView := h.m.RenderString()
	if !strings.Contains(latinView, "Latin-1 ?") {
		t.Errorf("status bar missing 'Latin-1 ?':\n%s", latinView)
	}
}

func TestEditorConfigMakefileTabWidthAndWatchInvalidation(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ecproj")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	ecPath := filepath.Join(root, ".editorconfig")
	if err := os.WriteFile(ecPath, []byte("root = true\n\n[Makefile]\ntab_width = 8\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mkPath := filepath.Join(root, "Makefile")
	if err := os.WriteFile(mkPath, []byte("all:\n\techo hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.NoGit = true
	cfg.Editor.TabSize = 4

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: mkPath,
		PlainTheme:  true,
	}, 100, 24)

	av := h.m.ActiveViewer()
	if av == nil || av.TabSize != 8 {
		t.Fatalf("Makefile TabSize = %v, want 8", av)
	}
	rendered := h.m.RenderString()
	if !strings.Contains(rendered, "Tab:8") {
		t.Errorf("status bar should show Tab:8:\n%s", rendered)
	}
	// Verify tab expanded to 8 columns (indent guide '│' + 7 spaces) before "echo hi".
	if !strings.Contains(rendered, "│       echo hi") {
		t.Errorf("expected 8-column tab expansion in viewer:\n%s", rendered)
	}

	// Update .editorconfig to tab_width = 2 and simulate watch event.
	if err := os.WriteFile(ecPath, []byte("root = true\n\n[Makefile]\ntab_width = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed := watch.Classify([]string{ecPath}, h.m.buildClassifyContext())
	if !changed.ClearEditorConfigCache {
		t.Fatalf("watch.Classify did not set ClearEditorConfigCache for .editorconfig")
	}
	h.m, _ = h.m.handleWatchChanged(changed)
	if h.m.ActiveViewer().TabSize != 2 {
		t.Errorf("TabSize after .editorconfig watch event = %d, want 2", h.m.ActiveViewer().TabSize)
	}
}
