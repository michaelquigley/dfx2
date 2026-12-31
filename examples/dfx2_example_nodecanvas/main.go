// Command dfx2_example_nodecanvas ports dfx's node canvas example: a small synthetic
// signal graph to navigate and rearrange. The application owns the graph and applies
// the edits the canvas returns.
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

var filterBlue = ui.RGB(82, 140, 217)

type node struct {
	id       string
	pos      ui.Point
	selected bool
	accent   ui.Color
	draw     func(*ui.Node)
}

type link struct {
	id, from, to string
	selected     bool
	color        ui.Color
}

// demo is the application. Everything here runs on the UI thread, so nothing needs a
// lock.
type demo struct {
	canvas ui.NodeCanvas
	nodes  []*node // back to front
	links  []*link
	quit   func()
}

func newDemo(quit func()) *demo {
	return &demo{quit: quit,
		nodes: []*node{
			{id: "filter", pos: ui.Point{X: 320, Y: 80}, accent: filterBlue, draw: func(n *ui.Node) {
				n.Title("Filter")
				n.Label("Cutoff: 1200")
				n.Label("Resonance: 0.30")
				n.Input("filter.in", "Input")
				n.Output("filter.out", "Output")
			}},
			{id: "gain", pos: ui.Point{X: 620, Y: 140}, draw: func(n *ui.Node) {
				n.Title("Gain")
				n.Label("Level: 0.80")
				n.Input("gain.in", "Input")
				n.Input("gain.side", "Sidechain")
				n.Output("gain.out", "Output")
			}},
			{id: "meter", pos: ui.Point{X: 880, Y: 180}, draw: func(n *ui.Node) {
				n.Title("Meter")
				n.Label("−12.4 dB")
				n.Input("meter.in", "Input")
			}},
			{id: "notes", pos: ui.Point{X: 320, Y: 340}, draw: func(n *ui.Node) {
				n.Label("patch: warm pad")
				n.Label("bpm: 96")
			}},
			{id: "source", pos: ui.Point{X: 60, Y: 120}, draw: func(n *ui.Node) {
				n.Title("Source")
				n.Label("Sine 440 Hz")
				n.Output("source.out", "Output")
			}},
		},
		links: []*link{
			{id: "source-filter", from: "source.out", to: "filter.in", color: filterBlue},
			{id: "filter-gain", from: "filter.out", to: "gain.in"},
			{id: "source-side", from: "source.out", to: "gain.side"},
			{id: "gain-meter", from: "gain.out", to: "meter.in"},
		},
	}
}

func (d *demo) windowActions() *ui.ActionRegistry {
	window := ui.NewActionRegistry()
	window.MustRegister("reset-view", "Ctrl+0", func() {
		d.canvas.SetView(ui.CanvasView{Zoom: 1})
		fmt.Println("view: reset")
	})
	window.MustRegister("quit", "Ctrl+Q", func() { fmt.Println("window: quit"); d.quit() })
	return window
}

func (d *demo) view(f *ui.Frame) {
	f.Label("Middle-drag to pan · Ctrl+wheel to zoom · Ctrl+0 resets the view · Ctrl+Q quits")
	d.apply(f.NodeCanvas("graph", ui.Layout{Flex: 1}, &d.canvas, func(g *ui.Graph) {
		for _, n := range d.nodes {
			g.Node(n.id, n.pos, ui.NodeFlags{Selected: n.selected, Accent: n.accent}, n.draw)
		}
		for _, l := range d.links {
			g.Link(l.id, l.from, l.to, ui.LinkFlags{Selected: l.selected, Color: l.color})
		}
	}))
}

// apply accepts every edit. A completed move prints, and a preview never does.
func (d *demo) apply(edits ui.GraphEdits) {
	if edits.NodeRaised != nil {
		at := slices.IndexFunc(d.nodes, func(n *node) bool { return n.id == edits.NodeRaised })
		n := d.nodes[at]
		d.nodes = append(slices.Delete(d.nodes, at, at+1), n)
	}
	if s := edits.SelectionChanged; s != nil {
		for _, n := range d.nodes {
			n.selected = slices.Contains(s.Nodes, any(n.id))
		}
		for _, l := range d.links {
			l.selected = slices.Contains(s.Links, any(l.id))
		}
		fmt.Printf("selected: nodes=%v links=%v\n", s.Nodes, s.Links)
	}
	for _, m := range edits.NodesMoved {
		for _, n := range d.nodes {
			if n.id == m.ID {
				n.pos = m.To
			}
		}
		fmt.Printf("moved: %v from (%g, %g) to (%g, %g)\n", m.ID, m.From.X, m.From.Y, m.To.X, m.To.Y)
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
		d := newDemo(app.Quit)
		w, err := ui.Open(app, dfx2.WindowOptions{Title: "Node canvas", Width: 1280, Height: 800}, d.view)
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
