//go:build windows && amd64

// Command workspace drives dfx2_example_workspace on Windows with injected
// input (SendInput), following evidence/example-ports/linux/workspace_drive.py
// operation for operation, with three Windows additions: the pointer's row
// after a captured scrollbar drag that ends outside the window, the list
// closing when another window (a second instance of the example) is
// activated, and the cost of hovering measured in processor cycles. It judges
// the example's switch lines on stdout and screen copies of its client area,
// measured in client pixels from ui's colors. It runs in the interactive
// session, so the pointer, wheel and keyboard are real but synthetic; held
// keys are re-sent, since injected input gets no hardware repeat. Shared code
// is adapted from the stage 6 driver in ../filetree.
//
// Cases: "workspace" (the audition, ending with Ctrl+Q), "editing" (stage 7.2,
// text in Settings and Editor), "slider" (stage 7.3, Viewer's Preset and Zoom
// and Settings' Volume, in slider.go), "canvas" (stage 7.4, Viewer's drawn
// squares at each zoom and scrolled in a narrow window, in canvas.go), "menus"
// (stage 7.5, the menu bar, in menus.go), "fields" (stage 7.2, with -exe naming a build
// of ../../fields), "paste" (stage 7.2, a clipboard owner that answers late,
// which is this program run again with -owner) and "close" (WM_CLOSE on a
// fresh window). The text cases replace the clipboard's contents.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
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
	pQueryProcessCycleTime    = kernel32.NewProc("QueryProcessCycleTime")
)

const (
	inputMouse, inputKeyboard = 0, 1
	mouseLeftDown             = 0x0002
	mouseLeftUp               = 0x0004
	mouseWheel                = 0x0800
	keyUp                     = 0x0002
	wheelDelta                = 120
	wmClose                   = 0x0010
	srcCopy                   = 0x00cc0020
	swpNoSize, swpNoMove      = 0x0001, 0x0002
	swpNoZOrder               = 0x0004
	processQueryLimited       = 0x1000

	vkTab, vkReturn, vkControl, vkEscape, vkSpace = 0x09, 0x0d, 0x11, 0x1b, 0x20
	vkHome, vkUp, vkDown                          = 0x24, 0x26, 0x28
	vk1, vk2, vk3, vkQ, vkR                       = 0x31, 0x32, 0x33, 0x51, 0x52
)

// Colors from ui, exact in the CPU renderer's output.
var (
	accentColor    = color.RGBA{79, 163, 247, 255}  // focus rings, a checked box, the list's mark
	faceColor      = color.RGBA{62, 63, 67, 255}    // ui's buttonFace: a field or a button
	sliderColor    = color.RGBA{71, 118, 166, 255}  // ui's sliderFace: a slider's thumb
	grabbedColor   = color.RGBA{76, 148, 220, 255}  // ui's sliderGrabbed: the thumb during a drag
	highlightColor = color.RGBA{47, 77, 110, 255}   // ui's dropHighlight: the keyboard's row
	hoverColor     = color.RGBA{72, 72, 76, 255}    // ui's dropHover: the pointer's row
	bothColor      = color.RGBA{69, 95, 124, 255}   // ui's dropBoth: when they are one
	borderColor    = color.RGBA{111, 111, 112, 255} // ui's dropBorder
	thumbColor     = color.RGBA{81, 81, 84, 255}    // ui's scrollColor: a resting thumb
	// Viewer's squares, left to right: red, green, blue and yellow.
	squareColors = [4]color.RGBA{{204, 51, 51, 255}, {51, 204, 51, 255}, {51, 51, 204, 255}, {204, 204, 51, 255}}
)

