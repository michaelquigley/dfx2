package ui

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/render"
	"github.com/michaelquigley/dfx2/internal/text"
)

// colorAt reads a pixel of a frame as a straight color.
func colorAt(img platform.Image, x, y int) render.Color {
	p := img.Pix[y*img.Stride+x*4:]
	return render.Color{R: p[2], G: p[1], B: p[0], A: p[3]}
}

// over composites src over an opaque dst as the renderer does.
func over(dst render.Color, src Color) render.Color {
	a := uint32(src.A)
	l := func(d, s uint8) uint8 { return uint8((uint32(d)*(255-a) + uint32(s)*a + 127) / 255) }
	return render.Color{R: l(dst.R, src.R), G: l(dst.G, src.G), B: l(dst.B, src.B), A: 255}
}

func opaque(c Color) render.Color { return render.Color(c) }

var (
	red    = RGB(204, 51, 51)
	green  = RGB(51, 204, 51)
	blue   = RGB(51, 51, 204)
	yellow = RGB(204, 204, 51)
)

// canvasProbe records what a canvas's draw function saw.
type canvasProbe struct {
	calls         int
	width, height float64
}

func (p *canvasProbe) draw(more func(*Canvas)) func(*Canvas) {
	return func(c *Canvas) {
		p.calls++
		p.width, p.height = c.Size()
		if more != nil {
			more(c)
		}
	}
}

func (p *canvasProbe) want(t *testing.T, what string, calls int, width, height float64) {
	t.Helper()
	if p.calls != calls || (calls > 0 && (p.width != width || p.height != height)) {
		t.Errorf("%s: %d calls at %vx%v, want %d at %vx%v", what, p.calls, p.width, p.height, calls, width, height)
	}
	*p = canvasProbe{}
}

func TestCanvasSizing(t *testing.T) {
	var fill, sized, padded, row, bounded, open canvasProbe
	var openBox image.Rectangle
	scroll := Scroll{}
	c := testContent(t, func(f *Frame) {
		f.Canvas(Layout{Width: 100, Height: 50}, sized.draw(nil))
		f.Canvas(Layout{Width: 100, Height: 50, Padding: 5}, padded.draw(nil))
		f.Canvas(Layout{Height: 20, MaxWidth: 200}, bounded.draw(nil))
		f.Row(Layout{}, func(f *Frame) { f.Canvas(Layout{}, row.draw(nil)) })
		f.ScrollXY("open", Layout{Height: 120}, &scroll, func(f *Frame) { f.Canvas(Layout{Padding: 4}, open.draw(nil)) })
		f.Canvas(Layout{}, fill.draw(nil))
	})
	frame(t, c, request(0, 400, 600, 1))
	sized.want(t, "explicit", 1, 100, 50)
	padded.want(t, "padded", 1, 90, 40)
	bounded.want(t, "maximum across", 1, 200, 20)
	// A row shares its width with a flex child, as for Scroll; nothing bounds its height.
	row.want(t, "row", 1, 368, 80)
	open.want(t, "unbounded", 1, 120, 80)
	openBox = c.last.rects[4]
	if openBox.Dx() != 128 || openBox.Dy() != 88 {
		t.Errorf("unbounded canvas with padding %v, want 128x88", openBox)
	}
	// The last fills what is left of the root column: 600 less 16 padding at each
	// end, the others' heights and five gaps of 10.
	fill.want(t, "fill", 1, 368, 600-32-50-50-20-80-120-50)
}

func TestCanvasPaddingInsetsTheOriginAndClip(t *testing.T) {
	c := testContent(t, func(f *Frame) {
		f.Canvas(Layout{Width: 100, Height: 50, Padding: 5}, func(c *Canvas) {
			c.FillRect(-10, -10, 200, 200, red) // clipped to the drawing area
			c.FillRect(0, 0, 1, 1, blue)
		})
	})
	img := frame(t, c, request(0, 200, 100, 1)).Image
	for _, check := range []struct {
		x, y int
		want render.Color
	}{{21, 21, opaque(blue)}, {22, 21, opaque(red)}, {20, 21, background}, {21, 20, background},
		{110, 60, opaque(red)}, {111, 60, background}, {110, 61, background}} {
		if got := colorAt(img, check.x, check.y); got != check.want {
			t.Errorf("(%d, %d) %v, want %v", check.x, check.y, got, check.want)
		}
	}
}

