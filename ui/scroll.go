package ui

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/render"
)

// Scroll is a scroll position, in logical units from the content's top left.
// The application owns it and may set it at any time on the UI thread. A value
// out of range is clamped for display and never rewritten, so a list that
// shrinks and grows back returns to its place, and a very large Y shows the end
// and follows it until the user scrolls. User input writes only the axis it
// moves. NaN panics.
type Scroll struct{ X, Y float64 }

func (s *Scroll) on(a axis) *float64 {
	if a == axisX {
		return &s.X
	}
	return &s.Y
}

// Scroll records a vertical scroll area: a column, laid out by layout, whose
// content may be taller than the area. key scopes body's identities, as Scope
// does, and s holds the position, which the area reads now and user input
// writes. Padding and Gap belong to the content, so padding scrolls with it;
// the rest of layout sizes the area. The content takes the area's width, less a
// lane on the right that is always left for the scrollbar.
//
// An area given no size along its container's main axis (Width or Height, its
// maximum, or Flex) takes the room left, as if Flex were 1. It fills the room it
// is offered, and where that is unbounded it takes its content's size up to its
// maximum: with MaxHeight in a column it grows and then scrolls.
//
// The wheel scrolls the innermost area under the pointer whose content
// overflows, and sideways with Shift held. An area that the wheel moved keeps
// it until the pointer moves away, so a fader that slides under a resting
// pointer is not changed. Tab reaches controls that are scrolled out of view
// and brings them in. A key meant for a focused control out of view only brings
// it back; the next press acts.
func (f *Frame) Scroll(key string, layout Layout, s *Scroll, body func(*Frame)) {
	f.check("Scroll")
	f.scrollArea("Scroll", key, layout, s, false, body)
}

// ScrollXY is Scroll with an area that scrolls both ways. Its content may be as
// wide as it likes, so text in it does not wrap, and each bar takes room only
// while the content overflows on its axis.
func (f *Frame) ScrollXY(key string, layout Layout, s *Scroll, body func(*Frame)) {
	f.check("ScrollXY")
	f.scrollArea("ScrollXY", key, layout, s, true, body)
}

func (f *Frame) scrollArea(what, key string, layout Layout, s *Scroll, both bool, body func(*Frame)) {
	if body == nil {
		panic(fmt.Sprintf("dfx2 ui: %s requires a body", what))
	}
	path := f.claim(what, key)
	if s == nil {
		panic(fmt.Sprintf("dfx2 ui: %s %q requires a *Scroll", what, key))
	}
	content := Layout{Padding: layout.Padding, Gap: layout.Gap}
	area := &node{main: axisY, layout: fillMain(layout, f.current.main), scroll: newScrollNode(what, key, path, s, both)}
	parent := f.scope
	f.scope = path
	defer func() { f.scope = parent }()
	f.container(what, area, func(f *Frame) {
		f.container(what, &node{main: axisY, layout: content}, body)
	})
}

// fillMain gives a layout with no size along main the room left there.
func fillMain(l Layout, main axis) Layout {
	size, limit := l.Width, l.MaxWidth
	if main == axisY {
		size, limit = l.Height, l.MaxHeight
	}
	if size == 0 && limit == 0 && l.Flex == 0 {
		l.Flex = 1
	}
	return l
}

// Scroll area metrics, logical units.
const (
	scrollLane     = 12.0
	scrollThumb    = 8.0 // the thumb's width, centered in its lane
	scrollMinThumb = 24.0
	scrollRadius   = 2.0
	scrollNotch    = 70.0 // a wheel notch, at most two thirds of the viewport
	scrollPage     = 0.9  // a press on the track, as a share of the viewport
	wheelHoldReach = 6.0  // how far the pointer may drift before the wheel is routed afresh
)

var scrollColor = render.Mix(background, foreground, 0.25)

// scrollNode is a recorded scroll area. Its node has one child, the content
// column, a tree's rows or a text field's lines, which solving places at the displayed position.
type scrollNode struct {
	path string
	pos  *Scroll
	at   Scroll // the position when the area was recorded
	both bool

	// Solved, in physical pixels: the viewport's size, how far the content can
	// scroll, and how far it has.
	view, limit, offset [2]int
}

func newScrollNode(what, key, path string, s *Scroll, both bool) *scrollNode {
	if math.IsNaN(s.X) || math.IsNaN(s.Y) {
		panic(fmt.Sprintf("dfx2 ui: %s %q position {%v, %v} is not a number", what, key, s.X, s.Y))
	}
	return &scrollNode{path: path, pos: s, at: *s, both: both}
}

