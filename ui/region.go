package ui

import (
	"image"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// ActionRegion records a keyed column, laid out by layout, whose body's
// shortcuts route through actions first. Its key also scopes the body's
// identities, as Scope does. The application registers actions once, during
// setup; the region only attaches the registry for as long as the view records
// it, and a nil registry attaches none.
//
// Keyboard focus inside the region routes a shortcut through it: focus on one
// of its controls, or on the region itself after a left press on its
// background (anywhere no control takes the press, including a fader's track
// away from its thumb). That press clears control focus and edits nothing. Tab
// from a focused background enters the region's first control, Shift+Tab its
// last; regions are not Tab stops themselves. A shortcut tries the innermost
// focused region, then each enclosing region, then the window's actions (see
// Window.SetActions). The first enabled action bound to the chord runs, once.
// A region the view leaves out, or one clipped out of sight, receives nothing.
//
// The region draws a faint panel, and outlines itself while it holds the
// window's keyboard focus, or while it is where shortcuts start by default (see
// Dash and Workspace).
func (f *Frame) ActionRegion(key string, layout Layout, actions *ActionRegistry, body func(*Frame)) {
	f.check("ActionRegion")
	if body == nil {
		panic("dfx2 ui: ActionRegion requires a body")
	}
	f.region("ActionRegion", key, layout, regionMark{actions: actions}, body)
}

// region records a keyed column as an action region, scoping body under it.
func (f *Frame) region(what, key string, layout Layout, mark regionMark, body func(*Frame)) *node {
	mark.path = f.claim(what, key)
	f.regions[mark.path] = true
	parent := f.scope
	f.scope = mark.path
	defer func() { f.scope = parent }()
	return f.container(what, &node{main: axisY, layout: layout, region: &mark}, body)
}

// regionMark is a recorded region's identity and registry, kept on its node.
type regionMark struct {
	path    string
	actions *ActionRegistry
	// standby is the default dash center, or the first workspace in it, which take
	// shortcuts while no region is focused. standalone is the first workspace
	// outside any dash, which does so only if the view records no dash.
	standby, standalone bool
	workspace           *Workspace // set for a Workspace, with the ID of the view it drew
	view                string
}

// regionHit is an action region in the last completed layout. parent is the
// index of the enclosing region, or -1.
type regionHit struct {
	path          string
	actions       *ActionRegistry
	rect, visible image.Rectangle
	parent        int
	standby       bool
	workspace     *Workspace
	view          string
}

// regionAt returns the innermost visible region under a logical point, or -1.
// Regions are recorded parent first, so the last match is the innermost.
func (c *content) regionAt(x, y float64) int {
	at := -1
	for i := range c.regions {
		if c.pointIn(x, y, c.regions[i].visible) {
			at = i
		}
	}
	return at
}

// focusedRegion is the innermost region keyboard focus routes through, or -1:
// the innermost visible region around the focused control while that control can
// take keys, or a region whose background was pressed while it is still visible.
// Nothing else keeps a region active, so a region whose child left the view does
// not.
func (c *content) focusedRegion() int { return c.focusedRegionOf(c.hits, c.regions) }

// focusedRegionOf is focusedRegion against a given layout, such as a frame's
// before it becomes the window's input target.
func (c *content) focusedRegionOf(hits []hit, regions []regionHit) int {
	for i := range hits {
		if h := &hits[i]; h.path == c.focus && h.reaches() {
			at := h.region
			for at >= 0 && regions[at].visible.Empty() {
				at = regions[at].parent // a scroll area took it out of view
			}
			return at
		}
	}
	if c.regionFocus == "" {
		return -1
	}
	for i := range regions {
		if regions[i].path == c.regionFocus && !regions[i].visible.Empty() {
			return i
		}
	}
	return -1
}

// route lists the regions a shortcut tries in a given layout, in order. It starts
// at the focused region, or else at the innermost standby that can be seen. The
// standby is not focus, so traversal never consults it, and nothing replaces one
// that is out of sight. A workspace that has switched since drops out with
// everything inside it, and its surroundings remain.
func (c *content) route(hits []hit, regions []regionHit) []int {
	at := c.focusedRegionOf(hits, regions)
	for i := len(regions) - 1; i >= 0 && at < 0; i-- {
		if regions[i].standby && !regions[i].visible.Empty() {
			at = i
		}
	}
	var route []int
	for ; at >= 0; at = regions[at].parent {
		if regions[at].departed() {
			route = route[:0]
		} else {
			route = append(route, at)
		}
	}
	return route
}

// enterRegion moves focus from a focused region background to its first or
// last eligible control, reporting false if it has none.
func (c *content) enterRegion(backward bool) bool {
	if ctl, _ := c.keyboardControl(c.focus); ctl != nil {
		return false
	}
	at := c.focusedRegion()
	if at < 0 {
		return false
	}
	var inside []*hit
	for i := range c.hits {
		if h := &c.hits[i]; h.reaches() && c.within(h.region, at) {
			inside = append(inside, h)
		}
	}
	if len(inside) == 0 {
		return false
	}
	if backward {
		c.tabTo(inside[len(inside)-1])
	} else {
		c.tabTo(inside[0])
	}
	return true
}

// within reports whether region r is ancestor itself or nested inside it.
func (c *content) within(r, ancestor int) bool {
	for ; r >= 0; r = c.regions[r].parent {
		if r == ancestor {
			return true
		}
	}
	return false
}

// actionKeys reports whether any registry is attached: the window's, or a
// region's in the last completed layout. The backend delivers shortcut keys
// only then. A workspace counts every view's: a shortcut pressed right after a
// switch arrives before the new view's first layout, and the backend would
// otherwise have dropped it.
func (c *content) actionKeys() bool {
	if c.fallback != nil {
		return true
	}
	for i := range c.regions {
		if r := &c.regions[i]; r.actions != nil || r.workspace != nil && r.workspace.hasActions() {
			return true
		}
	}
	return false
}

// awaitingView reports an edit or activation the view has not yet observed.
func (c *content) awaitingView() bool {
	if c.activated != "" {
		return true
	}
	for _, ctl := range c.controls {
		if ctl.edited {
			return true
		}
	}
	return false
}

// shortcut offers a key no widget handled to the actions. It reports false,
// leaving the key queued, while an earlier edit or activation awaits the view:
// whether anything binds the key, its route and its enablement are decided
// only once the application has seen it, since the view may attach other
// registries in response.
// It runs at most one handler, then marks the frame so the view evaluates the
// result before later input. A matched action that does not repeat consumes
// the key's repeats without running, and they do not fall through.
func (c *content) shortcut(in platform.Input) bool {
	if in.Chord.Key == 0 || !c.active {
		return true
	}
	if c.awaitingView() {
		return false
	}
	var registries []*ActionRegistry
	for _, r := range c.route(c.hits, c.regions) {
		registries = append(registries, c.regions[r].actions)
	}
	for _, actions := range append(registries, c.fallback) {
		a := actions.lookup(in.Chord)
		if a == nil || !a.enabled() {
			continue
		}
		if in.Repeat && !a.Repeat {
			return true
		}
		c.invoked = true
		a.Handler()
		return true
	}
	return true
}

// regionCommands outlines the region shortcuts start at, inside
// its visible area, after everything else in the scene.
func (s *solver) regionCommands(sc *scene) []command {
	route := s.c.route(sc.hits, sc.regions)
	if len(route) == 0 {
		return nil
	}
	r := sc.regions[route[0]]
	color := idleFocus
	if s.c.active {
		color = accent
	}
	cmds := []command{{op: opClip, rect: r.visible}}
	cmds = append(cmds, stroke(r.rect, max(s.px(regionRing), 1), color)...)
	return append(cmds, command{op: opUnclip})
}
