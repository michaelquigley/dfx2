//go:build windows && amd64

// Command dash drives dfx2_example_dash on Windows with injected input
// (SendInput) and judges the example's own stdout lines, screenshots of its
// client area and the cursor the desktop shows (GetCursorInfo against the
// stock cursor handles). It is the Windows counterpart of
// evidence/example-ports/linux/dash_drive.py, adapted from the stage 4
// actions driver in ../actions: it runs in the interactive session, so the
// pointer and keyboard are real but synthetic. The dash and its parts are
// measured in client pixels from their colors, as on Linux: the toolbar and
// the status line never count.
//
// Cases: "main" (the Linux audition's operations plus the Windows cursor
// checks, ending with Ctrl+Q), "close" (closing the window) and "two" (one
// process with two dash windows, from a temporary diagnostic build that takes
// -two and toggles the second window's right panel every second: a drag in A
// with the pointer over B). The "main" case also starts a second process of
// the example as a topmost window over A's gutter, for the other-window
// cursor check; -second names its executable (default: -exe).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                    = syscall.NewLazyDLL("user32.dll")
	gdi32                     = syscall.NewLazyDLL("gdi32.dll")
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	pEnumWindows              = user32.NewProc("EnumWindows")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	pIsWindowVisible          = user32.NewProc("IsWindowVisible")
	pGetWindowTextW           = user32.NewProc("GetWindowTextW")
	pSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	pGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	pClientToScreen           = user32.NewProc("ClientToScreen")
	pGetClientRect            = user32.NewProc("GetClientRect")
	pGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	pSetCursorPos             = user32.NewProc("SetCursorPos")
	pGetCursorPos             = user32.NewProc("GetCursorPos")
	pGetCursorInfo            = user32.NewProc("GetCursorInfo")
	pLoadCursorW              = user32.NewProc("LoadCursorW")
	pSendInput                = user32.NewProc("SendInput")
	pPostMessageW             = user32.NewProc("PostMessageW")
	pMapVirtualKeyW           = user32.NewProc("MapVirtualKeyW")
	pGetWindowRect            = user32.NewProc("GetWindowRect")
	pPrintWindow              = user32.NewProc("PrintWindow")
	pSetWindowPos             = user32.NewProc("SetWindowPos")
	pGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	pWindowFromPoint          = user32.NewProc("WindowFromPoint")
	pGetDC                    = user32.NewProc("GetDC")
	pReleaseDC                = user32.NewProc("ReleaseDC")
	pCreateCompatibleDC       = gdi32.NewProc("CreateCompatibleDC")
	pSelectObject             = gdi32.NewProc("SelectObject")
	pBitBlt                   = gdi32.NewProc("BitBlt")
	pCreateDIBSection         = gdi32.NewProc("CreateDIBSection")
	pGdiFlush                 = gdi32.NewProc("GdiFlush")
	pDeleteObject             = gdi32.NewProc("DeleteObject")
	pDeleteDC                 = gdi32.NewProc("DeleteDC")
	pOpenProcess              = kernel32.NewProc("OpenProcess")
	pCloseHandle              = kernel32.NewProc("CloseHandle")
	pGetProcessTimes          = kernel32.NewProc("GetProcessTimes")
)

const (
	inputMouse, inputKeyboard = 0, 1
	mouseMove                 = 0x0001
	mouseLeftDown             = 0x0002
	mouseLeftUp               = 0x0004
	mouseAbsolute             = 0x8000
	mouseVirtualDesk          = 0x4000
	keyUp                     = 0x0002
	wmClose                   = 0x0010
	srcCopy                   = 0x00cc0020
	swpNoSize, swpNoMove      = 0x0001, 0x0002
	swpNoZOrder, swpNoActive  = 0x0004, 0x0010
	hwndTopmost               = ^uintptr(0) // -1
	smXVirtual, smYVirtual    = 76, 77
	smCXVirtual, smCYVirtual  = 78, 79
	processQueryLimited       = 0x1000

	vkShift, vkControl, vkMenu, vkSpace           = 0x10, 0x11, 0x12, 0x20
	vkB, vkD, vkL, vkP, vkQ, vkR, vkT             = 0x42, 0x44, 0x4c, 0x50, 0x51, 0x52, 0x54
	idcArrow, idcIBeam, idcWait, idcSizeNWSE      = 32512, 32513, 32514, 32642
	idcSizeNESW, idcSizeWE, idcSizeNS, idcSizeAll = 32643, 32644, 32645, 32646
	idcAppStarting                                = 32650
)

var (
	backgroundColor = color.RGBA{30, 31, 36, 255}   // ui's window background, also the gutters
	panelColor      = color.RGBA{40, 41, 46, 255}   // ui's regionFace: the parts' faces
	accentColor     = color.RGBA{79, 163, 247, 255} // outline, checked boxes, a dragged gutter's grip
)

const (
	padding, gutter = 16, 6
	transitionMs    = 100
)

var start = [4]int{300, 250, 200, 150} // stored left, right, top, bottom

func sizesLine(left, right, top, bottom int) string {
	return fmt.Sprintf("sizes: left %d right %d top %d bottom %d", left, right, top, bottom)
}

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }

type mouseInput struct {
	kind, _                uint32
	dx, dy                 int32
	data, flags, timestamp uint32
	extra                  uintptr
}

type keyInput struct {
	kind, _     uint32
	vk, scan    uint16
	flags, time uint32
	_           uint32
	extra       uintptr
	_           [8]byte
}

var _ [40]byte = [unsafe.Sizeof(keyInput{})]byte{}
var _ [40]byte = [unsafe.Sizeof(mouseInput{})]byte{}

type cursorInfo struct {
	size, flags uint32
	cursor      uintptr
	pos         point
}

type bitmapInfoHeader struct {
	size                         uint32
	width, height                int32
	planes, bitCount             uint16
	compression, sizeImage       uint32
	xPelsPerMeter, yPelsPerMeter int32
	clrUsed, clrImportant        uint32
}

type fileTime struct{ low, high uint32 }

func (t fileTime) ms() float64 { return float64(uint64(t.high)<<32|uint64(t.low)) / 10000 }

func sendInputs(p unsafe.Pointer, n int, size uintptr) error {
	sent, _, err := pSendInput.Call(uintptr(n), uintptr(p), size)
	if int(sent) != n {
		return fmt.Errorf("SendInput: %w (a locked or disconnected session cannot inject input)", err)
	}
	return nil
}

func button(flags uint32) error {
	in := mouseInput{kind: inputMouse, flags: flags}
	return sendInputs(unsafe.Pointer(&in), 1, unsafe.Sizeof(in))
}

// absolute maps a screen point onto SendInput's 0..65535 virtual-desktop grid.
func absolute(x, y int32) (int32, int32) {
	vx, _, _ := pGetSystemMetrics.Call(smXVirtual)
	vy, _, _ := pGetSystemMetrics.Call(smYVirtual)
	vw, _, _ := pGetSystemMetrics.Call(smCXVirtual)
	vh, _, _ := pGetSystemMetrics.Call(smCYVirtual)
	ax := (float64(x-int32(vx))+0.5)*65536/float64(vw) - 0.5
	ay := (float64(y-int32(vy))+0.5)*65536/float64(vh) - 0.5
	return int32(ax + 0.5), int32(ay + 0.5)
}

