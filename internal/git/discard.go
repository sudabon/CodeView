package git

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sudabon/codeview/internal/trash"
)

// BackupError indicates that pre-discard backup failed and the entire discard was aborted.
type BackupError struct {
	Err error
}

func (e *BackupError) Error() string {
	return fmt.Sprintf("破棄前のバックアップに失敗したため中止しました: %v", e.Err)
}

func (e *BackupError) Unwrap() error {
	return e.Err
}

// BackupOptions configures pre-discard backups (SPEC §7.3, Design D5).
type BackupOptions struct {
	RepoRoot  string
	StateHome string // overrides $XDG_STATE_HOME / ~/.local/state when non-empty
	Now       func() time.Time
}

func (o BackupOptions) resolveStateBase() (string, error) {
	if strings.TrimSpace(o.StateHome) != "" {
		return o.StateHome, nil
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdg != "" {
		return xdg, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".local", "state"), nil
}

func (o BackupOptions) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

// BackupTrackedFiles copies every existing worktree file listed in trackedRelPaths into
// <stateBase>/codeview/discarded/<repoName>/<YYYYmmdd-HHMMSS>[-N]/<relPath>,
// preserving file permissions (SPEC §7.3, Design D5).
//
// Tracked files already deleted from the worktree are skipped.
// If any copy fails, it stops immediately without removing partial backups and returns a *BackupError.
func BackupTrackedFiles(opts BackupOptions, trackedRelPaths []string) (string, error) {
	if len(trackedRelPaths) == 0 {
		return "", nil
	}

	// Filter to tracked paths that actually exist in the worktree (skip deleted tracked files).
	type existingEntry struct {
		rel  string
		src  string
		info os.FileInfo
	}
	var toCopy []existingEntry
	for _, rel := range trackedRelPaths {
		src := filepath.Join(opts.RepoRoot, filepath.FromSlash(rel))
		info, err := os.Lstat(src)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", &BackupError{Err: fmt.Errorf("stat %s: %w", rel, err)}
		}
		if info.IsDir() {
			continue
		}
		toCopy = append(toCopy, existingEntry{rel: rel, src: src, info: info})
	}
	if len(toCopy) == 0 {
		return "", nil
	}

	stateBase, err := opts.resolveStateBase()
	if err != nil {
		return "", &BackupError{Err: err}
	}
	repoName := filepath.Base(filepath.Clean(opts.RepoRoot))
	if repoName == "" || repoName == "." || repoName == string(filepath.Separator) {
		repoName = "repo"
	}
	repoBackupBase := filepath.Join(stateBase, "codeview", "discarded", repoName)
	if err := os.MkdirAll(repoBackupBase, 0o755); err != nil {
		return "", &BackupError{Err: err}
	}

	backupDir, err := allocateBackupDir(repoBackupBase, opts.now())
	if err != nil {
		return "", &BackupError{Err: err}
	}

	for _, item := range toCopy {
		dst := filepath.Join(backupDir, filepath.FromSlash(item.rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return backupDir, &BackupError{Err: err}
		}
		if err := copyFilePreservePerm(item.src, dst, item.info); err != nil {
			return backupDir, &BackupError{Err: err}
		}
	}
	return backupDir, nil
}

func allocateBackupDir(base string, now time.Time) (string, error) {
	stamp := now.Format("20060102-150405")
	for n := 0; n < 10000; n++ {
		name := stamp
		if n > 0 {
			name = fmt.Sprintf("%s-%d", stamp, n)
		}
		candidate := filepath.Join(base, name)
		err := os.Mkdir(candidate, 0o755)
		if err == nil {
			return candidate, nil
		}
		if os.IsExist(err) {
			continue
		}
		return "", err
	}
	return "", fmt.Errorf("failed to allocate unique backup directory under %s", base)
}

func copyFilePreservePerm(src, dst string, info os.FileInfo) error {
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	perm := info.Mode().Perm()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, perm)
}

// DiscardRequest describes a full safe discard operation (Design D5):
// backup tracked files -> restore tracked files -> move untracked files to OS trash.
type DiscardRequest struct {
	RepoRoot        string
	Items           []SCMItem
	BackupOnDiscard bool
	BackupOpts      BackupOptions
	Trasher         trash.Trasher
}

// EnqueueDiscard runs the safe discard sequence strictly serialized on the WriteQueue worker.
func (q *WriteQueue) EnqueueDiscard(req DiscardRequest) <-chan OpDoneMsg {
	paths := make([]string, 0, len(req.Items))
	for _, it := range req.Items {
		paths = append(paths, it.Path)
	}

	var backupDir string
	rawCh := q.Enqueue(WriteRequest{
		Kind:     OpDiscardTracked,
		RepoRoot: req.RepoRoot,
		Paths:    paths,
		CustomFn: func(ctx context.Context) error {
			var tracked []string
			var untracked []string
			for _, it := range req.Items {
				if it.Untracked {
					untracked = append(untracked, it.Path)
				} else {
					tracked = append(tracked, it.Path)
				}
			}

			// Step 1: Backup tracked files before discarding anything.
			if req.BackupOnDiscard && len(tracked) > 0 {
				bOpts := req.BackupOpts
				if bOpts.RepoRoot == "" {
					bOpts.RepoRoot = req.RepoRoot
				}
				dir, err := BackupTrackedFiles(bOpts, tracked)
				backupDir = dir
				if err != nil {
					// Abort the entire discard (neither tracked nor untracked touched).
					return err
				}
			}

			var errs []error

			// Step 2: Restore tracked files via batched git restore --worktree with index.lock retries.
			if len(tracked) > 0 {
				for _, chunk := range chunkPaths(tracked, q.batchSize()) {
					if err := q.runWithLockRetry(ctx, req.RepoRoot, RestoreWorktreeArgs(chunk)); err != nil {
						errs = append(errs, err)
					}
				}
			}

			// Step 3: Move untracked files/directories to OS trash (never fall back to delete).
			if len(untracked) > 0 {
				tr := req.Trasher
				if tr == nil {
					tr = trash.Default()
				}
				for _, rel := range untracked {
					cleanRel := strings.TrimSuffix(rel, "/")
					abs := filepath.Join(req.RepoRoot, filepath.FromSlash(cleanRel))
					if err := tr.MoveToTrash(abs); err != nil {
						errs = append(errs, err)
					}
				}
			}

			return errors.Join(errs...)
		},
	})

	outCh := make(chan OpDoneMsg, 1)
	go func() {
		msg := <-rawCh
		msg.BackupDir = backupDir
		outCh <- msg
	}()
	return outCh
}
