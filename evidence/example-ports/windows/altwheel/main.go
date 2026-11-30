//go:build windows && amd64

// Command altwheel reproduces the stage 2 Alt-wheel stoppage on Windows with
// injected input (SendInput), against a drawn-window example built with the
// temporary DFX2_WIN32_TRACE diagnostics or without them. It starts the
// example, hovers a fader, then plays a fixed sequence: a plain notch, Alt
// held with a notch, Alt released, plain notches, Tab, a notch, Tab, a notch.
// The example's stdout and stderr are kept untouched beside a driver log whose
// timestamps use the same clock as the trace. Results count, per step, the
// wheel messages the backend handed to the core and the edits the example
// reported: "trace edit" lines on the gallery's stderr, or "edit" JSON records
// on the mixer's stdout.
//
// This is synthetic input in an interactive session, not a physical mouse.
//
// The trace counters (wheel_to_core, keys_to_core, menu_loops_entered,
// syscommand_returns, and the gallery's edits) come from the temporary
// diagnostics kept as stage-2-altwheel/diagnostics-and-fix.patch; a build
// without them reports only the mixer's edits and the exit code.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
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
	pEnumWindows              = user32.NewProc("EnumWindows")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	pIsWindowVisible          = user32.NewProc("IsWindowVisible")
	pGetWindowTextW           = user32.NewProc("GetWindowTextW")
	pSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	pGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	pClientToScreen           = user32.NewProc("ClientToScreen")
	pGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	pSetCursorPos             = user32.NewProc("SetCursorPos")
	pSendInput                = user32.NewProc("SendInput")
	pPostMessageW             = user32.NewProc("PostMessageW")
)

const (
	inputMouse, inputKeyboard = 0, 1
	mouseWheel                = 0x0800
	mouseLeftDown             = 0x0002
	mouseLeftUp               = 0x0004
	keyEventKeyUp             = 0x0002
	vkTab, vkMenu             = 0x09, 0x12
	wmClose                   = 0x0010
)

type point struct{ x, y int32 }

// mouseInput is an INPUT holding a MOUSEINPUT on Windows x64: 40 bytes.
type mouseInput struct {
	kind, _                uint32
	dx, dy                 int32
	data, flags, timestamp uint32
	extra                  uintptr
}

// keyInput is an INPUT holding a KEYBDINPUT on Windows x64, padded to 40 bytes.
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

func wheel(delta int32) error {
	in := mouseInput{kind: inputMouse, data: uint32(delta), flags: mouseWheel}
	n, _, err := pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if n != 1 {
		return fmt.Errorf("SendInput wheel: %w", err)
	}
	return nil
}

func button(flags uint32) error {
	in := mouseInput{kind: inputMouse, flags: flags}
	n, _, err := pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if n != 1 {
		return fmt.Errorf("SendInput button: %w", err)
	}
	return nil
}

