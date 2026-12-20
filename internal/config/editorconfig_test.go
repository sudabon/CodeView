package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditorConfigResolver(t *testing.T) {
	tmp := t.TempDir()
	ecContent := `root = true

[Makefile]
tab_width = 8

[*.py]
indent_size = 2

[*.go]
indent_size = 2
tab_width = 8

[*.tabonly]
indent_size = tab
`
	ecPath := filepath.Join(tmp, ".editorconfig")
	if err := os.WriteFile(ecPath, []byte(ecContent), 0o644); err != nil {
		t.Fatal(err)
	}

	r := NewEditorConfigResolver()

	t.Run("Makefile tab_width = 8 overrides default 4", func(t *testing.T) {
		got := r.TabSize(filepath.Join(tmp, "Makefile"), 4)
		if got != 8 {
			t.Errorf("TabSize(Makefile) = %d, want 8", got)
		}
	})

	t.Run("numeric indent_size used when tab_width absent", func(t *testing.T) {
		got := r.TabSize(filepath.Join(tmp, "app.py"), 4)
		if got != 2 {
			t.Errorf("TabSize(app.py) = %d, want 2", got)
		}
	})

	t.Run("tab_width takes priority over indent_size", func(t *testing.T) {
		got := r.TabSize(filepath.Join(tmp, "main.go"), 4)
		if got != 8 {
			t.Errorf("TabSize(main.go) = %d, want 8", got)
		}
	})

	t.Run("indent_size = tab falls back to default", func(t *testing.T) {
		got := r.TabSize(filepath.Join(tmp, "sample.tabonly"), 4)
		if got != 4 {
			t.Errorf("TabSize(sample.tabonly) = %d, want 4", got)
		}
	})

	t.Run("unmatched file falls back to default", func(t *testing.T) {
		got := r.TabSize(filepath.Join(tmp, "README.md"), 4)
		if got != 4 {
			t.Errorf("TabSize(README.md) = %d, want 4", got)
		}
	})

	t.Run("cache is used until Clear is called", func(t *testing.T) {
		// Overwrite .editorconfig changing Makefile tab_width from 8 -> 6.
		if err := os.WriteFile(ecPath, []byte("root = true\n\n[Makefile]\ntab_width = 6\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := r.TabSize(filepath.Join(tmp, "Makefile"), 4); got != 8 {
			t.Errorf("expected cached value 8 before Clear(), got %d", got)
		}
		r.Clear()
		if got := r.TabSize(filepath.Join(tmp, "Makefile"), 4); got != 6 {
			t.Errorf("expected updated value 6 after Clear(), got %d", got)
		}
	})

	t.Run("directory with no editorconfig falls back to default", func(t *testing.T) {
		isolated := t.TempDir()
		// Place root = true empty .editorconfig so parent dirs outside tmp don't affect test.
		if err := os.WriteFile(filepath.Join(isolated, ".editorconfig"), []byte("root = true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		got := r.TabSize(filepath.Join(isolated, "plain.txt"), 4)
		if got != 4 {
			t.Errorf("TabSize(plain.txt) = %d, want 4", got)
		}
	})
}
