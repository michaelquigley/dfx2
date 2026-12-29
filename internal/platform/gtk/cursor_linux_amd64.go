package gtk

import "github.com/michaelquigley/dfx2/internal/platform"

// Cursor zones. The backend resolves hover itself, so moving the pointer over a
// window queues no input and requests no frame, except on entering or leaving a
// zone that asks for hover. Everything here runs on the UI thread.

// cursorNames are GDK's CSS cursor names; the default shape is no cursor of
// our own, so the area inherits the toplevel's.
var cursorNames = map[platform.Cursor]string{
	platform.CursorResizeHorizontal: "ew-resize",
	platform.CursorResizeVertical:   "ns-resize",
	platform.CursorText:             "text",
}

// SetCursorZones replaces a drawn window's zones. GDK reports hover to the
// backend only while there are some, so a window that never has any keeps its
// event mask and idle behavior.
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
		b.refreshHover(id, w)
	}
	return nil
}

// trackHover adds or removes plain pointer motion, and the pointer's comings and
// goings, in the area's live event mask. gtk_widget_add_events can only add, and
// does this same call itself.
func (b *Backend) trackHover(w *window, on bool) {
	gdk := n.widgetWindow(w.area)
	if gdk == 0 {
		return
	}
	events := n.windowEvents(gdk) &^ gdkHoverMask
	if on {
		events |= gdkHoverMask
	}
	n.windowSetEvents(gdk, events)
}

// cursorAt looks a logical position up in the zones.
func (w *window) cursorAt(x, y float64) platform.Cursor {
	return platform.CursorAt(w.zones, platform.Pixel(x, y, w.reported.Scale))
}

// hover reports an unpressed pointer's logical position to the core, only when
// that changes the hover zone it is over.
func (b *Backend) hover(id platform.ID, w *window, x, y float64, refreshed bool) {
	p := platform.Pixel(x, y, w.reported.Scale)
	if platform.HoverChanged(w.zones, w.pointer, p) {
		w.pointer = p
		b.sink(platform.Event{Kind: platform.InputReceived, Window: id, Input: platform.Input{Kind: platform.PointerMove, X: x, Y: y, Refreshed: refreshed}})
	}
}

// refreshHover finds the pointer for hover zones that have just arrived or
// moved. Unlike refreshCursor it must know whether the pointer is over the area
// at all: Wayland goes on answering a position query after the pointer has left.
func (b *Backend) refreshHover(id platform.ID, w *window) {
	gdk := n.widgetWindow(w.area)
	if gdk == 0 || !platform.HasHover(w.zones) {
		return
	}
	x, y := platform.PointerAway, platform.PointerAway
	if seat := n.defaultSeat(n.displayDefault()); seat != 0 {
		if pointer := n.seatPointer(seat); pointer != 0 {
			if n.windowAtPointer(pointer, &x, &y) != gdk {
				x, y = platform.PointerAway, platform.PointerAway
			}
		}
	}
	b.hover(id, w, x, y, true)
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
