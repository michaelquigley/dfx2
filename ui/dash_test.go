package ui

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// dashBench is a window holding one dash that fills the root, so the window is
// the dash plus the root's padding. Each part records its name when drawn and
// holds a size debugger.
type dashBench struct {
	*bench
	m     *DashManager
	now   time.Duration
	drawn []string
	extra func(f *Frame) // recorded before the dash
}

func newDashBench(t *testing.T, width, height int, m *DashManager) *dashBench {
	t.Helper()
	d := &dashBench{m: m}
	d.bench = &bench{t: t, width: width + 2*padding, height: height + 2*padding, scale: 1}
	d.c = testContent(t, func(f *Frame) {
		d.drawn = nil
		if d.extra != nil {
			d.extra(f)
		}
		f.Dash("dash", Layout{Flex: 1}, m, d.views())
	})
	d.at(0)
	return d
}

func (d *dashBench) views() DashViews {
	part := func(name string) func(*Frame) {
		return func(f *Frame) {
			d.drawn = append(d.drawn, name)
			on := true
			d.checkbox(f, "box", &on)
			f.SizeDebugger(true)
		}
	}
	return DashViews{Left: part("left"), Right: part("right"), Top: part("top"), Bottom: part("bottom"), Center: part("center")}
}

// at renders a frame at a time since the epoch and reports its animation request.
func (d *dashBench) at(now time.Duration) bool {
	d.t.Helper()
	d.now = now
	req := request(now, d.width, d.height, d.scale)
	req.Input, d.queue = d.queue, nil
	r := frame(d.t, d.c, req)
	if r.Consumed != len(req.Input) {
		d.queue = req.Input[r.Consumed:]
	}
	if r.ReleaseCapture {
		d.released++
	}
	return r.Animate
}

func (d *dashBench) run(inputs ...platform.Input) {
	d.t.Helper()
	d.send(inputs...)
	for d.at(d.now); len(d.queue) > 0; {
		d.at(d.now)
	}
}

func (d *dashBench) resize(width, height int) {
	d.t.Helper()
	d.width, d.height = width+2*padding, height+2*padding
	d.at(d.now)
}

func (d *dashBench) region(path string) *regionHit {
	for i := range d.c.regions {
		if d.c.regions[i].path == path {
			return &d.c.regions[i]
		}
	}
	return nil
}

// extents lists part sizes along one axis in logical units, 0 for an absent part.
func (d *dashBench) extents(a axis, parts ...string) []int {
	out := make([]int, len(parts))
	for i, p := range parts {
		if r := d.region("dash/" + p); r != nil {
			out[i] = r.rect.Dx()
			if a == axisY {
				out[i] = r.rect.Dy()
			}
		}
	}
	return out
}

func (d *dashBench) wantExtents(what string, a axis, parts []string, want ...int) {
	d.t.Helper()
	if got := d.extents(a, parts...); !slices.Equal(got, want) {
		d.t.Fatalf("%s: %v %v, want %v", what, parts, got, want)
	}
}

// grip is a panel's gutter center in logical units.
func (d *dashBench) grip(edge string) (float64, float64) {
	d.t.Helper()
	for _, g := range d.c.gutters {
		if g.path == "dash/"+edge {
			return float64(g.visible.Min.X+g.visible.Max.X) / 2 / d.scale, float64(g.visible.Min.Y+g.visible.Max.Y) / 2 / d.scale
		}
	}
	d.t.Fatalf("no live gutter %q in %+v", edge, d.c.gutters)
	return 0, 0
}

var (
	across = []string{"left", "center", "right"}
	upDown = []string{"top", "center", "bottom"}
)

func sidePanels() (left, right *Dash) {
	return &Dash{Visible: true, Size: 300, MinSize: 120}, &Dash{Visible: true, Size: 250, MinSize: 120}
}

