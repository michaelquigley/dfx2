package ui

import (
	"fmt"
	"math"
	"reflect"
	"strconv"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// Point is a position or a distance in canvas units, right and down.
type Point struct{ X, Y float64 }

// CanvasView is what part of a graph a node canvas shows. A canvas point p
// appears at (p + Pan) × Zoom from the top left of the drawing area, in logical
// units.
type CanvasView struct {
	Pan  Point
	Zoom float64
}

// NodeCanvas is one view of a graph. The application keeps one for each place it
// shows a graph and passes its address to Frame.NodeCanvas. The zero value shows
// the origin at 100%. Pan and zoom last as long as the application keeps the
// instance, whether or not the view records it. Use it on the UI thread.
type NodeCanvas struct {
	view  CanvasView // a zero Zoom, before anything set one, means 1
	wheel float64    // the part of a zoom step the wheel has gathered
	sets  uint64     // SetView calls; a gesture ends when this changes under it
}

// zoomLevels are the zooms a canvas steps through.
var zoomLevels = [...]float64{0.25, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1, 1.1, 1.2, 1.3, 1.4, 1.5}

// zoomLevel is the index of the nearest zoom level, or of the larger of two as near.
func zoomLevel(zoom float64) int {
	const rounding = 1e-9 // decimal midpoints are not exact in binary
	at := 0
	for i, z := range zoomLevels {
		if math.Abs(z-zoom) <= math.Abs(zoomLevels[at]-zoom)+rounding {
			at = i
		}
	}
	return at
}

// View returns the current pan and zoom. It is comparable, so an application that
// saves it can look for a change after recording the canvas.
func (c *NodeCanvas) View() CanvasView {
	v := c.view
	if v.Zoom == 0 {
		v.Zoom = 1
	}
	return v
}

// SetView moves the view, with Zoom snapped to the nearest level from 25% to 150%.
// View returns the result at once, and the canvas shows it the next time the view
// records it. It cancels any drag or pan in progress on the canvas. Pan and Zoom
// must be finite. CanvasView{Zoom: 1} is the view a canvas starts with.
func (c *NodeCanvas) SetView(v CanvasView) {
	if !finite(v.Pan.X, v.Pan.Y, v.Zoom) {
		panic(fmt.Sprintf("dfx2 ui: NodeCanvas.SetView %+v is not finite", v))
	}
	v.Zoom = zoomLevels[zoomLevel(v.Zoom)]
	c.view = v
	c.sets++
}

func finite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// GraphEdits are what the user asked of a graph since it was last recorded. The
// zero value reports nothing.
type GraphEdits struct {
	NodeRaised       any             // the node to bring to the front, or nil
	SelectionChanged *GraphSelection // the whole new selection, or nil if it stays; empty clears it
	NodesMoved       []NodeMove      // the nodes one finished drag moved
	LinkCreated      *LinkCreate     // the connection a finished drag asks for, or nil
}

func (e GraphEdits) empty() bool {
	return e.NodeRaised == nil && e.SelectionChanged == nil && len(e.NodesMoved) == 0 && e.LinkCreated == nil
}

// GraphSelection lists the selected nodes and links by ID.
type GraphSelection struct {
	Nodes []any
	Links []any
}

// NodeMove is one node's move, between positions in canvas units.
type NodeMove struct {
	ID       any
	From, To Point
}

// LinkCreate is a connection the user drew between two pins, output first whichever
// end the drag began at. The application decides whether to accept it, and shows it by
// declaring a link with an ID of its own.
type LinkCreate struct {
	FromPin any // an output
	ToPin   any // an input
}

// NodeFlags is how a node shows. Accent colors its title band and pins, and the
// border while it is selected; a zero Accent leaves the defaults.
type NodeFlags struct {
	Selected bool
	Accent   Color
}

// LinkFlags is how a link shows. A zero Color leaves the default.
type LinkFlags struct {
	Selected bool
	Color    Color
}

// NodeCanvas records an interactive drawing of a graph that occupies one layout
// item, sized as Canvas is, and returns the edits the user asked for. canvas holds
// its pan and zoom. The application owns the graph: declare records its nodes from
// back to front, then its links, with their positions and selection as the
// application has them. The framework calls declare once, before NodeCanvas
// returns, even if layout then hides the canvas.
//
// Apply, adjust or decline the edits after the call. The graph has already been
// declared by then, so the framework evaluates the view once more to show what the
// application kept, before it applies any later input. No Invalidate is needed.
//
// A left press on a node brings it to the front and selects it, and dragging it
// from there moves it: the canvas previews the move and reports it once, on
// release. A press on a control inside a node, or within ten logical units of a pin,
// only raises the node. The control takes that press as usual. A drag from a pin draws
// a connection, which snaps to the nearest pin of the other direction within 24 logical
// units and is reported on release. A press on a link, or within six logical units of
// it, selects the link. A click on empty canvas clears the selection. Drag with the
// middle button to pan. Escape cancels a drag or a pan, as do Tab, the loss of focus,
// SetView, and the view leaving out the canvas or the dragged node or pin.
//
// Scroll with Control to zoom around the pointer. Over a slider or a fader the wheel
// adjusts that instead, but zooming in progress goes on until the pointer has moved
// more than six logical units or a button is pressed.
//
// A left press outside the controls clears control focus and gives the enclosing
// ActionRegion, if any, the window's shortcuts. Tab reaches the controls and not the
// canvas.
func (f *Frame) NodeCanvas(key string, layout Layout, canvas *NodeCanvas, declare func(*Graph)) GraphEdits {
	f.check("NodeCanvas")
	path := f.claim("NodeCanvas", key)
	if canvas == nil {
		panic(fmt.Sprintf("dfx2 ui: NodeCanvas %q requires a *NodeCanvas", key))
	}
	if declare == nil {
		panic(fmt.Sprintf("dfx2 ui: NodeCanvas %q requires a declare function", key))
	}
	layout.validate("NodeCanvas")
	f.c.checkGraph() // before a control inside a node could go on with a drag SetView ended
	g := &Graph{f: f, path: path, canvas: canvas, view: canvas.View(), ids: make(map[any]bool)}
	func() {
		defer func() { g.done = true }()
		declare(g)
	}()
	n := f.leaf(item{role: roleNodeCanvas, key: path, name: key})
	n.layout, n.graph = fillMain(layout, f.current.main), g
	edits := f.c.resolveGraph(g)
	if !edits.empty() {
		f.c.reread = true
	}
	return edits
}

// Graph records one declaration of a graph. It is valid only during the callback
// that received it.
//
// IDs name nodes, pins and links in one namespace. Any comparable value but nil
// serves, compared as Go values are. They must be unique within the graph and
// stable from frame to frame; edits carry the same values back.
type Graph struct {
	f      *Frame
	path   string
	canvas *NodeCanvas
	view   CanvasView // the one view this declaration is shown with
	nodes  []graphNode
	links  []graphLink
	ids    map[any]bool
	done   bool
	moved  *NodeMove   // a move reported in this evaluation, drawn where it ended
	linked *LinkCreate // likewise a connection
}

type graphNode struct {
	id    any
	pos   Point
	flags NodeFlags
	rows  []graphRow // a title comes first
}

type graphRowKind uint8

const (
	rowTitle graphRowKind = iota
	rowLabel
	rowInput
	rowOutput
	rowControls
)

type graphRow struct {
	kind graphRowKind
	id   any // a pin's
	text string
	body *node // a column of controls
}

type graphLink struct {
	id, from, to any
	flags        LinkFlags
}

func (g *Graph) check(what string) {
	if g.done {
		panic(fmt.Sprintf("dfx2 ui: %s after its callback returned", what))
	}
}

func checkGraphID(what string, id any) {
	if id == nil {
		panic(fmt.Sprintf("dfx2 ui: %s requires a non-nil ID", what))
	}
	if !reflect.ValueOf(id).Comparable() {
		panic(fmt.Sprintf("dfx2 ui: %s ID of type %T is not comparable", what, id))
	}
}

// claim checks an ID and takes it for this declaration.
func (g *Graph) claim(what string, id any) {
	checkGraphID(what, id)
	if g.ids[id] {
		panic(fmt.Sprintf("dfx2 ui: %s duplicate ID %v", what, id))
	}
	g.ids[id] = true
}

// Node declares a node with its outer top left at pos, in front of the nodes before
// it. body declares its contents from top to bottom, and they set its size. The
// framework calls body once, before Node returns.
func (g *Graph) Node(id any, pos Point, flags NodeFlags, body func(*Node)) {
	g.check("Graph.Node")
	g.claim("Graph.Node", id)
	if !finite(pos.X, pos.Y) {
		panic(fmt.Sprintf("dfx2 ui: Graph.Node %v position %v is not finite", id, pos))
	}
	if body == nil {
		panic(fmt.Sprintf("dfx2 ui: Graph.Node %v requires a body", id))
	}
	n := &Node{g: g, id: id}
	func() {
		defer func() { n.done = true }()
		body(n)
	}()
	g.nodes = append(g.nodes, graphNode{id: id, pos: pos, flags: flags, rows: n.rows})
}

// Link declares a link from an output pin to an input pin, named by their IDs. Links
// lie behind every node, each over the ones before it. While either pin is not
// declared the link neither shows nor takes the pointer.
func (g *Graph) Link(id, from, to any, flags LinkFlags) {
	g.check("Graph.Link")
	g.claim("Graph.Link", id)
	checkGraphID("Graph.Link from", from)
	checkGraphID("Graph.Link to", to)
	g.links = append(g.links, graphLink{id: id, from: from, to: to, flags: flags})
}

func (g *Graph) node(id any) *graphNode {
	for i := range g.nodes {
		if g.nodes[i].id == id {
			return &g.nodes[i]
		}
	}
	return nil
}

// pin reports whether a pin is declared and which way it faces.
func (g *Graph) pin(id any) (out, ok bool) {
	for i := range g.nodes {
		for _, r := range g.nodes[i].rows {
			if r.id != nil && r.id == id {
				return r.kind == rowOutput, true
			}
		}
	}
	return false, false
}

// Node records one node's contents, each on a line of its own. It is valid only
// during the callback that received it.
type Node struct {
	id   any
	g    *Graph
	rows []graphRow
	done bool
}

func (n *Node) check(what string) {
	if n.done {
		panic(fmt.Sprintf("dfx2 ui: %s after its callback returned", what))
	}
}

func (n *Node) add(what string, r graphRow) {
	n.check(what)
	if r.id != nil || r.kind == rowInput || r.kind == rowOutput {
		n.g.claim(what, r.id)
	}
	n.rows = append(n.rows, r)
}

// Title puts text in a colored band across the top. It is optional, comes before
// everything else in the node and appears at most once.
func (n *Node) Title(text string) {
	if !n.done && len(n.rows) > 0 {
		panic("dfx2 ui: Node.Title must come first, and only once")
	}
	n.add("Node.Title", graphRow{kind: rowTitle, text: text})
}

// Label adds a line of text.
func (n *Node) Label(text string) { n.add("Node.Label", graphRow{kind: rowLabel, text: text}) }

// Input adds an input pin on the left edge, with its label beside it.
func (n *Node) Input(id any, label string) {
	n.add("Node.Input", graphRow{kind: rowInput, id: id, text: label})
}

// Output adds an output pin on the right edge, with its label beside it.
func (n *Node) Output(id any, label string) {
	n.add("Node.Output", graphRow{kind: rowOutput, id: id, text: label})
}

// Zoom is the zoom this declaration of the graph is shown at, with 1 meaning 100%. An
// application can declare less detail below a zoom of its choosing.
func (n *Node) Zoom() float64 {
	n.check("Node.Zoom")
	return n.g.view.Zoom
}

// Controls adds a column of controls to the node. body records them with their usual
// methods and gets their edits back as usual. It may use rows and columns. The framework
// calls it once, before Controls returns, even if layout then hides the node. The node
// grows to fit the column, whose layout values are in canvas units: the controls zoom
// with the graph.
//
// The node's ID scopes the control keys, so two nodes can use the same ones, and a
// control keeps its state as the application raises, moves or relabels its node.
//
// Scroll areas, trees, multiline text fields, dashes, workspaces and node canvases do
// not work inside a node.
func (n *Node) Controls(body func(*Frame)) {
	n.check("Node.Controls")
	if body == nil {
		panic(fmt.Sprintf("dfx2 ui: Node.Controls of %v requires a body", n.id))
	}
	f := n.g.f
	column := &node{item: -1, main: axisY, layout: Layout{Gap: graphRowGap}}
	parent, scope := f.current, f.scope
	f.current, f.scope = column, f.c.nodeScope(graphScope{n.g.path, n.g.canvas, n.id})
	defer func() { f.current, f.scope = parent, scope }()
	body(f)
	n.add("Node.Controls", graphRow{kind: rowControls, body: column})
}

// graphScope is whose controls a scope holds. It compares as Go values do, so a
// pointer names the same node whatever it points at comes to say.
type graphScope struct {
	path   string
	canvas *NodeCanvas
	node   any
}

type graphScopeName struct {
	name string
	seen bool
}

// graphScopeMark comes between a canvas's path and a node's number. No key an
// application chooses escapes to one like it.
const graphScopeMark = `/\#`

// nodeScope is the scope of a node's control keys, which lasts while consecutive
// evaluations record controls in the node.
func (c *content) nodeScope(of graphScope) string {
	s := c.scopes[of]
	if s == nil {
		c.scoped++
		s = &graphScopeName{name: of.path + graphScopeMark + strconv.Itoa(c.scoped)}
		c.scopes[of] = s
	}
	s.seen = true
	return s.name
}

// graphRequest is what input asked of one canvas's graph, awaiting the view. Input
// stops after making one, so there is at most one an evaluation.
type graphRequest struct {
	path       string
	canvas     *NodeCanvas
	raise      any       // a node
	selects    bool      // replace the selection with node or link, or with nothing
	node, link any       // the new selection, at most one
	move       *NodeMove // a finished drag
	connect    *LinkCreate
}

// graphGesture is the press that owns the pointer on a canvas, while capture holds
// its path. Coordinates are logical client units.
type graphGesture struct {
	path   string
	canvas *NodeCanvas
	sets   uint64 // the canvas's SetView calls at the press
	button platform.Button
	press  [2]float64
	node   any        // the node a left drag moves, or nil
	from   Point      // where it was at the press
	to     Point      // and where the drag has it
	moved  bool       // the pointer has traveled past the click distance
	empty  bool       // the press was on empty canvas
	pan    Point      // the pan at a middle press
	pin    any        // the pin a connection starts at, or nil
	out    bool       // which is an output
	at     [2]float64 // the latest pointer position
	seen   bool       // the canvas, and a dragged node or pin, are in this evaluation
}

// graphHold is a press on a control inside a node, which its canvas's SetView ends.
type graphHold struct {
	path   string // the control
	canvas *NodeCanvas
	sets   uint64
}

// is reports whether a gesture or request belongs to a canvas as recorded now. The
// key alone is not enough: another canvas's graph can use the same IDs.
func (g *Graph) is(path string, canvas *NodeCanvas) bool {
	return g.path == path && g.canvas == canvas
}

// resolveGraph settles the gesture and the request against the graph just declared.
func (c *content) resolveGraph(g *Graph) (edits GraphEdits) {
	if q := c.graph; q != nil && g.is(q.path, q.canvas) {
		out, ok := g.pin(q.pin)
		q.seen = (q.node == nil || g.node(q.node) != nil) && (q.pin == nil || ok && out == q.out)
	}
	r := c.request
	if r == nil || !g.is(r.path, r.canvas) {
		return GraphEdits{}
	}
	c.request = nil
	if r.raise != nil && g.node(r.raise) != nil {
		edits.NodeRaised = r.raise
	}
	if r.selects {
		edits.SelectionChanged = g.selection(r.node, r.link)
	}
	if r.move != nil && g.node(r.move.ID) != nil {
		edits.NodesMoved = []NodeMove{*r.move}
		g.moved = r.move
	}
	if l := r.connect; l != nil {
		from, declared := g.pin(l.FromPin)
		to, both := g.pin(l.ToPin)
		if declared && both && from && !to {
			edits.LinkCreated, g.linked = &LinkCreate{l.FromPin, l.ToPin}, l
		}
	}
	return edits
}

// selection is the edit that selects one node, one link or nothing, or nil if that is
// what the application has selected or the target is gone.
func (g *Graph) selection(node, link any) *GraphSelection {
	to := &GraphSelection{}
	found, same := node == nil && link == nil, true
	for _, n := range g.nodes {
		target := node != nil && n.id == node
		found, same = found || target, same && n.flags.Selected == target
	}
	for _, l := range g.links {
		target := link != nil && l.id == link
		found, same = found || target, same && l.flags.Selected == target
	}
	if !found || same {
		return nil
	}
	if node != nil {
		to.Nodes = []any{node}
	}
	if link != nil {
		to.Links = []any{link}
	}
	return to
}
