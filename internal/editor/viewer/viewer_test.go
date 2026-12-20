package viewer

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/theme"
)

func TestLoadFileSpecialCasesAndGenerations(t *testing.T) {
	tmp := t.TempDir()

	t.Run("plain LF text", func(t *testing.T) {
		p := filepath.Join(tmp, "hello.txt")
		if err := os.WriteFile(p, []byte("line1\n\tline2\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		msg := LoadFile(p, "hello.txt", 10, 1)
		if msg.Kind != KindText || msg.LineEnding != "LF" || len(msg.Lines) != 2 {
			t.Fatalf("unexpected msg: %+v", msg)
		}
	})

	t.Run("CRLF strips CR and reports CRLF", func(t *testing.T) {
		p := filepath.Join(tmp, "win.txt")
		if err := os.WriteFile(p, []byte("alpha\r\nbeta\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		msg := LoadFile(p, "win.txt", 10, 1)
		if msg.Kind != KindText || msg.LineEnding != "CRLF" {
			t.Fatalf("expected CRLF text, got kind=%v eol=%q", msg.Kind, msg.LineEnding)
		}
		if msg.Lines[0] != "alpha" || msg.Lines[1] != "beta" {
			t.Fatalf("CR not stripped: %q", msg.Lines)
		}
	})

	t.Run("binary detection via NUL in first 8KB", func(t *testing.T) {
		p := filepath.Join(tmp, "app.bin")
		data := append([]byte("ELF"), 0x00, 0x01, 0x02)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		msg := LoadFile(p, "app.bin", 10, 1)
		if msg.Kind != KindBinary || msg.Size != int64(len(data)) {
			t.Fatalf("expected KindBinary size=%d, got %+v", len(data), msg)
		}
	})

	t.Run("oversized file reads first 1MB and sets Truncated", func(t *testing.T) {
		p := filepath.Join(tmp, "huge.log")
		// Create a 2MB file with maxFileSizeMB = 1
		chunk := bytes.Repeat([]byte("abcdefghij\n"), 200000) // ~2.2MB
		if err := os.WriteFile(p, chunk, 0o644); err != nil {
			t.Fatal(err)
		}
		msg := LoadFile(p, "huge.log", 1, 1)
		if msg.Kind != KindText || !msg.Truncated {
			t.Fatalf("expected truncated text, got kind=%v truncated=%v", msg.Kind, msg.Truncated)
		}
		totalBytes := 0
		for _, l := range msg.Lines {
			totalBytes += len(l) + 1
		}
		if totalBytes > truncatedReadSize+10 {
			t.Errorf("read %d bytes, want <= ~1MB", totalBytes)
		}
	})

	t.Run("PNG image dimensions without full decode", func(t *testing.T) {
		p := filepath.Join(tmp, "sample.png")
		img := image.NewRGBA(image.Rect(0, 0, 640, 480))
		img.Set(0, 0, color.RGBA{R: 255, A: 255})
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		msg := LoadFile(p, "sample.png", 10, 1)
		if msg.Kind != KindImage || msg.ImageWidth != 640 || msg.ImageHeight != 480 {
			t.Fatalf("expected 640x480 image, got %+v", msg)
		}
	})

	t.Run("unreadable file returns KindError", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("skipping permission test")
		}
		p := filepath.Join(tmp, "noperm.txt")
		if err := os.WriteFile(p, []byte("secret"), 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
		msg := LoadFile(p, "noperm.txt", 10, 1)
		if msg.Kind != KindError || msg.Err == nil {
			t.Fatalf("expected KindError, got %+v", msg)
		}
	})

	t.Run("stale generation is discarded", func(t *testing.T) {
		m := New(4, true, false, i18n.Default)
		gen1 := m.NextGen()
		gen2 := m.NextGen()

		m, applied := m.ApplyLoaded(FileLoadedMsg{Path: "/old", Gen: gen1, Kind: KindText, Lines: []string{"old"}})
		if applied || m.Path != "" {
			t.Fatalf("stale generation %d should be discarded (current %d)", gen1, gen2)
		}

		m, applied = m.ApplyLoaded(FileLoadedMsg{Path: "/new", Gen: gen2, Kind: KindText, Lines: []string{"new"}})
		if !applied || m.Path != "/new" {
			t.Fatalf("matching generation %d should apply", gen2)
		}
	})
}

func TestViewerNavigationAndRendering(t *testing.T) {
	lines := make([]string, 1200)
	for i := range lines {
		lines[i] = "line content \twith\x1b[31m escape and extra long text 0123456789"
	}
	m := New(4, true, false, i18n.Default)
	gen := m.NextGen()
	m, _ = m.ApplyLoaded(FileLoadedMsg{
		Path:       "/proj/internal/main.go",
		RelPath:    "internal/main.go",
		Gen:        gen,
		Kind:       KindText,
		Lines:      lines,
		LineEnding: "LF",
		Encoding:   "UTF-8",
	})

	// Render with 1200 lines -> 4-digit right-aligned gutter, ESC sanitized, tab expanded.
	out := m.ViewContent(50, 5, theme.Plain())
	first := strings.Split(out, "\n")[0]
	if !strings.HasPrefix(first, "    1  line content ") {
		t.Errorf("first line = %q, want 4-digit right-aligned gutter", first)
	}
	if strings.ContainsRune(out, 0x1b) {
		t.Errorf("rendered output must not contain raw ESC")
	}

	// Horizontal scroll shifts body by 4 columns while keeping gutter fixed.
	m = m.HandleKey("l", 5)
	if m.ScrollX != 4 {
		t.Fatalf("ScrollX = %d, want 4", m.ScrollX)
	}
	scrolled := strings.Split(m.ViewContent(50, 5, theme.Plain()), "\n")[0]
	if !strings.HasPrefix(scrolled, "    1   content ") {
		t.Errorf("scrolled line = %q, want fixed gutter and body shifted by 4 cols", scrolled)
	}

	// Back left.
	m = m.HandleKey("h", 5)
	if m.ScrollX != 0 {
		t.Fatalf("ScrollX = %d, want 0", m.ScrollX)
	}

	// Vertical navigation: j, k, ctrl+d, ctrl+u, pgdown, space, pgup, G, g.
	m = m.HandleKey("j", 10)
	if m.CursorLine != 1 {
		t.Errorf("after j: CursorLine = %d, want 1", m.CursorLine)
	}
	m = m.HandleKey("k", 10)
	if m.CursorLine != 0 {
		t.Errorf("after k: CursorLine = %d, want 0", m.CursorLine)
	}
	m = m.HandleKey("ctrl+d", 10)
	if m.CursorLine != 5 {
		t.Errorf("after ctrl+d: CursorLine = %d, want 5", m.CursorLine)
	}
	m = m.HandleKey("ctrl+u", 10)
	if m.CursorLine != 0 {
		t.Errorf("after ctrl+u: CursorLine = %d, want 0", m.CursorLine)
	}
	m = m.HandleKey("space", 10)
	if m.CursorLine != 10 {
		t.Errorf("after space: CursorLine = %d, want 10", m.CursorLine)
	}
	m = m.HandleKey("pgup", 10)
	if m.CursorLine != 0 {
		t.Errorf("after pgup: CursorLine = %d, want 0", m.CursorLine)
	}
	m = m.HandleKey("G", 10)
	if m.CursorLine != 1199 || m.ScrollY != 1190 {
		t.Errorf("after G: CursorLine=%d ScrollY=%d, want 1199/1190", m.CursorLine, m.ScrollY)
	}
	m = m.HandleKey("g", 10)
	if m.CursorLine != 0 || m.ScrollY != 0 {
		t.Errorf("after g: CursorLine=%d ScrollY=%d, want 0/0", m.CursorLine, m.ScrollY)
	}

	// Line numbers disabled hides gutter.
	m.LineNumbers = false
	noGutter := strings.Split(m.ViewContent(30, 3, theme.Plain()), "\n")[0]
	if !strings.HasPrefix(noGutter, "line content") {
		t.Errorf("with LineNumbers=false, line = %q, want no gutter", noGutter)
	}
}
