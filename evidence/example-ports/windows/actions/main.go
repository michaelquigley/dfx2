//go:build windows && amd64

// Command actions drives dfx2_example_actions on Windows with injected input
// (SendInput) and judges the example's own stdout lines, screenshots of its
// client area and, in a build with the temporary DFX2_WIN32_TRACEKEYS
// diagnostics, the key trace on its stderr. It is the Windows counterpart of
// evidence/example-ports/linux/actions_drive.py, without the nested shell:
// it runs in the interactive session, so the pointer and keyboard are real
// but synthetic. Regions are found by their panel color and the active region
// by its outline, as on Linux; faders by their accent fill.
//
// Cases: "main" (the README's routing, fallback, repeat, precedence, Hide and
// Show, Alt, F10, Alt+Space, Alt+Home, layouts and resize checks, ending with
// Ctrl+Q), "region-only" (the self-hiding Alt trace, ending with Alt+F4),
// "altgr" (the US-International comparison against a temporary Ctrl+Alt+E
// binding) and "f4" (Alt+F4 on a window with actions). German and
// US-International are loaded for the session with LoadKeyboardLayout and
// unloaded afterwards when they were not installed.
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
	pSendInput                = user32.NewProc("SendInput")
	pPostMessageW             = user32.NewProc("PostMessageW")
	pLoadKeyboardLayoutW      = user32.NewProc("LoadKeyboardLayoutW")
	pUnloadKeyboardLayout     = user32.NewProc("UnloadKeyboardLayout")
	pGetKeyboardLayoutList    = user32.NewProc("GetKeyboardLayoutList")
	pGetKeyboardLayout        = user32.NewProc("GetKeyboardLayout")
	pMapVirtualKeyW           = user32.NewProc("MapVirtualKeyW")
	pGetWindowRect            = user32.NewProc("GetWindowRect")
	pPrintWindow              = user32.NewProc("PrintWindow")
	pSetWindowPos             = user32.NewProc("SetWindowPos")
	pGetDC                    = user32.NewProc("GetDC")
	pReleaseDC                = user32.NewProc("ReleaseDC")
	pCreateCompatibleDC       = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap   = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject             = gdi32.NewProc("SelectObject")
	pBitBlt                   = gdi32.NewProc("BitBlt")
	pGetDIBits                = gdi32.NewProc("GetDIBits")
	pDeleteObject             = gdi32.NewProc("DeleteObject")
	pDeleteDC                 = gdi32.NewProc("DeleteDC")
)

const (
	inputMouse, inputKeyboard = 0, 1
	mouseLeftDown             = 0x0002
	mouseLeftUp               = 0x0004
	mouseWheel                = 0x0800
	keyExtended               = 0x0001
	keyUp                     = 0x0002
	keyScanCode               = 0x0008
	wmClose                   = 0x0010
	wmInputLangChangeRequest  = 0x0050
	srcCopy                   = 0x00cc0020
	swpNoMove, swpNoZOrder    = 0x0002, 0x0004

	vkTab, vkEnter, vkShift, vkControl, vkMenu, vkEscape, vkSpace = 0x09, 0x0d, 0x10, 0x11, 0x12, 0x1b, 0x20
	vkHome, vk0, vkE, vkH, vkQ, vkR, vkS, vkF4, vkF10             = 0x24, 0x30, 0x45, 0x48, 0x51, 0x52, 0x53, 0x73, 0x79
	vkOEMPlus, vkOEMMinus, vkOEM2, vk7                            = 0xbb, 0xbd, 0xbf, 0x37
	scanRightAlt, scanHome                                        = 0x38, 0x47
)

