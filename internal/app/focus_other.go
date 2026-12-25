//go:build !windows

package app

// protectWindow is only needed on Windows, see focus_windows.go.
func protectWindow() {}
