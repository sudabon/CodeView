package highlight

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestMatchLexer(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		content  string
		wantNil  bool
		wantLang string
	}{
		{
			name:     "go extension",
			filename: "internal/app/model.go",
			content:  "package app\n",
			wantLang: "Go",
		},
		{
			name:     "typescript extension",
			filename: "index.ts",
			content:  "const x: number = 1;\n",
			wantLang: "TypeScript",
		},
		{
			name:     "python extension",
			filename: "script.py",
			content:  "def f(): pass\n",
			wantLang: "Python",
		},
		{
			name:     "markdown extension",
			filename: "README.md",
			content:  "# Title\n",
			wantLang: "markdown",
		},
		{
			name:     "yaml extension",
			filename: "config.yaml",
			content:  "key: value\n",
			wantLang: "YAML",
		},
		{
			name:     "Makefile exact name",
			filename: "Makefile",
			content:  "all:\n\techo hi\n",
			wantLang: "Makefile",
		},
		{
			name:     "python shebang without extension",
			filename: "mytool",
			content:  "#!/usr/bin/env python3\nimport sys\nprint(sys.argv)\n",
			wantLang: "Python",
		},
		{
			name:     "undecidable plain text",
			filename: "notes_without_ext",
			content:  "just some ordinary plain words\nnothing special here\n",
			wantNil:  true,
			wantLang: PlainTextLanguage,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := MatchLexer(tc.filename, tc.content)
			if tc.wantNil {
				if l != nil {
					t.Fatalf("MatchLexer(%q) = %v (%s), want nil", tc.filename, l, LanguageName(l))
				}
				if got := LanguageName(l); got != PlainTextLanguage {
					t.Fatalf("LanguageName(nil) = %q, want %q", got, PlainTextLanguage)
				}
				return
			}
			if l == nil {
				t.Fatalf("MatchLexer(%q) = nil, want %q", tc.filename, tc.wantLang)
			}
			if got := LanguageName(l); !strings.EqualFold(got, tc.wantLang) {
				t.Errorf("LanguageName = %q, want %q", got, tc.wantLang)
			}
		})
	}
}

func TestResolveStyle(t *testing.T) {
	// Empty dark -> github-dark, no fallback
	st, name, fb := ResolveStyle("", false)
	if st == nil || name != DefaultDarkStyle || fb {
		t.Fatalf("empty dark: name=%q fb=%v, want %q false", name, fb, DefaultDarkStyle)
	}

	// Empty light -> github, no fallback
	st, name, fb = ResolveStyle("", true)
	if st == nil || name != DefaultLightStyle || fb {
		t.Fatalf("empty light: name=%q fb=%v, want %q false", name, fb, DefaultLightStyle)
	}

	// Explicit valid style -> used without fallback
	st, name, fb = ResolveStyle("monokai", false)
	if st == nil || name != "monokai" || fb {
		t.Fatalf("monokai: name=%q fb=%v, want monokai false", name, fb)
	}

	// Invalid style -> falls back to theme default with fallback=true
	st, name, fb = ResolveStyle("no-such-style", false)
	if st == nil || name != DefaultDarkStyle || !fb {
		t.Fatalf("invalid dark: name=%q fb=%v, want %q true", name, fb, DefaultDarkStyle)
	}
	st, name, fb = ResolveStyle("no-such-style", true)
	if st == nil || name != DefaultLightStyle || !fb {
		t.Fatalf("invalid light: name=%q fb=%v, want %q true", name, fb, DefaultLightStyle)
	}
}

func TestHighlightMultilineTokens(t *testing.T) {
	t.Run("go block comment and raw string", func(t *testing.T) {
		lines := []string{
			"package main",
			"/* line 1 of comment",
			"   line 2 of comment",
			"   line 3 of comment */",
			"const s = `raw line 1",
			"raw line 2`",
			"func main() {}",
		}
		res, fb := HighlightLines("main.go", lines, "", false)
		if fb {
			t.Fatal("unexpected style fallback")
		}
		if res.Language != "Go" {
			t.Fatalf("Language = %q, want Go", res.Language)
		}
		if len(res.Lines) != len(lines) {
			t.Fatalf("len(res.Lines) = %d, want %d", len(res.Lines), len(lines))
		}
		// Reconstruct each line from segments and verify lossless text and presence of color.
		for i, wantLine := range lines {
			var sb strings.Builder
			hasFg := false
			for _, seg := range res.Lines[i] {
				sb.WriteString(seg.Text)
				if seg.Fg != nil {
					hasFg = true
				}
			}
			if sb.String() != wantLine {
				t.Errorf("line %d text = %q, want %q", i, sb.String(), wantLine)
			}
			if !hasFg {
				t.Errorf("line %d (%q) expected foreground color on at least one segment", i, wantLine)
			}
		}
		// All three lines of the block comment should carry identical foreground color.
		c1 := res.Lines[1][0].Fg
		c2 := res.Lines[2][0].Fg
		c3 := res.Lines[3][0].Fg
		if !sameColor(c1, c2) || !sameColor(c2, c3) {
			t.Errorf("multiline block comment colors differ across lines: %v, %v, %v", c1, c2, c3)
		}
	})

	t.Run("bash heredoc", func(t *testing.T) {
		lines := []string{
			"#!/usr/bin/env bash",
			"cat <<EOF",
			"hello heredoc line 1",
			"hello heredoc line 2",
			"EOF",
			"echo done",
		}
		res, _ := HighlightLines("run.sh", lines, "", false)
		if len(res.Lines) != len(lines) {
			t.Fatalf("len(res.Lines) = %d, want %d", len(res.Lines), len(lines))
		}
		for i, wantLine := range lines {
			var sb strings.Builder
			for _, seg := range res.Lines[i] {
				sb.WriteString(seg.Text)
			}
			if sb.String() != wantLine {
				t.Errorf("line %d text = %q, want %q", i, sb.String(), wantLine)
			}
		}
	})
}

