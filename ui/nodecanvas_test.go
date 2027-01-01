package ui

import (
	"fmt"
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/render"
)

// testNode and testGraph are an application's graph, as the example has it: Filter,
// Gain, Meter, Notes and Source from back to front, with the same positions.
type testNode struct {
	id   string
	pos  Point
	body func(*Node)
}

type testGraph struct {
	b        *bench
	canvas   *NodeCanvas
	layout   Layout
	nodes    []*testNode
	links    [][3]any // ID, from, to
	selected any
	move     func(NodeMove) Point // the application's answer to a move; nil accepts it
	stay     bool                 // it declines raises
	refuse   bool                 // and connections
	declared int
}

func newTestGraph() *testGraph {
	pins := func(title string, in, out []string) func(*Node) {
		return func(n *Node) {
			n.Title(title)
			for _, id := range in {
				n.Input(id, id)
			}
			for _, id := range out {
				n.Output(id, id)
			}
		}
	}
	return &testGraph{canvas: &NodeCanvas{}, layout: Layout{Flex: 1},
		nodes: []*testNode{
			{"filter", Point{320, 80}, pins("Filter", []string{"filter.in"}, []string{"filter.out"})},
			{"gain", Point{620, 140}, pins("Gain", []string{"gain.in", "gain.side"}, []string{"gain.out"})},
			{"meter", Point{880, 180}, pins("Meter", []string{"meter.in"}, nil)},
			{"notes", Point{320, 340}, func(n *Node) { n.Label("patch: warm pad"); n.Label("bpm: 96") }},
			{"source", Point{60, 120}, pins("Source", nil, []string{"source.out"})},
		},
		links: [][3]any{{"l1", "source.out", "filter.in"}, {"l2", "filter.out", "gain.in"}, {"side", "source.out", "gain.side"}, {"l4", "gain.out", "meter.in"}},
	}
}

func (g *testGraph) node(id string) *testNode {
	return g.nodes[slices.IndexFunc(g.nodes, func(n *testNode) bool { return n.id == id })]
}

func (g *testGraph) declare(d *Graph) {
	g.declared++
	for _, n := range g.nodes {
		d.Node(n.id, n.pos, NodeFlags{Selected: g.selected == n.id}, n.body)
	}
	for _, l := range g.links {
		d.Link(l[0], l[1], l[2], LinkFlags{Selected: g.selected == l[0]})
	}
}

func (g *testGraph) apply(e GraphEdits) {
	say := func(format string, args ...any) { g.b.commands = append(g.b.commands, fmt.Sprintf(format, args...)) }
	if e.NodeRaised != nil {
		say("raise %v", e.NodeRaised)
		if n := g.node(e.NodeRaised.(string)); !g.stay {
			g.nodes = append(slices.DeleteFunc(g.nodes, func(o *testNode) bool { return o == n }), n)
		}
	}
	if s := e.SelectionChanged; s != nil {
		say("select %v%v", s.Nodes, s.Links)
		g.selected = nil
		for _, id := range append(slices.Clone(s.Nodes), s.Links...) {
			g.selected = id
		}
	}
	for _, m := range e.NodesMoved {
		say("move %v %v>%v", m.ID, m.From, m.To)
		to := m.To
		if g.move != nil {
			to = g.move(m)
		}
		g.node(m.ID.(string)).pos = to
	}
	if l := e.LinkCreated; l != nil {
		say("link %v>%v", l.FromPin, l.ToPin)
		if !g.refuse {
			g.links = append(g.links, [3]any{fmt.Sprintf("new%d", len(g.links)), l.FromPin, l.ToPin})
		}
	}
}

func (g *testGraph) record(f *Frame) { g.apply(f.NodeCanvas("graph", g.layout, g.canvas, g.declare)) }

// graphBench is a 1280 × 800 window with the graph below whatever above records.
// Without anything above, the canvas origin is at (16, 16).
func graphBench(t *testing.T, g *testGraph, around ...func(*Frame)) *bench {
	t.Helper()
	b := &bench{t: t, width: 1280, height: 800, scale: 1}
	g.b = b
	b.c = testContent(t, func(f *Frame) {
		if len(around) > 0 {
			around[0](f)
		}
		g.record(f)
		if len(around) > 1 {
			around[1](f)
		}
	})
	b.frame()
	b.commands = nil
	return b
}

func (g *testGraph) hit() *graphHit { return &g.b.c.graphs[0] }

func (g *testGraph) nodeHit(id string) *graphNodeHit {
	g.b.t.Helper()
	for i := range g.hit().nodes {
		if g.hit().nodes[i].id == id {
			return &g.hit().nodes[i]
		}
	}
	g.b.t.Fatalf("no node %s", id)
	return nil
}

// on is a logical point on a node's title, a little in from its corner.
func (g *testGraph) on(id string) (x, y float64) {
	g.b.t.Helper()
	r := g.nodeHit(id).rect
	return float64(r.Min.X)/g.b.scale + 12, float64(r.Min.Y)/g.b.scale + 10
}

// pinAt is a pin's logical position in the last layout.
func (g *testGraph) pinAt(id any) (x, y float64) {
	g.b.t.Helper()
	for _, n := range g.hit().nodes {
		for _, p := range n.pins {
			if p.id == id {
				return p.center().x / g.b.scale, p.center().y / g.b.scale
			}
		}
	}
	g.b.t.Fatalf("no pin %v", id)
	return 0, 0
}

// curveAt is the logical middle of a link's curve in the last layout.
func (g *testGraph) curveAt(id any) (x, y float64) {
	g.b.t.Helper()
	for _, l := range g.hit().links {
		if l.id == id {
			p := l.curve[graphSegments/2]
			return p.x / g.b.scale, p.y / g.b.scale
		}
	}
	g.b.t.Fatalf("no link %v", id)
	return 0, 0
}

func (g *testGraph) offset(id string) Point {
	r, n := g.nodeHit(id).rect, g.node(id)
	return Point{float64(r.Min.X-g.hit().inner.Min.X) - n.pos.X, float64(r.Min.Y-g.hit().inner.Min.Y) - n.pos.Y}
}

