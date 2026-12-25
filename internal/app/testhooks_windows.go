package app

// HoldFocusForTest is holdFocusWhileDisabled, for tests/app.
func HoldFocusForTest(hwnd uintptr) { holdFocusWhileDisabled(hwnd) }
