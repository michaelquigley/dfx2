package ui

import (
	"image"
	"math"
	"strings"
	"time"

	"github.com/michaelquigley/dfx2/internal/appcore"
	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/render"
	"github.com/michaelquigley/dfx2/internal/text"
	"github.com/michaelquigley/dfx2/internal/text/gotext"
)

// Input records a single-line text field showing value, with label after it. It
// returns the text to use from now on and whether the user changed it: changed
// is never true for a value the application supplied. The application stores the
// edits. Each evaluation reports at most one proposed draft, which may carry
// several keys; the application keeps, transforms or rejects it whole, and the
// next key meets what it supplies. Supplying anything other than the last
// returned text replaces the draft, and clears the field's undo history. An
// empty label leaves the caption out, and value must not contain line breaks.
//
// A click or Tab starts editing, and Tab selects the whole text. While a field
// is being edited the window's shortcuts wait, whatever binds them. Escape and
// Enter end editing and keep the text. Tab moves on. The usual keys move, select,
// copy, cut, paste, undo and redo, and pasted line breaks and tabs become spaces.
// The field keeps its caret, selection and history for as long as the view
// records it.
func (f *Frame) Input(key, label, value string) (text string, changed bool) {
	f.check("Input")
	text, changed, _ = f.input("Input", key, label, value)
	return text, changed
}

// InputWithSubmit is Input that also reports a fresh press of Enter, once, even
// if the text is unchanged. The text submitted is the text returned; when both
// are reported, accept or transform the draft first, then commit what you kept.
// Nothing else submits.
func (f *Frame) InputWithSubmit(key, label, value string) (text string, changed, submitted bool) {
	f.check("InputWithSubmit")
	return f.input("InputWithSubmit", key, label, value)
}

// InputMultiline records a text field of any number of lines, sized by layout as
// a scroll area is: without a size along its container's main axis it takes the
// room left. Only line breaks start lines, so a long one scrolls sideways, and
// the field keeps its own scroll position. A tab shows as four spaces.
//
// It edits as Input does, except that Enter starts a new line, Up, Down, Page Up
// and Page Down move between lines, Tab into it keeps the caret where it was, and
// pasted line breaks and tabs stay, each kind of break as one "\n". value must
// use "\n" as well. Tab still moves on to the next control. layout's Padding adds
// to the space around the text, and its Gap is unused.
func (f *Frame) InputMultiline(key string, layout Layout, value string) (text string, changed bool) {
	f.check("InputMultiline")
	path := f.claim("InputMultiline", key)
	layout.validate("InputMultiline")
	ed, out, changed, _ := f.c.resolveField(path, roleInputMultiline, value)
	m := &fieldNode{path: path, ed: ed, padding: layout.Padding}
	f.fields = append(f.fields, m)
	layout.Padding, layout.Gap = 0, 0
	area := &node{main: axisY, layout: fillMain(layout, f.current.main), scroll: newScrollNode("InputMultiline", path, path, &ed.scroll, true)}
	f.container("InputMultiline", area, func(f *Frame) {
		f.leaf(item{role: roleInputMultiline, key: path, name: key, text: out, focused: f.c.focus == path}).field = m
	})
	return out, changed
}

func (f *Frame) input(what, key, label, value string) (string, bool, bool) {
	path := f.claim(what, key)
	ed, out, changed, submitted := f.c.resolveField(path, roleInput, value)
	m := &fieldNode{path: path, ed: ed, width: inputWidth}
	f.fields = append(f.fields, m)
	f.leaf(item{role: roleInput, key: path, name: label, text: out, focused: f.c.focus == path}).field = m
	return out, changed, submitted
}

// Text field metrics, logical units. The caption keeps the combo's gap.
const (
	inputWidth = 200.0
	textCaret  = 1.0
	textBreak  = 5.0 // what a selected line break shows as
)

var (
	textSelected = render.Mix(background, accent, 0.55)
	textIdle     = render.Mix(background, foreground, 0.33) // the selection of a field without the keyboard
)

