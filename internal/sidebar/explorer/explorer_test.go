package explorer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/fstree"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/theme"
)

func setupTestExplorer(t *testing.T) (Model, string) {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"dirA", "dirA/sub"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{".hidden", "a.go", "b.go", "dirA/sub/deep.go"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tree := fstree.New(root, fstree.Options{
		Exclude:        []string{".git", ".DS_Store"},
		ShowHidden:     true,
		CompactFolders: true,
		Sort:           fstree.SortDefault,
	})
	m := New(tree, true, "", i18n.Default)
	msg := tree.LoadRootCmd()().(fstree.DirLoadedMsg)
	m, _ = m.ApplyDirLoaded(msg, 20)
	return m, root
}

func TestExplorerKeyOperations(t *testing.T) {
	m, root := setupTestExplorer(t)
	// Initial rows: [dirA, .hidden, a.go, b.go]
	if len(m.Tree.Visible) != 4 {
		t.Fatalf("visible = %d, want 4", len(m.Tree.Visible))
	}

	// j moves down to .hidden (file) -> triggers auto-preview debounce
	var act Action
	m, _, act = m.HandleKey("j", 20)
	if m.Cursor != 1 || act.Kind != ActionPreviewDebounce || act.Path != filepath.Join(root, ".hidden") {
		t.Fatalf("after j: cursor=%d act=%+v", m.Cursor, act)
	}

	// G jumps to end (b.go), g jumps to start (dirA)
	m, _, act = m.HandleKey("G", 20)
	if m.Cursor != 3 || act.Path != filepath.Join(root, "b.go") {
		t.Fatalf("after G: cursor=%d act=%+v", m.Cursor, act)
	}
	m, _, _ = m.HandleKey("g", 20)
	if m.Cursor != 0 {
		t.Fatalf("after g: cursor=%d, want 0", m.Cursor)
	}

	// l expands dirA -> loads dirA -> compacts dirA/sub
	var teaCmd tea.Cmd
	m, teaCmd, _ = m.HandleKey("l", 20)
	if teaCmd == nil {
		t.Fatal("expanding dirA should return async load cmd")
	}
	m, _ = m.ApplyDirLoaded(teaCmd().(fstree.DirLoadedMsg), 20)
	// Now dirA/sub is compacted and leaf (sub) is not yet expanded; press l again to expand sub
	m, teaCmd, _ = m.HandleKey("l", 20)
	if teaCmd == nil {
		t.Fatal("expanding compacted dirA/sub should load sub")
	}
	m, _ = m.ApplyDirLoaded(teaCmd().(fstree.DirLoadedMsg), 20)

	// Now dirA/sub is expanded; pressing l moves to first child (deep.go)
	m, _, act = m.HandleKey("l", 20)
	if m.Cursor != 1 || m.Tree.Visible[1].Label != "deep.go" {
		t.Fatalf("l on expanded dir should move to first child: cursor=%d row=%+v", m.Cursor, m.Tree.Visible[m.Cursor])
	}
	if act.Kind != ActionPreviewDebounce {
		t.Fatalf("moving to deep.go should trigger auto-preview, got %+v", act)
	}

	// h on file moves to parent folder (dirA/sub at index 0)
	m, _, _ = m.HandleKey("h", 20)
	if m.Cursor != 0 {
		t.Fatalf("h on file should move to parent, cursor=%d", m.Cursor)
	}

	// h on expanded folder collapses it
	m, _, _ = m.HandleKey("h", 20)
	if m.Tree.Visible[0].Expanded() {
		t.Fatalf("h on expanded folder should collapse it")
	}

	// . toggles hidden files
	m, _, _ = m.HandleKey(".", 20)
	for _, r := range m.Tree.Visible {
		if r.Label == ".hidden" {
			t.Fatal(". should hide dotfiles")
		}
	}
	m, _, _ = m.HandleKey(".", 20)

	// Enter on file opens and requests editor focus
	m, _, _ = m.HandleKey("G", 20)
	m, _, act = m.HandleKey("enter", 20)
	if act.Kind != ActionOpenFile || act.Path != filepath.Join(root, "b.go") {
		t.Fatalf("enter on file: act=%+v", act)
	}

	// Space on file previews without moving focus
	m, _, act = m.HandleKey("space", 20)
	if act.Kind != ActionPreviewNow || act.Path != filepath.Join(root, "b.go") {
		t.Fatalf("space on file: act=%+v", act)
	}

	// / starts filter
	m, _, act = m.HandleKey("/", 20)
	if act.Kind != ActionStartFilter {
		t.Fatalf("/ should emit ActionStartFilter, got %+v", act)
	}
}

func TestExplorerMouseOperations(t *testing.T) {
	m, root := setupTestExplorer(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	m.Now = func() time.Time { return now }
	icons := theme.Icons("ascii")

	// Click folder row (localY=2 -> index 0 = dirA) expands it.
	var teaCmd tea.Cmd
	m, teaCmd, _ = m.HandleClick(4, 2, 30, 20, icons)
	if teaCmd == nil {
		t.Fatal("clicking collapsed folder should return load cmd")
	}
	m, _ = m.ApplyDirLoaded(teaCmd().(fstree.DirLoadedMsg), 20)

	// Single click file row (localY=4 -> index 2 = a.go) previews.
	var act Action
	m, _, act = m.HandleClick(4, 4, 30, 20, icons)
	if act.Kind != ActionPreviewNow || act.Path != filepath.Join(root, "a.go") {
		t.Fatalf("single click on file: act=%+v", act)
	}

	// Double click within 400ms opens file and focuses editor.
	now = now.Add(150 * time.Millisecond)
	m, _, act = m.HandleClick(4, 4, 30, 20, icons)
	if act.Kind != ActionOpenFile || act.Path != filepath.Join(root, "a.go") {
		t.Fatalf("double click on file: act=%+v", act)
	}

	// Click header collapse-all icon.
	cx, _, rx, _ := headerActionLayout(30, icons)
	m, _, _ = m.HandleClick(cx, 0, 30, 20, icons)
	if m.Tree.Visible[0].Expanded() {
		t.Fatal("clicking collapse-all icon should collapse all folders")
	}

	// Click header refresh icon.
	m, _, act = m.HandleClick(rx, 0, 30, 20, icons)
	if act.Kind != ActionReload {
		t.Fatalf("clicking refresh icon: act=%+v, want ActionReload", act)
	}
}

func TestExplorerEmptyRootDisplay(t *testing.T) {
	root := t.TempDir()
	tree := fstree.New(root, fstree.Options{ShowHidden: true, CompactFolders: true})
	m := New(tree, true, "", i18n.Default)
	m, _ = m.ApplyDirLoaded(tree.LoadRootCmd()().(fstree.DirLoadedMsg), 10)

	out := m.View(30, 10, true, false, "", theme.Plain(), theme.Icons("ascii"))
	if !strings.Contains(out, "フォルダーは空です") {
		t.Errorf("empty root view should contain フォルダーは空です, got:\n%s", out)
	}
}
