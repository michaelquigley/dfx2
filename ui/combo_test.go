package ui

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// combo records one combo over a model value and reports its edits.
func (b *bench) combo(f *Frame, key string, value *int, items []string) {
	out, changed := f.Combo(key, key, *value, items)
	if changed {
		b.commands = append(b.commands, fmt.Sprintf("%s=%d", key, out))
		*value = out
	}
}

// did checks the edits reported since the last check.
func (b *bench) did(commands ...string) {
	b.t.Helper()
	b.want(commands...)
	b.commands = nil
}

func numbered(n int) []string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("item %d", i)
	}
	return items
}

// field is a combo's hit rectangle in the last completed layout.
func (b *bench) field(path string) image.Rectangle {
	b.t.Helper()
	h := b.c.hitOf(path)
	if h == nil {
		b.t.Fatalf("no combo field %q", path)
	}
	return h.rect
}

// inField is a logical point in a combo's field.
func (b *bench) inField(path string) (x, y float64) {
	r := b.field(path)
	return float64(r.Min.X+5) / b.scale, float64(r.Min.Y+5) / b.scale
}

// row is the logical middle of an item's row in the open list as last drawn.
func (b *bench) row(i int) (x, y float64) {
	b.t.Helper()
	d := b.c.drop
	if d == nil {
		b.t.Fatal("no open list")
	}
	at := image.Pt(d.view.Min.X+d.view.Dx()/2, d.view.Min.Y+i*d.row-d.offset+d.row/2)
	if !at.In(d.view) {
		b.t.Fatalf("row %d is not in view: %+v", i, d)
	}
	return float64(at.X) / b.scale, float64(at.Y) / b.scale
}

// list checks whether a list is open, and its highlighted row.
func (b *bench) list(what string, open bool, at int) {
	b.t.Helper()
	d := b.c.drop
	if (d != nil) != open || open && d.at != at {
		b.t.Fatalf("%s: list %+v, want open %t at %d", what, d, open, at)
	}
}

func enter() platform.Input  { return key(platform.KeyEnter) }
func escape() platform.Input { return key(platform.KeyEscape) }

func TestAComboReportsOneChangedIndex(t *testing.T) {
	value, items := 1, []string{"same", "other", "same"}
	b := newBench(t, func(b *bench, f *Frame) { b.combo(f, "c", &value, slices.Clone(items)) })
	open := func() {
		x, y := b.inField("c")
		b.run(click(x, y)...)
	}
	open()
	b.list("opened", true, 1)
	b.run(key(platform.KeyArrowDown)) // the highlight alone edits nothing
	b.did()
	b.run(enter())
	b.did("c=2") // by index, whatever the label
	b.frame()
	b.did()

	open()
	b.run(click(b.row(2))...) // the choice already shown
	b.did()
	b.list("after an unchanged choice", false, 0)
	open()
	b.run(click(b.row(0))...)
	b.did("c=0")

	for _, invalid := range []int{-1, 3} {
		value = invalid
		b.frame()
		if out, n := itemOf(t, b.c, "c"), b.c.frames; out.value != float64(invalid) {
			t.Fatalf("index %d came back as %v after %d frames", invalid, out.value, n)
		}
		open()
		b.list("no selection", true, 0)
		b.run(escape())
		if b.did(); value != invalid {
			t.Fatalf("value %d, want %d", value, invalid)
		}
	}
	items = nil
	b.run(enter())
	b.run(key(platform.KeySpace))
	b.list("no items", false, 0)
	if b.c.hitOf("c") != nil {
		t.Fatal("a combo without items takes input")
	}
}

func TestAChangedListClosesAndDropsThePendingChoice(t *testing.T) {
	items := []string{"Headphones", "Speakers"}
	value := -1
	var before func()
	b := newBench(t, func(b *bench, f *Frame) {
		if before != nil {
			before()
			before = nil
		}
		b.combo(f, "c", &value, items)
	})
	open := func() {
		b.run(click(b.inField("c"))...)
		b.list("opened", true, 0)
	}
	open()
	b.run(click(b.row(1))...)
	b.did("c=1")
	b.frame()
	b.did()

	value = -1
	open()
	before = func() { slices.Reverse(items) }
	b.run(click(b.row(1))...)
	b.frame()
	b.did()
	if b.list("after a discarded choice", false, 0); value != -1 {
		t.Fatalf("value %d", value)
	}

	open()
	items = append(items, "Line out")
	b.frame()
	b.list("after an item was added", false, 0)

	// A choice counts against the value the view has by then.
	open()
	before = func() { value = 1 }
	b.run(click(b.row(1))...)
	b.did()
}

