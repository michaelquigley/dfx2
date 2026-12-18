package ui

import (
	"strings"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/platform/fake"
)

// account is a window like the example's Settings, with a second view to switch
// to. The paste rules span the core's queue and the view, so these run both.
type account struct {
	*coreBench
	w                *Workspace
	draft, submitted string
	hide             bool
	replace          string
}

func newAccount(t *testing.T) *account {
	t.Helper()
	a := &account{w: NewWorkspace(), draft: "user", submitted: "user"}
	reset := func() { a.draft, a.submitted = "user", "user"; a.record("reset") }
	a.w.ShowSelector = false
	a.w.Add("settings", "Settings", func(f *Frame) {
		if a.replace != "" {
			a.draft, a.replace = a.replace, ""
		}
		if a.hide {
			return
		}
		name, changed, submitted := f.InputWithSubmit("name", "Name", a.draft)
		if changed {
			a.draft = name
		}
		if submitted {
			a.submitted = name
			a.record("submit %s", name)
		}
	})
	a.w.Add("viewer", "Viewer", func(f *Frame) { f.Label("viewer") })
	a.w.Actions("settings").MustRegister("reset", "Ctrl+R", reset)
	a.w.OnSwitch = func(_, to string) { a.record("%s", to) }
	a.w.Actions("settings").MustRegister("viewer", "Ctrl+2", func() { a.w.Switch("viewer") })
	a.coreBench = runCore(t, func(c *coreBench, f *Frame) { f.Workspace("main", Layout{Flex: 1}, a.w) })
	a.input(focusGained)
	a.waitIdle()
	a.b.SetClipboard(func(c *fake.Clipboard) { c.Text, c.Hold = "new", true })
	return a
}

func answer(text string) platform.Input {
	return platform.Input{Kind: platform.ClipboardText, Request: 1, Text: text, Failed: text == ""}
}

func (a *account) names(draft, submitted string) {
	a.t.Helper()
	a.onUIThread(func() {
		if a.draft != draft || a.submitted != submitted {
			a.t.Errorf("draft %q, submitted %q, want %q and %q", a.draft, a.submitted, draft, submitted)
		}
	})
}

var paste = key(platform.KeyPaste)

func TestInputBehindAPasteWaitsIdle(t *testing.T) {
	a := newAccount(t)
	defer a.stop()
	a.await(a.inputArmed(tab(), paste, enter(), ctrl('2')))
	before := a.evaluations()
	a.waitIdle() // nothing runs while the clipboard is silent
	if n := a.evaluations(); n != before {
		t.Fatalf("%d evaluations while waiting", n-before)
	}
	a.want()
	a.b.Reply()
	a.waitIdle()
	a.want("submit new", "viewer")
	a.names("new", "new")
}

func TestAFailedPasteLetsTheRestGoOn(t *testing.T) {
	a := newAccount(t)
	defer a.stop()
	a.b.SetClipboard(func(c *fake.Clipboard) { c.Empty, c.Hold = true, false })
	a.input(tab(), key(platform.KeyEnd), paste, typed("s"), enter())
	a.waitIdle()
	a.want("submit users")
}

// The answer, Escape and focus loss decide a paste in the order they arrive,
// even when one frame sees two of them.
func TestTheFirstOfAnswerEscapeAndFocusLossDecides(t *testing.T) {
	lost := platform.Input{Kind: platform.FocusLost}
	for name, c := range map[string]struct {
		events           []platform.Input
		commands         []string
		draft, submitted string
	}{
		"answer, Escape":     {[]platform.Input{answer("new"), escape()}, []string{"submit new"}, "new", "new"},
		"Escape, answer":     {[]platform.Input{escape(), answer("new")}, nil, "user", "user"},
		"answer, focus loss": {[]platform.Input{answer("new"), lost}, []string{"submit new"}, "new", "new"},
		"focus loss, answer": {[]platform.Input{lost, answer("new")}, nil, "user", "user"},
	} {
		t.Run(name, func(t *testing.T) {
			a := newAccount(t)
			defer a.stop()
			a.await(a.inputArmed(tab(), paste, enter()))
			a.input(c.events...)
			a.waitIdle()
			a.want(c.commands...)
			a.names(c.draft, c.submitted)
			if name == "focus loss, answer" {
				a.reset()
				a.input(focusGained, typed("x"), enter()) // the selection is still there
				a.waitIdle()
				a.want("submit x")
			}
		})
	}
}