// Geometry at scale 1, from docs/current/ui.md and the example: the root's
// padding (16) plus the workspace's (12), and a list's row.
const (
	left = 28
	row  = 22
	// A 200-wide slider's thumb center is 9 into its field at the minimum and
	// travels 182: an inset of 2 and a thumb of 14.
	sliderStart, sliderTravel = 9, 182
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

// wheel injects one vertical wheel movement in WHEEL_DELTA units, positive
// away from the user.
func wheel(delta int32) error {
	in := mouseInput{kind: inputMouse, data: uint32(delta), flags: mouseWheel}
	return sendInputs(unsafe.Pointer(&in), 1, unsafe.Sizeof(in))
}

// key presses or releases a virtual key with its scan code, as a keyboard would.
func key(vk uint16, up bool) error {
	scan, _, _ := pMapVirtualKeyW.Call(uintptr(vk), 0) // MAPVK_VK_TO_VSC
	in := keyInput{kind: inputKeyboard, vk: vk, scan: uint16(scan)}
	if up {
		in.flags |= keyUp
	}
	return sendInputs(unsafe.Pointer(&in), 1, unsafe.Sizeof(in))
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

// launch starts the example and waits for its window.
func (r *run) launch(title string) {
	stdout, err := os.Create(r.stdoutPath)
	fail(err)
	stderr, err := os.Create(r.stderrPath)
	fail(err)
	r.cmd = exec.Command(r.exe)
	r.cmd.Stdout, r.cmd.Stderr = stdout, stderr
	fail(r.cmd.Start())
	started = append(started, r.cmd.Process)
	r.logf("started pid %d: %s", r.cmd.Process.Pid, r.exe)
	r.hwnd = r.await(title)
	time.Sleep(700 * time.Millisecond)
}

// start launches the example and activates its window by a click on the
// caption, so the keyboard goes there.
func (r *run) start(title string) {
	r.launch(title)
	r.activate(r.hwnd)
	r.record(title)
}

func (r *run) record(title string) {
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

// said checks that the example printed exactly the wanted lines since the
// last drain, after 400 ms of quiet.
func (r *run) said(name string, want ...string) bool {
	out := r.drain(400 * time.Millisecond)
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

func (r *run) tap(vk uint16) { r.chord(nil, vk) }

// hold keeps a key down for d with synthetic repeats every 33 ms, about the
// fastest system rate; Windows marks each one with the previous-state bit, as
// a held key's repeats are. Injected input gets no hardware auto-repeat.
func (r *run) hold(vk uint16, d time.Duration) {
	key(vk, false)
	for end := time.Now().Add(d); time.Now().Before(end); {
		time.Sleep(33 * time.Millisecond)
		key(vk, false)
	}
	key(vk, true)
	time.Sleep(60 * time.Millisecond)
}

var ctrl = []uint16{vkControl}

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

// away moves the pointer out of the window, 60 pixels right of its client area.
func (r *run) away() {
	o := r.origin()
	cw, _ := r.clientSize()
	r.atScreen(o.x+cw+60, o.y+200)
}

func (r *run) down()    { button(mouseLeftDown); time.Sleep(60 * time.Millisecond) }
func (r *run) release() { button(mouseLeftUp); time.Sleep(120 * time.Millisecond) }

// click presses and releases the left button at a client point. Two clicks at
// one point are kept apart by more than the system's double-click time, so no
// accidental double-click is injected.
func (r *run) click(x, y int) {
	o := r.origin()
	p := point{o.x + int32(x), o.y + int32(y)}
	if abs(int(p.x-r.lastPress.x)) <= 4 && abs(int(p.y-r.lastPress.y)) <= 4 {
		if gap := doubleClickTime() + 150*time.Millisecond - time.Since(r.lastPressAt); gap > 0 {
			time.Sleep(gap)
		}
	}
	r.at(x, y)
	button(mouseLeftDown)
	time.Sleep(40 * time.Millisecond)
	button(mouseLeftUp)
	r.lastPress, r.lastPressAt = p, time.Now()
	time.Sleep(250 * time.Millisecond)
}

func doubleClickTime() time.Duration {
	ms, _, _ := pGetDoubleClickTime.Call()
	return time.Duration(ms) * time.Millisecond
}

// notch sends one vertical wheel notch at the pointer, positive up.
func (r *run) notch(notches float64) {
	fail(wheel(int32(notches * wheelDelta)))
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

// column returns the runs down column x of pixels in any of the colors.
func column(img *image.RGBA, x, minLen int, colors ...color.RGBA) []span {
	return runsOf(img.Rect.Dy(), minLen, func(y int) bool {
		c := img.RGBAAt(x, y)
		for _, want := range colors {
			if c == want {
				return true
			}
		}
		return false
	})
}

func first(spans []span) *span {
	if len(spans) == 0 {
		return nil
	}
	return &spans[0]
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

// cycles is the example's processor cycle count, which has a far finer grain
// than process times.
func (r *run) cycles() uint64 {
	h, _, _ := pOpenProcess.Call(processQueryLimited, 0, uintptr(r.cmd.Process.Pid))
	if h == 0 {
		return 0
	}
	defer pCloseHandle.Call(h)
	var n uint64
	pQueryProcessCycleTime.Call(h, uintptr(unsafe.Pointer(&n)))
	return n
}

// idle checks that a settled window uses at most one processor tick over
// three seconds, as the Linux drivers do.
func (r *run) idle(name string) {
	time.Sleep(time.Second)
	before := r.cpu()
	time.Sleep(3 * time.Second)
	used := r.cpu() - before
	r.check(name, used <= 16, fmt.Sprintf("%.1f ms of CPU over 3 s", used))
}

// exit waits for the example to end, after posting WM_CLOSE if asked, and
// returns its exit code and stderr lines; -1 if it had to be killed.
func (r *run) exit(post bool) (int, []string) {
	if post {
		pPostMessageW.Call(r.hwnd, wmClose, 0, 0)
	}
	done := make(chan error, 1)
	go func() { done <- r.cmd.Wait() }()
	code := -1
	select {
	case <-done:
		code = r.cmd.ProcessState.ExitCode()
	case <-time.After(10 * time.Second):
		r.cmd.Process.Kill()
		<-done
	}
	var lines []string
	for _, l := range completeLines(r.stderrPath) {
		if t := strings.TrimSpace(l); t != "" {
			lines = append(lines, t)
		}
	}
	r.Result["exit_code"], r.Result["stderr"] = code, lines
	return code, lines
}

// finish checks that the example, closed by how, exits 0 with nothing on stderr.
func (r *run) finish(how string, post bool) {
	code, lines := r.exit(post)
	r.check(how+" exits cleanly", code == 0 && len(lines) == 0, fmt.Sprintf("exit %d; stderr [%s]", code, joined(lines)))
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// ---- the workspace ----

// look is one reading of the client area: the fields and buttons down the left
// (sliders among them), the open list and its three rows, the list's thumb, the
// viewer's squares and their side, the checkbox, and each field's slider thumb,
// 0 to 1, or -1.
type look struct {
	img                          *image.RGBA
	cw, ch                       int
	fields                       []span
	thumbs                       []float64
	slider                       float64 // the first slider's thumb, or -1
	grabbed                      bool    // a thumb shows the color of a drag
	list, mark, highlight, hover *span
	thumb                        bool
	squares                      [4]*square // each square's visible pixels, or nil
	side                         int        // the squares' height, the side rounded, or -1
	checked                      bool
}

// square is the bounding box of the pixels one color, and whether it is solid.
type square struct {
	x0, y0, x1, y1 int
	solid          bool
}

// fill finds the pixels exactly c.
func fill(img *image.RGBA, c color.RGBA) *square {
	b := img.Rect
	q := square{x0: b.Max.X, y0: b.Max.Y, x1: -1, y1: -1}
	n := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y) == c {
				q.x0, q.y0, q.x1, q.y1 = min(q.x0, x), min(q.y0, y), max(q.x1, x+1), max(q.y1, y+1)
				n++
			}
		}
	}
	if n == 0 {
		return nil
	}
	q.solid = n == (q.x1-q.x0)*(q.y1-q.y0)
	return &q
}

// drawing says what is wrong with the four squares, or "": each solid in its
// color, in order, level, as wide as high and 10 apart, give or take the
// rounding of a fractional side.
func (l *look) drawing() string {
	sq := l.squares
	for _, q := range sq {
		if q == nil {
			return fmt.Sprintf("squares missing: %s", l.squaresString())
		}
		if !q.solid {
			return fmt.Sprintf("not solid: %s", l.squaresString())
		}
		if q.y0 != sq[0].y0 || q.y1 != sq[0].y1 {
			return fmt.Sprintf("not level: %s", l.squaresString())
		}
		if abs(q.x1-q.x0-l.side) > 1 {
			return fmt.Sprintf("not square at side %d: %s", l.side, l.squaresString())
		}
	}
	for i := 1; i < 4; i++ {
		if gap := sq[i].x0 - sq[i-1].x1; abs(gap-10) > 1 {
			return fmt.Sprintf("gap %d: %s", gap, l.squaresString())
		}
	}
	return ""
}

// drawn reports whether the squares have this side and, with the list closed,
// all four show as they should; an open list hides some of them.
func (l *look) drawn(side int) bool { return l.side == side && (l.list != nil || l.drawing() == "") }

func (l *look) squaresString() string {
	var parts []string
	for _, q := range l.squares {
		if q == nil {
			parts = append(parts, "none")
		} else {
			parts = append(parts, fmt.Sprintf("%d,%d..%d,%d solid %v", q.x0, q.y0, q.x1, q.y1, q.solid))
		}
	}
	return strings.Join(parts, "; ")
}

func (l *look) String() string {
	show := func(s *span) string {
		if s == nil {
			return "none"
		}
		return fmt.Sprintf("%d..%d", s.a, s.b)
	}
	return fmt.Sprintf("client %dx%d; fields %v thumbs %v grabbed %v; list %s mark %s highlight %s hover %s thumb %v; side %d squares %s; checked %v",
		l.cw, l.ch, l.fields, l.thumbs, l.grabbed, show(l.list), show(l.mark), show(l.highlight), show(l.hover), l.thumb, l.side, l.squaresString(), l.checked)
}

// look measures a screen copy, as the Linux driver's look does.
func (r *run) look(name string) *look {
	time.Sleep(300 * time.Millisecond)
	img := r.shot(name)
	l := &look{img: img, cw: img.Rect.Dx(), ch: img.Rect.Dy(), side: -1, slider: -1}
	// A slider's thumb can cover the column the fields are found in.
	l.fields = column(img, left+4, 18, faceColor, sliderColor, grabbedColor)
	for _, f := range l.fields {
		// Read from a row above the readout.
		lo, hi := -1, -1
		for x := left; x < left+200 && x < l.cw; x++ {
			if c := img.RGBAAt(x, f.a+4); c == sliderColor || c == grabbedColor {
				if lo < 0 {
					lo = x
				}
				hi = x
				l.grabbed = l.grabbed || c == grabbedColor
			}
		}
		position := -1.0
		if lo >= 0 {
			position = math.Round((float64(lo+hi+1)/2-left-sliderStart)/sliderTravel*1000) / 1000
			if l.slider < 0 {
				l.slider = position
			}
		}
		l.thumbs = append(l.thumbs, position)
	}
	l.list = first(column(img, left, 2*row, borderColor))
	if l.list != nil {
		// The selection's bar is at the list's left edge, inset in its row.
		for _, m := range column(img, left+2, row/2, accentColor) {
			if l.list.a <= m.a && m.b <= l.list.b {
				l.mark = &m
				break
			}
		}
	}
	l.highlight = first(column(img, left+4, row/2, highlightColor, bothColor))
	l.hover = first(column(img, left+4, row/2, hoverColor, bothColor))
	for x := left + 180; x < left+200; x++ {
		if len(column(img, x, 24, thumbColor)) > 0 {
			l.thumb = true
		}
	}
	// The squares' height is the side rounded, even where the list hides some
	// of them; yellow, the furthest from the list, is measured first.
	for i, c := range squareColors {
		l.squares[i] = fill(img, c)
	}
	for i := 3; i >= 0; i-- {
		if q := l.squares[i]; q != nil {
			l.side = q.y1 - q.y0
			break
		}
	}
	filled := 0
	for x := left + 5; x < left+17; x++ {
		for y := barHeight + 60; y < min(barHeight+130, l.ch); y++ {
			if img.RGBAAt(x, y) == accentColor {
				filled++
			}
		}
	}
	l.checked = filled > 90
	return l
}

// field clicks the i-th field or button from the top; negative counts from the end.
func (r *run) field(i int) {
	l := r.look("")
	if i < 0 {
		i += len(l.fields)
	}
	if i < 0 || i >= len(l.fields) {
		fail(fmt.Errorf("no field %d: %s", i, l))
	}
	r.click(left+30, (l.fields[i].a+l.fields[i].b)/2)
}

// rowY is where row i of the open list shows, or fails without one.
func (r *run) rowY(i int) int {
	l := r.look("")
	if l.list == nil {
		fail(fmt.Errorf("no open list: %s", l))
	}
	return l.list.a + 1 + i*row + row/2
}

// row clicks a row of the open list as it stands on screen; pointAt only
// points at it.
func (r *run) row(i int)     { r.click(left+60, r.rowY(i)) }
func (r *run) pointAt(i int) { r.at(left+60, r.rowY(i)) }

// selectView chooses a view in the selector.
func (r *run) selectView(i int) {
	r.field(0)
	r.row(i)
}

// rows checks which rows show the selection, the keyboard's highlight and the
// pointer's light; -1 is none.
func (r *run) rows(name, shot string, mark, highlight, hover int) *look {
	l := r.look(shot)
	got := [3]int{-1, -1, -1}
	if l.list != nil {
		top := l.list.a + 1
		for i, s := range []*span{l.mark, l.highlight, l.hover} {
			if s != nil {
				got[i] = (s.a - top) / row
			}
		}
	}
	want := [3]int{mark, highlight, hover}
	r.check(name, l.list != nil && got == want, fmt.Sprintf("mark %d highlight %d hover %d, want %d %d %d; %s", got[0], got[1], got[2], mark, highlight, hover, l))
	return l
}

// under reports whether the lit row holds the point pointAt(i) pointed at,
// whatever the scroll.
func under(l *look, i int) bool {
	if l.list == nil || l.hover == nil {
		return false
	}
	y := l.list.a + 1 + i*row + row/2
	return l.hover.a <= y && y < l.hover.b && l.hover.length() <= row
}

// near compares a thumb's position, read to a pixel, with the one a value gives.
func near(position, want float64) bool { return position >= 0 && math.Abs(position-want) <= 0.006 }

// track is the point on field i's track where the thumb's center sits at a
// position; thumbMiddle is the middle of its thumb as last seen.
func track(l *look, i int, position float64) (int, int) {
	if i >= len(l.fields) {
		fail(fmt.Errorf("no field %d: %s", i, l))
	}
	return left + sliderStart + int(math.Round(position*sliderTravel)), (l.fields[i].a + l.fields[i].b) / 2
}

func thumbMiddle(l *look, i int) (int, int) {
	if i >= len(l.thumbs) || l.thumbs[i] < 0 {
		fail(fmt.Errorf("no thumb in field %d: %s", i, l))
	}
	return track(l, i, l.thumbs[i])
}

func sameSpan(a, b *span) bool { return a != nil && b != nil && *a == *b }

func (r *run) caseWorkspace() {
	e, v, s := "editor", "viewer", "settings"
	switched := func(from, to string) string { return fmt.Sprintf("switched from '%s' to '%s'", from, to) }

	r.step("start")
	r.drain(500 * time.Millisecond)
	l := r.look("editor")
	r.check("the client is 800 by 600", l.cw == 800 && l.ch == 600, l.String())
	r.chord(ctrl, vk1)
	r.said("Ctrl+1 reselects Editor without a word")
	r.chord(ctrl, vk2)
	l = r.look("viewer")
	r.check("Viewer starts at 100%", l.drawn(50), l.String())
	r.chord(ctrl, vk3)
	l = r.look("settings")
	settingsVolume := l.slider
	r.check("Settings starts with Dark mode on and the volume at 50", l.checked && near(l.slider, 0.5), l.String())
	r.chord(ctrl, vk1)
	r.said("with no click, the shortcuts go round", switched(e, v), switched(v, s), switched(s, e))

	r.step("a value in each view")
	l = r.look("")
	r.check("Editor starts with its statistics on", l.checked, l.String())
	if len(l.fields) == 0 {
		fail(fmt.Errorf("no selector field: %s", l))
	}
	r.click(left+11, l.fields[0].b+50)
	l = r.look("no-statistics")
	r.check("and they can be turned off", !l.checked, l.String())
	r.chord(ctrl, vk2)
	r.field(1)
	l = r.look("zoom-list")
	r.check("the zoom list shows eight rows and a bar", l.list != nil && l.thumb, l.String())
	if l.list == nil {
		r.finish("closing the window", true)
		return
	}
	top, bottom := l.list.a, l.list.b
	r.check("its rows are 22 high", bottom-top == 8*row+2, l.String())
	r.check("it opens on the current choice", sameSpan(l.highlight, &span{top + 1 + 2*row, top + 1 + 3*row}), l.String())
	r.row(4)
	l = r.look("")
	r.check("150% sizes the squares", l.drawn(75) && l.list == nil, l.String())
	r.chord(ctrl, vk3)
	l = r.look("")
	r.click(left+11, l.fields[0].b+50)
	l = r.look("")
	r.click(thumbMiddle(l, 1)) // Volume's thumb: focus, and no edit
	for i := 0; i < 10; i++ {
		r.tap(vkUp)
	}
	l = r.look("settings-changed")
	changedVolume := l.slider
	r.check("Dark mode is off and the volume is up to 60", !l.checked && near(l.slider, 0.6), l.String())
	r.drain(300 * time.Millisecond)
	r.selectView(0)
	l = r.look("")
	r.check("by selector, Editor kept them off", !l.checked, l.String())
	r.selectView(1)
	l = r.look("")
	r.check("Viewer kept its zoom", l.drawn(75), l.String())
	r.selectView(2)
	l = r.look("")
	r.check("Settings kept both values", !l.checked && l.slider == changedVolume, l.String())
	r.said("each choice in the selector is one switch", switched(s, e), switched(e, v), switched(v, s))
	r.selectView(2)
	r.said("choosing the view that shows is none")

	r.step("Ctrl+R resets the view that shows, with no click")
	r.chord(ctrl, vk1)
	r.chord(ctrl, vk2)
	r.chord(ctrl, vkR)
	l = r.look("viewer-reset")
	r.check("Ctrl+2 then Ctrl+R, with no click, resets Viewer", l.drawn(50), l.String())
	r.chord(ctrl, vk1)
	l = r.look("")
	r.check("and not Editor", !l.checked, l.String())
	r.chord(ctrl, vk3)
	l = r.look("")
	r.check("nor Settings", !l.checked && l.slider == changedVolume, l.String())
	r.drain(300 * time.Millisecond)

	r.step("the far end of a long list")
	r.chord(ctrl, vk2)
	r.drain(300 * time.Millisecond)
	r.field(1)
	l = r.look("")
	if l.list == nil {
		fail(fmt.Errorf("the zoom list did not open: %s", l))
	}
	opened := *l.list
	r.at(left+60, opened.a+40)
	r.notch(-1)
	r.notch(-1)
	l = r.look("zoom-scrolled")
	r.check("the wheel scrolls the list and keeps it open", l.drawn(50) && sameSpan(l.list, &opened), l.String())
	r.row(7)
	l = r.look("")
	r.check("the last row is 300%", l.drawn(150) && l.list == nil, l.String())
	r.hold(vkReturn, 1200*time.Millisecond)
	last := r.look("zoom-reopened")
	r.check("a held Enter opens the list once, at the last row", last.list != nil && last.highlight != nil && last.highlight.b >= last.list.b-2, last.String())
	r.tap(vkUp)
	r.tap(vkUp)
	l = r.look("")
	moved := last.highlight != nil && sameSpan(l.highlight, &span{last.highlight.a - 2*row, last.highlight.b - 2*row})
	r.check("Up moves the highlight two rows", moved, l.String())
	r.tap(vkEscape)
	l = r.look("")
	r.check("Escape keeps 300%", l.drawn(150) && l.list == nil, l.String())
	r.tap(vkSpace)
	r.tap(vkHome)
	r.tap(vkReturn)
	l = r.look("")
	r.check("Space opens it, and Home and Enter choose 50%", l.drawn(25) && l.list == nil, l.String())
	r.tap(vkSpace)
	r.tap(vkTab)
	l = r.look("")
	r.check("Tab closes it without a choice", l.drawn(25) && l.list == nil, l.String())
	r.said("none of that switches views")

	r.step("the selection, the keyboard's row and the pointer's row, from 100%")
	r.chord(ctrl, vkR)
	r.field(1)
	r.rows("the list opens on 100%", "", 2, 2, -1)
	r.tap(vkDown)
	r.pointAt(4)
	r.rows("100% selected, 125% highlighted and 150% hovered all show", "zoom-three-rows", 2, 3, 4)
	l = r.look("")
	r.check("and the squares keep 100%", l.drawn(50), l.String())
	r.tap(vkReturn)
	l = r.look("")
	r.check("Enter chooses 125%, not the hovered 150%", l.drawn(63) && l.list == nil, l.String())
	r.field(1)
	r.pointAt(5)
	r.rows("reopened, 125% is selected", "", 3, 3, 5)
	r.pointAt(3)
	l = r.rows("hover on the highlight shows both", "zoom-shared-row", 3, 3, 3)
	if l.list != nil {
		r.at(left+191, l.list.a+60)
	}
	r.rows("the scrollbar lights no row", "", 3, 3, -1)
	r.pointAt(5)
	r.rows("back on a row", "", 3, 3, 5)
	r.away()
	r.rows("leaving the window clears it", "", 3, 3, -1)
	r.pointAt(6)
	r.rows("entering straight onto a row lights it", "", 3, 3, 6)
	for i := 0; i < 2; i++ { // a notch is not a whole number of rows
		r.notch(-1)
		l = r.look("")
		r.check("after a notch the row now under the pointer is lit", under(l, 6), l.String())
	}
	r.tap(vkHome)
	r.rows("Home scrolls back under the pointer", "", 3, 0, 6)
	r.row(5)
	l = r.look("")
	r.check("a click chooses the hovered row, 175%", l.drawn(88) && l.list == nil, l.String())
	r.said("hovering and choosing switch no view")

	r.step("Windows: a captured drag of the list's scrollbar that ends outside the window")
	r.field(1)
	r.pointAt(3)
	l = r.rows("reopened on 175%, a row is lit", "", 5, 5, 3)
	thumb := column(l.img, left+193, 24, thumbColor)
	if l.list != nil && len(thumb) == 1 {
		before := thumb[0]
		o := r.origin()
		r.at(left+193, (before.a+before.b)/2)
		r.down()
		r.at(left+203, (before.a+before.b)/2+20)
		r.atScreen(o.x+int32(l.cw)+60, o.y+int32((before.a+before.b)/2+20))
		held := r.look("thumb-held-outside")
		r.release()
		l = r.look("thumb-released-outside")
		after := column(l.img, left+193, 24, thumbColor)
		dragged := len(after) == 1 && after[0].a > before.a
		r.check("the thumb follows a drag out of the window, with no row lit while held or after the release outside",
			held.list != nil && held.hover == nil && l.list != nil && l.hover == nil && dragged,
			fmt.Sprintf("thumb %v -> %v; held: %s; released: %s", before, after, held, l))
		r.pointAt(2)
		l = r.look("")
		r.check("coming back onto a row lights it", l.list != nil && l.hover != nil && l.mark != nil && l.highlight != nil && under(l, 2), l.String())
		r.tap(vkEscape)
		l = r.look("")
		r.check("Escape closes it with 175% kept", l.drawn(88) && l.list == nil, l.String())
	} else {
		r.untest("a captured drag of the list's scrollbar that ends outside the window", "the thumb was not found: "+l.String())
		r.tap(vkEscape)
	}

	r.step("Windows: activating another window closes the list without a change")
	r.chord(ctrl, vkR)
	r.field(1)
	r.tap(vkDown)
	r.rows("the list is open on 100% with 125% highlighted", "", 2, 3, -1)
	other := r.second()
	l = r.look("another-window")
	r.check("activating another window closes the list", l.list == nil && l.drawn(50), l.String())
	r.said("and switches no view")
	code, lines := other.exit(true)
	r.check("the other window closes cleanly", code == 0 && len(lines) == 0, fmt.Sprintf("exit %d; stderr [%s]", code, joined(lines)))
	time.Sleep(300 * time.Millisecond)
	r.activate(r.hwnd)
	fg, _, _ := pGetForegroundWindow.Call()
	r.check("the first window is active again", fg == r.hwnd, fmt.Sprintf("foreground %#x, window %#x", fg, r.hwnd))

	r.step("an open list keeps the window's input")
	r.chord(ctrl, vk3)
	r.drain(300 * time.Millisecond)
	r.field(0)
	r.chord(ctrl, vk2)
	r.said("Ctrl+2 behind the open selector does nothing")
	l = r.look("selector-over-settings")
	r.check("Settings and the list stay", !l.checked && l.slider == changedVolume, l.String())
	r.check("the list is open", l.list != nil && l.highlight != nil, l.String())
	r.field(2) // under the open list, Volume is field 1
	l = r.look("")
	r.check("a click on Reset only closes the list", l.list == nil && !l.checked && l.slider == changedVolume, l.String())
	r.field(2)
	l = r.look("settings-reset")
	r.check("the next one resets", l.list == nil && l.checked && l.slider == settingsVolume, l.String())
	r.said("still no switch")

	r.step("a small window, and the cost of pointer motion")
	r.chord(ctrl, vk2)
	r.resizeClient(420, 260)
	r.field(1)
	small := r.look("small-window")
	r.check("in a small window the list fits and scrolls", small.list != nil && small.list.b <= small.ch && small.thumb, small.String())
	if small.list != nil {
		hover := func(across bool) uint64 {
			r.at(left+20, small.list.a+12)
			time.Sleep(300 * time.Millisecond)
			before := r.cycles()
			for i := 0; i < 120; i++ {
				dy := i % 4
				if across {
					dy = row * (i % 2)
				}
				r.at(left+20+i, small.list.a+12+dy)
			}
			return r.cycles() - before
		}
		across, along := hover(true), hover(false)
		r.tap(vkEscape)
		time.Sleep(300 * time.Millisecond)
		closed := hover(true)
		// Every WM_MOUSEMOVE reaches the backend, which costs a little; only
		// a change of row draws.
		r.check("motion within a row draws nothing, and costs nothing with the list closed", along*3 < across && closed*3 < across,
			fmt.Sprintf("cycles: %d within a row, %d with the list closed, %d across rows (120 moves each)", along, closed, across))
	} else {
		r.tap(vkEscape)
	}
	r.resizeClient(800, 600)
	r.idle("a settled window is idle")
	r.drain(300 * time.Millisecond)
	r.chord(ctrl, vkQ)
	r.finish("Ctrl+Q", false)
}

// second starts another instance of the example beside this window and
// activates it. Its output goes to the same directory with a ".2" suffix.
func (r *run) second() *run {
	s := &run{exe: r.exe, out: r.out, name: r.name + ".2", driverLog: r.driverLog, Result: map[string]any{}}
	s.stdoutPath, s.stderrPath = filepath.Join(r.out, r.name+".stdout.2"), filepath.Join(r.out, r.name+".stderr.2")
	s.launch("Workspace")
	wr := windowRect(r.hwnd)
	pSetWindowPos.Call(s.hwnd, 0, uintptr(wr.right+20), uintptr(wr.top), 0, 0, swpNoSize|swpNoZOrder)
	time.Sleep(500 * time.Millisecond)
	s.activate(s.hwnd)
	s.record("Workspace")
	r.Result["second"] = s.Result
	return s
}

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
	out := flag.String("out", "", "output directory (created; must not hold an earlier run of the same name)")
	name := flag.String("name", "", "file prefix in the output directory (default: the case)")
	which := flag.String("case", "workspace", "workspace, editing, slider, canvas, menus, fields, paste or close")
	ownerDelay := flag.Duration("owner", 0, "instead, be a clipboard owner that supplies -text this long after it is asked (the paste case's helper)")
	ownerText := flag.String("text", "", "the owner's text; \\n is a line break")
	flag.Parse()
	if *ownerDelay > 0 {
		runOwner(*ownerDelay, *ownerText)
		return
	}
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
	r.Result["input"] = "synthetic SendInput in the interactive session: pointer, wheel and keyboard; held keys re-sent every 33 ms"
	r.Result["started_at"] = time.Now().Format(time.RFC3339)
	r.Result["double_click_ms"] = doubleClickTime().Milliseconds()
	title := "Workspace"
	if *which == "fields" {
		title = "Fields"
	}
	r.start(title)
	switch *which {
	case "editing":
		r.caseEditing()
	case "fields":
		r.caseFields()
	case "paste":
		r.casePaste()
	case "workspace":
		r.caseWorkspace()
	case "slider":
		r.caseSlider()
	case "canvas":
		r.caseCanvas()
	case "menus":
		r.caseMenus()
	case "close":
		r.drain(500 * time.Millisecond)
		r.look("start")
		r.finish("closing the window", true)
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
