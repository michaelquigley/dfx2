package win32

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// Modeled keyboard layouts: VkKeyScanExW results (virtual key in the low byte,
// shift state in the high byte: 1 Shift, 2 Ctrl, 4 Alt) for the characters
// these checks need, and the virtual keys MapVirtualKeyExW reports as dead.
// They follow the published US, German, US-International and UK layouts, an
// AZERTY-style digit row, and a layout whose AltGr produces only ą (U+0105),
// standing for one without €; they are not native evidence.
const (
	usLayout, deLayout, intlLayout, azertyLayout = 0x04090409, 0x04070407, 0xf0010409, 0x040c040c
	ukLayout, latinLayout                        = 0x08090809, 0x04150415
	vkOEMPlus, vkOEMMinus, vkOEM7                = 0xbb, 0xbd, 0xde
)

var modelLayouts = map[uintptr]map[uint16]int16{
	usLayout:     {'=': vkOEMPlus, '+': 0x100 | vkOEMPlus, '-': vkOEMMinus, '0': '0', '1': '1', '\'': vkOEM7},
	deLayout:     {'=': 0x100 | '0', '0': '0', '}': 0x600 | '0', '@': 0x600 | 'Q', '-': vkOEMMinus, '1': '1'},
	intlLayout:   {'=': vkOEMPlus, '\'': vkOEM7, '1': '1', '€': 0x600 | '5', 'é': 0x600 | 'E'},
	ukLayout:     {'=': vkOEMPlus, '€': 0x600 | '4', 'á': 0x600 | 'A'},
	latinLayout:  {'=': vkOEMPlus, 'ą': 0x600 | 'A'},
	azertyLayout: {'1': 0x100 | '1', '&': '1', '=': vkOEMPlus},
}

var deadKeys = map[uintptr]map[uint32]bool{intlLayout: {vkOEM7: true}}

func installLayouts(f *systemModel, layout *uintptr) {
	f.api.keyboardLayout = func() uintptr { return *layout }
	f.api.vkScan = func(char uint16, l uintptr) int16 {
		if r, ok := modelLayouts[l][char]; ok {
			return r
		}
		if char >= 'A' && char <= 'Z' {
			return int16(0x100 | char)
		}
		if char >= 'a' && char <= 'z' {
			return int16(char - 'a' + 'A')
		}
		return -1
	}
	f.api.mapVirtualKey = func(code, mapType uint32, l uintptr) uint32 {
		if mapType != mapVKToChar {
			panic("unexpected MapVirtualKeyExW mode")
		}
		if deadKeys[l][code] {
			return 0x80000000 | '\''
		}
		return code
	}
}

// keyLP builds a key message's lParam: scan code, extended bit, Alt context
// and previous state.
func keyLP(scan uint32, extended, alt, repeat bool) uintptr {
	lp := uintptr(1) | uintptr(scan)<<16
	if extended {
		lp |= extendedKey
	}
	if alt {
		lp |= altDown
	}
	if repeat {
		lp |= previouslyDown
	}
	return lp
}

