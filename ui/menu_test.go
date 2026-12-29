package ui

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/internal/platform"
)

// menus attaches a bar as SetMenuBar does, without a window around the content.
func (b *bench) menus(menus ...*Menu) *MenuBar {
	b.c.closeMenu()
	b.c.menuBar = &MenuBar{Menus: menus}
	b.frame()
	return b.c.menuBar
}

// says is a direct command that records its label.
func (b *bench) says(label string) MenuItem {
	return MenuItem{Label: label, Handler: func() { b.commands = append(b.commands, label) }}
}

func (b *bench) saying(labels ...string) (items []MenuItem) {
	for _, label := range labels {
		items = append(items, b.says(label))
	}
	return items
}

func (b *bench) logical(p image.Point) (x, y float64) {
	return (float64(p.X) + 0.5) / b.scale, (float64(p.Y) + 0.5) / b.scale
}

func middle(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }

func (b *bench) heading(i int) (x, y float64) { return b.logical(middle(b.c.headings[i].visible)) }

// cell is the middle of an open list's row, which must be in view.
func (b *bench) cell(level, i int) (x, y float64) {
	b.t.Helper()
	if b.c.menu == nil || level >= len(b.c.menu.open) {
		b.t.Fatalf("no list at level %d: %+v", level, b.c.menu)
	}
	l := b.c.menu.open[level]
	p := middle(l.rowRect(i))
	if !p.In(l.view) {
		b.t.Fatalf("row %d of level %d is not in view", i, level)
	}
	return b.logical(p)
}

// menuAt checks how many lists are open and the target, or with none given that no
// menu is active.
func (b *bench) menuAt(what string, want ...int) {
	b.t.Helper()
	m := b.c.menu
	if len(want) == 0 {
		if m != nil {
			b.t.Fatalf("%s: the menu is active at %+v", what, m.target)
		}
		return
	}
	if m == nil {
		b.t.Fatalf("%s: no menu is active", what)
	}
	if got := []int{len(m.open), m.target.level, m.target.at}; !slices.Equal(got, want) {
		b.t.Fatalf("%s: lists, level and row %v, want %v", what, got, want)
	}
}

func f10() platform.Input { return chord(platform.KeyF1+9, 0) }

func TestAMenuBarTakesItsRoomFromTheView(t *testing.T) {
	for _, scale := range []float64{1, 1.25} {
		on, level := false, 0.5
		var pos Scroll
		b := newBench(t, func(b *bench, f *Frame) {
			b.checkbox(f, "on", &on)
			f.Scroll("s", Layout{Flex: 1}, &pos, func(f *Frame) { b.fader(f, "f", &level); block(f, 10, 900) })
		})
		b.scale = scale
		b.frame()
		without, area := rectOf(t, b.c, "on"), *b.area("s")
		bar := b.menus(&Menu{Label: "File", Items: b.saying("New", "Exit")}, &Menu{Label: "Help", Items: b.saying("About")})
		height := int(menuBarHeight*scale + 0.5)
		if got := rectOf(t, b.c, "on"); got != without.Add(image.Pt(0, height)) {
			t.Fatalf("scale %v: the view moved from %v to %v", scale, without, got)
		}
		if got := b.area("s").visible; got.Max.Y != area.visible.Max.Y || got.Min.Y != area.visible.Min.Y+height {
			t.Fatalf("scale %v: the view's room is %v, was %v", scale, got, area.visible)
		}
		b.run(click(b.center("on"))...)
		b.did("on=true")

		// The list covers the view, and is what a press there hits.
		b.run(click(b.heading(0))...)
		l := b.c.menu.open[0]
		if l.rect.Min.Y != height || l.rect.Min.X != b.c.headings[0].rect.Min.X || !l.rect.Overlaps(rectOf(t, b.c, "on")) {
			t.Fatalf("scale %v: list %v", scale, l.rect)
		}
		b.run(click(b.cell(0, 1))...)
		b.did("Exit")
		b.menuAt("after a choice")

		// Replacing and removing the bar close the menu.
		b.run(click(b.heading(1))...)
		b.menus()
		b.menuAt("after an empty bar")
		if got := rectOf(t, b.c, "on"); got != without || b.c.actionKeys() {
			t.Fatalf("scale %v: an empty bar takes room or keys: %v", scale, got)
		}
		b.c.menuBar = bar
		b.frame()
		b.run(f10())
		b.menuAt("back", 0, onBar, 0)
	}
}

