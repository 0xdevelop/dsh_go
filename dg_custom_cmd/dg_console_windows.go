//go:build windows

package dg_custom_cmd

import (
	"os"
	"syscall"
)

func dgAttachParentConsole() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	attach := kernel32.NewProc("AttachConsole")
	const parentProcess = ^uintptr(0)
	attached, _, _ := attach.Call(parentProcess)
	if attached == 0 {
		return
	}
	if handle, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE); err == nil && handle != syscall.InvalidHandle {
		os.Stdout = os.NewFile(uintptr(handle), "stdout")
	}
	if handle, err := syscall.GetStdHandle(syscall.STD_ERROR_HANDLE); err == nil && handle != syscall.InvalidHandle {
		os.Stderr = os.NewFile(uintptr(handle), "stderr")
	}
	if handle, err := syscall.GetStdHandle(syscall.STD_INPUT_HANDLE); err == nil && handle != syscall.InvalidHandle {
		os.Stdin = os.NewFile(uintptr(handle), "stdin")
	}
}
