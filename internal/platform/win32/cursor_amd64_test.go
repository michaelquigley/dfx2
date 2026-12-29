package win32

import (
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

const (
	sizeWE uintptr = 32644
	sizeNS uintptr = 32645
	arrow  uintptr = 32512
)

func gutter(x0, y0, x1, y1 int, c platform.Cursor) []platform.CursorZone {
	return []platform.CursorZone{{Rect: image.Rect(x0, y0, x1, y1), Cursor: c}}
}

func (f *systemModel) expectCursors(t *testing.T, what string, want ...uintptr) {
	t.Helper()
	if !slices.Equal(f.cursors, want) {
		t.Fatalf("%s: cursors %v, want %v", what, f.cursors, want)
	}
	f.cursors = nil
}

func TestSetCursorChoosesOnlyInsideAZoneOfTheClientArea(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 300, 200)
	f.screenOrigin, f.under = point{1000, -500}, w.hwnd
	at := func(x, y int32) { f.pointer = point{1000 + x, -500 + y} }
	hover := func(hit uintptr) uintptr { return windowMessage(&f.api, w.hwnd, wmSetCursor, w.hwnd, hit|0x200<<16) }

	at(52, 10)
	if hover(htClient) != 0 {
		t.Fatal("a window without zones keeps DefWindowProc's cursor")
	}
	f.expectCursors(t, "no zones")
	if err := f.b.SetCursorZones(7, gutter(50, 0, 56, 100, platform.CursorResizeHorizontal)); err != nil {
		t.Fatal(err)
	}
	f.expectCursors(t, "zone arrived under a stationary pointer", sizeWE)
	if hover(htClient) != 1 {
		t.Fatal("DefWindowProc would restore the arrow over a zone")
	}
	f.expectCursors(t, "hover", sizeWE)
	if hover(2) != 0 { // HTCAPTION: the frame's cursors stay native
		t.Fatal("a nonclient cursor was replaced")
	}
	at(57, 10)
	if hover(htClient) != 0 {
		t.Fatal("outside a zone DefWindowProc chooses")
	}
	f.expectCursors(t, "outside")
	at(52, 10)
	hover(htClient)
	f.cursors = nil
	f.b.SetCursorZones(7, nil)
	f.expectCursors(t, "zones withdrawn", arrow)
	if len(f.inputs()) != 0 {
		t.Fatalf("hover reached the core: %+v", f.inputs())
	}
}

func TestTheSharedCursorIsLeftAloneWhileThePointerIsElsewhere(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 300, 200)
	zones := gutter(0, 0, 300, 200, platform.CursorResizeVertical)
	f.pointer, f.under = point{10, 10}, w.hwnd+1 // another window on top
	f.b.SetCursorZones(7, zones)
	f.under = w.hwnd
	f.pointer = point{-4, 10} // this window's frame
	f.b.SetCursorZones(7, nil)
	f.b.SetCursorZones(7, zones)
	f.pointer, f.pointerError = point{10, 10}, errors.New("secure desktop")
	f.b.SetCursorZones(7, nil)
	f.b.SetCursorZones(7, zones)
	f.expectCursors(t, "pointer elsewhere")
	if err := f.b.Wake(); err != nil {
		t.Fatal(err)
	}
	if err := f.b.Pump(); err != nil {
		t.Fatalf("an unavailable pointer failed the application: %v", err)
	}
}