var (
	panelColor  = color.RGBA{40, 41, 46, 255}   // ui's regionFace
	accentColor = color.RGBA{79, 163, 247, 255} // the outline and the fader fill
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

func sendInput(p unsafe.Pointer, size uintptr) error {
	n, _, err := pSendInput.Call(1, uintptr(p), size)
	if n != 1 {
		return fmt.Errorf("SendInput: %w (a locked or disconnected session cannot inject input)", err)
	}
	return nil
}

func button(flags uint32) error {
	in := mouseInput{kind: inputMouse, flags: flags}
	return sendInput(unsafe.Pointer(&in), unsafe.Sizeof(in))
}

func wheel(delta int32) error {
	in := mouseInput{kind: inputMouse, data: uint32(delta), flags: mouseWheel}
	return sendInput(unsafe.Pointer(&in), unsafe.Sizeof(in))
}

// key presses or releases a virtual key. Home carries the extended flag, as
// the main keyboard's does; the keypad's would not.
func key(vk uint16, up bool) error {
	// The scan code goes along, as a keyboard's does: the backend records
	// its Alt claims by scan code, so injected keys must not all share zero.
	scan, _, _ := pMapVirtualKeyW.Call(uintptr(vk), 0) // MAPVK_VK_TO_VSC
	in := keyInput{kind: inputKeyboard, vk: vk, scan: uint16(scan)}
	if up {
		in.flags |= keyUp
	}
	if vk == vkHome {
		in.flags |= keyExtended
		in.scan = scanHome
	}
	return sendInput(unsafe.Pointer(&in), unsafe.Sizeof(in))
}

// rightAlt presses or releases the right Alt key by its extended scan code,
// so the layout driver sees AltGr where the layout defines it.
func rightAlt(up bool) error {
	in := keyInput{kind: inputKeyboard, scan: scanRightAlt, flags: keyScanCode | keyExtended}
	if up {
		in.flags |= keyUp
	}
	return sendInput(unsafe.Pointer(&in), unsafe.Sizeof(in))
}

func findWindow(pid uint32) (hwnd uintptr, title string) {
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
		hwnd, title = h, syscall.UTF16ToString(buf[:n])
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

type run struct {
	exe, out, name string
	args           []string
	trace          bool
	cmd            *exec.Cmd
	stdin          *os.File
	stdoutPath     string
	stderrPath     string
	stdoutCursor   int
	hwnd           uintptr
	scale          float64
	shots          int
	checks         []check
	steps          []step
	loaded         []uintptr // layouts this run loaded and must unload
	untested       []string
	driverLog      *os.File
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
		r.logf("ok   %s", name)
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
func (r *run) start() {
	stdout, err := os.Create(r.stdoutPath)
	fail(err)
	stderr, err := os.Create(r.stderrPath)
	fail(err)
	r.cmd = exec.Command(r.exe, r.args...)
	r.cmd.Stdout, r.cmd.Stderr = stdout, stderr
	r.cmd.Env = os.Environ()
	if r.trace {
		r.cmd.Env = append(r.cmd.Env, "DFX2_WIN32_TRACEKEYS=1")
	}
	fail(r.cmd.Start())
	r.logf("started pid %d: %s %s (trace=%v)", r.cmd.Process.Pid, r.exe, strings.Join(r.args, " "), r.trace)
	var title string
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if r.hwnd, title = findWindow(uint32(r.cmd.Process.Pid)); r.hwnd != 0 {
			break
		}
	}
	if r.hwnd == 0 {
		r.cmd.Process.Kill()
		fail(fmt.Errorf("no visible window appeared"))
	}
	time.Sleep(700 * time.Millisecond)
	dpi, _, _ := pGetDpiForWindow.Call(r.hwnd)
	r.scale = float64(dpi) / 96
	if dpi == 0 {
		r.scale = 1
	}
	origin := r.origin()
	pSetCursorPos.Call(uintptr(origin.x+200), uintptr(origin.y-12))
	time.Sleep(100 * time.Millisecond)
	if err := button(mouseLeftDown); err == nil {
		button(mouseLeftUp)
	}
	time.Sleep(300 * time.Millisecond)
	pSetForegroundWindow.Call(r.hwnd)
	time.Sleep(300 * time.Millisecond)
	fg, _, _ := pGetForegroundWindow.Call()
	r.Result["window"] = fmt.Sprintf("%#x %q", r.hwnd, title)
	r.Result["foreground"] = fg == r.hwnd
	r.Result["dpi"] = dpi
	r.logf("window %#x %q dpi %d foreground=%v", r.hwnd, title, dpi, fg == r.hwnd)
	r.stdoutCursor = len(r.lines()) // ignore anything printed before the checks
}

func (r *run) origin() point {
	var o point
	pClientToScreen.Call(r.hwnd, uintptr(unsafe.Pointer(&o)))
	return o
}

func (r *run) clientSize() (int32, int32) {
	var c rect
	pGetClientRect.Call(r.hwnd, uintptr(unsafe.Pointer(&c)))
	return c.right - c.left, c.bottom - c.top
}

// lines returns the example's complete stdout lines so far.
func (r *run) lines() []string {
	return completeLines(r.stdoutPath)
}

func completeLines(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	text := string(b)
	parts := strings.Split(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		parts = parts[:len(parts)-1]
	} else {
		parts = parts[:len(parts)-1]
	}
	for i := range parts {
		parts[i] = strings.TrimRight(parts[i], "\r")
	}
	return parts
}

// expect waits for a stdout line containing needle after the cursor and
// consumes through it.
func (r *run) expect(needle string, timeout time.Duration) (string, bool) {
	deadline := time.Now().Add(timeout)
	for {
		lines := r.lines()
		for i := r.stdoutCursor; i < len(lines); i++ {
			if strings.Contains(lines[i], needle) {
				r.stdoutCursor = i + 1
				return lines[i], true
			}
		}
		if time.Now().After(deadline) {
			return "", false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// fresh returns the stdout lines after the cursor once the quiet period has
// passed, and consumes them.
func (r *run) fresh(wait time.Duration) []string {
	time.Sleep(wait)
	lines := r.lines()
	out := append([]string(nil), lines[r.stdoutCursor:]...)
	r.stdoutCursor = len(lines)
	return out
}

func count(lines []string, needle string) (n int) {
	for _, l := range lines {
		if strings.Contains(l, needle) {
			n++
		}
	}
	return n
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
}

// hold presses the modifiers and key, keeps the key down for d with synthetic
// repeats, and releases them. Injected input gets no hardware auto-repeat, so
// the driver re-sends the key-down every 33 ms (about the fastest system
// rate); Windows marks each one with the previous-state bit, as a held key's
// repeats are.
func (r *run) hold(mods []uint16, vk uint16, d time.Duration) {
	for _, m := range mods {
		key(m, false)
		time.Sleep(20 * time.Millisecond)
	}
	key(vk, false)
	for end := time.Now().Add(d); time.Now().Before(end); {
		time.Sleep(33 * time.Millisecond)
		key(vk, false)
	}
	key(vk, true)
	for i := len(mods) - 1; i >= 0; i-- {
		time.Sleep(20 * time.Millisecond)
		key(mods[i], true)
	}
}

func (r *run) tap(vk uint16) { r.chord(nil, vk) }

func (r *run) click(x, y int) {
	o := r.origin()
	pSetCursorPos.Call(uintptr(o.x+int32(x)), uintptr(o.y+int32(y)))
	time.Sleep(60 * time.Millisecond)
	button(mouseLeftDown)
	time.Sleep(30 * time.Millisecond)
	button(mouseLeftUp)
	time.Sleep(250 * time.Millisecond)
}

func (r *run) hover(x, y int) {
	o := r.origin()
	pSetCursorPos.Call(uintptr(o.x+int32(x)), uintptr(o.y+int32(y)))
	time.Sleep(60 * time.Millisecond)
}

// shot copies the client area from the screen. A copy that comes back all
// black (seen intermittently in the Remote Desktop session) is retried.
func (r *run) shot(name string) *image.RGBA {
	var img *image.RGBA
	for attempt := 0; attempt < 8; attempt++ {
		if attempt < 3 {
			img = r.copyClient()
		} else {
			img = r.printClient()
		}
		black := true
		for i := 0; i < len(img.Pix) && black; i += 4 {
			black = img.Pix[i] == 0 && img.Pix[i+1] == 0 && img.Pix[i+2] == 0
		}
		if !black {
			break
		}
		r.logf("screen copy %d was all black; retrying%s", attempt+1, map[bool]string{true: " through PrintWindow", false: ""}[attempt >= 2])
		time.Sleep(250 * time.Millisecond)
	}
	if name != "" {
		r.shots++
		f, err := os.Create(filepath.Join(r.out, fmt.Sprintf("%s-%02d-%s.png", r.name, r.shots, name)))
		if err == nil {
			png.Encode(f, img)
			f.Close()
		}
	}
	return img
}

func (r *run) copyClient() *image.RGBA {
	w, h := r.clientSize()
	o := r.origin()
	screen, _, _ := pGetDC.Call(0)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	bmp, _, _ := pCreateCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
	old, _, _ := pSelectObject.Call(mem, bmp)
	pBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(o.x), uintptr(o.y), srcCopy)
	pSelectObject.Call(mem, old)
	hdr := bitmapInfoHeader{size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), width: w, height: -h, planes: 1, bitCount: 32}
	buf := make([]byte, int(w)*int(h)*4)
	pGetDIBits.Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&hdr)), 0)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
	pReleaseDC.Call(0, screen)
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	for i := 0; i+3 < len(buf); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = buf[i+2], buf[i+1], buf[i], 255
	}
	return img
}

