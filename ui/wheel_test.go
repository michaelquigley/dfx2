package ui

import (
	"fmt"
	"image"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

func wheel(x, y, notches float64, mods platform.Modifiers) platform.Input {
	return platform.Input{Kind: platform.Wheel, X: x, Y: y, Scroll: notches, Modifiers: mods}
}

func TestWheelEditsTheFaderUnderThePointerAndLeavesFocus(t *testing.T) {
	a, bv := 0.5, 0.5
	b := newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 8}, func(f *Frame) {
			b.fader(f, "a", &a)
			b.fader(f, "b", &bv)
		})
	})
	b.send(tab()) // a has focus
	b.settle()
	x, y := b.center("b")
	b.send(wheel(x, y, 1, 0))
	b.settle()
	b.want("b=0.51")
	if b.c.focus != "a" || b.c.capture != "" {
		t.Fatalf("wheel moved focus to %q or captured %q", b.c.focus, b.c.capture)
	}
	ax, _ := b.center("a")
	b.send(wheel(ax, y, -1, 0), wheel(x+200, y, 1, 0)) // the second is over nothing
	b.settle()
	b.want("b=0.51", "a=0.49")
}

func TestWheelDirectionModifiersAndFractions(t *testing.T) {
	gain := 0.5
	b := newBench(t, func(b *bench, f *Frame) { b.fader(f, "g", &gain) })
	x, y := b.center("g")
	b.send(wheel(x, y, 1, 0), wheel(x, y, -1, 0),
		wheel(x, y, 1, platform.ModControl), wheel(x, y, 1, platform.ModAlt),
		wheel(x, y, 1, platform.ModControl|platform.ModAlt), wheel(x, y, 1, platform.ModShift), // Shift is sideways
		wheel(x, y, 0.5, 0), wheel(x, y, -2.5, platform.ModControl))
	b.settle()
	b.want("g=0.51", "g=0.5", "g=0.6", "g=0.601", "g=0.611", "g=0.616", "g=0.366")
}

func TestWheelClampsAtTheEndsWithoutAnEdit(t *testing.T) {
	gain := 0.995
	b := newBench(t, func(b *bench, f *Frame) { b.fader(f, "g", &gain) })
	// The handle moves as the value changes; the pointer stays over the fader.
	x, y := b.center("g")
	b.send(wheel(x, y, 1, 0), wheel(x, y, 3, 0), wheel(x, y, -1, platform.ModControl|platform.ModAlt))
	b.settle()
	b.want("g=1", "g=0.99")
	gain = 0
	b.frame()
	b.send(wheel(x, y, -1, platform.ModControl))
	b.settle()
	b.want("g=1", "g=0.99")
}

func TestQueuedWheelNotchesAreOrderedEditsFromTheValueShown(t *testing.T) {
	// A delayed device: the view keeps supplying 0.5 while edits are outstanding.
	evaluations := 0
	b := newBench(t, func(b *bench, f *Frame) {
		evaluations++
		if out, changed := f.Fader("g", 0.5); changed {
			b.commands = append(b.commands, fmt.Sprint(out))
		}
	})
	evaluations = 0
	x, y := b.center("g")
	b.send(wheel(x, y, 1, 0), wheel(x, y, 1, 0), wheel(x, y, 1, 0))
	b.settle()
	b.want("0.51", "0.52", "0.53")
	if evaluations != 3 {
		t.Fatalf("%d evaluations for three notches", evaluations)
	}
}

func TestWheelIsIgnoredDuringAPointerGestureAndOverOtherControls(t *testing.T) {
	a, bv, muted := 0.5, 0.5, false
	b := newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 8}, func(f *Frame) {
			b.fader(f, "a", &a)
			b.fader(f, "b", &bv)
			b.checkbox(f, "m", &muted)
			b.button(f, "go", "go")
		})
	})
	ax, ay := b.center("a")
	bx, by := b.center("b")
	b.send(down(ax, ay))
	b.settle()
	b.send(wheel(ax, ay, 1, 0), wheel(bx, by, 1, 0)) // the drag owns the pointer
	b.settle()
	b.want()
	b.send(up(ax, ay))
	b.settle()
	mx, my := b.center("m")
	gx, gy := b.center("go")
	b.send(wheel(mx, my, 1, 0), wheel(gx, gy, 1, 0))
	b.settle()
	b.frame()
	b.want()
	if muted || b.c.focus != "a" {
		t.Fatalf("wheel over other controls: muted=%t focus=%q", muted, b.c.focus)
	}
}

func TestWheelReachesOnlyTheVisiblePartOfAFader(t *testing.T) {
	gain := 0.5
	b := newBench(t, func(b *bench, f *Frame) {
		f.Column(Layout{Height: 80}, func(f *Frame) { b.fader(f, "g", &gain) })
	})
	r := rectOf(t, b.c, "g")
	x := float64(r.Min.X+r.Max.X) / 2
	b.send(wheel(x, float64(r.Min.Y)+100, 1, 0)) // inside the fader, below its clip
	b.settle()
	b.want()
	b.send(wheel(x, float64(r.Min.Y)+40, 1, 0))
	b.settle()
	b.want("g=0.51")
}

// A notch deferred behind its fader's pending edit keeps that fader and its
// movement. The evaluation that deferred it moves B under the pointer; the
// retry still reaches A, from A's latest value, and never B.
func TestDeferredWheelNotchKeepsItsFaderAcrossReorder(t *testing.T) {
	order := []string{"a", "b"}
	values := map[string]float64{"a": 0.5, "b": 0.5}
	b := newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 8}, func(f *Frame) {
			for _, id := range order {
				value := values[id]
				b.fader(f, id, &value)
				values[id] = value
			}
		})
	})
	x, y := b.center("a")
	b.send(wheel(x, y, 1, 0), wheel(x, y, 1, platform.ModControl))
	order = []string{"b", "a"} // the first evaluation records B where A was
	b.frame()
	b.want("a=0.51")
	if len(b.queue) != 1 {
		t.Fatalf("remaining events %d, want the deferred notch", len(b.queue))
	}
	at := image.Pt(int(x*b.scale), int(y*b.scale))
	if !at.In(rectOf(t, b.c, "b")) || at.In(rectOf(t, b.c, "a")) {
		t.Fatalf("layout did not move B under the pointer: b=%v a=%v", rectOf(t, b.c, "b"), rectOf(t, b.c, "a"))
	}
	b.settle()
	b.frame()
	b.want("a=0.51", "a=0.61")
}

func TestDeferredWheelNotchWhoseFaderIsRemovedEditsNothing(t *testing.T) {
	order := []string{"a", "b"}
	values := map[string]float64{"a": 0.5, "b": 0.5}
	b := newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 8}, func(f *Frame) {
			for _, id := range order {
				value := values[id]
				b.fader(f, id, &value)
				values[id] = value
			}
		})
	})
	x, y := b.center("a")
	b.send(wheel(x, y, 1, 0), wheel(x, y, 1, 0))
	// The evaluation that defers the second notch drops A, so its first edit
	// is never reported, and its layout puts B where A was for the retry.
	order = []string{"b"}
	b.frame()
	if len(b.queue) != 1 {
		t.Fatalf("remaining events %d, want the deferred notch", len(b.queue))
	}
	if at := image.Pt(int(x*b.scale), int(y*b.scale)); !at.In(rectOf(t, b.c, "b")) {
		t.Fatalf("layout did not move B under the pointer: b=%v", rectOf(t, b.c, "b"))
	}
	b.settle()
	b.frame()
	b.want() // B, now under the pointer, inherits nothing
}
