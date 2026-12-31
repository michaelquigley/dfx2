package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Frame records one evaluation of the view. It is valid only during the draw
// call that received it: the framework measures and renders the record after
// draw returns and never calls draw again for that frame.
//
// The view's root is a column with 16 logical units of padding and 10 between
// children, filling the window. Programmer mistakes (a duplicate or empty key,
// an invalid value or layout, use after draw returned) panic; the framework
// turns the panic into an application failure with its stack, so it never
// unwinds through a native callback.
type Frame struct {
	c       *content
	now     time.Time
	items   []item
	keys    map[string]bool
	regions map[string]bool     // action region paths recorded this frame
	dashed  bool                // a dash was recorded; the first owns the default shortcut route
	place   framePlace          // where the view is recording, for that route
	spaced  [placePart + 1]bool // the places that have recorded a workspace: the first in each counts
	trees   []*treeNode
	fields  []*fieldNode
	animate bool
	done    bool
	root    *node
	current *node
	scope   string
}

type role uint8

const (
	roleLabel role = iota + 1
	roleMeter
	roleFader
	roleCheckbox
	roleButton
	roleSizeDebugger
	roleTree
	roleCombo
	roleInput
	roleInputMultiline
	roleSlider
	roleCanvas
	roleNodeCanvas
)

func (r role) String() string {
	switch r {
	case roleLabel:
		return "label"
	case roleMeter:
		return "meter"
	case roleFader:
		return "fader"
	case roleCheckbox:
		return "checkbox"
	case roleButton:
		return "button"
	case roleSizeDebugger:
		return "size debugger"
	case roleTree:
		return "tree"
	case roleCombo:
		return "combo"
	case roleInput:
		return "input"
	case roleInputMultiline:
		return "multiline input"
	case roleSlider:
		return "slider"
	case roleCanvas:
		return "canvas"
	case roleNodeCanvas:
		return "node canvas"
	}
	return "unknown"
}

// item is one recorded widget with the semantic metadata accessibility will
// need later: its role, name, value and identity.
type item struct {
	role    role
	key     string // full scope path; empty for stateless labels
	name    string
	text    string  // what a text field shows
	value   float64 // meter level, fader or slider value, combo index, or 1 for a checked checkbox or a labeled size debugger
	peak    float64 // displayed meter peak at this frame's time
	focused bool
	pressed bool
}

func (f *Frame) check(what string) {
	if f.done {
		panic(fmt.Sprintf("dfx2 ui: Frame.%s after the draw call returned", what))
	}
}