func same(a, b *image.RGBA) bool {
	if a.Rect != b.Rect {
		return false
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}

func is(img *image.RGBA, x, y int, c color.RGBA) bool {
	if !(image.Point{x, y}).In(img.Rect) {
		return false
	}
	return img.RGBAAt(x, y) == c
}

// panels finds the region panels left to right, as the Linux driver does:
// columns with enough panel-colored pixels, split where a column has none.
func panels(img *image.RGBA) (boxes []image.Rectangle) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var cols []int
	for x := 0; x < w; x++ {
		n := 0
		for y := 0; y < h; y += 3 {
			if is(img, x, y, panelColor) {
				n++
			}
		}
		if n > 20 {
			cols = append(cols, x)
		}
	}
	// A fader's track leaves few panel pixels in its columns, so a gap of
	// columns that still show some panel color stays inside one panel; the
	// window background between two panels shows none.
	weak := func(x int) bool {
		for y := 0; y < h; y += 3 {
			if is(img, x, y, panelColor) {
				return true
			}
		}
		return false
	}
	start, last := -1, -1
	flush := func() {
		if start >= 0 && last-start >= 40 {
			var ys []int
			for y := 0; y < h; y++ {
				if is(img, (start+last)/2, y, panelColor) || is(img, start+4, y, panelColor) {
					ys = append(ys, y)
				}
			}
			if len(ys) > 0 {
				boxes = append(boxes, image.Rect(start, ys[0], last+1, ys[len(ys)-1]+1))
			}
		}
		start = -1
	}
	for _, x := range cols {
		if start >= 0 && x != last+1 {
			bridged := x-last < 60
			for gx := last + 1; gx < x && bridged; gx++ {
				bridged = weak(gx)
			}
			if !bridged {
				flush()
			}
		}
		if start < 0 {
			start = x
		}
		last = x
	}
	flush()
	return boxes
}

// outlined reports whether the ring just outside the panel-colored box shows
// the accent outline. The outline replaces the panel's outermost pixels, so
// an outlined panel's box is one pixel smaller on each side.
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