// The draw function runs after the view, once per frame for each canvas that
// shows at all, with its full size whatever the clip hides.
func TestCanvasCallbackTimingAndClipping(t *testing.T) {
	var order []string
	var top, middle, bottom canvasProbe
	var after error
	scroll := Scroll{}
	c := testContent(t, func(f *Frame) {
		order = append(order, "view")
		f.ScrollXY("area", Layout{Width: 100, Height: 100}, &scroll, func(f *Frame) {
			f.Canvas(Layout{Width: 50, Height: 50}, top.draw(func(*Canvas) {
				order = append(order, "draw")
				func() {
					defer func() {
						if p := recover(); p != nil {
							after = fmt.Errorf("%v", p)
						}
					}()
					f.Label("too late")
				}()
			}))
			f.Canvas(Layout{Width: 50, Height: 100}, middle.draw(nil))
			f.Canvas(Layout{Width: 50, Height: 50}, bottom.draw(nil))
		})
		order = append(order, "view done")
	})
	frame(t, c, request(0, 300, 300, 1))
	if strings.Join(order, ",") != "view,view done,draw" {
		t.Errorf("order %v", order)
	}
	if after == nil || !strings.Contains(after.Error(), "after the draw call returned") {
		t.Errorf("the Frame was usable from the canvas: %v", after)
	}
	top.want(t, "visible", 1, 50, 50)
	middle.want(t, "partly clipped", 1, 50, 100)
	bottom.want(t, "clipped", 0, 0, 0)

	scroll.Y = 100
	frame(t, c, request(0, 300, 300, 1))
	top.want(t, "scrolled away", 0, 0, 0)
	middle.want(t, "partly clipped", 1, 50, 100)
	bottom.want(t, "scrolled in", 1, 50, 50)

	scroll.Y = 0
	frame(t, c, request(0, 300, 16, 1)) // the window ends where the area begins
	top.want(t, "under the window's edge", 0, 0, 0)
	middle.want(t, "under the window's edge", 0, 0, 0)
	bottom.want(t, "under the window's edge", 0, 0, 0)
}

// A scrolled canvas keeps its local origin under the content, and nothing it
// draws reaches past its scroll area's viewport.
func TestCanvasInAScrollArea(t *testing.T) {
	scroll := Scroll{X: 30, Y: 40}
	var size [2]float64
	c := testContent(t, func(f *Frame) {
		f.Row(Layout{Gap: 10}, func(f *Frame) {
			f.ScrollXY("area", Layout{Width: 100, Height: 100}, &scroll, func(f *Frame) {
				f.Canvas(Layout{Width: 300, Height: 300}, func(c *Canvas) {
					size[0], size[1] = c.Size()
					w, h := c.Size()
					c.FillRect(-50, -50, w+100, h+100, red) // past the canvas on every side
					c.FillRect(35, 45, 2, 2, blue)
				})
			})
			f.Label("neighbor")
		})
	})
	img := frame(t, c, request(0, 300, 200, 1)).Image
	if size != [2]float64{300, 300} {
		t.Errorf("size %v", size)
	}
	// The area is at (16, 16); both bars take a 12 lane, leaving an 88 viewport.
	view := image.Rect(16, 16, 16+88, 16+88)
	if got := colorAt(img, 16+5, 16+5); got != opaque(blue) {
		t.Errorf("local (35, 45) scrolled by (30, 40) shows %v", got)
	}
	for y := range img.Height {
		for x := range img.Width {
			if got := colorAt(img, x, y); got == opaque(red) && !image.Pt(x, y).In(view) {
				t.Fatalf("canvas red at (%d, %d), outside the viewport %v", x, y, view)
			}
		}
	}
	if colorAt(img, view.Max.X-1, view.Max.Y-1) != opaque(red) || colorAt(img, view.Min.X, view.Min.Y) != opaque(red) {
		t.Error("the viewport is not covered")
	}
}

