//go:build windows && amd64

// Command filetree drives the stage 6 examples on Windows with injected input
// (SendInput): dfx2_example_filetree over a generated folder, the scrolling
// fader gallery dfx2_example_faders, and dfx2_example_counter for the
// double-click check. It judges the examples' own stdout lines and screen
// copies of their client areas, measured in client pixels from their colors,
// as the Linux drivers evidence/example-ports/linux/filetree_drive.py and
// wheel_drive.py (--gallery) do from compositor pixels. It runs in the
// interactive session, so the pointer, wheel and keyboard are real but
// synthetic; held keys are re-sent, since injected input gets no hardware
// repeat. Adapted from the stage 5 dash driver in ../dash.
//
// Cases: "filetree" (the Linux audition's operations over a folder generated
// in -out, with the Windows readings of an unreadable folder and symbolic
// links), "gallery" (the Linux gallery audition, WM_MOUSEHWHEEL in both
// directions, a lone Alt tap, and a double press on a fader's thumb dragged
// out of the window) and "clicks" (two quick clicks on the counter's button,
// judged against spaced clicks).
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
	pSendInput                = user32.NewProc("SendInput")
	pPostMessageW             = user32.NewProc("PostMessageW")
	pMapVirtualKeyW           = user32.NewProc("MapVirtualKeyW")
	pGetWindowRect            = user32.NewProc("GetWindowRect")
	pSetWindowPos             = user32.NewProc("SetWindowPos")
	pGetDoubleClickTime       = user32.NewProc("GetDoubleClickTime")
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
	mouseRightDown            = 0x0008
	mouseRightUp              = 0x0010
	mouseWheel                = 0x0800
	mouseHWheel               = 0x1000
	keyExtended               = 0x0001
	keyUp                     = 0x0002
	wheelDelta                = 120
	wmClose                   = 0x0010
	srcCopy                   = 0x00cc0020
	swpNoSize, swpNoMove      = 0x0001, 0x0002
	swpNoZOrder               = 0x0004
	processQueryLimited       = 0x1000

	vkTab, vkReturn, vkShift, vkControl, vkMenu, vkSpace = 0x09, 0x0d, 0x10, 0x11, 0x12, 0x20
	vkPrior, vkNext, vkEnd, vkHome                       = 0x21, 0x22, 0x23, 0x24
	vkLeft, vkUp, vkRight, vkDown                        = 0x25, 0x26, 0x27, 0x28
)

var (
	backgroundColor = color.RGBA{30, 31, 36, 255}   // ui's window background
	accentColor     = color.RGBA{79, 163, 247, 255} // focus rings, fader fills, checked boxes
	activeRow       = color.RGBA{47, 77, 110, 255}  // ui's treeHighlight: the selected row while the tree takes keys
	faceColor       = color.RGBA{62, 63, 67, 255}   // ui's buttonFace: button faces and the gray selected row
	thumbColor      = color.RGBA{81, 81, 84, 255}   // ui's scrollColor: a resting scrollbar thumb
	heldColor       = color.RGBA{57, 104, 152, 255} // ui's buttonPressed: a dragged thumb
)

// Geometry from docs/current/ui.md and the examples, in logical units at
// scale 1: the root padding, the tree's rows, indent and arrow box, a scroll
// lane, the gallery's strip pitch (128 wide, 16 apart) and a fader's track
// center within its strip, and the fader's own parts.
const (
	padding      = 16
	rowHeight    = 22
	lane         = 12
	stripPitch   = 144
	faderLead    = 18
	faderHeight  = 160
	faderInset   = 2
	faderHandle  = 18
	faderTravel  = faderHeight - 2*faderInset - faderHandle
	trackTopOff  = faderInset + faderHandle/2 // the track starts 11 below the fader's top
	wheelNotchPx = 70
)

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

// wheel injects one wheel movement, in WHEEL_DELTA units: for the vertical
// wheel positive is away from the user; for the horizontal wheel Windows
// documents positive as rotated to the right.
func wheel(delta int32, horizontal bool) error {
	in := mouseInput{kind: inputMouse, data: uint32(delta), flags: mouseWheel}
	if horizontal {
		in.flags = mouseHWheel
	}
	return sendInputs(unsafe.Pointer(&in), 1, unsafe.Sizeof(in))
}

// key presses or releases a virtual key with its scan code, as a keyboard
// would. extended marks the keypad's Enter.
func key(vk uint16, up, extended bool) error {
	scan, _, _ := pMapVirtualKeyW.Call(uintptr(vk), 0) // MAPVK_VK_TO_VSC
	in := keyInput{kind: inputKeyboard, vk: vk, scan: uint16(scan)}
	if up {
		in.flags |= keyUp
	}
	if extended {
		in.flags |= keyExtended
	}
	return sendInputs(unsafe.Pointer(&in), 1, unsafe.Sizeof(in))
}

