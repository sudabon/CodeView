//go:build linux

package watch

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
)

const inotifyMaxWatchesPath = "/proc/sys/fs/inotify/max_user_watches"

// FSNotifyWatcher implements Linux directory watching with automatic fallback to
// polling when the directory count exceeds fs.inotify.max_user_watches (SPEC §13.1).
type FSNotifyWatcher struct {
	opts           Options
	maxWatches     int // <= 0 reads /proc/sys/fs/inotify/max_user_watches
	fsw            *fsnotify.Watcher
	fallbackPoll   *PollWatcher
	deb            *Debouncer
	done           chan struct{}
	once           sync.Once
}

func newPlatformWatcher(opts Options) (Watcher, bool) {
	return &FSNotifyWatcher{
		opts: opts,
		done: make(chan struct{}),
	}, true
}

func readMaxUserWatches() int {
	data, err := os.ReadFile(inotifyMaxWatchesPath)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func (w *FSNotifyWatcher) watchLimit() int {
	if w.maxWatches > 0 {
		return w.maxWatches
	}
	limit := readMaxUserWatches()
	if limit <= 0 {
		return 0
	}
	// Reserve 20% headroom for other processes on the system.
	if limit > 100 {
		return (limit * 80) / 100
	}
	return limit
}

func (w *FSNotifyWatcher) shouldSkipDir(dirPath, name string, isRoot bool) bool {
	if isRoot {
		return false
	}
	for _, pat := range w.opts.Exclude {
		if pat == "" {
			continue
		}
		if matched, err := filepath.Match(pat, name); err == nil && matched {
			return true
		}
	}
	if w.opts.IsIgnoredDir != nil && w.opts.IsIgnoredDir(dirPath) {
		return true
	}
	return false
}

// Start registers directories under roots with fsnotify, falling back to polling
// if the directory count exceeds max_user_watches or ENOSPC occurs.
func (w *FSNotifyWatcher) Start(roots []string) (<-chan Batch, error) {
	if len(roots) == 0 {
		ch := make(chan Batch)
		close(ch)
		return ch, nil
	}

	limit := w.watchLimit()
	dirs := make([]string, 0, 64)
	exceeded := false

	for _, root := range roots {
		if root == "" {
			continue
		}
		rootClean := filepath.Clean(root)
		// If this root is a .git directory, watch only metadata directories (not objects/logs).
		if filepath.Base(rootClean) == ".git" {
			for _, sub := range []string{rootClean, filepath.Join(rootClean, "refs"), filepath.Join(rootClean, "info")} {
				if info, err := os.Stat(sub); err == nil && info.IsDir() {
					dirs = append(dirs, sub)
				}
			}
			continue
		}

		err := filepath.WalkDir(rootClean, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			isRoot := p == rootClean
			if w.shouldSkipDir(p, d.Name(), isRoot) {
				return filepath.SkipDir
			}
			dirs = append(dirs, p)
			if limit > 0 && len(dirs) > limit {
				exceeded = true
				return errors.New("watch limit exceeded")
			}
			return nil
		})
		if exceeded || err != nil && exceeded {
			break
		}
	}

	if exceeded {
		return w.startFallbackPoll(roots)
	}

	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return w.startFallbackPoll(roots)
	}

	for _, d := range dirs {
		if addErr := fsw.Add(d); addErr != nil {
			if errors.Is(addErr, syscall.ENOSPC) || errors.Is(addErr, syscall.EMFILE) {
				_ = fsw.Close()
				return w.startFallbackPoll(roots)
			}
		}
	}

	w.fsw = fsw
	w.deb = NewDebouncer(w.opts.Debounce)

	go func() {
		for {
			select {
			case <-w.done:
				return
			case ev, ok := <-fsw.Events:
				if !ok {
					return
				}
				if ev.Name == "" {
					continue
				}
				// Register newly created directories dynamically.
				if ev.Has(fsnotify.Create) {
					if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
						if !w.shouldSkipDir(ev.Name, filepath.Base(ev.Name), false) {
							_ = fsw.Add(ev.Name)
						}
					}
				}
				w.deb.Push(filepath.Clean(ev.Name))
			case _, ok := <-fsw.Errors:
				if !ok {
					return
				}
			}
		}
	}()

	return w.deb.Out(), nil
}

func (w *FSNotifyWatcher) startFallbackPoll(roots []string) (<-chan Batch, error) {
	interval := DefaultFallbackPollInterval
	if w.opts.PollIntervalSec > 0 {
		interval = time.Duration(w.opts.PollIntervalSec) * time.Second
	}
	w.fallbackPoll = NewPollWatcher(interval, w.opts.NewTicker)
	return w.fallbackPoll.Start(roots)
}

// Close stops the fsnotify watcher or fallback poller.
func (w *FSNotifyWatcher) Close() error {
	var firstErr error
	w.once.Do(func() {
		close(w.done)
		if w.fsw != nil {
			firstErr = w.fsw.Close()
		}
		if w.deb != nil {
			w.deb.Close()
		}
		if w.fallbackPoll != nil {
			if err := w.fallbackPoll.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	})
	return firstErr
}