// Logical geometry scales once to physical pixels, with rectangle edges
// rounded independently, and all four shapes draw at 100%, 125% and 200%.
func TestCanvasShapesAtDisplayScales(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			var w, h float64
			c := testContent(t, func(f *Frame) {
				f.Canvas(Layout{Width: 101, Height: 61}, func(c *Canvas) {
					w, h = c.Size()
					c.FillRect(10, 10, 20, 20, red)
					c.StrokeRect(40, 10, 20, 20, 2, green)
					c.FillRoundRect(70, 10, 20, 20, 10, blue)
					c.Line(0, 50, 100, 50, 2, yellow)
				})
			})
			img := frame(t, c, request(0, int(300*scale), int(200*scale), scale)).Image
			px := func(v float64) int { return int(math.Round(v * scale)) }
			if w != float64(px(101))/scale || h != float64(px(61))/scale {
				t.Errorf("size %vx%v", w, h)
			}
			o := px(16) // the root's padding
			at := func(x, y int) render.Color { return colorAt(img, o+x, o+y) }
			// FillRect: exact edges.
			if at(px(10), px(10)) != opaque(red) || at(px(30)-1, px(30)-1) != opaque(red) ||
				at(px(10)-1, px(10)) != background || at(px(30), px(20)) != background || at(px(20), px(30)) != background {
				t.Error("FillRect edges")
			}
			// StrokeRect: a border inside the rectangle, its middle untouched.
			thick := px(2)
			if at(px(40), px(10)) != opaque(green) || at(px(60)-1, px(30)-1) != opaque(green) ||
				at(px(40)+thick-1, px(20)) != opaque(green) || at(px(40)+thick, px(20)) != background ||
				at(px(50), px(20)) != background || at(px(60), px(20)) != background {
				t.Error("StrokeRect")
			}
			// FillRoundRect: a circle, full at its center and absent at its corners.
			if at(px(80), px(20)) != opaque(blue) || at(px(70), px(10)) != background || at(px(90)-1, px(30)-1) != background {
				t.Error("FillRoundRect")
			}
			// Line: two units thick, centered on y=50, from x=0 to 100.
			if at(px(50), int(50*scale)) != opaque(yellow) || at(px(50), px(47)) != background || at(px(50), px(53)) != background {
				t.Error("Line")
			}
		})
	}
}

// Commands composite in call order with straight alpha, and a translucent
// border covers its corners once.
func TestCanvasCompositesInOrder(t *testing.T) {
	veil := RGBA(255, 255, 255, 128)
	glass := RGBA(51, 51, 204, 128)
	c := testContent(t, func(f *Frame) {
		f.Canvas(Layout{Width: 200, Height: 100}, func(c *Canvas) {
			c.FillRect(0, 0, 40, 40, red)
			c.FillRect(20, 0, 40, 40, glass)
			c.FillRect(100, 0, 40, 40, glass)
			c.FillRect(120, 0, 40, 40, red)
			c.StrokeRect(0, 50, 40, 40, 3, veil)
			c.FillRect(60, 50, 10, 10, RGBA(255, 0, 0, 0))
		})
	})
	img := frame(t, c, request(0, 300, 200, 1)).Image
	at := func(x, y int) render.Color { return colorAt(img, 16+x, 16+y) }
	if got, want := at(30, 10), over(opaque(red), glass); got != want {
		t.Errorf("glass over red %v, want %v", got, want)
	}
	if got := at(130, 10); got != opaque(red) {
		t.Errorf("red over glass %v", got)
	}
	if got, want := at(110, 10), over(background, glass); got != want {
		t.Errorf("glass alone %v, want %v", got, want)
	}
	edge := over(background, veil)
	for _, p := range []image.Point{{0, 50}, {39, 50}, {0, 89}, {39, 89}, {20, 50}, {0, 70}, {2, 52}} {
		if got := at(p.X, p.Y); got != edge {
			t.Errorf("border at %v is %v, want %v", p, got, edge)
		}
	}
	if at(3, 53) != background || at(20, 70) != background {
		t.Error("the border reached its middle")
	}
	if at(65, 55) != background {
		t.Error("a transparent fill changed the background")
	}
}

