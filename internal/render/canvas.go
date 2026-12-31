// Package render draws opaque window images on the CPU: clipped fills,
// antialiased lines and rounded rectangles, coverage masks and premultiplied
// color bitmaps, into one reusable premultiplied BGRA frame.
package render

import (
	"fmt"
	"image"
	"math"

	"golang.org/x/image/vector"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// Color is a straight-alpha color.
type Color struct{ R, G, B, A uint8 }

func RGB(r, g, b uint8) Color { return Color{r, g, b, 255} }

// Mix interpolates two colors, t in [0, 1].
func Mix(a, b Color, t float32) Color {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return Color{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

// Canvas is one window's reusable frame. Every image is opaque: Clear sets
// alpha to 255 and composition never lowers it.
type Canvas struct {
	Width, Height, Stride int
	Pix                   []byte
	// Limit bounds the image in bytes; zero means platform.MaxImageBytes.
	Limit int
	clip  image.Rectangle
	clips []image.Rectangle
	ras   vector.Rasterizer
	mask  *image.Alpha // line scratch, bounded by the canvas
}

// Resize sets the frame size with checked arithmetic and the byte limit.
// Storage is replaced only after the new size is accepted; on failure the
// previous frame remains intact. Capacity is reused unless it is more than
// four times what the new size needs.
func (c *Canvas) Resize(width, height int) error {
	stride, size, err := platform.ImageSize(width, height)
	if err != nil {
		return fmt.Errorf("render: %w", err)
	}
	if limit := c.Limit; limit > 0 && size > limit {
		return fmt.Errorf("render: image %dx%d (%d bytes) exceeds the %d-byte limit", width, height, size, limit)
	}
	if cap(c.Pix) >= size && cap(c.Pix) <= 4*size {
		c.Pix = c.Pix[:size]
	} else {
		c.Pix = make([]byte, size)
	}
	c.Width, c.Height, c.Stride = width, height, stride
	c.clip = image.Rect(0, 0, width, height)
	c.clips = c.clips[:0]
	return nil
}

// Image returns the frame for presentation. It borrows Pix.
func (c *Canvas) Image(scale float64) platform.Image {
	return platform.Image{Width: c.Width, Height: c.Height, Stride: c.Stride, Scale: scale, Pix: c.Pix}
}

// Release drops the frame's storage.
func (c *Canvas) Release() { *c = Canvas{Limit: c.Limit} }

// Clip is the current clip rectangle.
func (c *Canvas) Clip() image.Rectangle { return c.clip }

// PushClip intersects the clip with r until the matching PopClip.
func (c *Canvas) PushClip(r image.Rectangle) {
	c.clips = append(c.clips, c.clip)
	c.clip = c.clip.Intersect(r)
}

func (c *Canvas) PopClip() {
	if n := len(c.clips); n > 0 {
		c.clip, c.clips = c.clips[n-1], c.clips[:n-1]
	}
}

// Clear fills the whole frame, ignoring the clip, with an opaque color.
func (c *Canvas) Clear(col Color) {
	for i := 0; i+3 < len(c.Pix); i += 4 {
		c.Pix[i], c.Pix[i+1], c.Pix[i+2], c.Pix[i+3] = col.B, col.G, col.R, 255
	}
}

// Fill composites col over r within the clip.
func (c *Canvas) Fill(r image.Rectangle, col Color) {
	r = r.Intersect(c.clip)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := c.Pix[y*c.Stride+r.Min.X*4 : y*c.Stride+r.Max.X*4]
		for i := 0; i < len(row); i += 4 {
			blend(row[i:i+4], col, uint32(col.A))
		}
	}
}

// Line strokes an antialiased segment of the given width, in physical pixels.
// Only the part that can reach the clip is rasterized, so a long line costs
// what its visible part does and keeps its position however far its ends lie.
func (c *Canvas) Line(x0, y0, x1, y1, width float32, col Color) {
	if width <= 0 {
		return
	}
	var ok bool
	if x0, y0, x1, y1, ok = c.reach(x0, y0, x1, y1, width); !ok {
		return
	}
	dx, dy := x1-x0, y1-y0
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length == 0 || width <= 0 {
		return
	}
	nx, ny := -dy/length*width/2, dx/length*width/2
	xs := []float32{x0 + nx, x1 + nx, x1 - nx, x0 - nx}
	ys := []float32{y0 + ny, y1 + ny, y1 - ny, y0 - ny}
	minX, minY, maxX, maxY := xs[0], ys[0], xs[0], ys[0]
	for i := range xs {
		minX, maxX = min(minX, xs[i]), max(maxX, xs[i])
		minY, maxY = min(minY, ys[i]), max(maxY, ys[i])
	}
	bounds := image.Rect(int(math.Floor(float64(minX))), int(math.Floor(float64(minY))),
		int(math.Ceil(float64(maxX))), int(math.Ceil(float64(maxY))))
	c.path(bounds, col, func(ox, oy float32) {
		c.ras.MoveTo(xs[0]-ox, ys[0]-oy)
		for i := 1; i < 4; i++ {
			c.ras.LineTo(xs[i]-ox, ys[i]-oy)
		}
	})
}

// Curve strokes an antialiased line of the given width through points, in physical
// pixels, as one shape: its joins have neither gaps nor, in a translucent color,
// overlaps. Its ends are cut flat.
func (c *Canvas) Curve(points [][2]float32, width float32, col Color) {
	if width <= 0 || len(points) < 2 {
		return
	}
	// The unit normal of each segment. One without length takes its neighbor's.
	normals := make([][2]float32, len(points)-1)
	for i := range normals {
		dx, dy := points[i+1][0]-points[i][0], points[i+1][1]-points[i][1]
		if length := float32(math.Hypot(float64(dx), float64(dy))); length > 0 {
			normals[i] = [2]float32{-dy / length, dx / length}
		} else if i > 0 {
			normals[i] = normals[i-1]
		}
	}
	// side is the offset from a point to the edge of the stroke that the segments on
	// both sides of it share.
	side := func(i int) (x, y float32) {
		a, b := normals[max(i-1, 0)], normals[min(i, len(normals)-1)]
		x, y = a[0]+b[0], a[1]+b[1]
		scale := width / max(x*x+y*y, 1) // the miter, limited to a bend of 120 degrees
		return x * scale, y * scale
	}
	var quads [][4][2]float32
	reach := width + 1
	bounds := image.Rectangle{}
	for i := range normals {
		p, q := points[i], points[i+1]
		x0, y0, x1, y1, ok := c.reach(p[0], p[1], q[0], q[1], 2*reach)
		if !ok {
			continue
		}
		flat := [2]float32{normals[i][0] * width / 2, normals[i][1] * width / 2}
		a, b := flat, flat // where reach cut the segment, out of sight
		if x0 == p[0] && y0 == p[1] {
			a[0], a[1] = side(i)
		}
		if x1 == q[0] && y1 == q[1] {
			b[0], b[1] = side(i + 1)
		}
		quads = append(quads, [4][2]float32{{x0 + a[0], y0 + a[1]}, {x1 + b[0], y1 + b[1]}, {x1 - b[0], y1 - b[1]}, {x0 - a[0], y0 - a[1]}})
		bounds = bounds.Union(image.Rect(int(math.Floor(float64(min(x0, x1)-reach))), int(math.Floor(float64(min(y0, y1)-reach))),
			int(math.Ceil(float64(max(x0, x1)+reach))), int(math.Ceil(float64(max(y0, y1)+reach)))))
	}
	c.path(bounds, col, func(ox, oy float32) {
		for i, quad := range quads {
			if i > 0 {
				c.ras.ClosePath()
			}
			c.ras.MoveTo(quad[0][0]-ox, quad[0][1]-oy)
			for _, p := range quad[1:] {
				c.ras.LineTo(p[0]-ox, p[1]-oy)
			}
		}
	})
}

// reach cuts a segment to the part within half its width, and a pixel for
// antialiasing, of the clip: no pixel of the stroke outside that part is in
// the clip. A segment already inside is returned exactly as given. The ends it
// cuts lie at least half the width plus a pixel outside the clip along one
// axis, so the flat end there shows nowhere.
func (c *Canvas) reach(x0, y0, x1, y1, width float32) (float32, float32, float32, float32, bool) {
	margin := float64(width)/2 + 1
	box := [4]float64{float64(c.clip.Min.X) - margin, float64(c.clip.Max.X) + margin,
		float64(c.clip.Min.Y) - margin, float64(c.clip.Max.Y) + margin}
	ax, ay := float64(x0), float64(y0)
	dx, dy := float64(x1)-ax, float64(y1)-ay
	// Liang–Barsky: the segment's parameter range inside each pair of edges.
	t0, t1 := 0.0, 1.0
	for i, p := range [4]float64{-dx, dx, -dy, dy} {
		q := [4]float64{ax - box[0], box[1] - ax, ay - box[2], box[3] - ay}[i]
		switch {
		case p == 0:
			if q < 0 {
				return 0, 0, 0, 0, false // parallel to and outside this edge
			}
		case p < 0:
			t0 = max(t0, q/p)
		default:
			t1 = min(t1, q/p)
		}
	}
	if t0 > t1 {
		return 0, 0, 0, 0, false
	}
	if t0 > 0 {
		x0, y0 = float32(ax+t0*dx), float32(ay+t0*dy)
	}
	if t1 < 1 {
		x1, y1 = float32(ax+t1*dx), float32(ay+t1*dy)
	}
	return x0, y0, x1, y1, true
}

// RoundRect fills r with antialiased corners of the given radius, in physical
// pixels, clamped to half the shorter side.
func (c *Canvas) RoundRect(r image.Rectangle, radius float32, col Color) {
	if r.Empty() {
		return
	}
	radius = min(max(radius, 0), float32(min(r.Dx(), r.Dy()))/2)
	if radius == 0 {
		c.Fill(r, col)
		return
	}
	// Cubic Bezier quarter circles: handles at 0.5523 of the radius.
	k := radius * (1 - 0.5523)
	c.path(r, col, func(ox, oy float32) {
		x0, y0 := float32(r.Min.X)-ox, float32(r.Min.Y)-oy
		x1, y1 := float32(r.Max.X)-ox, float32(r.Max.Y)-oy
		c.ras.MoveTo(x0+radius, y0)
		c.ras.LineTo(x1-radius, y0)
		c.ras.CubeTo(x1-k, y0, x1, y0+k, x1, y0+radius)
		c.ras.LineTo(x1, y1-radius)
		c.ras.CubeTo(x1, y1-k, x1-k, y1, x1-radius, y1)
		c.ras.LineTo(x0+radius, y1)
		c.ras.CubeTo(x0+k, y1, x0, y1-k, x0, y1-radius)
		c.ras.LineTo(x0, y0+radius)
		c.ras.CubeTo(x0, y0+k, x0+k, y0, x0+radius, y0)
	})
}

// path rasterizes the closed path that trace draws, offset by the clipped
// bounds' origin, and composites its coverage with col.
func (c *Canvas) path(bounds image.Rectangle, col Color, trace func(ox, oy float32)) {
	bounds = bounds.Intersect(c.clip)
	if bounds.Empty() {
		return
	}
	w, h := bounds.Dx(), bounds.Dy()
	c.ras.Reset(w, h)
	trace(float32(bounds.Min.X), float32(bounds.Min.Y))
	c.ras.ClosePath()
	if c.mask == nil || cap(c.mask.Pix) < w*h {
		c.mask = image.NewAlpha(image.Rect(0, 0, w, h))
	} else {
		c.mask.Pix, c.mask.Stride, c.mask.Rect = c.mask.Pix[:w*h], w, image.Rect(0, 0, w, h)
		clear(c.mask.Pix)
	}
	c.ras.Draw(c.mask, c.mask.Bounds(), image.Opaque, image.Point{})
	c.Mask(bounds.Min.X, bounds.Min.Y, w, h, c.mask.Pix, col)
}

// Mask tints an 8-bit coverage bitmap with col at (x, y), within the clip.
func (c *Canvas) Mask(x, y, w, h int, coverage []byte, col Color) {
	r := image.Rect(x, y, x+w, y+h).Intersect(c.clip)
	for py := r.Min.Y; py < r.Max.Y; py++ {
		src := coverage[(py-y)*w:]
		for px := r.Min.X; px < r.Max.X; px++ {
			cov := uint32(src[px-x])
			if cov == 0 {
				continue
			}
			o := py*c.Stride + px*4
			blend(c.Pix[o:o+4], col, cov*uint32(col.A)/255)
		}
	}
}

// Bitmap composites a premultiplied RGBA bitmap at (x, y), within the clip, at
// an opacity from 0 (nothing) to 255 (as it is).
func (c *Canvas) Bitmap(x, y, w, h int, rgba []byte, opacity uint8) {
	if opacity == 0 {
		return
	}
	r := image.Rect(x, y, x+w, y+h).Intersect(c.clip)
	k := uint32(opacity)
	fade := func(v uint8) uint32 {
		if k == 255 {
			return uint32(v)
		}
		return (uint32(v)*k + 127) / 255
	}
	for py := r.Min.Y; py < r.Max.Y; py++ {
		for px := r.Min.X; px < r.Max.X; px++ {
			s := rgba[((py-y)*w+(px-x))*4:]
			a := fade(s[3])
			if a == 0 {
				continue
			}
			inv := 255 - a
			d := c.Pix[py*c.Stride+px*4:]
			d[0] = uint8(min(fade(s[2])+(uint32(d[0])*inv+127)/255, 255))
			d[1] = uint8(min(fade(s[1])+(uint32(d[1])*inv+127)/255, 255))
			d[2] = uint8(min(fade(s[0])+(uint32(d[2])*inv+127)/255, 255))
		}
	}
}

// blend composites a straight color at alpha a (0..255) over an opaque pixel.
func blend(d []byte, col Color, a uint32) {
	if a == 0 {
		return
	}
	if a == 255 {
		d[0], d[1], d[2] = col.B, col.G, col.R
		return
	}
	lerp := func(dst, src uint8) uint8 { return uint8((uint32(dst)*(255-a) + uint32(src)*a + 127) / 255) }
	d[0], d[1], d[2] = lerp(d[0], col.B), lerp(d[1], col.G), lerp(d[2], col.R)
}
