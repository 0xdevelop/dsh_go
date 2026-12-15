package dg_ability_dsh

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_dsh/dg_ability_dsh_model"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_error_code"
	"github.com/0xdevelop/dsh_go/dg_storage"
	"github.com/george012/gtbox/gtbox_log"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var dgReadyURLPattern = regexp.MustCompile(`dsh web: (https?://127\.0\.0\.1:[0-9]+[^\s]*)`)

func dgReadyURL(line string) string {
	match := dgReadyURLPattern.FindStringSubmatch(line)
	if len(match) != 2 {
		return ""
	}
	return match[1]
}

func (m *DGManager) dgRuntimeStartError(ctx context.Context) error {
	select {
	case <-m.shutdown:
		return dg_api_error_code.ErrMethodNotSupported
	default:
		return ctx.Err()
	}
}

func (m *DGManager) dgStartRuntime(ctx context.Context, tenantID string, userID string, workspaceID string) (*DGRuntime, error) {
	m.runtimeMu.Lock()
	defer m.runtimeMu.Unlock()
	if err := m.dgRuntimeStartError(ctx); err != nil {
		return nil, err
	}
	if _, err := m.dgRequireRole(ctx, tenantID, userID, dg_ability_dsh_model.DGRoleMember); err != nil {
		return nil, err
	}
	db, err := dg_storage.GormDB(ctx)
	if err != nil {
		return nil, err
	}
	workspace := &dg_ability_dsh_model.DGWorkspace{}
	if err = db.Where("workspace_id = ? AND tenant_id = ?", workspaceID, tenantID).Take(workspace).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, dg_api_error_code.ErrInvalidArguments
		}
		return nil, err
	}
	if err = dgRequirePathBelow(m.workspaceRoot, workspace.RootPath); err != nil {
		return nil, err
	}
	if info, statErr := os.Stat(workspace.RootPath); statErr != nil || !info.IsDir() {
		return nil, errors.New("workspace directory is unavailable")
	}
	if err = dgRequireResolvedPathBelow(m.workspaceRoot, workspace.RootPath); err != nil {
		return nil, errors.New("workspace directory escapes the configured root")
	}

	m.mu.RLock()
	var live *DGRuntime
	for _, run := range m.runtimes {
		live = run
		break
	}
	m.mu.RUnlock()
	if live != nil {
		if m.dgRuntimeProcessAlive(live) {
			if live.UserID != "" && (live.UserID != userID || live.TenantID != tenantID || live.WorkspaceID != workspaceID) {
				return nil, dg_api_error_code.ErrPermissionDenied
			}
			if err = m.dgRuntimeStartError(ctx); err != nil {
				return nil, err
			}
			return live, nil
		}
		m.mu.Lock()
		delete(m.runtimes, live.RuntimeID)
		m.mu.Unlock()
	}
	return m.dgLaunchRuntime(ctx, &DGRuntime{
		TenantID:    tenantID,
		UserID:      userID,
		WorkspaceID: workspaceID,
		Workspace:   workspace.RootPath,
	})
}

func (m *DGManager) dgRuntimeProcessAlive(run *DGRuntime) bool {
	if run.ownedPID > 0 {
		return dgOwnedRuntimeCommand(run.ownedPID, m.dataRoot)
	}
	select {
	case <-run.done:
		return false
	default:
		return true
	}
}

func (m *DGManager) dgLaunchRuntime(ctx context.Context, run *DGRuntime) (*DGRuntime, error) {
	commandName, commandArgs, err := m.dgRuntimeCommand()
	if err != nil {
		return nil, err
	}
	commandArgs = append(commandArgs, "web", "--host", "127.0.0.1", "--no-open")
	if m.cfg.RuntimePort > 0 {
		commandArgs = append(commandArgs, "--port", strconv.Itoa(m.cfg.RuntimePort))
	}
	command := exec.Command(commandName, commandArgs...)
	command.Dir = run.Workspace
	if run.DSHHome != "" {
		command.Env = append(os.Environ(), "DSH_HOME="+run.DSHHome)
	}
	dgPrepareCommand(command)
	reader, writer := io.Pipe()
	command.Stdout, command.Stderr = writer, writer
	command.WaitDelay = 2 * time.Second
	if err = m.dgRuntimeStartError(ctx); err != nil {
		return nil, err
	}
	if err = command.Start(); err != nil {
		return nil, fmt.Errorf("start dsh runtime: %w", err)
	}
	run.RuntimeID = uuid.NewString()
	run.StartedAt = time.Now().UTC()
	run.command = command
	run.done = make(chan struct{})
	ready := make(chan string, 1)
	go dgScanRuntimeOutput(run.RuntimeID, reader, ready)
	go func() {
		run.exitErr = command.Wait()
		_ = writer.Close()
		gtbox_log.LogInfof("DSH runtime [%s] exit code %d", run.RuntimeID, command.ProcessState.ExitCode())
		m.mu.Lock()
		delete(m.runtimes, run.RuntimeID)
		close(run.done)
		m.mu.Unlock()
	}()

	if err = m.dgWriteRuntimeOwner(run); err != nil {
		m.dgStopRuntime(run)
		return nil, err
	}
	timer := time.NewTimer(m.cfg.DGStartTimeout())
	defer timer.Stop()
	select {
	case run.TargetURL = <-ready:
		if run.TargetURL == "" {
			m.dgStopRuntime(run)
			return nil, errors.New("failed to read DSH readiness output")
		}
		if run.UserID != "" {
			_, err = m.dgRequireRole(ctx, run.TenantID, run.UserID, dg_ability_dsh_model.DGRoleMember)
		} else {
			err = m.dgWriteRuntimeOwner(run)
		}
		if err == nil {
			err = m.dgRuntimeStartError(ctx)
		}
		if err != nil {
			m.dgStopRuntime(run)
			return nil, err
		}
		m.mu.Lock()
		if m.dgRuntimeProcessAlive(run) {
			m.runtimes[run.RuntimeID] = run
			m.mu.Unlock()
			gtbox_log.LogInfof("DSH runtime [%s] ready", run.RuntimeID)
			return run, nil
		}
		m.mu.Unlock()
	case <-run.done:
	case <-timer.C:
		m.dgStopRuntime(run)
		return nil, errors.New("timed out waiting for dsh web readiness")
	case <-ctx.Done():
		m.dgStopRuntime(run)
		return nil, ctx.Err()
	case <-m.shutdown:
		m.dgStopRuntime(run)
		return nil, dg_api_error_code.ErrMethodNotSupported
	}
	if run.exitErr != nil {
		return nil, fmt.Errorf("dsh runtime exited before readiness: %w", run.exitErr)
	}
	return nil, errors.New("dsh runtime exited before readiness")
}