// fader finds the region's fader: the column where the accent fill runs
// vertically, away from the outline. It returns the center x and the fill's
// top and bottom y.
func fader(img *image.RGBA, box image.Rectangle) (x, top, bottom int, ok bool) {
	var xs []int
	for cx := box.Min.X + 4; cx < box.Max.X-4; cx++ {
		n := 0
		for y := box.Min.Y; y < box.Max.Y; y++ {
			if is(img, cx, y, accentColor) {
				n++
			}
		}
		if n > 20 {
			xs = append(xs, cx)
		}
	}
	if len(xs) == 0 {
		return 0, 0, 0, false
	}
	x = (xs[0] + xs[len(xs)-1]) / 2
	top, bottom = -1, -1
	for y := box.Min.Y; y < box.Max.Y; y++ {
		if is(img, x, y, accentColor) {
			if top < 0 {
				top = y
			}
			bottom = y
		}
	}
	return x, top, bottom, true
}

// layout loads a keyboard layout for the session and asks the example's
// window to switch to it. It returns false when the layout cannot be loaded.
func (r *run) layout(id string) bool {
	var before [64]uintptr
	n, _, _ := pGetKeyboardLayoutList.Call(uintptr(len(before)), uintptr(unsafe.Pointer(&before[0])))
	name, _ := syscall.UTF16PtrFromString(id)
	hkl, _, err := pLoadKeyboardLayoutW.Call(uintptr(unsafe.Pointer(name)), 0)
	if hkl == 0 {
		r.logf("LoadKeyboardLayout %s failed: %v", id, err)
		return false
	}
	known := false
	for _, h := range before[:n] {
		if h == hkl {
			known = true
		}
	}
	if !known {
		r.loaded = append(r.loaded, hkl)
	}
	// The window procedure leaves WM_INPUTLANGCHANGEREQUEST to DefWindowProc,
	// which activates the layout on the example's UI thread; confirm it there.
	var pid uint32
	thread, _, _ := pGetWindowThreadProcessId.Call(r.hwnd, uintptr(unsafe.Pointer(&pid)))
	active := uintptr(0)
	for attempt := 0; attempt < 3 && active != hkl; attempt++ {
		pPostMessageW.Call(r.hwnd, wmInputLangChangeRequest, 0, hkl)
		time.Sleep(400 * time.Millisecond)
		active, _, _ = pGetKeyboardLayout.Call(uintptr(thread))
	}
	r.logf("layout %s -> hkl %#x (loaded here: %v); the example's thread now has %#x", id, hkl, !known, active)
	return active == hkl
}

func (r *run) unloadLayouts() {
	for _, hkl := range r.loaded {
		pUnloadKeyboardLayout.Call(hkl)
	}
}

// finish waits for the example to exit and records its exit, stderr and
// trace. stderr lines starting with "trace " are the diagnostics.
func (r *run) finish(expectExit bool) {
	done := make(chan error, 1)
	go func() { done <- r.cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		r.check("the example exited", false, "still running after 10 s; killed")
		r.cmd.Process.Kill()
		<-done
	}
	code := r.cmd.ProcessState.ExitCode()
	r.Result["exit_code"] = code
	if expectExit {
		r.check("exit code 0", code == 0, fmt.Sprintf("exit %d", code))
	}
	var other []string
	for _, l := range completeLines(r.stderrPath) {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "trace ") {
			other = append(other, t)
		}
	}
	r.Result["stderr_other"] = other
	r.check("stderr empty apart from trace lines", len(other) == 0, strings.Join(other, " | "))
	r.unloadLayouts()
}

// region clicks a panel's top-left padding, which is background.
func (r *run) region(img *image.RGBA, i int) (image.Rectangle, bool) {
	boxes := panels(img)
	if i >= len(boxes) {
		return image.Rectangle{}, false
	}
	b := boxes[i]
	r.click(b.Min.X+6, b.Min.Y+6)
	return b, true
}

