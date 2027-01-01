package ui

import (
	"context"
	"fmt"
	"image"
	"math"

	"github.com/michaelquigley/dfx2/internal/appcore"
	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/render"
	"github.com/michaelquigley/dfx2/internal/text"
	"github.com/michaelquigley/dfx2/internal/text/gotext"
)

// Logical metrics of the root column, which keeps the placement views had
// before containers existed.
const (
	padding   = 16.0
	gap       = 10.0
	peakWidth = 2.0
)

var (
	background    = render.RGB(0x1e, 0x1f, 0x24)
	foreground    = render.RGB(0xe8, 0xe6, 0xe3)
	track         = render.Mix(background, foreground, 0.12)
	accent        = render.RGB(0x4f, 0xa3, 0xf7)
	idleFocus     = render.Mix(background, accent, 0.45) // focus in a window without native focus
	buttonFace    = render.Mix(background, foreground, 0.16)
	faderBorder   = render.Mix(background, foreground, 0.18) // dfx's handle: a border just above its track-colored body
	faderPressed  = render.Mix(background, accent, 0.35)
	sliderFace    = render.Mix(buttonFace, accent, 0.55) // the thumb: muted blue
	sliderGrabbed = render.Mix(buttonFace, accent, 0.85)
	buttonPressed = render.Mix(background, accent, 0.55)
	regionFace    = render.Mix(background, foreground, 0.05) // an action region's panel
	debuggerLine  = idleFocus                                // a size debugger's outline and diagonals
	meterZones    = []struct {
		to    float64
		color render.Color
	}{{0.7, render.RGB(0x4c, 0xaf, 0x50)}, {0.9, render.RGB(0xff, 0xb3, 0x00)}, {1, render.RGB(0xe5, 0x39, 0x35)}}
)

// content is one window's UI state, owned by the UI thread: retained meter and
// control state by scope path, the gesture and focus in progress, the last
// completed hit layout, the per-window text caches and the reusable CPU frame.
type content struct {
	draw     func(*Frame)
	meters   map[string]*meterState
	controls map[string]*control
	engine   func() (text.Engine, error)
	budget   text.Budget
	text     *text.System
	canvas   render.Canvas
	last     *scene // most recent frame metadata, without text buffers, for tests
	frames   int    // view evaluations

	capture, focus, spaceHeld string    // control paths
	activated                 string    // the button activation awaiting the view, at most one
	grab                      faderGrab // the fader or slider drag in progress, while capture names one
	deferredWheel             *deferredWheel
	deferredSlide             *slidePress
	resize                    *dashResize // the gutter drag in progress, while capture names a gutter
	spaceDown                 bool        // Space is held, whether or not it armed a control
	active                    bool        // the window has native focus
	releaseCapture            bool        // this frame ended a gesture without a button-up edge
	hits                      []hit       // the last completed layout's controls, in recorded order
	hitScale                  float64
	gutters                   []gutterHit                    // likewise its draggable dash gutters
	edges                     map[string]*edgeState          // dash panels' visibility transitions, by path
	scrolls                   []scrollHit                    // likewise its scroll areas, parents first
	fields                    []fieldHit                     // its text fields
	trees                     []treeHit                      // and its trees
	graphs                    []graphHit                     // and its node canvases
	graph                     *graphGesture                  // the press on a node canvas in progress, while capture names the canvas
	held                      *graphHold                     // the last press on a control inside a node, which counts while capture names the control
	request                   *graphRequest                  // what a node canvas's input asked of the view
	scopes                    map[graphScope]*graphScopeName // the key scopes of the nodes that have controls
	scoped                    int                            // numbers them
	waiting                   bool                           // the next event needs a node canvas layout this frame supplies
	bar                       *barDrag                       // the scrollbar drag in progress, while capture names its area
	hold                      *wheelHold                     // the area or node canvas the wheel stays with
	reveal                    string                         // a control that input asked to bring into view, at the end of this frame
	spent                     platform.Key                   // a key that only revealed: its repeats do nothing until a fresh press
	presses                   [2]rowPress                    // the last two left presses, for a double-click; empty outside trees
	deferredPress             *rowPress                      // a press on a tree's row that waits for the view
	drop                      *dropdown                      // the combo list that is open, and so owns input
	target                    uint64                         // names the focus and draft a composition belongs to; a press, a Tab and a new draft each change it
	paste                     *pendingPaste
	pastes                    uint64 // numbers clipboard reads
	skip                      int    // lent events, after those advance took, that a canceled paste discards
	scrolling                 bool   // a selection drag has further to scroll
	reread                    bool   // a text draft or graph edits were reported, and the view shows what the application kept before more input
	failed                    error  // shaping text for input failed
	clipboard                 clipboard
	pointer                   [2]float64 // the last position input gave, in logical units; an open list lights the row there

	// Actions: the window's registry, the last completed layout's regions in
	// recorded order (parents first), the region whose background has focus,
	// whether this frame ran a handler, and the window's lifetime, checked
	// after one.
	menuBar     *MenuBar
	menu        *menuState   // the menus while they own input; never with drop
	headings    []headingHit // the bar's, in the last completed layout
	spaceText   bool         // Space went to a menu: text from its hold is dropped until it is released
	fallback    *ActionRegistry
	regions     []regionHit
	regionFocus string
	invoked     bool // a handler ran, a tree changed, a combo opened or committed, a menu changed, or a node canvas zoomed or has a request: the view goes next
	window      context.Context
}

