package watch

import (
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestClassifyTable(t *testing.T) {
	root := "/work/proj"
	gitDir := "/work/proj/.git"
	ctx := ClassifyContext{
		RootDir:  root,
		RepoRoot: root,
		GitDir:   gitDir,
		ExpandedDirs: map[string]bool{
			"/work/proj":              true,
			"/work/proj/internal/app": true,
		},
		OpenTabs: map[string]bool{
			"/work/proj/internal/app/model.go": true,
			"/work/proj/README.md":             true,
		},
	}

	tests := []struct {
		name           string
		paths          []string
		wantStatus     bool
		wantClearIgn   bool
		wantReloadDirs []string
		wantReloadTabs []string
	}{
		{
			name:       ".git/objects ignored",
			paths:      []string{"/work/proj/.git/objects/ab/123456"},
			wantStatus: false,
		},
		{
			name:       ".git/logs ignored",
			paths:      []string{"/work/proj/.git/logs/HEAD"},
			wantStatus: false,
		},
		{
			name:       ".git/index triggers status",
			paths:      []string{"/work/proj/.git/index"},
			wantStatus: true,
		},
		{
			name:       ".git/HEAD triggers status",
			paths:      []string{"/work/proj/.git/HEAD"},
			wantStatus: true,
		},
		{
			name:       ".git/refs/heads/main triggers status",
			paths:      []string{"/work/proj/.git/refs/heads/main"},
			wantStatus: true,
		},
		{
			name:       ".git/MERGE_HEAD triggers status",
			paths:      []string{"/work/proj/.git/MERGE_HEAD"},
			wantStatus: true,
		},
		{
			name:           ".gitignore clears ignore cache + status + reloads root",
			paths:          []string{"/work/proj/.gitignore"},
			wantStatus:     true,
			wantClearIgn:   true,
			wantReloadDirs: []string{"/work/proj"},
		},
		{
			name:         ".git/info/exclude clears ignore cache + status",
			paths:        []string{"/work/proj/.git/info/exclude"},
			wantStatus:   true,
			wantClearIgn: true,
		},
		{
			name:           "direct child of expanded dir reloads that dir",
			paths:          []string{"/work/proj/internal/app/new_file.go"},
			wantStatus:     true,
			wantReloadDirs: []string{"/work/proj/internal/app"},
		},
		{
			name:           "open tab file reloads tab + parent expanded dir + status",
			paths:          []string{"/work/proj/internal/app/model.go"},
			wantStatus:     true,
			wantReloadDirs: []string{"/work/proj/internal/app"},
			wantReloadTabs: []string{"/work/proj/internal/app/model.go"},
		},
		{
			name:       "unexpanded worktree file only triggers status",
			paths:      []string{"/work/proj/cmd/codeview/main.go"},
			wantStatus: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.paths, ctx)
			if got.StatusNeeded != tc.wantStatus {
				t.Errorf("StatusNeeded = %v, want %v", got.StatusNeeded, tc.wantStatus)
			}
			if got.ClearIgnoreCache != tc.wantClearIgn {
				t.Errorf("ClearIgnoreCache = %v, want %v", got.ClearIgnoreCache, tc.wantClearIgn)
			}
			if !reflect.DeepEqual(got.ReloadDirs, tc.wantReloadDirs) {
				t.Errorf("ReloadDirs = %v, want %v", got.ReloadDirs, tc.wantReloadDirs)
			}
			if !reflect.DeepEqual(got.ReloadTabs, tc.wantReloadTabs) {
				t.Errorf("ReloadTabs = %v, want %v", got.ReloadTabs, tc.wantReloadTabs)
			}
		})
	}
}

