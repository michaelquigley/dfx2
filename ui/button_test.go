package ui

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// button records one button and logs its activations under name.
func (b *bench) button(f *Frame, key, name string) bool {
	if f.Button(key, name) {
		b.commands = append(b.commands, name)
		return true
	}
	return false
}

func space() platform.Input   { return key(platform.KeySpace) }
func unspace() platform.Input { return keyUp(platform.KeySpace) }

func TestButtonActivatesOnAReleaseInsideAndCancelsOtherwise(t *testing.T) {
	b := newBench(t, func(b *bench, f *Frame) { b.button(f, "go", "go") })
	x, y := b.center("go")
	b.send(down(x, y))
	b.frame()
	b.want()
	if it := itemOf(t, b.c, "go"); !it.pressed || b.c.focus != "go" {
		t.Fatalf("press did not show pressed and focus: %+v focus=%q", it, b.c.focus)
	}
	b.send(up(x, y))
	b.settle()
	b.want("go")
	b.frame()
	b.want("go") // an activation is an event: nothing replays it

	cancels := map[string][]platform.Input{
		"release outside": {down(x, y), motion(900, 900), up(900, 900)},
		"focus loss":      {down(x, y), {Kind: platform.FocusLost}, up(x, y)},
		"capture loss":    {down(x, y), {Kind: platform.CaptureLost}, up(x, y)},
		"tab":             {down(x, y), tab(), up(x, y)},
		"right button": {{Kind: platform.PointerDown, Button: platform.ButtonRight, X: x, Y: y},
			{Kind: platform.PointerUp, Button: platform.ButtonRight, X: x, Y: y}},
	}
	for name, events := range cancels {
		b.send(events...)
		b.settle()
		b.frame()
		if len(b.commands) != 1 {
			t.Fatalf("%s activated: %q", name, b.commands)
		}
		if itemOf(t, b.c, "go").pressed {
			t.Fatalf("%s left the button pressed", name)
		}
	}
}

func TestFocusedSpaceActivatesOnceOnRelease(t *testing.T) {
	b := newBench(t, func(b *bench, f *Frame) { b.button(f, "go", "go") })
	b.send(tab(), space(), space(), space()) // held, with auto-repeat
	b.settle()
	b.want()
	if !itemOf(t, b.c, "go").pressed {
		t.Fatal("held Space not shown pressed")
	}
	b.send(unspace())
	b.settle()
	b.want("go")
	b.send(unspace()) // a stray release activates nothing
	b.settle()
	b.want("go")
}

func TestTwoQueuedActivationsOfOneButtonAreTwoEvaluations(t *testing.T) {
	evaluations := 0
	b := newBench(t, func(b *bench, f *Frame) { evaluations++; b.button(f, "go", "go") })
	evaluations = 0
	x, y := b.center("go")
	b.send(down(x, y), up(x, y), down(x, y), up(x, y))
	b.frame()
	b.want("go")
	b.settle()
	b.want("go", "go")
	if evaluations != 2 {
		t.Fatalf("%d evaluations for two activations", evaluations)
	}
}

// Pointer and keyboard activations share the one-per-evaluation limit, across
// buttons, and arrive in input order.
func TestMixedPointerAndSpaceActivationsTakeTurnsInInputOrder(t *testing.T) {
	b := newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 8}, func(f *Frame) {
			b.button(f, "a", "a")
			b.button(f, "b", "b")
		})
	})
	x, y := b.center("a")
	b.send(down(x, y), up(x, y), tab(), space(), unspace())
	b.frame()
	b.want("a")
	b.frame()
	b.want("a", "b")
	if len(b.queue) != 0 {
		t.Fatalf("%d events left", len(b.queue))
	}
}

// Dependent actions keep their input order even when the view records the
// buttons in the opposite order.
func TestActivationsFollowInputOrderNotViewOrder(t *testing.T) {
	items := []string{"a", "b"}
	selected := "a"
	b := newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 8}, func(f *Frame) {
			if b.button(f, "remove", "remove") {
				items = slices.DeleteFunc(items, func(id string) bool { return id == selected })
			}
			if b.button(f, "select-b", "select b") {
				selected = "b"
			}
		})
	})
	sx, sy := b.center("select-b")
	rx, ry := b.center("remove")
	b.send(down(sx, sy), up(sx, sy), down(rx, ry), up(rx, ry))
	b.settle()
	b.want("select b", "remove")
	if !slices.Equal(items, []string{"a"}) {
		t.Fatalf("items %q, want B removed", items)
	}
}