func held(keys ...int32) map[int32]bool {
	m := map[int32]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

func TestShortcutChordsFollowTheKeyboardLayoutsSymbols(t *testing.T) {
	f := model(t)
	layout := uintptr(usLayout)
	installLayouts(f, &layout)
	w := openContent(t, f, 7, 100, 100)
	ctrl := platform.ModControl
	cases := []struct {
		name   string
		layout uintptr
		keys   []int32
		vk     uintptr
		lp     uintptr
		want   platform.Chord
	}{
		{"us Ctrl+=", usLayout, []int32{vkControl}, vkOEMPlus, keyLP(13, false, false, false), platform.Chord{Key: '=', Modifiers: ctrl}},
		{"us Ctrl+Shift on =/+ types +", usLayout, []int32{vkControl, vkShift}, vkOEMPlus, keyLP(13, false, false, false), platform.Chord{}},
		{"de Ctrl+Shift+0 is Ctrl+=", deLayout, []int32{vkControl, vkShift}, '0', keyLP(11, false, false, false), platform.Chord{Key: '=', Modifiers: ctrl}},
		{"de Ctrl+0", deLayout, []int32{vkControl}, '0', keyLP(11, false, false, false), platform.Chord{Key: '0', Modifiers: ctrl}},
		{"digit needing Shift is the digit", azertyLayout, []int32{vkControl, vkShift}, '1', keyLP(2, false, false, false), platform.Chord{Key: '1', Modifiers: ctrl}},
		{"Caps Lock is not that Shift", azertyLayout, []int32{vkControl}, '1', keyLP(2, false, false, false), platform.Chord{}},
		{"Ctrl+Shift+S keeps Shift", usLayout, []int32{vkControl, vkShift}, 'S', keyLP(31, false, false, false), platform.Chord{Key: 'S', Modifiers: ctrl | platform.ModShift}},
		{"de AltGr+Q types @", deLayout, []int32{vkControl, vkMenu, vkRMenu}, 'Q', keyLP(16, false, false, false), platform.Chord{}},
		{"de left Ctrl+Alt+Q (deferred: may be text)", deLayout, []int32{vkControl, vkMenu}, 'Q', keyLP(16, false, false, false), platform.Chord{Key: 'Q', Modifiers: ctrl | platform.ModAlt}},
		{"us right Alt is Alt", usLayout, []int32{vkControl, vkMenu, vkRMenu}, 'Q', keyLP(16, false, false, false), platform.Chord{Key: 'Q', Modifiers: ctrl | platform.ModAlt}},
		{"us-intl AltGr+E types é", intlLayout, []int32{vkControl, vkMenu, vkRMenu}, 'E', keyLP(18, false, false, false), platform.Chord{}},
		{"us-intl left Ctrl+Alt+E", intlLayout, []int32{vkControl, vkMenu}, 'E', keyLP(18, false, false, false), platform.Chord{Key: 'E', Modifiers: ctrl | platform.ModAlt}},
		{"uk AltGr+A types á", ukLayout, []int32{vkControl, vkMenu, vkRMenu}, 'A', keyLP(30, false, false, false), platform.Chord{}},
		{"uk left Ctrl+Alt+A", ukLayout, []int32{vkControl, vkMenu}, 'A', keyLP(30, false, false, false), platform.Chord{Key: 'A', Modifiers: ctrl | platform.ModAlt}},
		{"AltGr found past €", latinLayout, []int32{vkControl, vkMenu, vkRMenu}, 'A', keyLP(30, false, false, false), platform.Chord{}},
		{"dead apostrophe", intlLayout, []int32{vkControl}, vkOEM7, keyLP(40, false, false, false), platform.Chord{}},
		{"us apostrophe", usLayout, []int32{vkControl}, vkOEM7, keyLP(40, false, false, false), platform.Chord{Key: '\'', Modifiers: ctrl}},
		{"Win+Ctrl+Q", usLayout, []int32{vkControl, vkLWin}, 'Q', keyLP(16, false, false, false), platform.Chord{}},
		{"Ctrl+F5", usLayout, []int32{vkControl}, vkF1 + 4, keyLP(63, false, false, false), platform.Chord{Key: platform.KeyF1 + 4, Modifiers: ctrl}},
		{"keypad Home", usLayout, []int32{vkControl}, vkHome, keyLP(71, false, false, false), platform.Chord{}},
		{"Ctrl+Home", usLayout, []int32{vkControl}, vkHome, keyLP(71, true, false, false), platform.Chord{Key: platform.KeyHome, Modifiers: ctrl}},
		{"keypad Enter", usLayout, nil, vkReturn, keyLP(28, true, false, false), platform.Chord{}},
		{"Enter", usLayout, nil, vkReturn, keyLP(28, false, false, false), platform.Chord{Key: platform.KeyEnter}},
	}
	if err := f.b.SetActionKeys(7, true); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		f.events, layout, f.keysDown = nil, c.layout, held(c.keys...)
		windowMessage(&f.api, w.hwnd, wmKeyDown, c.vk, c.lp)
		var chord platform.Chord
		if in := f.inputs(); len(in) == 1 {
			chord = in[0].Chord
		}
		if chord != c.want {
			t.Errorf("%s: chord %+v, want %+v", c.name, chord, c.want)
		}
	}
	// Without actions, a letter keeps its native meaning and a widget key has no chord.
	f.b.SetActionKeys(7, false)
	f.events, layout, f.keysDown = nil, usLayout, held(vkControl)
	windowMessage(&f.api, w.hwnd, wmKeyDown, 'Q', keyLP(16, false, false, false))
	if len(f.inputs()) != 0 {
		t.Error("Ctrl+Q delivered without actions")
	}
	windowMessage(&f.api, w.hwnd, wmKeyDown, vkHome, keyLP(71, true, false, true))
	if got, want := f.inputs(), []platform.Input{{Kind: platform.KeyDown, Key: platform.KeyHome, Modifiers: platform.ModControl, Repeat: true}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Home without actions: %+v", got)
	}
	// Widgets get either Enter, with actions or without; only the main one is a chord.
	enter := platform.Input{Kind: platform.KeyDown, Key: platform.KeyEnter}
	chorded := enter
	chorded.Chord.Key = platform.KeyEnter
	for _, c := range []struct {
		actions, keypad bool
		want            platform.Input
	}{{false, false, enter}, {false, true, enter}, {true, false, chorded}, {true, true, enter}} {
		f.b.SetActionKeys(7, c.actions)
		f.events, f.keysDown = nil, nil
		windowMessage(&f.api, w.hwnd, wmKeyDown, vkReturn, keyLP(28, c.keypad, false, false))
		if got := f.inputs(); !reflect.DeepEqual(got, []platform.Input{c.want}) {
			t.Errorf("Enter with actions %t, keypad %t: %+v", c.actions, c.keypad, got)
		}
	}
}