func TestCaptureHoldsTheCursorUntilItEnds(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 300, 200)
	zones := gutter(50, 0, 56, 100, platform.CursorResizeHorizontal)
	f.pointer, f.under = point{200, 10}, w.hwnd
	f.b.SetCursorZones(7, zones)
	f.cursors = nil
	press := func() {
		windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, lparam(52, 10))
		f.expectCursors(t, "press in a zone, hovered or not", sizeWE)
	}
	press()
	windowMessage(&f.api, w.hwnd, wmMouseMove, 1, lparam(250, 10))
	f.b.SetCursorZones(7, gutter(80, 0, 86, 100, platform.CursorResizeHorizontal))
	if windowMessage(&f.api, w.hwnd, wmSetCursor, w.hwnd, htClient) != 1 {
		t.Fatal("a held cursor was given up")
	}
	f.expectCursors(t, "during the drag")
	windowMessage(&f.api, w.hwnd, wmLButtonUp, 0, lparam(250, 10))
	f.expectCursors(t, "release outside", arrow)

	f.b.SetCursorZones(7, zones)
	f.cursors = nil
	press()
	if err := f.b.ReleaseCapture(7); err != nil {
		t.Fatal(err)
	}
	f.expectCursors(t, "cancel", arrow)
	press()
	f.capture = 0
	windowMessage(&f.api, w.hwnd, wmCaptureChanged, 0, 0)
	f.expectCursors(t, "capture taken away", arrow)
	f.pointer = point{53, 11}
	press()
	windowMessage(&f.api, w.hwnd, wmLButtonUp, 0, lparam(53, 11))
	f.expectCursors(t, "release inside", sizeWE)
}

func TestAnotherWindowsZonesWaitOutADrag(t *testing.T) {
	f := model(t)
	a, b := openContent(t, f, 7, 300, 200), openContent(t, f, 8, 300, 200)
	f.b.SetCursorZones(7, gutter(50, 0, 56, 100, platform.CursorResizeHorizontal))
	windowMessage(&f.api, a.hwnd, wmLButtonDown, 0, lparam(52, 10))
	f.cursors = nil
	f.pointer, f.under = point{102, 10}, b.hwnd // the drag has crossed into b
	f.b.SetCursorZones(8, gutter(100, 0, 106, 100, platform.CursorResizeVertical))
	f.b.SetCursorZones(8, gutter(200, 0, 206, 100, platform.CursorResizeVertical))
	f.b.SetCursorZones(8, gutter(101, 0, 107, 100, platform.CursorResizeVertical))
	f.expectCursors(t, "b's zones during a's drag")
	windowMessage(&f.api, a.hwnd, wmLButtonUp, 0, lparam(400, 10))
	f.cursors = nil
	// b kept its latest zones for the first pointer message it gets.
	if windowMessage(&f.api, b.hwnd, wmSetCursor, b.hwnd, htClient) != 1 {
		t.Fatal("b lost the zones it was given during the drag")
	}
	f.expectCursors(t, "b after the drag", sizeNS)
}

// hoverRows are three rows of 20 pixels, as an open list gives them, next to a
// strip that is none.
func hoverRows(top int) (zones []platform.CursorZone) {
	for y := top; y < top+60; y += 20 {
		zones = append(zones, platform.CursorZone{Rect: image.Rect(5, y, 90, y+20), Hover: true})
	}
	return zones
}

func refreshed(in platform.Input) bool { return in.Refreshed }

// moves takes the positions reported since the last call, which must all be motion.
func (f *systemModel) moves(t *testing.T) (at [][2]float64) {
	t.Helper()
	for _, in := range f.inputs() {
		if in.Kind != platform.PointerMove {
			t.Errorf("hover reported %+v", in)
		}
		at = append(at, [2]float64{in.X, in.Y})
	}
	f.events = nil
	return at
}

