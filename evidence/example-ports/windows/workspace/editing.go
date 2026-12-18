//go:build windows && amd64

package main

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// Stage 7.2's text cases follow evidence/example-ports/linux/fields_drive.py and
// the editing run of workspace_drive.py. Text is compared exactly, through the
// fields window's stdout or the clipboard, with this driver as the other
// application. Letters assume a Latin layout with US letter positions.

var (
	pOpenClipboard       = user32.NewProc("OpenClipboard")
	pCloseClipboard      = user32.NewProc("CloseClipboard")
	pEmptyClipboard      = user32.NewProc("EmptyClipboard")
	pGetClipboardData    = user32.NewProc("GetClipboardData")
	pSetClipboardData    = user32.NewProc("SetClipboardData")
	pLoadKeyboardLayoutW = user32.NewProc("LoadKeyboardLayoutW")
	pGetKeyboardLayout   = user32.NewProc("GetKeyboardLayout")
	pGlobalAlloc         = kernel32.NewProc("GlobalAlloc")
	pGlobalLock          = kernel32.NewProc("GlobalLock")
	pGlobalUnlock        = kernel32.NewProc("GlobalUnlock")
	pLstrlenW            = kernel32.NewProc("lstrlenW")
	pRtlMoveMemory       = kernel32.NewProc("RtlMoveMemory")
)

const (
	keyExtended              = 0x0001
	cfUnicodeText            = 13
	gmemMoveable             = 0x0002
	klfNoTellShell           = 0x0080
	wmInputLangChangeRequest = 0x0050

	vkShift, vkEnd, vkLeft, vkRight, vkRMenu, vkOem7 = 0x10, 0x23, 0x25, 0x27, 0xa5, 0xde
	vkA, vkC, vkV, vkX, vkZ                          = 'A', 'C', 'V', 'X', 'Z'
)

// extended reports the keys that are not on the number pad only by this flag.
// Without it, Shift+End on a host with Num Lock loses its Shift.
func extended(vk uint16) bool {
	switch vk {
	case vkHome, vkEnd, vkLeft, vkRight, vkUp, vkDown, vkRMenu:
		return true
	}
	return false
}

// burst sends keys pressed and released in turn as one SendInput call, so
// nothing else can come between them. A step is a chord: modifiers, then a key.
func (r *run) burst(steps ...[]uint16) {
	var in []keyInput
	add := func(vk uint16, flags uint32) {
		scan, _, _ := pMapVirtualKeyW.Call(uintptr(vk), 0)
		if extended(vk) {
			flags |= keyExtended
		}
		in = append(in, keyInput{kind: inputKeyboard, vk: vk, scan: uint16(scan), flags: flags})
	}
	for _, chord := range steps {
		for _, vk := range chord {
			add(vk, 0)
		}
		for i := len(chord) - 1; i >= 0; i-- {
			add(chord[i], keyUp)
		}
	}
	fail(sendInputs(unsafe.Pointer(&in[0]), len(in), unsafe.Sizeof(in[0])))
	time.Sleep(100 * time.Millisecond)
}

func k(vks ...uint16) []uint16 { return vks }

// typed is a step for each lowercase letter or space of text.
func typed(text string) (steps [][]uint16) {
	for _, c := range strings.ToUpper(text) {
		steps = append(steps, k(uint16(c)))
	}
	return steps
}

func withClipboard(act func()) {
	runtime.LockOSThread() // the thread that opens the clipboard has to close it
	defer runtime.UnlockOSThread()
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if ok, _, err := pOpenClipboard.Call(0); ok != 0 {
			break
		} else if time.Now().After(deadline) {
			fail(fmt.Errorf("opening the clipboard: %w", err))
		}
	}
	defer pCloseClipboard.Call()
	act()
}

