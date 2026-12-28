//go:build windows && amd64

package main

import (
	"bytes"
	"fmt"
	"math"
	"time"
)

// Stage 7.3's slider case follows the slider run of
// evidence/example-ports/linux/workspace_drive.py with the same check names:
// Viewer's Preset and Zoom share one factor, and Settings' Volume is in
// percent. Values are read from where a thumb is, to a pixel, and the squares'
// side; precise deltas belong to the ui package's tests.

const (
	vkMenu, vkPrior, vkNext = 0x12, 0x21, 0x22
)

// notchWith sends one wheel notch with modifiers held. Alt is held a while
// either side, as the stage 2 Alt-wheel driver did.
func (r *run) notchWith(up bool, mods ...uint16) {
	pause := 20 * time.Millisecond
	for _, m := range mods {
		if m == vkMenu {
			pause = 200 * time.Millisecond
		}
	}
	for _, m := range mods {
		key(m, false)
		time.Sleep(pause)
	}
	delta := int32(wheelDelta)
	if !up {
		delta = -delta
	}
	fail(wheel(delta))
	time.Sleep(pause)
	for i := len(mods) - 1; i >= 0; i-- {
		key(mods[i], true)
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300*time.Millisecond + 2*pause)
}

// fieldBytes is field i's pixels as last seen, to tell whether its readout changed.
func fieldBytes(l *look, i int) []byte {
	if i >= len(l.fields) {
		fail(fmt.Errorf("no field %d: %s", i, l))
	}
	var b bytes.Buffer
	for y := l.fields[i].a; y < l.fields[i].b; y++ {
		for x := left; x < left+200; x++ {
			c := l.img.RGBAAt(x, y)
			b.Write([]byte{c.R, c.G, c.B})
		}
	}
	return b.Bytes()
}

// presetShown reports whether Preset, Viewer's field 1, shows a choice: any text in it.
func presetShown(l *look) bool {
	if len(l.fields) < 2 {
		return false
	}
	f := l.fields[1]
	for y := f.a + 5; y < f.b-5; y++ {
		for x := left + 8; x < left+176; x++ {
			if l.img.RGBAAt(x, y) != faceColor {
				return true
			}
		}
	}
	return false
}