func midDown(x, y float64) platform.Input {
	return platform.Input{Kind: platform.PointerDown, Button: platform.ButtonMiddle, X: x, Y: y}
}

func midUp(x, y float64) platform.Input {
	return platform.Input{Kind: platform.PointerUp, Button: platform.ButtonMiddle, X: x, Y: y}
}

func ctrlWheel(x, y, notches float64) platform.Input {
	return wheel(x, y, notches, platform.ModControl)
}

func (b *bench) clear() { b.commands = nil }

// evaluate runs one frame and returns what it asked for.
func (b *bench) evaluate() (reread, animate bool, consumed int) {
	b.t.Helper()
	req := request(b.now, b.width, b.height, b.scale)
	if !b.reread {
		req.Input = slices.Clone(b.queue)
	}
	r := frame(b.t, b.c, req)
	b.queue, b.reread = b.queue[r.Consumed:], r.Reread
	return r.Reread, r.Animate, r.Consumed
}

func near(a, b Point) bool { return math.Abs(a.X-b.X) < 1e-9 && math.Abs(a.Y-b.Y) < 1e-9 }

func TestNodeCanvasPressDragAndReleaseMakeOneMove(t *testing.T) {
	g := newTestGraph()
	b := graphBench(t, g)
	x, y := g.on("gain")
	b.send(down(x, y), motion(x-100, y+40), motion(x-300, y-40), up(x-310, y-50))

	// The press goes alone, and the frame after it only shows its result.
	if reread, _, consumed := b.evaluate(); !reread || consumed != 1 {
		t.Fatalf("press: reread %t consumed %d", reread, consumed)
	}
	b.want("raise gain", "select [gain][]")
	if reread, _, consumed := b.evaluate(); reread || consumed != 0 {
		t.Fatalf("after the press: reread %t consumed %d", reread, consumed)
	}
	if got := g.hit().nodes[4].id; got != "gain" {
		t.Fatalf("front node %v", got)
	}

	// Hold the release back to look at the preview.
	release := b.queue[2]
	b.queue = b.queue[:2]
	pin, py := g.pinAt("gain.out")
	if reread, animate, _ := b.evaluate(); reread || animate {
		t.Fatalf("preview: reread %t animate %t", reread, animate)
	}
	b.want("raise gain", "select [gain][]")
	if g.node("gain").pos != (Point{620, 140}) || g.offset("gain") != (Point{-300, -40}) {
		t.Fatalf("preview: application %v offset %v", g.node("gain").pos, g.offset("gain"))
	}
	nx, ny := g.pinAt("gain.out")
	if nx != pin-300 || ny != py-40 {
		t.Fatalf("pin moved to %v,%v from %v,%v", nx, ny, pin, py)
	}
	for _, l := range g.hit().links {
		ends := map[any][2]int{"l2": {graphSegments, 0}, "side": {graphSegments, 1}, "l4": {0, 2}}[l.id]
		if l.id == "l1" {
			continue
		}
		if got, want := l.curve[ends[0]], g.nodeHit("gain").pins[ends[1]].center(); got != want {
			t.Errorf("link %v ends at %v, pin at %v", l.id, got, want)
		}
	}

	// The release frame reports the move and still draws it at its end.
	b.send(release)
	b.clear()
	reread, _, _ := b.evaluate()
	b.want("move gain {620 140}>{310 90}")
	if !reread || !g.hit().previewed {
		t.Fatalf("release frame: reread %t previewed %t", reread, g.hit().previewed)
	}
	if r := g.nodeHit("gain").rect.Min.Sub(g.hit().inner.Min); r != image.Pt(310, 90) {
		t.Fatalf("release frame draws it at %v", r)
	}
	if reread, animate, _ := b.evaluate(); reread || animate || g.hit().previewed || g.offset("gain") != (Point{}) {
		t.Fatalf("reread frame: reread %t animate %t offset %v", reread, animate, g.offset("gain"))
	}
	b.want("move gain {620 140}>{310 90}")
	if b.c.capture != "" || b.c.graph != nil || len(b.queue) != 0 {
		t.Fatal("the drag did not end")
	}
}

func TestNodeCanvasClickThresholdAndReturn(t *testing.T) {
	g := newTestGraph()
	g.canvas.SetView(CanvasView{Zoom: 0.5}) // the threshold does not scale
	b := graphBench(t, g)
	x, y := g.on("source")
	b.send(down(x, y), motion(x+6, y), up(x+6, y))
	b.settle()
	b.want("raise source", "select [source][]")

	b.clear()
	b.send(down(x, y), up(x+6.5, y))
	b.settle()
	b.want("raise source", "move source {60 120}>{73 120}")

	// Once past the distance it stays a drag, and coming back moves nothing.
	b.clear()
	x, y = g.on("source")
	b.send(down(x, y))
	b.settle()
	b.send(motion(x+40, y))
	b.frame()
	b.send(motion(x+2, y))
	b.frame()
	if r := g.nodeHit("source").rect.Min.X - g.hit().inner.Min.X; r != 39 { // (73 + 4) × 0.5
		t.Fatalf("inside the distance again, drawn at %d", r)
	}
	b.send(up(x, y))
	reread, _, _ := b.evaluate()
	b.want("raise source")
	if reread {
		t.Fatal("an unmoved node asked for a reread")
	}
}

