package ui

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/michaelquigley/dfx2/internal/render"
	"github.com/michaelquigley/dfx2/internal/text"
)

// Node canvas metrics in canvas units, which zoom with the graph.
const (
	graphGrid     = 50.0
	graphPadding  = 8.0
	graphRowGap   = 4.0
	graphRadius   = 4.0
	graphBorder   = 1.0
	graphSelected = 2.0 // a selected node's border
	graphPin      = 5.0 // a pin's radius
	graphLine     = 2.0
	graphLineOn   = 3.0  // a selected link's width
	graphTangent  = 50.0 // how far a link's control points lie from its pins
)

// The zoom percentage, in logical units, which stay the same at every zoom.
const (
	graphZoomPad    = 4.0
	graphZoomMargin = 8.0
	graphZoomRadius = 3.0
)

// graphHalo is how far the highlight of the pin a connection has snapped to extends past
// it, in logical units, so that it shows at every zoom.
const graphHalo = 4.0

// graphSegments is how many straight pieces a link's curve is drawn and hit-tested as.
const graphSegments = 24

var (
	graphGridColor = render.Mix(background, foreground, 0.05)
	graphFace      = render.Mix(background, foreground, 0.08)
	graphEdge      = render.Mix(background, foreground, 0.25)
	graphBand      = render.Mix(background, foreground, 0.18)
	graphBandOn    = render.Mix(background, accent, 0.55)
	graphPinColor  = render.Mix(background, foreground, 0.75)
	graphLinkColor = render.Mix(background, foreground, 0.55)
	graphZoomFace  = render.Color{R: graphFace.R, G: graphFace.G, B: graphFace.B, A: 190}
)

// vec is a point in physical pixels, not rounded to them.
type vec struct{ x, y float64 }

// graphHit is a node canvas in the last completed layout. Its geometry is in
// physical pixels, where drawing put it.
type graphHit struct {
	path      string
	canvas    *NodeCanvas
	view      CanvasView      // as shown
	previewed bool            // it shows a node where a drag has it
	inner     image.Rectangle // the drawing area; the canvas origin is its top left
	clip      image.Rectangle // the part of it that shows
	region    int             // the innermost enclosing action region, or -1
	nodes     []graphNodeHit  // back to front
	links     []graphLinkHit  // those with both pins, in declared order
	scale     float64         // physical pixels per logical unit
}

type graphNodeHit struct {
	id   any
	pos  Point // as declared
	rect image.Rectangle
	pins []graphPinHit
}

type graphPinHit struct {
	id   any
	out  bool            // an output
	rect image.Rectangle // the circle's bounds
}

func (p graphPinHit) center() vec {
	return vec{float64(p.rect.Min.X+p.rect.Max.X) / 2, float64(p.rect.Min.Y+p.rect.Max.Y) / 2}
}

type graphLinkHit struct {
	id    any
	curve [graphSegments + 1]vec
}

func (v vec) pixel() image.Point { return image.Pt(int(math.Floor(v.x)), int(math.Floor(v.y))) }

// target finds what a left press at a point in physical pixels meets. It is the front
// node there, with the nearest of its pins that reaches the point, or else the nearest
// link that does by the part of its curve that shows. The later of two as near wins.
// layer is that of a control under the point, whose node comes before its own pins, or 0.
func (h *graphHit) target(x, y float64, layer int) (node *graphNodeHit, pin *graphPinHit, link *graphLinkHit) {
	at := vec{x, y}.pixel()
	for i := len(h.nodes) - 1; i >= 0; i-- {
		n := &h.nodes[i]
		if i == layer-1 {
			return n, nil, nil
		}
		if pin, _ := h.pinNear(i, x, y, graphPinNear*h.scale, nil); pin != nil {
			return n, pin, nil
		}
		if at.In(n.rect) {
			return n, nil, nil
		}
	}
	reach := graphNear * h.scale
	for i := range h.links {
		if d := h.links[i].distance(vec{x, y}, h.clip); d <= reach {
			link, reach = &h.links[i], d
		}
	}
	return nil, nil, link
}

// pinNear is the nearest of a node's pins that show, the later of two as near, within
// reach of a point, and how far it is. With facing it takes only outputs or only inputs.
func (h *graphHit) pinNear(node int, x, y, reach float64, facing *bool) (pin *graphPinHit, away float64) {
	pins := h.nodes[node].pins
	for i := range pins {
		p := &pins[i]
		c := p.center()
		d := math.Hypot(x-c.x, y-c.y)
		if d > reach || facing != nil && p.out != *facing || !h.uncovered(node, c.pixel()) {
			continue
		}
		pin, reach = p, d
	}
	return pin, reach
}

