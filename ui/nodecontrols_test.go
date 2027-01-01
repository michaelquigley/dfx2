package ui

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// slide records a slider in a node over a model value and reports its edits.
func (g *testGraph) slide(n *Node, key string, value *float64) {
	n.Controls(func(f *Frame) {
		if out, changed := f.Slider(key, "", *value, 0, 1); changed {
			g.b.commands = append(g.b.commands, fmt.Sprintf("%s=%.4g", key, out))
			*value = out
		}
	})
}

// controlHit is a control in a node of the last layout, or nil.
func (g *testGraph) controlHit(node, key string) *hit {
	g.b.t.Helper()
	at := slices.IndexFunc(g.hit().nodes, func(n graphNodeHit) bool { return n.id == node })
	for i := range g.b.c.hits {
		if h := &g.b.c.hits[i]; h.layer == at+1 && strings.HasSuffix(h.path, "/"+key) {
			return h
		}
	}
	return nil
}

// within is a logical point in a control, as fractions of its whole rectangle.
func (g *testGraph) within(node, key string, fx, fy float64) (x, y float64) {
	g.b.t.Helper()
	h := g.controlHit(node, key)
	if h == nil {
		g.b.t.Fatalf("no control %s in %s", key, node)
	}
	return (float64(h.rect.Min.X) + fx*float64(h.rect.Dx())) / g.b.scale, (float64(h.rect.Min.Y) + fy*float64(h.rect.Dy())) / g.b.scale
}

func ctrl0(g *testGraph) platform.Input {
	actions := NewActionRegistry()
	actions.MustRegister("reset", "Ctrl+0", func() { g.canvas.SetView(CanvasView{Zoom: 1}) })
	g.b.c.fallback, g.b.c.active = actions, true
	return platform.Input{Kind: platform.KeyDown, Chord: platform.Chord{Key: '0', Modifiers: platform.ModControl}}
}

func TestNodeControlsStayWithTheirNode(t *testing.T) {
	type model struct {
		name  string
		level float64
	}
	a, z := &model{"a", 0.5}, &model{"z", 0.5}
	order := []*model{a, z}
	canvas := &NodeCanvas{}
	var edits []string
	b := &bench{t: t, width: 800, height: 400, scale: 1}
	b.c = testContent(t, func(f *Frame) {
		e := f.NodeCanvas("g", Layout{Flex: 1}, canvas, func(g *Graph) {
			for _, m := range order {
				x := map[*model]float64{a: 10, z: 300}[m]
				g.Node(m, Point{x, 10}, NodeFlags{}, func(n *Node) {
					n.Title(m.name)
					n.Controls(func(f *Frame) {
						if v, changed := f.Slider("level", "Level", m.level, 0, 1); changed {
							edits = append(edits, m.name)
							m.level = v
						}
					})
				})
			}
		})
		if e.NodeRaised == any(a) {
			order = []*model{z, a}
			edits = append(edits, "raise "+a.name)
		}
	})
	b.frame()
	x, y := 16+10+8+100.0, 0.0
	for i := range b.c.hits {
		y = float64(b.c.hits[i].rect.Min.Y+b.c.hits[i].rect.Max.Y) / 2
	}
	b.send(down(x, y))
	b.settle()
	a.name = "renamed"
	b.send(motion(x+40, y))
	b.settle()
	if !slices.Equal(edits, []string{"raise a", "renamed"}) || a.level <= 0.5 || z.level != 0.5 {
		t.Fatalf("edits %q, levels %v and %v", edits, a.level, z.level)
	}
	if b.c.hits[1].layer != 2 || b.c.capture != b.c.hits[1].path {
		t.Fatal("the grab did not follow the raise")
	}
	kept := a.level
	canvas = &NodeCanvas{}
	b.frame()
	if b.c.capture != "" || b.released != 1 || len(b.c.controls) != 2 || len(b.c.scopes) != 2 {
		t.Fatalf("capture %q released %d, %d controls and %d scopes", b.c.capture, b.released, len(b.c.controls), len(b.c.scopes))
	}
	b.send(motion(x+80, y), up(x+80, y))
	b.settle()
	if a.level != kept || z.level != 0.5 {
		t.Fatalf("levels %v and %v", a.level, z.level)
	}
}

// overlap is a graph of two nodes, with Front over the right part of Back's controls.
func overlap(back func(*Node)) *testGraph {
	return &testGraph{canvas: &NodeCanvas{}, layout: Layout{Flex: 1}, nodes: []*testNode{
		{"back", Point{100, 100}, back},
		{"front", Point{220, 90}, func(n *Node) {
			n.Title("Front")
			for range 5 {
				n.Label("a front node, wide enough for this")
			}
			n.Input("front.in", "in")
		}}}}
}

