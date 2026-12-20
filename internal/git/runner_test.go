package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeFakeGit(t *testing.T, dir, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script fake git test")
	}
	bin := filepath.Join(dir, "git")
	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func runRealGit(t *testing.T, dir string, args ...string) string {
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

func TestRunnerEnvArgsTimeoutLoggingAndInFlight(t *testing.T) {
	fakeDir := t.TempDir()
	writeFakeGit(t, fakeDir, `
echo "PROMPT=$GIT_TERMINAL_PROMPT"
echo "LOCKS=$GIT_OPTIONAL_LOCKS"
echo "ARGS=$*"
echo "sample stderr line 1" >&2
echo "sample stderr line 2" >&2
`)
	t.Setenv("PATH", fakeDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	var mu sync.Mutex
	var logs []string
	r := NewRunner(func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		logs = append(logs, fmt.Sprintf(format, args...))
	})

	// 1. Read command: GIT_OPTIONAL_LOCKS=0, GIT_TERMINAL_PROMPT=0, -c core.quotepath=off
	res, err := r.Run(context.Background(), RunOptions{
		Dir:  t.TempDir(),
		Args: []string{"status", "--porcelain=v2"},
	})
	if err != nil {
		t.Fatalf("read Run failed: %v", err)
	}
	out := string(res.Stdout)
	if !strings.Contains(out, "PROMPT=0\n") {
		t.Errorf("expected GIT_TERMINAL_PROMPT=0, got:\n%s", out)
	}
	if !strings.Contains(out, "LOCKS=0\n") {
		t.Errorf("expected GIT_OPTIONAL_LOCKS=0 for read cmd, got:\n%s", out)
	}
	if !strings.Contains(out, "ARGS=-c core.quotepath=off status --porcelain=v2\n") {
		t.Errorf("unexpected args:\n%s", out)
	}
	if r.InFlight() != 0 {
		t.Errorf("InFlight after finish = %d, want 0", r.InFlight())
	}

	mu.Lock()
	if len(logs) != 1 || !strings.Contains(logs[0], "core.quotepath=off") || !strings.Contains(logs[0], "sample stderr line 2") {
		t.Errorf("unexpected debug logs: %v", logs)
	}
	mu.Unlock()

	// 2. Write command: GIT_TERMINAL_PROMPT=0, NO GIT_OPTIONAL_LOCKS=0
	t.Setenv("GIT_OPTIONAL_LOCKS", "")
	resW, err := r.Run(context.Background(), RunOptions{
		Dir:   t.TempDir(),
		Args:  []string{"add", "--", "a.go"},
		Write: true,
	})
	if err != nil {
		t.Fatalf("write Run failed: %v", err)
	}
	outW := string(resW.Stdout)
	if !strings.Contains(outW, "PROMPT=0\n") {
		t.Errorf("expected GIT_TERMINAL_PROMPT=0 for write cmd, got:\n%s", outW)
	}
	if !strings.Contains(outW, "LOCKS=\n") {
		t.Errorf("write cmd must NOT set GIT_OPTIONAL_LOCKS=0, got:\n%s", outW)
	}

	// 3. In-flight counter and timeout
	slowDir := t.TempDir()
	writeFakeGit(t, slowDir, `sleep 2`)
	slowRunner := NewRunner(nil)
	slowRunner.GitBin = filepath.Join(slowDir, "git")
	slowRunner.ReadTimeout = 150 * time.Millisecond

	var wg sync.WaitGroup
	wg.Add(1)
	var runErr error
	go func() {
		defer wg.Done()
		_, runErr = slowRunner.Run(context.Background(), RunOptions{
			Dir:  t.TempDir(),
			Args: []string{"status"},
		})
	}()

	// Poll briefly to observe InFlight() == 1 while running.
	sawInFlight := false
	deadline := time.Now().Add(120 * time.Millisecond)
	for time.Now().Before(deadline) {
		if slowRunner.InFlight() == 1 {
			sawInFlight = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	wg.Wait()

	if !sawInFlight {
		t.Errorf("expected to observe InFlight() == 1 while command was running")
	}
	if slowRunner.InFlight() != 0 {
		t.Errorf("InFlight after timeout = %d, want 0", slowRunner.InFlight())
	}
	var ge *GitError
	if !errors.As(runErr, &ge) || !ge.TimedOut {
		t.Fatalf("expected timed-out GitError, got: %v", runErr)
	}
}

func TestCommandBuildersAndDoubleDashSafety(t *testing.T) {
	if got := strings.Join(RevParseTopLevelArgs(), " "); got != "rev-parse --show-toplevel" {
		t.Errorf("RevParseTopLevelArgs = %q", got)
	}
	if got := strings.Join(RevParseVerifyHEADArgs(), " "); got != "rev-parse --verify -q HEAD" {
		t.Errorf("RevParseVerifyHEADArgs = %q", got)
	}
	if got := strings.Join(CheckIgnoreArgs(), " "); got != "check-ignore --stdin -z" {
		t.Errorf("CheckIgnoreArgs = %q", got)
	}

	for _, tc := range []struct {
		in   string
		want string
	}{
		{"all", "status --porcelain=v2 -z --branch --untracked-files=all"},
		{"normal", "status --porcelain=v2 -z --branch --untracked-files=normal"},
		{"no", "status --porcelain=v2 -z --branch --untracked-files=no"},
		{"invalid", "status --porcelain=v2 -z --branch --untracked-files=all"},
	} {
		if got := strings.Join(StatusArgs(tc.in), " "); got != tc.want {
			t.Errorf("StatusArgs(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	assertPathAfterDoubleDash := func(t *testing.T, args []string, paths ...string) {
		t.Helper()
		ddIdx := -1
		for i, a := range args {
			if a == "--" {
				ddIdx = i
				break
			}
		}
		if ddIdx < 0 {
			t.Fatalf("missing '--' separator in args: %v", args)
		}
		after := args[ddIdx+1:]
		for _, p := range paths {
			found := false
			for _, a := range after {
				if a == p {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("path %q not found after '--' in %v", p, args)
			}
		}
	}

	// Unstaged diff with hyphen-prefixed filename
	args := DiffArgs(DiffSpec{Path: "-rf.txt", ContextLines: 3})
	assertPathAfterDoubleDash(t, args, "-rf.txt")
	if !strings.Contains(strings.Join(args, " "), "--no-color --no-ext-diff -M -U3 -- -rf.txt") {
		t.Errorf("unexpected unstaged diff args: %v", args)
	}

	// Staged diff with ignore whitespace
	args = DiffArgs(DiffSpec{Path: "--weird.go", Cached: true, ContextLines: 5, IgnoreWhitespace: true})
	assertPathAfterDoubleDash(t, args, "--weird.go")
	if !strings.Contains(strings.Join(args, " "), "-M -U5 -w --cached -- --weird.go") {
		t.Errorf("unexpected staged diff args: %v", args)
	}

	// Staged rename diff
	args = DiffArgs(DiffSpec{Path: "-new.go", OldPath: "-old.go", Cached: true, ContextLines: 3})
	assertPathAfterDoubleDash(t, args, "-old.go", "-new.go")

	// Untracked diff (--no-index)
	args = DiffArgs(DiffSpec{Path: "-rf.txt", Untracked: true, ContextLines: 3})
	assertPathAfterDoubleDash(t, args, os.DevNull, "-rf.txt")
	if !strings.Contains(strings.Join(args, " "), "--no-index --no-color --no-ext-diff -U3 --") {
		t.Errorf("unexpected untracked diff args: %v", args)
	}
}

func TestDetectRepoIntegration(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	// 1. Real git repo: root and nested subdirectory
	repoDir := t.TempDir()
	runRealGit(t, repoDir, "init")
	subDir := filepath.Join(repoDir, "internal", "app")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Resolve symlinks on TempDir (macOS /var -> /private/var) for comparison.
	realRepoDir, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		realRepoDir = repoDir
	}

	runner := NewRunner(nil)
	gotRoot := DetectRepo(context.Background(), runner, repoDir, false)
	if !gotRoot.Enabled() || gotRoot.State != RepoReady {
		t.Fatalf("DetectRepo(root) = %+v, want RepoReady", gotRoot)
	}
	if gotRoot.RepoRoot != realRepoDir {
		t.Errorf("RepoRoot = %q, want %q", gotRoot.RepoRoot, realRepoDir)
	}

	gotSub := DetectRepo(context.Background(), runner, subDir, false)
	if !gotSub.Enabled() || gotSub.RepoRoot != realRepoDir {
		t.Fatalf("DetectRepo(subDir) = %+v, want RepoRoot=%q", gotSub, realRepoDir)
	}

	// Verify HasHEAD before and after initial commit
	if HasHEAD(context.Background(), runner, realRepoDir) {
		t.Errorf("expected HasHEAD=false before initial commit")
	}
	if err := os.WriteFile(filepath.Join(realRepoDir, "init.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runRealGit(t, realRepoDir, "add", "init.txt")
	runRealGit(t, realRepoDir, "commit", "-m", "initial")
	if !HasHEAD(context.Background(), runner, realRepoDir) {
		t.Errorf("expected HasHEAD=true after initial commit")
	}

	// 2. Non-git directory
	nonGitDir := t.TempDir()
	gotNonGit := DetectRepo(context.Background(), runner, nonGitDir, false)
	if gotNonGit.State != RepoNotARepo || gotNonGit.Enabled() {
		t.Errorf("DetectRepo(nonGitDir) = %+v, want RepoNotARepo", gotNonGit)
	}

	// 3. --no-git must execute ZERO git subprocesses
	markerDir := t.TempDir()
	markerFile := filepath.Join(markerDir, "ran")
	writeFakeGit(t, markerDir, fmt.Sprintf("touch %q\nexit 0", markerFile))
	noGitRunner := NewRunner(nil)
	noGitRunner.GitBin = filepath.Join(markerDir, "git")
	gotDisabled := DetectRepo(context.Background(), noGitRunner, repoDir, true)
	if gotDisabled.State != RepoDisabledFlag || gotDisabled.Enabled() {
		t.Errorf("DetectRepo(noGit=true) = %+v, want RepoDisabledFlag", gotDisabled)
	}
	if _, err := os.Stat(markerFile); err == nil {
		t.Errorf("--no-git executed a git subprocess")
	}

	// 4. Missing git binary in PATH
	emptyPathDir := t.TempDir()
	t.Setenv("PATH", emptyPathDir)
	gotMissing := DetectRepo(context.Background(), NewRunner(nil), repoDir, false)
	if gotMissing.State != RepoGitNotFound || gotMissing.Enabled() {
		t.Errorf("DetectRepo(missing git) = %+v, want RepoGitNotFound", gotMissing)
	}
}

func TestBrokenRepoErrorToastAndLogIntegration(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	// Create a corrupted git repository (invalid .git/HEAD & index) so git status fails with stderr.
	brokenDir := t.TempDir()
	gitDir := filepath.Join(brokenDir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Corrupt index file so `git status` fails with an error message on stderr.
	if err := os.WriteFile(filepath.Join(gitDir, "index"), []byte("NOT_A_VALID_GIT_INDEX_HEADER"), 0o644); err != nil {
		t.Fatal(err)
	}

	var logged []string
	runner := NewRunner(func(format string, args ...any) {
		logged = append(logged, fmt.Sprintf(format, args...))
	})

	_, err := runner.Run(context.Background(), RunOptions{
		Dir:  brokenDir,
		Args: StatusArgs(UntrackedAll),
	})
	if err == nil {
		t.Fatalf("expected error from corrupted git repo, got nil")
	}

	toastLine, fullDetail := FormatError(err)
	if toastLine == "" {
		t.Fatalf("expected non-empty toast line")
	}
	if strings.Contains(toastLine, "\n") {
		t.Errorf("toast line must be single-line, got %q", toastLine)
	}
	if fullDetail == "" {
		t.Errorf("expected non-empty fullDetail")
	}
	if len(logged) == 0 || !strings.Contains(logged[0], toastLine) {
		t.Errorf("expected debug log to contain full stderr including %q, got %v", toastLine, logged)
	}
}
