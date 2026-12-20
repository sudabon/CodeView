package scm

import (
	"strings"
	"testing"
	"time"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/theme"
)

func sampleDerived() git.DerivedStatus {
	return git.BuildDerived(git.ParsedStatus{
		Branch: git.BranchInfo{
			OID:         "abcdef1234567890",
			Head:        "main",
			Upstream:    "origin/main",
			HasUpstream: true,
			Ahead:       1,
			Behind:      0,
		},
		Entries: []git.Entry{
			{Kind: git.EntryUnmerged, XY: "UU", X: 'U', Y: 'U', Path: "internal/api/service.go", NFCPath: "internal/api/service.go"},
			{Kind: git.EntryOrdinary, XY: "MM", X: 'M', Y: 'M', Path: "internal/app/model.go", NFCPath: "internal/app/model.go"},
			{Kind: git.EntryRenameCopy, XY: "R.", X: 'R', Y: '.', Path: "internal/git/new.go", OldPath: "internal/git/old.go", NFCPath: "internal/git/new.go", NFCOldPath: "internal/git/old.go"},
			{Kind: git.EntryUntracked, XY: "??", X: '?', Y: '?', Path: "notes.md", NFCPath: "notes.md"},
		},
	})
}

func TestFormatBranchLine(t *testing.T) {
	b := git.BranchInfo{OID: "0123456789abcdef", Head: "main", Upstream: "origin/main", HasUpstream: true, Ahead: 1, Behind: 0}
	if got := FormatBranchLine(b, theme.Icons("ascii")); got != "* main  +1 -0" {
		t.Errorf("ascii branch = %q, want %q", got, "* main  +1 -0")
	}
	if got := FormatBranchLine(b, theme.Icons("nerd")); !strings.Contains(got, "main  ↑1 ↓0") {
		t.Errorf("nerd branch = %q, want ↑1 ↓0", got)
	}

	// Detached HEAD
	det := git.BranchInfo{OID: "0123456789abcdef", Head: "(detached)"}
	if got := FormatBranchLine(det, theme.Icons("ascii")); got != "* 0123456" {
		t.Errorf("detached = %q, want %q", got, "* 0123456")
	}

	// No upstream -> no ahead/behind
	noUp := git.BranchInfo{OID: "0123456789abcdef", Head: "feature", HasUpstream: false}
	if got := FormatBranchLine(noUp, theme.Icons("ascii")); got != "* feature" {
		t.Errorf("no upstream = %q, want %q", got, "* feature")
	}
}

func TestSCMViewSectionsEmptyAndDisabled(t *testing.T) {
	cat := i18n.New("ja")
	icons := theme.Icons("ascii")
	th := theme.Plain()

	// Populated view
	m := New(cat)
	m.SetRepoState(git.RepoReady)
	m.SetStatus(sampleDerived(), 20)
	out := m.View(44, 15, true, false, th, icons)

	for _, want := range []string{
		"ソース管理",
		"* main  +1 -0",
		"v マージの変更",
		"service.go  internal/api",
		"v ステージされている変更",
		"model.go  internal/app",
		"new.go ← old.go  internal/git",
		"v 変更",
		"notes.md",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("SCM view missing %q:\n%s", want, out)
		}
	}

	// Empty repo view
	mEmpty := New(cat)
	mEmpty.SetRepoState(git.RepoReady)
	mEmpty.SetStatus(git.DerivedStatus{Branch: git.BranchInfo{Head: "main"}}, 10)
	outEmpty := mEmpty.View(40, 8, true, false, th, icons)
	if !strings.Contains(outEmpty, "変更はありません") {
		t.Errorf("expected empty message, got:\n%s", outEmpty)
	}

	// Disabled states
	for _, tc := range []struct {
		state git.RepoState
		want  string
	}{
		{git.RepoDisabledFlag, "git 連携は無効です"},
		{git.RepoGitNotFound, "git が見つかりません"},
		{git.RepoNotARepo, "git リポジトリではありません"},
	} {
		md := New(cat)
		md.SetRepoState(tc.state)
		o := md.View(40, 6, true, false, th, icons)
		if !strings.Contains(o, tc.want) {
			t.Errorf("state %v: expected %q in:\n%s", tc.state, tc.want, o)
		}
	}
}