func TestNodeControlPressRaisesAndActs(t *testing.T) {
	level := 0.8
	var g *testGraph
	g = overlap(func(n *Node) {
		n.Title("Back")
		g.slide(n, "level", &level)
		if level < 0.5 {
			n.Output("low", "low")
			n.Output("lower", "lower")
		}
	})
	g.selected = "front"
	b := graphBench(t, g)
	covered, y := g.within("back", "level", 0.8, 0.5)
	b.send(down(covered, y), up(covered, y)) // the thumb is there, but behind Front
	b.settle()
	b.want("raise front")
	b.clear()

	// The press moves the value at once. The pins that follow from it, and the raise,
	// are in the same evaluation, and the press behind it meets the taller node.
	x, _ := g.within("back", "level", 0.2, 0.5)
	bottom := float64(g.nodeHit("back").rect.Max.Y)
	b.send(down(x, y), up(x, y), down(x, bottom+12))
	if reread, _, consumed := b.evaluate(); !reread || consumed != 1 {
		t.Fatalf("reread %t consumed %d", reread, consumed)
	}
	b.want("level=0.1703", "raise back")
	if g.pinAt("lower"); g.controlHit("back", "level") == nil || b.c.capture == "" {
		t.Fatal("no grab")
	}
	b.settle()
	b.want("level=0.1703", "raise back", "raise back", "select [back][]")
}

func TestNodeControlGrabEndsWithSetView(t *testing.T) {
	level := 0.5
	var g *testGraph
	g = overlap(func(n *Node) { n.Title("Back"); g.slide(n, "level", &level) })
	g.canvas.SetView(CanvasView{Zoom: 1.1})
	b := graphBench(t, g)
	reset := ctrl0(g)
	for range 2 { // the second time the view is already at its default
		x, y := g.within("back", "level", 0.3, 0.5)
		b.send(down(x, y))
		b.settle()
		b.send(motion(x+20, y))
		b.settle()
		kept, released := level, b.released
		b.send(reset, motion(x+60, y), up(x+60, y))
		b.settle()
		if level != kept || b.released != released+1 || b.c.capture != "" {
			t.Fatalf("level %v, want %v; released %d", level, kept, b.released-released)
		}
		if g.canvas.View() != (CanvasView{Zoom: 1}) {
			t.Fatal("no reset")
		}
	}
}

func TestNodeControlCoverage(t *testing.T) {
	pressed, on, choice := 0, false, 0
	var g *testGraph
	body := func(n *Node) {
		n.Title("Back")
		n.Controls(func(f *Frame) {
			if f.Button("go", "A button wide enough to be partly covered") {
				pressed++
			}
			on, _ = f.Checkbox("on", "A checkbox wide enough to be partly covered", on)
			choice, _ = f.Combo("choice", "", choice, []string{"one", "two"})
		})
	}
	g = overlap(body)
	g.stay = true
	b := graphBench(t, g)
	for _, key := range []string{"go", "on"} {
		x, y := g.within("back", key, 0.1, 0.5)
		over, _ := g.within("back", key, 0.7, 0.5)
		b.send(down(x, y), up(over, y))
		b.settle()
		if pressed != 0 || on {
			t.Fatalf("%s acted behind the front node", key)
		}
	}
	b.want("raise back", "raise back")
	for _, key := range []string{"go", "on"} {
		x, y := g.within("back", key, 0.1, 0.5)
		b.send(down(x, y), up(x+5, y))
		b.settle()
	}
	if pressed != 1 || !on {
		t.Fatalf("pressed %d on %t", pressed, on)
	}

	g.nodes[1].pos.X = 320 // the arrow's end of the combo's field
	b.frame()
	x, y := g.within("back", "choice", 0.1, 0.5)
	b.send(down(x, y), up(x, y))
	b.settle()
	if b.c.drop == nil {
		t.Fatal("the list did not open")
	}
	g.nodes[1].pos.X = 120
	b.frame()
	if b.c.drop == nil {
		t.Fatal("partial coverage closed the list")
	}
	g.nodes[1].pos.X = 100
	b.frame()
	if b.c.drop != nil || choice != 0 {
		t.Fatalf("full coverage left the list, or chose %d", choice)
	}
}

