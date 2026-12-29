package ui

import (
	"fmt"
	"image"
	"math"

	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/render"
)

// MenuBar is a window's row of menus; see Window.SetMenuBar. The application owns
// the bar, its menus and their items, keeps the pointers and may change them on
// the UI thread. The framework reads them as they stand and writes nothing.
type MenuBar struct {
	Menus []*Menu
}

// Menu is a heading on the bar, or a submenu, and the rows it opens.
//
// To add, remove or rebind rows while the menu may be open, assign Items a fresh
// slice with its own storage and call Window.Invalidate if nothing else asks for
// a frame. That closes the menu's list, and any choice under way does nothing,
// even if the labels are the same. Rows changed in place are not noticed.
type Menu struct {
	Label string
	Items []MenuItem
}

// MenuItem is one row. Exactly one of Action, Handler, Submenu and Separator
// says what kind; anything else panics when the menu opens.
//
//   - Action names an action registered with the window or an action region. The
//     row finds it as a shortcut would, from the active region outward to the
//     window's actions, by ID instead of by key: the first enabled one supplies
//     the handler and the key shown beside the label. With none the row is
//     disabled.
//   - Handler is a command of the menu's own, with no shortcut to show. Enabled,
//     when set, says whether it may run now; an Action has its own and takes none
//     here.
//   - Submenu opens beside the row, under its own Label. Menus must not contain
//     themselves.
//   - Separator is a thin line.
//
// Checked, when set, puts a checkmark beside a command. It reports the
// application's value, which only the command's handler changes. Enabled and
// Checked are asked on the UI thread and should only read state.
type MenuItem struct {
	Label     string
	Action    string
	Handler   func()
	Enabled   func() bool
	Checked   func() bool
	Submenu   *Menu
	Separator bool
}

func (it *MenuItem) check(menu *Menu) {
	kinds := 0
	for _, is := range []bool{it.Action != "", it.Handler != nil, it.Submenu != nil, it.Separator} {
		if is {
			kinds++
		}
	}
	if kinds != 1 {
		panic(fmt.Sprintf("dfx2 ui: menu %q item %q needs exactly one of Action, Handler, Submenu and Separator", menu.Label, it.Label))
	}
	if it.Action != "" && it.Enabled != nil {
		panic(fmt.Sprintf("dfx2 ui: menu %q item %q names an action, which has its own Enabled", menu.Label, it.Label))
	}
}

// Menu metrics, logical units. Rows are a combo list's.
const (
	menuBarHeight = 24.0
	menuBarInset  = 4.0  // before the first heading
	menuPadX      = 10.0 // beside a heading's label
	menuRule      = 9.0  // a separator's row
	menuMark      = 24.0 // the checkmarks' column
	menuCheck     = 10.0 // a checkmark's box, centered in it
	menuHintGap   = 28.0 // between a label and its shortcut
	menuArrow     = 20.0 // the submenu arrows' column
)

var (
	menuFace  = regionFace
	menuOpen  = dropHover                             // the heading or row whose list is open
	menuMuted = render.Mix(dropFace, foreground, 0.4) // a command that cannot run
	menuHint  = render.Mix(dropFace, foreground, 0.65)
)

// keyMenu enters and leaves the bar. Backends deliver it only as a chord.
var keyMenu = platform.Chord{Key: platform.KeyF1 + 9}

// menuSpot is a place in the open menus. Level is an open list's index with at
// its row, or -1 for none; onBar with at a heading's index; or offMenu.
type menuSpot struct{ level, at int }

const onBar, offMenu = -1, -2

// menuState is a window's menu while it takes the window's input. An event that
// changes it ends the frame's input, so later events meet the lists on screen.
type menuState struct {
	heading int // the active heading
	menu    *Menu
	open    []*menuList // from the heading's outward; none while only the bar is active
	target  menuSpot    // the one row or heading that keys act on; never offMenu
	keyed   bool        // a key put it there

	over  menuSpot // what the pointer was over when last looked up
	armed bool     // a left press in the menus is held, and its release can choose
	under menuSpot // a row that a list put under that press; its release does not choose it
}

