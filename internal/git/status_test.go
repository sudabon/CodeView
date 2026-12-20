package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func readPorcelainFixture(t *testing.T, name string) []byte {
	t.Helper()
	p := filepath.Join("..", "..", "testdata", "porcelain", name)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read fixture %s: %v", p, err)
	}
	return data
}

func TestParsePorcelainV2Fixtures(t *testing.T) {
	t.Run("basic_and_spaces", func(t *testing.T) {
		ps := ParsePorcelainV2(readPorcelainFixture(t, "basic_and_spaces.z"))
		if ps.Branch.Head != "main" || !ps.Branch.HasUpstream || ps.Branch.Upstream != "origin/main" {
			t.Fatalf("unexpected branch: %+v", ps.Branch)
		}
		if ps.Branch.Ahead != 2 || ps.Branch.Behind != 1 {
			t.Errorf("ahead/behind = +%d -%d, want +2 -1", ps.Branch.Ahead, ps.Branch.Behind)
		}
		if len(ps.Entries) != 4 {
			t.Fatalf("entries len = %d, want 4", len(ps.Entries))
		}
		if ps.Entries[0].Path != "資料/会議 メモ.md" || ps.Entries[0].XY != ".M" || ps.Entries[0].HeadHash != "1111111" || ps.Entries[0].IndexHash != "2222222" {
			t.Errorf("entry 0 = %+v", ps.Entries[0])
		}
		if ps.Entries[1].XY != "AM" || ps.Entries[1].Path != "internal/git/diff.go" {
			t.Errorf("entry 1 = %+v", ps.Entries[1])
		}
		if ps.Entries[2].XY != ".D" || ps.Entries[2].Path != "old file.txt" {
			t.Errorf("entry 2 = %+v", ps.Entries[2])
		}
		if ps.Entries[3].Kind != EntryUntracked || ps.Entries[3].Path != "notes.md" {
			t.Errorf("entry 3 = %+v", ps.Entries[3])
		}
	})

	t.Run("nfd_japanese", func(t *testing.T) {
		ps := ParsePorcelainV2(readPorcelainFixture(t, "nfd_japanese.z"))
		if len(ps.Entries) != 1 {
			t.Fatalf("entries len = %d, want 1", len(ps.Entries))
		}
		e := ps.Entries[0]
		wantNFC := "資料/がっこう/メモ_ば.txt"
		if e.NFCPath != wantNFC {
			t.Errorf("NFCPath = %q, want %q", e.NFCPath, wantNFC)
		}
		if e.Path != norm.NFD.String(wantNFC) {
			t.Errorf("raw Path was modified: got %x, want NFD %x", []byte(e.Path), []byte(norm.NFD.String(wantNFC)))
		}
	})

	t.Run("rename_copy", func(t *testing.T) {
		ps := ParsePorcelainV2(readPorcelainFixture(t, "rename_copy.z"))
		if len(ps.Entries) != 2 {
			t.Fatalf("entries len = %d, want 2", len(ps.Entries))
		}
		if ps.Entries[0].Kind != EntryRenameCopy || ps.Entries[0].Path != "internal/new name.go" || ps.Entries[0].OldPath != "internal/old name.go" {
			t.Errorf("rename entry 0 = %+v", ps.Entries[0])
		}
		if ps.Entries[1].XY != "RM" || ps.Entries[1].Path != "b.go" || ps.Entries[1].OldPath != "a.go" {
			t.Errorf("rename entry 1 = %+v", ps.Entries[1])
		}
	})

	t.Run("conflict", func(t *testing.T) {
		ps := ParsePorcelainV2(readPorcelainFixture(t, "conflict.z"))
		if len(ps.Entries) != 1 || ps.Entries[0].Kind != EntryUnmerged || ps.Entries[0].XY != "UU" || ps.Entries[0].Path != "internal/api/service.go" {
			t.Fatalf("unexpected conflict entry: %+v", ps.Entries)
		}
	})

	t.Run("submodule", func(t *testing.T) {
		ps := ParsePorcelainV2(readPorcelainFixture(t, "submodule.z"))
		if len(ps.Entries) != 1 || !ps.Entries[0].IsSubmodule() || ps.Entries[0].Path != "third_party/lib" {
			t.Fatalf("unexpected submodule entry: %+v", ps.Entries)
		}
	})

	t.Run("initial_no_head", func(t *testing.T) {
		ps := ParsePorcelainV2(readPorcelainFixture(t, "initial_no_head.z"))
		if !ps.Branch.IsInitial() || ps.Branch.Head != "main" || ps.Branch.HasUpstream {
			t.Fatalf("unexpected initial branch: %+v", ps.Branch)
		}
		if len(ps.Entries) != 2 {
			t.Fatalf("entries len = %d, want 2", len(ps.Entries))
		}
	})

	t.Run("detached_head", func(t *testing.T) {
		ps := ParsePorcelainV2(readPorcelainFixture(t, "detached_head.z"))
		if !ps.Branch.IsDetached() || ps.Branch.DisplayName() != "0123456" {
			t.Fatalf("unexpected detached branch: %+v (display=%q)", ps.Branch, ps.Branch.DisplayName())
		}
	})

	t.Run("no_upstream", func(t *testing.T) {
		ps := ParsePorcelainV2(readPorcelainFixture(t, "no_upstream.z"))
		if ps.Branch.HasUpstream || ps.Branch.Head != "feature/local-only" {
			t.Fatalf("unexpected no_upstream branch: %+v", ps.Branch)
		}
		if len(ps.Entries) != 2 {
			t.Fatalf("entries len = %d, want 2", len(ps.Entries))
		}
		if !ps.Entries[0].IsDirEntry || ps.Entries[0].NFCPath != "untracked_dir" {
			t.Errorf("untracked dir entry = %+v", ps.Entries[0])
		}
		if ps.Entries[1].Kind != EntryIgnored || ps.Entries[1].NFCPath != "dist/app.js" {
			t.Errorf("ignored entry = %+v", ps.Entries[1])
		}
	})
}