func TestNodeControlGeometryAndFocus(t *testing.T) {
	level := 0.5
	var g *testGraph
	g = overlap(func(n *Node) {
		n.Title("Back")
		if n.Zoom() >= 1 {
			g.slide(n, "level", &level)
		} else {
			n.Label(fmt.Sprintf("Level: %.2f", level))
		}
	})
	g.stay = true
	front := g.nodes[1]
	front.pos.X = 700
	g.canvas.SetView(CanvasView{Pan: Point{X: -170}, Zoom: 1.3}) // the slider's left 62 units are out of view
	b := &bench{t: t, width: 1200, height: 800, scale: 1.25}
	g.b = b
	b.c = testContent(t, func(f *Frame) { f.Button("other", "Other"); g.record(f) })
	b.frame()
	h := g.controlHit("back", "level")
	k := 1.3 * 1.25
	if w := h.rect.Dx(); w != int(math.Round(200*k)) || h.visible.Min.X != g.hit().clip.Min.X || h.visible.Dx() >= w {
		t.Fatalf("field %v shows %v", h.rect, h.visible)
	}
	travel := float64(h.rect.Dx() - 2*int(math.Round(2*k)) - int(math.Round(14*k)))
	left := float64(h.visible.Min.X) / 1.25
	_, y := g.within("back", "level", 0, 0.5)
	b.send(down(left-1, y), up(left-1, y)) // just outside the canvas
	b.settle()
	b.want()
	b.send(down(left+1, y), up(left+1, y))
	b.settle()
	at := (float64(h.visible.Min.X) + 1.25 - float64(h.rect.Min.X) - math.Round(2*k) - math.Round(14*k)/2) / travel
	if math.Abs(level-at) > 1e-9 {
		t.Fatalf("pressed at %v, want %v", level, at)
	}
	b.send(down(left+1, y), motion(left+101, y))
	b.settle()
	if want := at + 100*1.25/travel; math.Abs(level-want) > 1e-9 {
		t.Fatalf("dragged to %v, want %v", level, want)
	}
	b.send(motion(5000, 3), up(5000, 3)) // far outside the node
	b.settle()
	if level != 1 {
		t.Fatalf("dragged to %v", level)
	}

	// Covered in part, the slider keeps the keyboard. Covered in full it keeps only its focus.
	level = 0.5
	right := key(platform.KeyArrowRight)
	path := b.c.focus
	step := func(want float64, focus string) {
		t.Helper()
		b.frame()
		b.send(right)
		b.settle()
		if math.Abs(level-want) > 1e-9 || b.c.focus != focus {
			t.Fatalf("level %v, want %v; focus %q", level, want, b.c.focus)
		}
	}
	front.pos.X = 200
	step(0.51, path)
	front.pos.X = 160
	step(0.51, path)
	b.send(tab(), tab())
	b.settle()
	step(0.51, "other")
	front.pos.X = 200
	b.frame()
	b.send(tab())
	b.settle()
	step(0.52, path)

	// Below 100% there is only a label, and the slider that returns starts afresh from
	// what the application kept.
	g.canvas.SetView(CanvasView{Zoom: 0.9})
	b.frame()
	if g.controlHit("back", "level") != nil || b.c.focus != "" || len(b.c.scopes) != 0 {
		t.Fatalf("focus %q, %d scopes", b.c.focus, len(b.c.scopes))
	}
	g.canvas.SetView(CanvasView{Zoom: 1})
	b.frame()
	if g.controlHit("back", "level") == nil || itemOf(t, b.c, g.controlHit("back", "level").path).value != level || level != 0.52 {
		t.Fatalf("level %v", level)
	}
}

func TestNodeControlsAndPinReach(t *testing.T) {
	level := 0.5
	var g *testGraph
	g = overlap(func(n *Node) { g.slide(n, "level", &level); n.Input("back.in", "in") })
	g.nodes[1].pos = Point{900, 90}
	g.canvas.SetView(CanvasView{Zoom: 0.25})
	b := graphBench(t, g)
	h := g.controlHit("back", "level")
	px, py := g.pinAt("back.in")
	x, y := float64(h.rect.Min.X)+0.5, float64(h.rect.Max.Y)-0.5
	if math.Hypot(x-px, y-py) > graphPinNear {
		t.Fatalf("the slider at %v,%v is out of the pin's reach at %v,%v", x, y, px, py)
	}
	b.send(down(x, y), up(x, y))
	b.settle()
	if level != 0 || b.c.focus != h.path {
		t.Fatalf("level %v focus %q: the pin took the press", level, b.c.focus)
	}

	level = 0.5
	g.nodes = []*testNode{g.node("back"), g.node("front")}
	g.node("front").pos = Point{220, 90}
	g.canvas.SetView(CanvasView{Zoom: 1})
	g.node("back").pos.Y = g.node("front").pos.Y + 110 // level with Front's pin
	b.frame()
	px, py = g.pinAt("front.in")
	hx, hy := g.within("back", "level", 0, 0.5)
	g.node("back").pos.Y += math.Round(py - hy)
	b.frame()
	b.clear()
	if x = px - 8; !g.b.c.touches(g.controlHit("back", "level"), x, py) || x < hx {
		t.Fatal("the slider is not there")
	}
	b.send(down(x, py))
	b.settle()
	if b.want("raise front"); level != 0.5 || b.c.graph == nil || b.c.graph.pin != "front.in" {
		t.Fatalf("level %v: the slider took the press", level)
	}
}

