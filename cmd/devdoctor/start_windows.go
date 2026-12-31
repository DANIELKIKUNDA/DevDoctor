package main

import (
	"syscall"
	"unsafe"
)

// doubleClicked is true when Windows created the console for this program only:
// nobody typed a command, so the window opens instead of the command help.
func doubleClicked() bool {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	var ids [2]uint32
	n, _, _ := kernel.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	if n != 1 {
		return false
	}
	// An assistant may start the program alone too, but never with a keyboard.
	var mode uint32
	if input, err := syscall.GetStdHandle(syscall.STD_INPUT_HANDLE); err != nil || syscall.GetConsoleMode(input, &mode) != nil {
		return false
	}
	if window, _, _ := kernel.NewProc("GetConsoleWindow").Call(); window != 0 {
		syscall.NewLazyDLL("user32.dll").NewProc("ShowWindow").Call(window, 6) // minimized
	}
	return true
}
