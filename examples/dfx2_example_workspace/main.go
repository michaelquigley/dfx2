// Command dfx2_example_workspace ports the view switching of dfx's workspace
// example: an editor, a viewer and a settings view, one shown at a time and
// chosen by name or by shortcut. The application keeps each view's values, so
// they survive switching away, and each view's Ctrl+R resets only its own.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/ui"
)

// Zoom runs from 50% to 300% in steps of 25 percentage points.
const (
	minZoom  = 50
	zoomStep = 25
	fullZoom = (100 - minZoom) / zoomStep // the index of 100%
)

var zoomLabels = func() []string {
	var labels []string
	for zoom := minZoom; zoom <= 300; zoom += zoomStep {
		labels = append(labels, fmt.Sprintf("%d%%", zoom))
	}
	return labels
}()

const sample = `// a sample to edit: your changes stay when you switch views
package main

import "fmt"

func main() {
	fmt.Println("oh, wow!")
}
`

// demo is the application. The views and the shortcut handlers all run on the UI
// thread, so nothing here needs a lock.
type demo struct {
	workspace *ui.Workspace
	window    *ui.Window

	source     string
	statistics bool
	zoom       int // an index into zoomLabels
	darkMode   bool
	volume     float64
	draft      string // the username as typed
	username   string // the one last submitted with Enter
}

func newDemo() *demo {
	d := &demo{source: sample}
	d.resetEditor()
	d.resetViewer()
	d.resetSettings()
	ws := ui.NewWorkspace()
	ws.Add("editor", "Editor", d.drawEditor)
	ws.Add("viewer", "Viewer", d.drawViewer)
	ws.Add("settings", "Settings", d.drawSettings)
	ws.OnSwitch = func(oldID, newID string) { fmt.Printf("switched from '%s' to '%s'\n", oldID, newID) }
	ws.Actions("editor").MustRegister("reset", "Ctrl+R", d.resetEditor)
	ws.Actions("viewer").MustRegister("reset", "Ctrl+R", d.resetViewer)
	ws.Actions("settings").MustRegister("reset", "Ctrl+R", d.resetSettings)
	d.workspace = ws
	return d
}

// windowActions registers the shortcuts that work in every view.
func (d *demo) windowActions(quit func()) *ui.ActionRegistry {
	window := ui.NewActionRegistry()
	window.MustRegister("editor", "Ctrl+1", func() { d.workspace.Switch("editor") })
	window.MustRegister("viewer", "Ctrl+2", func() { d.workspace.Switch("viewer") })
	window.MustRegister("settings", "Ctrl+3", func() { d.workspace.Switch("settings") })
	window.MustRegister("quit", "Ctrl+Q", quit)
	return window
}

func (d *demo) resetEditor()   { d.statistics = true } // never the text
func (d *demo) resetViewer()   { d.zoom = fullZoom }
func (d *demo) resetSettings() { d.darkMode, d.volume, d.draft, d.username = true, 0.5, "user", "user" }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	d := newDemo()
	err := dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
		w, err := ui.Open(app, dfx2.WindowOptions{Title: "Workspace", Width: 800, Height: 600}, d.view)
		if err != nil {
			return err
		}
		d.window = w
		return w.SetActions(d.windowActions(app.Quit))
	})
	// Quit and closing the window end Run. Signal cancellation alone is also a clean exit.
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

func (d *demo) view(f *ui.Frame) {
	f.Workspace("main", ui.Layout{Flex: 1, Padding: 12}, d.workspace)
}

func (d *demo) drawEditor(f *ui.Frame) {
	f.Label("Code Editor")
	if on, changed := f.Checkbox("statistics", "Show statistics", d.statistics); changed {
		d.statistics = on
	}
	if source, changed := f.InputMultiline("source", ui.Layout{Flex: 1}, d.source); changed {
		d.source = source
	}
	// Recorded after the edit is accepted, so the counts are never a frame behind.
	if d.statistics {
		f.Label(fmt.Sprintf("%d lines, %d bytes", 1+strings.Count(d.source, "\n"), len(d.source)))
	}
}

func (d *demo) drawViewer(f *ui.Frame) {
	f.Label("Content Viewer")
	if zoom, changed := f.Combo("zoom", "Zoom", d.zoom, zoomLabels); changed {
		d.zoom = zoom
	}
	// Recorded after the combo, so a choice sizes the boxes in this same frame.
	side := 50 * float64(minZoom+d.zoom*zoomStep) / 100
	f.Row(ui.Layout{Gap: 10}, func(f *ui.Frame) {
		for range 4 {
			f.Column(ui.Layout{Width: side, Height: side}, func(f *ui.Frame) { f.SizeDebugger(false) })
		}
	})
}

func (d *demo) drawSettings(f *ui.Frame) {
	f.Label("Application Settings")
	if on, changed := f.Checkbox("dark-mode", "Dark mode", d.darkMode); changed {
		d.darkMode = on
	}
	f.Row(ui.Layout{Gap: 10}, func(f *ui.Frame) {
		if volume, changed := f.Fader("volume", d.volume); changed {
			d.volume = volume
		}
		f.Label(fmt.Sprintf("Volume %.0f%%", d.volume*100))
	})
	if f.Button("reset", "Reset to defaults") {
		d.resetSettings()
		_ = d.window.Invalidate() // the controls above already show the old values
	}
	// Recorded after the button, so it gets the reset name in this same frame.
	name, changed, submitted := f.InputWithSubmit("username", "Username", d.draft)
	if changed {
		d.draft = name
	}
	if submitted {
		d.username = name
	}
	f.Label(fmt.Sprintf("Signed in as %s", d.username))
}