func TestEscapeEndsTheWaitBeforeTheAnswer(t *testing.T) {
	a := newAccount(t)
	defer a.stop()
	a.await(a.inputArmed(tab(), paste, enter(), ctrl('R')))
	a.input(escape(), ctrl('2'))
	a.waitIdle()
	a.want("viewer")
	a.b.Reply()
	a.waitIdle()
	a.want("viewer")
	a.names("user", "user")
}

func TestRemovalAndReplacementEndTheWait(t *testing.T) {
	for _, remove := range []bool{true, false} {
		a := newAccount(t)
		a.await(a.inputArmed(tab(), paste, enter(), ctrl('R')))
		a.onUIThread(func() {
			if a.hide = remove; !remove {
				a.replace = "other"
			}
			_ = a.window.Invalidate()
		})
		a.waitIdle()
		a.input(typed("x"))
		a.waitIdle()
		if remove {
			a.names("user", "user")
		} else {
			a.onUIThread(func() {
				if a.draft != "othexr" { // the caret was after "user"
					t.Errorf("typing gave %q", a.draft)
				}
			})
		}
		a.b.Reply()
		a.waitIdle()
		a.want()
		a.stop()
	}
}

// Text is on before a workspace has shown any field, so a burst can enter a view
// that has never been drawn.
func TestTypingIntoAViewNotYetShown(t *testing.T) {
	w, first := NewWorkspace(), ""
	w.Add("a", "A", func(f *Frame) { f.Label("a") })
	w.Add("b", "B", func(f *Frame) {
		if text, changed := f.Input("name", "Name", first); changed {
			first = text
		}
	})
	c := runCore(t, func(_ *coreBench, f *Frame) { f.Workspace("main", Layout{Flex: 1}, w) })
	defer c.stop()
	c.input(focusGained, tab(), key(platform.KeySpace), keyUp(platform.KeySpace))
	c.waitIdle()
	states := c.b.TextInputs(c.id())
	if len(states) == 0 || !states[len(states)-1].On {
		t.Fatalf("text is off: %+v", states)
	}
	c.input(append([]platform.Input{key(platform.KeyArrowDown), enter(), tab()}, word("word")...)...)
	c.waitIdle()
	c.onUIThread(func() {
		if first != "word" {
			t.Errorf("typed %q", first)
		}
	})
	// The editor's caret and draft reach the backend, and leaving clears them.
	states = c.b.TextInputs(c.id())
	if last := states[len(states)-1]; last.Target == 0 || last.Caret.Dy() < 10 {
		t.Fatalf("text state %+v", last)
	}
	c.input(escape())
	c.waitIdle()
	states = c.b.TextInputs(c.id())
	if last := states[len(states)-1]; !last.On || last.Target != 0 {
		t.Fatalf("text state after Escape %+v", last)
	}
	if n := len(c.b.ActionKeys(c.id())); n != 0 {
		t.Fatalf("%d changes to shortcut delivery", n)
	}
}

// A key that arrives before the follow-up frame meets the draft the application
// kept, and the window settles afterwards.
func TestKeysWaitForTheDraftTheApplicationKept(t *testing.T) {
	value, next := "", word("bcd")
	var c *coreBench
	c = runCore(t, func(_ *coreBench, f *Frame) {
		if out, changed := f.Input("f", "F", value); changed {
			value = strings.ToUpper(out)
			if len(next) > 0 { // queued behind this frame, ahead of the follow-up
				c.b.Emit(platform.Event{Kind: platform.InputReceived, Window: c.id(), Input: next[0]})
				next = next[1:]
			}
		}
	})
	defer c.stop()
	c.input(focusGained, tab(), typed("a"))
	c.waitIdle()
	c.onUIThread(func() {
		if value != "ABCD" {
			t.Errorf("kept %q", value)
		}
	})
	before := c.evaluations()
	c.waitIdle()
	if n := c.evaluations(); n != before {
		t.Fatalf("%d evaluations in a settled window", n-before)
	}
}
