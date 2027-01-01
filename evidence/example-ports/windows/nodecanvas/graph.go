//go:build windows && amd64

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"time"
)

var (
	filterBlue = color.RGBA{82, 140, 217, 255}  // Filter's band, its pins and its link
	accent     = color.RGBA{79, 163, 247, 255}  // a selected link or border
	pinColor   = color.RGBA{182, 180, 179, 255} // pins without a color of their own
	linkColor  = color.RGBA{141, 140, 141, 255} // links likewise
)

type pt struct{ x, y float64 }

func near(a, b pt, by float64) bool { return math.Abs(a.x-b.x) <= by && math.Abs(a.y-b.y) <= by }

func same(a, b *image.RGBA) bool { return bytes.Equal(a.Pix, b.Pix) }

func is(img *image.RGBA, x, y int, c color.RGBA) bool {
	return image.Pt(x, y).In(img.Rect) && img.RGBAAt(x, y) == c
}

// band is Filter's title band: the first run of rows whose blue is thicker than a
// link, above the pins.
func band(img *image.RGBA) image.Rectangle {
	var b image.Rectangle
	for y := 40; y < img.Rect.Dy(); y++ {
		n, left, right := 0, 0, 0
		for x := range img.Rect.Dx() {
			if is(img, x, y, filterBlue) && (is(img, x, y-5, filterBlue) || is(img, x, y+5, filterBlue)) {
				if n == 0 {
					left = x
				}
				n, right = n+1, x+1
			}
		}
		if n > 14 {
			b = b.Union(image.Rect(left, y, right, y+1))
		} else if !b.Empty() {
			return b
		}
	}
	fail(fmt.Errorf("no Filter band"))
	return b
}

// pins are the centers of the discs of a color, left to right.
func pins(img *image.RGBA, c color.RGBA) (found []pt) {
	seen := make(map[image.Point]bool)
	for y := 40; y < img.Rect.Dy(); y++ {
		for x := range img.Rect.Dx() {
			if seen[image.Pt(x, y)] || !is(img, x, y, c) {
				continue
			}
			todo, box, n := []image.Point{{X: x, Y: y}}, image.Rectangle{}, 0
			seen[image.Pt(x, y)] = true
			for len(todo) > 0 {
				p := todo[len(todo)-1]
				todo = todo[:len(todo)-1]
				box, n = box.Union(image.Rect(p.X, p.Y, p.X+1, p.Y+1)), n+1
				for _, q := range []image.Point{{X: p.X + 1, Y: p.Y}, {X: p.X - 1, Y: p.Y}, {X: p.X, Y: p.Y + 1}, {X: p.X, Y: p.Y - 1}} {
					if !seen[q] && is(img, q.X, q.Y, c) {
						seen[q] = true
						todo = append(todo, q)
					}
				}
			}
			if w, h := box.Dx(), box.Dy(); w-h >= -1 && w-h <= 1 && n >= 9 && float64(n) > 0.6*float64(w*h) {
				found = append(found, pt{float64(box.Min.X+box.Max.X-1) / 2, float64(box.Min.Y+box.Max.Y-1) / 2})
			}
		}
	}
	slices.SortFunc(found, func(a, b pt) int {
		if a.x != b.x {
			return int(math.Copysign(1, a.x-b.x))
		}
		return int(math.Copysign(1, a.y-b.y))
	})
	return found
}

// curve is dfx's cubic between an output and an input, computed here and not taken
// from the framework.
func curve(a, b pt) (points []pt) {
	for i := range 41 {
		t := float64(i) / 40
		u := 1 - t
		w := [4]float64{u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t}
		points = append(points, pt{w[0]*a.x + w[1]*(a.x+50) + w[2]*(b.x-50) + w[3]*b.x, (w[0]+w[1])*a.y + (w[2]+w[3])*b.y})
	}
	return points
}