func newContent(draw func(*Frame)) *content {
	return &content{draw: draw, meters: make(map[string]*meterState), controls: make(map[string]*control), scopes: make(map[graphScope]*graphScopeName),
		edges: make(map[string]*edgeState), budget: text.DefaultBudget, target: 1,
		clipboard: clipboard{write: func(string) bool { return false }, read: func(uint64) {}},
		engine:    func() (text.Engine, error) { return gotext.Shared() }}
}

var _ appcore.Content = (*content)(nil)

// scene describes one frame: the semantic record, the measured layout and
// the draw commands rendered from it. Text buffers are borrowed until frame
// end, then cleared; the remaining metadata may be retained for tests.
type scene struct {
	items    []item
	rects    []image.Rectangle // physical pixels, parallel to items
	hits     []hit
	headings []headingHit
	regions  []regionHit
	gutters  []gutterHit
	scrolls  []scrollHit
	trees    []treeHit
	fields   []fieldHit
	graphs   []graphHit
	caret    image.Rectangle // of the editor with focus, or where it left the view
	commands []command
	animate  bool
}

type op uint8

const (
	opClear op = iota
	opFill
	opLine
	opText
	opRound // a filled rectangle with corners of radius w
	opClip
	opUnclip
	opCurve // a stroke w wide through points
)

type command struct {
	op                op
	rect              image.Rectangle
	color             render.Color
	x0, y0, x1, y1, w float32
	lines             []text.Line
	points            [][2]float32
}

