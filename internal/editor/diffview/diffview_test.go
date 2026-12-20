package diffview

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/theme"
)

func TestParseFixtures(t *testing.T) {
	t.Run("binary", func(t *testing.T) {
		raw := "diff --git a/logo.png b/logo.png\nindex 1111111..2222222 100644\nBinary files a/logo.png and b/logo.png differ\n"
		pd := Parse([]byte(raw))
		if pd.Kind != DiffBinary {
			t.Fatalf("Kind = %v, want DiffBinary", pd.Kind)
		}
	})

	t.Run("rename_only", func(t *testing.T) {
		raw := "diff --git a/old.go b/new.go\nsimilarity index 100%\nrename from old.go\nrename to new.go\n"
		pd := Parse([]byte(raw))
		if pd.Kind != DiffRenameOnly || pd.OldName != "old.go" || pd.NewName != "new.go" {
			t.Fatalf("unexpected rename-only parse: %+v", pd)
		}
	})

	t.Run("deleted_file", func(t *testing.T) {
		raw := "diff --git a/gone.txt b/gone.txt\ndeleted file mode 100644\nindex 1111111..0000000\n--- a/gone.txt\n+++ /dev/null\n@@ -1,3 +0,0 @@\n-one\n-two\n-three\n"
		pd := Parse([]byte(raw))
		if pd.Kind != DiffHunks || !pd.IsDeleted || pd.DeletedCount != 3 || pd.AddedCount != 0 {
			t.Fatalf("unexpected deleted parse: %+v", pd)
		}
	})

	t.Run("submodule", func(t *testing.T) {
		raw := "diff --git a/sub b/sub\nindex 1111111..2222222 160000\n--- a/sub\n+++ b/sub\n@@ -1 +1 @@\n-Subproject commit 1111111111111111111111111111111111111111\n+Subproject commit 2222222222222222222222222222222222222222\n"
		pd := Parse([]byte(raw))
		if pd.Kind != DiffHunks || !pd.IsSubmodule || pd.AddedCount != 1 || pd.DeletedCount != 1 {
			t.Fatalf("unexpected submodule parse: %+v", pd)
		}
	})

	t.Run("untracked_dev_null", func(t *testing.T) {
		raw := "diff --git a/dev/null b/notes.md\nnew file mode 100644\nindex 0000000..1234567\n--- /dev/null\n+++ b/notes.md\n@@ -0,0 +1,5 @@\n+line 1\n+line 2\n+line 3\n+line 4\n+line 5\n"
		pd := Parse([]byte(raw))
		if pd.Kind != DiffHunks || !pd.IsNew || pd.AddedCount != 5 || pd.DeletedCount != 0 {
			t.Fatalf("unexpected untracked parse: %+v", pd)
		}
	})

	t.Run("invalid_utf8_and_control_chars", func(t *testing.T) {
		// Shift_JIS bytes (invalid UTF-8) + ESC sequence
		var buf bytes.Buffer
		buf.WriteString("diff --git a/sjis.txt b/sjis.txt\n--- a/sjis.txt\n+++ b/sjis.txt\n@@ -1 +1 @@\n-old\n+")
		buf.Write([]byte{0x82, 0xA0, 0x1B, '[', '3', '1', 'm', 'x', '\n'})
		pd := Parse(buf.Bytes())
		if pd.Kind != DiffHunks || len(pd.Hunks) != 1 || len(pd.Hunks[0].Lines) != 2 {
			t.Fatalf("unexpected parse: %+v", pd)
		}
		addedText := pd.Hunks[0].Lines[1].Text
		if !strings.ContainsRune(addedText, '\uFFFD') {
			t.Errorf("expected invalid UTF-8 replaced with U+FFFD, got %q", addedText)
		}
		m := New(git.DiffSpec{Path: "sjis.txt"}, "/repo/sjis.txt", "sjis.txt", 4, false, i18n.New("ja"))
		m = m.ApplyDiff(buf.Bytes(), nil, "", false)
		rendered := m.ViewContent(60, 6, theme.Plain())
		if strings.ContainsRune(rendered, 0x1b) {
			t.Fatalf("rendered diff contains raw ESC sequence: %q", rendered)
		}
		if !strings.Contains(rendered, "␛[31m") {
			t.Errorf("expected sanitized ESC symbol in rendered diff:\n%s", rendered)
		}
	})

	t.Run("truncate_over_20000_lines", func(t *testing.T) {
		var buf bytes.Buffer
		buf.WriteString("diff --git a/big.txt b/big.txt\nnew file mode 100644\n--- /dev/null\n+++ b/big.txt\n")
		fmt.Fprintf(&buf, "@@ -0,0 +1,%d @@\n", MaxDiffLines+500)
		for i := 0; i < MaxDiffLines+500; i++ {
			fmt.Fprintf(&buf, "+line %d\n", i+1)
		}
		pd := Parse(buf.Bytes())
		if !pd.Truncated {
			t.Fatalf("expected Truncated=true")
		}
		if pd.AddedCount != MaxDiffLines {
			t.Errorf("AddedCount = %d, want %d", pd.AddedCount, MaxDiffLines)
		}
	})
}