func (r *run) caseMain(usInternational bool) {
	ctrl, ctrlShift, alt := []uint16{vkControl}, []uint16{vkControl, vkShift}, []uint16{vkMenu}
	r.step("no region: Ctrl+R then Ctrl+=")
	r.chord(ctrl, vkR)
	_, ok := r.expect("window: reset both", 2*time.Second)
	r.check("Ctrl+R with no region runs the window's reset", ok, "")
	r.chord(ctrl, vkOEMPlus)
	lines := r.fresh(500 * time.Millisecond)
	r.check("Ctrl+= with no region does nothing", len(lines) == 0, strings.Join(lines, " | "))

	r.step("background clicks route")
	img := r.shot("start")
	boxes := panels(img)
	r.check("two region panels found", len(boxes) == 2, fmt.Sprint(boxes))
	if len(boxes) != 2 {
		r.step("close")
		r.chord(ctrl, vkQ)
		r.finish(true)
		return
	}
	r.region(img, 0)
	r.chord(ctrl, vkOEMPlus)
	_, ok = r.expect("Region A: count 1", 2*time.Second)
	r.check("Ctrl+= after a background click on A counts A", ok, "")
	img = r.shot("a-active")
	bx := panels(img)
	r.check("A is outlined and B is not", len(bx) == 2 && outlined(img, bx[0]) && !outlined(img, bx[1]), fmt.Sprint(bx))
	r.region(img, 1)
	r.chord(ctrl, vkOEMMinus)
	_, ok = r.expect("Region B: count -1", 2*time.Second)
	r.check("Ctrl+- after a background click on B counts B", ok, "")
	img = r.shot("b-active")
	bx = panels(img)
	r.check("B is outlined and A is not", len(bx) == 2 && outlined(img, bx[1]) && !outlined(img, bx[0]), fmt.Sprint(bx))

	r.step("repeat: held Ctrl+= and held Ctrl+E in B")
	r.hold(ctrl, vkOEMPlus, 1600*time.Millisecond)
	lines = r.fresh(400 * time.Millisecond)
	n := count(lines, "Region B: count")
	r.check("held Ctrl+= repeats (at least 10 increments in 1.6 s)", n >= 10, fmt.Sprintf("%d increments", n))
	r.hold(ctrl, vkE, 1600*time.Millisecond)
	lines = r.fresh(400 * time.Millisecond)
	n = count(lines, "Region B: extra button")
	r.check("held Ctrl+E toggles once", n == 1, fmt.Sprintf("%d toggles: %s", n, strings.Join(lines, " | ")))
	r.chord(ctrl, vkE) // back to hidden
	r.fresh(300 * time.Millisecond)

	r.step("fallback: Ctrl+R with the local reset unchecked, then checked")
	r.chord(ctrl, vkR)
	_, ok = r.expect("window: reset both", 2*time.Second)
	r.check("disabled local Ctrl+R falls through to the window", ok, "")
	img = r.shot("before-checkbox")
	r.region(img, 1)
	for i := 0; i < 5; i++ { // -, +, Extra, Hide, then the checkbox
		r.tap(vkTab)
		time.Sleep(80 * time.Millisecond)
	}
	r.tap(vkSpace)
	time.Sleep(300 * time.Millisecond)
	r.chord(ctrl, vkOEMPlus)
	r.expect("Region B: count", time.Second)
	r.chord(ctrl, vkR)
	line, ok := r.expect("Region B: reset", 2*time.Second)
	r.check("enabled local Ctrl+R resets only B (checkbox via Tab and Space)", ok, line)
	r.tap(vkSpace) // uncheck again, the checkbox still has focus
	time.Sleep(200 * time.Millisecond)
	r.fresh(200 * time.Millisecond)

	r.step("Tab from A's background enters its first button; Space runs it; Ctrl+= still routes to A")
	img = r.shot("before-tab")
	r.region(img, 0)
	r.tap(vkTab)
	time.Sleep(150 * time.Millisecond)
	r.tap(vkSpace)
	line, ok = r.expect("Region A: count", 2*time.Second)
	r.check("Space on A's first button (decrement) runs it", ok && strings.Contains(line, "count -1"), line)
	r.chord(ctrl, vkOEMPlus)
	line, ok = r.expect("Region A: count 0", 2*time.Second)
	r.check("Ctrl+= with A's button focused still routes to A", ok, line)

	r.step("Alt+H hides B; the wheel and Tab still work; a lone Alt tap; Alt+S")
	img = r.shot("before-alt-h")
	r.region(img, 1)
	r.chord(alt, vkH)
	_, ok = r.expect("Region B: hidden", 2*time.Second)
	r.check("Alt+H in B hides B", ok, "")
	time.Sleep(300 * time.Millisecond)
	img = r.shot("after-alt-h")
	bx = panels(img)
	r.check("one panel remains after Alt+H", len(bx) == 1, fmt.Sprint(bx))
	if len(bx) >= 1 {
		fx, ftop, _, found := fader(img, bx[0])
		r.check("A's fader found", found, "")
		if found {
			r.hover(fx, (ftop+bx[0].Max.Y)/2)
			for i := 0; i < 3; i++ {
				wheel(120)
				time.Sleep(80 * time.Millisecond)
			}
			time.Sleep(300 * time.Millisecond)
			after := r.shot("after-wheel")
			_, ftop2, _, found2 := fader(after, bx[0])
			r.check("three wheel notches after Alt+H raise A's fader (no menu mode)", found2 && ftop2 < ftop, fmt.Sprintf("fill top %d -> %d", ftop, ftop2))
			r.tap(vkTab)
			time.Sleep(300 * time.Millisecond)
			tabbed := r.shot("after-tab")
			r.check("Tab after Alt+H changes the display (focus moved, no menu mode)", !same(after, tabbed), "")
		}
	}
	r.tap(vkMenu) // a lone Alt press and release
	time.Sleep(400 * time.Millisecond)
	r.region(r.shot("before-lone-alt-check"), 0)
	r.chord(ctrl, vkOEMPlus)
	_, ok = r.expect("Region A: count", 2*time.Second)
	r.check("Ctrl+= right after a lone Alt release still works (no menu mode)", ok, "")
	r.tap(vkF10)
	lines = r.fresh(400 * time.Millisecond)
	r.check("F10 alone prints nothing", len(lines) == 0, strings.Join(lines, " | "))
	r.chord(ctrl, vkOEMPlus)
	_, ok = r.expect("Region A: count", 2*time.Second)
	r.check("Ctrl+= right after F10 still works (no menu mode)", ok, "")
	r.chord(alt, vkS)
	_, ok = r.expect("window: shown both", 2*time.Second)
	r.check("Alt+S shows both", ok, "")
	time.Sleep(300 * time.Millisecond)
	bx = panels(r.shot("after-alt-s"))
	r.check("two panels after Alt+S", len(bx) == 2, fmt.Sprint(bx))

	r.step("Hide and Show buttons through focused Space")
	img = r.shot("before-hide-button")
	r.region(img, 1)
	for i := 0; i < 4; i++ { // -, +, Extra, Hide
		r.tap(vkTab)
		time.Sleep(80 * time.Millisecond)
	}
	r.tap(vkSpace)
	_, ok = r.expect("Region B: hidden", 2*time.Second)
	r.check("Space on B's Hide button hides B", ok, "")
	time.Sleep(400 * time.Millisecond)
	bx = panels(r.shot("after-hide-button"))
	r.check("one panel after the Hide button, without further input", len(bx) == 1, fmt.Sprint(bx))
	for i := 0; i < 7; i++ { // A's six controls, then Show Region B
		r.tap(vkTab)
		time.Sleep(80 * time.Millisecond)
	}
	r.tap(vkSpace)
	_, ok = r.expect("Region B: shown", 2*time.Second)
	r.check("Space on the Show button shows B", ok, "")
	time.Sleep(400 * time.Millisecond)
	bx = panels(r.shot("after-show-button"))
	r.check("two panels after the Show button, without further input", len(bx) == 2, fmt.Sprint(bx))

	r.step("Alt+Space opens the system menu; two Escapes return")
	r.chord(alt, vkSpace)
	time.Sleep(600 * time.Millisecond)
	menuShot := r.shot("alt-space")
	r.tap(vkEscape)
	time.Sleep(300 * time.Millisecond)
	r.tap(vkEscape)
	time.Sleep(300 * time.Millisecond)
	_ = menuShot
	r.region(r.shot("after-alt-space"), 0)
	r.chord(ctrl, vkOEMPlus)
	_, ok = r.expect("Region A: count", 2*time.Second)
	r.check("Ctrl+= works again after Alt+Space and two Escapes", ok, "")

	r.step("fader: Tab to A's fader, Alt+Home leaves it, Home resets it")
	img = r.shot("before-fader-focus")
	r.region(img, 0)
	for i := 0; i < 6; i++ { // -, +, Extra, Hide, checkbox, fader
		r.tap(vkTab)
		time.Sleep(80 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	focused := r.shot("fader-focused")
	r.chord(alt, vkHome)
	time.Sleep(400 * time.Millisecond)
	afterAltHome := r.shot("after-alt-home")
	lines = r.fresh(100 * time.Millisecond)
	r.check("Alt+Home on a focused fader changes nothing and prints nothing", same(focused, afterAltHome) && len(lines) == 0, strings.Join(lines, " | "))
	r.tap(vkHome)
	time.Sleep(400 * time.Millisecond)
	afterHome := r.shot("after-home")
	bx = panels(afterHome)
	hadFill := fillRun(afterHome, bx[0]) > 15
	r.check("plain Home moves the focused fader to 0 (fill gone)", !same(afterAltHome, afterHome) && !hadFill, fmt.Sprintf("interior fill pixels after Home: %d", fillRun(afterHome, bx[0])))

	r.step("layouts: US Ctrl+Shift+=")
	img = r.shot("before-layouts")
	r.region(img, 0)
	if usInternational {
		// German, in the diagnostic build only, where the trace tells a swallowed
		// key from a mapping miss. Ctrl+Shift+0 types = on German; this host's
		// stock IME hotkey (HKCU\Control Panel\Input Method\Hot Keys\00000104)
		// claims Ctrl+Shift+0 before any window sees its key-down. Ctrl+Shift+7
		// types / there, against the temporary Ctrl+/ binding.
		r.step("German: Ctrl+Shift+0 and Ctrl+Shift+7 against the diagnostic Ctrl+/ binding")
		if r.layout("00000407") {
			r.chord(ctrlShift, vk0)
			line, ok = r.expect("Region A: count", 2*time.Second)
			if ok {
				r.check("German Ctrl+Shift+0 acts as Ctrl+= (A counts)", true, line)
			} else if r.keyDownSeen(vk0) {
				r.check("German Ctrl+Shift+0 acts as Ctrl+= (A counts)", false, "the key-down reached the example but nothing ran")
			} else {
				r.untest("German Ctrl+Shift+0 as Ctrl+=", "the key-down never reached the example's queue: only its key-up was retrieved, as the system's IME hotkey 00000104 (Ctrl+Shift+0) consumes it")
			}
			r.chord(ctrlShift, vk7)
			line, ok = r.expect("window: diagnostic Ctrl+/", 2*time.Second)
			r.check("German Ctrl+Shift+7 acts as Ctrl+/ (Shift absorbed)", ok, line)
		} else {
			r.untest("German mapping", "the German layout could not be activated on the example's thread")
		}
		r.layout("00000409")
		r.chord(ctrlShift, vkOEM2)
		lines = r.fresh(500 * time.Millisecond)
		r.check("US Ctrl+Shift on the / key (?) does not match Ctrl+/", len(lines) == 0, strings.Join(lines, " | "))
		r.chord(ctrl, vkOEM2)
		_, ok = r.expect("window: diagnostic Ctrl+/", 2*time.Second)
		r.check("US plain Ctrl+/ matches the diagnostic binding", ok, "")
	}
	r.chord(ctrlShift, vkOEMPlus)
	lines = r.fresh(500 * time.Millisecond)
	r.check("US Ctrl+Shift on the = key does not match Ctrl+=", len(lines) == 0, strings.Join(lines, " | "))
	r.chord(ctrl, vkOEMPlus)
	_, ok = r.expect("Region A: count", 2*time.Second)
	r.check("US plain Ctrl+= matches again", ok, "")
	if usInternational {
		r.step("US-International: left Ctrl+Alt+E against the diagnostic binding, then AltGr+E")
		if r.layout("00020409") {
			r.chord([]uint16{vkControl, vkMenu}, vkE)
			line, ok = r.expect("window: diagnostic Ctrl+Alt+E", 2*time.Second)
			r.check("left Ctrl+left Alt+E runs the diagnostic Ctrl+Alt+E binding", ok, line)
			rightAlt(false)
			time.Sleep(40 * time.Millisecond)
			key(vkE, false)
			time.Sleep(30 * time.Millisecond)
			key(vkE, true)
			time.Sleep(20 * time.Millisecond)
			rightAlt(true)
			lines = r.fresh(600 * time.Millisecond)
			r.check("AltGr+E runs nothing (no diagnostic, no count)", len(lines) == 0, strings.Join(lines, " | "))
			r.layout("00000409")
		} else {
			r.untest("US-International AltGr comparison", "the layout could not be activated on the example's thread")
			r.layout("00000409")
		}
	}

	r.step("resize: 520 and 1000 wide")
	for _, width := range []int32{520, 1000} {
		pSetWindowPos.Call(r.hwnd, 0, 0, 0, uintptr(width), 560, swpNoMove|swpNoZOrder)
		time.Sleep(600 * time.Millisecond)
		img = r.shot(fmt.Sprintf("width-%d", width))
		bx = panels(img)
		cw, _ := r.clientSize()
		okWidths := len(bx) == 2 && math.Abs(float64(bx[0].Dx()-bx[1].Dx())) <= 4 && bx[1].Max.X <= int(cw) && bx[0].Dx()+bx[1].Dx() >= int(cw)-60
		r.check(fmt.Sprintf("at outer width %d the two regions share the client width %d", width, cw), okWidths, fmt.Sprint(bx))
	}

	r.step("Ctrl+Q")
	r.chord(ctrl, vkQ)
	_, ok = r.expect("window: quit", 2*time.Second)
	r.check("Ctrl+Q prints the quit note", ok, "")
	r.finish(true)
}

func (r *run) caseRegionOnly() {
	alt := []uint16{vkMenu}
	r.step("hide A with Alt+H")
	img := r.shot("start")
	boxes := panels(img)
	r.check("two region panels found", len(boxes) == 2, fmt.Sprint(boxes))
	if len(boxes) != 2 {
		r.step("close")
		pPostMessageW.Call(r.hwnd, wmClose, 0, 0)
		r.finish(true)
		return
	}
	r.region(img, 0)
	r.chord(alt, vkH)
	_, ok := r.expect("Region A: hidden", 2*time.Second)
	r.check("Alt+H in A hides A", ok, "")
	time.Sleep(300 * time.Millisecond)
	img = r.shot("a-hidden")
	r.region(img, 0) // the remaining panel is B
	r.step("hold Alt+H in B through a repeat, then release")
	r.hold(alt, vkH, 900*time.Millisecond)
	lines := r.fresh(500 * time.Millisecond)
	n := count(lines, "Region B: hidden")
	r.check("held Alt+H hides B exactly once", n == 1, fmt.Sprintf("%d: %s", n, strings.Join(lines, " | ")))
	bx := panels(r.shot("both-hidden"))
	r.check("no panel remains", len(bx) == 0, fmt.Sprint(bx))
	r.step("fresh Alt+H with no registry")
	r.chord(alt, vkH)
	lines = r.fresh(600 * time.Millisecond)
	r.check("a fresh Alt+H prints nothing", len(lines) == 0, strings.Join(lines, " | "))
	r.tap(vkEscape) // leave any native menu mode the fresh gesture may have started
	time.Sleep(300 * time.Millisecond)
	r.step("Alt+F4")
	r.chord(alt, vkF4)
	r.finish(true)
}

// traceSummary lists the WM_SYSKEY* and WM_SYSCHAR trace lines between the
// steps of a region-only run, so the claim across detachment can be read.
func (r *run) traceSummary() {
	var out []map[string]any
	for _, l := range completeLines(r.stderrPath) {
		if !strings.HasPrefix(l, "trace ") || !strings.Contains(l, " keys ") {
			continue
		}
		fields := strings.Fields(l)
		if len(fields) < 3 {
			continue
		}
		at := fields[1]
		stepName := ""
		for _, s := range r.steps {
			if at >= s.At {
				stepName = s.Name
			}
		}
		if strings.Contains(l, "msg=WM_SYS") || strings.Contains(l, "wp=0x9 ") {
			out = append(out, map[string]any{"at": at, "step": stepName, "line": strings.TrimSpace(strings.TrimPrefix(l, "trace "+at+" keys "))})
		}
	}
	r.Result["system_key_trace"] = out
	for _, o := range out {
		fmt.Printf("%s  [%s]  %s\n", o["at"], o["step"], o["line"])
	}
}

func (r *run) caseF4() {
	r.step("Alt+F4 on a window with actions")
	r.chord([]uint16{vkMenu}, vkF4)
	r.finish(true)
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "actions driver:", err)
		os.Exit(1)
	}
}

