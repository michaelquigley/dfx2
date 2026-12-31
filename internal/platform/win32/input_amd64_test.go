package win32

import (
	"errors"
	"reflect"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

func (f *systemModel) inputs() (out []platform.Input) {
	for _, e := range f.events {
		if e.Kind == platform.InputReceived {
			out = append(out, e.Input)
		}
	}
	return out
}

// lparam packs client coordinates as WM_MOUSEMOVE does, in two signed shorts.
func lparam[T int | int16](x, y T) uintptr { return uintptr(uint16(x)) | uintptr(uint16(y))<<16 }

func TestPointerEventsCopyLogicalCoordinatesAndTakeCapture(t *testing.T) {
	f := model(t)
	f.dpi = 192
	w := openContent(t, f, 7, 100, 100)
	f.keysDown = map[int32]bool{vkShift: true}
	windowMessage(&f.api, w.hwnd, wmMouseMove, 0, lparam(4, 4)) // hover: no widget uses it
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, lparam(20, 40))
	if f.capture != w.hwnd || !w.captured {
		t.Fatalf("capture %d captured=%t", f.capture, w.captured)
	}
	f.keysDown = map[int32]bool{vkControl: true, vkMenu: true}
	windowMessage(&f.api, w.hwnd, wmMouseMove, 0, lparam(-30, 3000)) // left of the window, under capture
	f.keysDown = nil
	windowMessage(&f.api, w.hwnd, wmLButtonUp, 0, lparam(-30, 3000))
	if f.capture != 0 || w.captured {
		t.Fatalf("release left capture %d captured=%t", f.capture, w.captured)
	}
	windowMessage(&f.api, w.hwnd, wmMouseMove, 0, lparam(8, 8)) // hover again
	want := []platform.Input{
		{Kind: platform.PointerDown, Button: platform.ButtonLeft, X: 10, Y: 20, Modifiers: platform.ModShift},
		{Kind: platform.PointerMove, X: -15, Y: 1500, Modifiers: platform.ModControl | platform.ModAlt},
		{Kind: platform.PointerUp, Button: platform.ButtonLeft, X: -15, Y: 1500},
	}
	if got := f.inputs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("input %+v\nwant %+v", got, want)
	}
}

// wparam packs a wheel delta into WM_MOUSEWHEEL's high word.
func wparam(delta int16) uintptr { return uintptr(uint16(delta)) << 16 }

// Both wheel messages carry screen coordinates and multiples of WHEEL_DELTA. The
// backend sends logical client coordinates and notches, positive up and to the
// right, with fractions from high-resolution wheels and touchpads.
func TestWheelMessagesBecomeLogicalNotchesAtClientCoordinates(t *testing.T) {
	f := model(t)
	f.dpi = 192
	f.screenOrigin = point{x: 1000, y: -200} // a monitor left of and above the primary
	w := openContent(t, f, 7, 100, 100)
	if windowMessage(&f.api, w.hwnd, wmMouseWheel, wparam(120)|mkControl, lparam(1040, -160)) != 0 {
		t.Fatal("wheel not handled")
	}
	f.keysDown = map[int32]bool{vkMenu: true}
	windowMessage(&f.api, w.hwnd, wmMouseWheel, wparam(-240), lparam(1000, -200))
	f.keysDown = nil
	windowMessage(&f.api, w.hwnd, wmMouseWheel, wparam(30), lparam(900, -300)) // outside the client area
	if windowMessage(&f.api, w.hwnd, wmMouseHWheel, wparam(120)|mkShift, lparam(1040, -160)) != 0 {
		t.Fatal("sideways wheel not handled")
	}
	windowMessage(&f.api, w.hwnd, wmMouseHWheel, wparam(-60), lparam(1000, -200))
	f.screenError = errors.New("no conversion")
	windowMessage(&f.api, w.hwnd, wmMouseWheel, wparam(120), lparam(1040, -160)) // dropped
	windowMessage(&f.api, w.hwnd, wmMouseHWheel, wparam(120), lparam(1040, -160))
	want := []platform.Input{
		{Kind: platform.Wheel, X: 20, Y: 20, Scroll: 1, Modifiers: platform.ModControl},
		{Kind: platform.Wheel, X: 0, Y: 0, Scroll: -2, Modifiers: platform.ModAlt},
		{Kind: platform.Wheel, X: -50, Y: -50, Scroll: 0.25},
		{Kind: platform.Wheel, X: 20, Y: 20, ScrollX: 1, Modifiers: platform.ModShift},
		{Kind: platform.Wheel, ScrollX: -0.5},
	}
	if got := f.inputs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("input %+v\nwant %+v", got, want)
	}
}