func TestDashPanelsGiveWayInOrderAndReturnToTheirPreferences(t *testing.T) {
	for _, precedence := range []DashPrecedence{HorizontalPrecedence, VerticalPrecedence} {
		left, right := sidePanels()
		top, bottom := &Dash{Visible: true, Size: 200, MinSize: 80}, &Dash{Visible: true, Size: 150, MinSize: 80}
		d := newDashBench(t, 1000, 600, &DashManager{Left: left, Right: right, Top: top, Bottom: bottom, Precedence: precedence})
		// Each axis solves alone, so precedence changes neither table.
		widths := [][4]int{{1000, 300, 438, 250}, {642, 300, 80, 250}, {600, 300, 80, 208}, {512, 300, 80, 120},
			{450, 238, 80, 120}, {332, 120, 80, 120}, {252, 120, 0, 120}, {200, 120, 0, 120}}
		heights := [][4]int{{600, 200, 238, 150}, {442, 200, 80, 150}, {372, 200, 80, 80}, {252, 80, 80, 80}, {172, 80, 0, 80}, {100, 80, 0, 80}}
		back := slices.Clone(widths)
		slices.Reverse(back)
		for _, w := range append(widths, back...) {
			d.resize(w[0], 600)
			d.wantExtents(fmt.Sprintf("width %d", w[0]), axisX, across, w[1:]...)
		}
		for _, h := range heights {
			d.resize(1000, h[0])
			d.wantExtents(fmt.Sprintf("height %d", h[0]), axisY, upDown, h[1:]...)
		}
		if left.Size != 300 || right.Size != 250 || top.Size != 200 || bottom.Size != 150 {
			t.Fatal("a lack of room rewrote a preference")
		}

		// Overflow clips at the trailing edge; a wholly clipped panel is still drawn.
		d.resize(200, 600)
		if r := d.region("dash/right"); r.visible.Dx() != 68 || r.rect.Dx() != 120 {
			t.Fatalf("clipped right %+v", r)
		}
		d.resize(130, 600)
		if r := d.region("dash/right"); !r.visible.Empty() || !slices.Contains(d.drawn, "right") {
			t.Fatalf("right %+v, drawn %v", r, d.drawn)
		}

		// Precedence gives one pair the corners.
		d.resize(1000, 600)
		want := map[string]image.Rectangle{"left": image.Rect(0, 206, 300, 444), "right": image.Rect(750, 206, 1000, 444),
			"top": image.Rect(0, 0, 1000, 200), "bottom": image.Rect(0, 450, 1000, 600), "center": image.Rect(306, 206, 744, 444)}
		if precedence == VerticalPrecedence {
			want["left"], want["right"] = image.Rect(0, 0, 300, 600), image.Rect(750, 0, 1000, 600)
			want["top"], want["bottom"] = image.Rect(306, 0, 744, 200), image.Rect(306, 450, 744, 600)
		}
		for part, r := range want {
			if got := d.region("dash/" + part).rect.Sub(image.Pt(padding, padding)); got != r {
				t.Errorf("precedence %d: %s at %v, want %v", precedence, part, got, r)
			}
		}
	}
}