func (m *DGManager) dgRuntimeCommand() (string, []string, error) {
	if command := strings.TrimSpace(m.cfg.RuntimeCommand); command != "" {
		return command, append([]string(nil), m.cfg.RuntimeArguments...), nil
	}
	command, arguments, embedded, err := m.dgEmbeddedRuntimeCommand()
	if err != nil {
		return "", nil, err
	}
	if !embedded {
		return "", nil, errors.New("embedded DSH runtime is missing; run ./build_prepare.sh before compiling or configure dsh_cfg.runtime_command")
	}
	return command, append(arguments, m.cfg.RuntimeArguments...), nil
}

func dgScanRuntimeOutput(runtimeID string, reader io.Reader, ready chan<- string) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if ready != nil {
			if targetURL := dgReadyURL(line); targetURL != "" {
				ready <- targetURL
				ready = nil
				continue
			}
		}
		// 子进程输出可能含登录凭证，只转发已知错误类别。
		switch {
		case strings.Contains(line, "EADDRINUSE"):
			gtbox_log.LogErrorf("DSH runtime [%s] EADDRINUSE", runtimeID)
		case strings.Contains(line, "ERR_REQUIRE_ESM_RACE_CONDITION"):
			gtbox_log.LogErrorf("DSH runtime [%s] ERR_REQUIRE_ESM_RACE_CONDITION", runtimeID)
		case strings.Contains(line, " did not activate"):
			gtbox_log.LogErrorf("DSH runtime [%s] plugin activation failed", runtimeID)
		}
	}
	if err := scanner.Err(); err != nil {
		gtbox_log.LogErrorf("DSH runtime [%s] read output: %v", runtimeID, err)
		if ready != nil {
			close(ready)
		}
		_, _ = io.Copy(io.Discard, reader)
	}
}

func (m *DGManager) dgRuntimeForUser(ctx context.Context, runtimeID string, userID string) (*DGRuntime, error) {
	m.mu.RLock()
	run := m.runtimes[runtimeID]
	m.mu.RUnlock()
	if run == nil || !m.dgRuntimeProcessAlive(run) {
		return nil, dg_api_error_code.ErrPermissionDenied
	}
	if run.UserID == "" {
		return run, m.dgUserHasMemberRole(ctx, userID)
	}
	if run.UserID != userID {
		return nil, dg_api_error_code.ErrPermissionDenied
	}
	_, err := m.dgRequireRole(ctx, run.TenantID, userID, dg_ability_dsh_model.DGRoleMember)
	return run, err
}

func (m *DGManager) dgStopRuntime(run *DGRuntime) {
	if run.ownedPID > 0 {
		dgStopOwnedPID(run.ownedPID, m.dataRoot)
		if !m.dgRuntimeProcessAlive(run) {
			m.mu.Lock()
			delete(m.runtimes, run.RuntimeID)
			m.mu.Unlock()
		}
	} else if m.dgRuntimeProcessAlive(run) {
		dgRequestCommandStop(run.command)
		select {
		case <-run.done:
		case <-time.After(5 * time.Second):
			dgForceCommandStop(run.command)
			select {
			case <-run.done:
			case <-time.After(2 * time.Second):
				gtbox_log.LogErrorf("DSH runtime [%s] did not exit", run.RuntimeID)
				return
			}
		}
	}
	if !m.dgRuntimeProcessAlive(run) {
		if err := m.runtimeLock.Truncate(0); err != nil {
			gtbox_log.LogErrorf("clear DSH runtime owner: %v", err)
		}
	}
}

func (m *DGManager) dgStopAllRuntimes() {
	close(m.shutdown)
	m.runtimeMu.Lock()
	defer m.runtimeMu.Unlock()
	m.mu.RLock()
	runtimes := make([]*DGRuntime, 0, len(m.runtimes))
	for _, run := range m.runtimes {
		runtimes = append(runtimes, run)
	}
	m.mu.RUnlock()
	for _, run := range runtimes {
		m.dgStopRuntime(run)
	}
}