func TestStatusSchedulerSingleFlightDirtyAndStaleDiscard(t *testing.T) {
	sched := NewStatusScheduler()

	// Initial request starts immediately with seq=1.
	seq1, start := sched.Request()
	if !start || seq1 != 1 {
		t.Fatalf("first Request = (%d, %v), want (1, true)", seq1, start)
	}
	if !sched.Running() {
		t.Fatal("expected Running()=true")
	}

	// 5 requests while running: none should start a concurrent run.
	for i := 0; i < 5; i++ {
		s, ok := sched.Request()
		if ok || s != 0 {
			t.Fatalf("in-flight Request #%d = (%d, %v), want (0, false)", i+1, s, ok)
		}
	}

	// Completing run 1 triggers exactly ONE rerun with seq=2.
	seq2, rerun := sched.Finish()
	if !rerun || seq2 != 2 {
		t.Fatalf("Finish after 5 dirty requests = (%d, %v), want (2, true)", seq2, rerun)
	}

	// Completing run 2 without further requests stops running (no second rerun).
	seq3, rerun2 := sched.Finish()
	if rerun2 || seq3 != 0 {
		t.Fatalf("second Finish = (%d, %v), want (0, false)", seq3, rerun2)
	}
	if sched.Running() {
		t.Fatal("expected Running()=false")
	}

	// Stale result discard: accept seq=2, then seq=1 must be rejected.
	if !sched.Accept(2) {
		t.Fatal("expected Accept(2) == true")
	}
	if sched.Accept(1) {
		t.Fatal("expected Accept(1) == false (stale)")
	}
	if sched.Accept(2) {
		t.Fatal("expected duplicate Accept(2) == false")
	}
	if !sched.Accept(3) {
		t.Fatal("expected Accept(3) == true")
	}
}

