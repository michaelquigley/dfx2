package gtk

import (
	"image"
	"math"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// Cursor zones. The backend resolves hover itself, so moving the pointer over a
// window never queues input or requests a frame. Everything here runs on the
// UI thread.

// cursorNames are GDK's CSS cursor names; the default shape is no cursor of
// our own, so the area inherits the toplevel's.
var cursorNames = map[platform.Cursor]string{
	platform.CursorResizeHorizontal: "ew-resize",
	platform.CursorResizeVertical:   "ns-resize",
}

// SetCursorZones replaces a drawn window's zones. Hover motion is reported to
// the backend only while there are some, so a window that never has any keeps
// its event mask and idle behavior.
func (b *Backend) SetCursorZones(id platform.ID, zones []platform.CursorZone) error {
	b.mu.Lock()
	w := b.windows[id]
	b.mu.Unlock()
	if w == nil || w.area == 0 || w.destroyed {
		return nil
	}
	had := len(w.zones) > 0
	w.zones = zones
	if has := len(zones) > 0; has != had {
		b.trackHover(w, has)
	}
	if !w.cursorHeld {
		b.refreshCursor(w)
	}
	return nil
}

// trackHover adds or removes plain pointer motion in the area's live event
// mask. gtk_widget_add_events can only add, and does this same call itself.
func (b *Backend) trackHover(w *window, on bool) {
	gdk := n.widgetWindow(w.area)
	if gdk == 0 {
		return
	}
	events := n.windowEvents(gdk) &^ gdkPointerMotion
	if on {
		events |= gdkPointerMotion
	}
	n.windowSetEvents(gdk, events)
}

// cursorAt looks a logical position up in the zones.
func (w *window) cursorAt(x, y float64) platform.Cursor {
	scale := w.reported.Scale
	return platform.CursorAt(w.zones, image.Pt(int(math.Floor(x*scale)), int(math.Floor(y*scale))))
}

// refreshCursor applies the zones to wherever the pointer is now, without
// waiting for motion. GDK shows an area's cursor only while the pointer is over
// it, so other windows are never affected, and the position query's return,
// the window under the pointer, is not needed (on X11 it can be null even then).
func (b *Backend) refreshCursor(w *window) {
	shape := platform.CursorDefault
	if gdk := n.widgetWindow(w.area); gdk != 0 && len(w.zones) > 0 {
		if seat := n.defaultSeat(n.displayDefault()); seat != 0 {
			var x, y int32
			if pointer := n.seatPointer(seat); pointer != 0 {
				n.devicePosition(gdk, pointer, &x, &y, 0)
				shape = w.cursorAt(float64(x), float64(y))
			}
		}
	}
	b.setCursor(w, shape)
}

// setCursor changes the area's cursor, only when the shape changes.
func (b *Backend) setCursor(w *window, shape platform.Cursor) {
	if shape == w.cursor {
		return
	}
	gdk := n.widgetWindow(w.area)
	if gdk == 0 {
		return
	}
	var cursor uintptr
	if name := cursorNames[shape]; name != "" {
		if cursor = b.cursors[shape]; cursor == 0 {
			// Zero means the theme has no such cursor; the default stays.
			if cursor = n.cursorNew(n.displayDefault(), name); cursor != 0 {
				if b.cursors == nil {
					b.cursors = make(map[platform.Cursor]uintptr)
				}
				b.cursors[shape] = cursor
			}
		}
	}
	w.cursor = shape
	n.windowSetCursor(gdk, cursor)
}

// endCursorHold lets the cursor follow the pointer again after a press.
func (b *Backend) endCursorHold(w *window) {
	if w.cursorHeld {
		w.cursorHeld = false
		b.refreshCursor(w)
	}
}