// Frame advances pending interaction, evaluates the view once, measures its
// record, renders the record and returns the image. Layout and rendering never
// call the view again, and a consumed input event is never replayed.
func (c *content) Frame(req appcore.FrameRequest) (appcore.FrameResult, error) {
	if c.text == nil {
		engine, err := c.engine()
		if err != nil {
			return appcore.FrameResult{}, fmt.Errorf("ui fonts: %w", err)
		}
		c.text = text.NewSystem(engine, c.budget)
	}
	c.releaseCapture, c.invoked, c.skip, c.scrolling, c.reread, c.waiting = false, false, 0, false, false, false
	c.text.BeginFrame() // input measures text too
	defer c.text.EndFrame()
	consumed := c.advance(req.Input, req.InputLost)
	if c.failed != nil {
		return appcore.FrameResult{}, c.failed
	}
	if c.invoked && c.window != nil && c.window.Err() != nil {
		// The handler closed the window or quit: no view, nothing to present.
		return appcore.FrameResult{Consumed: consumed, ReleaseCapture: c.releaseCapture}, nil
	}
	c.scrollDrag(req.Now)
	if c.failed != nil {
		return appcore.FrameResult{}, c.failed
	}
	root := &node{item: -1, main: axisY, layout: Layout{Padding: padding, Gap: gap}}
	f := &Frame{c: c, now: req.Now, keys: make(map[string]bool), regions: make(map[string]bool), root: root, current: root}
	for _, m := range c.meters {
		m.seen = false
	}
	for _, ctl := range c.controls {
		ctl.seen = false
	}
	for _, e := range c.edges {
		e.seen = false
	}
	for _, scope := range c.scopes {
		scope.seen = false
	}
	if c.resize != nil {
		c.resize.seen = false
	}
	if c.graph != nil {
		c.graph.seen = false
	}
	c.frames++
	func() {
		defer func() { f.done = true }()
		c.draw(f)
	}()
	c.request = nil  // likewise a request whose canvas did
	c.checkGraph()   // the view may have moved the canvas after recording it
	c.activated = "" // an activation whose button left the view is never reported
	if !f.regions[c.regionFocus] {
		c.regionFocus = "" // a removed region keeps no focus; reintroducing it starts fresh
	}
	c.prune()
	consumed += min(c.skip, len(req.Input)-consumed)
	s, err := c.layout(f, req.Surface.Width, req.Surface.Height, req.Surface.Scale)
	if err != nil {
		return appcore.FrameResult{}, err
	}
	defer func() {
		// Registered after EndFrame's defer so borrowed text is dropped
		// before scratch accounting resets, including on errors and panics.
		for i := range s.commands {
			s.commands[i].lines = nil
		}
	}()
	c.last = s
	if err := c.canvas.Resize(req.Surface.Width, req.Surface.Height); err != nil {
		return appcore.FrameResult{}, err
	}
	if err := c.render(s); err != nil {
		return appcore.FrameResult{}, err
	}
	// Input from here on targets this layout. A new control becomes interactive now.
	c.hits, c.regions, c.gutters, c.scrolls, c.trees, c.fields, c.hitScale = s.hits, s.regions, s.gutters, s.scrolls, s.trees, s.fields, req.Surface.Scale
	c.headings, c.graphs = s.headings, s.graphs
	c.checkScrolls()
	if c.menu != nil {
		c.settleMenu()
	}
	if _, shown := c.keyboardControl(c.spaceHeld); c.spaceHeld != "" && !shown {
		// Clipping or scrolling cancels the armed gesture, but keep spaceDown so a repeat
		// cannot rearm it if a later layout makes the control visible again.
		c.spaceHeld = ""
	}
	zones := append(cursorZones(c.gutters), c.textZones()...)
	if c.drop != nil {
		zones = c.drop.zones()
	} else if c.menu != nil {
		zones = c.menuZones()
	}
	result := appcore.FrameResult{Image: c.canvas.Image(req.Surface.Scale), Animate: f.animate || c.scrolling || c.graphMoved(), Consumed: consumed,
		ReleaseCapture: c.releaseCapture, ActionKeys: c.actionKeys(), CursorZones: zones, TextInput: c.textInput(s), Reread: c.reread, Waiting: c.waiting}
	if c.paste != nil {
		result.Awaiting = c.paste.request
	}
	return result, nil
}

// prune discards the state of every key this view left out; reintroducing the
// key starts fresh. A removed gesture's target yields no edit, and any pending
// one goes with it.
func (c *content) prune() {
	for key, m := range c.meters {
		if !m.seen {
			delete(c.meters, key)
		}
	}
	for path, ctl := range c.controls {
		if !ctl.seen {
			delete(c.controls, path)
			c.forget(path)
		}
	}
	for path, e := range c.edges {
		if !e.seen {
			delete(c.edges, path)
		}
	}
	for of, scope := range c.scopes {
		if !scope.seen {
			delete(c.scopes, of)
		}
	}
	if c.resize != nil && !c.resize.seen {
		c.cancelGesture() // its panel is hiding, fixed, replaced or gone
	}
	if c.graph != nil && !c.graph.seen {
		c.cancelGesture() // its canvas or the node it drags is gone
	}
}

