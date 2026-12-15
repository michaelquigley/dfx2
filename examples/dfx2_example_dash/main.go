// Command dfx2_example_dash ports dfx's dash example: four resizable edge
// panels around a center, each showing the room it has. The application owns
// the panels' visibility, sizes and precedence; shortcuts and the toolbar call
// the same operations.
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

// sizePanel is one part of the dash: a size debugger whose label its own
// Shift+Alt+D toggles. Handlers and the view both run on the UI thread, so
// nothing here needs a lock.
type sizePanel struct {
	name      string
	showLabel bool
	actions   *ui.ActionRegistry
}

// demo is the application.
type demo struct {
	dash                             *ui.DashManager
	left, right, top, bottom, center *sizePanel
	printed                          string // the stored sizes last printed
	quit                             func()
}

func newDemo(quit func()) *demo {
	d := &demo{quit: quit}
	panel := func(name string) *sizePanel {
		p := &sizePanel{name: name, showLabel: true, actions: ui.NewActionRegistry()}
		p.actions.MustRegister("toggle-label", "Shift+Alt+D", p.toggleLabel)
		return p
	}
	d.left, d.right, d.top, d.bottom, d.center = panel("left"), panel("right"), panel("top"), panel("bottom"), panel("center")
	d.dash = &ui.DashManager{
		Left:          &ui.Dash{Visible: true, Size: 300, MinSize: 120, Actions: d.left.actions},
		Right:         &ui.Dash{Visible: true, Size: 250, MinSize: 120, Actions: d.right.actions},
		Top:           &ui.Dash{Visible: true, Size: 200, MinSize: 80, Actions: d.top.actions},
		Bottom:        &ui.Dash{Visible: true, Size: 150, MinSize: 80, Actions: d.bottom.actions},
		CenterActions: d.center.actions,
	}
	return d
}

// windowActions registers the shortcuts that work wherever focus is.
func (d *demo) windowActions() *ui.ActionRegistry {
	window := ui.NewActionRegistry()
	window.MustRegister("toggle-left", "Alt+L", func() { d.toggle("left", d.dash.Left) })
	window.MustRegister("toggle-right", "Alt+R", func() { d.toggle("right", d.dash.Right) })
	window.MustRegister("toggle-top", "Alt+T", func() { d.toggle("top", d.dash.Top) })
	window.MustRegister("toggle-bottom", "Alt+B", func() { d.toggle("bottom", d.dash.Bottom) })
	window.MustRegister("swap-precedence", "Alt+P", d.swapPrecedence)
	window.MustRegister("quit", "Ctrl+Q", func() { fmt.Println("window: quit"); d.quit() })
	return window
}

func (d *demo) toggle(name string, edge *ui.Dash) {
	edge.Visible = !edge.Visible
	fmt.Printf("%s: %s\n", name, map[bool]string{true: "shown", false: "hidden"}[edge.Visible])
}

func (p *sizePanel) toggleLabel() {
	p.showLabel = !p.showLabel
	fmt.Printf("%s: size label %s\n", p.name, map[bool]string{true: "on", false: "off"}[p.showLabel])
}

func (d *demo) swapPrecedence() {
	if d.dash.Precedence == ui.HorizontalPrecedence {
		d.dash.Precedence = ui.VerticalPrecedence
	} else {
		d.dash.Precedence = ui.HorizontalPrecedence
	}
	fmt.Println("precedence:", d.precedence())
}

func (d *demo) precedence() string {
	if d.dash.Precedence == ui.VerticalPrecedence {
		return "vertical"
	}
	return "horizontal"
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
		d := newDemo(app.Quit)
		w, err := ui.Open(app, dfx2.WindowOptions{Title: "Dash", Width: 1200, Height: 800}, d.view)
		if err != nil {
			return err
		}
		return w.SetActions(d.windowActions())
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
	// Recorded before the dash, so its changes show in this same frame.
	f.Row(ui.Layout{Gap: 14}, func(f *ui.Frame) {
		d.edgeBox(f, "left", "Left  Alt+L", d.dash.Left)
		d.edgeBox(f, "right", "Right  Alt+R", d.dash.Right)
		d.edgeBox(f, "top", "Top  Alt+T", d.dash.Top)
		d.edgeBox(f, "bottom", "Bottom  Alt+B", d.dash.Bottom)
		if f.Button("precedence", "Swap precedence  Alt+P") {
			d.swapPrecedence()
		}
	})
	f.Dash("dash", ui.Layout{Flex: 1}, d.dash, ui.DashViews{
		Left:   d.left.tall,
		Right:  d.right.tall,
		Top:    d.top.wide,
		Bottom: d.bottom.wide,
		Center: d.center.tall,
	})
	// Dragging a gutter writes the stored sizes before the view runs.
	sizes := fmt.Sprintf("left %g right %g top %g bottom %g", d.dash.Left.Size, d.dash.Right.Size, d.dash.Top.Size, d.dash.Bottom.Size)
	f.Label(fmt.Sprintf("Precedence: %s · Stored sizes: %s", d.precedence(), sizes))
	if sizes != d.printed {
		d.printed = sizes
		fmt.Println("sizes:", sizes)
	}
}

func (d *demo) edgeBox(f *ui.Frame, key, label string, edge *ui.Dash) {
	if _, changed := f.Checkbox(key, label, edge.Visible); changed {
		d.toggle(key, edge)
	}
}

// tall puts the checkbox above the debugger, which then keeps the part's full
// width: the dimension a Left or Right drag changes.
func (p *sizePanel) tall(f *ui.Frame) {
	p.labelBox(f)
	f.SizeDebugger(p.showLabel)
}

// wide puts them side by side, keeping the full height for Top and Bottom.
func (p *sizePanel) wide(f *ui.Frame) {
	f.Row(ui.Layout{Flex: 1, Gap: 10}, func(f *ui.Frame) {
		p.labelBox(f)
		f.SizeDebugger(p.showLabel)
	})
}

func (p *sizePanel) labelBox(f *ui.Frame) {
	if _, changed := f.Checkbox("label", "Size label  Shift+Alt+D", p.showLabel); changed {
		p.toggleLabel()
	}
}
