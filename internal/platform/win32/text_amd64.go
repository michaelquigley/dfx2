package win32

import (
	"errors"
	"strings"
	"unicode/utf16"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// Text input and the clipboard. TranslateMessage posts the character a key press
// gives as a message of its own, so dispatchMessage fetches it at once: the next
// key or click must not overtake it. An input method's finished text arrives in
// WM_IME_COMPOSITION instead.

// textState is a drawn window's text input and what it is composing.
type textState struct {
	platform.TextInput
	detached  bool   // the window has no input context, so no input method takes its keys
	composing bool   // an input method is composing
	dead      bool   // the keyboard layout holds a dead key
	owner     uint64 // the target under which either began
	high      uint16 // the first half of a surrogate pair
}

// SetTextInput takes the core's text state. A new target ends the composition of
// the last one, and only a window with a target, or one without text, has an
// input method.
func (b *Backend) SetTextInput(id platform.ID, t platform.TextInput) error {
	b.mu.Lock()
	w := b.windows[id]
	b.mu.Unlock()
	if w == nil || !w.content || w.closing || w.destroyed {
		return nil
	}
	if t.Target != w.text.Target {
		b.cancelComposition(w)
	}
	w.text.TextInput = t
	b.attachInputMethod(w)
	if t.Target != 0 {
		b.placeComposition(w)
	}
	return nil
}

func (b *Backend) attachInputMethod(w *window) {
	if detached := w.text.On && w.text.Target == 0; detached != w.text.detached {
		w.text.detached = detached
		b.operation(func() { b.api.imeAttach(w.hwnd, !detached) })
	}
}

func (b *Backend) placeComposition(w *window) {
	at := w.text.Caret.Min
	b.operation(func() { b.api.imePlace(w.hwnd, point{x: int32(at.X), y: int32(at.Y)}) })
}

// cancelComposition abandons unfinished text. A result the input method gives
// anyway, even while it is being canceled, is no one's.
func (b *Backend) cancelComposition(w *window) {
	t := &w.text
	t.owner = 0
	if t.dead {
		t.dead = false
		b.api.clearDeadKey()
	}
	if t.composing {
		t.composing = false
		b.operation(func() { b.api.imeCancel(w.hwnd) })
	}
	t.high = 0
}

// loseTarget ends composition because the event about to be delivered may move
// focus. No input method takes keys until the core has settled who has it.
func (b *Backend) loseTarget(w *window) {
	if !w.text.On {
		return
	}
	b.cancelComposition(w)
	w.text.Target = 0
	b.attachInputMethod(w)
}

// textMessage handles the messages that carry text, reporting whether the window
// procedure is done with one. rest is the lParam DefWindowProc should see
// otherwise.
func (b *Backend) textMessage(w *window, msg, wp, lp uintptr) (rest uintptr, done bool) {
	t := &w.text
	if !t.On {
		return lp, false
	}
	switch msg {
	case wmDeadChar:
		if t.dead = t.Target != 0; t.dead {
			t.owner = t.Target
		} else {
			b.api.clearDeadKey() // no one's, so the next key is only itself
		}
		return lp, true
	case wmChar:
		b.character(w, uint16(wp), lp)
		return lp, true
	case wmIMEStartComposition:
		t.composing, t.owner = true, t.Target
		b.placeComposition(w)
	case wmIMEEndComposition:
		t.composing = false
	case wmIMEComposition:
		if lp&gcsResultStr == 0 {
			return lp, false
		}
		// DefWindowProc would send the result again as characters.
		if text := string(utf16.Decode(b.api.imeResult(w.hwnd))); text != "" && t.owner != 0 {
			b.send(w, platform.Input{Kind: platform.TextCommitted, Text: text, Composed: true, Target: t.owner})
		}
		lp &^= gcsResultStr
		return lp, lp == 0
	}
	return lp, false
}

// character takes one UTF-16 unit. Control characters belong to the keys that
// made them, which arrive as keys.
func (b *Backend) character(w *window, unit uint16, lp uintptr) {
	t := &w.text
	in := platform.Input{Kind: platform.TextCommitted, Repeat: lp&previouslyDown != 0}
	if t.dead {
		t.dead, in.Composed, in.Target = false, true, t.owner
	}
	high := t.high
	t.high = 0
	r := rune(unit)
	switch {
	case unit >= 0xd800 && unit < 0xdc00:
		t.high = unit
		return
	case unit >= 0xdc00 && unit < 0xe000:
		if r = utf16.DecodeRune(rune(high), r); high == 0 {
			return
		}
	case unit < ' ' || unit == 0x7f:
		return
	}
	if m := b.modifiers(); m&platform.ModControl != 0 && m&platform.ModAlt == 0 {
		return // AltGr is Ctrl and Alt together
	}
	in.Text = string(r)
	b.send(w, in)
}

// characters dispatches what translating a key press just posted.
func (b *Backend) characters(press *message, via string) {
	value, ok := routes.Load(b.api.getUserData(press.hwnd))
	if !ok {
		return
	}
	w := value.(*window)
	for w.text.On && !w.destroyed {
		var m message
		if !b.api.peekMessage(&m, press.hwnd, wmChar, wmDeadChar) {
			return
		}
		if m.id == wmQuit {
			b.quitEarly()
			return
		}
		if b.traceKeys != nil {
			b.traceKeys(via, m, false)
		}
		b.api.dispatch(&m, false)
	}
}

// editingKey is the key a text window's press has beyond the widget keys.
func (b *Backend) editingKey(wp, lp uintptr) platform.Key {
	switch wp {
	case vkBack:
		return platform.KeyBackspace
	case vkDelete:
		return platform.KeyDelete
	}
	if wp < 'A' || wp > 'Z' {
		return 0
	}
	return platform.EditingKey(b.chord(wp, lp))
}

// WriteClipboard stores text with the line breaks Windows applications expect.
func (b *Backend) WriteClipboard(id platform.ID, value string) error {
	b.mu.Lock()
	w := b.windows[id]
	b.mu.Unlock()
	if w == nil || w.destroyed {
		return errors.New("Win32 clipboard owner no longer exists")
	}
	units, err := text(strings.ReplaceAll(value, "\n", "\r\n"))
	if err != nil {
		return err
	}
	b.operation(func() { err = b.api.clipboardWrite(w.hwnd, units) })
	return err
}

// reply is a clipboard answer on its way to the UI thread.
type reply struct {
	window platform.ID
	in     platform.Input
}

// ReadClipboard reads on another thread, since the clipboard's owner may take
// its time to produce the text. The answer comes with the wake it requests.
// Nothing waits for the read: it can outlive its window, and Run, and then its
// answer is dropped. A failed wake leaves the answer for the next turn.
func (b *Backend) ReadClipboard(id platform.ID, request uint64) error {
	go func() {
		units, ok := b.api.clipboardRead()
		r := reply{id, platform.Input{Kind: platform.ClipboardText, Request: request, Text: string(utf16.Decode(units)), Failed: !ok}}
		b.mu.Lock()
		if w := b.windows[id]; b.closed || w == nil || w.closing || w.destroyed {
			b.mu.Unlock()
			return // the read outlived its window; nothing waits for it
		}
		b.replies = append(b.replies, r)
		b.mu.Unlock()
		if err := b.Wake(); err != nil {
			b.mu.Lock()
			if !b.closed && b.backendErr == nil {
				b.backendErr = err
			}
			b.mu.Unlock()
		}
	}()
	return nil
}

// answer delivers clipboard answers, just before the turn that will use them.
func (b *Backend) answer(replies []reply) {
	for _, r := range replies {
		b.mu.Lock()
		w := b.windows[r.window]
		b.mu.Unlock()
		if w != nil && !w.closing && !w.destroyed {
			b.send(w, r.in)
		}
	}
}
