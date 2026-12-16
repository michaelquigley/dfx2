package ui

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// block is empty content of a given size.
func block(f *Frame, w, h float64) { f.Column(Layout{Width: w, Height: h}, func(*Frame) {}) }

func (b *bench) area(path string) *scrollHit {
	b.t.Helper()
	h := b.c.scrollArea(path)
	if h == nil {
		b.t.Fatalf("no scroll area %q", path)
	}
	return h
}

// origin is where an area's viewport starts, in logical units.
func (b *bench) origin(path string) (x, y float64) {
	h := b.area(path)
	return float64(h.visible.Min.X) / b.scale, float64(h.visible.Min.Y) / b.scale
}

func (b *bench) run(inputs ...platform.Input) {
	b.t.Helper()
	b.send(inputs...)
	b.settle()
}

func sideways(x, y, notches float64) platform.Input {
	return platform.Input{Kind: platform.Wheel, X: x, Y: y, ScrollX: notches}
}

func TestScrollAreasFillTheirRoomOrTakeTheirContents(t *testing.T) {
	tall := func(f *Frame) { block(f, 50, 300) }
	for name, c := range map[string]struct {
		draw        func(f *Frame, s *Scroll)
		view, limit [2]int
	}{
		// The root column leaves 368 by 368; a vertical area keeps a 12-unit lane.
		"unsized in a column": {func(f *Frame, s *Scroll) {
			f.Meter("m", 0)
			f.Scroll("a", Layout{}, s, tall)
		}, [2]int{356, 344}, [2]int{}},
		"unsized in a row": {func(f *Frame, s *Scroll) {
			f.Row(Layout{Height: 100, Gap: 10}, func(f *Frame) { block(f, 50, 10); f.Scroll("a", Layout{}, s, tall) })
		}, [2]int{296, 100}, [2]int{0, 200}},
		"only a minimum": {func(f *Frame, s *Scroll) { f.Scroll("a", Layout{MinHeight: 50}, s, tall) }, [2]int{356, 368}, [2]int{}},
		"explicit":       {func(f *Frame, s *Scroll) { f.Scroll("a", Layout{Width: 120, Height: 80}, s, tall) }, [2]int{108, 80}, [2]int{0, 220}},
		"below its maximum": {func(f *Frame, s *Scroll) {
			f.Scroll("a", Layout{MaxHeight: 100}, s, func(f *Frame) { block(f, 50, 40) })
		}, [2]int{356, 40}, [2]int{}},
		"at its maximum": {func(f *Frame, s *Scroll) { f.Scroll("a", Layout{MaxHeight: 100}, s, tall) }, [2]int{356, 100}, [2]int{0, 200}},
		"padding scrolls": {func(f *Frame, s *Scroll) {
			f.Scroll("a", Layout{Height: 100, Padding: 10, Gap: 5}, s, func(f *Frame) { tall(f); tall(f) })
		}, [2]int{356, 100}, [2]int{0, 525}},
	} {
		t.Run(name, func(t *testing.T) {
			var s Scroll
			b := newBench(t, func(_ *bench, f *Frame) { c.draw(f, &s) })
			if h := b.area("a"); h.view != c.view || h.limit != c.limit {
				t.Fatalf("view %v limit %v, want %v and %v", h.view, h.limit, c.view, c.limit)
			}
		})
	}

	var outer, inner Scroll
	b := newBench(t, func(_ *bench, f *Frame) {
		f.Scroll("outer", Layout{Height: 100}, &outer, func(f *Frame) { f.Scroll("inner", Layout{}, &inner, tall) })
	})
	if in, out := b.area("outer/inner"), b.area("outer"); in.limit != [2]int{} || in.view != [2]int{344, 300} || out.limit != [2]int{0, 200} {
		t.Fatalf("nested: inner %+v outer %+v", in, out)
	}
}

func TestAVerticalAreasTextWrapsTheSameWhetherOrNotItOverflows(t *testing.T) {
	var s Scroll
	extra := 0.0
	b := newBench(t, func(_ *bench, f *Frame) {
		f.Scroll("a", Layout{Width: 120, Height: 150}, &s, func(f *Frame) {
			f.Label("several words that need more than one line")
			block(f, 10, extra)
		})
	})
	fits := rectOf(t, b.c, "several words that need more than one line")
	extra = 500
	b.frame()
	if over := rectOf(t, b.c, "several words that need more than one line"); b.area("a").limit[axisY] == 0 || over != fits || fits.Dx() > 108 {
		t.Fatalf("label %v while it fits, %v overflowing", fits, over)
	}
}

