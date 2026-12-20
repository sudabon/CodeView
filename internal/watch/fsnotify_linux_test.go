//go:build linux

package watch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFSNotifyCreateNewDirAndMaxWatchesFallback(t *testing.T) {
	// 1. Normal fsnotify watching + dynamic new directory registration
	root := t.TempDir()
	w := &FSNotifyWatcher{
		opts: Options{
			Enabled:  true,
			Debounce: 50 * time.Millisecond,
			Exclude:  []string{".git"},
		},
		done: make(chan struct{}),
	}
	defer w.Close()

	ch, err := w.Start([]string{root})
	if err != nil {
		t.Fatalf("Start err: %v", err)
	}

	waitForSuffix := func(suffix string) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case b, ok := <-ch:
				if !ok {
					t.Fatalf("channel closed waiting for %s", suffix)
				}
				for _, p := range b.Paths {
					if strings.HasSuffix(p, suffix) {
						return
					}
				}
			case <-deadline:
				t.Fatalf("timed out waiting for %s", suffix)
			}
		}
	}

	newDir := filepath.Join(root, "freshdir")
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatal(err)
	}
	waitForSuffix("freshdir")

	// Creating a file inside the newly registered directory must produce an event.
	f := filepath.Join(newDir, "inside.go")
	if err := os.WriteFile(f, []byte("package freshdir\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForSuffix("inside.go")

	// 2. Exceeding max_user_watches falls back to PollWatcher.
	manyRoot := t.TempDir()
	for _, name := range []string{"d1", "d2", "d3", "d4"} {
		if err := os.MkdirAll(filepath.Join(manyRoot, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tickCh := make(chan time.Time, 1)
	wFallback := &FSNotifyWatcher{
		opts: Options{
			Enabled:  true,
			Debounce: 50 * time.Millisecond,
			NewTicker: func(d time.Duration) (<-chan time.Time, func()) {
				return tickCh, func() {}
			},
		},
		maxWatches: 2, // force exceeding limit (5 dirs > 2)
		done:       make(chan struct{}),
	}
	defer wFallback.Close()

	fch, err := wFallback.Start([]string{manyRoot})
	if err != nil {
		t.Fatalf("fallback Start err: %v", err)
	}
	if wFallback.fallbackPoll == nil {
		t.Fatalf("expected fallbackPoll to be active when dir count exceeds maxWatches")
	}
	tickCh <- time.Now()
	select {
	case b := <-fch:
		if !b.IsPoll {
			t.Errorf("expected IsPoll=true from fallback watcher, got %+v", b)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("timed out waiting for fallback poll tick")
	}
}