func TestComboKeysWhileOpen(t *testing.T) {
	value, on := 3, false
	var log []string
	b := newBench(t, func(b *bench, f *Frame) {
		b.checkbox(f, "before", &on)
		b.combo(f, "c", &value, numbered(12))
		b.checkbox(f, "after", &on)
	})
	b.c.fallback = NewActionRegistry()
	for _, k := range []string{"Ctrl+R", "Esc", "Enter", "Down"} {
		b.c.fallback.MustRegister(k, k, func() { log = append(log, k) })
	}
	b.run(focusGained, tab(), tab())
	for _, c := range []struct {
		key  platform.Key
		want int
	}{{platform.KeyArrowDown, 4}, {platform.KeyEnd, 11}, {platform.KeyArrowDown, 11}, {platform.KeyArrowUp, 10},
		{platform.KeyHome, 0}, {platform.KeyArrowUp, 0}, {platform.KeyPageDown, 0}} {
		if b.c.drop == nil {
			b.run(widgetKey(platform.KeyEnter, 0), keyUp(platform.KeyEnter))
		}
		b.run(widgetKey(c.key, 0))
		b.list(fmt.Sprint("after key ", c.key), true, c.want)
		if d := b.c.drop; d.at*d.row < d.offset || (d.at+1)*d.row > d.offset+d.view.Dy() {
			t.Fatalf("row %d is out of view: %+v", d.at, d)
		}
	}
	b.run(ctrl('R'), widgetKey(platform.KeyEscape, 0), held(widgetKey(platform.KeyEscape, 0)))
	b.list("after Escape", false, 0)
	if b.did(); len(log) != 0 {
		t.Fatalf("shortcuts ran behind the list: %q", log)
	}
	b.run(keyUp(platform.KeyEscape), widgetKey(platform.KeyEscape, 0), ctrl('R'))
	if !slices.Equal(log, []string{"Esc", "Ctrl+R"}) {
		t.Fatalf("with the list closed: %q", log)
	}

	for _, c := range []struct {
		key  platform.Input
		want string
	}{{tab(), "after"}, {shiftTab(), "before"}} {
		b.c.focus = "c"
		b.run(space(), unspace())
		b.list("opened by Space", true, 3)
		b.run(key(platform.KeyArrowDown), c.key)
		if b.list("after Tab", false, 0); b.c.focus != c.want {
			t.Fatalf("focus %q, want %q", b.c.focus, c.want)
		}
		b.did()
	}
	b.c.focus = "c"
	b.run(enter(), key(platform.KeyArrowDown), platform.Input{Kind: platform.FocusLost})
	b.did()
	b.list("after focus loss", false, 0)
}

func TestAHeldKeyOpensOrCommitsOnce(t *testing.T) {
	for _, k := range []platform.Key{platform.KeyEnter, platform.KeySpace} {
		value := 0
		pos := Scroll{}
		b := newBench(t, func(b *bench, f *Frame) {
			f.Scroll("page", Layout{Height: 200}, &pos, func(f *Frame) {
				b.combo(f, "c", &value, numbered(3))
				f.Column(Layout{Height: 600}, func(*Frame) {})
			})
		})
		press, repeat := key(k), held(key(k))
		b.run(click(b.inField("page/c"))...)
		b.run(key(platform.KeyArrowDown), press, repeat, repeat)
		b.did("c=1")
		b.list("repeats after a commit", false, 0)
		b.run(repeat)
		b.list("a later repeat", false, 0)
		b.run(keyUp(k), press)
		b.list("a fresh press", true, 1)
		b.run(repeat, repeat)
		b.list("repeats after opening", true, 1)
		b.did()
		b.run(keyUp(k), press)
		b.list("a second press", false, 0)
		b.run(keyUp(k))

		pos.Y = 400
		b.frame()
		b.run(press, repeat, repeat)
		if b.list("the key that brought it back", false, 0); pos.Y == 400 {
			t.Fatal("the field did not come back")
		}
		b.run(keyUp(k), press)
		b.list("the next press", true, 1)
	}
}

