package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// spaceBench is a window around one workspace of three views, modeled on the
// example. Every handler, switch and edit records itself in commands.
type spaceBench struct {
	*bench
	w              *Workspace
	zoom           int
	on             bool
	volume         float64
	drawn          []string
	inEditor, late func() // run inside Editor, and after the workspace is recorded, once each
}

func (s *spaceBench) registry(name string, keys ...string) *ActionRegistry {
	r := NewActionRegistry()
	s.bind(r, name, keys...)
	return r
}

func (s *spaceBench) bind(r *ActionRegistry, name string, keys ...string) {
	for _, k := range keys {
		r.MustRegister(k, k, func() { s.commands = append(s.commands, name+" "+k) })
	}
}

func once(f *func()) {
	if g := *f; g != nil {
		*f = nil
		g()
	}
}

// newSpaceBench records around with the workspace, or the workspace alone.
func newSpaceBench(t *testing.T, around func(s *spaceBench, f *Frame)) *spaceBench {
	t.Helper()
	s := &spaceBench{w: NewWorkspace(), volume: 0.5}
	nested := s.registry("nested", "Ctrl+R")
	s.w.Add("editor", "Editor", func(f *Frame) {
		s.drawn = append(s.drawn, "editor")
		f.ActionRegion("nested", Layout{Padding: 10}, nested, func(f *Frame) { s.checkbox(f, "on", &s.on) })
		once(&s.inEditor)
	})
	s.w.Add("viewer", "Viewer", func(f *Frame) {
		s.drawn = append(s.drawn, "viewer")
		s.combo(f, "value", &s.zoom, numbered(5))
	})
	s.w.Add("settings", "Settings", func(f *Frame) {
		s.drawn = append(s.drawn, "settings")
		s.fader(f, "value", &s.volume)
	})
	s.w.OnSwitch = func(from, to string) {
		s.commands = append(s.commands, fmt.Sprintf("%s>%s (%s)", from, to, s.w.Current()))
	}
	for _, id := range []string{"editor", "viewer", "settings"} {
		s.bind(s.w.Actions(id), id, "Ctrl+R")
	}
	window := s.registry("window", "Ctrl+R", "Ctrl+W")
	for i, id := range []string{"editor", "viewer", "settings"} {
		window.MustRegister(id, fmt.Sprintf("Ctrl+%d", i+1), func() { s.w.Switch(id) })
	}
	if around == nil {
		around = func(s *spaceBench, f *Frame) { f.Workspace("main", Layout{Flex: 1}, s.w) }
	}
	s.bench = &bench{t: t, width: 700, height: 500, scale: 1}
	s.c = testContent(t, func(f *Frame) {
		s.drawn = nil
		around(s, f)
		once(&s.late)
	})
	s.c.fallback = window
	s.frame()
	s.run(focusGained)
	return s
}

func (s *spaceBench) shows(id string) {
	s.t.Helper()
	if !slices.Equal(s.drawn, []string{id}) || s.w.Current() != id {
		s.t.Fatalf("drew %q with %q current, want %q", s.drawn, s.w.Current(), id)
	}
}

