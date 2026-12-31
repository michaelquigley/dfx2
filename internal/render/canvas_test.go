package render

import (
	"image"
	"slices"
	"strings"
	"testing"
)

func pixel(c *Canvas, x, y int) [4]byte {
	o := y*c.Stride + x*4
	return [4]byte(c.Pix[o : o+4])
}

func bgra(col Color) [4]byte { return [4]byte{col.B, col.G, col.R, 255} }

var (
	black = RGB(0, 0, 0)
	red   = RGB(255, 0, 0)
	blue  = RGB(0, 0, 255)
)

func TestFillRespectsNestedClips(t *testing.T) {
	var c Canvas
	if err := c.Resize(8, 6); err != nil {
		t.Fatal(err)
	}
	c.Clear(black)
	c.PushClip(image.Rect(2, 1, 6, 5))
	c.PushClip(image.Rect(4, 0, 10, 10)) // intersects to (4,1)-(6,5)
	c.Fill(image.Rect(-5, -5, 50, 50), red)
	c.PopClip()
	c.Fill(image.Rect(0, 4, 3, 6), blue) // clipped to (2,4)-(3,5)
	c.PopClip()
	c.PopClip() // unbalanced pops are harmless
	var rows []string
	for y := range 6 {
		var b strings.Builder
		for x := range 8 {
			switch pixel(&c, x, y) {
			case bgra(red):
				b.WriteByte('R')
			case bgra(blue):
				b.WriteByte('B')
			case bgra(black):
				b.WriteByte('.')
			default:
				b.WriteByte('?')
			}
		}
		rows = append(rows, b.String())
	}
	want := []string{"........", "....RR..", "....RR..", "....RR..", "..B.RR..", "........"}
	if !slices.Equal(rows, want) {
		t.Fatalf("clipped fill\n%s", strings.Join(rows, "\n"))
	}
	for i := 3; i < len(c.Pix); i += 4 {
		if c.Pix[i] != 255 {
			t.Fatal("frame not opaque")
		}
	}
}

func TestResizeFailureKeepsThePreviousFrame(t *testing.T) {
	c := Canvas{Limit: 64 * 64 * 4}
	if err := c.Resize(64, 64); err != nil {
		t.Fatal(err)
	}
	c.Clear(red)
	before := c.Pix
	for _, size := range [][2]int{{65, 64}, {0, 10}, {10, -1}, {1 << 30, 1 << 30}} {
		if err := c.Resize(size[0], size[1]); err == nil {
			t.Fatalf("%v accepted", size)
		}
		if c.Width != 64 || c.Height != 64 || &c.Pix[0] != &before[0] || pixel(&c, 63, 63) != bgra(red) {
			t.Fatalf("%v: failed resize disturbed the frame", size)
		}
	}
	// The global image limit applies without an injected one.
	var unlimited Canvas
	if err := unlimited.Resize(20000, 20000); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("4 GB image: %v", err)
	}
	// Shrinking reuses storage; a much smaller frame does not pin a huge one.
	if err := c.Resize(32, 64); err != nil || &c.Pix[0] != &before[0] {
		t.Fatal("moderate shrink reallocated")
	}
	if err := c.Resize(4, 4); err != nil || cap(c.Pix) != 64 {
		t.Fatalf("tiny frame kept %d bytes", cap(c.Pix))
	}
	if img := c.Image(2); img.Width != 4 || img.Stride != 16 || img.Scale != 2 || img.Validate() != nil {
		t.Fatalf("image %+v", img)
	}
}

