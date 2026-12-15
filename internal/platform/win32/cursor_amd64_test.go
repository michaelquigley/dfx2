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
