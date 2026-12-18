package win32

import "github.com/michaelquigley/dfx2/internal/platform"

// Virtual keys shortcuts use beyond the widget keys, and modifier keys read
// for AltGr and Super.
const (
	vkBack, vkEscape, vkDelete = 0x08, 0x1b, 0x2e
	vkF1, vkF4, vkF10          = 0x70, 0x73, 0x79
	vkLWin, vkRWin, vkRMenu    = 0x5b, 0x5c, 0xa5
	mapVKToChar                = 2 // MAPVK_VK_TO_CHAR
)

// namedShortcutKeys are the non-character keys shortcuts can name. The main
// keyboard's arrows and navigation keys share virtual keys with the keypad's
// when Num Lock is off; the extended-key bit tells them apart.
var namedShortcutKeys = map[uintptr]platform.Key{
	vkTab: platform.KeyTab, vkSpace: platform.KeySpace, vkReturn: platform.KeyEnter, vkEscape: platform.KeyEscape,
	vkBack: platform.KeyBackspace, vkDelete: platform.KeyDelete, vkPrior: platform.KeyPageUp, vkNext: platform.KeyPageDown,
	vkEnd: platform.KeyEnd, vkHome: platform.KeyHome, vkLeft: platform.KeyArrowLeft, vkUp: platform.KeyArrowUp,
	vkRight: platform.KeyArrowRight, vkDown: platform.KeyArrowDown,
}

// Navigation keys that exist on the keypad too, with Num Lock off: without
// the extended bit, the message came from the keypad, which shortcuts do not
// map. Enter is the reverse: the keypad's is the extended one.
var keypadTwins = map[uintptr]bool{vkDelete: true, vkPrior: true, vkNext: true, vkEnd: true, vkHome: true,
	vkLeft: true, vkUp: true, vkRight: true, vkDown: true}

const extendedKey = 1 << 24 // lParam: the key is an extended key

// keyLayout is the reverse map from a main-keyboard key to the digit or
// punctuation symbol it produces under one keyboard layout, with or without
// Shift. VkKeyScanExW returns one key for each character, so a symbol that
// several keys produce is recognized on one of them only.
type keyLayout struct {
	handle  uintptr
	symbols map[uint16]platform.Key // virtual key << 1 | shifted
	altGr   bool                    // the layout has AltGr: some character needs right Alt (Ctrl+Alt)
}

// layout returns the reverse map for the thread's current keyboard layout,
// rebuilding it when the layout changed.
func (b *Backend) layout() *keyLayout {
	handle := b.api.keyboardLayout()
	if b.keys.symbols != nil && b.keys.handle == handle {
		return &b.keys
	}
	b.keys = keyLayout{handle: handle, symbols: make(map[uint16]platform.Key)}
	for c := uint16('!'); c <= '~'; c++ {
		scan := b.api.vkScan(c, handle)
		if scan == -1 {
			continue
		}
		vk, shift := uint16(scan)&0xff, uint16(scan)>>8&0xff
		if shift&6 == 6 {
			b.keys.altGr = true
		}
		symbol := platform.Key(c)
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || !platform.IsShortcutSymbol(symbol) || shift&^1 != 0 {
			continue // letters use their virtual keys; Ctrl, Alt or AltGr symbols are text, not shortcuts
		}
		if shift == 0 && b.api.mapVirtualKey(uint32(vk), mapVKToChar, handle)&0x80000000 != 0 {
			continue // a dead key: it composes text rather than producing the symbol
		}
		b.keys.symbols[vk<<1|shift] = symbol
	}
	if !b.keys.altGr {
		b.keys.altGr = b.altGrBeyondASCII(handle)
	}
	return &b.keys
}

// altGrBeyondASCII looks for AltGr on a layout whose ASCII characters need
// none, as on US-International and UK: € first, which both put on AltGr, then
// Latin-1 Supplement and Latin Extended-A, stopping at the first character
// that needs Ctrl+Alt. A layout whose AltGr produces only other scripts is not
// recognized, so its AltGr gestures read as Ctrl+Alt.
func (b *Backend) altGrBeyondASCII(handle uintptr) bool {
	needsAltGr := func(c uint16) bool {
		scan := b.api.vkScan(c, handle)
		return scan != -1 && uint16(scan)>>8&6 == 6
	}
	if needsAltGr('€') {
		return true
	}
	for c := uint16(0xa1); c <= 0x17f; c++ {
		if needsAltGr(c) {
			return true
		}
	}
	return false
}

