package gtk

import (
	"fmt"
	"image"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// inputMethod models a GtkIMContext. It composes from a dead acute, shows the
// unfinished text, and commits the result inside the key that completes it.
type inputMethod struct {
	b       *Backend
	calls   []string
	preedit string
	onReset func()
	caret   [4]int32
}

func (m *inputMethod) show(text string) {
	m.preedit = text
	m.b.preeditChanged(7, 50)
}

// nativeString copies text to memory outside the Go heap, as native text is.
func nativeString(t *testing.T, text string) uintptr {
	t.Helper()
	page, err := syscall.Mmap(-1, 0, len(text)+1, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(page) })
	copy(page, text)
	return uintptr(unsafe.Pointer(&page[0]))
}

func installInputMethod(t *testing.T, b *Backend, events ...nativeEvent) (*inputMethod, []uintptr) {
	t.Helper()
	addresses := installEvents(t, events...)
	m := &inputMethod{b: b}
	call := func(name string) func(uintptr) {
		return func(uintptr) { m.calls = append(m.calls, name) }
	}
	n.imNew = func() uintptr { return 50 }
	n.connect = func(uintptr, string, uintptr, uintptr, uintptr, int32) uint64 { return 1 }
	n.imUsePreedit = func(_ uintptr, on int32) {
		if on != 0 {
			t.Error("asked to draw unfinished text")
		}
	}
	n.widgetWindow = func(uintptr) uintptr { return 60 }
	n.imClientWindow = func(uintptr, uintptr) {}
	n.imFocusIn, n.imFocusOut = call("in"), call("out")
	n.imReset = func(uintptr) {
		m.calls = append(m.calls, "reset")
		if m.onReset != nil {
			m.onReset()
		}
		if m.preedit != "" {
			m.show("")
		}
	}
	n.imCursorLocation = func(_ uintptr, r *[4]int32) { m.caret = *r }
	n.imPreedit = func(_ uintptr, text *uintptr, _, _ uintptr) { *text = nativeString(t, m.preedit) }
	n.free = func(uintptr) {}
	n.keyvalUnicode = func(keyval uint32) uint32 {
		if keyval < 0x100 {
			return keyval
		}
		return 0
	}
	n.imFilter = func(_, event uintptr) int32 {
		e := events[event-1]
		switch {
		case e.kind != gdkKeyPress || e.state&gdkControlMask != 0:
			return 0
		case e.keyval == 0xfe51:
			m.show("´")
		case m.preedit != "" && (e.keyval == 'e' || e.keyval == 0xff0d):
			m.show("")
			b.committed(7, "é")
		case e.keyval < 0x100:
			b.committed(7, string(rune(e.keyval)))
		default:
			return 0
		}
		return 1
	}
	return m, addresses
}

func keyPress(keyval uint32) nativeEvent { return nativeEvent{kind: gdkKeyPress, keyval: keyval} }

// said sums up what the core was sent.
func said(got []platform.Input) string {
	var out []string
	for _, in := range got {
		switch {
		case in.Composed:
			out = append(out, fmt.Sprintf("%s@%d", in.Text, in.Target))
		case in.Kind == platform.TextCommitted:
			out = append(out, in.Text)
		default:
			out = append(out, fmt.Sprintf("%d:%d", in.Kind, in.Key))
		}
	}
	return strings.Join(out, " ")
}

func textBackend(t *testing.T, events ...nativeEvent) (*Backend, *inputMethod, []uintptr, *[]platform.Input) {
	t.Helper()
	replaceNative(t)
	installKeymap(t)
	b, got := inputBackend(t)
	b.keymap = 1
	m, addresses := installInputMethod(t, b, events...)
	b.windows[7].focused = true
	return b, m, addresses, got
}

func (b *Backend) target(t *testing.T, target uint64) {
	t.Helper()
	if err := b.SetTextInput(7, platform.TextInput{On: true, Target: target}); err != nil {
		t.Fatal(err)
	}
}

func TestTypingAndCompositionBelongToTheirTarget(t *testing.T) {
	dead, e, enter, x := keyPress(0xfe51), keyPress('e'), keyPress(0xff0d), keyPress('x')
	click := nativeEvent{kind: gdkButtonPress, button: 1}
	b, m, at, got := textBackend(t, x, dead, e, dead, enter, dead, click, x, x, dead)
	b.target(t, 3)
	for _, event := range at[:5] {
		b.input(7, event)
	}
	if s := said(*got); s != "x é@3 é@3" { // Enter only confirmed
		t.Fatalf("got %q", s)
	}
	// A click ends the composition. What the reset commits is no one's, and the
	// next key is typed without the input method until a target arrives.
	*got = nil
	m.onReset = func() { b.committed(7, "late") }
	b.input(7, at[5])
	b.input(7, at[6])
	b.committed(7, "later")
	b.input(7, at[7])
	b.target(t, 4)
	b.input(7, at[8])
	if s := said(*got); s != fmt.Sprintf("%d:0 x x", platform.PointerDown) {
		t.Fatalf("got %q", s)
	}
	if want := []string{"in", "reset", "out", "in"}; !reflect.DeepEqual(m.calls, want) {
		t.Fatalf("calls %v", m.calls)
	}
	// A new draft alone cancels too, and so does losing the window's focus.
	*got = nil
	b.input(7, at[9])
	b.target(t, 5)
	b.committed(7, "stale")
	b.inputEdge(7, platform.FocusLost)
	if s := said(*got); s != fmt.Sprintf("%d:0", platform.FocusLost) || m.preedit != "" {
		t.Fatalf("got %q", s)
	}
}