func TestScrollXYShowsTheBarsItsContentNeeds(t *testing.T) {
	for name, c := range map[string]struct {
		layout      Layout
		w, h        float64
		view, limit [2]int
	}{
		"neither":          {Layout{Width: 200, Height: 100}, 200, 100, [2]int{200, 100}, [2]int{}},
		"sideways":         {Layout{Width: 200, Height: 100}, 300, 50, [2]int{200, 88}, [2]int{100, 0}},
		"down":             {Layout{Width: 200, Height: 100}, 100, 300, [2]int{188, 100}, [2]int{0, 200}},
		"both":             {Layout{Width: 200, Height: 100}, 300, 300, [2]int{188, 88}, [2]int{112, 212}},
		"one causes other": {Layout{Width: 200, Height: 100}, 200, 101, [2]int{188, 88}, [2]int{12, 13}},
		"other way round":  {Layout{Width: 200, Height: 100}, 201, 95, [2]int{188, 88}, [2]int{13, 7}},
		// The height follows the content, so it adds the lane below.
		"sized by content": {Layout{Width: 200, MaxHeight: 150}, 300, 90, [2]int{200, 90}, [2]int{100, 0}},
	} {
		t.Run(name, func(t *testing.T) {
			var s Scroll
			b := newBench(t, func(_ *bench, f *Frame) {
				f.ScrollXY("a", c.layout, &s, func(f *Frame) { block(f, c.w, c.h) })
			})
			h := b.area("a")
			if h.view != c.view || h.limit != c.limit {
				t.Fatalf("view %v limit %v, want %v and %v", h.view, h.limit, c.view, c.limit)
			}
			for i := range h.bars {
				if h.bars[i].thumb.Empty() != (c.limit[i] == 0) {
					t.Fatalf("bar %d %+v with limit %d", i, h.bars[i], c.limit[i])
				}
			}
		})
	}
}

func TestScrollAreasPlaceContentOnWholePixelsAtScale(t *testing.T) {
	for _, scale := range []float64{1.25, 2} {
		s := Scroll{Y: 33.3}
		b := newBench(t, func(b *bench, f *Frame) {
			f.Scroll("a", Layout{Width: 100, Height: 100}, &s, func(f *Frame) { b.button(f, "go", "go"); block(f, 10, 300) })
		})
		b.width, b.height, b.scale = 800, 800, scale
		b.frame()
		px := func(v float64) int { return int(math.Round(v * scale)) }
		h := b.area("a")
		if h.view != [2]int{px(100) - px(12), px(100)} || h.bars[axisY].track.Dx() != px(12) {
			t.Fatalf("scale %v: %+v", scale, h)
		}
		if at := rectOf(t, b.c, "a/go").Min; at != image.Pt(px(16), px(16)-px(33.3)) || s.Y != 33.3 {
			t.Fatalf("scale %v: content at %v, stored %v", scale, at, s)
		}
		x, y := b.origin("a")
		b.run(wheel(x+20, y+50, -100, 0)) // the far end, in whole pixels
		b.frame()
		if at := rectOf(t, b.c, "a/go").Min.Y; at != px(16)-h.limit[axisY] {
			t.Fatalf("scale %v: content at %d at the end, limit %d", scale, at, h.limit[axisY])
		}
	}
}

func TestInvalidScrollAreasPanic(t *testing.T) {
	nothing := func(*Frame) {}
	for name, draw := range map[string]func(*Frame){
		"nan":       func(f *Frame) { f.Scroll("a", Layout{}, &Scroll{Y: nan()}, nothing) },
		"nan x":     func(f *Frame) { f.Scroll("a", Layout{}, &Scroll{X: nan()}, nothing) },
		"position":  func(f *Frame) { f.ScrollXY("a", Layout{}, nil, nothing) },
		"body":      func(f *Frame) { f.Scroll("a", Layout{}, &Scroll{}, nil) },
		"empty key": func(f *Frame) { f.Scroll("", Layout{}, &Scroll{}, nothing) },
		"duplicate": func(f *Frame) { f.Meter("a", 0); f.Scroll("a", Layout{}, &Scroll{}, nothing) },
		"layout":    func(f *Frame) { f.Scroll("a", Layout{Height: -1}, &Scroll{}, nothing) },
		"padding":   func(f *Frame) { f.Scroll("a", Layout{Padding: -1}, &Scroll{}, nothing) },
	} {
		t.Run(name, func(t *testing.T) {
			c := testContent(t, draw)
			defer func() {
				if p := recover(); p == nil || !strings.Contains(p.(string), "dfx2 ui") {
					t.Fatalf("recovered %v", p)
				}
			}()
			c.Frame(request(0, 100, 100, 1))
		})
	}
}