func TestNodeCanvasCancellation(t *testing.T) {
	for name, cancel := range map[string]platform.Input{
		"escape": key(platform.KeyEscape), "tab": tab(), "focus": {Kind: platform.FocusLost}, "capture": {Kind: platform.CaptureLost}} {
		t.Run(name, func(t *testing.T) {
			g := newTestGraph()
			b := graphBench(t, g)
			x, y := g.on("gain")
			b.send(down(x, y))
			b.settle()
			b.send(motion(x-200, y))
			b.frame()
			released := b.released
			b.send(cancel, motion(x-250, y), up(x-250, y))
			b.settle()
			b.want("raise gain", "select [gain][]") // what the press did stands
			if g.offset("gain") != (Point{}) || b.released != released+1 {
				t.Fatalf("offset %v, %d capture releases", g.offset("gain"), b.released-released)
			}
		})
	}
	t.Run("overflow", func(t *testing.T) {
		g := newTestGraph()
		b := graphBench(t, g)
		x, y := g.on("gain")
		b.send(down(x, y))
		b.settle()
		b.send(motion(x-200, y))
		b.frame()
		b.lost = true
		b.send(up(x-250, y))
		b.settle()
		b.want("raise gain", "select [gain][]")
	})
	for name, change := range map[string]func(*testGraph){
		"node removed": func(g *testGraph) { g.nodes = g.nodes[:4] }, // Gain is in front by then
		"other canvas": func(g *testGraph) { g.canvas = &NodeCanvas{} },
	} {
		t.Run(name, func(t *testing.T) {
			g := newTestGraph()
			b := graphBench(t, g)
			x, y := g.on("gain")
			b.send(down(x, y))
			b.settle()
			b.send(motion(x-200, y))
			b.frame()
			change(g)
			b.frame()
			if b.c.capture != "" || b.released != 1 || g.hit().previewed {
				t.Fatalf("capture %q released %d previewed %t", b.c.capture, b.released, g.hit().previewed)
			}
			b.send(up(x-250, y))
			b.settle()
			b.want("raise gain", "select [gain][]")
		})
	}
	t.Run("result without a target", func(t *testing.T) {
		g := newTestGraph()
		b := graphBench(t, g)
		x, y := g.on("source")
		b.send(down(x, y))
		b.settle()
		b.clear()
		b.send(motion(x+50, y))
		b.frame()
		g.nodes = g.nodes[:4]
		b.send(up(x+50, y))
		if reread, _, _ := b.evaluate(); reread {
			t.Fatal("a dropped move asked for a reread")
		}
		b.want()
	})
}

func TestNodeCanvasFollowsWhatTheApplicationKeeps(t *testing.T) {
	for name, c := range map[string]struct {
		move func(NodeMove) Point
		want Point
	}{
		"accepts":  {nil, Point{420, 440}},
		"adjusts":  {func(NodeMove) Point { return Point{400, 500} }, Point{400, 500}},
		"declines": {func(m NodeMove) Point { return m.From }, Point{620, 140}},
	} {
		t.Run(name, func(t *testing.T) {
			g := newTestGraph()
			g.move = c.move
			b := graphBench(t, g)
			x, y := g.on("gain")
			b.send(down(x, y))
			b.settle()
			b.clear()
			// The click behind the release lands where the preview was, and finds Gain
			// only if the application left it there.
			b.send(up(x-200, y+300), down(x-200, y+300), up(x-200, y+300))
			g.declared = 0
			b.settle()
			want := []string{"move gain {620 140}>{420 440}"}
			evaluations := 4 // the move, its reread, the click that clears and that edit's reread
			if c.want == (Point{420, 440}) {
				want = append(want, "raise gain")
				evaluations = 5 // the press and its reread, then the release
			} else {
				want = append(want, "select [][]")
			}
			b.want(want...)
			if g.node("gain").pos != c.want || g.offset("gain") != (Point{}) {
				t.Fatalf("position %v offset %v", g.node("gain").pos, g.offset("gain"))
			}
			if g.declared != evaluations {
				t.Errorf("%d evaluations, want %d", g.declared, evaluations)
			}
		})
	}
}

func TestNodeCanvasClickBehindACanceledPreview(t *testing.T) {
	g := newTestGraph()
	b := graphBench(t, g)
	x, y := g.on("gain")
	b.send(down(x, y))
	b.settle()
	b.clear()
	fx, fy := g.on("filter")
	b.send(motion(fx, fy))
	b.frame()
	if n, _, _ := g.hit().target(fx, fy, 0); n == nil || n.id != "gain" {
		t.Fatal("the preview does not cover Filter")
	}
	b.send(key(platform.KeyEscape), down(fx, fy))
	if _, _, consumed := b.evaluate(); consumed != 1 {
		t.Fatalf("consumed %d", consumed)
	}
	b.settle()
	b.want("raise filter", "select [filter][]")
}

func TestNodeCanvasLetsAnEarlierActivationThrough(t *testing.T) {
	g := newTestGraph()
	g.selected = "filter"
	var copied []any
	b := graphBench(t, g, nothing, func(f *Frame) {
		if f.Button("copy", "Copy Selected") {
			copied = append(copied, g.selected)
		}
	})
	cx, cy := b.center("copy")
	x, y := g.on("gain")
	b.send(down(cx, cy), up(cx, cy), down(x, y))
	b.settle()
	b.want("raise gain", "select [gain][]")
	if !slices.Equal(copied, []any{"filter"}) {
		t.Fatalf("copied %v", copied)
	}
}

func nothing(*Frame) {}

func TestNodeCanvasUnchangedSelectionAsksForNothing(t *testing.T) {
	g := newTestGraph()
	g.selected = "side"
	b := graphBench(t, g)
	sx, sy := g.curveAt("side")
	x, y := g.on("gain")
	b.send(down(sx, sy), up(sx, sy), down(x, y))
	if reread, _, consumed := b.evaluate(); reread || consumed != 1 {
		t.Fatalf("link: reread %t consumed %d", reread, consumed)
	}
	b.want()
	if reread, _, consumed := b.evaluate(); !reread || consumed != 2 {
		t.Fatalf("node: reread %t consumed %d", reread, consumed)
	}
	b.want("raise gain", "select [gain][]")
	b.evaluate()
	if b.reread || len(b.queue) != 0 {
		t.Fatal("more than one reread")
	}
}