func TestSetMenuBarFollowsTheWindow(t *testing.T) {
	bar := &MenuBar{}
	c := runCore(t, func(c *coreBench, f *Frame) { c.record("view"); f.Label("x") })
	set := func(bar *MenuBar) {
		c.onUIThread(func() {
			if err := c.window.SetMenuBar(bar); err != nil {
				t.Error(err)
			}
		})
		c.waitIdle()
	}
	c.waitIdle()
	set(bar) // empty: no keys
	bar.Menus = []*Menu{{Label: "File", Items: []MenuItem{{Label: "Exit", Handler: func() { c.record("exit"); c.window.Close() }}}}}
	set(bar)
	set(nil)
	set(bar)
	if got := c.b.ActionKeys(c.id()); !slices.Equal(got, []bool{true, false, true}) {
		t.Fatalf("SetActionKeys calls %v", got)
	}
	c.reset()
	c.input(focusGained, f10(), key(platform.KeyArrowDown), key(platform.KeyEnter), keyUp(platform.KeyEnter))
	select {
	case err := <-c.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	c.want("view", "view", "exit") // the bar, the list, and no view after the handler that closed
	if err := c.window.SetMenuBar(bar); err == nil || !errors.Is(err, dfx2.ErrClosed) {
		t.Errorf("SetMenuBar on a closed window: %v", err)
	}
}

func TestMenuItemsNeedOneKind(t *testing.T) {
	run := func() {}
	for what, it := range map[string]MenuItem{
		"nothing":             {Label: "x"},
		"action and handler":  {Label: "x", Action: "a", Handler: run},
		"submenu and handler": {Submenu: &Menu{}, Handler: run},
		"separator and more":  {Separator: true, Action: "a"},
		"enabled action":      {Label: "x", Action: "a", Enabled: func() bool { return true }},
	} {
		b := newBench(t, func(b *bench, f *Frame) { f.Label("x") })
		b.menus(&Menu{Label: "File", Items: []MenuItem{it}})
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic", what)
				}
			}()
			b.run(click(b.heading(0))...)
		}()
	}
}

// long is a menu of numbered commands.
func (b *bench) long(label string, n int) *Menu {
	return &Menu{Label: label, Items: b.saying(numbered(n)...)}
}