// Release drops per-window caches, retained state and pixels after native
// teardown. The shared font engine is process-owned and is not released here.
// TextStats reports this window's text cache counters, for internal auditions
// through appcore.AuditionContent. UI thread only; zero before the first frame.
func (c *content) TextStats() text.Stats {
	if c.text == nil {
		return text.Stats{}
	}
	return c.text.Stats()
}

func (c *content) Release() {
	if c.text != nil {
		c.text.Release()
		c.text = nil
	}
	c.canvas.Release()
	c.meters, c.controls, c.last, c.hits = nil, nil, nil, nil
	c.deferredWheel, c.deferredPress, c.resize, c.gutters, c.edges = nil, nil, nil, nil, nil
	c.scrolls, c.trees, c.bar, c.hold, c.drop = nil, nil, nil, nil, nil
	c.fields, c.paste = nil, nil
	c.graphs, c.graph, c.request, c.held, c.scopes = nil, nil, nil, nil, nil
	c.menuBar, c.menu, c.headings = nil, nil, nil
	c.fallback, c.regions = nil, nil // shared registries outlive the window
}

// layout solves the recorded tree against the surface and emits draw commands
// and hit rectangles. Nothing re-enters the view.
func (c *content) layout(f *Frame, width, height int, scale float64) (*scene, error) {
	sv := &solver{c: c, f: f, scale: scale}
	bar := sv.menuHeight(height)
	err := sv.solve(f.root, offer{room: [2]int{width, height - bar}, exact: [2]bool{true, true}})
	if err != nil {
		return nil, err
	}
	sv.reveals()
	s := &scene{items: f.items, animate: f.animate, rects: make([]image.Rectangle, len(f.items))}
	s.commands = append(s.commands, command{op: opClear, color: background})
	surface := image.Rect(0, bar, width, height) // the view's part
	for _, child := range f.root.children {
		c.emit(s, sv, child, placing{origin: surface.Min, clip: surface, reach: surface, region: -1, area: -1})
	}
	s.commands = append(s.commands, sv.regionCommands(s)...)
	if sv.err == nil {
		sv.err = c.emitDrop(s, sv, surface)
	}
	if sv.err == nil {
		sv.err = c.emitMenus(s, sv, surface)
	}
	return s, sv.err
}

// placing is where a node is placed: its parent's origin, the clip it draws in,
// and the clip it would have if the scroll areas around it scrolled to show it,
// which is the same outside them. region and area are the innermost enclosing
// action region's and scroll area's indexes in the scene, or -1.
type placing struct {
	origin       image.Point
	clip, reach  image.Rectangle
	region, area int
}

// emit places a node under its parent and records its commands. Every container
// and widget clips to its own rectangle, so overflow never paints over a
// neighbour; what a clip hides cannot be pressed either.
func (c *content) emit(s *scene, sv *solver, n *node, in placing) {
	at := in.origin.Add(image.Pt(n.pos[axisX], n.pos[axisY]))
	r := image.Rectangle{Min: at, Max: at.Add(image.Pt(n.size[axisX], n.size[axisY]))}
	visible := r.Intersect(in.clip)
	in.origin, in.clip, in.reach = at, visible, r.Intersect(in.reach)
	s.commands = append(s.commands, command{op: opClip, rect: r})
	if n.region != nil {
		m := n.region
		s.regions = append(s.regions, regionHit{path: m.path, actions: m.actions, rect: r, visible: visible, parent: in.region,
			standby: m.standby || m.standalone && !sv.f.dashed, workspace: m.workspace, view: m.view})
		in.region = len(s.regions) - 1
	}
	if n.region != nil || n.face {
		s.commands = append(s.commands, command{op: opFill, rect: r, color: regionFace})
	}
	switch {
	case n.scroll != nil:
		c.emitScroll(s, sv, n, r, in)
	case n.field != nil:
		s.rects[n.item] = r
		c.emitInput(s, sv, n, r, in)
	case n.graph != nil:
		s.rects[n.item] = r
		c.emitGraph(s, sv, n, r, in)
	case n.draw != nil:
		s.rects[n.item] = r
		c.emitCanvas(s, sv, n, r, visible)
	case n.item < 0:
		for _, child := range n.children {
			c.emit(s, sv, child, in)
		}
		if n.dash != nil {
			c.gutterCommands(s, sv, n, at, visible)
		}
	default:
		it := &s.items[n.item]
		s.rects[n.item] = r
		s.commands = append(s.commands, sv.widget(it, n, r)...)
		if n.combo != nil {
			// Only the field is the control, and only while it offers a choice.
			r, visible, in.reach = n.combo.fieldIn(r), n.combo.fieldIn(r).Intersect(visible), n.combo.fieldIn(r).Intersect(in.reach)
		}
		if it.role.interactive() && (n.combo == nil || n.combo.choices) {
			s.hits = append(s.hits, hit{path: it.key, role: it.role, rect: r, visible: visible, reach: in.reach, region: in.region, area: in.area, scale: sv.scale})
		}
	}
	s.commands = append(s.commands, command{op: opUnclip})
}