// Control and Shift come from the message, whatever the keyboard state says
// by the time it is dispatched; Alt, which the message lacks, from the keyboard.
func TestWheelModifiersFollowTheMessageNotTheLaterKeyboardState(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	f.keysDown = nil // Control and Shift released before dispatch
	windowMessage(&f.api, w.hwnd, wmMouseWheel, wparam(120)|mkControl|mkShift, lparam(10, 10))
	f.keysDown = map[int32]bool{vkControl: true, vkShift: true, vkMenu: true} // pressed since
	windowMessage(&f.api, w.hwnd, wmMouseWheel, wparam(120), lparam(10, 10))
	windowMessage(&f.api, w.hwnd, wmMouseHWheel, wparam(120), lparam(10, 10))
	want := []platform.Input{
		{Kind: platform.Wheel, X: 10, Y: 10, Scroll: 1, Modifiers: platform.ModControl | platform.ModShift},
		{Kind: platform.Wheel, X: 10, Y: 10, Scroll: 1, Modifiers: platform.ModAlt},
		{Kind: platform.Wheel, X: 10, Y: 10, ScrollX: 1, Modifiers: platform.ModAlt},
	}
	if got := f.inputs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("input %+v\nwant %+v", got, want)
	}
}

func TestOwnReleaseIsNotReportedAsACaptureLoss(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	windowMessage(&f.api, w.hwnd, wmLButtonUp, 0, 0)
	for _, in := range f.inputs() {
		if in.Kind == platform.CaptureLost {
			t.Fatal("the backend's own release read as a loss")
		}
	}
}

func TestNativeCodeTakingCaptureReportsALossOnce(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	f.api.setCapture(999) // a size/move loop, a menu, another window
	windowMessage(&f.api, w.hwnd, wmCaptureChanged, 0, 999)
	lost := 0
	for _, in := range f.inputs() {
		if in.Kind == platform.CaptureLost {
			lost++
		}
	}
	if lost != 1 || w.captured {
		t.Fatalf("losses %d captured=%t", lost, w.captured)
	}
	// With capture gone, motion stops and this window cannot release the new owner's.
	before := len(f.inputs())
	windowMessage(&f.api, w.hwnd, wmMouseMove, 0, lparam(1, 1))
	if err := f.b.ReleaseCapture(7); err != nil {
		t.Fatal(err)
	}
	if f.capture != 999 || len(f.inputs()) != before {
		t.Fatalf("capture %d inputs %+v", f.capture, f.inputs())
	}
}

func TestSecondWindowsPressTakesCaptureFromTheFirst(t *testing.T) {
	f := model(t)
	a := openContent(t, f, 7, 100, 100)
	b := openContent(t, f, 8, 100, 100)
	windowMessage(&f.api, a.hwnd, wmLButtonDown, 0, 0)
	windowMessage(&f.api, b.hwnd, wmLButtonDown, 0, 0)
	if a.captured || !b.captured || f.capture != b.hwnd {
		t.Fatalf("a=%t b=%t capture=%d", a.captured, b.captured, f.capture)
	}
	var lostOn []platform.ID
	for _, e := range f.events {
		if e.Kind == platform.InputReceived && e.Input.Kind == platform.CaptureLost {
			lostOn = append(lostOn, e.Window)
		}
	}
	if !reflect.DeepEqual(lostOn, []platform.ID{7}) {
		t.Fatalf("losses on %v", lostOn)
	}
}

