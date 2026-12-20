package app

import (
	"bytes"
	"errors"
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/editor/viewer"
	"github.com/sudabon/codeview/internal/fstree"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/textenc"
)

var updateGolden = flag.Bool("update", false, "update golden files in testdata/golden")

func assertGolden(t *testing.T, name string, got string, wantW, wantH int) {
	t.Helper()

	// Verify exact frame dimensions and zero ANSI escapes.
	if strings.ContainsRune(got, 0x1b) {
		t.Fatalf("%s: golden output contains raw ESC sequence", name)
	}
	lines := strings.Split(got, "\n")
	if len(lines) != wantH {
		t.Fatalf("%s: line count = %d, want %d", name, len(lines), wantH)
	}
	for i, line := range lines {
		if w := textenc.Width(line); w != wantW {
			t.Fatalf("%s: line %d display width = %d, want %d (line=%q)", name, i, w, wantW, line)
		}
	}

	goldenPath := filepath.Join("..", "..", "testdata", "golden", name+".txt")
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, []byte(got+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	wantBytes, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("missing golden file %s (run with -update to generate): %v", goldenPath, err)
	}
	want := strings.TrimSuffix(string(wantBytes), "\n")
	if got != want {
		t.Errorf("%s mismatch:\n--- GOT ---\n%s\n--- WANT ---\n%s", name, got, want)
	}
}