func TestMenuListsStayInTheWindowAndScroll(t *testing.T) {
	for _, scale := range []float64{1, 1.5} {
		b := newBench(t, func(b *bench, f *Frame) { f.Label("x") })
		b.scale, b.width, b.height = scale, int(260*scale), int(200*scale)
		b.menus(&Menu{Label: "A wide first heading", Items: b.saying("a")},
			&Menu{Label: "Second", Items: append(b.saying("a", "b"), MenuItem{Submenu: b.long("Long", 20)})},
			&Menu{Label: "Third is too long for the window", Items: b.saying("last")}, b.long("Hidden", 3))
		surface := image.Rect(0, b.c.headings[0].rect.Max.Y, b.width, b.height)
		inside := func(what string) *menuList {
			t.Helper()
			l := b.c.menu.open[len(b.c.menu.open)-1]
			if !l.rect.In(surface) {
				t.Fatalf("scale %v: %s %v is outside %v", scale, what, l.rect, surface)
			}
			return l
		}
		b.run(click(b.heading(1))...)
		parent := inside("the second list")
		b.run(motion(b.cell(0, 2)))
		b.menuAt("over the submenu", 2, 0, 2)
		sub := inside("the submenu")
		if sub.rect.Min.X >= parent.rect.Min.X || sub.rect.Dy() != surface.Dy() || sub.area.bars[axisY].thumb.Empty() {
			t.Fatalf("scale %v: the submenu %v, beside %v, is not to its left, full height and scrolling", scale, sub.rect, parent.rect)
		}
		b.run(platform.Input{Kind: platform.KeyDown, Key: platform.KeyArrowRight}, key(platform.KeyEnd))
		if sub.rowRect(19).Max.Y != sub.view.Max.Y {
			t.Fatalf("scale %v: End leaves the last row at %v in %v", scale, sub.rowRect(19), sub.view)
		}
		// The bar moves the rows, and a release over one after a drag of it is no choice.
		thumb := middle(sub.area.bars[axisY].thumb)
		x, y := b.logical(thumb)
		tx, _ := b.cell(1, 19)
		b.run(down(x, y), motion(x, y-40), up(tx, y-40))
		b.did()
		if b.menuAt("after the scrollbar", 2, 1, 19); sub.offset >= sub.area.limit[axisY] {
			t.Fatalf("scale %v: the drag did not scroll: %d", scale, sub.offset)
		}
		b.run(key(platform.KeyEscape), key(platform.KeyEscape), key(platform.KeyEscape))
		b.menuAt("three Escapes")

		// A heading past the edge has no visible part to press, and keys still open it.
		if b.c.headings[3].visible.Dx() > 0 {
			t.Fatal("the last heading shows")
		}
		b.run(f10(), key(platform.KeyArrowLeft), key(platform.KeyArrowDown), key(platform.KeyEnter))
		b.did("item 0")
		b.run(f10(), key(platform.KeyArrowLeft), key(platform.KeyArrowDown))
		inside("the hidden heading's list")
	}
}

// zoomBench is a window so small that a submenu covers the row that opens it.
func zoomBench(t *testing.T) *bench {
	b := newBench(t, func(b *bench, f *Frame) { f.Label("x") })
	b.width, b.height = 130, 160
	b.menus(&Menu{Label: "Workspace", Items: append(b.saying("Reset"), MenuItem{Submenu: b.long("Zoom", 11)})})
	return b
}

func TestASubmenuOpeningUnderTheDragIsNotChosen(t *testing.T) {
	b := zoomBench(t)
	hx, hy := b.heading(0)
	b.run(down(hx, hy))
	x, y := b.cell(0, 1)
	b.run(motion(x, y))
	b.menuAt("the drag opened Zoom", 2, 0, 1)
	if m := b.c.menu; m.over.level != 1 || m.over.at < 0 {
		t.Fatalf("Zoom does not cover the pointer: %+v", m.over)
	}
	b.run(motion(x+1, y), up(x+1, y))
	b.did()
	b.menuAt("released where it opened", 2, 0, 1)
	row := b.c.menu.over.at
	b.run(click(x, y)...)
	b.did(fmt.Sprintf("item %d", row))

	// Farther on in the same drag, a release chooses.
	b.run(down(hx, hy), motion(x, y))
	to := b.c.menu.over.at + 1
	tx, ty := b.cell(1, to)
	b.run(motion(tx, ty), up(tx, ty))
	b.did(fmt.Sprintf("item %d", to))
	b.menuAt("after the choice")
}