// widget records one widget's drawing, in physical pixels.
func (s *solver) widget(it *item, n *node, r image.Rectangle) []command {
	var cmds []command
	switch it.role {
	case roleLabel:
		cmds = append(cmds, command{op: opText, rect: r, color: foreground, lines: n.lines})
	case roleMeter:
		cmds = append(cmds, command{op: opFill, rect: r, color: track})
		at := func(v float64) int { return r.Min.X + int(math.Round(v*float64(r.Dx()))) }
		from := 0.0
		for _, z := range meterZones {
			if from >= it.value {
				break
			}
			cmds = append(cmds, command{op: opFill, rect: image.Rect(at(from), r.Min.Y, at(min(z.to, it.value)), r.Max.Y), color: z.color})
			from = z.to
		}
		if it.peak > 0 {
			x := float32(r.Min.X) + float32(it.peak)*float32(r.Dx())
			cmds = append(cmds, command{op: opLine, x0: x, y0: float32(r.Min.Y), x1: x, y1: float32(r.Max.Y),
				w: float32(peakWidth * s.scale), color: foreground})
		}
	case roleFader:
		cmds = append(cmds, s.fader(it, r)...)
		cmds = append(cmds, s.focusCommands(it, r)...)
	case roleCheckbox:
		size, inset := s.px(checkboxSize), s.px(checkboxInset)
		corner := image.Pt(r.Min.X+inset, r.Min.Y+(r.Dy()-size)/2)
		box := image.Rectangle{Min: corner, Max: corner.Add(image.Pt(size, size))}
		if it.pressed {
			cmds = append(cmds, command{op: opFill, rect: box, color: track})
		}
		if it.value == 1 {
			cmds = append(cmds, command{op: opFill, rect: box, color: accent})
			line := float32(checkboxStroke * 1.4 * s.scale)
			x, y, u := float32(box.Min.X), float32(box.Min.Y), float32(size)
			cmds = append(cmds,
				command{op: opLine, x0: x + 0.22*u, y0: y + 0.52*u, x1: x + 0.42*u, y1: y + 0.72*u, w: line, color: foreground},
				command{op: opLine, x0: x + 0.42*u, y0: y + 0.72*u, x1: x + 0.78*u, y1: y + 0.28*u, w: line, color: foreground})
		}
		cmds = append(cmds, stroke(box, max(s.px(checkboxStroke), 1), foreground)...)
		label := r
		label.Min.X += inset + size + s.px(checkboxGap)
		label.Min.Y += (r.Dy() - n.textHeight) / 2
		cmds = append(cmds, command{op: opText, rect: label, color: foreground, lines: n.lines})
		cmds = append(cmds, s.focusCommands(it, r)...)
	case roleButton:
		face := buttonFace
		if it.pressed {
			face = buttonPressed
		}
		cmds = append(cmds, command{op: opFill, rect: r, color: face})
		label := r
		label.Min.X += s.px(buttonPadX)
		label.Min.Y += (r.Dy() - n.textHeight) / 2
		cmds = append(cmds, command{op: opText, rect: label, color: foreground, lines: n.lines})
		cmds = append(cmds, s.focusCommands(it, r)...)
	case roleCombo:
		cmds = append(cmds, s.comboCommands(it, n.combo, r)...)
	case roleSlider:
		cmds = append(cmds, s.slider(it, n.combo, r)...)
	case roleSizeDebugger:
		box := r.Inset(s.px(debuggerInset))
		if box.Empty() {
			break
		}
		width := max(s.px(1), 1)
		x0, y0, x1, y1 := float32(box.Min.X), float32(box.Min.Y), float32(box.Max.X), float32(box.Max.Y)
		cmds = append(cmds,
			command{op: opLine, x0: x0, y0: y0, x1: x1, y1: y1, w: float32(width), color: debuggerLine},
			command{op: opLine, x0: x0, y0: y1, x1: x1, y1: y0, w: float32(width), color: debuggerLine})
		cmds = append(cmds, stroke(box, width, debuggerLine)...)
		if it.value == 1 {
			at := r.Min.Add(image.Pt((r.Dx()-n.textWidth)/2, (r.Dy()-n.textHeight)/2))
			label := image.Rectangle{Min: at, Max: at.Add(image.Pt(n.textWidth, n.textHeight))}
			cmds = append(cmds, command{op: opText, rect: label, color: foreground, lines: n.lines})
		}
	}
	return cmds
}