func TestNodeCanvasPressTargets(t *testing.T) {
	g := newTestGraph()
	g.selected = "meter"
	b := graphBench(t, g)
	click := func(x, y float64, want ...string) {
		t.Helper()
		b.clear()
		b.send(down(x, y), up(x, y))
		b.settle()
		b.want(want...)
	}
	px, py := g.pinAt("gain.in")
	click(px-4, py, "raise gain") // the half of the pin outside its node
	b.clear()
	b.send(down(px-4, py), motion(px-90, py), up(px-90, py)) // a pin starts no drag
	b.settle()
	b.want("raise gain")
	click(700, 600, "select [][]")
	click(700, 600) // nothing left to clear
	lx, ly := g.curveAt("side")
	click(lx, ly, "select [][side]")
	b.clear()
	b.send(down(700, 600), motion(760, 600), up(700, 600)) // a drag of empty space
	b.settle()
	b.want()
	right := platform.Input{Kind: platform.PointerDown, Button: platform.ButtonRight, X: 700, Y: 600}
	b.send(right)
	b.settle()
	b.want()

	// A nearer node hides the pins and links behind it.
	nx, ny := g.on("notes")
	click(nx, ny, "raise notes", "select [notes][]")
	g.node("notes").pos = Point{px - 16 - 30, py - 16 - 10}
	g.selected = nil
	b.frame()
	click(px-4, py, "raise notes", "select [notes][]")
}

func TestNodeCanvasLinkToleranceTiesAndMissingPins(t *testing.T) {
	g := newTestGraph()
	g.nodes = []*testNode{
		{"a", Point{0, 0}, func(n *Node) { n.Output("out", "") }},
		{"b", Point{400, 0}, func(n *Node) { n.Input("in", "") }}}
	g.links = [][3]any{{"first", "out", "in"}, {"second", "out", "in"}, {"loose", "out", "gone"}}
	for _, zoom := range []float64{0.5, 1, 1.5} {
		g.canvas = &NodeCanvas{}
		g.canvas.SetView(CanvasView{Zoom: zoom})
		graphBench(t, g)
		if n := len(g.hit().links); n != 2 {
			t.Fatalf("%d links with both pins", n)
		}
		x, y := g.curveAt("first") // level, so the distance is the pointer's y
		at := func(dy float64) any {
			_, _, l := g.hit().target(x, y+dy, 0)
			if l == nil {
				return nil
			}
			return l.id
		}
		if at(6) != "second" || at(-6) != "second" || at(6.1) != nil {
			t.Errorf("zoom %v: %v %v %v", zoom, at(6), at(-6), at(6.1))
		}
	}
}

// The part of a curve a clip hides takes no presses, however near the pointer.
func TestNodeCanvasClippedLinksTakeNoPresses(t *testing.T) {
	clip := image.Rect(0, 0, 100, 100)
	hidden := graphLinkHit{curve: linkCurve(vec{102, 0}, vec{102, 100}, 0)}
	if d := hidden.distance(vec{99, 50}, clip); !math.IsInf(d, 1) {
		t.Errorf("a hidden link is %v away", d)
	}
	partly := graphLinkHit{curve: linkCurve(vec{50, 20}, vec{250, 20}, 0)}
	if d := partly.distance(vec{99, 24}, clip); d != 4 {
		t.Errorf("a partly hidden link is %v away, want 4", d)
	}
	corner := graphLinkHit{curve: linkCurve(vec{40, 90}, vec{160, 110}, 0)} // leaves through the bottom, at x 100
	if d := corner.distance(vec{99, 10}, clip); d < 79 {
		t.Errorf("a far corner is %v away", d)
	}
	at, _, l := (&graphHit{clip: clip, scale: 1, links: []graphLinkHit{partly, hidden}}).target(99, 24, 0)
	if at != nil || l == nil || l.curve != partly.curve {
		t.Error("the hidden link won")
	}
}

// blockID is an application's tagged ID; a pointer is another's.
type blockID struct {
	kind string
	n    int
}

func TestNodeCanvasIDsAreGoValues(t *testing.T) {
	model := &struct{ name string }{"a"}
	c := &NodeCanvas{}
	var edits GraphEdits
	b := newBench(t, func(b *bench, f *Frame) {
		if e := f.NodeCanvas("g", Layout{}, c, func(g *Graph) {
			g.Node(model, Point{10, 10}, NodeFlags{}, func(n *Node) { n.Output(blockID{"pin", 1}, "out") })
			g.Node(blockID{"node", 1}, Point{200, 10}, NodeFlags{}, func(n *Node) { n.Input(blockID{"pin", 2}, "in") })
			g.Link(blockID{"link", 1}, blockID{"pin", 1}, blockID{"pin", 2}, LinkFlags{})
		}); !e.empty() {
			edits = e
		}
	})
	b.send(down(16+14, 16+14))
	b.frame()
	model.name = "b" // identity is the pointer's
	b.frame()
	b.send(motion(50, 60), up(50, 60))
	b.settle()
	if len(edits.NodesMoved) != 1 || edits.NodesMoved[0].ID != any(model) {
		t.Fatalf("edits %+v", edits)
	}
	b.send(down(216+10, 16+14))
	b.settle()
	if edits.NodeRaised != any(blockID{"node", 1}) || !slices.Equal(edits.SelectionChanged.Nodes, []any{blockID{"node", 1}}) {
		t.Fatalf("edits %+v", edits)
	}
}

