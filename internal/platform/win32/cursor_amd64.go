package win32

import (
	"image"
	"unsafe"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// cursorIDs are the stock cursors behind each shape: IDC_ARROW, which is also
// the class cursor, IDC_SIZEWE, IDC_SIZENS and IDC_IBEAM.
var cursorIDs = [...]uintptr{
	platform.CursorDefault:          32512,
	platform.CursorResizeHorizontal: 32644,
	platform.CursorResizeVertical:   32645,
	platform.CursorText:             32513,
}

// SetCursorZones replaces a drawn window's zones and, unless a press in any
// window holds the cursor, applies them to a stationary pointer. WM_SETCURSOR does
// the rest of the cursor's work; only a zone that asks for hover needs the
// pointer's motion.
func (b *Backend) SetCursorZones(id platform.ID, zones []platform.CursorZone) error {
	b.mu.Lock()
	w := b.windows[id]
	b.mu.Unlock()
	if w == nil || !w.content || w.destroyed {
		return nil
	}
	w.zones = zones
	b.refreshCursor(w)
	return nil
}

// cursorMessage handles WM_SETCURSOR over the client area, reporting whether it
// chose the cursor. Outside every zone DefWindowProc shows the class arrow.
// Windows does not send the message under capture; should one arrive, the
// press's cursor stays.
func (b *Backend) cursorMessage(w *window, lp uintptr) bool {
	if lp&0xffff != htClient || len(w.zones) == 0 && w.cursor == platform.CursorDefault {
		return false
	}
	if w.captured {
		return true
	}
	w.cursor = platform.CursorDefault
	var p point
	if b.api.cursorPos(&p) != nil || b.api.screenToClient(w.hwnd, &p) != nil {
		return false
	}
	shape := platform.CursorAt(w.zones, image.Pt(int(p.x), int(p.y)))
	if shape == platform.CursorDefault {
		return false
	}
	b.showCursor(w, shape)
	return true
}

// refreshCursor applies the zones to wherever the pointer is now, without
// waiting for motion. The cursor is shared by the whole desktop, so it is only
// touched while the pointer is over this window's client area. A window that
// has no zones and shows no shape of its own makes no native call. While any
// window has capture, its press holds the cursor for every one of them.
func (b *Backend) refreshCursor(w *window) {
	if w.closing || w.destroyed || len(w.zones) == 0 && w.cursor == platform.CursorDefault || b.capturing() {
		return
	}
	var p point
	if b.api.cursorPos(&p) != nil || b.api.windowFromPoint(p) != w.hwnd || b.api.screenToClient(w.hwnd, &p) != nil ||
		p.x < 0 || p.y < 0 || p.x >= w.pixelWidth || p.y >= w.pixelHeight {
		w.cursor = platform.CursorDefault // whoever is under the pointer sets its own
		b.hoverAway(w)
		return
	}
	b.showCursor(w, platform.CursorAt(w.zones, image.Pt(int(p.x), int(p.y))))
	b.hover(w, p, true)
}

// hover reports an unpressed pointer's client position to the core, only when
// that changes the hover zone it is over. While there are such zones Windows is
// asked to say when the pointer leaves, which it does once for each request.
func (b *Backend) hover(w *window, p point, refreshed bool) {
	if !platform.HasHover(w.zones) {
		return
	}
	if !w.leaving {
		w.leaving = b.api.trackMouse(&trackMouseEvent{size: uint32(unsafe.Sizeof(trackMouseEvent{})), flags: tmeLeave, hwnd: w.hwnd})
	}
	if platform.HoverChanged(w.zones, w.pointer, w.corePixel(p)) {
		scale := w.scale()
		w.pointer = w.corePixel(p)
		b.send(w, platform.Input{Kind: platform.PointerMove, X: float64(p.x) / scale, Y: float64(p.y) / scale, Modifiers: b.modifiers(), Refreshed: refreshed})
	}
}

// corePixel is the pixel the core derives from a client position sent to it in
// logical units. At some scales, 175% among them, that can be one less.
func (w *window) corePixel(p point) image.Point {
	scale := w.scale()
	return platform.Pixel(float64(p.x)/scale, float64(p.y)/scale, scale)
}

// hoverAway reports that the pointer is over no part of the window.
func (b *Backend) hoverAway(w *window) {
	away := image.Pt(-1, -1)
	if platform.HoverChanged(w.zones, w.pointer, away) {
		w.pointer = away
		b.send(w, platform.Input{Kind: platform.PointerMove, X: platform.PointerAway, Y: platform.PointerAway})
	}
}

// capturing reports whether any window holds a left or middle press.
func (b *Backend) capturing() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, w := range b.windows {
		if w.captured {
			return true
		}
	}
	return false
}

// pressCursor fixes the cursor for a press at client coordinates, hovered or not.
func (b *Backend) pressCursor(w *window, lp uintptr) {
	if len(w.zones) > 0 {
		b.showCursor(w, platform.CursorAt(w.zones, image.Pt(int(int16(lp&0xffff)), int(int16(lp>>16&0xffff)))))
	}
}

func (b *Backend) showCursor(w *window, shape platform.Cursor) {
	w.cursor = shape
	b.api.setCursor(b.cursors[shape])
}
