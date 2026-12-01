package main

import (
	"context"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// snapshot is one published set of synthetic levels, normalized to [0, 1]. It
// is never changed after publication, so the view can read it without a lock.
type snapshot struct {
	At      time.Duration // elapsed time the levels were computed for
	Updates uint64        // snapshots published so far, this one included
	Mono    [1]float64
	Stereo  [2]float64
	Bank    [8]float64
}

// feed is the application's synthetic level source. Its task samples levels
// from monotonic elapsed time at a fixed interval and publishes each snapshot.
// The view reads and controls it on the UI thread; everything shared is under mu.
type feed struct {
	interval time.Duration
	elapsed  func() time.Duration // monotonic time since the feed started

	mu      sync.Mutex
	current *snapshot
	paused  bool
	dropped bool

	wake  chan struct{} // capacity 1: a control change for the task to notice
	ticks atomic.Uint64 // ticker deliveries the task handled, for the pause test
}

// dropFactor scales levels while the drop is on: low enough that every
// meter's peak visibly falls back to the new level.
const dropFactor = 0.12

func newFeed(interval time.Duration) *feed {
	start := time.Now()
	return newFeedClock(interval, func() time.Duration { return time.Since(start) })
}

func newFeedClock(interval time.Duration, elapsed func() time.Duration) *feed {
	return &feed{interval: interval, elapsed: elapsed, current: &snapshot{}, wake: make(chan struct{}, 1)}
}

// Snapshot returns the latest published levels; any goroutine.
func (f *feed) Snapshot() *snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.current
}

// Controls reports whether the feed is paused and its levels dropped; any goroutine.
func (f *feed) Controls() (paused, dropped bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.paused, f.dropped
}

// SetPaused stops or restarts sampling. A paused feed publishes nothing and
// wakes for nothing until it is resumed or canceled.
func (f *feed) SetPaused(paused bool) {
	f.mu.Lock()
	f.paused = paused
	f.mu.Unlock()
	f.notify()
}

// SetDropped scales the levels sampled from now on. A paused feed keeps its
// last levels until it resumes.
func (f *feed) SetDropped(dropped bool) {
	f.mu.Lock()
	f.dropped = dropped
	f.mu.Unlock()
}

func (f *feed) notify() {
	select {
	case f.wake <- struct{}{}:
	default: // a change is already waiting to be noticed
	}
}

func (f *feed) isPaused() bool {
	paused, _ := f.Controls()
	return paused
}

// run samples until ctx is canceled, calling publish after each snapshot, from
// this goroutine. While paused it stops its ticker and blocks. Resuming
// samples at once from the current elapsed time: missed ticks are never replayed.
func (f *feed) run(ctx context.Context, publish func() error) error {
	for {
		for f.isPaused() {
			select {
			case <-ctx.Done():
				return nil
			case <-f.wake:
			}
		}
		f.sample(publish)
		ticker := time.NewTicker(f.interval)
		for !f.isPaused() {
			select {
			case <-ctx.Done():
				ticker.Stop()
				return nil
			case <-f.wake:
			case <-ticker.C:
				f.ticks.Add(1)
				if !f.isPaused() {
					f.sample(publish)
				}
			}
		}
		ticker.Stop()
	}
}

func (f *feed) sample(publish func() error) {
	at := f.elapsed()
	f.mu.Lock()
	s := &snapshot{At: at, Updates: f.current.Updates + 1}
	levels(at.Seconds(), f.dropped, s)
	f.current = s
	f.mu.Unlock()
	_ = publish() // dfx2.ErrClosed from a window closing meanwhile is expected
}

// levels fills s with dfx's gallery signals: sums of sines at different rates
// and phases, so every channel moves on its own, with occasional full-scale
// peaks. They are synthetic normalized values, not audio.
func levels(t float64, dropped bool, s *snapshot) {
	scale := 1.0
	if dropped {
		scale = dropFactor
	}
	clip := func(v float64, peak bool) float64 {
		if peak {
			v = 1
		}
		return min(max(v*scale, 0), 1)
	}
	s.Mono[0] = clip(0.3+0.3*math.Sin(t*2)+0.2*math.Sin(t*5), math.Sin(t*0.5) > 0.95)
	s.Stereo[0] = clip(0.3+0.35*math.Sin(t*2.5)+0.15*math.Sin(t*7), math.Sin(t*0.7) > 0.97)
	s.Stereo[1] = clip(0.3+0.35*math.Sin(t*2.5+0.5)+0.15*math.Sin(t*6), math.Sin(t*0.8) > 0.97)
	for i := range s.Bank {
		freq, phase := 1.5+float64(i)*0.3, float64(i)*0.4
		s.Bank[i] = clip(0.2+0.4*math.Sin(t*freq+phase)+0.2*math.Sin(t*freq*2+phase), math.Sin(t*0.3+float64(i)*0.7) > 0.98)
	}
}