func TestDashLayoutAtScaleAndWithoutRoomToFill(t *testing.T) {
	for _, scale := range []float64{1.25, 1.5, 2} {
		for width := 700; width < 720; width++ {
			left, right := sidePanels()
			left.Size, right.Size = 101, 77.3
			right.MinSize = 41
			d := newDashBench(t, 500, 300, &DashManager{Left: left, Right: right})
			d.scale, d.width, d.height = scale, width, 500
			d.at(0)
			sum := 2 * int(math.Round(padding*scale))
			for _, g := range d.c.gutters {
				sum += g.rect.Dx()
			}
			for _, w := range d.extents(axisX, across...) {
				sum += w
			}
			if sum != width {
				t.Fatalf("scale %v: parts cover %d of %d pixels", scale, sum, width)
			}
		}
	}

	// Below its minimum a panel shows at the minimum, above its maximum at the
	// maximum, and a missing minimum is 40 unless the maximum is smaller.
	m := &DashManager{Left: &Dash{Visible: true, Size: 10}, Right: &Dash{Visible: true, Size: 90, MaxSize: 30},
		Top: &Dash{Size: 100}, Bottom: &Dash{Visible: true, Size: 60}}
	d := newDashBench(t, 500, 300, m)
	d.wantExtents("limits", axisX, across, 40, 500-40-30-12, 30)
	d.wantExtents("a hidden panel takes no gutter", axisY, upDown, 0, 300-60-6, 60)

	// With no room offered, a dash measures its panels, MinCenter and gutters.
	var r image.Rectangle
	c := testContent(t, func(f *Frame) {
		f.Row(Layout{}, func(f *Frame) {
			f.Dash("dash", Layout{Padding: 5}, m, d.views())
		})
	})
	frame(t, c, request(0, 900, 900, 1))
	for _, rg := range c.regions {
		r = r.Union(rg.rect)
	}
	if r.Dx() != 40+6+80+6+30 {
		t.Fatalf("unbounded width %d", r.Dx())
	}
}

func TestInvalidDashesPanic(t *testing.T) {
	expect := func(name, message string, m *DashManager, key string) {
		t.Helper()
		defer func() {
			if p := recover(); p == nil || !strings.Contains(fmt.Sprint(p), message) {
				t.Errorf("%s: panic %v, want %q", name, p, message)
			}
		}()
		c := testContent(t, func(f *Frame) {
			f.Label("once")
			f.Scope("used", func(*Frame) {})
			f.Dash(key, Layout{}, m, DashViews{})
		})
		_, _ = c.Frame(request(0, 100, 100, 1))
	}
	ok := &DashManager{}
	expect("empty key", "non-empty key", ok, "")
	expect("duplicate key", "duplicate key", ok, "used")
	expect("nil manager", "requires a DashManager", nil, "dash")
	expect("precedence", "precedence 2", &DashManager{Precedence: 2}, "dash")
	expect("center", "MinCenter", &DashManager{MinCenter: math.NaN()}, "dash")
	expect("size", "left Size", &DashManager{Left: &Dash{Size: -1}}, "dash")
	expect("minimum", "top MinSize", &DashManager{Top: &Dash{MinSize: math.Inf(1)}}, "dash")
	expect("maximum", "bottom MaxSize", &DashManager{Bottom: &Dash{MaxSize: -2}}, "dash")
	expect("bounds", "right MinSize 5 exceeds MaxSize 4", &DashManager{Right: &Dash{MinSize: 5, MaxSize: 4}}, "dash")
}

func TestResizeAnchorsAtTheSizeShownAndWritesOnlyChanges(t *testing.T) {
	left, right := sidePanels()
	right.Visible = false
	d := newDashBench(t, 286, 400, &DashManager{Left: left, Right: right}) // room for a left of 200
	d.extra = func(f *Frame) { f.Label(fmt.Sprintf("left %g", left.Size)) }
	d.at(0)
	d.wantExtents("constrained", axisX, across, 200, 80, 0)
	x, y := d.grip("left")

	d.run(down(x, y), up(x, y))
	if left.Size != 300 || d.released != 0 || d.c.capture != "" {
		t.Fatalf("a click wrote %g", left.Size)
	}
	// Pushing against a stop keeps the preference; the release repeats the
	// last position and writes nothing more.
	d.run(down(x, y), motion(x+50, y), up(x+50, y))
	if left.Size != 300 {
		t.Fatalf("a push against the center wrote %g", left.Size)
	}
	d.run(down(x, y), motion(x-10, y))
	if left.Size != 190 || d.c.last.items[0].name != "left 190" {
		t.Fatalf("drag in 10: size %g, view %q", left.Size, d.c.last.items[0].name)
	}
	left.Size = 170 // the application's edit yields to the next motion
	d.run(motion(x-10, y+5))
	if left.Size != 190 {
		t.Fatalf("after an application write: %g", left.Size)
	}
	d.run(motion(x-500, y), up(x-500, y))
	if left.Size != 120 {
		t.Fatalf("minimum: %g", left.Size)
	}

	// At the fixed 200 ceiling, an application write of 180 also yields.
	left.Size = 300
	d.at(0)
	d.run(down(x, y), motion(x+20, y))
	left.Size = 180
	d.run(motion(x+20, y))
	if left.Size != 200 {
		t.Fatalf("at the ceiling after an application write: %g", left.Size)
	}
	d.run(up(x+20, y))
}

