package git

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultWriteBatchSize is the maximum number of paths passed to a single
	// write git command invocation so huge folder/all operations stay within
	// OS argv limits and remain compatible with git >= 2.23 (Design D3).
	DefaultWriteBatchSize = 500

	// DefaultLockRetryInterval is the delay between index.lock retries (SPEC §12.3).
	DefaultLockRetryInterval = 200 * time.Millisecond

	// DefaultMaxLockRetries is the maximum number of retries after an index.lock failure (SPEC §12.3).
	DefaultMaxLockRetries = 3

	// IndexLockToastMessage is shown when all index.lock retries are exhausted (SPEC §12.3).
	IndexLockToastMessage = "他の git プロセスが実行中です。少し待ってから再実行してください"
)

// OpKind identifies a git write operation submitted to WriteQueue.
type OpKind int

const (
	OpStage OpKind = iota
	OpUnstage
	OpDiscardTracked
	OpCustom
)

// String returns a human-readable label for OpKind.
func (k OpKind) String() string {
	switch k {
	case OpStage:
		return "stage"
	case OpUnstage:
		return "unstage"
	case OpDiscardTracked:
		return "discard"
	default:
		return "custom"
	}
}

// OpDoneMsg carries the result of a completed write operation (SPEC §18.3, Design D1).
type OpDoneMsg struct {
	Kind                 OpKind
	Paths                []string
	BackupDir            string
	Err                  error
	StatusRefreshRequest bool
}

// IndexLockError wraps a git error caused by a persistent .git/index.lock conflict.
type IndexLockError struct {
	Cause error
}

// Error returns the user-facing retry-exhausted guidance message.
func (e *IndexLockError) Error() string {
	return IndexLockToastMessage
}

// Unwrap returns the underlying git error.
func (e *IndexLockError) Unwrap() error {
	return e.Cause
}

// IsIndexLockError reports whether err represents a git index.lock conflict
// (stderr contains both "index.lock" and "File exists", Design D2).
func IsIndexLockError(err error) bool {
	if err == nil {
		return false
	}
	var lockErr *IndexLockError
	if errors.As(err, &lockErr) {
		return true
	}
	var ge *GitError
	if errors.As(err, &ge) {
		return isIndexLockStderr(ge.Stderr)
	}
	return isIndexLockStderr(err.Error())
}

func isIndexLockStderr(stderr string) bool {
	return strings.Contains(stderr, "index.lock") && strings.Contains(stderr, "File exists")
}

// StageArgs builds `git add -- <paths>` arguments (SPEC §12.1).
func StageArgs(paths []string) []string {
	args := make([]string, 0, len(paths)+2)
	args = append(args, "add", "--")
	args = append(args, paths...)
	return args
}

// UnstageArgs builds `git restore --staged -- <paths>` when hasHEAD is true,
// or `git rm --cached -- <paths>` before the initial commit (SPEC §12.1, Design D4).
func UnstageArgs(hasHEAD bool, paths []string) []string {
	if hasHEAD {
		args := make([]string, 0, len(paths)+3)
		args = append(args, "restore", "--staged", "--")
		args = append(args, paths...)
		return args
	}
	args := make([]string, 0, len(paths)+3)
	args = append(args, "rm", "--cached", "--")
	args = append(args, paths...)
	return args
}

// RestoreWorktreeArgs builds `git restore --worktree -- <paths>` arguments (SPEC §12.1).
func RestoreWorktreeArgs(paths []string) []string {
	args := make([]string, 0, len(paths)+3)
	args = append(args, "restore", "--worktree", "--")
	args = append(args, paths...)
	return args
}

// ResolveHasHEAD determines whether the repository has at least one commit.
// It uses the latest BranchInfo.OID when available, falling back to HasHEAD
// (`git rev-parse --verify -q HEAD`) only when status has not been fetched yet (Design D4).
func ResolveHasHEAD(ctx context.Context, runner *Runner, repoRoot string, branch *BranchInfo) bool {
	if branch != nil && branch.OID != "" {
		return !branch.IsInitial()
	}
	return HasHEAD(ctx, runner, repoRoot)
}

// WriteRequest describes a single serialized git write operation.
type WriteRequest struct {
	Kind     OpKind
	RepoRoot string
	Paths    []string
	// Branch is optional cached status branch info used by OpUnstage to detect HEAD.
	Branch *BranchInfo
	// CustomFn allows tests or composite operations to run inside the serialized worker.
	// When non-nil, WriteQueue invokes CustomFn instead of building git args.
	CustomFn func(ctx context.Context) error
}

type queuedWrite struct {
	req  WriteRequest
	done chan OpDoneMsg
}

// WriteQueue executes git write operations strictly one at a time in FIFO order
// on a dedicated worker goroutine (SPEC §12.3, Design D1).
type WriteQueue struct {
	Runner        *Runner
	Timeout       time.Duration
	BatchSize     int
	RetryInterval time.Duration
	MaxRetries    int
	// OnStatusRefresh is invoked after every completed write (success or error).
	OnStatusRefresh func()

	mu       sync.Mutex
	cond     *sync.Cond
	pending  []queuedWrite
	closed   bool
	doneCh   chan struct{}
	inFlight atomic.Int32
}