func TestWorkspaceRegistration(t *testing.T) {
	var log []string
	draw := func(name string) func(*Frame) {
		return func(f *Frame) { log = append(log, name); f.Button("same", name) }
	}
	w := NewWorkspace()
	w.OnSwitch = func(from, to string) { log = append(log, from+">"+to+"="+w.Current()) }
	c := testContent(t, func(f *Frame) { f.Workspace("w", Layout{Flex: 1}, w) })
	frame(t, c, request(0, 400, 300, 1))
	if len(c.last.items) != 0 || len(c.last.regions) != 0 || w.Current() != "" {
		t.Fatalf("an empty workspace drew %+v", c.last.items)
	}
	w.Add("a", "A", draw("a1"))
	w.Add("b", "B", draw("b"))
	actions := w.Actions("a")
	w.Add("a", "A2", draw("a2"))
	if w.Current() != "a" || w.GetName("a") != "A2" || w.Actions("a") != actions || len(log) != 0 {
		t.Fatalf("after Add: %q %q %q", w.Current(), w.GetName("a"), log)
	}
	if w.Switch("c") || !w.Switch("a") || w.SetName("c", "C") || w.GetName("c") != "" || !w.SetName("b", "B2") || w.GetName("b") != "B2" {
		t.Fatal("lookups")
	}
	frame(t, c, request(0, 400, 300, 1))
	if itemOf(t, c, "w/views/a/same").name != "a2" || itemOf(t, c, "w/selector").name != "Workspace" {
		t.Fatalf("items %+v", c.last.items)
	}
	w.ShowSelector = false
	w.Switch("b")
	frame(t, c, request(0, 400, 300, 1))
	if itemOf(t, c, "w/views/b/same"); len(c.last.items) != 1 || !slices.Equal(log, []string{"a2", "a>b=b", "b"}) {
		t.Fatalf("items %+v, log %q", c.last.items, log)
	}
	// The whole takes the room it is offered, and the view all of that.
	if r := c.last.regions[0].rect; r.Dx() != 400-2*padding || r.Dy() != 300-2*padding {
		t.Fatalf("workspace %v", r)
	}
	for name, bad := range map[string]func(){
		"empty id":  func() { w.Add("", "x", draw("x")) },
		"nil draw":  func() { w.Add("x", "x", nil) },
		"actions":   func() { w.Actions("x") },
		"nil":       func() { testContent(t, func(f *Frame) { f.Workspace("w", Layout{}, nil) }).Frame(request(0, 9, 9, 1)) },
		"bad width": func() { w.SelectorWidth = -1; c.Frame(request(0, 400, 300, 1)) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if p := recover(); p == nil || !strings.Contains(p.(string), "dfx2 ui") {
					t.Fatalf("recovered %v", p)
				}
			}()
			bad()
		})
	}
}

func TestInputBehindASwitchBelongsToTheNewView(t *testing.T) {
	s := newSpaceBench(t, nil)
	s.shows("editor")
	s.run(ctrl('R')) // the default route, with nothing focused
	s.did("editor Ctrl+R")
	s.run(ctrl('2'), ctrl('R'))
	s.did("editor>viewer (viewer)", "viewer Ctrl+R")
	s.run(ctrl('2'))
	s.did()
	if s.c.focus != "" {
		t.Fatalf("a switch focused %q", s.c.focus)
	}
	s.run(tab())
	if s.c.focus != "main/selector" {
		t.Fatalf("initial Tab focused %q", s.c.focus)
	}

	s.run(ctrl('1'))
	s.run(click(s.inField("main/selector"))...)
	s.did("viewer>editor (editor)")
	s.run(key(platform.KeyArrowDown))
	s.send(enter(), tab())
	s.frame()
	if s.shows("viewer"); len(s.queue) != 1 || s.c.focus != "main/selector" {
		t.Fatalf("queue %+v, focus %q", s.queue, s.c.focus)
	}
	s.frame()
	if s.c.focus != "main/views/viewer/value" {
		t.Fatalf("Tab went to %q", s.c.focus)
	}
	s.did("editor>viewer (viewer)")

	// The departing control's focus goes, and an outside one's would stay.
	s.run(ctrl('3'), ctrl('2'))
	if s.did("viewer>settings (settings)", "settings>viewer (viewer)"); s.c.focus != "" {
		t.Fatalf("focus %q came back with its view", s.c.focus)
	}
	s.run(click(s.inField("main/selector"))...)
	s.run(append(click(s.row(2)), ctrl('R'))...)
	s.did("viewer>settings (settings)", "settings Ctrl+R")
	if s.c.focus != "main/selector" {
		t.Fatalf("focus %q after a choice", s.c.focus)
	}
}