// Some input methods answer a key later, or with no key at all.
func TestACommitWithoutAKeyGoesToTheTarget(t *testing.T) {
	b, _, _, got := textBackend(t)
	b.committed(7, "off")
	b.target(t, 0)
	b.committed(7, "no one")
	b.target(t, 3)
	b.committed(7, "日本")
	if s := said(*got); s != "日本@3" {
		t.Fatalf("got %q", s)
	}
}

func TestEditingKeysNeedTextAndNotActions(t *testing.T) {
	back, save := keyPress(0xff08), nativeEvent{kind: gdkKeyPress, keycode: 39, keyval: 's', state: gdkControlMask}
	tab, letter := keyPress(0xff09), keyPress('g')
	again := letter
	tab.keycode = 6
	letter.keycode, letter.time, again.keycode, again.time = 5, 1, 5, 1 // Wayland repeats keep the press's time
	handed := letter
	handed.state = ibusHandedBack
	b, _, at, got := textBackend(t, back, save, tab, letter, handed, again)
	if b.input(7, at[0]) != 0 || b.input(7, at[3]) != 0 || len(*got) != 0 {
		t.Fatalf("keys delivered with text off: %v", *got)
	}
	b.windows[7].held = nil
	b.target(t, 2)
	for _, event := range at {
		b.input(7, event)
	}
	want := []platform.Input{
		{Kind: platform.KeyDown, Key: platform.KeyBackspace},
		{Kind: platform.KeyDown, Key: platform.KeyTab},
		{Kind: platform.TextCommitted, Text: "g"},
		{Kind: platform.TextCommitted, Text: "g"}, // the same press, handed back
		{Kind: platform.TextCommitted, Text: "g", Repeat: true},
	}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("got %+v\nwant %+v", *got, want)
	}
}

func TestTheCaretIsReportedInLogicalUnits(t *testing.T) {
	b, m, _, _ := textBackend(t)
	b.windows[7].reported.Scale = 2
	if err := b.SetTextInput(7, platform.TextInput{On: true, Target: 1, Caret: image.Rect(20, 40, 22, 76)}); err != nil {
		t.Fatal(err)
	}
	if m.caret != [4]int32{10, 20, 1, 18} {
		t.Fatalf("caret %v", m.caret)
	}
}

func TestClipboardText(t *testing.T) {
	replaceNative(t)
	b, got := inputBackend(t)
	var refuse bool
	var token uintptr
	n.atom = func(string, int32) uintptr { return 1 }
	n.clipboardGet = func(uintptr) uintptr { return 2 }
	n.targetListNew = func(uintptr, uint32) uintptr { return 3 }
	n.targetListAddText, n.targetListUnref = func(uintptr, uint32) {}, func(uintptr) {}
	n.targetTable = func(_ uintptr, count *int32) uintptr { *count = 5; return 4 }
	n.targetTableFree = func(uintptr, int32) {}
	n.clipboardSet = func(_, _ uintptr, count uint32, _, _, data uintptr) int32 {
		if token = data; refuse || count != 5 {
			return 0
		}
		return 1
	}
	if err := b.WriteClipboard(7, "one"); err != nil {
		t.Fatal(err)
	}
	if text, _ := offers.Load(token); text != "one" {
		t.Fatalf("offers %v", text)
	}
	offers.Delete(token)
	refuse = true
	if b.WriteClipboard(7, "two") == nil {
		t.Fatal("a refusal was not reported")
	}
	if _, kept := offers.Load(token); kept {
		t.Fatal("a refused offer was kept")
	}

	b.pasted(paste{route{b, 7}, 9}, nativeString(t, "日本\n"))
	b.pasted(paste{route{b, 7}, 10}, 0)
	b.pasted(paste{route{b, 8}, 11}, 0) // its window is gone
	want := []platform.Input{{Kind: platform.ClipboardText, Request: 9, Text: "日本\n"}, {Kind: platform.ClipboardText, Request: 10, Failed: true}}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("got %+v", *got)
	}
}