func TestActivationRevealsATargetScrolledAway(t *testing.T) {
	b := zoomBench(t)
	b.run(click(b.heading(0))...)
	b.run(motion(b.cell(0, 1)), key(platform.KeyArrowRight), key(platform.KeyEnd), key(platform.KeyHome))
	x, y := b.cell(1, 2)
	wheel := platform.Input{Kind: platform.Wheel, X: x, Y: y, Scroll: -1}
	b.run(wheel, wheel, wheel)
	l := b.c.menu.open[1]
	if !l.rowRect(0).Intersect(l.view).Empty() {
		t.Fatalf("the first row still shows: %v in %v", l.rowRect(0), l.view)
	}
	b.menuAt("scrolling keeps the target", 2, 1, 0)
	enter := key(platform.KeyEnter)
	b.run(enter, held(enter), held(enter), keyUp(platform.KeyEnter))
	b.did()
	if b.menuAt("revealed", 2, 1, 0); !l.rowRect(0).In(l.view) {
		t.Fatalf("the first row is at %v in %v", l.rowRect(0), l.view)
	}
	b.run(enter)
	b.did("item 0")
}

func TestAMenuActionIsFoundByIDAlongTheRoute(t *testing.T) {
	r := newRegions(t)
	registered := func(actions *ActionRegistry, id, keys string) {
		actions.MustRegister(id, keys, func() { r.commands = append(r.commands, id+" "+keys) })
	}
	registered(r.window, "find", "Ctrl+F")
	registered(r.a, "other", "Ctrl+F") // the chord is a's, and Find is still the window's
	r.menus(&Menu{Label: "Edit", Items: []MenuItem{{Label: "Reset", Action: "reset"}, {Label: "Find", Action: "find"}, {Label: "Gone", Action: "gone"}}})
	hint := func(i int) (string, bool) {
		run, keys := r.c.menuCommand(&r.c.menuBar.Menus[0].Items[i], r.c.hits, r.c.regions)
		return keys, run != nil
	}
	choose := func(i int) {
		t.Helper()
		r.run(click(r.heading(0))...)
		r.run(click(r.cell(0, i))...)
	}
	r.run(focusGained)
	for region, want := range map[string]string{"a": "a/reset", "b": "b/reset"} {
		h := r.c.regions[slices.IndexFunc(r.c.regions, func(h regionHit) bool { return h.path == region })]
		x, y := r.logical(h.visible.Min.Add(image.Pt(3, 3)))
		r.run(click(x, y)...)
		if r.c.regionFocus != region {
			t.Fatalf("region %q has focus, want %q", r.c.regionFocus, region)
		}
		choose(0)
		r.did(want)
		r.enabled[want] = false
		choose(0)
		r.did("window/reset") // past the disabled one
		r.enabled[want] = true
		choose(1)
		r.did("find Ctrl+F")
		if keys, on := hint(1); keys != "Ctrl+F" || !on {
			t.Fatalf("Find's hint %q, enabled %t", keys, on)
		}
	}
	choose(2)
	r.did()
	if keys, on := hint(2); keys != "" || on {
		t.Fatalf("an unknown action has hint %q, enabled %t", keys, on)
	}
}

func TestCommandsRunOnceAfterEarlierEdits(t *testing.T) {
	on, checked := false, false
	b := newBench(t, func(b *bench, f *Frame) { b.checkbox(f, "on", &on) })
	guarded := b.says("Guarded")
	guarded.Enabled = func() bool { return on }
	toggle := MenuItem{Label: "Toggle", Handler: func() { checked = !checked }, Checked: func() bool { return checked }}
	b.menus(&Menu{Label: "Edit", Items: []MenuItem{guarded, {Separator: true}, toggle}})
	open := func() { b.run(click(b.heading(0))...) }

	open()
	guard, toggled := middle(b.c.menu.open[0].rowRect(0)), middle(b.c.menu.open[0].rowRect(2))
	b.run(click(b.logical(guard))...) // disabled
	b.did()
	b.run(click(b.logical(middle(b.c.menu.open[0].rowRect(1))))...) // a separator
	b.did()
	b.menuAt("neither closes the menu", 1, 0, -1)
	b.run(key(platform.KeyArrowDown))
	b.menuAt("Down skips both", 1, 0, 2)
	b.run(key(platform.KeyArrowDown), key(platform.KeyArrowUp))
	b.menuAt("and wraps to the only one", 1, 0, 2)
	b.run(click(b.heading(0))...)
	b.menuAt("the heading pressed again")

	// The checkbox, the menu and the command, all queued before a frame.
	cx, cy := b.center("on")
	hx, hy := b.heading(0)
	gx, gy := b.logical(guard)
	b.run(slices.Concat(click(cx, cy), click(hx, hy), click(gx, gy))...)
	b.did("on=true", "Guarded")

	marks := func() int {
		n := 0
		for _, cmd := range b.c.last.commands {
			if cmd.op == opLine && cmd.y1 > float32(b.c.headings[0].rect.Max.Y) && middle(b.c.menu.open[0].rowRect(2)).Y-8 < int(cmd.y0) {
				n++
			}
		}
		return n
	}
	open()
	before := marks()
	b.run(click(b.logical(toggled))...)
	open()
	if after := marks(); !checked || after != before+2 {
		t.Fatalf("checked %t, and its row has %d lines after %d", checked, after, before)
	}
}

