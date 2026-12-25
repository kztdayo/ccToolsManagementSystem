//go:build !windows

package main

// protectWindow is only needed on Windows, see focus_windows.go.
func protectWindow() {}