// inDash puts the workspace in the center of the window's dash.
func inDash(center *ActionRegistry, left *Dash) func(*spaceBench, *Frame) {
	m := &DashManager{Left: left, CenterActions: center}
	return func(s *spaceBench, f *Frame) {
		f.Dash("dash", Layout{Flex: 1}, m, DashViews{
			Left:   func(f *Frame) { s.button(f, "aside", "aside") },
			Center: func(f *Frame) { f.Workspace("main", Layout{Flex: 1}, s.w) },
		})
	}
}

func TestAWorkspaceInADashCenterComesBeforeIt(t *testing.T) {
	center := NewActionRegistry()
	s := newSpaceBench(t, inDash(center, &Dash{Visible: true, Size: 150}))
	s.bind(center, "center", "Ctrl+R", "Ctrl+E")
	s.run(ctrl('R'), ctrl('E'), ctrl('W'))
	s.did("editor Ctrl+R", "center Ctrl+E", "window Ctrl+W")
	if r := s.c.route(s.c.hits, s.c.regions); s.c.regions[r[0]].path != "dash/center/main" {
		t.Fatalf("outlined %+v", s.c.regions[r[0]])
	}
	x, y := s.center("dash/center/main/views/editor/nested/on")
	s.run(down(x, y), motion(0, 0), up(0, 0), ctrl('R'))
	s.did("nested Ctrl+R")
	x, y = s.center("dash/left/aside")
	s.run(down(x, y+60), up(x, y+60), ctrl('E'), ctrl('R'))
	s.did("window Ctrl+R") // an edge never falls back, bound or not
}

func TestOnlyOneWorkspaceIsTheDefault(t *testing.T) {
	other, aside := NewWorkspace(), NewWorkspace()
	other.Add("only", "Only", func(*Frame) {})
	aside.Add("only", "Only", func(*Frame) {})
	dashed := false
	m := &DashManager{Left: &Dash{Visible: true, Size: 150}}
	s := newSpaceBench(t, func(s *spaceBench, f *Frame) {
		f.Workspace("main", Layout{Flex: 1}, s.w)
		f.Workspace("other", Layout{Flex: 1}, other)
		if dashed {
			f.Dash("dash", Layout{Flex: 1}, m, DashViews{Left: func(f *Frame) { f.Workspace("aside", Layout{Flex: 1}, aside) }})
		}
	})
	s.bind(other.Actions("only"), "other", "Ctrl+O", "Ctrl+R")
	s.bind(aside.Actions("only"), "aside", "Ctrl+O", "Ctrl+R")
	s.run(ctrl('R'), ctrl('O'))
	s.did("editor Ctrl+R")
	dashed = true // its center takes the default, and neither an edge nor a workspace outside does
	s.frame()
	s.run(ctrl('R'), ctrl('O'))
	s.did("window Ctrl+R")
}

func TestAKeyAfterALateSwitchSkipsTheDepartingView(t *testing.T) {
	for _, bound := range []bool{true, false} {
		center, want := NewActionRegistry(), "window Ctrl+R"
		s := newSpaceBench(t, inDash(center, nil))
		if bound {
			s.bind(center, "center", "Ctrl+R", "Ctrl+Up")
			want = "center Ctrl+R"
		}
		const main = "dash/center/main"
		x, y := s.center(main + "/views/editor/nested/on")
		s.run(down(x, y), up(0, 0)) // focus in the nested region
		s.inEditor = func() { s.w.Switch("viewer") }
		s.frame()
		s.did("editor>viewer (viewer)")
		s.send(ctrl('R'))
		s.frame()
		s.did(want)
		s.shows("viewer")
		s.run(ctrl('R'))
		s.did("viewer Ctrl+R")

		// A dropdown in the departing view gives way; the selector's does not.
		s.run(click(s.inField(main + "/views/viewer/value"))...)
		s.run(key(platform.KeyArrowDown))
		s.late = func() { s.w.Switch("settings") }
		s.frame()
		s.did("viewer>settings (settings)")
		s.run(ctrl('R'))
		s.did(want)
		if s.list("a departed list", false, 0); s.zoom != 0 {
			t.Fatalf("zoom %d", s.zoom)
		}

		// Neither does a focused control there keep its keys.
		x, _ = s.center(main + "/views/settings/value")
		y = float64(s.c.last.rects[len(s.c.last.rects)-1].Min.Y) + thumbY(0.5) - 16
		s.run(down(x, y), up(x, y))
		if s.c.focus != main+"/views/settings/value" {
			t.Fatalf("focus %q", s.c.focus)
		}
		s.late = func() { s.w.Switch("viewer") }
		s.frame()
		s.commands = nil
		s.run(widgetKey(platform.KeyArrowUp, platform.ModControl))
		if bound {
			s.did("center Ctrl+Up")
		} else {
			s.did()
		}
		if s.volume != 0.5 {
			t.Fatalf("volume %v", s.volume)
		}

		s.run(click(s.inField(main + "/selector"))...)
		s.late = func() { s.w.Switch("editor") }
		s.frame()
		s.commands = nil
		s.run(ctrl('R'))
		s.did()
		s.list("the selector's list", true, 1)
	}
}

