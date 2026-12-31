package gtk

import (
	"reflect"
	"slices"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// nativeEvent stands in for a GdkEvent read through GDK's accessors. Event
// addresses are handed out by index, so nothing depends on struct layout.
type nativeEvent struct {
	kind    int32
	x, y    float64
	button  uint32
	keyval  uint32
	state   uint32
	keycode uint16
	time    uint32
	// Scroll: a discrete direction, or smooth deltas when smooth is set.
	direction        uint32
	smooth, emulated bool
	dx, dy           float64
}

func installEvents(t *testing.T, events ...nativeEvent) []uintptr {
	t.Helper()
	at := func(event uintptr) nativeEvent { return events[event-1] }
	n.eventType = func(e uintptr) int32 { return at(e).kind }
	n.eventCoords = func(e uintptr, x, y *float64) int32 { *x, *y = at(e).x, at(e).y; return 1 }
	n.eventButton = func(e uintptr, button *uint32) int32 { *button = at(e).button; return 1 }
	n.eventKeyval = func(e uintptr, keyval *uint32) int32 { *keyval = at(e).keyval; return 1 }
	n.eventState = func(e uintptr, state *uint32) int32 { *state = at(e).state; return 1 }
	n.eventKeycode = func(e uintptr, keycode *uint16) int32 { *keycode = at(e).keycode; return 1 }
	n.eventTime = func(e uintptr) uint32 { return at(e).time }
	n.eventScrollDirection = func(e uintptr, direction *uint32) int32 {
		if at(e).smooth {
			return 0
		}
		*direction = at(e).direction
		return 1
	}
	n.eventScrollDeltas = func(e uintptr, dx, dy *float64) int32 {
		if !at(e).smooth {
			return 0
		}
		*dx, *dy = at(e).dx, at(e).dy
		return 1
	}
	n.eventEmulated = func(e uintptr) int32 {
		if at(e).emulated {
			return 1
		}
		return 0
	}
	n.grabFocus = func(uintptr) {}
	addresses := make([]uintptr, len(events))
	for i := range events {
		addresses[i] = uintptr(i + 1)
	}
	return addresses
}

func inputBackend(t *testing.T) (*Backend, *[]platform.Input) {
	t.Helper()
	b := contentBackend()
	var got []platform.Input
	b.sink = func(e platform.Event) {
		if e.Kind != platform.InputReceived || e.Window != 7 {
			t.Errorf("event %+v", e)
		}
		got = append(got, e.Input)
	}
	return b, &got
}

func TestNativeEventsBecomeCopiedLogicalInput(t *testing.T) {
	replaceNative(t)
	events := installEvents(t,
		nativeEvent{kind: gdkButtonPress, x: 10.5, y: -3, button: 1, state: gdkShiftMask},
		nativeEvent{kind: gdkMotionNotify, x: -40, y: 900, state: gdkButton1Mask | gdkControlMask | gdkMod1Mask},
		nativeEvent{kind: gdkButtonRelease, x: -40, y: 900, button: 1},
		nativeEvent{kind: gdkButtonPress, x: 1, y: 2, button: 3},
		nativeEvent{kind: gdkKeyPress, keyval: 0xfe20, state: gdkShiftMask}, // ISO_Left_Tab
		nativeEvent{kind: gdkKeyRelease, keyval: 0x20},
		nativeEvent{kind: gdkKeyPress, keyval: 0xff9a}, // KP_Prior
	)
	b, got := inputBackend(t)
	for _, event := range events {
		if handled := b.input(7, event); handled != 1 {
			t.Errorf("event %d not stopped", event)
		}
	}
	want := []platform.Input{
		{Kind: platform.PointerDown, Button: platform.ButtonLeft, X: 10.5, Y: -3, Modifiers: platform.ModShift},
		{Kind: platform.PointerMove, X: -40, Y: 900, Modifiers: platform.ModControl | platform.ModAlt},
		{Kind: platform.PointerUp, Button: platform.ButtonLeft, X: -40, Y: 900},
		{Kind: platform.PointerDown, Button: platform.ButtonRight, X: 1, Y: 2},
		{Kind: platform.KeyDown, Key: platform.KeyTab, Modifiers: platform.ModShift},
		{Kind: platform.KeyUp, Key: platform.KeySpace},
		{Kind: platform.KeyDown, Key: platform.KeyPageUp},
	}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("input %+v\nwant %+v", *got, want)
	}
}