// resolveField settles a field against the draft the view supplies and returns
// what the view should use. A draft other than the one last returned ends
// whatever the user was doing to the old one: the edit, the submission, the
// composition and the paste.
func (c *content) resolveField(path string, r role, value string) (ed *editor, out string, changed, submitted bool) {
	ctl := c.control(path, r, 0)
	ctl.seen = true
	if ctl.edit == nil {
		ctl.edit = &editor{text: value, returned: value, multi: r == roleInputMultiline}
	}
	ed = ctl.edit
	if c.focus != path {
		ed.typing = false // coming back starts a new step of history
	}
	if value != ed.returned {
		ed.supply(value)
		if c.focus == path {
			c.target++
		}
		if c.capture == path && c.bar == nil {
			c.cancelGesture()
		}
		if c.paste != nil && c.paste.path == path {
			c.cancelPaste()
		}
		return ed, value, false, false
	}
	if p := c.paste; p != nil && p.path == path && p.answered {
		c.paste = nil
		if pasted := normalize(p.text, ed.multi); !p.failed && pasted != "" {
			ed.insert(pasted, false)
		}
	}
	changed = ed.text != ed.returned
	ed.returned = ed.text
	c.reread = c.reread || changed // the application may keep something else
	if submitted = ed.submit; submitted {
		ed.submit = false
		c.leaveField(path)
	}
	return ed, ed.text, changed, submitted
}

// leaveField ends editing and gives focus back to the action region around the
// field, or to nothing.
func (c *content) leaveField(path string) {
	if ctl := c.controls[path]; ctl != nil && ctl.edit != nil {
		ctl.edit.typing = false
	}
	if c.focus != path {
		return
	}
	c.focus, c.regionFocus = "", ""
	if h := c.hitOf(path); h != nil && h.region >= 0 {
		c.regionFocus = c.regions[h.region].path
	}
}

// editing returns the editor with keyboard focus, and whether its field shows.
func (c *content) editing() (ctl *control, shown bool) {
	if ctl, shown = c.keyboardControl(c.focus); ctl == nil || ctl.edit == nil {
		return nil, false
	}
	return ctl, shown
}

// clipboard is the window's way to the system clipboard. read's answer arrives
// as input.
type clipboard struct {
	write func(text string) bool
	read  func(request uint64)
}

func windowClipboard(w *appcore.Window) clipboard {
	return clipboard{write: func(text string) bool { return appcore.WriteClipboard(w, text) },
		read: func(request uint64) { appcore.ReadClipboard(w, request) }}
}

// pendingPaste is a clipboard read whose answer the rest of the input waits for.
type pendingPaste struct {
	path     string
	request  uint64
	answered bool // the view has its draft checked next
	text     string
	failed   bool
	held     int // events behind the answer that waited for it
}

// cancelPaste ends a paste, and the input that waited for it goes with it.
func (c *content) cancelPaste() {
	if c.paste == nil {
		return
	}
	c.skip += c.paste.held
	c.paste = nil
	c.target++ // the backend ended composition for any press or Tab among that input
	c.spaceDown = false
	c.cancelGesture()
}

// clipboardText takes the answer to a paste. The view goes next, since only it
// knows whether the field still holds the draft the paste was meant for.
func (c *content) clipboardText(in platform.Input) {
	if p := c.paste; p != nil && p.request == in.Request {
		p.answered, p.text, p.failed, p.held = true, in.Text, in.Failed, in.Held
		c.invoked = true
	}
}

// spentText stands in c.spent for typed text that only brought a field into view.
const spentText = platform.Key(0xff)

// typedText gives committed text to the editor with focus. The result of a
// composition belongs to the draft it began in, and to no other.
func (c *content) typedText(in platform.Input) bool {
	if c.reveal != "" {
		return false
	}
	if c.awaitingControl(c.focus) {
		return false
	}
	ctl, shown := c.editing()
	if ctl == nil || in.Composed && in.Target != c.target || c.spaceText && strings.TrimSpace(in.Text) == "" {
		return true
	}
	if c.awaitingOther(ctl) {
		return false
	}
	if c.spent == spentText {
		if in.Repeat {
			return true
		}
		c.spent = 0
	}
	value := normalize(in.Text, ctl.edit.multi)
	if value == "" {
		return true
	}
	if !shown {
		c.reveal, c.spent = c.focus, spentText
		return true
	}
	if c.graph == nil {
		c.cancelGesture()
	}
	ctl.edit.insert(value, true)
	return true
}

