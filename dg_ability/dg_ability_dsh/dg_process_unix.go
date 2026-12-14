//go:build darwin || linux

package dg_ability_dsh

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/george012/gtbox/gtbox_log"
)

func dgAcquireRuntimeLock(dataRoot string) (*os.File, int, string, error) {
	file, err := os.OpenFile(filepath.Join(dataRoot, "dsh.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, 0, "", err
	}
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		return nil, 0, "", errors.New("DG runtime is already running")
	}
	raw, _ := io.ReadAll(file)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	pid := 0
	url := ""
	if len(lines) > 0 {
		pid, _ = strconv.Atoi(strings.TrimSpace(lines[0]))
	}
	if len(lines) > 1 {
		url = strings.TrimSpace(lines[1])
	}
	return file, pid, url, nil
}

func dgWriteRuntimeOwner(file *os.File, pid int, url string) error {
	if file == nil || pid <= 1 {
		return nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	_, err := fmt.Fprintf(file, "%d\n%s\n", pid, url)
	return err
}

func dgReleaseRuntimeLock(file *os.File) {
	if file == nil {
		return
	}
	_ = file.Truncate(0)
	_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	_ = file.Close()
}

func dgOwnedRuntimeCommand(pid int) bool {
	if pid <= 1 {
		return false
	}
	command, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "command=").Output()
	if err != nil {
		return false
	}
	line := string(command)
	return strings.Contains(line, "dg_dsh/runtime") && strings.Contains(line, "bin/node") && strings.Contains(line, "lib/bin.js")
}

func dgProcessAlive(pid int) bool {
	if pid <= 1 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func dgStopOwnedPID(pid int) {
	if !dgOwnedRuntimeCommand(pid) {
		return
	}
	gtbox_log.LogInfof("stop owned DG runtime pid=%d", pid)
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	_ = syscall.Kill(pid, syscall.SIGTERM)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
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
