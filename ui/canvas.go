package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/michaelquigley/dfx2/internal/render"
)

// Color is a straight-alpha color: 0 alpha is transparent and 255 opaque, and
// the red, green and blue channels are the same at any opacity.
type Color = color.NRGBA

// RGB is an opaque color.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b, A: 255} }

// RGBA is a color with straight alpha a.
func RGBA(r, g, b, a uint8) Color { return Color{R: r, G: g, B: b, A: a} }

// Canvas draws one canvas's contents in local logical units, with the origin at
// the top left of its drawing area. Commands composite over what is already
// there in the order they are issued, clipped to the drawing area and the
// layout around it. A Canvas is valid only during the callback that received it.
type Canvas struct {
	sv     *solver
	s      *scene
	origin image.Point // the drawing area's top left, in physical pixels
	size   [2]int      // the drawing area, in physical pixels
	done   bool
}

// Canvas records a passive drawing surface that occupies one layout item. It is
// keyless and non-interactive: it takes no input or focus and keeps no state.
//
// An empty layout fills the room left along the container's main axis, as if
// Flex were 1, and the room offered across it. Width, Height, Flex and the
// minimum and maximum sizes apply as for a container. Where an axis has no
// bound, the drawing area is 120 wide or 80 high. Padding insets the drawing
// area; Gap is unused.
//
// After layout the framework calls draw once, on the UI thread, if any of the
// drawing area shows; a canvas entirely clipped away is not called. By then
// this Frame has expired. Measuring the canvas never calls draw, and the shapes
// do not affect its size.
func (f *Frame) Canvas(layout Layout, draw func(*Canvas)) {
	f.check("Canvas")
	if draw == nil {
		panic("dfx2 ui: Canvas requires a draw function")
	}
	layout.validate("Canvas")
	n := f.leaf(item{role: roleCanvas})
	n.layout, n.draw = fillMain(layout, f.current.main), draw
}

// Intrinsic canvas metrics, logical units: the drawing area on an axis with no
// bound.
const (
	canvasWidth  = debuggerWidth
	canvasHeight = debuggerHeight
)

// solveCanvas sizes a canvas as a leaf with its own layout: a definite length
// holds, offered room is filled, and an unbounded axis takes the fallback
// drawing area plus padding.
func (s *solver) solveCanvas(n *node, o offer) {
	outer, low, high, definite := s.bounds(n.layout, o)
	padding := s.px(n.layout.Padding)
	for a, wanted := range [2]float64{canvasWidth, canvasHeight} {
		switch {
		case definite[a]:
			n.size[a] = outer[a]
		case outer[a] < unbounded:
			n.size[a] = min(max(outer[a], low[a]), high[a])
		default:
			n.size[a] = min(max(s.px(wanted)+2*padding, low[a]), high[a])
		}
	}
}

// canvasArea is the drawing area of a canvas placed in r.
func (s *solver) canvasArea(n *node, r image.Rectangle) image.Rectangle {
	pad := s.px(n.layout.Padding)
	inner := image.Rectangle{Min: r.Min.Add(image.Pt(pad, pad))}
	inner.Max = image.Pt(max(r.Max.X-pad, inner.Min.X), max(r.Max.Y-pad, inner.Min.Y))
	return inner
}

// emitCanvas runs a canvas's draw function, if its drawing area shows, with
// its commands clipped to that area. visible is the part of r the enclosing
// clips show.
func (c *content) emitCanvas(s *scene, sv *solver, n *node, r, visible image.Rectangle) {
	inner := sv.canvasArea(n, r)
	if inner.Intersect(visible).Empty() {
		return
	}
	cv := &Canvas{sv: sv, s: s, origin: inner.Min, size: [2]int{inner.Dx(), inner.Dy()}}
	s.commands = append(s.commands, command{op: opClip, rect: inner})
	func() {
		defer func() { cv.done = true }()
		n.draw(cv)
	}()
	s.commands = append(s.commands, command{op: opUnclip})
}

func (c *Canvas) check(what string) {
	if c.done {
		panic(fmt.Sprintf("dfx2 ui: Canvas.%s after the draw function returned", what))
	}
}

// finite panics unless every value is a number and finite.
func (c *Canvas) finite(what string, values ...float64) {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			panic(fmt.Sprintf("dfx2 ui: Canvas.%s argument %v is not finite", what, v))
		}
	}
}

// nonnegative panics if a dimension is negative.
func (c *Canvas) nonnegative(what string, values ...float64) {
	for _, v := range values {
		if v < 0 {
			panic(fmt.Sprintf("dfx2 ui: Canvas.%s dimension %v is negative", what, v))
		}
	}
}