// A stored position past the content is shown clamped and kept: moving the
// other axis by any means leaves it alone, and it applies again when the
// content grows back.
func TestAStoredPositionSurvivesContentThatShrinks(t *testing.T) {
	s := Scroll{Y: 250}
	height, shown := 500.0, true
	b := newBench(t, func(b *bench, f *Frame) {
		if shown {
			f.ScrollXY("a", Layout{Width: 200, Height: 100}, &s, func(f *Frame) {
				f.Row(Layout{}, func(f *Frame) { block(f, 500, height); b.button(f, "go", "go") })
			})
		}
	})
	offset := func() int { _, at := b.offsets("a/go"); return at }
	if offset() != -250 {
		t.Fatalf("offset %d", offset())
	}
	height = 60 // a filter
	b.frame()
	if offset() != 0 || s.Y != 250 {
		t.Fatalf("shrunk: offset %d, stored %v", offset(), s)
	}
	x, y := b.origin("a")
	b.run(sideways(x+50, y+50, 1))
	if s != (Scroll{70, 250}) {
		t.Fatalf("after a sideways notch %v", s)
	}
	bar := b.area("a").bars[axisX].thumb
	bx, by := float64(bar.Min.X+5), float64(bar.Min.Y+5)
	b.run(down(bx, by), motion(bx+20, by), up(bx+20, by))
	if s.X <= 70 || s.Y != 250 {
		t.Fatalf("after a thumb drag %v", s)
	}
	b.run(tab()) // reveals the button beyond the right edge
	if h := b.area("a"); s.X != float64(h.limit[axisX]) || s.Y != 250 {
		t.Fatalf("after a reveal %v", s)
	}
	shown = false
	b.frame()
	shown, height = true, 500
	b.frame()
	if offset() != -250 || s.Y != 250 {
		t.Fatalf("restored: offset %d, stored %v", offset(), s)
	}
}

// offsets is where a control lies relative to the first area's viewport.
func (b *bench) offsets(key string) (x, y int) {
	r, v := rectOf(b.t, b.c, key), b.c.scrolls[0].visible
	return r.Min.X - v.Min.X, r.Min.Y - v.Min.Y
}

func TestAnInfinitePositionShowsAndFollowsTheEnd(t *testing.T) {
	s := Scroll{Y: math.Inf(1)}
	height := 300.0
	b := newBench(t, func(b *bench, f *Frame) {
		f.Scroll("a", Layout{Height: 100}, &s, func(f *Frame) { b.button(f, "go", "go"); block(f, 10, height) })
	})
	for _, h := range []float64{300, 700} {
		height = h
		b.frame()
		if _, y := b.offsets("a/go"); y != -b.area("a").limit[axisY] || !math.IsInf(s.Y, 1) {
			t.Fatalf("height %v: content at %d, stored %v", h, y, s.Y)
		}
	}
	x, y := b.origin("a")
	b.run(wheel(x+5, y+60, -1, 0)) // already at the end
	if !math.IsInf(s.Y, 1) {
		t.Fatalf("a notch at the end wrote %v", s.Y)
	}
	b.run(wheel(x+5, y+60, 1, 0))
	if want := float64(b.area("a").limit[axisY]) - 200.0/3; math.Abs(s.Y-want) > 1e-9 {
		t.Fatalf("a notch up stored %v, want %v", s.Y, want)
	}
}

func TestThumbLengthsFollowTheContentWithinLimits(t *testing.T) {
	for _, c := range []struct{ view, content, want float64 }{{100, 200, 50}, {100, 10000, 24}, {20, 400, 20}} {
		var s Scroll
		b := newBench(t, func(_ *bench, f *Frame) {
			f.Scroll("a", Layout{Height: c.view}, &s, func(f *Frame) { block(f, 10, c.content) })
		})
		if got := b.area("a").bars[axisY].thumb; got.Dy() != int(c.want) || got.Dx() != 12 {
			t.Fatalf("%v of %v: thumb %v, want %v long", c.view, c.content, got, c.want)
		}
	}
}

// barBench is an area of 100 over 400 beside a focused button in a region: its
// thumb is 25 long and travels 75 for 300 units of content.
func barBench(t *testing.T, s *Scroll) *bench {
	actions := NewActionRegistry()
	b := newBench(t, func(b *bench, f *Frame) {
		f.ActionRegion("r", Layout{Flex: 1}, actions, func(f *Frame) {
			b.button(f, "go", "go")
			f.Scroll("a", Layout{Height: 100}, s, func(f *Frame) { block(f, 10, 400) })
		})
	})
	b.run(tab())
	return b
}

func TestDraggingAThumbKeepsItsGrabAndReturnsExactly(t *testing.T) {
	for _, inset := range []float64{0, 6, 11} { // across the lane, not only the thumb drawn in it
		s := Scroll{Y: 33.3}
		b := barBench(t, &s)
		bar := b.area("r/a").bars[axisY]
		x, y := float64(bar.track.Min.X)+inset, float64(bar.thumb.Min.Y)+3
		b.run(down(x, y))
		if s.Y != 33.3 || b.c.capture == "" || b.c.focus != "r/go" {
			t.Fatalf("a press: stored %v, capture %q, focus %q", s.Y, b.c.capture, b.c.focus)
		}
		b.run(motion(x+200, y+10)) // off the bar, under capture
		if math.Abs(s.Y-73.3) > 1e-9 {
			t.Fatalf("10 units of travel stored %v", s.Y)
		}
		b.run(wheel(x, y, -1, 0))
		if math.Abs(s.Y-73.3) > 1e-9 {
			t.Fatalf("the wheel moved a drag to %v", s.Y)
		}
		b.run(motion(x, y+1000))
		if s.Y != 300 {
			t.Fatalf("past the end stored %v", s.Y)
		}
		b.run(motion(x, y))
		if s.Y != 33.3 {
			t.Fatalf("back at the press stored %v", s.Y)
		}
		b.run(motion(x, y+5), up(x, y)) // only the release reports the return
		if s.Y != 33.3 || b.c.capture != "" || b.c.bar != nil || b.released != 0 {
			t.Fatalf("a returning release: stored %v, capture %q, released %d", s.Y, b.c.capture, b.released)
		}
		b.run(motion(x, y+40))
		if s.Y != 33.3 {
			t.Fatalf("motion after the release stored %v", s.Y)
		}
	}
	s := Scroll{Y: 1e9}
	b := barBench(t, &s)
	bar := b.area("r/a").bars[axisY].thumb
	b.run(down(float64(bar.Min.X+5), float64(bar.Min.Y+5)), up(float64(bar.Min.X+5), float64(bar.Min.Y+5)))
	if s.Y != 1e9 {
		t.Fatalf("a click rewrote a position past the end to %v", s.Y)
	}
}

