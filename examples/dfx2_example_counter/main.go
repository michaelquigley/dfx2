// Command dfx2_example_counter is the smallest dfx2 application with a
// control: one window, one button and a count the application owns.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/ui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	count := 0 // application state; the view reads and changes it on the UI thread
	err := dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
		_, err := ui.Open(app, dfx2.WindowOptions{Title: "Counter", Width: 420, Height: 200}, func(f *ui.Frame) {
			f.Label("Hello from dfx2!")
			// Handle the activation before recording the count, so this
			// evaluation already shows the new value.
			if f.Button("increment", "Click me") {
				count++
			}
			f.Label(fmt.Sprintf("Clicked %d times", count))
			f.Label("Tab focuses the button; Space activates it.")
		})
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