func TestNodeCanvasCallerErrors(t *testing.T) {
	var node *Node
	var graph *Graph
	empty := func(*Node) {}
	canvas := &NodeCanvas{}
	in := func(declare func(*Graph)) func(*Frame) {
		return func(f *Frame) { f.NodeCanvas("g", Layout{}, canvas, declare) }
	}
	for name, view := range map[string]func(*Frame){
		"nil canvas":         func(f *Frame) { f.NodeCanvas("g", Layout{}, nil, func(*Graph) {}) },
		"nil declare":        in(nil),
		"nil body":           in(func(g *Graph) { g.Node("a", Point{}, NodeFlags{}, nil) }),
		"nil ID":             in(func(g *Graph) { g.Node(nil, Point{}, NodeFlags{}, empty) }),
		"nil pin":            in(func(g *Graph) { g.Node("a", Point{}, NodeFlags{}, func(n *Node) { n.Input(nil, "") }) }),
		"nil end":            in(func(g *Graph) { g.Link("l", nil, "b", LinkFlags{}) }),
		"slice ID":           in(func(g *Graph) { g.Node([]int{1}, Point{}, NodeFlags{}, empty) }),
		"slice in interface": in(func(g *Graph) { g.Node([1]any{[]int{1}}, Point{}, NodeFlags{}, empty) }),
		"slice end":          in(func(g *Graph) { g.Link("l", "a", []int{1}, LinkFlags{}) }),
		"duplicate": in(func(g *Graph) {
			g.Node("a", Point{}, NodeFlags{}, func(n *Node) { n.Input("b", "") })
			g.Link("b", "a", "a", LinkFlags{})
		}),
		"late title":     in(func(g *Graph) { g.Node("a", Point{}, NodeFlags{}, func(n *Node) { n.Label("x"); n.Title("y") }) }),
		"repeated title": in(func(g *Graph) { g.Node("a", Point{}, NodeFlags{}, func(n *Node) { n.Title("x"); n.Title("y") }) }),
		"position":       in(func(g *Graph) { g.Node("a", Point{X: nan()}, NodeFlags{}, empty) }),
		"late node":      in(func(g *Graph) { g.Node("a", Point{}, NodeFlags{}, func(n *Node) { node = n }); node.Label("x") }),
		"late graph":     func(f *Frame) { in(func(g *Graph) { graph = g })(f); graph.Link("l", "a", "b", LinkFlags{}) },
		"view":           func(*Frame) { canvas.SetView(CanvasView{Zoom: math.Inf(1)}) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			testContent(t, view).Frame(request(0, 200, 200, 1))
		})
	}
}

func TestNodeCanvasSetViewSnapsAndReadsBack(t *testing.T) {
	var c NodeCanvas
	if c.View() != (CanvasView{Zoom: 1}) {
		t.Fatalf("zero value %v", c.View())
	}
	for zoom, want := range map[float64]float64{0: 0.25, 0.32: 0.25, 0.325: 0.4, 0.45: 0.5, 0.55: 0.6, 0.85: 0.9, 0.95: 1, 1.04: 1, 1.05: 1.1, 1.45: 1.5, 9: 1.5} {
		c.SetView(CanvasView{Pan: Point{3, 4}, Zoom: zoom})
		if got := c.View(); got != (CanvasView{Point{3, 4}, want}) {
			t.Errorf("%v snapped to %v, want %v", zoom, got, want)
		}
	}
}

func TestNodeCanvasZoomStepsAroundThePointer(t *testing.T) {
	g := newTestGraph()
	b := graphBench(t, g)
	g.selected = "gain"
	b.send(tab())
	b.settle()
	const x, y = 500.0, 300.0
	under := func() Point {
		v := g.canvas.View()
		return Point{(x-16)/v.Zoom - v.Pan.X, (y-16)/v.Zoom - v.Pan.Y}
	}
	point := under()
	zoom := func(want float64) {
		t.Helper()
		if got := g.canvas.View().Zoom; got != want || !near(under(), point) {
			t.Fatalf("zoom %v around %v, want %v around %v", got, under(), want, point)
		}
		if g.hit().view != g.canvas.View() {
			t.Fatal("the layout is behind the view")
		}
	}
	b.send(ctrlWheel(x, y, 1))
	b.settle()
	zoom(1.1)
	for range 9 {
		b.send(ctrlWheel(x, y, -0.1))
	}
	b.settle()
	zoom(1.1)
	b.send(ctrlWheel(x, y, -0.1))
	b.settle()
	zoom(1)
	b.send(ctrlWheel(x, y, 0.9), ctrlWheel(x, y, -0.5), ctrlWheel(x, y, 0.5)) // turning back drops the part
	b.settle()
	zoom(1)
	b.send(ctrlWheel(x, y, -2.5)) // two levels and a part
	b.settle()
	zoom(0.8)
	b.send(ctrlWheel(x, y, -0.5))
	b.settle()
	zoom(0.7)
	b.send(ctrlWheel(x, y, 40), ctrlWheel(x, y, 1))
	b.settle()
	zoom(1.5)
	b.send(ctrlWheel(x, y, -40), ctrlWheel(x, y, -1))
	b.settle()
	zoom(0.25)
	b.send(wheel(x, y, 1, 0), wheel(x, y, 1, platform.ModControl|platform.ModShift)) // neither is a zoom
	b.settle()
	zoom(0.25)
	b.want() // and the graph hears nothing
}

func TestNodeCanvasPanAndZoomLeaveFocusAndSelection(t *testing.T) {
	g := newTestGraph()
	g.selected = "gain"
	text := "a"
	b := graphBench(t, g, func(f *Frame) { text, _ = f.Input("name", "", text) })
	b.send(tab())
	b.settle()
	x, y := g.on("source") // a pan starts over a node too
	b.send(midDown(x, y), motion(x+30, y-20))
	b.settle()
	if v := g.canvas.View(); v.Pan != (Point{30, -20}) || b.c.focus != "name" {
		t.Fatalf("pan %v focus %q", v.Pan, b.c.focus)
	}
	b.send(platform.Input{Kind: platform.TextCommitted, Text: "z"}, motion(-500, 9000)) // typing goes on, and so does the pan
	b.settle()
	if v := g.canvas.View(); v.Pan != (Point{-500 - x, 9000 - y}) || text != "z" {
		t.Fatalf("pan %v text %q", v.Pan, text)
	}
	b.send(motion(x+40, y))
	b.settle()
	b.send(key(platform.KeyEscape), motion(x+400, y), midUp(x+400, y))
	b.settle()
	if v := g.canvas.View(); v.Pan != (Point{40, 0}) || b.c.focus != "name" {
		t.Fatalf("after Escape pan %v focus %q", v.Pan, b.c.focus)
	}
	held := key(platform.KeyEscape)
	held.Repeat = true
	b.send(held)
	b.settle()
	if b.c.focus != "name" {
		t.Fatal("holding Escape left the field")
	}
	b.send(keyUp(platform.KeyEscape), key(platform.KeyEscape))
	b.settle()
	if b.c.focus != "" {
		t.Fatal("a fresh Escape did not leave the field")
	}
	b.want()
}

