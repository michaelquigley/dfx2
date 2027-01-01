// Command dfx2_example_nodecanvas ports dfx's node canvas example: a small synthetic
// signal graph to navigate, rearrange, adjust and connect. The application owns the graph
// and applies the edits the canvas returns.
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
	made   int // links the user has drawn, which numbers them
	quit   func()

	cutoff, resonance, level float64
}

// setting is a slider with its label beside it, narrower than a slider's own caption
// would leave it, so that the links between nodes stay in the open.
func setting(f *ui.Frame, key, label string, value *float64, min, max float64) {
	f.Row(ui.Layout{}, func(f *ui.Frame) {
		f.Column(ui.Layout{Width: 140}, func(f *ui.Frame) { *value, _ = f.Slider(key, "", *value, min, max) })
		f.Column(ui.Layout{Padding: 6}, func(f *ui.Frame) { f.Label(label) })
	})
}

func newDemo(quit func()) *demo {
	d := &demo{quit: quit, cutoff: 1200, resonance: 0.3, level: 0.8}
	d.nodes = []*node{
		{id: "filter", pos: ui.Point{X: 320, Y: 80}, accent: filterBlue, draw: func(n *ui.Node) {
			n.Title("Filter")
			if n.Zoom() >= 1 {
				n.Controls(func(f *ui.Frame) {
					setting(f, "cutoff", "Cutoff", &d.cutoff, 20, 20000)
					setting(f, "resonance", "Resonance", &d.resonance, 0, 1)
				})
			} else {
				n.Label(fmt.Sprintf("Cutoff: %.0f", d.cutoff))
				n.Label(fmt.Sprintf("Resonance: %.2f", d.resonance))
			}
			n.Input("filter.in", "Input")
			n.Output("filter.out", "Output")
		}},
		{id: "gain", pos: ui.Point{X: 620, Y: 140}, draw: func(n *ui.Node) {
			n.Title("Gain")
			if n.Zoom() >= 1 {
				n.Controls(func(f *ui.Frame) { setting(f, "level", "Level", &d.level, 0, 1) })
			} else {
				n.Label(fmt.Sprintf("Level: %.2f", d.level))
			}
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
	}
	d.links = []*link{
		{id: "source-filter", from: "source.out", to: "filter.in", color: filterBlue},
		{id: "filter-gain", from: "filter.out", to: "gain.in"},
		{id: "source-side", from: "source.out", to: "gain.side"},
		{id: "gain-meter", from: "gain.out", to: "meter.in"},
	}
	return d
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
	f.Label("Drag between pins to connect · Middle-drag to pan · Ctrl+wheel to zoom · Ctrl+0 resets the view · Ctrl+Q quits")
	d.apply(f.NodeCanvas("graph", ui.Layout{Flex: 1}, &d.canvas, func(g *ui.Graph) {
		for _, n := range d.nodes {
			g.Node(n.id, n.pos, ui.NodeFlags{Selected: n.selected, Accent: n.accent}, n.draw)
		}
		for _, l := range d.links {
			g.Link(l.id, l.from, l.to, ui.LinkFlags{Selected: l.selected, Color: l.color})
		}
	}))
}

// apply accepts every edit but a connection that exists. A completed move prints, and a
// preview never does.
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
	if l := edits.LinkCreated; l != nil {
		d.connect(l.FromPin.(string), l.ToPin.(string))
	}
}

// connect adds a link the user drew. An input takes any number of outputs, each once.
func (d *demo) connect(from, to string) {
	if slices.ContainsFunc(d.links, func(l *link) bool { return l.from == from && l.to == to }) {
		fmt.Printf("rejected: %s to %s is already connected\n", from, to)
		return
	}
	d.made++
	l := &link{id: fmt.Sprintf("link-%d", d.made), from: from, to: to}
	d.links = append(d.links, l)
	fmt.Printf("connected: %s to %s as %s\n", from, to, l.id)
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
