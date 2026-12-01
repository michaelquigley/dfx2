// Command dfx2_example_meters is a meter gallery: mono, stereo and
// eight-channel groups of the framework's horizontal level meter, driven by a
// synthetic feed the application owns. Pause stops the feed; Drop lowers its
// levels so the meters' peaks can be seen falling.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/ui"
)

// rate is the feed's sampling rate, in snapshots per second.
const rate = 30

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	levels := newFeed(time.Second / rate)
	err := dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
		w, err := ui.Open(app, dfx2.WindowOptions{Title: "Meters", Width: 560, Height: 500}, func(f *ui.Frame) { view(f, levels) })
		if err != nil {
			return err
		}
		// The window owns the feed: closing it cancels the task.
		return w.Go("feed", func(ctx context.Context) error { return levels.run(ctx, w.Invalidate) })
	})
	// Closing the window ends Run. Signal cancellation alone is also a clean exit.
	if err != nil && !(cancellationOnly(err) && ctx.Err() != nil) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// cancellationOnly distinguishes ordinary cancellation from joined failures.
func cancellationOnly(err error) bool {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			if child != nil && !cancellationOnly(child) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return cancellationOnly(wrapped.Unwrap())
	}
	return err == context.Canceled
}

// view reads one snapshot and draws it. The controls come first, so the status
// line below them already shows a change made in this evaluation.
func view(f *ui.Frame, levels *feed) {
	s := levels.Snapshot()
	paused, dropped := levels.Controls()
	f.Row(ui.Layout{Gap: 24}, func(f *ui.Frame) {
		if v, changed := f.Checkbox("pause", "Pause", paused); changed {
			levels.SetPaused(v)
		}
		if v, changed := f.Checkbox("drop", "Drop levels", dropped); changed {
			levels.SetDropped(v)
		}
	})
	paused, dropped = levels.Controls()
	status := fmt.Sprintf("Running at %d Hz: %d snapshots, %.1f s.", rate, s.Updates, s.At.Seconds())
	if paused {
		status = fmt.Sprintf("Paused after %d snapshots. Peaks finish falling, then the window is idle.", s.Updates)
	}
	if dropped {
		status += " Levels dropped."
	}
	f.Label(status)
	group(f, "mono", "Mono", []string{"M"}, s.Mono[:])
	group(f, "stereo", "Stereo", []string{"L", "R"}, s.Stereo[:])
	bank := make([]string, len(s.Bank))
	for i := range bank {
		bank[i] = strconv.Itoa(i + 1)
	}
	group(f, "bank", "Eight channels", bank, s.Bank[:])
}

// group draws a titled set of labeled meters that share the window's width.
// Each meter's key is scoped by group and channel, so its retained peak
// belongs to that channel alone.
func group(f *ui.Frame, key, title string, names []string, values []float64) {
	f.Scope(key, func(f *ui.Frame) {
		f.Column(ui.Layout{Gap: 4}, func(f *ui.Frame) {
			f.Label(title)
			for i, name := range names {
				f.Scope(name, func(f *ui.Frame) {
					f.Row(ui.Layout{Gap: 8}, func(f *ui.Frame) {
						f.Column(ui.Layout{Width: 20}, func(f *ui.Frame) { f.Label(name) })
						f.Column(ui.Layout{Flex: 1}, func(f *ui.Frame) { f.Meter("level", values[i]) })
					})
				})
			}
		})
	})
}