func TestNodeControlsWheelAndZoom(t *testing.T) {
	level := 0.5
	var g *testGraph
	setup := func(zoom float64, around ...func(*Frame)) *bench {
		level = 0.5
		g = overlap(func(n *Node) {
			n.Title("Back")
			if n.Zoom() >= 1 {
				g.slide(n, "level", &level)
			} else {
				n.Label(fmt.Sprintf("Level: %.2f", level))
			}
		})
		g.nodes[1].pos.X = 700
		g.canvas.SetView(CanvasView{Zoom: zoom})
		return graphBench(t, g, around...)
	}
	label := func() (x, y float64) { // on the value's label, clear of the pins
		r := g.nodeHit("back").rect
		return float64(r.Min.X) + 30, float64(r.Max.Y) - 14
	}
	zoom := func(want float64) {
		t.Helper()
		if got := g.canvas.View().Zoom; got != want {
			t.Fatalf("zoom %v, want %v", got, want)
		}
	}

	// Input queued behind a zoom meets the controls it brings.
	b := setup(0.9)
	x, y := label()
	b.send(ctrlWheel(x, y, 1), down(x, y), up(x, y))
	if reread, _, consumed := b.evaluate(); reread || consumed != 1 {
		t.Fatalf("reread %t consumed %d", reread, consumed)
	}
	if !b.c.touches(g.controlHit("back", "level"), x, y) {
		t.Fatal("no slider under the pointer")
	}
	b.settle()
	if zoom(1); level >= 0.5 || len(b.commands) != 2 || b.commands[1] != "raise back" {
		t.Fatalf("level %v after %q", level, b.commands)
	}
	b = setup(0.9, func(f *Frame) { f.Button("first", "First") })
	b.send(tab())
	b.settle()
	x, y = label()
	b.send(ctrlWheel(x, y, 1), tab(), key(platform.KeyArrowRight))
	b.settle()
	b.want("level=0.51")

	// The wheel goes on zooming as the slider comes up under a still pointer.
	b = setup(0.8)
	x, y = label()
	for range 3 {
		b.send(ctrlWheel(x+2, y, 1))
	}
	b.settle()
	if zoom(1.1); level != 0.5 || !b.c.touches(g.controlHit("back", "level"), x+2, y) {
		t.Fatalf("level %v", level)
	}
	b.send(wheel(x+2, y, 1, 0)) // a plain notch is not for the slider yet either
	b.settle()
	b.want()
	b.send(ctrlWheel(x+2+6, y, 1)) // six units is not away yet
	b.settle()
	b.want()
	zoom(1.2)
	x, y = g.within("back", "level", 0.5, 0.5)
	b.send(ctrlWheel(x, y, 1), wheel(x, y, 1, platform.ModAlt), wheel(x, y, 1, platform.ModControl|platform.ModAlt), wheel(x, y, -1, 0))
	b.settle()
	b.want("level=0.6", "level=0.601", "level=0.611", "level=0.601")
	zoom(1.2)
	level = 1
	b.frame()
	b.clear()
	b.send(ctrlWheel(x, y, 1)) // at its bound it still takes the notch
	b.settle()
	b.want()
	zoom(1.2)

	// A press routes the wheel afresh, and so does losing focus.
	for _, end := range [][]platform.Input{{down(-5, -5), up(-5, -5)}, {{Kind: platform.FocusLost}}} {
		b = setup(0.9)
		x, y = label()
		b.send(ctrlWheel(x, y, 1))
		b.send(end...)
		b.send(ctrlWheel(x, y, 1))
		b.settle()
		b.want("level=0.6")
		zoom(1)
	}
}