func TestChoosingTheDisplayedViewAgainSwitchesBack(t *testing.T) {
	s := newSpaceBench(t, nil)
	s.run(click(s.inField("main/selector"))...)
	s.late = func() { s.w.Switch("viewer") }
	s.frame()
	s.did("editor>viewer (viewer)")
	s.run(click(s.row(0))...)
	s.did("viewer>editor (editor)")
	s.shows("editor")
	s.frame()
	s.did()
}

// Backends drop shortcut keys while nothing is attached, so a key pressed before
// the new view's first layout has to find delivery already on.
func TestAShortcutRightAfterASwitchIsDelivered(t *testing.T) {
	var log []string
	w := NewWorkspace()
	for _, id := range []string{"editor", "viewer", "settings"} {
		w.Add(id, id, func(*Frame) {})
	}
	bind := func(id, keys string) {
		w.Actions(id).MustRegister(keys, keys, func() { log = append(log, id+" "+keys) })
	}
	bind("viewer", "Ctrl+R")
	bind("settings", "Ctrl+R")
	bind("settings", "Ctrl+T")
	c := runCore(t, func(_ *coreBench, f *Frame) { f.Workspace("w", Layout{Flex: 1}, w) })
	id := c.id()
	// press queues a batch as a backend would: every key arrives before the
	// batch's first frame, and chords only while the window has opted in.
	press := func(inputs ...platform.Input) {
		t.Helper()
		c.onUIThread(func() {
			calls := c.b.ActionKeys(id)
			on := len(calls) > 0 && calls[len(calls)-1]
			for _, in := range inputs {
				if in.Chord.Key != 0 && !on {
					continue
				}
				c.b.Emit(platform.Event{Kind: platform.InputReceived, Window: id, Input: in})
			}
		})
		c.waitIdle()
	}
	want := func(commands ...string) {
		t.Helper()
		if !slices.Equal(log, commands) {
			t.Fatalf("ran %q, want %q", log, commands)
		}
		log = nil
	}
	press(focusGained, ctrl('R'), ctrl('T')) // Editor has no registry, and nobody else's runs
	want()
	press(tab(), enter())
	press(key(platform.KeyArrowDown), enter(), ctrl('R'), ctrl('T'))
	if want("viewer Ctrl+R"); w.Current() != "viewer" {
		t.Fatalf("current %q", w.Current())
	}
	c.stop()
}

func TestAWorkspaceWithoutRegistriesLeavesShortcutsOff(t *testing.T) {
	w := NewWorkspace()
	w.Add("a", "A", func(*Frame) {})
	w.Add("b", "B", func(*Frame) {})
	c := testContent(t, func(f *Frame) { f.Workspace("w", Layout{Flex: 1}, w) })
	if frame(t, c, request(0, 400, 300, 1)).ActionKeys {
		t.Fatal("shortcut keys requested with no registry")
	}
	w.Actions("b")
	if !frame(t, c, request(0, 400, 300, 1)).ActionKeys {
		t.Fatal("a view's registry did not request shortcut keys")
	}
}
