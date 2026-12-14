package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

func TestRegistrationParsesChordsAndRejectsConflicts(t *testing.T) {
	nop := func() {}
	for keys, want := range map[string]platform.Chord{
		"Ctrl+E":           {Key: 'E', Modifiers: platform.ModControl},
		"ctrl+shift+s":     {Key: 'S', Modifiers: platform.ModControl | platform.ModShift},
		"Ctrl+=":           {Key: '=', Modifiers: platform.ModControl},
		"Ctrl+-":           {Key: '-', Modifiers: platform.ModControl},
		"Alt+H":            {Key: 'H', Modifiers: platform.ModAlt},
		"Ctrl+Shift+Alt+1": {Key: '1', Modifiers: platform.ModControl | platform.ModShift | platform.ModAlt},
		"F10":              {Key: platform.KeyF1 + 9},
		"Shift+F12":        {Key: platform.KeyF1 + 11, Modifiers: platform.ModShift},
		"Space":            {Key: platform.KeySpace},
		"Ctrl+PgDn":        {Key: platform.KeyPageDown, Modifiers: platform.ModControl},
		"Del":              {Key: platform.KeyDelete},
		"Ctrl+\\":          {Key: '\\', Modifiers: platform.ModControl},
		"Ctrl+`":           {Key: '`', Modifiers: platform.ModControl},
	} {
		got, err := parseChord(keys)
		if err != nil || got != want {
			t.Errorf("%q: %+v %v, want %+v", keys, got, err, want)
		}
	}
	for _, keys := range []string{"", "Ctrl+", "Ctrl++", "+", "Hyper+A", "Super+A", "Win+A", "Ctrl+Ctrl+A", "Ctrl+F13", "Ctrl+F0",
		"Ctrl+F01", "Ctrl+é", "Ctrl+Plus", "Ctrl+KP0", "Ctrl+!", "A+B"} {
		if _, err := parseChord(keys); err == nil {
			t.Errorf("%q parsed", keys)
		}
	}

	r := NewActionRegistry()
	r.MustRegister("save", "Ctrl+S", nop)
	if err := r.Register("save-as", "Ctrl+Shift+S", nop); err != nil {
		t.Fatal("exact modifiers make Ctrl+Shift+S distinct:", err)
	}
	disabled := Action{ID: "spare", Keys: "Ctrl+D", Handler: nop, Enabled: func() bool { return false }}
	if err := r.RegisterAction(disabled); err != nil {
		t.Fatal(err)
	}
	for _, a := range []Action{
		{ID: "save-again", Keys: "ctrl+s", Handler: nop},
		{ID: "dupe", Keys: "Ctrl+D", Handler: nop}, // a disabled action still owns its chord
		{ID: "save", Keys: "Ctrl+W", Handler: nop},
		{ID: "", Keys: "Ctrl+W", Handler: nop},
		{ID: "nil", Keys: "Ctrl+W"},
		{ID: "bad", Keys: "Ctrl+Nope", Handler: nop},
	} {
		if err := r.RegisterAction(a); err == nil {
			t.Errorf("%+v registered", a)
		}
	}
	if err := NewActionRegistry().Register("save", "Ctrl+S", nop); err != nil {
		t.Fatal("another registry may bind the same chord:", err)
	}
	// Entries are copies: changing the caller's value later changes nothing.
	ran := ""
	a := Action{ID: "copy", Keys: "Ctrl+K", Handler: func() { ran = "registered" }}
	if err := r.RegisterAction(a); err != nil {
		t.Fatal(err)
	}
	a.Handler, a.Keys = func() { ran = "mutated" }, "Ctrl+L"
	r.lookup(platform.Chord{Key: 'K', Modifiers: platform.ModControl}).Handler()
	if ran != "registered" || r.lookup(platform.Chord{Key: 'L', Modifiers: platform.ModControl}) != nil {
		t.Fatalf("registry follows the caller's struct: %q", ran)
	}
	defer func() {
		if p := recover(); p == nil || !strings.Contains(fmt.Sprint(p), "Ctrl+S") {
			t.Fatalf("MustRegister panic %v", p)
		}
	}()
	r.MustRegister("again", "Ctrl+S", nop)
}