// offer puts text on the clipboard as it is, so callers choose the newlines.
func (r *run) offer(text string) {
	units := append(utf16.Encode([]rune(text)), 0)
	withClipboard(func() {
		pEmptyClipboard.Call()
		size := uintptr(len(units) * 2)
		h, _, _ := pGlobalAlloc.Call(gmemMoveable, size)
		p, _, _ := pGlobalLock.Call(h)
		pRtlMoveMemory.Call(p, uintptr(unsafe.Pointer(&units[0])), size)
		pGlobalUnlock.Call(h)
		if ok, _, err := pSetClipboardData.Call(cfUnicodeText, h); ok == 0 {
			fail(fmt.Errorf("setting the clipboard: %w", err))
		}
	})
	time.Sleep(300 * time.Millisecond)
}

// offered is the clipboard's text, newlines included.
func (r *run) offered() string {
	time.Sleep(400 * time.Millisecond) // the window copies in its own time
	var units []uint16
	withClipboard(func() {
		h, _, _ := pGetClipboardData.Call(cfUnicodeText)
		if h == 0 {
			return
		}
		p, _, _ := pGlobalLock.Call(h)
		if n, _, _ := pLstrlenW.Call(p); n > 0 {
			units = make([]uint16, n)
			pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&units[0])), p, n*2)
		}
		pGlobalUnlock.Call(h)
	})
	return string(utf16.Decode(units))
}

func crlf(text string) string { return strings.ReplaceAll(text, "\n", "\r\n") }

// holds checks the focused field's whole text through Ctrl+A and Ctrl+C.
func (r *run) holds(name, want string) string {
	r.offer("stale")
	r.burst(k(vkControl, vkA), k(vkControl, vkC))
	got := r.offered()
	r.check(name, got == crlf(want), fmt.Sprintf("%q, want %q", got, crlf(want)))
	return strings.ReplaceAll(got, "\r\n", "\n")
}

// ended checks the last line printed since the last drain.
func (r *run) ended(name, want string) {
	lines := r.drain(600 * time.Millisecond)
	r.check(name, len(lines) > 0 && lines[len(lines)-1] == want, fmt.Sprintf("stdout [%s], want it to end with %s", joined(lines), want))
}

// layout asks the window to use a keyboard layout, as the language bar does,
// and reports whether it did. Loading one adds it to this session's list until
// sign-out.
func (r *run) layout(id string) bool {
	name, _ := syscall.UTF16PtrFromString(id)
	hkl, _, _ := pLoadKeyboardLayoutW.Call(uintptr(unsafe.Pointer(name)), klfNoTellShell)
	return hkl != 0 && r.useLayout(hkl)
}

func (r *run) useLayout(hkl uintptr) bool {
	pPostMessageW.Call(r.hwnd, wmInputLangChangeRequest, 0, hkl)
	time.Sleep(500 * time.Millisecond)
	return r.currentLayout() == hkl
}

func (r *run) currentLayout() uintptr {
	tid, _, _ := pGetWindowThreadProcessId.Call(r.hwnd, 0)
	hkl, _, _ := pGetKeyboardLayout.Call(tid)
	return hkl
}

const firstY, secondY = 30, 66 // inside each of the fields window's fields

