package ui

import (
	"image"
	"math"
	"slices"

	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/render"
	"github.com/michaelquigley/dfx2/internal/text"
)

// Combo records a field showing items[current], with label after it, and lets
// the user choose another item from a list that drops over the window's content.
// It returns the index to use from now on and whether the user changed it. An
// item is identified by its index, so labels may repeat. An index outside items,
// such as -1 for no selection, shows a blank field and comes back unchanged. With
// no items the field is blank and inactive. An empty label leaves the caption out.
//
// Click the field, or press Enter or Space while it has focus, to open the list.
// The arrow keys, Home and End move the highlight, and Enter or Space chooses the
// highlighted item. A click chooses the item under the pointer, which is lit more
// faintly and changes nothing by itself. A bar at the left edge marks
// items[current]. The wheel scrolls. Escape, Tab, a click anywhere else and
// the window losing focus close the list without a choice, as does a change to
// items. While it is open the list takes the window's keyboard and wheel input,
// so shortcuts and other controls wait. One list can be open in a window. A
// closed combo leaves the wheel to the scroll area around it.
func (f *Frame) Combo(key, label string, current int, items []string) (int, bool) {
	f.check("Combo")
	return f.combo("Combo", key, label, comboWidth, current, items)
}

// combo records a combo whose field is width logical units wide.
func (f *Frame) combo(what, key, label string, width float64, current int, items []string) (int, bool) {
	path := f.claim(what, key)
	f.c.control(path, roleCombo, 0).seen = true
	chosen, changed := f.c.resolveCombo(path, current, items)
	n := &comboNode{width: width, choices: len(items) > 0}
	if chosen >= 0 && chosen < len(items) {
		n.preview = items[chosen]
	}
	d := f.c.drop
	f.leaf(item{role: roleCombo, key: path, name: label, value: float64(chosen), focused: f.c.focus == path,
		pressed: d != nil && d.path == path}).combo = n
	return chosen, changed
}

// Combo metrics, logical units.
const (
	comboWidth  = 200.0
	comboArrow  = 20.0 // the arrow's box, at the field's right edge
	comboGap    = 6.0  // between the field and its caption
	comboBorder = 1.0  // around the open list
	comboRows   = 8    // the most rows the list shows at once

	dropMark      = 3.0 // the selected row's bar, at its left edge
	dropMarkInset = 4.0 // above and below it
)

var (
	dropFace      = render.Mix(background, foreground, 0.1)
	dropHighlight = treeHighlight
	dropHover     = render.Mix(dropFace, foreground, 0.12)
	dropBoth      = render.Mix(dropHighlight, foreground, 0.12) // the pointer on the highlighted row
	dropBorder    = gripMark
)

// comboNode is a recorded combo or slider, kept on its leaf: a field with a
// caption after it. A slider's preview is its readout.
type comboNode struct {
	width    float64
	preview  string
	choices  bool
	position float64 // a slider's thumb, normalized

	// Solved, in physical pixels: the field's width, and the selected item and
	// the caption, each on one line.
	field             int
	selected, caption textLine
}

