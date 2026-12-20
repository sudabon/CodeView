package git

import (
	"context"
	"path/filepath"
	"strings"
)

// RepoState describes the outcome of repository detection at startup.
type RepoState int

const (
	// RepoUnknown indicates detection has not completed yet.
	RepoUnknown RepoState = iota
	// RepoReady indicates a valid git repository is active.
	RepoReady
	// RepoDisabledFlag indicates git integration was disabled via --no-git.
	RepoDisabledFlag
	// RepoGitNotFound indicates the git executable was not found in PATH.
	RepoGitNotFound
	// RepoNotARepo indicates rootDir is not inside a git repository.
	RepoNotARepo
)

// DetectResult contains the outcome of DetectRepo.
type DetectResult struct {
	State    RepoState
	RepoRoot string // absolute path to repository root
	GitDir   string // absolute path to .git directory
	Err      error
}

// Enabled reports whether git integration is active.
func (d DetectResult) Enabled() bool {
	return d.State == RepoReady && d.RepoRoot != ""
}

// DetectRepo discovers the enclosing git repository for rootDir.
// When noGit is true, no subprocess is executed and RepoDisabledFlag is returned.
func DetectRepo(ctx context.Context, runner *Runner, rootDir string, noGit bool) DetectResult {
	if noGit {
		return DetectResult{State: RepoDisabledFlag}
	}
	if runner == nil {
		runner = NewRunner(nil)
	}
	if _, err := runner.LookPath(); err != nil {
		return DetectResult{State: RepoGitNotFound}
	}

	res, err := runner.Run(ctx, RunOptions{
		Dir:  rootDir,
		Args: RevParseTopLevelArgs(),
	})
	if err != nil {
		return DetectResult{State: RepoNotARepo}
	}

	repoRoot := strings.TrimRight(string(res.Stdout), "\r\n")
	if repoRoot == "" {
		return DetectResult{State: RepoNotARepo}
	}
	repoRoot = filepath.Clean(repoRoot)

	gitDir := filepath.Join(repoRoot, ".git")
	if gdRes, gdErr := runner.Run(ctx, RunOptions{
		Dir:  repoRoot,
		Args: RevParseGitDirArgs(),
	}); gdErr == nil {
		if gd := strings.TrimRight(string(gdRes.Stdout), "\r\n"); gd != "" {
			gitDir = filepath.Clean(gd)
		}
	}

	return DetectResult{
		State:    RepoReady,
		RepoRoot: repoRoot,
		GitDir:   gitDir,
	}
}

// HasHEAD reports whether the repository has at least one commit (HEAD resolves).
func HasHEAD(ctx context.Context, runner *Runner, repoRoot string) bool {
	if runner == nil || repoRoot == "" {
		return false
	}
	res, err := runner.Run(ctx, RunOptions{
		Dir:            repoRoot,
		Args:           RevParseVerifyHEADArgs(),
		AllowExitCodes: []int{1},
	})
	return err == nil && res.ExitCode == 0
}
