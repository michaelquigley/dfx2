package ui

import (
	"image"
	"math"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// control is one fader's, checkbox's or button's retained interaction state.
// value is what the last evaluation returned, and is the base of the next edit,
// so an edit never builds on a snapshot the user no longer sees. A checkbox
// holds 1 when checked; a button holds no value.
type control struct {
	role          role
	value         float64
	pending       float64
	edited        bool // pending awaits the view, which can report one edit an evaluation
	seen          bool
	releaseInside bool // a checkbox or button release already validated before deferral
}

// faderGrab anchors a fader drag: where the pointer pressed the thumb, in
// logical units, and the value then. Motion moves the value by the pointer's
// travel since the press, so an off-center grab never jumps and a release
// without motion changes nothing.
type faderGrab struct{ y, value float64 }

// deferredWheel is a wheel event the queue still owns because its fader
// already had an edit pending. Like a deferred press, it keeps the fader it hit
// and its movement, so a newer layout cannot redirect it; a nil control marks
// removal.
type deferredWheel struct {
	path  string
	ctl   *control
	delta float64 // normalized movement, step and modifiers applied
}

// resolve returns what the view should use. An edit wins. Otherwise a gesture
// that owns the value keeps it, and the supplied value is displayed.
func (ctl *control) resolve(supplied float64, owned bool) (float64, bool) {
	out, changed := supplied, false
	switch {
	case ctl.edited:
		out, changed, ctl.edited = ctl.pending, true, false
	case owned:
		out = ctl.value
	}
	ctl.value, ctl.seen = out, true
	return out, changed
}

func (ctl *control) current() float64 {
	if ctl.edited {
		return ctl.pending
	}
	return ctl.value
}

// set records an edit. It reports false, changing nothing, if an earlier edit
// still awaits the view: the event waits for the next frame.
func (ctl *control) set(value float64) bool {
	if value == ctl.current() {
		return true
	}
	if ctl.edited {
		return false
	}
	ctl.pending, ctl.edited = value, true
	return true
}

// control returns the state under path, starting fresh if the key is new or
// now names a different kind of control.
func (c *content) control(path string, r role, supplied float64) *control {
	ctl := c.controls[path]
	if ctl == nil || ctl.role != r {
		if ctl != nil {
			c.forget(path)
		}
		ctl = &control{role: r, value: supplied}
		c.controls[path] = ctl
	}
	return ctl
}

// forget ends everything that refers to a control that no longer exists.
func (c *content) forget(path string) {
	if w := c.deferredWheel; w != nil && w.path == path {
		w.ctl = nil
	}
	if c.capture == path {
		c.capture = ""
		c.releaseCapture = true
	}
	if c.focus == path {
		c.focus = ""
	}
	if c.spaceHeld == path {
		c.spaceHeld = ""
	}
}

// cancelGesture clears pressed state without manufacturing an edit. Edits
// already returned remain the application's. Control focus survives.
func (c *content) cancelGesture() {
	if ctl := c.controls[c.capture]; ctl != nil {
		ctl.releaseInside = false
	}
	if c.capture != "" {
		c.capture = ""
		c.releaseCapture = true
	}
	c.resize = nil
	c.spaceHeld = ""
}

// advance applies queued input to the last completed layout and returns how
// many events it consumed. It stops before an event that would make a second
// edit to one control, because the view can report only one per evaluation; that
// event and the rest wait for a later frame. The first event can never stop:
// no edit is pending yet, so queued input always makes progress. Overflow
// discarded events, so whatever gesture they belonged to can no longer finish.
func (c *content) advance(events []platform.Input, lost bool) int {
	if lost {
		c.cancelGesture()
		c.deferredWheel = nil // its event went with the rest
	}
	for i, in := range events {
		if !c.apply(in) {
			return i
		}
		if c.invoked {
			return i + 1 // the view evaluates a handler's result before later input
		}
	}
	return len(events)
}

func (c *content) apply(in platform.Input) bool {
	switch in.Kind {
	case platform.PointerDown:
		if in.Button == platform.ButtonLeft {
			return c.press(in)
		}
	case platform.PointerMove:
		if h := c.captured(); h != nil && h.role == roleFader {
			return c.drag(h, in)
		}
		if c.resize != nil {
			c.dragGutter(in)
		}
	case platform.PointerUp:
		if in.Button == platform.ButtonLeft {
			return c.release(in)
		}
	case platform.KeyDown:
		return c.keyDown(in)
	case platform.KeyUp:
		return c.keyUp(in)
	case platform.FocusGained:
		c.active = true
	case platform.FocusLost:
		// Key releases now go elsewhere, so the Space hold is tracked only
		// during continuous window focus.
		c.active, c.spaceDown = false, false
		c.cancelGesture()
	case platform.CaptureLost:
		c.cancelGesture()
	case platform.Wheel:
		return c.wheel(in)
	}
	return true
}

// wheelStep is one wheel notch's movement, in the fader's normalized position.
const wheelStep = 0.01

// wheel edits the fader under the pointer, by its visible rectangle, from the
// value last shown. Up raises it. Control multiplies the step by ten and Alt
// divides it by ten; together they cancel. Focus does not move, and a pointer
// gesture in progress, a drag above all, owns its controls: the wheel waits out
// nothing and is simply ignored.
//
// A deferred notch is the first event its retry sees, so a pending
// deferredWheel always belongs to the event being applied.
func (c *content) wheel(in platform.Input) bool {
	if w := c.deferredWheel; w != nil {
		if w.ctl == nil || c.controls[w.path] != w.ctl {
			c.deferredWheel = nil
			return true // its fader left the view: consumed, with no new hit test
		}
		if !nudge(w.ctl, w.delta) {
			return false
		}
		c.deferredWheel = nil
		return true
	}
	if c.capture != "" || in.Scroll == 0 || math.IsNaN(in.Scroll) || math.IsInf(in.Scroll, 0) {
		return true
	}
	h := c.hitAt(in.X, in.Y)
	if h == nil || h.role != roleFader {
		return true
	}
	step := wheelStep
	switch in.Modifiers & (platform.ModControl | platform.ModAlt) {
	case platform.ModControl:
		step *= 10
	case platform.ModAlt:
		step /= 10
	}
	ctl, delta := c.controls[h.path], in.Scroll*step
	if !nudge(ctl, delta) {
		c.deferredWheel = &deferredWheel{path: h.path, ctl: ctl, delta: delta}
		return false
	}
	return true
}

// nudge moves a fader by delta from its latest value, on the decimal grid and
// clamped to [0, 1]. It reports false, changing nothing, while an earlier edit
// awaits the view.
func nudge(ctl *control, delta float64) bool {
	return ctl.set(math.Round(min(max(ctl.current()+delta, 0), 1)*1e6) / 1e6)
}

// press starts a gesture on the control under the pointer. A press never
// edits, so it is never deferred. Only a fader's visible thumb starts its drag;
// the rest of a fader is like empty space.
// A press on a dash gutter resizes its panel and leaves focus alone.
// Any other press that no control takes focuses the background of the innermost
// action region under it, clearing control focus; outside regions it changes
// nothing.
func (c *content) press(in platform.Input) bool {
	h := c.hitAt(in.X, in.Y)
	if h != nil && h.role == roleFader && !c.onThumb(h, in.X, in.Y) {
		h = nil
	}
	c.cancelGesture()
	c.releaseCapture = false // this press owns any native capture now
	if h == nil {
		if g := c.gutterAt(in.X, in.Y); g != nil {
			c.grabGutter(g, in)
			return true
		}
		if r := c.regionAt(in.X, in.Y); r >= 0 {
			c.focus, c.regionFocus = "", c.regions[r].path
		}
		return true
	}
	if h.role == roleFader {
		// The drag builds on the latest value, including an edit not yet shown.
		c.grab = faderGrab{y: in.Y, value: c.controls[h.path].current()}
	}
	c.focus, c.capture, c.regionFocus = h.path, h.path, ""
	return true
}

// onThumb reports whether a logical point lies on the fader's thumb where the
// last completed layout drew it, within its clip.
func (c *content) onThumb(h *hit, x, y float64) bool {
	g := newFaderGeometry(h.rect, c.hitScale)
	return c.pointIn(x, y, g.thumb(c.controls[h.path].value).Intersect(h.visible))
}

func (c *content) drag(h *hit, in platform.Input) bool {
	ctl := c.controls[h.path]
	return ctl.set(c.dragValue(h, ctl, in.Y))
}

func (c *content) release(in platform.Input) bool {
	if c.resize != nil {
		c.releaseGutter(in)
		return true
	}
	h := c.captured()
	if h == nil {
		c.capture = "" // the target is gone; a press found nothing to end
		return true
	}
	ctl := c.controls[h.path]
	switch h.role {
	case roleFader:
		if !ctl.set(c.dragValue(h, ctl, in.Y)) {
			return false
		}
	case roleCheckbox:
		// Retrying this release must not hit-test against a layout that the
		// preceding evaluation may have moved. The capture keeps its identity.
		if (ctl.releaseInside || c.pointIn(in.X, in.Y, h.visible)) && !ctl.set(1-ctl.current()) {
			ctl.releaseInside = true
			return false
		}
		ctl.releaseInside = false
	case roleButton:
		// Likewise, a deferred release keeps the target it was resolved against.
		if (ctl.releaseInside || c.pointIn(in.X, in.Y, h.visible)) && !c.activate(h.path) {
			ctl.releaseInside = true
			return false
		}
		ctl.releaseInside = false
	}
	c.capture = ""
	return true
}

// activate admits one button activation for the view to report. A window
// delivers at most one per evaluation, across all of its buttons, so the view
// observes activations in input order whatever order it records the buttons in.
func (c *content) activate(path string) bool {
	if c.activated != "" {
		return false
	}
	c.activated = path
	return true
}

// keyDown gives a key to traversal or the focused control first. A key they
// do not use, including any modified form they do not use, goes to shortcut
// matching; a key with no Key, such as a Win32 Alt system key, goes there only.
func (c *content) keyDown(in platform.Input) bool {
	switch in.Key {
	case 0:
		return c.shortcut(in)
	case platform.KeyTab:
		c.cancelGesture()
		c.traverse(in.Modifiers&platform.ModShift != 0)
		return true
	case platform.KeySpace:
		// Only a fresh press arms a control. Repeats from a hold, including one
		// begun before traversal or with nothing focused, never do.
		repeat := c.spaceDown
		c.spaceDown = true
		ctl := c.keyboardControl(c.focus)
		if ctl == nil || ctl.role == roleFader {
			return c.shortcut(in)
		}
		if !repeat && c.capture == "" {
			c.spaceHeld = c.focus
		}
		return true
	}
	ctl := c.keyboardControl(c.focus)
	if ctl == nil || ctl.role != roleFader {
		return c.shortcut(in)
	}
	value := ctl.current()
	switch in.Key {
	case platform.KeyArrowUp, platform.KeyArrowRight:
		value += 0.01
	case platform.KeyArrowDown, platform.KeyArrowLeft:
		value -= 0.01
	case platform.KeyPageUp:
		value += 0.1
	case platform.KeyPageDown:
		value -= 0.1
	case platform.KeyHome:
		value = 0
	case platform.KeyEnd:
		value = 1
	default:
		return c.shortcut(in)
	}
	if c.capture != "" {
		return true // keyboard steps are ignored during a drag
	}
	// Stepping stays on the decimal grid rather than accumulating binary error.
	return ctl.set(math.Round(min(max(value, 0), 1)*1e6) / 1e6)
}

func (c *content) keyUp(in platform.Input) bool {
	if in.Key != platform.KeySpace {
		return true
	}
	c.spaceDown = false
	if c.spaceHeld == "" {
		return true
	}
	if ctl := c.keyboardControl(c.spaceHeld); ctl != nil {
		switch ctl.role {
		case roleCheckbox:
			if !ctl.set(1 - ctl.current()) {
				return false
			}
		case roleButton:
			if !c.activate(c.spaceHeld) {
				return false
			}
		}
	}
	c.spaceHeld = ""
	return true
}

// interactive reports whether a role takes pointer and keyboard input.
func (r role) interactive() bool { return r == roleFader || r == roleCheckbox || r == roleButton }

// Eligibility comes from the completed layout, shared by all control roles.
func (h *hit) inputEligible() bool { return h.role.interactive() && !h.visible.Empty() }

func (c *content) keyboardControl(path string) *control {
	for i := range c.hits {
		if h := &c.hits[i]; h.path == path && h.inputEligible() {
			return c.controls[path]
		}
	}
	return nil
}

// traverse moves focus through the controls in recorded order, wrapping. With
// no eligible focused control, Tab starts at the first and Shift+Tab at the
// last, or within the action region whose background has focus.
func (c *content) traverse(backward bool) {
	if c.enterRegion(backward) {
		return
	}
	var order []string
	at := -1
	for i := range c.hits {
		if h := &c.hits[i]; h.inputEligible() {
			if h.path == c.focus {
				at = len(order)
			}
			order = append(order, h.path)
		}
	}
	if len(order) == 0 {
		return
	}
	switch {
	case at < 0 && backward:
		at = len(order) - 1
	case at < 0:
		at = 0
	case backward:
		at = (at + len(order) - 1) % len(order)
	default:
		at = (at + 1) % len(order)
	}
	c.focus, c.regionFocus = order[at], ""
}

// captured finds the gesture's target by identity in the last completed layout,
// wherever the view has moved it since the press.
func (c *content) captured() *hit {
	if c.capture == "" {
		return nil
	}
	for i := range c.hits {
		if c.hits[i].path == c.capture {
			return &c.hits[i]
		}
	}
	return nil
}

func (c *content) hitAt(x, y float64) *hit {
	for i := range c.hits {
		if h := &c.hits[i]; h.inputEligible() && c.pointIn(x, y, h.visible) {
			return h
		}
	}
	return nil
}

// pointIn compares a logical input coordinate with physical layout, at the
// scale that layout was solved for.
func (c *content) pointIn(x, y float64, r image.Rectangle) bool {
	return image.Pt(int(math.Floor(x*c.hitScale)), int(math.Floor(y*c.hitScale))).In(r)
}

// dragValue moves the grabbed value by the pointer's travel since the press,
// up raising it, clamped to [0, 1]. At the press position it is exactly the
// grabbed value. A fader too short to travel keeps its value.
func (c *content) dragValue(h *hit, ctl *control, y float64) float64 {
	g := newFaderGeometry(h.rect, c.hitScale)
	if g.travel <= 0 {
		return ctl.current()
	}
	return min(max(c.grab.value-(y-c.grab.y)*c.hitScale/float64(g.travel), 0), 1)
}

// faderGeometry is a fader's thumb travel in physical pixels, shared by input
// and drawing so the thumb is pressed where it is drawn: the thumb's sides,
// its top at value 1, how far it travels and its height.
type faderGeometry struct{ left, right, top, travel, handle int }

func newFaderGeometry(r image.Rectangle, scale float64) faderGeometry {
	inset, handle := int(math.Round(faderInset*scale)), int(math.Round(faderHandle*scale))
	return faderGeometry{left: r.Min.X + inset, right: r.Max.X - inset, top: r.Min.Y + inset,
		travel: max(r.Dy()-2*inset-handle, 0), handle: handle}
}

// thumb is the thumb's rectangle at value.
func (g faderGeometry) thumb(value float64) image.Rectangle {
	top := g.handleTop(value)
	return image.Rect(g.left, top, g.right, top+g.handle)
}

// handleTop places the handle for value, high at the top, on whole pixels.
func (g faderGeometry) handleTop(value float64) int {
	return g.top + int(math.Round((1-value)*float64(g.travel)))
}