// menuList is one open list.
type menuList struct {
	menu  *Menu
	items []MenuItem // as they were when it opened
	child int        // the row whose submenu is open next, or -1
	fresh bool       // not on screen yet
	show  bool       // bring the target into view
	pos   Scroll

	// The layout of the last completed frame, in physical pixels, shared by
	// drawing and input.
	rect, view image.Rectangle
	tops       []int // each row's top within the rows, then their full height
	offset     int
	area       scrollHit
}

// current reports whether the menu still has the rows that were opened.
func (l *menuList) current() bool {
	now := l.menu.Items
	return len(now) == len(l.items) && (len(now) == 0 || &now[0] == &l.items[0])
}

func (l *menuList) rowRect(i int) image.Rectangle {
	top := l.view.Min.Y - l.offset
	return image.Rect(l.view.Min.X, top+l.tops[i], l.view.Max.X, top+l.tops[i+1])
}

// headingHit is a heading in the last completed layout.
type headingHit struct {
	menu          *Menu
	rect, visible image.Rectangle
}

func (c *content) hasMenus() bool { return c.menuBar != nil && len(c.menuBar.Menus) > 0 }

// menuCommand finds what an item runs, and the shortcut to show for it. run is
// nil if it cannot run now.
func (c *content) menuCommand(it *MenuItem, hits []hit, regions []regionHit) (run func(), keys string) {
	if it.Handler != nil {
		if it.Enabled == nil || it.Enabled() {
			run = it.Handler
		}
		return run, ""
	}
	var registries []*ActionRegistry
	for _, r := range c.route(hits, regions) {
		registries = append(registries, regions[r].actions)
	}
	for _, actions := range append(registries, c.fallback) {
		a := actions.named(it.Action)
		if a == nil {
			continue
		}
		if a.enabled() {
			return a.Handler, a.Keys
		}
		if keys == "" {
			keys = a.Keys
		}
	}
	return nil, keys
}

// selectable reports whether a row can be highlighted: a submenu, or a command
// that can run now.
func (c *content) selectable(it *MenuItem) bool {
	if it.Separator || it.Submenu != nil {
		return !it.Separator
	}
	run, _ := c.menuCommand(it, c.hits, c.regions)
	return run != nil
}

// openHeading makes a heading active and opens its list. keys highlights the
// first row that can be.
func (c *content) openHeading(i int, keys bool) {
	m := c.menu
	if m == nil {
		c.cancelGesture()
		m = &menuState{over: menuSpot{offMenu, 0}, under: menuSpot{offMenu, 0}}
		c.menu = m
	}
	m.heading, m.menu, m.open = i, c.menuBar.Menus[i], nil
	c.openList(m.menu, keys)
	if !keys {
		m.target = menuSpot{0, -1}
	}
}

// openList opens a menu beyond the lists already open.
func (c *content) openList(menu *Menu, keys bool) {
	m := c.menu
	for i := range menu.Items {
		menu.Items[i].check(menu)
	}
	m.open = append(m.open, &menuList{menu: menu, items: menu.Items, child: -1, fresh: true})
	if keys {
		m.target = menuSpot{len(m.open) - 1, -1}
		c.stepMenu(-1, 1)
	}
	c.invoked = true
}

// openSubmenu shows the submenu of a list's row beside it, in place of any other.
func (c *content) openSubmenu(level, row int, keys bool) {
	m := c.menu
	l := m.open[level]
	if l.child != row {
		m.cut(level + 1)
		l.child = row
		c.openList(l.items[row].Submenu, keys)
	} else if keys {
		m.cut(level + 2)
		m.target = menuSpot{level + 1, -1}
		c.stepMenu(-1, 1)
	}
}

// cut closes the lists from level on. A target in one of them moves back to the
// row or heading that opened it.
func (m *menuState) cut(level int) {
	if level >= len(m.open) {
		return
	}
	m.open = m.open[:level]
	back := menuSpot{onBar, m.heading}
	if level > 0 {
		back = menuSpot{level - 1, m.open[level-1].child}
		m.open[level-1].child = -1
	}
	if m.target.level >= level {
		m.target = back
	}
}