// chord is a shortcut candidate as a backend reports it: an action-only key,
// with no widget Key.
func chord(k platform.Key, mods platform.Modifiers) platform.Input {
	return platform.Input{Kind: platform.KeyDown, Chord: platform.Chord{Key: k, Modifiers: mods}}
}

func held(in platform.Input) platform.Input { in.Repeat = true; return in }

func ctrl(k platform.Key) platform.Input { return chord(k, platform.ModControl) }

// widgetKey is a widget key with its chord, as backends report it while
// actions are attached.
func widgetKey(k platform.Key, mods platform.Modifiers) platform.Input {
	return platform.Input{Kind: platform.KeyDown, Key: k, Modifiers: mods, Chord: platform.Chord{Key: k, Modifiers: mods}}
}

var focusGained = platform.Input{Kind: platform.FocusGained}

// regions is a window with two action regions, an inner region nested in the
// second, and window actions. Every handler records itself.
type regions struct {
	*bench
	window, a, b, inner *ActionRegistry
	enabled             map[string]bool
	hideB               bool
}

func newRegions(t *testing.T) *regions {
	t.Helper()
	r := &regions{enabled: map[string]bool{"a/reset": true, "b/reset": true}}
	record := func(name string) func() { return func() { r.commands = append(r.commands, name) } }
	enabled := func(name string) func() bool { return func() bool { return r.enabled[name] } }
	r.window, r.a, r.b, r.inner = NewActionRegistry(), NewActionRegistry(), NewActionRegistry(), NewActionRegistry()
	r.window.MustRegister("quit", "Ctrl+Q", record("window/quit"))
	r.window.MustRegister("reset", "Ctrl+R", record("window/reset"))
	r.window.MustRegister("step", "Ctrl+=", record("window/step"))
	if err := r.window.RegisterAction(Action{ID: "nudge", Keys: "Ctrl+N", Handler: record("window/nudge"), Repeat: true}); err != nil {
		t.Fatal(err)
	}
	for name, reg := range map[string]*ActionRegistry{"a": r.a, "b": r.b} {
		for _, a := range []Action{
			{ID: "increment", Keys: "Ctrl+=", Handler: record(name + "/increment"), Repeat: true},
			{ID: "reset", Keys: "Ctrl+R", Handler: record(name + "/reset"), Enabled: enabled(name + "/reset")},
			{ID: "nudge", Keys: "Ctrl+N", Handler: record(name + "/nudge")}, // not repeating: shields the window's
		} {
			if err := reg.RegisterAction(a); err != nil {
				t.Fatal(err)
			}
		}
	}
	r.inner.MustRegister("reset", "Ctrl+R", record("inner/reset"))
	r.bench = newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 10, Flex: 1}, func(f *Frame) {
			// Region a's minimum width pushes b out of sight in a narrow window.
			f.ActionRegion("a", Layout{Flex: 1, Padding: 10, MinWidth: 300}, r.a, func(f *Frame) {
				b.button(f, "go", "a/go")
				v := 0.5
				b.fader(f, "level", &v)
			})
			if !r.hideB {
				f.ActionRegion("b", Layout{Flex: 1, Padding: 10, Gap: 10}, r.b, func(f *Frame) {
					b.button(f, "go", "b/go")
					f.ActionRegion("inner", Layout{Padding: 10, Height: 60}, r.inner, func(f *Frame) {
						b.button(f, "deep", "b/inner/deep")
					})
				})
			}
		})
	})
	r.c.fallback = r.window
	r.width = 600
	r.send(focusGained)
	r.settle()
	return r
}

