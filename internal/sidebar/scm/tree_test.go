package scm

import (
	"strings"
	"testing"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/theme"
)

func sampleMultiFileStatus() git.DerivedStatus {
	return git.DerivedStatus{
		Branch: git.BranchInfo{Head: "main", OID: "1234567890"},
		MergeChanges: []git.SCMItem{
			{Section: git.SectionMerge, Path: "conflict.go", NFCPath: "conflict.go", Status: git.StatusConflict},
		},
		StagedChanges: []git.SCMItem{
			{Section: git.SectionStaged, Path: "cmd/codeview/main.go", NFCPath: "cmd/codeview/main.go", Status: git.StatusModified, Staged: true},
		},
		Changes: []git.SCMItem{
			{Section: git.SectionChanges, Path: "internal/app/model.go", NFCPath: "internal/app/model.go", Status: git.StatusModified},
			{Section: git.SectionChanges, Path: "internal/git/diff.go", NFCPath: "internal/git/diff.go", Status: git.StatusModified},
			{Section: git.SectionChanges, Path: "README.md", NFCPath: "README.md", Status: git.StatusUntracked, Untracked: true},
		},
	}
}

func TestSCMTreeViewCompactFoldersAndCollapsePersistence(t *testing.T) {
	cat := i18n.New("ja")
	m := New(cat)
	m.SetRepoState(git.RepoReady)
	st := sampleMultiFileStatus()
	m.SetStatus(st, 20)

	// Toggle to tree mode via 't'.
	m, _ = m.HandleKey("t", 20)
	if m.ViewMode != ViewModeTree {
		t.Fatalf("ViewMode = %q, want tree", m.ViewMode)
	}

	// Verify compact folder in StagedChanges: cmd/codeview (single child chain).
	var foundCompact bool
	var foundInternal, foundApp, foundGit bool
	for _, r := range m.Rows {
		if r.Kind == RowFolder && r.Section == git.SectionStaged && r.FolderLabel == "cmd/codeview" && r.FolderPath == "cmd/codeview" {
			foundCompact = true
		}
		if r.Kind == RowFolder && r.Section == git.SectionChanges {
			switch r.FolderLabel {
			case "internal":
				foundInternal = true
				if len(r.Items) != 2 {
					t.Errorf("internal folder items = %d, want 2", len(r.Items))
				}
			case "app":
				foundApp = true
			case "git":
				foundGit = true
			}
		}
	}
	if !foundCompact {
		t.Fatalf("expected compact folder 'cmd/codeview' in StagedChanges, rows=%+v", m.Rows)
	}
	if !foundInternal || !foundApp || !foundGit {
		t.Fatalf("expected internal -> app & git folders in Changes, rows=%+v", m.Rows)
	}

	// Move to 'internal' folder in Changes and collapse with 'h'.
	internalIdx := -1
	for i, r := range m.Rows {
		if r.Kind == RowFolder && r.Section == git.SectionChanges && r.FolderPath == "internal" {
			internalIdx = i
			break
		}
	}
	if internalIdx < 0 {
		t.Fatal("internal folder row not found")
	}
	m.Cursor = internalIdx
	m, _ = m.HandleKey("h", 20)
	if !m.CollapsedFolders[FolderCollapseKey(git.SectionChanges, "internal")] {
		t.Fatal("expected internal folder to be collapsed after 'h'")
	}

	// Status refresh MUST preserve folder collapsed state.
	m.SetStatus(st, 20)
	if !m.CollapsedFolders[FolderCollapseKey(git.SectionChanges, "internal")] {
		t.Fatal("folder collapsed state lost across SetStatus")
	}
	for _, r := range m.Rows {
		if r.Section == git.SectionChanges && r.Kind == RowFolder && (r.FolderLabel == "app" || r.FolderLabel == "git") {
			t.Errorf("child folder %q should stay hidden while internal is collapsed", r.FolderLabel)
		}
	}

	// Stage on collapsed folder 'internal' targets all 2 descendant files in Changes.
	m, act := m.HandleKey("+", 20)
	if act.Kind != ActionStage || len(act.Items) != 2 {
		t.Fatalf("stage on internal folder = %+v, want ActionStage with 2 items", act)
	}

	// Expand with 'l' and verify children reappear.
	m, _ = m.HandleKey("l", 20)
	if m.CollapsedFolders[FolderCollapseKey(git.SectionChanges, "internal")] {
		t.Fatal("expected internal folder to expand after 'l'")
	}

	// Click toggle icon in header row to return to list mode.
	icons := theme.Icons("ascii")
	hl := m.headerButtonsLayout(34, icons)
	m, _ = m.HandleClick(hl.toggleX, 0, 34, 20, icons)
	if m.ViewMode != ViewModeList {
		t.Fatalf("clicking header view toggle should switch back to list, got %q", m.ViewMode)
	}
}