// closeMenu leaves the menus, choosing nothing.
func (c *content) closeMenu() {
	if c.menu != nil {
		c.cancelGesture() // a drag of a list's scrollbar
		c.menu, c.invoked = nil, true
	}
}

// checkMenu closes the lists whose rows the application has replaced since they
// opened, and drops any choice under way. It reports whether the menu stays.
func (c *content) checkMenu() bool {
	m := c.menu
	if !c.hasMenus() || m.heading >= len(c.menuBar.Menus) || c.menuBar.Menus[m.heading] != m.menu {
		c.closeMenu()
		return false
	}
	for i, l := range m.open {
		if l.current() {
			continue
		}
		if i == 0 {
			c.closeMenu()
			return false
		}
		c.cancelGesture()
		m.armed = false
		m.cut(i)
		break
	}
	return true
}

// spotAt finds a pixel in the last completed layout. The deepest list is on top.
func (c *content) spotAt(p image.Point) menuSpot {
	for level := len(c.menu.open) - 1; level >= 0; level-- {
		l := c.menu.open[level]
		if !p.In(l.rect) {
			continue
		}
		if p.In(l.view) {
			for i := range l.items {
				if p.In(l.rowRect(i)) {
					return menuSpot{level, i}
				}
			}
		}
		return menuSpot{level, -1}
	}
	if i := c.headingAt(p); i >= 0 {
		return menuSpot{onBar, i}
	}
	return menuSpot{offMenu, 0}
}

func (c *content) headingAt(p image.Point) int {
	for i, h := range c.headings {
		if p.In(h.visible) && i < len(c.menuBar.Menus) && c.menuBar.Menus[i] == h.menu {
			return i
		}
	}
	return -1
}

// pressHeading opens the menu whose heading is pressed while no menu is active.
func (c *content) pressHeading(in platform.Input) bool {
	if !c.hasMenus() {
		return false
	}
	i := c.headingAt(c.pixel(in.X, in.Y))
	if i < 0 {
		return false
	}
	c.presses = [2]rowPress{} // no part of a double-click on a tree
	c.openHeading(i, false)
	c.releaseCapture = false // this press owns any native capture now
	c.menu.armed = true
	return true
}

// menuInput gives the active menu every event, so nothing under it acts.
func (c *content) menuInput(in platform.Input) bool {
	m := c.menu
	switch in.Kind {
	case platform.PointerDown:
		if in.Button == platform.ButtonLeft {
			c.pressMenu(in)
		}
	case platform.PointerMove:
		if c.bar != nil {
			c.dragBar(in)
			break
		}
		spot := c.spotAt(c.pixel(in.X, in.Y))
		if spot == m.over {
			break
		}
		m.over = spot
		if !in.Refreshed || !m.keyed {
			c.enterMenu(spot)
		}
	case platform.PointerUp:
		if in.Button == platform.ButtonLeft {
			return c.releaseMenu(in)
		}
	case platform.Wheel:
		towards, notches, ok := wheelMovement(in)
		if spot := c.spotAt(c.pixel(in.X, in.Y)); ok && spot.level >= 0 && c.bar == nil && towards == axisY &&
			in.Modifiers&(platform.ModControl|platform.ModAlt) == 0 && c.scrollNotches(&m.open[spot.level].area, axisY, notches) {
			c.invoked = true
		}
	case platform.KeyDown:
		c.menuKey(in)
	case platform.KeyUp:
		return c.keyUp(in)
	case platform.FocusGained:
		c.active = true
	case platform.FocusLost:
		c.closeMenu()
		c.lostFocus()
	case platform.CaptureLost:
		m.armed = false
		c.cancelGesture()
	}
	return true
}

// enterMenu moves the target to what the pointer has just come onto. What cannot
// be chosen leaves it where it was. Lists beyond the row stay open until the
// pointer comes to another submenu.
func (c *content) enterMenu(spot menuSpot) {
	m := c.menu
	m.under = menuSpot{offMenu, 0}
	switch {
	case spot.level == onBar && len(m.open) == 0:
		m.heading, m.menu, m.target = spot.at, c.menuBar.Menus[spot.at], spot
	case spot.level == onBar:
		if spot.at == m.heading {
			return
		}
		c.openHeading(spot.at, false)
	case spot.level >= 0 && spot.at >= 0 && c.selectable(&m.open[spot.level].items[spot.at]):
		m.target = spot
		if m.open[spot.level].items[spot.at].Submenu != nil {
			c.openSubmenu(spot.level, spot.at, false)
		}
	default:
		return
	}
	m.keyed = false
}

