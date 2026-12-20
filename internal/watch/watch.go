package watch

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sudabon/codeview/internal/textenc"
)

const (
	// DefaultDebounce is the default event coalescing window (SPEC §13.2).
	DefaultDebounce = 300 * time.Millisecond
	// DefaultFallbackPollInterval is used when native watching is unavailable and poll_interval_sec == 0 (Design D10).
	DefaultFallbackPollInterval = 3 * time.Second
)

// Batch is a debounced bundle of changed filesystem paths or a poll tick.
type Batch struct {
	Paths  []string
	IsPoll bool
}

// Watcher monitors one or more directory roots and emits debounced change batches.
type Watcher interface {
	Start(roots []string) (<-chan Batch, error)
	Close() error
}

// Options configures watcher construction (Design D8, D9, D10).
type Options struct {
	Enabled         bool
	Debounce        time.Duration
	PollIntervalSec int
	Exclude         []string
	IsIgnoredDir    func(absPath string) bool
	NewTicker       TickerFactory // injectable for unit tests
}

// ChangedMsg is the Bubble Tea message produced from a debounced watch Batch
// after applying SPEC §13.2 classification rules.
type ChangedMsg struct {
	Paths                  []string
	IsPoll                 bool
	StatusNeeded           bool
	ClearIgnoreCache       bool
	ClearEditorConfigCache bool
	ReloadDirs             []string
	ReloadTabs             []string
	AffectedNFC            map[string]bool
}

// ClassifyContext provides the current workbench state needed to classify
// raw watch paths according to SPEC §13.2.
type ClassifyContext struct {
	RootDir      string
	RepoRoot     string
	GitDir       string
	ExpandedDirs map[string]bool // cleaned absolute paths
	OpenTabs     map[string]bool // cleaned absolute paths
}