// awaitingOther reports an edit or activation elsewhere that the view has yet to
// observe, and that could replace the draft.
func (c *content) awaitingOther(ctl *control) bool {
	if c.activated != "" {
		return true
	}
	for _, other := range c.controls {
		if other != ctl && other.unseen() {
			return true
		}
	}
	return false
}

// fieldKey applies a key to the focused editor, which takes every key but Tab,
// so that no shortcut runs. It reports false while the key has to wait.
func (c *content) fieldKey(in platform.Input, ctl *control, shown bool) bool {
	ed := ctl.edit
	if in.Key == platform.KeyEscape {
		c.spent = in.Key
		c.cancelGesture()
		c.leaveField(c.focus)
		return true
	}
	ctrl, shift := in.Modifiers&platform.ModControl != 0, in.Modifiers&platform.ModShift != 0
	switch in.Key {
	case platform.KeySpace:
		c.spaceDown = true // its text arrives by itself
		return true
	case platform.KeySelectAll, platform.KeyCopy, platform.KeyCut, platform.KeyPaste, platform.KeyUndo, platform.KeyRedo:
	case platform.KeyArrowLeft, platform.KeyArrowRight, platform.KeyHome, platform.KeyEnd, platform.KeyBackspace, platform.KeyDelete:
		if in.Modifiers&platform.ModAlt != 0 {
			return true
		}
	case platform.KeyArrowUp, platform.KeyArrowDown, platform.KeyPageUp, platform.KeyPageDown:
		if !ed.multi || ctrl || in.Modifiers&platform.ModAlt != 0 {
			return true
		}
	case platform.KeyEnter:
		if ctrl || in.Modifiers&platform.ModAlt != 0 {
			return true
		}
	default:
		return true // a shortcut, or a key this field does not use
	}
	if c.awaitingOther(ctl) {
		return false
	}
	if in.Key == platform.KeyEnter && !ed.multi && in.Repeat {
		return true
	}
	if !shown {
		c.reveal, c.spent = c.focus, in.Key
		return true
	}
	if c.graph == nil {
		c.cancelGesture() // a key ends a selection drag, but not a pan
	}

	from, to := ed.selection()
	switch in.Key {
	case platform.KeyEnter:
		if ed.multi {
			ed.insert("\n", false)
			break
		}
		// The view confirms which draft this was meant for, and leaves the field.
		ed.submit, c.invoked, c.spent = true, true, in.Key
	case platform.KeySelectAll:
		if from != 0 || to != len(ed.text) {
			ed.anchor, ed.caret = 0, len(ed.text)
			ed.typing, ed.aiming = false, false
		}
	case platform.KeyCopy:
		if from < to {
			c.clipboard.write(ed.text[from:to])
		}
	case platform.KeyCut:
		if from < to && c.clipboard.write(ed.text[from:to]) {
			ed.replace(from, to, "")
		}
	case platform.KeyPaste:
		c.pastes++
		c.paste, c.invoked = &pendingPaste{path: c.focus, request: c.pastes}, true
		c.clipboard.read(c.pastes)
	case platform.KeyUndo:
		ed.undo()
	case platform.KeyRedo:
		ed.redo()
	case platform.KeyBackspace, platform.KeyDelete:
		if from == to {
			switch back := in.Key == platform.KeyBackspace; {
			case back && ctrl:
				from = ed.previousWord(to)
			case back:
				from = ed.previous(to)
			case ctrl:
				to = ed.nextWord(from)
			default:
				to = ed.next(from)
			}
		}
		ed.replace(from, to, "")
	case platform.KeyArrowLeft:
		switch {
		case from < to && !shift && !ctrl:
			ed.move(from, false)
		case ctrl:
			ed.move(ed.previousWord(ed.caret), shift)
		default:
			ed.move(ed.previous(ed.caret), shift)
		}
	case platform.KeyArrowRight:
		switch {
		case from < to && !shift && !ctrl:
			ed.move(to, false)
		case ctrl:
			ed.move(ed.nextWord(ed.caret), shift)
		default:
			ed.move(ed.next(ed.caret), shift)
		}
	case platform.KeyArrowUp:
		c.moveLines(-1, shift)
	case platform.KeyArrowDown:
		c.moveLines(1, shift)
	case platform.KeyPageUp, platform.KeyPageDown:
		if h := c.fieldAt(c.focus); h != nil {
			page := max(h.view.Dy()/h.row-1, 1)
			if in.Key == platform.KeyPageUp {
				page = -page
			}
			c.moveLines(page, shift)
		}
	case platform.KeyHome, platform.KeyEnd:
		start, end := ed.line(ed.caret)
		if ctrl {
			start, end = 0, len(ed.text)
		}
		if in.Key == platform.KeyHome {
			ed.move(start, shift)
		} else {
			ed.move(end, shift)
		}
	}
	return true
}

