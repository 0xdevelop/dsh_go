package dg_ability_dsh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xdevelop/dsh_go/dg_config"
	"github.com/google/uuid"
)

var (
	dgGlobalMu      sync.RWMutex
	dgGlobalManager *DGManager
	dgLastConfig    *dg_config.DGDshConfig
)

func DGStart(cfg *dg_config.DGDshConfig) error {
	if cfg == nil || !cfg.Enabled {
		return nil
	}
	dgGlobalMu.Lock()
	defer dgGlobalMu.Unlock()
	if dgGlobalManager != nil {
		return nil
	}
	manager, err := dgNewManager(cfg)
	if err != nil {
		return err
	}
	workspace, err := os.Getwd()
	if err != nil {
		return err
	}
	manager.runtimeLock, err = dgAcquireRuntimeLock(filepath.Join(manager.dataRoot, "dsh.lock"))
	if err != nil {
		return err
	}
	if err = manager.dgStartDefaultRuntime(workspace); err != nil {
		_ = manager.runtimeLock.Close()
		return err
	}
	dgGlobalManager = manager
	copied := *cfg
	dgLastConfig = &copied
	return nil
}

func (m *DGManager) dgStartDefaultRuntime(workspace string) error {
	raw, err := io.ReadAll(m.runtimeLock)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	pid, _ := strconv.Atoi(lines[0])
	run := &DGRuntime{Workspace: workspace}
	if dgOwnedRuntimeCommand(pid, m.dataRoot) {
		// 旧版两行记录无法区分默认实例与工作区实例。
		if len(lines) == 3 && lines[2] == "default" && lines[1] != "" {
			run.RuntimeID = uuid.NewString()
			run.StartedAt = time.Now().UTC()
			run.TargetURL = lines[1]
			run.ownedPID = pid
			m.runtimes[run.RuntimeID] = run
			return nil
		}
		dgStopOwnedPID(pid, m.dataRoot)
		if dgProcessAlive(pid) {
			return errors.New("previous DSH runtime did not exit")
		}
	}
	_, err = m.dgLaunchRuntime(context.Background(), run)
	return err
}

func (m *DGManager) dgWriteRuntimeOwner(run *DGRuntime) error {
	if err := m.runtimeLock.Truncate(0); err != nil {
		return err
	}
	record := strconv.Itoa(run.command.Process.Pid) + "\n"
	if run.UserID == "" && run.TargetURL != "" {
		record += run.TargetURL + "\ndefault\n"
	}
	_, err := m.runtimeLock.WriteAt([]byte(record), 0)
	return err
}

func DGStop() {
	dgGlobalMu.Lock()
	defer dgGlobalMu.Unlock()
	manager := dgGlobalManager
	if manager == nil {
		return
	}
	dgGlobalManager = nil
	manager.dgStopAllRuntimes()
	_ = manager.runtimeLock.Close()
}

func DGRestart() error {
	dgGlobalMu.RLock()
	cfg := dgLastConfig
	dgGlobalMu.RUnlock()
	if cfg == nil {
		return errors.New("DG manager has no previous configuration")
	}
	DGStop()
	return DGStart(cfg)
}

func DGCurrentStatus() DGStatus {
	dgGlobalMu.RLock()
	manager := dgGlobalManager
	dgGlobalMu.RUnlock()
	if manager == nil {
		return DGStatus{}
	}
	manager.mu.RLock()
	runtimeCount := len(manager.runtimes)
	manager.mu.RUnlock()
	return DGStatus{Running: true, LocalURL: manager.localURL, RuntimeCount: runtimeCount}
}

func DGLocalURL() string {
	return DGCurrentStatus().LocalURL
}

func dgNewManager(cfg *dg_config.DGDshConfig) (*DGManager, error) {
	normalized := *cfg
	if strings.TrimSpace(normalized.ListenAddress) == "" {
		normalized.ListenAddress = "127.0.0.1"
	}
	if normalized.Port < 1 || normalized.Port > 65535 {
		return nil, fmt.Errorf("dsh_cfg.port must be between 1 and 65535")
	}
	if normalized.RuntimePort < 0 || normalized.RuntimePort > 65535 || normalized.RuntimePort == normalized.Port {
		return nil, errors.New("dsh_cfg.runtime_port must be zero or between 1 and 65535, and differ from dsh_cfg.port")
	}
	if normalized.MaxRuntimes <= 0 {
		normalized.MaxRuntimes = 8
	}
	dataRoot, err := dgAbsoluteRoot(normalized.DataRoot, filepath.Join("data", "dg_dsh"))
	if err != nil {
		return nil, err
	}
	workspaceRoot, err := dgAbsoluteRoot(normalized.WorkspaceRoot, filepath.Join("data", "dg_workspaces"))
	if err != nil {
		return nil, err
	}
	for _, directory := range []string{dataRoot, workspaceRoot} {
		if err = os.MkdirAll(directory, 0750); err != nil {
			return nil, fmt.Errorf("create DG root %s: %w", directory, err)
		}
	}
	scheme := "http"
	secureCookie := normalized.TLSCertFile != "" || normalized.TLSKeyFile != ""
	if secureCookie {
		if normalized.TLSCertFile == "" || normalized.TLSKeyFile == "" {
			return nil, errors.New("dsh_cfg TLS certificate and key must be configured together")
		}
		scheme = "https"
	}
	return &DGManager{
		cfg:           normalized,
		dataRoot:      dataRoot,
		workspaceRoot: workspaceRoot,
		localURL:      fmt.Sprintf("%s://127.0.0.1:%d/", scheme, normalized.Port),
		shutdown:      make(chan struct{}),
		runtimes:      make(map[string]*DGRuntime),
	}, nil
}

func dgAbsoluteRoot(value string, fallback string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absolute), nil
}
