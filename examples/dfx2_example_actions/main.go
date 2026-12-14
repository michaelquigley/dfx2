// Command dfx2_example_actions ports dfx's actions example: keyboard shortcuts
// registered once, at setup, and routed through the focused part of the view.
// Two regions each own a counter and the same local shortcuts; the window owns
// Quit and a fallback reset. Buttons call the same operations as the keys.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/ui"
)

// counter is one region's application state. The view and the action handlers
// both run on the UI thread, so it needs no lock.
type counter struct {
	id, name   string
	count      int
	extra      bool // the extra button is shown
	extraHits  int
	localReset bool // the region's own Ctrl+R is enabled
	level      float64
	hidden     bool
	actions    *ui.ActionRegistry
}

// demo is the application: the counters, the last operation for the status
// line, and Quit.
type demo struct {
	window   *ui.Window
	counters []*counter
	last     string
	quit     func()
}

func (d *demo) note(format string, args ...any) {
	d.last = fmt.Sprintf(format, args...)
	fmt.Println(d.last) // the shortcuts are visible in the terminal too
}

func (d *demo) increment(c *counter) { c.count++; d.note("%s: count %d", c.name, c.count) }
func (d *demo) decrement(c *counter) { c.count--; d.note("%s: count %d", c.name, c.count) }
func (d *demo) toggleExtra(c *counter) {
	c.extra = !c.extra
	d.note("%s: extra button %s", c.name, map[bool]string{true: "shown", false: "hidden"}[c.extra])
}
func (d *demo) reset(c *counter) { c.count = 0; d.note("%s: reset", c.name) }
func (d *demo) hide(c *counter)  { c.hidden = true; d.note("%s: hidden", c.name) }
func (d *demo) show(c *counter)  { c.hidden = false; d.note("%s: shown", c.name) }

func (d *demo) resetAll() {
	for _, c := range d.counters {
		c.count = 0
	}
	d.note("window: reset both")
}

func (d *demo) showAll() {
	for _, c := range d.counters {
		c.hidden = false
	}
	d.note("window: shown both")
}

// newCounter registers a region's actions once, outside the view.
func (d *demo) newCounter(id, name string) (*counter, error) {
	c := &counter{id: id, name: name, level: 0.5, actions: ui.NewActionRegistry()}
	c.actions.MustRegister("toggle-extra", "Ctrl+E", func() { d.toggleExtra(c) })
	c.actions.MustRegister("hide", "Alt+H", func() { d.hide(c) })
	for _, a := range []ui.Action{
		{ID: "increment", Keys: "Ctrl+=", Handler: func() { d.increment(c) }, Repeat: true},
		{ID: "decrement", Keys: "Ctrl+-", Handler: func() { d.decrement(c) }, Repeat: true},
		// When disabled, Ctrl+R falls through to the window's reset.
		{ID: "reset", Keys: "Ctrl+R", Handler: func() { d.reset(c) }, Enabled: func() bool { return c.localReset }},
	} {
		if err := c.actions.RegisterAction(a); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func main() {
	regionOnly := flag.Bool("region-only", false, "attach no window actions, so hiding the last region detaches every registry")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
		d := &demo{quit: app.Quit, last: "Click or Tab into a region, then try its shortcuts."}
		for _, r := range [][2]string{{"a", "Region A"}, {"b", "Region B"}} {
			c, err := d.newCounter(r[0], r[1])
			if err != nil {
				return err
			}
			d.counters = append(d.counters, c)
		}
		window := ui.NewActionRegistry()
		window.MustRegister("quit", "Ctrl+Q", func() { d.note("window: quit"); d.quit() })
		window.MustRegister("reset-all", "Ctrl+R", d.resetAll)
		window.MustRegister("show-all", "Alt+S", d.showAll)

		w, err := ui.Open(app, dfx2.WindowOptions{Title: "Actions", Width: 760, Height: 520}, d.view)
		if err != nil {
			return err
		}
		d.window = w
		if *regionOnly {
			return nil
		}
		return w.SetActions(window)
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
	f.Label("Click a region's background or Tab to one of its controls; its outline shows where shortcuts go. Shortcuts name symbols: Ctrl+= is Ctrl+Shift+0 on a German layout.")
	f.Row(ui.Layout{Gap: 12}, func(f *ui.Frame) {
		// Shortcuts run before drawing. The Hide and Show buttons change
		// visibility after this branch, so only they need another frame.
		for _, c := range d.counters {
			if c.hidden {
				f.Scope(c.id, func(f *ui.Frame) {
					f.Column(ui.Layout{Flex: 1, Gap: 8}, func(f *ui.Frame) {
						f.Label(c.name + " is hidden; its shortcuts are inactive.")
						if f.Button("show", "Show "+c.name) {
							d.show(c)
							_ = d.window.Invalidate()
						}
					})
				})
				continue
			}
			f.ActionRegion(c.id, ui.Layout{Flex: 1, Padding: 12, Gap: 8}, c.actions, func(f *ui.Frame) {
				d.region(f, c)
			})
		}
	})
	f.Label("Window: Ctrl+Q quits · Ctrl+R resets both · Alt+S shows both regions")
	f.Label("Last: " + d.last)
}

// region draws one counter. Each button runs the same operation as its key,
// before the labels that show its result are recorded.
func (d *demo) region(f *ui.Frame, c *counter) {
	f.Label(c.name)
	f.Row(ui.Layout{Gap: 12}, func(f *ui.Frame) {
		f.Column(ui.Layout{Gap: 8}, func(f *ui.Frame) {
			f.Row(ui.Layout{Gap: 6}, func(f *ui.Frame) {
				if f.Button("decrement", "-  Ctrl+-") {
					d.decrement(c)
				}
				if f.Button("increment", "+  Ctrl+=") {
					d.increment(c)
				}
			})
			f.Row(ui.Layout{Gap: 6}, func(f *ui.Frame) {
				if f.Button("toggle", "Extra  Ctrl+E") {
					d.toggleExtra(c)
				}
				if f.Button("hide", "Hide  Alt+H") {
					d.hide(c)
					_ = d.window.Invalidate()
				}
			})
			if c.extra && f.Button("extra", "Extra button") {
				c.extraHits++
				d.note("%s: extra button clicked %d times", c.name, c.extraHits)
			}
			if on, changed := f.Checkbox("local-reset", "Local Ctrl+R resets only this counter", c.localReset); changed {
				c.localReset = on
			}
			f.Label(fmt.Sprintf("Count: %d", c.count))
		})
		if level, changed := f.Fader("level", c.level); changed {
			c.level = level
		}
	})
}
