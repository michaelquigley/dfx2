package ui

import (
	"image"
	"math"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// control is one fader's, slider's, checkbox's, button's, tree's, combo's or
// text field's retained state.
// value is what the last evaluation returned, and is the base of the next edit,
// so an edit never builds on a snapshot the user no longer sees. A checkbox
// holds 1 when checked; a button, a tree or a combo holds no value.
type control struct {
	role          role
	value         float64
	pending       float64
	lo, hi        float64 // a fader's or slider's range, from the latest evaluation
	edited        bool    // pending awaits the view, which can report one edit an evaluation
	seen          bool
	releaseInside bool                  // a checkbox or button release already validated before deferral
	widths        map[string]labelWidth // a tree's shown labels, by node ID
	edit          *editor               // a text field's
}

// unseen reports an edit the view has yet to observe.
func (ctl *control) unseen() bool {
	return ctl.edited || ctl.edit != nil && (ctl.edit.submit || ctl.edit.text != ctl.edit.returned)
}

// faderGrab anchors a fader or slider drag: where the pointer pressed along
// the travel, in logical units, and the value then. Motion moves the value by
// the pointer's travel since the press, so an off-center grab never jumps and a
// release without motion changes nothing. A slider's track press anchors at the
// thumb center it chose.
type faderGrab struct{ at, value float64 }

// slidePress is a slider's track press the queue still owns because the slider
// already had an edit pending. It keeps the slider and the value it chose, so a
// newer layout cannot redirect it; a nil control marks removal.
type slidePress struct {
	path string
	ctl  *control
	grab faderGrab
	edit bool // the press itself moves the value to grab.value
}

// deferredWheel is a wheel event the queue still owns because its fader or
// slider already had an edit pending. Like a deferred press, it keeps the fader it hit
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
		ctl = &control{role: r, value: supplied, hi: 1}
		c.controls[path] = ctl
	}
	return ctl
}

