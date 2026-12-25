// Choosing a photo used to close the whole program. A file dialog disables the
// window behind it, and Windows may tell that window it has the focus before
// enabling it again. Wails passes this on to WebView2, which refuses a disabled
// window, and Wails' library then ends the process (wailsapp/wails#6745).
// Until a release of Wails handles it, the message is kept from Wails while the
// window is disabled. Delete this file, focus_other.go, testhooks_windows.go,
// tests/app/focus_windows_test.go and the call in domReady then.

package app

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmSetFocus  = 0x0007
	wmEnable    = 0x000A
	gwlpWndProc = ^uintptr(3) // -4: the function that receives a window's messages
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procGetWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProc   = user32.NewProc("CallWindowProcW")
	procIsWindowEnabled  = user32.NewProc("IsWindowEnabled")
	procFindWindowEx     = user32.NewProc("FindWindowExW")
	procGetFocus         = user32.NewProc("GetFocus")
	procPostMessage      = user32.NewProc("PostMessageW")
)

var protectOnce sync.Once

// protectWindow applies holdFocusWhileDisabled to the app's own window. It is
// found by the class Wails gives it.
func protectWindow() {
	protectOnce.Do(func() {
		class := uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("wailsWindow")))
		for hwnd := uintptr(0); ; {
			hwnd, _, _ = procFindWindowEx.Call(0, hwnd, class, 0)
			if hwnd == 0 {
				return
			}
			var pid uint32
			windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
			if pid == windows.GetCurrentProcessId() {
				holdFocusWhileDisabled(hwnd)
				return
			}
		}
	})
}

// holdFocusWhileDisabled stands in front of the window's own handling. A focus
// message for the disabled window is kept back and sent again once the window is
// enabled, or the page would have no keyboard until it is clicked.
func holdFocusWhileDisabled(hwnd uintptr) {
	next, _, _ := procGetWindowLongPtr.Call(hwnd, gwlpWndProc)
	if next == 0 {
		return
	}
	held := false // only the window's own thread comes here
	procSetWindowLongPtr.Call(hwnd, gwlpWndProc, windows.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
		switch msg {
		case wmSetFocus:
			if enabled, _, _ := procIsWindowEnabled.Call(hwnd); enabled == 0 {
				held = true
				return 0
			}
		case wmEnable:
			if wparam != 0 && held {
				held = false
				// Not when the focus has moved on in the meantime. Posted, so
				// that it arrives after the dialog has finished closing.
				if focus, _, _ := procGetFocus.Call(); focus == hwnd {
					procPostMessage.Call(hwnd, wmSetFocus, 0, 0)
				}
			}
		}
		r, _, _ := procCallWindowProc.Call(next, hwnd, msg, wparam, lparam)
		return r
	}))
}