// pressMenu opens or closes a heading, starts a choice or scrolls. A press
// outside closes the menus and is spent on that.
func (c *content) pressMenu(in platform.Input) {
	m := c.menu
	c.presses = [2]rowPress{}
	c.cancelGesture()
	c.releaseCapture = false // this press owns any native capture now
	spot := c.spotAt(c.pixel(in.X, in.Y))
	m.over = spot
	switch {
	case spot.level == offMenu, spot.level == onBar && len(m.open) > 0 && spot.at == m.heading:
		c.closeMenu()
		return
	case spot.level == onBar:
		c.openHeading(spot.at, false)
		m.keyed = false
	case spot.at < 0:
		c.pressAreaBar(&m.open[spot.level].area, in)
		c.invoked = true
		return
	default:
		c.enterMenu(spot)
	}
	m.armed = true
}

// releaseMenu chooses the command under the release, if the press was the menu's
// and the row did not merely open under it.
func (c *content) releaseMenu(in platform.Input) bool {
	m := c.menu
	if c.bar != nil {
		return c.release(in)
	}
	if !m.armed {
		return true
	}
	m.armed = false
	spot := c.spotAt(c.pixel(in.X, in.Y))
	if spot != m.over { // movement only the release reported
		m.over = spot
		c.enterMenu(spot)
	}
	if spot.level < 0 || spot.at < 0 || spot == m.under || spot.level >= len(m.open) {
		return true
	}
	if it := &m.open[spot.level].items[spot.at]; !it.Separator && it.Submenu == nil {
		c.chooseMenu(it)
	}
	return true
}

// chooseMenu closes the menus and runs a command, if it can run now. Opening the
// menu gave the view a frame, so no earlier edit is still unseen.
func (c *content) chooseMenu(it *MenuItem) {
	run, _ := c.menuCommand(it, c.hits, c.regions)
	if run == nil {
		return
	}
	c.closeMenu()
	run()
}

// spendMenuKey keeps the rest of a key's hold from whatever has focus once the
// menu has closed. Space gives text too, before or after its key event.
func (c *content) spendMenuKey(key platform.Key) {
	c.spent = key
	if key == platform.KeySpace {
		c.spaceDown, c.spaceText = true, true
	}
}

// menuKey moves the target, chooses it or closes a level. Every other key does
// nothing.
func (c *content) menuKey(in platform.Input) {
	m := c.menu
	fresh := !in.Repeat
	if in.Key == platform.KeySpace {
		fresh = fresh && !c.spaceDown
		c.spaceDown, c.spaceText = true, true
	}
	if in.Chord == keyMenu {
		if fresh {
			c.closeMenu()
		}
		return
	}
	if in.Modifiers != 0 {
		return
	}
	c.cancelGesture() // a key ends a drag of a list's scrollbar
	level, at := m.target.level, m.target.at
	switch in.Key {
	case platform.KeyArrowLeft:
		if level > 0 {
			m.cut(level)
			c.keyTarget()
		} else {
			c.nextHeading(-1)
		}
	case platform.KeyArrowRight:
		if level >= 0 && at >= 0 && m.open[level].items[at].Submenu != nil {
			c.openSubmenu(level, at, true)
			c.keyTarget()
		} else {
			c.nextHeading(1)
		}
	case platform.KeyArrowDown:
		if level == onBar {
			c.openHeading(m.heading, true)
			c.keyTarget()
		} else {
			c.stepMenu(at, 1)
		}
	case platform.KeyArrowUp:
		if level >= 0 {
			c.stepMenu(max(at, 0), -1)
		}
	case platform.KeyHome, platform.KeyEnd:
		if level >= 0 && in.Key == platform.KeyHome {
			c.stepMenu(-1, 1)
		} else if level >= 0 {
			c.stepMenu(0, -1)
		}
	case platform.KeyEscape:
		if !fresh {
			return
		}
		c.spendMenuKey(in.Key)
		m.armed = false
		if len(m.open) == 0 {
			c.closeMenu()
			return
		}
		m.cut(len(m.open) - 1)
		c.keyTarget()
	case platform.KeyEnter, platform.KeySpace:
		if fresh {
			c.activateMenu(in.Key)
		}
	}
}

