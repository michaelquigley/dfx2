package ui

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/render"
)

// DashPrecedence decides which edge panels own a dash's corners.
type DashPrecedence int

const (
	HorizontalPrecedence DashPrecedence = iota // Top and Bottom span the full width
	VerticalPrecedence                         // Left and Right span the full height
)

// Dash is one edge panel of a DashManager. The application owns it, configures
// it at setup and may change it at any time on the UI thread. Dragging the
// panel's edge writes Size, before the view runs, and never anything else; a
// lack of room never changes it.
type Dash struct {
	Visible bool
	Size    float64         // preferred width (Left, Right) or height (Top, Bottom), logical units
	MinSize float64         // zero means 40, or MaxSize if that is smaller
	MaxSize float64         // zero means unbounded
	Fixed   bool            // the user cannot resize the panel; it still gives way when room runs short
	Actions *ActionRegistry // the panel's own shortcuts; may be nil
}

// DashManager arranges up to four edge panels around a center.
type DashManager struct {
	Left, Right, Top, Bottom *Dash // nil leaves the edge out
	Precedence               DashPrecedence
	MinCenter                float64         // the room panels leave the center, on both axes; zero means 80
	CenterActions            *ActionRegistry // the center's own shortcuts; may be nil
}

// DashViews draws a dash's parts. An edge whose function is nil is left out; a
// nil Center leaves the center empty.
type DashViews struct {
	Left, Right, Top, Bottom, Center func(*Frame)
}

// Logical dash metrics.
const (
	dashGutter    = 6.0
	dashMinSize   = 40.0
	dashMinCenter = 80.0
	gripLength    = 24.0
	gripWidth     = 2.0
)

// dashTransition is how long a panel takes to show or hide.
const dashTransition = 100 * time.Millisecond

var gripMark = render.Mix(background, foreground, 0.4)

type dashEdge uint8

const (
	dashLeft dashEdge = iota
	dashRight
	dashTop
	dashBottom
	dashCenter
)

// dashKeys are the stable region keys inside a dash's scope.
var dashKeys = [...]string{"left", "right", "top", "bottom", "center"}

// axis is the one a panel is sized along.
func (e dashEdge) axis() axis {
	if e <= dashRight {
		return axisX
	}
	return axisY
}

// leading reports whether the panel lies before the center, so that dragging
// its gutter rightward or downward grows it.
func (e dashEdge) leading() bool { return e == dashLeft || e == dashTop }

// Parts in reading order, by precedence.
var (
	dashHorizontal = [...]dashEdge{dashTop, dashLeft, dashCenter, dashRight, dashBottom}
	dashVertical   = [...]dashEdge{dashLeft, dashTop, dashCenter, dashBottom, dashRight}
)

// Dash records m's panels around a center, each drawn by views into its own
// column, with a gap of 10 and clipped to the space it gets. Configure m at
// setup; the view supplies the draw functions. layout sizes the whole, which
// fills the room it is offered; its Gap does not apply.
//
// Each shown panel is separated from its neighbors by a gutter. Dragging it
// resizes the panel and writes its Size, unless the panel is Fixed. When room
// runs short the center gives way first, down to MinCenter, then the Right or
// Bottom panel down to its minimum, then the Left or Top panel, then the rest
// of the center; after that the dash clips. Panels return to their Size as
// room returns. Visible changes slide the empty panel for a tenth of a second,
// and its draw function runs only while it is fully shown.
//
// Every panel and the center is an ActionRegion, keyed left, right, top,
// bottom and center inside key's scope, so focus and control state survive a
// change of Precedence. While no region in the window is focused, shortcuts
// try the center of the first dash recorded, then its enclosing regions and the
// window's actions, and that center is outlined. A Workspace in that center comes
// before it, and takes the outline. A focused panel never falls
// back to the center. For actions of the whole dash, record it in an
// ActionRegion.
//
// The draw functions run, and Tab moves, in reading order: Top, Left, Center,
// Right, Bottom, or with VerticalPrecedence Left, Top, Center, Bottom, Right.
func (f *Frame) Dash(key string, layout Layout, m *DashManager, views DashViews) {
	f.check("Dash")
	m.validate(key)
	path := f.claim("Dash", key)
	d := &dashNode{minCenter: m.MinCenter}
	if d.minCenter == 0 {
		d.minCenter = dashMinCenter
	}
	// The first dash recorded owns the default route, decided before its
	// children can record another.
	standby := !f.dashed
	f.dashed = true

	panels := [...]*Dash{dashLeft: m.Left, dashRight: m.Right, dashTop: m.Top, dashBottom: m.Bottom}
	draws := [...]func(*Frame){dashLeft: views.Left, dashRight: views.Right, dashTop: views.Top, dashBottom: views.Bottom}
	order := dashHorizontal
	if m.Precedence == VerticalPrecedence {
		order = dashVertical
		d.vertical = true
	}
	parent := f.scope
	f.scope = path
	defer func() { f.scope = parent }()
	place := f.place
	defer func() { f.place = place }()
	f.container("Dash", &node{layout: layout, dash: d}, func(f *Frame) {
		for _, e := range order {
			f.place = placePart
			if e == dashCenter {
				if standby {
					f.place = placeCenter
				}
				draw := views.Center
				if draw == nil {
					draw = func(*Frame) {}
				}
				d.center = f.region("Dash", dashKeys[e], Layout{Gap: gap}, regionMark{actions: m.CenterActions, standby: standby}, draw)
				continue
			}
			if panels[e] == nil || draws[e] == nil {
				continue
			}
			d.panels[e] = f.dashPanel(e, panels[e], draws[e])
		}
	})
}