func makeDeterministicFixtureDir(t *testing.T) string {
	t.Helper()
	// Use a fixed basename "project" inside t.TempDir() so the uppercase root row is always "PROJECT".
	root := filepath.Join(t.TempDir(), "project")
	for _, d := range []string{"cmd/codeview", "internal/app"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"cmd/codeview/main.go":  "package main\r\n\r\nfunc main() {\r\n\tprintln(\"hello\\x1b[31m\")\r\n}\r\n",
		"internal/app/model.go": "package app\n\ntype Model struct {\n\tName string\n}\n",
		"README.md":             "# CodeView\r\n\tSample\x1b[2J text\r\n日本語テスト\r\n",
	}
	for rel, body := range files {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Binary file
	if err := os.WriteFile(filepath.Join(root, "app.bin"), []byte{'E', 'L', 'F', 0, 1, 2, 3, 4}, 0o644); err != nil {
		t.Fatal(err)
	}
	// PNG image 640x480
	img := image.NewRGBA(image.Rect(0, 0, 640, 480))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "logo.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestGoldenLayoutsAndViews(t *testing.T) {
	root := makeDeterministicFixtureDir(t)
	fixedNow := func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }

	baseCfg := func() config.Config {
		c := config.Default()
		c.UI.Icons = "ascii"
		return c
	}

	t.Run("too_small_45x20", func(t *testing.T) {
		h := newHarness(t, Options{Config: baseCfg(), RootDir: root, PlainTheme: true, Now: fixedNow}, 45, 20)
		assertGolden(t, "too_small_45x20", h.m.RenderString(), 45, 20)
	})

	t.Run("drawer_closed_and_open_60x24", func(t *testing.T) {
		h := newHarness(t, Options{
			Config:      baseCfg(),
			RootDir:     root,
			InitialFile: filepath.Join(root, "README.md"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 60, 24)
		assertGolden(t, "drawer_closed_60x24", h.m.RenderString(), 60, 24)

		h.press("ctrl+b")
		assertGolden(t, "drawer_open_60x24", h.m.RenderString(), 60, 24)
	})

	t.Run("explorer_80x24", func(t *testing.T) {
		h := newHarness(t, Options{Config: baseCfg(), RootDir: root, PlainTheme: true, Now: fixedNow}, 80, 24)
		// Expand cmd -> cmd/codeview -> main.go
		h.execImmediate(h.press("l"))
		h.execImmediate(h.press("l"))
		assertGolden(t, "explorer_80x24", h.m.RenderString(), 80, 24)
	})

	t.Run("explorer_120x40_with_text_file", func(t *testing.T) {
		h := newHarness(t, Options{
			Config:      baseCfg(),
			RootDir:     root,
			InitialFile: filepath.Join(root, "README.md"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 120, 40)
		// Expand cmd/codeview so nested tree and file viewer render together.
		h.press("g")
		h.execImmediate(h.press("l"))
		h.execImmediate(h.press("l"))
		assertGolden(t, "explorer_120x40_text", h.m.RenderString(), 120, 40)
	})

	t.Run("explorer_empty_80x24", func(t *testing.T) {
		emptyRoot := filepath.Join(t.TempDir(), "emptyproj")
		if err := os.MkdirAll(emptyRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		h := newHarness(t, Options{Config: baseCfg(), RootDir: emptyRoot, PlainTheme: true, Now: fixedNow}, 80, 24)
		assertGolden(t, "explorer_empty_80x24", h.m.RenderString(), 80, 24)
	})

	t.Run("viewer_no_linenum_80x24", func(t *testing.T) {
		cfg := baseCfg()
		cfg.Editor.LineNumbers = false
		h := newHarness(t, Options{
			Config:      cfg,
			RootDir:     root,
			InitialFile: filepath.Join(root, "README.md"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 80, 24)
		assertGolden(t, "viewer_no_linenum_80x24", h.m.RenderString(), 80, 24)
	})

	t.Run("viewer_binary_80x24", func(t *testing.T) {
		h := newHarness(t, Options{
			Config:      baseCfg(),
			RootDir:     root,
			InitialFile: filepath.Join(root, "app.bin"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 80, 24)
		assertGolden(t, "viewer_binary_80x24", h.m.RenderString(), 80, 24)
	})

	t.Run("viewer_image_80x24", func(t *testing.T) {
		h := newHarness(t, Options{
			Config:      baseCfg(),
			RootDir:     root,
			InitialFile: filepath.Join(root, "logo.png"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 80, 24)
		// Normalize image file size across Go PNG encoder versions by setting deterministic message.
		gen := h.m.Tabs.NextGen()
		h.m.Tabs.Active().Viewer.Gen = gen
		h.send(viewer.FileLoadedMsg{
			Path:        filepath.Join(root, "logo.png"),
			RelPath:     "logo.png",
			Gen:         gen,
			Kind:        viewer.KindImage,
			ImageWidth:  640,
			ImageHeight: 480,
			Size:        4096,
		})
		assertGolden(t, "viewer_image_80x24", h.m.RenderString(), 80, 24)
	})

	t.Run("viewer_truncated_80x24", func(t *testing.T) {
		h := newHarness(t, Options{Config: baseCfg(), RootDir: root, PlainTheme: true, Now: fixedNow}, 80, 24)
		_, _, gen := h.m.Tabs.OpenPinned(filepath.Join(root, "huge.log"), "huge.log", func() viewer.Model {
			return newViewerForConfig(baseCfg(), h.m.Cat)
		})
		h.send(viewer.FileLoadedMsg{
			Path:       filepath.Join(root, "huge.log"),
			RelPath:    "huge.log",
			Gen:        gen,
			Kind:       viewer.KindText,
			Lines:      []string{"first log line", "second log line"},
			LineEnding: "LF",
			Encoding:   "UTF-8",
			Truncated:  true,
		})
		assertGolden(t, "viewer_truncated_80x24", h.m.RenderString(), 80, 24)
	})

	t.Run("viewer_error_with_toast_80x24", func(t *testing.T) {
		h := newHarness(t, Options{Config: baseCfg(), RootDir: root, PlainTheme: true, Now: fixedNow}, 80, 24)
		_, _, gen := h.m.Tabs.OpenPinned(filepath.Join(root, "secret.txt"), "secret.txt", func() viewer.Model {
			return newViewerForConfig(baseCfg(), h.m.Cat)
		})
		h.send(viewer.FileLoadedMsg{
			Path:    filepath.Join(root, "secret.txt"),
			RelPath: "secret.txt",
			Gen:     gen,
			Kind:    viewer.KindError,
			Err:     errors.New("permission denied"),
		})
		assertGolden(t, "viewer_error_toast_80x24", h.m.RenderString(), 80, 24)
	})

	t.Run("statusbar_toast_with_file_120x24", func(t *testing.T) {
		h := newHarness(t, Options{
			Config:      baseCfg(),
			RootDir:     root,
			InitialFile: filepath.Join(root, "README.md"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 120, 24)
		h.send(ToastMsg{Message: "再読み込みしました", Kind: overlay.ToastSuccess})
		assertGolden(t, "statusbar_toast_120x24", h.m.RenderString(), 120, 24)
	})

	t.Run("wide_200x50", func(t *testing.T) {
		h := newHarness(t, Options{
			Config:      baseCfg(),
			RootDir:     root,
			InitialFile: filepath.Join(root, "README.md"),
			PlainTheme:  true,
			Now:         fixedNow,
		}, 200, 50)
		// Ensure fstree loaded cleanly.
		if len(h.m.Explorer.Tree.Visible) == 0 {
			t.Fatal("expected non-empty visible tree")
		}
		_ = fstree.RowNode
		assertGolden(t, "wide_200x50", h.m.RenderString(), 200, 50)
	})
}