var keyEscaper = strings.NewReplacer(`\`, `\\`, `/`, `\/`)

// claim returns key's full path under the current scope, rejecting an empty
// key or one a sibling already used. Paths are unambiguous: a key containing
// "/" cannot pass for a nested scope.
func (f *Frame) claim(what, key string) string {
	if key == "" {
		panic(fmt.Sprintf("dfx2 ui: %s requires a non-empty key", what))
	}
	path := keyEscaper.Replace(key)
	if f.scope != "" {
		path = f.scope + "/" + path
	}
	if f.keys[path] {
		panic(fmt.Sprintf("dfx2 ui: duplicate key %q", path))
	}
	f.keys[path] = true
	return path
}

func (f *Frame) leaf(it item) *node {
	f.items = append(f.items, it)
	n := &node{item: len(f.items) - 1}
	f.current.children = append(f.current.children, n)
	return n
}

func checkNormalized(what, key string, value float64) {
	if math.IsNaN(value) || value < 0 || value > 1 {
		panic(fmt.Sprintf("dfx2 ui: %s %q value %v outside [0, 1]", what, key, value))
	}
}

// Row places body's widgets left to right.
func (f *Frame) Row(layout Layout, body func(*Frame)) {
	f.check("Row")
	f.container("Row", &node{main: axisX, layout: layout}, body)
}

// Column places body's widgets top to bottom.
func (f *Frame) Column(layout Layout, body func(*Frame)) {
	f.check("Column")
	f.container("Column", &node{main: axisY, layout: layout}, body)
}

// container appends n to the record, runs body inside it and returns it.
func (f *Frame) container(what string, n *node, body func(*Frame)) *node {
	if body == nil {
		panic(fmt.Sprintf("dfx2 ui: %s requires a body", what))
	}
	n.layout.validate(what)
	n.item = -1
	parent := f.current
	parent.children = append(parent.children, n)
	f.current = n
	defer func() { f.current = parent }()
	body(f)
	return n
}

// Scope names body's widgets: their identity is the path of enclosing scope
// keys plus their own, so they keep state and focus when the view reorders
// them. A scope adds no layout. Sibling scopes and widgets share one key space.
func (f *Frame) Scope(key string, body func(*Frame)) {
	f.check("Scope")
	if body == nil {
		panic("dfx2 ui: Scope requires a body")
	}
	path := f.claim("Scope", key)
	parent := f.scope
	f.scope = path
	defer func() { f.scope = parent }()
	body(f)
}

// Label records text. It wraps to the width its container assigns and takes
// the size of the result; it has no key and no state.
func (f *Frame) Label(text string) {
	f.check("Label")
	f.leaf(item{role: roleLabel, name: text})
}

// Meter records a horizontal level meter as wide as its container offers, or
// 120 logical units inside a row. key identifies its retained display state;
// level is normalized to [0, 1]. The displayed peak attacks immediately and
// falls linearly at 0.5 per second of monotonic time, and the meter requests
// animation frames only while that peak is above the level. A meter is display
// only: it reports no changes.
func (f *Frame) Meter(key string, level float64) {
	f.check("Meter")
	path := f.claim("Meter", key)
	checkNormalized("Meter", key, level)
	m := f.c.meters[path]
	if m == nil {
		m = &meterState{peak: level, at: f.now}
		f.c.meters[path] = m
	} else {
		// Elapsed time, not frame count: missed frames neither slow the
		// decay nor cause catch-up frames.
		decayed := m.peak - meterDecay*f.now.Sub(m.at).Seconds()
		m.peak, m.at = max(level, decayed), f.now
	}
	m.seen = true
	if m.peak > level {
		f.animate = true
	}
	f.leaf(item{role: roleMeter, key: path, name: key, value: level, peak: m.peak})
}

// Fader records a vertical fader showing value, normalized to [0, 1], high at
// the top. It returns the value to use from now on and whether the user changed
// it: changed is never true for a new value the application supplied. During a
// drag the gesture owns the displayed value, whatever value says; after it ends,
// frames follow value again. Drag its thumb with the left button, which moves
// it by the pointer's travel from the grab, without a jump; a press elsewhere on
// the fader does nothing. Scroll over it, 0.01 a wheel notch upward, ten times
// that with Control and a tenth with Alt; with Shift the wheel scrolls sideways
// instead. Or use the arrow keys (0.01), Page Up
// and Page Down (0.1), and Home and End (0 and 1). Scrolling leaves focus where
// it is and does nothing during a drag.
func (f *Frame) Fader(key string, value float64) (float64, bool) {
	f.check("Fader")
	path := f.claim("Fader", key)
	checkNormalized("Fader", key, value)
	ctl := f.c.control(path, roleFader, value)
	out, changed := ctl.resolve(value, f.c.capture == path)
	f.leaf(item{role: roleFader, key: path, name: key, value: out, focused: f.c.focus == path, pressed: f.c.capture == path})
	return out, changed
}

// Slider records a horizontal slider showing value in the application's own
// units, mapped linearly from min at the left to max at the right; bounds of 0
// and 1 give normalized travel. It returns the value to use from now on, in the
// same units, and whether the user changed it: changed is never true for a new
// value the application supplied. During a drag the gesture owns the displayed
// value, whatever value says; after it ends, frames follow value again. label is
// an optional caption after the field.
//
// A left press on the track moves the thumb's center there at once and starts
// a drag; a press on the thumb keeps the grab, so it never jumps. Scroll over
// the field to move it 1% of the range a wheel notch upward, ten times that
// with Control and a tenth with Alt; with Shift the wheel scrolls sideways
// instead. Or use the arrow keys (1%), Page Up and Page Down (10%), and Home
// and End (min and max). Scrolling leaves focus where it is and does nothing
// during a drag. The field shows value to at most four decimal places.
//
// The bounds must be finite with min below max, and value finite within them.
func (f *Frame) Slider(key, label string, value, min, max float64) (float64, bool) {
	f.check("Slider")
	path := f.claim("Slider", key)
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if !finite(min) || !finite(max) || !(min < max) {
		panic(fmt.Sprintf("dfx2 ui: Slider %q bounds [%v, %v] must be finite and increasing", key, min, max))
	}
	if !finite(value) || value < min || value > max {
		panic(fmt.Sprintf("dfx2 ui: Slider %q value %v outside [%v, %v]", key, value, min, max))
	}
	ctl := f.c.control(path, roleSlider, value)
	ctl.lo, ctl.hi = min, max
	out, changed := ctl.resolve(value, f.c.capture == path)
	if out < min || out > max { // the application narrowed the range under an edit
		out = ctl.clamp(out)
		ctl.value = out
	}
	n := &comboNode{width: sliderWidth, preview: readout(out), choices: true, position: (out - min) / (max - min)}
	f.leaf(item{role: roleSlider, key: path, name: label, value: out, focused: f.c.focus == path,
		pressed: f.c.capture == path}).combo = n
	return out, changed
}

// readout formats a slider's value to at most four decimal places, without
// trailing zeros. Only the display is rounded.
func readout(value float64) string {
	s := strings.TrimRight(strconv.FormatFloat(value, 'f', 4, 64), "0")
	s = strings.TrimSuffix(s, ".")
	if s == "-0" {
		return "0"
	}
	return s
}

// Checkbox records a labeled checkbox showing value. It returns the value to
// use from now on and whether the user changed it: changed is never true for a
// new value the application supplied. Press and release the left button inside
// it, or press and release Space while it has focus.
func (f *Frame) Checkbox(key, label string, value bool) (bool, bool) {
	f.check("Checkbox")
	path := f.claim("Checkbox", key)
	supplied := 0.0
	if value {
		supplied = 1
	}
	ctl := f.c.control(path, roleCheckbox, supplied)
	out, changed := ctl.resolve(supplied, false)
	f.leaf(item{role: roleCheckbox, key: path, name: label, value: out, focused: f.c.focus == path,
		pressed: f.c.capture == path || f.c.spaceHeld == path})
	return out == 1, changed
}

// Button records a labeled push button and reports whether the user activated
// it. A left press followed by a release inside activates it, as does pressing
// and releasing Space while it has focus; holding Space does not repeat.
// Activations are events, delivered in input order: a window delivers at most
// one button activation per view evaluation, across all of its buttons, and
// later ones wait for the following evaluations. Handle the activation before
// recording what it changes, since the framework does not call the view again
// for this frame.
func (f *Frame) Button(key, label string) bool {
	f.check("Button")
	path := f.claim("Button", key)
	f.c.control(path, roleButton, 0).seen = true
	activated := f.c.activated == path
	if activated {
		f.c.activated = ""
	}
	f.leaf(item{role: roleButton, key: path, name: label, focused: f.c.focus == path,
		pressed: f.c.capture == path || f.c.spaceHeld == path})
	return activated
}

// SizeDebugger records a placeholder that shows how much room it has: an
// outline and two diagonals and, with showLabel, its width and height in whole
// logical units. It takes the room left in its row or column, as a child with
// Flex 1 does, and all of the cross axis. Where that room is unbounded it is 120
// wide or 80 high. It has no key and no state.
func (f *Frame) SizeDebugger(showLabel bool) {
	f.check("SizeDebugger")
	it := item{role: roleSizeDebugger}
	if showLabel {
		it.value = 1
	}
	f.leaf(it).layout.Flex = 1
}

// meterDecay is the peak's fall, in normalized units per second.
const meterDecay = 0.5

type meterState struct {
	peak float64
	at   time.Time
	seen bool
}
