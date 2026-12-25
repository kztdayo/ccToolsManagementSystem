package app_test

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	. "cctools/internal/app"
)

// What the window is driven with.
const (
	wmSetFocus  = 0x0007
	gwlpWndProc = ^uintptr(3) // -4: the function that receives a window's messages
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procGetWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProc   = user32.NewProc("CallWindowProcW")
	procGetFocus         = user32.NewProc("GetFocus")
)

// A file dialog disables the window behind it, and Windows may report the focus
// to that window before enabling it again. Wails must not hear of it then.
func TestTheWindowIsNotToldOfTheFocusWhileADialogDisablesIt(t *testing.T) {
	runtime.LockOSThread() // a window belongs to the thread that made it
	defer runtime.UnlockOSThread()

	class := windows.StringToUTF16Ptr("STATIC")
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)),
		0, 0, 0, 0, 10, 10, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)

	// Stands in for Wails, which is there first.
	told := 0
	next, _, _ := procGetWindowLongPtr.Call(hwnd, gwlpWndProc)
	procSetWindowLongPtr.Call(hwnd, gwlpWndProc, windows.NewCallback(func(h, msg, wparam, lparam uintptr) uintptr {
		if msg == wmSetFocus {
			told++
			return 0
		}
		r, _, _ := procCallWindowProc.Call(next, h, msg, wparam, lparam)
		return r
	}))

	HoldFocusForTest(hwnd)

	enable := user32.NewProc("EnableWindow")
	send := user32.NewProc("SendMessageW")

	enable.Call(hwnd, 0)
	send.Call(hwnd, wmSetFocus, 0, 0)
	if told != 0 {
		t.Errorf("told of the focus %d times while disabled", told)
	}

	enable.Call(hwnd, 1)
	told = 0
	send.Call(hwnd, wmSetFocus, 0, 0)
	if told != 1 {
		t.Errorf("told of the focus %d times while enabled, want 1", told)
	}

	// Once the dialog is gone the window is told after all, or the page would
	// have no keyboard until it is clicked. As seen when a dialog closes, the
	// window has the focus while still disabled. EnableWindow would take the
	// focus away, so only the style is set.
	const gwlStyle, wsDisabled = ^uintptr(15), 0x08000000 // -16
	user32.NewProc("SetFocus").Call(hwnd)
	style, _, _ := procGetWindowLongPtr.Call(hwnd, gwlStyle)
	procSetWindowLongPtr.Call(hwnd, gwlStyle, style|wsDisabled)
	if focus, _, _ := procGetFocus.Call(); focus != hwnd {
		t.Fatalf("the window does not have the focus: %x, want %x", focus, hwnd)
	}
	send.Call(hwnd, wmSetFocus, 0, 0)
	told = 0
	enable.Call(hwnd, 1)
	pump(hwnd)
	if told != 1 {
		t.Errorf("told of the focus %d times after enabling again, want 1", told)
	}
}

// pump delivers the messages waiting for the window.
func pump(hwnd uintptr) {
	var msg struct {
		hwnd           uintptr
		message        uint32
		wparam, lparam uintptr
		time           uint32
		x, y           int32
		private        uint32
	}
	peek := user32.NewProc("PeekMessageW")
	dispatch := user32.NewProc("DispatchMessageW")
	for {
		const remove = 1
		if found, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), hwnd, 0, 0, remove); found == 0 {
			return
		}
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
