// Command fields is stage 7.2's temporary window: two plain text fields and no
// action registry. It prints each change, so a driver on either host can compare
// exact text. It is an audition, not an example.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/ui"
)

func main() {
	var first, second string
	err := dfx2.Run(context.Background(), dfx2.Options{}, func(app *dfx2.App) error {
		_, err := ui.Open(app, dfx2.WindowOptions{Title: "Fields", Width: 400, Height: 200}, func(f *ui.Frame) {
			if text, changed := f.Input("first", "First", first); changed {
				first = text
				fmt.Printf("first %q\n", first)
			}
			if text, changed := f.Input("second", "Second", second); changed {
				second = text
				fmt.Printf("second %q\n", second)
			}
		})
		return err
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