func TestNodeControlsWaitOutAScrollHold(t *testing.T) {
	level := 0.5
	var g *testGraph
	g = overlap(func(n *Node) { g.slide(n, "level", &level) })
	g.nodes[0].pos, g.nodes[1].pos.X = Point{10, 10}, 600
	g.layout = Layout{Height: 300}
	var pos Scroll
	b := &bench{t: t, width: 800, height: 400, scale: 1}
	g.b = b
	b.c = testContent(t, func(f *Frame) {
		f.Scroll("area", Layout{Flex: 1}, &pos, func(f *Frame) {
			f.Button("top", "Top")
			f.Column(Layout{Height: 400}, func(*Frame) {})
			g.record(f)
			f.Column(Layout{Height: 400}, func(*Frame) {})
		})
	})
	b.frame()
	// Tab brings in a control of a node from below the fold, by the node's own place.
	b.send(tab(), tab())
	b.settle()
	h := g.controlHit("back", "level")
	if b.c.focus != h.path || h.visible != h.rect || pos.Y == 0 {
		t.Fatalf("focus %q shows %v of %v at %v", b.c.focus, h.visible, h.rect, pos.Y)
	}
	x, y := g.within("back", "level", 0.5, 0.5)
	pos.Y -= 70
	b.frame()
	b.send(wheel(x, y, -1, 0), wheel(x, y, -0.1, 0))
	b.settle()
	b.want() // the area moved under the pointer and keeps the wheel
	b.send(wheel(x+8, y, 1, 0))
	b.settle()
	b.want("level=0.51")
}

func TestNodeCanvasConnections(t *testing.T) {
	for _, zoom := range []float64{0.5, 1} {
		g := newTestGraph()
		g.selected = "meter"
		g.canvas.SetView(CanvasView{Zoom: zoom})
		b := graphBench(t, g)
		fx, fy := g.pinAt("filter.out")
		sx, sy := g.pinAt("gain.side")
		preview := func() *command {
			for i := len(b.c.last.commands) - 1; i >= 0; i-- {
				if cmd := &b.c.last.commands[i]; cmd.op == opCurve && cmd.color == foreground {
					return cmd
				}
			}
			return nil
		}
		ends := func(x0, y0, x1, y1 float64) {
			t.Helper()
			cmd := preview()
			if cmd == nil {
				t.Fatal("no preview")
			}
			for i, want := range map[int][2]float64{0: {x0, y0}, len(cmd.points) - 1: {x1, y1}} {
				if got := cmd.points[i]; math.Hypot(float64(got[0])-want[0], float64(got[1])-want[1]) > 0.01 {
					t.Fatalf("zoom %v: end %d at %v, want %v", zoom, i, got, want)
				}
			}
		}
		highlighted := func() bool {
			return slices.ContainsFunc(b.c.last.commands, func(c command) bool { return c.op == opRound && c.color == accent && c.rect.Dx() < 30 })
		}

		// Reach is in logical units at every zoom. A plain click asks for nothing.
		b.send(down(fx+9.9, fy), up(fx+9.9, fy))
		b.settle()
		b.want("raise filter")
		b.send(down(fx+9.9, fy), motion(fx+15.9, fy)) // six units exactly
		b.settle()
		if preview() != nil {
			t.Fatal("a preview before the drag began")
		}
		b.send(motion(fx+40, fy-60))
		b.settle()
		ends(fx, fy, fx+40, fy-60)
		if highlighted() {
			t.Fatal("a highlight away from any input")
		}
		// Gain's two inputs are both in range, and the nearer wins.
		b.send(motion(sx-10, sy+4))
		b.settle()
		ends(fx, fy, sx, sy)
		if !highlighted() {
			t.Fatal("no highlight on the pin")
		}
		b.send(key(platform.KeyEscape), up(sx-10, sy+4))
		b.settle()
		b.want("raise filter", "raise filter")
		if preview() != nil {
			t.Fatal("Escape left the preview")
		}

		// From the input the curve and the request still run from the output.
		b.clear()
		b.send(down(sx, sy), motion(fx+20, fy+10))
		b.settle()
		ends(fx, fy, sx, sy)
		b.send(up(fx+20, fy+10))
		if reread, _, _ := b.evaluate(); !reread {
			t.Fatal("no reread")
		}
		b.settle()
		b.want("raise gain", "link filter.out>gain.side")
		if g.selected != "meter" {
			t.Fatalf("selected %v", g.selected)
		}
		g.curveAt("new4")

		// Inputs do not connect to inputs, nor to an output out of reach.
		b.clear()
		mx, my := g.pinAt("meter.in")
		b.send(down(sx, sy), up(mx, my-1))
		b.settle()
		b.want("raise gain")
	}
}

