package dg_ability_dsh

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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

func (m *DGManager) dgStartRuntime(ctx context.Context, tenantID string, userID string, workspaceID string) (*DGRuntime, error) {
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

	m.mu.Lock()
	var live *DGRuntime
	var dead []string
	for id, existing := range m.runtimes {
		if dgRuntimeProcessAlive(existing) {
			if existing.TargetURL != "" && live == nil {
				live = existing
			}
			continue
		}
		dead = append(dead, id)
	}
	for _, id := range dead {
		delete(m.runtimes, id)
	}
	if live != nil {
		m.mu.Unlock()
		return live, nil
	}
	runtimeContext, cancel := context.WithCancel(context.Background())
	run := &DGRuntime{
		RuntimeID:   uuid.NewString(),
		TenantID:    tenantID,
		UserID:      userID,
		WorkspaceID: workspaceID,
		Workspace:   workspace.RootPath,
		StartedAt:   time.Now().UTC(),
		cancel:      cancel,
		done:        make(chan error, 1),
	}
	m.runtimes[run.RuntimeID] = run
	m.mu.Unlock()
	port := m.cfg.RuntimePort
	if port == 0 {
		port = -1
	}
	started, err := m.dgLaunchRuntime(ctx, runtimeContext, run, port)
	if err != nil {
		return nil, err
	}
	if started.command != nil && started.command.Process != nil {
		started.ownedPID = started.command.Process.Pid
		_ = dgWriteRuntimeOwner(m.runtimeLock, started.ownedPID, started.TargetURL)
	}
	return started, nil
}

func dgRuntimeProcessAlive(runtime *DGRuntime) bool {
	if runtime == nil {
		return false
	}
	if dgProcessAlive(runtime.ownedPID) {
		return true
	}
	if runtime.command != nil && runtime.command.Process != nil && dgProcessAlive(runtime.command.Process.Pid) {
		return true
	}
	return false
}

func (m *DGManager) dgLaunchRuntime(ctx, runtimeContext context.Context, runtime *DGRuntime, port int) (*DGRuntime, error) {
	commandName, commandArgs, err := m.dgRuntimeCommand()
	if err != nil {
		m.dgRemoveRuntime(runtime.RuntimeID)
		runtime.cancel()
		return nil, err
	}
	commandArgs = append(commandArgs, "web", "--host", "127.0.0.1", "--no-open")
	if port >= 0 {
		commandArgs = append(commandArgs, "--port", strconv.Itoa(port))
	}
	command := exec.CommandContext(runtimeContext, commandName, commandArgs...)
	command.Dir = runtime.Workspace
	command.Env = os.Environ()
	if runtime.DSHHome != "" {
		command.Env = append(command.Env, "DSH_HOME="+runtime.DSHHome)
	}
	dgPrepareCommand(command)
	stdout, err := command.StdoutPipe()
	if err != nil {
		m.dgRemoveRuntime(runtime.RuntimeID)
		runtime.cancel()
		return nil, err
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		m.dgRemoveRuntime(runtime.RuntimeID)
		runtime.cancel()
		return nil, err
	}
	runtime.command = command
	ready := make(chan string, 1)
	if err = command.Start(); err != nil {
		m.dgRemoveRuntime(runtime.RuntimeID)
		runtime.cancel()
		return nil, fmt.Errorf("start dsh runtime: %w", err)
	}
	go m.dgScanRuntimeOutput(runtime, stdout, ready, false)
	go m.dgScanRuntimeOutput(runtime, stderr, ready, true)
	go func() {
		waitErr := command.Wait()
		runtime.done <- waitErr
		close(runtime.done)
		m.dgRemoveRuntime(runtime.RuntimeID)
	}()

	timer := time.NewTimer(m.cfg.DGStartTimeout())
	defer timer.Stop()
	select {
	case targetURL := <-ready:
		m.mu.Lock()
		runtime.TargetURL = targetURL
		m.mu.Unlock()
		gtbox_log.LogInfof("DSH runtime [%s] ready on %s", runtime.RuntimeID, targetURL)
		return runtime, nil
	case waitErr := <-runtime.done:
		runtime.cancel()
		if waitErr == nil {
			waitErr = errors.New("dsh runtime exited before readiness")
		}
		return nil, waitErr
	case <-timer.C:
		m.dgStopRuntime(runtime)
		return nil, errors.New("timed out waiting for dsh web readiness")
	case <-ctx.Done():
		m.dgStopRuntime(runtime)
		return nil, ctx.Err()
	}
}

