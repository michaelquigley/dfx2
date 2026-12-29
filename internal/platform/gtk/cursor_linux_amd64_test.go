package gtk

import (
	"image"
	"reflect"
	"slices"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// fakePointer stands in for the calls cursor zones make: one area window with
// an event mask, one pointer position, and every cursor set on the window.
type fakePointer struct {
	x, y    int32
	mask    int32
	queries int
	under   uintptr // the window under the pointer; the area's is 20
	set     []uintptr
}

// Cursors are handed out by name, so a test can read a shape off the trace.
const (
	horizontal uintptr = 71
	vertical   uintptr = 72
)

// areaEvents is some mask without plain motion (GDK_BUTTON_PRESS_MASK).
const areaEvents int32 = 1 << 8

func installPointer(t *testing.T) *fakePointer {
	t.Helper()
	p := &fakePointer{mask: areaEvents}
	n.widgetWindow = func(uintptr) uintptr { return 20 }
	n.windowAtPointer = func(_ uintptr, x, y *float64) uintptr {
		p.queries++
		*x, *y = float64(p.x), float64(p.y)
		return p.under
	}
	n.displayDefault = func() uintptr { return 21 }
	n.defaultSeat = func(uintptr) uintptr { return 22 }
	n.seatPointer = func(uintptr) uintptr { return 23 }
	n.windowEvents = func(uintptr) int32 { return p.mask }
	n.windowSetEvents = func(_ uintptr, mask int32) { p.mask = mask }
	n.cursorNew = func(_ uintptr, name string) uintptr {
		return map[string]uintptr{"ew-resize": horizontal, "ns-resize": vertical}[name]
	}
	n.windowSetCursor = func(_, cursor uintptr) { p.set = append(p.set, cursor) }
	n.devicePosition = func(_, _ uintptr, x, y *int32, _ uintptr) uintptr {
		p.queries++
		*x, *y = p.x, p.y
		return 0
	}
	return p
}

func (p *fakePointer) expect(t *testing.T, what string, want ...uintptr) {
	t.Helper()
	if len(p.set) != len(want) || len(want) > 0 && !reflect.DeepEqual(p.set, want) {
		t.Fatalf("%s: cursors %v, want %v", what, p.set, want)
	}
	p.set = nil
}

func zone(x0, y0, x1, y1 int, c platform.Cursor) platform.CursorZone {
	return platform.CursorZone{Rect: image.Rect(x0, y0, x1, y1), Cursor: c}
}

func TestHoverOverCursorZonesChangesTheCursorAndNeverQueuesInput(t *testing.T) {
	replaceNative(t)
	p := installPointer(t)
	events := installEvents(t,
		nativeEvent{kind: gdkMotionNotify, x: 50, y: 5},    // physical 75, in the horizontal zone
		nativeEvent{kind: gdkMotionNotify, x: 52, y: 5},    // still in it
		nativeEvent{kind: gdkMotionNotify, x: 5, y: 40},    // physical 60, in the vertical zone
		nativeEvent{kind: gdkMotionNotify, x: 5, y: 42.67}, // just past it
	)
	b, got := inputBackend(t)
	b.windows[7].reported.Scale = 1.5

	// Without zones the backend neither tracks motion nor asks for the pointer.
	if err := b.SetCursorZones(7, nil); err != nil || p.mask != areaEvents || p.queries != 0 {
		t.Fatalf("no zones: err=%v mask=%#x queries=%d", err, p.mask, p.queries)
	}
	b.SetCursorZones(7, []platform.CursorZone{
		zone(75, 0, 84, 30, platform.CursorResizeHorizontal), zone(0, 60, 60, 64, platform.CursorResizeVertical)})
	if p.mask != areaEvents|gdkHoverMask {
		t.Fatalf("mask with zones %#x", p.mask)
	}
	p.expect(t, "pointer outside the new zones")
	for _, event := range events {
		if b.input(7, event) != 0 {
			t.Error("hover was stopped")
		}
	}
	p.expect(t, "hover", horizontal, vertical, 0)
	if len(*got) != 0 {
		t.Fatalf("hover queued %+v", *got)
	}
	b.SetCursorZones(7, nil)
	if p.mask != areaEvents {
		t.Fatalf("mask after the last zone %#x", p.mask)
	}
}

func TestAStationaryPointerGetsTheCursorOfZonesThatArriveUnderIt(t *testing.T) {
	replaceNative(t)
	p := installPointer(t)
	b, _ := inputBackend(t)
	b.windows[7].reported.Scale = 1
	p.x, p.y = 12, 12
	b.SetCursorZones(7, []platform.CursorZone{zone(10, 0, 16, 40, platform.CursorResizeHorizontal)})
	p.expect(t, "zone arrived", horizontal)
	b.SetCursorZones(7, []platform.CursorZone{zone(30, 0, 36, 40, platform.CursorResizeHorizontal)})
	p.expect(t, "zone moved away", 0)
	b.SetCursorZones(7, []platform.CursorZone{zone(10, 0, 16, 40, platform.CursorResizeHorizontal)})
	b.SetCursorZones(7, nil)
	p.expect(t, "zones withdrawn", horizontal, 0)
}

func TestAPressHoldsItsCursorUntilReleaseOrCancellation(t *testing.T) {
	replaceNative(t)
	p := installPointer(t)
	events := installEvents(t,
		nativeEvent{kind: gdkButtonPress, x: 12, y: 5, button: 1},
		nativeEvent{kind: gdkMotionNotify, x: 300, y: -90, state: gdkButton1Mask},
		nativeEvent{kind: gdkButtonRelease, x: 300, y: -90, button: 1},
	)
	b, got := inputBackend(t)
	b.windows[7].reported.Scale = 1
	gutter := []platform.CursorZone{zone(10, 0, 16, 40, platform.CursorResizeHorizontal)}
	p.x, p.y = 200, 5
	b.SetCursorZones(7, gutter)
	p.expect(t, "pointer away")

	b.input(7, events[0]) // no hover first
	p.expect(t, "press in a zone", horizontal)
	b.input(7, events[1])
	b.SetCursorZones(7, []platform.CursorZone{zone(40, 0, 46, 40, platform.CursorResizeHorizontal)})
	p.expect(t, "drag outside the zone")
	b.input(7, events[2])
	p.expect(t, "release outside every zone", 0)
	if len(*got) != 3 {
		t.Fatalf("a drag reports press, motion and release, got %+v", *got)
	}

	// A canceled gesture and a lost grab both return to what the pointer is over.
	for name, end := range map[string]func(){
		"cancel":     func() { b.ReleaseCapture(7) },
		"grab-break": func() { b.inputEdge(7, platform.CaptureLost) },
	} {
		b.SetCursorZones(7, gutter)
		b.input(7, events[0])
		p.set = nil
		end()
		p.expect(t, name, 0)
	}
}

// hoverRows are three rows of 20 physical pixels, as an open list gives them,
// next to a strip that is none.
func hoverRows(top int) (zones []platform.CursorZone) {
	for y := top; y < top+60; y += 20 {
		zones = append(zones, platform.CursorZone{Rect: image.Rect(5, y, 90, y+20), Hover: true})
	}
	return zones
}

func refreshed(in platform.Input) bool { return in.Refreshed }

// moves takes the reported positions, which must all be motion.
func moves(t *testing.T, got *[]platform.Input) (at [][2]float64) {
	t.Helper()
	for _, in := range *got {
		if in.Kind != platform.PointerMove {
			t.Errorf("hover reported %+v", in)
		}
		at = append(at, [2]float64{in.X, in.Y})
	}
	*got = nil
	return at
}

func TestHoverReachesTheCoreOnlyWhenItsZoneChanges(t *testing.T) {
	replaceNative(t)
	p := installPointer(t)
	p.x, p.y, p.under = 100, 5, 20
	steps := []struct {
		what     string
		event    nativeEvent
		reported bool
	}{
		{"into the first row", nativeEvent{kind: gdkMotionNotify, x: 10, y: 5}, true},
		{"along it", nativeEvent{kind: gdkMotionNotify, x: 40, y: 9.5}, false},
		{"into the second", nativeEvent{kind: gdkMotionNotify, x: 40, y: 13}, true},
		{"off the rows", nativeEvent{kind: gdkMotionNotify, x: 46, y: 13}, true},
		{"elsewhere off them", nativeEvent{kind: gdkMotionNotify, x: 47, y: 2}, false},
		{"into the third", nativeEvent{kind: gdkMotionNotify, x: 40, y: 21}, true},
		{"dragging in it", nativeEvent{kind: gdkMotionNotify, x: 40, y: 22, state: gdkButton1Mask}, true},
		{"leaving during a drag", nativeEvent{kind: gdkLeaveNotify, x: 40, y: 22, state: gdkButton1Mask}, false},
		{"where the drag left it", nativeEvent{kind: gdkMotionNotify, x: 40, y: 24}, false},
	}
	var native []nativeEvent
	for _, s := range steps {
		native = append(native, s.event)
	}
	events := installEvents(t, append(native, nativeEvent{kind: gdkLeaveNotify, x: 40, y: 21}, nativeEvent{kind: gdkEnterNotify, x: 40, y: 2})...)
	leave, enter := events[len(steps)], events[len(steps)+1]
	b, got := inputBackend(t)
	b.windows[7].reported.Scale = 2
	b.input(7, events[0])
	b.SetCursorZones(7, hoverRows(0))
	if at := moves(t, got); at != nil || p.mask != areaEvents|gdkHoverMask {
		t.Fatalf("before the pointer moves: motion %v, mask %#x", at, p.mask)
	}
	for i, s := range steps {
		b.input(7, events[i])
		if slices.ContainsFunc(*got, refreshed) {
			t.Fatalf("%s: motion marked as looked up", s.what)
		}
		if at := moves(t, got); (at != nil) != s.reported || s.reported && at[0] != [2]float64{s.event.x, s.event.y} {
			t.Fatalf("%s: motion %v, want it reported %t", s.what, at, s.reported)
		}
	}
	// Another window can cover the row, so leaving reports no position in it.
	b.input(7, leave)
	b.input(7, leave)
	if at := moves(t, got); !reflect.DeepEqual(at, [][2]float64{{platform.PointerAway, platform.PointerAway}}) {
		t.Fatalf("leaving twice reported %v", at)
	}
	b.input(7, enter) // which Wayland follows with no motion
	b.input(7, enter)
	if at := moves(t, got); !reflect.DeepEqual(at, [][2]float64{{40, 2}}) {
		t.Fatalf("entering onto a row reported %v", at)
	}
	b.input(7, leave)
	moves(t, got)
	p.expect(t, "rows keep the default cursor")

	b.SetCursorZones(7, nil)
	for i := range 6 {
		b.input(7, events[i])
	}
	b.input(7, leave)
	if at := moves(t, got); at != nil || p.mask != areaEvents {
		t.Fatalf("with the list closed: motion %v, mask %#x", at, p.mask)
	}
}

func TestRowsThatMoveUnderAStationaryPointerReportItOnce(t *testing.T) {
	replaceNative(t)
	p := installPointer(t)
	events := installEvents(t, nativeEvent{kind: gdkMotionNotify, x: 10, y: 5}, nativeEvent{kind: gdkMotionNotify, x: 10, y: 18},
		nativeEvent{kind: gdkButtonPress, x: 10, y: 45, button: 1}, nativeEvent{kind: gdkButtonRelease, x: 10, y: 45, button: 1})
	b, got := inputBackend(t)
	b.windows[7].reported.Scale = 1
	step := func(what string, zones []platform.CursorZone, want ...[2]float64) {
		t.Helper()
		b.SetCursorZones(7, zones)
		if len(*got) > 0 && !slices.ContainsFunc(*got, refreshed) {
			t.Fatalf("%s: a pointer that did not move is reported as moving", what)
		}
		if at := moves(t, got); !slices.Equal(at, want) {
			t.Fatalf("%s: motion %v, want %v", what, at, want)
		}
	}
	away := [2]float64{platform.PointerAway, platform.PointerAway}
	p.x, p.y, p.under = 10, 45, 20
	step("a list opened under the pointer", hoverRows(0), [2]float64{10, 45})
	b.input(7, events[0])
	moves(t, got)
	b.input(7, events[1]) // within the row: the core still has (10, 5)
	p.y = 18
	step("a scroll that moves both into the second row", hoverRows(-20))
	step("a scroll that parts them", hoverRows(-30), [2]float64{10, 18})
	p.under = 99
	step("the pointer over another window", hoverRows(-40), away)

	p.under = 20
	b.input(7, events[2])
	*got = nil
	p.y = 5
	step("during a press, which reports its own motion", hoverRows(0))
	b.input(7, events[3])
	*got = nil
	step("no list", nil)
}