// AltGr beyond ASCII is looked for only when the ASCII scan found none, €
// first, stopping at the first hit, and once per layout.
func TestAltGrSearchBeyondASCIIStopsEarly(t *testing.T) {
	f := model(t)
	layout := uintptr(deLayout)
	installLayouts(f, &layout)
	scan := f.api.vkScan
	var probes []uint16
	f.api.vkScan = func(char uint16, l uintptr) int16 {
		if char > '~' {
			probes = append(probes, char)
		}
		return scan(char, l)
	}
	check := func(l uintptr, altGr bool, first, last uint16, n int) {
		t.Helper()
		probes, layout = nil, l
		if got := f.b.layout().altGr; got != altGr {
			t.Fatalf("layout %x: AltGr %t", l, got)
		}
		if len(probes) != n || n > 0 && (probes[0] != first || probes[n-1] != last) {
			t.Errorf("layout %x probed %U, want %d from %U to %U", l, probes, n, first, last)
		}
	}
	check(deLayout, true, 0, 0, 0)                   // AltGr+Q types @
	check(intlLayout, true, '€', '€', 1)             // found at once
	check(intlLayout, true, 0, 0, 0)                 // cached
	check(latinLayout, true, '€', 'ą', 2+'ą'-0xa1)   // the Latin ranges up to ą
	check(usLayout, false, '€', 0x17f, 2+0x17f-0xa1) // none: the whole search
}