func cursorPos() point {
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

// findWindow returns the process's visible top-level window with the title.
func findWindow(pid uint32, title string) (hwnd uintptr) {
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
		if syscall.UTF16ToString(buf[:n]) != title {
			return 1
		}
		hwnd = h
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

type span struct{ a, b int }

func (s span) length() int { return s.b - s.a }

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
	lastPress      point
	lastPressAt    time.Time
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

func (r *run) check(name string, ok bool, detail string) bool {
	r.checks = append(r.checks, check{Check: name, OK: ok, Detail: detail})
	if ok {
		r.logf("ok   %s -- %s", name, detail)
	} else {
		r.logf("FAIL %s -- %s", name, detail)
	}
	return ok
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
	cw, ch := r.clientSize()
	r.Result["window"] = fmt.Sprintf("%#x %q", r.hwnd, title)
	r.Result["foreground"] = fg == r.hwnd
	r.Result["dpi"] = dpi
	r.Result["client"] = fmt.Sprintf("%dx%d", cw, ch)
	r.logf("window %#x %q dpi %d client %dx%d foreground=%v", r.hwnd, title, dpi, cw, ch, fg == r.hwnd)
}

// await waits for the process's visible window with the title.
func (r *run) await(title string) uintptr {
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if h := findWindow(uint32(r.cmd.Process.Pid), title); h != 0 {
			return h
		}
	}
	r.cmd.Process.Kill()
	fail(fmt.Errorf("no visible window %q appeared", title))
	return 0
}

// activate clicks a window's caption and asks for the foreground.
func (r *run) activate(hwnd uintptr) {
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

// resizeClient sizes the window until its client area has the wanted size.
func (r *run) resizeClient(w, h int) {
	for i := 0; i < 3; i++ {
		cw, ch := r.clientSize()
		if int(cw) == w && int(ch) == h {
			return
		}
		wr := windowRect(r.hwnd)
		pSetWindowPos.Call(r.hwnd, 0, 0, 0, uintptr(wr.right-wr.left+int32(w)-cw), uintptr(wr.bottom-wr.top+int32(h)-ch), swpNoMove|swpNoZOrder)
		time.Sleep(700 * time.Millisecond)
	}
	cw, ch := r.clientSize()
	fail(fmt.Errorf("the client area is %dx%d, want %dx%d", cw, ch, w, h))
}

// lines returns the example's complete stdout lines so far.
func (r *run) lines() []string { return completeLines(r.stdoutPath) }

func completeLines(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	parts := strings.Split(string(b), "\n")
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

func (r *run) settle() []string { return r.drain(400 * time.Millisecond) }

// said checks that the example printed exactly the wanted lines since the
// last drain.
func (r *run) said(name string, want []string, wait time.Duration) bool {
	out := r.drain(wait)
	return r.check(name, same(out, want), fmt.Sprintf("stdout [%s], want [%s]", joined(out), joined(want)))
}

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
		key(m, false, false)
		time.Sleep(20 * time.Millisecond)
	}
	key(vk, false, false)
	time.Sleep(30 * time.Millisecond)
	key(vk, true, false)
	for i := len(mods) - 1; i >= 0; i-- {
		time.Sleep(20 * time.Millisecond)
		key(mods[i], true, false)
	}
	time.Sleep(60 * time.Millisecond)
}

func (r *run) tap(vk uint16) { r.chord(nil, vk) }

// keypadEnter taps the keypad's Enter: VK_RETURN with the extended-key flag.
func (r *run) keypadEnter() {
	key(vkReturn, false, true)
	time.Sleep(30 * time.Millisecond)
	key(vkReturn, true, true)
	time.Sleep(60 * time.Millisecond)
}

// hold keeps a key down for d with synthetic repeats every 33 ms, about the
// fastest system rate; Windows marks each one with the previous-state bit, as
// a held key's repeats are. Injected input gets no hardware auto-repeat.
func (r *run) hold(vk uint16, d time.Duration) {
	key(vk, false, false)
	for end := time.Now().Add(d); time.Now().Before(end); {
		time.Sleep(33 * time.Millisecond)
		key(vk, false, false)
	}
	key(vk, true, false)
	time.Sleep(60 * time.Millisecond)
}

var (
	ctrl  = []uint16{vkControl}
	shift = []uint16{vkShift}
)

// at moves the pointer to client coordinates and lets the motion arrive.
func (r *run) at(x, y int) {
	o := r.origin()
	pSetCursorPos.Call(uintptr(o.x+int32(x)), uintptr(o.y+int32(y)))
	time.Sleep(50 * time.Millisecond)
}

// atScreen moves the pointer to screen coordinates.
func (r *run) atScreen(x, y int32) {
	pSetCursorPos.Call(uintptr(x), uintptr(y))
	time.Sleep(50 * time.Millisecond)
}

func (r *run) down()    { button(mouseLeftDown); time.Sleep(60 * time.Millisecond) }
func (r *run) up()      { button(mouseLeftUp); time.Sleep(120 * time.Millisecond) }
func (r *run) release() { r.up() }

// press clicks at a client point the given number of times, each pair quick
// enough for the system's double-click time. Two separate presses at one
// point are kept apart by more than that time, so no accidental double-click
// is injected.
func (r *run) press(x, y, times int, right bool) {
	o := r.origin()
	p := point{o.x + int32(x), o.y + int32(y)}
	if abs(int(p.x-r.lastPress.x)) <= 4 && abs(int(p.y-r.lastPress.y)) <= 4 {
		if gap := doubleClickTime() + 150*time.Millisecond - time.Since(r.lastPressAt); gap > 0 {
			time.Sleep(gap)
		}
	}
	r.at(x, y)
	down, up := uint32(mouseLeftDown), uint32(mouseLeftUp)
	if right {
		down, up = mouseRightDown, mouseRightUp
	}
	for i := 0; i < times; i++ {
		if i > 0 {
			time.Sleep(60 * time.Millisecond)
		}
		button(down)
		time.Sleep(40 * time.Millisecond)
		button(up)
	}
	r.lastPress, r.lastPressAt = p, time.Now()
	time.Sleep(250 * time.Millisecond)
}

func (r *run) click(x, y int) { r.press(x, y, 1, false) }

func doubleClickTime() time.Duration {
	ms, _, _ := pGetDoubleClickTime.Call()
	return time.Duration(ms) * time.Millisecond
}

// notch sends vertical wheel movement at the pointer, positive up, in
// notches; shifted holds Shift around it.
func (r *run) notch(notches float64, shifted bool) {
	if shifted {
		key(vkShift, false, false)
		time.Sleep(20 * time.Millisecond)
	}
	fail(wheel(int32(notches*wheelDelta), false))
	time.Sleep(100 * time.Millisecond)
	if shifted {
		key(vkShift, true, false)
	}
	time.Sleep(200 * time.Millisecond)
}

// notches sends n quick vertical notches in one direction, positive up.
func (r *run) notches(n int, dir float64) {
	for i := 0; i < n; i++ {
		fail(wheel(int32(dir*wheelDelta), false))
		time.Sleep(60 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
}

// sideways sends horizontal wheel movement (WM_MOUSEHWHEEL), positive right.
func (r *run) sideways(notches float64) {
	fail(wheel(int32(notches*wheelDelta), true))
	time.Sleep(300 * time.Millisecond)
}

// shot copies the client area from the screen and saves it under name.
func (r *run) shot(name string) *image.RGBA {
	img := capture(r.hwnd)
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

// capture copies the client area from the screen into a DIB section and reads
// GDI's own bits (GetDIBits into a Go heap slice sets no lines for large
// buffers; see the stage 5 record).
func capture(hwnd uintptr) *image.RGBA {
	w, h := clientSize(hwnd)
	o := origin(hwnd)
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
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
	pBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(o.x), uintptr(o.y), srcCopy)
	pGdiFlush.Call()
	buf := unsafe.Slice(bits, int(w)*int(h)*4)
	for y := 0; y < int(h); y++ {
		for x := 0; x < int(w); x++ {
			i := (y*int(w) + x) * 4
			img.SetRGBA(x, y, color.RGBA{buf[i+2], buf[i+1], buf[i], 255})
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

// runsOf splits a line of n pixels into the runs where match holds that are
// at least minLen long.
func runsOf(n, minLen int, match func(i int) bool) (spans []span) {
	begin := -1
	for i := 0; i <= n; i++ {
		hit := i < n && match(i)
		if hit && begin < 0 {
			begin = i
		} else if !hit && begin >= 0 {
			if i-begin >= minLen {
				spans = append(spans, span{begin, i})
			}
			begin = -1
		}
	}
	return spans
}

// diff returns the bounding box of the pixels that differ between two images
// of the same size, or an empty rectangle.
func diff(a, b *image.RGBA) image.Rectangle {
	box := image.Rectangle{}
	if a.Rect != b.Rect {
		return a.Rect
	}
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

func crop(img *image.RGBA, r image.Rectangle) *image.RGBA {
	r = r.Intersect(img.Rect)
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			out.SetRGBA(x, y, img.RGBAAt(r.Min.X+x, r.Min.Y+y))
		}
	}
	return out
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

// idle checks that a settled window uses at most one processor tick over
// three seconds, as the Linux drivers do.
func (r *run) idle() {
	time.Sleep(time.Second)
	before := r.cpu()
	time.Sleep(3 * time.Second)
	used := r.cpu() - before
	r.check("a settled window is idle", used <= 16, fmt.Sprintf("%.1f ms of CPU over 3 s", used))
}

// close posts WM_CLOSE, waits for the example to exit and records its exit
// code and stderr; stderrOK judges the stderr lines.
func (r *run) close(how string, stderrOK func([]string) bool, want string) {
	pPostMessageW.Call(r.hwnd, wmClose, 0, 0)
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
	var lines []string
	for _, l := range completeLines(r.stderrPath) {
		if t := strings.TrimSpace(l); t != "" {
			lines = append(lines, t)
		}
	}
	r.Result["stderr"] = lines
	r.check(how+": exit 0 and "+want, code == 0 && stderrOK(lines), fmt.Sprintf("exit %d; stderr [%s]", code, joined(lines)))
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// ---- the fader gallery ----

// bank is one reading of the gallery: its bars, the fader tracks in view and
// the first visible fader's extent.
type bank struct {
	img      *image.RGBA
	cw, ch   int
	bars     map[string]image.Rectangle // "x" along the bottom, "y" down the right
	held     map[string]bool            // the thumb is blue
	tracks   []int                      // track centers in view, left to right
	faderTop int                        // the first track's fader top, or -1
}

func (b *bank) String() string {
	return fmt.Sprintf("bars %v held %v tracks %v faderTop %d", b.bars, b.held, b.tracks, b.faderTop)
}

// look measures the gallery. The bars are read along the middle of each lane,
// where a thumb is a long run of one color (the instructions' text reaches the
// vertical lane's column, so short runs do not count). A fader's track is a
// column with at least 12 accent pixels; its start plus two is the center.
func (r *run) look(name string) *bank {
	img := r.shot(name)
	cw, ch := img.Rect.Dx(), img.Rect.Dy()
	b := &bank{img: img, cw: cw, ch: ch, bars: map[string]image.Rectangle{}, held: map[string]bool{}, faderTop: -1}
	x, y := cw-padding-lane/2, ch-padding-lane/2
	for _, c := range []color.RGBA{thumbColor, heldColor} {
		for _, s := range runsOf(ch, 20, func(i int) bool { return is(img, x, i, c) }) {
			b.bars["y"], b.held["y"] = image.Rect(x-4, s.a, x+4, s.b), c == heldColor
		}
		for _, s := range runsOf(cw, 20, func(i int) bool { return is(img, i, y, c) }) {
			b.bars["x"], b.held["x"] = image.Rect(s.a, y-4, s.b, y+4), c == heldColor
		}
	}
	var columns []bool
	for x := 0; x < cw; x++ {
		n := 0
		for y := 0; y < ch; y++ {
			if is(img, x, y, accentColor) {
				n++
			}
		}
		columns = append(columns, n >= 12)
	}
	for x := 0; x < cw; x++ {
		if columns[x] && (x == 0 || !columns[x-1]) {
			b.tracks = append(b.tracks, x+2)
		}
	}
	if len(b.tracks) > 0 {
		// Walk up from the first accent pixel through the track to its top.
		cx := b.tracks[0]
		top := -1
		for y := 0; y < ch; y++ {
			if is(img, cx, y, accentColor) {
				top = y
				break
			}
		}
		for top > 0 && !is(img, cx, top-1, backgroundColor) {
			top--
		}
		if top >= 0 {
			b.faderTop = top - trackTopOff
		}
	}
	return b
}

func (b *bank) center(axis string) (int, int) {
	r := b.bars[axis]
	return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2
}

// offset is how far the bank has scrolled sideways, from where the first
// visible track lies against where the first track lay at rest. Strips are
// alike, one pitch apart.
func (b *bank) offset(first int) int {
	if len(b.tracks) == 0 {
		return -1
	}
	return ((first-b.tracks[0])%stripPitch + stripPitch) % stripPitch
}

// dragThumb presses a thumb's center and moves through offsets from it,
// releasing at the last unless hold is set.
func (r *run) dragThumb(b *bank, axis string, hold bool, path ...[2]int) {
	x, y := b.center(axis)
	r.at(x, y)
	r.down()
	for _, p := range path {
		r.at(x+p[0], y+p[1])
	}
	time.Sleep(200 * time.Millisecond)
	if !hold {
		r.release()
		time.Sleep(200 * time.Millisecond)
	}
}

// home scrolls both axes back to their start by their thumbs and returns the
// bank's pixels below the instructions, which differ from an earlier reading
// only if a value changed.
func (r *run) home(bankTop int) *image.RGBA {
	b := r.look("")
	for _, axis := range []string{"y", "x"} {
		if _, ok := b.bars[axis]; ok {
			away := [2]int{0, -2000}
			if axis == "x" {
				away = [2]int{-2000, 0}
			}
			r.dragThumb(b, axis, false, away)
			b = r.look("")
		}
	}
	return crop(b.img, image.Rect(0, bankTop, b.cw, b.ch))
}

func (r *run) unchanged(before *image.RGBA, bankTop int, name string) {
	box := diff(before, r.home(bankTop))
	r.check(name, box.Empty(), fmt.Sprintf("differs %v", box))
}

// handleSpan finds a fader's handle along a column beside its track: the
// handle is the only drawing there.
func handleSpan(img *image.RGBA, x, faderTop int) (span, bool) {
	spans := runsOf(faderHeight+4, 8, func(i int) bool {
		y := faderTop - 2 + i
		return y >= 0 && !is(img, x, y, backgroundColor)
	})
	if len(spans) != 1 {
		return span{}, false
	}
	return span{faderTop - 2 + spans[0].a, faderTop - 2 + spans[0].b}, true
}

func (r *run) caseGallery() {
	r.step("start")
	r.drain(500 * time.Millisecond)
	b := r.look("start")
	r.check("at its starting size no bar shows", len(b.bars) == 0 && len(b.tracks) == 4, b.String())
	if len(b.tracks) != 4 || b.faderTop < 0 {
		r.check("four faders found", false, b.String())
		r.close("closing the window", func(l []string) bool { return len(l) == 0 }, "empty stderr")
		return
	}
	over := func(b *bank) int { return b.faderTop + faderHeight/2 } // mid-fader

	r.step("narrow: only the sideways bar")
	r.resizeClient(420, 440)
	b = r.look("narrow")
	_, hasX := b.bars["x"]
	_, hasY := b.bars["y"]
	r.check("narrowing shows only the sideways bar", hasX && !hasY, b.String())
	if !hasX {
		r.close("closing the window", func(l []string) bool { return len(l) == 0 }, "empty stderr")
		return
	}
	bankTop := b.faderTop - 56
	still := r.home(bankTop)
	b = r.look("")
	first := b.tracks[0]
	fy := b.faderTop
	offset := func() int { return r.look("").offset(first) }

	r.dragThumb(b, "x", true, [2]int{30, 0})
	held := r.look("bar-held")
	travelled := held.bars["x"].Min.X - padding
	r.check("the sideways thumb follows 30 pixels and is blue", held.held["x"] && abs(travelled-30) <= 1, held.String())
	x, y := held.center("x") // the thumb follows the pointer, so this is where it was pressed plus 30
	r.at(x+10, y-150)
	moved := r.look("").bars["x"]
	r.at(x-30, y)
	r.release()
	time.Sleep(200 * time.Millisecond)
	after := r.look("")
	r.check("dragging continues off the bar, and returning restores the start",
		abs(moved.Min.X-held.bars["x"].Min.X-10) <= 1 && len(after.tracks) > 0 && after.tracks[0] == first,
		fmt.Sprintf("moved %v from %v; tracks %v, first %d", moved, held.bars["x"], after.tracks, first))

	bx := after.bars["x"]
	laneY := bx.Min.Y + 4
	r.click(b.cw-padding-4, laneY)
	paged := r.look("").bars["x"]
	r.click(padding+2, laneY)
	back := r.look("").bars["x"]
	r.check("the track pages to the end and back", paged.Max.X == b.cw-padding && back == bx, fmt.Sprintf("start %v paged %v back %v", bx, paged, back))

	r.step("sideways movement: Shift+wheel, WM_MOUSEHWHEEL, fractions")
	r.at(first, over(b))
	r.notch(-1, true)
	down := offset()
	r.notch(1, true)
	back0 := offset()
	r.check("Shift+wheel down over a fader moves the bank 70 right, and up brings it back", down == wheelNotchPx && back0 == 0, fmt.Sprintf("offsets %d %d", down, back0))
	r.sideways(1)
	right := offset()
	r.sideways(-1)
	left := offset()
	r.check("WM_MOUSEHWHEEL: a positive notch moves the bank 70 right, a negative one back", right == wheelNotchPx && left == 0, fmt.Sprintf("offsets %d %d", right, left))
	r.sideways(1.0 / 3)
	glided := offset()
	r.sideways(-1.0 / 3)
	back1 := offset()
	r.check("a third of a notch moves it in proportion", glided > 0 && glided < wheelNotchPx && back1 == 0, fmt.Sprintf("offsets %d %d", glided, back1))
	r.unchanged(still, bankTop, "no fader changed by scrolling sideways")

	r.step("the hold: Shift+wheel leaves a fader under the pointer")
	rest := stripPitch + faderLead + padding - wheelNotchPx // between strips: one notch brings the second fader here
	r.at(rest, fy+faderHeight/2)
	r.notch(-1, true)
	hb := r.look("shift-hold")
	under := -1
	for _, t := range hb.tracks {
		if abs(t-rest) <= 2 {
			under = t
		}
	}
	time.Sleep(2 * time.Second)
	r.notch(1, false)
	r.notch(1, false)
	r.notch(-1, false)
	r.check("Shift+wheel leaves a fader under the pointer", under >= 0, fmt.Sprintf("tracks %v, pointer x %d", hb.tracks, rest))
	r.unchanged(still, bankTop, "releasing Shift and scrolling on, after a pause, changes no fader")
	r.at(rest, fy+faderHeight/2)
	r.notch(-1, true)
	r.at(rest, fy+faderHeight/2+10)
	r.notch(1, false)
	edited := diff(still, r.home(bankTop))
	r.check("moving the pointer 10 units gives the fader the wheel",
		!edited.Empty() && edited.Min.X >= stripPitch+padding && edited.Max.X <= 2*stripPitch+padding, fmt.Sprintf("differs %v", edited))

	r.step("keyboard: the fourth fader starts out of view")
	r.home(bankTop)
	for i := 0; i < 4; i++ {
		r.tap(vkTab)
	}
	time.Sleep(400 * time.Millisecond)
	tabbed := r.look("tab")
	r.check("Tab brings the fourth fader into view", tabbed.bars["x"].Min.X > bx.Min.X, fmt.Sprintf("bar %v from %v", tabbed.bars["x"], bx))
	r.at(padding+100, fy+faderHeight/2)
	for i := 0; i < 4; i++ {
		r.notch(1, true)
	}
	away := r.look("").bars["x"]
	r.tap(vkUp)
	time.Sleep(400 * time.Millisecond)
	back2 := r.look("")
	r.check("Up on the fader scrolled away brings it back unchanged",
		away == bx && back2.bars["x"] == tabbed.bars["x"] && diff(tabbed.img, back2.img).Empty(),
		fmt.Sprintf("away %v (start %v), back %v (tabbed %v), differs %v", away, bx, back2.bars["x"], tabbed.bars["x"], diff(tabbed.img, back2.img)))
	r.tap(vkUp)
	time.Sleep(400 * time.Millisecond)
	box := diff(tabbed.img, r.look("").img)
	r.check("Up again moves it", !box.Empty() && box.Min.X > 2*stripPitch+padding, fmt.Sprintf("differs %v", box))

	r.step("short: only the bar down the side")
	r.resizeClient(620, 260)
	b = r.look("short")
	_, hasX = b.bars["x"]
	_, hasY = b.bars["y"]
	r.check("shortening shows only the vertical bar", hasY && !hasX, b.String())
	if !hasY {
		r.close("closing the window", func(l []string) bool { return len(l) == 0 }, "empty stderr")
		return
	}
	before := b.bars["y"]
	x, y = b.center("y")
	r.dragThumb(b, "y", true, [2]int{-200, 30})
	out := r.look("vertical-bar-held")
	r.at(x, y)
	r.release()
	time.Sleep(200 * time.Millisecond)
	r.check("the vertical thumb follows 30 pixels off its bar, and back",
		out.held["y"] && abs(out.bars["y"].Min.Y-before.Min.Y-30) <= 1 && r.look("").bars["y"] == before, fmt.Sprintf("start %v held %v", before, out.bars["y"]))
	r.click(x, b.ch-padding-3)
	pagedY := r.look("").bars["y"]
	r.click(x, before.Min.Y+2)
	r.check("its track pages to the end and back", pagedY.Max.Y == b.ch-padding && r.look("").bars["y"] == before, fmt.Sprintf("paged %v", pagedY))

	top := before.Min.Y // the area's top is the bar's
	bankTop = top
	still = r.home(bankTop)
	r.at(padding+faderLead, top+8) // a strip's name
	r.notch(-1, false)
	afterOne := r.look("past-a-fader").bars["y"]
	time.Sleep(3 * time.Second)
	r.notch(-1, false)
	r.notch(-1, false)
	r.notch(1, false)
	r.notch(-1, false)
	end := r.look("").bars["y"]
	r.check("the wheel from a strip's name moves the bank to its end", before.Min.Y < afterOne.Min.Y && afterOne.Min.Y < end.Min.Y, fmt.Sprintf("bars %v %v %v", before, afterOne, end))
	r.unchanged(still, bankTop, "scrolling on after a pause with a fader under the pointer changes none")
	r.at(padding+faderLead, top+8)
	r.notch(-1, false)
	r.at(padding+faderLead, top+18)
	r.notch(-1, false)
	edited = diff(still, r.home(bankTop))
	r.check("moving the pointer 10 units gives the first fader the wheel", !edited.Empty() && edited.Max.X <= stripPitch+padding, fmt.Sprintf("differs %v", edited))

	r.step("a lone Alt tap, then the wheel")
	r.at(padding+faderLead, top+8)
	r.tap(vkMenu)
	time.Sleep(300 * time.Millisecond)
	r.notch(-1, false)
	afterAlt := r.look("").bars["y"]
	r.check("after a lone Alt tap the wheel still scrolls", afterAlt.Min.Y > before.Min.Y, fmt.Sprintf("bar %v from %v", afterAlt, before))
	r.home(bankTop)

	r.step("both bars, then none")
	r.resizeClient(420, 260)
	b = r.look("both")
	bxr, okx := b.bars["x"]
	byr, oky := b.bars["y"]
	r.check("narrow and short shows both bars, with an empty corner",
		okx && oky && bxr.Max.X <= b.cw-padding-lane && byr.Max.Y <= b.ch-padding-lane, b.String())
	r.resizeClient(620, 400)
	b = r.look("restored")
	r.check("both go when everything fits again", len(b.bars) == 0 && len(b.tracks) >= 4, b.String()) // the focused fader's ring adds two accent columns

	r.step("a double press on a fader's thumb that becomes a drag out of the window")
	if len(b.tracks) >= 4 && b.faderTop >= 0 {
		cx := b.tracks[0] // the first fader, unfocused
		hs, ok := handleSpan(b.img, cx+10, b.faderTop)
		if ok {
			hy := (hs.a + hs.b) / 2
			o := r.origin()
			r.at(cx, hy)
			button(mouseLeftDown)
			time.Sleep(40 * time.Millisecond)
			button(mouseLeftUp)
			time.Sleep(70 * time.Millisecond)
			button(mouseLeftDown) // the system reports this press as WM_LBUTTONDBLCLK
			time.Sleep(80 * time.Millisecond)
			wr := windowRect(r.hwnd)
			for _, f := range []float64{0.25, 0.5, 0.75, 1} {
				r.atScreen(o.x+int32(cx)+int32(f*60), o.y+int32(hy)+int32(f*float64(wr.bottom+120-(o.y+int32(hy)))))
			}
			time.Sleep(200 * time.Millisecond)
			outside := r.look("double-press-drag-outside")
			p := cursorPos()
			// The handle's border is the accent color while pressed; a row
			// inside it at the track's center avoids the pill's rounded ends.
			// The fill shows below the handle, so it is counted there.
			hs2, ok2 := handleSpan(outside.img, cx+10, b.faderTop)
			fill := 0
			if ok2 {
				for y := hs2.b; y < b.faderTop+faderHeight; y++ {
					if is(outside.img, cx, y, accentColor) {
						fill++
					}
				}
			}
			pressed := ok2 && is(outside.img, cx, hs2.a+1, accentColor)
			r.release()
			r.at(cx, hy)
			time.Sleep(200 * time.Millisecond)
			released := r.look("double-press-released")
			hs3, ok3 := handleSpan(released.img, cx+10, b.faderTop)
			stillPressed := ok3 && is(released.img, cx, hs3.a+1, accentColor)
			r.check("a double press on the thumb dragged below the window keeps capture: the handle follows to the bottom and the release lands",
				p.y > wr.bottom && fill <= 2 && ok2 && hs2.b >= b.faderTop+faderHeight-faderInset-1 && pressed && ok3 && !stillPressed && hs3 == hs2,
				fmt.Sprintf("pointer y %d, window bottom %d; handle %v -> %v -> %v, accent fill %d px, pressed while outside %v, after release %v",
					p.y, wr.bottom, hs, hs2, hs3, fill, pressed, stillPressed))
		} else {
			r.untest("double press on the thumb dragged out of the window", "the first fader's handle was not found")
		}
	}

	r.idle()
	r.close("closing the window", func(l []string) bool { return len(l) == 0 }, "empty stderr")
}

// ---- the file tree ----

// fixture is the generated folder, after the Linux driver's, and what it
// could create on this host.
type fixture struct {
	root       string
	links      bool // symbolic links were created
	junctions  bool // failing that, NTFS junctions stand in for the two folder links
	unreadable bool // d-closed is denied to this user
	top        []string
}

const longName = "a very long file name a very long file name a very long file name a very long file name " +
	"a very long file name a very long file name a very long file name a very long file name .md"

// generate builds the folder: deep and wide branches, an empty folder, a folder
// with no matching files, long names, dot names, other extensions, and where
// the host allows, an unreadable folder and links to a folder, a loop and a
// missing file.
func generate(root string, r *run) *fixture {
	fx := &fixture{root: root}
	file := func(name string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		fail(os.MkdirAll(filepath.Dir(p), 0o755))
		fail(os.WriteFile(p, nil, 0o644))
	}
	for _, name := range []string{"a-deep/one/two/three/leaf.go", "c-other/notes.txt", ".hidden/x.go", ".hidden.go", "readme.txt",
		"gone.md", "keep.md", "main.go", "z-long/" + longName} {
		file(name)
	}
	for i := 0; i < 80; i++ {
		file(fmt.Sprintf("e-wide/file-%02d.go", i))
	}
	fail(os.Mkdir(filepath.Join(root, "b-empty"), 0o755))
	fail(os.Mkdir(filepath.Join(root, "d-closed"), 0o755))
	// Symbolic links need SeCreateSymbolicLinkPrivilege or Developer Mode.
	errs := []error{
		os.Symlink(root, filepath.Join(root, "a-deep", "loop")),
		os.Symlink(filepath.Join(root, "e-wide"), filepath.Join(root, "linked")),
		os.Symlink(filepath.Join(root, "nowhere.go"), filepath.Join(root, "broken.go")),
	}
	fx.links = errs[0] == nil && errs[1] == nil && errs[2] == nil
	if !fx.links {
		r.untest("links to a folder, a loop and a missing file", fmt.Sprintf("symbolic links could not be created: %v", errs))
		for _, name := range []string{filepath.Join("a-deep", "loop"), "linked", "broken.go"} {
			os.Remove(filepath.Join(root, name))
		}
		// NTFS junctions need no privilege. They are reparse points to
		// folders, which Go reports as irregular files, so readTree should
		// leave them out as it leaves a folder link out; a loop that was
		// followed would never finish reading.
		j1 := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "a-deep", "loop"), root).Run()
		j2 := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "linked"), filepath.Join(root, "e-wide")).Run()
		fx.junctions = j1 == nil && j2 == nil
		if !fx.junctions {
			r.untest("junctions to a folder and a loop", fmt.Sprintf("mklink /J failed: %v %v", j1, j2))
		}
	}
	// Deny this user the right to list d-closed.
	user := os.Getenv("USERNAME")
	if out, err := exec.Command("icacls", filepath.Join(root, "d-closed"), "/deny", user+":(RD)").CombinedOutput(); err == nil {
		fx.unreadable = true
	} else {
		r.untest("an unreadable folder", fmt.Sprintf("icacls could not deny the folder: %v: %s", err, strings.TrimSpace(string(out))))
	}
	fx.top = []string{"a-deep", "b-empty", "c-other", "d-closed", "e-wide", "z-long"}
	if fx.links {
		fx.top = append(fx.top, "broken.go")
	}
	fx.top = append(fx.top, "gone.md", "keep.md", "main.go")
	r.logf("fixture at %s: links=%v junctions=%v unreadable=%v rows %v", root, fx.links, fx.junctions, fx.unreadable, fx.top)
	return fx
}

// cleanup lets the folder be removed.
func (fx *fixture) cleanup() {
	if fx.unreadable {
		exec.Command("icacls", filepath.Join(fx.root, "d-closed"), "/reset").Run()
	}
	os.RemoveAll(fx.root)
}

// rowBand is the selected row's highlight.
type rowBand struct {
	top, bottom int
	active      bool
}

// treeLook is one reading of the file tree window.
type treeLook struct {
	img    *image.RGBA
	cw, ch int
	row    *rowBand
	split  int // the tree's right edge, where the Opened list's gap begins
	thumb  *span
	opened []span // the Opened list's buttons, by their faces
}

func (t *treeLook) String() string {
	row, thumb := "none", "none"
	if t.row != nil {
		row = fmt.Sprintf("%d..%d active=%v", t.row.top, t.row.bottom, t.row.active)
	}
	if t.thumb != nil {
		thumb = fmt.Sprintf("%d..%d", t.thumb.a, t.thumb.b)
	}
	return fmt.Sprintf("row %s thumb %s opened %v", row, thumb, t.opened)
}

const treeGap = 10 // between the tree and the Opened list

// tree measures a screenshot of the file tree: the selected row by its
// highlight at the tree's left edge, whose color also says whether the tree
// takes the keys; the vertical bar's thumb in the tree's lane; and the Opened
// list's buttons by their faces. The tree takes two thirds of the row.
func (r *run) tree(name string) *treeLook {
	img := r.shot(name)
	cw, ch := img.Rect.Dx(), img.Rect.Dy()
	t := &treeLook{img: img, cw: cw, ch: ch}
	panes := cw - 2*padding - treeGap
	t.split = padding + panes*2/3
	edge := t.split - lane/2
	below := padding + 36 // past the Reload button
	for _, c := range []color.RGBA{activeRow, faceColor} {
		for _, s := range runsOf(ch-below, rowHeight/2, func(i int) bool { return is(img, padding+1, below+i, c) }) {
			t.row = &rowBand{top: below + s.a, bottom: below + s.b, active: c == activeRow}
		}
	}
	for _, s := range runsOf(ch, 20, func(i int) bool { return is(img, edge, i, thumbColor) }) {
		s := s
		t.thumb = &s
	}
	for _, s := range runsOf(ch-below, 10, func(i int) bool {
		return is(img, t.split+treeGap+4, below+i, faceColor) || is(img, t.split+treeGap+4, below+i, accentColor)
	}) {
		t.opened = append(t.opened, span{below + s.a, below + s.b})
	}
	return t
}

type treeRun struct {
	*run
	fx  *fixture
	top int // the first row's top, in client pixels
}

// row presses the i-th row as it stands on screen, x units into the tree.
func (g *treeRun) row(i, x, times int, right bool) {
	g.press(padding+x, g.top+i*rowHeight+rowHeight/2, times, right)
}

// selectedAt is the row index of the highlight, or -1; -2 if the highlight is
// not on a row boundary.
func (g *treeRun) selectedAt() int {
	t := g.tree("")
	if t.row == nil {
		return -1
	}
	d := t.row.top - g.top
	if d%rowHeight != 0 {
		return -2
	}
	return d / rowHeight
}

func (g *treeRun) caseFiletree() {
	fx := g.fx
	path := func(name string) string { return filepath.Join(fx.root, filepath.FromSlash(name)) }
	id := func(name string) string { return filepath.FromSlash(name) }
	file := func(name string) string { return fmt.Sprintf("activated %s (file)", path(name)) }
	folder := func(name string) string { return fmt.Sprintf("activated %s (folder)", path(name)) }
	selected := func(name string) string { return "selected " + id(name) }
	none := []string{}

	g.step("start")
	g.drain(500 * time.Millisecond)
	t := g.tree("start")
	g.check("nothing is selected and everything fits", t.row == nil && t.thumb == nil && len(t.opened) == 0, t.String())

	// The first row's highlight says where the tree starts.
	g.press(padding+60, padding+60, 1, false)
	g.drain(200 * time.Millisecond)
	for i := 0; i < 3; i++ {
		g.tap(vkUp)
	}
	t = g.tree("")
	if t.row == nil {
		g.check("a row is 22 pixels high", false, "no highlight after a press and three Ups: "+t.String())
		g.close("closing the window", func([]string) bool { return true }, "any stderr")
		return
	}
	g.top = t.row.top
	g.check("a row is 22 pixels high", t.row.bottom-t.row.top == rowHeight && t.row.active, t.String())
	g.drain(200 * time.Millisecond)
	g.tap(vkEnd)
	g.drain(200 * time.Millisecond)

	g.step("every kind of press")
	var out []string
	for i := range fx.top {
		g.row(i, 60, 1, false)
		out = append(out, g.drain(100*time.Millisecond)...)
	}
	var want []string
	for _, n := range fx.top {
		want = append(want, selected(n))
	}
	g.check("the rows are the filtered folder in order", same(out, want), fmt.Sprintf("stdout [%s], want [%s]", joined(out), joined(want)))
	last := len(fx.top) - 1
	g.row(last, 60, 1, false) // press keeps this a separate click, past the double-click time
	g.said("pressing the selected row again says nothing", none, 400*time.Millisecond)
	g.check("the highlight is on it", g.selectedAt() == last, fmt.Sprintf("row %d", g.selectedAt()))
	g.press(padding+60, g.top+12*rowHeight, 1, false)
	g.said("blank space does nothing", none, 400*time.Millisecond)
	g.row(0, 10, 1, false)
	g.said("an arrow opens its folder without selecting", none, 400*time.Millisecond)
	g.tree("a-folder-open")
	g.check("the rows below made room", g.selectedAt() == last+1, fmt.Sprintf("row %d", g.selectedAt()))
	g.row(1, 60, 1, false)
	g.said("its first child follows it", []string{selected("a-deep/one")}, 400*time.Millisecond)
	g.row(0, 10, 1, false)
	g.said("the arrow closes it over the selection", none, 400*time.Millisecond)
	t = g.tree("closed-over-the-selection")
	g.check("the highlight is gone and the tree keeps a focus ring", t.row == nil && is(t.img, padding+100, g.top, accentColor), t.String())
	g.row(0, 10, 2, false)
	g.said("a double-click on an arrow toggles twice", none, 400*time.Millisecond)
	g.check("so it is still closed", g.tree("").row == nil, "")
	keep := last - 1 // keep.md is the second-last row
	g.row(keep, 60, 2, false)
	g.said("a double-click on a file selects and activates it", []string{selected("keep.md"), file("keep.md")}, 400*time.Millisecond)
	g.row(1, 300, 2, false)
	g.said("beside an empty folder's name it opens it", []string{selected("b-empty"), folder("b-empty")}, 400*time.Millisecond)
	g.row(0, 60, 2, false)
	g.said("and a full one", []string{selected("a-deep"), folder("a-deep")}, 400*time.Millisecond)
	g.row(1, 60, 1, false)
	g.said("which is now open", []string{selected("a-deep/one")}, 400*time.Millisecond)
	g.row(0, 60, 2, false)
	g.said("double-clicking it again closes it", []string{selected("a-deep"), folder("a-deep")}, 400*time.Millisecond)
	g.row(1, 60, 1, false)
	g.said("which the next row shows", []string{selected("b-empty")}, 400*time.Millisecond)
	key(vkShift, false, false)
	g.row(keep, 60, 1, false)
	key(vkShift, true, false)
	key(vkControl, false, false)
	g.row(last, 60, 1, false)
	key(vkControl, true, false)
	g.said("Shift and Control change no press", []string{selected("keep.md"), selected("main.go")}, 400*time.Millisecond)
	g.row(2, 60, 1, true)
	g.said("the right button does nothing", none, 400*time.Millisecond)

	g.step("keys")
	g.tap(vkHome)
	g.tap(vkDown)
	g.tap(vkDown)
	g.tap(vkUp)
	g.said("Home, Down and Up", []string{selected("a-deep"), selected("b-empty"), selected("c-other"), selected("b-empty")}, 400*time.Millisecond)
	g.tap(vkUp)
	g.tap(vkUp)
	g.tap(vkRight)
	g.said("Up stops at the top, and Right opens", []string{selected("a-deep")}, 400*time.Millisecond)
	for i := 0; i < 5; i++ {
		g.tap(vkRight)
	}
	g.said("Right walks in", []string{selected("a-deep/one"), selected("a-deep/one/two"), selected("a-deep/one/two/three")}, 400*time.Millisecond)
	for i := 0; i < 4; i++ {
		g.tap(vkLeft)
	}
	g.said("Left walks out, closing each", []string{selected("a-deep/one/two"), selected("a-deep/one")}, 400*time.Millisecond)
	for i := 0; i < 3; i++ {
		g.tap(vkLeft)
	}
	g.said("and reaches the top", []string{selected("a-deep")}, 400*time.Millisecond)
	g.tap(vkReturn)
	g.keypadEnter()
	g.said("both Enter keys activate", []string{folder("a-deep"), folder("a-deep")}, 400*time.Millisecond)
	g.hold(vkReturn, 1500*time.Millisecond)
	g.said("a held Enter activates once", []string{folder("a-deep")}, 400*time.Millisecond)
	g.tap(vkReturn)
	g.chord(ctrl, vkReturn)
	g.chord(shift, vkDown)
	g.tap(vkSpace)
	g.said("modified keys and Space are not the tree's", []string{folder("a-deep")}, 400*time.Millisecond)

	g.step("a long folder")
	for i := 0; i < 4; i++ {
		g.tap(vkDown)
	}
	g.tap(vkReturn)
	g.drain(400 * time.Millisecond)
	start := g.tree("a-long-folder")
	view := start.ch - padding - g.top // through the status line below
	rows := -1
	g.tap(vkNext)
	out = g.drain(400 * time.Millisecond)
	if len(out) == 1 && strings.HasPrefix(out[0], "selected "+id("e-wide/file-")) {
		fmt.Sscanf(strings.TrimPrefix(out[0], "selected "+id("e-wide/file-")), "%d", &rows)
		rows++
	}
	g.check("a vertical bar shows, and Page Down moves one page less a row", start.thumb != nil && rows >= 20 && rows <= view/rowHeight,
		fmt.Sprintf("rows %d, view %d; %s; stdout [%s]", rows, view, start.String(), joined(out)))
	g.tap(vkPrior)
	g.said("Page Up moves back", []string{selected("e-wide")}, 400*time.Millisecond)
	g.tap(vkEnd)
	g.said("End selects the last row", []string{selected("main.go")}, 400*time.Millisecond)
	end := g.tree("end")
	g.check("and shows it in full", end.row != nil && end.row.bottom-end.row.top == rowHeight && end.row.active, end.String())
	g.at(200, g.top+100)
	g.notches(30, 1)
	t = g.tree("")
	g.check("the wheel scrolls back to the start, leaving the selection", t.row == nil && t.thumb != nil && start.thumb != nil && t.thumb.a == start.thumb.a,
		fmt.Sprintf("%s; start %s", t.String(), start.String()))
	g.said("without a word", none, 400*time.Millisecond)
	g.hold(vkReturn, 1500*time.Millisecond)
	g.said("Enter held for a row scrolled away only brings it back", none, 400*time.Millisecond)
	t = g.tree("")
	g.check("so it shows again", t.row != nil && t.row.active, t.String())
	g.tap(vkReturn)
	g.said("the next Enter activates it", []string{file("main.go")}, 400*time.Millisecond)
	g.at(200, g.top+100)
	g.notches(30, 1)
	g.tap(vkUp)
	g.said("Up from out of view moves at once", []string{selected("keep.md")}, 400*time.Millisecond)
	t = g.tree("")
	g.check("and shows the row", t.row != nil && t.row.active, t.String())

	g.step("sideways: the highlight still shows when the label does not")
	above := []string{selected("gone.md")}
	if fx.links {
		above = append(above, selected("broken.go"))
	}
	above = append(above, selected("z-long"))
	for range above {
		g.tap(vkUp)
	}
	g.said("up to the last folder", above, 400*time.Millisecond)
	g.tap(vkRight)
	g.tap(vkDown)
	g.said("into a long name", []string{selected("z-long/" + longName)}, 400*time.Millisecond)
	g.tap(vkUp)
	g.said("and out", []string{selected("z-long")}, 400*time.Millisecond)
	g.at(200, g.top+100)
	for i := 0; i < 4; i++ {
		g.notch(-1, true)
	}
	t = g.tree("only-the-highlight")
	g.check("Shift+wheel moves the labels away, leaving the highlight", t.row != nil && t.row.active, t.String())
	g.hold(vkReturn, 1500*time.Millisecond)
	g.said("Enter held only brings the label back", none, 400*time.Millisecond)
	g.tree("label-back")
	g.tap(vkReturn)
	g.said("the next one closes the folder", []string{folder("z-long")}, 400*time.Millisecond)

	g.step("Opened entries, for files in closed folders")
	g.tap(vkHome)
	for _, vk := range []uint16{vkReturn, vkRight, vkReturn, vkRight, vkReturn, vkRight, vkReturn, vkRight, vkReturn} {
		g.tap(vk)
	}
	deep := "a-deep/one/two/three/leaf.go"
	out = g.drain(400 * time.Millisecond)
	g.check("a nested file opens by keys", lastIs(out, file(deep)), joined(out))
	for i := 0; i < 10; i++ {
		g.tap(vkLeft)
	}
	g.drain(300 * time.Millisecond)
	g.tap(vkEnd)
	g.drain(300 * time.Millisecond)
	listed := g.tree("opened").opened
	g.check("Opened lists the three files", len(listed) == 3, fmt.Sprintf("entries %v", listed))
	if len(listed) != 3 {
		g.idle()
		g.close("closing the window", func([]string) bool { return true }, "any stderr")
		return
	}
	t = g.tree("")
	entry := func(i int) (int, int) { return t.split + treeGap + 30, (listed[i].a + listed[i].b) / 2 }
	ex, ey := entry(0)
	g.press(ex, ey, 1, false)
	g.said("pressing an entry is not the tree's selection callback", none, 400*time.Millisecond)
	t = g.tree("opened-entry-revealed")
	i := g.selectedAt()
	g.check("it opens the file's folders and shows its row, gray", i == 4 && t.row != nil && !t.row.active, fmt.Sprintf("row %d; %s", i, t.String()))
	if i >= 0 {
		g.row(i, 300, 2, false)
	}
	g.said("that row is the file", []string{file(deep)}, 400*time.Millisecond)
	ex, ey = entry(1)
	g.press(ex, ey, 1, false)
	ex, ey = entry(2)
	g.press(ex, ey, 1, false)
	t = g.tree("")
	g.check("two quick presses end on the second, in view", t.row != nil && !t.row.active, t.String())
	for i := 0; i < 3; i++ {
		g.chord(shift, vkTab)
	}
	t = g.tree("")
	g.check("Shift+Tab returns to the tree", t.row != nil && t.row.active, t.String())
	g.tap(vkReturn)
	g.said("whose selection that entry set", []string{file("keep.md")}, 400*time.Millisecond)
	g.tap(vkTab)
	t = g.tree("")
	g.check("and Tab turns the row gray", t.row != nil && !t.row.active, t.String())

	g.step("Reload after adding, renaming and removing files")
	before := g.tree("before-reload")
	fail(os.Remove(path("gone.md")))
	fail(os.Rename(path("main.go"), path("renamed.go")))
	fail(os.WriteFile(path("jot.md"), nil, 0o644))
	fail(os.WriteFile(path("k.md"), nil, 0o644))
	g.press(padding+20, padding+12, 1, false)
	g.said("Reload reads the folder once", []string{"reloaded"}, time.Second)
	after := g.tree("after-reload")
	g.check("the selected row moves by the one row added above it, and the list is one longer",
		after.row != nil && before.row != nil && !after.row.active && after.row.top-before.row.top == rowHeight &&
			after.thumb != nil && before.thumb != nil && *after.thumb != *before.thumb,
		fmt.Sprintf("before %s; after %s", before.String(), after.String()))
	g.tap(vkTab)
	g.tap(vkReturn)
	g.said("the selection survived", []string{file("keep.md")}, 400*time.Millisecond)
	g.tap(vkEnd)
	g.said("the renamed file is last", []string{selected("renamed.go")}, 400*time.Millisecond)
	for i := 0; i < 4; i++ {
		g.tap(vkUp)
	}
	beforeJot := "z-long"
	if fx.links {
		beforeJot = "broken.go"
	}
	g.said("the others follow the folder", []string{selected("keep.md"), selected("k.md"), selected("jot.md"), selected(beforeJot)}, 400*time.Millisecond)
	g.row(0, 300, 1, false)
	g.drain(300 * time.Millisecond)

	g.idle()
	stderrOK := func(lines []string) bool {
		if !fx.unreadable {
			return len(lines) == 0
		}
		if len(lines) == 0 {
			return false
		}
		for _, l := range lines {
			if !strings.Contains(l, "d-closed") || !strings.Contains(l, "Access is denied") {
				return false
			}
		}
		return true
	}
	wantErr := "an empty stderr"
	if fx.unreadable {
		wantErr = "stderr naming only the denied folder, once per read"
	}
	g.close("closing the window", stderrOK, wantErr)
}

// ---- the counter's button ----

// caseClicks checks that two quick clicks on a button count twice now that the
// window class asks for double-click messages: the label after a double-click
// must match the label after two spaced clicks, taken first.
func (r *run) caseClicks() {
	r.step("spaced clicks for reference")
	r.drain(300 * time.Millisecond)
	img := r.shot("start")
	face := image.Rectangle{}
	for y := 0; y < img.Rect.Dy() && face.Empty(); y++ {
		for _, s := range runsOf(img.Rect.Dx(), 40, func(i int) bool { return is(img, i, y, faceColor) }) {
			h := 0
			for yy := y; is(img, s.a+4, yy, faceColor) || is(img, s.a+4, yy, accentColor); yy++ {
				h++
			}
			face = image.Rect(s.a, y, s.b, y+h)
			break
		}
	}
	if face.Empty() || face.Dy() < 10 {
		r.check("the button is found", false, fmt.Sprint(face))
		r.close("closing the window", func(l []string) bool { return len(l) == 0 }, "empty stderr")
		return
	}
	r.logf("button face %v", face)
	cx, cy := (face.Min.X+face.Max.X)/2, (face.Min.Y+face.Max.Y)/2
	var refs []*image.RGBA
	for i := 0; i < 4; i++ {
		r.click(cx, cy) // press keeps consecutive clicks apart by the double-click time
		time.Sleep(300 * time.Millisecond)
		refs = append(refs, r.shot(fmt.Sprintf("after-%d-clicks", i+1)))
	}
	distinct := !diff(refs[0], refs[1]).Empty() && !diff(refs[1], refs[2]).Empty() && !diff(refs[2], refs[3]).Empty()
	r.check("each spaced click changes the label", distinct, "")
	r.close("closing the window", func(l []string) bool { return len(l) == 0 }, "empty stderr")

	r.step("quick clicks on a fresh window")
	r.stdoutPath, r.stderrPath = r.stdoutPath+".2", r.stderrPath+".2"
	r.start("Counter")
	r.drain(300 * time.Millisecond)
	r.press(cx, cy, 2, false)
	time.Sleep(300 * time.Millisecond)
	two := r.shot("after-a-double-click")
	r.check("two quick clicks on the button count twice", diff(two, refs[1]).Empty() && !diff(two, refs[0]).Empty(),
		fmt.Sprintf("against 2 clicks differs %v; against 1 click differs %v", diff(two, refs[1]), diff(two, refs[0])))
	r.press(cx, cy, 2, false)
	time.Sleep(300 * time.Millisecond)
	four := r.shot("after-two-double-clicks")
	r.check("and again", diff(four, refs[3]).Empty() && !diff(four, refs[2]).Empty(),
		fmt.Sprintf("against 4 clicks differs %v; against 3 clicks differs %v", diff(four, refs[3]), diff(four, refs[2])))
	r.close("closing the second window", func(l []string) bool { return len(l) == 0 }, "empty stderr")
}

// started are the example processes, killed when the driver gives up.
var started []*os.Process

var cleanups []func()

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "driver:", err)
		for _, p := range started {
			p.Kill()
		}
		for _, c := range cleanups {
			c()
		}
		os.Exit(2)
	}
}

