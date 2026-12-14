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
// window's keyboard focus.
func (f *Frame) ActionRegion(key string, layout Layout, actions *ActionRegistry, body func(*Frame)) {
	f.check("ActionRegion")
	if body == nil {
		panic("dfx2 ui: ActionRegion requires a body")
	}
	path := f.claim("ActionRegion", key)
	f.regions[path] = true
	parent := f.scope
	f.scope = path
	defer func() { f.scope = parent }()
	f.container("ActionRegion", axisY, layout, &regionMark{path: path, actions: actions}, body)
}

// regionMark is a recorded region's identity and registry, kept on its node.
type regionMark struct {
	path    string
	actions *ActionRegistry
}

// regionHit is an action region in the last completed layout. parent is the
// index of the enclosing region, or -1.
type regionHit struct {
	path          string
	actions       *ActionRegistry
	rect, visible image.Rectangle
	parent        int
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
// the region of the focused control while that control can take keys, or a
// region whose background was pressed while it is still visible. Nothing else
// keeps a region active, so a region whose child left the view does not.
func (c *content) focusedRegion() int { return c.focusedRegionOf(c.hits, c.regions) }

// focusedRegionOf is focusedRegion against a given layout, such as a frame's
// before it becomes the window's input target.
func (c *content) focusedRegionOf(hits []hit, regions []regionHit) int {
	for i := range hits {
		if h := &hits[i]; h.path == c.focus && h.inputEligible() {
			return h.region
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

// enterRegion moves focus from a focused region background to its first or
// last eligible control, reporting false if it has none.
func (c *content) enterRegion(backward bool) bool {
	if c.keyboardControl(c.focus) != nil {
		return false
	}
	at := c.focusedRegion()
	if at < 0 {
		return false
	}
	var inside []string
	for i := range c.hits {
		if h := &c.hits[i]; h.inputEligible() && c.within(h.region, at) {
			inside = append(inside, h.path)
		}
	}
	if len(inside) == 0 {
		return false
	}
	c.focus, c.regionFocus = inside[0], ""
	if backward {
		c.focus = inside[len(inside)-1]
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
// only then.
func (c *content) actionKeys() bool {
	if c.fallback != nil {
		return true
	}
	for i := range c.regions {
		if c.regions[i].actions != nil {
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
	var route []*ActionRegistry
	for r := c.focusedRegion(); r >= 0; r = c.regions[r].parent {
		route = append(route, c.regions[r].actions)
	}
	for _, actions := range append(route, c.fallback) {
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

// regionCommands outlines the region keyboard focus routes through, inside
// its visible area, after everything else in the scene.
func (s *solver) regionCommands(sc *scene) []command {
	at := s.c.focusedRegionOf(sc.hits, sc.regions)
	if at < 0 {
		return nil
	}
	r := sc.regions[at]
	color := idleFocus
	if s.c.active {
		color = accent
	}
	cmds := []command{{op: opClip, rect: r.visible}}
	cmds = append(cmds, stroke(r.rect, max(s.px(regionRing), 1), color)...)
	return append(cmds, command{op: opUnclip})
}