// Supported Alt shortcuts and focused F10 are claimed from native menu
// handling while actions are attached, registered or not; widgets never see
// them. Reserved commands, Super, no-focus system keys and windows without
// actions stay native.
func TestSystemKeysAreClaimedOnlyForShortcutCandidates(t *testing.T) {
	f := model(t)
	layout := uintptr(usLayout)
	installLayouts(f, &layout)
	var native []string
	f.api.defWindow = func(hwnd, msg, wp, lp uintptr) uintptr {
		if msg == wmNCCreate {
			return 1
		}
		if msg >= wmKeyFirst && msg <= wmKeyLast {
			native = append(native, fmt.Sprintf("%x:%x", msg, wp))
		}
		return 0
	}
	w := openContent(t, f, 7, 100, 100)
	plain := openContent(t, f, 8, 100, 100)
	f.b.SetActionKeys(7, true)
	windowMessage(&f.api, w.hwnd, wmSetFocus, 0, 0)
	f.events = nil
	sys := func(hwnd, vk uintptr, scan uint32, alt bool, keys ...int32) {
		f.keysDown = held(keys...)
		windowMessage(&f.api, hwnd, wmSysKeyDown, vk, keyLP(scan, false, alt, false))
		windowMessage(&f.api, hwnd, wmSysKeyUp, vk, keyLP(scan, false, alt, true)|1<<31)
	}
	sys(w.hwnd, 'H', 35, true, vkMenu)               // claimed: a candidate even if nothing binds it
	sys(w.hwnd, vkHome, 0x147, true, vkMenu)         // Alt+Home: a candidate only, never the fader's Home
	sys(w.hwnd, vkHome, 71, true, vkMenu)            // keypad Home: Alt+keypad types character codes
	sys(w.hwnd, vkF4, 62, true, vkMenu)              // Alt+F4 closes natively
	sys(w.hwnd, vkSpace, 57, true, vkMenu)           // the system menu
	sys(w.hwnd, 'H', 35, true, vkMenu, vkLWin)       // Super
	sys(w.hwnd, vkF1+9, 68, false)                   // focused F10
	sys(plain.hwnd, 'H', 35, true, vkMenu)           // no actions
	windowMessage(&f.api, w.hwnd, wmKillFocus, 0, 0) //
	sys(w.hwnd, 'H', 35, false)                      // no focus: Windows reports keys as system keys
	sys(w.hwnd, vkF1+9, 68, false)                   // unfocused F10
	want := []platform.Input{
		{Kind: platform.KeyDown, Modifiers: platform.ModAlt, Chord: platform.Chord{Key: 'H', Modifiers: platform.ModAlt}},
		{Kind: platform.KeyDown, Modifiers: platform.ModAlt, Chord: platform.Chord{Key: platform.KeyHome, Modifiers: platform.ModAlt}},
		{Kind: platform.KeyDown, Chord: platform.Chord{Key: platform.KeyF1 + 9}},
		{Kind: platform.FocusLost},
	}
	if got := f.inputs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("input %+v\nwant %+v", got, want)
	}
	wantNative := []string{"104:24", "105:24", "104:73", "105:73", "104:20", "105:20", "104:48", "105:48", "104:48", "105:48", "104:48", "105:48", "104:79", "105:79"}
	if !reflect.DeepEqual(native, wantNative) {
		t.Fatalf("native system keys %v\nwant %v", native, wantNative)
	}
}

