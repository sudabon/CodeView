package watch

import (
	"sync"
	"time"
)

// TickerFactory creates a ticker channel and a stop function (injectable for tests).
type TickerFactory func(d time.Duration) (<-chan time.Time, func())

func defaultTickerFactory(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTicker(d)
	return t.C, t.Stop
}

// PollWatcher emits Batch{IsPoll: true} on a fixed interval.
type PollWatcher struct {
	interval  time.Duration
	newTicker TickerFactory
	done      chan struct{}
	once      sync.Once
}

// NewPollWatcher creates a polling Watcher with the given interval and optional ticker factory.
func NewPollWatcher(interval time.Duration, tf TickerFactory) *PollWatcher {
	if interval <= 0 {
		interval = DefaultFallbackPollInterval
	}
	if tf == nil {
		tf = defaultTickerFactory
	}
	return &PollWatcher{
		interval:  interval,
		newTicker: tf,
		done:      make(chan struct{}),
	}
}

// Start begins emitting poll ticks until Close is called.
func (p *PollWatcher) Start(_ []string) (<-chan Batch, error) {
	out := make(chan Batch, 4)
	ch, stop := p.newTicker(p.interval)
	go func() {
		defer close(out)
		defer stop()
		for {
			select {
			case <-p.done:
				return
			case <-ch:
				select {
				case out <- Batch{IsPoll: true}:
				case <-p.done:
					return
				default:
					// Drop overlapping poll tick if consumer hasn't drained yet.
				}
			}
		}
	}()
	return out, nil
}

// Close stops the poll ticker.
func (p *PollWatcher) Close() error {
	p.once.Do(func() {
		close(p.done)
	})
	return nil
}

// CompositeWatcher merges batches from multiple Watchers (e.g. native + periodic poll).
type CompositeWatcher struct {
	watchers []Watcher
	done     chan struct{}
	once     sync.Once
}

// NewCompositeWatcher combines multiple Watchers into a single output channel.
func NewCompositeWatcher(watchers ...Watcher) *CompositeWatcher {
	return &CompositeWatcher{
		watchers: watchers,
		done:     make(chan struct{}),
	}
}

// Start starts all child watchers and fans their outputs into one channel.
func (c *CompositeWatcher) Start(roots []string) (<-chan Batch, error) {
	out := make(chan Batch, 16)
	var wg sync.WaitGroup
	started := make([]Watcher, 0, len(c.watchers))

	for _, w := range c.watchers {
		if w == nil {
			continue
		}
		ch, err := w.Start(roots)
		if err != nil {
			for _, s := range started {
				_ = s.Close()
			}
			return nil, err
		}
		started = append(started, w)
		wg.Add(1)
		go func(src <-chan Batch) {
			defer wg.Done()
			for {
				select {
				case <-c.done:
					return
				case b, ok := <-src:
					if !ok {
						return
					}
					select {
					case out <- b:
					case <-c.done:
						return
					}
				}
			}
		}(ch)
	}

	go func() {
		wg.Wait()
		close(out)
	}()
	return out, nil
}

// Close stops all child watchers.
func (c *CompositeWatcher) Close() error {
	var firstErr error
	c.once.Do(func() {
		close(c.done)
		for _, w := range c.watchers {
			if w != nil {
				if err := w.Close(); err != nil && firstErr == nil {
					firstErr = err
				}
			}
		}
	})
	return firstErr
}
