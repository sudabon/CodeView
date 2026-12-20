package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/fstree"
)

// TestPerfStartup100kFiles verifies SPEC §19: startup to first render is <= 150ms
// even under a directory tree containing 100,000 files.
func TestPerfStartup100kFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 100k-file startup perf test in -short mode")
	}
	root := build100kTree(t)

	start := time.Now()
	cfg := config.Default()
	m := New(Options{Config: cfg, RootDir: root})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = next.(Model)
	msg := m.Explorer.Tree.LoadRootCmd()()
	next, _ = m.Update(msg)
	m = next.(Model)
	_ = m.View()
	elapsed := time.Since(start)

	t.Logf("100k-file startup to first render: %v (limit: 150ms)", elapsed)
	if elapsed > 150*time.Millisecond {
		t.Errorf("startup took %v, exceeds 150ms target", elapsed)
	}
}

// BenchmarkStartup100kFiles benchmarks startup to first render on a 100k-file tree.
func BenchmarkStartup100kFiles(b *testing.B) {
	root := build100kTree(b)
	cfg := config.Default()

	b.ResetTimer()
	for b.Loop() {
		m := New(Options{Config: cfg, RootDir: root})
		next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		m = next.(Model)
		msg := m.Explorer.Tree.LoadRootCmd()()
		next, _ = m.Update(msg)
		m = next.(Model)
		_ = m.View()
	}
}

// TestPerfKeyRenderLargeExpandedTree verifies SPEC §19: key press to re-render is <= 16ms
// when tens of thousands of rows are expanded.
func TestPerfKeyRenderLargeExpandedTree(t *testing.T) {
	m := buildLargeExpandedModel(30000)

	start := time.Now()
	next, _ := m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	m = next.(Model)
	_ = m.View()
	elapsed := time.Since(start)

	t.Logf("30k-row key+render: %v (limit: 16ms)", elapsed)
	if elapsed > 16*time.Millisecond {
		t.Errorf("key+render took %v, exceeds 16ms target", elapsed)
	}
}

// BenchmarkKeyRenderLargeExpandedTree benchmarks key navigation + render with 30,000 visible rows.
func BenchmarkKeyRenderLargeExpandedTree(b *testing.B) {
	m := buildLargeExpandedModel(30000)

	b.ResetTimer()
	for b.Loop() {
		next, _ := m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
		m = next.(Model)
		_ = m.View()
	}
}

func build100kTree(tb testing.TB) string {
	tb.Helper()
	root := tb.TempDir()
	// 100 top-level dirs × 10 subdirs × 100 files = 100,000 files.
	const (
		topDirs = 100
		subDirs = 10
		files   = 100
	)
	for i := 0; i < topDirs; i++ {
		top := filepath.Join(root, fmt.Sprintf("pkg_%03d", i))
		for j := 0; j < subDirs; j++ {
			sub := filepath.Join(top, fmt.Sprintf("mod_%02d", j))
			if err := os.MkdirAll(sub, 0o755); err != nil {
				tb.Fatal(err)
			}
			for k := 0; k < files; k++ {
				f, err := os.Create(filepath.Join(sub, fmt.Sprintf("file_%03d.go", k)))
				if err != nil {
					tb.Fatal(err)
				}
				_ = f.Close()
			}
		}
	}
	return root
}

func buildLargeExpandedModel(totalFiles int) Model {
	cfg := config.Default()
	cfg.Explorer.AutoPreview = false
	root := "/virtual-repo"
	m := New(Options{Config: cfg, RootDir: root})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = next.(Model)

	const numDirs = 100
	perDir := totalFiles / numDirs
	rootEntries := make([]fstree.Entry, numDirs)
	for i := 0; i < numDirs; i++ {
		name := fmt.Sprintf("dir_%03d", i)
		rootEntries[i] = fstree.Entry{
			RawName: name,
			Path:    filepath.Join(root, name),
			IsDir:   true,
		}
	}
	m.Explorer.Tree.ApplyDirLoaded(fstree.DirLoadedMsg{Path: root, Entries: rootEntries})

	for i := 0; i < numDirs; i++ {
		dirPath := rootEntries[i].Path
		node := m.Explorer.Tree.FindByPath(dirPath)
		node.Expanded = true
		entries := make([]fstree.Entry, perDir)
		for j := 0; j < perDir; j++ {
			fn := fmt.Sprintf("file_%04d.go", j)
			entries[j] = fstree.Entry{
				RawName: fn,
				Path:    filepath.Join(dirPath, fn),
			}
		}
		m.Explorer.Tree.ApplyDirLoaded(fstree.DirLoadedMsg{Path: dirPath, Entries: entries})
	}
	return m
}
