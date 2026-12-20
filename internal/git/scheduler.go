package git

import (
	"context"
	"sync"
)

// DefaultUntrackedLimit is the threshold above which --untracked-files=all falls back to normal (SPEC §12.2).
const DefaultUntrackedLimit = 5000

// StatusMsg carries the result of an asynchronous git status execution.
type StatusMsg struct {
	Seq                uint64
	Parsed             ParsedStatus
	Derived            DerivedStatus
	UntrackedCollapsed bool // true when untracked count exceeded limit and fell back to normal
	Err                error
}

// StatusScheduler enforces single-flight status execution with a dirty flag
// and monotonic sequence numbers so stale results are discarded (Design D3).
type StatusScheduler struct {
	mu         sync.Mutex
	running    bool
	dirty      bool
	nextSeq    uint64
	appliedSeq uint64
}

// NewStatusScheduler creates an idle StatusScheduler.
func NewStatusScheduler() *StatusScheduler {
	return &StatusScheduler{}
}

// Request asks to run a status refresh.
// If no run is in flight, it returns (seq, true) and the caller must invoke Finish when done.
// If a run is already in flight, it records the dirty flag and returns (0, false).
func (s *StatusScheduler) Request() (seq uint64, start bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		s.dirty = true
		return 0, false
	}
	s.running = true
	s.dirty = false
	s.nextSeq++
	return s.nextSeq, true
}

// Finish marks the in-flight run as completed.
// If one or more Requests arrived while running, it resets dirty and returns (nextSeq, true)
// so the caller starts exactly one follow-up run.
func (s *StatusScheduler) Finish() (nextSeq uint64, rerun bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dirty {
		s.dirty = false
		s.nextSeq++
		return s.nextSeq, true
	}
	s.running = false
	return 0, false
}

// Accept checks whether seq is newer than all previously applied results.
// If newer, it advances appliedSeq and returns true; otherwise it returns false (stale).
func (s *StatusScheduler) Accept(seq uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq <= s.appliedSeq {
		return false
	}
	s.appliedSeq = seq
	return true
}

// Running reports whether a status execution is currently in flight.
func (s *StatusScheduler) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// FetchStatus runs `git status --porcelain=v2 -z --branch --untracked-files=<mode>`,
// automatically retrying with `normal` if mode is `all` and untracked entries exceed limit.
func FetchStatus(ctx context.Context, runner *Runner, repoRoot, untrackedMode string, untrackedLimit int, seq uint64) StatusMsg {
	if runner == nil {
		runner = NewRunner(nil)
	}
	mode := untrackedMode
	switch mode {
	case UntrackedAll, UntrackedNormal, UntrackedNo:
	default:
		mode = UntrackedAll
	}
	if untrackedLimit <= 0 {
		untrackedLimit = DefaultUntrackedLimit
	}

	res, err := runner.Run(ctx, RunOptions{
		Dir:  repoRoot,
		Args: StatusArgs(mode),
	})
	if err != nil {
		return StatusMsg{Seq: seq, Err: err}
	}

	parsed := ParsePorcelainV2(res.Stdout)
	collapsed := false

	if mode == UntrackedAll {
		untrackedCount := 0
		for _, e := range parsed.Entries {
			if e.Kind == EntryUntracked {
				untrackedCount++
			}
		}
		if untrackedCount > untrackedLimit {
			res2, err2 := runner.Run(ctx, RunOptions{
				Dir:  repoRoot,
				Args: StatusArgs(UntrackedNormal),
			})
			if err2 != nil {
				return StatusMsg{Seq: seq, Err: err2}
			}
			parsed = ParsePorcelainV2(res2.Stdout)
			collapsed = true
		}
	}

	return StatusMsg{
		Seq:                seq,
		Parsed:             parsed,
		Derived:            BuildDerived(parsed),
		UntrackedCollapsed: collapsed,
	}
}