// activateMenu opens or chooses the target. One scrolled wholly out of sight is
// only brought back.
func (c *content) activateMenu(key platform.Key) {
	m := c.menu
	level, at := m.target.level, m.target.at
	if level == onBar {
		if key == platform.KeyEnter {
			c.openHeading(m.heading, true)
			c.keyTarget()
		}
		return
	}
	if at < 0 {
		return
	}
	l := m.open[level]
	it := &l.items[at]
	if l.rowRect(at).Intersect(l.view).Empty() {
		c.keyTarget()
		return
	}
	if it.Submenu != nil {
		c.openSubmenu(level, at, true)
		c.keyTarget()
		return
	}
	c.spendMenuKey(key)
	c.chooseMenu(it)
}

// keyTarget marks a target a key has moved, and has layout bring it into view.
func (c *content) keyTarget() {
	m := c.menu
	m.keyed, c.invoked = true, true
	if m.target.level >= 0 {
		m.open[m.target.level].show = true
	}
}

// stepMenu moves the target within its list to the next row that can be chosen
// after from, wrapping. Lists beyond it close.
func (c *content) stepMenu(from, by int) {
	m := c.menu
	level := m.target.level
	l := m.open[level]
	m.cut(level + 1)
	for n := 1; n <= len(l.items); n++ {
		i := ((from+n*by)%len(l.items) + len(l.items)) % len(l.items)
		if c.selectable(&l.items[i]) {
			m.target.at = i
			break
		}
	}
	c.keyTarget()
}

// nextHeading moves along the bar, wrapping, and opens the list there if one was
// open.
func (c *content) nextHeading(by int) {
	m := c.menu
	n := len(c.menuBar.Menus)
	to := (m.heading + by + n) % n
	if len(m.open) > 0 {
		c.openHeading(to, true)
	} else {
		m.heading, m.menu, m.target = to, c.menuBar.Menus[to], menuSpot{onBar, to}
	}
	c.keyTarget()
}

// enterBar is F10 while no menu is active: a fresh one highlights the first
// heading. A drag in progress keeps the input.
func (c *content) enterBar(in platform.Input) {
	if in.Repeat || c.capture != "" {
		return
	}
	c.cancelGesture()
	c.menu = &menuState{menu: c.menuBar.Menus[0], target: menuSpot{onBar, 0}, keyed: true, over: menuSpot{offMenu, 0}, under: menuSpot{offMenu, 0}}
	c.invoked = true
}

// menuHeight is what the bar takes from the top of the surface.
func (s *solver) menuHeight(height int) int {
	if !s.c.hasMenus() {
		return 0
	}
	return min(s.px(menuBarHeight), height)
}

// emitMenus draws the bar, then the open lists in order over everything else.
// room is the surface below the bar.
func (c *content) emitMenus(s *scene, sv *solver, room image.Rectangle) error {
	if c.menu != nil {
		c.checkMenu() // the view, or a handler, may have replaced rows
	}
	if !c.hasMenus() {
		return nil
	}
	m := c.menu
	bar := image.Rect(0, 0, room.Max.X, room.Min.Y)
	s.commands = append(s.commands, command{op: opClip, rect: bar}, command{op: opFill, rect: bar, color: menuFace})
	x := sv.px(menuBarInset)
	for i, menu := range c.menuBar.Menus {
		if menu == nil {
			panic(fmt.Sprintf("dfx2 ui: menu bar heading %d is nil", i))
		}
		label, err := sv.textLine(menu.Label)
		if err != nil {
			return err
		}
		r := image.Rect(x, bar.Min.Y, x+label.width+2*sv.px(menuPadX), bar.Max.Y)
		x = r.Max.X
		s.headings = append(s.headings, headingHit{menu: menu, rect: r, visible: r.Intersect(bar)})
		if m != nil && i == m.heading {
			color := menuOpen
			if m.target.level == onBar {
				color = dropHighlight
			}
			s.commands = append(s.commands, command{op: opFill, rect: r, color: color})
		}
		r.Min.X += sv.px(menuPadX)
		s.commands = append(s.commands, label.command(r))
	}
	s.commands = append(s.commands, command{op: opUnclip})
	if m == nil {
		return nil
	}
	for level := range m.open {
		if err := c.emitMenuList(s, sv, level, room); err != nil {
			return err
		}
	}
	return nil
}

