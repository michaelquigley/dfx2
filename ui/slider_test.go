package ui

import (
	"fmt"
	"math"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// slider records one slider over a model value and reports its edits.
func (b *bench) slider(f *Frame, key string, value *float64, lo, hi float64) {
	out, changed := f.Slider(key, key, *value, lo, hi)
	if changed {
		b.commands = append(b.commands, fmt.Sprintf("%s=%g", key, out))
		*value = out
	}
}

// at is the logical point on a slider's field where the thumb's center sits at
// a normalized position, level with the field's middle.
func (b *bench) at(path string, position float64) (x, y float64) {
	b.t.Helper()
	r := b.field(path)
	g := newSliderGeometry(r, b.scale)
	x = (float64(g.left) + float64(g.thumb)/2 + position*float64(g.travel)) / b.scale
	return x, float64(r.Min.Y+r.Max.Y) / 2 / b.scale
}

// A slider is 200 wide at the root, from x=16, with 2 of inset and a 14 thumb:
// the thumb's center travels 182, from x=25 to x=207.
func TestSliderGeometry(t *testing.T) {
	v := 50.0
	b := newBench(t, func(b *bench, f *Frame) {
		b.slider(f, "v", &v, 0, 100)
		f.Column(Layout{Width: 100}, func(f *Frame) { f.Slider("narrow", "a long caption", 1, 0, 2) })
	})
	if r := b.field("v"); r.Min.X != 16 || r.Dx() != 200 {
		t.Fatalf("field %v", r)
	}
	if x, _ := b.at("v", 0); x != 25 {
		t.Fatalf("travel starts at %v", x)
	}
	if x, _ := b.at("v", 1); x != 207 {
		t.Fatalf("travel ends at %v", x)
	}
	// Narrower room narrows the field, and the caption is what gives way.
	if r := b.field("narrow"); r.Dx() != 100 {
		t.Fatalf("narrow field %v", r)
	}
}

func TestATrackPressMovesTheThumbThereAndStartsADrag(t *testing.T) {
	v, other := 50.0, 0.0
	b := newBench(t, func(b *bench, f *Frame) {
		b.slider(f, "v", &v, 0, 100)
		b.slider(f, "o", &other, 0, 1)
	})
	x, y := b.at("v", 0.25)
	b.run(down(x, y))
	b.want("v=25")
	if b.c.focus != "v" || b.c.capture != "v" || !itemOf(t, b.c, "v").pressed {
		t.Fatalf("focus %q capture %q", b.c.focus, b.c.capture)
	}
	// The drag continues from there, whatever lies under the pointer.
	x2, _ := b.at("v", 0.75)
	_, oy := b.at("o", 0.5)
	b.run(motion(x2, oy))
	b.run(up(x2, oy))
	b.want("v=25", "v=75")
	if b.c.capture != "" || other != 0 {
		t.Fatalf("capture %q, other %v", b.c.capture, other)
	}
}

// Queued together, the press's value comes first, the motion stays with that
// slider and the release reports only movement still unreported, once.
func TestAQueuedTrackPressMotionAndReleaseEditInOrder(t *testing.T) {
	for _, tc := range []struct {
		release float64
		want    []string
	}{{0.75, []string{"v=25", "v=75"}}, {0.5, []string{"v=25", "v=75", "v=50"}}} {
		v, other, evaluations := 50.0, 0.0, 0
		b := newBench(t, func(b *bench, f *Frame) {
			evaluations++
			b.slider(f, "v", &v, 0, 100)
			b.slider(f, "o", &other, 0, 1)
		})
		evaluations = 0
		x, y := b.at("v", 0.25)
		x2, _ := b.at("v", 0.75)
		x3, oy := b.at("o", tc.release)
		b.run(down(x, y), motion(x2, oy), up(x3, oy))
		b.want(tc.want...)
		if evaluations != len(tc.want) || b.c.capture != "" || other != 0 {
			t.Fatalf("%d evaluations, capture %q, other %v", evaluations, b.c.capture, other)
		}
	}
}

// A track press behind a wheel notch on the same slider waits for the view,
// keeping the slider it pressed even if the layout moves it meanwhile.
func TestATrackPressWaitsBehindAnEditAndKeepsItsSlider(t *testing.T) {
	v, w := 50.0, 50.0
	swapped := false
	b := newBench(t, func(b *bench, f *Frame) {
		if swapped {
			b.slider(f, "w", &w, 0, 100)
			b.slider(f, "v", &v, 0, 100)
		} else {
			b.slider(f, "v", &v, 0, 100)
			b.slider(f, "w", &w, 0, 100)
		}
		swapped = len(b.commands) > 0
	})
	x, y := b.at("v", 0.5)
	px, _ := b.at("v", 0.25)
	b.send(wheel(x, y, 1, 0), down(px, y))
	b.frame()
	b.want("v=51")
	if b.c.deferredSlide == nil || b.c.capture != "" {
		t.Fatal("the press did not wait")
	}
	b.settle()
	b.want("v=51", "v=25")
	if b.c.capture != "v" || w != 50 {
		t.Fatalf("capture %q, w %v", b.c.capture, w)
	}
}

func TestADeferredTrackPressWhoseSliderLeavesEditsNothing(t *testing.T) {
	v, shown := 50.0, true
	b := newBench(t, func(b *bench, f *Frame) {
		if shown {
			b.slider(f, "v", &v, 0, 100)
		}
		shown = len(b.commands) == 0
	})
	x, y := b.at("v", 0.5)
	px, _ := b.at("v", 0.25)
	b.run(wheel(x, y, 1, 0), down(px, y))
	b.want("v=51")
	if b.c.capture != "" || b.c.focus != "" {
		t.Fatalf("capture %q focus %q", b.c.capture, b.c.focus)
	}
}

// Pressing the thumb, anywhere on it, keeps the grab: releasing without moving
// edits nothing, and motion moves the value by the pointer's travel.
func TestAnOffCenterThumbGrabKeepsItsOffsetAndClamps(t *testing.T) {
	zoom := 1.0
	b := newBench(t, func(b *bench, f *Frame) { b.slider(f, "z", &zoom, 0.5, 3) })
	center, y := b.at("z", 0.2) // 61.4; the thumb spans 54 to 68
	grab := 66.0
	if math.Abs(grab-center) < 4 {
		t.Fatalf("thumb center %v", center)
	}
	b.run(down(grab, y), up(grab, y))
	b.want()
	if b.c.focus != "z" {
		t.Fatalf("focus %q", b.c.focus)
	}
	b.run(down(grab, y), motion(grab+45.5, y)) // a quarter of the travel
	b.run(motion(-5000, y))
	b.run(motion(5000, y))
	b.run(motion(grab, y), up(grab, y))
	b.want("z=1.625", "z=0.5", "z=3", "z=1")
}

// Pressed beyond either end of its travel, the thumb stops at the bound, and
// follows the pointer again once it comes back.
func TestAPressBeyondTheTravelClampsThenFollows(t *testing.T) {
	v := 50.0
	b := newBench(t, func(b *bench, f *Frame) { b.slider(f, "v", &v, 0, 100) })
	r := b.field("v")
	_, y := b.at("v", 0)
	end := float64(r.Max.X) - 1
	b.run(down(end, y), motion(end-5, y))
	mid, _ := b.at("v", 0.5)
	b.run(motion(mid, y), up(mid, y))
	b.want("v=100", "v=50")
}

// Cancellation ends the drag and keeps what was reported; a value the
// application supplies never reports an edit.
func TestCancellationKeepsEditsAndSuppliedValuesNeverReport(t *testing.T) {
	v := 50.0
	b := newBench(t, func(b *bench, f *Frame) { b.slider(f, "v", &v, 0, 100) })
	x, y := b.at("v", 0.25)
	b.run(down(x, y))
	v = 80 // an external update during the drag does not move the thumb
	b.frame()
	if got := itemOf(t, b.c, "v").value; got != 25 {
		t.Fatalf("shows %v during the drag", got)
	}
	b.run(platform.Input{Kind: platform.FocusLost})
	x2, _ := b.at("v", 0.75)
	b.run(motion(x2, y), up(x2, y))
	b.want("v=25")
	b.frame()
	if got := itemOf(t, b.c, "v").value; got != 80 || b.c.capture != "" {
		t.Fatalf("shows %v, capture %q", got, b.c.capture)
	}
	v = 50 // a reset
	b.frame()
	b.want("v=25")
}

// Keys step by fractions of the range from the current value, staying on a
// decimal grid, so stepping off a preset and back lands on it exactly.
func TestKeysStepByFractionsOfTheRange(t *testing.T) {
	zoom, volume := 1.0, 50.0
	b := newBench(t, func(b *bench, f *Frame) {
		b.slider(f, "z", &zoom, 0.5, 3)
		b.slider(f, "v", &volume, 0, 100)
	})
	right, left := key(platform.KeyArrowRight), key(platform.KeyArrowLeft)
	b.run(tab(), right, right, right, right)
	if zoom != 1.1 {
		t.Fatalf("four steps reach %v", zoom)
	}
	b.run(key(platform.KeyPageUp), key(platform.KeyPageDown), key(platform.KeyArrowUp), key(platform.KeyArrowDown))
	b.run(key(platform.KeyHome), left, key(platform.KeyEnd), right)
	for range 6 {
		b.run(key(platform.KeyPageDown))
	}
	b.run(right, left)
	b.want("z=1.025", "z=1.05", "z=1.075", "z=1.1", "z=1.35", "z=1.1", "z=1.125", "z=1.1", "z=0.5", "z=3",
		"z=2.75", "z=2.5", "z=2.25", "z=2", "z=1.75", "z=1.5", "z=1.525", "z=1.5")
	if zoom != 1.5 {
		t.Fatalf("back to %v", zoom)
	}
	b.commands = nil
	b.run(tab(), right, key(platform.KeyPageUp), key(platform.KeyHome), key(platform.KeyEnd))
	b.want("v=51", "v=61", "v=0", "v=100")
	// During a drag the keys do nothing.
	x, y := b.at("v", 0.5)
	b.run(down(x, y), key(platform.KeyHome), up(x, y))
	b.want("v=51", "v=61", "v=0", "v=100", "v=50")
}

// The wheel steps by fractions of the range over the field, whatever has focus,
// with Control ten times and Alt a tenth; fractions move in proportion.
func TestWheelStepsAndModifiersOverASlider(t *testing.T) {
	zoom, volume := 1.0, 50.0
	b := newBench(t, func(b *bench, f *Frame) {
		b.slider(f, "z", &zoom, 0.5, 3)
		b.slider(f, "v", &volume, 0, 100)
	})
	b.run(tab()) // z has focus
	x, y := b.at("v", 0.5)
	b.run(wheel(x, y, 1, platform.ModAlt))
	if volume != 50.1 || readout(volume) != "50.1" || b.c.focus != "z" {
		t.Fatalf("volume %v, focus %q", volume, b.c.focus)
	}
	x, y = b.at("z", 0.2)
	b.run(wheel(x, y, 1, platform.ModAlt))
	if zoom != 1.0025 || readout(zoom) != "1.0025" || math.Abs(50*zoom-50-0.125) > 1e-9 {
		t.Fatalf("an Alt notch gives %v", zoom)
	}
	b.commands, zoom = nil, 1
	b.frame()
	b.run(wheel(x, y, 1, 0), wheel(x, y, -1, 0), wheel(x, y, 1, platform.ModControl),
		wheel(x, y, 1, platform.ModControl|platform.ModAlt), wheel(x, y, 1, platform.ModShift),
		wheel(x, y, 0.5, 0), wheel(x, y, -2.5, platform.ModControl))
	b.want("z=1.025", "z=1", "z=1.25", "z=1.275", "z=1.2875", "z=0.6625")
	// At a bound a further notch edits nothing.
	b.commands = nil
	b.run(wheel(x, y, -1, platform.ModControl), wheel(x, y, -1, 0))
	b.want("z=0.5")
}

// Only the field takes the pointer: the caption is like empty space.
func TestTheCaptionTakesNoInput(t *testing.T) {
	v := 50.0
	b := newBench(t, func(b *bench, f *Frame) { b.slider(f, "v", &v, 0, 100) })
	r := rectOf(t, b.c, "v")
	field := b.field("v")
	if r.Dx() <= field.Dx() {
		t.Fatalf("no caption: %v %v", r, field)
	}
	x, y := float64(field.Max.X)+10, float64(field.Min.Y+field.Max.Y)/2
	b.run(down(x, y), up(x, y), wheel(x, y, 1, 0))
	b.want()
	if b.c.focus != "" {
		t.Fatalf("focus %q", b.c.focus)
	}
}

// Inside a scroll area a slider follows the scroll rules: a notch at its limit
// stays consumed, a held area keeps the wheel from it, and a key for a slider
// scrolled away only brings it back.
func TestSlidersInScrollAreas(t *testing.T) {
	var s Scroll
	v := 0.0
	b := newBench(t, func(b *bench, f *Frame) {
		f.Scroll("a", Layout{Height: 200}, &s, func(f *Frame) {
			b.slider(f, "v", &v, 0, 100)
			block(f, 10, 600)
		})
	})
	x, y := b.at("a/v", 0)
	b.run(wheel(x, y, -1, 0))
	if b.want(); s.Y != 0 {
		t.Fatalf("a notch at the limit scrolled to %v", s.Y)
	}
	b.run(wheel(x, y, 1, platform.ModShift)) // sideways: never an edit
	b.want()

	// Scrolled down, the wheel brings the slider back under the pointer and holds.
	s.Y = 70
	b.frame()
	b.run(wheel(x, y, 1, 0))
	if h := b.c.hitAt(x, y); s.Y != 0 || h == nil || h.path != "a/v" || b.c.hold == nil {
		t.Fatalf("scrolled to %v, under the pointer %v", s.Y, h)
	}
	b.run(wheel(x, y, 1, 0))
	b.want()
	b.run(down(x+500, y), up(x+500, y), wheel(x, y, 1, 0)) // a press ends the hold
	b.want("v=1")

	b.commands = nil
	b.run(tab())
	s.Y = 400
	b.frame()
	right := key(platform.KeyArrowRight)
	b.run(right, held(right), keyUp(platform.KeyArrowRight))
	if b.want(); s.Y != 0 {
		t.Fatalf("revealed to %v", s.Y)
	}
	b.run(right)
	b.want("v=2")
}

// Bounds that are not on the decimal grid are still reached exactly, and a
// notch outward from one edits nothing.
func TestOffGridBoundsAreExact(t *testing.T) {
	lo, hi := 0.1234567, 2.1234563
	v := lo
	b := newBench(t, func(b *bench, f *Frame) { b.slider(f, "s", &v, lo, hi) })
	x, y := b.at("s", 0)
	b.run(tab(), key(platform.KeyHome), wheel(x, y, -1, 0), key(platform.KeyEnd), wheel(x, y, 1, 0),
		key(platform.KeyArrowRight), key(platform.KeyHome))
	b.want("s=2.1234563", "s=0.1234567")
	if v != lo {
		t.Fatalf("Home gives %v", v)
	}
}

func TestReadoutRoundsOnlyForDisplay(t *testing.T) {
	for value, want := range map[float64]string{1: "1", 1.000025: "1", 1.0025: "1.0025", 50.1: "50.1", 100: "100",
		0.5: "0.5", -0.00001: "0", 2.99999: "3", 1.23456: "1.2346"} {
		if got := readout(value); got != want {
			t.Errorf("readout(%v) = %q, want %q", value, got, want)
		}
	}
}

func TestInvalidSliderArgumentsPanic(t *testing.T) {
	for name, args := range map[string][3]float64{
		"reversed": {1, 2, 1}, "empty": {1, 1, 1}, "NaN bound": {0, nan(), 1}, "infinite bound": {0, 0, math.Inf(1)},
		"below": {-0.1, 0, 1}, "above": {1.1, 0, 1}, "NaN value": {nan(), 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			c := testContent(t, func(f *Frame) { f.Slider("s", "", args[0], args[1], args[2]) })
			frame(t, c, request(0, 400, 400, 1))
		})
	}
}