// Size is the drawing area allocated in this frame, in logical units. Clipping
// does not change it.
func (c *Canvas) Size() (width, height float64) {
	c.check("Size")
	return float64(c.size[axisX]) / c.sv.scale, float64(c.size[axisY]) / c.sv.scale
}

// scaled converts a logical length to physical pixels, kept in range.
func (c *Canvas) scaled(v float64) float64 {
	return min(max(v*c.sv.scale, -maxLength), maxLength)
}

// rect converts a logical rectangle to whole physical pixels. Its edges round
// independently, so rectangles that share an edge in logical units share it on
// the surface too.
func (c *Canvas) rect(x, y, width, height float64) image.Rectangle {
	edge := func(v float64) int { return int(math.Round(c.scaled(v))) }
	return image.Rect(edge(x), edge(y), edge(x+width), edge(y+height)).Add(c.origin)
}

func (c *Canvas) add(cmd command) { c.s.commands = append(c.s.commands, cmd) }

// FillRect fills a rectangle whose top left is at (x, y).
func (c *Canvas) FillRect(x, y, width, height float64, color Color) {
	c.check("FillRect")
	c.finite("FillRect", x, y, width, height)
	c.nonnegative("FillRect", width, height)
	c.add(command{op: opFill, rect: c.rect(x, y, width, height), color: render.Color(color)})
}

// StrokeRect draws a border of the given thickness inside a rectangle whose top
// left is at (x, y). Each pixel of the border is drawn once, so a translucent
// border has even corners.
func (c *Canvas) StrokeRect(x, y, width, height, thickness float64, color Color) {
	c.check("StrokeRect")
	c.finite("StrokeRect", x, y, width, height, thickness)
	c.nonnegative("StrokeRect", width, height, thickness)
	if thickness == 0 {
		return
	}
	weight := max(int(math.Round(c.scaled(thickness))), 1)
	c.s.commands = append(c.s.commands, stroke(c.rect(x, y, width, height), weight, render.Color(color))...)
}

// FillRoundRect fills a rectangle whose top left is at (x, y), with antialiased
// corners of the given radius, which is limited to half the shorter side.
func (c *Canvas) FillRoundRect(x, y, width, height, radius float64, color Color) {
	c.check("FillRoundRect")
	c.finite("FillRoundRect", x, y, width, height, radius)
	c.nonnegative("FillRoundRect", width, height, radius)
	c.add(command{op: opRound, rect: c.rect(x, y, width, height), w: float32(c.scaled(radius)), color: render.Color(color)})
}

// Line strokes an antialiased segment of the given thickness from (x1, y1) to
// (x2, y2). Its ends are cut flat at the endpoints.
func (c *Canvas) Line(x1, y1, x2, y2, thickness float64, color Color) {
	c.check("Line")
	c.finite("Line", x1, y1, x2, y2, thickness)
	c.nonnegative("Line", thickness)
	ox, oy := float64(c.origin.X), float64(c.origin.Y)
	c.add(command{op: opLine, x0: float32(ox + c.scaled(x1)), y0: float32(oy + c.scaled(y1)),
		x1: float32(ox + c.scaled(x2)), y1: float32(oy + c.scaled(y2)), w: float32(c.scaled(thickness)), color: render.Color(color)})
}

// Text draws the first line of text, unwrapped, in the UI font, with the top
// left of its line box at (x, y).
func (c *Canvas) Text(x, y float64, text string, color Color) {
	c.check("Text")
	c.finite("Text", x, y)
	t := c.line(text)
	if len(t.lines) == 0 {
		return
	}
	at := c.rect(x, y, 0, 0).Min
	c.add(command{op: opText, rect: image.Rectangle{Min: at, Max: at.Add(image.Pt(t.width, t.height))},
		color: render.Color(color), lines: t.lines})
}

// TextSize is the line box Text draws for text: its first line, unwrapped, in
// the UI font, in logical units. Empty text measures nothing.
func (c *Canvas) TextSize(text string) (width, height float64) {
	c.check("TextSize")
	t := c.line(text)
	return float64(t.width) / c.sv.scale, float64(t.height) / c.sv.scale
}

// lineBreaks are UAX #14's mandatory breaks: LF, CR, NEL, VT, FF, LS and PS.
const lineBreaks = "\n\r\u0085\v\f\u2028\u2029"

// line measures text's first line through the window's text cache. The rest is
// cut off first, so text after the first break costs no shaping or cache. A
// text failure fails the frame once the canvas has been drawn.
func (c *Canvas) line(value string) textLine {
	if i := strings.IndexAny(value, lineBreaks); i >= 0 {
		value = value[:i]
	}
	t, err := c.sv.textLine(value)
	if err != nil {
		if c.sv.err == nil {
			c.sv.err = err
		}
		return textLine{}
	}
	return t
}
