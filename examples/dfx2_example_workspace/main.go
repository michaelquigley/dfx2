// Command dfx2_example_workspace ports the view switching of dfx's workspace
// example: an editor, a viewer and a settings view, one shown at a time and
// chosen by name or by shortcut. The application keeps each view's values, so
// they survive switching away, and each view's Ctrl+R resets only its own. The
// viewer's zoom is one factor that a preset list and a continuous slider share,
// and it sizes a custom drawing that scrolls under them. A menu bar offers the
// same commands, and one item that changes with the view.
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

// Zoom is a factor from 0.5 to 3. The presets run from 50% to 300% in steps of
// 25 percentage points, each exactly representable.
const minZoom, maxZoom = 0.5, 3.0

var zoomPresets, zoomLabels = func() ([]float64, []string) {
	var presets []float64
	var labels []string
	for percent := 50; percent <= 300; percent += 25 {
		presets = append(presets, float64(percent)/100)
		labels = append(labels, fmt.Sprintf("%d%%", percent))
	}
	return presets, labels
}()

// presetIndex is the preset zoom is exactly, or -1 between presets. It never
// rounds to the nearest one: 1.000025 shows as 1 on the slider but is no preset.
func presetIndex(zoom float64) int {
	for i, preset := range zoomPresets {
		if preset == zoom {
			return i
		}
	}
	return -1
}

// viewerColors are dfx's viewer squares, left to right: red, green, blue and
// yellow, with 204 and 51 for its 0.8 and 0.2 channels.
var viewerColors = [...]ui.Color{
	ui.RGB(204, 51, 51),
	ui.RGB(51, 204, 51),
	ui.RGB(51, 51, 204),
	ui.RGB(204, 204, 51),
}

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
	menu      *ui.Menu // Workspace, whose rows follow the current view

	source     string
	statistics bool
	zoom       float64   // a factor, shared by the preset list and the slider
	scroll     ui.Scroll // where the viewer's drawing is scrolled to
	darkMode   bool
	volume     float64 // percent
	draft      string  // the username as typed
	username   string  // the one last submitted with Enter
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
	ws.OnSwitch = func(oldID, newID string) {
		fmt.Printf("switched from '%s' to '%s'\n", oldID, newID)
		d.menu.Items = d.workspaceItems(newID)
	}
	ws.Actions("editor").MustRegister("reset", "Ctrl+R", d.resetEditor)
	ws.Actions("viewer").MustRegister("reset", "Ctrl+R", d.resetViewer)
	ws.Actions("settings").MustRegister("reset", "Ctrl+R", d.resetSettings)
	d.workspace = ws
	d.menu = &ui.Menu{Label: "Workspace", Items: d.workspaceItems(ws.Current())} // no switch announces the first view
	return d
}

// menuBar is set up once. Its actions are the window's shortcuts and the current
// view's reset, found by ID.
func (d *demo) menuBar() *ui.MenuBar {
	return &ui.MenuBar{Menus: []*ui.Menu{
		{Label: "File", Items: []ui.MenuItem{{Label: "Exit", Action: "quit"}}},
		d.menu,
		{Label: "Help", Items: []ui.MenuItem{{Label: "About", Handler: d.about}}},
	}}
}

// workspaceItems are the Workspace menu's rows while a view shows, always a new
// slice, as a menu that may be open needs.
func (d *demo) workspaceItems(view string) []ui.MenuItem {
	showing := func(id string) func() bool { return func() bool { return d.workspace.Current() == id } }
	toggle := func(label string, value *bool) ui.MenuItem {
		return ui.MenuItem{Label: label, Handler: func() { *value = !*value }, Checked: func() bool { return *value }}
	}
	own := map[string]ui.MenuItem{
		"editor":   toggle("Show statistics", &d.statistics),
		"viewer":   {Submenu: d.zoomMenu()},
		"settings": toggle("Dark mode", &d.darkMode),
	}
	return []ui.MenuItem{
		{Label: "Editor", Action: "editor", Checked: showing("editor")},
		{Label: "Viewer", Action: "viewer", Checked: showing("viewer")},
		{Label: "Settings", Action: "settings", Checked: showing("settings")},
		{Separator: true},
		own[view],
		{Label: "Reset", Action: "reset"},
	}
}

func (d *demo) zoomMenu() *ui.Menu {
	zoom := &ui.Menu{Label: "Zoom"}
	for i, label := range zoomLabels {
		zoom.Items = append(zoom.Items, ui.MenuItem{Label: label,
			Handler: func() { d.zoom = zoomPresets[i] },
			Checked: func() bool { return presetIndex(d.zoom) == i }})
	}
	return zoom
}

func (d *demo) about() {
	id := d.workspace.Current()
	fmt.Printf("current workspace: '%s' (%s)\n", id, d.workspace.GetName(id))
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
func (d *demo) resetViewer()   { d.zoom, d.scroll = 1, ui.Scroll{} }
func (d *demo) resetSettings() { d.darkMode, d.volume, d.draft, d.username = true, 50, "user", "user" }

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
		if err := w.SetActions(d.windowActions(app.Quit)); err != nil {
			return err
		}
		return w.SetMenuBar(d.menuBar())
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
	preset := presetIndex(d.zoom)
	if i, changed := f.Combo("preset", "Preset", preset, zoomLabels); changed {
		d.zoom, preset = zoomPresets[i], i
	}
	// Recorded after Preset, so a choice reaches the slider before the next
	// wheel event or key, which then starts from the chosen zoom.
	if zoom, changed := f.Slider("zoom", "Zoom (×)", d.zoom, minZoom, maxZoom); changed {
		d.zoom = zoom
		if presetIndex(zoom) != preset {
			_ = d.window.Invalidate() // Preset, already recorded, shows the old choice
		}
	}
	// Recorded after both, so either one's edit sizes the squares in this same frame.
	side := 50 * d.zoom
	f.ScrollXY("content", ui.Layout{Gap: 10}, &d.scroll, func(f *ui.Frame) {
		f.Canvas(ui.Layout{Width: 4*side + 30, Height: side}, func(c *ui.Canvas) {
			for i, color := range viewerColors {
				c.FillRect(float64(i)*(side+10), 0, side, side, color)
			}
		})
		f.Label(fmt.Sprintf("Viewing at %.2f%%", d.zoom*100))
	})
}

func (d *demo) drawSettings(f *ui.Frame) {
	f.Label("Application Settings")
	if on, changed := f.Checkbox("dark-mode", "Dark mode", d.darkMode); changed {
		d.darkMode = on
	}
	if volume, changed := f.Slider("volume", "Volume (%)", d.volume, 0, 100); changed {
		d.volume = volume
	}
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