// uncovered reports whether a pixel of a node shows: inside the canvas's visible part and
// not behind a nearer node.
func (h *graphHit) uncovered(node int, at image.Point) bool {
	if !at.In(h.clip) {
		return false
	}
	for _, n := range h.nodes[node+1:] {
		if at.In(n.rect) {
			return false
		}
	}
	return true
}

// snap is the pin a connection's loose end at a point in physical pixels takes, or nil:
// the nearest that shows and faces the way given. Outside the visible canvas there is
// none.
func (h *graphHit) snap(x, y float64, out bool) (pin *graphPinHit) {
	if !(vec{x, y}).pixel().In(h.clip) {
		return nil
	}
	reach := graphSnap * h.scale
	for i := range h.nodes {
		if p, d := h.pinNear(i, x, y, reach, &out); p != nil {
			pin, reach = p, d
		}
	}
	return pin
}

// uncover is what nearer nodes leave of a rectangle, in pieces.
func uncover(r image.Rectangle, nearer []graphNodeHit) []image.Rectangle {
	parts := []image.Rectangle{r}
	for _, n := range nearer {
		var left []image.Rectangle
		for _, p := range parts {
			o := p.Intersect(n.rect)
			if o.Empty() {
				left = append(left, p)
				continue
			}
			for _, piece := range [4]image.Rectangle{{Min: p.Min, Max: image.Pt(p.Max.X, o.Min.Y)}, {Min: image.Pt(p.Min.X, o.Max.Y), Max: p.Max},
				{Min: image.Pt(p.Min.X, o.Min.Y), Max: image.Pt(o.Min.X, o.Max.Y)}, {Min: image.Pt(o.Max.X, o.Min.Y), Max: image.Pt(p.Max.X, o.Max.Y)}} {
				if !piece.Empty() {
					left = append(left, piece)
				}
			}
		}
		parts = left
	}
	return parts
}

// distance is how far a point is from the part of the curve inside clip, or infinite
// if none is.
func (l *graphLinkHit) distance(p vec, clip image.Rectangle) float64 {
	nearest := math.Inf(1)
	for i := range graphSegments {
		a, b, ok := clipSegment(l.curve[i], l.curve[i+1], clip)
		if !ok {
			continue
		}
		dx, dy, t := b.x-a.x, b.y-a.y, 0.0
		if length := dx*dx + dy*dy; length > 0 {
			t = min(max(((p.x-a.x)*dx+(p.y-a.y)*dy)/length, 0), 1)
		}
		nearest = min(nearest, math.Hypot(p.x-a.x-t*dx, p.y-a.y-t*dy))
	}
	return nearest
}

// clipSegment is the part of a segment inside r, by Liang and Barsky's method.
func clipSegment(a, b vec, r image.Rectangle) (vec, vec, bool) {
	dx, dy, t0, t1 := b.x-a.x, b.y-a.y, 0.0, 1.0
	for _, e := range [4][2]float64{{-dx, a.x - float64(r.Min.X)}, {dx, float64(r.Max.X) - a.x},
		{-dy, a.y - float64(r.Min.Y)}, {dy, float64(r.Max.Y) - a.y}} {
		switch p, q := e[0], e[1]; {
		case p == 0 && q < 0:
			return a, b, false
		case p < 0:
			t0 = max(t0, q/p)
		case p > 0:
			t1 = min(t1, q/p)
		}
	}
	return vec{a.x + t0*dx, a.y + t0*dy}, vec{a.x + t1*dx, a.y + t1*dy}, t0 <= t1
}

// linkCurve is dfx's cubic from an output to an input, level at both ends, as points.
func linkCurve(from, to vec, tangent float64) (curve [graphSegments + 1]vec) {
	a, b := vec{from.x + tangent, from.y}, vec{to.x - tangent, to.y}
	for i := range curve {
		t := float64(i) / graphSegments
		u := 1 - t
		w := [4]float64{u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t}
		curve[i] = vec{w[0]*from.x + w[1]*a.x + w[2]*b.x + w[3]*to.x, w[0]*from.y + w[1]*a.y + w[2]*b.y + w[3]*to.y}
	}
	return curve
}

// graphBox is one node laid out in physical pixels: its geometry, its text and its
// columns of controls.
type graphBox struct {
	graphNodeHit
	band     int // the title band's height, or 0
	text     []command
	controls []graphColumn
}

type graphColumn struct {
	body *node
	at   image.Point
}