// moveLines moves the focused field's caret by whole lines, toward the place
// along them where the first such move began.
func (c *content) moveLines(by int, extend bool) {
	ed := c.controls[c.focus].edit
	rows := ed.lines()
	at := ed.rowAt(ed.caret)
	to := min(max(at+by, 0), len(rows)-1)
	if to == at {
		ed.move(ed.caret, extend)
		return
	}
	goal := ed.goal
	if !ed.aiming {
		from, err := c.shapeLine(ed.text[rows[at].start:rows[at].end], ed.scale)
		if err != nil {
			c.failed = err
			return
		}
		goal = from.x(ed.caret - rows[at].start)
	}
	l, err := c.shapeLine(ed.text[rows[to].start:rows[to].end], ed.scale)
	if err != nil {
		c.failed = err
		return
	}
	stop, _ := l.locate(goal)
	ed.move(rows[to].start+stop, extend)
	ed.goal, ed.aiming = goal, true
}

// fieldDrag is a selection drag, while capture names its field.
type fieldDrag struct {
	last     image.Point // the pointer, in physical pixels
	word     bool        // it extends by words, from the one at from to to
	from, to int
	at       time.Time // the last frame that scrolled for it
}

// fieldHit is a text field in the last completed layout: the rectangle its text
// shows in, where the text's own top left lies, and how far that has scrolled
// and can. Pixels are physical.
type fieldHit struct {
	path          string
	ed            *editor
	view          image.Rectangle
	at            image.Point
	row           int
	offset, limit [2]int
}

func (c *content) fieldAt(path string) *fieldHit {
	for i := range c.fields {
		if c.fields[i].path == path {
			return &c.fields[i]
		}
	}
	return nil
}

// locate finds the text at a physical pixel: the nearest caret position, and the
// start of the nearest grapheme.
func (c *content) locate(h *fieldHit, p image.Point) (at, grapheme int) {
	rows := h.ed.lines()
	row := rows[min(max((p.Y-h.at.Y)/h.row, 0), len(rows)-1)]
	s, err := c.shapeLine(h.ed.text[row.start:row.end], h.ed.scale)
	if err != nil {
		c.failed = err
		return row.start, row.start
	}
	at, grapheme = s.locate(float64(p.X - h.at.X))
	return row.start + at, row.start + grapheme
}

// pressField focuses a field and puts the caret where the press was.
func (c *content) pressField(path string, in platform.Input) {
	c.focus, c.capture, c.regionFocus = path, path, ""
	if h := c.fieldAt(path); h != nil {
		p := c.pixel(in.X, in.Y)
		at, _ := c.locate(h, p)
		h.ed.move(at, in.Modifiers&platform.ModShift != 0)
		h.ed.show = false // it is under the pointer
		h.ed.drag = fieldDrag{last: p}
	}
}

// selectWord selects the word a double-click landed on. The drag that may follow
// extends by words.
func (c *content) selectWord(path string) {
	h := c.fieldAt(path)
	if h == nil || c.capture != path {
		return
	}
	_, grapheme := c.locate(h, h.ed.drag.last)
	from, to := h.ed.word(grapheme)
	h.ed.move(from, false)
	h.ed.move(to, true)
	h.ed.show = false
	h.ed.drag.word, h.ed.drag.from, h.ed.drag.to = true, from, to
}

// dragField extends the selection to a pointer that has moved, as far as the
// view's edge. Frames scroll for one beyond it.
func (c *content) dragField(path string, in platform.Input) {
	h := c.fieldAt(path)
	if h == nil || c.pixel(in.X, in.Y) == h.ed.drag.last {
		return
	}
	h.ed.drag.last = c.pixel(in.X, in.Y)
	c.extendDrag(h)
}