func (r *run) caseSlider() {
	v, s := "viewer", "settings"
	switched := func(from, to string) string { return fmt.Sprintf("switched from '%s' to '%s'", from, to) }
	zoomOf := func(l *look) float64 {
		if len(l.thumbs) < 3 || l.thumbs[2] < 0 {
			return -1
		}
		return 0.5 + 2.5*l.thumbs[2]
	}
	shows := func(name string, zoom float64, side int, chosen bool, shot string) *look {
		l := r.look(shot)
		got := zoomOf(l)
		r.check(name, math.Abs(got-zoom) <= 0.015 && l.side == side && presetShown(l) == chosen && l.drawing() == "",
			fmt.Sprintf("zoom %.3f side %d preset %v drawing %q, want %.4f %d %v; %s", got, l.side, presetShown(l), l.drawing(), zoom, side, chosen, l))
		return l
	}
	keys := func(vk uint16) { r.burst(k(vk)) }

	r.step("Viewer: Preset and Zoom share one factor")
	r.chord(ctrl, vk2)
	r.drain(500 * time.Millisecond)
	l := shows("Viewer starts at 1x, 100% and 50-unit squares", 1, 50, true, "slider-viewer")
	x, y := thumbMiddle(l, 2)
	r.click(x+4, y)
	shows("pressing Zoom's thumb off-center changes nothing", 1, 50, true, "")
	for i := 0; i < 4; i++ {
		keys(vkRight)
	}
	shows("four Right presses give 1.1x, a blank Preset and 55-unit squares", 1.1, 55, false, "slider-between")
	r.field(1)
	r.row(4)
	shows("choosing 150% gives 1.5x and 75-unit squares, and Zoom follows", 1.5, 75, true, "slider-preset")
	r.chord(ctrl, vkR)
	l = shows("Ctrl+R restores 1x, 100% and 50-unit squares", 1, 50, true, "")

	r.step("the track, a drag through the presets, and past the field's end")
	r.at(track(l, 2, 0.8))
	r.down()
	time.Sleep(200 * time.Millisecond)
	l = r.look("slider-grabbed")
	r.check("a press on the track jumps there at once and grabs",
		len(l.thumbs) > 2 && near(l.thumbs[2], 0.8) && l.grabbed && abs(l.side-125) <= 1, l.String())
	var sides []int
	for _, p := range []float64{0.6, 0.4, 0.2} {
		r.at(track(l, 2, p))
		time.Sleep(200 * time.Millisecond)
		sides = append(sides, r.look("").side)
	}
	r.check("the squares follow a drag through the presets", sides[0] > sides[1] && sides[1] > sides[2] && abs(sides[2]-50) <= 1,
		fmt.Sprint(sides))
	// Below the window, as a stream.
	o := r.origin()
	x, _ = track(l, 2, 0.2)
	for i := 1; i <= 5; i++ {
		r.atScreen(o.x+int32(x), o.y+int32(l.ch+20*i))
	}
	x, _ = track(l, 2, 0.6)
	r.atScreen(o.x+int32(x), o.y+int32(l.ch+100))
	time.Sleep(300 * time.Millisecond)
	out := r.look("slider-outside")
	r.check("outside the window the drag goes on: 2x, still grabbed",
		len(out.thumbs) > 2 && math.Abs(out.thumbs[2]-0.6) <= 0.01 && out.grabbed, out.String())
	for i := 1; i <= 5; i++ {
		r.atScreen(o.x+int32(x+100*i), o.y+int32(l.ch+100))
	}
	time.Sleep(300 * time.Millisecond)
	r.release()
	l = shows("past the field's end, still outside, it stops at 3x and the release there keeps it", 3, 150, true, "slider-dragged")
	r.check("released, the thumb is muted again", !l.grabbed, l.String())

	r.step("the wheel, from 1x, leaving focus on Preset")
	r.chord(ctrl, vkR)
	r.burst(k(vkShift, vkTab)) // from Zoom to Preset
	l = r.look("")
	r.at(track(l, 2, 0.5))
	r.notchWith(true)
	shows("a notch up gives 1.025x", 1.025, 51, false, "")
	r.notchWith(false)
	shows("and one down returns to 100% exactly", 1, 50, true, "")
	r.notchWith(true, vkControl)
	l = shows("Ctrl moves ten times as far, to 125%", 1.25, 63, true, "")
	before := fieldBytes(l, 2)
	r.notchWith(true, vkMenu)
	l = shows("Alt moves a tenth: off the preset, the squares all but still", 1.2525, 63, false, "")
	r.check("and the readout changed", !bytes.Equal(fieldBytes(l, 2), before), l.String())
	r.notchWith(true, vkControl, vkMenu)
	l = shows("Ctrl+Alt is a plain notch, to 1.2775x", 1.2775, 64, false, "")
	before = fieldBytes(l, 2)
	r.notchWith(true, vkShift)
	l = r.look("")
	r.check("Shift turns the wheel sideways, which edits nothing", bytes.Equal(fieldBytes(l, 2), before), l.String())
	keys(vkReturn)
	l = r.look("slider-focus")
	r.check("the wheel left focus on Preset: Enter opens its list", l.list != nil, l.String())
	keys(vkEscape)

	r.step("keys on the focused slider")
	keys(vkTab)
	keys(vkPrior)
	shows("Page Up adds a tenth of the range", 1.5275, 76, false, "")
	keys(vkEnd)
	shows("End is 3x", 3, 150, true, "")
	keys(vkHome)
	keys(vkNext)
	shows("Home is 0.5x, and Page Down there does nothing", 0.5, 25, true, "")
	keys(vkRight)
	shows("one Right from there is 0.525x", 0.525, 26, false, "slider-small")

	r.step("an open Preset list owns the window's input")
	r.field(1)
	l = r.look("")
	if l.list == nil {
		fail(fmt.Errorf("Preset's list did not open: %s", l))
	}
	r.at(left+60, l.list.a+40)
	r.notch(-1)
	r.field(0)
	l = shows("a press on the selector only closes Preset's list", 0.525, 26, false, "")
	r.check("and opens no other", l.list == nil, l.String())
	r.said("nothing switched")

	r.step("each view keeps its own value and its own reset")
	r.chord(ctrl, vk3)
	r.drain(300 * time.Millisecond)
	l = r.look("slider-settings")
	r.click(track(l, 1, 0.25))
	l = r.look("")
	r.check("a press on Volume's track gives 25", near(l.slider, 0.25), l.String())
	before = fieldBytes(l, 1)
	r.at(track(l, 1, 0.9))
	r.notchWith(true, vkMenu)
	l = r.look("slider-volume")
	r.check("an Alt notch moves Volume a tenth of a percent: the readout changes and the thumb all but stays",
		!bytes.Equal(fieldBytes(l, 1), before) && len(l.thumbs) > 1 && near(l.thumbs[1], 0.25), l.String())
	r.chord(ctrl, vkR)
	l = r.look("")
	r.check("Ctrl+R in Settings restores 50", near(l.slider, 0.5), l.String())
	r.chord(ctrl, vk2)
	shows("and leaves Viewer's 0.525x", 0.525, 26, false, "")
	r.chord(ctrl, vk3)
	l = r.look("")
	r.click(track(l, 1, 0.25))
	r.chord(ctrl, vk2)
	r.chord(ctrl, vkR)
	shows("Ctrl+R in Viewer restores 1x", 1, 50, true, "")
	r.chord(ctrl, vk3)
	l = r.look("")
	r.check("and leaves Volume at 25", near(l.slider, 0.25), l.String())
	r.said("each shortcut is one switch", switched(s, v), switched(v, s), switched(s, v), switched(v, s))
	r.idle("a settled window is idle")
	r.drain(300 * time.Millisecond)
	r.chord(ctrl, vkQ)
	r.finish("Ctrl+Q", false)
}