// menuRow is a row's text, measured.
type menuRow struct {
	label, hint textLine
	muted       bool
}

func (c *content) emitMenuList(s *scene, sv *solver, level int, room image.Rectangle) error {
	m := c.menu
	l := m.open[level]
	rows := make([]menuRow, len(l.items))
	widest, hints := 0, 0
	for i := range l.items {
		it, row := &l.items[i], &rows[i]
		if it.Separator {
			continue
		}
		name, keys := it.Label, ""
		if it.Submenu != nil {
			name = it.Submenu.Label
		} else {
			var run func()
			run, keys = c.menuCommand(it, s.hits, s.regions)
			row.muted = run == nil
		}
		var err error
		if row.label, err = sv.textLine(name); err != nil {
			return err
		}
		if row.hint, err = sv.textLine(keys); err != nil {
			return err
		}
		widest = max(widest, row.label.width)
		if keys != "" {
			hints = max(hints, sv.px(menuHintGap)+row.hint.width)
		}
	}
	sv.placeMenu(c, s, level, sv.px(menuMark)+widest+hints+sv.px(menuArrow), room)

	s.commands = append(s.commands, command{op: opClip, rect: l.rect}, command{op: opFill, rect: l.rect, color: dropFace},
		command{op: opClip, rect: l.view})
	for i := range l.items {
		r := l.rowRect(i)
		if r.Intersect(l.view).Empty() {
			continue
		}
		it, row := &l.items[i], &rows[i]
		if it.Separator {
			rule := max(sv.px(1), 1)
			y := (r.Min.Y + r.Max.Y - rule) / 2
			s.commands = append(s.commands, command{op: opFill, rect: image.Rect(r.Min.X, y, r.Max.X, y+rule), color: scrollColor})
			continue
		}
		color, hint := foreground, menuHint
		if row.muted {
			color, hint = menuMuted, menuMuted
		}
		if m.target == (menuSpot{level, i}) {
			s.commands = append(s.commands, command{op: opFill, rect: r, color: dropHighlight})
		} else if l.child == i {
			s.commands = append(s.commands, command{op: opFill, rect: r, color: menuOpen})
		}
		mark, arrow := r, r
		mark.Max.X, arrow.Min.X = r.Min.X+sv.px(menuMark), r.Max.X-sv.px(menuArrow)
		if it.Submenu != nil {
			s.commands = append(s.commands, sv.chevron(arrow, false)...)
		} else if it.Checked != nil && it.Checked() {
			s.commands = append(s.commands, sv.checkmark(mark, color)...)
		}
		text := image.Rect(mark.Max.X, r.Min.Y, arrow.Min.X, r.Max.Y)
		if row.hint.lines != nil {
			at := text
			at.Min.X = arrow.Min.X - row.hint.width
			cmd := row.hint.command(at)
			cmd.color = hint
			s.commands = append(s.commands, cmd)
			text.Max.X = at.Min.X - sv.px(menuPadX)
		}
		if !text.Empty() {
			cmd := row.label.command(text)
			cmd.color = color
			s.commands = append(s.commands, command{op: opClip, rect: text}, cmd, command{op: opUnclip})
		}
	}
	s.commands = append(s.commands, command{op: opUnclip})
	s.commands = append(s.commands, c.barCommands(sv, &l.area)...)
	s.commands = append(s.commands, stroke(l.rect, max(sv.px(comboBorder), 1), dropBorder)...)
	s.commands = append(s.commands, command{op: opUnclip})
	return nil
}