func TestReplacedRowsCancelThePendingChoice(t *testing.T) {
	b := newBench(t, func(b *bench, f *Frame) { f.Label("x") })
	recent := &Menu{Label: "Open Recent", Items: b.saying("song")}
	b.menus(&Menu{Label: "File", Items: append(b.saying("New"), MenuItem{Submenu: recent})})
	rebind := func() {
		recent.Items = []MenuItem{{Label: "song", Handler: func() { b.commands = append(b.commands, "new song") }}}
	}
	for _, drawn := range []bool{false, true} { // noticed by the release itself, or by a frame before it
		recent.Items = b.saying("song")
		b.run(click(b.heading(0))...)
		b.run(motion(b.cell(0, 1)))
		x, y := b.cell(1, 0)
		b.run(down(x, y))
		rebind()
		if drawn {
			b.frame()
		}
		b.run(up(x, y))
		b.did()
		b.menuAt("the submenu closed", 1, 0, 1)
		b.run(key(platform.KeyArrowRight), key(platform.KeyEnter))
		b.did("new song")
	}

	// A heading's own list closes the menus, and a press meant for it stops there.
	b.run(click(b.heading(0))...)
	b.menuItems(0, b.saying("New"))
	b.run(key(platform.KeyArrowDown), key(platform.KeyEnter))
	b.did()
	b.menuAt("its list was replaced")
}

// A submenu can cover its parent's rows. Motion and a press on the submenu,
// handled after its rows were replaced and before the view draws again, are not
// theirs.
func TestAPressOnAReplacedSubmenuStopsThere(t *testing.T) {
	for _, moved := range []bool{false, true} {
		t.Run(fmt.Sprintf("motion first %t", moved), func(t *testing.T) { pressReplacedSubmenu(t, moved) })
	}
}

func pressReplacedSubmenu(t *testing.T, moved bool) {
	b := newBench(t, func(b *bench, f *Frame) { f.Label("x") })
	b.width, b.height = 130, 200
	recent := b.long("Recent", 5)
	b.menus(&Menu{Label: "File", Items: append(b.saying("New"), MenuItem{Submenu: recent}, b.says("Close"), b.says("Delete"), b.says("Quit"))})
	b.run(click(b.heading(0))...)
	b.run(motion(b.cell(0, 1)))
	x, y := b.cell(0, 4)
	if spot := b.c.spotAt(b.c.pixel(x, y)); spot.level != 1 || spot.at < 0 {
		t.Fatalf("Recent does not cover Quit: %+v", spot)
	}
	recent.Items = b.saying("a", "b", "c", "d", "e")
	first := click(x, y)
	if moved {
		first = append([]platform.Input{motion(x, y)}, first...)
	}
	b.run(first...)
	b.did()
	b.menuAt("the submenu closed and its parent stays", 1, 0, 1)
	b.run(click(x, y)...)
	b.did("Quit")
	b.menuAt("after a click meant for Quit")
}