// A measured first line centers over a fill, in the text's own color and
// opacity; at zero alpha it leaves the fill as it was.
func TestCanvasText(t *testing.T) {
	const word = "Centered"
	for _, alpha := range []uint8{255, 128, 0} {
		t.Run(fmt.Sprint(alpha), func(t *testing.T) {
			ink := RGBA(255, 255, 255, alpha)
			var tw, th, first, empty [2]float64
			c := testContent(t, func(f *Frame) {
				f.Canvas(Layout{Width: 200, Height: 60}, func(c *Canvas) {
					w, h := c.Size()
					tw[0], th[0] = c.TextSize(word)
					first[0], first[1] = c.TextSize(word + "\nsecond line, much longer")
					empty[0], empty[1] = c.TextSize("")
					c.FillRect(0, 0, w, h, blue)
					c.Text((w-tw[0])/2, (h-th[0])/2, word+"\nsecond line", ink)
				})
			})
			img := frame(t, c, request(0, 300, 200, 1)).Image
			if tw[0] <= 0 || th[0] <= 0 || first != [2]float64{tw[0], th[0]} || empty != [2]float64{} {
				t.Fatalf("TextSize %v x %v, with a second line %v, empty %v", tw[0], th[0], first, empty)
			}
			var box image.Rectangle
			for _, cmd := range c.last.commands {
				if cmd.op == opText {
					box = cmd.rect
				}
			}
			origin := image.Pt(16, 16)
			want := image.Rect(0, 0, int(tw[0]), int(th[0])).Add(origin).Add(image.Pt(int(math.Round((200-tw[0])/2)), int(math.Round((60-th[0])/2))))
			if box != want {
				t.Fatalf("text box %v, want %v", box, want)
			}
			var inked image.Rectangle
			brightest := uint8(0)
			for y := 16; y < 76; y++ {
				for x := 16; x < 216; x++ {
					got := colorAt(img, x, y)
					if got == opaque(blue) {
						continue
					}
					inked = inked.Union(image.Rect(x, y, x+1, y+1))
					brightest = max(brightest, got.R)
				}
			}
			if alpha == 0 {
				if !inked.Empty() {
					t.Fatalf("transparent text drew over %v", inked)
				}
				return
			}
			if inked.Empty() || !inked.In(box.Inset(-1)) {
				t.Fatalf("ink %v outside the line box %v", inked, box)
			}
			if limit := over(opaque(blue), ink).R; brightest != limit {
				t.Errorf("brightest ink %d, want %d at alpha %d", brightest, limit, alpha)
			}
		})
	}
}

type failingShapeEngine struct {
	text.Engine
	err error
}

func (e failingShapeEngine) Shape([]rune, text.Fixed) (text.Shaped, error) {
	return text.Shaped{}, e.err
}

// A panic in the draw function and a text failure take the frame's failure path.
func TestCanvasFailuresFailTheFrame(t *testing.T) {
	fault := errors.New("injected shaping failure")
	c := testContent(t, func(f *Frame) {
		f.Canvas(Layout{}, func(c *Canvas) {
			if w, h := c.TextSize("unshaped"); w != 0 || h != 0 {
				panic("measured text that failed")
			}
			c.Text(0, 0, "unshaped", red)
		})
	})
	base, err := c.engine()
	if err != nil {
		t.Fatal(err)
	}
	c.engine = func() (text.Engine, error) { return failingShapeEngine{Engine: base, err: fault}, nil }
	if _, err := c.Frame(request(0, 200, 100, 1)); !errors.Is(err, fault) {
		t.Fatalf("text failure %v", err)
	}

	c = testContent(t, func(f *Frame) { f.Canvas(Layout{}, func(*Canvas) { panic(fault) }) })
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = c.Frame(request(0, 200, 100, 1))
	}()
	if recovered != fault {
		t.Fatalf("panic %v", recovered)
	}
}

