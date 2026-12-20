package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func initTestRepo(t *testing.T, withCommit bool) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	runGitTest(t, dir, "init", "-b", "main")
	if withCommit {
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("initial\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGitTest(t, dir, "add", "a.txt")
		runGitTest(t, dir, "commit", "-m", "init")
	}
	return dir
}

func runGitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}

func TestWriteQueueSerialExecutionAndConcurrentReads(t *testing.T) {
	repo := initTestRepo(t, true)
	runner := NewRunner(nil)

	var refreshCount atomic.Int32
	q := NewWriteQueue(runner, func() {
		refreshCount.Add(1)
	})
	defer q.Close()

	if q.Timeout != 30*time.Second {
		t.Fatalf("default timeout = %v, want 30s", q.Timeout)
	}

	var mu sync.Mutex
	var events []string
	var active atomic.Int32
	var maxConcurrent atomic.Int32
	writeStarted := make(chan struct{})
	releaseFirst := make(chan struct{})

	makeStep := func(name string, waitGate bool, returnErr error) WriteRequest {
		return WriteRequest{
			Kind:  OpStage,
			Paths: []string{name},
			CustomFn: func(ctx context.Context) error {
				cur := active.Add(1)
				for {
					prev := maxConcurrent.Load()
					if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
						break
					}
				}
				mu.Lock()
				events = append(events, "start:"+name)
				mu.Unlock()

				if waitGate {
					close(writeStarted)
					<-releaseFirst
				} else {
					time.Sleep(15 * time.Millisecond)
				}

				mu.Lock()
				events = append(events, "end:"+name)
				mu.Unlock()
				active.Add(-1)
				return returnErr
			},
		}
	}

	ch1 := q.Enqueue(makeStep("first", true, nil))
	ch2 := q.Enqueue(makeStep("second", false, errors.New("boom")))
	ch3 := q.Enqueue(makeStep("third", false, nil))

	// Wait until the first write is actively executing in the single worker.
	<-writeStarted

	// While write #1 is blocked, a read command MUST run concurrently and finish.
	readDone := make(chan StatusMsg, 1)
	go func() {
		readDone <- FetchStatus(context.Background(), runner, repo, UntrackedAll, 5000, 1)
	}()

	select {
	case st := <-readDone:
		if st.Err != nil {
			t.Fatalf("concurrent read failed: %v", st.Err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("concurrent read was blocked by running write")
	}

	// Release the first write and collect all three OpDoneMsg results.
	close(releaseFirst)
	r1 := <-ch1
	r2 := <-ch2
	r3 := <-ch3

	if maxConcurrent.Load() != 1 {
		t.Fatalf("max concurrent writes = %d, want 1", maxConcurrent.Load())
	}
	wantEvents := []string{
		"start:first", "end:first",
		"start:second", "end:second",
		"start:third", "end:third",
	}
	mu.Lock()
	gotEvents := append([]string(nil), events...)
	mu.Unlock()
	if !reflect.DeepEqual(gotEvents, wantEvents) {
		t.Fatalf("execution order = %v, want %v", gotEvents, wantEvents)
	}

	if r1.Err != nil || !r1.StatusRefreshRequest || !reflect.DeepEqual(r1.Paths, []string{"first"}) {
		t.Errorf("unexpected r1: %+v", r1)
	}
	if r2.Err == nil || !r2.StatusRefreshRequest {
		t.Errorf("unexpected r2 (expected error + status refresh): %+v", r2)
	}
	if r3.Err != nil || !r3.StatusRefreshRequest {
		t.Errorf("unexpected r3: %+v", r3)
	}
	if got := refreshCount.Load(); got != 3 {
		t.Errorf("OnStatusRefresh count = %d, want 3 (both success and failure)", got)
	}
}

func TestWriteQueueTimeout(t *testing.T) {
	q := NewWriteQueue(NewRunner(nil), nil)
	q.Timeout = 40 * time.Millisecond
	defer q.Close()

	ch := q.Enqueue(WriteRequest{
		Kind: OpCustom,
		CustomFn: func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		},
	})
	res := <-ch
	if !errors.Is(res.Err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", res.Err)
	}
}