// forget ends everything that refers to a control that no longer exists.
func (c *content) forget(path string) {
	if w := c.deferredWheel; w != nil && w.path == path {
		w.ctl = nil
	}
	if p := c.deferredSlide; p != nil && p.path == path {
		p.ctl = nil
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
	if c.drop != nil && c.drop.path == path {
		c.drop = nil
	}
	if c.paste != nil && c.paste.path == path {
		c.cancelPaste()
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
	c.resize, c.bar, c.graph, c.held = nil, nil, nil, nil
	c.spaceHeld = ""
}

// advance applies queued input to the last completed layout and returns how
// many events it consumed. It stops before an event that would make a second
// edit to one control, because the view can report only one per evaluation; that
// event and the rest wait for a later frame. No edit is pending at the first
// event, so queued input makes progress; only a node canvas that has yet to show
// its current view can stop that one, and this frame shows it (see awaitingGraph).
// Overflow discarded events, so whatever gesture they belonged to can no longer finish.
func (c *content) advance(events []platform.Input, lost bool) int {
	if lost {
		c.cancelGesture()
		c.deferredWheel, c.deferredPress, c.deferredSlide = nil, nil, nil // their events went with the rest
		c.presses = [2]rowPress{}                                         // and maybe presses between these two
		c.target++                                                        // and maybe one that ended a composition
		c.cancelPaste()
		c.spaceText = false
		if c.menu != nil {
			c.menu.armed = false
		}
	}
	c.checkGraph() // SetView may have been called between frames
	lists := 0     // the open menu lists on screen
	if c.menu != nil {
		lists = len(c.menu.open)
	}
	for i, in := range events {
		if !c.apply(in, lists) {
			return i
		}
		if c.invoked {
			return i + 1 // the view sees a handler's result, a tree's change, a combo's list or choice, or a node canvas's zoom or request before later input
		}
	}
	return len(events)
}

func (c *content) apply(in platform.Input, lists int) bool {
	switch in.Kind {
	case platform.PointerDown, platform.PointerUp, platform.PointerMove, platform.DoubleClick, platform.Wheel:
		c.pointer = [2]float64{in.X, in.Y}
	}
	if in.Kind == platform.PointerDown && in.Button == platform.ButtonLeft || in.Kind == platform.KeyDown && in.Key == platform.KeyTab {
		c.target++ // the backend has ended composition too; see platform.TextInput
	}
	if c.drop != nil {
		if h := c.hitOf(c.drop.path); h == nil || !c.departing(h) {
			return c.dropInput(in)
		}
		c.closeDrop() // with the view it belongs to; this event goes on as usual
	}
	if c.menu != nil {
		if c.checkMenu() {
			if len(c.menu.open) < lists && (in.Kind == platform.PointerMove || in.Kind == platform.PointerDown) {
				return true // a list still on screen may cover what is there now
			}
			return c.menuInput(in)
		}
		switch in.Kind { // meant for the rows that have gone, not for what they covered
		case platform.KeyDown:
			c.spendMenuKey(in.Key)
			return true
		case platform.PointerDown, platform.DoubleClick, platform.Wheel, platform.TextCommitted:
			return true
		}
	}
	if g := c.graph; g != nil {
		switch in.Kind {
		case platform.PointerDown, platform.PointerUp, platform.DoubleClick:
			if in.Button != g.button {
				return true // the first button pressed owns the pointer until its release
			}
			if in.Kind == platform.PointerUp {
				c.releaseGraph(in)
				return true
			}
		case platform.PointerMove:
			c.dragGraph(in)
			return true
		}
	}
	switch in.Kind {
	case platform.PointerDown:
		// What is pressed must not move before its release, and the wheel
		// starts afresh.
		c.reveal, c.hold = "", nil
		switch in.Button {
		case platform.ButtonLeft:
			return c.press(in)
		case platform.ButtonMiddle:
			return c.pressPan(in)
		}
	case platform.DoubleClick:
		return c.doubleClick()
	case platform.PointerMove:
		if h := c.captured(); h != nil && h.role.slides() {
			return c.drag(h, in)
		} else if h != nil && h.role.edits() && c.bar == nil {
			c.dragField(h.path, in)
		}
		if c.resize != nil {
			c.dragGutter(in)
		}
		if c.bar != nil {
			c.dragBar(in)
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
		c.lostFocus()
	case platform.CaptureLost:
		c.cancelGesture()
	case platform.Wheel:
		return c.wheel(in)
	case platform.TextCommitted:
		return c.typedText(in)
	case platform.ClipboardText:
		c.clipboardText(in)
	}
	return true
}

// lostFocus ends what depends on native focus. Key releases now go elsewhere, so
// the Space hold is tracked only during continuous window focus.
func (c *content) lostFocus() {
	c.active, c.spaceDown, c.spaceText, c.hold = false, false, false, nil
	c.cancelPaste()
	c.cancelGesture()
}

// wheelMovement is the axis a wheel event moves along and how many notches toward
// the content's end, which is down or right. It reports false for none.
func wheelMovement(in platform.Input) (axis, float64, bool) {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case !finite(in.Scroll) || !finite(in.ScrollX) || in.Scroll == 0 && in.ScrollX == 0:
		return axisY, 0, false
	case math.Abs(in.ScrollX) > math.Abs(in.Scroll):
		return axisX, in.ScrollX, true
	case in.Modifiers&platform.ModShift != 0:
		return axisX, -in.Scroll, true
	}
	return axisY, -in.Scroll, true
}

// wheelStep is one wheel notch's movement, as a fraction of a fader's or
// slider's range.
const wheelStep = 0.01

// wheel gives a wheel event one consumer, on the axis it moves furthest along;
// Shift turns vertical movement sideways, down to the right. Vertical movement
// over what shows of a fader or slider edits it from the value last shown. Up
// raises it. Control multiplies the step by ten and Alt divides it by ten; together
// they cancel. Elsewhere over a node canvas, vertical movement with Control zooms
// it. Anything else scrolls an area, which ignores Control and Alt. Once an area has
// moved or a canvas has begun to zoom it holds the wheel, and no fader gets it, until
// the pointer has moved away. Focus does not move, and a pointer gesture in
// progress, a drag above all, owns its controls: the wheel waits out nothing and
// is simply ignored.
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
	towards, notches, ok := wheelMovement(in)
	if c.capture != "" || !ok {
		return true
	}
	if c.hold != nil && math.Hypot(in.X-c.hold.x, in.Y-c.hold.y) > wheelHoldReach {
		c.hold = nil
	}
	zooms := towards == axisY && in.Modifiers&platform.ModControl != 0
	if c.hold != nil && c.hold.canvas != nil && zooms {
		if g := c.graphOf(c.hold.path, c.hold.canvas); g != nil {
			return c.zoomGraph(g, in)
		}
	}
	g := c.graphAt(in.X, in.Y)
	if g != nil && c.hold == nil && towards == axisY && c.awaitingGraph(g) {
		return false // what lies here depends on it
	}
	h := c.hitAt(in.X, in.Y)
	if g != nil && c.hold == nil && zooms && (h == nil || !h.role.slides()) {
		return c.zoomGraph(g, in)
	}
	if towards == axisX || c.hold != nil || h == nil || !h.role.slides() {
		if in.Modifiers&(platform.ModControl|platform.ModAlt) == 0 {
			c.scrollWheel(in, towards, notches)
		}
		return true
	}
	step := wheelStep
	switch in.Modifiers & (platform.ModControl | platform.ModAlt) {
	case platform.ModControl:
		step *= 10
	case platform.ModAlt:
		step /= 10
	}
	ctl := c.controls[h.path]
	delta := in.Scroll * step * (ctl.hi - ctl.lo)
	if !nudge(ctl, delta) {
		c.deferredWheel = &deferredWheel{path: h.path, ctl: ctl, delta: delta}
		return false
	}
	return true
}

// nudge moves a fader or slider by delta from its latest value, on its decimal
// grid and clamped to its range. It reports false, changing nothing, while an
// earlier edit awaits the view.
func nudge(ctl *control, delta float64) bool {
	return ctl.set(ctl.onGrid(ctl.current() + delta))
}

// clamp limits a value to the control's range.
func (ctl *control) clamp(v float64) float64 { return min(max(v, ctl.lo), ctl.hi) }

// onGrid clamps a keyboard or wheel result to the range and rounds it to a
// millionth of the range's decade: a fader's 1e-6, 1e-6 for a range of 2.5 and
// 1e-4 for one of 100. Steps then land exactly on decimal values instead of
// accumulating binary error, so stepping away and back returns to a preset. A
// result at or past a bound is that bound exactly, which need not be on the
// grid.
func (ctl *control) onGrid(v float64) float64 {
	if v <= ctl.lo {
		return ctl.lo
	}
	if v >= ctl.hi {
		return ctl.hi
	}
	digits := 6 - int(math.Floor(math.Log10(ctl.hi-ctl.lo)))
	var r float64
	if digits >= 0 {
		p := math.Pow10(digits)
		r = math.Round(v*p) / p
	} else {
		p := math.Pow10(-digits)
		r = math.Round(v/p) * p
	}
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return v
	}
	return ctl.clamp(r)
}

