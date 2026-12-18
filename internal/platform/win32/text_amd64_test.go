package win32

import (
	"errors"
	"fmt"
	"image"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf16"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// textModel adds to the system model what text needs: TranslateMessage posting a
// press's characters, an input method, the thread's dead key and a clipboard.
// It is a model, not Windows.
type textModel struct {
	*systemModel
	w       *window
	posts   map[uintptr][]message // the messages a virtual key's press posts
	calls   []string
	result  string
	native  []string // what reached DefWindowProc
	clip    string
	refuse  error
	reading chan bool // the clipboard's owner, once it answers
}

func newTextModel(t *testing.T) *textModel {
	f := &textModel{systemModel: model(t), posts: make(map[uintptr][]message), reading: make(chan bool, 1)}
	layout := uintptr(usLayout)
	installLayouts(f.systemModel, &layout)
	dispatch := f.api.dispatch
	f.api.dispatch = func(m *message, translate bool) {
		if translate && m.id == wmKeyDown {
			for _, post := range f.posts[m.wparam] {
				post.hwnd, post.lparam = m.hwnd, m.lparam
				f.enqueue(post)
			}
		}
		dispatch(m, translate)
	}
	f.api.defWindow = func(hwnd, msg, wp, lp uintptr) uintptr {
		if msg == wmNCCreate {
			return 1
		}
		if msg >= wmChar && msg <= wmIMEComposition {
			f.native = append(f.native, fmt.Sprintf("%x:%x", msg, lp))
		}
		return 0
	}
	f.api.imeAttach = func(_ uintptr, on bool) { f.calls = append(f.calls, fmt.Sprintf("attach %t", on)) }
	f.api.imePlace = func(_ uintptr, at point) { f.calls = append(f.calls, fmt.Sprintf("at %d,%d", at.x, at.y)) }
	f.api.imeCancel = func(hwnd uintptr) {
		f.calls = append(f.calls, "cancel")
		windowMessage(&f.api, hwnd, wmIMEComposition, 0, gcsResultStr) // some commit instead
		windowMessage(&f.api, hwnd, wmIMEEndComposition, 0, 0)
	}
	f.api.imeResult = func(uintptr) []uint16 { return utf16.Encode([]rune(f.result)) }
	f.api.clearDeadKey = func() { f.calls = append(f.calls, "clear") }
	f.api.clipboardWrite = func(_ uintptr, units []uint16) error {
		if f.refuse == nil {
			f.clip = string(utf16.Decode(units))
		}
		return f.refuse
	}
	f.api.clipboardRead = func() ([]uint16, bool) { return utf16.Encode([]rune("日本\r\n")), <-f.reading }
	f.w = openContent(t, f.systemModel, 7, 100, 100)
	f.events = nil
	return f
}

func characters(id uint32, text string) (posts []message) {
	for _, unit := range utf16.Encode([]rune(text)) {
		posts = append(posts, message{id: id, wparam: uintptr(unit)})
	}
	return posts
}

func (f *textModel) target(t *testing.T, target uint64) {
	t.Helper()
	if err := f.b.SetTextInput(7, platform.TextInput{On: true, Target: target, Caret: image.Rect(30, 40, 31, 60)}); err != nil {
		t.Fatal(err)
	}
}

func (f *textModel) said() string {
	var out []string
	for _, in := range f.inputs() {
		switch {
		case in.Composed:
			out = append(out, fmt.Sprintf("%s@%d", in.Text, in.Target))
		case in.Kind == platform.TextCommitted && in.Repeat:
			out = append(out, in.Text+"+")
		case in.Kind == platform.TextCommitted:
			out = append(out, in.Text)
		default:
			out = append(out, fmt.Sprintf("%d:%d", in.Kind, in.Key))
		}
	}
	f.events = nil
	return strings.Join(out, " ")
}

// The character is fetched with its press, so nothing already queued overtakes
// it in either pump path. The model posts it behind the Enter that submits.
func TestTheLastLetterPrecedesEnterInBothPumpPaths(t *testing.T) {
	for _, preDispatch := range []bool{false, true} {
		f := newTextModel(t)
		f.target(t, 1)
		f.posts['S'], f.posts[vkReturn] = characters(wmChar, "s"), characters(wmChar, "\r")
		f.posts[0xe7] = characters(wmChar, "😀") // VK_PACKET, as SendInput types Unicode
		for _, vk := range []uintptr{0xe7, 'S', vkReturn} {
			f.enqueue(message{hwnd: f.w.hwnd, id: wmKeyDown, wparam: vk, lparam: keyLP(31, false, false, false)})
		}
		for range 8 {
			if preDispatch {
				if err := f.b.Wake(); err != nil {
					t.Fatal(err)
				}
			}
			if len(f.queue) == 0 {
				break
			}
			if err := f.b.Pump(); err != nil {
				t.Fatal(err)
			}
		}
		want := fmt.Sprintf("😀 s %d:%d", platform.KeyDown, platform.KeyEnter)
		if got := f.said(); got != want {
			t.Errorf("pre-dispatch %t: %q, want %q", preDispatch, got, want)
		}
	}
}

func TestCharactersThatAreNotText(t *testing.T) {
	f := newTextModel(t)
	char := func(unit uint16, repeat bool, keys ...int32) {
		f.keysDown = held(keys...)
		windowMessage(&f.api, f.w.hwnd, wmChar, uintptr(unit), keyLP(30, false, false, repeat))
	}
	char('a', false)
	if got := f.said(); got != "" || len(f.native) != 1 {
		t.Fatalf("with text off: %q, native %v", got, f.native)
	}
	f.target(t, 1)
	char(0x01, false, vkControl)        // Ctrl+A
	char(0x08, false)                   // Backspace
	char(0x7f, false, vkControl)        // Ctrl+Backspace
	char(' ', false, vkControl)         // Ctrl+Space
	char('@', false, vkControl, vkMenu) // AltGr+Q
	char(0xdc00, false)                 // half a pair
	char(0xd83d, false)                 // the other half, never finished
	char('b', false)                    //
	char('b', true)                     // held
	windowMessage(&f.api, f.w.hwnd, wmKeyDown, vkBack, keyLP(14, false, false, false))
	f.keysDown = held(vkControl)
	windowMessage(&f.api, f.w.hwnd, wmKeyDown, 'Z', keyLP(44, false, false, false))
	windowMessage(&f.api, f.w.hwnd, wmKeyDown, 'S', keyLP(31, false, false, false))
	if got, want := f.said(), fmt.Sprintf("@ b b+ %d:%d %d:%d", platform.KeyDown, platform.KeyBackspace, platform.KeyDown, platform.KeyUndo); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAnInputMethodBelongsToItsTarget(t *testing.T) {
	f := newTextModel(t)
	send := func(msg, lp uintptr) { windowMessage(&f.api, f.w.hwnd, msg, 0, lp) }
	f.target(t, 0)
	f.target(t, 3)
	send(wmIMEStartComposition, 0)
	send(wmIMEComposition, 8) // unfinished text: the input method's own window shows it
	f.result = "日本"
	send(wmIMEComposition, gcsResultStr|8)
	send(wmIMEEndComposition, 0)
	if got := f.said(); got != "日本@3" {
		t.Fatalf("got %q", got)
	}
	// The result bit is gone, so DefWindowProc does not send it as characters.
	if want := []string{"10d:0", "10f:8", "10f:8", "10e:0"}; !reflect.DeepEqual(f.native, want) {
		t.Fatalf("native %v", f.native)
	}
	if want := []string{"attach false", "attach true", "at 30,40", "at 30,40"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v", f.calls)
	}

	// A press cancels, detached until the next target. A result given anyway,
	// even during the cancellation, is no one's, and never becomes characters.
	f.calls, f.result, f.native = nil, "late", nil
	send(wmIMEStartComposition, 0)
	windowMessage(&f.api, f.w.hwnd, wmLButtonDown, 0, lparam(5, 5))
	windowMessage(&f.api, f.w.hwnd, wmChar, 'x', keyLP(45, false, false, false))
	f.target(t, 4)
	if got, want := f.said(), fmt.Sprintf("%d:0 x", platform.PointerDown); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if want := []string{"at 30,40", "cancel", "attach false", "attach true", "at 30,40"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v", f.calls)
	}
	if want := []string{"10d:0", "10e:0"}; !reflect.DeepEqual(f.native, want) {
		t.Fatalf("native %v", f.native)
	}
	for name, end := range map[string]func(){
		"Tab":        func() { windowMessage(&f.api, f.w.hwnd, wmKeyDown, vkTab, keyLP(15, false, false, false)) },
		"a draft":    func() { f.target(t, 9) },
		"focus loss": func() { windowMessage(&f.api, f.w.hwnd, wmKillFocus, 0, 0) },
	} {
		f.target(t, 5)
		send(wmIMEStartComposition, 0)
		f.calls = nil
		if end(); len(f.calls) == 0 || f.calls[0] != "cancel" {
			t.Errorf("%s: calls %v", name, f.calls)
		}
	}
}

func TestADeadKeyBelongsToItsTarget(t *testing.T) {
	f := newTextModel(t)
	send := func(msg uintptr, c rune) {
		windowMessage(&f.api, f.w.hwnd, msg, uintptr(c), keyLP(40, false, false, false))
	}
	f.target(t, 3)
	send(wmDeadChar, '´')
	send(wmChar, 'é')
	send(wmChar, 'x')
	if got := f.said(); got != "é@3 x" {
		t.Fatalf("got %q", got)
	}
	f.calls = nil
	send(wmDeadChar, '´')
	windowMessage(&f.api, f.w.hwnd, wmKeyDown, vkTab, keyLP(15, false, false, false))
	send(wmDeadChar, '´') // before the next target: no one's
	if want := []string{"clear", "attach false", "clear"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %v", f.calls)
	}
	send(wmChar, 'e')
	if got := f.said(); got != fmt.Sprintf("%d:%d e", platform.KeyDown, platform.KeyTab) {
		t.Fatalf("got %q", got)
	}
}

func TestClipboardText(t *testing.T) {
	f := newTextModel(t)
	if err := f.b.WriteClipboard(7, "one\n\ttwo\n"); err != nil || f.clip != "one\r\n\ttwo\r\n\x00" {
		t.Fatalf("wrote %q: %v", f.clip, err)
	}
	f.refuse = errors.New("busy")
	if f.b.WriteClipboard(7, "x") == nil {
		t.Fatal("a refusal was not reported")
	}
	// The answer comes with a wake from another thread, ahead of the turn.
	for _, ok := range []bool{true, false} {
		f.events = nil
		if err := f.b.ReadClipboard(7, 9); err != nil {
			t.Fatal(err)
		}
		if len(f.queue) != 0 {
			t.Fatal("answered while the clipboard's owner was busy")
		}
		f.reading <- ok
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
			f.queueMu.Lock()
			n := len(f.queue)
			f.queueMu.Unlock()
			if n > 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("no wake")
			}
		}
		if err := f.b.Pump(); err != nil {
			t.Fatal(err)
		}
		if len(f.events) != 2 || f.events[1].Kind != platform.Wake {
			t.Fatalf("events %+v", f.events)
		}
		if in := f.events[0].Input; in.Kind != platform.ClipboardText || in.Request != 9 || in.Failed == ok || in.Text != "日本\r\n" {
			t.Fatalf("answer %+v", in)
		}
	}
}

// A read that outlives its window is dropped. The worker checks the window while
// the actual close path marks it, so the race detector sees both.
func TestAClipboardReadThatOutlivesItsWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newTextModel(t)
		if err := f.b.ReadClipboard(7, 10); err != nil {
			t.Fatal(err)
		}
		f.reading <- true // the worker goes on while the window closes
		windowMessage(&f.api, f.w.hwnd, wmClose, 0, 0)
		synctest.Wait()
		if len(f.events) != 1 || f.events[0].Kind != platform.CloseRequested {
			t.Fatalf("events %+v", f.events)
		}
		f.events = nil
		for len(f.queue) > 0 { // a wake from a worker that looked first
			if err := f.b.Pump(); err != nil {
				t.Fatal(err)
			}
		}
		for _, e := range f.events {
			if e.Input.Kind == platform.ClipboardText {
				t.Fatalf("a closed window got its answer: %+v", e)
			}
		}
	})
}