// A release deferred by the per-window limit keeps the target it was resolved
// against, even after the evaluation that deferred it moved another button
// under the pointer.
func TestDeferredReleaseKeepsItsButtonAcrossReorder(t *testing.T) {
	order := []string{"a", "b"}
	b := newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 8}, func(f *Frame) {
			for _, id := range order {
				f.Scope(id, func(f *Frame) { b.button(f, "go", "Panel "+id) })
			}
		})
	})
	original := rectOf(t, b.c, "a/go")
	x, y := b.center("a/go")
	b.send(down(x, y), up(x, y), down(x, y), up(x, y))
	order = []string{"b", "a"} // the first evaluation records B where A was
	b.frame()
	b.want("Panel a")
	if len(b.queue) != 1 {
		t.Fatalf("remaining events %d, want the deferred release", len(b.queue))
	}
	at := image.Pt(int(x*b.scale), int(y*b.scale))
	if moved := rectOf(t, b.c, "b/go"); !at.In(moved) || at.In(rectOf(t, b.c, "a/go")) {
		t.Fatalf("layout did not move B to the click: b=%v a=%v, original a=%v", moved, rectOf(t, b.c, "a/go"), original)
	}
	b.settle()
	b.frame()
	b.want("Panel a", "Panel a")
}

func TestADeferredReleaseWhoseButtonIsRemovedActivatesNothing(t *testing.T) {
	order := []string{"a", "b"}
	b := newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 8}, func(f *Frame) {
			for _, id := range order {
				f.Scope(id, func(f *Frame) { b.button(f, "go", id) })
			}
		})
	})
	x, y := b.center("a/go")
	b.send(down(x, y), up(x, y), down(x, y), up(x, y))
	b.frame()
	b.want("a")
	order = []string{"b"} // gone before the deferred release is retried
	b.settle()
	b.frame()
	b.want("a") // B, now under the pointer, inherits nothing
}

func TestAnActivationWhoseButtonLeavesThatEvaluationIsDropped(t *testing.T) {
	shown := true
	b := newBench(t, func(b *bench, f *Frame) {
		if shown {
			b.button(f, "gone", "gone")
		}
		b.button(f, "stay", "stay")
	})
	x, y := b.center("gone")
	b.send(down(x, y), up(x, y))
	shown = false
	b.frame()
	b.want()
	// The dropped activation holds no slot: the next one is admitted at once.
	sx, sy := b.center("stay")
	b.send(down(sx, sy), up(sx, sy))
	b.frame()
	b.want("stay")
}

// A Space hold cannot carry across traversal, whether or not a control had
// focus when it began. Only a fresh press arms the new focus.
func TestSpaceHeldAcrossTraversalNeverActivates(t *testing.T) {
	for _, focused := range []bool{true, false} {
		for _, move := range []platform.Input{tab(), shiftTab()} {
			name := fmt.Sprintf("focused=%t/shift=%t", focused, move.Modifiers != 0)
			t.Run(name, func(t *testing.T) {
				b := newBench(t, func(b *bench, f *Frame) {
					f.Row(Layout{Gap: 8}, func(f *Frame) {
						b.button(f, "a", "a")
						b.button(f, "b", "b")
					})
				})
				if focused {
					b.send(tab()) // a
				}
				b.send(space(), move, space(), space(), unspace())
				b.settle()
				b.frame()
				b.want()
				target := b.c.focus
				if target == "" {
					t.Fatal("traversal focused nothing")
				}
				if itemOf(t, b.c, target).pressed {
					t.Fatal("a repeat armed the new focus")
				}
				b.send(space(), unspace())
				b.settle()
				b.want(target)
			})
		}
	}
	// Checkboxes share the one Space hold.
	muted := false
	b := newBench(t, func(b *bench, f *Frame) {
		b.button(f, "a", "a")
		b.checkbox(f, "m", &muted)
	})
	b.send(tab(), space(), tab(), space(), unspace())
	b.settle()
	b.want()
	b.send(space(), unspace())
	b.settle()
	b.want("m=true")
}

func TestASpaceHoldEndsWithWindowFocus(t *testing.T) {
	b := newBench(t, func(b *bench, f *Frame) { b.button(f, "go", "go") })
	// The release went to another window. Back here, a press is fresh.
	b.send(tab(), space(), platform.Input{Kind: platform.FocusLost}, platform.Input{Kind: platform.FocusGained},
		space(), unspace())
	b.settle()
	b.want("go")
}