// onLink is the share of a link's points, away from its pins and the hidden nodes
// and theirs, that have its color within a pixel, or -1 if none show.
func onLink(img *image.RGBA, a, b pt, c color.RGBA, hidden ...image.Rectangle) float64 {
	hits, total := 0, 0
	points := curve(a, b)
	for _, p := range points[3 : len(points)-3] {
		at := image.Pt(int(p.x), int(p.y))
		if slices.ContainsFunc(hidden, func(r image.Rectangle) bool { return at.In(r.Inset(-7)) }) || !at.In(img.Rect.Inset(17)) {
			continue
		}
		total++
		hit := false
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				q := img.RGBAAt(at.X+dx, at.Y+dy)
				hit = hit || max(abs(int(q.R)-int(c.R)), abs(int(q.G)-int(c.G)), abs(int(q.B)-int(c.B))) <= 12
			}
		}
		if hit {
			hits++
		}
	}
	if total == 0 {
		return -1
	}
	return float64(hits) / float64(total)
}

func abs(v int) int { return max(v, -v) }

// travel moves the pointer from a to b in steps.
func (r *run) travel(a, b image.Point, steps int) {
	for i := 1; i <= steps; i++ {
		r.at(a.X+(b.X-a.X)*i/steps, a.Y+(b.Y-a.Y)*i/steps)
	}
}

func (r *run) click(p image.Point) {
	r.at(p.X, p.Y)
	r.button(mouseLeftDown)
	r.button(mouseLeftUp)
}

// notch sends one wheel notch, with Control held if zoom is set.
func (r *run) notch(up, zoom bool) *image.RGBA {
	if zoom {
		return r.turn(up, vkControl)
	}
	return r.turn(up)
}

// turn sends one wheel notch with modifiers held.
func (r *run) turn(up bool, mods ...uint16) *image.RGBA {
	delta := int32(wheelDelta)
	if !up {
		delta = -delta
	}
	for _, m := range mods {
		fail(key(m, false))
		time.Sleep(20 * time.Millisecond)
	}
	fail(wheel(delta))
	time.Sleep(20 * time.Millisecond)
	for _, m := range mods {
		fail(key(m, true))
	}
	return r.shot("")
}

// says checks that the example has printed exactly these lines.
func (r *run) says(name string, ok bool, want ...string) {
	out := r.drain()
	r.check(name, ok && slices.Equal(out, want), "stdout: "+joined(out))
}

// idle judges a settled window by the example's processor time. That counter has
// stood still on a Windows host while windows were drawing, so a low reading counts
// only once a pan that visibly draws has moved it well past the idle limit.
func (r *run) idle() {
	const name = "a settled window is idle"
	const limit = 16.0 // milliseconds, about one tick of the counter
	settled := r.shot("")
	from, to := image.Pt(700, 600), image.Pt(600, 500)
	r.at(from.X, from.Y)
	r.button(mouseMiddleDown)
	r.travel(from, to, 4)
	drew := !same(r.shot(""), settled)
	active, activeErr := r.cpuDuring(func() {
		for range 5 {
			r.travel(to, from, 8)
			r.travel(from, to, 8)
		}
	})
	r.travel(to, from, 4)
	r.button(mouseMiddleUp)
	drew = drew && same(r.shot(""), settled)
	r.check("a pan before the idle reading draws, and returns to the settled picture", drew, "")
	time.Sleep(time.Second)
	used, err := r.cpuDuring(func() { time.Sleep(3 * time.Second) })
	switch detail := fmt.Sprintf("%.1f ms of CPU over 3 s at rest, %.1f ms over 80 panning moves", used, active); {
	case activeErr != nil || err != nil:
		r.check(name, false, fmt.Sprintf("no CPU reading: panning %v, at rest %v", activeErr, err))
	case used > limit:
		r.check(name, false, detail)
	case !drew || active <= 4*limit:
		r.unverify(name, "the counter did not show the panning: "+detail)
	default:
		r.check(name, true, detail)
	}
}