func TestNodeCanvasFirstButtonOwnsThePointer(t *testing.T) {
	g := newTestGraph()
	b := graphBench(t, g, func(f *Frame) { f.Button("other", "Other") })
	x, y := g.on("gain")
	b.send(down(x, y), midDown(x, y), motion(x+50, y), midUp(x+50, y), motion(x+60, y), up(x+60, y))
	b.settle()
	b.want("raise gain", "select [gain][]", "move gain {620 140}>{680 140}")
	if g.canvas.View().Pan != (Point{}) {
		t.Fatalf("panned to %v", g.canvas.View().Pan)
	}

	b.clear()
	b.send(tab(), midDown(300, 600), motion(310, 600), down(300, 600), platform.Input{Kind: platform.DoubleClick, Button: platform.ButtonLeft, X: 300, Y: 600},
		up(300, 600), motion(330, 600), midUp(330, 600))
	b.settle()
	b.want()
	if g.canvas.View().Pan != (Point{30, 0}) || b.c.focus != "other" || g.selected != "gain" {
		t.Fatalf("pan %v focus %q selected %v", g.canvas.View().Pan, b.c.focus, g.selected)
	}

	// A link press owns it too, though it drags nothing.
	lx, ly := g.curveAt("side")
	b.send(down(lx, ly), midDown(lx, ly), motion(lx+50, ly), up(lx+50, ly), motion(lx+90, ly), midUp(lx+90, ly))
	b.settle()
	b.want("select [][side]")
	if g.canvas.View().Pan != (Point{30, 0}) {
		t.Fatalf("the middle button took over: pan %v", g.canvas.View().Pan)
	}
}

func TestNodeCanvasMiddlePressDuringAnotherDragDoesNothing(t *testing.T) {
	g := newTestGraph()
	gain := 0.5
	b := graphBench(t, g, func(f *Frame) { g.b.fader(f, "gain", &gain) })
	x := 34.0
	b.send(down(x, thumbY(0.5)), midDown(600, 600), motion(x, faderTop), midUp(600, 600), up(x, faderTop))
	b.settle()
	b.want("gain=1")
	if g.canvas.View().Pan != (Point{}) {
		t.Fatalf("pan %v", g.canvas.View().Pan)
	}
}

// Presses behind navigation meet the view it leaves, once that view has been shown.
func TestNodeCanvasPressBehindNavigation(t *testing.T) {
	g := newTestGraph()
	b := graphBench(t, g)
	sx, sy := g.on("source")
	gx, _ := g.on("gain")
	// Panning by the distance between them puts Source where Gain was.
	b.send(midDown(700, 600), motion(700+gx-sx, 600), midUp(700+gx-sx, 600), down(gx, sy))
	if _, _, consumed := b.evaluate(); consumed != 3 {
		t.Fatalf("consumed %d", consumed)
	}
	b.settle()
	b.want("raise source", "select [source][]")
	b.send(up(gx, sy))
	b.settle()

	// Two notches in one batch take a frame each.
	b.send(ctrlWheel(gx, sy, 1), ctrlWheel(gx, sy, 1))
	if _, _, consumed := b.evaluate(); consumed != 1 || g.canvas.View().Zoom != 1.1 {
		t.Fatalf("consumed %d zoom %v", consumed, g.canvas.View().Zoom)
	}
	b.settle()
	if g.canvas.View().Zoom != 1.2 {
		t.Fatalf("zoom %v", g.canvas.View().Zoom)
	}
}

// A button below the canvas moves the view after the canvas was declared. The canvas
// shows it one frame later, and input for the canvas waits for that.
func TestNodeCanvasResetBelowTheCanvas(t *testing.T) {
	g := newTestGraph()
	b := graphBench(t, g, nothing, func(f *Frame) {
		if f.Button("reset", "Reset") {
			g.canvas.SetView(CanvasView{Zoom: 1})
		}
	})
	away := CanvasView{Pan: Point{-300, 0}, Zoom: 1}
	x, y := g.on("source")
	rx, ry := b.center("reset")
	g.canvas.SetView(away)
	b.frame()

	b.send(down(rx, ry), up(rx, ry), down(x, y))
	if _, animate, consumed := b.evaluate(); consumed != 2 || !animate || g.hit().view != away {
		t.Fatalf("activation: consumed %d animate %t shows %v", consumed, animate, g.hit().view)
	}
	if reread, animate, consumed := b.evaluate(); consumed != 0 || animate || reread || g.hit().view != (CanvasView{Zoom: 1}) {
		t.Fatalf("reset: consumed %d animate %t reread %t shows %v", consumed, animate, reread, g.hit().view)
	}
	b.settle()
	b.want("raise source", "select [source][]")

	// With nothing queued it settles after the one frame.
	b.send(up(x, y))
	b.settle()
	g.canvas.SetView(away)
	b.frame()
	b.send(down(rx, ry), up(rx, ry))
	if _, animate, _ := b.evaluate(); !animate {
		t.Fatal("no frame to show the reset")
	}
	if _, animate, _ := b.evaluate(); animate {
		t.Fatal("still not settled")
	}
}