// GDK sends a double-click after its second plain press, and a triple-click's
// extra press after its third.
func TestADoubleClickFollowsItsSecondPress(t *testing.T) {
	replaceNative(t)
	press := nativeEvent{kind: gdkButtonPress, x: 3, y: 4, button: 1}
	release := nativeEvent{kind: gdkButtonRelease, x: 3, y: 4, button: 1}
	double := nativeEvent{kind: gdkDoublePress, x: 3, y: 4, button: 1}
	triple := nativeEvent{kind: 6, x: 3, y: 4, button: 1}
	b, got := inputBackend(t)
	for _, event := range installEvents(t, press, release, press, double, release, press, triple) {
		b.input(7, event)
	}
	var kinds []platform.InputKind
	for _, in := range *got {
		if in.Button != platform.ButtonLeft || in.X != 3 || in.Y != 4 {
			t.Fatalf("input %+v", in)
		}
		kinds = append(kinds, in.Kind)
	}
	want := []platform.InputKind{platform.PointerDown, platform.PointerUp, platform.PointerDown, platform.DoubleClick, platform.PointerUp, platform.PointerDown}
	if !slices.Equal(kinds, want) {
		t.Fatalf("kinds %v, want %v", kinds, want)
	}
}

func TestEveryKeyAWidgetUsesIsMappedToItsOwnKey(t *testing.T) {
	want := map[platform.Key]int{platform.KeyTab: 2, platform.KeySpace: 2, platform.KeyArrowUp: 2, platform.KeyArrowDown: 2,
		platform.KeyArrowLeft: 2, platform.KeyArrowRight: 2, platform.KeyPageUp: 2, platform.KeyPageDown: 2, platform.KeyHome: 2, platform.KeyEnd: 2, platform.KeyEnter: 2, platform.KeyEscape: 1}
	got := map[platform.Key]int{}
	for _, key := range gdkKeys {
		got[key]++
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("key values per key %v", got)
	}
}

func TestOtherEventsKeepTheirNativeMeaningAndRequestNoFrame(t *testing.T) {
	replaceNative(t)
	events := installEvents(t,
		nativeEvent{kind: gdkKeyPress, keyval: 0x61},     // a letter
		nativeEvent{kind: gdkKeyRelease, keyval: 0xffbe}, // F1
		nativeEvent{kind: gdkButtonPress, button: 8},     // a side button
		nativeEvent{kind: gdkDoublePress, button: 3},     // only the left button double-clicks
		nativeEvent{kind: 6, button: 1},                  // GDK_3BUTTON_PRESS
	)
	b, got := inputBackend(t)
	for _, event := range events {
		if handled := b.input(7, event); handled != 0 {
			t.Errorf("event %d was stopped", event)
		}
	}
	if len(*got) != 0 {
		t.Fatalf("input %+v", *got)
	}
}