// solveGraph measures the controls inside a graph's nodes, at the scale the graph shows
// at. Placing the nodes needs only their sizes.
func (s *solver) solveGraph(g *Graph) error {
	inner := &solver{c: s.c, f: s.f, scale: g.view.Zoom * s.scale}
	for i := range g.nodes {
		for _, r := range g.nodes[i].rows {
			if r.body == nil {
				continue
			}
			if err := inner.solve(r.body, offer{room: [2]int{unbounded, unbounded}}); err != nil {
				return err
			}
		}
	}
	return nil
}

// graphSolver places a graph's contents at one zoom and display scale.
type graphSolver struct {
	s      *solver
	origin image.Point
	pan    Point
	units  float64 // physical pixels per canvas unit
}

// px converts a length in canvas units to whole physical pixels.
func (g *graphSolver) px(v float64) int {
	return int(math.Round(min(max(v*g.units, -maxLength), maxLength)))
}

// at is where a canvas point shows.
func (g *graphSolver) at(p Point) image.Point {
	return g.origin.Add(image.Pt(g.px(p.X+g.pan.X), g.px(p.Y+g.pan.Y)))
}

// line measures the first line of value at the graph's font size. Its height is a
// line's even if value is empty.
func (g *graphSolver) line(value string) (textLine, error) {
	if i := strings.IndexAny(value, lineBreaks); i >= 0 {
		value = value[:i]
	}
	measured := value
	if value == "" {
		measured = "0"
	}
	sys := g.s.c.text
	p, err := sys.Paragraph(measured, text.FixedOf(float32(labelSize*g.units)))
	if err != nil {
		return textLine{}, err
	}
	lines, err := sys.Lines(p, text.Fixed((maxLength>>6)*64))
	if err != nil {
		return textLine{}, err
	}
	t := textLine{lines: lines[:min(len(lines), 1)]}
	t.width, t.height = extent(t.lines)
	if value == "" {
		t.lines, t.width = nil, 0
	}
	return t, nil
}

// box lays out a node's rows with its outer top left at pos.
func (g *graphSolver) box(n *graphNode, pos Point) (graphBox, error) {
	pad, gap := g.px(graphPadding), g.px(graphRowGap)
	b := graphBox{graphNodeHit: graphNodeHit{id: n.id, pos: n.pos}}
	rows, width := make([]textLine, len(n.rows)), 0
	for i, r := range n.rows {
		if r.body != nil {
			rows[i] = textLine{width: r.body.size[axisX], height: r.body.size[axisY]}
		} else {
			var err error
			if rows[i], err = g.line(r.text); err != nil {
				return b, err
			}
		}
		width = max(width, rows[i].width)
	}
	top := g.at(pos)
	left, right, y := top.X+pad, top.X+pad+width, top.Y+pad
	across := max(g.px(2*graphPin), 1) // a pin's diameter
	for i, r := range n.rows {
		x, bottom := left, y+rows[i].height
		switch r.kind {
		case rowInput, rowOutput:
			edge := top.X
			if r.kind == rowOutput {
				x, edge = right-rows[i].width, right+pad
			}
			corner := image.Pt(edge-across/2, y+(rows[i].height-across)/2)
			b.pins = append(b.pins, graphPinHit{id: r.id, out: r.kind == rowOutput, rect: image.Rectangle{Min: corner, Max: corner.Add(image.Pt(across, across))}})
		}
		if r.body != nil {
			b.controls = append(b.controls, graphColumn{body: r.body, at: image.Pt(left, y)})
		} else {
			b.text = append(b.text, command{op: opText, rect: image.Rect(x, y, x+rows[i].width, bottom), color: foreground, lines: rows[i].lines})
		}
		y = bottom + gap
		if r.kind == rowTitle {
			b.band = bottom + pad - top.Y
			y = top.Y + b.band + pad
		}
	}
	switch {
	case len(n.rows) == 0:
		y += pad
	case b.band > 0 && len(n.rows) == 1:
		y = top.Y + b.band
	default:
		y += pad - gap
	}
	b.rect = image.Rect(top.X, top.Y, right+pad, y)
	return b, nil
}