func key(vk uint16, up bool) error {
	in := keyInput{kind: inputKeyboard, vk: vk}
	if up {
		in.flags = keyEventKeyUp
	}
	n, _, err := pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if n != 1 {
		return fmt.Errorf("SendInput key: %w", err)
	}
	return nil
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

type step struct {
	Name string `json:"name"`
	At   string `json:"at"`
}

type result struct {
	Example    string           `json:"example"`
	Args       []string         `json:"args"`
	Sequence   string           `json:"sequence"`
	Trace      bool             `json:"trace"`
	Window     string           `json:"window"`
	Foreground bool             `json:"foreground"`
	Hover      [2]float64       `json:"hover_logical"`
	Steps      []step           `json:"steps"`
	ExitCode   int              `json:"exit_code"`
	PerStep    []map[string]any `json:"per_step"`
	Input      string           `json:"input"`
	StartedAt  string           `json:"started_at"`
}

func stamp() string { return time.Now().Format("15:04:05.000") }

func main() {
	exe := flag.String("exe", "", "example executable")
	args := flag.String("args", "", "space-separated arguments for the example")
	out := flag.String("out", "", "output directory (created)")
	name := flag.String("name", "run", "file prefix in the output directory")
	x := flag.Float64("x", 34, "hover x in logical client units")
	y := flag.Float64("y", 96, "hover y in logical client units")
	sequence := flag.String("sequence", "main", "main or alt-only")
	trace := flag.Bool("trace", true, "set DFX2_WIN32_TRACE=1 for the example")
	consoleQuit := flag.Bool("console-quit", false, "end the example with 'quit' on its stdin instead of WM_CLOSE (the mixer)")
	flag.Parse()
	if *exe == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "altwheel: -exe and -out are required")
		os.Exit(2)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}
	r := result{Example: *exe, Sequence: *sequence, Trace: *trace, Hover: [2]float64{*x, *y},
		Input: "synthetic SendInput in the interactive session", StartedAt: time.Now().Format(time.RFC3339)}
	if *args != "" {
		r.Args = strings.Fields(*args)
	}
	driverLog, err := os.Create(filepath.Join(*out, *name+".driver.log"))
	if err != nil {
		fail(err)
	}
	defer driverLog.Close()
	logf := func(format string, a ...any) {
		line := fmt.Sprintf("driver %s %s", stamp(), fmt.Sprintf(format, a...))
		fmt.Fprintln(driverLog, line)
		fmt.Println(line)
	}
	stdoutPath, stderrPath := filepath.Join(*out, *name+".stdout"), filepath.Join(*out, *name+".stderr")
	stdout, err := os.Create(stdoutPath)
	if err != nil {
		fail(err)
	}
	stderr, err := os.Create(stderrPath)
	if err != nil {
		fail(err)
	}
	cmd := exec.Command(*exe, r.Args...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.Env = os.Environ()
	if *trace {
		cmd.Env = append(cmd.Env, "DFX2_WIN32_TRACE=1")
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		fail(err)
	}
	if err := cmd.Start(); err != nil {
		fail(err)
	}
	logf("started pid %d: %s %s", cmd.Process.Pid, *exe, *args)
	var hwnd uintptr
	var title string
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if hwnd, title = findWindow(uint32(cmd.Process.Pid)); hwnd != 0 {
			break
		}
	}
	if hwnd == 0 {
		cmd.Process.Kill()
		fail(fmt.Errorf("no visible window appeared"))
	}
	r.Window = fmt.Sprintf("%#x %q", hwnd, title)
	time.Sleep(700 * time.Millisecond)
	dpi, _, _ := pGetDpiForWindow.Call(hwnd)
	scale := float64(dpi) / 96
	if dpi == 0 {
		scale = 1
	}
	var origin point
	pClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin)))
	// Activate by a click on the caption, so the keyboard goes to this window
	// without touching its client area; SetForegroundWindow alone can be
	// refused by the foreground lock.
	pSetCursorPos.Call(uintptr(origin.x+200), uintptr(origin.y-12))
	time.Sleep(100 * time.Millisecond)
	if err := button(mouseLeftDown); err == nil {
		button(mouseLeftUp)
	}
	time.Sleep(300 * time.Millisecond)
	pSetForegroundWindow.Call(hwnd)
	time.Sleep(200 * time.Millisecond)
	fg, _, _ := pGetForegroundWindow.Call()
	r.Foreground = fg == hwnd
	px, py := origin.x+int32(math.Round(*x*scale)), origin.y+int32(math.Round(*y*scale))
	pSetCursorPos.Call(uintptr(px), uintptr(py))
	logf("window %s dpi %d foreground=%v; hover at client (%.0f,%.0f) = screen (%d,%d)", r.Window, dpi, r.Foreground, *x, *y, px, py)
	time.Sleep(500 * time.Millisecond)

	do := func(name string, action func() error, settle time.Duration) {
		r.Steps = append(r.Steps, step{Name: name, At: stamp()})
		logf("step %s", name)
		if err := action(); err != nil {
			logf("step %s failed: %v", name, err)
		}
		time.Sleep(settle)
	}
	up := func() error { return wheel(120) }
	down := func() error { return wheel(-120) }
	tab := func() error {
		if err := key(vkTab, false); err != nil {
			return err
		}
		return key(vkTab, true)
	}
	altDown := func() error { return key(vkMenu, false) }
	altUp := func() error { return key(vkMenu, true) }
	settle := 500 * time.Millisecond
	switch *sequence {
	case "main":
		do("plain-1 (wheel up)", up, settle)
		do("alt-down", altDown, 200*time.Millisecond)
		do("alt-wheel (wheel up, Alt held)", up, 200*time.Millisecond)
		do("alt-up", altUp, 800*time.Millisecond)
		do("plain-2 (wheel up after Alt release)", up, settle)
		do("plain-3 (wheel down after Alt release)", down, settle)
		do("tab-1", tab, settle)
		do("plain-4 (wheel up after first Tab)", up, settle)
		do("tab-2", tab, settle)
		do("plain-5 (wheel up after second Tab)", up, settle)
	case "alt-only":
		do("plain-1 (wheel up)", up, settle)
		do("alt-down", altDown, 200*time.Millisecond)
		do("alt-up (no wheel while held)", altUp, 800*time.Millisecond)
		do("plain-2 (wheel up after Alt release)", up, settle)
		do("tab-1", tab, settle)
		do("plain-3 (wheel up after first Tab)", up, settle)
	case "alt-space":
		// Alt+Space must still open the system menu; Escape closes it.
		do("plain-1 (wheel up)", up, settle)
		do("alt-down", altDown, 200*time.Millisecond)
		do("space (Alt held)", func() error {
			if err := key(0x20, false); err != nil {
				return err
			}
			return key(0x20, true)
		}, 200*time.Millisecond)
		do("alt-up", altUp, 800*time.Millisecond)
		escape := func() error {
			if err := key(0x1b, false); err != nil {
				return err
			}
			return key(0x1b, true)
		}
		// The first Escape closes the popup; Windows then stays in its
		// keyboard menu mode on the (invisible) system menu, as it does for
		// any window without a menu bar, until a second Escape ends it.
		do("escape-1 (closes the popup)", escape, 800*time.Millisecond)
		do("escape-2 (ends the menu mode)", escape, 800*time.Millisecond)
		do("plain-2 (wheel up after the system menu closed)", up, settle)
	case "alt-f4":
		// Alt+F4 must still close the window; the example then exits.
		do("plain-1 (wheel up)", up, settle)
		do("alt-down", altDown, 200*time.Millisecond)
		do("f4 (Alt held)", func() error {
			if err := key(0x73, false); err != nil {
				return err
			}
			return key(0x73, true)
		}, 200*time.Millisecond)
		do("alt-up", altUp, 1500*time.Millisecond)
	default:
		fail(fmt.Errorf("unknown sequence %q", *sequence))
	}
	r.Steps = append(r.Steps, step{Name: "close", At: stamp()})
	if *consoleQuit {
		logf("step close (console quit)")
		fmt.Fprintln(stdin, "quit")
	} else {
		logf("step close (WM_CLOSE)")
		pPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			logf("exit: %v", err)
		}
	case <-time.After(10 * time.Second):
		logf("no exit within 10 s; killing")
		cmd.Process.Kill()
		<-done
	}
	stdin.Close()
	r.ExitCode = cmd.ProcessState.ExitCode()
	stdout.Close()
	stderr.Close()
	logf("exit code %d", r.ExitCode)

	// Per step: lines whose timestamp falls between this step and the next.
	wheels := stamped(stderrPath, "core <- wheel")
	edits := append(stamped(stderrPath, " edit "), stampedJSON(stdoutPath, "edit")...)
	keys := stamped(stderrPath, "core <- key")
	menuLoops := stamped(stderrPath, "WM_ENTERMENULOOP")
	defWindow := stamped(stderrPath, "<- DefWindowProc WM_SYSCOMMAND")
	for i, s := range r.Steps {
		end := "99:99:99.999"
		if i+1 < len(r.Steps) {
			end = r.Steps[i+1].At
		}
		r.PerStep = append(r.PerStep, map[string]any{"step": s.Name, "at": s.At,
			"wheel_to_core": countBetween(wheels, s.At, end), "keys_to_core": countBetween(keys, s.At, end),
			"edits": countBetween(edits, s.At, end), "menu_loops_entered": countBetween(menuLoops, s.At, end),
			"syscommand_returns": countBetween(defWindow, s.At, end)})
	}
	b, _ := json.MarshalIndent(r, "", " ")
	if err := os.WriteFile(filepath.Join(*out, *name+".result.json"), append(b, '\n'), 0o644); err != nil {
		fail(err)
	}
	for _, p := range r.PerStep {
		fmt.Printf("%-44s wheel_to_core=%v keys_to_core=%v edits=%v menu_loops=%v syscommand_returns=%v\n",
			p["step"], p["wheel_to_core"], p["keys_to_core"], p["edits"], p["menu_loops_entered"], p["syscommand_returns"])
	}
}

// stamped returns the "HH:MM:SS.mmm" stamps of lines containing needle; the
// trace and the driver print the stamp as the second field.
func stamped(path, needle string) (out []string) {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if strings.Contains(sc.Text(), needle) {
			if fields := strings.Fields(sc.Text()); len(fields) > 1 {
				out = append(out, fields[1])
			}
		}
	}
	return out
}

// stampedJSON returns local "HH:MM:SS.mmm" stamps of JSON records of one event kind.
func stampedJSON(path, event string) (out []string) {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var rec struct {
			Event string `json:"event"`
			Time  string `json:"time"`
		}
		if json.Unmarshal(sc.Bytes(), &rec) != nil || rec.Event != event {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, rec.Time); err == nil {
			out = append(out, t.Local().Format("15:04:05.000"))
		}
	}
	return out
}

func countBetween(stamps []string, from, to string) (n int) {
	for _, s := range stamps {
		if s >= from && s < to {
			n++
		}
	}
	return n
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "altwheel:", err)
	os.Exit(1)
}
