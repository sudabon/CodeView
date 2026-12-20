//go:build darwin && cgo

package watch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFSEventsCreateModifyDeleteIntegration(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	gitDir := filepath.Join(root, ".git")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}

	w, err := New(Options{
		Enabled:  true,
		Debounce: 60 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New err: %v", err)
	}
	if _, ok := w.(*FSEventsWatcher); !ok {
		t.Fatalf("expected *FSEventsWatcher on darwin&&cgo, got %T", w)
	}
	defer w.Close()

	roots := WatchRoots(sub, gitDir)
	if len(roots) != 2 {
		t.Fatalf("expected 2 watch roots (sub + out-of-root .git), got %v", roots)
	}
	ch, err := w.Start(roots)
	if err != nil {
		t.Fatalf("Start err: %v", err)
	}

	waitForPath := func(targetBase string) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case b, ok := <-ch:
				if !ok {
					t.Fatalf("watch channel closed while waiting for %s", targetBase)
				}
				for _, p := range b.Paths {
					if strings.HasSuffix(p, targetBase) {
						return
					}
				}
			case <-deadline:
				t.Fatalf("timed out waiting for FSEvents notification for %s", targetBase)
			}
		}
	}

	// Small settle time for FSEvents stream registration.
	time.Sleep(100 * time.Millisecond)

	// 1. Create file in subdir
	f := filepath.Join(sub, "hello.go")
	if err := os.WriteFile(f, []byte("package sub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForPath("hello.go")

	// 2. Modify file
	if err := os.WriteFile(f, []byte("package sub\n// edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForPath("hello.go")

	// 3. Delete file
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	waitForPath("hello.go")

	// 4. Modify out-of-root .git/index
	idx := filepath.Join(gitDir, "index")
	if err := os.WriteFile(idx, []byte("idx"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForPath("index")
}