// background is a point in a region's padding, where no control lies.
func (r *regions) background(path string) (float64, float64) {
	r.t.Helper()
	for _, rg := range r.c.regions {
		if rg.path == path {
			return float64(rg.rect.Min.X+3) / r.scale, float64(rg.rect.Min.Y+3) / r.scale
		}
	}
	r.t.Fatalf("no region %q", path)
	return 0, 0
}

func (r *regions) click(x, y float64) { r.send(down(x, y), up(x, y)) }

func (r *regions) run(inputs ...platform.Input) {
	r.t.Helper()
	r.commands = nil
	r.send(inputs...)
	r.settle()
}

func TestShortcutsRouteFromTheFocusedRegionOutward(t *testing.T) {
	r := newRegions(t)
	r.run(ctrl('='), ctrl('R'), ctrl('Q'))
	r.want("window/step", "window/reset", "window/quit") // no local focus: the window's only

	r.click(r.background("a"))
	r.run(ctrl('='), ctrl('R'), ctrl('Q'), ctrl('X'))
	r.want("a/increment", "a/reset", "window/quit")
	if r.c.focus != "" || r.c.regionFocus != "a" {
		t.Fatalf("background press: focus %q region %q", r.c.focus, r.c.regionFocus)
	}

	r.click(r.center("b/go")) // child focus selects its region
	r.run(ctrl('='))
	r.want("b/go", "b/increment")

	r.click(r.center("b/inner/deep")) // the innermost first, then outward
	r.run(ctrl('R'), ctrl('='))
	r.want("b/inner/deep", "inner/reset", "b/increment")

	r.enabled["b/reset"] = false
	r.click(r.background("b"))
	r.run(ctrl('R')) // disabled locally: falls through to the window
	r.want("window/reset")
	r.enabled["b/reset"] = true
	r.run(ctrl('R'))
	r.want("b/reset")

	r.send(platform.Input{Kind: platform.FocusLost})
	r.run(ctrl('Q'), ctrl('R')) // native focus loss suspends dispatch
	r.want()
	r.send(focusGained)
	r.run(ctrl('R'))
	r.want("b/reset")
}

func TestRepeatIsChosenAfterTheFirstEnabledMatch(t *testing.T) {
	r := newRegions(t)
	r.click(r.background("a"))
	r.run(ctrl('='), held(ctrl('=')), held(ctrl('=')))
	r.want("a/increment", "a/increment", "a/increment")
	// A local Ctrl+N without Repeat consumes repeats; the window's repeating
	// Ctrl+N does not run in its place.
	r.run(ctrl('N'), held(ctrl('N')), held(ctrl('N')))
	r.want("a/nudge")
	r.click(r.background("b"))
	r.click(r.center("a/go")) // a's control focus
	r.run(held(ctrl('Q')))    // Quit does not repeat
	r.want("a/go")
	r.c.fallback = nil
	r.run(ctrl('Q')) // detached
	r.want()
}