func TestNodeCanvasConnectionsNeedPinsThatShow(t *testing.T) {
	g := newTestGraph()
	b := graphBench(t, g)
	sx, sy := g.pinAt("gain.side")
	ix, iy := g.pinAt("gain.in")
	fx, fy := g.pinAt("filter.out")
	g.node("notes").pos = Point{sx - 16 - 40, sy - 16 - 8} // over Sidechain's pin only
	b.frame()
	if !(image.Pt(int(sx), int(sy))).In(g.nodeHit("notes").rect) || image.Pt(int(ix), int(iy)).In(g.nodeHit("notes").rect) {
		t.Fatal("Notes covers the wrong pins")
	}
	b.send(down(fx, fy), up(sx, sy))
	b.settle()
	b.want("raise filter", "link filter.out>gain.in")

	// The target slides out of reach under a still pointer.
	g.node("notes").pos.Y = 500
	b.frame()
	b.clear()
	b.send(down(fx, fy), motion(sx, sy))
	b.settle()
	g.node("gain").pos.Y += 200
	b.frame()
	b.send(up(sx, sy))
	b.settle()
	b.want("raise filter")
	g.node("gain").pos.Y -= 200

	// The pointer leaves the canvas with the pin still in range. Capture and preview last.
	g.node("gain").pos.X = 2
	g.canvas.SetView(CanvasView{Pan: Point{8, 0}, Zoom: 1})
	b.frame()
	b.clear()
	sx, sy = g.pinAt("gain.side")
	fx, fy = g.pinAt("filter.out")
	b.send(down(fx, fy), motion(sx, sy), motion(14, sy))
	b.settle()
	if b.c.graph == nil || math.Abs(sx-14) > graphSnap {
		t.Fatal("no drag, or the pin is out of range")
	}
	b.send(up(14, sy))
	b.settle()
	b.want("raise filter")
}

func TestNodeCanvasConnectionFollowsTheDeclaration(t *testing.T) {
	flipped, missing := false, false
	level := 0.5
	var g *testGraph
	g = &testGraph{canvas: &NodeCanvas{}, layout: Layout{Flex: 1}, nodes: []*testNode{
		{"a", Point{100, 100}, func(n *Node) {
			n.Title("A")
			g.slide(n, "level", &level)
			if flipped {
				n.Input("pin", "pin")
			} else {
				n.Output("pin", "pin")
			}
		}},
		{"b", Point{500, 100}, func(n *Node) {
			n.Title("B")
			if !missing {
				n.Input("in", "in")
			}
		}}}}
	b := graphBench(t, g)
	x, y := g.pinAt("pin")
	ix, iy := g.pinAt("in")

	b.send(down(x, y), motion(x+100, y))
	b.settle()
	flipped = true
	b.frame()
	if b.c.graph != nil || b.released != 1 {
		t.Fatal("the drag outlived its pin's direction")
	}
	b.send(up(ix, iy))
	b.settle()
	b.want("raise a")
	flipped = false
	b.frame()

	// The far end disappears in the evaluation that hears of the release.
	b.clear()
	b.send(down(x, y), motion(ix, iy))
	b.settle()
	missing = true
	b.send(up(ix, iy))
	if reread, _, _ := b.evaluate(); reread {
		t.Fatal("a dropped connection asked for a reread")
	}
	b.want("raise a")

	// Likewise when a key's edit, just before, is what removes it.
	missing = false
	b.frame()
	sx, sy := g.within("a", "level", 0.5, 0.5)
	b.send(down(sx, sy), up(sx, sy))
	b.settle()
	b.clear()
	body := g.node("b").body
	g.node("b").body = func(n *Node) { missing = level < 0.5; body(n) }
	g.nodes[0], g.nodes[1] = g.node("a"), g.node("b")
	x, y = g.pinAt("pin")
	b.frame()
	b.send(down(sx, sy), motion(sx-50, sy), up(sx-50, sy), down(x, y), up(ix, iy))
	b.settle()
	if len(b.commands) != 3 || b.commands[0] != "raise a" || b.commands[2] != "raise a" {
		t.Fatalf("commands %q", b.commands)
	}
}