func TestAnOutsideClickOnlyClosesTheList(t *testing.T) {
	value, level := 0, 0.5
	b := newBench(t, func(b *bench, f *Frame) {
		b.combo(f, "c", &value, numbered(3))
		f.Column(Layout{Height: 100}, func(*Frame) {})
		b.button(f, "go", "go")
		b.fader(f, "level", &level)
	})
	b.run(click(b.inField("c"))...)
	x, y := b.center("go")
	b.run(down(x, y), up(x, y))
	b.list("after a click on the button", false, 0)
	b.did()
	if b.c.focus != "c" {
		t.Fatalf("focus %q", b.c.focus)
	}
	b.run(down(x, y), up(x, y))
	b.did("go")

	// Neither does the wheel reach what lies underneath or beside the list.
	b.run(click(b.inField("c"))...)
	x, y = b.center("level")
	b.run(wheel(x, y, 1, 0))
	b.did()
	b.list("after a wheel notch over a fader", true, 0)
	b.run(click(b.inField("c"))...)
	b.list("after a click on the field", false, 0)
}

func TestOpeningEndsTheFrameAndTheWheelThenScrollsOnlyTheList(t *testing.T) {
	value := 0
	var pos Scroll
	b := newBench(t, func(b *bench, f *Frame) {
		f.Scroll("page", Layout{}, &pos, func(f *Frame) {
			b.combo(f, "c", &value, numbered(11))
			f.Column(Layout{Height: 1000}, func(*Frame) {})
		})
	})
	x, y := b.inField("page/c")
	b.run(wheel(x, y, -0.1, 0)) // a closed combo leaves the wheel to the page
	if pos.Y == 0 {
		t.Fatal("the wheel over a closed combo did not scroll the page")
	}
	pos.Y = 0
	b.frame()
	b.send(down(x, y), up(x, y), wheel(x, y+60, -1, 0))
	b.frame()
	if b.list("the opening frame", true, 0); len(b.queue) != 2 {
		t.Fatalf("the opening frame left %+v", b.queue)
	}
	b.settle()
	d := b.c.drop
	if pos.Y != 0 || d == nil || d.offset != 66 { // all there is beyond eight of eleven rows
		t.Fatalf("page at %v, list %+v", pos, d)
	}
	b.run(wheel(x, y+60, -1, 0)) // at its end, and still not the page's
	if b.did(); pos.Y != 0 {
		t.Fatalf("page at %v", pos)
	}

	// The bar scrolls it too, and choosing a row then hits what is drawn.
	thumb := d.area.bars[axisY].thumb
	tx, ty := float64(thumb.Min.X+4), float64(thumb.Min.Y+4)
	b.run(down(tx, ty), motion(tx, ty-500), up(tx, ty-500))
	if b.list("after a thumb drag", true, 0); d.offset != 0 || value != 0 {
		t.Fatalf("offset %d, value %d", d.offset, value)
	}
	b.run(wheel(x, y+60, -1, 0))
	b.run(click(b.row(10))...)
	b.did("c=10")
	b.run(click(b.inField("page/c"))...)
	if d := b.c.drop; d.offset != 66 {
		t.Fatalf("reopened at %d, hiding the selected row", d.offset)
	}
}

func TestTheListOpensWhereThereIsRoomAndClosesWithItsField(t *testing.T) {
	for _, scale := range []float64{1, 1.5} {
		value, height, spacer := 0, 100.0, 60.0
		var order []image.Rectangle
		b := &bench{t: t, width: int(400 * scale), height: int(400 * scale), scale: scale}
		b.c = testContent(t, func(f *Frame) {
			f.Column(Layout{Height: 360 - height}, func(*Frame) {})
			f.Column(Layout{Height: height}, func(f *Frame) {
				f.Column(Layout{Height: spacer}, func(*Frame) {})
				b.combo(f, "c", &value, numbered(11))
			})
			f.Label("after")
		})
		b.frame()
		order = slices.Clone(b.c.last.rects)
		b.run(click(b.inField("c"))...)
		field, d := b.field("c"), b.c.drop
		row := int(22 * scale)
		if d.rect.Max.Y != field.Min.Y || d.rect.Min.X != field.Min.X || d.rect.Dx() != field.Dx() || d.row != row || d.view.Dy() != 8*row {
			t.Fatalf("scale %v: list %+v over field %v", scale, d, field)
		}
		if !slices.Equal(order, b.c.last.rects) {
			t.Fatal("the list moved its siblings")
		}
		b.run(key(platform.KeyEnd))
		b.run(click(b.row(9))...) // well outside the panel that clips the field
		b.did("c=9")

		b.run(click(b.inField("c"))...)
		x, y := b.center("c")
		height = spacer + 10
		b.frame()
		b.list("partly clipped", true, 9)
		height = spacer
		b.frame()
		b.list("fully clipped", false, 0)
		b.did()
		b.run(wheel(x, y, -1, 0))
		height = 100
		b.frame()
		b.list("restored", false, 0)
	}
}