// solveCombo sizes the field and its caption on one line of a button's height.
func (s *solver) solveCombo(n *node, name string, room int) error {
	m := n.combo
	_, _, height, err := s.line("0") // whatever the field shows, or nothing
	if err != nil {
		return err
	}
	if m.selected, err = s.textLine(m.preview); err != nil {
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
	n.size = [2]int{min(width, room), height + 2*s.px(buttonPadY)}
	return nil
}

// fieldIn is the part of a combo's or slider's rectangle that takes the
// pointer and shows focus.
func (m *comboNode) fieldIn(r image.Rectangle) image.Rectangle {
	r.Max.X = min(r.Min.X+m.field, r.Max.X)
	return r
}

// textLine is a text kept to its first line, measured.
type textLine struct {
	lines         []text.Line
	width, height int
}

func (s *solver) textLine(value string) (t textLine, err error) {
	if value != "" {
		t.lines, t.width, t.height, err = s.line(value)
	}
	return t, err
}

// command draws the line from the left of r, centered vertically.
func (t textLine) command(r image.Rectangle) command {
	r.Min.Y += (r.Dy() - t.height) / 2
	return command{op: opText, rect: r, color: foreground, lines: t.lines}
}

func (s *solver) comboCommands(it *item, m *comboNode, r image.Rectangle) []command {
	field := m.fieldIn(r)
	arrow := field
	arrow.Min.X = max(field.Max.X-s.px(comboArrow), field.Min.X)
	inner := image.Rect(field.Min.X+s.px(buttonPadX), field.Min.Y, arrow.Min.X, field.Max.Y)
	cmds := []command{{op: opFill, rect: field, color: buttonFace}, {op: opClip, rect: inner}}
	cmds = append(cmds, m.selected.command(inner), command{op: opUnclip})
	mark := s.chevron(arrow, true)
	if !m.choices {
		for i := range mark {
			mark[i].color = gripMark
		}
	}
	cmds = append(cmds, mark...)
	caption := r
	caption.Min.X = field.Max.X + s.px(comboGap)
	cmds = append(cmds, m.caption.command(caption))
	return append(cmds, s.focusCommands(it, field)...)
}

// dropdown is a window's one open list. It opens when input says so, takes its
// items from the view in that same frame and lives until input or the view
// closes it. A choice stays here until Combo has reported or discarded it, which
// happens in the frame that consumed the choice.
type dropdown struct {
	path   string   // its combo
	items  []string // as the view supplied them when the list opened; nil until then
	marked int      // the item the view shows as selected, if it is one
	at     int      // the highlighted row
	show   bool     // bring that row into view
	chosen bool     // at is the user's choice, awaiting the view
	scroll Scroll

	// The layout of the last completed frame, in physical pixels, shared by
	// drawing and input.
	rect, view image.Rectangle // the list, and its rows' viewport
	row        int             // a row's height
	offset     int
	area       scrollHit
	widest     int // the widest item at scale
	scale      float64
}

// openDrop opens a combo's list. The view goes next, so that the list is on
// screen before more input arrives.
func (c *content) openDrop(path string) {
	c.drop, c.invoked = &dropdown{path: path, show: true}, true
}

// closeDrop closes the list, with no edit.
func (c *content) closeDrop() {
	c.cancelGesture() // a drag of its scrollbar
	c.drop = nil
}

// chooseRow commits a row and closes the list. The view goes next, even if the
// row is the one the field shows: only the view knows what is selected by now.
func (c *content) chooseRow(row int) {
	c.cancelGesture()
	c.drop.at, c.drop.chosen, c.invoked = row, true, true
}

// resolveCombo settles the list against what the view supplies: it fills a list
// that is opening, closes one whose items have changed, and delivers a choice
// made from the same items if it differs from current.
func (c *content) resolveCombo(path string, current int, items []string) (int, bool) {
	d := c.drop
	if d == nil || d.path != path {
		return current, false
	}
	if d.items == nil {
		d.items = slices.Clone(items)
		if current > 0 && current < len(items) {
			d.at = current
		}
	}
	if len(items) == 0 || !slices.Equal(d.items, items) {
		c.closeDrop()
		return current, false
	}
	d.marked = current
	if !d.chosen {
		return current, false
	}
	c.drop = nil
	return d.at, d.at != current
}

// comboKey opens the focused combo on a fresh Enter or Space, or brings it back
// into view. Either way the rest of the hold does nothing more.
func (c *content) comboKey(in platform.Input, shown, fresh bool) {
	if c.capture != "" || !fresh {
		return
	}
	c.spent = in.Key
	if shown {
		c.openDrop(c.focus)
	} else {
		c.reveal = c.focus
	}
}

// dropInput gives the open list every event, so nothing under it acts.
func (c *content) dropInput(in platform.Input) bool {
	d := c.drop
	switch in.Kind {
	case platform.PointerDown:
		if in.Button == platform.ButtonLeft {
			c.pressDrop(in)
		}
	case platform.PointerMove:
		if c.bar != nil {
			c.dragBar(in)
		}
	case platform.PointerUp:
		if in.Button == platform.ButtonLeft {
			return c.release(in)
		}
	case platform.Wheel:
		towards, notches, ok := wheelMovement(in)
		if ok && c.capture == "" && towards == axisY && in.Modifiers&(platform.ModControl|platform.ModAlt) == 0 {
			c.scrollNotches(&d.area, axisY, notches)
		}
	case platform.KeyDown:
		c.dropKey(in)
	case platform.KeyUp:
		return c.keyUp(in)
	case platform.FocusGained:
		c.active = true
	case platform.FocusLost:
		c.drop = nil
		c.lostFocus()
	case platform.CaptureLost:
		c.cancelGesture()
	}
	return true
}

// pressDrop chooses the row under the pointer, or scrolls. A press outside the
// list closes it and is spent on that: it starts nothing on what lies there, so
// its release ends nothing.
func (c *content) pressDrop(in platform.Input) {
	d := c.drop
	c.presses = [2]rowPress{} // no part of a double-click on a tree underneath
	c.cancelGesture()
	c.releaseCapture = false // this press owns any native capture now
	at := c.pixel(in.X, in.Y)
	switch {
	case !at.In(d.rect):
		c.closeDrop()
	case at.In(d.view):
		if row := d.rowAt(at); row >= 0 {
			c.chooseRow(row)
		}
	default:
		c.pressAreaBar(&d.area, in)
	}
}

// rowAt is the item whose row shows at a pixel, or -1. A click there chooses it.
func (d *dropdown) rowAt(p image.Point) int {
	if p.In(d.view) {
		if row := (p.Y - d.view.Min.Y + d.offset) / d.row; row < len(d.items) {
			return row
		}
	}
	return -1
}

// rowRect is an item's row, which can reach outside the viewport.
func (d *dropdown) rowRect(i int) image.Rectangle {
	top := d.view.Min.Y + i*d.row - d.offset
	return image.Rect(d.view.Min.X, top, d.view.Max.X, top+d.row)
}

// shown returns the items whose rows show, from first up to end.
func (d *dropdown) shown() (first, end int) {
	return d.offset / d.row, min((d.offset+d.view.Dy()+d.row-1)/d.row, len(d.items))
}

// zones has the backend report the pointer as it moves from row to row. They
// take the place of every other zone while the list is open: a press on a gutter
// would only close the list.
func (d *dropdown) zones() []platform.CursorZone {
	var zones []platform.CursorZone
	for i, end := d.shown(); i < end; i++ {
		zones = append(zones, platform.CursorZone{Rect: d.rowRect(i).Intersect(d.view), Hover: true})
	}
	return zones
}

// dropKey moves the highlight, commits it or closes the list. Every other key
// does nothing.
func (c *content) dropKey(in platform.Input) {
	d := c.drop
	fresh := !in.Repeat
	if in.Key == platform.KeySpace {
		fresh = fresh && !c.spaceDown
		c.spaceDown = true
	}
	if in.Key == platform.KeyTab {
		c.closeDrop()
		c.tabTo(c.tabTarget(in.Modifiers&platform.ModShift != 0))
		return
	}
	if in.Modifiers != 0 {
		return
	}
	last := len(d.items) - 1
	switch in.Key {
	case platform.KeyArrowUp:
		d.at, d.show = max(d.at-1, 0), true
	case platform.KeyArrowDown:
		d.at, d.show = min(d.at+1, last), true
	case platform.KeyHome:
		d.at, d.show = 0, true
	case platform.KeyEnd:
		d.at, d.show = last, true
	case platform.KeyEnter, platform.KeySpace:
		if fresh {
			c.spent = in.Key
			c.chooseRow(d.at)
		}
	case platform.KeyEscape:
		c.spent = in.Key
		c.closeDrop()
	}
}

// emitDrop places the open list against its laid-out field and draws it over
// everything else. A field that no longer shows closes it.
func (c *content) emitDrop(s *scene, sv *solver, surface image.Rectangle) error {
	d := c.drop
	if d == nil {
		return nil
	}
	at := slices.IndexFunc(s.hits, func(h hit) bool { return h.path == d.path })
	if at < 0 || s.hits[at].visible.Empty() {
		c.closeDrop()
		return nil
	}
	if err := sv.solveDrop(d, s.hits[at].rect, surface); err != nil {
		return err
	}
	border := max(sv.px(comboBorder), 1)
	s.commands = append(s.commands, command{op: opClip, rect: d.rect}, command{op: opFill, rect: d.rect, color: dropFace},
		command{op: opClip, rect: d.view})
	// The pointer is looked up in this layout, so scrolling moves the light to
	// the row that arrives under it.
	hovered := -1
	if c.bar == nil {
		hovered = d.rowAt(platform.Pixel(c.pointer[0], c.pointer[1], sv.scale))
	}
	for i, end := d.shown(); i < end; i++ {
		r := d.rowRect(i)
		switch {
		case i == d.at && i == hovered:
			s.commands = append(s.commands, command{op: opFill, rect: r, color: dropBoth})
		case i == d.at:
			s.commands = append(s.commands, command{op: opFill, rect: r, color: dropHighlight})
		case i == hovered:
			s.commands = append(s.commands, command{op: opFill, rect: r, color: dropHover})
		}
		if i == d.marked {
			mark, inset := r, sv.px(dropMarkInset)
			mark.Max.X, mark.Min.Y, mark.Max.Y = r.Min.X+max(sv.px(dropMark), 1), r.Min.Y+inset, r.Max.Y-inset
			s.commands = append(s.commands, command{op: opFill, rect: mark, color: accent})
		}
		label, err := sv.textLine(d.items[i])
		if err != nil {
			return err
		}
		r.Min.X = d.rect.Min.X + sv.px(buttonPadX) // in line with the field's
		s.commands = append(s.commands, label.command(r))
	}
	s.commands = append(s.commands, command{op: opUnclip})
	s.commands = append(s.commands, c.barCommands(sv, &d.area)...)
	s.commands = append(s.commands, stroke(d.rect, border, dropBorder)...)
	s.commands = append(s.commands, command{op: opUnclip})
	return nil
}

// solveDrop sizes and places the list: below the field unless it does not fit
// there and there is more room above, at least as wide as the field and inside
// the window. What does not fit scrolls.
func (s *solver) solveDrop(d *dropdown, field, surface image.Rectangle) error {
	if d.scale != s.scale { // measured once for the items of one opening
		d.widest, d.scale = 0, s.scale
		for _, item := range d.items {
			_, width, _, err := s.line(item)
			if err != nil {
				return err
			}
			d.widest = max(d.widest, width)
		}
	}
	border := max(s.px(comboBorder), 1)
	d.row = max(s.px(treeRowHeight), 1)
	rows := len(d.items) * d.row
	height := min(rows, comboRows*d.row) + 2*border
	top, room := field.Max.Y, surface.Max.Y-field.Max.Y
	if above := field.Min.Y - surface.Min.Y; height > room && above > room {
		height = min(height, above)
		top = field.Min.Y - height
	}
	height = max(min(height, surface.Max.Y-top), 0)
	view := max(height-2*border, 0)
	lane := 0
	if rows > view {
		lane = s.px(scrollLane)
	}
	width := min(max(field.Dx(), d.widest+2*s.px(buttonPadX)+2*border+lane), surface.Dx())
	left := max(min(field.Min.X, surface.Max.X-width), surface.Min.X)
	d.rect = image.Rect(left, top, left+width, top+height)
	d.view = image.Rectangle{Min: d.rect.Min.Add(image.Pt(border, border))}
	d.view.Max = d.view.Min.Add(image.Pt(max(width-2*border-lane, 0), view))

	limit := max(rows-view, 0)
	d.offset = min(max(int(math.Round(d.scroll.Y*s.scale)), 0), limit)
	if d.show {
		d.show = false
		// What shows least movement; a row taller than the list shows its start.
		offset := min(max(d.offset, (d.at+1)*d.row-view), d.at*d.row)
		if offset != d.offset {
			d.offset, d.scroll.Y = offset, float64(offset)/s.scale
		}
	}
	d.area = s.listArea(d.path, &d.scroll, d.rect, d.view, d.offset, limit)
	return nil
}

// listArea is the scroll area of an open list, whose bar lies beside its view.
func (s *solver) listArea(path string, pos *Scroll, rect, view image.Rectangle, offset, limit int) scrollHit {
	area := &scrollNode{view: [2]int{view.Dx(), view.Dy()}, limit: [2]int{0, limit}, offset: [2]int{0, offset}}
	h := scrollHit{path: path, pos: pos, visible: rect, view: area.view, limit: area.limit, parent: -1}
	h.bars[axisY] = s.bar(area, axisY, view)
	h.bars[axisY].visible = h.bars[axisY].track.Intersect(rect)
	return h
}
