//go:build windows && amd64

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// A clipboard owner that is slow to produce its text, for the paste case. The
// work order says a paste holds the window's later input until the clipboard
// answers, Escape or focus loss cancels it, and shutdown never waits for the
// read; on Windows the read runs on another thread so the window keeps drawing.
// Windows asks the owner for a delayed format with WM_RENDERFORMAT only when
// someone reads it, so this owner, run as "-owner <delay> -text <text>" in a
// process of its own, sleeps in that message before supplying the text.

var (
	pRegisterClassExW  = user32.NewProc("RegisterClassExW")
	pCreateWindowExW   = user32.NewProc("CreateWindowExW")
	pDefWindowProcW    = user32.NewProc("DefWindowProcW")
	pGetMessageW       = user32.NewProc("GetMessageW")
	pDispatchMessageW  = user32.NewProc("DispatchMessageW")
	pPostQuitMessage   = user32.NewProc("PostQuitMessage")
	pGetClipboardOwner = user32.NewProc("GetClipboardOwner")
	pSetTimer          = user32.NewProc("SetTimer")
	pGetModuleHandleW  = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmTimer            = 0x0113
	wmRenderFormat     = 0x0305
	wmRenderAllFormats = 0x0306
	wmDestroyClipboard = 0x0307
	hwndMessage        = ^uintptr(2) // HWND_MESSAGE
)

type wndClassEx struct {
	size, style                        uint32
	proc                               uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	iconSmall                          uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	_       uint32
	wp, lp  uintptr
	time    uint32
	pt      point
	_       uint32
}

var _ [80]byte = [unsafe.Sizeof(wndClassEx{})]byte{}
var _ [48]byte = [unsafe.Sizeof(msg{})]byte{}

// runOwner takes the clipboard with a Unicode text to be rendered later and
// answers the request for it after delay. It prints what happens to it and
// exits when another owner takes over, or after a minute.
func runOwner(delay time.Duration, text string) {
	runtime.LockOSThread()
	units := append(utf16.Encode([]rune(strings.ReplaceAll(text, `\n`, "\r\n"))), 0)
	say := func(format string, a ...any) {
		fmt.Printf(format+"\n", a...)
		os.Stdout.Sync()
	}
	supply := func() bool {
		size := uintptr(len(units) * 2)
		h, _, _ := pGlobalAlloc.Call(gmemMoveable, size)
		p, _, _ := pGlobalLock.Call(h)
		pRtlMoveMemory.Call(p, uintptr(unsafe.Pointer(&units[0])), size)
		pGlobalUnlock.Call(h)
		ok, _, _ := pSetClipboardData.Call(cfUnicodeText, h)
		return ok != 0
	}
	proc := syscall.NewCallback(func(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
		switch message {
		case wmRenderFormat: // the system has the clipboard open for us
			say("rendering")
			time.Sleep(delay)
			say("rendered %v", supply())
			return 0
		case wmRenderAllFormats:
			if ok, _, _ := pOpenClipboard.Call(hwnd); ok != 0 {
				if owner, _, _ := pGetClipboardOwner.Call(); owner == hwnd {
					pEmptyClipboard.Call()
					supply()
				}
				pCloseClipboard.Call()
			}
			say("rendered all")
			return 0
		case wmDestroyClipboard:
			say("lost")
			pPostQuitMessage.Call(0)
			return 0
		case wmTimer:
			say("timed out")
			pPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(message), wp, lp)
		return r
	})
	class, _ := syscall.UTF16PtrFromString("dfx2-slow-clipboard-owner")
	instance, _, _ := pGetModuleHandleW.Call(0)
	wc := wndClassEx{size: uint32(unsafe.Sizeof(wndClassEx{})), proc: proc, instance: instance, className: class}
	if atom, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		fail(fmt.Errorf("RegisterClassExW: %w", err))
	}
	hwnd, _, err := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, hwndMessage, 0, instance, 0)
	if hwnd == 0 {
		fail(fmt.Errorf("CreateWindowExW: %w", err))
	}
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if ok, _, err := pOpenClipboard.Call(hwnd); ok != 0 {
			break
		} else if time.Now().After(deadline) {
			fail(fmt.Errorf("owner opening the clipboard: %w", err))
		}
	}
	pEmptyClipboard.Call()
	pSetClipboardData.Call(cfUnicodeText, 0) // to be rendered on request
	pCloseClipboard.Call()
	pSetTimer.Call(hwnd, 1, 60000, 0)
	say("owning")
	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// owner is a slow clipboard owner this driver started.
type owner struct {
	tag    string
	cmd    *exec.Cmd
	stdout string
}