// The workspace example's viewer: one zoom factor, a preset list recorded
// before the slider, and an Invalidate when a slider edit changes the preset.
// A notch queued right behind a choice starts from the chosen zoom, and the
// list clears without more input.
func TestANotchQueuedBehindAPresetChoiceStartsFromIt(t *testing.T) {
	var presets []string
	for percent := 50; percent <= 300; percent += 25 {
		presets = append(presets, fmt.Sprintf("%d%%", percent))
	}
	index := func(zoom float64) int {
		for i := range presets {
			if 0.5+0.25*float64(i) == zoom {
				return i
			}
		}
		return -1
	}
	zoom, side := 1.0, 0.0
	c := runCore(t, func(c *coreBench, f *Frame) {
		shown, edited := index(zoom), false
		if i, changed := f.Combo("preset", "Preset", shown, presets); changed {
			zoom, shown, edited = 0.5+0.25*float64(i), i, true
			c.record("preset=%d", i)
		}
		if z, changed := f.Slider("zoom", "Zoom", zoom, 0.5, 3); changed {
			zoom, edited = z, true
			c.record("zoom=%g", z)
			if index(z) != shown {
				_ = c.window.Invalidate()
			}
		}
		at := 50 * zoom
		f.Canvas(Layout{Width: 4*at + 30, Height: at}, func(cv *Canvas) {
			cv.FillRect(0, 0, at, at, RGB(204, 51, 51))
			side = at
			if edited { // the side this edit's own evaluation draws, before pixel rounding
				c.record("side=%g", at)
			}
		})
	})
	defer c.stop()
	var field, slider [2]float64
	c.onUIThread(func() {
		r := c.window.c.hitOf("preset").rect
		field = [2]float64{float64(r.Min.X + 5), float64(r.Min.Y + 5)}
		r = c.window.c.hitOf("zoom").rect
		slider = [2]float64{float64(r.Min.X+r.Max.X) / 2, float64(r.Min.Y+r.Max.Y) / 2}
	})
	c.input(down(field[0], field[1]), up(field[0], field[1]))
	c.waitIdle()
	down := key(platform.KeyArrowDown)
	c.input(down, down, enter(), wheel(slider[0], slider[1], 1, 0))
	c.waitIdle()
	c.want("preset=4", "side=75", "zoom=1.525", "side=76.25")
	c.onUIThread(func() {
		if zoom != 1.525 || side != 50*1.525 {
			t.Errorf("zoom %v, side %v", zoom, side)
		}
		if got := itemOf(t, c.window.c, "preset").value; got != -1 {
			t.Errorf("Preset shows %v", got)
		}
	})
}