func TestDebouncerCoalescesRapidEvents(t *testing.T) {
	deb := NewDebouncer(60 * time.Millisecond)
	defer deb.Close()

	for i := 0; i < 5; i++ {
		deb.Push("/work/proj/main.go")
		time.Sleep(15 * time.Millisecond)
	}

	select {
	case b := <-deb.Out():
		if len(b.Paths) != 1 || b.Paths[0] != "/work/proj/main.go" {
			t.Fatalf("unexpected debounced batch: %+v", b)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timed out waiting for debounced batch")
	}

	// Verify no spurious second batch arrives.
	select {
	case b := <-deb.Out():
		t.Fatalf("unexpected extra batch: %+v", b)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestPollingAndOptionsInterpretation(t *testing.T) {
	// 1. watch.enabled = false -> nil watcher (no watching, no polling)
	w, err := New(Options{Enabled: false, PollIntervalSec: 5})
	if err != nil {
		t.Fatalf("New(disabled) err = %v", err)
	}
	if w != nil {
		t.Fatalf("expected nil watcher when Enabled=false, got %T", w)
	}

	// 2. PollWatcher with injected ticker clock
	tickCh := make(chan time.Time, 2)
	var recordedInterval time.Duration
	var stopped atomic.Bool
	tf := func(d time.Duration) (<-chan time.Time, func()) {
		recordedInterval = d
		return tickCh, func() { stopped.Store(true) }
	}

	pw := NewPollWatcher(0, tf) // 0 -> default 3s
	out, err := pw.Start([]string{"/tmp"})
	if err != nil {
		t.Fatalf("PollWatcher.Start err = %v", err)
	}
	if recordedInterval != 3*time.Second {
		t.Errorf("default poll interval = %v, want 3s", recordedInterval)
	}

	tickCh <- time.Now()
	select {
	case b := <-out:
		if !b.IsPoll {
			t.Errorf("expected Batch{IsPoll: true}, got %+v", b)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("timed out waiting for poll batch")
	}

	if err := pw.Close(); err != nil {
		t.Fatalf("Close err = %v", err)
	}
	// Wait briefly for goroutine defer stop().
	deadline := time.Now().Add(200 * time.Millisecond)
	for !stopped.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !stopped.Load() {
		t.Errorf("expected ticker stop() to be called on Close")
	}

	// 3. PollIntervalSec > 0 combines polling alongside native watcher (Design D10).
	var combinedInterval time.Duration
	combinedTick := make(chan time.Time, 1)
	w2, err := New(Options{
		Enabled:         true,
		Debounce:        50 * time.Millisecond,
		PollIntervalSec: 7,
		NewTicker: func(d time.Duration) (<-chan time.Time, func()) {
			combinedInterval = d
			return combinedTick, func() {}
		},
	})
	if err != nil || w2 == nil {
		t.Fatalf("New(PollIntervalSec=7) = (%v, %v)", w2, err)
	}
	defer w2.Close()
	ch2, err := w2.Start([]string{t.TempDir()})
	if err != nil {
		t.Fatalf("Start err = %v", err)
	}
	if combinedInterval != 7*time.Second {
		t.Errorf("combined poll interval = %v, want 7s", combinedInterval)
	}
	combinedTick <- time.Now()
	select {
	case b := <-ch2:
		if !b.IsPoll {
			// Drain one native creation event if any, then expect poll tick.
			select {
			case b2 := <-ch2:
				if !b2.IsPoll {
					t.Errorf("expected poll batch, got %+v", b2)
				}
			case <-time.After(300 * time.Millisecond):
				t.Fatal("timed out waiting for combined poll tick")
			}
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("timed out waiting for combined watcher poll tick")
	}
}

func TestWatchRootsIncludesOutOfRootGitDir(t *testing.T) {
	base := t.TempDir()
	sub := filepath.Join(base, "internal")
	gitDir := filepath.Join(base, ".git")

	// When root is repo root, .git is inside root -> only 1 root needed.
	r1 := WatchRoots(base, gitDir)
	if len(r1) != 1 {
		t.Errorf("WatchRoots(repoRoot, .git) = %v, want 1 root", r1)
	}

	// When root is subdir, .git is outside root -> both watched!
	r2 := WatchRoots(sub, gitDir)
	if len(r2) != 2 {
		t.Errorf("WatchRoots(subdir, .git) = %v, want 2 roots", r2)
	}
}