func TestHoverReachesTheCoreOnlyWhenItsZoneChanges(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 300, 200)
	f.pointer, f.under = point{200, 5}, w.hwnd
	f.events = nil
	step := func(what string, msg, wp uintptr, x, y int, want ...[2]float64) {
		t.Helper()
		windowMessage(&f.api, w.hwnd, msg, wp, lparam(x, y))
		if slices.ContainsFunc(f.inputs(), refreshed) {
			t.Fatalf("%s: motion marked as looked up", what)
		}
		if at := f.moves(t); !slices.Equal(at, want) {
			t.Fatalf("%s: motion %v, want %v", what, at, want)
		}
	}
	away := [2]float64{platform.PointerAway, platform.PointerAway}
	step("without zones", wmMouseMove, 0, 10, 5)
	f.b.SetCursorZones(7, hoverRows(0))
	step("into the first row", wmMouseMove, 0, 10, 5, [2]float64{10, 5})
	step("along it", wmMouseMove, 0, 80, 19)
	step("into the second", wmMouseMove, 0, 80, 20, [2]float64{80, 20})
	step("off the rows", wmMouseMove, 0, 90, 20, [2]float64{90, 20})
	step("elsewhere off them", wmMouseMove, 0, 95, 3)
	step("into the third", wmMouseMove, 0, 10, 41, [2]float64{10, 41})
	if !slices.Equal(f.tracked, []uintptr{w.hwnd}) {
		t.Fatalf("asked %v to report leaving, want one request until it is answered", f.tracked)
	}
	step("leaving", wmMouseLeave, 0, 0, 0, away)
	step("back again", wmMouseMove, 0, 10, 42, [2]float64{10, 42})
	if len(f.tracked) != 2 {
		t.Fatalf("%d requests after coming back", len(f.tracked))
	}
	step("leaving again", wmMouseLeave, 0, 0, 0, away)

	// A press reports all of its motion, and the release leaves the row known.
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, lparam(10, 43))
	f.events = nil
	step("dragging in a row", wmMouseMove, 1, 10, 44, [2]float64{10, 44})
	step("an unexpected departure under capture", wmMouseLeave, 0, 0, 0)
	f.pointer = point{10, 45}
	windowMessage(&f.api, w.hwnd, wmLButtonUp, 0, lparam(10, 45))
	f.events = nil
	step("after the release", wmMouseMove, 0, 10, 46)

	f.b.SetCursorZones(7, nil)
	f.tracked = nil
	step("with the list closed", wmMouseMove, 0, 10, 5)
	step("leaving a closed list", wmMouseLeave, 0, 0, 0)
	step("moving on", wmMouseMove, 0, 10, 30)
	if f.tracked != nil {
		t.Fatal("a window without rows asked to hear about leaving")
	}
}

func TestRowsThatMoveUnderAStationaryPointerReportItOnce(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 300, 200)
	f.pointer, f.under = point{10, 45}, w.hwnd
	step := func(what string, zones []platform.CursorZone, want ...[2]float64) {
		t.Helper()
		f.events = nil
		f.b.SetCursorZones(7, zones)
		if in := f.inputs(); len(in) > 0 && in[0].X != platform.PointerAway && !in[0].Refreshed {
			t.Fatalf("%s: a pointer that did not move is reported as moving", what)
		}
		if at := f.moves(t); !slices.Equal(at, want) {
			t.Fatalf("%s: motion %v, want %v", what, at, want)
		}
	}
	step("a list opened under the pointer", hoverRows(0), [2]float64{10, 45})
	if len(f.tracked) != 1 {
		t.Fatal("leaving without another move would go unnoticed")
	}
	f.pointer = point{10, 58} // within the row: the core still has (10, 45)
	windowMessage(&f.api, w.hwnd, wmMouseMove, 0, lparam(10, 58))
	step("a scroll by a whole row", hoverRows(20))
	step("a scroll that parts them", hoverRows(10), [2]float64{10, 58})
	f.under = w.hwnd + 1
	step("the pointer over another window", hoverRows(0), [2]float64{platform.PointerAway, platform.PointerAway})

	f.under = w.hwnd
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, lparam(10, 5))
	step("during a press, which reports its own motion", hoverRows(5))
}

// At 175% some pixels come back one less after the trip through logical units.
// Hover must follow the core's reading, or a row could light late.
func TestHoverUsesThePixelTheCoreSees(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 300, 200)
	w.dpi = 168
	f.pointer, f.under = point{200, 5}, w.hwnd
	zones := []platform.CursorZone{{Rect: image.Rect(0, 0, 90, 61), Hover: true}, {Rect: image.Rect(0, 61, 90, 100), Hover: true}}
	f.b.SetCursorZones(7, zones)
	f.events = nil
	for y := 55; y < 70; y++ {
		windowMessage(&f.api, w.hwnd, wmMouseMove, 0, lparam(10, y))
	}
	at := f.moves(t)
	if len(at) != 2 || !platform.Pixel(at[1][0], at[1][1], 1.75).In(zones[1].Rect) {
		t.Fatalf("motion %v", at)
	}
}