func (c *content) extendDrag(h *fieldHit) {
	ed, p := h.ed, h.ed.drag.last
	p.X = min(max(p.X, h.view.Min.X), h.view.Max.X-1)
	p.Y = min(max(p.Y, h.view.Min.Y), h.view.Max.Y-1)
	at, grapheme := c.locate(h, p)
	if ed.drag.word {
		from, to := ed.word(grapheme)
		if from < ed.drag.from {
			ed.anchor, at = ed.drag.to, from
		} else {
			ed.anchor, at = ed.drag.from, max(to, ed.drag.to)
		}
	}
	if at != ed.caret {
		ed.move(at, true)
		ed.show = false
	}
}

// Scrolling for a selection drag, per second: a base in logical units, and a
// multiple of the distance past the edge.
const (
	dragScroll     = 60.0
	dragScrollPull = 8.0
)

// scrollDrag moves a field whose selection is being dragged past its edge, and
// asks for another frame while there is further to go.
func (c *content) scrollDrag(now time.Time) {
	if c.bar != nil || c.resize != nil {
		return
	}
	h := c.fieldAt(c.capture)
	if h == nil || c.capture == "" {
		return
	}
	d := &h.ed.drag
	elapsed := 1.0 / 60
	if !d.at.IsZero() {
		elapsed = min(now.Sub(d.at).Seconds(), 0.05)
	}
	moved := false
	for _, i := range []axis{axisX, axisY} {
		at, from, to := d.last.X, h.view.Min.X, h.view.Max.X
		if i == axisY {
			at, from, to = d.last.Y, h.view.Min.Y, h.view.Max.Y
		}
		past := 0
		if at < from {
			past = at - from
		} else if at >= to {
			past = at - to + 1
		}
		if past == 0 {
			continue
		}
		step := max(int(math.Round((dragScroll*c.hitScale+dragScrollPull*math.Abs(float64(past)))*elapsed)), 1)
		if past < 0 {
			step = -step
		}
		offset := min(max(h.offset[i]+step, 0), h.limit[i])
		if offset == h.offset[i] {
			continue
		}
		moved = true
		by := image.Pt(h.offset[i]-offset, 0)
		if i == axisY {
			by = image.Pt(0, h.offset[i]-offset)
		}
		h.at, h.offset[i] = h.at.Add(by), offset
		*h.ed.scroll.on(i) = float64(offset) / h.ed.scale
	}
	d.at = now
	if moved {
		c.extendDrag(h)
		c.scrolling = true
	} else {
		d.at = time.Time{}
	}
}

// fieldNode is a recorded text field, kept on its leaf.
type fieldNode struct {
	path    string
	ed      *editor
	width   float64 // a single-line field's, logical
	padding float64 // a multiline field's

	// Solved, in physical pixels: a single-line field's width, caption and
	// scrolling, a multiline field's insets, and every line's height and baseline.
	inset         [2]int
	field         int
	caption       textLine
	offset, limit int
	row           int
	ascent        text.Fixed
}

// fieldIn is the part of a single-line field's rectangle beside its caption.
func (m *fieldNode) fieldIn(r image.Rectangle) image.Rectangle {
	r.Max.X = min(r.Min.X+m.field, r.Max.X)
	return r
}

// measure finds a line's height and the width of every line, measuring those
// that changed.
func (s *solver) measure(m *fieldNode) (widest int, err error) {
	base, _, height, err := s.line("0")
	if err != nil {
		return 0, err
	}
	m.row, m.ascent = max(height, 1), base[0].Ascent
	ed := m.ed
	if ed.scale != s.scale {
		ed.rows, ed.scale, ed.aiming = nil, s.scale, false
	}
	rows := ed.lines()
	for i := range rows {
		r := &rows[i]
		if r.width < 0 {
			w, err := s.c.text.Measure(strings.ReplaceAll(ed.text[r.start:r.end], "\t", tabSpaces), text.FixedOf(float32(labelSize*s.scale)))
			if err != nil {
				return 0, err
			}
			r.width = int(math.Ceil(float64(w.Float())))
		}
		widest = max(widest, r.width)
	}
	return widest, nil
}

func (s *solver) caretWidth() int { return max(s.px(textCaret), 1) }

