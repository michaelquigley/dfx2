package win32

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// Releasing Alt on its own makes DefWindowProc send SC_KEYMENU with no
// character, and in a window without a menu bar its reply is an invisible
// keyboard menu mode: a modal loop that swallows wheel messages and the next
// Tab until something ends it. A drawn window declines that one command. The
// system menu (Alt+Space carries the space), closing (Alt+F4) and every other
// system command still reach DefWindowProc, as does the lone Alt in windows
// that draw nothing.
func TestDrawnWindowsDeclineTheKeyboardMenuModeOfALoneAltRelease(t *testing.T) {
	f := model(t)
	var forwarded []string
	f.api.defWindow = func(hwnd, msg, wp, lp uintptr) uintptr {
		if msg == wmNCCreate {
			return 1
		}
		if msg == wmSysCommand {
			forwarded = append(forwarded, fmt.Sprintf("%x:%x", wp, lp))
		}
		return 0
	}
	drawn := openContent(t, f, 7, 100, 100)
	if r := windowMessage(&f.api, drawn.hwnd, wmSysCommand, scKeyMenu, 0); r != 0 {
		t.Errorf("lone Alt command returned %#x, want 0", r)
	}
	windowMessage(&f.api, drawn.hwnd, wmSysCommand, scKeyMenu|0x3, 0) // the low four bits are the system's
	windowMessage(&f.api, drawn.hwnd, wmSysCommand, scKeyMenu, ' ')   // Alt+Space: the system menu
	windowMessage(&f.api, drawn.hwnd, wmSysCommand, scClose, 0)       // Alt+F4
	if err := f.b.Create(8, platform.WindowOptions{Width: 10, Height: 10}); err != nil {
		t.Fatal(err)
	}
	if err := f.b.Create(9, platform.WindowOptions{Width: 10, Height: 10, Content: platform.BrowserContent}); err != nil {
		t.Fatal(err)
	}
	windowMessage(&f.api, f.b.windows[8].hwnd, wmSysCommand, scKeyMenu, 0) // an ordinary window keeps the native mode
	windowMessage(&f.api, f.b.windows[9].hwnd, wmSysCommand, scKeyMenu, 0) // so does a browser shell
	want := []string{"f100:20", "f060:0", "f100:0", "f100:0"}
	if !reflect.DeepEqual(forwarded, want) {
		t.Fatalf("system commands forwarded to DefWindowProc: %v\nwant %v", forwarded, want)
	}
}