// Motion reaches the core while the left or middle button is held, whichever was
// pressed first, and the first press holds the cursor until both are up.
func TestEitherDragButtonReportsMotionUntilBothAreUp(t *testing.T) {
	for _, order := range [][2]uint32{{1, 2}, {2, 1}} {
		replaceNative(t)
		installPointer(t)
		mask := map[uint32]uint32{1: gdkButton1Mask, 2: gdkButton2Mask}
		first, other := mask[order[0]], mask[order[1]]
		b, got := inputBackend(t)
		b.windows[7].reported.Scale = 1
		for i, event := range installEvents(t,
			nativeEvent{kind: gdkButtonPress, x: 1, y: 1, button: order[0]},
			nativeEvent{kind: gdkMotionNotify, x: 2, y: 2, state: first},
			nativeEvent{kind: gdkButtonPress, x: 2, y: 2, button: order[1], state: first},
			nativeEvent{kind: gdkButtonRelease, x: 2, y: 2, button: order[1], state: first | other},
			nativeEvent{kind: gdkMotionNotify, x: -40, y: 900, state: first},
			nativeEvent{kind: gdkButtonRelease, x: -40, y: 900, button: order[0], state: first},
			nativeEvent{kind: gdkMotionNotify, x: 5, y: 5},
		) {
			b.input(7, event)
			if held := b.windows[7].cursorHeld; held != (i < 5) {
				t.Errorf("buttons %v after event %d: cursor held %t", order, i, held)
			}
		}
		var kinds []platform.InputKind
		for _, in := range *got {
			kinds = append(kinds, in.Kind)
		}
		want := []platform.InputKind{platform.PointerDown, platform.PointerMove, platform.PointerDown, platform.PointerUp, platform.PointerMove, platform.PointerUp}
		if !slices.Equal(kinds, want) || (*got)[4].X != -40 || (*got)[4].Y != 900 {
			t.Errorf("buttons %v: input %+v", order, *got)
		}
	}
}

func TestPressGrabsKeyboardFocusForTheDrawingArea(t *testing.T) {
	replaceNative(t)
	events := installEvents(t, nativeEvent{kind: gdkButtonPress, button: 1})
	var grabbed []uintptr
	n.grabFocus = func(widget uintptr) { grabbed = append(grabbed, widget) }
	b, _ := inputBackend(t)
	b.input(7, events[0])
	if !slices.Equal(grabbed, []uintptr{12}) {
		t.Fatalf("focus grabbed on %v", grabbed)
	}
}

func TestFocusAndGrabEdgesAreDelivered(t *testing.T) {
	replaceNative(t)
	b, got := inputBackend(t)
	b.inputEdge(7, platform.FocusGained)
	b.inputEdge(7, platform.CaptureLost)
	b.inputEdge(7, platform.FocusLost)
	want := []platform.Input{{Kind: platform.FocusGained}, {Kind: platform.CaptureLost}, {Kind: platform.FocusLost}}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("input %+v", *got)
	}
}

func TestClosingAndDestroyedWindowsSealInput(t *testing.T) {
	replaceNative(t)
	events := installEvents(t, nativeEvent{kind: gdkButtonPress, button: 1})
	for name, seal := range map[string]func(*window){
		"closing":   func(w *window) { w.closing = true },
		"destroyed": func(w *window) { w.destroyed = true },
	} {
		t.Run(name, func(t *testing.T) {
			b, got := inputBackend(t)
			seal(b.windows[7])
			b.input(7, events[0])
			b.inputEdge(7, platform.FocusLost)
			if len(*got) != 0 {
				t.Fatalf("sealed window delivered %+v", *got)
			}
		})
	}
	b, got := inputBackend(t)
	delete(b.windows, 7)
	b.input(7, events[0])
	b.inputEdge(7, platform.FocusLost)
	if len(*got) != 0 {
		t.Fatalf("absent window delivered %+v", *got)
	}
}

