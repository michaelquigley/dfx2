package gtk

import "github.com/michaelquigley/dfx2/internal/platform"

// GDK modifier bits beyond Shift, Control and Mod1 (Alt). Caps Lock and Num
// Lock (Mod2 on X11 and Wayland) are toggles; shortcut translation ignores
// them. Super arrives as Mod4, GDK's virtual Super bit, or both.
const (
	gdkLockMask  uint32 = 1 << 1
	gdkMod2Mask  uint32 = 1 << 4
	gdkMod4Mask  uint32 = 1 << 6
	gdkSuperMask uint32 = 1 << 26
	// ibusHandedBack is IBUS_IGNORED_MASK: the input method has seen this key.
	ibusHandedBack uint32 = 1 << 25
)

// gdkNamedKeys maps the named, non-keypad keysyms shortcuts use.
// ISO_Left_Tab is what most layouts send for Shift+Tab.
var gdkNamedKeys = map[uint32]platform.Key{
	0xff09: platform.KeyTab, 0xfe20: platform.KeyTab, 0x0020: platform.KeySpace,
	0xff52: platform.KeyArrowUp, 0xff54: platform.KeyArrowDown, 0xff51: platform.KeyArrowLeft, 0xff53: platform.KeyArrowRight,
	0xff55: platform.KeyPageUp, 0xff56: platform.KeyPageDown, 0xff50: platform.KeyHome, 0xff57: platform.KeyEnd,
	0xff0d: platform.KeyEnter, 0xff1b: platform.KeyEscape, 0xff08: platform.KeyBackspace, 0xffff: platform.KeyDelete,
}

const gdkKeyF1 = 0xffbe // F1 through F12 are consecutive

// gdkChord derives a key press's shortcut identity under the active layout.
// The hardware keycode is translated again with the lock toggles removed, in
// the group that produced the event's own keyval, so Caps Lock can neither
// change a letter's case nor stand in for the Shift a digit or punctuation
// symbol needs. Shift that translation consumed to produce a digit or
// punctuation is absorbed; a letter keeps its Shift. A third-level (AltGr)
// symbol, a dead key, a keypad key or any Super gesture has no chord.
func (b *Backend) gdkChord(event uintptr, keyval, state uint32) platform.Chord {
	var keycode uint16
	if b.keymap == 0 || state&(gdkMod4Mask|gdkSuperMask) != 0 || n.eventKeycode(event, &keycode) == 0 {
		return platform.Chord{}
	}
	var symbol, consumed uint32
	var effective, level int32
	group := int32(0) // GTK 3 has no accessor for the event's group: find the one that produced keyval
	for g := range int32(4) {
		if n.translateKey(b.keymap, uint32(keycode), state, g, &symbol, &effective, &level, &consumed) != 0 && symbol == keyval {
			group = g
			break
		}
	}
	if n.translateKey(b.keymap, uint32(keycode), state&^(gdkLockMask|gdkMod2Mask), group, &symbol, &effective, &level, &consumed) == 0 || level >= 2 {
		return platform.Chord{}
	}
	mods := gdkModifiers(state)
	switch {
	case symbol >= 'a' && symbol <= 'z':
		return platform.Chord{Key: platform.Key(symbol - 'a' + 'A'), Modifiers: mods}
	case symbol >= 'A' && symbol <= 'Z':
		return platform.Chord{Key: platform.Key(symbol), Modifiers: mods}
	case symbol < 0x80 && platform.IsShortcutSymbol(platform.Key(symbol)):
		if consumed&gdkShiftMask != 0 {
			mods &^= platform.ModShift
		}
		return platform.Chord{Key: platform.Key(symbol), Modifiers: mods}
	case symbol >= gdkKeyF1 && symbol < gdkKeyF1+12:
		return platform.Chord{Key: platform.KeyF1 + platform.Key(symbol-gdkKeyF1), Modifiers: mods}
	}
	if key, ok := gdkNamedKeys[symbol]; ok {
		return platform.Chord{Key: key, Modifiers: mods}
	}
	return platform.Chord{}
}