func TestFocusLossReleasesCaptureAtOnce(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	windowMessage(&f.api, w.hwnd, wmSetFocus, 0, 0)
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	windowMessage(&f.api, w.hwnd, wmKillFocus, 0, 0)
	if f.capture != 0 || w.captured {
		t.Fatalf("capture %d captured=%t", f.capture, w.captured)
	}
	got := f.inputs()
	if got[0].Kind != platform.FocusGained || got[len(got)-1].Kind != platform.FocusLost {
		t.Fatalf("input %+v", got)
	}
	for _, in := range got {
		if in.Kind == platform.CaptureLost {
			t.Fatal("focus loss read as a capture loss too")
		}
	}
}

func TestReleaseCaptureEndsANativeCaptureAtGestureCancel(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	if err := f.b.ReleaseCapture(7); err != nil {
		t.Fatal(err)
	}
	if f.capture != 0 || w.captured {
		t.Fatalf("capture %d captured=%t", f.capture, w.captured)
	}
	if err := f.b.ReleaseCapture(7); err != nil { // nothing held: nothing to do
		t.Fatal(err)
	}
	if err := f.b.ReleaseCapture(99); err != nil { // a window already gone
		t.Fatal(err)
	}
}

func TestFailedReleaseCaptureReachesPump(t *testing.T) {
	f := model(t)
	fault := errors.New("capture fault")
	f.captureError = fault
	w := openContent(t, f, 7, 100, 100)
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	windowMessage(&f.api, w.hwnd, wmLButtonUp, 0, 0)
	if err := f.b.takeError(); !errors.Is(err, fault) {
		t.Fatalf("err %v", err)
	}
}

func TestKeysWidgetsUseAreDeliveredAndOthersAreLeftAlone(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	defaults := 0
	base := f.api.defWindow
	f.api.defWindow = func(hwnd, msg, wp, lp uintptr) uintptr {
		if msg == wmKeyDown || msg == wmKeyUp {
			defaults++
		}
		return base(hwnd, msg, wp, lp)
	}
	f.keysDown = map[int32]bool{vkShift: true}
	windowMessage(&f.api, w.hwnd, wmKeyDown, vkTab, 0)
	f.keysDown = nil
	for virtual, key := range map[uintptr]platform.Key{vkSpace: platform.KeySpace, vkUp: platform.KeyArrowUp, vkDown: platform.KeyArrowDown,
		vkLeft: platform.KeyArrowLeft, vkRight: platform.KeyArrowRight, vkPrior: platform.KeyPageUp, vkNext: platform.KeyPageDown, vkHome: platform.KeyHome, vkEnd: platform.KeyEnd,
		vkReturn: platform.KeyEnter, vkEscape: platform.KeyEscape} {
		f.events = nil
		windowMessage(&f.api, w.hwnd, wmKeyDown, virtual, 0)
		windowMessage(&f.api, w.hwnd, wmKeyUp, virtual, 0)
		want := []platform.Input{{Kind: platform.KeyDown, Key: key}, {Kind: platform.KeyUp, Key: key}}
		if got := f.inputs(); !reflect.DeepEqual(got, want) {
			t.Fatalf("key %#x: %+v", virtual, got)
		}
	}
	if defaults != 0 {
		t.Fatalf("%d handled keys reached DefWindowProc", defaults)
	}
	f.events = nil
	windowMessage(&f.api, w.hwnd, wmKeyDown, 'A', 0)
	windowMessage(&f.api, w.hwnd, wmKeyUp, 'A', 0)
	if got := f.inputs(); len(got) != 0 || defaults != 2 {
		t.Fatalf("a letter: inputs %+v defaults %d", got, defaults)
	}
}

func TestTheRightButtonIsDeliveredWithoutCapture(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	windowMessage(&f.api, w.hwnd, wmRButtonDown, 0, lparam(1, 2))
	windowMessage(&f.api, w.hwnd, wmRButtonUp, 0, lparam(1, 2))
	if f.capture != 0 || w.captured {
		t.Fatal("the right button captured")
	}
	want := []platform.Input{
		{Kind: platform.PointerDown, Button: platform.ButtonRight, X: 1, Y: 2}, {Kind: platform.PointerUp, Button: platform.ButtonRight, X: 1, Y: 2},
	}
	if got := f.inputs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("input %+v", got)
	}
}

