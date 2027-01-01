//go:build windows && amd64

// Command nodecanvas drives dfx2_example_nodecanvas on Windows with injected
// input (SendInput), the middle button included, and judges the example's own
// stdout lines and copies of its client area from the screen. It is the Windows
// counterpart of evidence/example-ports/linux/nodecanvas_drive.py, with the same
// check names; its harness is the stage 5 dash driver's. It runs in the
// interactive session, so the pointer and keyboard are real but synthetic.
//
// Positions are client pixels at 100%, found from the example's colors and the
// positions it declares. A slider's value is read from where its thumb shows. A
// selection, a completed move, a connection or a reset prints a line, so a picture
// that moves without one is a preview.
//
// Cases: "main" and "controls", both ending with Ctrl+Q, and "close" (closing the
// window). Main has the stage 8.1 checks. Controls has stage 8.2's, for sliders inside
// nodes, the wheel's two uses and drawing connections.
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
	pSendInput                = user32.NewProc("SendInput")
	pPostMessageW             = user32.NewProc("PostMessageW")
	pMapVirtualKeyW           = user32.NewProc("MapVirtualKeyW")
	pGetWindowRect            = user32.NewProc("GetWindowRect")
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
	inputMouse, inputKeyboard      = 0, 1
	mouseLeftDown, mouseLeftUp     = 0x0002, 0x0004
	mouseMiddleDown, mouseMiddleUp = 0x0020, 0x0040
	mouseWheel                     = 0x0800
	keyUp                          = 0x0002
	wheelDelta                     = 120
	wmClose                        = 0x0010
	srcCopy                        = 0x00cc0020
	processQueryLimited            = 0x1000
	vkControl, vkEscape, vk0, vkQ  = 0x11, 0x1b, 0x30, 0x51
	vkTab, vkAlt, vkNext           = 0x09, 0x12, 0x22
	vkEnd, vkRight                 = 0x23, 0x27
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

func wheel(delta int32) error {
	in := mouseInput{kind: inputMouse, data: uint32(delta), flags: mouseWheel}
	return sendInputs(unsafe.Pointer(&in), 1, unsafe.Sizeof(in))
}

func button(flags uint32) error {
	in := mouseInput{kind: inputMouse, flags: flags}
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

type run struct {
	exe, out, name         string
	cmd                    *exec.Cmd
	stdoutPath, stderrPath string
	stdoutCursor           int
	hwnd                   uintptr
	shots                  int
	checks                 []check
	unverified             []string // neither passed nor failed, and not among the checks
	driverLog              *os.File
	Result                 map[string]any
}

func (r *run) logf(format string, a ...any) {
	line := fmt.Sprintf("driver %s %s", stamp(), fmt.Sprintf(format, a...))
	fmt.Fprintln(r.driverLog, line)
	fmt.Println(line)
}

func (r *run) check(name string, ok bool, detail string) {
	r.checks = append(r.checks, check{Check: name, OK: ok, Detail: detail})
	if ok {
		r.logf("ok   %s -- %s", name, detail)
	} else {
		r.logf("FAIL %s -- %s", name, detail)
	}
}

// unverify records something the run could not establish.
func (r *run) unverify(name, why string) {
	r.unverified = append(r.unverified, name+": "+why)
	r.logf("UNVERIFIED %s -- %s", name, why)
}

// start launches the example and finds its window, activating it by a click
// on the caption so the keyboard goes there.
func (r *run) start(title string) {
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
	r.activate(r.hwnd)
	dpi, _, _ := pGetDpiForWindow.Call(r.hwnd)
	fg, _, _ := pGetForegroundWindow.Call()
	r.Result["window"] = fmt.Sprintf("%#x %q", r.hwnd, title)
	r.Result["foreground"] = fg == r.hwnd
	r.Result["dpi"] = dpi
	r.logf("window %#x %q dpi %d foreground=%v", r.hwnd, title, dpi, fg == r.hwnd)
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

func clientSize(hwnd uintptr) (int32, int32) {
	var c rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&c)))
	return c.right - c.left, c.bottom - c.top
}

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

func joined(lines []string) string { return strings.Join(lines, " | ") }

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