func (b *bench) menuItems(i int, items []MenuItem) { b.c.menuBar.Menus[i].Items = items }

func TestPointerTravelAndDismissal(t *testing.T) {
	on := false
	b := newBench(t, func(b *bench, f *Frame) {
		f.Column(Layout{Height: 250}, func(*Frame) {})
		b.checkbox(f, "on", &on)
	})
	b.menus(&Menu{Label: "File", Items: b.saying("New")},
		&Menu{Label: "View", Items: []MenuItem{b.says("Plain"), {Submenu: &Menu{Label: "One", Items: b.saying("1a", "1b")}}, b.says("Between"),
			{Submenu: &Menu{Label: "Two", Items: b.saying("2a", "2b")}}}})
	// Press a heading, cross to the next, and release on a row.
	b.run(down(b.heading(0)), motion(b.heading(1)))
	b.menuAt("the drag crossed to View", 1, 0, -1)
	x, y := b.cell(0, 2)
	b.run(motion(x, y), up(x, y))
	b.did("Between")

	b.run(click(b.heading(0))...)
	b.run(motion(b.heading(1)))
	b.run(motion(b.cell(0, 1)))
	b.menuAt("over One", 2, 0, 1)
	b.run(motion(b.cell(0, 2)))
	b.menuAt("an ordinary row keeps One open", 2, 0, 2)
	b.run(motion(b.cell(1, 1)))
	b.menuAt("into One", 2, 1, 1)
	if b.c.menu.open[0].child != 1 {
		t.Fatalf("child %d", b.c.menu.open[0].child)
	}
	b.run(motion(b.cell(0, 3)))
	b.menuAt("Two replaces it", 2, 0, 3)
	x, y = b.cell(1, 0)
	b.run(motion(x, y), up(x, y)) // the opening click has been released: hovering is no press
	b.did()
	b.run(down(x, y), platform.Input{Kind: platform.CaptureLost}, up(x, y))
	b.did()
	b.menuAt("a canceled press leaves the menu", 2, 1, 0)

	// Outside, a press only closes the menus.
	b.run(click(b.center("on"))...)
	b.did()
	b.menuAt("a press outside")
	b.run(click(b.center("on"))...)
	b.did("on=true")

	b.run(down(b.heading(0)))
	b.run(motion(b.cell(0, 0)), platform.Input{Kind: platform.FocusLost}, up(b.cell(0, 0)))
	b.did()
	b.menuAt("after focus loss")

	b.run(click(b.heading(0))...)
	x, y = b.cell(0, 0)
	b.run(down(x, y))
	b.lost = true
	b.run(up(x, y))
	b.did()
	b.menuAt("an overflow cancels the press", 1, 0, 0)
}