// Either button captures. The other one, pressed and released during the drag,
// neither takes the capture again nor ends it.
func TestTheOtherButtonDoesNotEndADrag(t *testing.T) {
	left, middle := [2]uintptr{wmLButtonDown, wmLButtonUp}, [2]uintptr{wmMButtonDown, wmMButtonUp}
	for name, order := range map[string][2][2]uintptr{"left first": {left, middle}, "middle first": {middle, left}} {
		t.Run(name, func(t *testing.T) {
			f := model(t)
			w := openContent(t, f, 7, 100, 100)
			taken := 0
			setCapture := f.api.setCapture
			f.api.setCapture = func(hwnd uintptr) { taken++; setCapture(hwnd) }
			first, other := order[0], order[1]
			windowMessage(&f.api, w.hwnd, first[0], 0, lparam(5, 5))
			windowMessage(&f.api, w.hwnd, other[0], 0, lparam(6, 6))
			windowMessage(&f.api, w.hwnd, other[1], 0, lparam(6, 6))
			if f.capture != w.hwnd || !w.captured || taken != 1 {
				t.Fatalf("capture %d captured=%t taken %d", f.capture, w.captured, taken)
			}
			windowMessage(&f.api, w.hwnd, wmMouseMove, 0, lparam(-30, 300))
			windowMessage(&f.api, w.hwnd, first[1], 0, lparam(-30, 300))
			if f.capture != 0 || w.captured {
				t.Fatalf("release left capture %d captured=%t", f.capture, w.captured)
			}
			got := f.inputs()
			if len(got) != 5 || got[3].Kind != platform.PointerMove || got[3].X != -30 || got[4].Kind != platform.PointerUp || got[4].Y != 300 {
				t.Fatalf("input %+v", got)
			}
		})
	}
}

// A drag canceled before its button is up leaves the next press's capture alone.
func TestALateReleaseDoesNotEndTheNextPressesCapture(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	if err := f.b.ReleaseCapture(7); err != nil {
		t.Fatal(err)
	}
	windowMessage(&f.api, w.hwnd, wmMButtonDown, 0, 0)
	windowMessage(&f.api, w.hwnd, wmLButtonUp, 0, 0)
	if f.capture != w.hwnd || !w.captured {
		t.Fatal("the canceled drag's button-up ended the pan's capture")
	}
	windowMessage(&f.api, w.hwnd, wmMButtonUp, 0, 0)
	if f.capture != 0 || w.captured {
		t.Fatalf("capture %d captured=%t", f.capture, w.captured)
	}
}

// With CS_DBLCLKS a double-click message replaces the second press. Each button
// still delivers two presses, the left and middle ones under capture, and only the
// left adds the double-click.
func TestDoubleClickMessagesDeliverTheSecondPress(t *testing.T) {
	f := model(t)
	if f.classStyle&csDblClks == 0 {
		t.Fatalf("class style %#x", f.classStyle)
	}
	w := openContent(t, f, 7, 100, 100)
	for _, m := range []struct {
		down, up, double uintptr
		button           platform.Button
		captured         bool
		want             []platform.InputKind
	}{
		{wmLButtonDown, wmLButtonUp, wmLButtonDblClk, platform.ButtonLeft, true,
			[]platform.InputKind{platform.PointerDown, platform.PointerUp, platform.PointerDown, platform.DoubleClick, platform.PointerUp}},
		{wmRButtonDown, wmRButtonUp, wmRButtonDblClk, platform.ButtonRight, false,
			[]platform.InputKind{platform.PointerDown, platform.PointerUp, platform.PointerDown, platform.PointerUp}},
		{wmMButtonDown, wmMButtonUp, wmMButtonDblClk, platform.ButtonMiddle, true,
			[]platform.InputKind{platform.PointerDown, platform.PointerUp, platform.PointerDown, platform.PointerUp}},
	} {
		f.events = nil
		windowMessage(&f.api, w.hwnd, m.down, 0, lparam(3, 4))
		windowMessage(&f.api, w.hwnd, m.up, 0, lparam(3, 4))
		windowMessage(&f.api, w.hwnd, m.double, 0, lparam(3, 4))
		if w.captured != m.captured || (f.capture == w.hwnd) != m.captured {
			t.Errorf("button %d: captured=%t native %d", m.button, w.captured, f.capture)
		}
		windowMessage(&f.api, w.hwnd, m.up, 0, lparam(3, 4))
		var kinds []platform.InputKind
		for _, in := range f.inputs() {
			if in.Button != m.button || in.X != 3 || in.Y != 4 {
				t.Errorf("input %+v", in)
			}
			kinds = append(kinds, in.Kind)
		}
		if !reflect.DeepEqual(kinds, m.want) {
			t.Errorf("button %d delivered %v, want %v", m.button, kinds, m.want)
		}
	}
}