// solveScroll measures the content once, in unbounded room along each axis
// that scrolls, then sizes the area and decides which bars it needs. One bar's
// lane can make the other axis overflow, which the second pass settles.
func (s *solver) solveScroll(n *node, o offer) error {
	a, body := n.scroll, n.children[0]
	outer, low, high, definite := s.bounds(n.layout, o)
	lane := s.px(scrollLane)
	var lanes [2]int // what each axis gives up to the other's bar
	room := [2]int{unbounded, unbounded}
	if !a.both {
		lanes[axisX] = lane
		if outer[axisX] < unbounded {
			room[axisX] = max(outer[axisX]-lane, 0)
		}
	}
	if err := s.solve(body, offer{room: room}); err != nil {
		return err
	}
	for range 2 {
		for i := range 2 {
			switch {
			case definite[i]:
				n.size[i] = outer[i]
			case o.room[i] < unbounded:
				n.size[i] = min(max(o.room[i], low[i]), high[i])
			default:
				n.size[i] = min(max(body.size[i]+lanes[i], low[i]), high[i])
			}
			a.view[i] = max(n.size[i]-lanes[i], 0)
			a.limit[i] = max(body.size[i]-a.view[i], 0)
			if a.both && a.limit[i] > 0 {
				lanes[1-i] = lane
			}
		}
	}
	if !a.both {
		a.limit[axisX] = 0
	}
	for i := range 2 {
		a.offset[i] = int(math.Round(min(max(*a.at.on(axis(i))*s.scale, 0), float64(a.limit[i]))))
		body.pos[i] = -a.offset[i]
	}
	return nil
}

// scrollTo displays offset on one axis of a solved area and stores it, if that
// moves the content.
func (s *solver) scrollTo(n *node, i axis, offset int) {
	a := n.scroll
	offset = min(max(offset, 0), a.limit[i])
	if offset == a.offset[i] {
		return
	}
	a.offset[i], n.children[0].pos[i] = offset, -offset
	*a.pos.on(i) = float64(offset) / s.scale
}

// target is what a reveal brings into view. An axis on which need already shows
// does not move; otherwise it moves as little as shows want, or centers it
// vertically.
type target struct {
	need, want image.Rectangle
	center     bool
}

func (t target) add(p image.Point) target {
	t.need, t.want = t.need.Add(p), t.want.Add(p)
	return t
}

// reveals applies what input asked to bring into view and each tree's pending
// Reveal, which takes the place of a key's for the same tree. It runs on a solved
// layout, before placement. A control the layout does not contain is dropped.
func (s *solver) reveals() {
	path := s.c.reveal
	s.c.reveal = ""
	for _, m := range s.f.trees {
		if m.reveal >= 0 && m.path == path {
			path = ""
		}
	}
	if path != "" {
		s.reveal(s.f.root, path, -1)
	}
	for _, m := range s.f.trees {
		if m.reveal >= 0 {
			s.reveal(s.f.root, m.path, m.reveal)
		}
	}
	for _, m := range s.f.fields {
		if m.ed.show {
			s.reveal(s.f.root, m.path, revealCaret)
			m.ed.show = false
		}
	}
}

// revealCaret is reveal's row for a multiline text field's caret.
const revealCaret = -2

// reveal scrolls every area around the control at path, innermost first, to
// show it where the inner areas have left it. For a tree it shows a row: the
// given one centered, or without one the selected row, or its whole viewport if
// no selected row is shown. For a multiline text field it shows the viewport, or
// the caret if row says so. It returns what shows, relative to n's parent.
func (s *solver) reveal(n *node, path string, row int) (target, bool) {
	at := image.Pt(n.pos[axisX], n.pos[axisY])
	if n.item >= 0 {
		r := image.Rectangle{Min: at, Max: at.Add(image.Pt(n.size[axisX], n.size[axisY]))}
		if n.graph != nil {
			return s.revealInGraph(n, path, at)
		}
		return target{need: r, want: r}, s.f.items[n.item].key == path
	}
	for _, child := range n.children {
		t, ok := s.reveal(child, path, row)
		if !ok {
			continue
		}
		if m := child.tree; m != nil {
			center := row >= 0
			if !center {
				row = m.selected
			}
			if row < 0 {
				view := image.Rect(0, 0, n.scroll.view[axisX], n.scroll.view[axisY])
				return target{need: view, want: view}.add(at), true
			}
			t = s.rowTarget(m, row).add(image.Pt(child.pos[axisX], child.pos[axisY]))
			t.center = center
		}
		if m := child.field; m != nil && m.ed.multi {
			if row != revealCaret {
				view := image.Rect(0, 0, n.scroll.view[axisX], n.scroll.view[axisY])
				return target{need: view, want: view}.add(at), true
			}
			t = s.caretTarget(m).add(image.Pt(child.pos[axisX], child.pos[axisY]))
		}
		if n.scroll != nil {
			t = s.show(n, t)
		}
		return t.add(at), true
	}
	return target{}, false
}