// press starts a gesture on the control under the pointer. Only a fader's
// visible thumb starts its drag; the rest of a fader is like empty space. A
// slider's track press moves the value there and starts the drag. A press
// on a tree's row acts at once, so it waits, keeping the row it hit, while an
// earlier edit or activation awaits the view, which may be about to change the
// selection or the nodes. No other press edits or is ever deferred. A press on a
// combo's field opens its list, and one on a text field puts the caret there.
// A press on a menu bar's heading opens its menu.
// A press on a node canvas acts on its graph or a control in it; see pressGraph.
// A press on a scrollbar or a dash gutter starts its drag and leaves focus alone.
// Any other press that no control takes focuses the background of the innermost
// action region under it, clearing control focus; outside regions it changes
// nothing.
func (c *content) press(in platform.Input) bool {
	h := c.hitAt(in.X, in.Y)
	if h != nil && h.role == roleFader && !c.onThumb(h, in.X, in.Y) {
		h = nil
	}
	if (h == nil || h.layer > 0) && c.deferredSlide == nil && c.deferredPress == nil {
		if g := c.graphAt(in.X, in.Y); g != nil {
			return c.pressGraph(g, h, in)
		}
	}
	return c.pressControl(h, in)
}

// pressControl is press outside node canvases, and on a control inside a node.
func (c *content) pressControl(h *hit, in platform.Input) bool {
	if c.deferredSlide != nil || c.deferredPress == nil && h != nil && h.role == roleSlider {
		return c.pressSlider(h, in)
	}
	var row rowPress
	if c.deferredPress != nil {
		row = *c.deferredPress
	} else if h != nil && h.role == roleTree {
		row = c.rowPressAt(h.path, in)
	} else if h != nil && h.role.edits() {
		row = rowPress{path: h.path, field: true}
	}
	if row.id != "" && c.awaitingView() {
		c.deferredPress = &row
		return false
	}
	if c.deferredPress == nil && c.pressHeading(in) {
		return true
	}
	c.deferredPress = nil
	c.presses[0], c.presses[1] = c.presses[1], row
	c.cancelGesture()
	c.releaseCapture = false // this press owns any native capture now
	if row.field {
		c.pressField(row.path, in)
		return true
	}
	if row.path != "" {
		c.pressTree(row)
		return true
	}
	if h == nil {
		if c.pressBar(in) {
			return true
		}
		if g := c.gutterAt(in.X, in.Y); g != nil {
			c.grabGutter(g, in)
			return true
		}
		if r := c.regionAt(in.X, in.Y); r >= 0 {
			c.focus, c.regionFocus = "", c.regions[r].path
		}
		return true
	}
	if h.role == roleCombo {
		c.focus, c.regionFocus = h.path, ""
		c.openDrop(h.path)
		return true
	}
	if h.role == roleFader {
		// The drag builds on the latest value, including an edit not yet shown.
		c.grab = faderGrab{at: in.Y, value: c.controls[h.path].current()}
	}
	c.focus, c.capture, c.regionFocus = h.path, h.path, ""
	return true
}