func TestKeysMoveThroughTheMenus(t *testing.T) {
	b := newBench(t, func(b *bench, f *Frame) { f.Label("x") })
	b.menus(&Menu{Label: "File", Items: b.saying("New", "Open")},
		&Menu{Label: "View", Items: []MenuItem{{Separator: true}, b.says("Plain"), {Submenu: &Menu{Label: "One", Items: b.saying("1a", "1b")}}}},
		&Menu{Label: "None"})
	if !b.c.actionKeys() {
		t.Fatal("a bar with no action registry does not ask for F10")
	}
	left, right, up, down := key(platform.KeyArrowLeft), key(platform.KeyArrowRight), key(platform.KeyArrowUp), key(platform.KeyArrowDown)
	for i, s := range []struct {
		in   platform.Input
		want []int
	}{
		{f10(), []int{0, onBar, 0}}, {held(f10()), []int{0, onBar, 0}}, {f10(), nil}, {held(f10()), nil}, {f10(), []int{0, onBar, 0}},
		{left, []int{0, onBar, 2}}, {down, []int{1, 0, -1}}, {down, []int{1, 0, -1}}, {right, []int{1, 0, 0}},
		{up, []int{1, 0, 1}}, {down, []int{1, 0, 0}}, {right, []int{1, 0, 1}}, {key(platform.KeyEnd), []int{1, 0, 2}},
		{right, []int{2, 1, 0}}, {key(platform.KeyEnd), []int{2, 1, 1}}, {left, []int{1, 0, 2}}, {enter(), []int{2, 1, 0}},
		{right, []int{1, 0, -1}}, {left, []int{1, 0, 1}}, {down, []int{1, 0, 2}}, {right, []int{2, 1, 0}},
		{tab(), []int{2, 1, 0}}, {ctrl('Q'), []int{2, 1, 0}}, {shifted(platform.KeyArrowDown), []int{2, 1, 0}},
		{escape(), []int{1, 0, 2}}, {held(escape()), []int{1, 0, 2}}, {escape(), []int{0, onBar, 1}}, {right, []int{0, onBar, 2}},
		{enter(), []int{1, 0, -1}}, {held(enter()), []int{1, 0, -1}}, {escape(), []int{0, onBar, 2}}, {escape(), nil},
	} {
		b.run(s.in)
		b.menuAt(fmt.Sprintf("step %d", i), s.want...)
	}
	b.did()
	b.run(f10(), enter(), held(enter()), held(enter()))
	b.did()
	b.menuAt("a held Enter only opens", 1, 0, 0)
	b.run(enter())
	b.did("New")
}

func TestAnF10BindingNeedsAWindowWithoutABar(t *testing.T) {
	r := newRegions(t)
	r.window.MustRegister("f10", "F10", func() { r.commands = append(r.commands, "f10") })
	r.run(focusGained, f10())
	r.did("f10")
	r.menus(&Menu{Label: "File", Items: r.saying("New")})
	r.run(f10())
	r.did()
	r.menuAt("F10 is the bar's", 0, onBar, 0)
	r.run(ctrl('Q'), f10(), ctrl('Q'))
	r.did("window/quit") // the first was the menu's to ignore
}

// Scrolling by key puts another row under a still pointer. A backend can report
// that, marked, because it last sent another point of the old row.
func TestAStillPointerLeavesTheKeyboardsTarget(t *testing.T) {
	b := newBench(t, func(b *bench, f *Frame) { f.Label("x") })
	b.height = 215 // not a whole number of rows
	b.menus(b.long("Long", 20))
	b.run(click(b.heading(0))...)
	x, y := b.cell(0, 3)
	b.run(motion(x, y-9))
	b.menuAt("the pointer's row", 1, 0, 3)
	b.run(key(platform.KeyEnd))
	b.menuAt("End", 1, 0, 19)
	before, l := b.c.menu.over, b.c.menu.open[0]
	refreshed := motion(x, y+9)
	refreshed.Refreshed = true
	b.run(refreshed)
	if b.c.menu.over == before || l.offset == 0 {
		t.Fatalf("the report did not cross a row: %+v, offset %d", b.c.menu.over, l.offset)
	}
	b.menuAt("a report without movement", 1, 0, 19)
	over := b.c.menu.over.at
	b.run(motion(x+3, y+9))
	b.menuAt("movement within the row", 1, 0, 19)
	b.run(motion(b.cell(0, over+1)))
	b.menuAt("into the next row", 1, 0, over+1)

	// A click goes by its own position, whatever is lit.
	b.run(key(platform.KeyHome))
	b.run(click(b.cell(0, 4))...)
	b.did("item 4")
}