// revealInGraph is reveal for a control inside a node: the part nearer nodes leave of
// it, where the last completed layout had it in its canvas. Nodes are not placed yet.
func (s *solver) revealInGraph(n *node, path string, at image.Point) (target, bool) {
	h, control := s.c.graphOf(n.graph.path, n.graph.canvas), s.c.hitOf(path)
	if h == nil || control == nil || control.layer == 0 || !strings.HasPrefix(path, h.path+graphScopeMark) {
		return target{}, false
	}
	pad := s.px(n.layout.Padding)
	r := control.reach.Sub(h.inner.Min).Add(at).Add(image.Pt(pad, pad))
	return target{need: r, want: r}, true
}

// show scrolls one area to a target given relative to it, and returns the part
// the area then shows. What does not fit shows its start.
func (s *solver) show(n *node, t target) target {
	a := n.scroll
	span := func(r image.Rectangle, i axis) (from, to int) {
		if i == axisX {
			return r.Min.X, r.Max.X
		}
		return r.Min.Y, r.Max.Y
	}
	for _, i := range []axis{axisX, axisY} {
		if from, to := span(t.need, i); from >= 0 && to <= a.view[i] {
			continue
		}
		move := 0
		switch from, to := span(t.want, i); {
		case t.center && i == axisY:
			move = (from + to - a.view[i]) / 2
		case from < 0 || to-from > a.view[i]:
			move = from
		case to > a.view[i]:
			move = to - a.view[i]
		}
		before := a.offset[i]
		s.scrollTo(n, i, before+move)
		by := image.Pt(before-a.offset[i], 0)
		if i == axisY {
			by = image.Pt(0, before-a.offset[i])
		}
		t = t.add(by)
	}
	view := image.Rect(0, 0, a.view[axisX], a.view[axisY])
	return target{need: t.need.Intersect(view), want: t.want.Intersect(view)}
}

// scrollHit is a scroll area in the last completed layout.
type scrollHit struct {
	path        string
	pos         *Scroll
	visible     image.Rectangle
	view, limit [2]int
	bars        [2]scrollBar
	parent      int // the enclosing area, or -1
}

// scrollBar is one axis's bar, empty while its content fits. track is the lane
// beside the viewport, and thumb the part of it, the lane's full width, that the
// thumb takes presses on.
type scrollBar struct{ track, thumb, visible image.Rectangle }

// bar places one axis's bar beside an area's viewport.
func (s *solver) bar(a *scrollNode, i axis, view image.Rectangle) scrollBar {
	length := a.view[i]
	if a.limit[i] == 0 || length == 0 {
		return scrollBar{}
	}
	size := int(math.Round(float64(length) * float64(length) / float64(length+a.limit[i])))
	size = min(max(size, s.px(scrollMinThumb)), length)
	start := int(math.Round(float64(a.offset[i]) / float64(a.limit[i]) * float64(length-size)))
	lane := s.px(scrollLane)
	if i == axisX {
		track := image.Rect(view.Min.X, view.Max.Y, view.Max.X, view.Max.Y+lane)
		return scrollBar{track: track, thumb: image.Rect(view.Min.X+start, track.Min.Y, view.Min.X+start+size, track.Max.Y)}
	}
	track := image.Rect(view.Max.X, view.Min.Y, view.Max.X+lane, view.Max.Y)
	return scrollBar{track: track, thumb: image.Rect(track.Min.X, view.Min.Y+start, track.Max.X, view.Min.Y+start+size)}
}