func TestNodeCanvasResetDuringAGesture(t *testing.T) {
	reset := func(g *testGraph) func(*Frame) {
		actions := NewActionRegistry()
		actions.MustRegister("reset", "Ctrl+0", func() { g.canvas.SetView(CanvasView{Zoom: 1}) })
		return func(*Frame) { g.b.c.fallback = actions }
	}
	ctrl0 := platform.Input{Kind: platform.KeyDown, Chord: platform.Chord{Key: '0', Modifiers: platform.ModControl}}

	g := newTestGraph()
	b := graphBench(t, g, reset(g))
	b.send(platform.Input{Kind: platform.FocusGained})
	x, y := g.on("gain")
	b.send(down(x, y))
	b.settle()
	b.send(motion(x+100, y))
	b.frame()
	b.clear()
	b.send(ctrl0, motion(x+120, y), up(x+120, y)) // the view does not even change
	b.settle()
	b.want()
	if g.offset("gain") != (Point{}) || b.released != 1 {
		t.Fatalf("offset %v released %d", g.offset("gain"), b.released)
	}

	b.send(midDown(700, 600), motion(760, 600), ctrl0, motion(790, 600), midUp(790, 600))
	b.settle()
	if g.canvas.View() != (CanvasView{Zoom: 1}) {
		t.Fatalf("the pan came back: %v", g.canvas.View())
	}

	// A move already reported stands.
	b.send(down(x, y), motion(x+100, y), up(x+100, y), ctrl0)
	b.settle()
	b.want("raise gain", "move gain {620 140}>{720 140}")

	// Between frames, the next one starts by ending the drag.
	b.clear()
	b.send(down(x+100, y))
	b.settle()
	g.canvas.SetView(CanvasView{Zoom: 1})
	b.send(motion(x+300, y), up(x+300, y))
	b.settle()
	b.want("raise gain")
}

func TestNodeCanvasStateLastsAsLongAsTheInstance(t *testing.T) {
	g := newTestGraph()
	b := graphBench(t, g)
	show := true
	draw := b.c.draw
	b.c.draw = func(f *Frame) {
		if show {
			draw(f)
		}
	}
	b.send(midDown(700, 600), motion(740, 600))
	b.frame()
	show = false
	b.frame()
	if b.c.capture != "" || b.released != 1 {
		t.Fatalf("capture %q released %d", b.c.capture, b.released)
	}
	show = true
	b.send(motion(800, 600), midUp(800, 600))
	b.settle()
	if v := g.canvas.View(); v.Pan != (Point{40, 0}) || g.hit().view != v {
		t.Fatalf("view %v", v)
	}
}

func TestNodeCanvasPressFocusesItsRegion(t *testing.T) {
	g := newTestGraph()
	b := &bench{t: t, width: 1280, height: 800, scale: 1}
	g.b = b
	b.c = testContent(t, func(f *Frame) {
		f.Button("first", "First")
		f.ActionRegion("region", Layout{Flex: 1}, nil, func(f *Frame) { g.record(f) })
	})
	b.frame()
	b.send(tab())
	b.settle()
	if b.c.focus != "first" {
		t.Fatalf("focus %q", b.c.focus)
	}
	b.send(tab()) // the canvas is no stop
	b.settle()
	if b.c.focus != "first" {
		t.Fatalf("Tab went to %q", b.c.focus)
	}
	b.send(down(700, 600), up(700, 600))
	b.settle()
	if b.c.focus != "" || b.c.regionFocus != "region" {
		t.Fatalf("focus %q region %q", b.c.focus, b.c.regionFocus)
	}
}

// Scrolling that brings a canvas under a resting pointer keeps the wheel.
func TestNodeCanvasWheelWaitsOutAScrollHold(t *testing.T) {
	g := newTestGraph()
	g.layout = Layout{Height: 300}
	var pos Scroll
	b := &bench{t: t, width: 1280, height: 400, scale: 1}
	g.b = b
	b.c = testContent(t, func(f *Frame) {
		f.Scroll("area", Layout{Flex: 1}, &pos, func(f *Frame) {
			f.Column(Layout{Height: 200}, func(*Frame) {})
			g.record(f)
			f.Column(Layout{Height: 400}, func(*Frame) {})
		})
	})
	b.frame()
	b.send(wheel(100, 150, -2, 0), ctrlWheel(100, 150, 1))
	b.settle()
	if pos.Y == 0 || b.c.graphAt(100, 150) == nil || g.canvas.View().Zoom != 1 {
		t.Fatalf("scrolled to %v, zoom %v", pos.Y, g.canvas.View().Zoom)
	}
	at := pos.Y
	b.send(motion(110, 150), ctrlWheel(110, 150, 1)) // the pointer has moved away
	b.settle()
	if g.canvas.View().Zoom != 1.1 || pos.Y != at {
		t.Fatalf("zoom %v scroll %v", g.canvas.View().Zoom, pos.Y)
	}
	b.send(wheel(110, 150, -1, 0)) // a plain wheel still scrolls
	b.settle()
	if pos.Y == at || g.canvas.View().Zoom != 1.1 {
		t.Fatalf("zoom %v scroll %v", g.canvas.View().Zoom, pos.Y)
	}
}

