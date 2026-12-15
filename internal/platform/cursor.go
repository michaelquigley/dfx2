package platform

import "image"

// Cursor is a pointer shape a backend can show over part of a drawn window.
type Cursor uint8

const (
	CursorDefault Cursor = iota
	CursorResizeHorizontal
	CursorResizeVertical
)

// CursorZone asks for a cursor over a rectangle of a drawn window's surface, in
// its physical pixels.
type CursorZone struct {
	Rect   image.Rectangle
	Cursor Cursor
}

// CursorAt returns the first matching zone's cursor at a physical pixel, or
// CursorDefault outside every zone.
func CursorAt(zones []CursorZone, p image.Point) Cursor {
	for _, z := range zones {
		if p.In(z.Rect) {
			return z.Cursor
		}
	}
	return CursorDefault
}
