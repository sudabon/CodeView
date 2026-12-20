package git

import "context"

// DiffMsg carries the raw output of an asynchronous git diff command.
type DiffMsg struct {
	Spec      DiffSpec
	Gen       uint64
	StatusSeq uint64
	Raw       []byte
	Err       error
}

// FetchDiff executes the git diff command described by spec inside repoRoot.
func FetchDiff(ctx context.Context, runner *Runner, repoRoot string, spec DiffSpec, gen, statusSeq uint64) DiffMsg {
	if runner == nil {
		runner = NewRunner(nil)
	}
	var allowed []int
	if spec.Untracked {
		// git diff --no-index exits with 1 when differences are found.
		allowed = []int{1}
	}
	res, err := runner.Run(ctx, RunOptions{
		Dir:            repoRoot,
		Args:           DiffArgs(spec),
		AllowExitCodes: allowed,
	})
	return DiffMsg{
		Spec:      spec,
		Gen:       gen,
		StatusSeq: statusSeq,
		Raw:       res.Stdout,
		Err:       err,
	}
}
