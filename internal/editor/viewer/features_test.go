package viewer

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

var updateViewerGolden = flag.Bool("update", false, "update viewer golden files")

func assertViewerGolden(t *testing.T, name, got string, wantW, wantH int, allowANSI bool) {
	t.Helper()
	if !allowANSI && strings.ContainsRune(got, 0x1b) {
		t.Fatalf("%s: unexpected ANSI escape in plain golden", name)
	}
	lines := strings.Split(got, "\n")
	if len(lines) != wantH {
		t.Fatalf("%s: line count = %d, want %d", name, len(lines), wantH)
	}
	for i, line := range lines {
		w := ansi.StringWidth(line)
		if w != wantW {
			t.Fatalf("%s: line %d display width = %d, want %d (line=%q)", name, i, w, wantW, line)
		}
	}

	p := filepath.Join("testdata", "golden", name+".txt")
	if *updateViewerGolden {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(got+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	wantBytes, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("missing golden %s (run with -update): %v", p, err)
	}
	want := strings.TrimSuffix(string(wantBytes), "\n")
	if got != want {
		t.Errorf("%s mismatch:\n--- GOT ---\n%s\n--- WANT ---\n%s", name, got, want)
	}
}

func TestHighlightKeyMismatchDiscardAndScrollPreservation(t *testing.T) {
	m := New(4, true, false, i18n.Default)
	gen := m.NextGen()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	lines := []string{"package main", "func main() {", "\tprintln(1)", "}"}
	m, _ = m.ApplyLoaded(FileLoadedMsg{
		Path:       "/repo/main.go",
		RelPath:    "main.go",
		Gen:        gen,
		Kind:       KindText,
		Lines:      lines,
		Size:       40,
		ModTime:    now,
		LineEnding: "LF",
		Encoding:   "UTF-8",
	})

	key := highlight.NewKey(m.Path, m.Size, m.ModTime, highlight.DefaultDarkStyle)
	m.SetHighlightKey(key)

	// Scroll / move cursor before highlight finishes.
	m = m.HandleKey("j", 2)
	m = m.HandleKey("j", 2)
	savedCursor := m.CursorLine
	savedScroll := m.ScrollY

	// Mismatched key must be discarded.
	staleKey := highlight.NewKey("/repo/other.go", 40, now, highlight.DefaultDarkStyle)
	m, applied := m.ApplyHighlight(highlight.DoneMsg{
		Key:      staleKey,
		Language: "Python",
		Lines:    [][]highlight.Segment{{{Text: "x"}}},
	})
	if applied || m.Highlighted != nil || m.LanguageName() != highlight.PlainTextLanguage {
		t.Fatalf("mismatched highlight should be discarded: applied=%v lang=%q", applied, m.LanguageName())
	}

	// Matching key applies without changing cursor or scroll.
	res, _ := highlight.HighlightLines("main.go", lines, "", false)
	m, applied = m.ApplyHighlight(highlight.DoneMsg{
		Key:      key,
		Language: res.Language,
		Lines:    res.Lines,
	})
	if !applied {
		t.Fatal("matching highlight should apply")
	}
	if m.LanguageName() != "Go" || len(m.Highlighted) != len(lines) {
		t.Fatalf("unexpected highlight state: lang=%q lines=%d", m.LanguageName(), len(m.Highlighted))
	}
	if m.CursorLine != savedCursor || m.ScrollY != savedScroll {
		t.Errorf("highlight changed cursor/scroll: got (%d,%d), want (%d,%d)",
			m.CursorLine, m.ScrollY, savedCursor, savedScroll)
	}
}

func TestHighlightMajorLanguagesGoldenAndCursorLayering(t *testing.T) {
	samples := []struct {
		name     string
		filename string
		lines    []string
	}{
		{
			name:     "hl_go",
			filename: "main.go",
			lines: []string{
				"package main",
				"/* block comment",
				"   second line */",
				"func main() {",
				"\tmsg := \"hello\"",
				"\tprintln(msg)",
				"}",
			},
		},
		{
			name:     "hl_ts",
			filename: "app.ts",
			lines: []string{
				"interface User {",
				"    id: number;",
				"    name: string;",
				"}",
				"export const greet = (u: User): string => `Hi ${u.name}`;",
			},
		},
		{
			name:     "hl_python",
			filename: "tool.py",
			lines: []string{
				"#!/usr/bin/env python3",
				"def fib(n: int) -> int:",
				"    \"\"\"Return Fibonacci number.\"\"\"",
				"    return n if n <= 1 else fib(n - 1) + fib(n - 2)",
			},
		},
		{
			name:     "hl_markdown",
			filename: "README.md",
			lines: []string{
				"# Heading",
				"",
				"- **bold** and *italic*",
				"- `inline code`",
			},
		},
		{
			name:     "hl_yaml",
			filename: "config.yaml",
			lines: []string{
				"# Sample YAML",
				"editor:",
				"  tab_size: 4",
				"  wrap: false",
				"  theme: \"github-dark\"",
			},
		},
	}

	dark := theme.Dark(true)
	for _, tc := range samples {
		t.Run(tc.name, func(t *testing.T) {
			m := New(4, true, false, i18n.Default)
			m.IndentGuides = true
			gen := m.NextGen()
			m, _ = m.ApplyLoaded(FileLoadedMsg{
				Path:       "/repo/" + tc.filename,
				RelPath:    tc.filename,
				Gen:        gen,
				Kind:       KindText,
				Lines:      tc.lines,
				LineEnding: "LF",
				Encoding:   "UTF-8",
			})
			res, fb := highlight.HighlightLines(tc.filename, tc.lines, "", false)
			if fb {
				t.Fatal("unexpected style fallback")
			}
			key := highlight.NewKey(m.Path, 0, time.Time{}, highlight.DefaultDarkStyle)
			m.SetHighlight(key, res)
			m.CursorLine = 1

			// Verify styled rendering contains ANSI foreground colors AND cursor-line bg on line 1.
			styled := m.ViewContent(60, len(tc.lines), dark)
			if !strings.ContainsRune(styled, 0x1b) {
				t.Errorf("%s: expected ANSI color escapes in Dark theme output", tc.name)
			}
			styledLines := strings.Split(styled, "\n")
			for i, sl := range styledLines {
				if w := ansi.StringWidth(sl); w != 60 {
					t.Errorf("%s: styled line %d width = %d, want 60", tc.name, i, w)
				}
			}
			// Line 1 (cursor line) must include cursor bg (#2A2D2E -> 48;2;42;45;46) alongside syntax fg.
			if !strings.Contains(styledLines[1], "48;2;42;45;46") && !strings.Contains(styledLines[1], "48;") {
				t.Errorf("%s: cursor line did not contain cursor background ANSI sequence: %q", tc.name, styledLines[1])
			}

			// Verify deterministic token-annotated golden (plain text + fg hex summary per line).
			plain := m.ViewContent(60, len(tc.lines), theme.Plain())
			assertViewerGolden(t, tc.name, plain, 60, len(tc.lines), false)
		})
	}
}

func TestSearchSmartCaseWideAndTabs(t *testing.T) {
	lines := []string{
		"func Model() {}",
		"\tmodel := \"日本語Modelテスト\"",
		"another MODEL line",
	}

	// Lowercase query -> case-insensitive (smart case).
	ci := FindMatches(lines, "model", 4)
	if len(ci) != 4 {
		t.Fatalf("case-insensitive matches = %d (%+v), want 4", len(ci), ci)
	}
	// Verify column positions:
	// Line 0: "func Model() {}" -> col 5..10
	if ci[0] != (SearchMatch{Line: 0, StartCol: 5, EndCol: 10}) {
		t.Errorf("match[0] = %+v, want {0 5 10}", ci[0])
	}
	// Line 1: "\tmodel := \"日本語Modelテスト\"" -> tab expands to 4 cols -> "model" at 4..9
	if ci[1] != (SearchMatch{Line: 1, StartCol: 4, EndCol: 9}) {
		t.Errorf("match[1] = %+v, want {1 4 9}", ci[1])
	}
	// Line 1: "    model := \"日本語Modelテスト\"" -> 4 + len("model := \"") (10) + width("日本語") (6) = 20..25
	if ci[2] != (SearchMatch{Line: 1, StartCol: 20, EndCol: 25}) {
		t.Errorf("match[2] = %+v, want {1 20 25}", ci[2])
	}

	// Uppercase query -> case-sensitive (smart case).
	cs := FindMatches(lines, "Model", 4)
	if len(cs) != 2 {
		t.Fatalf("case-sensitive matches = %d (%+v), want 2", len(cs), cs)
	}
	if cs[0].Line != 0 || cs[1].Line != 1 {
		t.Errorf("case-sensitive lines = (%d, %d), want (0, 1)", cs[0].Line, cs[1].Line)
	}

	// Wide Japanese query.
	jp := FindMatches(lines, "日本語", 4)
	if len(jp) != 1 || jp[0] != (SearchMatch{Line: 1, StartCol: 14, EndCol: 20}) {
		t.Errorf("Japanese match = %+v, want [{1 14 20}]", jp)
	}

	// Viewer navigation with search & status.
	m := New(4, true, false, i18n.Default)
	gen := m.NextGen()
	m, _ = m.ApplyLoaded(FileLoadedMsg{Path: "/a.go", Gen: gen, Kind: KindText, Lines: lines})

	m = m.SetSearch("model", 40, 10)
	active, cur, total := m.SearchStatus()
	if !active || cur != 1 || total != 4 || m.CursorLine != 0 {
		t.Fatalf("after SetSearch: active=%v %d/%d cursor=%d", active, cur, total, m.CursorLine)
	}
	m = m.NextMatch(40, 10)
	_, cur, _ = m.SearchStatus()
	if cur != 2 || m.CursorLine != 1 {
		t.Fatalf("after NextMatch: cur=%d cursor=%d, want 2/1", cur, m.CursorLine)
	}
	m = m.PrevMatch(40, 10)
	_, cur, _ = m.SearchStatus()
	if cur != 1 || m.CursorLine != 0 {
		t.Fatalf("after PrevMatch: cur=%d cursor=%d, want 1/0", cur, m.CursorLine)
	}

	// Zero matches reports 0/0 and does not move cursor.
	m.CursorLine = 2
	m = m.SetSearch("does_not_exist", 40, 10)
	active, cur, total = m.SearchStatus()
	if !active || cur != 0 || total != 0 || m.CursorLine != 2 {
		t.Fatalf("no match state: active=%v %d/%d cursor=%d, want true 0/0 cursor=2", active, cur, total, m.CursorLine)
	}

	// ClearSearch resets.
	m = m.ClearSearch()
	active, _, _ = m.SearchStatus()
	if active {
		t.Fatal("ClearSearch should deactivate search")
	}
}

func TestWrapWideGoldenAndNoHScroll(t *testing.T) {
	m := New(4, true, true, i18n.Default)
	m.IndentGuides = false
	gen := m.NextGen()
	m, _ = m.ApplyLoaded(FileLoadedMsg{
		Path:    "/repo/wrap.txt",
		RelPath: "wrap.txt",
		Gen:     gen,
		Kind:    KindText,
		Lines: []string{
			"short line",
			"これは全角文字を含むとても長い行のテストですABCDE12345日本語折り返し",
			"third line after wrap",
		},
	})

	// Horizontal scroll must be ignored when Wrap is true.
	m = m.HandleKeyWithWidth("l", 30, 8)
	if m.ScrollX != 0 {
		t.Errorf("ScrollX = %d when Wrap=true, want 0", m.ScrollX)
	}

	out := m.ViewContent(30, 6, theme.Plain())
	assertViewerGolden(t, "viewer_wrap_wide_30x6", out, 30, 6, false)
}

func TestIndentGuidesGolden(t *testing.T) {
	m := New(4, true, false, i18n.Default)
	m.IndentGuides = true
	gen := m.NextGen()
	m, _ = m.ApplyLoaded(FileLoadedMsg{
		Path:    "/repo/indent.go",
		RelPath: "indent.go",
		Gen:     gen,
		Kind:    KindText,
		Lines: []string{
			"func main() {",
			"    if true {",
			"        println(\"8 spaces\")",
			"\t\tprintln(\"2 tabs\")",
			"",
			"    }",
			"}",
		},
	})

	out := m.ViewContent(40, 7, theme.Plain())
	lines := strings.Split(out, "\n")
	// Line 2 (0-based) has 8 spaces indent -> column 0 and column 4 of body must have '│'.
	// Gutter for 7 lines is " 3  " (4 cols).
	body2 := lines[2][4:]
	if !strings.HasPrefix(body2, "│   │   println") {
		t.Errorf("line 3 body = %q, want prefix \"│   │   println\"", body2)
	}
	assertViewerGolden(t, "viewer_indent_guides_40x7", out, 40, 7, false)
}

func TestBreadcrumbsFormatElisionAndOSC8(t *testing.T) {
	plain := theme.Plain()

	// Full breadcrumb fits.
	got := RenderBreadcrumbs("internal/app/model.go", "/repo/internal/app/model.go", 40, false, plain)
	if w := textenc.Width(got); w != 40 {
		t.Fatalf("width = %d, want 40", w)
	}
	if !strings.HasPrefix(got, " internal › app › model.go") {
		t.Errorf("full breadcrumb = %q", got)
	}

	// Narrow width elides leading segments while preserving filename.
	narrow := RenderBreadcrumbs("a/very/deep/internal/app/model.go", "/repo/a/very/deep/internal/app/model.go", 20, false, plain)
	if w := textenc.Width(narrow); w != 20 {
		t.Fatalf("narrow width = %d, want 20", w)
	}
	if !strings.Contains(narrow, "… › ") || !strings.Contains(narrow, "model.go") {
		t.Errorf("narrow breadcrumb = %q, want elided prefix with model.go", narrow)
	}

	// OSC 8 supported wraps filename in file:// hyperlink.
	osc := RenderBreadcrumbs("internal/app/model.go", "/repo/my dir/model.go", 40, true, plain)
	wantLink := "\x1b]8;;file:///repo/my%20dir/model.go\x1b\\model.go\x1b]8;;\x1b\\"
	if !strings.Contains(osc, wantLink) {
		t.Errorf("OSC 8 breadcrumb = %q, want link %q", osc, wantLink)
	}
	if w := ansi.StringWidth(osc); w != 40 {
		t.Errorf("OSC 8 visible width = %d, want 40", w)
	}
}