func TestAReleaseAloneCarriesTheReturn(t *testing.T) {
	left, right := sidePanels()
	d := newDashBench(t, 600, 400, &DashManager{Left: left, Right: right})
	x, y := d.grip("left")
	d.run(down(x, y), motion(x-10, y))
	d.wantExtents("in 10", axisX, across, 290, 80, 218)
	d.run(up(x, y))
	d.wantExtents("reversed", axisX, across, 300, 80, 208)
	if left.Size != 300 || right.Size != 250 {
		t.Fatalf("sizes %g %g", left.Size, right.Size)
	}
}

func TestEveryGutterGrowsItsPanelTowardTheCenter(t *testing.T) {
	m := &DashManager{Left: &Dash{Visible: true, Size: 100}, Right: &Dash{Visible: true, Size: 100, MaxSize: 130},
		Top: &Dash{Visible: true, Size: 100}, Bottom: &Dash{Visible: true, Size: 100}}
	d := newDashBench(t, 600, 600, m)
	for _, e := range []struct {
		edge   string
		panel  *Dash
		dx, dy float64
		want   float64
	}{{"left", m.Left, 1, 0, 120}, {"right", m.Right, -1, 0, 120}, {"top", m.Top, 0, 1, 120}, {"bottom", m.Bottom, 0, -1, 120}} {
		x, y := d.grip(e.edge)
		d.run(down(x, y), motion(x+20*e.dx, y+20*e.dy), up(x+20*e.dx, y+20*e.dy))
		if e.panel.Size != e.want {
			t.Errorf("%s: %g, want %g", e.edge, e.panel.Size, e.want)
		}
	}
	x, y := d.grip("right")
	d.run(down(x, y), up(x-100, y))
	if m.Right.Size != 130 {
		t.Errorf("maximum: %g", m.Right.Size)
	}
	// The allowance is the center's room at the press: 600-120-130-12-80.
	x, y = d.grip("left")
	d.run(down(x, y), up(x+600, y))
	if m.Left.Size != 120+258 {
		t.Errorf("allowance: %g", m.Left.Size)
	}
}

func TestResizeKeepsFractionalLimitsAndPreferencesAtScale(t *testing.T) {
	left := &Dash{Visible: true, Size: 300, MaxSize: 250}
	d := newDashBench(t, 600, 300, &DashManager{Left: left})
	d.scale, d.width = 1.25, 1000
	d.at(0)
	x, y := d.grip("left")
	if d.extents(axisX, "left")[0] != 313 { // 312.5 rounded
		t.Fatal(d.extents(axisX, "left"))
	}
	d.run(down(x, y), motion(x+20, y), up(x+20, y))
	if left.Size != 300 {
		t.Fatalf("a push against the maximum wrote %g", left.Size)
	}
	left.Size = 200
	d.at(0)
	x, y = d.grip("left")
	d.run(down(x, y), up(x-25/1.25, y)) // 25 physical pixels
	if left.Size != 180 {
		t.Fatalf("input is logical already: %g", left.Size)
	}
	left.MinSize = 99.5
	d.at(0)
	x, y = d.grip("left")
	d.run(down(x, y), motion(x-200, y))
	if left.Size != 99.5 {
		t.Fatalf("fractional minimum: %g", left.Size)
	}
	d.run(up(x, y))
	if left.Size != 180 {
		t.Fatalf("the anchor is exact: %g", left.Size)
	}
	// A clipped panel anchors at its solved size, not what shows of it.
	l, r := sidePanels()
	c := newDashBench(t, 200, 300, &DashManager{Left: l, Right: r})
	x, y = c.grip("right")
	c.resize(200, 300)
	c.run(down(x, y), motion(x-1, y))
	if r.Size != 250 {
		t.Fatalf("no room to grow, but wrote %g", r.Size)
	}
}