// NewWriteQueue creates and starts a WriteQueue backed by a single worker goroutine.
func NewWriteQueue(runner *Runner, onStatusRefresh func()) *WriteQueue {
	if runner == nil {
		runner = NewRunner(nil)
	}
	q := &WriteQueue{
		Runner:          runner,
		Timeout:         DefaultWriteTimeout,
		BatchSize:       DefaultWriteBatchSize,
		RetryInterval:   DefaultLockRetryInterval,
		MaxRetries:      DefaultMaxLockRetries,
		OnStatusRefresh: onStatusRefresh,
		doneCh:          make(chan struct{}),
	}
	q.cond = sync.NewCond(&q.mu)
	go q.worker()
	return q
}

// InFlight reports the number of active or queued write operations.
func (q *WriteQueue) InFlight() int {
	if q == nil {
		return 0
	}
	return int(q.inFlight.Load())
}

// Enqueue appends req to the FIFO queue without blocking and returns a channel
// that receives exactly one OpDoneMsg when the operation completes.
func (q *WriteQueue) Enqueue(req WriteRequest) <-chan OpDoneMsg {
	ch := make(chan OpDoneMsg, 1)
	if q == nil {
		ch <- OpDoneMsg{Kind: req.Kind, Paths: cloneStrings(req.Paths), Err: errors.New("write queue is nil")}
		return ch
	}

	reqCopy := req
	reqCopy.Paths = cloneStrings(req.Paths)

	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		ch <- OpDoneMsg{Kind: reqCopy.Kind, Paths: reqCopy.Paths, Err: errors.New("write queue closed")}
		return ch
	}
	q.inFlight.Add(1)
	q.pending = append(q.pending, queuedWrite{req: reqCopy, done: ch})
	q.cond.Signal()
	q.mu.Unlock()
	return ch
}

// Close stops the worker goroutine after all previously enqueued items finish.
func (q *WriteQueue) Close() {
	if q == nil {
		return
	}
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		<-q.doneCh
		return
	}
	q.closed = true
	q.cond.Broadcast()
	q.mu.Unlock()
	<-q.doneCh
}

func (q *WriteQueue) worker() {
	defer close(q.doneCh)
	for {
		q.mu.Lock()
		for len(q.pending) == 0 && !q.closed {
			q.cond.Wait()
		}
		if len(q.pending) == 0 && q.closed {
			q.mu.Unlock()
			return
		}
		item := q.pending[0]
		q.pending[0] = queuedWrite{}
		q.pending = q.pending[1:]
		q.mu.Unlock()

		err := q.execute(item.req)
		if q.OnStatusRefresh != nil {
			q.OnStatusRefresh()
		}
		msg := OpDoneMsg{
			Kind:                 item.req.Kind,
			Paths:                item.req.Paths,
			Err:                  err,
			StatusRefreshRequest: true,
		}
		q.inFlight.Add(-1)
		item.done <- msg
	}
}

func (q *WriteQueue) timeout() time.Duration {
	if q.Timeout > 0 {
		return q.Timeout
	}
	return DefaultWriteTimeout
}

func (q *WriteQueue) batchSize() int {
	if q.BatchSize > 0 {
		return q.BatchSize
	}
	return DefaultWriteBatchSize
}

func (q *WriteQueue) retryInterval() time.Duration {
	if q.RetryInterval > 0 {
		return q.RetryInterval
	}
	return DefaultLockRetryInterval
}

func (q *WriteQueue) maxRetries() int {
	if q.MaxRetries >= 0 {
		return q.MaxRetries
	}
	return DefaultMaxLockRetries
}

func (q *WriteQueue) execute(req WriteRequest) error {
	ctx, cancel := context.WithTimeout(context.Background(), q.timeout())
	defer cancel()

	if req.CustomFn != nil {
		return req.CustomFn(ctx)
	}
	if len(req.Paths) == 0 {
		return nil
	}

	var hasHEAD bool
	if req.Kind == OpUnstage {
		hasHEAD = ResolveHasHEAD(ctx, q.Runner, req.RepoRoot, req.Branch)
	}

	chunks := chunkPaths(req.Paths, q.batchSize())
	var errs []error
	for _, chunk := range chunks {
		var args []string
		switch req.Kind {
		case OpStage:
			args = StageArgs(chunk)
		case OpUnstage:
			args = UnstageArgs(hasHEAD, chunk)
		case OpDiscardTracked:
			args = RestoreWorktreeArgs(chunk)
		default:
			return errors.New("unsupported git write operation")
		}
		if err := q.runWithLockRetry(ctx, req.RepoRoot, args); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (q *WriteQueue) runWithLockRetry(ctx context.Context, repoRoot string, args []string) error {
	maxRetries := q.maxRetries()
	interval := q.retryInterval()

	for attempt := 0; ; attempt++ {
		_, err := q.Runner.Run(ctx, RunOptions{
			Dir:   repoRoot,
			Args:  args,
			Write: true,
		})
		if err == nil {
			return nil
		}
		if !IsIndexLockError(err) {
			return err
		}
		if attempt >= maxRetries {
			return &IndexLockError{Cause: err}
		}

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return &IndexLockError{Cause: err}
		case <-timer.C:
		}
	}
}

func chunkPaths(paths []string, size int) [][]string {
	if len(paths) == 0 {
		return nil
	}
	if size <= 0 || len(paths) <= size {
		return [][]string{paths}
	}
	var out [][]string
	for start := 0; start < len(paths); start += size {
		end := start + size
		if end > len(paths) {
			end = len(paths)
		}
		out = append(out, paths[start:end])
	}
	return out
}

func cloneStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}