func TestBuildDerivedPriorityAndPropagation(t *testing.T) {
	tests := []struct {
		name           string
		entries        []Entry
		wantFileStatus map[string]FileStatus
		wantDirStatus  map[string]FileStatus
		wantMerge      int
		wantStaged     int
		wantChanges    int
	}{
		{
			name: "worktree priority over index (AM -> M)",
			entries: []Entry{
				{Kind: EntryOrdinary, XY: "AM", X: 'A', Y: 'M', Path: "internal/git/diff.go", NFCPath: "internal/git/diff.go"},
			},
			wantFileStatus: map[string]FileStatus{"internal/git/diff.go": StatusModified},
			wantDirStatus: map[string]FileStatus{
				"internal/git": StatusModified,
				"internal":     StatusModified,
			},
			wantStaged:  1,
			wantChanges: 1,
		},
		{
			name: "priority: conflict > modified > added > untracked > ignored",
			entries: []Entry{
				{Kind: EntryIgnored, XY: "!!", X: '!', Y: '!', Path: "a/ign.log", NFCPath: "a/ign.log"},
				{Kind: EntryUntracked, XY: "??", X: '?', Y: '?', Path: "a/untracked.txt", NFCPath: "a/untracked.txt"},
				{Kind: EntryOrdinary, XY: "A.", X: 'A', Y: '.', Path: "a/b/added.go", NFCPath: "a/b/added.go"},
				{Kind: EntryOrdinary, XY: ".M", X: '.', Y: 'M', Path: "a/b/c/mod.go", NFCPath: "a/b/c/mod.go"},
				{Kind: EntryUnmerged, XY: "UU", X: 'U', Y: 'U', Path: "a/b/c/d/conf.go", NFCPath: "a/b/c/d/conf.go"},
			},
			wantFileStatus: map[string]FileStatus{
				"a/ign.log":       StatusIgnored,
				"a/untracked.txt": StatusUntracked,
				"a/b/added.go":    StatusAdded,
				"a/b/c/mod.go":    StatusModified,
				"a/b/c/d/conf.go": StatusConflict,
			},
			wantDirStatus: map[string]FileStatus{
				"a/b/c/d": StatusConflict,
				"a/b/c":   StatusConflict,
				"a/b":     StatusConflict,
				"a":       StatusConflict,
			},
			wantMerge:   1,
			wantStaged:  1,
			wantChanges: 2, // mod.go + untracked.txt
		},
		{
			name: "priority: deleted/modified > added/untracked/renamed > ignored",
			entries: []Entry{
				{Kind: EntryIgnored, XY: "!!", X: '!', Y: '!', Path: "pkg/x/ign", NFCPath: "pkg/x/ign"},
				{Kind: EntryRenameCopy, XY: "R.", X: 'R', Y: '.', Path: "pkg/x/new.go", OldPath: "pkg/x/old.go", NFCPath: "pkg/x/new.go", NFCOldPath: "pkg/x/old.go"},
				{Kind: EntryOrdinary, XY: ".D", X: '.', Y: 'D', Path: "pkg/y/gone.go", NFCPath: "pkg/y/gone.go"},
			},
			wantDirStatus: map[string]FileStatus{
				"pkg/x": StatusRenamed,
				"pkg/y": StatusDeleted,
				"pkg":   StatusDeleted,
			},
			wantStaged:  1,
			wantChanges: 1,
		},
		{
			name: "untracked directory entry from --untracked-files=normal",
			entries: []Entry{
				{Kind: EntryUntracked, XY: "??", X: '?', Y: '?', Path: "build/gen/", NFCPath: "build/gen", IsDirEntry: true},
			},
			wantFileStatus: map[string]FileStatus{"build/gen": StatusUntracked},
			wantDirStatus: map[string]FileStatus{
				"build/gen": StatusUntracked,
				"build":     StatusUntracked,
			},
			wantChanges: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := BuildDerived(ParsedStatus{Entries: tc.entries})
			for p, want := range tc.wantFileStatus {
				if got := d.FileStatuses[p]; got != want {
					t.Errorf("FileStatuses[%q] = %v, want %v", p, got, want)
				}
			}
			for p, want := range tc.wantDirStatus {
				if got := d.DirStatuses[p]; got != want {
					t.Errorf("DirStatuses[%q] = %v, want %v", p, got, want)
				}
			}
			if len(d.MergeChanges) != tc.wantMerge || len(d.StagedChanges) != tc.wantStaged || len(d.Changes) != tc.wantChanges {
				t.Errorf("sections (merge=%d staged=%d changes=%d), want (%d %d %d)",
					len(d.MergeChanges), len(d.StagedChanges), len(d.Changes),
					tc.wantMerge, tc.wantStaged, tc.wantChanges)
			}
		})
	}
}

