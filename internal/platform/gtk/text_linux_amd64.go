package gtk

import (
	"errors"
	"math"
	"strings"
	"sync"
	"unsafe"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// Text input and the clipboard. A GtkIMContext turns key events into text while
// an editor has focus. Everything here runs on the UI thread, and every native
// string is copied before its callback returns.

// textState is a content window's input method and what it is doing.
type textState struct {
	platform.TextInput
	context uintptr // GtkIMMulticontext, created with the first text state that is on
	client  bool    // it knows the area's native window
	entered bool    // it has focus

	composing bool   // it shows unfinished text, or has taken a dead key
	dead      bool   // only the latter, so nothing will say when it is over
	ended     bool   // it has just stopped, so a commit may still be its result
	owner     uint64 // the target under which that composition began
	canceled  bool   // a composition was canceled: until the next key, commits are its late results

	filtering bool             // inside filter_keypress, which collects commits here
	commits   []platform.Input // in order
}

// SetTextInput takes the core's text state, in which a new target ends the
// composition of the last one.
func (b *Backend) SetTextInput(id platform.ID, t platform.TextInput) error {
	b.mu.Lock()
	w := b.windows[id]
	b.mu.Unlock()
	if w == nil || w.area == 0 || w.closing || w.destroyed {
		return nil
	}
	if t.On && w.text.context == 0 {
		if err := b.attachInputMethod(w); err != nil {
			return err
		}
	}
	if t.Target != w.text.Target {
		b.cancelComposition(w)
	}
	w.text.TextInput = t
	b.focusInputMethod(w)
	return nil
}

func (b *Backend) attachInputMethod(w *window) error {
	context := n.imNew()
	if context == 0 {
		return errors.New("gtk_im_multicontext_new returned nil")
	}
	w.text.context = context
	for name, callback := range map[string]uintptr{"commit": callbacks.commit, "preedit-changed": callbacks.preedit, "preedit-end": callbacks.preedit} {
		id := n.connect(context, name, callback, w.token, 0, 0)
		if id == 0 {
			return errors.New("GTK could not connect input method signal " + name)
		}
		w.contentSignals = append(w.contentSignals, signal{context, id})
	}
	n.imUsePreedit(context, 0) // the input method shows unfinished text itself
	return nil
}

// focusInputMethod gives the context focus while the window has it and an editor
// is the target, and tells it where the caret is.
func (b *Backend) focusInputMethod(w *window) {
	t := &w.text
	if t.context == 0 {
		return
	}
	if !t.client {
		gdk := n.widgetWindow(w.area)
		if gdk == 0 {
			return
		}
		n.imClientWindow(t.context, gdk)
		t.client = true
	}
	if enter := w.focused && t.Target != 0; enter != t.entered {
		t.entered = enter
		if enter {
			n.imFocusIn(t.context)
		} else {
			n.imFocusOut(t.context)
		}
	}
	if t.entered {
		scale := w.reported.Scale
		if scale <= 0 {
			scale = 1
		}
		at := func(v int) int32 { return int32(math.Round(float64(v) / scale)) }
		n.imCursorLocation(t.context, &[4]int32{at(t.Caret.Min.X), at(t.Caret.Min.Y), max(at(t.Caret.Dx()), 1), max(at(t.Caret.Dy()), 1)})
	}
}

// cancelComposition abandons unfinished text. Some input methods answer a reset
// by committing it, then or later, and that text is no one's. Others keep
// composing after one and take the next keys, until they lose focus. IBus under
// X11 does not even say that it is composing, so nothing here depends on that.
func (b *Backend) cancelComposition(w *window) {
	t := &w.text
	if t.context == 0 || !t.entered {
		return
	}
	t.canceled = t.composing || t.ended
	t.composing, t.ended, t.dead, t.entered = false, false, false, false
	target := t.Target
	t.Target = 0 // for what the reset commits
	n.imReset(t.context)
	n.imFocusOut(t.context)
	t.Target = target
}

// loseTarget ends composition because the event about to be delivered may move
// focus. Keys are translated without the input method until the core has
// settled who has focus.
func (b *Backend) loseTarget(w *window) {
	b.cancelComposition(w)
	w.text.Target = 0
}

// releaseInputMethod detaches the context before its window goes.
func (b *Backend) releaseInputMethod(w *window) {
	if t := &w.text; t.context != 0 && t.client {
		n.imClientWindow(t.context, 0)
		t.client = false
	}
}

// preeditChanged follows preedit-changed and preedit-end.
func (b *Backend) preeditChanged(id platform.ID, context uintptr) {
	b.mu.Lock()
	w := b.windows[id]
	b.mu.Unlock()
	if w == nil || w.closing || w.destroyed {
		return
	}
	var text uintptr
	n.imPreedit(context, &text, 0, 0)
	shows := cstring(text) != ""
	n.free(text)
	t := &w.text
	switch {
	case shows && !t.composing:
		t.composing, t.ended, t.canceled, t.owner = true, false, false, t.Target
	case shows:
		t.dead = false
	case !shows && t.composing:
		t.composing, t.ended = false, true
	}
}

// committed copies text an input method delivers, inside a key event or on its
// own.
func (b *Backend) committed(id platform.ID, text string) {
	b.mu.Lock()
	w := b.windows[id]
	b.mu.Unlock()
	if w == nil || w.closing || w.destroyed || w.text.canceled || text == "" {
		return
	}
	t := &w.text
	in := platform.Input{Kind: platform.TextCommitted, Text: text}
	if t.composing || t.ended {
		in.Composed, in.Target, t.ended = true, t.owner, false
	} else if !t.filtering {
		in.Composed, in.Target = true, t.Target // no key gave it
	}
	if t.filtering {
		t.commits = append(t.commits, in)
	} else if t.On && t.Target != 0 {
		b.sink(platform.Event{Kind: platform.InputReceived, Window: id, Input: in})
	}
}

// gdkDead reports a keysym that only starts a composition: dead accents and the
// Compose key.
func gdkDead(keyval uint32) bool { return keyval >= 0xfe50 && keyval <= 0xfe93 || keyval == 0xff20 }

// typed gives a key press its chance to be text. It returns the text to deliver
// and whether the input method kept the key for itself, so that it has no other
// effect. Without a target the key is translated directly: no composition may
// start, but ordinary typing must not wait for the core to learn of new focus.
func (b *Backend) typed(w *window, event uintptr, keyval, state uint32) (text []platform.Input, kept bool) {
	t := &w.text
	t.canceled = false
	if t.Target == 0 || t.context == 0 {
		if r := n.keyvalUnicode(keyval); state&(gdkControlMask|gdkMod1Mask|gdkMod4Mask|gdkSuperMask) == 0 &&
			r >= ' ' && r != 0x7f && !gdkDead(keyval) {
			text = []platform.Input{{Kind: platform.TextCommitted, Text: string(rune(r))}}
		}
		return text, false
	}
	if !t.composing {
		t.ended = false
	}
	before := t.composing
	t.filtering, t.commits = true, nil
	used := n.imFilter(t.context, event) != 0
	text = t.commits
	t.filtering, t.commits = false, nil
	if t.dead && (!used || len(text) > 0) {
		t.composing, t.dead = false, false
	}
	if !used {
		return text, false
	}
	composed := before || t.composing
	for _, in := range text {
		composed = composed || in.Composed
	}
	if len(text) == 0 && !composed && gdkDead(keyval) {
		// Not every input method shows a dead key as unfinished text.
		t.composing, t.dead, t.owner = true, true, t.Target
	}
	// A key kept with nothing to show for it may still be answered later, by an
	// input method in another process.
	return text, composed || len(text) == 0
}

// Clipboard. The text offered to other applications lives here, under a token
// that its native owner holds, until another owner replaces it.
var offers sync.Map

var errClipboard = errors.New("GTK clipboard refused the text")

func (b *Backend) clipboard() uintptr { return n.clipboardGet(n.atom("CLIPBOARD", 0)) }

func (b *Backend) WriteClipboard(_ platform.ID, text string) error {
	list := n.targetListNew(0, 0)
	n.targetListAddText(list, 0)
	var count int32
	table := n.targetTable(list, &count)
	n.targetListUnref(list)
	defer n.targetTableFree(table, count)
	token := uintptr(nextToken.Add(1))
	offers.Store(token, strings.ToValidUTF8(text, "�"))
	if n.clipboardSet(b.clipboard(), table, uint32(count), callbacks.clipGet, callbacks.clipClear, token) == 0 {
		offers.Delete(token)
		return errClipboard
	}
	return nil
}

// paste routes one clipboard answer.
type paste struct {
	route
	request uint64
}

// ReadClipboard answers through a callback, at once when this process owns the
// clipboard.
func (b *Backend) ReadClipboard(id platform.ID, request uint64) error {
	token := uintptr(nextToken.Add(1))
	routes.Store(token, paste{route{b, id}, request})
	n.clipboardRequest(b.clipboard(), callbacks.clipText, token)
	return nil
}

func (b *Backend) pasted(p paste, text uintptr) {
	b.mu.Lock()
	w := b.windows[p.window]
	b.mu.Unlock()
	if w == nil || w.closing || w.destroyed {
		return
	}
	b.sink(platform.Event{Kind: platform.InputReceived, Window: p.window,
		Input: platform.Input{Kind: platform.ClipboardText, Request: p.request, Text: cstring(text), Failed: text == 0}})
}

// cstring copies a borrowed NUL-terminated native string.
func cstring(p uintptr) string {
	if p == 0 {
		return ""
	}
	ptr := unsafe.Add(unsafe.Pointer(nil), p)
	n := 0
	for *(*byte)(unsafe.Add(ptr, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(ptr), n))
}