func TestIndexLockDetectionAndRetries(t *testing.T) {
	// Unit check of IsIndexLockError.
	if !IsIndexLockError(&GitError{Stderr: "fatal: Unable to create '/repo/.git/index.lock': File exists.\n"}) {
		t.Fatal("expected IsIndexLockError to return true for index.lock + File exists")
	}
	if IsIndexLockError(&GitError{Stderr: "fatal: pathspec 'foo' did not match any files"}) {
		t.Fatal("expected IsIndexLockError to return false for unrelated error")
	}

	// Integration 1: persistent index.lock fails after 3 retries at 200ms intervals.
	t.Run("persistent_lock_fails_with_guidance", func(t *testing.T) {
		repo := initTestRepo(t, true)
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("modified\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		lockPath := filepath.Join(repo, ".git", "index.lock")
		if err := os.WriteFile(lockPath, []byte("locked"), 0o644); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(lockPath)

		q := NewWriteQueue(NewRunner(nil), nil)
		defer q.Close()

		start := time.Now()
		res := <-q.Enqueue(WriteRequest{
			Kind:     OpStage,
			RepoRoot: repo,
			Paths:    []string{"a.txt"},
		})
		elapsed := time.Since(start)

		if res.Err == nil {
			t.Fatal("expected error when index.lock persists")
		}
		if !IsIndexLockError(res.Err) {
			t.Fatalf("expected IndexLockError, got %T: %v", res.Err, res.Err)
		}
		toast, full := FormatError(res.Err)
		if toast != IndexLockToastMessage {
			t.Errorf("toast = %q, want %q", toast, IndexLockToastMessage)
		}
		if !strings.Contains(full, "index.lock") {
			t.Errorf("full detail should preserve stderr mentioning index.lock, got %q", full)
		}
		// 3 retries * 200ms = 600ms minimum.
		if elapsed < 550*time.Millisecond {
			t.Errorf("elapsed = %v, expected >= 550ms for 3x200ms retries", elapsed)
		}
	})

	// Integration 2: lock removed after 100ms succeeds on retry.
	t.Run("lock_released_after_100ms_succeeds", func(t *testing.T) {
		repo := initTestRepo(t, true)
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("modified\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		lockPath := filepath.Join(repo, ".git", "index.lock")
		if err := os.WriteFile(lockPath, []byte("locked"), 0o644); err != nil {
			t.Fatal(err)
		}

		go func() {
			time.Sleep(100 * time.Millisecond)
			_ = os.Remove(lockPath)
		}()

		q := NewWriteQueue(NewRunner(nil), nil)
		defer q.Close()

		res := <-q.Enqueue(WriteRequest{
			Kind:     OpStage,
			RepoRoot: repo,
			Paths:    []string{"a.txt"},
		})
		if res.Err != nil {
			t.Fatalf("expected retry to succeed after lock removal, got %v", res.Err)
		}

		st := FetchStatus(context.Background(), NewRunner(nil), repo, UntrackedAll, 5000, 1)
		if st.Err != nil {
			t.Fatal(st.Err)
		}
		if len(st.Derived.StagedChanges) != 1 || st.Derived.StagedChanges[0].Path != "a.txt" {
			t.Fatalf("expected a.txt to be staged, got staged=%+v changes=%+v", st.Derived.StagedChanges, st.Derived.Changes)
		}
	})
}

func TestWriteCommandBuildersAndBatching(t *testing.T) {
	if got := StageArgs([]string{"a.go", "-weird.go"}); !reflect.DeepEqual(got, []string{"add", "--", "a.go", "-weird.go"}) {
		t.Errorf("StageArgs = %v", got)
	}
	if got := UnstageArgs(true, []string{"a.go"}); !reflect.DeepEqual(got, []string{"restore", "--staged", "--", "a.go"}) {
		t.Errorf("UnstageArgs(true) = %v", got)
	}
	if got := UnstageArgs(false, []string{"a.go"}); !reflect.DeepEqual(got, []string{"rm", "--cached", "--", "a.go"}) {
		t.Errorf("UnstageArgs(false) = %v", got)
	}
	if got := RestoreWorktreeArgs([]string{"a.go"}); !reflect.DeepEqual(got, []string{"restore", "--worktree", "--", "a.go"}) {
		t.Errorf("RestoreWorktreeArgs = %v", got)
	}
	if DefaultWriteBatchSize != 500 {
		t.Errorf("DefaultWriteBatchSize = %d, want 500", DefaultWriteBatchSize)
	}
}

func TestWriteOpsBeforeInitialCommitAndWithBatching(t *testing.T) {
	// 1. Before initial commit (no HEAD): stage then unstage via git rm --cached.
	t.Run("before_initial_commit", func(t *testing.T) {
		repo := initTestRepo(t, false)
		runner := NewRunner(nil)
		q := NewWriteQueue(runner, nil)
		defer q.Close()

		filePath := filepath.Join(repo, "first.txt")
		if err := os.WriteFile(filePath, []byte("hello initial\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		// Stage
		res := <-q.Enqueue(WriteRequest{Kind: OpStage, RepoRoot: repo, Paths: []string{"first.txt"}})
		if res.Err != nil {
			t.Fatalf("stage failed: %v", res.Err)
		}
		st := FetchStatus(context.Background(), runner, repo, UntrackedAll, 5000, 1)
		if len(st.Derived.StagedChanges) != 1 || !st.Derived.Branch.IsInitial() {
			t.Fatalf("expected staged file on initial branch, got branch=%+v staged=%+v", st.Derived.Branch, st.Derived.StagedChanges)
		}

		// Unstage using cached BranchInfo (OID == "(initial)")
		branch := st.Derived.Branch
		res = <-q.Enqueue(WriteRequest{Kind: OpUnstage, RepoRoot: repo, Paths: []string{"first.txt"}, Branch: &branch})
		if res.Err != nil {
			t.Fatalf("unstage (cached branch) failed: %v", res.Err)
		}
		st = FetchStatus(context.Background(), runner, repo, UntrackedAll, 5000, 2)
		if len(st.Derived.StagedChanges) != 0 || len(st.Derived.Changes) != 1 || !st.Derived.Changes[0].Untracked {
			t.Fatalf("expected file to return to untracked, got staged=%+v changes=%+v", st.Derived.StagedChanges, st.Derived.Changes)
		}
		body, err := os.ReadFile(filePath)
		if err != nil || string(body) != "hello initial\n" {
			t.Fatalf("worktree content lost after unstage: err=%v body=%q", err, string(body))
		}

		// Stage again and unstage with Branch == nil (fallback to rev-parse --verify -q HEAD).
		res = <-q.Enqueue(WriteRequest{Kind: OpStage, RepoRoot: repo, Paths: []string{"first.txt"}})
		if res.Err != nil {
			t.Fatalf("second stage failed: %v", res.Err)
		}
		res = <-q.Enqueue(WriteRequest{Kind: OpUnstage, RepoRoot: repo, Paths: []string{"first.txt"}, Branch: nil})
		if res.Err != nil {
			t.Fatalf("unstage (rev-parse fallback) failed: %v", res.Err)
		}
		st = FetchStatus(context.Background(), runner, repo, UntrackedAll, 5000, 3)
		if len(st.Derived.StagedChanges) != 0 || len(st.Derived.Changes) != 1 {
			t.Fatalf("expected untracked after rev-parse fallback unstage, got staged=%+v changes=%+v", st.Derived.StagedChanges, st.Derived.Changes)
		}
	})

	// 2. Normal repo: stage, unstage, restore worktree, chunked execution & error aggregation.
	t.Run("normal_repo_and_chunking", func(t *testing.T) {
		repo := initTestRepo(t, true)
		runner := NewRunner(nil)
		q := NewWriteQueue(runner, nil)
		q.BatchSize = 2
		defer q.Close()

		var paths []string
		for i := 0; i < 5; i++ {
			name := fmt.Sprintf("f%d.txt", i)
			if err := os.WriteFile(filepath.Join(repo, name), []byte(name+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, name)
		}

		// Stage 5 files with BatchSize=2 (3 git invocations).
		res := <-q.Enqueue(WriteRequest{Kind: OpStage, RepoRoot: repo, Paths: paths})
		if res.Err != nil {
			t.Fatalf("chunked stage failed: %v", res.Err)
		}
		st := FetchStatus(context.Background(), runner, repo, UntrackedAll, 5000, 1)
		if len(st.Derived.StagedChanges) != 5 {
			t.Fatalf("staged count = %d, want 5", len(st.Derived.StagedChanges))
		}

		// Unstage all 5 in chunks.
		branch := st.Derived.Branch
		res = <-q.Enqueue(WriteRequest{Kind: OpUnstage, RepoRoot: repo, Paths: paths, Branch: &branch})
		if res.Err != nil {
			t.Fatalf("chunked unstage failed: %v", res.Err)
		}
		st = FetchStatus(context.Background(), runner, repo, UntrackedAll, 5000, 2)
		if len(st.Derived.StagedChanges) != 0 {
			t.Fatalf("expected 0 staged after unstage, got %d", len(st.Derived.StagedChanges))
		}

		// Restore worktree on tracked modified file.
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("dirty\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		res = <-q.Enqueue(WriteRequest{Kind: OpDiscardTracked, RepoRoot: repo, Paths: []string{"a.txt"}})
		if res.Err != nil {
			t.Fatalf("restore worktree failed: %v", res.Err)
		}
		gotBody, err := os.ReadFile(filepath.Join(repo, "a.txt"))
		if err != nil || string(gotBody) != "initial\n" {
			t.Fatalf("a.txt after restore = %q (err=%v), want initial", string(gotBody), err)
		}

		// Error aggregation across chunks: 2 nonexistent paths in separate chunks.
		res = <-q.Enqueue(WriteRequest{
			Kind:     OpStage,
			RepoRoot: repo,
			Paths:    []string{"missing1.txt", "f0.txt", "missing2.txt"},
		})
		if res.Err == nil {
			t.Fatal("expected aggregated error for missing paths")
		}
		if !strings.Contains(res.Err.Error(), "missing1.txt") || !strings.Contains(res.Err.Error(), "missing2.txt") {
			t.Errorf("expected both chunk errors in aggregated error, got: %v", res.Err)
		}
	})
}
