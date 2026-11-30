// Command dfx2_example_composition composes a dfx2 view from ordinary Go
// functions: a sidebar that selects, reorders, removes and restores panels, and
// a row of counter panels with stable scoped identities. The application owns
// every value; the framework keeps only interaction state.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/ui"
)

// panel is application state. It survives its panel leaving the view.
type panel struct {
	id, name, about string
	count           int
	showDescription bool
}

// model is touched only by the view, so only on the UI thread.
type model struct {
	panels   map[string]*panel
	shown    []string // panel IDs in display order
	removed  []string // most recently removed last
	selected string   // kept while its panel is removed
}

func newModel() *model {
	m := &model{panels: make(map[string]*panel)}
	for _, p := range []*panel{
		{id: "p1", name: "Alpha", about: "Each panel is an ordinary function over its own state."},
		{id: "p2", name: "Beta", about: "A scope named for the panel's ID keeps its controls' focus and gestures when the order changes."},
		{id: "p3", name: "Gamma", about: "Counts stay in the application, so a removed panel returns with its count."},
	} {
		p.showDescription = true
		m.panels[p.id] = p
		m.shown = append(m.shown, p.id)
	}
	m.selected = "p1"
	return m
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	m := newModel()
	err := dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
		var w *ui.Window
		w, err := ui.Open(app, dfx2.WindowOptions{Title: "Composition", Width: 760, Height: 420}, func(f *ui.Frame) {
			// Input reaches the view only after its first frame, which runs
			// after Open has returned, so w is set by the time it is needed.
			if view(f, m) {
				_ = w.Invalidate()
			}
		})
		return err
	})
	if err != nil && !(cancellationOnly(err) && ctx.Err() != nil) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// view records the window and reports whether an action changed something it
// had already recorded. The framework never calls the view again for this
// frame, so the caller then requests one more.
func view(f *ui.Frame, m *model) (stale bool) {
	f.Row(ui.Layout{Gap: 16}, func(f *ui.Frame) {
		// The sidebar comes first, so its actions apply before the panels are recorded.
		f.Scope("sidebar", func(f *ui.Frame) { stale = sidebar(f, m) })
		f.Column(ui.Layout{Flex: 1, Gap: 10}, func(f *ui.Frame) {
			f.Row(ui.Layout{Gap: 12}, func(f *ui.Frame) {
				for _, id := range m.shown {
					p := m.panels[id]
					f.Scope(id, func(f *ui.Frame) { panelView(f, p, id == m.selected) })
				}
			})
			if len(m.shown) == 0 {
				f.Label("Every panel is removed. Restore brings them back.")
			}
		})
	})
	f.Label("Tab and Shift+Tab move focus; Space activates the focused button. Resize the window to see the panels share, wrap and clip.")
	return stale
}

// sidebar lists the shown panels for selection, then acts on the selection.
// Those actions change the list above them, so they report it as stale.
func sidebar(f *ui.Frame, m *model) (stale bool) {
	f.Column(ui.Layout{Width: 170, Gap: 8}, func(f *ui.Frame) {
		f.Label("Panels")
		for _, id := range m.shown {
			f.Scope(id, func(f *ui.Frame) {
				if f.Button("select", m.panels[id].name) {
					m.selected = id
				}
			})
		}
		selected := m.panels[m.selected]
		at := slices.Index(m.shown, m.selected)
		state := ""
		if at < 0 {
			state = " (removed)"
		}
		f.Label(fmt.Sprintf("Selected: %s%s", selected.name, state))
		f.Row(ui.Layout{Gap: 8}, func(f *ui.Frame) {
			if f.Button("up", "Up") && at > 0 {
				m.shown[at-1], m.shown[at] = m.shown[at], m.shown[at-1]
				stale = true
			}
			if f.Button("down", "Down") && at >= 0 && at < len(m.shown)-1 {
				m.shown[at+1], m.shown[at] = m.shown[at], m.shown[at+1]
				stale = true
			}
		})
		if f.Button("remove", "Remove") && at >= 0 {
			m.shown = slices.Delete(m.shown, at, at+1)
			m.removed = append(m.removed, m.selected)
			stale = true
		}
		if f.Button("restore", fmt.Sprintf("Restore (%d)", len(m.removed))) && len(m.removed) > 0 {
			last := len(m.removed) - 1
			m.shown = append(m.shown, m.removed[last])
			m.removed = m.removed[:last]
			stale = true
		}
	})
	return stale
}

// panelView draws one panel. Its keys are local; the caller's scope makes them
// unique and keeps them attached to this panel wherever it moves.
func panelView(f *ui.Frame, p *panel, selected bool) {
	f.Column(ui.Layout{Flex: 1, MinWidth: 150, Gap: 8}, func(f *ui.Frame) {
		title := p.name
		if selected {
			title += " (selected)"
		}
		f.Label(title)
		// The checkbox controls only the description, independently of Add.
		if show, changed := f.Checkbox("description", "Show description", p.showDescription); changed {
			p.showDescription = show
		}
		f.Row(ui.Layout{Gap: 8}, func(f *ui.Frame) {
			if f.Button("add", "Add 1") {
				p.count++
			}
			if f.Button("reset", "Reset") {
				p.count = 0
			}
		})
		f.Label(fmt.Sprintf("Count: %d", p.count))
		if p.showDescription {
			f.Label(p.about)
		}
	})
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