// fader draws dfx's fader: a narrow track filled up to the position, and a
// beveled, pill-shaped handle the color of the track with a marker line at the
// position. Pressing it outlines the handle in the accent color.
func (s *solver) fader(it *item, r image.Rectangle) []command {
	g := newFaderGeometry(r, s.scale)
	center := r.Min.X + r.Dx()/2
	width := max(s.px(faderTrack), 1)
	left := center - width/2
	top := g.handleTop(it.value)
	at := top + g.handle/2
	trackTop, trackBottom := g.top+g.handle/2, g.top+g.travel+g.handle/2
	cmds := []command{
		{op: opFill, rect: image.Rect(left, trackTop, left+width, trackBottom), color: track},
		{op: opFill, rect: image.Rect(left, at, left+width, trackBottom), color: accent},
	}
	handle := g.thumb(it.value)
	if handle.Empty() {
		return cmds
	}
	radius := float32(min(handle.Dx(), handle.Dy())) / 2
	border, body := faderBorder, track
	if it.pressed {
		border, body = accent, faderPressed
	}
	bevel := min(s.px(faderBevel), min(handle.Dx(), handle.Dy())/4)
	marker := max(s.px(faderMarker), 1)
	half := int(math.Round(float64(handle.Dx()) * 0.22))
	return append(cmds,
		command{op: opRound, rect: handle, w: radius, color: border},
		command{op: opRound, rect: handle.Inset(bevel), w: max(radius-float32(bevel), 0), color: body},
		command{op: opFill, rect: image.Rect(center-half, at-marker/2, center+half, at-marker/2+marker), color: foreground})
}

// slider draws dfx's horizontal slider: a field with a slightly rounded thumb
// in muted blue, brighter during a drag, and the value centered over both so it
// stays legible as the thumb passes behind it. The caption follows the field.
func (s *solver) slider(it *item, m *comboNode, r image.Rectangle) []command {
	field := m.fieldIn(r)
	cmds := []command{{op: opFill, rect: field, color: buttonFace}}
	g := newSliderGeometry(field, s.scale)
	if thumb := g.thumbAt(m.position); !thumb.Empty() {
		color := sliderFace
		if it.pressed {
			color = sliderGrabbed
		}
		cmds = append(cmds, command{op: opRound, rect: thumb, w: float32(min(s.px(sliderRadius), thumb.Dx()/2)), color: color})
	}
	value := field
	value.Min.X += (field.Dx() - m.selected.width) / 2
	cmds = append(cmds, command{op: opClip, rect: field}, m.selected.command(value), command{op: opUnclip})
	caption := r
	caption.Min.X = field.Max.X + s.px(comboGap)
	cmds = append(cmds, m.caption.command(caption))
	return append(cmds, s.focusCommands(it, field)...)
}