// commands draws a node: its border and face, the title band, the text and the pins.
func (g *graphSolver) commands(b *graphBox, flags NodeFlags) []command {
	tint := render.Color(flags.Accent)
	tinted := flags.Accent != (Color{})
	edge, band, pin, width := graphEdge, graphBand, graphPinColor, max(g.px(graphBorder), 1)
	if flags.Selected {
		edge, band, width = accent, graphBandOn, max(g.px(graphSelected), width+1)
	}
	if tinted {
		band, pin = tint, tint
		if flags.Selected {
			edge = highlight(tint)
		}
	}
	radius := float32(graphRadius * g.units)
	face := b.rect.Inset(width)
	within := max(radius-float32(width), 0)
	cmds := []command{{op: opRound, rect: b.rect, w: radius, color: edge}, {op: opRound, rect: face, w: within, color: graphFace}}
	if b.band > 0 {
		top := b.rect
		top.Max.Y = top.Min.Y + b.band
		cmds = append(cmds, command{op: opClip, rect: top}, command{op: opRound, rect: face, w: within, color: band}, command{op: opUnclip})
	}
	cmds = append(cmds, b.text...)
	for _, p := range b.pins {
		cmds = append(cmds, command{op: opRound, rect: p.rect, w: float32(p.rect.Dx()) / 2, color: pin})
	}
	return cmds
}

// highlight is how a color shows on something selected: a third of the way to white,
// and opaque.
func highlight(c render.Color) render.Color {
	c.A = 255
	return render.Mix(c, render.RGB(255, 255, 255), 0.3)
}

// graphPreview is the node a drag has moved and where to, or nil: the drag in
// progress, or the one this evaluation has just reported.
func (c *content) graphPreview(g *Graph) (any, Point) {
	if q := c.graph; q != nil && g.is(q.path, q.canvas) && q.node != nil && q.moved {
		return q.node, q.to
	}
	if g.moved != nil {
		return g.moved.ID, g.moved.To
	}
	return nil, Point{}
}

// linkPreview is the connection being drawn on a graph, or the one this evaluation has
// just reported: its ends, output first, and the pin its loose end has taken, if any. h
// is the layout being drawn, and pins its pins' centers.
func (c *content) linkPreview(g *Graph, h *graphHit, pins map[any]vec) (from, to vec, snapped *graphPinHit, ok bool) {
	if q := c.graph; q != nil && g.is(q.path, q.canvas) && q.pin != nil && q.moved {
		from, to = pins[q.pin], vec{q.at[0] * h.scale, q.at[1] * h.scale}
		if snapped = h.snap(to.x, to.y, !q.out); snapped != nil {
			to = snapped.center()
		}
		if !q.out {
			from, to = to, from
		}
		return from, to, snapped, true
	}
	if l := g.linked; l != nil {
		return pins[l.FromPin], pins[l.ToPin], nil, true
	}
	return vec{}, vec{}, nil, false
}

// curveCommand draws a link's curve, width canvas units wide. Half as wide in pixels as
// in canvas units is as thin as a line stays clear.
func (g *graphSolver) curveCommand(curve [graphSegments + 1]vec, width float64, color render.Color) command {
	points := make([][2]float32, len(curve))
	for i, p := range curve {
		points[i] = [2]float32{float32(p.x), float32(p.y)}
	}
	return command{op: opCurve, points: points, w: float32(max(width*g.units, width/2)), color: color}
}

// emitControls places a node's controls and makes them the window's, as far as the
// canvas shows them and nearer nodes do not cover them. in is the canvas's own placing,
// and layer the node's place in h.
func (c *content) emitControls(s *scene, sv *solver, h *graphHit, b *graphBox, layer int, in placing) error {
	inner := &solver{c: c, f: sv.f, scale: h.view.Zoom * sv.scale}
	for _, column := range b.controls {
		from := len(s.hits)
		c.emit(s, inner, column.body, placing{origin: column.at, clip: h.clip, reach: h.inner.Intersect(in.reach), region: in.region, area: in.area})
		for i := from; i < len(s.hits); i++ {
			t := &s.hits[i]
			t.layer = layer
			// The pointer needs what shows now, and the keyboard what scrolling can show.
			if !t.visible.Empty() {
				if t.parts = uncover(t.visible, h.nodes[layer:]); len(t.parts) == 0 {
					t.visible = image.Rectangle{} // as if clipped away
				}
			}
			var reach image.Rectangle
			for _, part := range uncover(t.reach, h.nodes[layer:]) {
				reach = reach.Union(part)
			}
			t.reach = reach
		}
	}
	return inner.err
}