func TestTheListGrowsWithinTheWindow(t *testing.T) {
	value := 0
	items := []string{"a", "a label that is a good deal longer than the field it belongs to"}
	b := newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{}, func(f *Frame) {
			f.Column(Layout{Width: 150}, func(*Frame) {})
			b.combo(f, "c", &value, items)
		})
	})
	b.run(click(b.inField("c"))...)
	if d, field := b.c.drop, b.field("c"); d.rect.Dx() <= field.Dx() || d.rect.Max.X != 400 || d.rect.Min.Y != field.Max.Y {
		t.Fatalf("list %+v under %v", d, field)
	}
	b.width, b.height = 300, 60
	b.frame()
	if d := b.c.drop; d.rect.Min.X < 0 || !d.rect.In(image.Rect(0, 0, 300, 60)) || d.area.limit[axisY] == 0 {
		t.Fatalf("list %+v in a small window", d)
	}
}

func TestAnOpenListSuspendsTheDashesGutters(t *testing.T) {
	left, right := sidePanels()
	d := newDashBench(t, 1000, 400, &DashManager{Left: left, Right: right})
	value := 0
	d.extra = func(f *Frame) { d.combo(f, "c", &value, numbered(3)) }
	zones := func(inputs ...platform.Input) int {
		t.Helper()
		d.send(inputs...)
		req := request(0, d.width, d.height, 1)
		req.Input, d.queue = d.queue, nil
		r := frame(t, d.c, req)
		d.queue = req.Input[r.Consumed:]
		gutters := 0
		for _, z := range r.CursorZones {
			if !z.Hover {
				gutters++
			}
		}
		return gutters
	}
	if got := zones(); got != 2 {
		t.Fatalf("%d live gutters", got)
	}
	x, y := d.inField("c")
	if got := zones(down(x, y)); got != 0 || len(d.c.drop.zones()) != 3 {
		t.Fatalf("%d gutters while the list is open, and %d rows", got, len(d.c.drop.zones()))
	}
	zones(up(x, y))
	gx, gy := d.grip("left")
	size := left.Size
	if got := zones(down(gx, gy)); got != 2 || d.c.drop != nil {
		t.Fatalf("%d gutters after the list closed (%+v)", got, d.c.drop)
	}
	zones(motion(gx+40, gy), up(gx+40, gy))
	if left.Size != size {
		t.Fatalf("the dismissing press resized to %v", left.Size)
	}
	zones(down(gx, gy), motion(gx+40, gy), up(gx+40, gy))
	if left.Size != size+40 {
		t.Fatalf("a fresh drag left %v", left.Size)
	}
}

func TestALostComboTakesItsListAlong(t *testing.T) {
	value, shown := 0, true
	b := newBench(t, func(b *bench, f *Frame) {
		if shown {
			b.combo(f, "c", &value, numbered(3))
		}
	})
	b.run(click(b.inField("c"))...)
	b.run(key(platform.KeyArrowDown))
	b.send(enter())
	shown = false
	b.frame()
	shown = true
	b.frame()
	b.did()
	b.list("reintroduced", false, 0)
}

// lit checks which rows show the selection's bar, the keyboard's highlight and
// the pointer's light, -1 for none. The last two can share a row.
func (b *bench) lit(what string, marked, at, hovered int) {
	b.t.Helper()
	d := b.c.drop
	if d == nil {
		b.t.Fatalf("%s: no open list", what)
	}
	row := func(color any) int {
		for _, r := range b.filled(color) {
			if r.In(d.rect) && r.Dy() <= d.row {
				return (r.Min.Y - d.view.Min.Y + d.offset) / d.row
			}
		}
		return -1
	}
	keyboard, pointer := row(dropHighlight), row(dropHover)
	if both := row(dropBoth); both >= 0 {
		if keyboard >= 0 || pointer >= 0 {
			b.t.Errorf("%s: the shared color on %d beside %d and %d", what, both, keyboard, pointer)
		}
		keyboard, pointer = both, both
	}
	if got, want := [3]int{row(accent), keyboard, pointer}, [3]int{marked, at, hovered}; got != want {
		b.t.Fatalf("%s: selection, highlight and hover on %v, want %v", what, got, want)
	}
}

