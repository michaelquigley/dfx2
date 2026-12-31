package win32

import "github.com/michaelquigley/dfx2/internal/platform"

// Virtual-key codes for the keys widgets use, and for reading modifiers.
const (
	vkTab, vkSpace             = 0x09, 0x20
	vkPrior, vkNext            = 0x21, 0x22
	vkEnd, vkHome              = 0x23, 0x24
	vkLeft, vkUp               = 0x25, 0x26
	vkRight, vkDown            = 0x27, 0x28
	vkReturn                   = 0x0d // the keypad's Enter too
	vkShift, vkControl, vkMenu = 0x10, 0x11, 0x12
)

var virtualKeys = map[uintptr]platform.Key{
	vkTab: platform.KeyTab, vkSpace: platform.KeySpace, vkPrior: platform.KeyPageUp, vkNext: platform.KeyPageDown,
	vkEnd: platform.KeyEnd, vkHome: platform.KeyHome, vkLeft: platform.KeyArrowLeft, vkUp: platform.KeyArrowUp,
	vkRight: platform.KeyArrowRight, vkDown: platform.KeyArrowDown, vkReturn: platform.KeyEnter,
	vkEscape: platform.KeyEscape,
}

// input copies one native message into a core event and returns whether it was
// handled. It never runs the view: the core only queues the copy. Windows has
// no implicit grab, so a left or middle press takes native capture to keep a drag
// routed here outside the window, until both buttons are up again, the same
// contract GTK provides by itself. Motion is
// reported only under that capture, or when it changes the hover zone under the
// pointer: idle pointer movement must not request frames, and the cursor over a
// zone is WM_SETCURSOR's business. A double-click message replaces its second
// press, so it is delivered as one first.
func (b *Backend) input(w *window, msg, wp, lp uintptr) bool {
	switch msg {
	case wmMouseMove:
		if w.captured {
			b.pointerEvent(w, platform.PointerMove, 0, clientPoint(lp))
		} else {
			b.hover(w, clientPoint(lp), false)
		}
		return true
	case wmMouseLeave:
		w.leaving = false
		if !w.captured {
			b.hoverAway(w)
		}
		return true
	case wmLButtonDown, wmLButtonDblClk:
		b.loseTarget(w)
		b.pointerEvent(w, platform.PointerDown, platform.ButtonLeft, clientPoint(lp))
		b.capture(w, heldLeft, lp)
		if msg == wmLButtonDblClk {
			b.pointerEvent(w, platform.DoubleClick, platform.ButtonLeft, clientPoint(lp))
		}
		return true
	case wmLButtonUp:
		b.pointerEvent(w, platform.PointerUp, platform.ButtonLeft, clientPoint(lp))
		b.letGo(w, heldLeft)
		return true
	case wmRButtonDown, wmRButtonDblClk:
		b.pointerEvent(w, platform.PointerDown, platform.ButtonRight, clientPoint(lp))
	case wmRButtonUp:
		b.pointerEvent(w, platform.PointerUp, platform.ButtonRight, clientPoint(lp))
	case wmMButtonDown, wmMButtonDblClk:
		b.pointerEvent(w, platform.PointerDown, platform.ButtonMiddle, clientPoint(lp))
		b.capture(w, heldMiddle, lp)
		return true
	case wmMButtonUp:
		b.pointerEvent(w, platform.PointerUp, platform.ButtonMiddle, clientPoint(lp))
		b.letGo(w, heldMiddle)
		return true
	case wmMouseWheel, wmMouseHWheel:
		// The position is in screen coordinates, and the message goes to the
		// focused window, or with Windows' inactive scrolling to the one under
		// the pointer. Either way the UI targets whatever lies at the position.
		// WM_MOUSEHWHEEL is already positive to the right.
		p := clientPoint(lp)
		if b.api.screenToClient(w.hwnd, &p) != nil {
			return false
		}
		scale := w.scale()
		in := platform.Input{Kind: platform.Wheel, X: float64(p.x) / scale, Y: float64(p.y) / scale, Modifiers: wheelModifiers(wp, b.modifiers())}
		notches := float64(int16(wp>>16&0xffff)) / wheelDelta
		if msg == wmMouseHWheel {
			in.ScrollX = notches
		} else {
			in.Scroll = notches
		}
		w.pointer = w.corePixel(p)
		b.send(w, in)
		return true
	case wmKeyDown, wmKeyUp:
		in := platform.Input{Kind: platform.KeyUp, Key: virtualKeys[wp], Modifiers: b.modifiers()}
		if msg == wmKeyDown {
			in.Kind, in.Repeat = platform.KeyDown, lp&previouslyDown != 0
			if w.actions {
				in.Chord = b.chord(wp, lp)
			}
			if w.text.On && in.Key == 0 {
				in.Key = b.editingKey(wp, lp)
			}
			if in.Key == platform.KeyTab {
				b.loseTarget(w)
			}
		}
		if in.Key == 0 && in.Chord.Key == 0 {
			return false // every other key keeps its native meaning; its text, if any, follows
		}
		b.send(w, in)
		return true
	case wmSysKeyDown, wmSysKeyUp, wmSysChar, wmSysDeadChar:
		// Only a claimed shortcut gesture is handled here; Alt+F4, the system
		// menu, menu keys and every unclaimed key reach DefWindowProc.
		if msg == wmSysChar || msg == wmSysDeadChar {
			return w.claims[scanCode(lp)]
		}
		return b.systemKey(w, msg, wp, lp)
	case wmSetFocus:
		w.focused = true
		b.send(w, platform.Input{Kind: platform.FocusGained})
	case wmKillFocus:
		// The core may not run a frame until the window is visible again, so
		// the capture does not wait for the gesture's cancellation. Key
		// releases now go elsewhere, so claimed gestures end here too.
		w.focused, w.claims = false, nil
		b.cancelComposition(w)
		b.releaseCapture(w)
		b.send(w, platform.Input{Kind: platform.FocusLost})
	case wmCaptureChanged:
		// Our own releases clear captured first, so this is native code taking
		// the pointer: a size/move loop, a menu, or another window.
		if w.captured {
			w.captured, w.held = false, 0
			b.refreshCursor(w)
			b.send(w, platform.Input{Kind: platform.CaptureLost})
		}
	}
	return false
}