// solveInput sizes a single-line field and its caption as a combo's, and scrolls
// its text to show the caret.
func (s *solver) solveInput(n *node, name string, room int) error {
	m := n.field
	widest, err := s.measure(m)
	if err != nil {
		return err
	}
	if m.caption, err = s.textLine(name); err != nil {
		return err
	}
	m.field = min(s.px(m.width), room)
	width := m.field
	if name != "" {
		width += s.px(comboGap) + m.caption.width
	}
	n.size = [2]int{min(width, room), m.row + 2*s.px(buttonPadY)}

	view := max(m.field-2*s.px(buttonPadX), 0)
	m.limit = max(widest+s.caretWidth()-view, 0)
	m.offset = min(max(int(math.Round(m.ed.scroll.X*s.scale)), 0), m.limit)
	if m.ed.show {
		x, err := s.caretX(m.ed)
		if err != nil {
			return err
		}
		offset := min(max(m.offset, x+s.caretWidth()-view), x)
		if offset = min(max(offset, 0), m.limit); offset != m.offset {
			m.offset, m.ed.scroll.X = offset, float64(offset)/s.scale
		}
	}
	return nil
}

// solveMultiline sizes a multiline field's content, which its scroll area shows.
func (s *solver) solveMultiline(n *node) error {
	m := n.field
	widest, err := s.measure(m)
	if err != nil {
		return err
	}
	m.inset = [2]int{s.px(m.padding + buttonPadX), s.px(m.padding + buttonPadY)}
	n.size = [2]int{widest + s.caretWidth() + 2*m.inset[axisX], len(m.ed.lines())*m.row + 2*m.inset[axisY]}
	return nil
}

// caretTarget is what has to show of a multiline field's caret, in its content:
// the caret, and the space beside it if it was out of view.
func (s *solver) caretTarget(m *fieldNode) target {
	x, err := s.caretX(m.ed)
	if err != nil {
		s.err = err
		return target{}
	}
	row := m.ed.rowAt(m.ed.caret)
	x, y := x+m.inset[axisX], row*m.row+m.inset[axisY]
	t := target{need: image.Rect(x, y, x+s.caretWidth(), y+m.row)}
	t.want = t.need
	t.want.Min.X, t.want.Max.X = t.want.Min.X-m.inset[axisX], t.want.Max.X+m.inset[axisX]
	if row == 0 {
		t.want.Min.Y = 0
	}
	if row == len(m.ed.lines())-1 {
		t.want.Max.Y += m.inset[axisY]
	}
	return t
}

// caretX is the caret's distance along its line.
func (s *solver) caretX(ed *editor) (int, error) {
	start, end := ed.line(ed.caret)
	l, err := s.c.shapeLine(ed.text[start:end], s.scale)
	return int(math.Round(l.x(ed.caret - start))), err
}

// emitInput places a single-line field's text and makes the field a control.
func (c *content) emitInput(s *scene, sv *solver, n *node, r image.Rectangle, in placing) {
	m, it := n.field, &s.items[n.item]
	field := m.fieldIn(r)
	view := field
	view.Min.X, view.Max.X = field.Min.X+sv.px(buttonPadX), max(field.Max.X-sv.px(buttonPadX), field.Min.X+sv.px(buttonPadX))
	h := fieldHit{path: m.path, ed: m.ed, view: view, at: image.Pt(view.Min.X-m.offset, field.Min.Y+(field.Dy()-m.row)/2), row: m.row,
		offset: [2]int{m.offset, 0}, limit: [2]int{m.limit, 0}}
	s.commands = append(s.commands, command{op: opFill, rect: field, color: buttonFace}, command{op: opClip, rect: view})
	c.emitText(s, sv, m, it, &h, view.Intersect(in.clip))
	s.commands = append(s.commands, command{op: opUnclip})
	caption := r
	caption.Min.X = field.Max.X + sv.px(comboGap)
	s.commands = append(s.commands, m.caption.command(caption))
	s.commands = append(s.commands, sv.focusCommands(it, field)...)
	s.fields = append(s.fields, h)
	s.hits = append(s.hits, hit{path: m.path, role: it.role, rect: field, visible: field.Intersect(in.clip), reach: field.Intersect(in.reach),
		region: in.region, area: in.area})
}