func TestUnifiedRenderingHunksColorAndExternalLine(t *testing.T) {
	raw := `diff --git a/model.go b/model.go
index 1111111..2222222 100644
--- a/model.go
+++ b/model.go
@@ -8,5 +8,5 @@ package app
 	a := 1
 	b := 2
-	return a
+	return a + b
 }
 // end
@@ -98,3 +98,4 @@ func helper() {
 	x := 10
-	y := 20
+	y := 30
+	z := 40
 	return x + y
`
	cat := i18n.New("ja")
	spec := git.DiffSpec{Path: "model.go", ContextLines: 3}
	m := New(spec, "/repo/model.go", "model.go", 4, false, cat)
	m = m.ApplyDiff([]byte(raw), nil, "", false)
	if m.Parsed.Kind != DiffHunks {
		t.Fatalf("Parsed.Kind = %v, err = %v", m.Parsed.Kind, m.Parsed.Err)
	}

	// Plain rendering check
	plain := m.ViewContent(70, 15, theme.Plain())
	for _, want := range []string{
		"model.go (Working Tree)",
		"+3 -2",
		"  10     - ",
		"      10 + ",
		"⋯ 85 行 ⋯",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain diff missing %q:\n%s", want, plain)
		}
	}

	// Colored rendering check: must contain syntax fg AND diff bg (#223926 = 34;57;38, #4A2927 = 74;41;39)
	colored := m.ViewContent(70, 15, theme.Dark(true))
	if !strings.Contains(colored, "\x1b[") {
		t.Fatalf("expected ANSI escape sequences in colored diff")
	}
	// Check both add bg (34;57;38) and delete bg (74;41;39) appear in output.
	if !strings.Contains(colored, "48;2;34;57;38") {
		t.Errorf("expected diff add background color (34;57;38) in colored output")
	}
	if !strings.Contains(colored, "48;2;74;41;39") {
		t.Errorf("expected diff delete background color (74;41;39) in colored output")
	}
	// Verify syntax segments were generated for Go keywords like "return"
	foundKeywordSeg := false
	for _, r := range m.Rows {
		for _, seg := range r.Segments {
			if strings.Contains(seg.Text, "return") && seg.Fg != nil {
				foundKeywordSeg = true
			}
		}
	}
	if !foundKeywordSeg {
		t.Errorf("expected foreground syntax highlighting on Go keyword 'return'")
	}

	// ExternalEditorLine:
	// Row 2 is deleted line (old 10, new 0) -> must resolve to next new line (new 10)!
	m.CursorRow = 2
	if got := m.ExternalEditorLine(); got != 10 {
		t.Errorf("ExternalEditorLine on deleted row = %d, want 10", got)
	}
	// Row 3 is added line (new 10) -> 10
	m.CursorRow = 3
	if got := m.ExternalEditorLine(); got != 10 {
		t.Errorf("ExternalEditorLine on added row = %d, want 10", got)
	}

	// GotoNewLine(100) jumps to new line 100
	m = m.GotoNewLine(100, 15)
	if m.Rows[m.CursorRow].NewLine != 100 {
		t.Errorf("GotoNewLine(100) landed on NewLine=%d", m.Rows[m.CursorRow].NewLine)
	}

	// Search & NextMatch
	m = m.SetSearch("return", 15)
	active, cur, total := m.SearchStatus()
	if !active || total < 2 || cur < 1 {
		t.Errorf("SearchStatus = (%v, %d, %d), want active with >=2 matches", active, cur, total)
	}

	// Hunk scroll restoration on reload:
	// Scroll to second hunk (starts near NewStart=98), reload slightly shifted diff -> stays on second hunk!
	for i, r := range m.Rows {
		if r.HunkIdx == 1 {
			m.ScrollY = i
			m.CursorRow = i
			break
		}
	}
	raw2 := strings.Replace(raw, "@@ -98,3 +98,4 @@", "@@ -98,3 +100,4 @@", 1)
	m = m.ApplyDiff([]byte(raw2), nil, "", false)
	if m.Rows[m.ScrollY].HunkIdx != 1 {
		t.Errorf("after reload, ScrollY=%d landed on hunk %d, want hunk 1", m.ScrollY, m.Rows[m.ScrollY].HunkIdx)
	}

	// Empty diff after revert -> shows "差分はありません"
	m = m.ApplyDiff(nil, nil, "", false)
	if m.Parsed.Kind != DiffNoChanges {
		t.Errorf("empty diff Kind = %v, want DiffNoChanges", m.Parsed.Kind)
	}
	noChangeOut := m.ViewContent(60, 5, theme.Plain())
	if !strings.Contains(noChangeOut, "差分はありません") {
		t.Errorf("expected no-changes notice, got:\n%s", noChangeOut)
	}
}