func TestSelectionKeyboardAndPointerRowsAreSeparate(t *testing.T) {
	for _, scale := range []float64{1, 1.5} {
		value := 2
		b := &bench{t: t, width: int(400 * scale), height: int(400 * scale), scale: scale}
		b.c = testContent(t, func(f *Frame) { b.combo(f, "c", &value, numbered(6)) })
		b.frame()
		open := func() { b.run(click(b.inField("c"))...) }

		open()
		b.lit("opened", 2, 2, -1)
		b.run(key(platform.KeyArrowDown), motion(b.row(4)))
		b.lit("three rows", 2, 3, 4)
		b.did() // neither of them edits
		b.run(motion(b.row(3)))
		b.lit("the pointer on the highlight", 2, 3, 3)
		b.run(key(platform.KeyArrowDown))
		b.lit("a key moves only the highlight", 2, 4, 3)
		b.run(motion(b.row(0)), enter())
		b.did("c=4")

		open()
		b.run(motion(b.row(1)))
		b.lit("reopened on the new choice", 4, 4, 1)
		b.run(click(b.row(1))...)
		b.did("c=1")

		open()
		b.run(motion(b.row(5)), motion(platform.PointerAway, platform.PointerAway))
		b.lit("the pointer left the window", 1, 1, -1)
		b.run(motion(b.row(5)), motion(b.inField("c")))
		b.lit("over the field", 1, 1, -1)
		value = -1 // the application takes the selection back
		b.frame()
		b.lit("nothing selected", -1, 1, -1)
	}
}

func TestHoverFollowsTheRowsUnderAStationaryPointer(t *testing.T) {
	value := 0
	b := newBench(t, func(b *bench, f *Frame) { b.combo(f, "c", &value, numbered(20)) })
	b.run(click(b.inField("c"))...)
	x, y := b.row(2)
	b.run(motion(x, y), wheel(x, y, -1, 0))
	d := b.c.drop
	if d.offset != 70 { // three rows and a little
		t.Fatalf("a notch scrolled %d", d.offset)
	}
	b.lit("after a notch", -1, -1, 5)
	b.run(key(platform.KeyHome))
	b.lit("a key that scrolls back", 0, 0, 2)
	b.run(key(platform.KeyEnd))
	b.lit("a key that scrolls to the end", -1, 19, 14)
	b.run(click(x, y)...)
	b.did("c=14") // the lit row is the one a click chooses

	// The scrollbar lights nothing, and neither does dragging it across rows.
	b.run(click(b.inField("c"))...)
	d = b.c.drop
	b.run(motion(b.row(14)))
	b.lit("a row", 14, 14, 14)
	thumb := d.area.bars[axisY].thumb
	tx, ty := float64(thumb.Min.X+4), float64(thumb.Min.Y+4)
	b.run(motion(tx, ty))
	b.lit("over the scrollbar", 14, 14, -1)
	b.run(down(tx, ty), motion(x, ty-500), motion(x, y))
	if d.offset == 0 || len(b.filled(dropHover))+len(b.filled(dropBoth)) != 0 {
		t.Fatalf("offset %d with light during a thumb drag", d.offset)
	}
	b.run(up(x, y))
	if row := d.rowAt(b.c.pixel(x, y)); len(b.filled(dropHover))+len(b.filled(dropBoth)) != 1 {
		t.Fatalf("the drag ended over row %d, unlit", row)
	}
}

// Moving within a row, or anywhere while no list is open, must not ask the
// backend for more than it already reports.
func TestAnOpenListAsksForHoverByRow(t *testing.T) {
	value := 0
	b := newBench(t, func(b *bench, f *Frame) { b.combo(f, "c", &value, numbered(20)) })
	zones := func() []platform.CursorZone { return frame(t, b.c, request(0, b.width, b.height, b.scale)).CursorZones }
	if got := zones(); got != nil {
		t.Fatalf("closed: %v", got)
	}
	b.run(click(b.inField("c"))...)
	d := b.c.drop
	d.scroll.Y = 11 // half a row
	got := zones()
	if len(got) != comboRows+1 {
		t.Fatalf("%d zones for %d rows cut at both ends", len(got), comboRows)
	}
	for i, z := range got {
		if !z.Hover || z.Cursor != platform.CursorDefault || !z.Rect.In(d.view) ||
			d.rowAt(z.Rect.Min) != i || d.rowAt(z.Rect.Max.Sub(image.Pt(1, 1))) != i || i > 0 && z.Rect.Min.Y != got[i-1].Rect.Max.Y {
			t.Fatalf("zone %d is %+v", i, z)
		}
	}
	b.run(escape())
	if got := zones(); got != nil {
		t.Fatalf("closed again: %v", got)
	}
}