// emitGraph lays out a node canvas's graph in its rectangle, draws it and records
// where everything went. in is the canvas's own placing, already clipped to r.
func (c *content) emitGraph(s *scene, sv *solver, n *node, r image.Rectangle, in placing) {
	inner := sv.canvasArea(n, r)
	d := n.graph
	h := graphHit{path: d.path, canvas: d.canvas, view: d.view, inner: inner, clip: inner.Intersect(in.clip), region: in.region, scale: sv.scale}
	defer func() { s.graphs = append(s.graphs, h) }()
	g := &graphSolver{s: sv, origin: inner.Min, pan: d.view.Pan, units: d.view.Zoom * sv.scale}

	// Nodes first, since links end at their pins, though they are drawn over them.
	preview, to := c.graphPreview(d)
	pins := make(map[any]vec)
	var boxes []graphBox
	for i := range d.nodes {
		n, pos := &d.nodes[i], d.nodes[i].pos
		if preview != nil && n.id == preview {
			pos, h.previewed = to, pos != to
		}
		b, err := g.box(n, pos)
		if err != nil {
			sv.err = err
			return
		}
		for _, p := range b.pins {
			pins[p.id] = p.center()
		}
		h.nodes = append(h.nodes, b.graphNodeHit)
		boxes = append(boxes, b)
	}

	s.commands = append(s.commands, command{op: opClip, rect: inner}, command{op: opFill, rect: inner, color: background})
	if !h.clip.Empty() {
		s.commands = append(s.commands, g.grid(h.clip)...)
	}
	tangent := graphTangent * g.units
	for _, l := range d.links {
		from, ok := pins[l.from]
		end, both := pins[l.to]
		if !ok || !both {
			continue
		}
		curve := linkCurve(from, end, tangent)
		h.links = append(h.links, graphLinkHit{id: l.id, curve: curve})
		color, width := graphLinkColor, graphLine
		if l.flags.Color != (Color{}) {
			color = render.Color(l.flags.Color)
		}
		if l.flags.Selected {
			width = graphLineOn
			if color = highlight(color); l.flags.Color == (Color{}) {
				color = accent
			}
		}
		s.commands = append(s.commands, g.curveCommand(curve, width, color))
	}
	for i := range boxes {
		b := &boxes[i]
		if !b.rect.Inset(-g.px(graphPin) - 1).Intersect(h.clip).Empty() {
			s.commands = append(s.commands, g.commands(b, d.nodes[i].flags)...)
		}
		if err := c.emitControls(s, sv, &h, b, i+1, in); err != nil {
			sv.err = err
			return
		}
	}
	if from, to, snapped, ok := c.linkPreview(d, &h, pins); ok {
		s.commands = append(s.commands, g.curveCommand(linkCurve(from, to, tangent), graphLineOn, foreground))
		if snapped != nil {
			halo := snapped.rect.Inset(-max(sv.px(graphHalo), 1))
			s.commands = append(s.commands, command{op: opRound, rect: halo, w: float32(halo.Dx()) / 2, color: accent},
				command{op: opRound, rect: snapped.rect, w: float32(snapped.rect.Dx()) / 2, color: foreground})
		}
	}
	zoom, err := sv.textLine(fmt.Sprintf("%d%%", int(math.Round(d.view.Zoom*100))))
	if err != nil {
		sv.err = err
		return
	}
	pad := sv.px(graphZoomPad)
	corner := inner.Max.Sub(image.Pt(sv.px(graphZoomMargin), sv.px(graphZoomMargin)))
	box := image.Rectangle{Min: corner.Sub(image.Pt(zoom.width+2*pad, zoom.height+2*pad)), Max: corner}
	s.commands = append(s.commands, command{op: opRound, rect: box, w: float32(graphZoomRadius * sv.scale), color: graphZoomFace},
		command{op: opText, rect: box.Inset(pad), color: foreground, lines: zoom.lines}, command{op: opUnclip})
}

// grid draws the lines that cross clip, each a pixel wide or as near a logical unit
// as the display scale allows.
func (g *graphSolver) grid(clip image.Rectangle) (cmds []command) {
	width := max(int(g.s.scale), 1)
	lines := func(from, to, origin int, pan float64, add func(at int)) {
		first := math.Floor((float64(from-origin)/g.units - pan) / graphGrid)
		count := int(float64(to-from)/(graphGrid*g.units)) + 2
		for i := range count {
			add(origin + g.px((first+float64(i))*graphGrid+pan))
		}
	}
	lines(clip.Min.X, clip.Max.X, g.origin.X, g.pan.X, func(x int) {
		cmds = append(cmds, command{op: opFill, rect: image.Rect(x, clip.Min.Y, x+width, clip.Max.Y), color: graphGridColor})
	})
	lines(clip.Min.Y, clip.Max.Y, g.origin.Y, g.pan.Y, func(y int) {
		cmds = append(cmds, command{op: opFill, rect: image.Rect(clip.Min.X, y, clip.Max.X, y+width), color: graphGridColor})
	})
	return cmds
}
