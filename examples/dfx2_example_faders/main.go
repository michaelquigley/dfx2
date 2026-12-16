// Command dfx2_example_faders is a small fader bank over four kinds of
// application value: a normalized level, a 15-bit integer, decibels with linear
// travel and a linear amplitude with an audio-style taper. The application
// keeps each value in its own units; only the call to Frame.Fader sees the
// normalized position, through the small conversions below.
package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/signal"
	"syscall"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/ui"
)

// bank is application state, read and changed only by the view on the UI thread.
type bank struct {
	level     float64 // normalized, 0 to 1
	raw       int     // 0 to 32767
	gain      float64 // dB, -60 to +12
	amplitude float64 // linear, 0 to 1
	scroll    ui.Scroll
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	b := &bank{level: 0.75, raw: 16384, gain: 0, amplitude: 0.25}
	err := dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
		_, err := ui.Open(app, dfx2.WindowOptions{Title: "Faders", Width: 620, Height: 400}, b.view)
		return err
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

func (b *bank) view(f *ui.Frame) {
	f.Label("Drag a fader, or scroll over it: Ctrl moves ten times as far, Alt a tenth. Tab focuses one; the arrows, Page Up/Down, Home and End step it. Make the window smaller and the bank scrolls: the wheel between faders, Shift+wheel sideways anywhere.")
	f.ScrollXY("bank", ui.Layout{}, &b.scroll, func(f *ui.Frame) {
		f.Row(ui.Layout{Gap: 16}, b.strips)
	})
}

func (b *bank) strips(f *ui.Frame) {
	// Each strip converts its value to a position and the edit back, with the
	// strip recorded before its readout, so the readout shows the edit.
	strip(f, "level", "Normalized", "0 to 1", "linear", func() float64 { return b.level },
		func(p float64) { b.level = p }, func() string { return fmt.Sprintf("%.3f", b.level) })
	strip(f, "raw", "Integer", "0 to 32767", "linear, rounded", func() float64 { return rawPosition(b.raw) },
		func(p float64) { b.raw = rawValue(p) }, func() string { return fmt.Sprint(b.raw) })
	strip(f, "gain", "Decibels", "-60 to +12 dB", "linear in dB", func() float64 { return gainPosition(b.gain) },
		func(p float64) { b.gain = gainValue(p) }, func() string { return fmt.Sprintf("%+.1f dB", b.gain) })
	strip(f, "amplitude", "Amplitude", "0 to 1", "cube taper", func() float64 { return amplitudePosition(b.amplitude) },
		func(p float64) { b.amplitude = amplitudeValue(p) }, func() string { return amplitudeLabel(b.amplitude) })
}

// strip draws one labeled fader. position reads the application's value as a
// fader position, and set stores an edited position back in the value's units.
func strip(f *ui.Frame, key, name, span, mapping string, position func() float64, set func(float64), readout func() string) {
	f.Scope(key, func(f *ui.Frame) {
		f.Column(ui.Layout{Width: 128, Gap: 6}, func(f *ui.Frame) {
			f.Label(name)
			f.Label(span)
			if p, changed := f.Fader("fader", position()); changed {
				set(p)
			}
			f.Label(readout())
			f.Label(mapping)
		})
	})
}

// The integer strip divides the range evenly and rounds to the nearest step.
const rawMax = 32767

func rawPosition(v int) float64 { return float64(v) / rawMax }
func rawValue(p float64) int    { return int(math.Round(p * rawMax)) }

// The decibel strip travels linearly in dB.
const gainMin, gainMax = -60.0, 12.0

func gainPosition(db float64) float64 { return (db - gainMin) / (gainMax - gainMin) }
func gainValue(p float64) float64     { return gainMin + p*(gainMax-gainMin) }

// The amplitude strip keeps a linear amplitude but moves on a cube taper,
// amplitude = position³, so the lower half of the travel covers the quiet
// range a linear fader would crowd into its bottom inch: half travel is 0.125
// (about -18 dB), and a tenth is 0.001 (-60 dB).
func amplitudePosition(a float64) float64 { return math.Cbrt(a) }
func amplitudeValue(p float64) float64    { return p * p * p }

func amplitudeLabel(a float64) string {
	if a == 0 {
		return "0.000 (-inf dB)"
	}
	return fmt.Sprintf("%.3f (%+.1f dB)", a, 20*math.Log10(a))
}
