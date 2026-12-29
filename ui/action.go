package ui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// Action is a keyboard shortcut bound to an application operation. Keys names
// one chord: modifiers Ctrl, Shift and Alt, case-insensitive, joined by "+"
// to one key. Keys are letters A–Z, digits, the punctuation - = [ ] ; ' , . /
// \ and `, F1–F12, Space, Enter (Return), Esc (Escape), Tab, Backspace, Delete
// (Del), Left, Right, Up, Down, Home, End, PageUp (PgUp) and PageDown (PgDn).
//
// A letter names a key and its Shift is explicit: Ctrl+S and Ctrl+Shift+S are
// different actions. A digit or punctuation key names the symbol under the
// active keyboard layout, and Shift the layout needs to produce it is part of
// the symbol: on a German layout, Ctrl+Shift+0 types "=" and so matches
// Ctrl+=. Other modifiers match exactly.
type Action struct {
	ID      string
	Keys    string
	Handler func()
	// Enabled, when set, is asked on the UI thread whether the action may run
	// now. It should only read application state. A disabled action leaves its
	// chord to an enclosing region or the window's actions.
	Enabled func() bool
	// Repeat lets a held key repeat the action at the native key-repeat rate.
	// Without it, only the first press runs it.
	Repeat bool
}

// ActionRegistry holds actions registered during application setup. Register
// actions before attaching the registry with Window.SetActions or
// Frame.ActionRegion; once it is attached, use it only on the UI thread. One
// registry may serve several windows and regions.
type ActionRegistry struct {
	actions []binding
}

type binding struct {
	Action
	chord platform.Chord
}

// NewActionRegistry returns an empty registry.
func NewActionRegistry() *ActionRegistry { return &ActionRegistry{} }

// Register binds keys to handler under a stable id. It returns an error for an
// empty or duplicate id, a nil handler, keys that do not parse, or a chord
// another action in this registry already uses, enabled or not. The same chord
// in another registry is a legal override, resolved by routing.
func (r *ActionRegistry) Register(id, keys string, handler func()) error {
	return r.RegisterAction(Action{ID: id, Keys: keys, Handler: handler})
}

// MustRegister is Register for setup code, panicking on an error.
func (r *ActionRegistry) MustRegister(id, keys string, handler func()) {
	if err := r.Register(id, keys, handler); err != nil {
		panic(err)
	}
}

// RegisterAction registers a copy of action, with Register's errors. Later
// changes to the caller's value do not affect the registry.
func (r *ActionRegistry) RegisterAction(action Action) error {
	if action.ID == "" {
		return errors.New("dfx2 ui: action requires an id")
	}
	if action.Handler == nil {
		return fmt.Errorf("dfx2 ui: action %q requires a handler", action.ID)
	}
	chord, err := parseChord(action.Keys)
	if err != nil {
		return fmt.Errorf("dfx2 ui: action %q: %w", action.ID, err)
	}
	for _, existing := range r.actions {
		if existing.ID == action.ID {
			return fmt.Errorf("dfx2 ui: duplicate action id %q", action.ID)
		}
		if existing.chord == chord {
			return fmt.Errorf("dfx2 ui: action %q: keys %q conflict with action %q", action.ID, action.Keys, existing.ID)
		}
	}
	r.actions = append(r.actions, binding{Action: action, chord: chord})
	return nil
}

// lookup returns the action bound to chord, if any, enabled or not.
func (r *ActionRegistry) lookup(chord platform.Chord) *binding {
	if r == nil {
		return nil
	}
	for i := range r.actions {
		if r.actions[i].chord == chord {
			return &r.actions[i]
		}
	}
	return nil
}

// named returns the action registered under id, if any, enabled or not.
func (r *ActionRegistry) named(id string) *binding {
	if r == nil {
		return nil
	}
	for i := range r.actions {
		if r.actions[i].ID == id {
			return &r.actions[i]
		}
	}
	return nil
}

func (a *binding) enabled() bool { return a.Enabled == nil || a.Enabled() }

var namedKeys = map[string]platform.Key{
	"space": platform.KeySpace, "enter": platform.KeyEnter, "return": platform.KeyEnter,
	"esc": platform.KeyEscape, "escape": platform.KeyEscape, "tab": platform.KeyTab,
	"backspace": platform.KeyBackspace, "delete": platform.KeyDelete, "del": platform.KeyDelete,
	"left": platform.KeyArrowLeft, "right": platform.KeyArrowRight, "up": platform.KeyArrowUp, "down": platform.KeyArrowDown,
	"home": platform.KeyHome, "end": platform.KeyEnd,
	"pageup": platform.KeyPageUp, "pgup": platform.KeyPageUp, "pagedown": platform.KeyPageDown, "pgdn": platform.KeyPageDown,
}

// parseChord reads dfx's shortcut strings: modifiers, then one key, joined by
// "+". There is no escape for a "+" key and no chord sequence.
func parseChord(keys string) (platform.Chord, error) {
	parts := strings.Split(keys, "+")
	var chord platform.Chord
	for _, part := range parts[:len(parts)-1] {
		var m platform.Modifiers
		switch strings.ToLower(part) {
		case "ctrl":
			m = platform.ModControl
		case "shift":
			m = platform.ModShift
		case "alt":
			m = platform.ModAlt
		case "super", "cmd", "win":
			return chord, fmt.Errorf("keys %q: the %s modifier is not supported", keys, part)
		default:
			return chord, fmt.Errorf("keys %q: unknown modifier %q", keys, part)
		}
		if chord.Modifiers&m != 0 {
			return chord, fmt.Errorf("keys %q: modifier %q repeated", keys, part)
		}
		chord.Modifiers |= m
	}
	name := parts[len(parts)-1]
	switch lower := strings.ToLower(name); {
	case len(name) == 1 && platform.IsShortcutSymbol(platform.Key(strings.ToUpper(name)[0])):
		chord.Key = platform.Key(strings.ToUpper(name)[0])
	case namedKeys[lower] != 0:
		chord.Key = namedKeys[lower]
	case len(lower) >= 2 && lower[0] == 'f':
		if n, err := strconv.Atoi(lower[1:]); err == nil && n >= 1 && n <= 12 && lower[1] != '0' {
			chord.Key = platform.KeyF1 + platform.Key(n-1)
		}
	}
	if chord.Key == 0 {
		return chord, fmt.Errorf("keys %q: unknown key %q", keys, name)
	}
	return chord, nil
}