func TestOrdinaryAndClosingWindowsDeliverNoInput(t *testing.T) {
	f := model(t)
	if err := f.b.Create(5, platform.WindowOptions{Width: 10, Height: 10}); err != nil {
		t.Fatal(err)
	}
	ordinary := f.b.windows[5]
	windowMessage(&f.api, ordinary.hwnd, wmLButtonDown, 0, 0)
	windowMessage(&f.api, ordinary.hwnd, wmKeyDown, vkSpace, 0)
	windowMessage(&f.api, f.b.application.hwnd, wmLButtonDown, 0, 0)
	if f.capture != 0 || len(f.inputs()) != 0 {
		t.Fatalf("capture %d input %+v", f.capture, f.inputs())
	}
	w := openContent(t, f, 7, 100, 100)
	windowMessage(&f.api, w.hwnd, wmClose, 0, 0) // closing, not yet destroyed
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	windowMessage(&f.api, w.hwnd, wmKeyDown, vkSpace, 0)
	if f.capture != 0 || len(f.inputs()) != 0 {
		t.Fatalf("closing: capture %d input %+v", f.capture, f.inputs())
	}
	if err := f.b.Destroy(7); err != nil {
		t.Fatal(err)
	}
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	windowMessage(&f.api, w.hwnd, wmKeyDown, vkSpace, 0)
	if f.capture != 0 || len(f.inputs()) != 0 {
		t.Fatalf("after close: capture %d input %+v", f.capture, f.inputs())
	}
}

// The real size/move loop takes capture inside DefWindowProc; a gesture
// cancellation in a modal turn must not break it.
func TestReleaseCaptureCannotBreakASizeMoveLoopsCapture(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	windowMessage(&f.api, w.hwnd, wmEnterSizeMove, 0, 0)
	f.capture = 0
	f.api.setCapture(w.hwnd) // DefWindowProc's loop owns capture now, on the same window
	windowMessage(&f.api, w.hwnd, wmCaptureChanged, 0, w.hwnd)
	if w.captured {
		t.Fatal("the loop's capture read as ours")
	}
	if err := f.b.ReleaseCapture(7); err != nil {
		t.Fatal(err)
	}
	if f.capture != w.hwnd {
		t.Fatal("releasing a canceled gesture broke the loop's capture")
	}
}

func TestSetAndReleaseCaptureCountAsNativeOperations(t *testing.T) {
	f := model(t)
	w := openContent(t, f, 7, 100, 100)
	other := openContent(t, f, 8, 100, 100)
	windowMessage(&f.api, other.hwnd, wmEnterSizeMove, 0, 0)
	var depths []int
	setCapture, releaseCapture := f.api.setCapture, f.api.releaseCapture
	f.api.setCapture = func(hwnd uintptr) { depths = append(depths, f.b.modal.depth); setCapture(hwnd) }
	f.api.releaseCapture = func() error { depths = append(depths, f.b.modal.depth); return releaseCapture() }
	windowMessage(&f.api, w.hwnd, wmLButtonDown, 0, 0)
	windowMessage(&f.api, w.hwnd, wmLButtonUp, 0, 0)
	if !reflect.DeepEqual(depths, []int{1, 1}) {
		t.Fatalf("depths %v", depths)
	}
	windowMessage(&f.api, other.hwnd, wmExitSizeMove, 0, 0)
}
