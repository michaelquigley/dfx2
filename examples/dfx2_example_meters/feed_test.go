package main

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

const wait = 5 * time.Second // guards a hang only; ordering comes from channels

// running starts a feed on a controllable clock with a 1 ms tick. Each publish
// sends its snapshot, so the test sees every update in order.
func running(t *testing.T) (*feed, *atomic.Int64, chan *snapshot, context.CancelFunc, chan error) {
	t.Helper()
	var now atomic.Int64
	f := newFeedClock(time.Millisecond, func() time.Duration { return time.Duration(now.Load()) })
	published := make(chan *snapshot, 4096)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.run(ctx, func() error { published <- f.Snapshot(); return nil }) }()
	t.Cleanup(cancel)
	return f, &now, published, cancel, done
}

func next(t *testing.T, published chan *snapshot) *snapshot {
	t.Helper()
	select {
	case s := <-published:
		return s
	case <-time.After(wait):
		t.Fatal("no snapshot published")
		return nil
	}
}

// quiet reports whether nothing was published during d.
func quiet(published chan *snapshot, d time.Duration) bool {
	select {
	case <-published:
		return false
	case <-time.After(d):
		return true
	}
}

func TestPauseStopsUpdatesAndWakeupsAndResumeDoesNotReplay(t *testing.T) {
	f, now, published, _, _ := running(t)
	for range 3 {
		next(t, published)
	}
	f.SetPaused(true)
	// A tick already in flight may still publish once; after that, nothing.
	for !quiet(published, 50*time.Millisecond) {
	}
	updates, ticks := f.Snapshot().Updates, f.ticks.Load()
	if !quiet(published, 100*time.Millisecond) || f.ticks.Load() != ticks {
		t.Fatalf("paused feed woke: ticks %d -> %d", ticks, f.ticks.Load())
	}
	// Ten seconds pass while paused. Resuming samples once, at once, for the
	// current elapsed time: one update, not a burst of missed ones.
	now.Add(int64(10 * time.Second))
	f.SetPaused(false)
	s := next(t, published)
	if s.At != 10*time.Second || s.Updates != updates+1 {
		t.Fatalf("resumed at %v with update %d, want %v and %d", s.At, s.Updates, 10*time.Second, updates+1)
	}
	next(t, published) // and the ticker runs again
}

func TestCancellationEndsTheFeedRunningOrPaused(t *testing.T) {
	for _, paused := range []bool{false, true} {
		f, _, published, cancel, done := running(t)
		next(t, published)
		if paused {
			f.SetPaused(true)
			for !quiet(published, 20*time.Millisecond) {
			}
		}
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("paused=%t: run returned %v", paused, err)
			}
		case <-time.After(wait):
			t.Fatalf("paused=%t: run did not return", paused)
		}
		for len(published) > 0 {
			<-published
		}
		if !quiet(published, 20*time.Millisecond) {
			t.Fatalf("paused=%t: published after run returned", paused)
		}
	}
}

// Every channel follows its own course: over a minute of samples no two
// channels match, though several may sit at zero at the same instant, as in
// dfx's gallery. Levels stay normalized, and the drop keeps them low.
func TestLevelsAreDistinctNormalizedAndDrop(t *testing.T) {
	const channels = 11
	var series [channels][]float64
	for step := range 600 {
		at := float64(step) / 10
		var s, d snapshot
		levels(at, false, &s)
		levels(at, true, &d)
		all := append(append(s.Mono[:], s.Stereo[:]...), s.Bank[:]...)
		dropped := append(append(d.Mono[:], d.Stereo[:]...), d.Bank[:]...)
		for i := range channels {
			if all[i] < 0 || all[i] > 1 || dropped[i] < 0 || dropped[i] > dropFactor {
				t.Fatalf("t=%v channel %d: level %v, dropped %v", at, i, all[i], dropped[i])
			}
			series[i] = append(series[i], all[i])
		}
	}
	for i := range channels {
		for j := i + 1; j < channels; j++ {
			if slices.Equal(series[i], series[j]) {
				t.Fatalf("channels %d and %d move together", i, j)
			}
		}
	}
}