// focusCommands draws the visible focus ring, inside the widget's own clip.
// Each window keeps its own focused control; it dims without native focus.
func (s *solver) focusCommands(it *item, r image.Rectangle) []command {
	if !it.focused {
		return nil
	}
	color := idleFocus
	if s.c.active {
		color = accent
	}
	return stroke(r, max(s.px(focusRing), 1), color)
}

// stroke outlines the inside of r with four fills that never overlap, so a
// translucent outline covers each pixel once. One too wide for r fills it.
func stroke(r image.Rectangle, width int, color render.Color) []command {
	if 2*width >= r.Dx() || 2*width >= r.Dy() {
		return []command{{op: opFill, rect: r, color: color}}
	}
	top, bottom := r.Min.Y+width, r.Max.Y-width
	return []command{
		{op: opFill, rect: image.Rect(r.Min.X, r.Min.Y, r.Max.X, top), color: color},
		{op: opFill, rect: image.Rect(r.Min.X, bottom, r.Max.X, r.Max.Y), color: color},
		{op: opFill, rect: image.Rect(r.Min.X, top, r.Min.X+width, bottom), color: color},
		{op: opFill, rect: image.Rect(r.Max.X-width, top, r.Max.X, bottom), color: color},
	}
}

func (c *content) render(s *scene) error {
	cv := &c.canvas
	for _, cmd := range s.commands {
		switch cmd.op {
		case opClear:
			cv.Clear(cmd.color)
		case opFill:
			cv.Fill(cmd.rect, cmd.color)
		case opRound:
			cv.RoundRect(cmd.rect, cmd.w, cmd.color)
		case opLine:
			cv.Line(cmd.x0, cmd.y0, cmd.x1, cmd.y1, cmd.w, cmd.color)
		case opCurve:
			cv.Curve(cmd.points, cmd.w, cmd.color)
		case opClip:
			cv.PushClip(cmd.rect)
		case opUnclip:
			cv.PopClip()
		case opText:
			if cmd.rect.Intersect(cv.Clip()).Empty() {
				continue // scrolled out by a clip: no rasterizing for invisible text
			}
			if err := c.drawText(cmd.rect.Min, cmd.lines, cmd.color); err != nil {
				return err
			}
		}
	}
	return nil
}

// drawText places glyphs with fractional horizontal pens (quarter pixels) on
// whole-pixel baselines, compositing masks tinted and color glyphs as they are,
// both at the color's alpha.
func (c *content) drawText(at image.Point, lines []text.Line, color render.Color) error {
	top := text.Fixed(at.Y * 64)
	for _, l := range lines {
		baseline := int(math.Round(float64((top + l.Ascent).Float())))
		for _, g := range l.Glyphs {
			x := float64(at.X) + float64(g.X.Float())
			ix := int(math.Floor(x))
			sub := int(math.Round((x - float64(ix)) * text.Subpixels))
			if sub == text.Subpixels {
				ix, sub = ix+1, 0
			}
			img, err := c.text.Glyph(text.GlyphKey{Font: g.Font, ID: g.ID, Size: g.Size, Subpixel: uint8(sub)})
			if err != nil {
				return err
			}
			if img.Width == 0 || img.Height == 0 {
				continue
			}
			gx, gy := ix+img.Left, baseline-int(math.Round(float64(g.Y.Float())))+img.Top
			if img.Color {
				c.canvas.Bitmap(gx, gy, img.Width, img.Height, img.Pix, color.A) // the text color's alpha fades it
			} else {
				c.canvas.Mask(gx, gy, img.Width, img.Height, img.Pix, color)
			}
		}
		top += l.Ascent + l.Descent + l.Gap
	}
	return nil
}
