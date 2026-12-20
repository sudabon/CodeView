package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

const (
	// DefaultReadTimeout is the timeout applied to read-only git commands (SPEC §12.1).
	DefaultReadTimeout = 10 * time.Second
	// DefaultWriteTimeout is the timeout applied to write git commands (SPEC §12.1).
	DefaultWriteTimeout = 30 * time.Second
)

// LogFunc records debug log entries (e.g. app.Logger.Logf).
type LogFunc func(format string, args ...any)

// Runner executes git CLI subprocesses with safe environment variables,
// common options, timeouts, debug logging, and in-flight command counting.
type Runner struct {
	// GitBin is the git executable name or path. Defaults to "git".
	GitBin string
	// ReadTimeout overrides DefaultReadTimeout when > 0.
	ReadTimeout time.Duration
	// WriteTimeout overrides DefaultWriteTimeout when > 0.
	WriteTimeout time.Duration
	// Log receives debug log entries when non-nil.
	Log LogFunc

	inFlight atomic.Int32
}

// NewRunner returns a Runner configured with SPEC §12.1 defaults.
func NewRunner(logFn LogFunc) *Runner {
	return &Runner{
		GitBin:       "git",
		ReadTimeout:  DefaultReadTimeout,
		WriteTimeout: DefaultWriteTimeout,
		Log:          logFn,
	}
}

func (r *Runner) gitBin() string {
	if r != nil && r.GitBin != "" {
		return r.GitBin
	}
	return "git"
}

func (r *Runner) timeoutFor(write bool) time.Duration {
	if write {
		if r != nil && r.WriteTimeout > 0 {
			return r.WriteTimeout
		}
		return DefaultWriteTimeout
	}
	if r != nil && r.ReadTimeout > 0 {
		return r.ReadTimeout
	}
	return DefaultReadTimeout
}

// LookPath checks whether the git executable can be found.
func (r *Runner) LookPath() (string, error) {
	return exec.LookPath(r.gitBin())
}

// InFlight returns the number of currently executing git commands.
func (r *Runner) InFlight() int {
	if r == nil {
		return 0
	}
	return int(r.inFlight.Load())
}

// RunOptions configures a single git subprocess invocation.
type RunOptions struct {
	// Dir is the working directory for the git process.
	Dir string
	// Args are the git subcommand and arguments (excluding the global -c core.quotepath=off).
	Args []string
	// Stdin is optional standard input fed to the git process.
	Stdin []byte
	// Write marks a write command (omits GIT_OPTIONAL_LOCKS=0 and uses WriteTimeout).
	Write bool
	// AllowExitCodes lists non-zero exit codes treated as normal (non-error) outcomes.
	AllowExitCodes []int
}

// RunResult holds the captured output and timing of a git command.
type RunResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
	Duration time.Duration
}

// GitError describes a failed or timed-out git subprocess execution.
type GitError struct {
	Args     []string
	ExitCode int
	Stderr   string
	TimedOut bool
	Err      error
}

// Error implements error, returning a concise single-line summary suitable for toasts.
func (e *GitError) Error() string {
	return e.FirstLine()
}

// Unwrap returns the underlying execution error.
func (e *GitError) Unwrap() error {
	return e.Err
}

// FirstLine returns the first non-empty line of stderr (for toast display, SPEC §12.4),
// or a fallback error string if stderr is empty.
func (e *GitError) FirstLine() string {
	if e == nil {
		return ""
	}
	for _, line := range strings.Split(strings.ReplaceAll(e.Stderr, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}
	if e.TimedOut {
		return "git コマンドがタイムアウトしました"
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("git exited with status %d", e.ExitCode)
}

// FullStderr returns the full standard error output, falling back to Error() if empty.
func (e *GitError) FullStderr() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Stderr) != "" {
		return strings.TrimRight(e.Stderr, "\r\n")
	}
	return e.FirstLine()
}

// FormatError extracts the toast first line and full log/overlay text for any git error.
func FormatError(err error) (toastLine string, fullDetail string) {
	if err == nil {
		return "", ""
	}
	var lockErr *IndexLockError
	if errors.As(err, &lockErr) {
		full := lockErr.Error()
		var ge *GitError
		if errors.As(lockErr.Cause, &ge) && ge.FullStderr() != "" {
			full = lockErr.Error() + "\n" + ge.FullStderr()
		}
		return lockErr.Error(), full
	}
	var ge *GitError
	if errors.As(err, &ge) {
		return ge.FirstLine(), ge.FullStderr()
	}
	s := strings.TrimSpace(err.Error())
	first := s
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		first = strings.TrimSpace(s[:idx])
	}
	return first, s
}

// Run executes git with the configured safety flags, environment variables, and timeout.
func (r *Runner) Run(ctx context.Context, opts RunOptions) (RunResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := r.timeoutFor(opts.Write)
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	fullArgs := make([]string, 0, len(opts.Args)+2)
	fullArgs = append(fullArgs, "-c", "core.quotepath=off")
	fullArgs = append(fullArgs, opts.Args...)

	cmd := exec.CommandContext(runCtx, r.gitBin(), fullArgs...)
	cmd.WaitDelay = 200 * time.Millisecond
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	cmd.Env = buildEnv(os.Environ(), opts.Write)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if len(opts.Stdin) > 0 {
		cmd.Stdin = bytes.NewReader(opts.Stdin)
	}

	r.inFlight.Add(1)
	start := time.Now()
	err := cmd.Run()
	dur := time.Since(start)
	r.inFlight.Add(-1)

	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	res := RunResult{
		Stdout:   stdout.Bytes(),
		Stderr:   stderr.Bytes(),
		ExitCode: exitCode,
		Duration: dur,
	}

	if r.Log != nil {
		stderrStr := strings.TrimRight(string(res.Stderr), "\r\n")
		if stderrStr != "" {
			r.Log("git %s (exit=%d dur=%s)\nstderr:\n%s", strings.Join(fullArgs, " "), exitCode, dur.Round(time.Millisecond), stderrStr)
		} else {
			r.Log("git %s (exit=%d dur=%s)", strings.Join(fullArgs, " "), exitCode, dur.Round(time.Millisecond))
		}
	}

	if err == nil {
		return res, nil
	}

	timedOut := errors.Is(runCtx.Err(), context.DeadlineExceeded)
	if !timedOut && exitCode >= 0 && isAllowedExitCode(exitCode, opts.AllowExitCodes) {
		return res, nil
	}

	return res, &GitError{
		Args:     fullArgs,
		ExitCode: exitCode,
		Stderr:   string(res.Stderr),
		TimedOut: timedOut,
		Err:      err,
	}
}

func isAllowedExitCode(code int, allowed []int) bool {
	for _, a := range allowed {
		if a == code {
			return true
		}
	}
	return false
}

// buildEnv constructs the subprocess environment with GIT_TERMINAL_PROMPT=0 always
// and GIT_OPTIONAL_LOCKS=0 for read-only commands.
func buildEnv(base []string, write bool) []string {
	out := make([]string, 0, len(base)+2)
	for _, kv := range base {
		if strings.HasPrefix(kv, "GIT_TERMINAL_PROMPT=") {
			continue
		}
		if !write && strings.HasPrefix(kv, "GIT_OPTIONAL_LOCKS=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "GIT_TERMINAL_PROMPT=0")
	if !write {
		out = append(out, "GIT_OPTIONAL_LOCKS=0")
	}
	return out
}