func (r *run) caseFields() {
	r.drain(500 * time.Millisecond)
	r.step("typing without a registry")
	r.burst(append([][]uint16{k(vkTab)}, typed("one")...)...)
	r.ended("Tab and typing without a registry", `first "one"`)
	r.burst(append([][]uint16{k(vkTab)}, typed("go now")...)...)
	lines := r.drain(400 * time.Millisecond)
	whole := len(lines) > 0 && lines[len(lines)-1] == `second "go now"` && !strings.Contains(joined(lines), "first")
	r.check("Tab then a burst goes to the second field, whole", whole, joined(lines))
	r.burst(k(vkControl, vkA), k(vkX))
	r.said("Ctrl+A and a letter replace it", `second "x"`)
	r.burst(k(vkControl, vkZ))
	r.said("Ctrl+Z restores it", `second "go now"`)
	r.shot("restored")
	r.burst(k(vkControl, vkC))
	got := r.offered()
	r.check("selected again, so Ctrl+C copies it all", got == "go now", fmt.Sprintf("%q", got))

	r.step("the clipboard")
	r.offer("café 日本\r\n\tend")
	r.burst(k(vkEnd), k(vkSpace), k(vkControl, vkV), k(vkQ))
	r.ended("a paste lands before the key that waited for it", `second "go now café 日本  endq"`)
	r.shot("pasted")
	r.burst(k(vkControl, vkZ), k(vkControl, vkZ))
	r.ended("undo takes the paste back whole", `second "go now "`)
	r.burst(k(vkControl, vkA), k(vkControl, vkX))
	r.said("cut empties the field", `second ""`)
	got = r.offered()
	r.check("and fills the clipboard", got == "go now ", fmt.Sprintf("%q", got))

	r.step("keyboard layouts")
	before := r.currentLayout()
	if r.layout("00020409") { // United States-International
		r.burst(k(vkOem7))
		r.burst(k('E'))
		r.said("a dead key composes", `second "é"`)
		r.burst(k(vkOem7))
		r.click(60, firstY)
		r.burst(k(vkEnd), k('E'))
		r.said("a dead key does not follow a click", `first "onee"`)
	} else {
		r.untest("dead keys", "the United States-International layout did not take")
		r.click(60, firstY)
	}
	if r.layout("00000407") { // German
		r.burst(k(vkRMenu, vkQ))
		r.drainEnds("AltGr types a symbol", `@"`)
	} else {
		r.untest("AltGr", "the German layout did not take")
	}
	if !r.useLayout(before) {
		r.logf("the original layout did not come back")
	}

	r.step("repeat and idle")
	r.click(60, secondY)
	r.drain(300 * time.Millisecond)
	r.hold('B', 1200*time.Millisecond)
	lines = r.drain(400 * time.Millisecond)
	r.check("a held letter repeats", len(lines) > 4 && strings.Count(lines[len(lines)-1], "b") > 4, joined(lines))
	r.idle("a focused caret is idle")
	r.finish("closing the window", true)
}

func (r *run) drainEnds(name, suffix string) {
	lines := r.drain(600 * time.Millisecond)
	r.check(name, len(lines) > 0 && strings.HasSuffix(lines[len(lines)-1], suffix), joined(lines))
}

const source = `// a sample to edit: your changes stay when you switch views
package main

import "fmt"

func main() {
	fmt.Println("oh, wow!")
}
`