func TestPressingATrackMovesOnePageTowardThePointer(t *testing.T) {
	s := Scroll{}
	b := barBench(t, &s)
	bar := b.area("r/a").bars[axisY]
	x, bottom, top := float64(bar.track.Min.X+6), float64(bar.track.Max.Y-1), float64(bar.track.Min.Y)
	b.run(down(x, bottom), motion(x, bottom-30), up(x, bottom-30))
	if s.Y != 90 || b.c.focus != "r/go" || b.c.capture != "" {
		t.Fatalf("a page down: %v, focus %q, capture %q", s.Y, b.c.focus, b.c.capture)
	}
	b.run(down(x, bottom), up(x, bottom), down(x, bottom), up(x, bottom), down(x, bottom), up(x, bottom))
	if s.Y != 300 {
		t.Fatalf("pages stop at the end: %v", s.Y)
	}
	b.run(down(x, top), up(x, top))
	if s.Y != 210 {
		t.Fatalf("a page up: %v", s.Y)
	}
	// Without a bar the lane is ordinary background.
	var fits Scroll
	b = newBench(t, func(b *bench, f *Frame) {
		f.ActionRegion("r", Layout{Flex: 1}, NewActionRegistry(), func(f *Frame) {
			b.button(f, "go", "go")
			f.Scroll("a", Layout{Height: 100}, &fits, func(f *Frame) { block(f, 10, 40) })
		})
	})
	ax, ay := b.origin("r/a")
	lane := ax + float64(b.area("r/a").view[axisX]) + 6
	b.run(tab(), down(lane, ay+50))
	if b.c.focus != "" || b.c.regionFocus != "r" {
		t.Fatalf("a blank lane: focus %q, region %q", b.c.focus, b.c.regionFocus)
	}
}

func TestABarDragIsCanceledAndKeepsWhatItWrote(t *testing.T) {
	var s Scroll
	var shown bool
	var height float64
	for name, cancel := range map[string]func(b *bench){
		"focus lost":   func(b *bench) { b.run(platform.Input{Kind: platform.FocusLost}) },
		"capture lost": func(b *bench) { b.run(platform.Input{Kind: platform.CaptureLost}) },
		"tab":          func(b *bench) { b.run(tab()) },
		"overflow":     func(b *bench) { b.lost = true; b.frame() },
		"left view":    func(b *bench) { shown = false; b.frame(); shown = true; b.frame() },
		"bar gone":     func(b *bench) { height = 50; b.frame(); height = 400; b.frame() },
	} {
		t.Run(name, func(t *testing.T) {
			s, shown, height = Scroll{}, true, 400
			b := newBench(t, func(b *bench, f *Frame) {
				if shown {
					f.Scroll("a", Layout{Height: 100}, &s, func(f *Frame) { block(f, 10, height) })
				}
			})
			bar := b.area("a").bars[axisY].thumb
			x, y := float64(bar.Min.X+5), float64(bar.Min.Y+5)
			b.run(down(x, y), motion(x, y+10))
			cancel(b)
			if s.Y != 40 || b.c.bar != nil || b.c.capture != "" || b.released != 1 {
				t.Fatalf("stored %v, bar %v, capture %q, released %d", s.Y, b.c.bar, b.c.capture, b.released)
			}
			b.run(motion(x, y+20), up(x, y+20))
			if s.Y != 40 {
				t.Fatalf("after the cancellation stored %v", s.Y)
			}
		})
	}
}

// wheelPage is decision 5's example: a page holding a sideways bank of faders,
// a list with its own height and a list that fits.
type wheelPage struct {
	*bench
	page, bank, list, short Scroll
	faders                  [8]float64
	hideBank                bool
}