func main() {
	exe := flag.String("exe", "", "the example executable")
	out := flag.String("out", "", "output directory (created; must not hold an earlier run of the same name)")
	name := flag.String("name", "", "file prefix in the output directory (default: the case)")
	which := flag.String("case", "filetree", "filetree, gallery or clicks")
	flag.Parse()
	if *exe == "" || *out == "" {
		fail(fmt.Errorf("-exe and -out are required"))
	}
	if *name == "" {
		*name = *which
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
	r.Result["input"] = "synthetic SendInput in the interactive session: pointer, both wheels and keyboard; held keys re-sent every 33 ms"
	r.Result["started_at"] = time.Now().Format(time.RFC3339)
	r.Result["double_click_ms"] = doubleClickTime().Milliseconds()
	switch *which {
	case "filetree":
		// A missing directory first: it exits before any window.
		missing := exec.Command(*exe, filepath.Join(*out, "nowhere"))
		var mout, merr strings.Builder
		missing.Stdout, missing.Stderr = &mout, &merr
		merror := missing.Run()
		code := -1
		if missing.ProcessState != nil {
			code = missing.ProcessState.ExitCode()
		}
		r.check("a missing directory exits 1 with its error", code == 1 && strings.Contains(strings.ToLower(merr.String()), "cannot find") && mout.Len() == 0,
			fmt.Sprintf("exit %d (%v); stderr %q; stdout %q", code, merror, strings.TrimSpace(merr.String()), mout.String()))
		// Cleanup removes the whole fixture, so only use a directory we created.
		root := filepath.Join(*out, "files")
		fail(os.Mkdir(root, 0o755))
		fx := generate(root, r)
		cleanups = append(cleanups, fx.cleanup)
		r.Result["fixture"] = map[string]any{"links": fx.links, "junctions": fx.junctions, "unreadable": fx.unreadable, "rows": fx.top}
		r.args = []string{root}
		r.start("File tree")
		g := &treeRun{run: r, fx: fx}
		g.caseFiletree()
		fx.cleanup()
	case "gallery":
		r.start("Faders")
		r.caseGallery()
	case "clicks":
		r.start("Counter")
		r.caseClicks()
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