// pressAt places the pointer and presses the left button in one SendInput
// batch, so no hover of its own precedes the press.
func pressAt(x, y int32) error {
	ax, ay := absolute(x, y)
	in := [2]mouseInput{
		{kind: inputMouse, dx: ax, dy: ay, flags: mouseMove | mouseAbsolute | mouseVirtualDesk},
		{kind: inputMouse, flags: mouseLeftDown},
	}
	return sendInputs(unsafe.Pointer(&in[0]), 2, unsafe.Sizeof(in[0]))
}

// key presses or releases a virtual key with its scan code, as a keyboard
// would: the backend records Alt claims by scan code.
func key(vk uint16, up bool) error {
	scan, _, _ := pMapVirtualKeyW.Call(uintptr(vk), 0) // MAPVK_VK_TO_VSC
	in := keyInput{kind: inputKeyboard, vk: vk, scan: uint16(scan)}
	if up {
		in.flags |= keyUp
	}
	return sendInputs(unsafe.Pointer(&in), 1, unsafe.Sizeof(in))
}

// windowFromPoint takes its POINT by value: one packed 64-bit argument.
func windowFromPoint(p point) uintptr {
	h, _, _ := pWindowFromPoint.Call(uintptr(uint32(p.x)) | uintptr(uint32(p.y))<<32)
	return h
}

func cursorPos() point {
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

// findWindow returns the process's visible top-level window with the title,
// or any visible one when title is empty.
func findWindow(pid uint32, title string) (hwnd uintptr, found string) {
	cb := syscall.NewCallback(func(h uintptr, _ uintptr) uintptr {
		var owner uint32
		pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&owner)))
		if owner != pid {
			return 1
		}
		if v, _, _ := pIsWindowVisible.Call(h); v == 0 {
			return 1
		}
		buf := make([]uint16, 256)
		n, _, _ := pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		t := syscall.UTF16ToString(buf[:n])
		if title != "" && t != title {
			return 1
		}
		hwnd, found = h, t
		return 0
	})
	pEnumWindows.Call(cb, 0)
	return
}

func stamp() string { return time.Now().Format("15:04:05.000") }