func newWheelPage(t *testing.T) *wheelPage {
	p := &wheelPage{}
	for i := range p.faders {
		p.faders[i] = 0.5
	}
	p.bench = newBench(t, func(b *bench, f *Frame) {
		f.Scroll("page", Layout{Gap: 10}, &p.page, func(f *Frame) {
			if !p.hideBank {
				f.ScrollXY("bank", Layout{Height: 180}, &p.bank, func(f *Frame) {
					f.Row(Layout{Gap: 60}, func(f *Frame) {
						for i := range p.faders {
							b.fader(f, string(rune('a'+i)), &p.faders[i])
						}
					})
				})
			}
			f.Scroll("list", Layout{Height: 60}, &p.list, func(f *Frame) { block(f, 10, 300) })
			f.Scroll("short", Layout{Height: 40}, &p.short, func(f *Frame) { block(f, 10, 20) })
			block(f, 10, 500)
		})
	})
	return p
}

// positions reports the bank's X, the page's Y and the list's Y, rounded.
func (p *wheelPage) positions() [3]float64 {
	return [3]float64{math.Round(p.bank.X), math.Round(p.page.Y), math.Round(p.list.Y)}
}

func TestAWheelEventHasOneConsumer(t *testing.T) {
	const notch = 70
	ctrl, alt := platform.ModControl, platform.ModAlt
	limit := newWheelPage(t)
	listEnd := float64(limit.area("page/list").limit[axisY])
	for name, c := range map[string]struct {
		over  string
		in    platform.Input
		setup func(*wheelPage)
		want  [3]float64 // bank, page, list
		fader float64
	}{
		"a fader, plain":            {"fader", wheel(0, 0, 1, 0), nil, [3]float64{}, 0.51},
		"a fader, control":          {"fader", wheel(0, 0, 1, ctrl), nil, [3]float64{}, 0.6},
		"a fader, shift":            {"fader", wheel(0, 0, -1, platform.ModShift), nil, [3]float64{notch}, 0.5},
		"a fader, sideways":         {"fader", sideways(0, 0, 1), nil, [3]float64{notch}, 0.5},
		"a fader, mostly sideways":  {"fader", platform.Input{Kind: platform.Wheel, Scroll: -0.4, ScrollX: 0.5}, nil, [3]float64{notch / 2}, 0.5},
		"a fader, a tie":            {"fader", platform.Input{Kind: platform.Wheel, Scroll: -1, ScrollX: 1}, nil, [3]float64{}, 0.49},
		"a fader at its limit":      {"fader", wheel(0, 0, 1, 0), func(p *wheelPage) { p.faders[0] = 1 }, [3]float64{}, 1},
		"a gap, plain":              {"gap", wheel(0, 0, -1, 0), nil, [3]float64{0, notch}, 0.5},
		"a gap, shift":              {"gap", wheel(0, 0, -1, platform.ModShift), nil, [3]float64{notch}, 0.5},
		"a gap, control":            {"gap", wheel(0, 0, -1, ctrl), nil, [3]float64{}, 0.5},
		"a gap, alt sideways":       {"gap", platform.Input{Kind: platform.Wheel, ScrollX: 1, Modifiers: alt}, nil, [3]float64{}, 0.5},
		"the list, plain":           {"list", wheel(0, 0, -1, 0), nil, [3]float64{0, 0, 40}, 0.5}, // two thirds of 60
		"the list, sideways":        {"list", sideways(0, 0, 1), nil, [3]float64{}, 0.5},
		"the list at its end":       {"list", wheel(0, 0, -1, 0), func(p *wheelPage) { p.list.Y = listEnd }, [3]float64{0, 0, listEnd}, 0.5},
		"the list, over its lane":   {"lane", wheel(0, 0, -1, 0), nil, [3]float64{0, 0, 40}, 0.5},
		"a list that fits, plain":   {"short", wheel(0, 0, -1, 0), nil, [3]float64{0, notch}, 0.5},
		"a list that fits sideways": {"short", sideways(0, 0, 1), nil, [3]float64{}, 0.5},
		"a fraction":                {"gap", wheel(0, 0, -0.25, 0), nil, [3]float64{0, math.Round(notch / 4.0)}, 0.5},
		"not a number":              {"gap", wheel(0, 0, nan(), 0), nil, [3]float64{}, 0.5},
	} {
		t.Run(name, func(t *testing.T) {
			p := newWheelPage(t)
			if c.setup != nil {
				c.setup(p)
				p.frame()
			}
			p.send(tab())
			p.settle()
			in := c.in
			switch c.over {
			case "fader":
				in.X, in.Y = p.center("page/bank/a")
			case "gap":
				in.X, in.Y = p.center("page/bank/a")
				in.X += 50
			case "lane":
				in.X, in.Y = p.origin("page/list")
				in.X, in.Y = in.X+float64(p.area("page/list").view[axisX])+5, in.Y+20
			default:
				in.X, in.Y = p.origin("page/" + c.over)
				in.X, in.Y = in.X+20, in.Y+20
			}
			p.run(in)
			if got := p.positions(); got != c.want || math.Abs(p.faders[0]-c.fader) > 1e-9 {
				t.Fatalf("bank, page, list %v and fader %v, want %v and %v", got, p.faders[0], c.want, c.fader)
			}
			if p.c.focus != "page/bank/a" || p.page.X != 0 || p.bank.Y != 0 || p.short != (Scroll{}) {
				t.Fatalf("focus %q, page %v, bank %v, short %v", p.c.focus, p.page, p.bank, p.short)
			}
		})
	}
}