func TestNodeCanvasConnectionAnswers(t *testing.T) {
	for _, refuse := range []bool{false, true} {
		g := newTestGraph()
		g.refuse = refuse
		b := graphBench(t, g)
		x, y := g.pinAt("meter.in")
		fx, fy := g.pinAt("filter.out")
		b.send(down(x, y))
		b.settle()
		b.clear()
		// The release brings all the movement there is. A press waits behind it.
		b.send(up(fx, fy), down(700, 600), up(700, 600))
		g.declared = 0
		if reread, _, consumed := b.evaluate(); !reread || consumed != 1 {
			t.Fatalf("reread %t consumed %d", reread, consumed)
		}
		if reread, _, consumed := b.evaluate(); reread || consumed != 0 {
			t.Fatalf("answer: reread %t consumed %d", reread, consumed)
		}
		b.want("link filter.out>meter.in")
		if got := len(g.hit().links); got != 5 && !refuse || got != 4 && refuse {
			t.Fatalf("%d links", got)
		}
		b.settle()
		if _, animate, _ := b.evaluate(); animate || g.declared != 4 || b.c.graph != nil || b.c.capture != "" {
			t.Fatalf("not settled: animate %t, %d evaluations", animate, g.declared)
		}
		b.want("link filter.out>meter.in")
		if refuse {
			g.links = append(g.links, [3]any{"late", "filter.out", "meter.in"})
			b.frame()
			for _, p := range g.hit().links[4].curve { // it runs behind Gain
				if n, _, l := g.hit().target(p.x, p.y, 0); n == nil && l.id == "late" {
					b.send(down(p.x, p.y), up(p.x, p.y))
					break
				}
			}
			b.settle()
			b.want("link filter.out>meter.in", "select [][late]")
		}
	}
}

func TestNodeControlsCallerErrors(t *testing.T) {
	for name, body := range map[string]func(*Node){
		"nil body":      func(n *Node) { n.Controls(nil) },
		"duplicate key": func(n *Node) { n.Controls(func(f *Frame) { f.Button("a", "a"); f.Button("a", "a") }) },
		"title after":   func(n *Node) { n.Controls(func(f *Frame) { f.Label("a") }); n.Title("late") },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			g := newTestGraph()
			g.nodes[0].body = body
			graphBench(t, g)
		})
	}
	g := newTestGraph()
	var kept *Node
	g.nodes[0].body = func(n *Node) { kept = n }
	graphBench(t, g)
	for name, use := range map[string]func(){"Zoom": func() { kept.Zoom() }, "Controls": func() { kept.Controls(nothing) }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s after its callback did not panic", name)
				}
			}()
			use()
		}()
	}
}

// Other controls take their places from the zoomed layout too.
func TestNodeControlsOtherKindsWhileZoomed(t *testing.T) {
	text, gain := "wwwwwwww", 0.0
	var g *testGraph
	g = overlap(func(n *Node) {
		n.Controls(func(f *Frame) {
			text, _ = f.Input("name", "", text)
			gain, _ = f.Fader("gain", gain)
		})
	})
	g.nodes[1].pos.X = 700
	g.canvas.SetView(CanvasView{Zoom: 1.5})
	b := graphBench(t, g)
	x, y := g.within("back", "name", 0, 0.5)
	w, err := b.c.text.Measure("wwww", 64*14*3/2)
	if err != nil {
		t.Fatal(err)
	}
	x += buttonPadX*1.5 + float64(w.Float())
	b.send(down(x, y), up(x, y), platform.Input{Kind: platform.TextCommitted, Text: "|"})
	b.settle()
	if text != "wwww|wwww" {
		t.Fatalf("typed into %q", text)
	}
	h := g.controlHit("back", "gain")
	x, y = float64(h.rect.Min.X+h.rect.Max.X)/2, float64(h.rect.Max.Y)-1.5*(faderInset+faderHandle/2)
	b.send(down(x, y), motion(x, y-1.5*(faderHeight-2*faderInset-faderHandle)/2))
	b.settle()
	if math.Abs(gain-0.5) > 1e-9 {
		t.Fatalf("half the travel gave %v", gain)
	}
	b.send(up(x, y-1000))
	b.settle()
	if gain != 1 {
		t.Fatalf("gain %v", gain)
	}
}

