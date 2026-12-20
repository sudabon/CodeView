package fstree

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func loadSync(t *testing.T, tree *Tree, path string) {
	t.Helper()
	cmd := LoadDirCmd(path, tree.Gen)
	msg := cmd()
	dl, ok := msg.(DirLoadedMsg)
	if !ok {
		t.Fatalf("expected DirLoadedMsg, got %T", msg)
	}
	tree.ApplyDirLoaded(dl)
}

func rowLabels(rows []Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		switch r.Kind {
		case RowLoading:
			out[i] = "..."
		case RowError:
			out[i] = "ERR"
		default:
			out[i] = r.Label
		}
	}
	return out
}

func TestLazyLoadingOnlyReadsRootInitially(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deep, "leaf.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "top.txt"), []byte("top"), 0o644); err != nil {
		t.Fatal(err)
	}

	tree := New(root, Options{ShowHidden: true, CompactFolders: true, Sort: SortDefault})
	// Before DirLoadedMsg arrives, root shows a loading indicator.
	if len(tree.Visible) != 1 || tree.Visible[0].Kind != RowLoading {
		t.Fatalf("expected initial RowLoading, got %+v", tree.Visible)
	}

	// Execute only root load command.
	msg := tree.LoadRootCmd()().(DirLoadedMsg)
	tree.ApplyDirLoaded(msg)

	if got := rowLabels(tree.Visible); !slices.Equal(got, []string{"a", "top.txt"}) {
		t.Fatalf("root visible = %v, want [a top.txt]", got)
	}
	aNode := tree.FindByPath(filepath.Join(root, "a"))
	if aNode == nil || aNode.Loaded {
		t.Fatalf("child dir 'a' must NOT be loaded at startup")
	}

	// Expanding 'a' sets Loading=true and emits a loading row before DirLoadedMsg arrives.
	cmd := tree.ExpandRow(tree.Visible[0])
	if cmd == nil {
		t.Fatal("expected async load cmd when expanding unloaded folder")
	}
	if got := rowLabels(tree.Visible); !slices.Equal(got, []string{"a", "...", "top.txt"}) {
		t.Fatalf("while loading 'a': visible = %v, want [a ... top.txt]", got)
	}

	// Delivering DirLoadedMsg resolves 'a' and compacts a/b.
	tree.ApplyDirLoaded(cmd().(DirLoadedMsg))
	if got := rowLabels(tree.Visible); !slices.Equal(got, []string{"a/b", "top.txt"}) {
		t.Fatalf("after loading 'a': visible = %v, want [a/b top.txt]", got)
	}
}

func TestSortModesAndNaturalOrder(t *testing.T) {
	makeNodes := func() []*Node {
		return []*Node{
			{Name: "file10.txt", IsDir: false},
			{Name: "src", IsDir: true},
			{Name: "File2.txt", IsDir: false},
			{Name: "a.go", IsDir: false},
			{Name: "dir2", IsDir: true},
			{Name: "dir10", IsDir: true},
		}
	}
	names := func(ns []*Node) []string {
		out := make([]string, len(ns))
		for i, n := range ns {
			out[i] = n.Name
		}
		return out
	}

	tests := []struct {
		mode string
		want []string
	}{
		{SortDefault, []string{"dir2", "dir10", "src", "a.go", "File2.txt", "file10.txt"}},
		{SortMixed, []string{"a.go", "dir2", "dir10", "File2.txt", "file10.txt", "src"}},
		{SortFilesFirst, []string{"a.go", "File2.txt", "file10.txt", "dir2", "dir10", "src"}},
	}

	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			ns := makeNodes()
			SortNodes(ns, tt.mode)
			if got := names(ns); !slices.Equal(got, tt.want) {
				t.Errorf("SortNodes(%s) = %v, want %v", tt.mode, got, tt.want)
			}
		})
	}
}