// The regression Michael asked for. In dfx, a list scrolled under a resting
// pointer edits each fader that passes beneath it.
func TestScrollingPastFadersThenPausingChangesNone(t *testing.T) {
	var s Scroll
	values := [8]float64{0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5, 0.5}
	b := newBench(t, func(b *bench, f *Frame) {
		f.Scroll("bank", Layout{Gap: 30}, &s, func(f *Frame) {
			f.Label("bank")
			for i := range values {
				b.fader(f, string(rune('a'+i)), &values[i])
			}
		})
	})
	x, y := b.origin("bank")
	x, y = x+18, y+5 // on the label
	passed := map[string]bool{}
	for i := range 14 {
		b.run(wheel(x, y, -1, 0))
		if h := b.c.hitAt(x, y); h != nil {
			passed[h.path] = true
			b.now += 7 * time.Second // reading, without moving the pointer
			b.frame()
		}
		if i == 10 {
			b.run(wheel(x, y, 1, 0), wheel(x, y, -0.2, 0)) // back a little, and on
		}
	}
	b.want()
	if len(passed) < 5 || s.Y < 700 {
		t.Fatalf("passed %v, scrolled to %v", passed, s.Y)
	}
}

func TestAHoldLastsUntilThePointerMovesAway(t *testing.T) {
	shift := platform.ModShift
	// start scrolls the bank until a fader lies under the pointer.
	start := func(t *testing.T) (*wheelPage, float64, float64) {
		p := newWheelPage(t)
		x, y := p.center("page/bank/a")
		x += 40 // in the gap; a notch brings the next fader here
		p.run(wheel(x, y, -1, shift))
		if h := p.c.hitAt(x, y); h == nil || p.c.hold == nil || p.c.hold.path != "page/bank" {
			t.Fatalf("no fader under the pointer (%v), or no hold (%+v)", h, p.c.hold)
		}
		return p, x, y
	}
	t.Run("reverse, Shift and other modifiers", func(t *testing.T) {
		p, x, y := start(t)
		// From one position: the bank, the page, and the bank again.
		p.run(wheel(x, y, -1, 0))
		if p.positions() != [3]float64{70, 70, 0} {
			t.Fatalf("plain after Shift: %v", p.positions())
		}
		p.run(wheel(x, y, 1, 0), wheel(x, y, 1, shift), wheel(x, y, -1, shift))
		p.run(wheel(x, y, 1, platform.ModControl), wheel(x, y, -1, platform.ModAlt), wheel(x, y, 1, shift|platform.ModControl))
		if p.positions() != [3]float64{70, 0, 0} || p.c.hold.path != "page/bank" {
			t.Fatalf("reversed: %v, hold %+v", p.positions(), p.c.hold)
		}
		p.want()
	})
	t.Run("a slow drift", func(t *testing.T) {
		p, x, y := start(t)
		p.run(wheel(x, y+3, -1, 0), wheel(x, y+6, 1, 0)) // 6 units from where it began
		p.want()
		p.run(wheel(x, y+6.5, 1, 0))
		if p.want("b=0.51"); p.c.hold != nil {
			t.Fatalf("hold %+v", p.c.hold)
		}
	})
	for name, end := range map[string]func(p *wheelPage, x, y float64){
		"a press": func(p *wheelPage, x, y float64) { p.run(down(x, y-70), up(x, y-70)) },
		"a right press": func(p *wheelPage, x, y float64) {
			p.run(platform.Input{Kind: platform.PointerDown, Button: platform.ButtonRight})
		},
		"focus loss":       func(p *wheelPage, x, y float64) { p.run(platform.Input{Kind: platform.FocusLost}) },
		"the area leaving": func(p *wheelPage, x, y float64) { p.hideBank = true; p.frame(); p.hideBank = false; p.frame() },
	} {
		t.Run(name, func(t *testing.T) {
			p, x, y := start(t)
			end(p, x, y)
			p.run(wheel(x, y, 1, 0))
			p.want("b=0.51")
		})
	}
	t.Run("a notch that moves nothing starts none", func(t *testing.T) {
		p := newWheelPage(t)
		x, y := p.center("page/bank/a")
		p.run(wheel(x+50, y, 1, shift), wheel(x, y, 1, 0))
		p.want("a=0.51")
	})
}