func TestLRUCacheEvictionAndAsyncCmd(t *testing.T) {
	c := NewCache(20)
	baseTime := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	keys := make([]Key, 21)
	for i := 0; i < 21; i++ {
		keys[i] = NewKey(fmt.Sprintf("/repo/f%02d.go", i), int64(100+i), baseTime, DefaultDarkStyle)
	}

	// Fill 0..19 (20 items).
	for i := 0; i < 20; i++ {
		c.Put(keys[i], Result{Language: "Go"})
	}
	if c.Len() != 20 {
		t.Fatalf("Len = %d, want 20", c.Len())
	}

	// Access key 0 so key 1 becomes the least recently used.
	if _, ok := c.Get(keys[0]); !ok {
		t.Fatal("expected hit for keys[0]")
	}

	// Insert key 20 -> key 1 must be evicted, key 0 must stay.
	c.Put(keys[20], Result{Language: "Go"})
	if c.Len() != 20 {
		t.Fatalf("Len after eviction = %d, want 20", c.Len())
	}
	if _, ok := c.Get(keys[1]); ok {
		t.Fatal("expected keys[1] to be evicted")
	}
	if _, ok := c.Get(keys[0]); !ok {
		t.Fatal("expected keys[0] to remain cached after recent access")
	}

	// Modified size or modtime produces a cache miss.
	modKey := NewKey(keys[0].Path, keys[0].Size+1, baseTime, DefaultDarkStyle)
	if _, ok := c.Get(modKey); ok {
		t.Fatal("expected cache miss when file size changed")
	}
	timeKey := NewKey(keys[0].Path, keys[0].Size, baseTime.Add(time.Second), DefaultDarkStyle)
	if _, ok := c.Get(timeKey); ok {
		t.Fatal("expected cache miss when modtime changed")
	}

	// Async Cmd returns DoneMsg with matching key.
	cmd := Cmd(keys[0], "f00.go", []string{"package main", "func main() {}"}, "", false)
	msg := cmd()
	done, ok := msg.(DoneMsg)
	if !ok {
		t.Fatalf("Cmd returned %T, want DoneMsg", msg)
	}
	if done.Key != keys[0] {
		t.Errorf("DoneMsg.Key = %+v, want %+v", done.Key, keys[0])
	}
	if done.Language != "Go" || len(done.Lines) != 2 {
		t.Errorf("DoneMsg unexpected result: lang=%q lines=%d", done.Language, len(done.Lines))
	}
}

func TestExceedsMaxSize(t *testing.T) {
	if ExceedsMaxSize(2*1024*1024, 2) {
		t.Error("exact 2MB should not exceed 2MB limit")
	}
	if !ExceedsMaxSize(2*1024*1024+1, 2) {
		t.Error("2MB+1 should exceed 2MB limit")
	}
}

func generateGoLines(n int) []string {
	lines := make([]string, 0, n)
	lines = append(lines, "package bench", "", `import "fmt"`, "")
	for i := 0; len(lines) < n; i++ {
		lines = append(lines,
			fmt.Sprintf("// Compute%d computes a sample value.", i),
			fmt.Sprintf("func Compute%d(x int, label string) (int, error) {", i),
			"\tif x < 0 {",
			"\t\treturn 0, fmt.Errorf(\"negative: %d\", x)",
			"\t}",
			"\ttotal := x * 2 + len(label)",
			"\treturn total, nil",
			"}",
			"",
		)
	}
	return lines[:n]
}

func TestHighlight5000LinesGoUnder100ms(t *testing.T) {
	lines := generateGoLines(5000)
	// Warm up chroma lexer/style initialization once.
	_, _ = HighlightLines("warm.go", []string{"package warm"}, "", false)

	start := time.Now()
	res, _ := HighlightLines("big.go", lines, "", false)
	elapsed := time.Since(start)
	if len(res.Lines) != 5000 {
		t.Fatalf("len(res.Lines) = %d, want 5000", len(res.Lines))
	}
	t.Logf("5000 lines Go highlight took %v", elapsed)
	if elapsed > 100*time.Millisecond {
		t.Errorf("5000 lines Go highlight took %v, want <= 100ms", elapsed)
	}
}

func BenchmarkHighlight5000LinesGo(b *testing.B) {
	lines := generateGoLines(5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, _ := HighlightLines("big.go", lines, "", false)
		if len(res.Lines) != 5000 {
			b.Fatalf("unexpected line count %d", len(res.Lines))
		}
	}
}