func (b *Backend) send(w *window, in platform.Input) {
	b.sink(platform.Event{Kind: platform.InputReceived, Window: w.id, Input: in})
}

// clientPoint is the position in a pointer message. The coordinates are signed
// 16-bit values: a captured pointer left of or above the window is negative.
func clientPoint(lp uintptr) point {
	return point{x: int32(int16(lp & 0xffff)), y: int32(int16(lp >> 16 & 0xffff))}
}

// pointerEvent converts physical client coordinates to logical.
func (b *Backend) pointerEvent(w *window, kind platform.InputKind, button platform.Button, p point) {
	scale := w.scale()
	w.pointer = w.corePixel(p)
	b.send(w, platform.Input{Kind: kind, Button: button, X: float64(p.x) / scale, Y: float64(p.y) / scale, Modifiers: b.modifiers()})
}

// wheelModifiers takes Control and Shift from the wheel message, which records
// them when the notch happened. The pre-dispatch pass can retrieve a later key
// release first, and GetKeyState would then report it. Alt is not in the
// message, so it keeps that keyboard-state reading, and with it the limit.
func wheelModifiers(wp uintptr, current platform.Modifiers) platform.Modifiers {
	m := current & platform.ModAlt
	if wp&mkShift != 0 {
		m |= platform.ModShift
	}
	if wp&mkControl != 0 {
		m |= platform.ModControl
	}
	return m
}

// scale is physical pixels per logical unit, at the window's DPI.
func (w *window) scale() float64 {
	if w.dpi == 0 {
		return 1
	}
	return float64(w.dpi) / 96
}

func (b *Backend) modifiers() platform.Modifiers {
	var m platform.Modifiers
	if b.api.keyState(vkShift) < 0 {
		m |= platform.ModShift
	}
	if b.api.keyState(vkControl) < 0 {
		m |= platform.ModControl
	}
	if b.api.keyState(vkMenu) < 0 {
		m |= platform.ModAlt
	}
	return m
}

// The buttons a window can hold under capture.
const (
	heldLeft byte = 1 << iota
	heldMiddle
)

// capture takes native capture for a press. A second button pressed during the
// first one's drag shares it and leaves the drag's cursor alone.
func (b *Backend) capture(w *window, button byte, lp uintptr) {
	w.held |= button
	if w.captured {
		return
	}
	w.captured = true
	b.operation(func() { b.api.setCapture(w.hwnd) })
	b.pressCursor(w, lp)
}

// letGo ends the capture with the last button held under it. A button pressed
// before the capture, during a canceled drag for one, does not end it.
func (b *Backend) letGo(w *window, button byte) {
	if w.held &^= button; w.held == 0 {
		b.releaseCapture(w)
	}
}

// releaseCapture ends this window's capture, if it holds one. captured is
// cleared first, so the WM_CAPTURECHANGED this causes is not reported as a loss.
func (b *Backend) releaseCapture(w *window) {
	if !w.captured {
		return
	}
	w.captured, w.held = false, 0
	var err error
	b.operation(func() { err = b.api.releaseCapture() })
	b.nativeFailure(w, err)
	b.refreshCursor(w)
}

// ReleaseCapture ends the window's capture after a gesture ended without a
// button-up edge. A size/move loop's capture is never touched: taking it
// cleared captured through WM_CAPTURECHANGED.
func (b *Backend) ReleaseCapture(id platform.ID) error {
	b.mu.Lock()
	w := b.windows[id]
	b.mu.Unlock()
	if w == nil || w.destroyed {
		return nil
	}
	b.releaseCapture(w)
	return nil
}
