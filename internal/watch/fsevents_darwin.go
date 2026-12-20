//go:build darwin && cgo

package watch

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsevents"
)

// FSEventsWatcher implements recursive macOS watching via github.com/fsnotify/fsevents.
type FSEventsWatcher struct {
	debounce time.Duration
	stream   *fsevents.EventStream
	deb      *Debouncer
	done     chan struct{}
	once     sync.Once
}

func newPlatformWatcher(opts Options) (Watcher, bool) {
	return &FSEventsWatcher{
		debounce: opts.Debounce,
		done:     make(chan struct{}),
	}, true
}

// Start begins recursively watching all roots via macOS FSEvents.
func (w *FSEventsWatcher) Start(roots []string) (<-chan Batch, error) {
	if len(roots) == 0 {
		ch := make(chan Batch)
		close(ch)
		return ch, nil
	}
	resolved := make([]string, 0, len(roots))
	for _, r := range roots {
		if r == "" {
			continue
		}
		resolved = append(resolved, evalOrClean(r))
	}

	es := &fsevents.EventStream{
		Paths:   resolved,
		Latency: 50 * time.Millisecond,
		Flags:   fsevents.FileEvents | fsevents.WatchRoot,
	}
	es.Start()
	w.stream = es
	w.deb = NewDebouncer(w.debounce)

	go func() {
		for {
			select {
			case <-w.done:
				return
			case events, ok := <-es.Events:
				if !ok {
					return
				}
				for _, ev := range events {
					p := ev.Path
					if p == "" {
						continue
					}
					if !strings.HasPrefix(p, "/") {
						p = "/" + p
					}
					w.deb.Push(filepath.Clean(p))
				}
			}
		}
	}()

	return w.deb.Out(), nil
}

// Close stops the FSEvents stream and debouncer.
func (w *FSEventsWatcher) Close() error {
	w.once.Do(func() {
		close(w.done)
		if w.stream != nil {
			w.stream.Stop()
		}
		if w.deb != nil {
			w.deb.Close()
		}
	})
	return nil
}