func TestOnlyLiveGuttersResizeAndPressesKeepFocus(t *testing.T) {
	left, right := sidePanels()
	right.Fixed = true
	m := &DashManager{Left: left, Right: right}
	d := &dashBench{m: m, bench: &bench{t: t, width: 1000, height: 400, scale: 1}}
	d.c = testContent(t, func(f *Frame) {
		f.ActionRegion("wrap", Layout{Flex: 1}, nil, func(f *Frame) {
			f.Dash("dash", Layout{Flex: 1}, m, d.views())
		})
	})
	d.at(0)
	if len(d.c.gutters) != 1 || d.c.gutters[0].path != "wrap/dash/left" {
		t.Fatalf("live gutters %+v", d.c.gutters)
	}
	g := d.c.gutters[0].rect
	x, y := float64(g.Min.X+3), float64(g.Min.Y+30)
	d.run(tab(), down(x, y), motion(x-20, y))
	if left.Size != 280 || d.c.focus != "wrap/dash/left/box" || d.c.regionFocus != "" {
		t.Fatalf("size %g, focus %q, region %q", left.Size, d.c.focus, d.c.regionFocus)
	}
	d.run(up(x-20, y))
	// The fixed panel's gutter is spacing of the wrapping region.
	fixed := d.region("wrap/dash/right").rect.Min
	d.run(down(float64(fixed.X-3), y), motion(float64(fixed.X-50), y), up(float64(fixed.X-50), y))
	if right.Size != 250 || d.c.regionFocus != "wrap" {
		t.Fatalf("fixed: size %g, region %q", right.Size, d.c.regionFocus)
	}
}

func TestADragIsCanceledWithoutAnotherWrite(t *testing.T) {
	left, right := sidePanels()
	m := &DashManager{Left: left, Right: right}
	for name, cancel := range map[string]func(*dashBench){
		"focus loss":   func(d *dashBench) { d.run(platform.Input{Kind: platform.FocusLost}) },
		"capture loss": func(d *dashBench) { d.run(platform.Input{Kind: platform.CaptureLost}) },
		"tab":          func(d *dashBench) { d.run(tab()) },
		"hiding":       func(d *dashBench) { left.Visible = false; d.at(0) },
		"fixing":       func(d *dashBench) { left.Fixed = true; d.at(0) },
		"absence":      func(d *dashBench) { m.Left = nil; d.at(0) },
	} {
		left.Size, left.Visible, left.Fixed, m.Left = 300, true, false, left
		d := newDashBench(t, 1000, 400, m)
		x, y := d.grip("left")
		d.run(down(x, y), motion(x-10, y))
		cancel(d)
		d.run(motion(x-90, y), up(x-90, y))
		if left.Size != 290 || d.released != 1 || d.c.resize != nil || d.c.capture != "" {
			t.Errorf("%s: size %g, %d releases, capture %q", name, left.Size, d.released, d.c.capture)
		}
	}
}