func TestCompositingIsDeterministic(t *testing.T) {
	var c Canvas
	if err := c.Resize(4, 1); err != nil {
		t.Fatal(err)
	}
	c.Clear(black)
	c.Mask(0, 0, 4, 1, []byte{0, 128, 255, 64}, Color{255, 255, 255, 255})
	got := []byte{pixel(&c, 0, 0)[0], pixel(&c, 1, 0)[0], pixel(&c, 2, 0)[0], pixel(&c, 3, 0)[0]}
	if !slices.Equal(got, []byte{0, 128, 255, 64}) {
		t.Fatalf("mask coverage %v", got)
	}
	c.Clear(black)
	// Premultiplied RGBA: half-transparent red over black stays half red.
	c.Bitmap(1, 0, 2, 1, []byte{128, 0, 0, 128, 0, 0, 255, 255}, 255)
	if pixel(&c, 1, 0) != [4]byte{0, 0, 128, 255} || pixel(&c, 2, 0) != [4]byte{255, 0, 0, 255} || pixel(&c, 0, 0) != bgra(black) {
		t.Fatalf("bitmap %v", c.Pix)
	}
	// Opacity scales every premultiplied channel; zero draws nothing.
	c.Clear(black)
	c.Bitmap(1, 0, 2, 1, []byte{128, 0, 0, 128, 0, 0, 255, 255}, 128)
	if pixel(&c, 1, 0) != [4]byte{0, 0, 64, 255} || pixel(&c, 2, 0) != [4]byte{128, 0, 0, 255} {
		t.Fatalf("faded bitmap %v", c.Pix)
	}
	c.Clear(black)
	c.Bitmap(1, 0, 2, 1, []byte{128, 0, 0, 128, 0, 0, 255, 255}, 0)
	if pixel(&c, 1, 0) != bgra(black) || pixel(&c, 2, 0) != bgra(black) {
		t.Fatalf("transparent bitmap %v", c.Pix)
	}
	c.Clear(black)
	c.Fill(image.Rect(0, 0, 4, 1), Color{255, 255, 255, 128})
	if pixel(&c, 0, 0)[0] != 128 {
		t.Fatalf("translucent fill %v", pixel(&c, 0, 0))
	}
}

func TestLineIsAntialiasedAndClipped(t *testing.T) {
	var c Canvas
	if err := c.Resize(10, 10); err != nil {
		t.Fatal(err)
	}
	c.Clear(black)
	// A 2 px vertical line centred on x=5 covers columns 4 and 5 fully.
	c.Line(5, 0, 5, 10, 2, red)
	for y := range 10 {
		if pixel(&c, 4, y) != bgra(red) || pixel(&c, 5, y) != bgra(red) || pixel(&c, 3, y) != bgra(black) || pixel(&c, 6, y) != bgra(black) {
			t.Fatalf("row %d: %v", y, c.Pix[y*c.Stride:(y+1)*c.Stride])
		}
	}
	// A 1 px line centred on a pixel edge splits coverage between two columns.
	c.Clear(black)
	c.Line(3, 0, 3, 10, 1, red)
	if r := pixel(&c, 2, 5)[2]; r < 120 || r > 135 || pixel(&c, 2, 5) != pixel(&c, 3, 5) {
		t.Fatalf("half coverage %v %v", pixel(&c, 2, 5), pixel(&c, 3, 5))
	}
	c.Clear(black)
	c.PushClip(image.Rect(0, 0, 10, 5))
	c.Line(0, 0, 10, 10, 3, red)
	c.PopClip()
	for y := 5; y < 10; y++ {
		for x := range 10 {
			if pixel(&c, x, y) != bgra(black) {
				t.Fatalf("line escaped its clip at %d,%d", x, y)
			}
		}
	}
}

func TestRoundRectFillsTheMiddleAndSoftensOnlyTheCorners(t *testing.T) {
	var c Canvas
	if err := c.Resize(20, 12); err != nil {
		t.Fatal(err)
	}
	c.Clear(black)
	c.RoundRect(image.Rect(2, 2, 18, 10), 3, red)
	// Straight edges are fully covered; the outside is untouched.
	for _, p := range []image.Point{{10, 2}, {10, 9}, {2, 6}, {17, 6}, {10, 6}} {
		if pixel(&c, p.X, p.Y) != bgra(red) {
			t.Fatalf("edge %v: %v", p, pixel(&c, p.X, p.Y))
		}
	}
	for _, p := range []image.Point{{1, 6}, {18, 6}, {10, 1}, {10, 10}, {2, 2}, {17, 9}} {
		if pixel(&c, p.X, p.Y) == bgra(red) {
			t.Fatalf("%v covered outside the rounded shape", p)
		}
	}
	// A corner pixel the arc crosses is partly covered.
	if r := pixel(&c, 2, 2)[2]; r == 0 || r == 255 {
		t.Fatalf("corner coverage %d", r)
	}
	// An oversized radius makes a pill; a clip still holds.
	c.Clear(black)
	c.PushClip(image.Rect(0, 0, 10, 12))
	c.RoundRect(image.Rect(2, 2, 18, 10), 100, red)
	c.PopClip()
	if pixel(&c, 9, 6) != bgra(red) || pixel(&c, 10, 6) != bgra(black) || pixel(&c, 2, 2) == bgra(red) {
		t.Fatalf("pill or clip: %v %v %v", pixel(&c, 9, 6), pixel(&c, 10, 6), pixel(&c, 2, 2))
	}
}