// chord derives a key press's shortcut identity. Physical Shift selects the
// symbol, so Caps Lock never stands in for it; Shift that produced a digit or
// punctuation symbol is absorbed, while a letter keeps it. A Windows-key
// gesture, recognized AltGr input, a keypad key or a key without a supported
// symbol has no chord.
func (b *Backend) chord(wp, lp uintptr) platform.Chord {
	if b.api.keyState(vkLWin) < 0 || b.api.keyState(vkRWin) < 0 {
		return platform.Chord{}
	}
	mods := b.modifiers()
	if mods&(platform.ModControl|platform.ModAlt) == platform.ModControl|platform.ModAlt &&
		b.api.keyState(vkRMenu) < 0 && b.layout().altGr {
		return platform.Chord{} // AltGr: Windows reports it as Ctrl+Alt
	}
	switch {
	case wp >= 'A' && wp <= 'Z':
		return platform.Chord{Key: platform.Key(wp), Modifiers: mods}
	case wp >= vkF1 && wp < vkF1+12:
		return platform.Chord{Key: platform.KeyF1 + platform.Key(wp-vkF1), Modifiers: mods}
	}
	if key, ok := namedShortcutKeys[wp]; ok {
		if keypadTwins[wp] && lp&extendedKey == 0 || wp == vkReturn && lp&extendedKey != 0 {
			return platform.Chord{}
		}
		return platform.Chord{Key: key, Modifiers: mods}
	}
	var shifted uint16
	if mods&platform.ModShift != 0 {
		shifted = 1
	}
	if symbol, ok := b.layout().symbols[uint16(wp&0xff)<<1|shifted]; ok {
		return platform.Chord{Key: symbol, Modifiers: mods &^ platform.ModShift}
	}
	return platform.Chord{}
}

// scanCode is the physical key a key message names, extended bit included. It
// survives layout and modifier changes between a press and its release.
func scanCode(lp uintptr) uint32 { return uint32(lp>>16) & 0x1ff }

const (
	altDown        = 1 << 29 // lParam context code: Alt is held
	previouslyDown = 1 << 30 // lParam: the key was already down, so this is a repeat
)

// systemKeyClaimed decides whether a WM_SYSKEYDOWN, WM_SYSKEYUP or companion
// WM_SYSCHAR belongs to shortcut matching rather than native menu handling. It
// only reads state, so the pump can ask before translating and the window
// procedure records the same answer. A fresh press is claimed by the attachment
// state at that moment; its repeats, release and characters follow the
// originating press, even after the last action registry was detached.
func (b *Backend) systemKeyClaimed(w *window, msg, wp, lp uintptr) bool {
	if msg != wmSysKeyDown || lp&previouslyDown != 0 {
		return w.claims[scanCode(lp)]
	}
	if !w.content || !w.actions {
		return false
	}
	if lp&altDown == 0 {
		// Without Alt, a system key is F10, or any key while no window has
		// keyboard focus. Only focused F10 is a shortcut candidate.
		return wp == vkF10 && w.focused && b.chord(wp, lp).Key != 0
	}
	switch wp {
	case vkF4, vkSpace, vkTab, vkEscape:
		return false // Alt+F4, the system menu and shell switching stay native
	}
	return b.chord(wp, lp).Key != 0
}

// systemKey handles a system key message for a drawn window. A claimed press
// is delivered as a shortcut candidate only: no Key, so widgets never see it.
// Unclaimed messages go to DefWindowProc unchanged.
func (b *Backend) systemKey(w *window, msg, wp, lp uintptr) bool {
	claimed := b.systemKeyClaimed(w, msg, wp, lp)
	scan := scanCode(lp)
	switch {
	case msg == wmSysKeyUp:
		delete(w.claims, scan)
	case msg == wmSysKeyDown && lp&previouslyDown == 0:
		if claimed {
			if w.claims == nil {
				w.claims = make(map[uint32]bool)
			}
			w.claims[scan] = true
		} else {
			delete(w.claims, scan)
		}
	}
	if claimed && msg == wmSysKeyDown {
		b.send(w, platform.Input{Kind: platform.KeyDown, Modifiers: b.modifiers(), Chord: b.chord(wp, lp), Repeat: lp&previouslyDown != 0})
	}
	return claimed
}

// dispatchMessage translates and dispatches one retrieved message. Both the
// ordinary pump and the pre-dispatch pass come here, so a claimed system key
// is never translated into a WM_SYSCHAR, whichever retrieved it.
func (b *Backend) dispatchMessage(m *message, via string) {
	translate := true
	if m.id == wmSysKeyDown || m.id == wmSysKeyUp {
		if value, ok := routes.Load(b.api.getUserData(m.hwnd)); ok {
			w := value.(*window)
			translate = w.destroyed || !b.systemKeyClaimed(w, uintptr(m.id), m.wparam, m.lparam)
		}
	}
	if b.traceKeys != nil && m.id >= wmKeyFirst && m.id <= wmKeyLast {
		b.traceKeys(via, *m, translate)
	}
	b.api.dispatch(m, translate)
	if m.id == wmKeyDown {
		b.characters(m, via)
	}
}

// SetActionKeys starts or stops shortcut delivery for a drawn window: the
// shortcut key family on WM_KEYDOWN, and the claim of supported Alt system
// keys and focused F10. Gestures already claimed keep their claim.
func (b *Backend) SetActionKeys(id platform.ID, on bool) error {
	b.mu.Lock()
	w := b.windows[id]
	b.mu.Unlock()
	if w != nil && w.content {
		w.actions = on
	}
	return nil
}
