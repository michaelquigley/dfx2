//go:build windows && amd64

package main

import (
	"fmt"
	"time"
)

// Stage 7.4's canvas case follows the canvas run of
// evidence/example-ports/linux/workspace_drive.py with the same check names:
// Viewer's squares are one canvas in a scroll area under Preset and Zoom. The
// squares are read from their exact fill colors.

func (r *run) caseCanvas() {
	switched := func(from, to string) string { return fmt.Sprintf("switched from '%s' to '%s'", from, to) }
	// preset chooses a row of Preset's list, or its last row with End and Enter.
	preset := func(i int) {
		r.field(1)
		if i < 0 {
			r.burst(k(vkEnd))
			r.burst(k(vkReturn))
			time.Sleep(200 * time.Millisecond)
		} else {
			r.row(i)
		}
	}
	type drawing struct{ left, width, side int }
	drawn := func(l *look) drawing {
		d := drawing{left: -1, width: -1, side: l.side}
		if l.squares[0] != nil {
			d.left = l.squares[0].x0
			if l.squares[3] != nil {
				d.width = l.squares[3].x1 - l.squares[0].x0
			}
		}
		return d
	}

	r.step("Viewer's squares at decision 8's zooms")
	r.chord(ctrl, vk2)
	r.drain(500 * time.Millisecond)
	for _, c := range []struct{ row, zoom, side, width int }{{0, 50, 25, 130}, {2, 100, 50, 230}, {4, 150, 75, 330}, {-1, 300, 150, 630}} {
		preset(c.row)
		l := r.look(fmt.Sprintf("canvas-%d", c.zoom))
		r.check(fmt.Sprintf("%d%% draws %d-unit squares", c.zoom, c.side), l.drawn(c.side) && l.list == nil, l.String())
		got, want := drawn(l), drawing{left, c.width, c.side}
		r.check(fmt.Sprintf("at %d%% the drawing is %d wide from the left edge", c.zoom, c.width), got == want,
			fmt.Sprintf("saw %+v, want %+v", got, want))
	}

	r.step("a narrow window: the drawing overflows at 300% and would fit at 100%")
	r.resizeClient(480, 560)
	before := r.look("canvas-narrow")
	r.check("the narrow window cuts the 300% drawing", 2*left+230 < before.cw && before.cw < 2*left+630, before.String())
	r.check("narrowing leaves the drawing at the left edge", drawn(before).left == left, before.String())
	controls := fmt.Sprint(before.fields, before.thumbs)
	if before.squares[0] == nil {
		fail(fmt.Errorf("no red square: %s", before))
	}
	// Shift turns the wheel sideways, down meaning right: two notches of 70.
	r.at(left+100, before.squares[0].y0+20)
	r.notchWith(false, vkShift)
	r.notchWith(false, vkShift)
	scrolled := r.look("canvas-scrolled")
	offset := -1
	green := scrolled.squares[1]
	if green != nil {
		offset = left + 160 - green.x0
	}
	r.check("two sideways notches scroll the drawing 140 toward yellow", offset == 140, fmt.Sprintf("offset %d; %s", offset, scrolled))
	r.check("the controls stay put", fmt.Sprint(scrolled.fields, scrolled.thumbs) == controls,
		fmt.Sprintf("saw %v %v, want %s", scrolled.fields, scrolled.thumbs, controls))
	r.check("the side is unchanged", scrolled.side == 150, scrolled.String())
	r.chord(ctrl, vk1)
	r.chord(ctrl, vk2)
	back := r.look("canvas-returned")
	r.check("switching away and back keeps the place", green != nil && back.squares[1] != nil && *back.squares[1] == *green, back.String())
	r.chord(ctrl, vkR)
	l := r.look("")
	r.check("Ctrl+R restores 100% at the scroll origin", drawn(l) == drawing{left, 230, 50} && l.drawing() == "", l.String())
	preset(-1)
	l = r.look("canvas-reset-300")
	r.check("back at 300% in the narrow window, the red square starts at the left edge again",
		drawn(l).left == left && l.side == 150 && l.squares[1] != nil && l.squares[1].x0 == left+160, l.String())
	r.said("each shortcut is one switch", switched("viewer", "editor"), switched("editor", "viewer"))
	r.resizeClient(800, 600)
	r.idle("a settled window is idle")
	r.drain(300 * time.Millisecond)
	r.chord(ctrl, vkQ)
	r.finish("Ctrl+Q", false)
}