// A region-only Alt action that hides its own region detaches the last
// registry while its key is down. Its repeat, companion character and release
// keep the claim it began with, whichever pump path retrieves them, and are
// never translated; the next fresh press follows the current attachment.
func TestAnAltGestureKeepsItsClaimAfterTheLastRegistryDetaches(t *testing.T) {
	f := model(t)
	layout := uintptr(usLayout)
	installLayouts(f, &layout)
	var trace, native []string
	f.b.traceKeys = func(via string, m message, translated bool) {
		trace = append(trace, fmt.Sprintf("%s %x repeat=%t translated=%t", via, m.id, m.lparam&previouslyDown != 0, translated))
	}
	f.api.defWindow = func(hwnd, msg, wp, lp uintptr) uintptr {
		if msg == wmNCCreate {
			return 1
		}
		if msg >= wmKeyFirst && msg <= wmKeyLast {
			native = append(native, fmt.Sprintf("%x", msg))
		}
		return 0
	}
	w := openContent(t, f, 7, 100, 100)
	f.b.SetActionKeys(7, true)
	windowMessage(&f.api, w.hwnd, wmSetFocus, 0, 0)
	f.keysDown = held(vkMenu)
	pump := func(m message) {
		t.Helper()
		f.enqueue(m)
		if err := f.b.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	// The press arrives through the pre-dispatch pass after a wake.
	if err := f.b.Wake(); err != nil {
		t.Fatal(err)
	}
	f.enqueue(message{hwnd: w.hwnd, id: wmSysKeyDown, wparam: 'H', lparam: keyLP(35, false, true, false)})
	if err := f.b.Pump(); err != nil {
		t.Fatal(err)
	}
	f.b.SetActionKeys(7, false) // the handler hid the only region
	pump(message{hwnd: w.hwnd, id: wmSysKeyDown, wparam: 'H', lparam: keyLP(35, false, true, true)})
	// A size/move loop's own pump would translate; the character stays claimed.
	if windowMessage(&f.api, w.hwnd, wmSysChar, 'h', keyLP(35, false, true, true)) != 0 {
		t.Error("companion character not answered")
	}
	pump(message{hwnd: w.hwnd, id: wmSysKeyUp, wparam: 'H', lparam: keyLP(35, false, true, true) | 1<<31})
	pump(message{hwnd: w.hwnd, id: wmSysKeyDown, wparam: 'H', lparam: keyLP(35, false, true, false)})
	pump(message{hwnd: w.hwnd, id: wmSysKeyUp, wparam: 'H', lparam: keyLP(35, false, true, true) | 1<<31})
	wantTrace := []string{
		"pre-dispatch 104 repeat=false translated=false",
		"pump 104 repeat=true translated=false",
		"pump 105 repeat=true translated=false",
		"pump 104 repeat=false translated=true",
		"pump 105 repeat=true translated=true",
	}
	if !reflect.DeepEqual(trace, wantTrace) {
		t.Fatalf("trace %q\nwant %q", trace, wantTrace)
	}
	if want := []string{"104", "105"}; !reflect.DeepEqual(native, want) {
		t.Fatalf("native %v, want only the fresh press and its release", native)
	}
	altH := platform.Chord{Key: 'H', Modifiers: platform.ModAlt}
	want := []platform.Input{
		{Kind: platform.KeyDown, Modifiers: platform.ModAlt, Chord: altH},
		{Kind: platform.KeyDown, Modifiers: platform.ModAlt, Chord: altH, Repeat: true},
	}
	var got []platform.Input
	for _, in := range f.inputs() {
		if in.Kind == platform.KeyDown {
			got = append(got, in)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("input %+v\nwant %+v", got, want)
	}
}

// Escape reaches widgets like Enter, and is a shortcut only with actions.
func TestEscapeReachesWidgetsWithAndWithoutActions(t *testing.T) {
	f := model(t)
	layout := uintptr(usLayout)
	installLayouts(f, &layout)
	w := openContent(t, f, 7, 100, 100)
	for _, actions := range []bool{false, true} {
		f.b.SetActionKeys(7, actions)
		f.events, f.keysDown = nil, nil
		windowMessage(&f.api, w.hwnd, wmKeyDown, vkEscape, keyLP(1, false, false, false))
		want := platform.Input{Kind: platform.KeyDown, Key: platform.KeyEscape}
		if actions {
			want.Chord.Key = platform.KeyEscape
		}
		if got := f.inputs(); !reflect.DeepEqual(got, []platform.Input{want}) {
			t.Errorf("Escape with actions %t: %+v", actions, got)
		}
	}
}
