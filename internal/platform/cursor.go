package platform

import (
	"image"
	"math"
	"slices"
)

// Cursor is a pointer shape a backend can show over part of a drawn window.
type Cursor uint8

const (
	CursorDefault Cursor = iota
	CursorResizeHorizontal
	CursorResizeVertical
	CursorText
)

// CursorZone asks for a cursor over a rectangle of a drawn window's surface, in
// its physical pixels.
type CursorZone struct {
	Rect   image.Rectangle
	Cursor Cursor
	// Hover asks to hear when the unpressed pointer enters or leaves the zone;
	// see HoverChanged.
	Hover bool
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

// PointerAway is the position a PointerMove reports, in logical units on both
// axes, when the pointer leaves a window that has hover zones.
const PointerAway = -1.0

// HoverChanged reports whether a pointer now at one physical pixel is over
// another hover zone, or none, than the position last reported to the core.
// Both are looked up in the current zones, as the core does with that position,
// so zones that move under the pointer count too.
func HoverChanged(zones []CursorZone, reported, now image.Point) bool {
	return hoverAt(zones, reported) != hoverAt(zones, now)
}

// HasHover reports whether any zone asks for hover.
func HasHover(zones []CursorZone) bool {
	return slices.ContainsFunc(zones, func(z CursorZone) bool { return z.Hover })
}

func hoverAt(zones []CursorZone, p image.Point) int {
	return slices.IndexFunc(zones, func(z CursorZone) bool { return z.Hover && p.In(z.Rect) })
}

// Pixel is the physical pixel at a logical position.
func Pixel(x, y, scale float64) image.Point {
	return image.Pt(int(math.Floor(x*scale)), int(math.Floor(y*scale)))
}
