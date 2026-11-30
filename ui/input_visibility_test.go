package ui

import (
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// The second column stays in the record when a narrow surface clips it away.
func visibilityBench(t *testing.T, r role) *bench {
	values := [2]float64{0.5, 0.5}
	checks := [2]bool{}
	return newBench(t, func(b *bench, f *Frame) {
		f.Row(Layout{Gap: 10}, func(f *Frame) {
			for i, name := range []string{"a", "b"} {
				f.Column(Layout{MinWidth: 160, Width: 160}, func(f *Frame) {
					switch r {
					case roleButton:
						b.button(f, name, name)
					case roleCheckbox:
						b.checkbox(f, name, &checks[i])
					case roleFader:
						b.fader(f, name, &values[i])
					}
				})
			}
		})
	})
}

func TestKeyboardSkipsFullyClippedControls(t *testing.T) {
	for name, r := range map[string]role{"button": roleButton, "checkbox": roleCheckbox, "fader": roleFader} {
		t.Run(name, func(t *testing.T) {
			b := visibilityBench(t, r)
			b.width = 180
			b.frame()
			if !b.c.hits[1].visible.Empty() || b.c.hits[0].visible.Empty() {
				t.Fatalf("expected only A visible: %+v", b.c.hits)
			}
			for _, event := range []platform.Input{tab(), tab(), shiftTab()} {
				b.send(event)
				b.settle()
				if b.c.focus != "a" {
					t.Fatalf("focus %q, want visible A", b.c.focus)
				}
			}
			// Partial clipping still permits focus and keyboard input.
			b.width = 210
			b.frame()
			h := b.c.hits[1]
			if h.visible.Empty() || h.visible == h.rect {
				t.Fatalf("expected partially visible B: %+v", h)
			}
			b.send(tab(), key(platform.KeyEnd), space(), unspace())
			b.settle()
			if b.c.focus != "b" || len(b.commands) != 1 {
				t.Fatalf("partial control: focus=%q commands=%v", b.c.focus, b.commands)
			}
		})
	}
}

func TestFocusedClippedControlsIgnoreKeyboardEdits(t *testing.T) {
	for name, r := range map[string]role{"button": roleButton, "checkbox": roleCheckbox, "fader": roleFader} {
		t.Run(name, func(t *testing.T) {
			b := visibilityBench(t, r)
			b.send(tab(), tab())
			b.settle()
			if b.c.focus != "b" {
				t.Fatal("B not focused")
			}
			b.width = 180
			b.frame()
			b.send(key(platform.KeyEnd), space(), unspace())
			b.settle()
			b.want()
		})
	}
}

func TestClippingCancelsArmedSpaceEvenAfterRestore(t *testing.T) {
	for name, r := range map[string]role{"button": roleButton, "checkbox": roleCheckbox} {
		t.Run(name, func(t *testing.T) {
			b := visibilityBench(t, r)
			b.send(tab(), tab(), space())
			b.settle()
			if b.c.spaceHeld != "b" {
				t.Fatal("B not armed")
			}
			b.width = 180
			b.frame()
			b.width = 400
			b.frame()
			b.send(space(), unspace()) // a repeat cannot rearm after restoration
			b.settle()
			b.want()
			b.send(space(), unspace())
			b.settle()
			if len(b.commands) != 1 {
				t.Fatalf("fresh press: commands=%v", b.commands)
			}
		})
	}
}