func main() {
	exe := flag.String("exe", "", "the example executable")
	out := flag.String("out", "", "output directory (created)")
	name := flag.String("name", "", "file prefix in the output directory (default: the case)")
	which := flag.String("case", "main", "main, region-only, altgr or f4")
	trace := flag.Bool("trace", false, "set DFX2_WIN32_TRACEKEYS=1 for the example (diagnostic builds)")
	flag.Parse()
	if *exe == "" || *out == "" {
		fail(fmt.Errorf("-exe and -out are required"))
	}
	if *name == "" {
		*name = *which
	}
	fail(os.MkdirAll(*out, 0o755))
	r := &run{exe: *exe, out: *out, name: *name, trace: *trace, Result: map[string]any{}}
	r.stdoutPath, r.stderrPath = filepath.Join(*out, *name+".stdout"), filepath.Join(*out, *name+".stderr")
	var err error
	r.driverLog, err = os.Create(filepath.Join(*out, *name+".driver.log"))
	fail(err)
	defer r.driverLog.Close()
	r.Result["example"], r.Result["case"], r.Result["trace"] = *exe, *which, *trace
	r.Result["input"] = "synthetic SendInput in the interactive session; layouts loaded with LoadKeyboardLayout for the session"
	r.Result["started_at"] = time.Now().Format(time.RFC3339)
	switch *which {
	case "main":
		r.start()
		r.caseMain(false)
	case "altgr":
		r.start()
		r.caseMain(true)
	case "region-only":
		r.args = []string{"-region-only"}
		r.start()
		r.caseRegionOnly()
	case "f4":
		r.start()
		r.caseF4()
	default:
		fail(fmt.Errorf("unknown case %q", *which))
	}
	if r.trace {
		r.traceSummary()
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

// fillRun counts accent pixels in the fader's center column inside its focus
// ring, which is also accent: the fill between the thumb and the track's
// bottom, if any.
func fillRun(img *image.RGBA, box image.Rectangle) int {
	x, top, bottom, ok := fader(img, box)
	if !ok {
		return 0
	}
	n := 0
	for y := top + 4; y <= bottom-4; y++ {
		if is(img, x, y, accentColor) {
			n++
		}
	}
	return n
}

// keyDownSeen reports whether the trace (diagnostic builds) shows a
// WM_KEYDOWN for the virtual key after the current step began.
func (r *run) keyDownSeen(vk uint16) bool {
	if len(r.steps) == 0 {
		return false
	}
	since := r.steps[len(r.steps)-1].At
	needle := fmt.Sprintf("msg=WM_KEYDOWN wp=0x%x ", vk)
	for _, l := range completeLines(r.stderrPath) {
		fields := strings.Fields(l)
		if len(fields) > 2 && fields[0] == "trace" && fields[1] >= since && strings.Contains(l, needle) {
			return true
		}
	}
	return false
}

// printClient renders the window through PrintWindow with
// PW_RENDERFULLCONTENT and crops its client area: the fallback when the
// screen copy keeps coming back black in the Remote Desktop session.
func (r *run) printClient() *image.RGBA {
	var wr rect
	pGetWindowRect.Call(r.hwnd, uintptr(unsafe.Pointer(&wr)))
	w, h := wr.right-wr.left, wr.bottom-wr.top
	o := r.origin()
	cw, ch := r.clientSize()
	screen, _, _ := pGetDC.Call(0)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	bmp, _, _ := pCreateCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
	old, _, _ := pSelectObject.Call(mem, bmp)
	pPrintWindow.Call(r.hwnd, mem, 2) // PW_RENDERFULLCONTENT
	pSelectObject.Call(mem, old)
	hdr := bitmapInfoHeader{size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), width: w, height: -h, planes: 1, bitCount: 32}
	buf := make([]byte, int(w)*int(h)*4)
	pGetDIBits.Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&hdr)), 0)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
	pReleaseDC.Call(0, screen)
	img := image.NewRGBA(image.Rect(0, 0, int(cw), int(ch)))
	ox, oy := int(o.x-wr.left), int(o.y-wr.top)
	for y := 0; y < int(ch); y++ {
		for x := 0; x < int(cw); x++ {
			i := ((y+oy)*int(w) + x + ox) * 4
			if i+3 < len(buf) {
				img.SetRGBA(x, y, color.RGBA{buf[i+2], buf[i+1], buf[i], 255})
			}
		}
	}
	return img
}
