package viewer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/theme"
)

func TestDetectConflictsTwoWayAndDiff3(t *testing.T) {
	lines := []string{
		"package svc",
		"",
		"<<<<<<< HEAD",
		"const mode = \"ours\"",
		"=======",
		"const mode = \"theirs\"",
		">>>>>>> feature",
		"",
		"func run() {",
		"<<<<<<< HEAD",
		"    return 1",
		"||||||| base",
		"    return 0",
		"=======",
		"    return 2",
		">>>>>>> feature",
		"}",
	}

	an := DetectConflicts(lines)
	if !an.HasMarkers {
		t.Fatal("expected HasMarkers=true")
	}
	if len(an.Blocks) != 2 {
		t.Fatalf("blocks = %d, want 2: %+v", len(an.Blocks), an.Blocks)
	}

	b0 := an.Blocks[0]
	if b0.StartLine != 2 || b0.BaseLine != -1 || b0.SepLine != 4 || b0.EndLine != 6 {
		t.Errorf("unexpected 2-way block: %+v", b0)
	}
	b1 := an.Blocks[1]
	if b1.StartLine != 9 || b1.BaseLine != 11 || b1.SepLine != 13 || b1.EndLine != 15 {
		t.Errorf("unexpected diff3 block: %+v", b1)
	}

	wantKinds := map[int]ConflictRegionKind{
		0:  ConflictNone,
		2:  ConflictMarker,
		3:  ConflictCurrent,
		4:  ConflictMarker,
		5:  ConflictIncoming,
		6:  ConflictMarker,
		9:  ConflictMarker,
		10: ConflictCurrent,
		11: ConflictMarker,
		12: ConflictCommon,
		13: ConflictMarker,
		14: ConflictIncoming,
		15: ConflictMarker,
		16: ConflictNone,
	}
	for idx, want := range wantKinds {
		if an.LineKinds[idx] != want {
			t.Errorf("line %d (%q) kind = %v, want %v", idx, lines[idx], an.LineKinds[idx], want)
		}
	}

	// Clean file without conflict markers (even with Markdown === underline).
	clean := []string{"Title", "=======", "Body text"}
	anClean := DetectConflicts(clean)
	if anClean.HasMarkers || len(anClean.Blocks) != 0 {
		t.Errorf("expected no conflicts in clean markdown, got %+v", anClean)
	}
}

func TestViewerConflictColoringAndBlockNavigation(t *testing.T) {
	lines := []string{
		"line 0",
		"<<<<<<< HEAD",
		"ours 1",
		"||||||| base",
		"base 1",
		"=======",
		"theirs 1",
		">>>>>>> branch",
		"middle",
		"<<<<<<< HEAD",
		"ours 2",
		"=======",
		"theirs 2",
		">>>>>>> branch",
		"footer",
		"<<<<<<< HEAD",
		"ours 3",
		"=======",
		"theirs 3",
		">>>>>>> branch",
	}

	m := New(4, true, false, i18n.New("ja"))
	m.Kind = KindText
	m.Path = "/tmp/service.go"
	m.Lines = lines
	m.SetConflict(true)

	if len(m.Conflicts.Blocks) != 3 {
		t.Fatalf("blocks = %d, want 3", len(m.Conflicts.Blocks))
	}

	// Navigation with ']' and '['.
	m = m.HandleKeyWithWidth("]", 60, 10)
	if m.CursorLine != 1 {
		t.Fatalf("first ']' cursor = %d, want 1", m.CursorLine)
	}
	m = m.HandleKeyWithWidth("]", 60, 10)
	if m.CursorLine != 9 {
		t.Fatalf("second ']' cursor = %d, want 9", m.CursorLine)
	}
	m = m.HandleKeyWithWidth("]", 60, 10)
	if m.CursorLine != 15 {
		t.Fatalf("third ']' cursor = %d, want 15", m.CursorLine)
	}
	// At last block, ']' stays put.
	m = m.HandleKeyWithWidth("]", 60, 10)
	if m.CursorLine != 15 {
		t.Fatalf("']' at last block moved cursor to %d", m.CursorLine)
	}
	// '[' moves back.
	m = m.HandleKeyWithWidth("[", 60, 10)
	if m.CursorLine != 9 {
		t.Fatalf("'[' cursor = %d, want 9", m.CursorLine)
	}
	m = m.HandleKeyWithWidth("[", 60, 10)
	if m.CursorLine != 1 {
		t.Fatalf("second '[' cursor = %d, want 1", m.CursorLine)
	}
	// At first block, '[' does not move past it.
	m = m.HandleKeyWithWidth("[", 60, 10)
	if m.CursorLine != 1 {
		t.Fatalf("'[' at first block moved cursor to %d", m.CursorLine)
	}

	// Verify Dark theme produces distinct ANSI background styling for marker / current / common / incoming.
	m.CursorLine = 0
	m.ScrollY = 0
	darkRendered := m.ViewContent(60, 10, theme.Dark(true))
	rLines := strings.Split(darkRendered, "\n")
	// Lines 1 (marker), 2 (current), 4 (common), 6 (incoming) must all have ANSI color codes
	// and differ from plain line 0 styling.
	if rLines[1] == rLines[2] || !strings.Contains(rLines[2], "\x1b[") || !strings.Contains(rLines[4], "\x1b[") || !strings.Contains(rLines[6], "\x1b[") {
		t.Errorf("expected distinct ANSI backgrounds on conflict regions:\nmarker:   %q\ncurrent:  %q\ncommon:   %q\nincoming: %q", rLines[1], rLines[2], rLines[4], rLines[6])
	}
	// Verify FileHasConflictMarkers on disk.
	tmp := filepath.Join(t.TempDir(), "conflict.go")
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	has, err := FileHasConflictMarkers(tmp)
	if err != nil || !has {
		t.Fatalf("FileHasConflictMarkers = (%v, %v), want (true, nil)", has, err)
	}
	if err := os.WriteFile(tmp, []byte("package svc\nconst mode = \"resolved\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	has, err = FileHasConflictMarkers(tmp)
	if err != nil || has {
		t.Fatalf("FileHasConflictMarkers after resolve = (%v, %v), want (false, nil)", has, err)
	}
}