// Scrolled out of sight, the holder stays where it is and still keeps faders
// from the wheel.
func TestAHeldAreaOutOfSightNeitherMovesNorFreesTheWheel(t *testing.T) {
	var page, bank Scroll
	gain := 0.5
	b := newBench(t, func(b *bench, f *Frame) {
		f.Scroll("page", Layout{Height: 200}, &page, func(f *Frame) {
			f.ScrollXY("bank", Layout{Height: 100}, &bank, func(f *Frame) { block(f, 2000, 50) })
			block(f, 10, 60)
			b.fader(f, "g", &gain)
			block(f, 10, 900)
		})
	})
	x, y := b.origin("page")
	x, y = x+18, y+60
	vertical := func(notches float64) platform.Input {
		return platform.Input{Kind: platform.Wheel, X: x, Y: y, Scroll: notches}
	}
	b.run(sideways(x, y, 1), vertical(-1), vertical(-1))
	if h := b.c.hitAt(x, y); !b.area("page/bank").visible.Empty() || h == nil || h.path != "page/g" || bank.X != 70 || page.Y != 140 {
		t.Fatalf("bank %v showing %v, page %v, under the pointer %+v", bank, b.area("page/bank").visible, page, h)
	}
	b.run(sideways(x, y, 1), vertical(-1))
	if b.want(); bank.X != 70 || page.Y != 210 || gain != 0.5 {
		t.Fatalf("out of sight: bank %v page %v fader %v", bank, page, gain)
	}
	b.run(vertical(1), vertical(1), vertical(1))
	b.run(sideways(x, y, 1)) // a frame later, once it shows
	if b.want(); bank.X != 140 || page.Y != 0 {
		t.Fatalf("back in sight: bank %v page %v", bank, page)
	}
}

func TestQueuedNotchesTravelAsFarAsSeparateOnes(t *testing.T) {
	together, apart := newWheelPage(t), newWheelPage(t)
	x, y := apart.center("page/bank/a")
	x += 50
	together.send(wheel(x, y, -1, 0), wheel(x, y, -1.5, 0))
	together.frame()
	apart.run(wheel(x, y, -1, 0))
	apart.run(wheel(x, y, -1.5, 0))
	if together.page.Y != 175 || apart.page != together.page || len(together.queue) != 0 {
		t.Fatalf("together %v, apart %v, %d left", together.page, apart.page, len(together.queue))
	}
}

// nested is a page whose list holds more buttons than it shows, between two
// buttons outside the list.
func nested(t *testing.T) (b *bench, page, list *Scroll) {
	page, list = &Scroll{}, &Scroll{}
	b = newBench(t, func(b *bench, f *Frame) {
		f.Scroll("page", Layout{Height: 120}, page, func(f *Frame) {
			b.button(f, "first", "first")
			block(f, 10, 200)
			f.Scroll("list", Layout{Height: 60}, list, func(f *Frame) {
				for _, k := range []string{"1", "2", "3", "4", "5"} {
					b.button(f, k, k)
				}
			})
			block(f, 10, 200)
			b.button(f, "last", "last")
		})
	})
	return b, page, list
}

func (b *bench) shown(key string) bool {
	b.t.Helper()
	for i := range b.c.hits {
		if h := &b.c.hits[i]; h.path == key {
			return h.visible == h.rect
		}
	}
	b.t.Fatalf("no control %q", key)
	return false
}

func TestTabRevealsThroughNestedAreasByTheLeastMovement(t *testing.T) {
	b, page, list := nested(t)
	b.run(tab())
	if *page != (Scroll{}) || b.c.focus != "page/first" {
		t.Fatalf("a control already in view: page %v focus %q", *page, b.c.focus)
	}
	size := float64(rectOf(t, b.c, "page/first").Dy())
	for i, key := range []string{"1", "2", "3", "4", "5"} {
		b.run(tab())
		if b.c.focus != "page/list/"+key || !b.shown(b.c.focus) {
			t.Fatalf("focus %q, shown %t", b.c.focus, b.shown(b.c.focus))
		}
		if want := max(float64(i+1)*size-60, 0); list.Y != want {
			t.Fatalf("button %s: list %v, want %v", key, list.Y, want)
		}
	}
	if want := size + 200 + 60 - 120; page.Y != want {
		t.Fatalf("page %v, want %v", page.Y, want)
	}
	b.run(tab())
	if b.c.focus != "page/last" || !b.shown("page/last") {
		t.Fatalf("focus %q", b.c.focus)
	}
	b.run(shiftTab())
	if b.c.focus != "page/list/5" || !b.shown("page/list/5") || page.Y != 200+60 { // the button's top, at the list's end
		t.Fatalf("back: focus %q page %v", b.c.focus, page.Y)
	}
	b.run(shiftTab(), shiftTab(), shiftTab(), shiftTab(), shiftTab())
	if b.c.focus != "page/first" || *page != (Scroll{}) || list.Y != 0 {
		t.Fatalf("to the start: focus %q page %v list %v", b.c.focus, *page, *list)
	}
}

func TestAControlTooBigForItsAreaShowsItsStart(t *testing.T) {
	var s Scroll
	gain := 0.5
	b := newBench(t, func(b *bench, f *Frame) {
		f.Scroll("a", Layout{Height: 100}, &s, func(f *Frame) { block(f, 10, 300); b.fader(f, "g", &gain); block(f, 10, 300) })
	})
	b.run(tab())
	if s.Y != 300 {
		t.Fatalf("position %v", s.Y)
	}
}