func (r *run) caseEditing() {
	e, v, s := "editor", "viewer", "settings"
	switched := func(from, to string) string { return fmt.Sprintf("switched from '%s' to '%s'", from, to) }

	r.step("Username")
	r.chord(ctrl, vk3)
	r.drain(500 * time.Millisecond)
	r.burst(tabs(5)...) // selector, Dark mode, the fader, Reset, Username
	r.holds("Tab reaches Username", "user")
	r.look("username")
	r.burst(k('Z'), k('O'), k(vkControl, vk2), k(vkControl, vkR), k(vkControl, vkQ), k('E'))
	r.said("Ctrl+2, Ctrl+R and Ctrl+Q wait while it is edited")
	r.holds("and the name is typed whole", "zoe")
	r.offer("Noëlle\r\n日本")
	r.burst(k(vkControl, vkV), k(vkX), k(vkReturn), k(vkControl, vk2))
	r.said("a pasted name, the letter after it and Enter are in order, and Ctrl+2 follows", switched(s, v))
	r.chord(ctrl, vk3)
	r.drain(300 * time.Millisecond)
	r.look("submitted") // the label shows the name that Enter submitted
	r.field(2)
	r.holds("the pasted name kept its one line", "Noëlle 日本x")
	r.field(1)
	r.burst(k(vkTab), k(vkControl, vkZ))
	r.holds("after Reset there is nothing to undo", "user")
	r.look("reset-name")
	r.burst(k(vkEscape), k(vkControl, vk1))
	r.said("Escape gives the shortcuts back", switched(s, e))

	r.step("Editor")
	pasted := "func café() {\n\tprintln(\"日本, wow\")\n\n\t// " + strings.Repeat("a long comment ", 12) + "\n}\n"
	r.burst(tabs(3)...) // selector, Show statistics, the text
	r.holds("Editor starts with the sample, copied with CRLF", source)
	r.offer(crlf(pasted))
	r.burst(k(vkControl, vkA), k(vkControl, vkV))
	time.Sleep(500 * time.Millisecond)
	r.look("pasted")
	r.holds("a paste of several CRLF lines replaces it", pasted)
	r.burst(k(vkControl, vkHome), k(vkControl, vkRight), k(vkControl, vkShift, vkRight))
	r.burst(typed("tea ")...)
	time.Sleep(500 * time.Millisecond)
	edited := r.holds("one word is edited", strings.Replace(pasted, "café() {", "tea () {", 1))
	r.burst(k(vkEscape), k(vkControl, vk2), k(vkControl, vk1), k(vkControl, vkR))
	r.said("Escape, away, back and a reset", switched(e, v), switched(v, e))
	r.burst(tabs(3)...)
	r.holds("change no byte, tab and final newline included", edited)

	r.step("scrolling to read, and typing to come back")
	var long strings.Builder
	for i := range 80 {
		fmt.Fprintf(&long, "line %d\n", i)
	}
	r.offer(crlf(long.String()))
	r.burst(k(vkControl, vkV), k(vkControl, vkHome))
	time.Sleep(500 * time.Millisecond)
	l := r.look("long")
	if len(l.fields) < 2 {
		fail(fmt.Errorf("no text field: %s", l))
	}
	top, bottom := l.fields[1].a, l.fields[1].b
	r.at(left+200, 300)
	for range 6 {
		r.notch(-1)
	}
	away := r.look("scrolled")
	r.burst(k(vkX))
	back := r.look("typed-back")
	r.check("typing returns from scrolling away", string(away.img.Pix) != string(back.img.Pix), "compared as whole images")
	r.burst(k(vkControl, vkZ), k(vkControl, vkEnd), k(vkQ))
	r.holds("Ctrl+End and a letter land after the last newline", long.String()+"q")

	r.step("the pointer")
	r.burst(k(vkControl, vkHome))
	r.at(left+12, top+14)
	r.down()
	for i := 1; i < 6; i++ {
		r.at(left+200+i, bottom+20*i)
	}
	time.Sleep(5 * time.Second)
	r.look("drag-selected")
	r.release()
	r.burst(k(vkControl, vkC))
	got := r.offered()
	r.check("a drag past the edge selects to the end", got == crlf(long.String()+"q"), fmt.Sprintf("%d lines", strings.Count(got, "\n")))
	r.idle("a selection and a caret are idle")
	r.burst(k(vkControl, vkHome))
	time.Sleep(doubleClickTime())
	r.at(left+20, top+14)
	for range 2 {
		button(mouseLeftDown)
		button(mouseLeftUp)
	}
	// Not in the same instant as the clicks: the pre-dispatch pass peeks keys
	// before mouse messages, so a letter queued with them was typed between the
	// two presses and the word selection took it (the open roadmap item on
	// click and key order). A hand cannot click and type within a millisecond.
	time.Sleep(300 * time.Millisecond)
	r.burst(k('Y'))
	r.burst(k(vkShift, vkEnd), k(vkControl, vkX))
	got = r.offered()
	r.check("a double-click selects a word, and typing replaces it", got == " 0", fmt.Sprintf("%q", got))
	r.burst(k(vkEscape), k(vkControl, vkQ))
	r.finish("Ctrl+Q after Escape", false)
}