// pressSlider focuses and captures a slider. A press on the thumb keeps its
// grab and edits nothing. A press on the track moves the thumb's center there,
// within its travel, which is an edit: while an earlier one awaits the view the
// press waits too, keeping the slider and the value it chose.
func (c *content) pressSlider(h *hit, in platform.Input) bool {
	p := c.deferredSlide
	if p == nil {
		ctl := c.controls[h.path]
		p = &slidePress{path: h.path, ctl: ctl, grab: faderGrab{at: in.X, value: ctl.current()}}
		if !c.onThumb(h, in.X, in.Y) {
			p.grab, p.edit = c.trackGrab(h, ctl, in.X), true
		}
	}
	if p.ctl == nil || c.controls[p.path] != p.ctl {
		c.deferredSlide = nil
		return true // its slider left the view: consumed, with no new hit test
	}
	if p.edit && !p.ctl.set(p.grab.value) {
		c.deferredSlide = p
		return false
	}
	c.deferredSlide = nil
	c.presses[0], c.presses[1] = c.presses[1], rowPress{}
	c.cancelGesture()
	c.releaseCapture = false // this press owns any native capture now
	c.grab = p.grab
	c.focus, c.capture, c.regionFocus = p.path, p.path, ""
	return true
}

// trackGrab is where a press at x on a slider's track puts the value, with the
// thumb's center under the pointer, and the grab a drag continues from. Beyond
// either end of the travel the value stops at the bound and the grab at that
// end, so the thumb follows the pointer once it comes back.
func (c *content) trackGrab(h *hit, ctl *control, x float64) faderGrab {
	g := newSliderGeometry(h.rect, h.scale)
	if g.travel <= 0 {
		return faderGrab{at: x, value: ctl.current()}
	}
	start := float64(g.left) + float64(g.thumb)/2 // the thumb's center at lo, in pixels
	switch f := (x*c.hitScale - start) / float64(g.travel); {
	case f <= 0:
		return faderGrab{at: start / c.hitScale, value: ctl.lo}
	case f >= 1:
		return faderGrab{at: (start + float64(g.travel)) / c.hitScale, value: ctl.hi}
	default:
		return faderGrab{at: x, value: ctl.clamp(ctl.lo + f*(ctl.hi-ctl.lo))}
	}
}