// dashPanel records one present edge, returning nil while it is hidden.
func (f *Frame) dashPanel(e dashEdge, panel *Dash, draw func(*Frame)) *dashPanel {
	path := f.scope + "/" + dashKeys[e]
	progress, settled := f.c.transition(path, panel.Visible, f.now)
	if !settled {
		f.animate = true
	}
	if progress == 0 {
		return nil
	}
	p := &dashPanel{edge: e, path: path, panel: panel, progress: progress, live: settled && !panel.Fixed}
	p.pref, p.low, p.high = panel.limits()
	if settled {
		p.node = f.region("Dash", dashKeys[e], Layout{Gap: gap}, regionMark{actions: panel.Actions}, draw)
	} else {
		p.node = f.container("Dash", &node{main: axisY, face: true}, func(*Frame) {})
	}
	// The edge keeps its identity whatever panel fills it, but a drag belongs to
	// the panel that was pressed.
	if r := f.c.resize; p.live && r != nil && r.path == path && r.panel == panel {
		r.seen = true
	}
	return p
}

func (m *DashManager) validate(key string) {
	if m == nil {
		panic(fmt.Sprintf("dfx2 ui: Dash %q requires a DashManager", key))
	}
	if m.Precedence != HorizontalPrecedence && m.Precedence != VerticalPrecedence {
		panic(fmt.Sprintf("dfx2 ui: Dash %q precedence %d is unknown", key, m.Precedence))
	}
	length := func(what string, v float64) {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			panic(fmt.Sprintf("dfx2 ui: Dash %q %s %v must be finite and not negative", key, what, v))
		}
	}
	length("MinCenter", m.MinCenter)
	for e, d := range [...]*Dash{dashLeft: m.Left, dashRight: m.Right, dashTop: m.Top, dashBottom: m.Bottom} {
		if d == nil {
			continue
		}
		length(dashKeys[e]+" Size", d.Size)
		length(dashKeys[e]+" MinSize", d.MinSize)
		length(dashKeys[e]+" MaxSize", d.MaxSize)
		if d.MaxSize != 0 && d.MinSize > d.MaxSize {
			panic(fmt.Sprintf("dfx2 ui: Dash %q %s MinSize %v exceeds MaxSize %v", key, dashKeys[e], d.MinSize, d.MaxSize))
		}
	}
}

// limits returns the size the panel shows given room, and its bounds.
func (d *Dash) limits() (pref, low, high float64) {
	low, high = d.MinSize, math.Inf(1)
	if d.MaxSize != 0 {
		high = d.MaxSize
	}
	if low == 0 {
		low = min(dashMinSize, high)
	}
	return min(max(d.Size, low), high), low, high
}

// edgeState is one panel's visibility transition, retained by path. from is
// the progress it started at; a settled panel has nothing left to move.
type edgeState struct {
	visible bool
	from    float64
	start   time.Time
	seen    bool
}

// transition observes a panel's visibility at now and returns its progress,
// 0 hidden to 1 shown, and whether it has settled. A change starts from the
// progress at the frame that first observes it, so earlier idle time never
// counts. A new panel starts settled.
func (c *content) transition(path string, visible bool, now time.Time) (float64, bool) {
	e := c.edges[path]
	if e == nil {
		e = &edgeState{visible: visible, start: now}
		if visible {
			e.from = 1
		}
		c.edges[path] = e
	}
	e.seen = true
	if visible != e.visible {
		e.from, _ = e.progress(now)
		e.visible, e.start = visible, now
	}
	return e.progress(now)
}

func (e *edgeState) progress(now time.Time) (float64, bool) {
	target := 0.0
	if e.visible {
		target = 1
	}
	elapsed := float64(now.Sub(e.start)) / float64(dashTransition)
	if e.from == target || elapsed >= 1 {
		return target, true
	}
	return e.from + (target-e.from)*max(elapsed, 0), false
}