func TestReplacingAPanelEndsItsDragButKeepsTheEdge(t *testing.T) {
	left, right := sidePanels()
	m := &DashManager{Left: left, Right: right}
	d := newDashBench(t, 1000, 400, m)
	x, y := d.grip("left")
	d.run(tab()) // focus left's checkbox
	d.run(down(x, y), motion(x-10, y))
	m.Left = &Dash{Visible: true, Size: 400, MinSize: 350}
	// The swap is the application's; motion already queued is still the old panel's.
	d.run(motion(x-20, y))
	d.run(motion(x-30, y), up(x-30, y))
	if left.Size != 280 || m.Left.Size != 400 || d.released != 1 || d.c.capture != "" {
		t.Fatalf("old %g, new %g, %d releases, capture %q", left.Size, m.Left.Size, d.released, d.c.capture)
	}
	if d.c.focus != "dash/left/box" {
		t.Fatalf("focus %q", d.c.focus)
	}
	x, y = d.grip("left")
	d.run(down(x, y), up(x-20, y))
	if m.Left.Size != 380 {
		t.Fatalf("the new panel does not drag: %g", m.Left.Size)
	}
}

func TestAShrinkingWindowKeepsTheDragAndItsAllowance(t *testing.T) {
	left, right := sidePanels()
	d := newDashBench(t, 700, 400, &DashManager{Left: left, Right: right})
	x, y := d.grip("right") // spare room 58
	d.run(down(x, y), motion(x+10, y))
	d.resize(100, 400) // the gutter is clipped out of sight
	if len(cursorZones(d.c.gutters)) != 0 || right.Size != 240 {
		t.Fatalf("zones %v, size %g", cursorZones(d.c.gutters), right.Size)
	}
	d.run(motion(x-500, y), up(x-500, y))
	if right.Size != 250+58 || d.released != 0 {
		t.Fatalf("size %g, %d releases", right.Size, d.released)
	}
}

func TestVisibilityMovesForATenthOfASecondFromWhenItIsSeen(t *testing.T) {
	left, right := sidePanels()
	right.Visible = false
	d := newDashBench(t, 600, 400, &DashManager{Left: left, Right: right})
	const ms = time.Millisecond
	// right's face and gutter are drawn without its region, so measure what is
	// left of the center.
	check := func(at time.Duration, animate bool, leftWidth, center int) {
		t.Helper()
		if got := d.at(at); got != animate {
			t.Errorf("%v: animate %t", at, got)
		}
		d.wantExtents(fmt.Sprint(at), axisX, []string{"left", "center"}, leftWidth, center)
	}
	check(0, false, 300, 294) // no transition on first appearance

	// After ten idle seconds, time still starts now. Right takes the center's
	// room and then gives way to 208; Left never moves.
	start := 10 * time.Second
	right.Visible = true
	check(start, true, 300, 294)
	check(start+50*ms, true, 300, 294-3-125)
	check(start+90*ms, true, 300, 80)
	if slices.Contains(d.drawn, "right") || d.region("dash/right") != nil || len(d.c.gutters) != 1 {
		t.Fatalf("a moving panel is live: drawn %v", d.drawn)
	}
	check(start+100*ms, false, 300, 80)
	d.wantExtents("settled", axisX, across, 300, 80, 208)
	if !slices.Contains(d.drawn, "right") || right.Size != 250 {
		t.Fatalf("settled: drawn %v, size %g", d.drawn, right.Size)
	}

	// Hiding stops the draw function at once; a reversal starts from where it is.
	d.resize(1000, 400)
	start = 20 * time.Second
	right.Visible = false
	check(start, true, 300, 438)
	if slices.Contains(d.drawn, "right") {
		t.Fatal("drawn while hiding")
	}
	check(start+50*ms, true, 300, 1000-300-6-3-125)
	right.Visible = true
	check(start+60*ms, true, 300, 1000-300-6-2-100) // 0.4 shown, then back over 100 ms
	check(start+110*ms, true, 300, 1000-300-6-4-175)
	check(start+160*ms, false, 300, 438)
	right.Visible = false
	check(30*time.Second, true, 300, 438)
	check(31*time.Second, false, 300, 694) // as after a spell without frames
}

