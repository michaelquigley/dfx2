package gtk

import (
	"reflect"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// gdkMod5Mask stands in for the third-level (AltGr) modifier in this model
// only; the backend reads the translated level, not a fixed modifier.
const gdkMod5Mask uint32 = 1 << 7

// modelKey is one physical key in a modeled keymap: its symbols by group and
// level, and how Caps Lock acts on it.
type modelKey struct {
	levels [2][3]uint32 // group 0 (us), group 1 (de); levels: base, Shift, AltGr
	// lockShifts makes Caps Lock act as Shift, as for letters, or for the
	// digit row of layouts with a shift lock.
	lockShifts bool
}

// The installed XKB us and de basic layouts, reduced to the keys these checks
// press. AE01 has a hypothetical shift-locking digit row in group 1 that puts
// "&" before "1", as AZERTY does.
var modelKeys = map[uint16]modelKey{
	10:  {levels: [2][3]uint32{{'1', '!'}, {'&', '1'}}, lockShifts: true},      // AE01
	19:  {levels: [2][3]uint32{{'0', ')'}, {'0', '=', '}'}}},                   // AE10
	21:  {levels: [2][3]uint32{{'=', '+'}, {0xfe51, 0xfe50}}},                  // AE12: dead acute/grave in de
	24:  {levels: [2][3]uint32{{'q', 'Q'}, {'q', 'Q', '@'}}, lockShifts: true}, // AD01
	39:  {levels: [2][3]uint32{{'s', 'S'}, {'s', 'S'}}, lockShifts: true},      // AC02
	67:  {levels: [2][3]uint32{{0xffbe, 0xffbe}, {0xffbe, 0xffbe}}},            // F1
	87:  {levels: [2][3]uint32{{0xff9c, 0xffb1}, {0xff9c, 0xffb1}}},            // KP_End / KP_1
	9:   {levels: [2][3]uint32{{0xff1b, 0xff1b}, {0xff1b, 0xff1b}}},            // Escape
	36:  {levels: [2][3]uint32{{0xff0d, 0xff0d}, {0xff0d, 0xff0d}}},            // Return
	104: {levels: [2][3]uint32{{0xff8d, 0xff8d}, {0xff8d, 0xff8d}}},            // KP_Enter
	110: {levels: [2][3]uint32{{0xff50, 0xff50}, {0xff50, 0xff50}}},            // Home
}

// installKeymap models gdk_keymap_translate_keyboard_state: Shift, Caps Lock
// where it shifts, and the model's AltGr select a level, and the key's type
// consumes all three whether or not they were down.
func installKeymap(t *testing.T) {
	t.Helper()
	n.translateKey = func(_ uintptr, keycode, state uint32, group int32, keyval *uint32, effective, level *int32, consumed *uint32) int32 {
		k, ok := modelKeys[uint16(keycode)]
		if !ok || group > 1 {
			return 0
		}
		shift := state&gdkShiftMask != 0
		if k.lockShifts && state&gdkLockMask != 0 {
			shift = !shift
		}
		l := 0
		if shift {
			l = 1
		}
		if state&gdkMod5Mask != 0 && k.levels[group][2] != 0 {
			l = 2
		}
		*keyval, *effective, *level, *consumed = k.levels[group][l], group, int32(l), gdkShiftMask|gdkLockMask|gdkMod5Mask
		return 1
	}
}

// press is a key press as GDK delivers it: the keyval already translated in
// the event's group with the full state.
func press(keycode uint16, group int, state uint32) nativeEvent {
	k := modelKeys[keycode]
	shift := state&gdkShiftMask != 0
	if k.lockShifts && state&gdkLockMask != 0 {
		shift = !shift
	}
	l := 0
	if shift {
		l = 1
	}
	if state&gdkMod5Mask != 0 && k.levels[group][2] != 0 {
		l = 2
	}
	return nativeEvent{kind: gdkKeyPress, keycode: keycode, keyval: k.levels[group][l], state: state}
}

func release(e nativeEvent) nativeEvent { e.kind = gdkKeyRelease; return e }

func TestShortcutChordsFollowTheLayoutsSymbols(t *testing.T) {
	replaceNative(t)
	installKeymap(t)
	ctrl, shift, alt := gdkControlMask, gdkShiftMask, gdkMod1Mask
	cases := []struct {
		name  string
		event nativeEvent
		want  platform.Chord
	}{
		{"us Ctrl+=", press(21, 0, ctrl), platform.Chord{Key: '=', Modifiers: platform.ModControl}},
		{"us Ctrl+Shift on =/+ types +", press(21, 0, ctrl|shift), platform.Chord{}},
		{"de Ctrl+Shift+0 is Ctrl+=", press(19, 1, ctrl|shift), platform.Chord{Key: '=', Modifiers: platform.ModControl}},
		{"de Ctrl+0", press(19, 1, ctrl), platform.Chord{Key: '0', Modifiers: platform.ModControl}},
		{"digit needing Shift is the digit", press(10, 1, ctrl|shift), platform.Chord{Key: '1', Modifiers: platform.ModControl}},
		{"Caps Lock is not that Shift", press(10, 1, ctrl|gdkLockMask), platform.Chord{}},
		{"Ctrl+S with Caps Lock", press(39, 0, ctrl|gdkLockMask), platform.Chord{Key: 'S', Modifiers: platform.ModControl}},
		{"Ctrl+Shift+S keeps Shift", press(39, 0, ctrl|shift), platform.Chord{Key: 'S', Modifiers: platform.ModControl | platform.ModShift}},
		{"Ctrl+Shift+S with Caps Lock and Num Lock", press(39, 0, ctrl|shift|gdkLockMask|gdkMod2Mask), platform.Chord{Key: 'S', Modifiers: platform.ModControl | platform.ModShift}},
		{"Ctrl+Alt+Shift+S", press(39, 0, ctrl|alt|shift), platform.Chord{Key: 'S', Modifiers: platform.ModControl | platform.ModAlt | platform.ModShift}},
		{"Alt+Q", press(24, 1, alt), platform.Chord{Key: 'Q', Modifiers: platform.ModAlt}},
		{"AltGr+Q types @", press(24, 1, gdkMod5Mask), platform.Chord{}},
		{"AltGr+0 types }", press(19, 1, ctrl|gdkMod5Mask), platform.Chord{}},
		{"dead key", press(21, 1, ctrl), platform.Chord{}},
		{"Super+Ctrl+S", press(39, 0, ctrl|gdkMod4Mask), platform.Chord{}},
		{"Super bit", press(39, 0, ctrl|gdkSuperMask), platform.Chord{}},
		{"F1", press(67, 0, shift), platform.Chord{Key: platform.KeyF1, Modifiers: platform.ModShift}},
		{"keypad End", press(87, 0, ctrl), platform.Chord{}},
		{"Ctrl+Home", press(110, 0, ctrl), platform.Chord{Key: platform.KeyHome, Modifiers: platform.ModControl}},
	}
	events := make([]nativeEvent, len(cases))
	for i, c := range cases {
		events[i] = c.event
	}
	addresses := installEvents(t, events...)
	b, got := inputBackend(t)
	b.keymap = 1
	b.windows[7].actions = true
	for i, c := range cases {
		*got = nil
		b.input(7, addresses[i])
		var chord platform.Chord
		if len(*got) == 1 {
			chord = (*got)[0].Chord
		}
		if chord != c.want {
			t.Errorf("%s: chord %+v, want %+v", c.name, chord, c.want)
		}
		b.windows[7].held = nil // each case is a fresh press
	}
}

// Widgets get either Enter, with actions or without; only the main one is a
// shortcut.
func TestBothEnterKeysReachWidgetsWithAndWithoutActions(t *testing.T) {
	replaceNative(t)
	installKeymap(t)
	main, keypad := press(36, 0, 0), press(104, 0, 0)
	addresses := installEvents(t, main, release(main), keypad, release(keypad))
	b, got := inputBackend(t)
	b.keymap = 1
	for _, actions := range []bool{false, true} {
		*got, b.windows[7].actions = nil, actions
		for _, a := range addresses {
			if b.input(7, a) != 1 {
				t.Fatal("Enter not stopped")
			}
		}
		pressed := platform.Input{Kind: platform.KeyDown, Key: platform.KeyEnter}
		released := platform.Input{Kind: platform.KeyUp, Key: platform.KeyEnter}
		want := []platform.Input{pressed, released, pressed, released}
		if actions {
			want[0].Chord = platform.Chord{Key: platform.KeyEnter}
		}
		if !reflect.DeepEqual(*got, want) {
			t.Fatalf("actions %t: %+v\nwant %+v", actions, *got, want)
		}
	}
}

// Escape reaches widgets like Enter, and is a shortcut only with actions.
func TestEscapeReachesWidgetsWithAndWithoutActions(t *testing.T) {
	replaceNative(t)
	installKeymap(t)
	address := installEvents(t, press(9, 0, 0))[0]
	for _, actions := range []bool{false, true} {
		b, got := inputBackend(t)
		b.keymap, b.windows[7].actions = 1, actions
		want := platform.Input{Kind: platform.KeyDown, Key: platform.KeyEscape}
		if actions {
			want.Chord.Key = platform.KeyEscape
		}
		if b.input(7, address) != 1 || !reflect.DeepEqual(*got, []platform.Input{want}) {
			t.Errorf("Escape with actions %t: %+v", actions, *got)
		}
	}
}

func TestShortcutKeysNeedActionsAndRepeatWhileHeld(t *testing.T) {
	replaceNative(t)
	installKeymap(t)
	s := press(39, 0, gdkControlMask)
	home := press(110, 0, 0)
	addresses := installEvents(t, s, s, s, release(s), s, home, home)
	b, got := inputBackend(t)
	b.keymap = 1
	if b.input(7, addresses[0]) != 0 || len(*got) != 0 {
		t.Fatalf("Ctrl+S delivered without actions: %+v", *got)
	}
	b.input(7, addresses[3]) // its release
	if err := b.SetActionKeys(7, true); err != nil {
		t.Fatal(err)
	}
	for _, a := range addresses[:3] {
		if b.input(7, a) != 1 {
			t.Fatal("Ctrl+S not stopped with actions attached")
		}
	}
	if b.input(7, addresses[3]) != 0 {
		t.Error("an action-only release was stopped")
	}
	b.input(7, addresses[4])
	b.input(7, addresses[5])
	b.inputEdge(7, platform.FocusLost) // the release goes elsewhere
	b.input(7, addresses[6])
	ctrlS := platform.Chord{Key: 'S', Modifiers: platform.ModControl}
	want := []platform.Input{
		{Kind: platform.KeyDown, Modifiers: platform.ModControl, Chord: ctrlS},
		{Kind: platform.KeyDown, Modifiers: platform.ModControl, Chord: ctrlS, Repeat: true},
		{Kind: platform.KeyDown, Modifiers: platform.ModControl, Chord: ctrlS, Repeat: true},
		{Kind: platform.KeyDown, Modifiers: platform.ModControl, Chord: ctrlS},
		{Kind: platform.KeyDown, Key: platform.KeyHome, Chord: platform.Chord{Key: platform.KeyHome}},
		{Kind: platform.FocusLost},
		{Kind: platform.KeyDown, Key: platform.KeyHome, Chord: platform.Chord{Key: platform.KeyHome}},
	}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("input %+v\nwant %+v", *got, want)
	}
}