// Keys and text queued behind navigation act on the view it leaves, as if a frame had
// come between them.
func TestNodeControlKeysWaitForNavigation(t *testing.T) {
	level, name, pressed := 0.5, "x", 0
	setup := func(focus string) (*bench, *testGraph) {
		t.Helper()
		level, name, pressed = 0.5, "x", 0
		var g *testGraph
		g = overlap(func(n *Node) {
			g.slide(n, "level", &level)
			n.Controls(func(f *Frame) {
				name, _ = f.Input("name", "", name)
				if f.Button("go", "Go") {
					pressed++
				}
			})
		})
		g.nodes[1].pos.X = 700
		b := graphBench(t, g, func(f *Frame) { f.Button("first", "First") }, func(f *Frame) { f.Button("last", "Last") })
		for i := 0; i < 5 && !strings.HasSuffix(b.c.focus, "/"+focus); i++ {
			b.send(tab())
			b.settle()
		}
		if h := g.controlHit("back", focus); h == nil || b.c.focus != h.path {
			t.Fatalf("focus %q, want %s", b.c.focus, focus)
		}
		b.commands = nil
		return b, g
	}
	away := []platform.Input{midDown(700, 600), motion(-900, 600), midUp(-900, 600)}
	for _, between := range []bool{false, true} {
		run := func(b *bench, then ...platform.Input) {
			t.Helper()
			b.send(away...)
			if between {
				b.settle()
				b.frame()
			}
			b.send(then...)
			b.settle()
		}
		b, _ := setup("level")
		run(b, key(platform.KeyArrowRight))
		if level != 0.5 {
			t.Fatalf("between %t: an arrow moved a hidden slider to %v", between, level)
		}
		b, _ = setup("name")
		run(b, typed("y"))
		if name != "x" {
			t.Fatalf("between %t: text reached a hidden field: %q", between, name)
		}
		b, _ = setup("go")
		b.send(key(platform.KeySpace))
		b.settle()
		run(b, keyUp(platform.KeySpace))
		if pressed != 0 {
			t.Fatalf("between %t: Space released a hidden button", between)
		}
		b, _ = setup("level")
		run(b, tab())
		if b.c.focus != "first" {
			t.Fatalf("between %t: Tab went to %q", between, b.c.focus)
		}
	}

	// During a pan Tab cancels in the same frame, and then goes on from where it left the view.
	b, g := setup("level")
	b.send(midDown(700, 600), motion(-900, 600), tab(), motion(700, 600))
	b.frame()
	moved := g.canvas.View()
	if b.c.graph != nil || moved.Pan.X != -1600 {
		t.Fatalf("Tab left the pan going, at %v", moved)
	}
	b.settle()
	if b.c.focus != "first" || g.canvas.View() != moved {
		t.Fatalf("Tab went to %q with the view at %v", b.c.focus, g.canvas.View())
	}
}

// The keyboard reaches what scrolling can show and nearer nodes leave, whatever
// shows now.
func TestNodeControlReachIsWhatScrollingCanShow(t *testing.T) {
	level := 0.5
	var g *testGraph
	g = overlap(func(n *Node) { g.slide(n, "level", &level) })
	g.layout, g.stay = Layout{Height: 300}, true
	front := g.nodes[1]
	front.pos = Point{90, 90}
	var pos Scroll
	b := &bench{t: t, width: 800, height: 400, scale: 1}
	g.b = b
	b.c = testContent(t, func(f *Frame) {
		f.Scroll("area", Layout{Flex: 1}, &pos, func(f *Frame) {
			f.Button("top", "Top")
			f.Column(Layout{Height: 400}, func(*Frame) {})
			g.record(f)
			f.Column(Layout{Height: 400}, func(*Frame) {})
		})
	})
	b.frame()

	// Below the fold and covered in full: scrolling could not show it.
	b.send(tab(), tab())
	b.settle()
	if !strings.HasSuffix(b.c.focus, "top") || pos.Y != 0 {
		t.Fatalf("focus %q at %v, want top at 0", b.c.focus, pos.Y)
	}

	// Covered only over its upper half, which is all that shows.
	slider, over := g.controlHit("back", "level").rect, g.hit().nodes[1].rect
	half := slider.Dy() / 2
	front.pos.Y -= float64(over.Max.Y - slider.Min.Y - half)
	bottom := 400 - 16 // of the scroll area
	hide := func() {
		t.Helper()
		pos.Y = float64(slider.Min.Y + half/2 - bottom)
		b.frame()
		if h := g.controlHit("back", "level"); !h.visible.Empty() || h.reach.Empty() || h.reach.Dy() != slider.Dy()-half {
			t.Fatalf("shows %v, within reach %v of %v", h.visible, h.reach, h.rect)
		}
	}
	shown := func(what string) {
		t.Helper()
		h := g.controlHit("back", "level")
		if b.c.focus != h.path || h.visible.Empty() || h.visible.Max.Y != h.rect.Max.Y || level != 0.5 {
			t.Fatalf("%s: focus %q shows %v of %v, level %v", what, b.c.focus, h.visible, h.rect, level)
		}
	}
	hide()
	b.send(tab())
	b.settle()
	b.frame()
	shown("Tab")
	hide()
	b.send(key(platform.KeyArrowRight))
	b.settle()
	b.frame()
	shown("the first key")
	b.send(keyUp(platform.KeyArrowRight), key(platform.KeyArrowRight))
	b.settle()
	if level != 0.51 {
		t.Fatalf("the second key left %v", level)
	}
}