// drain returns the stdout lines since the last call, once a quiet period has passed.
func (r *run) drain() []string {
	time.Sleep(350 * time.Millisecond)
	lines := completeLines(r.stdoutPath)
	out := append([]string(nil), lines[r.stdoutCursor:]...)
	r.stdoutCursor = len(lines)
	return out
}

// at moves the pointer to client coordinates, which may lie outside the window,
// and lets the motion arrive.
func (r *run) at(x, y int) {
	o := origin(r.hwnd)
	pSetCursorPos.Call(uintptr(o.x+int32(x)), uintptr(o.y+int32(y)))
	time.Sleep(50 * time.Millisecond)
}

func (r *run) button(flags uint32) {
	fail(button(flags))
	time.Sleep(80 * time.Millisecond)
}

// shot copies the client area from the screen, and saves it under name if it has one.
func (r *run) shot(name string) *image.RGBA {
	time.Sleep(200 * time.Millisecond)
	img := capture(r.hwnd)
	if name != "" {
		r.shots++
		f, err := os.Create(filepath.Join(r.out, fmt.Sprintf("%s-%02d-%s.png", r.name, r.shots, name)))
		fail(err)
		defer f.Close()
		fail(png.Encode(f, img))
	}
	return img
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

// cpu is the example's kernel plus user time in milliseconds.
func (r *run) cpu() (float64, error) {
	h, _, err := pOpenProcess.Call(processQueryLimited, 0, uintptr(r.cmd.Process.Pid))
	if h == 0 {
		return 0, fmt.Errorf("OpenProcess: %w", err)
	}
	defer pCloseHandle.Call(h)
	var created, exited, kernel, user fileTime
	ok, _, err := pGetProcessTimes.Call(h, uintptr(unsafe.Pointer(&created)), uintptr(unsafe.Pointer(&exited)),
		uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return 0, fmt.Errorf("GetProcessTimes: %w", err)
	}
	return kernel.ms() + user.ms(), nil
}

// cpuDuring is the processor time the example uses while f runs.
func (r *run) cpuDuring(f func()) (float64, error) {
	before, err := r.cpu()
	if err != nil {
		return 0, err
	}
	f()
	after, err := r.cpu()
	return after - before, err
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
	out := flag.String("out", "", "output directory (created; must not hold an earlier run of the same case)")
	which := flag.String("case", "main", "main, controls or close")
	flag.Parse()
	if *exe == "" || *out == "" {
		fail(fmt.Errorf("-exe and -out are required"))
	}
	fail(os.MkdirAll(*out, 0o755))
	if _, err := os.Stat(filepath.Join(*out, *which+".result.json")); err == nil {
		fail(fmt.Errorf("%s holds an earlier %q run; use a fresh directory", *out, *which))
	}
	r := &run{exe: *exe, out: *out, name: *which, Result: map[string]any{}}
	r.stdoutPath, r.stderrPath = filepath.Join(*out, *which+".stdout"), filepath.Join(*out, *which+".stderr")
	var err error
	r.driverLog, err = os.Create(filepath.Join(*out, *which+".driver.log"))
	fail(err)
	defer r.driverLog.Close()
	r.Result["example"], r.Result["case"] = *exe, *which
	r.Result["input"] = "synthetic SendInput in the interactive session"
	r.Result["started_at"] = time.Now().Format(time.RFC3339)
	switch *which {
	case "main":
		r.start("Node canvas")
		r.caseMain()
	case "controls":
		r.start("Node canvas")
		r.caseControls()
	case "close":
		r.start("Node canvas")
		pPostMessageW.Call(r.hwnd, wmClose, 0, 0)
		r.finish("closing the window")
	default:
		fail(fmt.Errorf("unknown case %q", *which))
	}
	failed := 0
	for _, c := range r.checks {
		if !c.OK {
			failed++
		}
	}
	r.Result["checks"], r.Result["failed"], r.Result["unverified"] = r.checks, failed, r.unverified
	b, _ := json.MarshalIndent(r.Result, "", " ")
	fail(os.WriteFile(filepath.Join(*out, *which+".result.json"), append(b, '\n'), 0o644))
	fmt.Printf("== %s: %d passed, %d failed, %d unverified\n", *which, len(r.checks)-failed, failed, len(r.unverified))
	if failed > 0 {
		os.Exit(1)
	}
}