func TestAMenuOverAnEditorTakesTheWholeHold(t *testing.T) {
	space := func(repeat bool) []platform.Input { // GTK's order, then Win32's
		text, press := typed(" "), key(platform.KeySpace)
		text.Repeat, press.Repeat = repeat, repeat
		return []platform.Input{text, press}
	}
	for _, order := range []string{"text first", "key first"} {
		draft := "ab"
		b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.submit(f, "name", &draft) })
		b.menus(&Menu{Label: "View", Items: b.saying("Toggle")})
		press := func(repeat bool) []platform.Input {
			in := space(repeat)
			if order == "key first" {
				slices.Reverse(in)
			}
			return in
		}
		b.run(tab())
		b.run(typed("c"))
		b.did(`name="c"`)
		target := b.c.target
		b.run(click(b.heading(0))...)
		if on := b.c.textInput(b.c.last); !on.On || on.Target != 0 {
			t.Fatalf("%s: text input under the menu is %+v", order, on)
		}
		if b.c.target == target {
			t.Fatalf("%s: the press kept the composition's target", order)
		}
		b.run(typed("x"), controlled(platform.KeySelectAll), key(platform.KeyArrowDown))
		b.run(slices.Concat(press(false), press(true), press(true))...)
		b.did("Toggle")
		b.menuAt(order)
		b.run(typed("d"), keyUp(platform.KeySpace))
		b.did(`name="cd"`)
		b.run(append(press(false), keyUp(platform.KeySpace))...)
		b.did(`name="cd "`)

		b.run(click(b.heading(0))...)
		b.run(key(platform.KeyArrowDown), enter(), held(enter()), held(enter()), keyUp(platform.KeyEnter))
		b.did("Toggle")
		if b.c.focus != "name" {
			t.Fatalf("%s: focus moved to %q", order, b.c.focus)
		}
		b.run(enter())
		b.did(`name submitted "cd "`)

		// The field takes F10 until Escape leaves it.
		b.run(tab(), f10())
		b.menuAt("F10 while editing")
		b.run(escape(), f10())
		b.menuAt("after Escape", 0, onBar, 0)
	}
}

func TestAComboAndAMenuTakeTurns(t *testing.T) {
	value := 0
	b := newBench(t, func(b *bench, f *Frame) { b.combo(f, "c", &value, numbered(20)) })
	b.menus(&Menu{Label: "File", Items: b.saying("New")})
	b.run(click(b.inField("c"))...)
	if b.c.drop.rect.Min.Y < b.c.headings[0].rect.Max.Y {
		t.Fatalf("the combo's list %v covers the bar", b.c.drop.rect)
	}
	b.run(f10())
	b.list("F10 over a combo", true, 0)
	b.menuAt("F10 over a combo")
	b.run(click(b.heading(0))...)
	b.list("the first press on the bar", false, 0)
	b.menuAt("the first press on the bar")
	b.run(click(b.heading(0))...)
	b.menuAt("the second", 1, 0, -1)
	b.run(click(b.inField("c"))...)
	b.list("a press outside the menu", false, 0)
	b.menuAt("a press outside the menu")
	b.run(click(b.inField("c"))...)
	b.run(escape(), f10())
	b.menuAt("after Escape", 0, onBar, 0)
}

// While no menu is open the bar adds no zones, so motion costs nothing. An open
// one replaces every other zone.
func TestMenuZones(t *testing.T) {
	text := "x"
	b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.input(f, "name", &text) })
	b.menus(&Menu{Label: "File", Items: b.saying("New", "Open")}, &Menu{Label: "Help", Items: b.saying("About")})
	zones := func() []platform.CursorZone {
		return frame(t, b.c, request(b.now, b.width, b.height, b.scale)).CursorZones
	}
	if z := zones(); platform.HasHover(z) || len(z) != 1 {
		t.Fatalf("zones with the menus closed: %+v", z)
	}
	b.run(click(b.heading(0))...)
	z := zones()
	l := b.c.menu.open[0]
	want := []image.Rectangle{l.rowRect(0), l.rowRect(1), l.rect, b.c.headings[0].visible, b.c.headings[1].visible}
	for i, r := range want {
		if len(z) != len(want) || z[i] != (platform.CursorZone{Rect: r, Hover: true}) {
			t.Fatalf("zones %+v, want hover over %v", z, want)
		}
	}
}