func TestCanvasMisusePanics(t *testing.T) {
	var kept *Canvas
	cases := map[string]func(f *Frame){
		"nil draw":       func(f *Frame) { f.Canvas(Layout{}, nil) },
		"layout":         func(f *Frame) { f.Canvas(Layout{Width: -1}, func(*Canvas) {}) },
		"not finite":     func(f *Frame) { f.Canvas(Layout{}, func(c *Canvas) { c.FillRect(math.NaN(), 0, 1, 1, red) }) },
		"infinite":       func(f *Frame) { f.Canvas(Layout{}, func(c *Canvas) { c.Line(0, 0, math.Inf(1), 0, 1, red) }) },
		"negative size":  func(f *Frame) { f.Canvas(Layout{}, func(c *Canvas) { c.FillRect(0, 0, -1, 1, red) }) },
		"negative width": func(f *Frame) { f.Canvas(Layout{}, func(c *Canvas) { c.StrokeRect(0, 0, 1, 1, -1, red) }) },
		"after draw":     func(f *Frame) { f.Canvas(Layout{}, func(c *Canvas) { kept = c }) },
	}
	for name, view := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			c := testContent(t, view)
			frame(t, c, request(0, 200, 100, 1))
			kept.FillRect(0, 0, 1, 1, red)
		})
	}
}

// Large and tiny values stay finite in pixels and draw nothing out of place.
func TestCanvasExtremeGeometry(t *testing.T) {
	c := testContent(t, func(f *Frame) {
		f.Canvas(Layout{Width: 50, Height: 50}, func(c *Canvas) {
			c.FillRect(-1e300, -1e300, 2e300, 2e300, red)
			c.Line(-1e300, 10, 1e300, 10, 1, blue)
			c.FillRoundRect(0, 0, 0, 0, 5, green)
			c.StrokeRect(0, 0, 50, 50, 0, green)
		})
	})
	img := frame(t, c, request(0, 100, 100, 1)).Image
	if colorAt(img, 16, 16) != opaque(red) || colorAt(img, 15, 16) != background || colorAt(img, 66, 66) != background {
		t.Error("a huge fill escaped its canvas")
	}
}

// A shallow diagonal seen deep in a scroll area lands where it should: 100
// sideways over 10,000 rows, viewed at row 9,010 from a scroll of (70, 9000),
// is centered 90.1 - 70 = 20.1 into the viewport, at x = 36.1 on the surface.
// Rasterizing its offscreen rows drifted it to 33-34.
func TestCanvasLineDeepInAScrollArea(t *testing.T) {
	scroll := Scroll{X: 70, Y: 9000}
	c := testContent(t, func(f *Frame) {
		f.ScrollXY("area", Layout{Width: 60, Height: 40}, &scroll, func(f *Frame) {
			f.Canvas(Layout{Width: 200, Height: 10000}, func(c *Canvas) { c.Line(0, 0, 100, 10000, 1, red) })
		})
	})
	img := frame(t, c, request(0, 200, 200, 1)).Image
	ink := func(x int) int { return int(colorAt(img, x, 26).R) - int(background.R) }
	// The line covers 35.6 to 36.6: about 0.4 of column 35 and 0.6 of 36.
	for x := 16; x < 64; x++ {
		if x != 35 && x != 36 && ink(x) != 0 {
			t.Errorf("ink %d at x=%d", ink(x), x)
		}
	}
	if !(ink(36) > ink(35) && ink(35) > 0) {
		t.Errorf("ink at 35 and 36: %d, %d", ink(35), ink(36))
	}
}

// Only the first line is shaped or cached, whatever follows the break.
func TestCanvasTextIgnoresWhatFollowsTheFirstBreak(t *testing.T) {
	measure := func(value string) ([2]float64, text.Stats) {
		var size [2]float64
		c := testContent(t, func(f *Frame) {
			f.Canvas(Layout{Width: 50, Height: 50}, func(c *Canvas) {
				size[0], size[1] = c.TextSize(value)
				c.Text(0, 0, value, red)
			})
		})
		frame(t, c, request(0, 100, 100, 1))
		return size, c.TextStats()
	}
	size, stats := measure("first")
	hidden := strings.Repeat("a long line that is never shown\n", 4000)
	for _, brk := range []string{"\n", "\r\n", "\r", " ", " ", "\u0085", "\v", "\f"} {
		got, st := measure("first" + brk + hidden)
		if got != size || st.Shapes != stats.Shapes || st.ParagraphBytes != stats.ParagraphBytes || st.TransientBytes != 0 || st.TransientParas != 0 {
			t.Errorf("after %q: size %v, %+v; want %v, %+v", brk, got, st, size, stats)
		}
	}
}