func TestButtonsJoinTraversalInRecordedOrder(t *testing.T) {
	muted, gain := false, 0.5
	b := newBench(t, func(b *bench, f *Frame) {
		b.button(f, "a", "a")
		b.checkbox(f, "m", &muted)
		b.fader(f, "g", &gain)
		b.button(f, "z", "z")
	})
	var seen []string
	for range 5 {
		b.send(tab())
		b.settle()
		seen = append(seen, b.c.focus)
	}
	if want := []string{"a", "m", "g", "z", "a"}; !slices.Equal(seen, want) {
		t.Fatalf("focus order %q, want %q", seen, want)
	}
	if !itemOf(t, b.c, "a").focused {
		t.Fatal("focused button not marked")
	}
}

// Focus and activation follow scoped identity across reorder; removal clears
// them, and a restored button starts fresh.
func TestScopedButtonsKeepIdentityAcrossReorderAndRemoval(t *testing.T) {
	order := []string{"a", "b"}
	counts := map[string]int{}
	b := newBench(t, func(b *bench, f *Frame) {
		f.Column(Layout{Gap: 8}, func(f *Frame) {
			for _, id := range order {
				f.Scope(id, func(f *Frame) {
					if b.button(f, "add", id) {
						counts[id]++
					}
				})
			}
		})
	})
	x, y := b.center("a/add")
	b.send(down(x, y), up(x, y))
	b.settle()
	order = []string{"b", "a"}
	b.frame()
	b.send(space(), unspace())
	b.settle()
	b.want("a", "a")
	if b.c.focus != "a/add" {
		t.Fatalf("focus %q did not follow identity", b.c.focus)
	}
	order = []string{"b"}
	b.frame()
	if b.c.focus != "" {
		t.Fatalf("removal kept focus %q", b.c.focus)
	}
	b.send(space(), unspace())
	b.settle()
	order = []string{"b", "a"}
	b.frame()
	b.want("a", "a")
	if counts["a"] != 2 || itemOf(t, b.c, "a/add").focused {
		t.Fatalf("counts %v, restored focus %t", counts, itemOf(t, b.c, "a/add").focused)
	}
}

// Handling the activation before recording what it changes shows the result in
// the same evaluation, with no further frame.
func TestActivationIsVisibleInTheEvaluationThatReportsIt(t *testing.T) {
	count, evaluations := 0, 0
	b := newBench(t, func(b *bench, f *Frame) {
		evaluations++
		if f.Button("add", "Add one") {
			count++
		}
		f.Label(fmt.Sprintf("Count: %d", count))
	})
	evaluations = 0
	x, y := b.center("add")
	b.send(down(x, y), up(x, y))
	b.frame()
	if evaluations != 1 || len(b.queue) != 0 {
		t.Fatalf("%d evaluations, %d events left", evaluations, len(b.queue))
	}
	if got := b.c.last.items[1].name; got != "Count: 1" {
		t.Fatalf("label %q after one activation", got)
	}
}

func TestButtonMeasuresItsLabelAndWrapsAndClipsWhenNarrow(t *testing.T) {
	label := "A button label long enough to need several lines in a narrow window"
	b := newBench(t, func(b *bench, f *Frame) { b.button(f, "short", "OK"); b.button(f, "long", label) })
	short := rectOf(t, b.c, "short")
	if short.Dx() >= 100 || short.Dy() < 24 {
		t.Fatalf("short button %v", short)
	}
	b.width = 120
	b.frame()
	long := rectOf(t, b.c, "long")
	if long.Max.X > b.width-int(padding) || long.Dy() <= 2*short.Dy() {
		t.Fatalf("narrow long button %v in a %d window, short %v", long, b.width, short)
	}
	// A single unbreakable word is clipped to its button.
	label = "Unbreakablebuttonlabelthatcannotwrap"
	b.frame()
	long = rectOf(t, b.c, "long")
	if long.Max.X > b.width-int(padding) {
		t.Fatalf("unbreakable label widened its button to %v", long)
	}
	for i, cmd := range b.c.last.commands {
		if cmd.op == opClip && cmd.rect == long {
			if b.c.last.commands[i+1].rect != long {
				t.Fatalf("button face %v escapes its clip %v", b.c.last.commands[i+1].rect, long)
			}
			return
		}
	}
	t.Fatal("button not clipped to its rectangle")
}