// owner starts a slow owner in a process of its own and waits until it holds
// the clipboard.
func (r *run) owner(tag string, delay time.Duration, text string) *owner {
	o := &owner{tag: tag, stdout: filepath.Join(r.out, fmt.Sprintf("%s.owner-%s.stdout", r.name, tag))}
	f, err := os.Create(o.stdout)
	fail(err)
	self, err := os.Executable()
	fail(err)
	o.cmd = exec.Command(self, "-owner", delay.String(), "-text", text)
	o.cmd.Stdout, o.cmd.Stderr = f, f
	fail(o.cmd.Start())
	started = append(started, o.cmd.Process)
	if !o.said("owning", 3*time.Second) {
		fail(fmt.Errorf("owner %s never took the clipboard: %v", tag, o.lines()))
	}
	time.Sleep(200 * time.Millisecond)
	return o
}

func (o *owner) lines() []string { return completeLines(o.stdout) }

// said waits for a line starting with want.
func (o *owner) said(want string, timeout time.Duration) bool {
	for deadline := time.Now().Add(timeout); ; time.Sleep(50 * time.Millisecond) {
		for _, l := range o.lines() {
			if strings.HasPrefix(l, want) {
				return true
			}
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// done waits for the owner to exit, killing it after timeout, and returns its
// lines.
func (o *owner) done(timeout time.Duration) []string {
	exited := make(chan error, 1)
	go func() { exited <- o.cmd.Wait() }()
	select {
	case <-exited:
	case <-time.After(timeout):
		o.cmd.Process.Kill()
		<-exited
	}
	return o.lines()
}

// tabs is a burst of n Tab presses.
func tabs(n int) (steps [][]uint16) {
	for range n {
		steps = append(steps, k(vkTab))
	}
	return steps
}

// casePaste pastes from an owner that answers late, in Editor: the input behind
// the paste waits and the window stays idle; Escape cancels it and the late
// answer changes nothing; closing the window does not wait for the answer.
func (r *run) casePaste() {
	e, v := "editor", "viewer"
	switched := func(from, to string) string { return fmt.Sprintf("switched from '%s' to '%s'", from, to) }
	var owners []map[string]any
	record := func(o *owner, lines []string) {
		owners = append(owners, map[string]any{"owner": o.tag, "lines": lines})
		r.Result["owners"] = owners
	}
	r.drain(500 * time.Millisecond)

	r.step("a paste that waits for a slow owner")
	r.burst(tabs(3)...) // selector, Show statistics, the text
	r.burst(k(vkControl, vkA))
	before := r.shot("selected")
	a := r.owner("a", 5*time.Second, `slow one\n`)
	r.burst(k(vkControl, vkV), k('Z'))
	time.Sleep(time.Second)
	waiting := r.shot("waiting")
	r.check("the letter behind the paste waits, and nothing new is drawn", string(before.Pix) == string(waiting.Pix), "the client area a second into the wait, compared with before Ctrl+V")
	used := r.cpu()
	time.Sleep(1500 * time.Millisecond)
	used = r.cpu() - used
	r.check("the window is idle while it waits", used <= 16, fmt.Sprintf("%.1f ms of CPU over 1.5 s of the wait", used))
	r.check("the owner was asked meanwhile", a.said("rendering", time.Second) && !a.said("rendered", 0), joined(a.lines()))
	r.check("and answers in its own time", a.said("rendered", 5*time.Second), joined(a.lines()))
	time.Sleep(700 * time.Millisecond)
	r.look("pasted-late")
	r.holds("the paste lands when the owner answers, and the letter follows it", "slow one\nz")
	record(a, a.done(3*time.Second))

	r.step("Escape during the wait")
	b := r.owner("b", 6*time.Second, `never\n`)
	r.burst(k(vkControl, vkA), k(vkControl, vkV))
	time.Sleep(500 * time.Millisecond)
	r.burst(k(vkEscape), k(vkControl, vk2))
	r.said("Escape cancels the paste at once, and the shortcut after it switches views", switched(e, v))
	r.check("the owner is still being asked", b.said("rendering", time.Second) && !b.said("rendered", 0), joined(b.lines()))
	r.check("and answers late", b.said("rendered", 8*time.Second), joined(b.lines()))
	time.Sleep(700 * time.Millisecond)
	r.chord(ctrl, vk1)
	r.said("back to Editor", switched(v, e))
	r.burst(tabs(3)...)
	r.holds("the late answer changed nothing", "slow one\nz")
	record(b, b.done(3*time.Second))

	r.step("closing the window during the wait")
	c := r.owner("c", 8*time.Second, `later\n`)
	r.burst(k(vkControl, vkA), k(vkControl, vkV))
	time.Sleep(500 * time.Millisecond)
	r.check("the owner is being asked", c.said("rendering", time.Second), joined(c.lines()))
	began := time.Now()
	code, lines := r.exit(true)
	took := time.Since(began)
	r.check("closing the window does not wait for the clipboard", code == 0 && len(lines) == 0 && took < 4*time.Second, fmt.Sprintf("exit %d after %s; stderr [%s]", code, took.Round(time.Millisecond), joined(lines)))
	r.check("the owner answers after the window is gone", c.said("rendered", 10*time.Second), joined(c.lines()))
	r.offer("stale")
	record(c, c.done(3*time.Second))
}