func TestSCMSectionHeaderActionsAndDiscardGuard(t *testing.T) {
	cat := i18n.New("ja")
	icons := theme.Icons("ascii")
	m := New(cat)
	m.SetRepoState(git.RepoReady)
	m.SetStatus(sampleMultiFileStatus(), 20)

	view := m.View(42, 16, true, false, theme.Plain(), icons)
	lines := strings.Split(view, "\n")

	// Find section header rows in rendered view.
	var mergeLine, stagedLine, changesLine string
	for _, l := range lines {
		if strings.Contains(l, "マージの変更") {
			mergeLine = l
		}
		if strings.Contains(l, "ステージされている変更") {
			stagedLine = l
		}
		if strings.Contains(l, "v 変更") {
			changesLine = l
		}
	}
	if strings.Contains(mergeLine, "(discard)") || strings.Contains(mergeLine, "(-)") {
		t.Errorf("Merge Changes header must not show (discard) or (-): %q", mergeLine)
	}
	if !strings.Contains(stagedLine, "(-)") || strings.Contains(stagedLine, "(discard)") {
		t.Errorf("Staged Changes header should show (-) and not (discard): %q", stagedLine)
	}
	if !strings.Contains(changesLine, " 3 (+) (discard)") {
		t.Errorf("Changes header should show count, (+), and (discard): %q", changesLine)
	}

	// Click (-) on Staged Changes header.
	stagedRowIdx := -1
	changesRowIdx := -1
	for i, r := range m.Rows {
		if r.Kind == RowSectionHeader && r.Section == git.SectionStaged {
			stagedRowIdx = i
		}
		if r.Kind == RowSectionHeader && r.Section == git.SectionChanges {
			changesRowIdx = i
		}
	}
	_, sHits := sectionHeaderActionHits(git.SectionStaged, 42)
	_, act := m.HandleClick(sHits[0].startX, 2+stagedRowIdx, 42, 14, icons)
	if act.Kind != ActionUnstage || !act.All || len(act.Items) != 1 {
		t.Fatalf("clicking (-) = %+v, want ActionUnstage All", act)
	}

	// Click (+) and (discard) on Changes header.
	_, cHits := sectionHeaderActionHits(git.SectionChanges, 42)
	_, act = m.HandleClick(cHits[0].startX, 2+changesRowIdx, 42, 14, icons)
	if act.Kind != ActionStage || !act.All || len(act.Items) != 3 {
		t.Fatalf("clicking (+) = %+v, want ActionStage All (3 items)", act)
	}
	_, act = m.HandleClick(cHits[1].startX, 2+changesRowIdx, 42, 14, icons)
	if act.Kind != ActionDiscard || !act.All || len(act.Items) != 3 {
		t.Fatalf("clicking (discard) = %+v, want ActionDiscard All (3 items)", act)
	}

	// Pressing 'd' on Staged Changes item emits ActionDiscardBlocked.
	m.Cursor = stagedRowIdx + 1
	_, act = m.HandleKey("d", 14)
	if act.Kind != ActionDiscardBlocked || act.Section != git.SectionStaged {
		t.Fatalf("'d' on staged item = %+v, want ActionDiscardBlocked(SectionStaged)", act)
	}

	// Pressing 'd' on Merge Changes item emits ActionDiscardBlocked.
	m.Cursor = 1 // conflict.go under Merge Changes
	_, act = m.HandleKey("d", 14)
	if act.Kind != ActionDiscardBlocked || act.Section != git.SectionMerge {
		t.Fatalf("'d' on merge item = %+v, want ActionDiscardBlocked(SectionMerge)", act)
	}
}