func (r *run) caseMain() {
	var ctrl = []uint16{vkControl}
	start := r.shot("start")
	gray, blue := pins(start, pinColor), pins(start, filterBlue)
	if len(gray) != 5 || len(blue) != 1 { // Filter's input runs into its link, which is the same blue
		fail(fmt.Errorf("found pins %v and %v", gray, blue))
	}
	sourceOut, gainIn, gainSide, gainOut, meterIn, filterOut := gray[0], gray[1], gray[2], gray[3], gray[4], blue[0]
	// The canvas's origin, from Filter's corner at (320, 80) inside its border.
	top := band(start)
	node := func(x, y int) image.Point { return top.Min.Sub(image.Pt(321, 81)).Add(image.Pt(x, y)) }
	row := gainSide.y - gainIn.y // between one pin row and the next
	slider := sliderRow(top, row)
	box := func(corner image.Point, out pt) image.Rectangle {
		return image.Rectangle{Min: corner, Max: image.Pt(int(out.x), int(out.y+row*0.7))}
	}
	source, filter := box(node(60, 120), sourceOut), box(node(320, 80), filterOut)
	filterIn := pt{float64(top.Min.X) - 1, filterOut.y - row}
	grip := image.Pt(20, 12) // into a node's title or first row, away from its pins
	r.logf("origin %v, pins %v, Filter %v", node(0, 0), gray, filter)
	shares := []float64{onLink(start, sourceOut, filterIn, filterBlue), onLink(start, filterOut, gainIn, linkColor),
		onLink(start, sourceOut, gainSide, linkColor, filter), onLink(start, gainOut, meterIn, linkColor)}
	// The gray link from the same pin lies over the first of the blue one.
	r.check("four links start where the pins are", shares[0] >= 0.8 && slices.Min(shares[1:]) >= 0.9, fmt.Sprint(shares))
	r.drain()

	// Selection.
	points := curve(sourceOut, gainSide)
	p := points[slices.IndexFunc(points, func(p pt) bool { return p.x > float64(filter.Max.X+20) })] // it comes out from behind Filter
	r.click(image.Pt(int(p.x), int(p.y)+3))
	img := r.shot("link")
	r.says("a press 3 from the sidechain link selects it alone", onLink(img, sourceOut, gainSide, accent, filter) >= 0.9,
		"selected: nodes=[] links=[source-side]")
	notes := node(320, 340).Add(grip)
	r.click(notes)
	img = r.shot("node")
	r.says("a click on Notes selects it alone", onLink(img, sourceOut, gainSide, linkColor, filter) >= 0.9, "selected: nodes=[notes] links=[]")
	r.at(900, 600)
	r.button(mouseLeftDown)
	held := r.drain()
	r.button(mouseLeftUp)
	r.says("a click on empty space clears on release", len(held) == 0, "selected: nodes=[] links=[]")
	r.click(image.Pt(int(gainIn.x), int(gainIn.y)))
	r.says("a click on a pin selects nothing", true)
	r.check("and the picture is the opening one", same(r.shot(""), start), "")

	// Gain, which starts behind Source, dragged across Filter and over Source.
	grab, by := node(620, 140).Add(grip), image.Pt(-520, 20)
	r.at(grab.X, grab.Y)
	r.button(mouseLeftDown)
	r.says("a press on Gain selects it", true, "selected: nodes=[gain] links=[]")
	r.at(grab.X-4, grab.Y+3)
	r.check("travel within six leaves Gain in place", slices.Contains(pins(r.shot(""), pinColor), gainIn), "")
	over := image.Pt(-290, -30)
	shifted := func(p pt, d image.Point) pt { return pt{p.x + float64(d.X), p.y + float64(d.Y)} }
	r.travel(grab, grab.Add(over), 8)
	got := pins(r.shot("held-over-filter"), pinColor)
	r.check("held over Filter, Gain is in front and keeps the grab",
		slices.Contains(got, shifted(gainIn, over)) && slices.Contains(got, shifted(gainSide, over)), fmt.Sprint(got))
	r.travel(grab.Add(over), grab.Add(by), 8)
	drag := r.shot("held-over-source")
	got = pins(drag, pinColor)
	in, side, away := shifted(gainIn, by), shifted(gainSide, by), shifted(gainOut, by)
	r.check("held over Source, Gain covers its pin", slices.Equal(got, []pt{in, side, away, meterIn}), fmt.Sprint(got))
	face := box(node(100, 160), away)
	shares = []float64{onLink(drag, filterOut, in, linkColor, face, source, filter), onLink(drag, sourceOut, side, linkColor, face, source, filter),
		onLink(drag, away, meterIn, linkColor, face, source, filter)}
	follow := shares[2] >= 0.9
	for _, s := range shares[:2] {
		follow = follow && (s < 0 || s >= 0.9) // a loop at a pin may be hidden entirely
	}
	r.check("all three of Gain's links follow the held node", follow, fmt.Sprint(shares))
	r.says("the held drag reports no move", true)
	r.button(mouseLeftUp)
	r.says("the release reports one move", true, "moved: gain from (620, 140) to (100, 160)")
	r.check("and the picture stays as it was held", same(r.shot("placed"), drag), "")

	// A small excursion and back is not a move; Escape cancels one.
	grab = node(880, 180).Add(grip)
	r.at(grab.X, grab.Y)
	r.button(mouseLeftDown)
	r.travel(grab, grab.Add(image.Pt(40, 40)), 8)
	r.travel(grab.Add(image.Pt(40, 40)), grab, 8)
	r.button(mouseLeftUp)
	r.says("a drag back to its start reports no move", true, "selected: nodes=[meter] links=[]")
	before := r.shot("")
	r.button(mouseLeftDown)
	r.travel(grab, grab.Add(image.Pt(-200, 200)), 8)
	preview := r.shot("before-escape")
	r.chord(nil, vkEscape)
	after := r.shot("after-escape")
	r.at(grab.X-300, grab.Y+100)
	r.button(mouseLeftUp)
	r.check("Escape puts the dragged node back", !same(preview, before) && same(after, before), "")
	r.says("and its later motion and release do nothing", same(r.shot(""), before))

	// Released outside the window: past its left edge.
	r.at(notes.X, notes.Y)
	r.button(mouseLeftDown)
	r.travel(notes, image.Pt(-25, notes.Y+120), 12)
	r.button(mouseLeftUp)
	outside := r.shot("released-outside")
	r.says("a node released outside the window reports one move there", true, "selected: nodes=[notes] links=[]",
		fmt.Sprintf("moved: notes from (320, 340) to (%d, 460)", 320-25-notes.X))
	r.at(300, 560)
	r.at(500, 460)
	r.says("the unpressed pointer coming back moves nothing", same(r.shot(""), outside))

	// The other button during a drag. Its release must not give up the capture.
	r.at(grab.X, grab.Y)
	r.button(mouseLeftDown)
	r.travel(grab, grab.Add(image.Pt(50, 0)), 8)
	r.button(mouseMiddleDown)
	r.at(grab.X+60, grab.Y+10)
	r.button(mouseMiddleUp)
	r.travel(grab.Add(image.Pt(60, 10)), image.Pt(grab.X, -60), 12)
	r.travel(image.Pt(grab.X, -60), grab.Add(image.Pt(80, 60)), 8)
	r.button(mouseLeftUp)
	r.says("a middle click during a node drag neither ends nor changes it", true, "selected: nodes=[meter] links=[]",
		"moved: meter from (880, 180) to (960, 240)")
	meterIn = shifted(meterIn, image.Pt(80, 60))
	home := r.shot("rearranged")

	// Pan with the middle button, from over Filter's Cutoff slider. Meter's pin is the
	// rightmost.
	shift := func(img *image.RGBA) image.Point {
		all := pins(img, pinColor)
		if len(all) == 0 {
			return image.Point{}
		}
		last := all[len(all)-1]
		return image.Pt(int(last.x-meterIn.x), int(last.y-meterIn.y))
	}
	grab = node(320, 80).Add(image.Pt(40, slider))
	r.at(grab.X, grab.Y)
	r.button(mouseMiddleDown)
	r.travel(grab, grab.Add(image.Pt(90, 70)), 8)
	img = r.shot("panned")
	r.says(fmt.Sprintf("a middle drag from a slider pans and edits nothing (%v)", shift(img)), shift(img) == image.Pt(90, 70))
	r.button(mouseLeftDown)
	r.button(mouseLeftUp)
	r.travel(grab.Add(image.Pt(90, 70)), image.Pt(-25, grab.Y+100), 8)
	img = r.shot("pan-outside")
	want := image.Pt(-25-grab.X, 100)
	r.says("the pan goes on outside the window, past a left click", shift(img) == want)
	r.button(mouseMiddleUp)
	r.travel(image.Pt(-25, grab.Y+100), image.Pt(600, 460), 8)
	r.says("released outside, it stays where it was", same(r.shot(""), img))
	r.button(mouseMiddleDown)
	r.travel(image.Pt(600, 460), image.Pt(700, 360), 8)
	r.chord(nil, vkEscape)
	kept := r.shot("")
	r.at(300, 300)
	r.button(mouseMiddleUp)
	r.check("Escape ends a pan and keeps what it showed", shift(kept) == want.Add(image.Pt(100, -100)) && same(r.shot(""), kept), fmt.Sprint(shift(kept)))
	// A quick second press is a double-click message, which pans as well.
	was := shift(kept)
	r.at(600, 460)
	fail(button(mouseMiddleDown))
	fail(button(mouseMiddleUp))
	r.button(mouseMiddleDown)
	r.travel(image.Pt(600, 460), image.Pt(560, 430), 4)
	r.button(mouseMiddleUp)
	r.check("the second press of a middle double-click pans", shift(r.shot("")) == was.Add(image.Pt(-40, -30)), "")
	r.chord(ctrl, vk0)
	r.says("Ctrl+0 restores the view and keeps the moved nodes", same(r.shot("reset"), home), "view: reset")

	// Zoom around Filter's top left, which is not at the canvas's center.
	corner, wide, labels := top.Min, float64(top.Dx()), 0.0 // Filter is narrower below 100%, where it shows labels
	r.at(corner.X, corner.Y)
	each, fixed, detail := true, true, ""
	last := home
	zoom := func(up bool, levels ...float64) {
		for _, z := range levels {
			last = r.notch(up, true)
			b := band(last)
			full := wide
			if z < 1 {
				if labels == 0 {
					labels = float64(b.Dx()) / z
				}
				full = labels
			}
			each = each && math.Abs(float64(b.Dx())/full-z) <= 0.05
			fixed = fixed && abs(b.Min.X-corner.X) <= 1 && abs(b.Min.Y-corner.Y) <= 1
			detail += fmt.Sprintf("%g:%v ", z, b)
		}
	}
	zoom(true, 1.1, 1.2, 1.3, 1.4, 1.5)
	r.shot("zoom-150")
	r.check("up at 150% does nothing more", same(r.notch(true, true), last), "")
	zoom(false, 1.4, 1.3, 1.2, 1.1, 1, 0.9, 0.8, 0.7, 0.6, 0.5, 0.4, 0.25)
	r.shot("zoom-25")
	r.check("down at 25% does nothing more", same(r.notch(false, true), last), "")
	zoom(true, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1)
	r.check("each notch is one level", each, detail)
	r.check("Filter's corner stays under the pointer at every level", fixed, "")
	r.says("zooming in and out returns to the same picture, and the wheel reports nothing", same(last, home))
	r.check("the plain wheel does nothing", same(r.notch(true, false), home), "")

	// A node dragged while zoomed moves by the travel over the zoom.
	zoom(false, 0.9, 0.8, 0.7, 0.6, 0.5)
	r.shot("zoom-50")
	grab = image.Pt(corner.X+(960-320)/2+15, corner.Y+(240-80)/2+8)
	r.at(grab.X, grab.Y)
	r.button(mouseLeftDown)
	r.travel(grab, grab.Add(image.Pt(60, -40)), 8)
	r.button(mouseLeftUp)
	r.says("at 50% Meter moves twice the pointer's travel", true, "moved: meter from (960, 240) to (1080, 160)")
	r.chord(ctrl, vk0)
	r.drain()

	// The reset ends a drag that is still held.
	settled := r.shot("")
	grab = node(1080, 160).Add(grip)
	r.at(grab.X, grab.Y)
	r.button(mouseLeftDown)
	r.travel(grab, grab.Add(image.Pt(-300, 200)), 8)
	r.chord(ctrl, vk0)
	r.button(mouseLeftUp)
	r.says("Ctrl+0 during a drag cancels it", same(r.shot(""), settled), "view: reset")

	r.idle()
	r.chord(ctrl, vkQ)
	r.says("Ctrl+Q quits", true, "window: quit")
	r.finish("Ctrl+Q")
}