func TestExcludeHiddenSymlinkAndPermissionError(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{".git", "realdir", "realdir/inside"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{".DS_Store", ".gitignore", "main.go", "realdir/inside/x.txt"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Symlink pointing to directory (self-referential cycle to verify no infinite follow).
	if err := os.Symlink(filepath.Join(root, "realdir"), filepath.Join(root, "vendor")); err != nil {
		t.Fatal(err)
	}

	tree := New(root, Options{
		Exclude:        []string{".git", ".DS_Store"},
		ShowHidden:     true,
		CompactFolders: true,
		Sort:           SortDefault,
	})
	loadSync(t, tree, root)

	// .git and .DS_Store excluded; .gitignore visible; vendor symlink not followed.
	want := []string{"realdir", "vendor", ".gitignore", "main.go"}
	if got := rowLabels(tree.Visible); !slices.Equal(got, want) {
		t.Fatalf("visible = %v, want %v", got, want)
	}

	vendor := tree.FindByPath(filepath.Join(root, "vendor"))
	if vendor == nil || !vendor.IsSymlink || !vendor.IsDir || vendor.Loaded {
		t.Fatalf("vendor symlink node unexpected: %+v", vendor)
	}

	// Expanding symlink reads exactly 1 level.
	cmd := tree.ExpandRow(tree.Visible[1])
	tree.ApplyDirLoaded(cmd().(DirLoadedMsg))
	insidePath := filepath.Join(root, "vendor", "inside")
	inside := tree.FindByPath(insidePath)
	if inside == nil || inside.Loaded {
		t.Fatalf("symlink expansion should read only 1 level: inside=%+v", inside)
	}

	// ToggleHidden hides .gitignore without re-reading disk.
	tree.ToggleHidden()
	for _, r := range tree.Visible {
		if r.Label == ".gitignore" {
			t.Fatalf(".gitignore should be hidden after ToggleHidden()")
		}
	}
	tree.ToggleHidden()
	foundGitignore := false
	for _, r := range tree.Visible {
		if r.Label == ".gitignore" {
			foundGitignore = true
		}
	}
	if !foundGitignore {
		t.Fatalf(".gitignore should reappear after second ToggleHidden()")
	}

	// Permission denied directory (skip if running as root or Windows).
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		noPerm := filepath.Join(root, "secret")
		if err := os.Mkdir(noPerm, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(noPerm, 0o755) })

		loadSync(t, tree, root)
		secretNode := tree.FindByPath(noPerm)
		if secretNode == nil {
			t.Fatal("secret dir not found")
		}
		var secretRow Row
		for _, r := range tree.Visible {
			if r.Node == secretNode {
				secretRow = r
				break
			}
		}
		cmd := tree.ExpandRow(secretRow)
		tree.ApplyDirLoaded(cmd().(DirLoadedMsg))

		foundErrRow := false
		for _, r := range tree.Visible {
			if r.Kind == RowError && r.Node == secretNode && r.Err != nil {
				foundErrRow = true
			}
		}
		if !foundErrRow {
			t.Fatalf("expected RowError child for unreadable dir, rows=%+v", tree.Visible)
		}
	}
}

func TestCompactFoldersOnAndOff(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "cmd", "codeview")
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "main.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}

	tree := New(root, Options{ShowHidden: true, CompactFolders: true, Sort: SortDefault})
	loadSync(t, tree, root)
	loadSync(t, tree, filepath.Join(root, "cmd"))
	cmdNode := tree.FindByPath(filepath.Join(root, "cmd"))
	cmdNode.Expanded = true
	cvNode := tree.FindByPath(p)
	cvNode.Expanded = true
	loadSync(t, tree, p)

	if got := rowLabels(tree.Visible); !slices.Equal(got, []string{"cmd/codeview", "main.go"}) {
		t.Fatalf("compact ON visible = %v, want [cmd/codeview main.go]", got)
	}
	if tree.Visible[0].Depth != 0 || tree.Visible[1].Depth != 1 {
		t.Fatalf("depths = (%d, %d), want (0, 1)", tree.Visible[0].Depth, tree.Visible[1].Depth)
	}

	tree.Opts.CompactFolders = false
	tree.RebuildVisible()
	if got := rowLabels(tree.Visible); !slices.Equal(got, []string{"cmd", "codeview", "main.go"}) {
		t.Fatalf("compact OFF visible = %v, want [cmd codeview main.go]", got)
	}
	if tree.Visible[0].Depth != 0 || tree.Visible[1].Depth != 1 || tree.Visible[2].Depth != 2 {
		t.Fatalf("depths = (%d, %d, %d), want (0, 1, 2)", tree.Visible[0].Depth, tree.Visible[1].Depth, tree.Visible[2].Depth)
	}
}

func TestFilterWithNFDAndAncestors(t *testing.T) {
	root := t.TempDir()
	tree := New(root, Options{ShowHidden: true, CompactFolders: true, Sort: SortDefault})
	// Construct loaded in-memory nodes including an NFD Japanese filename.
	nfdName := norm.NFD.String("データ.txt")
	subPath := filepath.Join(root, "docs")
	filePath := filepath.Join(subPath, nfdName)
	otherPath := filepath.Join(root, "other.go")

	tree.ApplyDirLoaded(DirLoadedMsg{
		Path: root,
		Entries: []Entry{
			{RawName: "docs", Path: subPath, IsDir: true},
			{RawName: "other.go", Path: otherPath, IsDir: false},
		},
	})
	tree.ApplyDirLoaded(DirLoadedMsg{
		Path: subPath,
		Entries: []Entry{
			{RawName: nfdName, Path: filePath, IsDir: false},
		},
	})

	// Filter with NFC query matches NFD filename and includes ancestor "docs".
	tree.SetFilter("データ")
	if got := rowLabels(tree.Visible); !slices.Equal(got, []string{"docs", "データ.txt"}) {
		t.Fatalf("filtered visible = %v, want [docs データ.txt]", got)
	}

	// Clearing filter restores original collapsed state.
	tree.SetFilter("")
	if got := rowLabels(tree.Visible); !slices.Equal(got, []string{"docs", "other.go"}) {
		t.Fatalf("restored visible = %v, want [docs other.go]", got)
	}
}
