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
	delta := int32(wheelDelta)
	if !up {
		delta = -delta
	}
	if zoom {
		fail(key(vkControl, false))
		time.Sleep(20 * time.Millisecond)
	}
	fail(wheel(delta))
	time.Sleep(20 * time.Millisecond)
	if zoom {
		fail(key(vkControl, true))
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
	box := func(corner image.Point, out pt) image.Rectangle {
		return image.Rectangle{Min: corner, Max: image.Pt(int(out.x), int(out.y+row*0.7))}
	}
	source, filter := box(node(60, 120), sourceOut), box(node(320, 80), filterOut)
	filterIn := pt{float64(top.Min.X) - 1, filterOut.y - row}
	grip := image.Pt(20, 12) // into a node's title or first row, away from its pins
	r.logf("origin %v, pins %v, Filter %v", node(0, 0), gray, filter)
	shares := []float64{onLink(start, sourceOut, filterIn, filterBlue), onLink(start, filterOut, gainIn, linkColor),
		onLink(start, sourceOut, gainSide, linkColor, filter), onLink(start, gainOut, meterIn, linkColor)}
	r.check("four links start where the pins are", slices.Min(shares) >= 0.9, fmt.Sprint(shares))
	r.drain()

	// Selection.
	p := curve(sourceOut, gainSide)[30]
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

	// Pan with the middle button, from over Filter. Meter's pin is the rightmost.
	shift := func(img *image.RGBA) image.Point {
		all := pins(img, pinColor)
		if len(all) == 0 {
			return image.Point{}
		}
		last := all[len(all)-1]
		return image.Pt(int(last.x-meterIn.x), int(last.y-meterIn.y))
	}
	grab = node(320, 80).Add(grip)
	r.at(grab.X, grab.Y)
	r.button(mouseMiddleDown)
	r.travel(grab, grab.Add(image.Pt(90, 70)), 8)
	img = r.shot("panned")
	r.says(fmt.Sprintf("a middle drag from a node pans and edits nothing (%v)", shift(img)), shift(img) == image.Pt(90, 70))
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
	corner, wide := top.Min, float64(top.Dx())
	r.at(corner.X, corner.Y)
	each, fixed, detail := true, true, ""
	last := home
	zoom := func(up bool, levels ...float64) {
		for _, z := range levels {
			last = r.notch(up, true)
			b := band(last)
			each = each && math.Abs(float64(b.Dx())/wide-z) <= 0.05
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