// emitScroll places an area's content under its viewport, then draws its bars.
// in is the area's own placing, already clipped to r.
func (c *content) emitScroll(s *scene, sv *solver, n *node, r image.Rectangle, in placing) {
	a, body := n.scroll, n.children[0]
	view := image.Rectangle{Min: r.Min, Max: r.Min.Add(image.Pt(a.view[axisX], a.view[axisY]))}
	h := scrollHit{path: a.path, pos: a.pos, visible: in.clip, view: a.view, limit: a.limit, parent: in.area}
	for i := range h.bars {
		h.bars[i] = sv.bar(a, axis(i), view)
		h.bars[i].visible = h.bars[i].track.Intersect(in.clip)
	}
	s.scrolls = append(s.scrolls, h)

	// Scrolling can bring in anything its content extends to, so inside the area
	// only the area's own absence, or an axis it cannot scroll, hides a control
	// for good.
	inner := placing{origin: r.Min, clip: in.clip.Intersect(view), region: in.region, area: len(s.scrolls) - 1}
	if !view.Empty() && !in.reach.Empty() {
		at := r.Min.Add(image.Pt(body.pos[axisX], body.pos[axisY]))
		inner.reach = image.Rectangle{Min: at, Max: at.Add(image.Pt(body.size[axisX], body.size[axisY]))}
		if !a.both {
			inner.reach.Min.X, inner.reach.Max.X = view.Min.X, view.Max.X
		}
	}
	if body.field != nil {
		s.commands = append(s.commands, command{op: opFill, rect: r, color: buttonFace}) // behind the bars too
	}
	s.commands = append(s.commands, command{op: opClip, rect: view})
	switch {
	case body.tree != nil:
		c.emitTree(s, sv, body, view, inner)
	case body.field != nil:
		c.emitMultiline(s, sv, body, a, view, inner)
	default:
		c.emit(s, sv, body, inner)
	}
	s.commands = append(s.commands, command{op: opUnclip})
	s.commands = append(s.commands, c.barCommands(sv, &h)...)
	if body.field != nil {
		s.commands = append(s.commands, sv.focusCommands(&s.items[body.item], r)...)
	}
}

// barCommands draws the thumbs of an area's bars.
func (c *content) barCommands(sv *solver, h *scrollHit) []command {
	var cmds []command
	inset := sv.px((scrollLane - scrollThumb) / 2)
	for i, bar := range h.bars {
		thumb := bar.thumb
		if thumb.Empty() {
			continue
		}
		if axis(i) == axisX {
			thumb.Min.Y, thumb.Max.Y = thumb.Min.Y+inset, thumb.Max.Y-inset
		} else {
			thumb.Min.X, thumb.Max.X = thumb.Min.X+inset, thumb.Max.X-inset
		}
		color := scrollColor
		if c.bar != nil && c.bar.path == h.path && c.bar.axis == axis(i) {
			color = buttonPressed
		}
		cmds = append(cmds, command{op: opRound, rect: thumb, w: float32(scrollRadius * sv.scale), color: color})
	}
	return cmds
}

// scrollArea finds an area of the last completed layout by identity, the open
// lists' first.
func (c *content) scrollArea(path string) *scrollHit {
	if c.menu != nil {
		for _, l := range c.menu.open {
			if l.area.path == path {
				return &l.area
			}
		}
	}
	if c.drop != nil && c.drop.path == path {
		return &c.drop.area
	}
	for i := range c.scrolls {
		if c.scrolls[i].path == path {
			return &c.scrolls[i]
		}
	}
	return nil
}

// scrolled is an area's position on one axis within its range: what it shows.
// limit is the far end.
func (c *content) scrolled(h *scrollHit, i axis) (at, limit float64) {
	limit = float64(h.limit[i]) / c.hitScale
	return min(max(*h.pos.on(i), 0), limit), limit
}

// scrollTo stores a position on one axis, within its range, and reports whether
// it moved the area. Otherwise it writes nothing, so a stored position past the
// end survives. The write precedes the view, which reads it.
func (c *content) scrollTo(h *scrollHit, i axis, to float64) bool {
	at, limit := c.scrolled(h, i)
	if to = min(max(to, 0), limit); to == at {
		return false
	}
	*h.pos.on(i) = to
	return true
}

// barDrag is the scrollbar drag in progress, while capture holds its area's
// path. Coordinates are logical, along the bar; anchor is the position shown at
// the press.
type barDrag struct {
	path        string
	axis        axis
	press, last float64
	anchor      float64
}

// along is the pointer's coordinate on one axis.
func along(i axis, in platform.Input) float64 {
	if i == axisX {
		return in.X
	}
	return in.Y
}