func TestBackgroundAndChildFocusFollowEligibility(t *testing.T) {
	r := newRegions(t)
	// A fader's track is region background: no edit, no capture, no drag.
	f := rectOf(t, r.c, "a/level")
	x, y := float64(f.Min.X+f.Max.X)/2, float64(f.Max.Y-4)
	r.click(r.center("a/go"))
	r.commands = nil
	r.send(down(x, y), motion(x, y-60))
	r.frame()
	if r.c.capture != "" || r.c.focus != "" || r.c.regionFocus != "a" {
		t.Fatalf("track press: capture %q focus %q region %q", r.c.capture, r.c.focus, r.c.regionFocus)
	}
	r.run(up(x, y-60))
	r.want()
	if r.released != 0 {
		t.Fatalf("track press ended %d UI captures", r.released)
	}

	// Tab from a focused background enters that region; Shift+Tab its last.
	r.click(r.background("b"))
	r.run(tab())
	if r.c.focus != "b/go" || r.c.regionFocus != "" {
		t.Fatalf("Tab entered %q (region %q)", r.c.focus, r.c.regionFocus)
	}
	r.click(r.background("b"))
	r.run(shiftTab())
	if r.c.focus != "b/inner/deep" {
		t.Fatalf("Shift+Tab entered %q", r.c.focus)
	}
	r.run(tab()) // ordinary traversal continues through the window
	if r.c.focus != "a/go" {
		t.Fatalf("Tab continued to %q", r.c.focus)
	}

	// A focused child that leaves the view does not leave its region active.
	r.click(r.center("b/go"))
	r.settle()
	r.hideB = true
	r.frame()
	r.run(ctrl('='))
	r.want("window/step")
	r.hideB = false
	r.frame()
	r.run(ctrl('='))
	r.want("window/step") // removing the focused key cleared its focus

	// A fully clipped child keeps its identity; when it returns, so does the route.
	r.click(r.center("b/go"))
	r.settle()
	r.width = 150 // region b no longer fits
	r.frame()
	r.run(ctrl('='))
	r.want("window/step")
	r.width = 600
	r.frame()
	r.run(ctrl('='))
	r.want("b/increment")

	// A clipped background focus routes nowhere until visible again.
	r.click(r.background("b"))
	r.settle()
	r.width = 150
	r.frame()
	r.run(ctrl('='))
	r.want("window/step")
	r.width = 600
	r.frame()
	r.run(ctrl('='))
	r.want("b/increment")

	// A removed region forgets its background focus.
	r.hideB = true
	r.frame()
	r.hideB = false
	r.run(ctrl('='))
	r.want("window/step")
}

func TestControlsKeepTheirKeysBeforeShortcuts(t *testing.T) {
	var b *regionBench
	actions := NewActionRegistry()
	actions.MustRegister("home", "Ctrl+Home", func() { b.commands = append(b.commands, "a/home") })
	actions.MustRegister("space", "Space", func() { b.commands = append(b.commands, "a/space") })
	b = newBenchRegion(t, actions)
	// Focused fader: Ctrl+Home is its Home, not the region's action.
	b.run(tab(), tab(), widgetKey(platform.KeyHome, platform.ModControl))
	b.want("level=0")
	// An action-only Alt+Home (a Win32 system key) never edits the fader.
	b.run(chord(platform.KeyHome, platform.ModAlt), widgetKey(platform.KeyArrowUp, 0))
	b.want("level=0.01")
	// Focused button: Space is the button's, though Space is bound.
	b.run(shiftTab(), widgetKey(platform.KeySpace, 0), unspace())
	b.want("go")
	// Background focus: Space and Ctrl+Home reach the actions.
	b.click(b.bg())
	b.run(widgetKey(platform.KeySpace, 0), unspace(), widgetKey(platform.KeyHome, platform.ModControl))
	b.want("a/space", "a/home")
}

// regionBench is one region holding a button and a fader, with actions.
type regionBench struct {
	*bench
	level float64
}

func newBenchRegion(t *testing.T, actions *ActionRegistry) *regionBench {
	rb := &regionBench{level: 0.5}
	rb.bench = newBench(t, func(b *bench, f *Frame) {
		f.ActionRegion("a", Layout{Padding: 10, Gap: 10}, actions, func(f *Frame) {
			b.button(f, "go", "go")
			b.fader(f, "level", &rb.level)
		})
	})
	rb.send(focusGained)
	rb.settle()
	return rb
}

func (rb *regionBench) bg() (float64, float64) {
	r := rb.c.regions[0].rect
	return float64(r.Min.X + 3), float64(r.Min.Y + 3)
}

func (rb *regionBench) click(x, y float64) { rb.send(down(x, y), up(x, y)) }

func (rb *regionBench) run(inputs ...platform.Input) {
	rb.t.Helper()
	rb.commands = nil
	rb.send(inputs...)
	rb.settle()
}