func TestSCMNavigationCollapseCursorRestoreAndActions(t *testing.T) {
	cat := i18n.New("ja")
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	m := New(cat)
	m.Now = func() time.Time { return now }
	m.SetRepoState(git.RepoReady)
	m.SetStatus(sampleDerived(), 20)

	// Rows:
	// 0: Header Merge (1)
	// 1: service.go
	// 2: Header Staged (2)
	// 3: model.go (staged)
	// 4: new.go (staged)
	// 5: Header Changes (2)
	// 6: model.go (changes)
	// 7: notes.md (changes)
	if len(m.Rows) != 8 {
		t.Fatalf("rows len = %d, want 8", len(m.Rows))
	}

	// Collapse Merge section with 'h'
	m, _ = m.HandleKey("h", 20)
	if !m.Collapsed[git.SectionMerge] || len(m.Rows) != 7 {
		t.Fatalf("after h on Merge header: collapsed=%v len=%d", m.Collapsed[git.SectionMerge], len(m.Rows))
	}
	// Expand Merge section with 'l'
	m, _ = m.HandleKey("l", 20)
	if m.Collapsed[git.SectionMerge] || len(m.Rows) != 8 {
		t.Fatalf("after l on Merge header: collapsed=%v len=%d", m.Collapsed[git.SectionMerge], len(m.Rows))
	}

	// Move to notes.md (row 7) with 'G' -> triggers auto-preview debounce
	var act Action
	m, act = m.HandleKey("G", 20)
	if m.Cursor != 7 || act.Kind != ActionPreviewDebounce || act.Item.NFCPath != "notes.md" {
		t.Fatalf("after G: cursor=%d act=%+v", m.Cursor, act)
	}

	// Enter opens pinned, Space previews, 'o' opens file body
	_, act = m.HandleKey("enter", 20)
	if act.Kind != ActionOpenPinned || act.Item.NFCPath != "notes.md" {
		t.Errorf("enter act = %+v", act)
	}
	_, act = m.HandleKey("space", 20)
	if act.Kind != ActionPreviewNow || act.Item.NFCPath != "notes.md" {
		t.Errorf("space act = %+v", act)
	}
	_, act = m.HandleKey("o", 20)
	if act.Kind != ActionOpenFile || act.Item.NFCPath != "notes.md" {
		t.Errorf("o act = %+v", act)
	}

	// Status refresh: remove merge conflict (affects row indices above notes.md) -> cursor MUST stay on notes.md!
	updated := git.BuildDerived(git.ParsedStatus{
		Branch: git.BranchInfo{Head: "main"},
		Entries: []git.Entry{
			{Kind: git.EntryOrdinary, XY: "M.", X: 'M', Y: '.', Path: "a.go", NFCPath: "a.go"},
			{Kind: git.EntryUntracked, XY: "??", X: '?', Y: '?', Path: "notes.md", NFCPath: "notes.md"},
		},
	})
	m.SetStatus(updated, 20)
	it, ok := m.SelectedItem()
	if !ok || it.NFCPath != "notes.md" {
		t.Fatalf("after status refresh, cursor should stay on notes.md, got cursor=%d item=%+v ok=%v", m.Cursor, it, ok)
	}

	// Mouse click & double click on item row
	icons := theme.Icons("ascii")
	// Row 0 is header, row 1 is branch, row 2 + idx is item
	itemY := 2 + m.Cursor
	m, act = m.HandleClick(6, itemY, 40, 20, icons)
	if act.Kind != ActionPreviewNow || act.Item.NFCPath != "notes.md" {
		t.Errorf("single click act = %+v", act)
	}
	now = now.Add(100 * time.Millisecond)
	m, act = m.HandleClick(6, itemY, 40, 20, icons)
	if act.Kind != ActionOpenPinned || act.Item.NFCPath != "notes.md" {
		t.Errorf("double click act = %+v", act)
	}

	// Click refresh icon in header row
	_, act = m.HandleClick(38, 0, 40, 20, icons)
	if act.Kind != ActionReload {
		t.Errorf("click refresh icon act = %+v, want ActionReload", act)
	}
}