// onThumb reports whether a logical point lies on the fader's or slider's thumb
// where the last completed layout drew it, within its clip.
func (c *content) onThumb(h *hit, x, y float64) bool {
	ctl := c.controls[h.path]
	var thumb image.Rectangle
	if h.role == roleSlider {
		thumb = newSliderGeometry(h.rect, h.scale).thumbAt((ctl.value - ctl.lo) / (ctl.hi - ctl.lo))
	} else {
		thumb = newFaderGeometry(h.rect, h.scale).thumb(ctl.value)
	}
	return c.pointIn(x, y, thumb.Intersect(h.visible))
}

func (c *content) drag(h *hit, in platform.Input) bool {
	ctl := c.controls[h.path]
	return ctl.set(c.dragValue(h, ctl, in))
}

func (c *content) release(in platform.Input) bool {
	if c.resize != nil {
		c.releaseGutter(in)
		return true
	}
	if c.bar != nil {
		c.dragBar(in) // honors movement only the release reported
		c.capture, c.bar = "", nil
		return true
	}
	h := c.captured()
	if h == nil {
		c.capture = "" // the target is gone; a press found nothing to end
		return true
	}
	ctl := c.controls[h.path]
	switch h.role {
	case roleFader, roleSlider:
		if !ctl.set(c.dragValue(h, ctl, in)) {
			return false
		}
	case roleCheckbox:
		// Retrying this release must not hit-test against a layout that the
		// preceding evaluation may have moved. The capture keeps its identity.
		if (ctl.releaseInside || c.touches(h, in.X, in.Y)) && !ctl.set(1-ctl.current()) {
			ctl.releaseInside = true
			return false
		}
		ctl.releaseInside = false
	case roleInput, roleInputMultiline:
		c.dragField(h.path, in)
	case roleButton:
		// Likewise, a deferred release keeps the target it was resolved against.
		if (ctl.releaseInside || c.touches(h, in.X, in.Y)) && !c.activate(h.path) {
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
//
// A key meant for a control that is scrolled out of view only brings it back,
// and its repeats and release do nothing more. The next key waits for the frame
// that shows where the control came to rest. After a node canvas moves its view, Tab
// and the keys of a control inside a node wait the same way.
func (c *content) keyDown(in platform.Input) bool {
	if in.Key == platform.KeyEscape {
		dragging := c.graph != nil
		c.cancelPaste() // the core has dropped what waited for it
		if dragging {
			c.cancelGesture()
			c.spent = in.Key // the hold does nothing more
			return true
		}
	}
	if c.reveal != "" {
		return false
	}
	if in.Key == platform.KeyTab && c.graph != nil {
		c.cancelGesture() // at once, though choosing where to go may take a frame
	}
	if in.Key != platform.KeyEscape && in.Key != platform.KeyTab && c.awaitingControl(c.focus) {
		return false
	}
	if in.Key != 0 && in.Key == c.spent {
		if in.Repeat {
			return true
		}
		c.spent = 0
	}
	if ctl, shown := c.editing(); ctl != nil && in.Key != platform.KeyTab {
		return c.fieldKey(in, ctl, shown)
	}
	if c.hasMenus() && in.Chord == keyMenu {
		c.enterBar(in)
		return true
	}
	switch in.Key {
	case 0:
		return c.shortcut(in)
	case platform.KeyTab:
		for i := range c.graphs {
			if c.outdated(&c.graphs[i]) {
				return false // its controls may come or go
			}
		}
		to := c.tabTarget(in.Modifiers&platform.ModShift != 0)
		if to != nil && to.role.edits() && c.awaitingView() {
			return false // what the view does next may replace the text to select
		}
		c.cancelGesture()
		c.tabTo(to)
		return true
	case platform.KeySpace:
		// Only a fresh press arms a control. Repeats from a hold, including one
		// begun before traversal or with nothing focused, never do.
		repeat := c.spaceDown
		c.spaceDown = true
		ctl, shown := c.keyboardControl(c.focus)
		switch {
		case ctl == nil || ctl.role.slides() || ctl.role == roleTree || ctl.role == roleCombo && in.Modifiers != 0:
			return c.shortcut(in)
		case ctl.role == roleCombo:
			c.comboKey(in, shown, !repeat && !in.Repeat)
		case c.capture != "":
		case !shown:
			c.reveal, c.spent = c.focus, in.Key
		case !repeat:
			c.spaceHeld = c.focus
		}
		return true
	}
	ctl, shown := c.keyboardControl(c.focus)
	if ctl != nil && ctl.role == roleTree {
		if used, done := c.treeKey(in, shown); used {
			return done
		}
	}
	if ctl != nil && ctl.role == roleCombo && in.Key == platform.KeyEnter && in.Modifiers == 0 {
		c.comboKey(in, shown, !in.Repeat)
		return true
	}
	if ctl == nil || !ctl.role.slides() {
		return c.shortcut(in)
	}
	value, span := ctl.current(), ctl.hi-ctl.lo
	switch in.Key {
	case platform.KeyArrowUp, platform.KeyArrowRight:
		value += 0.01 * span
	case platform.KeyArrowDown, platform.KeyArrowLeft:
		value -= 0.01 * span
	case platform.KeyPageUp:
		value += 0.1 * span
	case platform.KeyPageDown:
		value -= 0.1 * span
	case platform.KeyHome:
		value = ctl.lo
	case platform.KeyEnd:
		value = ctl.hi
	default:
		return c.shortcut(in)
	}
	if c.capture != "" {
		return true // keyboard steps are ignored during a drag
	}
	if !shown {
		c.reveal, c.spent = c.focus, in.Key
		return true
	}
	// Stepping stays on the decimal grid rather than accumulating binary error.
	return ctl.set(ctl.onGrid(value))
}

func (c *content) keyUp(in platform.Input) bool {
	if in.Key != platform.KeySpace {
		return true
	}
	if c.awaitingControl(c.spaceHeld) {
		return false
	}
	c.spaceDown, c.spaceText = false, false
	if c.spaceHeld == "" {
		return true
	}
	if ctl, shown := c.keyboardControl(c.spaceHeld); shown {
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
func (r role) interactive() bool {
	return r.slides() || r == roleCheckbox || r == roleButton || r == roleTree || r == roleCombo || r.edits()
}

// slides reports whether a role is a fader or slider, which share dragging,
// the wheel and the adjustment keys.
func (r role) slides() bool { return r == roleFader || r == roleSlider }

// edits reports whether a role edits text.
func (r role) edits() bool { return r == roleInput || r == roleInputMultiline }

// Eligibility comes from the completed layout, shared by all control roles. The
// pointer needs a control to show; the keyboard also reaches one that only
// scrolling hides.
func (h *hit) shows() bool   { return h.role.interactive() && !h.visible.Empty() }
func (h *hit) reaches() bool { return h.role.interactive() && !h.reach.Empty() }

// keyboardControl returns the control at path if the keyboard reaches it, and
// whether any of it shows. Keys pass over a workspace's view once it has been
// switched away from.
func (c *content) keyboardControl(path string) (ctl *control, shown bool) {
	if h := c.hitOf(path); h != nil && h.reaches() && !c.departing(h) {
		return c.controls[path], h.shows()
	}
	return nil, false
}

// hitOf finds a control of the last completed layout by identity.
func (c *content) hitOf(path string) *hit {
	for i := range c.hits {
		if c.hits[i].path == path {
			return &c.hits[i]
		}
	}
	return nil
}

// tabTarget is where Tab moves focus, through the controls in recorded order,
// wrapping. With no eligible focused control, Tab starts at the first and
// Shift+Tab at the last, or within the action region whose background has focus.
// It is nil if there is none.
func (c *content) tabTarget(backward bool) *hit {
	if h := c.enterRegion(backward); h != nil {
		return h
	}
	var order []*hit
	at := -1
	for i := range c.hits {
		if h := &c.hits[i]; h.reaches() {
			if h.path == c.focus {
				at = len(order)
			}
			order = append(order, h)
		}
	}
	if len(order) == 0 {
		return nil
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
	return order[at]
}

// tabTo focuses a control and, inside a scroll area, brings it into view. A
// single-line text field's text is selected; a longer one keeps its caret.
func (c *content) tabTo(h *hit) {
	if h == nil {
		return
	}
	c.leaveField(c.focus)
	c.focus, c.regionFocus = h.path, ""
	if ctl := c.controls[h.path]; ctl != nil && ctl.edit != nil {
		if !ctl.edit.multi {
			ctl.edit.move(0, false)
			ctl.edit.move(len(ctl.edit.text), true)
		}
		ctl.edit.show = true
	}
	if h.area >= 0 {
		c.reveal = h.path
	}
}

// captured finds the gesture's target by identity in the last completed layout,
// wherever the view has moved it since the press.
func (c *content) captured() *hit {
	if c.capture == "" {
		return nil
	}
	return c.hitOf(c.capture)
}

func (c *content) hitAt(x, y float64) *hit {
	for i := range c.hits {
		if h := &c.hits[i]; h.shows() && c.touches(h, x, y) {
			return h
		}
	}
	return nil
}

// touches reports whether a logical point lies on what shows of a control.
func (c *content) touches(h *hit, x, y float64) bool {
	for _, r := range h.parts {
		if c.pointIn(x, y, r) {
			return true
		}
	}
	return h.parts == nil && c.pointIn(x, y, h.visible)
}

// pointIn compares a logical input coordinate with physical layout, at the
// scale that layout was solved for.
func (c *content) pointIn(x, y float64, r image.Rectangle) bool {
	return c.pixel(x, y).In(r)
}

func (c *content) pixel(x, y float64) image.Point {
	return platform.Pixel(x, y, c.hitScale)
}

// dragValue moves the grabbed value by the pointer's travel since the press,
// up raising a fader and right raising a slider, clamped to the range. At the
// press position it is exactly the grabbed value. A control too short to travel
// keeps its value.
func (c *content) dragValue(h *hit, ctl *control, in platform.Input) float64 {
	if h.role == roleSlider {
		g := newSliderGeometry(h.rect, h.scale)
		if g.travel <= 0 {
			return ctl.current()
		}
		return ctl.clamp(c.grab.value + (in.X-c.grab.at)*c.hitScale/float64(g.travel)*(ctl.hi-ctl.lo))
	}
	g := newFaderGeometry(h.rect, h.scale)
	if g.travel <= 0 {
		return ctl.current()
	}
	return min(max(c.grab.value-(in.Y-c.grab.at)*c.hitScale/float64(g.travel), 0), 1)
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

// sliderGeometry is a slider's thumb travel in physical pixels within its
// field, shared by input and drawing like faderGeometry: the thumb's left edge
// at the minimum, its top and bottom, how far it travels and its width.
type sliderGeometry struct{ left, top, bottom, travel, thumb int }

func newSliderGeometry(field image.Rectangle, scale float64) sliderGeometry {
	inset, thumb := int(math.Round(sliderInset*scale)), int(math.Round(sliderThumb*scale))
	return sliderGeometry{left: field.Min.X + inset, top: field.Min.Y + inset, bottom: field.Max.Y - inset,
		travel: max(field.Dx()-2*inset-thumb, 0), thumb: thumb}
}

// thumbAt is the thumb's rectangle at a normalized position, on whole pixels.
func (g sliderGeometry) thumbAt(position float64) image.Rectangle {
	left := g.left + int(math.Round(position*float64(g.travel)))
	return image.Rect(left, g.top, left+g.thumb, g.bottom)
}