func TestAKeyForAScrolledAwayControlOnlyBringsItBack(t *testing.T) {
	var s Scroll
	gain, muted := 0.5, false
	b := newBench(t, func(b *bench, f *Frame) {
		f.Scroll("a", Layout{Height: 200}, &s, func(f *Frame) {
			b.fader(f, "g", &gain)
			b.checkbox(f, "m", &muted)
			b.button(f, "go", "go")
			block(f, 10, 600)
		})
	})
	record := NewActionRegistry()
	record.MustRegister("up", "Up", func() { b.commands = append(b.commands, "shortcut up") })
	record.MustRegister("space", "Space", func() { b.commands = append(b.commands, "shortcut space") })
	record.MustRegister("save", "Ctrl+S", func() { b.commands = append(b.commands, "save") })
	b.c.fallback = record
	b.run(focusGained)
	away := func() { t.Helper(); s.Y = 400; b.frame() }

	b.run(tab())
	away()
	arrow := widgetKey(platform.KeyArrowUp, 0)
	b.run(arrow, held(arrow), held(arrow), keyUp(platform.KeyArrowUp))
	if s.Y != 0 {
		t.Fatalf("the fader is at %v", s.Y)
	}
	b.want()
	b.run(arrow, held(arrow))
	b.want("g=0.51", "g=0.52")

	b.commands = nil
	away()
	b.run(ctrl('S')) // a key the fader does not use
	if b.want("save"); s.Y != 400 {
		t.Fatalf("a shortcut scrolled to %v", s.Y)
	}

	for _, want := range []string{"m=true", "go"} {
		b.run(tab())
		away()
		b.commands = nil
		press := widgetKey(platform.KeySpace, 0)
		b.run(press, held(press), keyUp(platform.KeySpace))
		if b.want(); !b.shown(b.c.focus) {
			t.Fatalf("%q still hidden", b.c.focus)
		}
		b.run(press, held(press), keyUp(platform.KeySpace))
		b.want(want)
	}

	// Scrolling an armed control away cancels it, as clipping does.
	b.commands = nil
	b.run(space())
	away()
	b.run(unspace())
	b.want()
}

func TestInputQueuedBehindATabWaitsForTheReveal(t *testing.T) {
	var s Scroll
	b := newBench(t, func(b *bench, f *Frame) {
		f.Scroll("a", Layout{Height: 100}, &s, func(f *Frame) {
			b.button(f, "near", "near")
			block(f, 10, 300)
			b.button(f, "far", "far")
		})
	})
	b.run(tab())
	b.send(tab(), space(), unspace())
	b.settle()
	b.want("far")
	b.commands = nil
	b.run(shiftTab())
	x, y := b.center("a/near")
	before := s
	b.send(tab(), down(x, y), up(x, y)) // a press in the same batch
	b.settle()
	b.frame()
	if b.want("near"); s != before || b.c.focus != "a/near" {
		t.Fatalf("position %v focus %q", s, b.c.focus)
	}
}

func TestShortcutsFromAScrolledAwayControlStartAtTheVisibleRegion(t *testing.T) {
	var s Scroll
	var b *bench
	record := func(name string) *ActionRegistry {
		r := NewActionRegistry()
		r.MustRegister("save", "Ctrl+S", func() { b.commands = append(b.commands, name) })
		return r
	}
	window, outer, inner := record("window"), record("outer"), record("inner")
	b = newBench(t, func(b *bench, f *Frame) {
		f.ActionRegion("outer", Layout{Height: 150}, outer, func(f *Frame) {
			f.Scroll("a", Layout{}, &s, func(f *Frame) {
				f.ActionRegion("inner", Layout{Height: 120}, inner, func(f *Frame) { b.button(f, "go", "go") })
				block(f, 10, 400)
			})
		})
	})
	b.c.fallback = window
	b.run(focusGained, tab(), ctrl('S'))
	b.want("inner")
	s.Y = 60 // the button is out of view, and some of its region is not
	b.frame()
	if b.run(ctrl('S')); b.shown("outer/a/inner/go") || b.c.focus != "outer/a/inner/go" {
		t.Fatalf("focus %q", b.c.focus)
	}
	b.want("inner", "inner")
	s.Y = 200
	b.frame()
	b.run(ctrl('S'))
	b.want("inner", "inner", "outer")
	s.Y = 0
	b.frame()
	b.run(ctrl('S'))
	b.want("inner", "inner", "outer", "inner")
	if s.Y != 0 || b.c.focus != "outer/a/inner/go" {
		t.Fatalf("position %v focus %q", s, b.c.focus)
	}
}

// Entering a region from its background reaches controls that scrolling hides.
func TestTabEntersARegionThroughItsScrollArea(t *testing.T) {
	var s Scroll
	b := newBench(t, func(b *bench, f *Frame) {
		f.ActionRegion("r", Layout{Padding: 20, Height: 160}, NewActionRegistry(), func(f *Frame) {
			f.Scroll("a", Layout{}, &s, func(f *Frame) { block(f, 10, 300); b.button(f, "go", "go") })
		})
	})
	b.run(down(20, 20), up(20, 20), tab())
	if b.c.focus != "r/a/go" || !b.shown("r/a/go") {
		t.Fatalf("focus %q", b.c.focus)
	}
}