// dashNode is a recorded dash: the panels that take space, by edge, and the
// center. Their nodes are the dash node's children, in reading order.
type dashNode struct {
	minCenter float64
	vertical  bool
	panels    [4]*dashPanel
	center    *node
}

type dashPanel struct {
	edge            dashEdge
	path            string
	panel           *Dash
	progress        float64
	live            bool // its gutter can be dragged
	pref, low, high float64
	node            *node

	// Solved: the gutter relative to the dash, and the center's room above its
	// minimum along this panel's axis.
	gutter image.Rectangle
	spare  int
}

// solveDash fits the panels on each axis on its own, the panels' widths
// against the dash's and their heights against its height. Precedence only
// decides which of the two bands spans the other.
func (s *solver) solveDash(n *node, o offer) error {
	d := n.dash
	outer, low, high, definite := s.bounds(n.layout, o)
	padding := s.px(n.layout.Padding)
	var axes [2]dashAxis
	for a := range 2 {
		axes[a] = s.dashAxis(d, axis(a))
		room := outer[a]
		if !definite[a] {
			if o.room[a] >= unbounded {
				room = axes[a].wanted() + 2*padding
			}
			room = min(max(room, low[a]), high[a])
		}
		n.size[a] = room
		axes[a].solve(max(room-2*padding, 0))
	}

	place := func(n *node, at, size [2]int) error {
		n.pos = [2]int{at[0] + padding, at[1] + padding}
		return s.solve(n, offer{room: size, exact: [2]bool{true, true}})
	}
	for _, p := range d.panels {
		if p == nil {
			continue
		}
		along := p.edge.axis()
		across := 1 - along
		ax, cross := &axes[along], &axes[across]
		var at, size [2]int
		size[along] = ax.extent(p)
		gutter := size[along]
		if !p.edge.leading() {
			gutter = ax.center[1]
			at[along] = gutter + ax.gutter(p)
		}
		// The band with precedence spans the dash; the other spans the center.
		at[across], size[across] = cross.center[0], cross.center[1]-cross.center[0]
		if d.vertical == (along == axisX) {
			at[across], size[across] = 0, max(n.size[across]-2*padding, 0)
		}
		var lo, hi [2]int
		lo[along], hi[along] = gutter, gutter+ax.gutter(p)
		lo[across], hi[across] = at[across], at[across]+size[across]
		p.gutter = image.Rect(lo[0], lo[1], hi[0], hi[1]).Add(image.Pt(padding, padding))
		p.spare = ax.spare()
		if err := place(p.node, at, size); err != nil {
			return err
		}
	}
	x, y := axes[axisX].center, axes[axisY].center
	return place(d.center, [2]int{x[0], y[0]}, [2]int{x[1] - x[0], y[1] - y[0]})
}

// dashAxis is one axis of the space solve, in physical pixels: leading panel,
// gutter, center, gutter, trailing panel.
type dashAxis struct {
	sides     [2]dashSide // leading, trailing
	minCenter int
	center    [2]int // solved start and end
}

type dashSide struct {
	panel            *dashPanel // nil if the side takes no space
	size, low, inset int        // extent, minimum and gutter
}

func (s *solver) dashAxis(d *dashNode, along axis) dashAxis {
	a := dashAxis{minCenter: s.px(d.minCenter)}
	for _, p := range d.panels {
		if p == nil || p.edge.axis() != along {
			continue
		}
		// A moving panel scales as a whole, so it meets both settled layouts.
		side := dashSide{panel: p, size: s.px(p.pref * p.progress), low: s.px(p.low * p.progress), inset: s.px(dashGutter * p.progress)}
		if p.edge.leading() {
			a.sides[0] = side
		} else {
			a.sides[1] = side
		}
	}
	return a
}

func (a *dashAxis) wanted() int {
	return a.sides[0].size + a.sides[0].inset + a.minCenter + a.sides[1].inset + a.sides[1].size
}

// solve divides room. Short of it, the center shrinks to its minimum, then the
// trailing panel, then the leading one, then the rest of the center; what still
// does not fit overflows at the trailing end.
func (a *dashAxis) solve(room int) {
	lead, trail := &a.sides[0], &a.sides[1]
	center := room - lead.size - lead.inset - trail.inset - trail.size
	for _, side := range []*dashSide{trail, lead} {
		give := min(max(a.minCenter-center, 0), side.size-side.low)
		side.size -= give
		center += give
	}
	a.center[0] = lead.size + lead.inset
	a.center[1] = a.center[0] + max(center, 0)
}

func (a *dashAxis) side(p *dashPanel) *dashSide {
	if p.edge.leading() {
		return &a.sides[0]
	}
	return &a.sides[1]
}

func (a *dashAxis) extent(p *dashPanel) int { return a.side(p).size }
func (a *dashAxis) gutter(p *dashPanel) int { return a.side(p).inset }
func (a *dashAxis) spare() int              { return max(a.center[1]-a.center[0]-a.minCenter, 0) }