// Classify is a pure function implementing the SPEC §13.2 event dispatch table:
//   - .git/objects/ and .git/logs/ -> ignored
//   - .git/index, .git/HEAD, .git/refs/*, .git/MERGE_HEAD -> StatusNeeded
//   - .gitignore, .git/info/exclude -> ClearIgnoreCache + StatusNeeded
//   - direct child of an expanded directory -> ReloadDirs + StatusNeeded
//   - open tab path -> ReloadTabs + StatusNeeded
//   - any other worktree path -> StatusNeeded
func Classify(paths []string, ctx ClassifyContext) ChangedMsg {
	msg := ChangedMsg{
		Paths:       paths,
		AffectedNFC: make(map[string]bool),
	}
	if len(paths) == 0 {
		return msg
	}

	// Build canonical symlink-resolved lookups alongside raw paths so macOS
	// /var vs /private/var differences match reliably.
	gitDirClean := cleanOrEmpty(ctx.GitDir)
	gitDirCanon := evalOrClean(ctx.GitDir)

	expandedCanon := make(map[string]string, len(ctx.ExpandedDirs)*2)
	for d := range ctx.ExpandedDirs {
		c := filepath.Clean(d)
		expandedCanon[c] = c
		if ev := evalOrClean(c); ev != "" {
			expandedCanon[ev] = c
		}
	}

	tabsCanon := make(map[string]string, len(ctx.OpenTabs)*2)
	for t := range ctx.OpenTabs {
		c := filepath.Clean(t)
		tabsCanon[c] = c
		if ev := evalOrClean(c); ev != "" {
			tabsCanon[ev] = c
		}
		nfc := textenc.NormalizeNFC(c)
		tabsCanon[nfc] = c
		if ev := evalOrClean(c); ev != "" {
			tabsCanon[textenc.NormalizeNFC(ev)] = c
		}
	}

	reloadDirSet := make(map[string]bool)
	reloadTabSet := make(map[string]bool)

	for _, raw := range paths {
		if raw == "" {
			continue
		}
		p := filepath.Clean(raw)

		// 1. Check if the path is inside the repository's .git directory.
		if relGit, insideGit := relInsideGitDir(p, gitDirClean, gitDirCanon); insideGit {
			relSlash := filepath.ToSlash(relGit)
			switch {
			case relSlash == "objects" || strings.HasPrefix(relSlash, "objects/"),
				relSlash == "logs" || strings.HasPrefix(relSlash, "logs/"):
				// Ignored per SPEC §13.2
				continue
			case relSlash == "info/exclude":
				msg.ClearIgnoreCache = true
				msg.StatusNeeded = true
			case relSlash == "index" || relSlash == "HEAD" || relSlash == "MERGE_HEAD" ||
				relSlash == "refs" || strings.HasPrefix(relSlash, "refs/"):
				msg.StatusNeeded = true
			default:
				// Other internal git files (e.g., index.lock) are ignored.
				continue
			}
			continue
		}

		// 2. Worktree path.
		base := filepath.Base(p)
		if base == ".gitignore" {
			msg.ClearIgnoreCache = true
			msg.StatusNeeded = true
		}
		if base == ".editorconfig" {
			msg.ClearEditorConfigCache = true
		}

		// Check expanded directory match (either direct child or directory itself).
		parent := filepath.Dir(p)
		if origDir, ok := expandedCanon[parent]; ok {
			reloadDirSet[origDir] = true
		} else if origDir, ok := expandedCanon[evalOrClean(parent)]; ok {
			reloadDirSet[origDir] = true
		}
		if origDir, ok := expandedCanon[p]; ok {
			reloadDirSet[origDir] = true
		} else if origDir, ok := expandedCanon[evalOrClean(p)]; ok {
			reloadDirSet[origDir] = true
		}

		// Check open tab match.
		if origTab, ok := tabsCanon[p]; ok {
			reloadTabSet[origTab] = true
		} else if origTab, ok := tabsCanon[textenc.NormalizeNFC(p)]; ok {
			reloadTabSet[origTab] = true
		} else if ev := evalOrClean(p); ev != "" {
			if origTab, ok := tabsCanon[ev]; ok {
				reloadTabSet[origTab] = true
			} else if origTab, ok := tabsCanon[textenc.NormalizeNFC(ev)]; ok {
				reloadTabSet[origTab] = true
			}
		}

		msg.AffectedNFC[textenc.NormalizeNFC(p)] = true
		if ev := evalOrClean(p); ev != "" {
			msg.AffectedNFC[textenc.NormalizeNFC(ev)] = true
		}
		msg.StatusNeeded = true
	}

	if len(reloadDirSet) > 0 {
		msg.ReloadDirs = make([]string, 0, len(reloadDirSet))
		for d := range reloadDirSet {
			msg.ReloadDirs = append(msg.ReloadDirs, d)
		}
		sort.Strings(msg.ReloadDirs)
	}
	if len(reloadTabSet) > 0 {
		msg.ReloadTabs = make([]string, 0, len(reloadTabSet))
		for t := range reloadTabSet {
			msg.ReloadTabs = append(msg.ReloadTabs, t)
		}
		sort.Strings(msg.ReloadTabs)
	}

	return msg
}

func relInsideGitDir(p, gitDirClean, gitDirCanon string) (string, bool) {
	if gitDirClean != "" {
		if rel, ok := strictRel(gitDirClean, p); ok {
			return rel, true
		}
	}
	if gitDirCanon != "" && gitDirCanon != gitDirClean {
		if rel, ok := strictRel(gitDirCanon, p); ok {
			return rel, true
		}
	}
	// Fallback check for a nested "/.git/" path segment if GitDir wasn't configured.
	slash := filepath.ToSlash(p)
	if idx := strings.Index(slash, "/.git/"); idx >= 0 {
		return slash[idx+len("/.git/"):], true
	}
	if strings.HasSuffix(slash, "/.git") {
		return ".", true
	}
	return "", false
}