func (m *DGManager) dgRuntimeCommand() (string, []string, error) {
	if command := strings.TrimSpace(m.cfg.RuntimeCommand); command != "" {
		return command, append([]string(nil), m.cfg.RuntimeArguments...), nil
	}
	command, arguments, embedded, err := m.dgEmbeddedRuntimeCommand()
	if err != nil {
		return "", nil, err
	}
	if embedded {
		return command, append(arguments, m.cfg.RuntimeArguments...), nil
	}
	root, err := filepath.Abs(filepath.Join("tmp", "deepseek-harness"))
	if err != nil {
		return "", nil, err
	}
	entry := filepath.Join(root, "apps", "cli", "lib", "bin.js")
	if _, err = os.Stat(entry); err != nil {
		return "", nil, fmt.Errorf("built dsh CLI is missing at %s; run the upstream build through build.sh", entry)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		return "", nil, errors.New("Node runtime is unavailable; configure dsh_cfg.runtime_command or use the packaged runtime")
	}
	return node, append([]string{entry}, m.cfg.RuntimeArguments...), nil
}

func (m *DGManager) dgScanRuntimeOutput(runtime *DGRuntime, reader io.Reader, ready chan<- string, isError bool) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if isError {
			gtbox_log.LogErrorf("[DG runtime %s] %s", runtime.RuntimeID, line)
		} else {
			gtbox_log.LogInfof("[DG runtime %s] %s", runtime.RuntimeID, line)
		}
		if targetURL := dgReadyURL(line); targetURL != "" {
			select {
			case ready <- targetURL:
			default:
			}
		}
	}
}

func (m *DGManager) dgRuntimeForUser(ctx context.Context, runtimeID string, userID string) (*DGRuntime, error) {
	m.mu.RLock()
	runtime := m.runtimes[runtimeID]
	m.mu.RUnlock()
	if runtime == nil || runtime.TargetURL == "" {
		return nil, dg_api_error_code.ErrPermissionDenied
	}
	if runtime.UserID != "" && runtime.UserID != userID {
		return nil, dg_api_error_code.ErrPermissionDenied
	}
	if runtime.UserID == "" {
		if err := m.dgUserHasMemberRole(ctx, userID); err != nil {
			return nil, err
		}
	}
	return runtime, nil
}

func (m *DGManager) dgStopRuntime(runtime *DGRuntime) {
	if runtime == nil {
		return
	}
	if runtime.ownedPID > 0 {
		dgStopOwnedPID(runtime.ownedPID)
	}
	if runtime.command != nil && runtime.command.Process != nil && dgProcessAlive(runtime.command.Process.Pid) {
		dgRequestCommandStop(runtime.command)
		select {
		case <-runtime.done:
		case <-time.After(5 * time.Second):
			dgForceCommandStop(runtime.command)
			select {
			case <-runtime.done:
			case <-time.After(2 * time.Second):
			}
		}
	}
	if runtime.cancel != nil {
		runtime.cancel()
	}
	if dgRuntimeProcessAlive(runtime) {
		return
	}
	m.dgRemoveRuntime(runtime.RuntimeID)
}

func (m *DGManager) dgStopAllRuntimes() {
	m.mu.RLock()
	runtimes := make([]*DGRuntime, 0, len(m.runtimes))
	for _, runtime := range m.runtimes {
		runtimes = append(runtimes, runtime)
	}
	m.mu.RUnlock()
	for _, runtime := range runtimes {
		m.dgStopRuntime(runtime)
	}
}

func (m *DGManager) dgRemoveRuntime(runtimeID string) {
	m.mu.Lock()
	delete(m.runtimes, runtimeID)
	m.mu.Unlock()
}
