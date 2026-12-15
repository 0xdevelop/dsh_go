//go:build darwin || linux

package dg_ability_dsh

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/george012/gtbox/gtbox_log"
)

func dgAcquireRuntimeLock(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		return nil, errors.New("DG runtime is already running")
	}
	return file, nil
}

func dgOwnedRuntimeCommand(pid int, dataRoot string) bool {
	if pid <= 1 {
		return false
	}
	command, err := exec.Command("ps", "-ww", "-p", strconv.Itoa(pid), "-o", "command=").Output()
	if err != nil {
		return false
	}
	root := filepath.Join(dataRoot, "runtime") + "/"
	digest, _, _ := strings.Cut(strings.TrimPrefix(string(command), root), "/")
	if !dgRuntimeTreeName(digest) {
		return false
	}
	base := root + digest
	return strings.HasPrefix(string(command), base+"/bin/node "+base+"/lib/bin.js ")
}

func dgProcessAlive(pid int) bool {
	return pid > 1 && syscall.Kill(pid, 0) == nil
}

func dgStopOwnedPID(pid int, dataRoot string) {
	if !dgOwnedRuntimeCommand(pid, dataRoot) {
		return
	}
	gtbox_log.LogInfof("stop owned DG runtime pid=%d", pid)
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !dgProcessAlive(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	if dgOwnedRuntimeCommand(pid, dataRoot) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}

func dgPrepareCommand(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func dgRequestCommandStop(command *exec.Cmd) {
	if command != nil && command.Process != nil {
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGTERM)
	}
}

func dgForceCommandStop(command *exec.Cmd) {
	if command != nil && command.Process != nil {
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	}
}