func strictRel(base, target string) (string, bool) {
	if base == "" || target == "" {
		return "", false
	}
	if target == base {
		return ".", true
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

func cleanOrEmpty(p string) string {
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

func evalOrClean(p string) string {
	if p == "" {
		return ""
	}
	clean := filepath.Clean(p)
	if ev, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(ev)
	}
	// Resolve symlinks on the parent directory if the leaf does not exist yet
	// (e.g., deleted file events or non-existent paths on macOS /var -> /private/var).
	dir, base := filepath.Split(clean)
	if dir != "" && dir != clean {
		if evDir, err := filepath.EvalSymlinks(filepath.Clean(dir)); err == nil {
			return filepath.Join(filepath.Clean(evDir), base)
		}
	}
	return clean
}

// Debouncer coalesces raw path events over a fixed window into deduplicated Batch values.
type Debouncer struct {
	window time.Duration
	in     chan string
	out    chan Batch
	done   chan struct{}
	once   sync.Once
}

// NewDebouncer starts a debouncer goroutine with the given window duration.
func NewDebouncer(window time.Duration) *Debouncer {
	if window <= 0 {
		window = DefaultDebounce
	}
	d := &Debouncer{
		window: window,
		in:     make(chan string, 256),
		out:    make(chan Batch, 16),
		done:   make(chan struct{}),
	}
	go d.loop()
	return d
}

// Push enqueues a path event without blocking indefinitely.
func (d *Debouncer) Push(p string) {
	if p == "" {
		return
	}
	select {
	case <-d.done:
	case d.in <- p:
	default:
		// Channel saturated under extreme event burst; keep moving.
	}
}

// Out returns the debounced batch channel.
func (d *Debouncer) Out() <-chan Batch {
	return d.out
}

// Close stops the debouncer goroutine and closes Out.
func (d *Debouncer) Close() {
	d.once.Do(func() {
		close(d.done)
	})
}

func (d *Debouncer) loop() {
	defer close(d.out)
	pending := make(map[string]struct{})
	var timer *time.Timer
	var timerC <-chan time.Time

	flush := func() {
		if len(pending) == 0 {
			return
		}
		paths := make([]string, 0, len(pending))
		for p := range pending {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		clear(pending)
		select {
		case d.out <- Batch{Paths: paths}:
		case <-d.done:
		}
	}

	for {
		select {
		case <-d.done:
			if timer != nil {
				timer.Stop()
			}
			return
		case p := <-d.in:
			pending[p] = struct{}{}
			if timer == nil {
				timer = time.NewTimer(d.window)
				timerC = timer.C
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(d.window)
			}
		case <-timerC:
			timer = nil
			timerC = nil
			flush()
		}
	}
}

// New constructs the appropriate Watcher for the current OS and watch options (Design D8, D10):
//   - Enabled == false -> returns (nil, nil) (neither native watch nor polling)
//   - Native watcher available + PollIntervalSec == 0 -> native watcher only
//   - Native watcher available + PollIntervalSec > 0  -> native watcher + poll watcher combined
//   - Native watcher unavailable -> poll watcher at PollIntervalSec (or 3s when 0)
func New(opts Options) (Watcher, error) {
	if !opts.Enabled {
		return nil, nil
	}
	if opts.Debounce <= 0 {
		opts.Debounce = DefaultDebounce
	}

	native, nativeOK := newPlatformWatcher(opts)
	if nativeOK && native != nil {
		if opts.PollIntervalSec > 0 {
			poll := NewPollWatcher(time.Duration(opts.PollIntervalSec)*time.Second, opts.NewTicker)
			return NewCompositeWatcher(native, poll), nil
		}
		return native, nil
	}

	interval := DefaultFallbackPollInterval
	if opts.PollIntervalSec > 0 {
		interval = time.Duration(opts.PollIntervalSec) * time.Second
	}
	return NewPollWatcher(interval, opts.NewTicker), nil
}

// WatchRoots returns the deduplicated list of directories to watch:
// rootDir, plus gitDir when gitDir lies outside rootDir (SPEC file-watching).
func WatchRoots(rootDir, gitDir string) []string {
	rootClean := cleanOrEmpty(rootDir)
	if rootClean == "" {
		return nil
	}
	roots := []string{rootClean}
	if gitDir == "" {
		return roots
	}
	gitClean := filepath.Clean(gitDir)
	// Check whether gitDir is already inside rootDir (raw or symlink-resolved).
	if _, inside := strictRel(rootClean, gitClean); inside {
		return roots
	}
	if _, inside := strictRel(evalOrClean(rootClean), evalOrClean(gitClean)); inside {
		return roots
	}
	roots = append(roots, gitClean)
	return roots
}