// emitMultiline places a multiline field's text under its area's viewport. in is
// the placing inside that area, whose own reach decides the field's.
func (c *content) emitMultiline(s *scene, sv *solver, n *node, a *scrollNode, view image.Rectangle, in placing) {
	m, it := n.field, &s.items[n.item]
	s.rects[n.item] = view
	h := fieldHit{path: m.path, ed: m.ed, view: view, at: view.Min.Add(image.Pt(n.pos[axisX]+m.inset[axisX], n.pos[axisY]+m.inset[axisY])), row: m.row,
		offset: a.offset, limit: a.limit}
	c.emitText(s, sv, m, it, &h, in.clip)
	s.fields = append(s.fields, h)
	s.hits = append(s.hits, hit{path: m.path, role: it.role, rect: view, visible: in.clip, reach: in.reach, region: in.region, area: in.area})
}

// emitText draws the selection, the lines clip shows and the caret.
func (c *content) emitText(s *scene, sv *solver, m *fieldNode, it *item, h *fieldHit, clip image.Rectangle) {
	ed, rows := m.ed, m.ed.lines()
	from, to := ed.selection()
	marked := textIdle
	if it.focused && c.active {
		marked = textSelected
	}
	if it.focused {
		s.caret = clip // until the caret is found in it
		s.caret.Max = s.caret.Min.Add(image.Pt(1, m.row))
	}
	if clip.Empty() {
		return
	}
	first := min(max((clip.Min.Y-h.at.Y)/m.row, 0), len(rows)-1)
	last := min(max((clip.Max.Y-1-h.at.Y)/m.row, 0), len(rows)-1)
	for i := first; i <= last; i++ {
		row := rows[i]
		l, err := c.shapeLine(ed.text[row.start:row.end], sv.scale)
		if err != nil {
			sv.err = err
			return
		}
		top := h.at.Y + i*m.row
		if from < to && from <= row.end && to >= row.start {
			for _, span := range l.spans(from-row.start, to-row.start) {
				s.commands = append(s.commands, command{op: opFill, color: marked,
					rect: image.Rect(h.at.X+int(math.Round(span[0])), top, h.at.X+int(math.Round(span[1])), top+m.row)})
			}
			if to > row.end && i < len(rows)-1 {
				end := h.at.X + int(math.Round(l.width))
				s.commands = append(s.commands, command{op: opFill, color: marked, rect: image.Rect(end, top, end+sv.px(textBreak), top+m.row)})
			}
		}
		// Every line keeps the primary font's baseline, whatever it falls back to.
		at := image.Pt(h.at.X, top+int(math.Round(float64((m.ascent-l.line.Ascent).Float()))))
		s.commands = append(s.commands, command{op: opText, rect: image.Rectangle{Min: at, Max: at.Add(image.Pt(row.width+1, 2*m.row))},
			color: foreground, lines: []text.Line{l.line}})
		if it.focused && ed.caret >= row.start && ed.caret <= row.end {
			x := h.at.X + int(math.Round(l.x(ed.caret-row.start)))
			caret := image.Rect(x, top, x+sv.caretWidth(), top+m.row)
			if !caret.Intersect(clip).Empty() {
				s.caret = caret
			}
			if c.active {
				s.commands = append(s.commands, command{op: opFill, rect: caret, color: foreground})
			}
		}
	}
}

// tabSpaces is what a tab shows as.
const tabSpaces = "    "

// shapedLine is one line ready for drawing, and where its graphemes lie along
// it. Its glyphs are borrowed until the frame ends.
type shapedLine struct {
	line  text.Line
	stops []stop // in logical order
	width float64
}

// stop is one grapheme: its bytes in the line, and its extent in physical
// pixels. One that runs right to left begins at its right edge.
type stop struct {
	from, to    int
	left, right float64
	rtl         bool
}

