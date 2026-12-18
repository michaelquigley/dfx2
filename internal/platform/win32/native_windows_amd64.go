package win32

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var nativeOnce sync.Once
var nativeAPI *native
var nativeError error

const (
	memCommit, memReserve, memRelease = 0x1000, 0x2000, 0x8000
	pageReadWrite                     = 0x04
	dibRGBColors                      = 0
	blackBrush                        = 4
	cfUnicodeText, gmemMoveable       = 13, 0x0002
	iaceDefault, cfsPoint             = 0x0010, 0x0002
	niCompositionStr, cpsCancel       = 0x0015, 0x0004
)

func callError(name string, err error) error {
	if err == nil || errors.Is(err, syscall.Errno(0)) {
		return fmt.Errorf("%s failed without an error code", name)
	}
	return fmt.Errorf("%s: %w", name, err)
}

func systemAPI() (*native, error) {
	nativeOnce.Do(func() {
		// System DLLs are resolved only inside Open/Run. No COM, WebView2,
		// renderer or third-party loader is initialized by this backend.
		user := syscall.NewLazyDLL("user32.dll")
		kernel := syscall.NewLazyDLL("kernel32.dll")
		gdi := syscall.NewLazyDLL("gdi32.dll")
		imm := syscall.NewLazyDLL("imm32.dll")
		proc := make(map[string]*syscall.LazyProc)
		for _, group := range []struct {
			dll   *syscall.LazyDLL
			names []string
		}{
			{user, []string{"RegisterClassExW", "UnregisterClassW", "CreateWindowExW", "DestroyWindow", "DefWindowProcW",
				"GetWindowLongPtrW", "SetWindowLongPtrW", "GetMessageW", "PeekMessageW", "TranslateMessage", "DispatchMessageW",
				"PostMessageW", "SetWindowTextW", "ShowWindow", "LoadCursorW", "GetClientRect", "SetWindowPos",
				"GetDpiForWindow", "AdjustWindowRectExForDpi", "SetProcessDpiAwarenessContext",
				"GetThreadDpiAwarenessContext", "GetAwarenessFromDpiAwarenessContext",
				"BeginPaint", "EndPaint", "InvalidateRect", "FillRect", "SetTimer", "KillTimer",
				"SetCapture", "ReleaseCapture", "GetKeyState", "ScreenToClient", "GetCursorPos", "WindowFromPoint", "SetCursor", "TrackMouseEvent",
				"GetKeyboardLayout", "VkKeyScanExW", "MapVirtualKeyExW", "ToUnicodeEx",
				"OpenClipboard", "CloseClipboard", "EmptyClipboard", "SetClipboardData", "GetClipboardData"}},
			{kernel, []string{"GetCurrentThreadId", "GetModuleHandleW", "SetLastError", "RtlMoveMemory", "VirtualAlloc", "VirtualFree",
				"GlobalAlloc", "GlobalFree", "GlobalLock", "GlobalUnlock", "GlobalSize"}},
			{gdi, []string{"SetDIBitsToDevice", "GetStockObject"}},
			{imm, []string{"ImmGetContext", "ImmReleaseContext", "ImmAssociateContext", "ImmAssociateContextEx",
				"ImmNotifyIME", "ImmSetCompositionWindow", "ImmGetCompositionStringW"}},
		} {
			for _, name := range group.names {
				p := group.dll.NewProc(name)
				if err := p.Find(); err != nil {
					nativeError = fmt.Errorf("Win32 requires %s: %w", name, err)
					return
				}
				proc[name] = p
			}
		}
		a := &native{}
		a.threadID = func() uint32 { r, _, _ := proc["GetCurrentThreadId"].Call(); return uint32(r) }
		a.perMonitor = func() error {
			r, _, err := proc["SetProcessDpiAwarenessContext"].Call(^uintptr(3)) // PER_MONITOR_AWARE_V2, -4
			if int32(r) != 0 {
				return nil
			}
			if errors.Is(err, syscall.Errno(5)) { // ERROR_ACCESS_DENIED: manifest/previous initialization
				context, _, _ := proc["GetThreadDpiAwarenessContext"].Call()
				awareness, _, _ := proc["GetAwarenessFromDpiAwarenessContext"].Call(context)
				if int32(awareness) == 2 {
					return nil
				} // per-monitor v1 or v2
			}
			return callError("SetProcessDpiAwarenessContext(per-monitor v2)", err)
		}
		a.module = func() (uintptr, error) {
			r, _, err := proc["GetModuleHandleW"].Call(0)
			if r == 0 {
				return 0, callError("GetModuleHandleW", err)
			}
			return r, nil
		}
		a.loadCursor = func(id uintptr) (uintptr, error) {
			r, _, err := proc["LoadCursorW"].Call(0, id)
			if r == 0 {
				return 0, callError("LoadCursorW", err)
			}
			return r, nil
		}
		a.register = func(c *classEx) error {
			r, _, err := proc["RegisterClassExW"].Call(uintptr(unsafe.Pointer(c)))
			if uint16(r) == 0 {
				return callError("RegisterClassExW", err)
			}
			return nil
		}
		a.unregister = func(name *uint16, instance uintptr) error {
			r, _, err := proc["UnregisterClassW"].Call(uintptr(unsafe.Pointer(name)), instance)
			if int32(r) == 0 {
				return callError("UnregisterClassW", err)
			}
			return nil
		}
		a.create = func(class, title *uint16, style uint32, parent, instance, token uintptr) (uintptr, error) {
			var coordinate uintptr
			if parent != hwndMessage {
				coordinate = 0x80000000
			} // CW_USEDEFAULT
			r, _, err := proc["CreateWindowExW"].Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)), uintptr(style),
				coordinate, coordinate, coordinate, coordinate, parent, 0, instance, token)
			if r == 0 {
				return 0, callError("CreateWindowExW", err)
			}
			return r, nil
		}
		a.destroy = func(hwnd uintptr) error {
			r, _, err := proc["DestroyWindow"].Call(hwnd)
			if int32(r) == 0 {
				return callError("DestroyWindow", err)
			}
			return nil
		}
		a.defWindow = func(hwnd, msg, wp, lp uintptr) uintptr {
			r, _, _ := proc["DefWindowProcW"].Call(hwnd, msg, wp, lp)
			return r
		}
		a.getUserData = func(hwnd uintptr) uintptr { r, _, _ := proc["GetWindowLongPtrW"].Call(hwnd, userDataIndex); return r }
		a.setUserData = func(hwnd, token uintptr) error {
			proc["SetLastError"].Call(0) // zero return can mean successful replacement of zero
			r, _, err := proc["SetWindowLongPtrW"].Call(hwnd, userDataIndex, token)
			if r == 0 && !errors.Is(err, syscall.Errno(0)) {
				return callError("SetWindowLongPtrW", err)
			}
			return nil
		}
		a.copyMemory = func(dst unsafe.Pointer, source, size uintptr) { proc["RtlMoveMemory"].Call(uintptr(dst), source, size) }
		a.getMessage = func(m *message) (int32, error) {
			r, _, err := proc["GetMessageW"].Call(uintptr(unsafe.Pointer(m)), 0, 0, 0)
			if int32(r) == -1 {
				return -1, err
			}
			return int32(r), nil
		}
		a.peekMessage = func(m *message, hwnd uintptr, min, max uint32) bool {
			r, _, _ := proc["PeekMessageW"].Call(uintptr(unsafe.Pointer(m)), hwnd, uintptr(min), uintptr(max), 1) // PM_REMOVE
			return int32(r) != 0
		}
		a.dispatch = func(m *message, translate bool) {
			if translate {
				proc["TranslateMessage"].Call(uintptr(unsafe.Pointer(m)))
			}
			proc["DispatchMessageW"].Call(uintptr(unsafe.Pointer(m)))
		}
		a.postWake = func(hwnd uintptr) error {
			r, _, err := proc["PostMessageW"].Call(hwnd, wmWake, 0, 0)
			if int32(r) == 0 {
				return callError("PostMessageW", err)
			}
			return nil
		}
		a.setTitle = func(hwnd uintptr, title *uint16) error {
			r, _, err := proc["SetWindowTextW"].Call(hwnd, uintptr(unsafe.Pointer(title)))
			if int32(r) == 0 {
				return callError("SetWindowTextW", err)
			}
			return nil
		}
		a.getDPI = func(hwnd uintptr) (uint32, error) {
			r, _, err := proc["GetDpiForWindow"].Call(hwnd)
			if uint32(r) == 0 {
				return 0, callError("GetDpiForWindow", err)
			}
			return uint32(r), nil
		}
		a.adjustRect = func(r *rect, dpi uint32) error {
			ok, _, err := proc["AdjustWindowRectExForDpi"].Call(uintptr(unsafe.Pointer(r)), wsOverlappedWindow, 0, 0, uintptr(dpi))
			if int32(ok) == 0 {
				return callError("AdjustWindowRectExForDpi", err)
			}
			return nil
		}
		a.setPosition = func(hwnd uintptr, r rect, flags uint32) error {
			width, height := int64(r.right)-int64(r.left), int64(r.bottom)-int64(r.top)
			if width <= 0 || height <= 0 || width > math.MaxInt32 || height > math.MaxInt32 {
				return errors.New("Win32 outer size is outside int range")
			}
			ok, _, err := proc["SetWindowPos"].Call(hwnd, 0, uintptr(int64(r.left)), uintptr(int64(r.top)), uintptr(width), uintptr(height), uintptr(flags))
			if int32(ok) == 0 {
				return callError("SetWindowPos", err)
			}
			return nil
		}
		a.clientRect = func(hwnd uintptr, r *rect) error {
			ok, _, err := proc["GetClientRect"].Call(hwnd, uintptr(unsafe.Pointer(r)))
			if int32(ok) == 0 {
				return callError("GetClientRect", err)
			}
			return nil
		}
		// The return is previous visibility, not failure.
		a.show = func(hwnd uintptr, command int32) { proc["ShowWindow"].Call(hwnd, uintptr(command)) }
		a.allocate = func(size int) ([]byte, error) {
			r, _, err := proc["VirtualAlloc"].Call(0, uintptr(size), memCommit|memReserve, pageReadWrite)
			if r == 0 {
				return nil, callError("VirtualAlloc", err)
			}
			// Outside the Go heap; freed only through a.free.
			return unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(nil), r)), size), nil
		}
		a.free = func(pixels []byte) error {
			r, _, err := proc["VirtualFree"].Call(uintptr(unsafe.Pointer(&pixels[0])), 0, memRelease)
			if int32(r) == 0 {
				return callError("VirtualFree", err)
			}
			return nil
		}
		a.invalidate = func(hwnd uintptr) error {
			r, _, err := proc["InvalidateRect"].Call(hwnd, 0, 0)
			if int32(r) == 0 {
				return callError("InvalidateRect", err)
			}
			return nil
		}
		a.beginPaint = func(hwnd uintptr, p *paintStruct) (uintptr, error) {
			r, _, err := proc["BeginPaint"].Call(hwnd, uintptr(unsafe.Pointer(p)))
			if r == 0 {
				return 0, callError("BeginPaint", err)
			}
			return r, nil
		}
		a.endPaint = func(hwnd uintptr, p *paintStruct) { proc["EndPaint"].Call(hwnd, uintptr(unsafe.Pointer(p))) }
		a.setDIBits = func(hdc uintptr, width, height int32, bits *byte, info *bitmapInfo) (int32, error) {
			r, _, err := proc["SetDIBitsToDevice"].Call(hdc, 0, 0, uintptr(width), uintptr(height), 0, 0, 0, uintptr(height),
				uintptr(unsafe.Pointer(bits)), uintptr(unsafe.Pointer(info)), dibRGBColors)
			if lines := int32(r); lines > 0 {
				return lines, nil
			}
			return int32(r), callError("SetDIBitsToDevice", err)
		}
		a.fillBlack = func(hdc uintptr, r *rect) error {
			brush, _, err := proc["GetStockObject"].Call(blackBrush)
			if brush == 0 {
				return callError("GetStockObject", err)
			}
			ok, _, err := proc["FillRect"].Call(hdc, uintptr(unsafe.Pointer(r)), brush)
			if int32(ok) == 0 {
				return callError("FillRect", err)
			}
			return nil
		}
		a.setTimer = func(hwnd, id uintptr, milliseconds uint32) error {
			r, _, err := proc["SetTimer"].Call(hwnd, id, uintptr(milliseconds), 0)
			if r == 0 {
				return callError("SetTimer", err)
			}
			return nil
		}
		a.killTimer = func(hwnd, id uintptr) { proc["KillTimer"].Call(hwnd, id) } // a timer already gone is not a failure
		// The return is the previous capture owner, not failure.
		a.setCapture = func(hwnd uintptr) { proc["SetCapture"].Call(hwnd) }
		a.releaseCapture = func() error {
			r, _, err := proc["ReleaseCapture"].Call()
			if int32(r) == 0 {
				return callError("ReleaseCapture", err)
			}
			return nil
		}
		a.keyState = func(virtualKey int32) int16 {
			r, _, _ := proc["GetKeyState"].Call(uintptr(virtualKey))
			return int16(r)
		}
		a.screenToClient = func(hwnd uintptr, p *point) error {
			r, _, err := proc["ScreenToClient"].Call(hwnd, uintptr(unsafe.Pointer(p)))
			if int32(r) == 0 {
				return callError("ScreenToClient", err)
			}
			return nil
		}
		a.cursorPos = func(p *point) error {
			r, _, err := proc["GetCursorPos"].Call(uintptr(unsafe.Pointer(p)))
			if int32(r) == 0 {
				return callError("GetCursorPos", err)
			}
			return nil
		}
		a.windowFromPoint = func(p point) uintptr {
			// POINT is passed by value: 8 bytes, so in one register, x low.
			r, _, _ := proc["WindowFromPoint"].Call(uintptr(uint32(p.x)) | uintptr(uint32(p.y))<<32)
			return r
		}
		a.setCursor = func(cursor uintptr) { proc["SetCursor"].Call(cursor) } // the return is the previous cursor
		a.trackMouse = func(t *trackMouseEvent) bool {
			r, _, _ := proc["TrackMouseEvent"].Call(uintptr(unsafe.Pointer(t)))
			return int32(r) != 0
		}
		a.keyboardLayout = func() uintptr { r, _, _ := proc["GetKeyboardLayout"].Call(0); return r } // this thread's layout
		a.vkScan = func(char uint16, layout uintptr) int16 {
			r, _, _ := proc["VkKeyScanExW"].Call(uintptr(char), layout)
			return int16(r)
		}
		a.mapVirtualKey = func(code, mapType uint32, layout uintptr) uint32 {
			r, _, _ := proc["MapVirtualKeyExW"].Call(uintptr(code), uintptr(mapType), layout)
			return uint32(r)
		}
		a.imeAttach = func(hwnd uintptr, on bool) {
			if on {
				proc["ImmAssociateContextEx"].Call(hwnd, 0, iaceDefault)
			} else {
				proc["ImmAssociateContext"].Call(hwnd, 0)
			}
		}
		// A window without an input method has no context, which is not a failure.
		withContext := func(hwnd uintptr, use func(context uintptr)) {
			if context, _, _ := proc["ImmGetContext"].Call(hwnd); context != 0 {
				use(context)
				proc["ImmReleaseContext"].Call(hwnd, context)
			}
		}
		a.imePlace = func(hwnd uintptr, at point) {
			withContext(hwnd, func(context uintptr) {
				form := compositionForm{style: cfsPoint, at: at}
				proc["ImmSetCompositionWindow"].Call(context, uintptr(unsafe.Pointer(&form)))
			})
		}
		a.imeCancel = func(hwnd uintptr) {
			withContext(hwnd, func(context uintptr) { proc["ImmNotifyIME"].Call(context, niCompositionStr, cpsCancel, 0) })
		}
		a.imeResult = func(hwnd uintptr) (text []uint16) {
			withContext(hwnd, func(context uintptr) {
				size, _, _ := proc["ImmGetCompositionStringW"].Call(context, gcsResultStr, 0, 0) // in bytes, negative for an error
				if int32(size) < 2 {
					return
				}
				text = make([]uint16, int32(size)/2)
				size, _, _ = proc["ImmGetCompositionStringW"].Call(context, gcsResultStr, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)*2))
				text = text[:min(max(int(int32(size))/2, 0), len(text))]
			})
			return text
		}
		a.clearDeadKey = func() {
			var state [256]byte
			var out [8]uint16
			layout := a.keyboardLayout()
			for range 4 { // a negative result means the layout took it as another dead key
				r, _, _ := proc["ToUnicodeEx"].Call(vkSpace, 0x39, uintptr(unsafe.Pointer(&state[0])), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)), 0, layout)
				if int32(r) >= 0 {
					return
				}
			}
		}
		// Another application may have the clipboard open for a moment.
		openClipboard := func(hwnd uintptr, tries int) error {
			for {
				r, _, err := proc["OpenClipboard"].Call(hwnd)
				if int32(r) != 0 {
					return nil
				}
				if tries--; tries <= 0 {
					return callError("OpenClipboard", err)
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		a.clipboardWrite = func(hwnd uintptr, text []uint16) error {
			memory, _, err := proc["GlobalAlloc"].Call(gmemMoveable, uintptr(len(text)*2))
			if memory == 0 {
				return callError("GlobalAlloc", err)
			}
			free := func(err error) error { proc["GlobalFree"].Call(memory); return err }
			at, _, err := proc["GlobalLock"].Call(memory)
			if at == 0 {
				return free(callError("GlobalLock", err))
			}
			proc["RtlMoveMemory"].Call(at, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)*2))
			proc["GlobalUnlock"].Call(memory)
			if err := openClipboard(hwnd, 5); err != nil {
				return free(err)
			}
			defer proc["CloseClipboard"].Call()
			if r, _, err := proc["EmptyClipboard"].Call(); int32(r) == 0 {
				return free(callError("EmptyClipboard", err))
			}
			if r, _, err := proc["SetClipboardData"].Call(cfUnicodeText, memory); r == 0 {
				return free(callError("SetClipboardData", err))
			}
			return nil // the system owns the memory now
		}
		a.clipboardRead = func() ([]uint16, bool) {
			runtime.LockOSThread() // the clipboard is opened for a thread
			defer runtime.UnlockOSThread()
			if openClipboard(0, 20) != nil {
				return nil, false
			}
			defer proc["CloseClipboard"].Call()
			memory, _, _ := proc["GetClipboardData"].Call(cfUnicodeText)
			if memory == 0 {
				return nil, false
			}
			at, _, _ := proc["GlobalLock"].Call(memory)
			if at == 0 {
				return nil, false
			}
			defer proc["GlobalUnlock"].Call(memory)
			size, _, _ := proc["GlobalSize"].Call(memory)
			text := make([]uint16, size/2)
			if len(text) > 0 {
				proc["RtlMoveMemory"].Call(uintptr(unsafe.Pointer(&text[0])), at, uintptr(len(text)*2))
			}
			if end := slices.Index(text, 0); end >= 0 {
				text = text[:end]
			}
			return text, true
		}
		// One process-lifetime callback for every window and every creation.
		a.procedure = syscall.NewCallback(func(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
			return windowMessage(a, hwnd, uintptr(msg), wp, lp)
		})
		nativeAPI = a
	})
	return nativeAPI, nativeError
}