func TestUntrackedLimitFallbackIntegration(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	repo := t.TempDir()
	runRealGit(t, repo, "init")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runRealGit(t, repo, "add", "README.md")
	runRealGit(t, repo, "commit", "-m", "init")

	// Create 10,000 untracked files across 10 directories (1,000 per dir) per Task 2.3.
	const numDirs = 10
	const perDir = 1000
	for d := 0; d < numDirs; d++ {
		dir := filepath.Join(repo, fmt.Sprintf("bulk_%02d", d))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for f := 0; f < perDir; f++ {
			p := filepath.Join(dir, fmt.Sprintf("f_%04d.txt", f))
			if err := os.WriteFile(p, nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	runner := NewRunner(nil)
	msg := FetchStatus(context.Background(), runner, repo, UntrackedAll, DefaultUntrackedLimit, 1)
	if msg.Err != nil {
		t.Fatalf("FetchStatus failed: %v", msg.Err)
	}
	if !msg.UntrackedCollapsed {
		t.Fatalf("expected UntrackedCollapsed=true when 10,000 > %d untracked files", DefaultUntrackedLimit)
	}
	// With --untracked-files=normal, the 10 directories are collapsed into 10 directory entries.
	if len(msg.Derived.Changes) != numDirs {
		t.Errorf("collapsed Changes len = %d, want %d", len(msg.Derived.Changes), numDirs)
	}
	if msg.Derived.DirStatuses["bulk_00"] != StatusUntracked {
		t.Errorf("expected DirStatuses[bulk_00] = StatusUntracked, got %v", msg.Derived.DirStatuses["bulk_00"])
	}

	// Also verify scm.untracked = "no" returns zero untracked files.
	msgNo := FetchStatus(context.Background(), runner, repo, UntrackedNo, DefaultUntrackedLimit, 2)
	if msgNo.Err != nil {
		t.Fatalf("FetchStatus(no) failed: %v", msgNo.Err)
	}
	if len(msgNo.Derived.Changes) != 0 {
		t.Errorf("UntrackedNo expected 0 changes, got %d", len(msgNo.Derived.Changes))
	}
}

func TestRealRepoStatusToDerivedIntegration(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	runner := NewRunner(nil)

	// 1. Before initial commit (no HEAD)
	t.Run("before_initial_commit", func(t *testing.T) {
		repo := t.TempDir()
		runRealGit(t, repo, "init", "-b", "main")
		if err := os.WriteFile(filepath.Join(repo, "staged.go"), []byte("package a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "untracked.txt"), []byte("hi\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runRealGit(t, repo, "add", "staged.go")

		msg := FetchStatus(context.Background(), runner, repo, UntrackedAll, DefaultUntrackedLimit, 1)
		if msg.Err != nil {
			t.Fatalf("FetchStatus error: %v", msg.Err)
		}
		if !msg.Parsed.Branch.IsInitial() || msg.Parsed.Branch.Head != "main" {
			t.Errorf("branch = %+v", msg.Parsed.Branch)
		}
		if len(msg.Derived.StagedChanges) != 1 || msg.Derived.StagedChanges[0].Status != StatusAdded {
			t.Errorf("StagedChanges = %+v", msg.Derived.StagedChanges)
		}
		if len(msg.Derived.Changes) != 1 || msg.Derived.Changes[0].Status != StatusUntracked {
			t.Errorf("Changes = %+v", msg.Derived.Changes)
		}
	})

	// 2. Staged + modified, rename, untracked, and merge conflict
	t.Run("staged_modified_rename_conflict_untracked", func(t *testing.T) {
		repo := t.TempDir()
		runRealGit(t, repo, "init", "-b", "main")
		for name, body := range map[string]string{
			"both.go":     "line1\n",
			"old_name.go": "package rename\nfunc KeepMe() int { return 42 }\n",
			"conflict.go": "base\n",
		} {
			if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		runRealGit(t, repo, "add", ".")
		runRealGit(t, repo, "commit", "-m", "base")

		// Create a conflicting branch.
		runRealGit(t, repo, "checkout", "-b", "side")
		if err := os.WriteFile(filepath.Join(repo, "conflict.go"), []byte("side version\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runRealGit(t, repo, "add", "conflict.go")
		runRealGit(t, repo, "commit", "-m", "side")

		runRealGit(t, repo, "checkout", "main")
		if err := os.WriteFile(filepath.Join(repo, "conflict.go"), []byte("main version\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runRealGit(t, repo, "add", "conflict.go")
		runRealGit(t, repo, "commit", "-m", "main")

		// Trigger merge conflict (expected to exit non-zero).
		mergeCmd := exec.Command("git", "merge", "side")
		mergeCmd.Dir = repo
		mergeCmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		_ = mergeCmd.Run()

		// Staged + worktree modified
		if err := os.WriteFile(filepath.Join(repo, "both.go"), []byte("staged change\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runRealGit(t, repo, "add", "both.go")
		if err := os.WriteFile(filepath.Join(repo, "both.go"), []byte("worktree change\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		// Staged rename
		runRealGit(t, repo, "mv", "old_name.go", "new_name.go")

		// Untracked
		if err := os.WriteFile(filepath.Join(repo, "fresh.txt"), []byte("new\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		msg := FetchStatus(context.Background(), runner, repo, UntrackedAll, DefaultUntrackedLimit, 1)
		if msg.Err != nil {
			t.Fatalf("FetchStatus error: %v", msg.Err)
		}

		d := msg.Derived
		if len(d.MergeChanges) != 1 || d.MergeChanges[0].NFCPath != "conflict.go" {
			t.Errorf("MergeChanges = %+v, want [conflict.go]", d.MergeChanges)
		}
		if d.FileStatuses["conflict.go"] != StatusConflict {
			t.Errorf("FileStatuses[conflict.go] = %v, want StatusConflict", d.FileStatuses["conflict.go"])
		}
		if d.FileStatuses["both.go"] != StatusModified {
			t.Errorf("FileStatuses[both.go] = %v, want StatusModified", d.FileStatuses["both.go"])
		}
		if d.FileStatuses["new_name.go"] != StatusRenamed {
			t.Errorf("FileStatuses[new_name.go] = %v, want StatusRenamed", d.FileStatuses["new_name.go"])
		}
		if d.FileStatuses["fresh.txt"] != StatusUntracked {
			t.Errorf("FileStatuses[fresh.txt] = %v, want StatusUntracked", d.FileStatuses["fresh.txt"])
		}

		// Check staged section contains both.go (M) and new_name.go <- old_name.go (R)
		foundBothStaged, foundRename := false, false
		for _, it := range d.StagedChanges {
			if it.NFCPath == "both.go" && it.Status == StatusModified {
				foundBothStaged = true
			}
			if it.NFCPath == "new_name.go" && it.NFCOldPath == "old_name.go" && it.Status == StatusRenamed {
				foundRename = true
			}
		}
		if !foundBothStaged || !foundRename {
			t.Errorf("StagedChanges = %+v, want both.go(M) and new_name.go<-old_name.go(R)", d.StagedChanges)
		}

		// Check changes section contains both.go (M) and fresh.txt (U)
		foundBothWT, foundFresh := false, false
		for _, it := range d.Changes {
			if it.NFCPath == "both.go" && it.Status == StatusModified {
				foundBothWT = true
			}
			if it.NFCPath == "fresh.txt" && it.Status == StatusUntracked {
				foundFresh = true
			}
		}
		if !foundBothWT || !foundFresh {
			t.Errorf("Changes = %+v, want both.go(M) and fresh.txt(U)", d.Changes)
		}
	})
}