// shapeLine shapes a line, which must hold no line break. A cluster that draws
// several graphemes as one, such as a ligature, is divided evenly among them.
func (c *content) shapeLine(line string, scale float64) (shapedLine, error) {
	// Tabs are shaped as spaces, so shown runes map back to bytes through owner,
	// the grapheme each belongs to.
	var stops []stop
	var owner []int
	var first []int // the first shown rune of each grapheme
	from := 0
	for i, to := range gotext.Graphemes(line) {
		first = append(first, len(owner))
		for _, r := range line[from:to] {
			owner = append(owner, i)
			if r == '\t' {
				owner = append(owner, i, i, i)
			}
		}
		stops = append(stops, stop{from: from, to: to, left: math.Inf(1), right: math.Inf(-1)})
		from = to
	}
	p, err := c.text.Paragraph(strings.ReplaceAll(line, "\t", tabSpaces), text.FixedOf(float32(labelSize*scale)))
	if err != nil {
		return shapedLine{}, err
	}
	out, clusters, err := c.text.Row(p)
	if err != nil {
		return shapedLine{}, err
	}
	for _, k := range clusters {
		x, width := float64(k.X.Float()), float64(k.Width.Float())
		k.Start, k.End = min(k.Start, len(owner)), min(k.End, len(owner))
		var within []int // the graphemes that start in this cluster
		for at := k.Start; at < k.End; at++ {
			if i := owner[at]; first[i] == at {
				within = append(within, i)
			}
		}
		if len(within) == 0 && k.Start < k.End {
			within = []int{owner[k.Start]} // more of a grapheme that started before
		}
		for n, i := range within {
			if k.RTL {
				n = len(within) - 1 - n
			}
			share := width / float64(len(within))
			s := &stops[i]
			s.left, s.right, s.rtl = min(s.left, x+float64(n)*share), max(s.right, x+float64(n+1)*share), k.RTL
		}
	}
	for i := range stops {
		if s := &stops[i]; s.left > s.right { // nothing was drawn for it
			s.left = 0
			if i > 0 {
				s.left = stops[i-1].right
			}
			s.right = s.left
		}
	}
	return shapedLine{line: out, stops: stops, width: float64(out.Width.Float())}, nil
}

// x is where the caret stands before the grapheme at a byte offset, or after the
// last one.
func (l *shapedLine) x(at int) float64 {
	for _, s := range l.stops {
		if at < s.to {
			if s.rtl {
				return s.right
			}
			return s.left
		}
	}
	if len(l.stops) == 0 {
		return 0
	}
	if s := l.stops[len(l.stops)-1]; s.rtl {
		return s.left
	} else {
		return s.right
	}
}

// locate is the nearest caret position to a distance along the line, and the
// start of the nearest grapheme.
func (l *shapedLine) locate(x float64) (at, grapheme int) {
	nearest := math.Inf(1)
	for _, s := range l.stops {
		away := max(s.left-x, x-s.right, 0)
		if away >= nearest {
			continue
		}
		nearest, at, grapheme = away, s.from, s.from
		if x >= (s.left+s.right)/2 != s.rtl {
			at = s.to
		}
	}
	return at, grapheme
}

// spans are the extents of the graphemes in a byte range, joined where they
// touch.
func (l *shapedLine) spans(from, to int) (spans [][2]float64) {
	for _, s := range l.stops {
		if s.from < from || s.to > to {
			continue
		}
		if last := len(spans) - 1; last >= 0 && spans[last][1] == s.left {
			spans[last][1] = s.right
		} else if last >= 0 && spans[last][0] == s.right {
			spans[last][0] = s.left
		} else {
			spans = append(spans, [2]float64{s.left, s.right})
		}
	}
	return spans
}

// textOn reports whether a layout could need text: it has a field, or a
// workspace, whose next view may have one before any layout has shown it.
func textOn(s *scene) bool {
	if len(s.fields) > 0 {
		return true
	}
	for i := range s.regions {
		if s.regions[i].workspace != nil {
			return true
		}
	}
	return false
}

// textInput is what the backend should do with text after this layout. A menu
// lets no composition begin in the field that keeps the focus under it.
func (c *content) textInput(s *scene) platform.TextInput {
	t := platform.TextInput{On: textOn(s)}
	if ctl, _ := c.editing(); ctl != nil && c.menu == nil {
		t.Target, t.Caret = c.target, s.caret
	}
	return t
}

// textZones show the text cursor over every field's editable area.
func (c *content) textZones() []platform.CursorZone {
	var zones []platform.CursorZone
	for i := range c.hits {
		h := &c.hits[i]
		if !h.role.edits() || !h.shows() {
			continue
		}
		parts := h.parts
		if parts == nil {
			parts = []image.Rectangle{h.visible}
		}
		for _, r := range parts {
			zones = append(zones, platform.CursorZone{Rect: r, Cursor: platform.CursorText})
		}
	}
	return zones
}
