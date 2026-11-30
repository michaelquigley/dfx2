package ui

import "testing"

// Only the visible thumb starts a drag. A press anywhere else on the fader,
// on the track above or below the thumb or beside it, is like a press on
// empty space: no edit, no capture, no focus change.
func TestATrackPressNeitherEditsNorStartsADrag(t *testing.T) {
	gain, other := 0.5, 0.5
	b := newBench(t, func(b *bench, f *Frame) { b.fader(f, "g", &gain); b.fader(f, "o", &other) })
	b.send(shiftTab()) // o has focus
	b.settle()
	r := rectOf(t, b.c, "g")
	x := float64(r.Min.X+r.Max.X) / 2
	beside := float64(r.Min.X) + faderInset/2 // the inset column, level with the thumb
	for _, at := range [][2]float64{{x, faderTop}, {x, faderBottom}, {x, thumbY(0.5) - faderHandle/2 - 1}, {beside, thumbY(0.5)}} {
		b.send(down(at[0], at[1]), motion(x, faderTop), motion(x, faderBottom), up(x, faderBottom))
		b.settle()
		b.frame()
		b.want()
		if b.c.capture != "" || b.c.focus != "o" || itemOf(t, b.c, "g").pressed {
			t.Fatalf("press at %v: capture=%q focus=%q", at, b.c.capture, b.c.focus)
		}
	}
	// The thumb's edge row itself does grab.
	edge := thumbY(0.5) - faderHandle/2
	b.send(down(x, edge), motion(x, edge-(faderBottom-faderTop)/2))
	b.settle()
	b.want("g=1")
}

// Pressing the thumb anywhere on it, and releasing without moving, edits
// nothing: the drag is relative to the grab point, not to the thumb's center.
func TestAnOffCenterThumbPressWithoutMotionChangesNothing(t *testing.T) {
	for _, offset := range []float64{-7, -0.5, 0, 3.25, 8} {
		gain := 0.37
		b := newBench(t, func(b *bench, f *Frame) { b.fader(f, "g", &gain) })
		x, _ := b.center("g")
		y := thumbY(0.37) + offset
		b.send(down(x, y))
		b.settle()
		if !itemOf(t, b.c, "g").pressed || b.c.focus != "g" {
			t.Fatalf("offset %v: the thumb press did not capture and focus", offset)
		}
		b.send(motion(x, y), up(x, y))
		b.settle()
		b.frame()
		b.want()
		if got := itemOf(t, b.c, "g").value; got != 0.37 {
			t.Fatalf("offset %v: shows %v", offset, got)
		}
	}
}

// Motion moves the value by the pointer's travel from where the thumb was
// grabbed, clamped at the ends, and back to the grab point is the grabbed value.
func TestADragMovesFromTheGrabPointAndClamps(t *testing.T) {
	gain := 0.5
	b := newBench(t, func(b *bench, f *Frame) { b.fader(f, "g", &gain) })
	x, _ := b.center("g")
	grab := thumbY(0.5) + 6 // below the thumb's center
	travel := faderBottom - faderTop
	b.send(down(x, grab), motion(x, grab-0.1*travel))
	b.settle()
	b.send(motion(x, grab+0.25*travel))
	b.settle()
	b.send(motion(x, -5000))
	b.settle()
	b.send(motion(x, grab))
	b.settle()
	b.send(motion(x, 5000), up(x, 5000))
	b.settle()
	b.want("g=0.6", "g=0.25", "g=1", "g=0.5", "g=0")
	if b.c.capture != "" {
		t.Fatal("release left the drag captured")
	}
}
