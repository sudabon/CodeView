package git

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sudabon/codeview/internal/trash"
)

func TestDiscardBackupRestoreTrashAndAbortOnBackupFailure(t *testing.T) {
	fixedNow := time.Date(2026, 12, 20, 18, 45, 0, 0, time.UTC)

	t.Run("backup_tracked_skip_deleted_and_trash_untracked", func(t *testing.T) {
		repo := filepath.Join(t.TempDir(), "myrepo")
		if err := os.MkdirAll(filepath.Join(repo, "internal/app"), 0o755); err != nil {
			t.Fatal(err)
		}
		runGitTest(t, repo, "init", "-b", "main")
		if err := os.WriteFile(filepath.Join(repo, "internal/app/model.go"), []byte("original\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "deleted.txt"), []byte("was here\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGitTest(t, repo, "add", ".")
		runGitTest(t, repo, "commit", "-m", "init")

		// Modify tracked file, delete tracked file, create untracked file.
		if err := os.WriteFile(filepath.Join(repo, "internal/app/model.go"), []byte("dirty edits\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(repo, "deleted.txt")); err != nil {
			t.Fatal(err)
		}
		untrackedPath := filepath.Join(repo, "notes.md")
		if err := os.WriteFile(untrackedPath, []byte("untracked notes\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		stateHome := t.TempDir()
		var trashed []string
		mockTrash := trash.Func(func(absPath string) error {
			trashed = append(trashed, absPath)
			return os.Remove(absPath) // simulate moving to trash
		})

		q := NewWriteQueue(NewRunner(nil), nil)
		defer q.Close()

		items := []SCMItem{
			{Section: SectionChanges, Path: "internal/app/model.go", NFCPath: "internal/app/model.go", Status: StatusModified},
			{Section: SectionChanges, Path: "deleted.txt", NFCPath: "deleted.txt", Status: StatusDeleted},
			{Section: SectionChanges, Path: "notes.md", NFCPath: "notes.md", Status: StatusUntracked, Untracked: true},
		}
		res := <-q.EnqueueDiscard(DiscardRequest{
			RepoRoot:        repo,
			Items:           items,
			BackupOnDiscard: true,
			BackupOpts:      BackupOptions{RepoRoot: repo, StateHome: stateHome, Now: func() time.Time { return fixedNow }},
			Trasher:         mockTrash,
		})
		if res.Err != nil {
			t.Fatalf("discard failed: %v", res.Err)
		}

		// Verify backup contains dirty edits at exact path and preserves executable permission.
		wantBackup := filepath.Join(stateHome, "codeview", "discarded", "myrepo", "20261220-184500", "internal", "app", "model.go")
		gotBackup, err := os.ReadFile(wantBackup)
		if err != nil || string(gotBackup) != "dirty edits\n" {
			t.Fatalf("backup = %q (err=%v), want dirty edits", string(gotBackup), err)
		}
		bInfo, err := os.Stat(wantBackup)
		if err != nil || bInfo.Mode().Perm()&0o100 == 0 {
			t.Errorf("backup permissions not preserved: mode=%v err=%v", bInfo.Mode(), err)
		}
		// Deleted tracked file had nothing to back up, so it should not exist in backup dir,
		// yet it MUST be restored by git restore --worktree.
		if _, err := os.Stat(filepath.Join(res.BackupDir, "deleted.txt")); !os.IsNotExist(err) {
			t.Errorf("deleted tracked file should not have a backup copy")
		}
		if data, err := os.ReadFile(filepath.Join(repo, "deleted.txt")); err != nil || string(data) != "was here\n" {
			t.Fatalf("deleted.txt should be restored, got %q (err=%v)", string(data), err)
		}
		if data, err := os.ReadFile(filepath.Join(repo, "internal/app/model.go")); err != nil || string(data) != "original\n" {
			t.Fatalf("model.go should be restored, got %q (err=%v)", string(data), err)
		}
		if len(trashed) != 1 || trashed[0] != untrackedPath {
			t.Fatalf("trashed = %v, want [%s]", trashed, untrackedPath)
		}

		// Same-second collision avoidance: modify again and discard at identical timestamp.
		if err := os.WriteFile(filepath.Join(repo, "internal/app/model.go"), []byte("second dirty\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		res2 := <-q.EnqueueDiscard(DiscardRequest{
			RepoRoot:        repo,
			Items:           []SCMItem{{Section: SectionChanges, Path: "internal/app/model.go", Status: StatusModified}},
			BackupOnDiscard: true,
			BackupOpts:      BackupOptions{RepoRoot: repo, StateHome: stateHome, Now: func() time.Time { return fixedNow }},
			Trasher:         mockTrash,
		})
		if res2.Err != nil {
			t.Fatalf("second discard failed: %v", res2.Err)
		}
		if !strings.HasSuffix(res2.BackupDir, "20261220-184500-1") {
			t.Errorf("expected -1 collision suffix, got %q", res2.BackupDir)
		}
		gotBackup2, err := os.ReadFile(filepath.Join(res2.BackupDir, "internal", "app", "model.go"))
		if err != nil || string(gotBackup2) != "second dirty\n" {
			t.Fatalf("second backup = %q (err=%v), want second dirty", string(gotBackup2), err)
		}
	})

	t.Run("backup_failure_aborts_entire_discard", func(t *testing.T) {
		repo := initTestRepo(t, true)
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("unsaved work\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		untracked := filepath.Join(repo, "new.txt")
		if err := os.WriteFile(untracked, []byte("keep untracked\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		// Create a regular file at stateHome so MkdirAll fails cleanly (works even if running as root).
		blockingFile := filepath.Join(t.TempDir(), "not-a-dir")
		if err := os.WriteFile(blockingFile, []byte("block"), 0o644); err != nil {
			t.Fatal(err)
		}

		trashCalled := false
		mockTrash := trash.Func(func(absPath string) error {
			trashCalled = true
			return nil
		})

		q := NewWriteQueue(NewRunner(nil), nil)
		defer q.Close()

		res := <-q.EnqueueDiscard(DiscardRequest{
			RepoRoot: repo,
			Items: []SCMItem{
				{Section: SectionChanges, Path: "a.txt", Status: StatusModified},
				{Section: SectionChanges, Path: "new.txt", Status: StatusUntracked, Untracked: true},
			},
			BackupOnDiscard: true,
			BackupOpts:      BackupOptions{RepoRoot: repo, StateHome: blockingFile, Now: func() time.Time { return fixedNow }},
			Trasher:         mockTrash,
		})
		if res.Err == nil {
			t.Fatal("expected backup failure error")
		}
		var bErr *BackupError
		if !errors.As(res.Err, &bErr) {
			t.Fatalf("expected *BackupError, got %T: %v", res.Err, res.Err)
		}
		if trashCalled {
			t.Fatal("trash MUST NOT be called when backup fails")
		}
		// Both tracked and untracked files must remain untouched.
		if data, err := os.ReadFile(filepath.Join(repo, "a.txt")); err != nil || string(data) != "unsaved work\n" {
			t.Fatalf("tracked file changed despite backup abort: %q (err=%v)", string(data), err)
		}
		if data, err := os.ReadFile(untracked); err != nil || string(data) != "keep untracked\n" {
			t.Fatalf("untracked file changed despite backup abort: %q (err=%v)", string(data), err)
		}
	})

	t.Run("backup_disabled_and_trash_failure_keeps_file", func(t *testing.T) {
		repo := initTestRepo(t, true)
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("dirty\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		untracked := filepath.Join(repo, "keep.txt")
		if err := os.WriteFile(untracked, []byte("keep me\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		stateHome := t.TempDir()
		failingTrash := trash.Func(func(string) error {
			return errors.New("automation denied")
		})

		q := NewWriteQueue(NewRunner(nil), nil)
		defer q.Close()

		res := <-q.EnqueueDiscard(DiscardRequest{
			RepoRoot: repo,
			Items: []SCMItem{
				{Section: SectionChanges, Path: "a.txt", Status: StatusModified},
				{Section: SectionChanges, Path: "keep.txt", Status: StatusUntracked, Untracked: true},
			},
			BackupOnDiscard: false,
			BackupOpts:      BackupOptions{RepoRoot: repo, StateHome: stateHome},
			Trasher:         failingTrash,
		})
		if res.Err == nil || !strings.Contains(res.Err.Error(), "automation denied") {
			t.Fatalf("expected trash failure error, got %v", res.Err)
		}
		if res.BackupDir != "" {
			t.Errorf("expected no backup when BackupOnDiscard=false, got %q", res.BackupDir)
		}
		// Tracked file was restored, untracked file remained untouched (no delete fallback).
		if data, err := os.ReadFile(filepath.Join(repo, "a.txt")); err != nil || string(data) != "initial\n" {
			t.Fatalf("a.txt = %q (err=%v), want initial", string(data), err)
		}
		if data, err := os.ReadFile(untracked); err != nil || string(data) != "keep me\n" {
			t.Fatalf("untracked file must remain on trash error: %q (err=%v)", string(data), err)
		}
	})
}
