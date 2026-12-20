package overlay

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/text/unicode/norm"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/layout"
	"github.com/sudabon/codeview/internal/theme"
)

func TestCollectQuickOpenCandidatesGitRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	runGit("init", "-b", "main")
	mustWrite := func(rel, body string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite(".gitignore", "dist/\n")
	mustWrite("internal/app/model.go", "package app\n")
	mustWrite("README.md", "# hello\n")
	runGit("add", ".gitignore", "internal/app/model.go", "README.md")
	runGit("commit", "-m", "init")

	// Untracked file (should be included) and ignored file (should be excluded).
	mustWrite("notes.md", "untracked\n")
	mustWrite("dist/bundle.js", "ignored\n")

	runner := git.NewRunner(nil)
	cands, trunc, err := CollectQuickOpenCandidates(context.Background(), QuickOpenLoadOptions{
		RootDir:    repo,
		RepoRoot:   repo,
		GitEnabled: true,
		Runner:     runner,
	})
	if err != nil {
		t.Fatalf("CollectQuickOpenCandidates error: %v", err)
	}
	if trunc {
		t.Errorf("truncated = true, want false")
	}

	rels := make(map[string]bool, len(cands))
	for _, c := range cands {
		rels[c.RelPath] = true
	}
	if !rels["internal/app/model.go"] {
		t.Errorf("missing tracked file internal/app/model.go in %v", rels)
	}
	if !rels["notes.md"] {
		t.Errorf("missing untracked file notes.md in %v", rels)
	}
	if rels["dist/bundle.js"] {
		t.Errorf("gitignored dist/bundle.js must not be included in %v", rels)
	}
}

func TestCollectQuickOpenCandidatesWalkExcludesSymlinksAndLimit(t *testing.T) {
	root := t.TempDir()
	// Excluded directories & normal files
	for _, p := range []string{
		".git/config",
		".DS_Store",
		"sub/a.go",
		"sub/b.go",
		"outside_target/secret.txt",
	} {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Create a cyclic symlink directory inside root -> should NEVER be followed.
	if err := os.Symlink(root, filepath.Join(root, "loop_dir")); err != nil {
		t.Skipf("symlink creation not supported: %v", err)
	}

	cands, trunc, err := CollectQuickOpenCandidates(context.Background(), QuickOpenLoadOptions{
		RootDir:    root,
		GitEnabled: false,
		Exclude:    []string{".git", ".DS_Store"},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if trunc {
		t.Errorf("truncated = true, want false")
	}
	for _, c := range cands {
		if strings.HasPrefix(c.RelPath, ".git/") || c.RelPath == ".DS_Store" {
			t.Errorf("excluded path leaked: %s", c.RelPath)
		}
		if strings.Contains(c.RelPath, "loop_dir") {
			t.Errorf("symlinked directory was followed: %s", c.RelPath)
		}
	}

	// Test truncation cap on a directory with many files.
	bigDir := t.TempDir()
	for i := 0; i < 120; i++ {
		if err := os.WriteFile(filepath.Join(bigDir, fmt.Sprintf("f_%03d.txt", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cands2, trunc2, err := CollectQuickOpenCandidates(context.Background(), QuickOpenLoadOptions{
		RootDir:    bigDir,
		GitEnabled: false,
		Limit:      50,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !trunc2 {
		t.Errorf("truncated = false, want true")
	}
	if len(cands2) != 50 {
		t.Errorf("len(cands2) = %d, want 50", len(cands2))
	}
	if QuickOpenMaxCandidates != 50000 {
		t.Errorf("QuickOpenMaxCandidates = %d, want 50000", QuickOpenMaxCandidates)
	}
}

func TestQuickOpenFuzzyNFCAndHighlight(t *testing.T) {
	cat := i18n.New("ja")
	q := NewQuickOpen(cat)
	var gen uint64
	q, gen, _ = q.Open()

	// Type while loading: NFD query for "が" should match NFC candidate.
	nfdGa := norm.NFD.String("がぞう")
	for _, r := range nfdGa {
		q, _ = q.UpdateInput(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if !q.Loading() {
		t.Fatalf("expected loading=true before ApplyLoaded")
	}

	nfcName := norm.NFC.String("docs/がぞう一覧.md")
	q = q.ApplyLoaded(QuickOpenLoadedMsg{
		Gen: gen,
		Candidates: []QuickOpenCandidate{
			{AbsPath: "/repo/README.md", RelPath: "README.md"},
			{AbsPath: "/repo/" + nfcName, RelPath: nfcName},
		},
	})
	if q.Loading() {
		t.Fatalf("expected loading=false after ApplyLoaded")
	}
	sel, ok := q.Selected()
	if !ok || sel.RelPath != nfcName {
		t.Fatalf("Selected() = (%v, %v), want %q", sel, ok, nfcName)
	}

	// Render with Dark theme to verify matched characters receive ANSI styling.
	base := strings.Repeat(strings.Repeat(" ", 100)+"\n", 23) + strings.Repeat(" ", 100)
	rendered := q.Overlay(base, layout.Rect{X: 25, Y: 0, W: 75, H: 23}, 100, 24, theme.Dark(true))
	if !strings.Contains(rendered, "\x1b[") {
		t.Errorf("expected ANSI highlight codes in styled Quick Open overlay")
	}
}