// sliderRow is how far below a node's corner the middle of its first slider lies, at
// 100%, from Filter's title band and the height of a pin's row with its gap. The field is
// a line of text with six above and below it, and starts eight below the band.
func sliderRow(band image.Rectangle, row float64) int {
	return band.Dy() + 1 + 8 + int(row+8)/2
}

var (
	fieldColor = color.RGBA{62, 63, 67, 255} // a slider's field
	foreground = color.RGBA{232, 230, 227, 255}
	thumbs     = []color.RGBA{{71, 118, 166, 255}, {76, 148, 220, 255}} // at rest and held
)

func closeTo(a, b color.RGBA, by int) bool {
	return max(abs(int(a.R)-int(b.R)), abs(int(a.G)-int(b.G)), abs(int(a.B)-int(b.B))) <= by
}

// setting is the value, as a share of its range, of the slider in a node whose corner is
// given, down pixels below it: from where its thumb shows. The example's fields are 140
// wide, eight in from the corner.
func setting(img *image.RGBA, corner pt, down, zoom float64) float64 {
	left, thumb := corner.x+8*zoom, image.Rectangle{}
	for y := int(corner.y + down - 14*zoom); y < int(corner.y+down+14*zoom); y++ {
		for x := int(left); x < int(left+140*zoom); x++ {
			if at := img.RGBAAt(x, y); closeTo(at, thumbs[0], 2) || closeTo(at, thumbs[1], 2) {
				thumb = thumb.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if thumb.Empty() {
		fail(fmt.Errorf("no slider thumb below %v", corner))
	}
	return (float64(thumb.Min.X+thumb.Max.X)/2 - left - 9*zoom) / (122 * zoom)
}

// halo reports the ring around a pin that a connection has snapped to.
func halo(img *image.RGBA, p pt) bool {
	x, y := int(p.x), int(p.y)
	return is(img, x+7, y, accent) && is(img, x-7, y, accent) && is(img, x, y+7, accent) && is(img, x, y-7, accent)
}

func (r *run) caseControls() {
	ctrl := []uint16{vkControl}
	start := r.shot("start")
	gray, blue := pins(start, pinColor), pins(start, filterBlue)
	if len(gray) != 5 || len(blue) != 1 {
		fail(fmt.Errorf("found pins %v and %v", gray, blue))
	}
	gainIn, gainSide, gainOut, filterOut := gray[1], gray[2], gray[3], blue[0]
	top := band(start)
	node := func(x, y int) image.Point { return top.Min.Sub(image.Pt(321, 81)).Add(image.Pt(x, y)) }
	down := sliderRow(top, gainSide.y-gainIn.y)
	corner, filter := node(620, 140), node(320, 80)
	f := func(p image.Point) pt { return pt{float64(p.X), float64(p.Y)} }
	at := func(value float64) image.Point { return corner.Add(image.Pt(17+int(122*value), down)) }
	level := func(img *image.RGBA) float64 { return setting(img, f(corner), float64(down), 1) }
	within := func(got, want float64) bool { return math.Abs(got-want) <= 0.015 }
	r.check("Level starts at 0.8", within(level(start), 0.8), fmt.Sprint(level(start)))
	r.drain()

	// Notes over the right of Level's field, thumb and all.
	grab, to := node(320, 340).Add(image.Pt(60, 30)), corner.Add(image.Pt(130, down))
	r.at(grab.X, grab.Y)
	r.button(mouseLeftDown)
	r.travel(grab, to, 8)
	r.button(mouseLeftUp)
	out := r.drain()
	covered := r.shot("covered")
	r.check("Notes lies over Level", len(out) == 2 && out[0] == "selected: nodes=[notes] links=[]", joined(out))
	r.at(at(0.8).X, at(0.8).Y)
	r.button(mouseLeftDown)
	r.at(at(0.8).X+5, at(0.8).Y)
	r.button(mouseLeftUp)
	r.says("a press on the covered part changes nothing", same(r.shot(""), covered))
	r.at(at(0.2).X, at(0.2).Y)
	r.button(mouseLeftDown)
	img := r.shot("raised")
	r.check("a press on the exposed track sets Level and raises Gain", within(level(img), 0.2), fmt.Sprint(level(img)))
	got := pins(img, pinColor)
	r.check("without moving Gain", slices.Contains(got, gainIn) && slices.Contains(got, gainSide) && slices.Contains(got, gainOut), fmt.Sprint(got))
	r.travel(at(0.2), at(0.5).Add(image.Pt(0, 250)), 8)
	img = r.shot("dragged-below")
	r.check("the drag goes on outside the node", within(level(img), 0.5), fmt.Sprint(level(img)))
	r.button(mouseLeftUp)
	r.says("and selects and moves nothing", true)

	// The keyboard, then the wheel.
	r.chord(nil, vkRight)
	a := level(r.shot(""))
	r.chord(nil, vkNext)
	b := level(r.shot(""))
	r.check("an arrow and Page Down step Level", within(a, 0.51) && within(b, 0.41), fmt.Sprint(a, b))
	r.chord(nil, vkTab)
	r.chord(nil, vkEnd)
	img = r.shot("cutoff")
	cutoff := setting(img, f(filter), float64(down), 1)
	r.check("Tab and End take Cutoff to its end", within(cutoff, 1) && level(img) == b, fmt.Sprint(cutoff))
	r.at(at(0.6).X, at(0.6).Y)
	a = level(r.turn(true))
	b = level(r.turn(true, vkControl))
	img = r.turn(false, vkControl, vkAlt)
	c := level(img)
	r.check("the wheel steps Level finely and Ctrl coarsely", within(a, 0.42) && within(b, 0.52) && within(c, 0.51), fmt.Sprint(a, b, c))
	r.check("and zooms nothing", band(img) == top, "")
	r.says("none of it reports an edit of the graph", true)

	// Zooming in over the value's label brings the slider up under the pointer. Gain's
	// Input is the first pin past Filter's corner, and on Gain's own left edge.
	input := func(img *image.RGBA) pt {
		all := pins(img, pinColor)
		at := slices.IndexFunc(all, func(p pt) bool { return p.x > float64(filter.X+100) })
		if at < 0 {
			fail(fmt.Errorf("no Gain in %v", all))
		}
		return all[at]
	}
	row := gainSide.y - gainIn.y
	rise := gainIn.y - float64(corner.Y)
	r.at(corner.X+30, corner.Y+340)
	r.notch(false, true)
	in := input(r.notch(false, true))
	spot := image.Pt(int(in.x)+40, int(in.y-row*0.8))
	r.shot("label-80")
	r.at(spot.X, spot.Y)
	r.notch(true, true)
	img = r.notch(true, true)
	r.shot("slider-100")
	in = input(img)
	field := image.Rect(int(in.x)+8, int(in.y-rise)+down-14, int(in.x)+148, int(in.y-rise)+down+14)
	under := 0
	for x := spot.X - 15; x <= spot.X+15; x++ {
		if is(img, x, spot.Y, fieldColor) {
			under++
		}
	}
	r.check("at 100% the pointer is inside Level's field", spot.In(field) && under > 10, fmt.Sprintf("pointer %v field %v, %d pixels of its face", spot, field, under))
	value := setting(img, pt{in.x, in.y - rise}, float64(down), 1)
	img = r.notch(true, true)
	r.shot("held-110")
	in = input(img)
	zoomed := func(img *image.RGBA) float64 { return setting(img, pt{in.x, in.y - 1.1*rise}, 1.1*float64(down), 1.1) }
	kept, wide := zoomed(img), band(img)
	r.check("the next notch goes on to 110% and leaves Level alone", math.Abs(float64(wide.Dx())/float64(top.Dx())-1.1) < 0.02 && within(kept, value),
		fmt.Sprintf("band %v level %v then %v", wide, value, kept))
	r.at(spot.X+8, spot.Y)
	img = r.notch(true, true)
	after := zoomed(img)
	r.check("eight along the field, a notch is a coarse edit and no zoom", within(after, kept+0.1) && band(img) == wide, fmt.Sprint(after))
	r.chord(ctrl, vk0)
	r.drain()
	home := r.shot("reset")
	r.check("Level keeps its value through the reset", within(level(home), after), fmt.Sprint(level(home)))

	// Connections, from either side.
	pixel := func(p pt) image.Point { return image.Pt(int(p.x), int(p.y)) }
	side, output := pixel(gainSide), pixel(filterOut)
	loose := output.Add(image.Pt(14, 9))
	r.at(side.X-8, side.Y) // off the pin and outside its node
	r.button(mouseLeftDown)
	r.travel(side, loose, 8)
	img = r.shot("snapped")
	share := onLink(img, filterOut, gainSide, foreground)
	r.check("a drag from Sidechain snaps to Filter's output", halo(img, filterOut) && share >= 0.9, fmt.Sprint(share))
	r.chord(nil, vkEscape)
	r.check("Escape takes the preview away", same(r.shot(""), home), "")
	r.button(mouseLeftUp)
	r.says("and the release asks for nothing", same(r.shot(""), home))
	r.at(output.X, output.Y)
	r.button(mouseLeftDown)
	away := loose.Add(image.Pt(20, 90))
	r.travel(output, away, 8)
	img = r.shot("loose")
	r.check("away from any input the preview follows the pointer", !halo(img, gainSide) && onLink(img, filterOut, f(away), foreground) >= 0.9, "")
	r.button(mouseLeftUp)
	r.says("released there it asks for nothing", true)
	r.at(side.X, side.Y)
	r.button(mouseLeftDown)
	r.travel(side, loose, 8)
	r.button(mouseLeftUp)
	joinedUp := r.shot("connected")
	r.says("released on the output, one link appears", onLink(joinedUp, filterOut, gainSide, linkColor) >= 0.9, "connected: filter.out to gain.side as link-1")
	r.at(output.X, output.Y)
	r.button(mouseLeftDown)
	r.travel(output, side.Add(image.Pt(-10, 8)), 8)
	img = r.shot("snapped-reverse")
	r.button(mouseLeftUp)
	r.says("the same pair from the other side snaps and is rejected", halo(img, gainSide) && same(r.shot(""), joinedUp),
		"rejected: filter.out to gain.side is already connected")

	r.click(pixel(curve(filterOut, gainSide)[20]))
	r.says("the new link selects like the others", true, "selected: nodes=[] links=[link-1]")
	grab, by := corner.Add(image.Pt(60, 14)), image.Pt(60, 170)
	r.at(grab.X, grab.Y)
	r.button(mouseLeftDown)
	r.travel(grab, grab.Add(by), 8)
	r.button(mouseLeftUp)
	img = r.shot("followed")
	r.says("and follows Gain at one end and Filter at the other", onLink(img, filterOut, pt{gainSide.x + 60, gainSide.y + 170}, linkColor) >= 0.9,
		"selected: nodes=[gain] links=[]", "moved: gain from (620, 140) to (680, 310)")
	r.chord(ctrl, vkQ)
	r.says("Ctrl+Q quits", true, "window: quit")
	r.finish("Ctrl+Q")
}
