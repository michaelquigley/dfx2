package gtk

import (
	"image"
	"reflect"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// fakePointer stands in for the calls cursor zones make: one area window with
// an event mask, one pointer position, and every cursor set on the window.
type fakePointer struct {
	x, y    int32
	mask    int32
	queries int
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
	if p.mask != areaEvents|gdkPointerMotion {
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