func TestContentCreationPreparesInputBeforeShowing(t *testing.T) {
	replaceNative(t)
	var order []string
	var signals []string
	var mask int32
	b := &Backend{windows: make(map[platform.ID]*window)}
	n.windowNew = func(int32) uintptr { return 11 }
	n.drawingAreaNew = func() uintptr { return 12 }
	n.ref = func(o uintptr) uintptr { return o }
	n.containerAdd = func(uintptr, uintptr) { order = append(order, "add") }
	n.addEvents = func(area uintptr, m int32) { mask = m; order = append(order, "mask") }
	n.setCanFocus = func(area uintptr, on int32) {
		if on != 1 {
			t.Error("area not focusable")
		}
		order = append(order, "focusable")
	}
	n.grabFocus = func(uintptr) { order = append(order, "focus") }
	n.connect = func(object uintptr, name string, _, _, _ uintptr, _ int32) uint64 {
		if object == 12 {
			signals = append(signals, name)
		}
		return 1
	}
	n.setTitle = func(uintptr, string) {}
	n.setDefaultSize = func(uintptr, int32, int32) {}
	n.getScale = func(uintptr) int32 { return 1 }
	n.show = func(uintptr) { order = append(order, "show") }
	if err := b.Create(7, platform.WindowOptions{Width: 4, Height: 3, Content: platform.DrawnContent}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { routes.Delete(b.windows[7].token) })
	if want := []string{"add", "mask", "focusable", "focus", "show"}; !slices.Equal(order, want) {
		t.Fatalf("order %v, want %v", order, want)
	}
	if mask != 1<<5|1<<6|1<<8|1<<9|1<<10|1<<11|1<<14|1<<21|1<<23 {
		t.Fatalf("event mask %#x", mask)
	}
	for _, name := range []string{"button-press-event", "button-release-event", "motion-notify-event", "key-press-event",
		"key-release-event", "scroll-event", "focus-in-event", "focus-out-event", "grab-broken-event", "grab-notify"} {
		if !slices.Contains(signals, name) {
			t.Errorf("%s not connected", name)
		}
	}
}

// Wheel input is positive up and to the right, one unit to a notch, with
// fractions from smooth devices. A smooth scroll's empty stop and a discrete
// step GDK emulated from smooth input it also delivers are not wheel input, and
// GTK keeps handling them.
func TestScrollEventsBecomeWheelInput(t *testing.T) {
	replaceNative(t)
	events := installEvents(t,
		nativeEvent{kind: gdkScroll, x: 5, y: 6, direction: gdkScrollUp, state: gdkControlMask},
		nativeEvent{kind: gdkScroll, x: 5, y: 6, direction: gdkScrollDown},
		nativeEvent{kind: gdkScroll, x: 7.5, y: -2, smooth: true, dy: -0.25, state: gdkMod1Mask},
		nativeEvent{kind: gdkScroll, x: 7.5, y: -2, smooth: true, dx: 0.3, dy: 1.5},
		nativeEvent{kind: gdkScroll, smooth: true, dx: 2, state: gdkShiftMask},
		nativeEvent{kind: gdkScroll, direction: gdkScrollLeft},
		nativeEvent{kind: gdkScroll, direction: gdkScrollRight},
		nativeEvent{kind: gdkScroll, smooth: true}, // a touchpad's stop
		nativeEvent{kind: gdkScroll, direction: gdkScrollUp, emulated: true},
		nativeEvent{kind: gdkScroll, direction: gdkScrollRight, emulated: true},
	)
	b, got := inputBackend(t)
	var handled []int32
	for _, event := range events {
		handled = append(handled, b.input(7, event))
	}
	want := []platform.Input{
		{Kind: platform.Wheel, X: 5, Y: 6, Scroll: 1, Modifiers: platform.ModControl},
		{Kind: platform.Wheel, X: 5, Y: 6, Scroll: -1},
		{Kind: platform.Wheel, X: 7.5, Y: -2, Scroll: 0.25, Modifiers: platform.ModAlt},
		{Kind: platform.Wheel, X: 7.5, Y: -2, Scroll: -1.5, ScrollX: 0.3},
		{Kind: platform.Wheel, ScrollX: 2, Modifiers: platform.ModShift},
		{Kind: platform.Wheel, ScrollX: -1},
		{Kind: platform.Wheel, ScrollX: 1},
	}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("input %+v\nwant %+v", *got, want)
	}
	if !slices.Equal(handled, []int32{1, 1, 1, 1, 1, 1, 1, 0, 0, 0}) {
		t.Fatalf("handled %v", handled)
	}
}

func TestReleaseCaptureDoesNothingToTheImplicitGrab(t *testing.T) {
	if err := contentBackend().ReleaseCapture(7); err != nil {
		t.Fatal(err)
	}
}