func TestShortcutsDefaultToTheFirstDashsCenter(t *testing.T) {
	var log []string
	actions := func(name string, keys ...string) *ActionRegistry {
		r := NewActionRegistry()
		for _, k := range keys {
			r.MustRegister(k, k, func() { log = append(log, name+" "+k) })
		}
		return r
	}
	left, right := sidePanels()
	left.Actions, right.Actions = actions("left", "Ctrl+A"), actions("right", "Ctrl+A")
	if err := left.Actions.RegisterAction(Action{ID: "off", Keys: "Ctrl+D", Handler: func() { log = append(log, "left off") },
		Enabled: func() bool { return false }}); err != nil {
		t.Fatal(err)
	}
	m := &DashManager{Left: left, Right: right, CenterActions: actions("center", "Ctrl+A", "Ctrl+B", "Ctrl+D")}
	second := &DashManager{CenterActions: actions("second", "Ctrl+A")}
	d := newDashBench(t, 1000, 400, m)
	d.extra = func(f *Frame) {
		f.Button("outside", "outside")
	}
	views := d.views()
	d.c.draw = func(f *Frame) {
		d.drawn = nil
		d.extra(f)
		f.ActionRegion("wrap", Layout{Flex: 1}, actions("wrap", "Ctrl+A", "Ctrl+B", "Ctrl+D", "Ctrl+W"), func(f *Frame) {
			f.Dash("dash", Layout{Flex: 1}, m, views)
		})
		f.Dash("second", Layout{Height: 60}, second, DashViews{})
	}
	d.c.fallback = actions("window", "Ctrl+A", "Ctrl+B", "Ctrl+Q")
	d.run(focusGained)
	expect := func(what string, want ...string) {
		t.Helper()
		log = nil
		d.run(ctrl('A'), ctrl('B'), ctrl('D'), ctrl('W'), ctrl('Q'))
		if !slices.Equal(log, want) {
			t.Fatalf("%s: %q, want %q", what, log, want)
		}
	}
	outlined := func(path string) bool {
		route := d.c.route(d.c.hits, d.c.regions)
		return len(route) > 0 && d.c.regions[route[0]].path == path
	}
	center := []string{"center Ctrl+A", "center Ctrl+B", "center Ctrl+D", "wrap Ctrl+W", "window Ctrl+Q"}
	click := func(path string) {
		r := d.region(path).rect
		d.run(down(float64(r.Max.X-2), float64(r.Min.Y+2)), up(0, 0))
	}
	expect("nothing focused", center...)
	if !outlined("wrap/dash/center") {
		t.Fatal("the default center is not outlined")
	}
	// The default is not focus: Tab starts at the window's first control.
	d.run(tab())
	if d.c.focus != "outside" {
		t.Fatalf("initial Tab focused %q", d.c.focus)
	}
	expect("focus outside every region", center...)

	click("wrap/dash/left")
	inLeft := []string{"left Ctrl+A", "wrap Ctrl+B", "wrap Ctrl+D", "wrap Ctrl+W", "window Ctrl+Q"}
	expect("left focused", inLeft...) // never the center, for an unbound or a disabled chord
	m.Precedence = VerticalPrecedence
	expect("after a precedence switch", inLeft...)
	m.Precedence = HorizontalPrecedence

	// Right clipped out of sight leaves routing, and has focus again on return.
	// By then the center has no width either.
	click("wrap/dash/right")
	d.width = 120 + 2*padding
	d.at(0)
	expect("right clipped out", "window Ctrl+A", "window Ctrl+B", "window Ctrl+Q")
	d.width = 1000 + 2*padding
	d.at(0)
	if !outlined("wrap/dash/right") {
		t.Fatal("right lost focus while clipped")
	}
	right.Visible = false
	d.at(d.now)
	expect("right hiding", center...)
	right.Visible = true
	d.at(d.now + time.Second)
	d.at(d.now + time.Second)
	if !outlined("wrap/dash/center") {
		t.Fatal("showing a panel focused it")
	}

	// With the first center squeezed to nothing, no other dash stands in.
	d.width = 260 + 2*padding
	m.MinCenter = 1
	left.MinSize, right.MinSize = 130, 130
	d.at(d.now)
	expect("no visible center", "window Ctrl+A", "window Ctrl+B", "window Ctrl+Q")
}

