package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/internal/platform"
)

// A shortcut waits for the view to observe an earlier edit before routing and
// enablement are decided: here the wheel's edit enables the Space action that
// was queued behind it, and the original press runs it once.
func TestAShortcutWaitsForTheViewToSeeAnEarlierEdit(t *testing.T) {
	var b *regionBench
	actions := NewActionRegistry()
	if err := actions.RegisterAction(Action{ID: "go", Keys: "Space", Handler: func() { b.commands = append(b.commands, "space") },
		Enabled: func() bool { return b.level > 0.5 }}); err != nil {
		t.Fatal(err)
	}
	b = newBenchRegion(t, actions)
	b.click(b.bg())
	b.settle()
	x, y := b.center("a/level")
	evaluations := b.c.frames
	b.run(wheel(x, y, 1, 0), widgetKey(platform.KeySpace, 0), unspace())
	b.want("level=0.51", "space")
	if n := b.c.frames - evaluations; n != 3 {
		t.Fatalf("%d evaluations, want the edit's, the shortcut's and the release's after it", n)
	}

	// A handler ends its frame's input: the view draws the handler's result
	// before the next event is interpreted.
	actions.MustRegister("lower", "Ctrl+L", func() { b.level = 0.2; b.commands = append(b.commands, "lowered") })
	b.run(ctrl('L'), wheel(x, y, 1, 0))
	b.want("lowered", "level=0.21")
}

// A shortcut queued behind an edit also waits when only the registry that edit
// attaches binds it: the press runs the new handler once, rather than being
// dropped against the old registry. The edit is a wheel notch on a fader
// recorded before the region, which leaves the region's background focused.
// (An activation cannot show this: it focuses its control, whose route is
// regions recorded before the control reported it.)
func TestAShortcutWaitsForTheViewToAttachItsRegistry(t *testing.T) {
	var b *bench
	browse, edit := NewActionRegistry(), NewActionRegistry()
	browse.MustRegister("next", "Ctrl+N", func() { b.commands = append(b.commands, "next") })
	edit.MustRegister("delete", "Ctrl+D", func() { b.commands = append(b.commands, "delete") })
	mode := 0.5
	b = newBench(t, func(b *bench, f *Frame) {
		b.fader(f, "mode", &mode)
		current := browse
		if mode > 0.5 {
			current = edit
		}
		f.ActionRegion("a", Layout{Padding: 10}, current, func(f *Frame) {
			b.button(f, "go", "go")
		})
	})
	b.send(focusGained)
	r := b.c.regions[0].rect
	b.send(down(float64(r.Min.X+3), float64(r.Min.Y+3)), up(float64(r.Min.X+3), float64(r.Min.Y+3)))
	b.settle()
	x, y := b.center("mode")
	b.commands = nil
	b.send(wheel(x, y, 1, 0), ctrl('D'))
	b.settle()
	b.want("mode=0.51", "delete")
}

// Held Space repeats a repeating action while a region background has focus.
// Once traversal reaches a button, the same hold neither arms it nor reaches
// the action: the button owns Space, and only a fresh press arms it.
func TestHeldSpaceRepeatsAnActionButNeverArmsAControl(t *testing.T) {
	var b *regionBench
	actions := NewActionRegistry()
	if err := actions.RegisterAction(Action{ID: "go", Keys: "Space", Handler: func() { b.commands = append(b.commands, "space") }, Repeat: true}); err != nil {
		t.Fatal(err)
	}
	b = newBenchRegion(t, actions)
	b.click(b.bg())
	press := widgetKey(platform.KeySpace, 0)
	b.run(press, held(press), held(press))
	b.want("space", "space", "space")
	b.run(tab(), held(press), held(press), unspace())
	b.want()
	if b.c.focus != "a/go" {
		t.Fatalf("focus %q", b.c.focus)
	}
	b.run(press, unspace())
	b.want("go")
}

func TestHandlersRunBeforeTheViewAndMayCloseOrQuit(t *testing.T) {
	for _, tc := range []struct {
		name string
		act  func(*coreBench)
	}{
		{"close", func(c *coreBench) { c.window.Close() }},
		{"quit", func(c *coreBench) { c.app.Quit() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			count := 0
			var c *coreBench
			actions := NewActionRegistry()
			actions.MustRegister("bump", "Ctrl+B", func() { count++ })
			actions.MustRegister("end", "Ctrl+W", func() { c.record("end"); tc.act(c) })
			c = runCore(t, func(c *coreBench, f *Frame) {
				c.record("view %d", count)
				f.Label("count")
			})
			c.onUIThread(func() {
				if err := c.window.SetActions(actions); err != nil {
					t.Error(err)
				}
			})
			c.waitIdle()
			c.reset()
			c.input(focusGained, ctrl('B'), ctrl('B'))
			c.waitIdle()
			c.want("view 1", "view 2") // each handler's result is drawn before the next key
			c.reset()
			evaluations := c.evaluations()
			c.input(ctrl('W'), ctrl('B'))
			select {
			case err := <-c.done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Run did not return")
			}
			c.want("end")
			if c.evaluations() != evaluations || count != 2 {
				t.Fatalf("after %s: %d more evaluations, count %d", tc.name, c.evaluations()-evaluations, count)
			}
		})
	}
}

func TestAHandlerPanicFailsTheApplication(t *testing.T) {
	actions := NewActionRegistry()
	actions.MustRegister("boom", "Ctrl+B", func() { panic("handler boom") })
	c := runCore(t, func(c *coreBench, f *Frame) { f.Label("x") })
	c.onUIThread(func() {
		if err := c.window.SetActions(actions); err != nil {
			t.Error(err)
		}
	})
	c.input(focusGained, ctrl('B'))
	select {
	case err := <-c.done:
		if err == nil || !strings.Contains(err.Error(), "handler boom") || !strings.Contains(err.Error(), "ui frame") {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}

// The backend delivers shortcut keys only while a registry is attached: the
// window's from SetActions at once, a region's from its completed layout.
func TestAttachedRegistriesSetTheBackendsShortcutKeys(t *testing.T) {
	actions := NewActionRegistry()
	showRegion := false
	c := runCore(t, func(c *coreBench, f *Frame) {
		if showRegion {
			f.ActionRegion("r", Layout{}, actions, func(f *Frame) { f.Label("r") })
		}
	})
	id := c.id()
	c.onUIThread(func() {
		if err := c.window.SetActions(actions); err != nil {
			t.Error(err)
		}
	})
	c.waitIdle()
	c.onUIThread(func() {
		showRegion = true
		if err := c.window.SetActions(nil); err != nil { // the region still holds one... once drawn
			t.Error(err)
		}
	})
	c.waitIdle()
	c.onUIThread(func() {
		showRegion = false
		if err := c.window.Invalidate(); err != nil {
			t.Error(err)
		}
	})
	c.waitIdle()
	if got := c.b.ActionKeys(id); !slices.Equal(got, []bool{true, false, true, false}) {
		t.Fatalf("SetActionKeys calls %v", got)
	}
	c.onUIThread(func() {
		c.window.Close()
		if err := c.window.SetActions(actions); !errors.Is(err, dfx2.ErrClosed) {
			t.Errorf("SetActions while closing: %v", err)
		}
	})
	select {
	case err := <-c.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}