// gutterHit is a draggable gutter in the last completed layout. A clipped one
// stays listed, so a drag in progress keeps its panel.
type gutterHit struct {
	path      string
	edge      dashEdge
	panel     *Dash
	rect      image.Rectangle
	visible   image.Rectangle
	extent    int     // the panel's solved size in physical pixels, before clipping
	spare     int     // the center's pixels above its minimum on the same axis
	low, high float64 // the panel's logical limits
}

// gutterCommands draws the gutters, marking the draggable ones, and lists those.
func (c *content) gutterCommands(s *scene, sv *solver, n *node, at image.Point, visible image.Rectangle) {
	for _, p := range n.dash.panels {
		if p == nil {
			continue
		}
		r := p.gutter.Add(at)
		s.commands = append(s.commands, command{op: opFill, rect: r, color: background})
		if !p.live {
			continue
		}
		color := gripMark
		if c.capture == p.path {
			color = accent
		}
		mark := image.Pt(max(sv.px(gripWidth), 1), sv.px(gripLength))
		if p.edge.axis() == axisY {
			mark.X, mark.Y = mark.Y, mark.X
		}
		corner := r.Min.Add(r.Size().Sub(mark).Div(2))
		s.commands = append(s.commands, command{op: opFill, rect: image.Rectangle{Min: corner, Max: corner.Add(mark)}.Intersect(r), color: color})
		s.gutters = append(s.gutters, gutterHit{path: p.path, edge: p.edge, panel: p.panel, rect: r, visible: r.Intersect(visible),
			extent: p.node.size[p.edge.axis()], spare: p.spare, low: p.low, high: p.high})
	}
}

// cursorZones are the gutters the pointer can reach.
func cursorZones(gutters []gutterHit) []platform.CursorZone {
	var zones []platform.CursorZone
	for _, g := range gutters {
		if g.visible.Empty() {
			continue
		}
		shape := platform.CursorResizeHorizontal
		if g.edge.axis() == axisY {
			shape = platform.CursorResizeVertical
		}
		zones = append(zones, platform.CursorZone{Rect: g.visible, Cursor: shape})
	}
	return zones
}

// dashResize is the gutter drag in progress, while capture holds its path.
// Coordinates are logical, along the panel's axis. anchor is the size shown at
// the press, and [low, high] its bounds for the whole gesture: it may grow only
// into room the center had then, so a drag can always be reversed.
type dashResize struct {
	panel       *Dash
	path        string
	press, last float64
	anchor      float64
	low, high   float64
	scale       float64
	pixels      int     // the last target in physical pixels at scale, first the size shown
	size        float64 // Size at the press or as last written here
	seen        bool    // the panel can still be dragged in this frame
}

func (c *content) gutterAt(x, y float64) *gutterHit {
	for i := range c.gutters {
		if c.pointIn(x, y, c.gutters[i].visible) {
			return &c.gutters[i]
		}
	}
	return nil
}

// grabGutter starts a resize. It writes nothing and leaves focus alone.
func (c *content) grabGutter(g *gutterHit, in platform.Input) {
	at := along(g.edge.axis(), in)
	logical := func(px int) float64 { return min(max(float64(px)/c.hitScale, g.low), g.high) }
	c.capture = g.path
	c.resize = &dashResize{panel: g.panel, path: g.path, press: at, last: at, anchor: logical(g.extent), low: g.low, high: logical(g.extent + g.spare),
		scale: c.hitScale, pixels: g.extent, size: g.panel.Size}
}

// dragGutter writes the panel's new preference when the size it asks for
// changes on screen, or when the application changed Size underneath the
// gesture. Pushing against a stop therefore keeps a preference that has no room.
// The write precedes the view, which reads it as it would a handler's.
func (c *content) dragGutter(in platform.Input) {
	r := c.resize
	for i := range c.gutters {
		g := &c.gutters[i]
		if g.path != r.path {
			continue
		}
		r.last = along(g.edge.axis(), in)
		travel := r.last - r.press
		if !g.edge.leading() {
			travel = -travel
		}
		target := r.anchor
		if travel != 0 {
			target = min(max(math.Round(r.anchor+travel), r.low), r.high)
		}
		if pixels := int(math.Round(target * r.scale)); pixels != r.pixels || g.panel.Size != r.size {
			g.panel.Size, r.size, r.pixels = target, target, pixels
		}
		return
	}
}

// releaseGutter honors movement only the release reported, then ends the drag.
func (c *content) releaseGutter(in platform.Input) {
	for i := range c.gutters {
		if g := &c.gutters[i]; g.path == c.resize.path && along(g.edge.axis(), in) != c.resize.last {
			c.dragGutter(in)
			break
		}
	}
	c.capture, c.resize = "", nil
}
