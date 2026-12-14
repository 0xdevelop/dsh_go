//go:build windows

package dg_ability_dsh

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func dgOwnedRuntimeCommand(int) bool { return false }

func dgProcessAlive(pid int) bool { return pid > 1 }

func dgStopOwnedPID(int) {}

func dgAcquireRuntimeLock(string) (*os.File, int, string, error) {
	return nil, 0, "", nil
}

func dgWriteRuntimeOwner(*os.File, int, string) error { return nil }

func dgReleaseRuntimeLock(*os.File) {}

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