func (s *solver) checkmark(box image.Rectangle, color render.Color) []command {
	size := menuCheck * s.scale
	x, y := float64(box.Min.X+box.Max.X)/2-size/2, float64(box.Min.Y+box.Max.Y)/2-size/2
	line := func(x0, y0, x1, y1 float64) command {
		return command{op: opLine, x0: float32(x + x0*size), y0: float32(y + y0*size), x1: float32(x + x1*size), y1: float32(y + y1*size),
			w: float32(checkboxStroke * 1.2 * s.scale), color: color}
	}
	return []command{line(0, 0.5, 0.35, 0.85), line(0.35, 0.85, 1, 0.15)}
}

// placeMenu sizes and places an open list whose columns take width. The first is
// below its heading. A submenu is level with its row, to the right if it fits
// there, or else to the left if it fits there. Each is then moved into room,
// whose whole height it may use, and scrolls what is left over.
func (s *solver) placeMenu(c *content, sc *scene, level, width int, room image.Rectangle) {
	m := c.menu
	l := m.open[level]
	l.tops = append(l.tops[:0], 0)
	rows := 0
	for i := range l.items {
		height := treeRowHeight
		if l.items[i].Separator {
			height = menuRule
		}
		rows += max(s.px(height), 1)
		l.tops = append(l.tops, rows)
	}
	border := max(s.px(comboBorder), 1)
	height := min(rows+2*border, room.Dy())
	view := max(height-2*border, 0)
	lane := 0
	if rows > view {
		lane = s.px(scrollLane)
	}
	width = min(width+2*border+lane, room.Dx())

	at := image.Pt(sc.headings[m.heading].rect.Min.X, room.Min.Y)
	if level > 0 {
		parent := m.open[level-1]
		at = image.Pt(parent.rect.Max.X-border, parent.rowRect(parent.child).Min.Y-border)
		if left := parent.rect.Min.X + border - width; at.X+width > room.Max.X && left >= room.Min.X {
			at.X = left
		}
	}
	at.X = max(min(at.X, room.Max.X-width), room.Min.X)
	at.Y = max(min(at.Y, room.Max.Y-height), room.Min.Y)
	l.rect = image.Rectangle{Min: at, Max: at.Add(image.Pt(width, height))}
	l.view = image.Rectangle{Min: at.Add(image.Pt(border, border))}
	l.view.Max = l.view.Min.Add(image.Pt(max(width-2*border-lane, 0), view))

	limit := max(rows-view, 0)
	l.offset = min(max(int(math.Round(l.pos.Y*s.scale)), 0), limit)
	if row := m.target.at; l.show && m.target.level == level && row >= 0 {
		if offset := min(max(l.offset, l.tops[row+1]-view), l.tops[row]); offset != l.offset {
			l.offset, l.pos.Y = offset, float64(offset)/s.scale
		}
	}
	l.show = false
	l.area = s.listArea(menuPath(level), &l.pos, l.rect, l.view, l.offset, limit)
}

// menuPath names a list's scroll area while its bar is dragged. No control's
// gesture can be in progress then, and the open lists are looked up first.
func menuPath(level int) string { return fmt.Sprintf("menu %d", level) }

// settleMenu looks the pointer up in the layout just completed. What a list put
// under it was not entered: the target stays, and if the press is still held its
// release there chooses nothing.
func (c *content) settleMenu() {
	m := c.menu
	m.over = c.spotAt(c.pixel(c.pointer[0], c.pointer[1]))
	for level, l := range m.open {
		if l.fresh && m.armed && level == m.over.level {
			m.under = m.over
		}
		l.fresh = false
	}
}

// menuZones has the backend report the pointer as it moves among rows and
// headings, the lists on top first. They take the place of every other zone.
func (c *content) menuZones() []platform.CursorZone {
	var zones []platform.CursorZone
	add := func(r image.Rectangle) {
		if !r.Empty() {
			zones = append(zones, platform.CursorZone{Rect: r, Hover: true})
		}
	}
	for level := len(c.menu.open) - 1; level >= 0; level-- {
		l := c.menu.open[level]
		for i := range l.items {
			add(l.rowRect(i).Intersect(l.view))
		}
		add(l.rect) // its border and scrollbar hide what lies beneath
	}
	for _, h := range c.headings {
		add(h.visible)
	}
	return zones
}
