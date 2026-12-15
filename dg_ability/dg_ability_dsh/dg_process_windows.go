//go:build windows

package dg_ability_dsh

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func dgOwnedRuntimeCommand(int, string) bool { return false }

func dgProcessAlive(int) bool { return false }

func dgStopOwnedPID(int, string) {}

func dgAcquireRuntimeLock(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}

func dgPrepareCommand(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

func dgRequestCommandStop(command *exec.Cmd) {
	if command != nil && command.Process != nil {
		_ = exec.Command("taskkill", "/PID", fmt.Sprintf("%d", command.Process.Pid), "/T").Run()
	}
}

func dgForceCommandStop(command *exec.Cmd) {
	if command != nil && command.Process != nil {
		_ = exec.Command("taskkill", "/PID", fmt.Sprintf("%d", command.Process.Pid), "/T", "/F").Run()
	}
}