func TestTabFollowsThePrecedencesReadingOrder(t *testing.T) {
	panel := func() *Dash { return &Dash{Visible: true, Size: 100} }
	m := &DashManager{Left: panel(), Right: panel(), Top: panel(), Bottom: panel()}
	d := newDashBench(t, 600, 600, m)
	for precedence, want := range map[DashPrecedence][]string{
		HorizontalPrecedence: {"top", "left", "center", "right", "bottom"},
		VerticalPrecedence:   {"left", "top", "center", "bottom", "right"},
	} {
		m.Precedence = precedence
		d.c.focus = ""
		d.at(0)
		var got []string
		for range want {
			d.run(tab())
			got = append(got, strings.Split(d.c.focus, "/")[1])
		}
		if !slices.Equal(got, want) || !slices.Equal(d.drawn, want) {
			t.Errorf("precedence %d: tab %v, drawn %v", precedence, got, d.drawn)
		}
	}
}

func TestSizeDebuggerFillsAndLabelsItsLogicalSize(t *testing.T) {
	c := testContent(t, func(f *Frame) {
		f.Row(Layout{Flex: 1, Gap: 10}, func(f *Frame) {
			f.Column(Layout{Width: 100}, func(f *Frame) { f.SizeDebugger(true) })
			f.SizeDebugger(true)
		})
		f.Column(Layout{}, func(f *Frame) { f.SizeDebugger(true) })
		f.Row(Layout{}, func(f *Frame) {
			f.Column(Layout{}, func(f *Frame) { f.SizeDebugger(false) })
		})
	})
	frame(t, c, request(0, 2*632, 2*452, 2))
	want := []struct {
		name string
		size image.Point
	}{{"( x: 100, y: 240 )", image.Pt(200, 480)}, {"( x: 490, y: 240 )", image.Pt(980, 480)},
		{"( x: 600, y: 80 )", image.Pt(1200, 160)}, {"", image.Pt(240, 160)}}
	for i, w := range want {
		if it, r := c.last.items[i], c.last.rects[i]; it.name != w.name || r.Size() != w.size {
			t.Errorf("debugger %d: %q %v, want %q %v", i, it.name, r.Size(), w.name, w.size)
		}
	}
}

func TestCursorZonesAreTheReachableGutters(t *testing.T) {
	left, right := sidePanels()
	top := &Dash{Visible: true, Size: 60, Fixed: true}
	bottom := &Dash{Visible: true, Size: 60}
	d := newDashBench(t, 1000, 400, &DashManager{Left: left, Right: right, Top: top, Bottom: bottom})
	zones := func() []platform.CursorZone {
		t.Helper()
		r := frame(t, d.c, request(d.now, d.width, d.height, 1))
		return r.CursorZones
	}
	at := func(x0, y0, x1, y1 int, c platform.Cursor) platform.CursorZone {
		return platform.CursorZone{Rect: image.Rect(x0, y0, x1, y1).Add(image.Pt(padding, padding)), Cursor: c}
	}
	want := []platform.CursorZone{at(300, 66, 306, 334, platform.CursorResizeHorizontal),
		at(744, 66, 750, 334, platform.CursorResizeHorizontal), at(0, 334, 1000, 340, platform.CursorResizeVertical)}
	if got := zones(); !slices.Equal(got, want) {
		t.Fatalf("zones %v, want %v", got, want)
	}
	left.Visible = false
	d.now = time.Second
	if got := zones(); len(got) != 2 {
		t.Fatalf("a moving panel's gutter has a zone: %v", got)
	}
	left.Visible = true
	zones()
	d.now += time.Second
	d.width = 124 + 2*padding // cuts left's gutter, and clips right's away
	if got := zones(); len(got) != 2 || got[0].Rect.Dx() != 4 {
		t.Fatalf("clipped zones %v", got)
	}
}