type check struct {
	Check  string `json:"check"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

type step struct {
	Name string `json:"name"`
	At   string `json:"at"`
}

// measurement is one capture of the dash: its rectangle and, along each axis,
// the spans of its parts, read on lines that cross only faces and gutters.
type measurement struct {
	img    *image.RGBA
	box    image.Rectangle
	bands  []span // along y at the dash's left edge: top, middle, bottom
	across []span // along x near the bottom of the middle band: left, center, right
}

type span struct{ a, b int }

func (s span) length() int { return s.b - s.a }

func lengths(spans []span) (out []int) {
	for _, s := range spans {
		out = append(out, s.length())
	}
	return out
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type run struct {
	exe, out, name string
	args           []string
	cmd            *exec.Cmd
	stdoutPath     string
	stderrPath     string
	stdoutCursor   int
	hwnd           uintptr
	shots          int
	checks         []check
	steps          []step
	untested       []string
	driverLog      *os.File
	cursors        map[uintptr]string
	last           *measurement
	Result         map[string]any
}

func (r *run) logf(format string, a ...any) {
	line := fmt.Sprintf("driver %s %s", stamp(), fmt.Sprintf(format, a...))
	fmt.Fprintln(r.driverLog, line)
	fmt.Println(line)
}

func (r *run) step(name string) {
	r.steps = append(r.steps, step{Name: name, At: stamp()})
	r.logf("step %s", name)
}

func (r *run) check(name string, ok bool, detail string) {
	r.checks = append(r.checks, check{Check: name, OK: ok, Detail: detail})
	if ok {
		r.logf("ok   %s -- %s", name, detail)
	} else {
		r.logf("FAIL %s -- %s", name, detail)
	}
}

func (r *run) untest(name, why string) {
	r.untested = append(r.untested, name+": "+why)
	r.logf("UNTESTED %s -- %s", name, why)
}

// start launches the example and finds its window, activating it by a click
// on the caption so the keyboard goes there.
func (r *run) start(title string) {
	stdout, err := os.Create(r.stdoutPath)
	fail(err)
	stderr, err := os.Create(r.stderrPath)
	fail(err)
	r.cmd = exec.Command(r.exe, r.args...)
	r.cmd.Stdout, r.cmd.Stderr = stdout, stderr
	fail(r.cmd.Start())
	started = append(started, r.cmd.Process)
	r.logf("started pid %d: %s %s", r.cmd.Process.Pid, r.exe, strings.Join(r.args, " "))
	r.hwnd = r.await(title)
	time.Sleep(700 * time.Millisecond)
	r.activate(r.hwnd)
	dpi, _, _ := pGetDpiForWindow.Call(r.hwnd)
	fg, _, _ := pGetForegroundWindow.Call()
	r.Result["window"] = fmt.Sprintf("%#x %q", r.hwnd, title)
	r.Result["foreground"] = fg == r.hwnd
	r.Result["dpi"] = dpi
	r.logf("window %#x %q dpi %d foreground=%v", r.hwnd, title, dpi, fg == r.hwnd)
	r.cursors = map[uintptr]string{}
	for id, name := range map[uintptr]string{idcArrow: "arrow", idcIBeam: "ibeam", idcWait: "wait", idcSizeNWSE: "sizenwse",
		idcSizeNESW: "sizenesw", idcSizeWE: "sizewe", idcSizeNS: "sizens", idcSizeAll: "sizeall", idcAppStarting: "appstarting"} {
		if h, _, _ := pLoadCursorW.Call(0, id); h != 0 {
			r.cursors[h] = name
		}
	}
}

// await waits for the process's visible window with the title.
func (r *run) await(title string) uintptr {
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if h, _ := findWindow(uint32(r.cmd.Process.Pid), title); h != 0 {
			return h
		}
	}
	r.cmd.Process.Kill()
	fail(fmt.Errorf("no visible window %q appeared", title))
	return 0
}

// activate clicks a window's caption and asks for the foreground.
func (r *run) activate(hwnd uintptr) {
	var wr rect
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	o := origin(hwnd)
	pSetCursorPos.Call(uintptr(o.x+200), uintptr(o.y-12))
	time.Sleep(100 * time.Millisecond)
	if err := button(mouseLeftDown); err == nil {
		button(mouseLeftUp)
	}
	time.Sleep(300 * time.Millisecond)
	pSetForegroundWindow.Call(hwnd)
	time.Sleep(300 * time.Millisecond)
}

func origin(hwnd uintptr) point {
	var o point
	pClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&o)))
	return o
}

func (r *run) origin() point { return origin(r.hwnd) }

func clientSize(hwnd uintptr) (int32, int32) {
	var c rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&c)))
	return c.right - c.left, c.bottom - c.top
}

func (r *run) clientSize() (int32, int32) { return clientSize(r.hwnd) }

func windowRect(hwnd uintptr) rect {
	var wr rect
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	return wr
}

// lines returns the example's complete stdout lines so far.
func (r *run) lines() []string { return completeLines(r.stdoutPath) }

func completeLines(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	text := string(b)
	parts := strings.Split(text, "\n")
	parts = parts[:len(parts)-1] // the last piece is empty or incomplete
	for i := range parts {
		parts[i] = strings.TrimRight(parts[i], "\r")
	}
	return parts
}

// drain returns the stdout lines after the cursor once the quiet period has
// passed, and consumes them.
func (r *run) drain(wait time.Duration) []string {
	time.Sleep(wait)
	lines := r.lines()
	out := append([]string(nil), lines[r.stdoutCursor:]...)
	r.stdoutCursor = len(lines)
	return out
}

func (r *run) settle() []string { return r.drain(350 * time.Millisecond) }

func joined(lines []string) string { return strings.Join(lines, " | ") }

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func lastIs(lines []string, want string) bool { return len(lines) > 0 && lines[len(lines)-1] == want }

// chord presses the modifiers, taps the key and releases the modifiers.
func (r *run) chord(mods []uint16, vk uint16) {
	for _, m := range mods {
		key(m, false)
		time.Sleep(20 * time.Millisecond)
	}
	key(vk, false)
	time.Sleep(30 * time.Millisecond)
	key(vk, true)
	for i := len(mods) - 1; i >= 0; i-- {
		time.Sleep(20 * time.Millisecond)
		key(mods[i], true)
	}
	time.Sleep(60 * time.Millisecond)
}

var (
	ctrl      = []uint16{vkControl}
	alt       = []uint16{vkMenu}
	shiftAlt  = []uint16{vkShift, vkMenu}
	labelKey  = uint16(vkD)
	altLetter = map[string]uint16{"left": vkL, "right": vkR, "top": vkT, "bottom": vkB}
)

func (r *run) label() { r.chord(shiftAlt, labelKey) }

// at moves the pointer to client coordinates and lets the motion arrive.
func (r *run) at(x, y int) {
	o := r.origin()
	pSetCursorPos.Call(uintptr(o.x+int32(x)), uintptr(o.y+int32(y)))
	time.Sleep(50 * time.Millisecond)
}

func (r *run) press()   { button(mouseLeftDown); time.Sleep(60 * time.Millisecond) }
func (r *run) release() { button(mouseLeftUp); time.Sleep(120 * time.Millisecond) }

func (r *run) click(x, y int) {
	r.at(x, y)
	time.Sleep(30 * time.Millisecond)
	r.press()
	r.release()
	time.Sleep(200 * time.Millisecond)
}

// drag presses at a point and moves through the steps, relative to it,
// releasing at the last.
func (r *run) drag(x, y int, steps ...[2]int) {
	r.at(x, y)
	r.press()
	for _, s := range steps {
		r.at(x+s[0], y+s[1])
	}
	r.release()
}

// cursor reports the shape the desktop shows: the stock cursor's name, or
// the handle when it is none of them.
func (r *run) cursor() string {
	time.Sleep(150 * time.Millisecond)
	ci := cursorInfo{size: uint32(unsafe.Sizeof(cursorInfo{}))}
	if ok, _, err := pGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); ok == 0 {
		return fmt.Sprintf("GetCursorInfo failed: %v", err)
	}
	if ci.flags&1 == 0 {
		return fmt.Sprintf("hidden (flags %#x)", ci.flags)
	}
	if name, ok := r.cursors[ci.cursor]; ok {
		return name
	}
	return fmt.Sprintf("handle %#x", ci.cursor)
}

// shot copies the client area from the screen. A copy that comes back all
// black (seen intermittently in the Remote Desktop session) is retried, then
// rendered through PrintWindow.
func (r *run) shot(name string) *image.RGBA {
	var img *image.RGBA
	for attempt := 0; attempt < 8; attempt++ {
		if attempt < 3 {
			img = copyClient(r.hwnd)
		} else {
			img = printClient(r.hwnd)
		}
		if !allBlack(img) {
			break
		}
		r.logf("screen copy %d was all black; retrying%s", attempt+1, map[bool]string{true: " through PrintWindow", false: ""}[attempt >= 2])
		time.Sleep(250 * time.Millisecond)
	}
	if name != "" {
		r.save(name, img)
	}
	return img
}

func (r *run) save(name string, img *image.RGBA) {
	r.shots++
	f, err := os.Create(filepath.Join(r.out, fmt.Sprintf("%s-%02d-%s.png", r.name, r.shots, name)))
	if err == nil {
		png.Encode(f, img)
		f.Close()
	}
}

func allBlack(img *image.RGBA) bool {
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 || img.Pix[i+1] != 0 || img.Pix[i+2] != 0 {
			return false
		}
	}
	return true
}

// copyClient copies the client area from the screen with BitBlt.
func copyClient(hwnd uintptr) *image.RGBA { return capture(hwnd, false) }

// printClient renders the whole window through PrintWindow with
// PW_RENDERFULLCONTENT and crops its client area.
func printClient(hwnd uintptr) *image.RGBA { return capture(hwnd, true) }

// capture draws into a DIB section and reads GDI's own bits. The stage 4
// driver read a compatible bitmap back with GetDIBits into a Go heap slice,
// and GDI set no lines into a slice this large (3.84 MB for 1200×800), every
// time: the black copies blamed on Remote Desktop. A VirtualAlloc buffer and
// a DIB section both work; this is the text spike's SetDIBitsToDevice finding
// in the other direction.
func capture(hwnd uintptr, print bool) *image.RGBA {
	cw, ch := clientSize(hwnd)
	o := origin(hwnd)
	w, h, ox, oy := cw, ch, int32(0), int32(0)
	if print {
		wr := windowRect(hwnd)
		w, h = wr.right-wr.left, wr.bottom-wr.top
		ox, oy = o.x-wr.left, o.y-wr.top
	}
	img := image.NewRGBA(image.Rect(0, 0, int(cw), int(ch)))
	if w <= 0 || h <= 0 {
		return img
	}
	screen, _, _ := pGetDC.Call(0)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	hdr := bitmapInfoHeader{size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), width: w, height: -h, planes: 1, bitCount: 32}
	var bits *byte
	dib, _, _ := pCreateDIBSection.Call(screen, uintptr(unsafe.Pointer(&hdr)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 || bits == nil {
		pDeleteDC.Call(mem)
		pReleaseDC.Call(0, screen)
		return img
	}
	old, _, _ := pSelectObject.Call(mem, dib)
	if print {
		pPrintWindow.Call(hwnd, mem, 2) // PW_RENDERFULLCONTENT
	} else {
		pBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(o.x), uintptr(o.y), srcCopy)
	}
	pGdiFlush.Call()
	buf := unsafe.Slice(bits, int(w)*int(h)*4)
	for y := 0; y < int(ch); y++ {
		for x := 0; x < int(cw); x++ {
			i := ((y+int(oy))*int(w) + x + int(ox)) * 4
			if i >= 0 && i+3 < len(buf) {
				img.SetRGBA(x, y, color.RGBA{buf[i+2], buf[i+1], buf[i], 255})
			}
		}
	}
	pSelectObject.Call(mem, old)
	pDeleteObject.Call(dib)
	pDeleteDC.Call(mem)
	pReleaseDC.Call(0, screen)
	return img
}

func is(img *image.RGBA, x, y int, c color.RGBA) bool {
	if !(image.Point{x, y}).In(img.Rect) {
		return false
	}
	return img.RGBAAt(x, y) == c
}

// runs splits a line of pixels into spans between background runs.
func runs(px func(i int) color.RGBA, n int) (spans []span) {
	begin := -1
	for i := 0; i <= n; i++ {
		bg := i == n || px(i) == backgroundColor
		if !bg && begin < 0 {
			begin = i
		} else if bg && begin >= 0 {
			spans = append(spans, span{begin, i})
			begin = -1
		}
	}
	return spans
}

// bounds finds the dash's rectangle: the extent of the panel color (rows and
// columns with at least 40 pixels of it), widened
// by the outline a focused part draws over its outermost pixels.
func bounds(img *image.RGBA) (image.Rectangle, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	x0, x1, y0, y1 := w, -1, h, -1
	for x := 0; x < w; x++ {
		n := 0
		for y := 0; y < h; y++ {
			if is(img, x, y, panelColor) {
				n++
			}
		}
		if n >= 40 { // the status line's anti-aliased text has up to 18 pixels of exactly this color in a row
			x0, x1 = min(x0, x), max(x1, x+1)
		}
	}
	for y := 0; y < h; y++ {
		n := 0
		for x := 0; x < w; x++ {
			if is(img, x, y, panelColor) {
				n++
			}
		}
		if n >= 40 { // the status line's anti-aliased text has up to 18 pixels of exactly this color in a row
			y0, y1 = min(y0, y), max(y1, y+1)
		}
	}
	if x1 < 0 || y1 < 0 {
		return image.Rectangle{}, fmt.Errorf("no panels on screen")
	}
	if is(img, x0-1, y1-8, accentColor) {
		x0--
	}
	if is(img, x1, y1-8, accentColor) {
		x1++
	}
	if is(img, x0+8, y0-1, accentColor) {
		y0--
	}
	if is(img, x0+8, y1, accentColor) {
		y1++
	}
	return image.Rect(x0, y0, x1, y1), nil
}

func row(img *image.RGBA, box image.Rectangle, y int) (out []span) {
	for _, s := range runs(func(i int) color.RGBA { return img.RGBAAt(box.Min.X+i, y) }, box.Dx()) {
		out = append(out, span{box.Min.X + s.a, box.Min.X + s.b})
	}
	return out
}

func column(img *image.RGBA, box image.Rectangle, x int) (out []span) {
	for _, s := range runs(func(i int) color.RGBA { return img.RGBAAt(x, box.Min.Y+i) }, box.Dy()) {
		out = append(out, span{box.Min.Y + s.a, box.Min.Y + s.b})
	}
	return out
}

// measure captures the dash and reads its parts along both axes.
func (r *run) measure(name string) *measurement {
	img := r.shot(name)
	box, err := bounds(img)
	fail(err)
	m := &measurement{img: img, box: box}
	m.bands = column(img, box, box.Min.X+2)
	middle := m.bands[0]
	if len(m.bands) == 3 {
		middle = m.bands[1]
	}
	m.across = row(img, box, middle.b-3)
	r.last = m
	return m
}

func (m *measurement) String() string {
	return fmt.Sprintf("dash %v across %v bands %v", m.box, lengths(m.across), lengths(m.bands))
}

// parts gives interior points and gutter centers under horizontal precedence
// with every panel shown.
func (r *run) parts() map[string][2]int {
	m := r.last
	tb, mt, mb, bt, bb := m.bands[0].b, m.bands[1].a, m.bands[1].b, m.bands[2].a, m.bands[2].b
	left, center, right := m.across[0], m.across[1], m.across[2]
	x0 := m.box.Min.X
	return map[string][2]int{
		"left": {left.a + 8, mb - 8}, "center": {center.a + 8, mb - 8}, "right": {right.a + 8, mb - 8},
		"top": {x0 + 8, tb - 8}, "bottom": {x0 + 8, bb - 8},
		"g_left": {left.b + 3, mt + 20}, "g_right": {right.a - 3, mt + 20},
		"g_top": {x0 + 60, tb + 3}, "g_bottom": {x0 + 60, bt - 3},
	}
}

// toolbar finds the centers of the toolbar's checked boxes, left to right.
func (r *run) toolbar() (boxes [][2]int) {
	img, b := r.last.img, r.last.box
	var xs []int
	for x := b.Min.X; x < b.Max.X; x++ {
		n := 0
		for y := b.Min.Y - 45; y < b.Min.Y-6; y++ {
			if is(img, x, y, accentColor) {
				n++
			}
		}
		if n >= 5 {
			xs = append(xs, x)
		}
	}
	var groups [][]int
	for _, x := range xs {
		if len(groups) > 0 && x-groups[len(groups)-1][len(groups[len(groups)-1])-1] <= 4 {
			groups[len(groups)-1] = append(groups[len(groups)-1], x)
		} else {
			groups = append(groups, []int{x})
		}
	}
	ymin, ymax := -1, -1
	for y := b.Min.Y - 45; y < b.Min.Y-6; y++ {
		for _, x := range xs {
			if is(img, x, y, accentColor) {
				if ymin < 0 {
					ymin = y
				}
				ymax = y
				break
			}
		}
	}
	for _, g := range groups {
		boxes = append(boxes, [2]int{(g[0] + g[len(g)-1]) / 2, (ymin + ymax) / 2})
	}
	return boxes
}

// outlined reports whether the box's outermost pixels, or the ring just
// outside them, show the accent outline.
func outlined(img *image.RGBA, box image.Rectangle) bool {
	ring, hits := 0, 0
	for x := box.Min.X; x < box.Max.X; x += 7 {
		ring++
		if is(img, x, box.Min.Y-1, accentColor) || is(img, x, box.Min.Y, accentColor) {
			hits++
		}
	}
	for y := box.Min.Y; y < box.Max.Y; y += 7 {
		ring++
		if is(img, box.Min.X-1, y, accentColor) || is(img, box.Min.X, y, accentColor) {
			hits++
		}
	}
	return hits > ring/2
}

func (m *measurement) centerBox() image.Rectangle {
	return image.Rect(m.across[1].a, m.bands[1].a, m.across[1].b, m.bands[1].b)
}

// resizeDash sizes the window until the measured dash has the wanted extent.
// The status line wraps in a narrow window, so the dash is measured again.
func (r *run) resizeDash(width, height int, name string) *measurement {
	for i := 0; i < 3; i++ {
		wr := windowRect(r.hwnd)
		box := r.last.box
		w, h := wr.right-wr.left, wr.bottom-wr.top
		if width > 0 {
			w += int32(width - box.Dx())
		}
		if height > 0 {
			h += int32(height - box.Dy())
		}
		if w == wr.right-wr.left && h == wr.bottom-wr.top {
			break
		}
		pSetWindowPos.Call(r.hwnd, 0, 0, 0, uintptr(w), uintptr(h), swpNoMove|swpNoZOrder)
		time.Sleep(700 * time.Millisecond)
		r.measure(name)
	}
	return r.last
}

// cpu is the example's kernel plus user time in milliseconds.
func (r *run) cpu() float64 {
	h, _, _ := pOpenProcess.Call(processQueryLimited, 0, uintptr(r.cmd.Process.Pid))
	if h == 0 {
		return -1
	}
	defer pCloseHandle.Call(h)
	var created, exited, kernel, user fileTime
	pGetProcessTimes.Call(h, uintptr(unsafe.Pointer(&created)), uintptr(unsafe.Pointer(&exited)),
		uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	return kernel.ms() + user.ms()
}

// finish waits for the example to exit and records its exit and stderr.
func (r *run) finish(how string) {
	done := make(chan error, 1)
	go func() { done <- r.cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		r.check(how+": the example exited", false, "still running after 10 s; killed")
		r.cmd.Process.Kill()
		<-done
	}
	code := r.cmd.ProcessState.ExitCode()
	r.Result["exit_code"] = code
	r.check(how+": exit code 0", code == 0, fmt.Sprintf("exit %d", code))
	var other []string
	for _, l := range completeLines(r.stderrPath) {
		if t := strings.TrimSpace(l); t != "" {
			other = append(other, t)
		}
	}
	r.Result["stderr"] = other
	r.check("stderr empty", len(other) == 0, joined(other))
}

// burst taps a chord and captures the dash as fast as the screen copy allows
// for 450 ms, returning the right panel's width in each capture with its time
// in milliseconds after the chord. Black copies are skipped.
func (r *run) burst(name string, vk uint16) (widths []int, times []int, faces []bool, kept int) {
	m := r.last
	y := m.bands[1].b - 3
	key(vkMenu, false)
	time.Sleep(20 * time.Millisecond)
	key(vk, false)
	t0 := time.Now()
	key(vk, true)
	time.Sleep(20 * time.Millisecond)
	key(vkMenu, true)
	var saved []*image.RGBA
	for time.Since(t0) < 450*time.Millisecond {
		img := copyClient(r.hwnd)
		at := int(time.Since(t0).Milliseconds())
		if allBlack(img) {
			continue
		}
		spans := row(img, m.box, y)
		width := 0
		face := true
		if len(spans) == 3 {
			width = spans[2].length()
			for x := spans[2].a; x < spans[2].b && face; x++ {
				for yy := m.bands[1].a; yy < m.bands[1].b; yy += 5 {
					if !is(img, x, yy, panelColor) {
						face = false
						break
					}
				}
			}
		}
		widths, times, faces = append(widths, width), append(times, at), append(faces, face)
		if width > 0 && width < 250 && len(saved) < 3 {
			saved = append(saved, img)
			r.save(fmt.Sprintf("%s-%03dms", name, at), img)
			kept++
		}
	}
	return widths, times, faces, kept
}

func monotonic(v []int, descending bool) bool {
	for i := 1; i < len(v); i++ {
		if descending && v[i] > v[i-1] || !descending && v[i] < v[i-1] {
			return false
		}
	}
	return true
}

func (r *run) caseMain(secondExe string) {
	r.step("start")
	out := r.drain(500 * time.Millisecond)
	r.check("the stored sizes are printed at the start", same(out, []string{sizesLine(300, 250, 200, 150)}), joined(out))
	m := r.measure("start")
	x0, y0, x1, y1 := m.box.Min.X, m.box.Min.Y, m.box.Max.X, m.box.Max.Y
	r.check("start: horizontal precedence at the stored sizes",
		equal(lengths(m.across), []int{300, x1 - x0 - 562, 250}) && equal(lengths(m.bands), []int{200, y1 - y0 - 362, 150}), m.String())
	boxes := r.toolbar()
	if len(boxes) != 4 || len(m.across) != 3 || len(m.bands) != 3 {
		r.check("four toolbar boxes and a full dash", false, fmt.Sprintf("boxes %v, %s", boxes, m))
		r.chord(ctrl, vkQ)
		r.finish("Ctrl+Q")
		return
	}
	at := r.parts()
	center := m.centerBox()
	r.check("the default center is outlined", outlined(m.img, center), fmt.Sprint(center))

	r.step("routing")
	r.label()
	out = r.settle()
	r.check("nothing focused: Shift+Alt+D is the center's", same(out, []string{"center: size label off"}), joined(out))
	r.label()
	r.settle()
	for _, part := range []string{"left", "right", "top", "bottom"} {
		r.click(at[part][0], at[part][1])
		r.label()
		r.label()
		out = r.settle()
		r.check(part+" focused: only its label toggles", same(out, []string{part + ": size label off", part + ": size label on"}), joined(out))
	}
	r.click(at["left"][0], at["left"][1])
	m = r.measure("left-focused")
	left := image.Rect(m.across[0].a, m.bands[1].a, m.across[0].b, m.bands[1].b)
	r.check("left is outlined and the center is not", outlined(m.img, left) && !outlined(m.img, center), fmt.Sprint(left, center))
	r.click(boxes[1][0], boxes[1][1])
	r.label()
	out = r.settle()
	m = r.measure("toolbar-focus")
	r.check("toolbar focus returns the default to the center, with left still shown",
		same(out, []string{"right: hidden", "center: size label off"}) && len(m.across) == 2 && m.across[0].length() == 300,
		fmt.Sprintf("%s; %s", joined(out), m))
	r.label()
	r.click(boxes[1][0], boxes[1][1])
	out = r.settle()
	m = r.measure("")
	r.check("the checkbox shows right again", same(out, []string{"center: size label on", "right: shown"}) && len(m.across) == 3 && m.across[2].length() == 250,
		fmt.Sprintf("%s; %s", joined(out), m))
	r.click(at["left"][0], at["left"][1])
	r.chord(alt, vkL)
	r.label()
	r.label()
	r.chord(alt, vkL)
	out = r.settle()
	r.check("hiding the focused edge returns the default to the center",
		same(out, []string{"left: hidden", "center: size label off", "center: size label on", "left: shown"}), joined(out))
	for _, edge := range []string{"top", "bottom"} {
		r.chord(alt, altLetter[edge])
		hidden := r.settle()
		bands := lengths(r.measure("").bands)
		r.chord(alt, altLetter[edge])
		out = append(hidden, r.settle()...)
		r.check(fmt.Sprintf("Alt+%c toggles %s", 'A'+altLetter[edge]-0x41, edge), same(out, []string{edge + ": hidden", edge + ": shown"}) && len(bands) == 2,
			fmt.Sprintf("%s; bands %v", joined(out), bands))
	}

	r.step("transition after an idle gap")
	r.measure("")
	time.Sleep(3 * time.Second)
	r.settle()
	for _, c := range []struct {
		name    string
		settled bool
	}{{"hide-right", false}, {"show-right", true}} {
		widths, times, faces, kept := r.burst(c.name, vkR)
		time.Sleep(200 * time.Millisecond)
		moving, emptyFaces := 0, true
		for i, w := range widths {
			if w > 0 && w < 250 {
				moving++
				emptyFaces = emptyFaces && faces[i]
			}
		}
		final := 0
		if c.settled {
			final = 250
		}
		ok := len(widths) > 0 && monotonic(widths, !c.settled) && widths[len(widths)-1] == final && moving > 0
		r.check(c.name+": after an idle gap the panel moves and settles", ok,
			fmt.Sprintf("widths %v at %v ms; %d captures, %d mid-transition (%d saved)", widths, times, len(widths), moving, kept))
		if moving > 0 {
			r.check(c.name+": the moving panel is an empty face", emptyFaces, fmt.Sprintf("%d mid-transition captures", moving))
		} else {
			r.untest(c.name+": the moving panel is an empty face", "no capture fell inside the transition")
		}
		out = r.settle()
		want := "right: hidden"
		if c.settled {
			want = "right: shown"
		}
		r.check(c.name+": printed", same(out, []string{want}), joined(out))
	}

	r.step("precedence")
	r.click(at["left"][0], at["left"][1])
	r.chord(alt, vkP)
	r.label()
	r.label()
	out = r.settle()
	img := r.shot("vertical")
	box, err := bounds(img)
	fail(err)
	middle := row(img, box, box.Min.Y+2)
	full := column(img, box, box.Min.X+2)
	var inner []span
	if len(middle) == 3 {
		inner = column(img, box, middle[1].a+2)
	}
	r.check("Alt+P gives left and right the corners and keeps left's focus",
		same(out, []string{"precedence: vertical", "left: size label off", "left: size label on"}) && box == m.box && len(full) == 1 &&
			equal(lengths(middle), []int{300, x1 - x0 - 562, 250}) && equal(lengths(inner), []int{200, y1 - y0 - 362, 150}),
		fmt.Sprintf("%s; dash %v full-height column %v across %v center column %v", joined(out), box, lengths(full), lengths(middle), lengths(inner)))
	r.click(boxes[3][0]+200, boxes[3][1]) // the Swap precedence button
	out = r.settle()
	m = r.measure("swapped-back")
	r.check("the toolbar button swaps back", same(out, []string{"precedence: horizontal"}) && len(m.bands) == 3, fmt.Sprintf("%s; %s", joined(out), m))

	r.step("resizing, with the desktop's cursor")
	at = r.parts()
	edges := []struct {
		name   string
		dx, dy int
		shape  string
	}{{"left", -1, 0, "sizewe"}, {"right", 1, 0, "sizewe"}, {"top", 0, -1, "sizens"}, {"bottom", 0, 1, "sizens"}}
	for i, e := range edges {
		x, y := at["g_"+e.name][0], at["g_"+e.name][1]
		r.at(at["center"][0], at["center"][1])
		before := r.cursor()
		r.at(x, y)
		over := r.cursor()
		r.press()
		r.at(x+20*e.dx, y+20*e.dy)
		r.at(x+40*e.dx, y+40*e.dy)
		r.at(x+40*e.dx+90*abs(e.dy), y+40*e.dy+60*abs(e.dx)) // along the gutter's own axis: no change
		shown := r.measure("drag-" + e.name)
		r.release()
		out = r.settle()
		want := start
		want[i] -= 40
		spans := shown.across
		if e.dy != 0 {
			spans = shown.bands
		}
		idx := 0
		if e.name == "right" || e.name == "bottom" {
			idx = 2
		}
		r.check(fmt.Sprintf("dragging %s's gutter out shrinks it by the pointer's travel", e.name),
			lastIs(out, sizesLine(want[0], want[1], want[2], want[3])) && len(spans) == 3 && spans[idx].length() == want[i],
			fmt.Sprintf("%s; spans %v", joined(out), lengths(spans)))
		lit := false
		if len(shown.across) == 3 && len(shown.bands) == 3 {
			if e.dx != 0 {
				gx := shown.across[0].b
				if e.name == "right" {
					gx = shown.across[2].a - gutter
				}
				for a := gx + 1; a < gx+5 && !lit; a++ {
					for b := shown.bands[1].a + 20; b < shown.bands[1].b-20; b++ {
						if is(shown.img, a, b, accentColor) {
							lit = true
							break
						}
					}
				}
			} else {
				gy := shown.bands[0].b
				if e.name == "bottom" {
					gy = shown.bands[2].a - gutter
				}
				mid := (x0 + x1) / 2
				for b := gy + 1; b < gy+5 && !lit; b++ {
					for a := mid - 8; a < mid+8; a++ {
						if is(shown.img, a, b, accentColor) {
							lit = true
							break
						}
					}
				}
			}
		}
		r.check(e.name+"'s grip mark lights during the drag", lit, "")
		r.check(fmt.Sprintf("%s: arrow off the gutter, %s over it", e.name, e.shape), before == "arrow" && over == e.shape, fmt.Sprintf("cursors [%s %s]", before, over))
		r.drag(x+40*e.dx, y+40*e.dy, [2]int{0, 0}, [2]int{-40 * e.dx, -40 * e.dy})
		back := r.cursor()
		out = r.settle()
		r.check(e.name+" drags back", lastIs(out, sizesLine(start[0], start[1], start[2], start[3])), joined(out))
		r.check(e.name+": the release that puts the gutter back under the pointer leaves the resize cursor", back == e.shape, "cursor "+back)

		// Past the panel's minimum the gutter stops and the pointer goes on,
		// so only the held press can show a resize cursor there. The release
		// comes at that same point, and nothing moves before the next sample.
		minimum := 120
		if e.dy != 0 {
			minimum = 80
		}
		travel := start[i] - minimum
		r.at(x, y)
		r.press()
		for _, s := range []int{travel / 2, travel, travel + 40} {
			r.at(x+s*e.dx, y+s*e.dy)
		}
		held := r.cursor()
		m = r.measure("past-limit-" + e.name)
		px, py := x+(travel+40)*e.dx, y+(travel+40)*e.dy
		spans = m.across
		pos := px
		if e.dy != 0 {
			spans, pos = m.bands, py
		}
		clear := 0
		for _, s := range spans {
			if s.a <= pos && pos < s.b {
				clear = min(pos-s.a, s.b-pos)
			}
		}
		r.release()
		released := r.cursor()
		want = start
		want[i] = minimum
		out = r.settle()
		stopped := -1
		if len(spans) == 3 {
			stopped = spans[idx].length()
		}
		r.check(fmt.Sprintf("%s: past its minimum the cursor holds off the gutter, and the release alone restores the arrow", e.name),
			held == e.shape && released == "arrow" && clear >= 10 && stopped == minimum && lastIs(out, sizesLine(want[0], want[1], want[2], want[3])),
			fmt.Sprintf("cursors [%s %s], pointer (%d,%d), spans %v, clear of gutters %d, %s", held, released, px, py, lengths(spans), clear, joined(out)))
		r.drag(x+travel*e.dx, y+travel*e.dy, [2]int{-travel / 2 * e.dx, -travel / 2 * e.dy}, [2]int{-travel * e.dx, -travel * e.dy})
		out = r.settle()
		r.check(e.name+" returns from its minimum", lastIs(out, sizesLine(start[0], start[1], start[2], start[3])), joined(out))
	}

	r.step("a held press canceled by hiding its panel; the pointer never moves")
	x, y := at["g_left"][0], at["g_left"][1]
	r.at(x, y)
	r.press()
	held := r.cursor()
	r.chord(alt, vkL)
	out = r.settle()
	canceled := r.cursor()
	r.at(x-40, y)
	r.release()
	out = append(out, r.settle()...)
	r.check("Alt+L cancels left's drag and restores the arrow under a still pointer",
		held == "sizewe" && canceled == "arrow" && same(out, []string{"left: hidden"}), fmt.Sprintf("cursors [%s %s]; %s", held, canceled, joined(out)))
	r.at(x, y)
	r.chord(alt, vkL)
	out = r.settle()
	shape := r.cursor()
	r.check("showing left again puts the cursor back under a still pointer", shape == "sizewe" && same(out, []string{"left: shown"}), fmt.Sprintf("cursor %s; %s", shape, joined(out)))
	r.click(x, y)
	out = r.settle()
	r.check("a click on a gutter changes nothing", len(out) == 0, joined(out))

	r.step("a press placed and pressed in one batch, without hovering the gutter first")
	r.at(at["center"][0], at["center"][1])
	before := r.cursor()
	o := r.origin()
	fail(pressAt(o.x+int32(x), o.y+int32(y)))
	time.Sleep(60 * time.Millisecond)
	pressed := r.cursor()
	p := cursorPos()
	landed := int(p.x-o.x) >= r.last.across[0].b && int(p.x-o.x) < r.last.across[0].b+gutter
	r.release()
	out = r.settle()
	r.check("a press on a gutter without prior hover shows the resize cursor at once",
		before == "arrow" && pressed == "sizewe" && landed && len(out) == 0,
		fmt.Sprintf("cursors [%s %s]; pointer landed at client (%d,%d), gutter x %d..%d; %s", before, pressed, p.x-o.x, p.y-o.y, r.last.across[0].b, r.last.across[0].b+gutter, joined(out)))

	r.step("the window's own frame cursors")
	wr := windowRect(r.hwnd)
	pSetCursorPos.Call(uintptr(wr.left+3), uintptr((wr.top+wr.bottom)/2))
	time.Sleep(60 * time.Millisecond)
	leftEdge := r.cursor()
	pSetCursorPos.Call(uintptr((wr.left+wr.right)/2), uintptr(wr.bottom-3))
	time.Sleep(60 * time.Millisecond)
	bottomEdge := r.cursor()
	pSetCursorPos.Call(uintptr(o.x+200), uintptr(o.y-12))
	time.Sleep(60 * time.Millisecond)
	caption := r.cursor()
	r.check("the frame's own cursors: sizewe at the left edge, sizens at the bottom edge, arrow on the caption",
		leftEdge == "sizewe" && bottomEdge == "sizens" && caption == "arrow", fmt.Sprintf("[%s %s %s]", leftEdge, bottomEdge, caption))

	r.step("another process's window on top of this one keeps its own cursor")
	r.otherWindow(secondExe, x, y)

	r.step("hover does no frame work")
	r.measure("")
	at = r.parts()
	x, y = at["g_left"][0], at["g_left"][1]
	moves := func(step int) float64 {
		time.Sleep(500 * time.Millisecond)
		before := r.cpu()
		for i := 0; i < 40; i++ {
			r.at(x, y+i%20)
			r.at(x+step, y)
		}
		time.Sleep(300 * time.Millisecond)
		return r.cpu() - before
	}
	hover := moves(30)
	r.at(x, y)
	r.press()
	dragged := moves(-30)
	r.at(x, y)
	r.release()
	out = r.settle()
	r.check("hovering in and out of a gutter renders nothing", lastIs(out, sizesLine(start[0], start[1], start[2], start[3])) && hover*5 < dragged,
		fmt.Sprintf("hover %.1f ms, drag %.1f ms of CPU for 80 moves each; %s", hover, dragged, joined(out)))

	r.step("constrained widths and heights, measured on the dash itself")
	type rowCase struct {
		width int
		want  []int
	}
	rows := []rowCase{{1000, []int{300, 438, 250}}, {642, []int{300, 80, 250}}, {600, []int{300, 80, 208}}, {512, []int{300, 80, 120}},
		{450, []int{238, 80, 120}}, {332, []int{120, 80, 120}}, {252, []int{120, 120}}, {200, []int{120, 68}}}
	order := append([]rowCase(nil), rows...)
	for i := len(rows) - 2; i >= 0; i-- {
		order = append(order, rows[i])
	}
	for _, c := range order {
		m = r.resizeDash(c.width, 0, fmt.Sprintf("width-%d", c.width))
		r.check(fmt.Sprintf("dash width %d", c.width), equal(lengths(m.across), c.want) && m.box.Dx() == c.width, m.String())
	}
	out = r.settle()
	r.check("widths changed no stored size", len(out) == 0, joined(out))
	for _, c := range []struct {
		height int
		want   []int
	}{{442, []int{200, 80, 150}}, {372, []int{200, 80, 80}}, {252, []int{80, 80, 80}}} {
		m = r.resizeDash(0, c.height, fmt.Sprintf("height-%d", c.height))
		r.check(fmt.Sprintf("dash height %d", c.height), equal(lengths(m.bands), c.want), m.String())
	}
	m = r.resizeDash(0, 709, "height-709")
	out = r.settle()
	r.check("heights come back", equal(lengths(m.bands), []int{200, 347, 150}) && len(out) == 0, fmt.Sprintf("%s; %s", m, joined(out)))

	r.step("the reversal at width 600")
	m = r.resizeDash(600, 0, "width-600-again")
	at = r.parts()
	x, y = at["g_left"][0], at["g_left"][1]
	r.at(x, y)
	r.press()
	r.at(x-5, y)
	r.at(x-10, y)
	inward := r.settle()
	m1 := lengths(r.measure("reversal-in").across)
	r.at(x-5, y)
	r.at(x, y)
	r.release()
	back := r.settle()
	m = r.measure("reversal-back")
	r.check("at 600, left in by 10 lets right recover, and back restores both",
		lastIs(inward, sizesLine(290, 250, 200, 150)) && lastIs(back, sizesLine(300, 250, 200, 150)) && equal(m1, []int{290, 80, 218}) && equal(lengths(m.across), []int{300, 80, 208}),
		fmt.Sprintf("inward %v (%s), back %v (%s)", m1, joined(inward), lengths(m.across), joined(back)))

	r.step("idle, then Ctrl+Q")
	time.Sleep(time.Second)
	before2 := r.cpu()
	time.Sleep(3 * time.Second)
	used := r.cpu() - before2
	r.check("a settled window is idle", used <= 16, fmt.Sprintf("%.1f ms of CPU over 3 s", used))
	r.chord(ctrl, vkQ)
	out = r.settle()
	r.check("Ctrl+Q quits", same(out, []string{"window: quit"}), joined(out))
	r.finish("Ctrl+Q")
}

// otherWindow starts a second process of the example as a topmost window
// whose center lies over this window's left gutter at (gx, gy), and checks
// that this window's zone changes leave the cursor over it alone.
func (r *run) otherWindow(exe string, gx, gy int) {
	second := &run{exe: exe, out: r.out, name: r.name + "-second", Result: map[string]any{}, driverLog: r.driverLog}
	second.stdoutPath, second.stderrPath = filepath.Join(r.out, second.name+".stdout"), filepath.Join(r.out, second.name+".stderr")
	stdout, err := os.Create(second.stdoutPath)
	fail(err)
	stderr, err := os.Create(second.stderrPath)
	fail(err)
	second.cmd = exec.Command(exe)
	second.cmd.Stdout, second.cmd.Stderr = stdout, stderr
	fail(second.cmd.Start())
	started = append(started, second.cmd.Process)
	second.hwnd = second.await("Dash")
	time.Sleep(700 * time.Millisecond)
	// Place B so that B's center region (client x 322 and beyond under the
	// start sizes) lies over A's gutter point, then put it above A.
	o := r.origin()
	target := point{o.x + int32(gx), o.y + int32(gy)}
	bo := origin(second.hwnd)
	bw := windowRect(second.hwnd)
	dx, dy := target.x-(bo.x+422), target.y-(bo.y+300)
	pSetWindowPos.Call(second.hwnd, hwndTopmost, uintptr(int32(bw.left+dx)), uintptr(int32(bw.top+dy)), 0, 0, swpNoSize|swpNoActive)
	time.Sleep(500 * time.Millisecond)
	r.activate(r.hwnd)
	fg, _, _ := pGetForegroundWindow.Call()
	pSetCursorPos.Call(uintptr(target.x), uintptr(target.y))
	time.Sleep(100 * time.Millisecond)
	under := windowFromPoint(target)
	overB := r.cursor()
	r.chord(alt, vkR) // A's right panel hides: A's zones change while the pointer is over B
	out := r.settle()
	afterHide := r.cursor()
	r.chord(alt, vkR)
	out = append(out, r.settle()...)
	afterShow := r.cursor()
	r.check("another window on top keeps its own arrow while this window's zones change under it",
		fg == r.hwnd && under == second.hwnd && overB == "arrow" && afterHide == "arrow" && afterShow == "arrow" && same(out, []string{"right: hidden", "right: shown"}),
		fmt.Sprintf("foreground is A: %v; WindowFromPoint is B: %v; cursors [%s %s %s]; %s", fg == r.hwnd, under == second.hwnd, overB, afterHide, afterShow, joined(out)))
	pPostMessageW.Call(second.hwnd, wmClose, 0, 0)
	second.finish("closing the second process's window")
	r.checks = append(r.checks, second.checks...)
	time.Sleep(300 * time.Millisecond)
	// With B gone, the gutter is under the still pointer again; the next
	// motion over A shows its shape.
	r.at(gx, gy+1)
	shape := r.cursor()
	r.check("with the other window gone, the gutter under the pointer shows sizewe at the next motion", shape == "sizewe", "cursor "+shape)
}

// caseTwo drives the diagnostic build's two windows: a drag in A whose
// pointer ends over B while B's right panel toggles every second.
func (r *run) caseTwo() {
	bHwnd := r.await("Dash B")
	// B beside A, to the right, same size.
	ar := windowRect(r.hwnd)
	pSetWindowPos.Call(bHwnd, 0, uintptr(int32(ar.right+20)), uintptr(int32(ar.top)), 0, 0, swpNoSize|swpNoZOrder|swpNoActive)
	time.Sleep(500 * time.Millisecond)
	r.activate(r.hwnd)
	r.drain(500 * time.Millisecond)
	m := r.measure("two-start")
	if len(m.across) != 3 || len(m.bands) != 3 {
		r.check("A's dash is whole", false, m.String())
		r.chord(ctrl, vkQ)
		r.finish("Ctrl+Q")
		return
	}
	at := r.parts()
	gx, gy := at["g_left"][0], at["g_left"][1]
	bo := origin(bHwnd)
	bCenter := point{bo.x + 500, bo.y + 300} // inside B's center region at the start sizes
	r.at(gx, gy)
	over := r.cursor()
	r.press()
	o := r.origin()
	for _, f := range []float64{0.25, 0.5, 0.75, 1} {
		pSetCursorPos.Call(uintptr(o.x+int32(gx)+int32(f*float64(bCenter.x-o.x-int32(gx)))), uintptr(o.y+int32(gy)+int32(f*float64(bCenter.y-o.y-int32(gy)))))
		time.Sleep(50 * time.Millisecond)
	}
	under := windowFromPoint(bCenter)
	var heldShapes []string
	for i := 0; i < 5; i++ {
		heldShapes = append(heldShapes, r.cursor())
		time.Sleep(400 * time.Millisecond)
	}
	out := r.settle()
	toggles := 0
	for _, l := range out {
		if strings.HasPrefix(l, "B right:") {
			toggles++
		}
	}
	held := true
	for _, s := range heldShapes {
		held = held && s == "sizewe"
	}
	r.release()
	afterRelease := r.cursor()
	pSetCursorPos.Call(uintptr(bCenter.x+1), uintptr(bCenter.y))
	afterMove := r.cursor()
	out = append(out, r.settle()...)
	r.check("A's drag holds its cursor over B while B's zones change",
		under == bHwnd && held && toggles >= 2, fmt.Sprintf("over A's gutter %s; WindowFromPoint is B: %v; cursors %v; B toggled %d times; %s", over, under == bHwnd, heldShapes, toggles, joined(out)))
	r.check("after the release over B, the next pointer movement shows B's own cursor", afterMove == "arrow",
		fmt.Sprintf("right after the release %s, after a 1 px move %s", afterRelease, afterMove))
	// B's gutter now shows B's shape.
	bm := copyClient(bHwnd)
	if allBlack(bm) {
		bm = printClient(bHwnd)
	}
	r.save("two-b", bm)
	if bb, err := bounds(bm); err == nil {
		bands := column(bm, bb, bb.Min.X+2)
		if len(bands) == 3 {
			across := row(bm, bb, bands[1].b-3)
			if len(across) >= 2 {
				pSetCursorPos.Call(uintptr(bo.x+int32(across[0].b+3)), uintptr(bo.y+int32(bands[1].a+20)))
				shape := r.cursor()
				r.check("B's left gutter shows sizewe after A's drag", shape == "sizewe", "cursor "+shape)
			}
		}
	}
	r.chord(ctrl, vkQ)
	out = r.settle()
	r.check("Ctrl+Q quits both windows", lastIs(out, "window: quit") || len(out) > 0 && strings.Contains(joined(out), "window: quit"), joined(out))
	r.finish("Ctrl+Q")
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// started are the example processes, killed when the driver gives up.
var started []*os.Process

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "driver:", err)
		for _, p := range started {
			p.Kill()
		}
		os.Exit(2)
	}
}

func main() {
	exe := flag.String("exe", "", "the example executable")
	second := flag.String("second", "", "executable for the other-window check (default: -exe)")
	out := flag.String("out", "", "output directory (created; must not hold an earlier run of the same name)")
	name := flag.String("name", "", "file prefix in the output directory (default: the case)")
	which := flag.String("case", "main", "main, close or two")
	flag.Parse()
	if *exe == "" || *out == "" {
		fail(fmt.Errorf("-exe and -out are required"))
	}
	if *name == "" {
		*name = *which
	}
	if *second == "" {
		*second = *exe
	}
	fail(os.MkdirAll(*out, 0o755))
	if _, err := os.Stat(filepath.Join(*out, *name+".result.json")); err == nil {
		fail(fmt.Errorf("%s holds an earlier %q run; use a fresh directory or name", *out, *name))
	}
	r := &run{exe: *exe, out: *out, name: *name, Result: map[string]any{}}
	r.stdoutPath, r.stderrPath = filepath.Join(*out, *name+".stdout"), filepath.Join(*out, *name+".stderr")
	var err error
	r.driverLog, err = os.Create(filepath.Join(*out, *name+".driver.log"))
	fail(err)
	defer r.driverLog.Close()
	r.Result["example"], r.Result["case"] = *exe, *which
	r.Result["input"] = "synthetic SendInput in the interactive session; cursor shapes from GetCursorInfo against LoadCursorW handles"
	r.Result["started_at"] = time.Now().Format(time.RFC3339)
	switch *which {
	case "main":
		r.start("Dash")
		r.caseMain(*second)
	case "close":
		r.start("Dash")
		r.drain(500 * time.Millisecond)
		pPostMessageW.Call(r.hwnd, wmClose, 0, 0)
		r.finish("closing the window")
	case "two":
		r.args = []string{"-two"}
		r.start("Dash")
		r.caseTwo()
	default:
		fail(fmt.Errorf("unknown case %q", *which))
	}
	failed := 0
	for _, c := range r.checks {
		if !c.OK {
			failed++
		}
	}
	r.Result["checks"], r.Result["failed"], r.Result["untested"], r.Result["steps"] = r.checks, failed, r.untested, r.steps
	b, _ := json.MarshalIndent(r.Result, "", " ")
	fail(os.WriteFile(filepath.Join(*out, *name+".result.json"), append(b, '\n'), 0o644))
	fmt.Printf("== %s: %d checks, %d failed, %d untested\n", *which, len(r.checks), failed, len(r.untested))
	if failed > 0 {
		os.Exit(1)
	}
}