// A line is cut to what can reach the clip before rasterizing, so the
// rasterizer never walks rows far outside it; a line inside is untouched.
func TestLineIsCutToTheClipsReach(t *testing.T) {
	var c Canvas
	if err := c.Resize(10, 10); err != nil {
		t.Fatal(err)
	}
	if x0, y0, x1, y1, ok := c.reach(1.5, 2.25, 8, 9, 2); !ok || [4]float32{x0, y0, x1, y1} != [4]float32{1.5, 2.25, 8, 9} {
		t.Fatalf("a line inside became %v %v %v %v %v", x0, y0, x1, y1, ok)
	}
	// Half of 2, and a pixel: nothing outside [-2, 12] on either axis can show.
	x0, y0, x1, y1, ok := c.reach(5, -1<<30, 5, 1<<30, 2)
	if !ok || x0 != 5 || x1 != 5 || y0 != -2 || y1 != 12 {
		t.Fatalf("a long vertical line became %v %v %v %v %v", x0, y0, x1, y1, ok)
	}
	if _, _, _, _, ok := c.reach(-100, 13, 100, 13, 2); ok {
		t.Fatal("a line beyond the reach was kept")
	}
	if _, _, _, _, ok := c.reach(-100, 12, 100, 12, 2); !ok {
		t.Fatal("a line at the edge of the reach was dropped")
	}
	// Cut, a far line draws what the same line drawn short does, give or take
	// a unit of coverage from the different vertices.
	c.Clear(black)
	c.PushClip(image.Rect(2, 2, 8, 8))
	c.Line(5-0.01*1e6, -1e6, 5+0.01*1e6, 1e6, 1, red)
	far := append([]byte(nil), c.Pix...)
	c.Clear(black)
	c.Line(5-0.01*20, -20, 5+0.01*20, 20, 1, red)
	for i := range far {
		if d := int(far[i]) - int(c.Pix[i]); d < -1 || d > 1 {
			t.Fatalf("pixel %d: far %d, short %d", i/4, far[i], c.Pix[i])
		}
	}
}

// A curve covers each pixel once: a translucent one is even across its joins, which
// separate segments would show as seams.
func TestCurveJoinsAreEven(t *testing.T) {
	var c Canvas
	if err := c.Resize(60, 20); err != nil {
		t.Fatal(err)
	}
	c.Clear(black)
	half := Color{255, 0, 0, 128}
	c.Curve([][2]float32{{5, 10}, {17.3, 10}, {17.3, 10}, {31.7, 10}, {55, 10}}, 6, half)
	want := pixel(&c, 10, 10)
	if want == bgra(black) || want == bgra(red) {
		t.Fatalf("color %v", want)
	}
	for x := 5; x < 55; x++ {
		for y := 7; y < 13; y++ {
			if got := pixel(&c, x, y); got != want {
				t.Fatalf("(%d, %d) %v, want %v", x, y, got, want)
			}
		}
	}
	if pixel(&c, 30, 6) != bgra(black) || pixel(&c, 4, 10) != bgra(black) {
		t.Fatal("the stroke is wider or longer than asked")
	}

	// A bend has no notch on its outer side.
	c.Clear(black)
	c.Curve([][2]float32{{10, 0}, {10, 10}, {40, 10}}, 6, red)
	if got := pixel(&c, 7, 12); got != bgra(red) {
		t.Fatalf("outer corner %v", got)
	}

	// Ends far outside the clip leave the visible part where it was.
	c.Clear(black)
	c.Curve([][2]float32{{-1e7, 10}, {30, 10}, {1e7, 10}}, 6, half)
	for x := range 60 {
		if got := pixel(&c, x, 10); got != want {
			t.Fatalf("x %d %v, want %v", x, got, want)
		}
	}
}
