package ui

import (
	"math"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// Node canvas pointer distances, in logical units at every zoom.
const (
	graphDrag = 6.0 // a press stays a click up to this far
	graphNear = 6.0 // a link takes a press this far from its curve
)

// graphAt is the canvas of the last completed layout that shows under a logical
// point, or nil.
func (c *content) graphAt(x, y float64) *graphHit {
	for i := range c.graphs {
		if c.pointIn(x, y, c.graphs[i].clip) {
			return &c.graphs[i]
		}
	}
	return nil
}

// awaitingGraph reports that nothing may start on a canvas yet: the view has an
// edit or activation to see, which could change the graph, or the canvas last
// showed another pan or zoom, or the preview of a drag that has ended. The event
// waits for a layout to hit-test against. Only this wait can stop the first event a
// frame is lent, since the application may move the view after recording the canvas.
func (c *content) awaitingGraph(h *graphHit) bool {
	if c.awaitingView() {
		return true
	}
	if h.previewed || h.view != h.canvas.View() {
		c.waiting = true
		return true
	}
	return false
}

// graphMoved reports a canvas whose view changed after the frame recorded it, by a
// button below it for one. The next frame shows the change.
func (c *content) graphMoved() bool {
	for i := range c.graphs {
		if h := &c.graphs[i]; h.view != h.canvas.View() {
			return true
		}
	}
	return false
}

// checkGraph ends a gesture whose canvas has had SetView called on it since.
func (c *content) checkGraph() {
	if g := c.graph; g != nil && g.sets != g.canvas.sets {
		c.cancelGesture()
	}
}

// startGraph gives the pointer to a press on a canvas.
func (c *content) startGraph(h *graphHit, in platform.Input) *graphGesture {
	c.releaseCapture = false // this press owns any native capture now
	c.capture = h.path
	c.graph = &graphGesture{path: h.path, canvas: h.canvas, sets: h.canvas.sets, button: in.Button,
		press: [2]float64{in.X, in.Y}, pan: h.view.Pan}
	return c.graph
}

// askGraph leaves a request for the view, which goes next.
func (c *content) askGraph(r graphRequest) {
	r.path, r.canvas = c.graph.path, c.graph.canvas
	c.request, c.invoked = &r, true
}

// pressGraph starts a left press: on a node, a link or empty canvas. Control focus
// goes to the action region around the canvas, or to nothing.
func (c *content) pressGraph(h *graphHit, in platform.Input) bool {
	if c.awaitingGraph(h) {
		return false
	}
	c.presses[0], c.presses[1] = c.presses[1], rowPress{}
	c.cancelGesture()
	c.focus, c.regionFocus = "", ""
	if h.region >= 0 {
		c.regionFocus = c.regions[h.region].path
	}
	g := c.startGraph(h, in)
	node, pin, link := h.target(in.X*c.hitScale, in.Y*c.hitScale, graphNear*c.hitScale)
	switch {
	case pin:
		c.askGraph(graphRequest{raise: node.id})
	case node != nil:
		g.node, g.from, g.to = node.id, node.pos, node.pos
		c.askGraph(graphRequest{raise: node.id, selects: true, node: node.id})
	case link != nil:
		c.askGraph(graphRequest{selects: true, link: link.id})
	default:
		g.empty = true
	}
	return true
}

// pressPan starts a middle press, which pans from anywhere on a canvas. One during
// another control's drag does nothing.
func (c *content) pressPan(in platform.Input) bool {
	h := c.graphAt(in.X, in.Y)
	if h == nil || c.capture != "" {
		return true
	}
	if c.awaitingGraph(h) {
		return false
	}
	c.startGraph(h, in)
	return true
}

// dragGraph follows the pointer by its whole travel since the press, so nothing
// accumulates and the start is exactly the start.
func (c *content) dragGraph(in platform.Input) {
	g := c.graph
	dx, dy := in.X-g.press[0], in.Y-g.press[1]
	zoom := g.canvas.View().Zoom
	if g.button == platform.ButtonMiddle {
		g.canvas.view = CanvasView{Pan: Point{g.pan.X + dx/zoom, g.pan.Y + dy/zoom}, Zoom: zoom}
		return
	}
	g.moved = g.moved || math.Hypot(dx, dy) > graphDrag
	if g.moved {
		g.to = Point{g.from.X + dx/zoom, g.from.Y + dy/zoom}
	}
}

// releaseGraph honors movement only the release reported, then ends the gesture.
func (c *content) releaseGraph(in platform.Input) {
	c.dragGraph(in)
	g := c.graph
	switch {
	case g.empty && !g.moved:
		c.askGraph(graphRequest{selects: true})
	case g.node != nil && g.to != g.from:
		c.askGraph(graphRequest{move: &NodeMove{ID: g.node, From: g.from, To: g.to}})
	}
	c.capture, c.graph = "", nil
}

// zoomGraph steps a canvas through the zoom levels, one a notch and up to zoom in,
// keeping the canvas point under the pointer where it is. Parts of a notch add up
// until the wheel turns back.
func (c *content) zoomGraph(h *graphHit, in platform.Input) bool {
	if c.awaitingGraph(h) {
		return false
	}
	const rounding = 1e-6 // ten tenths of a notch make one
	cv := h.canvas
	if cv.wheel*in.Scroll < 0 {
		cv.wheel = 0
	}
	cv.wheel += in.Scroll
	steps := math.Trunc(cv.wheel + math.Copysign(rounding, cv.wheel))
	if steps == 0 {
		return true
	}
	cv.wheel -= steps
	last := float64(len(zoomLevels) - 1)
	to := zoomLevels[int(min(max(float64(zoomLevel(h.view.Zoom))+steps, 0), last))]
	if to == h.view.Zoom {
		return true
	}
	x, y := in.X-float64(h.inner.Min.X)/c.hitScale, in.Y-float64(h.inner.Min.Y)/c.hitScale
	from := h.view
	cv.view = CanvasView{Zoom: to, Pan: Point{x/to - (x/from.Zoom - from.Pan.X), y/to - (y/from.Zoom - from.Pan.Y)}}
	return true
}