// What is drawn is what a press finds, for a padded canvas partly scrolled out of
// view, at whole and fractional scales and several zooms.
func TestNodeCanvasPixelsAndTargetsAgree(t *testing.T) {
	pinColor, linkColor := RGB(250, 10, 10), RGB(10, 250, 10)
	for _, scale := range []float64{1, 1.5, 1.75} {
		for _, zoom := range []float64{0.25, 0.7, 1, 1.5} {
			t.Run(fmt.Sprintf("scale %v zoom %v", scale, zoom), func(t *testing.T) {
				canvas := &NodeCanvas{}
				canvas.SetView(CanvasView{Pan: Point{10, 80 / zoom}, Zoom: zoom})
				pos := Scroll{X: 37, Y: 30}
				b := &bench{t: t, width: 600, height: 400, scale: scale}
				b.c = testContent(t, func(f *Frame) {
					f.ScrollXY("area", Layout{Width: 330, Height: 200}, &pos, func(f *Frame) {
						f.NodeCanvas("g", Layout{Width: 500, Height: 400, Padding: 9}, canvas, func(g *Graph) {
							g.Node("a", Point{X: 100 / zoom}, NodeFlags{Accent: pinColor}, func(n *Node) { n.Output("out", "o") })
							g.Node("b", Point{300 / zoom, 40 / zoom}, NodeFlags{Accent: pinColor}, func(n *Node) { n.Input("in", "i") })
							g.Link("l", "out", "in", LinkFlags{Color: linkColor})
						})
					})
				})
				img := frame(t, b.c, request(0, b.width, b.height, scale)).Image
				h := &b.c.graphs[0]
				// 16 of root padding and 9 of the canvas's, less what has scrolled.
				if want := image.Pt(int(math.Round(16*scale))+int(math.Round(9*scale)), 0); h.inner.Min.X != want.X-int(math.Round(37*scale)) {
					t.Fatalf("origin %v", h.inner.Min)
				}
				if h.clip == h.inner || h.clip.Min.X <= h.inner.Min.X {
					t.Fatalf("clip %v of %v", h.clip, h.inner)
				}
				out := h.nodes[0].pins[0]
				at := out.center()
				k := zoom * scale
				if want := float64(h.nodes[0].rect.Max.X); math.Abs(at.x-want) > 0.51 || math.Abs(float64(out.rect.Dx())-10*k) > 0.51 {
					t.Fatalf("pin %v at the edge %v", out.rect, want)
				}
				if got, want := h.nodes[0].rect.Min.X-h.inner.Min.X, int(math.Round((100/zoom+10)*k)); got != want {
					t.Fatalf("node at %d, want %d", got, want)
				}
				if n, pin, _ := h.target(at.x+0.2, at.y+0.2, 0); n == nil || pin == nil || colorAt(img, int(at.x), int(at.y)) != render.Color(pinColor) {
					t.Errorf("pin: target %v %v, pixel %v", n, pin, colorAt(img, int(at.x), int(at.y)))
				}
				seen := 0
				for _, i := range []int{6, 12, 18} {
					p := h.links[0].curve[i]
					x, y := int(math.Floor(p.x)), int(math.Floor(p.y))
					if !image.Pt(x, y).In(h.clip) {
						continue
					}
					seen++
					if c := colorAt(img, x, y); c.G < 100 || c.R > c.G/2 {
						t.Errorf("curve at %d,%d drawn as %v", x, y, c)
					}
					if _, _, l := h.target(p.x, p.y, 0); l == nil {
						t.Errorf("curve at %d,%d takes no press", x, y)
					}
				}
				if seen == 0 {
					t.Error("no part of the curve shows")
				}
			})
		}
	}
}

func TestNodeCanvasPresentation(t *testing.T) {
	g := newTestGraph()
	b := graphBench(t, g)
	img := frame(t, b.c, request(0, 1280, 800, 1)).Image
	at := func(x, y int) render.Color { return colorAt(img, 16+x, 16+y) }
	if at(50, 700) != graphGridColor || at(610, 710) != background || at(640, 700) != graphGridColor {
		t.Errorf("grid %v %v %v", at(50, 700), at(600, 710), at(640, 700))
	}
	r := g.nodeHit("gain").rect.Sub(image.Pt(16, 16))
	if r.Min != image.Pt(620, 140) {
		t.Fatalf("Gain at %v", r)
	}
	if at(r.Min.X+20, r.Min.Y) != graphEdge || at(r.Min.X+20, r.Min.Y+3) != graphBand || at(r.Min.X+20, r.Max.Y-3) != graphFace {
		t.Errorf("border %v band %v face %v", at(r.Min.X+20, r.Min.Y), at(r.Min.X+20, r.Min.Y+3), at(r.Min.X+20, r.Max.Y-3))
	}
	g.selected = "gain"
	img = frame(t, b.c, request(time.Second, 1280, 800, 1)).Image
	if at(r.Min.X+20, r.Min.Y+1) != accent || at(r.Min.X+20, r.Min.Y+3) != graphBandOn {
		t.Errorf("selected border %v band %v", at(r.Min.X+20, r.Min.Y+1), at(r.Min.X+20, r.Min.Y+3))
	}
	zoom := func() (count, right int) {
		for _, cmd := range b.c.last.commands {
			if cmd.op == opRound && cmd.color == graphZoomFace {
				count, right = count+1, cmd.rect.Max.X
			}
		}
		return
	}
	if n, right := zoom(); n != 1 || right != 1280-16-8 {
		t.Errorf("%d zoom labels, right edge %d", n, right)
	}
}

func TestNodeCanvasIdleAndDeclaresOnceWhileClipped(t *testing.T) {
	g := newTestGraph()
	g.layout = Layout{Height: 100}
	pos := Scroll{}
	b := &bench{t: t, width: 400, height: 200, scale: 1}
	g.b = b
	b.c = testContent(t, func(f *Frame) {
		f.Scroll("area", Layout{Flex: 1}, &pos, func(f *Frame) {
			g.record(f)
			f.Column(Layout{Height: 900}, func(*Frame) {})
		})
	})
	b.frame()
	pos.Y, g.declared = 500, 0
	reread, animate, _ := b.evaluate()
	if g.declared != 1 || reread || animate || !g.hit().clip.Empty() {
		t.Fatalf("declared %d reread %t animate %t clip %v", g.declared, reread, animate, g.hit().clip)
	}
	b.send(down(50, 50), up(50, 50))
	b.settle()
	b.want()
}

// The real core lends the waiting press again instead of failing.
func TestNodeCanvasWaitsThroughTheCore(t *testing.T) {
	canvas := &NodeCanvas{}
	at := Point{}
	c := runCore(t, func(c *coreBench, f *Frame) {
		e := f.NodeCanvas("g", Layout{Height: 300}, canvas, func(g *Graph) {
			g.Node("n", at, NodeFlags{}, func(n *Node) { n.Title("A node") })
		})
		if e.NodeRaised != nil {
			c.record("raise")
		}
		for _, m := range e.NodesMoved {
			c.record("move %v", m.To)
			at = m.To
		}
		if f.Button("away", "Away") {
			canvas.SetView(CanvasView{Pan: Point{200, 200}, Zoom: 1})
		}
	})
	defer c.stop()
	before := c.evaluations()
	// The button is below the canvas. The press behind it hits the node only where the
	// new view shows it.
	c.input(down(30, 340), up(30, 340), down(225, 225), motion(245, 225), up(245, 225))
	c.waitIdle()
	c.want("raise", "move {20 0}")
	// The button, the view it set, the press, its reread, the move and its reread.
	if n := c.evaluations() - before; n != 6 {
		t.Errorf("%d evaluations, want 6", n)
	}
}