// pressBar starts a drag from a thumb, or moves one page toward a press on the
// track beside it. It reports false if no bar lies under the pointer. Focus
// stays where it is.
func (c *content) pressBar(in platform.Input) bool {
	for n := len(c.scrolls) - 1; n >= 0; n-- { // innermost first
		if c.pressAreaBar(&c.scrolls[n], in) {
			return true
		}
	}
	return false
}

func (c *content) pressAreaBar(h *scrollHit, in platform.Input) bool {
	for i := range h.bars {
		bar, i := &h.bars[i], axis(i)
		if !c.pointIn(in.X, in.Y, bar.visible) {
			continue
		}
		at, _ := c.scrolled(h, i)
		if c.pointIn(in.X, in.Y, bar.thumb) {
			press := along(i, in)
			c.capture = h.path
			c.bar = &barDrag{path: h.path, axis: i, press: press, last: press, anchor: at}
			return true
		}
		page := scrollPage * float64(h.view[i]) / c.hitScale
		if start := bar.thumb.Min; i == axisX && in.X*c.hitScale < float64(start.X) || i == axisY && in.Y*c.hitScale < float64(start.Y) {
			page = -page
		}
		c.scrollTo(h, i, at+page)
		return true
	}
	return false
}

// dragBar moves the content by the pointer's travel since the press, in
// proportion to the thumb's. At the press point it is exactly where it began.
func (c *content) dragBar(in platform.Input) {
	d := c.bar
	h := c.scrollArea(d.path)
	at := along(d.axis, in)
	if h == nil || at == d.last {
		return
	}
	d.last = at
	to := d.anchor
	bar := &h.bars[d.axis]
	travel := bar.track.Size().Sub(bar.thumb.Size())
	if room := travel.X + travel.Y; at != d.press && room > 0 { // one of them is zero
		to += (at - d.press) * float64(h.limit[d.axis]) / float64(room)
	}
	c.scrollTo(h, d.axis, to)
}

// checkScrolls ends a bar drag whose area left the view or no longer needs the
// bar, and a wheel hold whose area or node canvas the view no longer records.
func (c *content) checkScrolls() {
	if d := c.bar; d != nil {
		if h := c.scrollArea(d.path); h == nil || h.bars[d.axis].track.Empty() {
			c.cancelGesture()
		}
	}
	if h := c.hold; h != nil && h.canvas == nil && c.scrollArea(h.path) == nil || h != nil && h.canvas != nil && c.graphOf(h.path, h.canvas) == nil {
		c.hold = nil
	}
}

// wheelHold keeps the wheel with the area it last started to scroll, or the node canvas
// it started to zoom, so that nothing sliding under a resting pointer takes it over. x
// and y are where the pointer was then. A canvas holds only its zoom: other movement
// scrolls the areas under the pointer.
type wheelHold struct {
	path   string
	canvas *NodeCanvas // set for a node canvas
	x, y   float64
}

// scrollWheel moves the nearest area that overflows on an axis, outward from
// the held one or else from the innermost under the pointer. An area at its end
// still consumes the movement. One scrolled out of sight does not move, though it
// keeps its hold: ending that would hand the next notch to whatever fader has
// come to rest under the pointer.
func (c *content) scrollWheel(in platform.Input, i axis, notches float64) {
	at := -1
	held := c.hold != nil && c.hold.canvas == nil
	for n := range c.scrolls {
		h := &c.scrolls[n]
		if held && c.hold.path == h.path || !held && c.pointIn(in.X, in.Y, h.visible) {
			at = n // recorded parents first, so the last is the innermost
		}
	}
	for at >= 0 && (c.scrolls[at].limit[i] == 0 || c.scrolls[at].visible.Empty()) {
		at = c.scrolls[at].parent
	}
	if at < 0 {
		return
	}
	h := &c.scrolls[at]
	if c.scrollNotches(h, i, notches) && c.hold == nil {
		c.hold = &wheelHold{path: h.path, x: in.X, y: in.Y}
	}
}

// scrollNotches moves an area by wheel notches and reports whether it moved.
func (c *content) scrollNotches(h *scrollHit, i axis, notches float64) bool {
	step := min(scrollNotch, float64(h.view[i])/c.hitScale*2/3)
	from, _ := c.scrolled(h, i)
	return c.scrollTo(h, i, from+notches*step)
}
